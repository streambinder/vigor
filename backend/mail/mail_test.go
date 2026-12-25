package mail

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func validConfig() Config {
	return Config{
		Provider:      "resend",
		APIKey:        "test-key",
		From:          "Vigor <no-reply@mail.example.com>",
		ReplyTo:       "support@example.com",
		WebhookSecret: "whsec_" + base64.StdEncoding.EncodeToString([]byte("webhook-secret")),
		HashKey:       "0123456789abcdef",
		FrontendURL:   "https://app.example.com",
	}
}

func TestConfigValidation(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("valid config: %v", err)
	}
	cases := map[string]func(*Config){
		"provider": func(c *Config) { c.Provider = "" },
		"api key":  func(c *Config) { c.APIKey = "" },
		"from":     func(c *Config) { c.From = "not-an-address" },
		"reply to": func(c *Config) { c.ReplyTo = "" },
		"webhook":  func(c *Config) { c.WebhookSecret = "" },
		"hash key": func(c *Config) { c.HashKey = "short" },
		"frontend": func(c *Config) { c.FrontendURL = "ftp://app.example.com" },
		"fragment": func(c *Config) { c.FrontendURL = "https://app.example.com/#x" },
	}
	for name, mutate := range cases {
		cfg := validConfig()
		mutate(&cfg)
		if err := cfg.Validate(); !errors.Is(err, ErrNotConfigured) {
			t.Fatalf("%s: err = %v, want ErrNotConfigured", name, err)
		}
	}
}

func TestFromEnv(t *testing.T) {
	cfg := validConfig()
	t.Setenv("MAIL_PROVIDER", cfg.Provider)
	t.Setenv("MAIL_API_KEY", cfg.APIKey)
	t.Setenv("MAIL_FROM", cfg.From)
	t.Setenv("MAIL_REPLY_TO", cfg.ReplyTo)
	t.Setenv("MAIL_WEBHOOK_SECRET", cfg.WebhookSecret)
	t.Setenv("MAIL_HASH_KEY", cfg.HashKey)
	t.Setenv("FRONTEND_URL", cfg.FrontendURL+"/")
	t.Setenv("MAIL_KILL_SWITCH", "true")
	got, err := FromEnv()
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if !got.KillSwitch || got.FrontendURL != cfg.FrontendURL {
		t.Fatalf("FromEnv = %+v", got)
	}
	if !KillSwitchFromEnv() {
		t.Fatal("kill switch must read true")
	}
	t.Setenv("MAIL_KILL_SWITCH", "maybe")
	if _, err := FromEnv(); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("invalid kill switch err = %v", err)
	}
	t.Setenv("MAIL_KILL_SWITCH", "")
	t.Setenv("MAIL_PROVIDER", "")
	if _, err := FromEnv(); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("missing provider err = %v", err)
	}
	if KillSwitchFromEnv() {
		t.Fatal("kill switch must read false")
	}
}

func setConfigEnv(t *testing.T, cfg Config) {
	t.Helper()
	t.Setenv("MAIL_PROVIDER", cfg.Provider)
	t.Setenv("MAIL_API_KEY", cfg.APIKey)
	t.Setenv("MAIL_FROM", cfg.From)
	t.Setenv("MAIL_REPLY_TO", cfg.ReplyTo)
	t.Setenv("MAIL_WEBHOOK_SECRET", cfg.WebhookSecret)
	t.Setenv("MAIL_HASH_KEY", cfg.HashKey)
	t.Setenv("MAIL_KILL_SWITCH", "")
	t.Setenv("FRONTEND_URL", cfg.FrontendURL)
}

