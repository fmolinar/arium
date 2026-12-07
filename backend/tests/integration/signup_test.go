//go:build integration

package integration

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fmolinar/arium/backend/internal/email"
	"github.com/fmolinar/arium/backend/internal/turnstile"
)

// mailbox is an email.Sender that keeps messages for tests to read.
type mailboxSender struct {
	mu       sync.Mutex
	messages []email.Message
}

func newMailbox() *mailboxSender { return &mailboxSender{} }

func (m *mailboxSender) Send(_ context.Context, msg email.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages = append(m.messages, msg)
	return nil
}

// count returns how many messages to has received.
func (m *mailboxSender) count(to string) int {
	m.mu.Lock()
	defer m.mu.Unlock()

	n := 0
	for _, msg := range m.messages {
		if msg.To == to {
			n++
		}
	}
	return n
}

var linkToken = regexp.MustCompile(`\?token=([A-Za-z0-9_-]+)`)

// waitForLink waits for the nth (1-based) email to `to` whose subject
// contains subject, and returns the token in its link. Mail is sent after
// the response, so it can arrive a moment later.
func (m *mailboxSender) waitForLink(t *testing.T, to, subject string, nth int) string {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		seen := 0
		for _, msg := range m.messages {
			if msg.To == to && strings.Contains(msg.Subject, subject) {
				if seen++; seen == nth {
					m.mu.Unlock()
					match := linkToken.FindStringSubmatch(msg.Text)
					if match == nil {
						t.Fatalf("no link in %q", msg.Text)
					}
					return match[1]
				}
			}
		}
		m.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}

	t.Fatalf("no email #%d to %s about %q", nth, to, subject)
	return ""
}

type fakeTurnstile struct{}

func (fakeTurnstile) Verify(_ context.Context, token, _, _ string) error {
	if token == "bot" {
		return turnstile.ErrFailed
	}
	return nil
}

func TestSignupVerification(t *testing.T) {
	addr := uniqueEmail(t)

	resp := request(t, http.MethodPost, "/api/v1/users/register", "", map[string]string{
		"name": "Bot", "email": addr, "password": "correct horse", "turnstileToken": "bot",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("register as a bot: status %d, want 400", resp.StatusCode)
	}

	resp = request(t, http.MethodPost, "/api/v1/users/register", "", map[string]string{
		"name": "Vera", "email": addr, "password": "correct horse", "turnstileToken": "ok",
	})
	if resp.StatusCode != http.StatusCreated {
		resp.Body.Close()
		t.Fatalf("register: status %d", resp.StatusCode)
	}
	auth := decodeJSON[authResponse](t, resp)
	if auth.User.EmailVerified {
		t.Fatal("new account is already verified")
	}

	first := mailbox.waitForLink(t, addr, "Confirm", 1)

	// Asking again replaces the first link.
	resp = request(t, http.MethodPost, "/api/v1/users/me/verification", auth.Token, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("resend: status %d, want 202", resp.StatusCode)
	}
	second := mailbox.waitForLink(t, addr, "Confirm", 2)

	resp = request(t, http.MethodPost, "/api/v1/users/verify-email", "", map[string]string{"token": first})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("superseded link: status %d, want 400", resp.StatusCode)
	}

	resp = request(t, http.MethodPost, "/api/v1/users/verify-email", "", map[string]string{"token": second})
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("verify: status %d", resp.StatusCode)
	}
	if u := decodeJSON[userDTO](t, resp); !u.EmailVerified {
		t.Fatalf("after verify: %+v", u)
	}

	// Links work once.
	resp = request(t, http.MethodPost, "/api/v1/users/verify-email", "", map[string]string{"token": second})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("reused link: status %d, want 400", resp.StatusCode)
	}

	resp = request(t, http.MethodPost, "/api/v1/users/me/verification", auth.Token, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("resend when verified: status %d, want 409", resp.StatusCode)
	}
}

func TestPasswordReset(t *testing.T) {
	addr := uniqueEmail(t)

	resp := request(t, http.MethodPost, "/api/v1/users/register", "", map[string]string{
		"name": "Rhea", "email": addr, "password": "old password", "turnstileToken": "ok",
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register: status %d", resp.StatusCode)
	}

	// Unknown addresses get the same answer and no email.
	stranger := uniqueEmail(t)
	resp = request(t, http.MethodPost, "/api/v1/users/forgot-password", "", map[string]string{"email": stranger, "turnstileToken": "ok"})
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("forgot for unknown address: status %d, want 202", resp.StatusCode)
	}

	resp = request(t, http.MethodPost, "/api/v1/users/forgot-password", "", map[string]string{"email": " " + strings.ToUpper(addr), "turnstileToken": "ok"})
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("forgot: status %d, want 202", resp.StatusCode)
	}
	token := mailbox.waitForLink(t, addr, "Reset", 1)
	if n := mailbox.count(stranger); n != 0 {
		t.Fatalf("unknown address got %d emails", n)
	}

	resp = request(t, http.MethodPost, "/api/v1/users/reset-password", "", map[string]string{"token": token, "password": "short"})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("short password: status %d, want 400", resp.StatusCode)
	}

	resp = request(t, http.MethodPost, "/api/v1/users/reset-password", "", map[string]string{"token": token, "password": "new password"})
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("reset: status %d", resp.StatusCode)
	}
	if auth := decodeJSON[authResponse](t, resp); auth.Token == "" || !auth.User.EmailVerified {
		t.Fatalf("reset response = %+v; want a token and a verified email", auth)
	}

	resp = request(t, http.MethodPost, "/api/v1/users/reset-password", "", map[string]string{"token": token, "password": "another one"})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("reused reset link: status %d, want 400", resp.StatusCode)
	}

	for password, want := range map[string]int{"old password": http.StatusUnauthorized, "new password": http.StatusOK} {
		resp = request(t, http.MethodPost, "/api/v1/users/login", "", map[string]string{"email": addr, "password": password})
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("login with %q: status %d, want %d", password, resp.StatusCode, want)
		}
	}
}
