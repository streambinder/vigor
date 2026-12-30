package llm

import (
	"context"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
)

// conversationProvider is the capability a reasoning
// provider declares when its endpoint serves the
// Responses conversation surface. a provider without the
// capability, or one that declares no support, ignores
// the conversation identifier and uses chat completions.
type conversationProvider interface {
	supportsConversation() bool
	openConversation(ctx context.Context) (string, error)
	closeConversation(ctx context.Context, id string) error
}

// GenerationConversation is the one server-issued
// conversation of a generation. the generation entry
// opens it before the attempt loop, passes it explicitly
// to every node, and deletes it at generation end.
// retries of the same generation reuse it. a broken
// conversation stays broken for the job: later queries
// go straight to chat completions, with no new attempt.
type GenerationConversation struct {
	mu     sync.Mutex
	id     string
	owner  LLM
	broken bool
	closed bool
}

// OpenGenerationConversation opens the conversation of a
// generation on a pool provider that declares support.
// no supporting provider returns nil: single queries keep
// the store:false path and unsupported providers keep
// chat completions. an open failure returns a broken
// holder: the generation continues on chat completions
// without reuse and never retries the open.
func OpenGenerationConversation(ctx context.Context) *GenerationConversation {
	for _, provider := range reasoningProviders {
		capable, ok := provider.(conversationProvider)
		if !ok || !capable.supportsConversation() {
			continue
		}
		id, err := capable.openConversation(ctx)
		if err != nil {
			log.Warn().Err(err).Msg("conversation open failed, generation falls back to chat completions")
			return &GenerationConversation{owner: provider, broken: true}
		}
		return &GenerationConversation{id: id, owner: provider}
	}
	return nil
}

// ID returns the server-issued identifier, or empty when
// the conversation is absent or broken. decision nodes
// receive this value explicitly.
func (c *GenerationConversation) ID() string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.broken {
		return ""
	}
	return c.id
}

// Close deletes the conversation once. the context is
// detached from cancellation, so a cancelled generation
// still closes its conversation. a nil or broken holder
// with no identifier closes as a no-op.
func (c *GenerationConversation) Close(ctx context.Context) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed || c.id == "" {
		c.closed = true
		c.mu.Unlock()
		return
	}
	c.closed = true
	id, owner := c.id, c.owner
	c.mu.Unlock()

	capable, ok := owner.(conversationProvider)
	if !ok {
		return
	}
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := capable.closeConversation(closeCtx, id); err != nil {
		log.Warn().Err(err).Msg("conversation delete failed, upstream expiry closes it")
	}
}

// boundID reports the identifier this provider may bind
// a turn to. broken reports the job-level fallback mark.
// a holder owned by another provider instance binds
// nothing and is not broken: the query runs store:false
// and the holder stays usable for its owner.
func (c *GenerationConversation) boundID(provider LLM) (id string, broken bool) {
	if c == nil {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.broken {
		return "", true
	}
	if c.owner != provider {
		return "", false
	}
	return c.id, false
}

// markBroken records the job-level fallback mark after a
// Responses error. no later query of the job attempts
// Responses on this conversation again.
func (c *GenerationConversation) markBroken() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.broken = true
}
