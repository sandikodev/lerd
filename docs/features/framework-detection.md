# Framework Auto-Detection (Planned)

lerd currently detects PHP frameworks (Laravel, CodeIgniter, Symfony, WordPress, etc.) and auto-configures nginx accordingly. This feature idea extends detection to **non-PHP frameworks** that run via a JS/TS dev server with HMR (Vite, Turbopack, Remix, Qwik, Astro, SvelteKit, Next.js, etc.).

## Problem

When a developer runs `lerd link` on a project with a `package.json` containing Vite/Next.js/other dev scripts, lerd falls back to the PHP-FPM vhost because it cannot detect the framework. The developer must manually configure nginx or set up a `proxy:` block in `.lerd.yaml`.

---

## Current Architecture Analysis

### 1. Framework Detection = PHP-only

lerd currently only detects PHP frameworks. The framework store (`lerd-env/frameworks`) contains 9 frameworks:

| Framework | Detection Rule |
|-----------|---------------|
| Laravel | `file: artisan` or `composer: laravel/framework` |
| Symfony | `file: symfony.lock` or `composer: symfony/framework-bundle` |
| WordPress | `file: wp-login.php` or `file: wp-config.php` |
| Drupal | `composer: drupal/core-recommended` |
| CakePHP | `file: bin/cake` or `composer: cakephp/cakephp` |
| CodeIgniter | `file: spark` or `composer: codeigniter4/framework` |
| Statamic | `composer: statamic/cms` |
| Magento | `file: bin/magento` or `composer: magento/product-community-edition` |
| Tempest | `composer: tempest/framework` or `file: tempest` |

There are no Node.js frameworks in the store. All detection is based on `composer.json` and PHP-specific sentinel files.

### 2. Two Paths for Node.js

When a developer runs `lerd link` on a Node.js project, there are two possible paths:

#### Path A: Host-Proxy (manual, requires `.lerd.yaml` config first)

```yaml
# .lerd.yaml — must be written manually
proxy:
  command: "bun run dev"
  port: 5173
```

Flow:
1. `lerd link` reads `.lerd.yaml` — `proxy:` section exists
2. Skips PHP/framework detection entirely
3. Registers site as host-proxy (`Site.HostPort`, `Site.HostCommand`)
4. Generates nginx vhost as reverse-proxy to `127.0.0.1:5173`
5. Dev server runs on the **host** (not in a container)
6. Nginx template: `vhost-hostproxy.conf.tmpl`

#### Path B: Fallback to PHP-FPM (default, no config)

```bash
# Developer has a Qwik/SvelteKit/Next.js project
cd ~/projects/my-qwik-app
lerd link
```

Flow:
1. No `.lerd.yaml` → wizard
2. No `proxy:` → fallback to PHP detection
3. No `composer.json` → framework = "unknown"
4. Generates nginx vhost as **PHP-FPM** → `fastcgi_pass` to container
5. **Result: nginx proxies to PHP-FPM, but the project is Node.js → BROKEN**

This is the primary gap this feature aims to close.

### 3. Vite Worker (only for PHP frameworks)

Vite is only supported as a **worker** inside PHP frameworks (currently Laravel). From `laravel/13.yaml`:

```yaml
workers:
  vite:
    host: true              # runs on host, not in container
    command: npm run dev
    replaces_build: true    # skip npm build during dev
    per_worktree: true      # independent instance per worktree
    health:
      url_file: public/hot  # Vite writes its URL to this file
```

This is **not** a standalone Node.js framework — Vite only runs as an asset bundler for Laravel. There is no auto-detection for standalone Vite projects.

### 4. Nginx Mapping: PHP vs Node.js

| Aspect | PHP-FPM (default) | Host-Proxy (Node.js) |
|--------|-------------------|---------------------|
| Nginx template | `vhost.conf.tmpl` | `vhost-hostproxy.conf.tmpl` |
| Backend | `fastcgi_pass lerd-phpXX-fpm:9000` | `proxy_pass http://127.0.0.1:5173` |
| Container | PHP-FPM container (shared) | No container |
| Dev server | None (PHP-FPM always running) | Runs on host via fnm/nvm |
| Port | Container port 9000 | Host port (5173, 3000, etc.) |
| HMR | None (PHP) | Yes (Vite/Turbopack/etc.) |

### 5. Existing Host-Proxy Infrastructure

