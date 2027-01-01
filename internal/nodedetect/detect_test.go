package nodedetect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestRealWorldQwikCity tests detection against a real Qwik City project
// when available on disk. Skipped in CI or when the fixture is absent.
func TestRealWorldQwikCity(t *testing.T) {
	dir := filepath.Join(os.Getenv("HOME"), "projects/sajadah/donasi")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Skip("Qwik City project not found, skipping real-world test")
	}
	r := Detect(dir)
	if r == nil {
		t.Fatal("expected detection for Qwik City project")
	}
	if r.Framework.Name != "qwik" {
		t.Errorf("expected qwik, got %q", r.Framework.Name)
	}
	if r.Port != 5173 {
		t.Errorf("expected port 5173, got %d", r.Port)
	}
	if r.Confidence != "high" {
		t.Errorf("expected high confidence, got %q", r.Confidence)
	}
	if r.Source != "vite_plugin" {
		t.Errorf("expected vite_plugin source, got %q", r.Source)
	}
	t.Logf("Detection result: framework=%s port=%d confidence=%s source=%s",
		r.Framework.Label, r.Port, r.Confidence, r.Source)
}

// TestRealWorldDesaApp tests detection on the desa-app project, which has both
// Storybook (.storybook/main.ts) and SvelteKit (vite.config.ts with
// @sveltejs/kit/vite plugin). SvelteKit must win.
func TestRealWorldDesaApp(t *testing.T) {
	dir := filepath.Join(os.Getenv("HOME"), "projects/koneksi/desa-app")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Skip("desa-app project not found, skipping")
	}
	r := Detect(dir)
	if r == nil {
		t.Fatal("expected detection for desa-app project")
	}
	if r.Framework.Name != "sveltekit" {
		t.Errorf("expected sveltekit, got %q", r.Framework.Name)
	}
	if r.Port != 5173 {
		t.Errorf("expected port 5173, got %d", r.Port)
	}
	t.Logf("Detection result: framework=%s port=%d confidence=%s source=%s",
		r.Framework.Label, r.Port, r.Confidence, r.Source)
}

// TestRealWorldFreshNextJS tests detection on a freshly created Next.js project.
func TestRealWorldFreshNextJS(t *testing.T) {
	dir := filepath.Join(os.TempDir(), "test-nextjs-project")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Skip("test-nextjs-project not found, skipping")
	}
	r := Detect(dir)
	if r == nil {
		t.Fatal("expected detection for Next.js project")
	}
	if r.Framework.Name != "next.js" {
		t.Errorf("expected next.js, got %q", r.Framework.Name)
	}
	if r.Port != 3001 {
		t.Errorf("expected port 3001 (from --port flag), got %d", r.Port)
	}
	t.Logf("Detection result: framework=%s port=%d confidence=%s source=%s",
		r.Framework.Label, r.Port, r.Confidence, r.Source)
}

// ── Tier 1: config-file detection ──────────────────────────────────────────

func TestDetect_NextJS(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "next.config.ts", "export default {}")
	writePackageJSON(t, dir, map[string]string{"next": "^14.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "next.js", 3000, "high", "config")
}

func TestDetect_NextJS_AllExtensions(t *testing.T) {
	exts := []string{"next.config.js", "next.config.mjs", "next.config.ts", "next.config.cjs", "next.config.cts"}
	for _, ext := range exts {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, ext, "module.exports = {}")
			writePackageJSON(t, dir, map[string]string{"next": "^14.0.0"}, nil)

			r := Detect(dir)
			assertFramework(t, r, "next.js", 3000, "high", "config")
		})
	}
}

func TestDetect_Nuxt(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "nuxt.config.ts", "export default defineNuxtConfig({})")
	writePackageJSON(t, dir, map[string]string{"nuxt": "^3.12.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "nuxt", 3000, "high", "config")
}

func TestDetect_Nuxt_AllExtensions(t *testing.T) {
	exts := []string{"nuxt.config.ts", "nuxt.config.js", "nuxt.config.mjs", "nuxt.config.cjs", "nuxt.config.json"}
	for _, ext := range exts {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, ext, "{}")
			writePackageJSON(t, dir, map[string]string{"nuxt": "^3.12.0"}, nil)

			r := Detect(dir)
			assertFramework(t, r, "nuxt", 3000, "high", "config")
		})
	}
}

