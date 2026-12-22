package dm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// DecisionsConfig configures the generic decision-model provider: any
// host serving the Decisions contract (POST /v1/decisions with
// {model, state, questions} in and {id, model, answers, usage} out),
// the same shape the OpenAI-compatible reasoning provider assumes for
// chat completions. It mirrors OPENAI_ENDPOINT/OPENAI_MODEL/
// OPENAI_TOKEN as DM_ENDPOINT/DM_MODEL/DM_TOKEN.
type DecisionsConfig struct {
	// Endpoint is the provider host root, without the /v1 suffix:
	// requests go to Endpoint + "/v1/decisions". Required.
	Endpoint string
	// Model names the decision model at the provider. It may be empty
	// only when the provider resolves a model from the token scope;
	// the field is then omitted from the request.
	Model string
	// Token authenticates every request as a bearer token. Optional:
	// a provider that needs no auth gets no Authorization header.
	// The value is a secret: it is never logged.
	Token string
	// PricePerMInput is the USD price per million input tokens, used
	// to derive Usage.Cost. Zero means the provider bills nothing
	// per call, so cost is 0 by decision, not by missing data.
	PricePerMInput float64
	// Timeout bounds each attempt. Zero means the default, sized for
	// a language-model-backed provider answering in seconds; a
	// native decision model answers far inside it.
	Timeout time.Duration
	// HTTPClient overrides the transport. Nil selects http.DefaultClient.
	HTTPClient *http.Client
}

const (
	// defaultDecisionsTimeout bounds one attempt against a generic
	// provider. A discriminative decision model answers in a fraction
	// of a second, but a language-model-backed Decisions host (the
	// Limen shim) answers in seconds and bounds its own request at
	// 180s, so the client default matches that bound instead of the
	// 5s native-model timeout.
	defaultDecisionsTimeout = 180 * time.Second
	// decisionsMaxRetries mirrors the reasoning provider: every
	// individual call retries transient failures (connection errors,
	// 408/429/5xx) twice. A decision sits inside a generation
	// pipeline, and a single transient failure must not fail the
	// whole generation. There is no fallback past the retries: a
	// failed decision fails the generation.
	decisionsMaxRetries = 2
)

// DecisionsClient asks decision questions through the generic
// Decisions contract.
type DecisionsClient struct {
	endpoint       string
	model          string
	token          string
	pricePerMInput float64
	timeout        time.Duration
	httpClient     *http.Client
	// backoff is the base retry delay, doubled per attempt. Tests
	// shrink it; production keeps the reasoning provider's 0.5s.
	backoff time.Duration
}

// NewDecisions builds a generic provider client from explicit
// configuration.
func NewDecisions(cfg DecisionsConfig) (*DecisionsClient, error) {
	endpoint := strings.TrimRight(cfg.Endpoint, "/")
	if endpoint == "" {
		return nil, fmt.Errorf("%w: DM endpoint required", ErrUnavailable)
	}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = defaultDecisionsTimeout
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &DecisionsClient{
		endpoint:       endpoint,
		model:          cfg.Model,
		token:          cfg.Token,
		pricePerMInput: cfg.PricePerMInput,
		timeout:        timeout,
		httpClient:     httpClient,
		backoff:        500 * time.Millisecond,
	}, nil
}

// NewFromEnv builds the decision-model client from the environment.
//
// DM_ENDPOINT set selects the generic provider, mirroring the
// reasoning provider: DM_ENDPOINT is the host root, DM_MODEL the
// decision model name there, DM_TOKEN its bearer token (optional),
// DM_TIMEOUT_SECONDS an optional per-attempt bound and
// DM_PRICE_PER_M_INPUT an optional input price. Pointing DM_ENDPOINT
// at a Decisions host such as the Limen shim and DM_MODEL at a
// registered DM name is the whole configuration.
//
// Without DM_ENDPOINT the default is unchanged: Jev on OpenRouter
// through the TypeSafe SDK, OPENROUTER_API_KEY required, DM_BASE_URL,
// DM_MODEL and DM_PRICE_PER_M_INPUT as optional overrides. Production
// needs no new variable until the provider is switched deliberately.
func NewFromEnv() (Client, error) {
	if endpoint := os.Getenv("DM_ENDPOINT"); endpoint != "" {
		cfg := DecisionsConfig{
			Endpoint: endpoint,
			Model:    os.Getenv("DM_MODEL"),
			Token:    os.Getenv("DM_TOKEN"),
		}
		if v := os.Getenv("DM_TIMEOUT_SECONDS"); v != "" {
			seconds, err := strconv.Atoi(v)
			if err != nil || seconds <= 0 {
				return nil, fmt.Errorf("%w: DM_TIMEOUT_SECONDS %q", ErrUnavailable, v)
			}
			cfg.Timeout = time.Duration(seconds) * time.Second
		}
		price, err := envPricePerMInput()
		if err != nil {
			return nil, err
		}
		cfg.PricePerMInput = price
		return NewDecisions(cfg)
	}
	return NewTypeSafeFromEnv()
}