func TestEnabledDerivedStates(t *testing.T) {
	// No configuration at all: the expected pre-configuration
	// state, closed and not partial.
	setConfigEnv(t, Config{})
	if Enabled() {
		t.Fatal("empty configuration must not enable mail")
	}
	if state := CurrentState(); state.Partial || len(state.Invalid) != 0 {
		t.Fatalf("empty state = %+v, want not partial, no invalid classes", state)
	}

	// A lone FRONTEND_URL serves other features and must not
	// read as a partial mail configuration, valid or not.
	setConfigEnv(t, Config{FrontendURL: "https://app.example.com"})
	if Enabled() || CurrentState().Partial {
		t.Fatalf("frontend-only state = %+v, want closed, not partial", CurrentState())
	}
	setConfigEnv(t, Config{FrontendURL: "not a url"})
	if Enabled() || CurrentState().Partial {
		t.Fatalf("invalid-frontend-only state = %+v, want closed, not partial", CurrentState())
	}

	// The kill switch alone is not a partial configuration.
	setConfigEnv(t, Config{})
	t.Setenv("MAIL_KILL_SWITCH", "1")
	if Enabled() || CurrentState().Partial {
		t.Fatalf("kill-switch-only state = %+v, want closed, not partial", CurrentState())
	}

	// One mail variable set: partial, and the invalid classes
	// name everything still missing.
	setConfigEnv(t, Config{Provider: "resend", FrontendURL: "https://app.example.com"})
	state := CurrentState()
	if Enabled() || !state.Partial {
		t.Fatalf("provider-only state = %+v, want closed and partial", state)
	}
	for _, class := range []string{
		"MAIL_API_KEY", "MAIL_FROM", "MAIL_REPLY_TO",
		"MAIL_WEBHOOK_SECRET", "MAIL_HASH_KEY",
	} {
		found := false
		for _, invalid := range state.Invalid {
			found = found || invalid == class
		}
		if !found {
			t.Fatalf("invalid classes %v miss %s", state.Invalid, class)
		}
	}

	// Complete and valid: enabled.
	setConfigEnv(t, validConfig())
	if !Enabled() {
		t.Fatalf("complete state = %+v, want enabled", CurrentState())
	}

	// Every mandatory class missing or invalid closes the
	// surface and reads as partial.
	cases := map[string]func(*Config){
		"MAIL_PROVIDER":       func(c *Config) { c.Provider = "unsupported" },
		"MAIL_API_KEY":        func(c *Config) { c.APIKey = "" },
		"MAIL_FROM":           func(c *Config) { c.From = "not-an-address" },
		"MAIL_REPLY_TO":       func(c *Config) { c.ReplyTo = "not-an-address" },
		"MAIL_WEBHOOK_SECRET": func(c *Config) { c.WebhookSecret = "" },
		"MAIL_HASH_KEY":       func(c *Config) { c.HashKey = "short" },
		"FRONTEND_URL":        func(c *Config) { c.FrontendURL = "" },
	}
	for class, mutate := range cases {
		cfg := validConfig()
		mutate(&cfg)
		setConfigEnv(t, cfg)
		state := CurrentState()
		if Enabled() || !state.Partial {
			t.Fatalf("%s state = %+v, want closed and partial", class, state)
		}
		found := false
		for _, invalid := range state.Invalid {
			found = found || invalid == class
		}
		if !found {
			t.Fatalf("%s invalid classes = %v", class, state.Invalid)
		}
	}

	// The kill switch never decides the enabled state, on or
	// invalid; an invalid value is reported on its own and
	// still fails FromEnv loud.
	setConfigEnv(t, validConfig())
	t.Setenv("MAIL_KILL_SWITCH", "1")
	if !Enabled() {
		t.Fatal("kill switch must not close the enabled state")
	}
	t.Setenv("MAIL_KILL_SWITCH", "maybe")
	if !Enabled() || !CurrentState().KillSwitchInvalid {
		t.Fatalf("invalid kill switch state = %+v, want enabled and flagged", CurrentState())
	}
	if _, err := FromEnv(); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("invalid kill switch FromEnv err = %v", err)
	}
}

func TestNewProviderSelection(t *testing.T) {
	provider, err := NewProvider(validConfig())
	if err != nil || provider == nil {
		t.Fatalf("NewProvider valid = %v, %v", provider, err)
	}
	cfg := validConfig()
	cfg.Provider = "unsupported"
	if _, err := NewProvider(cfg); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("NewProvider unsupported err = %v", err)
	}
}

