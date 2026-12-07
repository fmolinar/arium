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
