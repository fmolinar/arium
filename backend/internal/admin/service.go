package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/fmolinar/arium/backend/internal/config"
)

const (
	queryTimeout = 5 * time.Second
	// Search results and target lists are small; cap them anyway.
	maxResponseBytes = 4 << 20
)

// Service reads dashboards and scrape targets from Grafana and Prometheus
// over the internal network. Admins' browsers open the tools themselves at
// their public URLs, behind Cloudflare Access; the API never proxies them.
type Service struct {
	cfg    config.Config
	client *http.Client
}

// NewService fails if a configured URL isn't an absolute http(s) URL.
func NewService(cfg config.Config) (*Service, error) {
	for name, raw := range map[string]string{
		"GRAFANA_URL":           cfg.GrafanaURL,
		"PROMETHEUS_URL":        cfg.PrometheusURL,
		"GRAFANA_PUBLIC_URL":    cfg.GrafanaPublicURL,
		"PROMETHEUS_PUBLIC_URL": cfg.PrometheusPublicURL,
	} {
		if raw == "" {
			continue
		}
		if u, err := url.Parse(raw); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("%s=%q is not an absolute http(s) URL", name, raw)
		}
	}

	return &Service{cfg: cfg, client: &http.Client{Timeout: queryTimeout}}, nil
}

// Overview queries both tools concurrently. A tool that fails is reported in
// its Error field rather than failing the whole overview.
func (s *Service) Overview(ctx context.Context) Overview {
	var (
		out Overview
		wg  sync.WaitGroup
	)

	if s.cfg.GrafanaURL != "" {
		out.Grafana = &GrafanaOverview{URL: s.cfg.GrafanaPublicURL, Dashboards: []Dashboard{}}
		wg.Go(func() {
			dashboards, err := s.dashboards(ctx)
			if err != nil {
				slog.WarnContext(ctx, "admin overview: query Grafana", "error", err)
				out.Grafana.Error = "Grafana is unreachable"
				return
			}
			out.Grafana.Dashboards = dashboards
		})
	}

	if s.cfg.PrometheusURL != "" {
		out.Prometheus = &PrometheusOverview{URL: s.cfg.PrometheusPublicURL, Targets: []Target{}}
		wg.Go(func() {
			targets, err := s.targets(ctx)
			if err != nil {
				slog.WarnContext(ctx, "admin overview: query Prometheus", "error", err)
				out.Prometheus.Error = "Prometheus is unreachable"
				return
			}
			out.Prometheus.Targets = targets
		})
	}

	wg.Wait()

	return out
}

func (s *Service) dashboards(ctx context.Context) ([]Dashboard, error) {
	// Grafana lets anonymous viewers search (see compose.yaml).
	var hits []struct {
		UID         string   `json:"uid"`
		Title       string   `json:"title"`
		URL         string   `json:"url"`
		FolderTitle string   `json:"folderTitle"`
		Tags        []string `json:"tags"`
	}
	if err := s.get(ctx, s.cfg.GrafanaURL, "/api/search?type=dash-db", &hits); err != nil {
		return nil, err
	}

	dashboards := make([]Dashboard, 0, len(hits))
	for _, h := range hits {
		d := Dashboard{UID: h.UID, Title: h.Title, Folder: h.FolderTitle, Tags: h.Tags}
		if d.Folder == "" {
			d.Folder = "General"
		}
		if d.Tags == nil {
			d.Tags = []string{}
		}
		if s.cfg.GrafanaPublicURL != "" && strings.HasPrefix(h.URL, "/") {
			d.URL = strings.TrimRight(s.cfg.GrafanaPublicURL, "/") + h.URL
		}
		dashboards = append(dashboards, d)
	}

	return dashboards, nil
}

func (s *Service) targets(ctx context.Context) ([]Target, error) {
	var body struct {
		Data struct {
			ActiveTargets []struct {
				Labels     map[string]string `json:"labels"`
				ScrapePool string            `json:"scrapePool"`
				Health     string            `json:"health"`
				LastScrape time.Time         `json:"lastScrape"`
				LastError  string            `json:"lastError"`
			} `json:"activeTargets"`
		} `json:"data"`
	}
	if err := s.get(ctx, s.cfg.PrometheusURL, "/api/v1/targets?state=active", &body); err != nil {
		return nil, err
	}

	targets := make([]Target, 0, len(body.Data.ActiveTargets))
	for _, t := range body.Data.ActiveTargets {
		job := t.Labels["job"]
		if job == "" {
			job = t.ScrapePool
		}
		targets = append(targets, Target{
			Job:        job,
			Instance:   t.Labels["instance"],
			Health:     t.Health,
			LastScrape: t.LastScrape,
			LastError:  t.LastError,
		})
	}

	return targets, nil
}

func (s *Service) get(ctx context.Context, base, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", req.URL.Path, res.StatusCode)
	}

	return json.NewDecoder(io.LimitReader(res.Body, maxResponseBytes)).Decode(out)
}
