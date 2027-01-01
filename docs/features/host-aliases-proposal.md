# Feature Idea: Host Alias for Multi-Tenant SaaS Custom Domain Development

## Summary

Add a `host_aliases` field to `.lerd.yaml` that lets developers register additional hostnames for a site — both as bare labels (auto-suffixed with the configured TLD) and as full external domains (kept as-is). These aliases are merged into the nginx `server_name` directive and the container `/etc/hosts`, so a single local dev environment can simulate multi-domain setups without manual configuration.

This is especially useful for **multi-tenant SaaS applications** where each tenant has a custom domain (e.g., `shop.client-a.com`, `shop.client-b.org`) and the app resolves tenants by hostname.

---

## Motivation

When building multi-tenant SaaS platforms, developers need to test tenant resolution by hostname. The typical setup:

| Tenant | Production Domain | Local Simulation |
|--------|-------------------|------------------|
| Client A | `app.client-a.com` | `app.client-a.com` or `client-a.app.test` |
| Client B | `app.client-b.org` | `app.client-b.org` or `client-b.app.test` |

Currently in lerd, achieving this requires either:

1. **Manually editing nginx configs** after every `lerd link` (gets overwritten)
2. **Adding entries to `/etc/hosts`** manually (fragile, forgotten on reboot)
3. **Using only subdomain approach** (`client-a.app.test`) which doesn't test real custom domain behavior

None of these capture the full production behavior where the app receives requests on completely different domain names.

---

## Proposed `.lerd.yaml` Configuration

```yaml
domains:
  - myapp                  # → myapp.test (primary)
  - tenant-a               # → tenant-a.test (additional local domain)
  - tenant-b               # → tenant-b.test (additional local domain)

# External hostnames this site responds to (production custom domains).
# These are full domains containing a dot, kept as-is (no TLD appended).
# Used for multi-tenant SaaS apps that resolve tenants by hostname.
# WARNING: bare labels here are redundant with domains: — use domains: instead.
host_aliases:
  - custom.domain.com      # → custom.domain.com (kept as-is)
  - client-a.app.org       # → client-a.app.org (kept as-is)
```

### When to use `domains:` vs `host_aliases:`

| Use case | Field | Example |
|----------|-------|---------|
| Primary local domain | `domains:` | `myapp` → `myapp.test` |
| Additional local domains (same deployment) | `domains:` | `api` → `api.test` |
| Production custom domains (external) | `host_aliases:` | `shop.client.com` → `shop.client.com` |

**Rule of thumb:** If it ends with your project's TLD (`.test`), use `domains:`. If it's a real external domain, use `host_aliases:`.

### Resolution Rules

| Input | Contains `.` | Ends with TLD | Result |
|-------|-------------|---------------|--------|
| `tenant-a` | No | No | `tenant-a.test` (TLD appended) — but prefer `domains:` for this |
| `custom.domain.com` | Yes | No | `custom.domain.com` (kept as-is) |
| `myapp.test` | Yes | Yes | `myapp.test` (kept as-is) |

---

## What Changes in lerd

### 1. Config Layer (`internal/config/project.go`)

Add `HostAliases []string` field to `ProjectConfig`:

```go
type ProjectConfig struct {
    Domains     []string     `yaml:"domains,omitempty"`
    HostAliases []string     `yaml:"host_aliases,omitempty"`
    // ... existing fields
}
```

### 2. Link Command (`internal/cli/link.go`)

During `lerd link`, merge `host_aliases` into the site's domain list:

- Bare labels → append TLD (e.g., `tenant-a` → `tenant-a.test`)
- Full domains → keep as-is (e.g., `shop.client.com`)
- Deduplicate against existing domains
- Skip duplicates already present

The merged domains are written to:
- **sites.yaml** (site registry)
- **nginx vhost** (`server_name` directive with wildcards)
- **container /etc/hosts** (via `WriteContainerHosts`)

#### CLI Flag: `--host-alias`

Add host aliases directly from the command line without editing `.lerd.yaml`:

```bash
lerd link --host-alias tenant-a --host-alias custom.domain.com
```

The flag is repeatable. Resolution rules match `.lerd.yaml`:
- Bare labels get the TLD appended
- Full domains (containing a dot) are kept as-is

### 3. Nginx Generation (`internal/nginx/manager.go`)

No changes needed — `serverNamesWithWildcards()` already takes the full domain list and generates `domain *.domain` pairs. Host aliases are simply additional entries in that list.

### 4. Container Hosts (`internal/podman/hosts.go`)

No changes needed — `renderContainerHosts()` already iterates `site.Domains` and writes entries for each. Host aliases that are full domains get proper entries automatically.

