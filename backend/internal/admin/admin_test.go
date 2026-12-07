package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/fmolinar/arium/backend/internal/config"
	"github.com/fmolinar/arium/backend/internal/middleware"
	"github.com/fmolinar/arium/backend/internal/user"
)

type fakeProfiles map[string]*user.User

func (f fakeProfiles) Profile(_ context.Context, id string) (*user.User, error) {
	if u, ok := f[id]; ok {
		return u, nil
	}

	return nil, user.ErrNotFound
}

func fakeGrafana(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/search" || r.URL.Query().Get("type") != "dash-db" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`[
			{"uid":"api","title":"Arium API","url":"/d/api/arium-api","folderTitle":"Arium","tags":["api"]},
			{"uid":"x","title":"Loose","url":"/d/x/loose"}
		]`))
	}))
	t.Cleanup(srv.Close)

	return srv
}

func fakePrometheus(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/targets" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"status":"success","data":{"activeTargets":[
			{"labels":{"job":"api","instance":"backend:9464"},"scrapePool":"api","health":"up","lastScrape":"2026-11-24T10:00:00Z","lastError":""},
			{"labels":{"instance":"collector:9464"},"scrapePool":"collector","health":"down","lastScrape":"2026-11-24T10:00:00Z","lastError":"connection refused"}
		]}}`))
	}))
	t.Cleanup(srv.Close)

	return srv
}

func TestNewServiceRejectsBadURLs(t *testing.T) {
	for _, cfg := range []config.Config{
		{GrafanaURL: "grafana:3000"},
		{PrometheusURL: "ftp://prometheus"},
		{GrafanaPublicURL: "/grafana"},
	} {
		if _, err := NewService(cfg); err == nil {
			t.Errorf("NewService(%+v) succeeded, want error", cfg)
		}
	}
}

func TestOverview(t *testing.T) {
	svc, err := NewService(config.Config{
		GrafanaURL:          fakeGrafana(t).URL,
		PrometheusURL:       fakePrometheus(t).URL,
		GrafanaPublicURL:    "https://grafana.example.com/",
		PrometheusPublicURL: "https://prometheus.example.com",
	})
	if err != nil {
		t.Fatal(err)
	}

	got := svc.Overview(context.Background())

	if got.Grafana == nil || got.Grafana.Error != "" || len(got.Grafana.Dashboards) != 2 {
		t.Fatalf("grafana = %+v", got.Grafana)
	}
	if d := got.Grafana.Dashboards[0]; d.URL != "https://grafana.example.com/d/api/arium-api" || d.Folder != "Arium" {
		t.Errorf("dashboard = %+v", d)
	}
	if d := got.Grafana.Dashboards[1]; d.Folder != "General" || d.Tags == nil {
		t.Errorf("dashboard without folder or tags = %+v", d)
	}

	if got.Prometheus == nil || got.Prometheus.URL != "https://prometheus.example.com" || len(got.Prometheus.Targets) != 2 {
		t.Fatalf("prometheus = %+v", got.Prometheus)
	}
	if tg := got.Prometheus.Targets[1]; tg.Job != "collector" || tg.Health != "down" || tg.LastError != "connection refused" {
		t.Errorf("target falls back to the scrape pool for its job: %+v", tg)
	}
}

func TestOverviewReportsUnreachableTools(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()

	svc, err := NewService(config.Config{GrafanaURL: down.URL})
	if err != nil {
		t.Fatal(err)
	}

	got := svc.Overview(context.Background())
	if got.Grafana == nil || got.Grafana.Error == "" || got.Grafana.Dashboards == nil {
		t.Errorf("grafana = %+v, want an error and an empty list", got.Grafana)
	}
	if got.Prometheus != nil {
		t.Errorf("unconfigured prometheus = %+v, want nil", got.Prometheus)
	}
}

func TestOverviewHandlerChecksStoredRole(t *testing.T) {
	cfg := config.Config{JWTSecret: "s"}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}

	adminID, demotedID := bson.NewObjectID().Hex(), bson.NewObjectID().Hex()
	h := NewHandler(svc, fakeProfiles{
		adminID:   {Role: user.RoleAdmin},
		demotedID: {Role: user.RoleUser},
	})

	router := chi.NewRouter()
	router.Mount("/api/v1/admin", Routes(h, cfg))

	for _, tc := range []struct {
		name, id, role string
		want           int
	}{
		{"admin", adminID, user.RoleAdmin, http.StatusOK},
		{"demoted admin with an old token", demotedID, user.RoleAdmin, http.StatusForbidden},
		{"user", adminID, user.RoleUser, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, _ := middleware.NewToken(cfg, tc.id, tc.role)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/overview", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if tc.want == http.StatusOK {
				var body map[string]any
				if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || len(body) != 0 {
					t.Errorf("body = %v (%v), want {} with nothing configured", body, err)
				}
			}
		})
	}
}
