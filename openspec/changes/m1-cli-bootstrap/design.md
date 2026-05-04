# M1 CLI Bootstrap — Design

## Approach

The CLI follows the hexagonal architecture mandated by `docs/CLI_CONVENTIONS.md`: domain-layer port interfaces and error sentinels in `cli/internal/domain/` (stdlib only), infrastructure adapters in `cli/internal/infra/` (Docker SDK, filesystem, crypto), and Cobra commands in `cli/cmd/hm/` as inbound adapters. Configuration is loaded once at command startup by a `cli/internal/config/` loader built on koanf with file → env → flag precedence, matching the WorkFort convention. All Docker interaction goes through `github.com/docker/docker/client` constructed with `client.WithAPIVersionNegotiation()`; the binary never shells out to `docker`.

`hm init` walks five steps (preflight → swarm init → network create → secrets → certs) sequentially. Each step calls a small port (`SwarmManager.Init`, `NetworkManager.Create`, `SecretManager.Create`, `CertGenerator.Generate`) and translates Docker SDK `errdefs.IsAlreadyExists(err)` into a "skipped" status so the operation is idempotent. Output is a fixed-column text table written to stdout; structured JSON logs go to stderr only when `--log-format=json` is passed.

`hm deploy` reuses the Docker client to deploy a stack file via the SDK's stack-deploy code path (compose-on-Swarm). It reads the `postgres_password` secret value back from the Swarm Raft store and injects it (along with `APP_DOMAIN` and `APP_IMAGE`) into the deploy environment so compose `${VAR}` interpolation resolves correctly. After the deploy call returns, a polling loop inspects each service in the stack via the SDK until the success condition (running == desired and, where defined, health == healthy) holds for at least 5 consecutive seconds, or the configured timeout (default 120s) elapses.

`hm status` in M1 is a stub: the command is registered so the public surface is stable, but the handler prints `hm status: not yet implemented (ships in M3)` to stderr and exits with code 64. The full implementation lands with the dashboard shell in M3.

## Components Affected

This change creates an entirely new top-level module. No existing files outside `cli/` are modified.

- `cli/go.mod` — new Go module `github.com/kazw/docker-deployment/cli` (or whatever the org path is — confirmed during Task 1)
- `cli/.mise.toml` — `build`, `test`, `lint`, `test-e2e` tasks
- `cli/cmd/hm/main.go` — entry point, wires root command + signal-aware context
- `cli/cmd/hm/root.go`, `init.go`, `deploy.go`, `status.go`, `version.go` — Cobra command files
- `cli/internal/domain/` — `errors.go` (sentinels), `ports.go` (interfaces), `types.go` (DTOs like `BootstrapReport`, `DeployResult`)
- `cli/internal/config/` — koanf loader, XDG path resolver, struct definition
- `cli/internal/infra/dockerc/` — Docker client factory + Swarm/Network/Secret/Stack adapters
- `cli/internal/infra/certgen/` — `crypto/x509` self-signed cert generator
- `cli/internal/infra/secretgen/` — `crypto/rand` hex secret generator
- `cli/internal/printer/` — fixed-column table writer for the bootstrap and deploy summaries
- `cli/tests/e2e/` — separate Go module for end-to-end DinD tests
- `docs/DEPLOYMENT.md` — appended section pointing operators at the CLI as the recommended bootstrap path; manual steps remain documented as the alternative

## Risks

- **Docker SDK version drift.** The Docker module re-tagged its package paths several times across recent releases. Mitigation: pin `github.com/docker/docker` to a known-good v25+ release in `go.mod`, verify import paths during Task 1, and lock with `go.sum`. Re-verify at every dependency bump.
- **Stack-deploy SDK ergonomics.** The `docker` CLI's `stack deploy` command does compose interpolation client-side before calling the daemon. The SDK exposes lower-level service-create primitives but does not expose a single "deploy this compose file" call. Mitigation: vendor or import the compose loader (`github.com/compose-spec/compose-go`) to parse and interpolate the stack file in-process, then create services via the SDK. Confirmed during Task 5; if vendoring proves heavy, the fallback is to wrap the `docker stack deploy` binary as a SHOULD-FIX deviation with a follow-up to remove it.
- **DinD CI overhead.** End-to-end tests against Docker-in-Docker are slow and flaky in shared runners. Mitigation: keep the e2e suite small (one happy-path run + one idempotency rerun), tag with a build tag so unit tests stay fast, run e2e in its own CI workflow on PRs touching `cli/`.
- **Secret material in process memory.** `hm deploy` reads the `postgres_password` Swarm secret to populate `POSTGRES_PASSWORD` in the deploy environment. That value lives in process memory and in environment variables passed to the Docker SDK call. Mitigation: zero the byte slice after the deploy call returns, never log the value, exclude it from any structured log fields. Documented in REQ-19; verified by the no-leak scenario test.
- **Idempotent error classification.** The "already exists" condition is signaled differently across the SDK: some endpoints return `errdefs.IsConflict(err)`, others return a `409` HTTP status. Mitigation: a single `cli/internal/infra/dockerc/errs.go` helper maps both forms to a domain-level "exists" signal so each adapter does not have to reason about it.

## Alternatives Considered

- **Shell out to the `docker` binary instead of using the SDK.** Simpler to write, no version-pinning gymnastics. Rejected because the spec (REQ-10) prohibits it: shelling out couples the CLI to whatever `docker` happens to be on `PATH`, makes structured error handling brittle (parsing stderr text), and complicates testing. The SDK is more code but produces a self-contained binary.
- **Embed `docker stack deploy` as a vendored Go package.** The Docker CLI's stack-deploy logic is in `github.com/docker/cli/cli/command/stack`, which depends on a large slice of the `docker` CLI codebase. Rejected as too heavy; using `compose-go` to parse and the SDK to apply gives the same outcome with a fraction of the dependency surface.
- **Store secrets in the config file instead of as Docker secrets.** Rejected; violates REQ-19 (no secret material on disk outside the Swarm Raft store) and defeats the purpose of using Swarm secrets at all.
- **Implement `hm status` fully in M1.** Tempting because the bootstrap path naturally produces some health information. Rejected because the dashboard shell (M3) defines what "system status" means in HarbourMaster terms (Docker socket reachable, Swarm state, service counts, PostgreSQL `pg_isready`); shipping a half-version in M1 means refactoring it in M3. The stub keeps the command surface stable without committing to wire format.
- **Use viper instead of koanf for config.** Rejected; CLI conventions specify koanf, and koanf's smaller surface (no global state, no implicit env-var binding) is a better fit for a single-binary CLI.
