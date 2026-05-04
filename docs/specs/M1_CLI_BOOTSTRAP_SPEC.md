# M1: Go CLI Bootstrap Specification

**Status:** Draft
**Milestone:** M1 (Go CLI Bootstrap)
**Depends on:** M0 (Foundation)
**Related:** [ROADMAP.md](../ROADMAP.md), [CLI_CONVENTIONS.md](../CLI_CONVENTIONS.md), [ARCHITECTURE.md](../ARCHITECTURE.md)

---

## 1. Purpose

The HarbourMaster CLI (`hm`) is a single statically-compiled Go binary that bootstraps a Docker Swarm deployment from scratch on a bare Ubuntu 24.04 server.

It exists to solve the chicken-and-egg problem in the HarbourMaster ecosystem: Docker Swarm, overlay networks, secrets, and TLS certificates must exist *before* the HarbourMaster admin service can run, but the admin service is what manages those resources at steady state. The CLI is the entry point — copy one binary onto a fresh server and run it.

M1 delivers the minimum viable surface needed to take a vanilla Ubuntu 24.04 host with Docker installed and bring up the example-app stack end-to-end. Day-to-day management commands (scale, deploy app updates, backup, Traefik config) are added in later milestones (M3+).

### In scope for M1

- `hm init` — bootstrap the Swarm, networks, secrets, and TLS material
- `hm deploy` — deploy a Docker stack file to the Swarm and wait for health
- `hm status` — surface command interface only (full implementation in M3); the M1 binary registers the command and prints a "not yet implemented" message with a non-zero exit code, so the public CLI surface is stable from M1 onward
- XDG-compliant configuration loading
- Static cross-compiled binary (`linux/amd64`, `linux/arm64`)

### Out of scope for M1

- Authentication against the HarbourMaster API (M2)
- Live `hm status` health output (M3)
- App lifecycle commands: `hm services`, `hm logs`, `hm scale`, `hm rollback` (M4-M5)
- Traefik commands (M6-M7)
- Database commands (M8-M9)

---

## 2. Commands

### 2.1 Command Tree

```
hm                                  # Root command, prints help
  init      [flags]                 # Bootstrap Swarm + networks + secrets + certs
  deploy    [flags]                 # Deploy a Docker stack file
  status                            # Health summary (M3 — interface only in M1)
  version                           # Print build version + commit
  help      [command]               # Standard cobra help
```

