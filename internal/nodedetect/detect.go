// Package nodedetect identifies Node.js/Bun frameworks in a project directory
// and returns the metadata needed to configure a host-proxy site. It is the
// Node.js counterpart of config.DetectFrameworkForDir for PHP.
//
// Detection is tiered:
//  1. Unique config files (next.config.*, nuxt.config.*, etc.) — high confidence.
//  2. vite.config.* with plugin inspection — distinguishes Remix, Qwik, SvelteKit,
//     Vue, React, Svelte, Analog, Laravel (PHP guard), and vanilla Vite.
//  3. package.json dependency scan — frameworks without unique config files.
//  4. Fallback: no Node.js framework detected.
//
// The registry is data-driven. Adding a new framework means appending to the
// registry slice; no control-flow changes are needed.
package nodedetect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// FrameworkClass distinguishes between application frameworks (the thing you
// build) and tooling frameworks (docs, component explorers, dev-time add-ons).
// When both are present in a project, app frameworks always win.
type FrameworkClass int

const (
	ClassApp     FrameworkClass = iota // application framework (SvelteKit, Next.js, etc.)
	ClassTooling                       // dev-time tooling (Storybook, VitePress)
)

// NodeFramework describes a single Node.js/Bun framework that lerd can detect.
type NodeFramework struct {
	Name           string         // slug, e.g. "next.js", "nuxt", "sveltekit"
	Label          string         // human name, e.g. "Next.js", "Nuxt", "SvelteKit"
	Class          FrameworkClass // ClassApp or ClassTooling
	DefaultPort    int            // default dev-server port
	ConfigFiles    []string       // glob-style config files unique to this framework
	PackageDeps    []string       // package.json dependencies that signal this framework
	DevCommandHint string         // suggested dev command when no scripts.dev exists
	PortFlag       string         // CLI flag that overrides the port, e.g. "--port"
	PortFlagScript string         // package.json script field to scan for PortFlag
	Bundler        string         // "vite", "webpack", "turbopack", "vinxi", "none"
	VitePlugins    []string       // import patterns in vite.config.* that identify this framework
	IsBundler      bool           // true if this framework is a bundler, not a standalone app
	RequiresPHP    bool           // true if this framework coexists with a PHP project (e.g. Vite for Laravel)
}

// DetectResult holds the outcome of a detection scan.
type DetectResult struct {
	Framework  *NodeFramework // detected framework (nil if none found)
	Port       int            // resolved port (framework default or from config/scripts)
	Confidence string         // "high", "medium", "low"
	Source     string         // what matched: "config", "vite_plugin", "package_dep", "script"
}

