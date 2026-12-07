package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fmolinar/arium/backend/internal/config"
)

func TestRequireRole(t *testing.T) {
	cfg := config.Config{JWTSecret: "test-secret"}
	h := Auth(cfg)(RequireRole(RoleAdmin)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})))

	for role, want := range map[string]int{RoleAdmin: http.StatusOK, "user": http.StatusForbidden} {
		token, err := NewToken(cfg, "u1", role)
		if err != nil {
			t.Fatal(err)
		}

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != want {
			t.Errorf("role %q: status = %d, want %d", role, rec.Code, want)
		}
	}
}

func TestOptionalAuth(t *testing.T) {
	cfg := config.Config{JWTSecret: "test-secret"}

	var gotID string
	h := OptionalAuth(cfg)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotID, _ = UserID(r.Context())
	}))

	valid, err := NewToken(cfg, "u1", "user")
	if err != nil {
		t.Fatal(err)
	}
	forged, err := NewToken(config.Config{JWTSecret: "other-secret"}, "u2", RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		header string
		wantID string
	}{
		"no header":     {"", ""},
		"valid token":   {"Bearer " + valid, "u1"},
		"wrong secret":  {"Bearer " + forged, ""},
		"garbage token": {"Bearer nope", ""},
	} {
		gotID = "unset"

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", name, rec.Code)
		}
		if gotID != tc.wantID {
			t.Errorf("%s: user ID = %q, want %q", name, gotID, tc.wantID)
		}
	}
}