lerd already has a complete host-proxy mechanism that handles:
- Dev server supervision via systemd user services
- Port injection via `PORT` and `HOST` env vars
- WebSocket proxying for HMR
- Worktree support (each worktree gets its own port and nginx vhost)
- Consent gating for dev commands
- Network change resilience (rewrites vhosts when host-gateway IP changes)

The gap is not the mechanism — it is the **detection** that routes a project to this path.

### 6. Existing Node.js Infrastructure

- **Node version detection**: `.lerd.yaml` `node_version` → `.nvmrc` → `.node-version` → `package.json` `engines.node`
- **Bun detection**: `bun.lockb`, `bun.lock`, `bunfig.toml`, `packageManager: bun`
- **Package manager detection**: pnpm, yarn, npm (via lock files)
- **fnm**: Fast Node Manager installed by `lerd install`, used for host-worker version pinning
- **Host workers**: `writeHostWorkerUnitFile()` wraps commands in `fnm exec --using=<version>` for Node projects, or rewrites npm/npx to bun/bunx for Bun projects

---

## Proposed Behavior

### Detection Signals

lerd should inspect these files in priority order:

| Signal | Example | Meaning |
|---|---|---|
| `vite.config.*` | `vite.config.ts` | Vite-based (Remix, SvelteKit, Qwik, Astro, vanilla) |
| `next.config.*` | `next.config.mjs` | Next.js |
| `nuxt.config.*` | `nuxt.config.ts` | Nuxt |
| `svelte.config.*` | `svelte.config.js` | SvelteKit |
| `@qwik-city` in `package.json` deps | `"qwik": "^1.x"` | Qwik City |
| `turbo.json` | present | Turborepo (may have multiple frameworks) |

### Comprehensive Framework Registry

Below is the full registry of frameworks to detect, their config files, default ports, and dev commands. This is the reference for implementation.

#### Tier 1: Config-file-based detection (unique config files, app frameworks only)

| Framework | Config Files | Default Port | Dev Command | Package Dependency | Bundler |
|-----------|-------------|-------------|-------------|-------------------|---------|
| Next.js | `next.config.{js,mjs,ts,cjs,cts}` | 3000 | `next dev` | `next` | Webpack / Turbopack |
| Nuxt | `nuxt.config.{ts,js,mjs,cjs,json}` | 3000 | `nuxt dev` | `nuxt` | Vite + Nitro |
| SvelteKit | `svelte.config.{js,ts}` (+ `vite.config.*`) | 5173 | `vite dev` / `dev` | `@sveltejs/kit` | Vite |
| Astro | `astro.config.{mjs,ts,js,cjs}` | 4321 | `astro dev` | `astro` | Vite |
| Angular | `angular.json` | 4200 | `ng serve` | `@angular/core` | Webpack / esbuild |
| NestJS | `nest-cli.json` | 3000 | `nest start --watch` | `@nestjs/core` | tsc / SWC / Webpack |
| Remix (Vite) | `vite.config.{ts,js}` + `@remix-run/dev` in deps | 5173 | `remix vite:dev` | `@remix-run/dev` | Vite |
| Qwik City | `vite.config.{ts,js}` + `@qwik-city-*` in deps | 5173 | `vite dev` | `@builder.io/qwik` | Vite |
| SolidStart | `app.config.ts` (Vinxi) | 3000 | `vinxi dev` | `@solidjs/start` | Vinxi (Vite+Nitro) |
| TanStack Start | `app.config.ts` + `@tanstack/*-start` in deps | 3000 | `vinxi dev` | `@tanstack/react-start` | Vinxi (Vite+Nitro) |
| Hono | *(no config file — detect from `package.json` dep `hono`)* | 3000 | `tsx watch src/index.ts` *(varies)* | `hono` | None (runtime) |
| RedwoodJS | `redwood.toml` | 8910 | `yarn rw dev` | `@redwoodjs/core` | Vite |
| Fresh (Deno) | `fresh.config.{ts,js}` + `deno.json` | 8000 (v1) / 5173 (v2) | `deno task dev` | `@fresh/core` | Vite (v2) / None (v1) |
| Analog | `vite.config.{ts,js}` + `@analogjs/*` in deps | 4200 | `ng serve` | `@analogjs/platform` | Vite |

#### Tier 4: Tooling framework config files (last resort, only when no app framework found)

| Framework | Config Files | Default Port | Dev Command | Package Dependency | Bundler |
|-----------|-------------|-------------|-------------|-------------------|---------|
| VitePress | `.vitepress/config.{ts,js,mjs,mts}` | 5173 | `vitepress dev` | `vitepress` | Vite |
| Storybook | `.storybook/main.{ts,js}` | 6006 | `storybook dev -p 6006` | `storybook` | Vite / Webpack |

