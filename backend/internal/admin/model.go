package admin

import "time"

// Overview is what the admin page shows. A tool is nil when the API isn't
// configured to reach it.
type Overview struct {
	Grafana    *GrafanaOverview    `json:"grafana,omitempty"`
	Prometheus *PrometheusOverview `json:"prometheus,omitempty"`
}

// GrafanaOverview lists the dashboards. URL and each dashboard's URL are
// public links (empty without GRAFANA_PUBLIC_URL). Error is set, and
// Dashboards empty, when Grafana couldn't be queried.
type GrafanaOverview struct {
	URL        string      `json:"url,omitempty"`
	Dashboards []Dashboard `json:"dashboards"`
	Error      string      `json:"error,omitempty"`
}

type Dashboard struct {
	UID    string   `json:"uid"`
	Title  string   `json:"title"`
	URL    string   `json:"url,omitempty"`
	Folder string   `json:"folder"`
	Tags   []string `json:"tags"`
}

// PrometheusOverview lists the active scrape targets, like GrafanaOverview.
type PrometheusOverview struct {
	URL     string   `json:"url,omitempty"`
	Targets []Target `json:"targets"`
	Error   string   `json:"error,omitempty"`
}

type Target struct {
	Job        string    `json:"job"`
	Instance   string    `json:"instance"`
	Health     string    `json:"health"`
	LastScrape time.Time `json:"lastScrape"`
	LastError  string    `json:"lastError,omitempty"`
}
