package llm

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/conversations"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/model"
)

type OpenAI struct {
	provider      string
	model         string
	client        openai.Client
	providerOrder []string
}

func init() {
	// model endpoint: one OpenAI-compatible host and one model.
	// an empty endpoint registers no provider for this stage.
	if endpoint := os.Getenv("OPENAI_ENDPOINT"); endpoint != "" {
		reasoningProviders = append(reasoningProviders, NewOpenAIProvider(ProviderConfig{
			Endpoint: endpoint,
			Model:    os.Getenv("OPENAI_MODEL"),
			Token:    os.Getenv("OPENAI_TOKEN"),
		}))
	}
}

// ProviderConfig configures one OpenAI-compatible provider
// outside the reasoning pool. Endpoint is the host root; the
// client appends the API version path. An empty Model omits
// the model field and lets the upstream resolve the single
// model of the token. An empty Token sends the placeholder
// the client expects when no token is set.
type ProviderConfig struct {
	Endpoint string
	Model    string
	Token    string
}

// NewOpenAIProvider returns a provider for the given
// configuration. It registers nothing in the reasoning pool:
// the caller owns the provider and its isolation, which the
// endpoint, model and token configuration carries.
func NewOpenAIProvider(cfg ProviderConfig) *OpenAI {
	token := cfg.Token
	if token == "" {
		token = "NO_KEY"
	}
	return &OpenAI{
		provider: "openai",
		model:    cfg.Model,
		client:   openAIClient(strings.TrimSuffix(cfg.Endpoint, "/"), token),
	}
}

// QueryOptions carries the per-call knobs of one single
// query. Timeout bounds each surface attempt; the caller
// sets it explicitly.
type QueryOptions struct {
	Temperature float64
	MaxTokens   int
	Timeout     time.Duration
}

// Query runs one single inference query with no
// conversation: Responses with store:false is the primary
// surface and any Responses error degrades the same query
// to chat completions, exactly as a pool query outside a
// generation behaves.
func (llm *OpenAI) Query(ctx context.Context, prompt model.LLMPrompt, opts QueryOptions) (model.LLMStep, error) {
	return llm.query(prompt, queryOpts{
		ctx:         ctx,
		temperature: opts.Temperature,
		maxTokens:   opts.MaxTokens,
		timeout:     opts.Timeout,
	})
}

func openAIClient(host, apiKey string) openai.Client {
	// WithMaxRetries pins the SDK default explicitly: every
	// individual call retries transient failures (connection
	// errors, 408/409/429/5xx) twice, with the SDK backoff (0.5s,
	// then 1s, Retry-After honored when the server sends one).
	// Pinning it keeps the behavior deliberate instead of inherited
	// silently from the SDK default. The same client serves the
	// model pool, so the retry covers it.
	return openai.NewClient(
		option.WithAPIKey(apiKey),
		option.WithBaseURL(fmt.Sprintf("%s/v1", host)),
		option.WithMaxRetries(2),
		option.WithHeader("HTTP-Referer", "https://github.com/streambinder/vigor"),
		option.WithHeader("X-Title", "Vigor"),
	)
}

// supportsConversation declares the Responses conversation
// capability of this provider. the router-backed variant
// serves no conversation surface: it ignores the
// identifier and uses chat completions, as before.
func (llm *OpenAI) supportsConversation() bool {
	return llm.provider != "openrouter"
}

// openConversation creates one server-issued conversation.
// the model rides as an extra field, because the standard
// create body carries none and the upstream binds the
// named model to the conversation. an empty model omits
// the field: the upstream resolves the single model of
// the token, and an empty string is a named error there.
func (llm *OpenAI) openConversation(ctx context.Context) (string, error) {
	params := conversations.ConversationNewParams{}
	if llm.model != "" {
		params.SetExtraFields(map[string]any{"model": llm.model})
	}
	conversation, err := llm.client.Conversations.New(ctx, params)
	if err != nil {
		return "", fmt.Errorf("unable to open conversation on %s: %w", llm.provider, err)
	}
	if conversation.ID == "" {
		return "", fmt.Errorf("no conversation id in %s response", llm.provider)
	}
	return conversation.ID, nil
}