#### Tier 2: Package.json-based detection (no unique config file)

| Framework | Detection Signal | Default Port | Dev Command | Package Dependency | Bundler |
|-----------|-----------------|-------------|-------------|-------------------|---------|
| React (CRA/Vite) | `vite.config.*` + `react` in deps | 5173 | `vite` / `npm run dev` | `react` + `vite` | Vite |
| Vue (Vite) | `vite.config.*` + `vue` in deps | 5173 | `vite` / `npm run dev` | `vue` + `vite` | Vite |
| Svelte (standalone) | `vite.config.*` + `svelte` in deps (no `@sveltejs/kit`) | 5173 | `vite` / `npm run dev` | `svelte` + `vite` | Vite |
| Vanilla Vite | `vite.config.*` (no framework in deps) | 5173 | `vite` / `npm run dev` | `vite` | Vite |

#### Tier 3: Script-based detection (fallback)

| Signal | Detection | Default Port | Dev Command |
|--------|-----------|-------------|-------------|
| `"dev": "vite"` in scripts | Vite-based | 5173 | As-is |
| `"dev": "next dev"` in scripts | Next.js | 3000 | As-is |
| `"dev": "nuxt dev"` in scripts | Nuxt | 3000 | As-is |
| `"dev": "astro dev"` in scripts | Astro | 4321 | As-is |
| `"dev": "remix vite:dev"` in scripts | Remix | 5173 | As-is |

### Detection Priority Order

```
1. Tier 1: App framework config files → high confidence
   (Next.js, Nuxt, Astro, Angular, NestJS, SvelteKit, SolidStart, Redwood, Fresh)
2. Tier 2: vite.config.* + plugin inspection → high confidence
   (Qwik, Remix, Analog, Vue, React, Svelte, vanilla Vite)
3. Tier 3: App framework package.json dependencies → medium confidence
   (Hono, etc. — only app frameworks, no config file needed)
4. Tier 4: Tooling framework config files → last resort
   (Storybook, VitePress — only matched when no app framework was found)
5. Fallback → PHP detection (current behavior)
```

**Why tooling frameworks are last**: Projects commonly include Storybook or VitePress
alongside an actual app framework (e.g. a SvelteKit project with `.storybook/main.ts`).
If tooling frameworks matched at Tier 1, they would shadow the app framework. By
deferring tooling to Tier 4, the actual app framework always wins.

The `Class` field on `NodeFramework` marks each entry as `ClassApp` (the thing you
build) or `ClassTooling` (docs/dev-time add-ons). Only `ClassTooling` entries are
checked at Tier 4.

### Distinguishing Vite-as-bundler vs Standalone Vite

A critical edge case: Vite can be:
- **Standalone** (React/Vue/Svelte SPA, SvelteKit, Qwik, Astro) → should be detected as host-proxy
- **As a bundler for PHP** (Laravel Vite plugin) → should NOT be detected as host-proxy

Detection strategy:
1. If `vite.config.*` exists AND `composer.json` with PHP framework → PHP mode (Vite is just a bundler)
2. If `vite.config.*` exists AND `package.json` with JS framework → host-proxy mode
3. If `vite.config.*` exists AND no PHP framework → host-proxy mode

### Auto-Configuration

When a non-PHP framework is detected:

1. **Dev server detection**: Scan `package.json` `scripts` for common dev commands (`dev`, `start`, `serve`, `preview`)
2. **Port detection**: Check config file `server.port`, `package.json` `scripts` for `--port` flag, or use the framework default
3. **Host-proxy setup**: Automatically configure as a host-proxy site in `.lerd.yaml`:

```yaml
proxy:
  command: "bun run dev"
  port: 5173
  port_env_key: "PORT"
```

4. **Nginx vhost**: Generate a reverse-proxy vhost instead of PHP-FPM
5. **Worker supervision**: Optionally start the dev server via `lerd worker`

### Port Allocation (Lerd Dev-Port Range)

lerd reserves a dedicated port range for host-proxy dev servers:

```
LerdDevPortMin = 5200
LerdDevPortMax = 5399
```

This keeps lerd-managed ports distinct from framework defaults (Vite 5173, Express
3000, etc.) and avoids collisions when frameworks or other tools listen on their
conventional ports.

