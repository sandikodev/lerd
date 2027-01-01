package cli

import (
	"testing"

	"github.com/geodro/lerd/internal/config"
)

// TestShouldOfferHostProxy pins down the gate that keeps Laravel (and other
// PHP) projects out of the Node.js host-proxy path: a project that already
// declares PHP, in .lerd.yaml or in the site registry, is served via PHP-FPM
// with Vite as an asset worker, never as a standalone dev server.
func TestShouldOfferHostProxy(t *testing.T) {
	tests := []struct {
		name string
		proj *config.ProjectConfig
		site *config.Site
		want bool
	}{
		{
			name: "no config at all",
			want: true,
		},
		{
			name: "empty project config",
			proj: &config.ProjectConfig{},
			want: true,
		},
		{
			name: "php_version in lerd.yaml",
			proj: &config.ProjectConfig{PHPVersion: "8.4"},
			want: false,
		},
		{
			name: "framework in lerd.yaml",
			proj: &config.ProjectConfig{Framework: "laravel"},
			want: false,
		},
		{
			name: "node framework only in lerd.yaml",
			proj: &config.ProjectConfig{NodeFramework: "react"},
			want: true,
		},
		{
			name: "php site already registered",
			site: &config.Site{PHPVersion: "8.4"},
			want: false,
		},
		{
			name: "framework site already registered",
			site: &config.Site{Framework: "laravel"},
			want: false,
		},
		{
			name: "host-proxy site already registered",
			site: &config.Site{HostCommand: "npm run dev", HostPort: 5200},
			want: true,
		},
		{
			name: "php declared in both",
			proj: &config.ProjectConfig{PHPVersion: "8.4"},
			site: &config.Site{Framework: "laravel"},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldOfferHostProxy(tt.proj, tt.site); got != tt.want {
				t.Errorf("shouldOfferHostProxy() = %v, want %v", got, tt.want)
			}
		})
	}
}
