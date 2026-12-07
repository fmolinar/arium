package config

import (
	"slices"
	"testing"
)

func TestTurnstileHostnames(t *testing.T) {
	for _, tc := range []struct {
		cfg  Config
		want []string
	}{
		{Config{FrontendURL: "https://goarium.com"}, []string{"goarium.com"}},
		{Config{FrontendURL: "http://localhost:3000"}, []string{"localhost"}},
		{Config{FrontendURL: "https://goarium.com", turnstileHostnames: " goarium.com, www.goarium.com ,"}, []string{"goarium.com", "www.goarium.com"}},
		{Config{}, nil},
	} {
		if got := tc.cfg.TurnstileHostnames(); !slices.Equal(got, tc.want) {
			t.Errorf("%+v: got %v, want %v", tc.cfg, got, tc.want)
		}
	}
}
