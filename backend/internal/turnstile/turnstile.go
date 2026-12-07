// Package turnstile verifies Cloudflare Turnstile answers on the server.
// See https://developers.cloudflare.com/turnstile/get-started/server-side-validation/.
package turnstile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const siteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// ErrFailed means the answer was missing, wrong, expired or already used.
var ErrFailed = errors.New("turnstile check failed")

// Verifier checks a Turnstile answer from the browser. action is the name
// the form's widget was rendered with (e.g. "signup"); an answer solved for
// another form is rejected.
type Verifier interface {
	Verify(ctx context.Context, token, remoteIP, action string) error
}

// New returns a Verifier for secret that accepts answers solved on one of
// hostnames, or one that accepts everything when secret is empty (Turnstile
// off).
func New(secret string, hostnames []string) Verifier {
	if secret == "" {
		return disabled{}
	}

	return &Client{
		Secret:    secret,
		Hostnames: hostnames,
		Endpoint:  siteverifyURL,
		HTTP:      &http.Client{Timeout: 10 * time.Second},
	}
}

type disabled struct{}

func (disabled) Verify(context.Context, string, string, string) error { return nil }

// Client calls Cloudflare's siteverify endpoint.
type Client struct {
	Secret string
	// Hostnames are the sites answers may come from. Cloudflare reports the
	// page's hostname, so a widget's site key reused elsewhere doesn't pass.
	Hostnames []string
	Endpoint  string
	HTTP      *http.Client
}

type siteverifyResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
	Hostname   string   `json:"hostname"`
	Action     string   `json:"action"`
}

// Verify returns nil when Cloudflare accepts token for action on one of the
// allowed hostnames, ErrFailed when it doesn't, and another error when
// Cloudflare can't be asked.
func (c *Client) Verify(ctx context.Context, token, remoteIP, action string) error {
	if token == "" || len(token) > 2048 {
		return ErrFailed
	}

	form := url.Values{"secret": {c.Secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("turnstile siteverify: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("turnstile siteverify: status %d", resp.StatusCode)
	}

	var result siteverifyResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("turnstile siteverify: %w", err)
	}
	if !result.Success {
		return fmt.Errorf("%w: %s", ErrFailed, strings.Join(result.ErrorCodes, ","))
	}
	if result.Action != action {
		return fmt.Errorf("%w: action %q, want %q", ErrFailed, result.Action, action)
	}
	if !slices.Contains(c.Hostnames, result.Hostname) {
		return fmt.Errorf("%w: hostname %q not allowed", ErrFailed, result.Hostname)
	}

	return nil
}
