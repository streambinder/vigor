package llm

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/packages/param"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
	"github.com/rs/zerolog/log"
	"github.com/streambinder/vigor/model"
)

// ToolDefinition is one function tool the model may call. The
// parameters are a JSON schema object. The definition is
// provider-agnostic: each surface renders its own wire shape.
type ToolDefinition struct {
	Name        string
	Description string
	Parameters  map[string]any
}

// ToolCall is one function call the model emitted.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// ToolResult is the executed result of one tool call, handed
// back to the model on the next turn.
type ToolResult struct {
	CallID string
	Output string
}

// ToolTurn is one model turn of a tool loop: text, tool calls,
// or both, with the recorded step behind it.
type ToolTurn struct {
	Text  string
	Calls []ToolCall
	Step  model.LLMStep
}

// toolCapable is the capability a reasoning provider declares
// when it can run a function-tool loop. A provider without it
// cannot drive the harness, and the loop fails loud instead of
// degrading to a text-only generation.
type toolCapable interface {
	newToolSession(system string, tools []ToolDefinition, opts queryOpts) toolSessionIface
}

// toolSessionIface is one running tool loop: send one turn,
// receive text or tool calls.
type toolSessionIface interface {
	send(ctx context.Context, user string, results []ToolResult) (ToolTurn, error)
}

// toolSession is one tool loop against one provider. Responses
// is the primary surface, bound to the generation conversation
// when one is usable; completions is the fallback. Every
// exchange is recorded, so a mid-loop surface change rebuilds
// the full history on the other surface and loses nothing.
type toolSession struct {
	provider *OpenAI
	system   string
	tools    []ToolDefinition
	opts     queryOpts

	// exchanges records the loop in surface-neutral form: the
	// user texts, the model turns, and the tool results, in
	// order. It is the history a fallback rebuilds from.
	exchanges []toolExchange
	// responsesBroken marks the job-level fallback: later turns
	// go straight to completions.
	responsesBroken bool
	started         bool
}

type toolExchange struct {
	user    string
	results []ToolResult
	turn    *ToolTurn
}

func (llm *OpenAI) newToolSession(system string, tools []ToolDefinition, opts queryOpts) toolSessionIface {
	return &toolSession{provider: llm, system: system, tools: tools, opts: opts}
}

// send runs one model turn. The first send carries the user
// text; later sends carry the tool results of the previous
// turn and, for a continuation, a user text. Exactly one of
// the recorded exchanges grows per successful turn.
func (session *toolSession) send(ctx context.Context, user string, results []ToolResult) (ToolTurn, error) {
	llm := session.provider
	start := time.Now()
	step := model.LLMStep{
		Model:  llm.model,
		Prompt: model.LLMPrompt{System: session.system, User: user},
	}
	defer func() { step.LatencyMs = time.Since(start).Milliseconds() }()
	parent := ctx
	if parent == nil {
		parent = context.Background()
	}
	if err := parent.Err(); err != nil {
		return ToolTurn{Step: step}, err
	}
	select {
	case inferenceSem <- struct{}{}:
		defer func() { <-inferenceSem }()
	case <-parent.Done():
		return ToolTurn{Step: step}, parent.Err()
	}

	exchange := toolExchange{user: user, results: results}
	var turn ToolTurn
	var err error
	if llm.supportsConversation() && !session.responsesBroken {
		turn, err = session.sendResponses(parent, exchange, step, start)
		if err == nil {
			turn.Step.LatencyMs = time.Since(start).Milliseconds()
			exchange.turn = &turn
			session.exchanges = append(session.exchanges, exchange)
			session.started = true
			return turn, nil
		}
		if parent.Err() != nil {
			return ToolTurn{Step: step}, err
		}
		log.Warn().Str("provider", llm.provider).Str("model", llm.model).Err(err).
			Msg("Responses tool turn failed, falling back to chat completions")
		session.responsesBroken = true
		if session.opts.conversation != nil {
			session.opts.conversation.markBroken()
		}
	}
	turn, err = session.sendCompletions(parent, exchange, step, start)
	if err != nil {
		return ToolTurn{Step: step}, err
	}
	turn.Step.LatencyMs = time.Since(start).Milliseconds()
	exchange.turn = &turn
	session.exchanges = append(session.exchanges, exchange)
	session.started = true
	return turn, nil
}

