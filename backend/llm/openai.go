package llm

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
	"github.com/openai/openai-go/shared"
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
	// reasoning endpoint: one OpenAI-compatible host and one model.
	// an empty endpoint registers no provider for this stage.
	if endpoint := os.Getenv("OPENAI_REASONING_ENDPOINT"); endpoint != "" {
		reasoningProviders = append(reasoningProviders, &OpenAI{
			provider: "openai",
			model:    os.Getenv("OPENAI_REASONING_MODEL"),
			client:   openAIClient(endpoint, openAIAPIKey()),
		})
	}

	// structuring endpoint: one OpenAI-compatible host and one model.
	// an empty endpoint registers no provider for this stage.
	if endpoint := os.Getenv("OPENAI_STRUCTURING_ENDPOINT"); endpoint != "" {
		structuringProviders = append(structuringProviders, &OpenAI{
			provider: "openai",
			model:    os.Getenv("OPENAI_STRUCTURING_MODEL"),
			client:   openAIClient(endpoint, openAIAPIKey()),
		})
	}
}

// openAIAPIKey returns the token for the generic OpenAI tiers, or the
// placeholder the client expects when no token is set. The value is a
// secret: it is never logged.
func openAIAPIKey() string {
	if token := os.Getenv("OPENAI_TOKEN"); token != "" {
		return token
	}
	return "NO_KEY"
}

func openAIClient(host, apiKey string) openai.Client {
	// WithMaxRetries pins the SDK default explicitly: every
	// individual call retries transient failures (connection
	// errors, 408/409/429/5xx) twice, with the SDK backoff (0.5s,
	// then 1s, Retry-After honored when the server sends one).
	// Pinning it keeps the behavior deliberate instead of inherited
	// silently from the SDK default. The same client serves the
	// reasoning and structuring pools, so the retry covers both.
	return openai.NewClient(
		option.WithAPIKey(apiKey),
		option.WithBaseURL(fmt.Sprintf("%s/v1", host)),
		option.WithMaxRetries(2),
		option.WithHeader("HTTP-Referer", "https://github.com/streambinder/vigor"),
		option.WithHeader("X-Title", "Vigor"),
	)
}

func (llm *OpenAI) query(prompt model.LLMPrompt, opts queryOpts) (step model.LLMStep, err error) {
	// latency is measured client-side from before the serial lock,
	// so it includes queue wait: it is what the generation actually
	// waited, not just the upstream call. it is never read from the
	// response: no provider is trusted to report it.
	start := time.Now()
	if inferenceStrategy == InferenceStrategySerial {
		inferenceMu.Lock()
		defer inferenceMu.Unlock()
	}
	// registered after the unlock defer, so it runs first and the
	// recorded latency spans lock wait plus call, not the unlock.
	defer func() { step.LatencyMs = time.Since(start).Milliseconds() }()
	step = model.LLMStep{Model: llm.model, Prompt: prompt}
	parent := opts.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, opts.timeout)
	defer cancel()
	params := openai.ChatCompletionNewParams{
		Model: llm.model,
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(prompt.System),
			openai.UserMessage(prompt.User),
		},
		Temperature: openai.Float(opts.temperature),
		MaxTokens:   openai.Int(int64(opts.maxTokens)),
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

	// only apply schema if provided (structuring stage)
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
