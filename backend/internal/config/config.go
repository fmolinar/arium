package config

import (
	"log/slog"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	Address       string
	FrontendURL   string
	MongoURI      string
	MongoDatabase string
	JWTSecret     string

	// MetricsAddress is where Prometheus metrics are served at /metrics,
	// separately from the API. Empty disables the listener.
	MetricsAddress string

	// GrafanaURL and PrometheusURL are where the API queries Grafana and
	// Prometheus for the admin overview, e.g. http://grafana:3000 on the
	// compose network. Empty leaves that tool out of the overview.
	GrafanaURL    string
	PrometheusURL string

	// GrafanaPublicURL and PrometheusPublicURL are where admins' browsers
	// open them, e.g. https://grafana.example.com behind Cloudflare Access.
	// Empty means the overview has no links.
	GrafanaPublicURL    string
	PrometheusPublicURL string

	// TurnstileSiteKey and TurnstileSecretKey enable Cloudflare Turnstile on
	// sign-up and password reset. The site key is public (the frontend reads
	// it from GET /api/v1/users/config); the secret verifies answers. Both
	// empty turns the check off, for local development.
	TurnstileSiteKey   string
	TurnstileSecretKey string
	turnstileHostnames string // see TurnstileHostnames

	// ResendAPIKey sends account email (verification, password reset)
	// through Resend, from EmailFrom. Empty logs each email instead of
	// sending it, for local development. Links in emails point at FrontendURL.
	ResendAPIKey string
	EmailFrom    string
}

func Load() Config {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		slog.Error("JWT_SECRET environment variable is required")
		os.Exit(1)
	}

	return Config{
		Address:       getEnv("ADDRESS", ":8080"),
		FrontendURL:   getEnv("FRONTEND_URL", "http://localhost:3000"),
		MongoURI:      getEnv("MONGO_URI", "mongodb://localhost:27017/arium"),
		MongoDatabase: getEnv("MONGO_DB", "arium"),
		JWTSecret:     jwtSecret,

		MetricsAddress: os.Getenv("METRICS_ADDRESS"),

		GrafanaURL:    os.Getenv("GRAFANA_URL"),
		PrometheusURL: os.Getenv("PROMETHEUS_URL"),

		GrafanaPublicURL:    os.Getenv("GRAFANA_PUBLIC_URL"),
		PrometheusPublicURL: os.Getenv("PROMETHEUS_PUBLIC_URL"),

		TurnstileSiteKey:   os.Getenv("TURNSTILE_SITE_KEY"),
		TurnstileSecretKey: os.Getenv("TURNSTILE_SECRET_KEY"),
		turnstileHostnames: os.Getenv("TURNSTILE_HOSTNAMES"),

		ResendAPIKey: os.Getenv("RESEND_API_KEY"),
		EmailFrom:    getEnv("EMAIL_FROM", "arium <no-reply@goarium.com>"),
	}
}

// TurnstileHostnames are the sites Turnstile answers may come from:
// TURNSTILE_HOSTNAMES (comma-separated) if set, else FRONTEND_URL's host. In
// production that's goarium.com alone, so localhost answers don't count.
func (c Config) TurnstileHostnames() []string {
	var hosts []string
	for _, h := range strings.Split(c.turnstileHostnames, ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	if len(hosts) > 0 {
		return hosts
	}

	if u, err := url.Parse(c.FrontendURL); err == nil && u.Hostname() != "" {
		return []string{u.Hostname()}
	}

	return nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}