func (llm *OpenAI) closeConversation(ctx context.Context, id string) error {
	if _, err := llm.client.Conversations.Delete(ctx, id); err != nil {
		return fmt.Errorf("unable to delete conversation on %s: %w", llm.provider, err)
	}
	return nil
}

// query runs one inference query. Responses is the primary
// surface: bound to the generation conversation when one
// is usable, store:false for a single query. any Responses
// error marks the conversation broken for the job and
// degrades the same query to chat completions without
// reuse. a provider without conversation support, and a
// job whose conversation already broke, go straight to
// chat completions.
func (llm *OpenAI) query(prompt model.LLMPrompt, opts queryOpts) (step model.LLMStep, err error) {
	// latency is measured client-side from before the semaphore,
	// so it includes queue wait: it is what the generation actually
	// waited, not just the upstream call. it is never read from the
	// response: no provider is trusted to report it.
	start := time.Now()
	step = model.LLMStep{Model: llm.model, Prompt: prompt}
	// registered first, so the recorded latency spans queue wait
	// plus call on every return path.
	defer func() { step.LatencyMs = time.Since(start).Milliseconds() }()
	parent := opts.ctx
	if parent == nil {
		parent = context.Background()
	}
	if err := parent.Err(); err != nil {
		return step, err
	}
	select {
	case inferenceSem <- struct{}{}:
		defer func() { <-inferenceSem }()
	case <-parent.Done():
		return step, parent.Err()
	}

	if !llm.supportsConversation() {
		return llm.queryCompletions(parent, prompt, opts, step, start)
	}
	conversationID, broken := opts.conversation.boundID(llm)
	if broken {
		return llm.queryCompletions(parent, prompt, opts, step, start)
	}
	step, err = llm.queryResponses(parent, prompt, opts, step, start, conversationID)
	if err == nil {
		return step, nil
	}
	if parent.Err() != nil {
		// the job is ending: no fallback attempt on a dead context.
		return step, err
	}
	log.Warn().Str("provider", llm.provider).Str("model", llm.model).Err(err).
		Msg("Responses query failed, falling back to chat completions")
	if conversationID != "" {
		opts.conversation.markBroken()
	}
	// the fallback step starts clean: a partial Responses
	// usage or output never mixes into the completions step.
	step = model.LLMStep{Model: llm.model, Prompt: prompt}
	return llm.queryCompletions(parent, prompt, opts, step, start)
}

