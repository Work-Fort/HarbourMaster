# CLI Conventions

Go conventions for the HarbourMaster CLI (`hm`), based on WorkFort's standards from the WorkFort skills repository. This document defines the architectural rules, library choices, testing patterns, build processes, and development workflow for the CLI.

For overall project architecture, see [ARCHITECTURE.md](ARCHITECTURE.md) (section 11 covers the CLI's role). For the admin microservice the CLI bootstraps and interacts with, see [ADMIN_SERVICE_PLAN.md](ADMIN_SERVICE_PLAN.md).

---

## Table of Contents

- [1. Overview](#1-overview)
- [2. Directory Structure](#2-directory-structure)
- [3. Architectural Rules](#3-architectural-rules)
- [4. Library Stack](#4-library-stack)
- [5. Configuration](#5-configuration)
- [6. Testing Conventions](#6-testing-conventions)
- [7. Error Handling](#7-error-handling)
- [8. Build and Release](#8-build-and-release)
- [9. Mise Tasks](#9-mise-tasks)
- [10. Frontend Embedding](#10-frontend-embedding)
- [11. CLI Command Structure](#11-cli-command-structure)
- [12. Commit Conventions](#12-commit-conventions)
- [13. Development Workflow](#13-development-workflow)

---

## 1. Overview

The HarbourMaster CLI (`hm`) follows WorkFort's Go conventions from the WorkFort skills repository. It is a first-class citizen that grows alongside the web UI.

The CLI serves two primary roles in the HarbourMaster ecosystem:

1. **Bootstrapping** — Handles the initial Docker Swarm setup that must happen before the HarbourMaster admin service can run (Swarm init, overlay networks, secrets, TLS certificates, stack deployment, initial admin user creation).

2. **Day-to-day operations** — Provides a terminal-friendly interface for operators who prefer CLI over the web UI, communicating with the HarbourMaster API for service scaling, deployments, backups, Traefik configuration, and diagnostics.

The CLI produces a single static binary (`CGO_ENABLED=0`) with no runtime dependencies on the target server, cross-compiled for Linux and macOS on both amd64 and arm64 architectures.

---

## 2. Directory Structure

```
cli/
  cmd/
    hm/              # Main entry point
      main.go
  internal/
    domain/           # Types, error sentinels, port interfaces (ZERO infra deps, stdlib only)
    infra/            # Adapters: Docker client, HarbourMaster API client, filesystem
    config/           # koanf + XDG paths
  web/                # Optional embedded UI assets (build tag controlled)
    embed.go          # //go:build !ui — empty embed (dev mode)
    embed_ui.go       # //go:build ui — //go:embed all:dist (production)
    dist/
      .gitkeep
  go.mod
  go.sum
  .mise.toml          # Task runner config
```

The `internal/` directory enforces Go's compiler-level encapsulation — packages under `internal/` cannot be imported by external modules, keeping the CLI's domain and infrastructure layers private.

The `web/` directory supports optional frontend embedding via build tags (see [section 10](#10-frontend-embedding)).

---

## 3. Architectural Rules

Derived from the WorkFort `go-service-architecture` skill. These rules mirror the hexagonal architecture used by the HarbourMaster admin microservice (see [ARCHITECTURE.md, section 5](ARCHITECTURE.md#5-hexagonal-architecture)) but adapted for Go idioms.

- **Dependency always inward** — `internal/domain/` imports nothing from `internal/infra/`. Domain packages depend only on the standard library.

- **Port interfaces defined in `internal/domain/`**, implementations in `internal/infra/` — This is the Go equivalent of the Ruby port/adapter pattern used in the admin service's Rails engines.

- **Keep ports small** — 5-7 methods maximum per interface. Go's implicit interface satisfaction makes small interfaces natural and composable.

- **No service layer unless business logic emerges** — Start with commands calling ports directly. Extract a service layer only when orchestration logic between multiple ports appears.

- **Every port method takes `ctx context.Context` as first parameter** — Enables cancellation propagation, timeout enforcement, and request-scoped values throughout the call chain.

- **Error sentinels in domain, wrapping in infra** — Domain defines the error constants (e.g., `ErrServiceNotFound`); infra wraps them with context using `fmt.Errorf`.

- **IDs generated at infra layer** — Domain types accept IDs but never generate them. The infra layer (Docker, API responses) is the source of identity.

---

## 4. Library Stack

| Library | Purpose |
|---------|---------|
| [cobra](https://github.com/spf13/cobra) | CLI framework (commands, flags, help generation) |
| [koanf](https://github.com/knadh/koanf) | Configuration (file + env, env wins) |
| [docker/docker/client](https://pkg.go.dev/github.com/docker/docker/client) | Docker Engine SDK for Swarm operations |
| `net/http` (stdlib) | HarbourMaster API client |
| `slog` (stdlib) | Structured logging (JSON output) |

**No testify/mocks** — standard library `testing` only. This matches WorkFort convention and avoids the dependency sprawl that assertion libraries introduce.

The library choices parallel the admin microservice's stack: Docker SDK maps to the `docker-api` Ruby gem, `net/http` maps to Faraday, and cobra commands map to Rails controllers as inbound adapters.

---

## 5. Configuration

- **XDG-compliant paths:**
  - Config file: `$XDG_CONFIG_HOME/hm/config.yaml` (defaults to `~/.config/hm/config.yaml`)
  - State directory: `$XDG_STATE_HOME/hm/` (defaults to `~/.local/state/hm/`)

- **Koanf load order:** File first, then environment variables. Environment always wins, enabling easy overrides in CI and container environments.

- **Config file stores:**
  - HarbourMaster API URL (the admin service endpoint, e.g., `https://admin.example.com`)
  - Auth token for API access
  - Docker socket path (defaults to `/var/run/docker.sock`)
  - Default timeouts for API and Docker operations

Example `config.yaml`:

```yaml
api:
  url: https://admin.example.com
  token: hm_xxxxxxxxxxxx
docker:
  socket: /var/run/docker.sock
timeouts:
  api: 30s
  docker: 60s
```

Environment variable overrides follow the pattern `HM_<SECTION>_<KEY>` (e.g., `HM_API_URL`, `HM_DOCKER_SOCKET`).

---

## 6. Testing Conventions

- **Standard library `testing` only** — No testify, no gomock. This matches the admin microservice's preference for minimal testing dependencies (the admin service uses RSpec but avoids mocking libraries in favor of injected doubles).

- **Table-driven tests with `t.Run` subtests** — Every test function uses the `tests := []struct{...}` pattern with named subtests for clear failure output.

- **Test files alongside source** — `_test.go` files live in the same package as the code they test. No separate `test/` directory for unit tests.

- **Test fixtures return port interfaces, never concrete adapters** — Factory functions in test helpers return the interface type, ensuring tests depend on contracts, not implementations.

- **E2E tests in separate `tests/e2e/` with own `go.mod`** — Isolates E2E dependencies (which may include heavier test infrastructure) from the main module.

- **Race detector on all E2E tests** — Always run with `-race` flag to catch data races in concurrent Docker and API operations.

- **E2E daemon harness with orphan-process hardening:**
  - `Setpgid` for process group isolation
  - `*os.File` stderr (not `bytes.Buffer`) to avoid buffering issues
  - Negative-pid kill (`syscall.Kill(-pid, ...)`) to clean up process groups
  - `WaitDelay` to enforce maximum shutdown time

---

## 7. Error Handling

Error handling follows the hexagonal boundary pattern, mapping errors across architectural layers.

- **Domain defines sentinel errors:**

```go
// internal/domain/errors.go
var (
    ErrServiceNotFound  = errors.New("service not found")
    ErrScaleOutOfRange  = errors.New("replica count out of range")
    ErrBackupNotFound   = errors.New("backup not found")
    ErrSwarmNotInit     = errors.New("docker swarm not initialized")
    ErrAPIUnreachable   = errors.New("harbourmaster api unreachable")
    ErrUnauthorized     = errors.New("unauthorized: invalid or expired token")
)
```

- **Infra wraps errors with context:**

```go
// internal/infra/docker.go
func (d *DockerAdapter) ScaleService(ctx context.Context, name string, replicas int) error {
    // ...
    if err != nil {
        return fmt.Errorf("scaling service %s to %d replicas: %w", name, replicas, err)
    }
    return nil
}
```

- **Go 1.26+ `errors.AsType[T]` for type-safe error handling** — Use the generic form instead of the two-argument `errors.As` where the error type carries structured information.

- **CLI maps domain errors to user-friendly messages and exit codes:**

| Domain Error | Exit Code | User Message |
|-------------|-----------|--------------|
| `ErrServiceNotFound` | 1 | `Error: service "foo" not found in the Swarm` |
| `ErrScaleOutOfRange` | 1 | `Error: replica count must be between 0 and 100` |
| `ErrSwarmNotInit` | 2 | `Error: Docker Swarm is not initialized. Run "hm init" first.` |
| `ErrAPIUnreachable` | 3 | `Error: cannot reach HarbourMaster API at <url>` |
| `ErrUnauthorized` | 4 | `Error: authentication failed. Run "hm login" to refresh your token.` |

---

## 8. Build and Release

Derived from the WorkFort `go-github-workflows` skill.

- **Cross-compilation with `CGO_ENABLED=0`** for all platforms — produces fully static binaries with no system library dependencies.

- **Build targets:**

| OS | Architecture |
|----|-------------|
| linux | amd64 |
| linux | arm64 |
| darwin | amd64 |
| darwin | arm64 |
| windows | amd64 |

- **Compression:** xz-9 for Linux and macOS archives, zip for Windows, with SHA256 checksums for all artifacts.

- **Auto-tagging via conventional commits** — Version bumps derived from commit message prefixes (`feat:` = minor, `fix:` = patch, `BREAKING CHANGE` = major).

- **GitHub Actions versions:**

| Action | Version |
|--------|---------|
| `actions/checkout` | v6 |
| `actions/setup-go` | v5 |
| `jdx/mise-action` | v3 |

- **Pre-release workflow** for manual builds from any branch — enables testing release artifacts before merging to main.

---

## 9. Mise Tasks

All build operations go through mise (never raw `go` commands). This ensures consistent build flags, environment variables, and tool versions across all developer machines and CI.

```toml
[tasks.build]
run = "go build -o bin/hm ./cmd/hm"

[tasks.test]
run = "go test ./..."

[tasks.lint]
run = "golangci-lint run"

[tasks.release]
run = "goreleaser release --clean"
```

---

## 10. Frontend Embedding

Build tags control whether compiled UI assets are embedded in the binary. This follows the WorkFort convention for optional frontend inclusion.

- **`-tags ui`** = production mode — Assets from `web/dist/` are embedded via `//go:embed all:dist`. The CLI can serve the HarbourMaster dashboard directly without a separate web server.

- **No tag** = dev mode — `embed.go` provides an empty filesystem. In development, the CLI reverse-proxies to a separate frontend dev server for hot reloading.

**Rules:**
- Only embed `dist/` output (compiled assets), never source files or `node_modules/`
- The standard build tag is `ui`, NOT `spa`
- `embed.go` uses `//go:build !ui` (negative constraint)
- `embed_ui.go` uses `//go:build ui` (positive constraint)

```go
// web/embed.go
//go:build !ui

package web

import "io/fs"

// Assets returns an empty filesystem in dev mode.
var Assets fs.FS
```

```go
// web/embed_ui.go
//go:build ui

package web

import "embed"

//go:embed all:dist
var Assets embed.FS
```

---

## 11. CLI Command Structure

The command tree covers the three infrastructure domains managed by the HarbourMaster admin service (Apps, Traefik, Postgres) plus bootstrap and status commands.

```
hm init                                    # Bootstrap Docker Swarm
hm deploy                                  # Deploy HarbourMaster stack
hm status                                  # System health summary

hm services                                # List all Swarm services
hm logs <service>                          # Tail service logs
hm scale <svc> <n>                         # Scale service replicas
hm deploy <svc> <img>                      # Rolling deploy with new image
hm rollback <svc>                          # Rollback to previous version

hm traefik config                          # Show current Traefik config
hm traefik routers                         # List routers
hm traefik set-rate-limit <router> <avg> <burst>
hm traefik rotate-cert

hm db status                               # PostgreSQL health
hm db connections                          # Active connections
hm db backup                               # Trigger backup
hm db restore <id>                         # Restore from backup
hm db backups                              # List backups
```

Commands map to the admin microservice's three engines:
- `hm services`, `hm logs`, `hm scale`, `hm deploy`, `hm rollback` map to the **Apps engine** (`ContainerOrchestrator` port)
- `hm traefik *` maps to the **Traefik engine** (`ProxyConfigProvider` port)
- `hm db *` maps to the **Postgres engine** (`BackupManager` port)

Bootstrap commands (`hm init`, `hm deploy`, `hm status`) interact directly with Docker via the Docker SDK, bypassing the API since the admin service may not yet be running.

---

## 12. Commit Conventions

Following WorkFort `dev-workflow-agents` standards.

- **Format:** `<type>(<scope>): <description>`
- **Types:** `feat`, `fix`, `docs`, `refactor`, `test`, `chore`, `ci`
- **Scopes:** `cli`, `cli/docker`, `cli/traefik`, `cli/db`
- **TDD flow:** write test, verify failure, implement, verify pass, commit

Examples:

```
feat(cli): add hm init command for Swarm bootstrap
fix(cli/docker): handle missing Docker socket gracefully
test(cli/db): add table-driven tests for backup list parsing
docs(cli): document XDG config path resolution
refactor(cli/traefik): extract rate limit validation to domain
```

---

## 13. Development Workflow

Following the WorkFort assessor pattern for implementation quality.

- **Every spec requirement must have a corresponding task** — No undocumented work. Each CLI command and feature traces back to a requirement.

- **Plans include full code blocks, not pseudocode** — Implementation plans contain compilable Go code, not hand-waving. Reviewers can verify correctness before implementation begins.

- **External API calls verified against docs** — Every Docker Engine API or HarbourMaster API call is cross-referenced with the official documentation. Docker Engine API v1.44+ is required (Docker 29.x ships v1.47).

- **Package dependencies verified** — Each new dependency is checked for security advisories, license compatibility (MIT/BSD/Apache-2.0), and necessity (prefer stdlib where possible).

- **E2E tests required for new features** — Every new command must include an E2E test in `tests/e2e/` that exercises the full code path.

- **Findings tagged by severity:**
  - `MUST FIX` — Blocking issues (incorrect behavior, security vulnerabilities, data loss risks)
  - `SHOULD FIX` — Important improvements (error messages, edge cases, performance)
  - `NICE TO HAVE` — Polish items (output formatting, help text improvements)