// responsesInput renders the input items of one turn. Bound to
// the generation conversation, only the new items ride: the
// upstream holds the history. Without a conversation the full
// recorded history rides, store:false, one volatile session.
func (session *toolSession) responsesInput(exchange toolExchange, bound bool) []responses.ResponseInputItemUnionParam {
	var items []responses.ResponseInputItemUnionParam
	appendExchange := func(item toolExchange, withTurn bool) {
		for _, result := range item.results {
			items = append(items, responses.ResponseInputItemUnionParam{
				OfFunctionCallOutput: &responses.ResponseInputItemFunctionCallOutputParam{
					CallID: param.NewOpt(result.CallID),
					Output: responses.ResponseInputItemFunctionCallOutputOutputUnionParam{
						OfString: param.NewOpt(result.Output),
					},
				},
			})
		}
		if item.user != "" {
			items = append(items, responses.ResponseInputItemUnionParam{
				OfMessage: &responses.EasyInputMessageParam{
					Role: responses.EasyInputMessageRoleUser,
					Content: responses.EasyInputMessageContentUnionParam{
						OfString: param.NewOpt(item.user),
					},
				},
			})
		}
		if withTurn && item.turn != nil {
			if item.turn.Text != "" {
				items = append(items, responses.ResponseInputItemUnionParam{
					OfMessage: &responses.EasyInputMessageParam{
						Role: responses.EasyInputMessageRoleAssistant,
						Content: responses.EasyInputMessageContentUnionParam{
							OfString: param.NewOpt(item.turn.Text),
						},
					},
				})
			}
			for _, call := range item.turn.Calls {
				items = append(items, responses.ResponseInputItemUnionParam{
					OfFunctionCall: &responses.ResponseFunctionToolCallParam{
						CallID:    call.ID,
						Name:      call.Name,
						Arguments: call.Arguments,
					},
				})
			}
		}
	}
	if !bound {
		for _, recorded := range session.exchanges {
			appendExchange(recorded, true)
		}
	}
	appendExchange(exchange, false)
	return items
}

func (session *toolSession) sendResponses(parent context.Context, exchange toolExchange, step model.LLMStep, start time.Time) (ToolTurn, error) {
	llm := session.provider
	ctx, cancel := context.WithTimeout(parent, session.opts.timeout)
	defer cancel()
	conversationID, broken := session.opts.conversation.boundID(llm)
	if broken {
		return ToolTurn{Step: step}, fmt.Errorf("generation conversation is broken")
	}
	tools := make([]responses.ToolUnionParam, 0, len(session.tools))
	for _, tool := range session.tools {
		tools = append(tools, responses.ToolUnionParam{
			OfFunction: &responses.FunctionToolParam{
				Name:        tool.Name,
				Description: param.NewOpt(tool.Description),
				Parameters:  tool.Parameters,
				Strict:      param.NewOpt(false),
			},
		})
	}
	params := responses.ResponseNewParams{
		Instructions:    openai.String(session.system),
		Input:           responses.ResponseNewParamsInputUnion{OfInputItemList: session.responsesInput(exchange, conversationID != "")},
		Temperature:     openai.Float(session.opts.temperature),
		MaxOutputTokens: openai.Int(int64(session.opts.maxTokens)),
		Tools:           tools,
		ToolChoice: responses.ResponseNewParamsToolChoiceUnion{
			OfToolChoiceMode: param.NewOpt(responses.ToolChoiceOptionsRequired),
		},
	}
	if llm.model != "" {
		params.Model = shared.ResponsesModel(llm.model)
	}
	if session.opts.effort != "" {
		params.Reasoning = shared.ReasoningParam{Effort: shared.ReasoningEffort(session.opts.effort)}
	}
	if conversationID != "" {
		params.Conversation = responses.ResponseNewParamsConversationUnion{
			OfString: openai.String(conversationID),
		}
	} else {
		params.Store = openai.Bool(false)
	}
	response, err := llm.client.Responses.New(ctx, params)
	if err != nil {
		return ToolTurn{Step: step}, fmt.Errorf("unable to send tool turn to %s: %w", llm.provider, err)
	}
	if response.Status != "" && response.Status != responses.ResponseStatusCompleted {
		return ToolTurn{Step: step}, fmt.Errorf("incomplete tool turn from %s: status=%s", llm.provider, response.Status)
	}
	turn := ToolTurn{Text: response.OutputText(), Step: step}
	for _, item := range response.Output {
		if item.Type != "function_call" {
			continue
		}
		call := item.AsFunctionCall()
		turn.Calls = append(turn.Calls, ToolCall{ID: call.CallID, Name: call.Name, Arguments: call.Arguments})
	}
	rawCost := response.Usage.JSON.ExtraFields["cost"].Raw()
	cost, _ := strconv.ParseFloat(rawCost, 64)
	turn.Step.Usage = model.LLMUsage{
		PromptTokens:     response.Usage.InputTokens,
		CachedTokens:     response.Usage.InputTokensDetails.CachedTokens,
		CompletionTokens: response.Usage.OutputTokens,
		ReasoningTokens:  response.Usage.OutputTokensDetails.ReasoningTokens,
		Cost:             cost,
	}
	turn.Step.Output = turnOutput(turn)
	log.Info().Str("provider", llm.provider).Str("model", llm.model).
		Int("tool_calls", len(turn.Calls)).Dur("latency", time.Since(start)).
		Msg("LLM tool turn completed")
	return turn, nil
}

