package actor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// LimenConfig configures the Limen actor client.
type LimenConfig struct {
	Endpoint string
	Model    string
	Token    string
}

// DefaultModel is the dedicated Limen volatile actor model.
const DefaultModel = "vigor_actor"

// ConfigFromEnv reads LIFECYCLE_ACTOR_ENDPOINT and
// LIFECYCLE_ACTOR_TOKEN, with LIFECYCLE_ACTOR_MODEL defaulting to
// DefaultModel. It fails loud, naming every missing variable.
func ConfigFromEnv() (LimenConfig, error) {
	cfg := LimenConfig{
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
		return LimenConfig{}, fmt.Errorf(
			"actor not configured: missing %s", strings.Join(missing, ", "))
	}
	return cfg, nil
}

// Limen is the LLM actor client. It records nothing to disk.
type Limen struct {
	cfg    LimenConfig
	client *http.Client
}

// NewLimen returns a Limen actor for the given configuration.
func NewLimen(cfg LimenConfig) *Limen {
	return &Limen{cfg: cfg, client: &http.Client{Timeout: 5 * time.Minute}}
}

// Name returns the actor name for the run manifest.
func (l *Limen) Name() string { return "limen:" + l.cfg.Model }

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

// PlanWeek asks the model for one week plan. Invalid output gets at most
// two correction attempts naming the schema error; then it fails loud.
func (l *Limen) PlanWeek(ctx context.Context, req Request) (WeekPlan, error) {
	messages := []chatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: buildPrompt(req)},
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		content, err := l.complete(ctx, messages)
		if err != nil {
			return WeekPlan{}, err
		}
		plan, err := parsePlan(content)
		if err == nil {
			return plan, nil
		}
		lastErr = err
		messages = append(messages,
			chatMessage{Role: "assistant", Content: content},
			chatMessage{Role: "user", Content: fmt.Sprintf(
				"That reply is invalid: %v. Reply again with only the corrected JSON object.", err)},
		)
	}
	return WeekPlan{}, fmt.Errorf(
		"actor output invalid after 2 correction attempts: %w", lastErr)
}

func (l *Limen) complete(ctx context.Context, messages []chatMessage) (string, error) {
	body, err := json.Marshal(chatRequest{Model: l.cfg.Model, Messages: messages})
	if err != nil {
		return "", fmt.Errorf("encode actor request: %w", err)
	}
	url := strings.TrimSuffix(l.cfg.Endpoint, "/") + "/v1/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build actor request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+l.cfg.Token)
	resp, err := l.client.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("actor request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read actor response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("actor endpoint returned %s: %s",
			resp.Status, strings.TrimSpace(string(raw)))
	}
	var decoded chatResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return "", fmt.Errorf("decode actor response: %w", err)
	}
	if len(decoded.Choices) == 0 {
		return "", fmt.Errorf("actor response has no choices")
	}
	return decoded.Choices[0].Message.Content, nil
}

// parsePlan extracts and validates a WeekPlan from message content,
// stripping code fences when present.
func parsePlan(content string) (WeekPlan, error) {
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
	if err := Validate(plan); err != nil {
		return WeekPlan{}, err
	}
	return plan, nil
}
