package email

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResendSend(t *testing.T) {
	var got resendRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer re_test" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if got.Subject == "fail" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"message":"invalid from"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"abc"}`))
	}))
	defer srv.Close()

	r := &Resend{APIKey: "re_test", From: "arium <no-reply@example.com>", Endpoint: srv.URL, HTTP: srv.Client()}

	if err := r.Send(context.Background(), Message{To: "a@example.com", Subject: "Hi", Text: "hello"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got.From != "arium <no-reply@example.com>" || len(got.To) != 1 || got.To[0] != "a@example.com" || got.Text != "hello" {
		t.Errorf("request = %+v", got)
	}

	err := r.Send(context.Background(), Message{To: "a@example.com", Subject: "fail", Text: "x"})
	if err == nil || !strings.Contains(err.Error(), "invalid from") {
		t.Errorf("rejected send: err = %v", err)
	}
}