**Resolution priority:**
1. **Saved port**: `proxy.port` in `.lerd.yaml` (re-link preserves existing port)
2. **Explicit port**: `--port` flag in the dev command
3. **Lerd range allocation**: walk from `LerdDevPortMin` past anything reserved
   by other host-proxy sites, lerd services, or live processes

The framework's `DefaultPort` is used for display purposes only (showing what the
framework normally uses). The actual allocated port is always from the lerd range.

lerd injects `PORT=<allocated_port>` into the dev server's environment, so the
server binds where nginx expects it. The developer never needs to know the port
number — all access goes through `site.test`.

### User Control

- Detection is **suggestive, not forced**: lerd shows what it found and asks for confirmation
- The developer can override or decline: "Detected SvelteKit project (lerd port 5200). Proxy nginx to dev server? [Y/n]"
- Existing `.lerd.yaml` `proxy:` config always takes precedence (no overwrite)
- `lerd link --no-proxy` skips host-proxy auto-detection

### Not In Scope (Yet)

- **Monorepo detection**: Multiple apps in one repo (treat as separate link targets)
- **Production build detection**: Auto-detect `output: 'standalone'` (Next.js) vs dev mode
- **Container-based Node.js**: Running in Docker instead of host (future: `container:` with Node image)
- **Deno/Bun native servers**: Non-Node.js runtimes (partial Bun support exists via detection)

---

## Architecture Decision: Detection Registry Location

### Options

| Option | Pros | Cons |
|--------|------|------|
| **Remote YAML store** (like PHP frameworks) | Consistent with PHP, no binary rebuild needed, community contributions | Node.js frameworks are numerous, store could grow large; detection is fundamentally different (package.json vs composer.json) |
| **In-code registry** (lightweight) | Simple, no network needed, fast detection | Update requires binary rebuild; community cannot contribute without Go PR |
| **Hybrid** (recommended) | Core detection rules in-code for speed; extended metadata in store for customization | Two sources of truth, slightly more complex |

### Recommendation: Hybrid

- **Core detection** (config file patterns, package.json checks, port defaults) lives in Go code
- **Extended metadata** (custom port overrides, custom dev commands, label) can be overridden in `.lerd.yaml` or a local store override
- The remote store is used for PHP frameworks only; Node.js detection is code-driven because the detection mechanism is fundamentally different

---

## Implementation Plan

### Phase 1: Core Detection
- [ ] Create `internal/nodedetect/detect.go` with detection functions
- [ ] Define `NodeFramework` struct with config files, packages, ports, commands
- [ ] Implement Tier 1 detection (config-file-based: Next.js, Nuxt, Astro, Angular, NestJS, SvelteKit)
- [ ] Implement Tier 2 detection (package.json-based: React, Vue, Svelte, Vite vanilla)
- [ ] Integrate into `lerd link` flow before PHP detection fallback
- [ ] Add confirmation prompt for auto-detected proxy config

### Phase 2: Port Detection
- [ ] Parse config files for `server.port` / `devServer.port` / `architect.serve.options.port`
- [ ] Parse `package.json` scripts for `--port` flags
- [ ] Use framework defaults as fallback (Vite=5173, Next.js=3000, Astro=4321, Angular=4200, NestJS=3000)
- [ ] Handle port conflicts (auto-allocate next free port)

### Phase 3: Dev Server Management
- [ ] Auto-add `proxy:` to `.lerd.yaml` on user approval
- [ ] Start/stop dev server with `lerd worker start/stop`
- [ ] Health check: verify dev server is responding before marking site as "linked"
- [ ] Handle Vite-as-bundler vs standalone Vite distinction

### Phase 4: Extended Framework Support
- [x] Add detection for Remix, Qwik City, SolidStart, TanStack Start
- [x] Add detection for VitePress, Storybook, Hono, RedwoodJS
- [x] Add detection for Fresh (Deno), Analog
- [x] Add `Class` field and tooling framework deferral
- [ ] Add script-based detection fallback (Tier 3)
- [ ] Community contributions for new frameworks

---

## Vite Config Plugin Patterns (framework identification via `vite.config.*`)

Multiple frameworks use `vite.config.*`. The detection engine must read the file and
identify which plugin(s) are imported/configured. The priority list below determines
which framework label wins when multiple signals exist.

