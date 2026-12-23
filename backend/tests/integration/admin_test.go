//go:build integration

package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/fmolinar/arium/backend/internal/user"
)

func TestAdminOverviewFlow(t *testing.T) {
	email := uniqueEmail(t)
	password := "hunter22"

	// Registration never makes an admin, so a plain user is turned away.
	registerResp := request(t, http.MethodPost, "/api/v1/users/register", "", map[string]string{
		"name": "Plain", "email": email, "password": password,
	})
	if registerResp.StatusCode != http.StatusCreated {
		t.Fatalf("register: expected 201, got %d", registerResp.StatusCode)
	}
	plain := decodeJSON[authResponse](t, registerResp)

	resp := request(t, http.MethodGet, "/api/v1/admin/overview", plain.Token, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("user overview: expected 403, got %d", resp.StatusCode)
	}

	// The admin CLI promotes the existing account; its password is untouched.
	created, err := userService.EnsureAdmin(context.Background(), user.RegisterRequest{Email: email})
	if err != nil || created {
		t.Fatalf("EnsureAdmin: created = %v, err = %v; want a promotion", created, err)
	}

	// The old token still says "user", so it's still refused.
	resp = request(t, http.MethodGet, "/api/v1/admin/overview", plain.Token, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("stale token: expected 403, got %d", resp.StatusCode)
	}

	loginResp := request(t, http.MethodPost, "/api/v1/users/login", "", map[string]string{
		"email": email, "password": password,
	})
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login: expected 200, got %d", loginResp.StatusCode)
	}
	admin := decodeJSON[authResponse](t, loginResp)
	if admin.User.Role != "admin" {
		t.Fatalf("login: expected role admin, got %q", admin.User.Role)
	}

	// The test server has no Grafana or Prometheus configured, so both are left out.
	resp = request(t, http.MethodGet, "/api/v1/admin/overview", admin.Token, nil)
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("admin overview: expected 200, got %d", resp.StatusCode)
	}
	if overview := decodeJSON[map[string]any](t, resp); len(overview) != 0 {
		t.Fatalf("admin overview = %v, want {}", overview)
	}
}

func TestEnsureAdminCreatesAccount(t *testing.T) {
	email := uniqueEmail(t)

	created, err := userService.EnsureAdmin(context.Background(), user.RegisterRequest{
		Name: "Admin", Email: email, Password: "short",
	})
	if err == nil {
		t.Fatalf("EnsureAdmin with a short password: created = %v, want a validation error", created)
	}

	created, err = userService.EnsureAdmin(context.Background(), user.RegisterRequest{
		Name: "Admin", Email: email, Password: "correct horse battery",
	})
	if err != nil || !created {
		t.Fatalf("EnsureAdmin: created = %v, err = %v; want a new account", created, err)
	}

	loginResp := request(t, http.MethodPost, "/api/v1/users/login", "", map[string]string{
		"email": email, "password": "correct horse battery",
	})
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login: expected 200, got %d", loginResp.StatusCode)
	}
	if got := decodeJSON[authResponse](t, loginResp).User.Role; got != "admin" {
		t.Fatalf("role = %q, want admin", got)
	}
}
