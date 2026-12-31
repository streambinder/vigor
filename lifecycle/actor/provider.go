package actor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/streambinder/vigor/llm"
	"github.com/streambinder/vigor/model"
)

// Config configures the provider actor client.
type Config struct {
	Endpoint string
	Model    string
	Token    string
}

// DefaultModel is the dedicated volatile actor model. The
// actor isolation rides this configuration: a dedicated
// endpoint, model and token, never the generation pool.
const DefaultModel = "vigor_actor"

// ConfigFromEnv reads LIFECYCLE_ACTOR_ENDPOINT and
// LIFECYCLE_ACTOR_TOKEN, with LIFECYCLE_ACTOR_MODEL defaulting to
// DefaultModel. It fails loud, naming every missing variable.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		Endpoint: os.Getenv("LIFECYCLE_ACTOR_ENDPOINT"),
		Model:    os.Getenv("LIFECYCLE_ACTOR_MODEL"),
		Token:    os.Getenv("LIFECYCLE_ACTOR_TOKEN"),
	}
	var missing []string
	if cfg.Endpoint == "" {
		missing = append(missing, "LIFECYCLE_ACTOR_ENDPOINT")
	}
	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}
	if cfg.Token == "" {
		missing = append(missing, "LIFECYCLE_ACTOR_TOKEN")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf(
			"actor not configured: missing %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

// Provider is the LLM actor. It queries the backend provider
// client directly, one single query per attempt: no
// conversation, no memory, no tools. It records nothing to
// disk.
type Provider struct {
	cfg    Config
	client *llm.OpenAI
}

// NewProvider returns a provider actor for the given
// configuration.
func NewProvider(cfg Config) *Provider {
	return &Provider{
		cfg: cfg,
		client: llm.NewOpenAIProvider(llm.ProviderConfig{
			Endpoint: cfg.Endpoint,
			Model:    cfg.Model,
			Token:    cfg.Token,
		}),
	}
}

// Name returns the actor name for the run manifest.
func (p *Provider) Name() string { return "provider:" + p.cfg.Model }

// PlanWeek asks the model for one week plan. Invalid output
// gets at most two correction attempts naming the schema
// error; then it fails loud. Each attempt is one stateless
// single query, so a correction carries the original prompt,
// the invalid reply and the named error in its user prompt:
// no conversation state exists to lose when the provider
// degrades a query to chat completions.
func (p *Provider) PlanWeek(ctx context.Context, req Request) (WeekPlan, error) {
	user := buildPrompt(req)
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		step, err := p.client.Query(ctx,
			model.LLMPrompt{System: systemPrompt(req.Vocabulary), User: user},
			llm.QueryOptions{
				Temperature: 0.8,
				MaxTokens:   4000,
				Timeout:     5 * time.Minute,
			})
		if err != nil {
			return WeekPlan{}, err
		}
		plan, err := parsePlan(step.Output, req.Vocabulary)
		if err == nil {
			return plan, nil
		}
		lastErr = err
		user = fmt.Sprintf(
			"%s\nYour previous reply was invalid: %v.\nPrevious reply:\n%s\nReply again with only the corrected JSON object.",
			buildPrompt(req), err, step.Output)
	}
	return WeekPlan{}, fmt.Errorf(
		"actor output invalid after 2 correction attempts: %w", lastErr)
}

// parsePlan extracts and validates a WeekPlan from message content,
// stripping code fences when present.
func parsePlan(content string, vocab Vocabulary) (WeekPlan, error) {
	text := strings.TrimSpace(content)
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```json")
		text = strings.TrimPrefix(text, "```")
		text = strings.TrimSuffix(strings.TrimSpace(text), "```")
		text = strings.TrimSpace(text)
	}
	var plan WeekPlan
	if err := json.Unmarshal([]byte(text), &plan); err != nil {
		return WeekPlan{}, fmt.Errorf("parse week plan JSON: %w", err)
	}
	if err := Validate(plan, vocab); err != nil {
		return WeekPlan{}, err
	}
	return plan, nil
}