// registry is the single source of truth for Node.js framework detection.
// Order matters: more specific frameworks come first so that, for example,
// SvelteKit (which has svelte.config.*) is matched before standalone Svelte
// (which only has vite.config.* + svelte dep).
//
// When two frameworks could match (e.g. both "svelte" and "sveltekit" have
// svelte in deps), the first match wins. Config-file matches always beat
// package-dep matches.
var registry = []NodeFramework{
	// ── Tier 1: unique config files ──────────────────────────────────────────
	{
		Name:        "next.js",
		Label:       "Next.js",
		DefaultPort: 3000,
		ConfigFiles: []string{
			"next.config.js", "next.config.mjs", "next.config.ts",
			"next.config.cjs", "next.config.cts",
		},
		PackageDeps:    []string{"next"},
		DevCommandHint: "next dev",
		PortFlag:       "-p",
		PortFlagScript: "dev",
		Bundler:        "webpack",
	},
	{
		Name:        "nuxt",
		Label:       "Nuxt",
		DefaultPort: 3000,
		ConfigFiles: []string{
			"nuxt.config.ts", "nuxt.config.js", "nuxt.config.mjs",
			"nuxt.config.cjs", "nuxt.config.json",
		},
		PackageDeps:    []string{"nuxt"},
		DevCommandHint: "nuxt dev",
		PortFlag:       "--port",
		PortFlagScript: "dev",
		Bundler:        "vite",
	},
	{
		Name:        "astro",
		Label:       "Astro",
		DefaultPort: 4321,
		ConfigFiles: []string{
			"astro.config.mjs", "astro.config.ts", "astro.config.js",
			"astro.config.cjs",
		},
		PackageDeps:    []string{"astro"},
		DevCommandHint: "astro dev",
		PortFlag:       "--port",
		PortFlagScript: "dev",
		Bundler:        "vite",
	},
	{
		Name:           "angular",
		Label:          "Angular",
		DefaultPort:    4200,
		ConfigFiles:    []string{"angular.json"},
		PackageDeps:    []string{"@angular/core"},
		DevCommandHint: "ng serve",
		PortFlag:       "--port",
		PortFlagScript: "serve",
		Bundler:        "webpack",
	},
	{
		Name:           "nestjs",
		Label:          "NestJS",
		DefaultPort:    3000,
		ConfigFiles:    []string{"nest-cli.json"},
		PackageDeps:    []string{"@nestjs/core"},
		DevCommandHint: "nest start --watch",
		PortFlag:       "--port",
		PortFlagScript: "start:dev",
		Bundler:        "webpack",
	},
	{
		Name:           "sveltekit",
		Label:          "SvelteKit",
		DefaultPort:    5173,
		ConfigFiles:    []string{"svelte.config.js", "svelte.config.ts"},
		PackageDeps:    []string{"@sveltejs/kit"},
		DevCommandHint: "vite dev",
		PortFlag:       "--port",
		PortFlagScript: "dev",
		Bundler:        "vite",
		VitePlugins:    []string{"@sveltejs/kit/vite"},
	},
	{
		Name:        "vitepress",
		Label:       "VitePress",
		Class:       ClassTooling,
		DefaultPort: 5173,
		ConfigFiles: []string{
			".vitepress/config.ts", ".vitepress/config.js",
			".vitepress/config.mjs", ".vitepress/config.mts",
		},
		PackageDeps:    []string{"vitepress"},
		DevCommandHint: "vitepress dev",
		PortFlag:       "--port",
		PortFlagScript: "dev",
		Bundler:        "vite",
	},
	{
		Name:           "storybook",
		Label:          "Storybook",
		Class:          ClassTooling,
		DefaultPort:    6006,
		ConfigFiles:    []string{".storybook/main.ts", ".storybook/main.js"},
		PackageDeps:    []string{"storybook"},
		DevCommandHint: "storybook dev -p 6006",
		PortFlag:       "-p",
		PortFlagScript: "storybook",
		Bundler:        "vite",
	},
	{
		Name:           "redwood",
		Label:          "RedwoodJS",
		DefaultPort:    8910,
		ConfigFiles:    []string{"redwood.toml"},
		PackageDeps:    []string{"@redwoodjs/core"},
		DevCommandHint: "yarn rw dev",
		Bundler:        "vite",
	},
	{
		Name:           "fresh",
		Label:          "Fresh",
		DefaultPort:    8000,
		ConfigFiles:    []string{"fresh.config.ts", "fresh.config.js"},
		PackageDeps:    []string{"@fresh/core"},
		DevCommandHint: "deno task dev",
		PortFlag:       "--port",
		PortFlagScript: "dev",
		Bundler:        "vite",
	},
	{
		Name:           "solidstart",
		Label:          "SolidStart",
		DefaultPort:    3000,
		ConfigFiles:    []string{"app.config.ts", "app.config.js"},
		PackageDeps:    []string{"@solidjs/start"},
		DevCommandHint: "vinxi dev",
		PortFlag:       "--port",
		PortFlagScript: "dev",
		Bundler:        "vinxi",
	},
	// ── Tier 2: vite.config.* + plugin inspection ────────────────────────────
	// These frameworks share vite.config.* and are distinguished by their plugin
	// imports. They are checked after Tier 1 config-file matches.
	{
		Name:        "qwik",
		Label:       "Qwik City",
		DefaultPort: 5173,
		PackageDeps: []string{"@builder.io/qwik"},
		VitePlugins: []string{"@builder.io/qwik"},
		Bundler:     "vite",
	},
	{
		Name:        "remix",
		Label:       "Remix",
		DefaultPort: 5173,
		PackageDeps: []string{"@remix-run/dev"},
		VitePlugins: []string{"@remix-run/dev"},
		Bundler:     "vite",
	},
	{
		Name:        "analog",
		Label:       "Analog",
		DefaultPort: 4200,
		PackageDeps: []string{"@analogjs/platform"},
		VitePlugins: []string{"@analogjs/vite-plugin-angular"},
		Bundler:     "vite",
	},
	// ── Tier 2: package.json-only detection ──────────────────────────────────
	{
		Name:        "vue",
		Label:       "Vue",
		DefaultPort: 5173,
		PackageDeps: []string{"vue"},
		VitePlugins: []string{"@vitejs/plugin-vue"},
		Bundler:     "vite",
	},
	{
		Name:        "react",
		Label:       "React",
		DefaultPort: 5173,
		PackageDeps: []string{"react"},
		VitePlugins: []string{"@vitejs/plugin-react"},
		Bundler:     "vite",
	},
	{
		Name:        "svelte",
		Label:       "Svelte",
		DefaultPort: 5173,
		PackageDeps: []string{"svelte"},
		VitePlugins: []string{"@sveltejs/vite-plugin-svelte"},
		Bundler:     "vite",
	},
	{
		Name:        "hono",
		Label:       "Hono",
		DefaultPort: 3000,
		PackageDeps: []string{"hono"},
		Bundler:     "none",
	},
	// ── Generic Vite (lowest priority, detected via Tier 2 fallback) ──────────
	{
		Name:           "vite",
		Label:          "Vite",
		DefaultPort:    5173,
		Bundler:        "vite",
		PortFlag:       "--port",
		PortFlagScript: "dev",
	},
}