### 5. DNS Resolution

| Domain Type | Resolved By | Action Needed |
|-------------|-------------|---------------|
| `*.test` (TLD domains) | lerd-dns (dnsmasq) | Auto — no action |
| Full external domains | lerd-dns (dnsmasq) | Auto — individual `address=` entries added during `lerd link` |

External domains (host_aliases containing a dot) are automatically resolved by dnsmasq via individual `address=` entries written during `lerd link`. No manual `/etc/hosts` entry is needed for `.test` TLD or for domains resolved by lerd-dns.

### 6. MCP Server (`internal/mcp/server.go`)

The MCP `site` tool gains two new actions for managing host aliases in `.lerd.yaml`:

#### `host_alias_add`

Adds a host alias to the project's `.lerd.yaml` and merges it into the site's live domain list immediately (nginx, DNS, container hosts all pick it up).

```json
{
  "name": "site",
  "arguments": {
    "action": "host_alias_add",
    "host_alias": "custom.domain.com",
    "path": "/path/to/project"
  }
}
```

#### `host_alias_remove`

Removes a host alias from `.lerd.yaml` and from the site's live domain list.

```json
{
  "name": "site",
  "arguments": {
    "action": "host_alias_remove",
    "host_alias": "custom.domain.com",
    "path": "/path/to/project"
  }
}
```

#### Updated `domain_add` / `domain_remove`

Both actions now accept full external domains (containing a dot) in addition to bare labels:

- `domain_add(name: "custom.domain.com")` → adds as external domain (no TLD appended)
- `domain_add(name: "tenant-a")` → adds as TLD domain (`tenant-a.test`)
- `domain_remove(name: "custom.domain.com")` → removes external domain

#### Updated `link`

The MCP `link` action now merges `host_aliases` from `.lerd.yaml` into the site's domain list, matching the CLI behavior.

---

## UI/UX: Domain Management in Dashboard

The existing `DomainModal` in the lerd dashboard (`internal/ui/web/src/modals/DomainModal.svelte`) handles domain CRUD. To support host_aliases, the modal needs to be extended:

### Current Behavior
- Lists domains with TLD stripped (shows labels only)
- Add/edit/remove domain labels
- TLD appended automatically from `$status.dns.tld`

### Proposed Extension

Add a toggle or section to distinguish between **TLD domains** (auto-suffixed) and **external domains** (kept as-is):

```
┌─────────────────────────────────────────────┐
│  Domain Management                          │
├─────────────────────────────────────────────┤
│                                             │
│  TLD Domains (*.test)                       │
│  ┌─────────────────────────────┐            │
│  │ myapp              ✏️ 🗑️   │            │
│  │ tenant-a           ✏️ 🗑️   │            │
│  │ tenant-b           ✏️ 🗑️   │            │
│  └─────────────────────────────┘            │
│  + Add domain label                         │
│                                             │
│  External Domains (custom)                  │
│  ┌─────────────────────────────┐            │
│  │ custom.domain.com   ✏️ 🗑️   │            │
│  │ client-a.app.org    ✏️ 🗑️   │            │
│  └─────────────────────────────┘            │
│  + Add external domain                      │
│                                             │
├─────────────────────────────────────────────┤
│  ℹ️ External domains need manual DNS setup   │
│    (/etc/hosts or real DNS)                 │
├─────────────────────────────────────────────┤
│              [Close]                        │
└─────────────────────────────────────────────┘
```

### API Changes

Extend existing endpoints:

| Endpoint | Change |
|----------|--------|
| `POST /api/sites/<domain>/domain:add?name=<name>` | Accept full domains (contains `.`) — skip TLD append |
| `POST /api/sites/<domain>/domain:edit?old=&new=` | Same logic for edit |
| `POST /api/sites/<domain>/domain:remove?name=<name>` | No change needed |

The backend distinguishes TLD vs external domains by checking if the input contains a `.`:
- No dot → label → append TLD → store in domains
- Has dot → full domain → keep as-is → store in domains

This is consistent with the `.lerd.yaml` `host_aliases` resolution logic.

---

## Use Case: Multi-Tenant SaaS

### Scenario

A SaaS platform hosts online stores for multiple tenants. Each tenant has its own custom domain:

```yaml
# .lerd.yaml
domains:
  - platform
host_aliases:
  - shop.tenant-a.com      # → shop.tenant-a.com (production custom domain)
  - shop.tenant-b.org      # → shop.tenant-b.org (production custom domain)
```

### Tenant Resolution Code