// envPricePerMInput reads the optional DM_PRICE_PER_M_INPUT override
// shared by both providers. Unset means zero: the caller decides the
// default price for its provider.
func envPricePerMInput() (float64, error) {
	v := os.Getenv("DM_PRICE_PER_M_INPUT")
	if v == "" {
		return 0, nil
	}
	price, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: DM_PRICE_PER_M_INPUT %q: %v", ErrUnavailable, v, err)
	}
	return price, nil
}

type decisionsQuestion struct {
	Type         string          `json:"type"`
	Instructions string          `json:"instructions"`
	Criteria     json.RawMessage `json:"criteria,omitempty"`
}

type decisionsRequest struct {
	Model     string                       `json:"model,omitempty"`
	State     string                       `json:"state"`
	Questions map[string]decisionsQuestion `json:"questions"`
}

type decisionsAnswer struct {
	Type          string             `json:"type"`
	Noul          *float64           `json:"noul"`
	Choice        string             `json:"choice"`
	Score         *float64           `json:"score"`
	Confidence    float64            `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
}

type decisionsResponse struct {
	ID      string                     `json:"id"`
	Model   string                     `json:"model"`
	Answers map[string]decisionsAnswer `json:"answers"`
	Usage   struct {
		InputTokens int `json:"input_tokens"`
	} `json:"usage"`
}

// decisionsError is the OpenAI-shaped error envelope Decisions hosts
// return: {error: {message, type, param, code}}.
type decisionsError struct {
	Error struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	} `json:"error"`
}

func (c *DecisionsClient) Decide(ctx context.Context, state string, questions []Question) (*Result, error) {
	if err := validateQuestions(questions); err != nil {
		return nil, err
	}
	// Caller question ids carry namespaces ("judge:copy_truth",
	// "equipment:cable") that the portable Decisions key rule
	// (letters, digits, underscores, hyphens) rejects, so wire keys
	// are the sanitized id plus its position, and answers map back
	// by position. Sanitizing keeps the namespace readable in
	// provider logs; the position suffix keeps keys unique when two
	// ids sanitize to the same string.
	wire := make(map[string]decisionsQuestion, len(questions))
	wireKeys := make([]string, len(questions))
	for i, q := range questions {
		wireKeys[i] = wireKey(q.ID, i)
		question := decisionsQuestion{Type: string(q.Kind), Instructions: q.Instructions}
		switch q.Kind {
		case KindChoice:
			criteria := make(map[string]*string, len(q.Options))
			for opt, desc := range q.Options {
				if desc == "" {
					criteria[opt] = nil
					continue
				}
				d := desc
				criteria[opt] = &d
			}
			raw, err := json.Marshal(criteria)
			if err != nil {
				return nil, fmt.Errorf("%w: encoding criteria for %q: %v", ErrInvalidQuestion, q.ID, err)
			}
			question.Criteria = raw
		case KindScore:
			raw, err := json.Marshal(q.Levels)
			if err != nil {
				return nil, fmt.Errorf("%w: encoding levels for %q: %v", ErrInvalidQuestion, q.ID, err)
			}
			question.Criteria = raw
		}
		wire[wireKeys[i]] = question
	}
	body, err := json.Marshal(decisionsRequest{Model: c.model, State: state, Questions: wire})
	if err != nil {
		return nil, fmt.Errorf("%w: encoding request: %v", ErrInvalidQuestion, err)
	}

	start := time.Now()
	raw, err := c.post(ctx, body)
	if err != nil {
		return nil, err
	}
	latency := time.Since(start)

	var decoded decisionsResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, fmt.Errorf("%w: decoding response: %v", ErrInvalidResponse, err)
	}
	answers := make(map[string]Answer, len(questions))
	for i, q := range questions {
		answer, ok := decoded.Answers[wireKeys[i]]
		if !ok {
			return nil, fmt.Errorf("%w: no answer for question %q", ErrValidation, q.ID)
		}
		if answer.Type != "" && answer.Type != string(q.Kind) {
			return nil, fmt.Errorf("%w: answer type %q for %q, want %q", ErrValidation, answer.Type, q.ID, q.Kind)
		}
		a := Answer{Kind: q.Kind, Confidence: answer.Confidence}
		switch q.Kind {
		case KindNoul:
			if answer.Noul == nil {
				return nil, fmt.Errorf("%w: noul answer for %q carries no probability", ErrValidation, q.ID)
			}
			a.Noul = *answer.Noul
		case KindChoice:
			a.Choice = answer.Choice
			a.Probabilities = answer.Probabilities
		case KindScore:
			if answer.Score == nil {
				return nil, fmt.Errorf("%w: score answer for %q carries no score", ErrValidation, q.ID)
			}
			a.Score = *answer.Score
			if len(answer.Probabilities) > 0 {
				a.Probabilities = make(map[string]float64, len(answer.Probabilities))
				for key, p := range answer.Probabilities {
					idx, err := strconv.Atoi(key)
					if err != nil || idx < 0 || idx >= len(q.Levels) {
						return nil, fmt.Errorf("%w: probability for undeclared level %q in %q", ErrValidation, key, q.ID)
					}
					a.Probabilities[q.Levels[idx]] = p
				}
			}
		}
		answers[q.ID] = a
	}
	if err := validateAnswers(questions, answers); err != nil {
		return nil, err
	}

	usage := Usage{InputTokens: decoded.Usage.InputTokens}
	if c.pricePerMInput > 0 {
		usage.Cost = float64(decoded.Usage.InputTokens) * c.pricePerMInput / 1e6
	}
	model := decoded.Model
	if model == "" {
		model = c.model
	}
	return &Result{
		Model:     model,
		Answers:   answers,
		Usage:     usage,
		Latency:   latency,
		RequestID: decoded.ID,
	}, nil
}

// post sends one Decisions request, retrying transient failures
// (connection errors, 408/429/5xx) with the reasoning provider's
// backoff, Retry-After honored when the server sends one. Past the
// retries the failure is named and final: no fallback provider.
func (c *DecisionsClient) post(ctx context.Context, body []byte) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= decisionsMaxRetries; attempt++ {
		if attempt > 0 {
			delay := c.backoff << (attempt - 1)
			if retryAfter, ok := lastErr.(retryAfterError); ok && retryAfter.delay > delay {
				delay = retryAfter.delay
			}
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
		raw, retryable, err := c.attempt(ctx, body)
		if err == nil {
			return raw, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		lastErr = err
		if !retryable {
			return nil, err
		}
	}
	return nil, lastErr
}

type retryAfterError struct {
	err   error
	delay time.Duration
}

func (e retryAfterError) Error() string { return e.err.Error() }
func (e retryAfterError) Unwrap() error { return e.err }

func (c *DecisionsClient) attempt(ctx context.Context, body []byte) ([]byte, bool, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(attemptCtx, http.MethodPost,
		c.endpoint+"/v1/decisions", bytes.NewReader(body))
	if err != nil {
		return nil, false, fmt.Errorf("%w: building request: %v", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("HTTP-Referer", "https://github.com/streambinder/vigor")
	req.Header.Set("X-Title", "Vigor")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		return nil, true, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, true, fmt.Errorf("%w: reading response: %v", ErrUnavailable, err)
	}
	if resp.StatusCode == http.StatusOK {
		return raw, false, nil
	}

	detail := strings.TrimSpace(string(raw))
	var envelope decisionsError
	if json.Unmarshal(raw, &envelope) == nil && envelope.Error.Message != "" {
		detail = envelope.Error.Message
		if envelope.Error.Code != "" {
			detail = envelope.Error.Code + ": " + detail
		}
	}
	if len(detail) > 300 {
		detail = detail[:300]
	}
	sentinel := ErrUnavailable
	if resp.StatusCode == http.StatusTooManyRequests {
		sentinel = ErrRateLimited
	}
	failure := fmt.Errorf("%w: decisions provider answered %d: %s", sentinel, resp.StatusCode, detail)
	retryable := resp.StatusCode == http.StatusRequestTimeout ||
		resp.StatusCode == http.StatusTooManyRequests ||
		resp.StatusCode >= 500
	if retryable {
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
			delay := min(time.Duration(seconds)*time.Second, 30*time.Second)
			return nil, true, retryAfterError{err: failure, delay: delay}
		}
	}
	return nil, retryable, failure
}

var _ Client = (*DecisionsClient)(nil)

// wireKey renders a caller question id in the portable Decisions
// key alphabet, suffixed with its position for uniqueness and
// bounded well inside the 64-character key limit.
func wireKey(id string, position int) string {
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
		if b.Len() >= 50 {
			break
		}
	}
	if b.Len() == 0 {
		b.WriteString("q")
	}
	return fmt.Sprintf("%s_%d", b.String(), position)
}