// Detect scans dir for Node.js framework signals and returns the best match.
// It checks config files first (Tier 1), then vite.config.* plugin inspection
// (Tier 2), then package.json dependencies (Tier 3). If the project also has
// a PHP framework (composer.json with a known PHP framework), it returns nil
// because the project should be served via PHP-FPM with Vite as a bundler.
//
// Tooling frameworks (Storybook, VitePress) are only considered as a last
// resort after all app-framework tiers fail, so an app framework always wins
// when both are present (e.g. a SvelteKit project that also has .storybook/main.ts).
func Detect(dir string) *DetectResult {
	// Guard: if this is a PHP project with Vite as bundler, skip Node.js detection.
	if hasPHPFramework(dir) {
		return nil
	}

	pkg := readPackageJSON(dir)

	// Tier 1: config-file matches (app frameworks only).
	for i := range registry {
		fw := &registry[i]
		if fw.Class == ClassTooling {
			continue
		}
		if fw.matchConfigFile(dir) {
			port := fw.DefaultPort
			if pkg != nil {
				if p := fw.portFromScripts(pkg); p > 0 {
					port = p
				}
			}
			return &DetectResult{
				Framework:  fw,
				Port:       port,
				Confidence: "high",
				Source:     "config",
			}
		}
	}

	// Tier 2: vite.config.* + plugin inspection (app frameworks only).
	if result := detectVitePlugin(dir, pkg); result != nil {
		return result
	}

	// Tier 3: package.json dependency scan (app frameworks, no config file required).
	if pkg != nil {
		for i := range registry {
			fw := &registry[i]
			if fw.Class == ClassTooling {
				continue
			}
			if len(fw.PackageDeps) == 0 || len(fw.ConfigFiles) > 0 {
				continue // skip if already checked via config or has no deps
			}
			if fw.matchPackageDeps(pkg) {
				port := fw.DefaultPort
				if p := fw.portFromScripts(pkg); p > 0 {
					port = p
				}
				return &DetectResult{
					Framework:  fw,
					Port:       port,
					Confidence: "medium",
					Source:     "package_dep",
				}
			}
		}
	}

	// Tier 4: tooling framework config-file matches (last resort).
	// Only used when no app framework was found at any tier above.
	for i := range registry {
		fw := &registry[i]
		if fw.Class != ClassTooling {
			continue
		}
		if fw.matchConfigFile(dir) {
			port := fw.DefaultPort
			if pkg != nil {
				if p := fw.portFromScripts(pkg); p > 0 {
					port = p
				}
			}
			return &DetectResult{
				Framework:  fw,
				Port:       port,
				Confidence: "high",
				Source:     "config",
			}
		}
	}

	return nil
}

// HasViteConfig reports whether dir contains a vite.config.* file.
func HasViteConfig(dir string) bool {
	for _, ext := range []string{"ts", "js", "mjs", "mts"} {
		if _, err := os.Stat(filepath.Join(dir, "vite.config."+ext)); err == nil {
			return true
		}
	}
	return false
}

// ── internal helpers ────────────────────────────────────────────────────────

// packageJSON is a minimal representation of package.json for detection.
type packageJSON struct {
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
	Scripts         map[string]string `json:"scripts"`
}

func readPackageJSON(dir string) *packageJSON {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil
	}
	var pkg packageJSON
	if json.Unmarshal(data, &pkg) != nil {
		return nil
	}
	return &pkg
}

// matchConfigFile checks whether any of the framework's ConfigFiles exist in dir.
func (fw *NodeFramework) matchConfigFile(dir string) bool {
	for _, f := range fw.ConfigFiles {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			return true
		}
	}
	return false
}

// matchPackageDeps checks whether any of the framework's PackageDeps are present
// in the project's package.json dependencies or devDependencies.
func (fw *NodeFramework) matchPackageDeps(pkg *packageJSON) bool {
	for _, dep := range fw.PackageDeps {
		if _, ok := pkg.Dependencies[dep]; ok {
			return true
		}
		if _, ok := pkg.DevDependencies[dep]; ok {
			return true
		}
	}
	return false
}

