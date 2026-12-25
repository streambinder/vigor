package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/resend/resend-go/v4"
)

// providerResend is the MAIL_PROVIDER selector value for the
// one provider implementation this package carries today.
const providerResend = "resend"

// resendProvider sends through the Resend HTTPS API and
// verifies its signed webhook events. It is the only
// provider-specific code in the backend.
type resendProvider struct {
	cfg    Config
	client *resend.Client
}

// newResendProvider builds the Resend provider.
func newResendProvider(cfg Config) *resendProvider {
	httpClient := &http.Client{Timeout: 15 * time.Second}
	return &resendProvider{cfg: cfg, client: resend.NewCustomClient(httpClient, cfg.APIKey)}
}

// Send delivers one fixed-template mail. The purpose tag routes
// provider webhook events; no address rides in a tag.
func (p *resendProvider) Send(ctx context.Context, msg Message) error {
	subject, text, htmlBody := Render(msg.Purpose, msg.Language, msg.Link)
	_, err := p.client.Emails.SendWithOptions(ctx, &resend.SendEmailRequest{
		From:    p.cfg.From,
		To:      []string{msg.To},
		ReplyTo: p.cfg.ReplyTo,
		Subject: subject,
		Text:    text,
		Html:    htmlBody,
		Tags:    []resend.Tag{{Name: "purpose", Value: string(msg.Purpose)}},
	}, &resend.SendEmailOptions{IdempotencyKey: msg.IdempotencyKey})
	if err != nil {
		return fmt.Errorf("mail provider send: %w", err)
	}
	return nil
}

// VerifyWebhook checks the provider signature over the raw
// body. The signature headers are provider-specific and stay
// inside this file.
func (p *resendProvider) VerifyWebhook(headers map[string][]string, body []byte) error {
	client := resend.NewClient(p.cfg.APIKey)
	return client.Webhooks.Verify(&resend.VerifyWebhookOptions{
		Payload: string(body),
		Headers: resend.WebhookHeaders{
			Id:        headerValue(headers, "svix-id"),
			Timestamp: headerValue(headers, "svix-timestamp"),
			Signature: headerValue(headers, "svix-signature"),
		},
		WebhookSecret: p.cfg.WebhookSecret,
	})
}

// ParseWebhookEvent reads a verified provider event body.
func (p *resendProvider) ParseWebhookEvent(body []byte) (WebhookEvent, error) {
	var raw struct {
		Type string `json:"type"`
		Data struct {
			To     []string `json:"to"`
			Bounce struct {
				Type string `json:"type"`
			} `json:"bounce"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return WebhookEvent{}, err
	}
	return WebhookEvent{
		Type:       raw.Type,
		Recipients: raw.Data.To,
		BounceType: raw.Data.Bounce.Type,
	}, nil
}

// headerValue reads one header case-insensitively.
func headerValue(headers map[string][]string, name string) string {
	for key, values := range headers {
		if strings.EqualFold(key, name) && len(values) > 0 {
			return values[0]
		}
	}
	return ""
}
