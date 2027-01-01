package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geodro/lerd/internal/config"
)

func TestRunLinkDryRun_NodeProject(t *testing.T) {
	dir := t.TempDir()
	// Write a package.json with a vite-based dev script to trigger Node.js detection.
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts":{"dev":"vite"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vite.config.ts"), []byte(`import { sveltekit } from '@sveltejs/kit/vite'; export default { plugins: [sveltekit()] }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "svelte.config.js"), []byte(`import adapter from '@sveltejs/adapter-auto'; export default { adapter: adapter() }`), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)
	out := captureStdout(t, func() {
		if err := runLinkDryRun(dir, nil); err != nil {
			t.Fatal(err)
		}
	})

	if !strings.Contains(out, "DRY RUN") {
		t.Error("expected DRY RUN header")
	}
	if !strings.Contains(strings.ToLower(out), "sveltekit") {
		t.Errorf("expected framework name in output, got:\n%s", out)
	}
	if !strings.Contains(strings.ToLower(out), "npm run dev") {
		t.Errorf("expected dev command in output, got:\n%s", out)
	}
	if !strings.Contains(out, "lerd-app-") {
		t.Errorf("expected systemd unit in output, got:\n%s", out)
	}
	if !strings.Contains(out, "5200") {
		t.Errorf("expected dev port in output, got:\n%s", out)
	}
	if !strings.Contains(out, "--port flag injected") || !strings.Contains(out, "Vite ignores") {
		t.Errorf("expected Vite port injection note in output, got:\n%s", out)
	}
}

func TestRunLinkDryRun_PHPProject(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "public"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "artisan"), []byte(`<?php`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config", "app.php"), []byte(`<?php return [];`), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)
	out := captureStdout(t, func() {
		if err := runLinkDryRun(dir, nil); err != nil {
			t.Fatal(err)
		}
	})

	if !strings.Contains(out, "DRY RUN") {
		t.Error("expected DRY RUN header")
	}
	if !strings.Contains(strings.ToLower(out), "php") {
		t.Errorf("expected PHP reference in output, got:\n%s", out)
	}
	if !strings.Contains(strings.ToLower(out), "laravel") {
		t.Errorf("expected Laravel framework in output, got:\n%s", out)
	}
}

func TestRunLinkDryRun_RelinkExisting(t *testing.T) {
	dir := t.TempDir()
	// Create a .lerd.yaml with proxy config via SaveProjectConfig to ensure
	// correct YAML format.
	if err := config.SaveProjectConfig(dir, &config.ProjectConfig{
		Domains: []string{"myapp.test"},
		Proxy: &config.ProxyConfig{
			Command: "bun run dev",
			Port:    5200,
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "public"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)
	out := captureStdout(t, func() {
		if err := runLinkDryRun(dir, []string{"myapp"}); err != nil {
			t.Fatal(err)
		}
	})

	if !strings.Contains(out, "DRY RUN") {
		t.Error("expected DRY RUN header")
	}
	if !strings.Contains(out, "myapp.test") {
		t.Errorf("expected domain in output, got:\n%s", out)
	}
	if !strings.Contains(out, "bun run dev") {
		t.Errorf("expected command in output, got:\n%s", out)
	}
	if !strings.Contains(out, "5200") {
		t.Errorf("expected port 5200 in output, got:\n%s", out)
	}
	if !strings.Contains(out, "host proxy") {
		t.Errorf("expected host proxy serving in output, got:\n%s", out)
	}
}