```typescript
// src/lib/tenant-resolver.ts
function resolveTenant(request: Request): Tenant | null {
  const host = new URL(request.url).hostname;
  
  // 1. Check custom domain (e.g., "shop.tenant-a.com")
  const byDomain = db.select().from(tenants)
    .where(eq(tenants.customDomain, host)).get();
  if (byDomain) return byDomain;
  
  // 2. Check subdomain (e.g., "tenant-a" from "tenant-a.platform.test")
  const subdomain = host.split('.')[0];
  const bySubdomain = db.select().from(tenants)
    .where(eq(tenants.subdomain, subdomain)).get();
  if (bySubdomain) return bySubdomain;
  
  return null; // main platform
}
```

### What the Developer Gets

After `lerd link`, all these URLs work locally:

| URL | Resolves To | Tenant |
|-----|-------------|--------|
| `http://platform.test` | nginx → app | Main platform |
| `http://tenant-a.platform.test` | nginx → app (wildcard subdomain) | Tenant A |
| `http://tenant-b.platform.test` | nginx → app (wildcard subdomain) | Tenant B |
| `http://shop.tenant-a.com` | nginx → app (host_alias + dnsmasq) | Tenant A |
| `http://shop.tenant-b.org` | nginx → app (host_alias + dnsmasq) | Tenant B |

---

## Edge Cases & Considerations

1. **Domain conflicts**: If a host_alias conflicts with another site's domain, the existing conflict detection in `DomainModal` handles this (shows amber warning, "used by X").

2. **Worktrees**: Host aliases should propagate to worktree vhosts (each worktree gets its own vhost with the same aliases).

3. **HTTPS/TLS**: Full external domains won't get automatic TLS certificates (mkcert only handles `*.test`). This is expected — production domains use Let's Encrypt.

4. **SyncProjectDomains**: The existing sync function strips TLD from domains before writing back to `.lerd.yaml`. Host aliases that are full external domains should be preserved as-is (not stripped).

5. **`.lerd.yaml` merging**: When `lerd link` reads domains from `.lerd.yaml`, it should merge `domains` and `host_aliases` into a single list, with `domains` taking priority for the primary domain.

---

## Testing Plan

1. **Unit tests**: Add tests for host alias resolution logic (bare label → TLD, full domain → as-is)
2. **Integration tests**: Verify nginx `server_name` includes all aliases after `lerd link`
3. **Container hosts**: Verify `/etc/hosts` in containers includes all aliases
4. **Dashboard UI**: Verify DomainModal shows both TLD and external domains correctly

---

## Related Issues / Discussions

- Custom domain per tenant (multi-tenant SaaS use case)
- Framework auto-detection for Node.js/Vite projects (separate feature)

---

## Tutorial: Using Host Aliases

This section provides a step-by-step guide for using the host_aliases feature.

### Prerequisites

- lerd installed and running (`lerd start`)
- A project linked with `lerd link`

### Step 1: Configure `.lerd.yaml`

Add `host_aliases` to your project's `.lerd.yaml`:

```yaml
domains:
  - myapp                  # Primary domain → myapp.test
js_runtime: bun            # or node, php, etc.

# Additional hostnames this site responds to
host_aliases:
  - tenant-a               # → tenant-a.test (bare label, TLD appended)
  - tenant-b               # → tenant-b.test
  - custom.domain.com      # → custom.domain.com (full domain, kept as-is)
```

### Step 2: Re-link Your Project

```bash
cd /path/to/your/project
lerd link
```

After linking, lerd will:
1. Merge `domains` and `host_aliases` into a single list
2. Generate nginx vhost with all domains in `server_name`
3. Update container `/etc/hosts` with all domains
4. Update dnsmasq config (for `*.test` domains, auto-resolved)

### Step 3: Verify Nginx Configuration

```bash
cat ~/.local/share/lerd/nginx/conf.d/myapp.test.conf | grep server_name
```

Expected output:
```
server_name myapp.test *.myapp.test tenant-a.test *.tenant-a.test tenant-b.test *.tenant-b.test custom.domain.com *.custom.domain.com;
```

### Step 4: Test DNS Resolution

```bash
# TLD domains (*.test) - auto-resolved by lerd-dns
resolvectl query tenant-a.test
resolvectl query tenant-b.test

# External domains - resolved via /etc/hosts or real DNS
resolvectl query custom.domain.com
```

### Step 5: Test HTTP Access

```bash
curl -s -o /dev/null -w "%{http_code}" http://myapp.test      # Should work
curl -s -o /dev/null -w "%{http_code}" http://tenant-a.test   # Should work
curl -s -o /dev/null -w "%{http_code}" http://tenant-b.test   # Should work
curl -s -o /dev/null -w "%{http_code}" http://custom.domain.com  # Needs /etc/hosts
```

