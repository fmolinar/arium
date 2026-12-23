package user

import (
	"strings"
	"testing"
)

func TestMessages(t *testing.T) {
	u := &User{Name: `<script>alert(1)</script>`, Email: "a@example.com"}
	link := "https://goarium.com/verify-email?token=abc_-123"

	for _, msg := range []struct {
		name, subject string
		text, html    string
		to            string
	}{
		{"verify", "Confirm your arium email", verifyMessage(u, link).Text, verifyMessage(u, link).HTML, verifyMessage(u, link).To},
		{"reset", "Reset your arium password", resetMessage(u, link).Text, resetMessage(u, link).HTML, resetMessage(u, link).To},
	} {
		if msg.to != u.Email {
			t.Errorf("%s: to = %q", msg.name, msg.to)
		}
		if !strings.Contains(msg.text, link) || !strings.Contains(msg.html, link) {
			t.Errorf("%s: link missing", msg.name)
		}
		if strings.Contains(msg.html, "<script>") {
			t.Errorf("%s: name not escaped in HTML", msg.name)
		}
	}
}

func TestHashToken(t *testing.T) {
	if hashToken("a") == hashToken("b") || len(hashToken("a")) != 64 {
		t.Error("hashToken should be a 64-char hex SHA-256")
	}
}