// portFromScripts parses the relevant package.json script for a --port or -p flag.
func (fw *NodeFramework) portFromScripts(pkg *packageJSON) int {
	if fw.PortFlag == "" || fw.PortFlagScript == "" || pkg == nil {
		return 0
	}
	script, ok := pkg.Scripts[fw.PortFlagScript]
	if !ok {
		return 0
	}
	return extractPortFlag(script, fw.PortFlag)
}

// extractPortFlag extracts a port number from a command string after the given flag.
// Supports "--port 3001", "--port=3001", "-p 3001", "-p=3001".
var portFlagRe = regexp.MustCompile(`(?:--port|-p)(?:=|\s+)(\d+)`)

func extractPortFlag(command, flag string) int {
	re := regexp.MustCompile(regexp.QuoteMeta(flag) + `(?:=|\s+)(\d+)`)
	m := re.FindStringSubmatch(command)
	if len(m) < 2 {
		return 0
	}
	p, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return p
}

// detectVitePlugin reads vite.config.* and identifies which framework plugin
// is imported. Returns nil if no vite.config.* exists or no plugin matches.
func detectVitePlugin(dir string, pkg *packageJSON) *DetectResult {
	var configContent string
	for _, ext := range []string{"ts", "js", "mjs", "mts"} {
		path := filepath.Join(dir, "vite.config."+ext)
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		configContent = string(data)
		break
	}
	if configContent == "" {
		return nil
	}

	// Check each framework's VitePlugins against the config content.
	for i := range registry {
		fw := &registry[i]
		if len(fw.VitePlugins) == 0 {
			continue
		}
		for _, plugin := range fw.VitePlugins {
			if strings.Contains(configContent, plugin) {
				port := fw.DefaultPort
				if p := fw.portFromScripts(pkg); p > 0 {
					port = p
				}
				return &DetectResult{
					Framework:  fw,
					Port:       port,
					Confidence: "high",
					Source:     "vite_plugin",
				}
			}
		}
	}

	// No specific plugin found — it's a generic Vite project.
	port := 5173
	if p := (&registry[len(registry)-1]).portFromScripts(pkg); p > 0 {
		port = p
	}
	return &DetectResult{
		Framework:  &registry[len(registry)-1], // "vite" entry
		Port:       port,
		Confidence: "low",
		Source:     "vite_config",
	}
}

// hasPHPFramework checks if the project is a PHP project with Vite as a bundler.
// The project should be served via PHP-FPM regardless of having vite.config.*.
// The guard stays robust when composer.json is missing or emptied: a Laravel
// project pairs Vite with React/Vue/Svelte as an asset worker and must never
// be offered the standalone host-proxy path.
func hasPHPFramework(dir string) bool {
	if composerHasPHPFramework(dir) {
		return true
	}
	// laravel-vite-plugin in package.json marks Vite as the Laravel asset
	// bundler (Laravel + Inertia + React/Vue/Svelte), not a standalone dev
	// server. This is the strongest signal that survives a 0-byte composer.json.
	if pkg := readPackageJSON(dir); pkg != nil {
		if _, ok := pkg.Dependencies["laravel-vite-plugin"]; ok {
			return true
		}
		if _, ok := pkg.DevDependencies["laravel-vite-plugin"]; ok {
			return true
		}
	}
	return laravelStructureIntact(dir)
}

// composerHasPHPFramework reports whether composer.json lists a known PHP
// framework. Minimal check: substring matching on the raw JSON, no parsing.
func composerHasPHPFramework(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "composer.json"))
	if err != nil {
		return false
	}
	s := string(data)
	phpFrameworks := []string{
		"laravel/framework",
		"symfony/framework-bundle",
		"cakephp/cakephp",
		"codeigniter4/framework",
		"statamic/cms",
		"drupal/core-recommended",
		"tempest/framework",
	}
	for _, fw := range phpFrameworks {
		if strings.Contains(s, `"`+fw+`"`) {
			return true
		}
	}
	return false
}

// laravelStructureIntact reports whether the Laravel skeleton is fully present
// even when composer.json is missing. Covers the classic entry points plus the
// installed framework vendor tree.
func laravelStructureIntact(dir string) bool {
	for _, f := range []string{"artisan", "bootstrap/app.php", "public/index.php"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return false
		}
	}
	_, err := os.Stat(filepath.Join(dir, "vendor/laravel/framework"))
	return err == nil
}