| Framework | Config File | Plugin Import Pattern | package.json Signal |
|-----------|------------|----------------------|---------------------|
| **Laravel** | `vite.config.ts` | `import laravel from 'laravel-vite-plugin'` | `laravel/framework` in `composer.json` |
| **Qwik City** | `vite.config.ts` | `import { qwikVite } from '@builder.io/qwik'` | `@builder.io/qwik` in deps |
| **SvelteKit** | `svelte.config.js` | `import { sveltekit } from '@sveltejs/kit/vite'` | `@sveltejs/kit` in deps |
| **Remix** | `vite.config.ts` | `import { vitePlugin as remix } from '@remix-run/dev'` | `@remix-run/dev` in deps |
| **Vue (SPA/SSR)** | `vite.config.ts` | `import vue from '@vitejs/plugin-vue'` | `vue` in deps (no `@sveltejs/kit`, no `@remix-run/dev`) |
| **React** | `vite.config.ts` | `import react from '@vitejs/plugin-react'` | `react` in deps |
| **Svelte (standalone)** | `vite.config.ts` | `import { svelte } from '@sveltejs/vite-plugin-svelte'` | `svelte` in deps (no `@sveltejs/kit`) |
| **Angular (Analog)** | `vite.config.ts` | `import analog from '@analogjs/vite-plugin-angular'` | `@analogjs/platform` in deps |
| **Vanilla** | `vite.config.ts` | *(no framework plugin detected)* | `vite` only in deps |

**Detection algorithm:**

1. Find `vite.config.*` in project root.
2. Read file contents and scan for plugin imports.
3. Match import patterns from the table above (most specific first).
4. If no plugin matched, fall back to `package.json` dependencies.
5. If still ambiguous, label as `vite` (generic).

**Special case: Laravel + Vite.** When `vite.config.*` coexists with `composer.json`
containing `laravel/framework`, the project is **PHP mode**. Vite is the asset bundler;
the app server is PHP-FPM. The host-proxy path is NOT activated. This is the single most
important disambiguation rule — it must run before any Node.js detection path.

---

## Port Detection from `package.json` Scripts (`--port` flags)

Frameworks often accept port overrides via CLI flags. The detection engine should
parse the `scripts.dev` (or equivalent) field for `--port`, `-p`, or `--port` patterns
before falling back to defaults.

| Framework | Script Field | Flag Pattern | Example |
|-----------|-------------|-------------|---------|
| Next.js | `scripts.dev` | `-p <port>` or `--port <port>` | `"dev": "next dev -p 3001"` |
| Vite | `scripts.dev` | `--port <port>` | `"dev": "vite --port 5174"` |
| Nuxt | `scripts.dev` | `--port <port>` | `"dev": "nuxt dev --port 3001"` |
| Astro | `scripts.dev` | `--port <port>` | `"dev": "astro dev --port 4322"` |
| SolidStart / TanStack Start | `scripts.dev` | `--port <port>` | `"dev": "vinxi dev --port 3001"` |
| Angular | `scripts.serve` / `scripts.start` | `--port <port>` | `"serve": "ng serve --port 4201"` |
| Storybook | `scripts.storybook` | `-p <port>` | `"storybook": "storybook dev -p 6007"` |
| Remix | `scripts.dev` | `--port <port>` | `"dev": "remix vite:dev --port 5174"` |
| NestJS | `scripts.start:dev` | `--port <port>` | `"start:dev": "nest start --watch --port 3001"` |
| Hono | *(varies by server file)* | *(no standard flag)* | *(user configures manually)* |
| Fresh (Deno) | `tasks.dev` | `--port <port>` (v2) | `"dev": "fresh dev --port 8001"` |

**Detection algorithm:**

1. Parse `package.json` and extract the relevant script field (e.g. `scripts.dev`).
2. Run a regex: `--port\s+(\d+)|-p\s+(\d+)` against the script value.
3. If a port number is found, use it instead of the framework default.
4. If no flag is found, fall back to the default port table below.

---

## Preview Port Defaults

Many frameworks use a different port for `preview` (production-like build) vs `dev`.
The detection engine should document both for completeness, though `dev` port is what
lerd reverse-proxies.

| Framework | Dev Port | Preview Port | Notes |
|-----------|---------|-------------|-------|
| Vite | 5173 | 4173 | `vite preview` |
| Next.js | 3000 | 3000 | `next start` (same port) |
| Nuxt | 3000 | 3000 | `nuxt preview` (same port) |
| SvelteKit | 5173 | 4173 | `vite preview` |
| Astro | 4321 | 4321 | `astro preview` (same port) |
| Angular | 4200 | 4200 | `ng serve` (same port) |
| Remix | 5173 | 4173 | `vite preview` |
| SolidStart | 3000 | 3000 | `vinxi preview` (same port) |
| TanStack Start | 3000 | 3000 | `vinxi preview` (same port) |
| Storybook | 6006 | 6006 | `storybook build -p 6006` |
| Fresh (Deno) | 8000 / 5173 | 8000 / 5173 | Depends on version |
| NestJS | 3000 | 3000 | `nest start` (same port) |
| RedwoodJS | 8910 | 8910 | Same port |