// queryResponses runs one Responses turn. a non-empty
// conversationID binds the turn to the generation
// conversation and omits store, which the upstream
// rejects in combination. an empty identifier sends
// store:false: one volatile session, nothing chainable.
// the system prompt rides instructions on every turn,
// because the upstream applies it per request and never
// inherits it.
func (llm *OpenAI) queryResponses(parent context.Context, prompt model.LLMPrompt, opts queryOpts, step model.LLMStep, start time.Time, conversationID string) (model.LLMStep, error) {
	ctx, cancel := context.WithTimeout(parent, opts.timeout)
	defer cancel()
	params := responses.ResponseNewParams{
		Instructions:    openai.String(prompt.System),
		Input:           responses.ResponseNewParamsInputUnion{OfString: openai.String(prompt.User)},
		Temperature:     openai.Float(opts.temperature),
		MaxOutputTokens: openai.Int(int64(opts.maxTokens)),
	}
	// an empty model omits the field: the upstream resolves
	// the single model of the token, and an empty string is
	// a named error on this surface.
	if llm.model != "" {
		params.Model = shared.ResponsesModel(llm.model)
	}
	if opts.topP > 0 {
		params.TopP = openai.Float(opts.topP)
	}
	if opts.effort != "" {
		params.Reasoning = shared.ReasoningParam{Effort: shared.ReasoningEffort(opts.effort)}
	}
	// only apply schema if provided (the PROGRAM_FLOW node emits under
	// the strict FlowSessionSchema)
	if opts.schema != nil {
		params.Text = responses.ResponseTextConfigParam{
			Format: responses.ResponseFormatTextConfigUnionParam{
				OfJSONSchema: &responses.ResponseFormatTextJSONSchemaConfigParam{
					Name:        opts.schema.JSONSchema.Name,
					Description: openai.String(opts.schema.JSONSchema.Description),
					Schema:      opts.schema.JSONSchema.Schema,
					Strict:      openai.Bool(opts.schema.JSONSchema.Strict),
				},
			},
		}
	}
	if conversationID != "" {
		params.Conversation = responses.ResponseNewParamsConversationUnion{
			OfString: openai.String(conversationID),
		}
	} else {
		params.Store = openai.Bool(false)
	}
	log.Debug().Str("provider", llm.provider).Str("model", llm.model).Msg("Sending request to LLM")
	response, err := llm.client.Responses.New(ctx, params)
	if err != nil {
		return step, fmt.Errorf("unable to send request to %s: %w", llm.provider, err)
	}
	if response.Status != "" && response.Status != responses.ResponseStatusCompleted {
		return step, fmt.Errorf("incomplete response from %s: status=%s", llm.provider, response.Status)
	}
	output := response.OutputText()
	if output == "" {
		return step, fmt.Errorf("no output in %s response", llm.provider)
	}

	// usage maps onto the step as on completions. the upstream
	// reports zero counts on this surface today, and an absent
	// cost extra field is 0 by the same decision as completions:
	// no price table, no config flag.
	rawCost := response.Usage.JSON.ExtraFields["cost"].Raw()
	cost, _ := strconv.ParseFloat(rawCost, 64)
	step.Usage = model.LLMUsage{
		PromptTokens:     response.Usage.InputTokens,
		CachedTokens:     response.Usage.InputTokensDetails.CachedTokens,
		CompletionTokens: response.Usage.OutputTokens,
		ReasoningTokens:  response.Usage.OutputTokensDetails.ReasoningTokens,
		Cost:             cost,
	}
	usageLog := log.With().
		Str("provider", llm.provider).
		Str("model", llm.model).
		Int64("prompt_tokens", step.Usage.PromptTokens).
		Int64("cached_tokens", step.Usage.CachedTokens).
		Int64("completion_tokens", step.Usage.CompletionTokens).
		Int64("reasoning_tokens", step.Usage.ReasoningTokens).
		Int("max_tokens", opts.maxTokens).
		Str("effort", opts.effort).
		Str("cost", rawCost).
		Dur("latency", time.Since(start)).
		Logger()
	usageLog.Info().Msg("LLM query completed")
	log.Debug().Str("provider", llm.provider).Dur("latency", time.Since(start)).Str("content", output).Msg("Received LLM response")
	step.Output = output
	return step, nil
}