func TestDetect_Astro(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "astro.config.mjs", "import { defineConfig } from 'astro/config'")
	writePackageJSON(t, dir, map[string]string{"astro": "^4.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "astro", 4321, "high", "config")
}

func TestDetect_Astro_AllExtensions(t *testing.T) {
	exts := []string{"astro.config.mjs", "astro.config.ts", "astro.config.js", "astro.config.cjs"}
	for _, ext := range exts {
		t.Run(ext, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, ext, "export default {}")
			writePackageJSON(t, dir, map[string]string{"astro": "^4.0.0"}, nil)

			r := Detect(dir)
			assertFramework(t, r, "astro", 4321, "high", "config")
		})
	}
}

func TestDetect_Angular(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, `angular.json`, `{"projects":{}}`)
	writePackageJSON(t, dir, map[string]string{"@angular/core": "^18.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "angular", 4200, "high", "config")
}

func TestDetect_NestJS(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "nest-cli.json", `{"collection":"@nestjs/schematics"}`)
	writePackageJSON(t, dir, map[string]string{"@nestjs/core": "^10.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "nestjs", 3000, "high", "config")
}

func TestDetect_SvelteKit(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "svelte.config.js", "import adapter from '@sveltejs/adapter-auto'")
	writeFile(t, dir, "vite.config.ts", `import { sveltekit } from '@sveltejs/kit/vite'`)
	writePackageJSON(t, dir, map[string]string{"@sveltejs/kit": "^2.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "sveltekit", 5173, "high", "config")
}

func TestDetect_VitePress(t *testing.T) {
	dir := t.TempDir()
	vpDir := filepath.Join(dir, ".vitepress")
	os.MkdirAll(vpDir, 0o755)
	writeFile(t, vpDir, "config.ts", "export default { title: 'My Docs' }")
	writePackageJSON(t, dir, map[string]string{"vitepress": "^1.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "vitepress", 5173, "high", "config")
}

func TestDetect_Storybook(t *testing.T) {
	dir := t.TempDir()
	sbDir := filepath.Join(dir, ".storybook")
	os.MkdirAll(sbDir, 0o755)
	writeFile(t, sbDir, "main.ts", "export default { stories: [] }")
	writePackageJSON(t, dir, map[string]string{"storybook": "^8.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "storybook", 6006, "high", "config")
}

func TestDetect_Redwood(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "redwood.toml", "[app]\n  title = \"Redwood\"")
	writePackageJSON(t, dir, map[string]string{"@redwoodjs/core": "^7.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "redwood", 8910, "high", "config")
}

func TestDetect_Fresh(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "fresh.config.ts", "import { defineConfig } from 'fresh'")
	writePackageJSON(t, dir, map[string]string{"@fresh/core": "^2.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "fresh", 8000, "high", "config")
}

func TestDetect_SolidStart(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "app.config.ts", "import { defineConfig } from '@solidjs/start'")
	writePackageJSON(t, dir, map[string]string{"@solidjs/start": "^1.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "solidstart", 3000, "high", "config")
}

// ── Tier 2: vite.config.* + plugin detection ───────────────────────────────

func TestDetect_Qwik(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", `import { qwikVite } from '@builder.io/qwik'`)
	writePackageJSON(t, dir, map[string]string{"@builder.io/qwik": "^1.5.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "qwik", 5173, "high", "vite_plugin")
}

func TestDetect_Remix(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", `import { vitePlugin as remix } from '@remix-run/dev'`)
	writePackageJSON(t, dir, map[string]string{"@remix-run/dev": "^2.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "remix", 5173, "high", "vite_plugin")
}

func TestDetect_Analog(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", `import analog from '@analogjs/vite-plugin-angular'`)
	writePackageJSON(t, dir, map[string]string{"@analogjs/platform": "^1.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "analog", 4200, "high", "vite_plugin")
}

func TestDetect_Vue_VitePlugin(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", `import vue from '@vitejs/plugin-vue'`)
	writePackageJSON(t, dir, map[string]string{"vue": "^3.4.0", "vite": "^5.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "vue", 5173, "high", "vite_plugin")
}

func TestDetect_React_VitePlugin(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", `import react from '@vitejs/plugin-react'`)
	writePackageJSON(t, dir, map[string]string{"react": "^18.3.0", "vite": "^5.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "react", 5173, "high", "vite_plugin")
}

func TestDetect_Svelte_VitePlugin(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", `import { svelte } from '@sveltejs/vite-plugin-svelte'`)
	writePackageJSON(t, dir, map[string]string{"svelte": "^4.2.0", "vite": "^5.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "svelte", 5173, "high", "vite_plugin")
}

func TestDetect_Vite_Generic(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", "export default {}")
	writePackageJSON(t, dir, map[string]string{"vite": "^5.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "vite", 5173, "low", "vite_config")
}

// ── Tier 3: package.json dependency detection ──────────────────────────────

func TestDetect_Hono(t *testing.T) {
	dir := t.TempDir()
	writePackageJSON(t, dir, map[string]string{"hono": "^4.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "hono", 3000, "medium", "package_dep")
}

// ── Port detection ─────────────────────────────────────────────────────────

func TestDetect_PortFromScript(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "next.config.ts", "export default {}")
	writePackageJSON(t, dir,
		map[string]string{"next": "^14.0.0"},
		map[string]string{"dev": "next dev -p 3001"},
	)

	r := Detect(dir)
	assertFramework(t, r, "next.js", 3001, "high", "config")
}

func TestDetect_PortFromScript_Equals(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "nuxt.config.ts", "export default {}")
	writePackageJSON(t, dir,
		map[string]string{"nuxt": "^3.0.0"},
		map[string]string{"dev": "nuxt dev --port=3333"},
	)

	r := Detect(dir)
	assertFramework(t, r, "nuxt", 3333, "high", "config")
}

func TestDetect_PortFromScript_Vite(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", "export default {}")
	writePackageJSON(t, dir,
		map[string]string{"vite": "^5.0.0"},
		map[string]string{"dev": "vite --port 5174"},
	)

	r := Detect(dir)
	assertFramework(t, r, "vite", 5174, "low", "vite_config")
}

// ── PHP guard ──────────────────────────────────────────────────────────────

func TestDetect_PHPFrameworkWithVite(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", `import laravel from 'laravel-vite-plugin'`)
	writeFile(t, dir, "artisan", "#!/usr/bin/env php")
	writeComposerJSON(t, dir, map[string]string{"laravel/framework": "^11.0"})

	r := Detect(dir)
	if r != nil {
		t.Errorf("expected nil for PHP project with Vite, got %+v", r)
	}
}

func TestDetect_PHPFrameworkWithoutVite(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "artisan", "#!/usr/bin/env php")
	writeComposerJSON(t, dir, map[string]string{"laravel/framework": "^11.0"})

	r := Detect(dir)
	if r != nil {
		t.Errorf("expected nil for pure PHP project, got %+v", r)
	}
}

// TestDetect_LaravelVitePluginGuard reproduces a Laravel + Inertia + React
// project (smauii-core shape): laravel-vite-plugin in package.json marks Vite
// as the Laravel asset bundler, while a 0-byte composer.json leaves the
// composer-based guard without a signal. Detection must stay nil.
func TestDetect_LaravelVitePluginGuard(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "package.json", `{
		"dependencies": {
			"@inertiajs/react": "^2.0.0",
			"react": "^19.0.0",
			"react-dom": "^19.0.0",
			"laravel-echo": "^2.0.0"
		},
		"devDependencies": {
			"@vitejs/plugin-react": "^6.0.0",
			"laravel-vite-plugin": "^3.1.0",
			"vite": "^8.0.0"
		}
	}`)
	writeFile(t, dir, "composer.json", "")
	writeFile(t, dir, "vite.config.js", "")

	r := Detect(dir)
	if r != nil {
		t.Errorf("expected nil for Laravel project detected via laravel-vite-plugin, got %+v", r)
	}
}

// TestDetect_LaravelVitePluginInDependencies ensures the guard also fires when
// laravel-vite-plugin sits in dependencies rather than devDependencies.
func TestDetect_LaravelVitePluginInDependencies(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "package.json", `{
		"dependencies": {
			"laravel-vite-plugin": "^3.1.0",
			"react": "^19.0.0"
		}
	}`)

	r := Detect(dir)
	if r != nil {
		t.Errorf("expected nil for laravel-vite-plugin in dependencies, got %+v", r)
	}
}

// TestDetect_LaravelStructureWithoutComposer covers a project whose composer.json
// is missing entirely but whose Laravel skeleton is intact. The structural
// signals (artisan, bootstrap/app.php, public/index.php, vendor/laravel/framework)
// must still suppress Node detection.
func TestDetect_LaravelStructureWithoutComposer(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "artisan", "#!/usr/bin/env php")
	writeFile(t, dir, "bootstrap/app.php", "<?php")
	writeFile(t, dir, "public/index.php", "<?php")
	writeFile(t, dir, "vendor/laravel/framework/composer.json", "{}")
	writeFile(t, dir, "package.json", `{
		"dependencies": {"react": "^19.0.0"},
		"devDependencies": {"@vitejs/plugin-react": "^6.0.0", "vite": "^8.0.0"}
	}`)

	r := Detect(dir)
	if r != nil {
		t.Errorf("expected nil for Laravel skeleton without composer.json, got %+v", r)
	}
}

// TestDetect_StandaloneReactStillDetects guards against over-suppression: a
// plain React + Vite project with no PHP signals must still be detected.
func TestDetect_StandaloneReactStillDetects(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", `import react from '@vitejs/plugin-react'`)
	writePackageJSON(t, dir, map[string]string{
		"react":                "^19.0.0",
		"@vitejs/plugin-react": "^6.0.0",
		"vite":                 "^8.0.0",
	}, nil)

	r := Detect(dir)
	assertFramework(t, r, "react", 5173, "high", "vite_plugin")
}

// ── Edge cases ─────────────────────────────────────────────────────────────

func TestDetect_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	r := Detect(dir)
	if r != nil {
		t.Errorf("expected nil for empty dir, got %+v", r)
	}
}

func TestDetect_NoPackageJSON(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", "export default {}")

	r := Detect(dir)
	if r == nil {
		t.Fatal("expected detection from config file without package.json")
	}
	if r.Framework.Name != "vite" {
		t.Errorf("expected vite, got %q", r.Framework.Name)
	}
}

func TestDetect_InvalidPackageJSON(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "package.json", "not json{{{")
	writeFile(t, dir, "next.config.ts", "export default {}")

	r := Detect(dir)
	if r == nil {
		t.Fatal("expected detection despite invalid package.json")
	}
	if r.Framework.Name != "next.js" {
		t.Errorf("expected next.js, got %q", r.Framework.Name)
	}
}

func TestDetect_ConfigFilePriorityOverDeps(t *testing.T) {
	dir := t.TempDir()
	// Has both next.config.ts and nuxt in deps — config file wins.
	writeFile(t, dir, "next.config.ts", "export default {}")
	writePackageJSON(t, dir, map[string]string{
		"next": "^14.0.0",
		"nuxt": "^3.0.0",
	}, nil)

	r := Detect(dir)
	assertFramework(t, r, "next.js", 3000, "high", "config")
}

func TestDetect_SvelteKitOverSvelte(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "svelte.config.js", "import adapter from '@sveltejs/adapter-auto'")
	writePackageJSON(t, dir, map[string]string{
		"@sveltejs/kit": "^2.0.0",
		"svelte":        "^4.2.0",
	}, nil)

	r := Detect(dir)
	assertFramework(t, r, "sveltekit", 5173, "high", "config")
}

func TestDetect_SvelteOnly(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", `import { svelte } from '@sveltejs/vite-plugin-svelte'`)
	writePackageJSON(t, dir, map[string]string{"svelte": "^4.2.0", "vite": "^5.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "svelte", 5173, "high", "vite_plugin")
}

// ── Tooling vs app framework precedence ─────────────────────────────────────

// TestDetect_SvelteKitOverStorybook reproduces the desa-app shape:
// .storybook/main.ts + vite.config.ts importing @sveltejs/kit/vite, but no
// svelte.config.js. The app framework (SvelteKit) must win over the tooling
// framework (Storybook).
func TestDetect_SvelteKitOverStorybook(t *testing.T) {
	dir := t.TempDir()
	// Storybook config exists.
	sbDir := filepath.Join(dir, ".storybook")
	os.MkdirAll(sbDir, 0o755)
	writeFile(t, sbDir, "main.ts", "export default { stories: [] }")
	// SvelteKit signal via vite plugin (no svelte.config.js).
	writeFile(t, dir, "vite.config.ts", `import { sveltekit } from '@sveltejs/kit/vite'`)
	writePackageJSON(t, dir, map[string]string{
		"@sveltejs/kit": "^2.0.0",
		"storybook":     "^8.0.0",
		"svelte":        "^5.0.0",
	}, map[string]string{
		"dev": "vite dev --host",
	})

	r := Detect(dir)
	assertFramework(t, r, "sveltekit", 5173, "high", "vite_plugin")
}

// TestDetect_StorybookOnly ensures a Storybook-only project (no app framework)
// is still detected correctly as Storybook.
func TestDetect_StorybookOnly(t *testing.T) {
	dir := t.TempDir()
	sbDir := filepath.Join(dir, ".storybook")
	os.MkdirAll(sbDir, 0o755)
	writeFile(t, sbDir, "main.ts", "export default { stories: [] }")
	writePackageJSON(t, dir, map[string]string{"storybook": "^8.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "storybook", 6006, "high", "config")
}

// TestDetect_VitePressOverGenericVite ensures VitePress (tooling) is skipped
// when a generic Vite project exists without an app framework, but VitePress
// itself is still the right detection target.
func TestDetect_VitePressOnly(t *testing.T) {
	dir := t.TempDir()
	vpDir := filepath.Join(dir, ".vitepress")
	os.MkdirAll(vpDir, 0o755)
	writeFile(t, vpDir, "config.ts", "export default { title: 'Docs' }")
	writePackageJSON(t, dir, map[string]string{"vitepress": "^1.0.0"}, nil)

	r := Detect(dir)
	assertFramework(t, r, "vitepress", 5173, "high", "config")
}

// TestDetect_StorybookPlusNextJS ensures Next.js (app) wins over Storybook
// when both config files are present.
func TestDetect_StorybookPlusNextJS(t *testing.T) {
	dir := t.TempDir()
	sbDir := filepath.Join(dir, ".storybook")
	os.MkdirAll(sbDir, 0o755)
	writeFile(t, sbDir, "main.ts", "export default { stories: [] }")
	writeFile(t, dir, "next.config.ts", "export default {}")
	writePackageJSON(t, dir, map[string]string{
		"next":      "^14.0.0",
		"storybook": "^8.0.0",
	}, nil)

	r := Detect(dir)
	assertFramework(t, r, "next.js", 3000, "high", "config")
}

// ── HasViteConfig ──────────────────────────────────────────────────────────

func TestHasViteConfig_True(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "vite.config.ts", "export default {}")
	if !HasViteConfig(dir) {
		t.Error("expected HasViteConfig to return true")
	}
}

func TestHasViteConfig_False(t *testing.T) {
	dir := t.TempDir()
	if HasViteConfig(dir) {
		t.Error("expected HasViteConfig to return false")
	}
}

// ── helpers ────────────────────────────────────────────────────────────────

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writePackageJSON(t *testing.T, dir string, deps, scripts map[string]string) {
	t.Helper()
	pkg := map[string]any{
		"dependencies":    deps,
		"devDependencies": map[string]string{},
	}
	if scripts != nil {
		pkg["scripts"] = scripts
	}
	data, _ := json.Marshal(pkg)
	writeFile(t, dir, "package.json", string(data))
}

func writeComposerJSON(t *testing.T, dir string, require map[string]string) {
	t.Helper()
	composer := map[string]any{
		"require": require,
	}
	data, _ := json.Marshal(composer)
	writeFile(t, dir, "composer.json", string(data))
}

func assertFramework(t *testing.T, r *DetectResult, wantName string, wantPort int, wantConfidence, wantSource string) {
	t.Helper()
	if r == nil {
		t.Fatalf("expected framework %q, got nil", wantName)
	}
	if r.Framework.Name != wantName {
		t.Errorf("framework name: want %q, got %q", wantName, r.Framework.Name)
	}
	if r.Port != wantPort {
		t.Errorf("port: want %d, got %d", wantPort, r.Port)
	}
	if r.Confidence != wantConfidence {
		t.Errorf("confidence: want %q, got %q", wantConfidence, r.Confidence)
	}
	if r.Source != wantSource {
		t.Errorf("source: want %q, got %q", wantSource, r.Source)
	}
}
