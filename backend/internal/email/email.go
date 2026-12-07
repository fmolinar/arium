// Package email sends account email: through Resend in production, or to the
// log when no API key is configured.
package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

const resendURL = "https://api.resend.com/emails"

type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// New returns a Resend sender for apiKey, or a LogSender when it's empty.
func New(apiKey, from string) Sender {
	if apiKey == "" {
		return LogSender{}
	}

	return &Resend{
		APIKey:   apiKey,
		From:     from,
		Endpoint: resendURL,
		HTTP:     &http.Client{Timeout: 15 * time.Second},
	}
}

// LogSender logs each message instead of sending it, so links can be
// followed in local development. Never use it where logs are shared: the
// messages hold one-time links.
type LogSender struct{}

func (LogSender) Send(ctx context.Context, msg Message) error {
	slog.WarnContext(ctx, "email not sent: RESEND_API_KEY is unset", "to", msg.To, "subject", msg.Subject, "text", msg.Text)
	return nil
}

// Resend sends through https://resend.com/docs/api-reference/emails/send-email.
type Resend struct {
	APIKey   string
	From     string
	Endpoint string
	HTTP     *http.Client
}

type resendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	HTML    string   `json:"html,omitempty"`
}

func (r *Resend) Send(ctx context.Context, msg Message) error {
	body, err := json.Marshal(resendRequest{
		From:    r.From,
		To:      []string{msg.To},
		Subject: msg.Subject,
		Text:    msg.Text,
		HTML:    msg.HTML,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("resend: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("resend: status %d: %s", resp.StatusCode, bytes.TrimSpace(detail))
	}

	return nil
}