// completionsMessages rebuilds the full message history from
// the recorded exchanges plus the new one: completions is
// stateless, every turn carries the whole loop.
func (session *toolSession) completionsMessages(exchange toolExchange) []openai.ChatCompletionMessageParamUnion {
	messages := []openai.ChatCompletionMessageParamUnion{openai.SystemMessage(session.system)}
	appendExchange := func(item toolExchange, withTurn bool) {
		if item.user != "" {
			messages = append(messages, openai.UserMessage(item.user))
		}
		if withTurn && item.turn != nil {
			assistant := openai.ChatCompletionAssistantMessageParam{}
			if item.turn.Text != "" {
				assistant.Content.OfString = param.NewOpt(item.turn.Text)
			}
			for _, call := range item.turn.Calls {
				assistant.ToolCalls = append(assistant.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
					OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
						ID: call.ID,
						Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
							Name:      call.Name,
							Arguments: call.Arguments,
						},
					},
				})
			}
			messages = append(messages, openai.ChatCompletionMessageParamUnion{OfAssistant: &assistant})
		}
		for _, result := range item.results {
			messages = append(messages, openai.ToolMessage(result.Output, result.CallID))
		}
	}
	for _, recorded := range session.exchanges {
		appendExchange(recorded, true)
	}
	// the new exchange carries tool results for the previous
	// turn first, then an optional continuation text: render
	// results before the user text so the wire order matches
	// the loop order.
	for _, result := range exchange.results {
		messages = append(messages, openai.ToolMessage(result.Output, result.CallID))
	}
	if exchange.user != "" {
		messages = append(messages, openai.UserMessage(exchange.user))
	}
	return messages
}

func (session *toolSession) sendCompletions(parent context.Context, exchange toolExchange, step model.LLMStep, start time.Time) (ToolTurn, error) {
	llm := session.provider
	ctx, cancel := context.WithTimeout(parent, session.opts.timeout)
	defer cancel()
	tools := make([]openai.ChatCompletionToolUnionParam, 0, len(session.tools))
	for _, tool := range session.tools {
		tools = append(tools, openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
			Name:        tool.Name,
			Description: param.NewOpt(tool.Description),
			Parameters:  shared.FunctionParameters(tool.Parameters),
			Strict:      param.NewOpt(false),
		}))
	}
	params := openai.ChatCompletionNewParams{
		Messages:    session.completionsMessages(exchange),
		Temperature: openai.Float(session.opts.temperature),
		MaxTokens:   openai.Int(int64(session.opts.maxTokens)),
		Tools:       tools,
		ToolChoice: openai.ChatCompletionToolChoiceOptionUnionParam{
			OfAuto: param.NewOpt("required"),
		},
	}
	if llm.model != "" {
		params.Model = shared.ChatModel(llm.model)
	}
	extra := map[string]any{}
	if session.opts.effort != "" {
		extra["reasoning"] = map[string]any{"effort": session.opts.effort}
	}
	if len(llm.providerOrder) > 0 {
		extra["provider"] = map[string]any{"order": llm.providerOrder, "require_parameters": true}
	}
	if len(extra) > 0 {
		params.SetExtraFields(extra)
	}
	completion, err := llm.client.Chat.Completions.New(ctx, params)
	if err != nil {
		return ToolTurn{Step: step}, fmt.Errorf("unable to send tool turn to %s: %w", llm.provider, err)
	}
	if len(completion.Choices) == 0 {
		return ToolTurn{Step: step}, fmt.Errorf("no choices in %s tool turn", llm.provider)
	}
	choice := completion.Choices[0]
	if choice.FinishReason == "length" {
		return ToolTurn{Step: step}, fmt.Errorf("%w: finish_reason=length from %s", ErrLLMTruncated, llm.provider)
	}
	turn := ToolTurn{Text: choice.Message.Content, Step: step}
	for _, call := range choice.Message.ToolCalls {
		if call.Type != "function" {
			continue
		}
		turn.Calls = append(turn.Calls, ToolCall{
			ID: call.ID, Name: call.Function.Name, Arguments: call.Function.Arguments,
		})
	}
	rawCost := completion.Usage.JSON.ExtraFields["cost"].Raw()
	cost, _ := strconv.ParseFloat(rawCost, 64)
	turn.Step.Usage = model.LLMUsage{
		PromptTokens:     completion.Usage.PromptTokens,
		CachedTokens:     completion.Usage.PromptTokensDetails.CachedTokens,
		CompletionTokens: completion.Usage.CompletionTokens,
		ReasoningTokens:  completion.Usage.CompletionTokensDetails.ReasoningTokens,
		Cost:             cost,
	}
	turn.Step.Output = turnOutput(turn)
	log.Info().Str("provider", llm.provider).Str("model", llm.model).
		Int("tool_calls", len(turn.Calls)).Dur("latency", time.Since(start)).
		Msg("LLM tool turn completed")
	return turn, nil
}

// turnOutput renders one turn for the recorded step: the text
// and the calls, so the trajectory shows what the model did.
func turnOutput(turn ToolTurn) string {
	var out strings.Builder
	out.WriteString(turn.Text)
	for _, call := range turn.Calls {
		fmt.Fprintf(&out, "\n[tool_call %s %s %s]", call.ID, call.Name, call.Arguments)
	}
	return strings.TrimSpace(out.String())
}