func TestRenderAllLanguages(t *testing.T) {
	for _, language := range []string{"en", "it", "es", "fr", "de", "pt", "ru", "zh", "ja", "ko"} {
		for _, purpose := range []Purpose{PurposeVerify, PurposeReset} {
			subject, text, htmlBody := Render(purpose, language, "https://app.example.com/auth/verify#token=abc")
			if subject == "" || !strings.Contains(text, "#token=abc") {
				t.Fatalf("%s %s render missing link: %q %q", language, purpose, subject, text)
			}
			if !strings.Contains(htmlBody, `href="https://app.example.com/auth/verify#token=abc"`) {
				t.Fatalf("%s %s html missing link: %q", language, purpose, htmlBody)
			}
			expiry := "24"
			if purpose == PurposeReset {
				expiry = "60"
			}
			if !strings.Contains(text, expiry) {
				t.Fatalf("%s %s text missing expiry: %q", language, purpose, text)
			}
		}
	}
	// Unknown language falls back to English; profile names map.
	subject, _, _ := Render(PurposeVerify, "klingon", "https://app.example.com/x")
	if subject != templates["en"].verifySubject {
		t.Fatalf("fallback subject = %q", subject)
	}
	if NormalizeLanguage("italiano") != "it" || NormalizeLanguage("日本語") != "ja" ||
		NormalizeLanguage("") != "en" {
		t.Fatal("language normalization mismatch")
	}
}

func TestResendProvider(t *testing.T) {
	var gotAuth, gotIdempotency string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotIdempotency = r.Header.Get("Idempotency-Key")
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"mail-1"}`))
	}))
	defer server.Close()

	generic, err := NewProvider(validConfig())
	if err != nil {
		t.Fatal(err)
	}
	sender := generic.(*resendProvider)
	base, err := url.Parse(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	sender.client.BaseURL = base
	err = sender.Send(context.Background(), Message{
		To:             "user@example.com",
		Purpose:        PurposeVerify,
		Language:       "it",
		Link:           "https://app.example.com/auth/verify#token=abc",
		IdempotencyKey: "vigor-verify-1",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotAuth != "Bearer test-key" || gotIdempotency != "vigor-verify-1" {
		t.Fatalf("headers auth=%q idempotency=%q", gotAuth, gotIdempotency)
	}
	if gotBody["reply_to"] != "support@example.com" {
		t.Fatalf("reply_to = %v", gotBody["reply_to"])
	}
	tags, _ := gotBody["tags"].([]any)
	if len(tags) != 1 {
		t.Fatalf("tags = %v", gotBody["tags"])
	}

	// Provider error surfaces as an error, never a fake success.
	server2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"name":"validation_error","message":"bad"}`))
	}))
	defer server2.Close()
	base2, _ := url.Parse(server2.URL + "/")
	sender.client.BaseURL = base2
	if err := sender.Send(context.Background(), Message{
		To: "user@example.com", Purpose: PurposeReset, Language: "en",
		Link: "https://app.example.com/auth/reset#token=abc",
	}); err == nil {
		t.Fatal("provider error must surface")
	}
}

func signWebhook(secret, id, timestamp string, body []byte) string {
	key, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(fmt.Sprintf("%s.%s.%s", id, timestamp, body)))
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestVerifyAndParseWebhook(t *testing.T) {
	cfg := validConfig()
	body := []byte(`{"type":"email.bounced","data":{"to":["user@example.com"],"bounce":{"type":"Permanent","message":"nope"}}}`)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	provider, err := NewProvider(cfg)
	if err != nil {
		t.Fatal(err)
	}
	headers := map[string][]string{
		"Svix-Id":        {"msg-1"},
		"Svix-Timestamp": {timestamp},
		"Svix-Signature": {signWebhook(cfg.WebhookSecret, "msg-1", timestamp, body)},
	}
	if err := provider.VerifyWebhook(headers, body); err != nil {
		t.Fatalf("VerifyWebhook: %v", err)
	}
	headers["Svix-Signature"] = []string{"v1,invalid"}
	if err := provider.VerifyWebhook(headers, body); err == nil {
		t.Fatal("bad signature must fail")
	}
	event, err := provider.ParseWebhookEvent(body)
	if err != nil || event.Type != "email.bounced" ||
		event.BounceType != "Permanent" || len(event.Recipients) != 1 {
		t.Fatalf("ParseWebhookEvent = %+v, %v", event, err)
	}
	if _, err := provider.ParseWebhookEvent([]byte("not-json")); err == nil {
		t.Fatal("malformed event must fail")
	}
}