### Step 6: Managing Domains via Dashboard

1. Open lerd dashboard at `http://lerd.localhost:7073`
2. Click on your site
3. Click on the domain name in the header to open DomainModal
4. You'll see two sections:
   - **TLD domains** (e.g., `myapp`, `tenant-a`, `tenant-b`) - shown with `.{tld}` suffix
   - **External domains** (e.g., `custom.domain.com`) - shown as-is
5. Use the input at the bottom to add new domains:
   - Enter a label (e.g., `tenant-c`) → adds as TLD domain
   - Enter a full domain (e.g., `another.com`) → adds as external domain
6. Use edit/remove buttons to manage existing domains

### Step 7: Editing Domains via API

```bash
# Add a TLD domain
curl -X POST "http://localhost:7073/api/sites/myapp.test/domain:add?name=tenant-c" \
  -H "X-Lerd-CSRF: 1"

# Add an external domain
curl -X POST "http://localhost:7073/api/sites/myapp.test/domain:add?name=staging.app.com" \
  -H "X-Lerd-CSRF: 1"

# Edit a domain
curl -X POST "http://localhost:7073/api/sites/myapp.test/domain:edit?old=tenant-c&new=tenant-d" \
  -H "X-Lerd-CSRF: 1"

# Remove a domain
curl -X POST "http://localhost:7073/api/sites/myapp.test/domain:remove?name=tenant-d" \
  -H "X-Lerd-CSRF: 1"
```

### Domain Resolution Rules

| Input | Contains `.` | Ends with TLD | Result |
|-------|-------------|---------------|--------|
| `tenant-a` | No | No | `tenant-a.test` (TLD appended) |
| `custom.domain.com` | Yes | No | `custom.domain.com` (kept as-is) |
| `myapp.test` | Yes | Yes | `myapp.test` (kept as-is) |

### DNS Resolution

| Domain Type | Resolved By | Action Needed |
|-------------|-------------|---------------|
| `*.test` (TLD domains) | lerd-dns (dnsmasq) | Auto - no action |
| External domains | `/etc/hosts` or real DNS | Manual entry |

For external domains, add entries to `/etc/hosts`:

```bash
echo "127.0.0.1 custom.domain.com staging.app.com" | sudo tee -a /etc/hosts
```

### Troubleshooting

**Problem: Domain returns 404 or connection refused**
- Check if nginx vhost includes the domain: `grep server_name ~/.local/share/lerd/nginx/conf.d/*.conf`
- Check if domain resolves: `resolvectl query <domain>`
- For external domains, check `/etc/hosts` entry

**Problem: Domain conflicts with another site**
- The DomainModal shows amber warning with "used by X" label
- Remove the conflicting domain from the other site first

**Problem: dnsmasq not resolving external domains**
- Restart lerd-dns: `systemctl --user restart lerd-dns`
- Check dnsmasq config: `cat ~/.local/share/lerd/dnsmasq/lerd.conf`

---

---

## Implementation Status

| Component | Status | Details |
|-----------|--------|---------|
| `HostAliases` field in `ProjectConfig` | Done | `internal/config/project.go:106` |
| Domain resolution helper (`ResolveHostAlias`) | Done | `internal/config/project.go` — shared by CLI, MCP, and tests |
| CLI `link` merges host_aliases from `.lerd.yaml` | Done | `internal/cli/link.go:226-257` |
| CLI `--host-alias` flag on `lerd link` | Done | `internal/cli/link.go:73` — repeatable flag |
| MCP `domain_add` / `domain_remove` for external domains | Done | `internal/mcp/server.go` — detects full domains (contains dot) |
| MCP `host_alias_add` / `host_alias_remove` actions | Done | `internal/mcp/server.go` — manages `.lerd.yaml` + live domains |
| MCP `link` merges host_aliases from `.lerd.yaml` | Done | `internal/mcp/server.go` |
| DNS (dnsmasq) auto-resolves external domains | Done | `internal/dns/setup_common.go:376-395` |
| Container `/etc/hosts` includes all domains | Done | `internal/podman/hosts.go` — iterates `site.Domains` |
| Nginx `server_name` includes all domains | Done | `internal/nginx/manager.go` — `serverNamesWithWildcards()` |
| Unit tests for `ResolveHostAlias` | Done | `internal/config/project_test.go` |
| YAML round-trip tests for `HostAliases` | Done | `internal/config/project_test.go` |
| Dashboard UI DomainModal extension | Pending | See UI/UX section above |

*This proposal is based on real-world usage building a multi-tenant donation platform where each tenant (Islamic foundation) needs to be accessible via their own custom domain during local development.*
