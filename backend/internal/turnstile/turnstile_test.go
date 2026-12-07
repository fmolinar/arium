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
		if r.Form.Get("response") == "good" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
	}))
	defer srv.Close()

	c := &Client{Secret: "s3cret", Endpoint: srv.URL, HTTP: srv.Client()}

	if err := c.Verify(context.Background(), "good", "203.0.113.5"); err != nil {
		t.Errorf("good token: %v", err)
	}
	if err := c.Verify(context.Background(), "bad", "203.0.113.5"); !errors.Is(err, ErrFailed) {
		t.Errorf("bad token: err = %v, want ErrFailed", err)
	}
	if err := c.Verify(context.Background(), "", "203.0.113.5"); !errors.Is(err, ErrFailed) {
		t.Errorf("empty token: err = %v, want ErrFailed", err)
	}

	down := &Client{Secret: "s3cret", Endpoint: "http://127.0.0.1:1", HTTP: srv.Client()}
	if err := down.Verify(context.Background(), "good", ""); err == nil || errors.Is(err, ErrFailed) {
		t.Errorf("unreachable: err = %v, want a transport error", err)
	}

	if err := New("").Verify(context.Background(), "", ""); err != nil {
		t.Errorf("disabled verifier: %v", err)
	}
}