All commands accept the global flags inherited from the root command (see [section 5](#5-configuration)).

### 2.2 `hm init`

**Synopsis:** Bootstrap a fresh Docker Swarm node with everything HarbourMaster needs to deploy a stack: Swarm itself, the `traefik_public` overlay network, Docker secrets for the Rails master key and PostgreSQL password, and a self-signed TLS certificate for development domains.

**Flags:**

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--advertise-addr` | string | `127.0.0.1` | Address to advertise to other Swarm nodes. Loopback by default for single-node intranet deployments. |
| `--cert-dir` | string | `/srv/certs` | Filesystem directory where self-signed cert/key are written. |
| `--cert-domain` | string | `localhost` | Common Name for the self-signed certificate. |
| `--skip-certs` | bool | `false` | Skip self-signed certificate generation (use when bringing your own certs). |
| `--force` | bool | `false` | Overwrite existing certificates if present. Does not affect Swarm/network/secret idempotency. |

**Behavior:**

1. **Preflight** — verify the Docker daemon is reachable via the configured socket. If not, exit with a clear message (see [section 6](#6-error-handling)).
2. **Swarm init** — call the Docker Engine API to initialize Swarm with `AdvertiseAddr` set to the configured value. If the node is already part of a Swarm, log "Swarm already initialized" and continue.
3. **Network create** — create the `traefik_public` overlay network with `Driver: "overlay"` and `Attachable: true`. If the network already exists, log "Network traefik_public already exists" and continue. The `internal` overlay network is created by `docker stack deploy` (it is declared in the stack file with `internal: true`); `hm init` does not pre-create it.
4. **Secret: `rails_master_key`** — generate 32 cryptographically random bytes via `crypto/rand`, hex-encode (64 ASCII characters), and store as a Docker Swarm secret named `rails_master_key`. If a secret with that name already exists, log "Secret rails_master_key already exists" and continue without rotating.
5. **Secret: `postgres_password`** — same flow with name `postgres_password`. The deploy step will read this secret at deploy time to compose `DATABASE_URL`.
6. **TLS material** — unless `--skip-certs` is set, write `cert.pem` and `key.pem` into `--cert-dir`:
   - RSA 2048-bit key
   - X.509 certificate, self-signed, valid 365 days
   - Subject: `CN=<cert-domain>`
   - SAN: `DNS:<cert-domain>`, `DNS:*.<cert-domain>`, `DNS:localhost`, `IP:127.0.0.1`
   - File permissions: `cert.pem` `0644`, `key.pem` `0600`
   - Skip if both files already exist and `--force` is not set; log "Certificate already exists at <path>".
7. **Summary** — print a structured summary listing every resource and whether it was `created` or `skipped`.

**Idempotency contract:** Running `hm init` against an already-bootstrapped node SHALL succeed with exit code 0 and report all resources as skipped. The command performs no destructive operation.

**Example output:**

```
Bootstrapping Docker Swarm node...

  swarm                  created   advertise-addr=127.0.0.1
  network/traefik_public created
  secret/rails_master_key created
  secret/postgres_password created
  cert/cert.pem          created   /srv/certs/cert.pem
  cert/key.pem           created   /srv/certs/key.pem

Bootstrap complete. Run `hm deploy --stack-file <path> --image <image>` next.
```

### 2.3 `hm deploy`

**Synopsis:** Deploy a Docker stack file to the Swarm, injecting the environment variables required by the example-app stack, then wait for every service to converge to a healthy state.

**Flags:**

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--stack-file` | string | *(required)* | Path to a `docker-stack.yml` compose file. |
| `--stack-name` | string | derived | Stack name passed to `docker stack deploy`. Defaults to the basename of `--stack-file` without extension (e.g. `docker-stack.yml` → `docker-stack`). |
| `--domain` | string | `localhost` | Value bound to the `APP_DOMAIN` environment variable used by Traefik routing labels. |
| `--image` | string | *(required)* | Docker image (with tag or digest) for the `web` and `worker` services. |
| `--timeout` | duration | `120s` | Maximum time to wait for services to become healthy after deploy. |
| `--no-wait` | bool | `false` | Return immediately after `docker stack deploy` without waiting for health convergence. |

**Behavior:**

1. **Preflight** — verify Docker daemon reachability and that the node is a Swarm manager. If not, exit with guidance to run `hm init`.
2. **Stack-file validation** — open the file, verify it parses as YAML, and verify the `version` and `services` keys exist. The CLI does not deeply validate the schema (Docker does that); it only fails fast on obviously broken input.
3. **Resolve env vars** — build the environment passed to the Docker stack deploy operation:
   - `APP_DOMAIN` ← `--domain` (or config / env override)
   - `POSTGRES_PASSWORD` ← read from the `postgres_password` Docker secret created by `hm init`
   - Inherit existing process environment for any other `${VAR}` references in the stack file.
4. **Image substitution** — the M1 implementation requires the stack file to either reference `${APP_IMAGE}` or accept the default `docker-deployment:latest`. The CLI exports `APP_IMAGE=<--image>` so compose-style interpolation works. Stack files that hardcode an image are deployed as-is and `--image` is passed for documentation only (the CLI logs a warning when no `${APP_IMAGE}` token is found in the file).
5. **Deploy** — execute the stack deploy via the Docker SDK (compose-on-Swarm operation). Use `--with-registry-auth` semantics so private registry credentials propagate.
6. **Wait for health** — unless `--no-wait`, poll service tasks via the Docker API until either:
   - Every service in the stack reports `desired_replicas == running_replicas` and (where defined) the most recent task per replica is in state `running` with health `healthy`, OR
   - The `--timeout` elapses.
7. **Report** — print a per-service status table with replica counts and health.

**Wait semantics:**

- A service without a `healthcheck` block is considered healthy once `running_replicas == desired_replicas` for at least 5 consecutive seconds.
- A service with a `healthcheck` block must additionally have its current task report `Status.Health.Status == "healthy"`.
- On timeout, the CLI prints the failing services along with their last task error (`Status.Err`) and exits non-zero.

**Example output:**

```
Deploying stack 'docker-stack' from /srv/example-app/docker-stack.yml
  domain  = localhost
  image   = ghcr.io/org/docker-deployment:abc123

Stack deployed. Waiting for services (timeout 2m0s)...

  traefik              1/1   running          OK
  docker-stack_db      1/1   running healthy  OK
  docker-stack_web     2/2   running healthy  OK
  docker-stack_worker  1/1   running          OK

Deployment complete in 47s.
```

### 2.4 `hm status`

**Synopsis:** Will, in M3, print a system health summary (Docker socket reachable, Swarm state, service counts, PostgreSQL `pg_isready`).

**M1 behavior:** The command is registered so the public surface is stable. Invoking it prints:

```
hm status: not yet implemented (ships in M3)
```

…and exits with code `64` (`EX_USAGE`-adjacent — distinguishable from operational failures).

### 2.5 `hm version`

Prints the build version, git commit, and Go runtime in a single line. Always exits 0. Used in support tickets and CI sanity checks.

---

## 3. Configuration

### 3.1 Sources and precedence

Configuration is loaded by [koanf](https://github.com/knadh/koanf) in this order, with later sources overriding earlier ones:

1. Built-in defaults (compiled into the binary).
2. Config file at `$XDG_CONFIG_HOME/hm/config.yaml` (defaults to `~/.config/hm/config.yaml`).
3. Environment variables prefixed with `HM_`.
4. CLI flags.

Environment always wins over file; flags always win over environment. This matches WorkFort conventions and matches the precedence rules in [CLI_CONVENTIONS.md section 5](../CLI_CONVENTIONS.md#5-configuration).

### 3.2 Config file schema

```yaml
# $XDG_CONFIG_HOME/hm/config.yaml
advertise_addr: 127.0.0.1
cert_dir: /srv/certs
default_domain: localhost
docker_socket: /var/run/docker.sock
```

| Field | Type | Default | Mapped flag | Env var |
|-------|------|---------|-------------|---------|
| `advertise_addr` | string | `127.0.0.1` | `hm init --advertise-addr` | `HM_ADVERTISE_ADDR` |
| `cert_dir` | string | `/srv/certs` | `hm init --cert-dir` | `HM_CERT_DIR` |
| `default_domain` | string | `localhost` | `hm deploy --domain`, `hm init --cert-domain` | `HM_DEFAULT_DOMAIN` |
| `docker_socket` | string | `/var/run/docker.sock` | global `--docker-socket` | `HM_DOCKER_SOCKET` |

### 3.3 XDG resolution

- If `$XDG_CONFIG_HOME` is set and non-empty, the config path is `$XDG_CONFIG_HOME/hm/config.yaml`.
- Otherwise, the config path is `$HOME/.config/hm/config.yaml`.
- A missing config file is **not** an error — defaults apply.

### 3.4 Secret values

Secret material (Rails master key, Postgres password) is **never** stored in the config file or printed to stdout. It lives only in the Docker Swarm Raft store after `hm init` writes it.

---

## 4. Architectural Constraints

These constraints are inherited from [CLI_CONVENTIONS.md](../CLI_CONVENTIONS.md) and apply to every M1 deliverable.

- **Hexagonal layout** — `cli/internal/domain/` defines port interfaces and error sentinels; `cli/internal/infra/` implements them with Docker SDK and filesystem code. Domain depends on stdlib only.
- **Cobra** for command registration, **koanf** for config, **docker/docker/client** for Docker, stdlib `crypto/rand` and `crypto/x509` for secrets and certs, stdlib `slog` for structured logs, stdlib `testing` for tests (no testify).
- **Every port method takes `ctx context.Context` first.** Callers propagate cancellation from the root command's context.
- **Static binary** — `CGO_ENABLED=0`, build via `mise run build`, never raw `go build`. Cross-compiled targets: `linux/amd64`, `linux/arm64` (M1); macOS targets are added in a later release pass.
- **Docker Engine API ≥ v1.44** (Docker 29.x ships v1.47). The client must negotiate API version with the daemon (`client.WithAPIVersionNegotiation()`).
- **Logging** — human-friendly text on stdout for the operator; structured JSON on stderr only when `--log-format=json` is passed (defaults to text).

---

## 5. Error Handling

### 5.1 Domain error sentinels

Defined in `cli/internal/domain/errors.go`:

```go
var (
    ErrDockerUnavailable   = errors.New("docker daemon unavailable")
    ErrDockerPermission    = errors.New("permission denied on docker socket")
    ErrSwarmNotManager     = errors.New("node is not a swarm manager")
    ErrStackFileInvalid    = errors.New("stack file invalid")
    ErrDeployTimeout       = errors.New("deploy timed out waiting for healthy services")
    ErrServiceUnhealthy    = errors.New("one or more services failed to become healthy")
    ErrCertExists          = errors.New("certificate already exists; pass --force to overwrite")
)
```

Infra adapters wrap these with `fmt.Errorf("...: %w", err)` adding context like the offending file path or service name.

### 5.2 Error scenarios and exit codes

| Scenario | Detection | Exit code | Operator-facing message |
|----------|-----------|-----------|-------------------------|
| Docker not installed | Socket file absent | `2` | `Error: Docker socket not found at <path>. Install Docker and try again.` |
| Docker not running | Connection refused | `2` | `Error: cannot connect to Docker at <path>. Is the daemon running? Try: systemctl start docker` |
| Permission denied on socket | EACCES on socket | `2` | `Error: permission denied on <path>. Add your user to the 'docker' group or run as root.` |
| Swarm already initialized | API returns `code = AlreadyExists` | `0` | `Swarm already initialized — skipping.` (informational, not an error) |
| Secret already exists | API returns `code = AlreadyExists` | `0` | `Secret <name> already exists — skipping.` (informational) |
| Network already exists | API returns `code = AlreadyExists` | `0` | `Network <name> already exists — skipping.` (informational) |
| Cert already exists, no `--force` | File stat succeeds | `1` | `Error: certificate already exists at <path>. Pass --force to overwrite.` |
| Stack file missing | `os.Stat` ENOENT | `1` | `Error: stack file not found: <path>` |
| Stack file unparseable | YAML decode error | `1` | `Error: stack file <path> is not valid YAML: <reason>` |
| Image pull failure during deploy | Task `Status.Err` contains `pull access denied` or similar | `3` | `Error: failed to pull image <image> for service <service>: <reason>` |
| Deploy timeout | `--timeout` elapsed | `4` | `Error: deploy timed out after <duration>. Failing services: <list>` |
| Node not a manager | API returns `not a swarm manager` | `2` | `Error: this node is not a Swarm manager. Run 'hm init' first.` |
| Generic unexpected error | Anything else | `1` | `Error: <wrapped message chain>` |

Exit code conventions follow [CLI_CONVENTIONS.md section 7](../CLI_CONVENTIONS.md#7-error-handling): `0` success, `1` generic failure, `2` environment/precondition failure, `3` external dependency failure, `4` timeout.

---

## 6. Acceptance Criteria

Stated as SHALL requirements, traceable to test cases in the implementation plan.

### 6.1 Bootstrap (`hm init`)

1. The CLI **SHALL** initialize Docker Swarm with a configurable advertise address sourced from `--advertise-addr`, `HM_ADVERTISE_ADDR`, the config file, or the default `127.0.0.1` (in that precedence order).
2. The CLI **SHALL** create the `traefik_public` overlay network if it does not already exist, and **SHALL** treat an existing network with the same name as a successful no-op.
3. The CLI **SHALL** generate cryptographically random secret material using `crypto/rand`, never a math/rand fallback.
4. The CLI **SHALL** store generated secrets via the Docker secrets API under the names `rails_master_key` and `postgres_password`, and **SHALL** treat existing secrets with those names as a successful no-op (no rotation, no overwrite).
5. The CLI **SHALL** generate a self-signed RSA-2048 X.509 certificate valid for 365 days with Subject Alternative Names covering `localhost`, `*.<cert-domain>`, `<cert-domain>`, and IP `127.0.0.1`.
6. The CLI **SHALL** write the certificate to `<cert-dir>/cert.pem` (mode `0644`) and the private key to `<cert-dir>/key.pem` (mode `0600`).
7. The CLI **SHALL** be idempotent: running `hm init` twice in succession against the same node **SHALL** exit 0 both times and report all resources as skipped on the second invocation.
8. The CLI **SHALL** print a per-resource summary indicating `created` or `skipped` for each of: swarm, network, each secret, cert, key.

### 6.2 Deploy (`hm deploy`)

9. The CLI **SHALL** deploy a Docker stack from a compose file specified via `--stack-file`, using the Docker Engine SDK (no `exec` of the `docker` binary).
10. The CLI **SHALL** inject `APP_DOMAIN` and `POSTGRES_PASSWORD` into the deploy environment, sourcing the password from the `postgres_password` Docker secret.
11. The CLI **SHALL** wait for every service in the stack to converge to its desired replica count and (where a healthcheck is defined) reach `healthy` status, within a configurable timeout that defaults to 120 seconds.
12. The CLI **SHALL** report deployment status as a per-service table including service name, running/desired replicas, task state, and health.

### 6.3 Status (`hm status`)

13. The CLI **SHALL** register the `hm status` command in the command tree from M1 onward; the M1 implementation **SHALL** print a stable "not yet implemented (ships in M3)" message and exit with code `64`.

### 6.4 Cross-cutting

14. The CLI **SHALL** report clear error messages with actionable guidance for every documented error scenario in [section 5.2](#52-error-scenarios-and-exit-codes).
15. The CLI **SHALL** exit with code `0` on success and a non-zero code (per the table in section 5.2) on failure, in every command.
16. The CLI **SHALL** load configuration from an XDG-compliant path (`$XDG_CONFIG_HOME/hm/config.yaml`, falling back to `~/.config/hm/config.yaml`), and **SHALL** apply the source precedence: defaults < file < env < flags.
17. The CLI **SHALL** compile as a fully static binary with `CGO_ENABLED=0` for both `linux/amd64` and `linux/arm64`.
18. The CLI **SHALL** negotiate the Docker Engine API version with the daemon at startup so that any daemon shipping API ≥ v1.44 is supported.
19. The CLI **SHALL** never write secret material to stdout, stderr, the config file, or any log line, including in error messages and verbose modes.

---

## 7. Test Strategy (high level)

Detailed test cases belong in the implementation plan (task #2). At a high level:

- **Domain unit tests** — port contracts, error sentinels, precedence rules in config layer; pure stdlib `testing`, no Docker, no filesystem.
- **Adapter integration tests** — Docker SDK adapter against a Docker-in-Docker daemon in CI; cert generator against `t.TempDir()`; config loader against `t.Setenv` + `t.TempDir`.
- **End-to-end tests** — `tests/e2e/` (separate `go.mod`) running `hm init` followed by `hm deploy` against the example-app stack inside a DinD container with `-race`. Verifies idempotency by running `hm init` twice.
- **Determinism** — secret generation tests assert length and entropy properties (no fixed-value assertions); cert tests assert SAN contents, validity window, and key size by parsing the generated PEM.

---

## 8. Open Questions

These are deferred to the implementation plan or a future spec revision; they do not block M1 delivery.

1. **Image substitution mechanism** — should `hm deploy` perform its own `${VAR}` interpolation on the stack file before sending to the daemon, or rely on the daemon's compose-file processing? The spec assumes the latter; if the SDK's stack-deploy path does not do interpolation, the plan must add a Go-side interpolator.
2. **Concurrency** — should `hm init` parallelize secret generation and cert generation? M1 keeps it sequential for simpler error reporting; revisit if startup time becomes an issue.
3. **Windows support** — out of scope for M1 (server is Ubuntu); CLI conventions document Windows as a release target for `hm` running on operator workstations, but no M1 acceptance criterion covers it.