**lerd always proxies the dev port.** The preview port is documented for reference only.

---

## Port Environment Variables

Frameworks may read a port from an environment variable. When present, this overrides
the compiled default but is overridden by `--port` flags and `.lerd.yaml` config.

| Framework | Env Var(s) | Scope | Override Priority |
|-----------|-----------|-------|-------------------|
| Vite | `PORT` | Dev server | `--port` > `PORT` > default (5173) |
| Next.js | `PORT` | Dev + start | `-p` > `PORT` > default (3000) |
| Nuxt | `PORT`, `NUXT_PORT` | Dev + preview | `--port` > `NUXT_PORT` > `PORT` > default (3000) |
| SvelteKit | `PORT` | Dev (adapter-dependent) | `--port` > `PORT` > default (5173) |
| Astro | `PORT` | Dev | `--port` > `PORT` > default (4321) |
| Angular | `PORT` | Dev server | `--port` > `PORT` > default (4200) |
| SolidStart | `PORT` | Dev | `--port` > `PORT` > default (3000) |
| TanStack Start | `PORT` | Dev | `--port` > `PORT` > default (3000) |
| Remix | `PORT` | Dev | `--port` > `PORT` > default (5173) |
| NestJS | `PORT` | Dev + start | `--port` > `PORT` > default (3000) |
| Fresh (Deno) | `PORT` | Dev | `--port` > `PORT` > default (8000) |

**lerd's `.lerd.yaml` `proxy.port_env_key`** allows the user to specify which env var
holds the port. When set, lerd injects the port into that variable before running the
dev command. This is the recommended integration point — lerd should NOT parse env vars
from the framework; it should set them.

---

## Configuration Reference

```yaml
# .lerd.yaml — manual override (always takes precedence over auto-detection)
proxy:
  command: "bun run dev"     # dev command to run on host
  port: 5173                 # port the dev server binds to
  ssl: false                 # app serves TLS on its port
  port_env_key: "PORT"      # env var the port is injected as
  host_env_key: "HOST"      # env var the bind address is injected as
  inject_host: true          # inject HOST env var (default true)
```

---

## Edge Cases

- **No `vite.config.*` but has Vite in deps**: Check `package.json` `dependencies` and `devDependencies` for `vite`
- **Monorepo with workspace `dev` command**: The `dev` script may run multiple apps. Detection should note this and suggest linking individual packages
- **Framework not in registry**: Fall through to PHP detection (current behavior), show a hint: "Consider adding proxy: to .lerd.yaml for Node.js projects"
- **`node_modules` missing**: Detect but don't block — prompt `lerd setup` to install
- **Vite as bundler for Laravel**: When `vite.config.*` exists alongside `composer.json` with `laravel/framework`, treat as PHP mode (Vite is the asset bundler, not the app server)
- **Custom port in config**: Parse config files for port overrides before falling back to defaults
- **Bun projects**: Use `bun run dev` instead of `npm run dev` when Bun is detected
- **SSR frameworks**: Next.js, Nuxt, SvelteKit, Astro all run SSR dev servers. The detection is the same — reverse-proxy to the dev server port
- **Port already occupied**: If the default port is in use, either auto-allocate or prompt the user

---

## Reference: How PHP Framework Detection Works (for comparison)

PHP detection uses `internal/config/framework.go`:

1. `.lerd.yaml` `framework:` field → if set, use that (line 1396, `DetectFrameworkForDir`)
2. Scan all framework YAMLs (user-defined, store-installed, built-in) and run their `detect:` rules
3. Each `FrameworkRule` checks:
   - `file`: file must exist in project root (e.g. `artisan` for Laravel)
   - `composer`: package must be in `composer.json` `require` or `require-dev`
4. Multiple matches: non-Laravel wins (e.g. Statamic has `artisan` but is more specific)
5. Version detection: `composer.json` constraints → `version_file` + `version_pattern` regex → selects `<name>@<version>.yaml` from store

Node.js detection will follow a similar pattern but check `package.json` instead of `composer.json`, and config files instead of sentinel files.