func (llm *OpenAI) queryCompletions(parent context.Context, prompt model.LLMPrompt, opts queryOpts, step model.LLMStep, start time.Time) (model.LLMStep, error) {
	ctx, cancel := context.WithTimeout(parent, opts.timeout)
	defer cancel()
	params := openai.ChatCompletionNewParams{
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(prompt.System),
			openai.UserMessage(prompt.User),
		},
		Temperature: openai.Float(opts.temperature),
		MaxTokens:   openai.Int(int64(opts.maxTokens)),
	}
	// an empty model omits the field, as on Responses: the
	// upstream resolves the single model of the token.
	if llm.model != "" {
		params.Model = shared.ChatModel(llm.model)
	}
	if opts.topP > 0 {
		params.TopP = openai.Float(opts.topP)
	}

	// openrouter extensions, absent from the openai schema, so they ride along as extra
	// body fields. a plain OpenAI-compatible endpoint ignores them. require_parameters keeps routing away from
	// endpoints that would silently drop temperature/top_p.
	extra := map[string]any{}
	if opts.effort != "" {
		extra["reasoning"] = map[string]any{"effort": opts.effort}
	}
	if len(llm.providerOrder) > 0 {
		extra["provider"] = map[string]any{"order": llm.providerOrder, "require_parameters": true}
	}
	if len(extra) > 0 {
		params.SetExtraFields(extra)
	}

	// only apply schema if provided (the PROGRAM_FLOW node emits under
	// the strict FlowSessionSchema)
	if opts.schema != nil {
		params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{
				Type: "json_schema",
				JSONSchema: shared.ResponseFormatJSONSchemaJSONSchemaParam{
					Name:        opts.schema.JSONSchema.Name,
					Description: openai.String(opts.schema.JSONSchema.Description),
					Schema:      opts.schema.JSONSchema.Schema,
					Strict:      openai.Bool(opts.schema.JSONSchema.Strict),
				},
			},
		}
	}
	log.Debug().Str("provider", llm.provider).Str("model", llm.model).Msg("Sending request to LLM")
	completion, err := llm.client.Chat.Completions.New(ctx, params)
	if err != nil {
		log.Warn().Str("provider", llm.provider).Str("model", llm.model).Dur("latency", time.Since(start)).Err(err).Msg("LLM request failed")
		return step, fmt.Errorf("unable to send request to %s: %s", llm.provider, err)
	} else if len(completion.Choices) == 0 {
		return step, fmt.Errorf("no choices in %s response", llm.provider)
	}

	completionChoice := completion.Choices[0]

	// openrouter reports usage on every response. reasoning tokens are drawn from the same
	// max_tokens budget as the answer, so recording both together is what tells us whether an
	// effort level is starving a node. cost is an openrouter extension, absent from the
	// openai schema, so it only exists in the raw json. a plain OpenAI-compatible endpoint
	// such as Limen bills nothing per call, so an absent cost is 0 by decision, not by
	// missing data: no price table, no config flag.
	rawCost := completion.Usage.JSON.ExtraFields["cost"].Raw()
	cost, _ := strconv.ParseFloat(rawCost, 64)
	step.Usage = model.LLMUsage{
		PromptTokens:     completion.Usage.PromptTokens,
		CachedTokens:     completion.Usage.PromptTokensDetails.CachedTokens,
		CompletionTokens: completion.Usage.CompletionTokens,
		ReasoningTokens:  completion.Usage.CompletionTokensDetails.ReasoningTokens,
		Cost:             cost,
	}
	usage := step.Usage

	usageLog := log.With().
		Str("provider", llm.provider).
		Str("model", llm.model).
		Int64("prompt_tokens", usage.PromptTokens).
		Int64("cached_tokens", usage.CachedTokens).
		Int64("completion_tokens", usage.CompletionTokens).
		Int64("reasoning_tokens", usage.ReasoningTokens).
		Int("max_tokens", opts.maxTokens).
		Str("effort", opts.effort).
		Str("upstream", completion.JSON.ExtraFields["provider"].Raw()).
		Str("cost", rawCost).
		Dur("latency", time.Since(start)).
		Logger()

	if completionChoice.FinishReason == "length" {
		usageLog.Warn().Msg("LLM response truncated, raise max_tokens or lower effort")
		return step, fmt.Errorf("%w: finish_reason=length from %s", ErrLLMTruncated, llm.provider)
	}
	if completionChoice.FinishReason != "stop" {
		return step, fmt.Errorf("incomplete response from %s: finish_reason=%s", llm.provider, completionChoice.FinishReason)
	}

	usageLog.Info().Msg("LLM query completed")

	log.Debug().Str("provider", llm.provider).Dur("latency", time.Since(start)).Str("content", completionChoice.Message.Content).Msg("Received LLM response")
	step.Output = completionChoice.Message.Content
	return step, nil
}
