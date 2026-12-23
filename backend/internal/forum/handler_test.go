package forum

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/middleware"
)

// These requests are all turned away before reaching the service, so the
// handler runs without a database.
func TestRoutesRejectBeforeService(t *testing.T) {
	cfg := config.Config{JWTSecret: "test-secret"}
	router := Routes(NewHandler(nil), cfg)

	user, err := middleware.NewToken(cfg, "u1", "user")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		method, path, token, body string
		want                      int
	}{
		{http.MethodGet, "/threads?category=frontend", "", "", http.StatusBadRequest},
		{http.MethodGet, "/threads?sort=hot", "", "", http.StatusBadRequest},
		{http.MethodGet, "/threads?limit=0", "", "", http.StatusBadRequest},
		{http.MethodGet, "/threads?sort=top&cursor=" + EncodeCursor(Cursor{Sort: SortNew}), "", "", http.StatusBadRequest},
		{http.MethodGet, "/threads/not-an-id/replies", "", "", http.StatusNotFound},
		{http.MethodPost, "/threads", "", `{"category":"sre","title":"A title","body":"x"}`, http.StatusUnauthorized},
		{http.MethodPost, "/threads", user, `{"category":"sre","title":"Hi","body":"x"}`, http.StatusBadRequest},
		{http.MethodPost, "/threads", user, `not json`, http.StatusBadRequest},
		{http.MethodPost, "/threads/abc/replies", user, `{"body":"   "}`, http.StatusBadRequest},
		{http.MethodPut, "/threads/abc/vote", "", "", http.StatusUnauthorized},
		{http.MethodPatch, "/threads/abc/moderation", user, `{"locked":true}`, http.StatusForbidden},
		{http.MethodPost, "/threads", user, `{"category":"sre","title":"A title","body":"` + strings.Repeat("a", maxBodyBytes) + `"}`, http.StatusBadRequest},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		if tc.token != "" {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != tc.want {
			t.Errorf("%s %s: status = %d, want %d (%s)", tc.method, tc.path, rec.Code, tc.want, rec.Body)
		}
	}
}
