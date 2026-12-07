package turnstile

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("secret") != "s3cret" || r.Form.Get("remoteip") != "203.0.113.5" {
			t.Errorf("form = %v", r.Form)
		}
		switch r.Form.Get("response") {
		case "good":
			_, _ = w.Write([]byte(`{"success":true,"hostname":"goarium.com","action":"signup"}`))
			return
		case "elsewhere":
			_, _ = w.Write([]byte(`{"success":true,"hostname":"evil.example","action":"signup"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
	}))
	defer srv.Close()

	c := &Client{Secret: "s3cret", Hostnames: []string{"goarium.com"}, Endpoint: srv.URL, HTTP: srv.Client()}
	ctx := context.Background()

	if err := c.Verify(ctx, "good", "203.0.113.5", "signup"); err != nil {
		t.Errorf("good token: %v", err)
	}
	for name, tc := range map[string]struct{ token, action string }{
		"rejected token":      {"bad", "signup"},
		"empty token":         {"", "signup"},
		"other form's answer": {"good", "password_reset"},
		"other site":          {"elsewhere", "signup"},
	} {
		if err := c.Verify(ctx, tc.token, "203.0.113.5", tc.action); !errors.Is(err, ErrFailed) {
			t.Errorf("%s: err = %v, want ErrFailed", name, err)
		}
	}

	down := &Client{Secret: "s3cret", Endpoint: "http://127.0.0.1:1", HTTP: srv.Client()}
	if err := down.Verify(ctx, "good", "", "signup"); err == nil || errors.Is(err, ErrFailed) {
		t.Errorf("unreachable: err = %v, want a transport error", err)
	}

	if err := New("", nil).Verify(ctx, "", "", "signup"); err != nil {
		t.Errorf("disabled verifier: %v", err)
	}
}
