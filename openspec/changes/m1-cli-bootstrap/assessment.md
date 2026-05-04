# M1 CLI Bootstrap — Assessment

## Summary

Plan: `openspec/changes/m1-cli-bootstrap/` (proposal + design + 11-task tasks.md, 2111 lines). Verdict: **FAIL** — 7 MUST FIX items, 9 SHOULD FIX, 5 NICE TO HAVE. The plan is structurally sound (hexagonal, koanf, mise, TDD per task) and traceability is good (every REQ-1..REQ-21 maps to at least one task), but several concrete code blocks will not compile or behave as the spec demands. The largest blockers are: an unexported `writeCachedSecret` referenced as `dockerc.WriteCachedSecret`; a `mapProvider` that does not satisfy `koanf.Provider`'s required `ReadBytes()` semantics; a `Deploy` skeleton whose `ensureService` is a stub yet is the only path that satisfies REQ-10/11/12; a missing `secrets/inspect` design choice that REQ-19 explicitly forbids (caching plaintext secrets to disk); and an `--image` injection scheme that REQ-11 does not authorize.

## Requirements Traceability

| Spec REQ | Plan Task(s) | Status |
|---|---|---|
| REQ-1 (advertise addr precedence) | Task 3 (config), Task 5 (`SwarmInit`), Task 7 (`hm init`) | COVERED |
| REQ-2 (overlay network idempotent) | Task 5 (`network.go`), Task 7 (`hm init`) | COVERED |
| REQ-3 (crypto/rand only) | Task 4 (`secretgen.go`) | COVERED |
| REQ-4 (rails_master_key 32B hex) | Task 4 + Task 5 (`secret.go`) + Task 7 | COVERED |
| REQ-5 (postgres_password 32B hex) | Task 4 + Task 5 + Task 7 | COVERED |
| REQ-6 (RSA-2048 + SAN) | Task 4 (`certgen.go`) | COVERED |
| REQ-7 (file modes 0644/0600) | Task 4 + test in Task 4 | COVERED |
| REQ-8 (idempotent bootstrap) | Task 4 (cert skip), Task 5 (`IsAlreadyExists`), Task 10 (e2e re-run) | COVERED |
| REQ-9 (bootstrap summary table) | Task 6 (printer) + Task 7 | COVERED |
| REQ-10 (SDK stack deploy) | Task 5 (`stack.go`), Task 8 | **PARTIAL — implementation is a stub `ensureService` that returns nil; see MUST FIX-3** |
| REQ-11 (env injection APP_DOMAIN, POSTGRES_PASSWORD) | Task 5 (`Deploy(env)`), Task 8 | **PARTIAL — see MUST FIX-4 (also adds `APP_IMAGE` not authorized by spec)** |
| REQ-12 (wait for health, default 120s) | Task 5 (`WaitForHealth`), Task 8 | **PARTIAL — `snapshotServices` is `return nil, nil`; see MUST FIX-3** |
| REQ-13 (per-service deploy table) | Task 6 (`deploy.go` printer) + Task 8 | COVERED |
| REQ-14 (`hm status` stub, exit 64) | Task 9 + status_test | COVERED |
| REQ-15 (XDG path resolution) | Task 3 (`path.go`) | COVERED |
| REQ-16 (flag>env>file>default via koanf) | Task 3 (`config.go`) | **PARTIAL — see MUST FIX-2 (mapProvider broken)** |
| REQ-17 (exit codes 1-4 + 64) | Task 7 (`mapDockerErr`), Task 8, Task 9 | COVERED |
| REQ-18 (actionable error messages, stderr) | Task 5 (`errs.go`), Task 7, Task 8 | COVERED |
| REQ-19 (no secret leak anywhere) | Task 7 (zero in-memory) + verification checklist grep | **PARTIAL — see MUST FIX-1 (`/var/lib/hm/secrets/` cache violates this)** |
| REQ-20 (static binary, mise, amd64+arm64) | Task 1 (`.mise.toml`), Verification Checklist | COVERED |
| REQ-21 (`WithAPIVersionNegotiation`, ≥ v1.44) | Task 5 (`client.go`) | COVERED |

## Dependency Verification

| Dependency | Type | Pinned | Status | Notes |
|---|---|---|---|---|
| `github.com/spf13/cobra` v1.10.1 | Go module | v1.10.1 | VERIFIED | Apache-2.0, maintained, idiomatic CLI choice |
| `github.com/knadh/koanf/v2` v2.3.0 | Go module | v2.3.0 | VERIFIED | MIT, conventions-mandated |
| `github.com/knadh/koanf/parsers/yaml` v1.1.0 | Go module | v1.1.0 | VERIFIED | MIT |
| `github.com/knadh/koanf/providers/env` v1.1.0 | Go module | v1.1.0 | **STALE** — see SHOULD FIX-1 (env/v2 has the typed `Opt` API the plan implicitly assumes) |
| `github.com/knadh/koanf/providers/file` v1.2.1 | Go module | v1.2.1 | VERIFIED | MIT |
| `github.com/docker/docker` v27.4.1 | Go module | v27.4.1 | **AT RISK** — see SHOULD FIX-2 (deprecated as of v29 in favor of `github.com/moby/moby/client`; v27 also has the well-known `+incompatible` Go module quirk) |
| `github.com/compose-spec/compose-go/v2` v2.4.7 | Go module | v2.4.7 | VERIFIED | Apache-2.0, the right choice for in-process interpolation |
| `go` runtime 1.26.0 | toolchain | 1.26.0 | VERIFIED | Released 2026-02-10; stable. CLI conventions reference Go 1.26+ for `errors.AsType` (note: doc claim — verify actual stdlib name; plan does not use it so non-blocking) |

## API Compatibility

| API / Function | Plan Says | Verified Against | Status |
|---|---|---|---|
| `client.NewClientWithOpts(WithAPIVersionNegotiation())` | Returns `*client.Client`, supports negotiation | docker SDK docs | MATCH |
| `c.SwarmInit(ctx, swarm.InitRequest{AdvertiseAddr, ListenAddr})` | Returns `(string, error)` | docker `swarm.InitRequest` docs | MATCH |
| `c.NetworkCreate(ctx, name, network.CreateOptions{Driver, Attachable})` | Returns `(types.NetworkCreateResponse, error)` | docker `network.CreateOptions` v27 | MATCH |
| `c.SecretCreate(ctx, swarm.SecretSpec{Annotations, Data})` | Returns `(types.SecretCreateResponse, error)` | docker `swarm.SecretSpec` v27 | MATCH |
| `c.SecretInspectWithRaw(...)` to get plaintext | Plan does NOT use this; uses on-disk cache | `docker secret inspect` does not return Data — plan correctly does not call inspect, but its workaround introduces MUST FIX-1 | NOT-USED |
| `errdefs.IsConflict(err)` | Returns true for 409s | docker `errdefs` docs | MATCH |
| `errors.Is(err, errdefs.ErrConflict)` | Catches sentinel form | `errdefs` package exports interfaces, not a typed sentinel `ErrConflict` exported as a value the way `os.ErrExist` is. The line `errors.Is(err, errdefs.ErrConflict)` will not compile against current `errdefs` (no exported variable of that name). | **MISMATCH — see MUST FIX-5** |
| `cli.NewProjectOptions([]string{path}, cli.WithName, cli.WithEnv, cli.WithResolvedPaths, cli.WithInterpolation)` | compose-go v2 entry point | compose-go v2 docs | MATCH (signatures exist; behavior assumed) |
| `cli.ProjectFromOptions(ctx, opts)` | Returns `*types.Project, error` | compose-go v2 docs | MATCH |
| Compose `${VAR}` interpolation by Swarm daemon | Daemon does NOT interpolate; client-side interpolation needed | Docker docs: "Environment variable interpolation is not supported by Swarm when running docker stack deploy" | MATCH (plan uses compose-go for client-side interpolation — correct choice; this confirms design.md ambiguity #1 is resolved correctly) |
| `dockerc.WriteCachedSecret` | Called from `cli/cmd/hm/init.go` (Task 7 step 3, line ~1502) | Defined as unexported `writeCachedSecret` in `cli/internal/infra/dockerc/secret_cache.go` (Task 5) | **MISMATCH — see MUST FIX-6 (capitalization)** |
| `koanf.Provider.ReadBytes() ([]byte, error)` | `mapProvider.ReadBytes` returns `nil, errors.New("not used")` | koanf v2 calls `ReadBytes` only when no `Read()` is implemented; if a provider implements `Read()`, `ReadBytes` may not be invoked. **However**, `koanf.Provider` is a *single* interface — the actual interface is split: `koanf.Provider` (ReadBytes+Read) and parsers receive bytes. Returning a hard error from `ReadBytes` is sometimes acceptable, but in v2 the parser argument is `nil` only when `Read()` is honored. Risk of behavioral break across koanf minor versions. | AT RISK — see SHOULD FIX-3 |

## Findings

### Requirements

**[MUST FIX-1] On-disk secret cache at `/var/lib/hm/secrets/<name>` violates REQ-19.**
- Context: REQ-19 says: "The system SHALL never write secret material (Rails master key, PostgreSQL password, private key bytes) to stdout, stderr, **the config file**, **or any log line**, in any verbosity mode." design.md §"Stack-deploy SDK ergonomics" and Task 5's `secret_cache.go` write the plaintext `postgres_password` to `/var/lib/hm/secrets/postgres_password`. While not stdout/stderr/log, it is on-disk plaintext outside the Swarm Raft store. The Swarm specifically refuses to return secret values for this reason. Caching plaintext to disk re-creates the exact threat the spec was avoiding (a host backup, a misconfigured permission, a bind-mount into a container all become exfil paths). The "anyone with the docker socket can read all secrets" comment in the plan is not a refutation — the threat model includes attackers without socket access (file backup, lost laptop with the disk image, errant `tar`).
- Remediation: Pick one and document the choice in the spec delta:
  (a) Stop caching to disk. Have `hm init` print the freshly generated `postgres_password` value to stdout once (operator-prompted "save this value now") OR write it to `cfg.SecretCacheDir` only when an explicit `--cache-secrets` flag is set. `hm deploy` then reads from a flag (`--postgres-password`), env (`HM_POSTGRES_PASSWORD`), or a path the operator points to.
  (b) Keep the cache file but mode it `0400`, owner-restrict to `root`, place under `/run/hm/` (tmpfs on systemd), and document the threat-model boundary in the spec.
  (c) Defer `hm deploy`'s secret-injection to a follow-up: in M1, `hm deploy` requires `POSTGRES_PASSWORD` to be passed via env or flag (matches `docker stack deploy` behavior today). Caching is removed.
  Recommend option (c) — smallest surface, no spec rewrite needed beyond clarifying REQ-11's "read from secret" wording, and removes the entire `secret_cache.go` file. **This change is required before implementation begins.**

**[MUST FIX-2] `mapProvider` does not satisfy `koanf.Provider` reliably.**
- Context: Task 3 step 7 defines:
  ```go
  func (p *mapProvider) ReadBytes() ([]byte, error) { return nil, errors.New("not used") }
  func (p *mapProvider) Read() (map[string]any, error) { return p.m, nil }
  ```
  koanf v2's `Load(provider, parser)` will call `ReadBytes()` first when a parser is supplied; if `parser == nil`, it calls `Read()`. The plan calls `k.Load(rawProvider(defaults), nil)` — that path uses `Read()`, OK. But `errors.New("not used")` returned from `ReadBytes` is fragile: any future code path that calls Load with a non-nil parser against this provider will fail with the literal string `"not used"`. More importantly, koanf has a built-in `confmap.Provider` for exactly this use case; reinventing it is unnecessary.
- Remediation: Replace `mapProvider`/`rawProvider` with `confmap.Provider(defaults, ".")` from `github.com/knadh/koanf/providers/confmap`. Add the import to Task 1's `go get` list. Delete the broken custom provider.

**[MUST FIX-3] `Deploy` and `WaitForHealth` are stubs that the plan claims satisfy REQ-10/REQ-12.**
- Context: Task 5's `stack.go` step 6 includes:
  ```go
  func (c *Client) ensureService(ctx context.Context, stackName, name string, svc types.ServiceConfig) error {
      _ = swarm.ServiceSpec{}
      return nil // placeholder; full impl in this file
  }
  func (c *Client) snapshotServices(...) ([]domain.ServiceStatus, error) {
      return nil, nil
  }
  ```
  The plan's contract says these ship in this task ("full impl in file"), but the actual code provided is a no-op. Implementing compose `ServiceConfig → swarm.ServiceSpec` translation is *the* hard part of M1: it covers networks, mounts, secrets, configs, healthcheck, replicas, deploy.placement, deploy.update_config, restart_policy, labels, and the stack-name label that lets `WaitForHealth` filter. Leaving it as a placeholder means the plan does not actually satisfy REQ-10/11/12/13.
- Remediation: Add a Task 5b ("Compose-to-Swarm translator") that:
  - Lists every `compose.ServiceConfig` field the example-app stack uses (image, deploy.replicas, deploy.placement, deploy.update_config, deploy.labels, healthcheck, networks, secrets, environment, ports, command, restart_policy)
  - Maps each to `swarm.ServiceSpec` / `swarm.TaskSpec` with full code
  - Adds the `com.docker.stack.namespace=<stackName>` label so `WaitForHealth` can filter via `filters.NewArgs(filters.Arg("label", "com.docker.stack.namespace="+stackName))`
  - Calls `ServiceList` to detect existence; on found, calls `ServiceUpdate(ctx, id, version, spec, ServiceUpdateOptions{})` else `ServiceCreate(ctx, spec, ServiceCreateOptions{})`
  - Implements `snapshotServices` via `ServiceList` + `TaskList(filters: service=<id>)` and aggregates `running/desired/state/health`. Reference impl: `github.com/docker/cli/cli/command/stack/swarm/deploy_composefile.go`.
  - Has unit tests for the translator using fixture compose files + golden `swarm.ServiceSpec` JSON
  Without this work, Task 8's e2e test will not pass and `hm deploy` will silently succeed with zero services running.

**[MUST FIX-4] `APP_IMAGE` is injected into the deploy environment but no spec REQ authorizes it.**
- Context: Task 7 step 3 and Task 8 step 3 both set `env["APP_IMAGE"] = image` and the example calls `--image ghcr.io/...`. REQ-11 *only* mandates `APP_DOMAIN` and `POSTGRES_PASSWORD`. The example-app stack file probably references `${APP_IMAGE}`, but the spec does not say so — any reader applying the spec literally will not pass `--image`. The plan's `runDeploy` makes `--image` *required* (`return errExit{code:1, msg:"--image is required"}`), which contradicts the spec saying nothing about it.
- Remediation: Either:
  (a) Add a new requirement REQ-22 (and a spec delta in this change) explicitly listing `APP_IMAGE` as an injected variable sourced from `--image`, OR
  (b) Remove `--image` from M1 and let the operator put a literal image reference in the stack file (manual edit), OR
  (c) Make `--image` optional and only inject `APP_IMAGE` when set; document as "convenience flag, the spec does not require it."
  Pick (a) — the example-app stack uses `${APP_IMAGE}` and an operator deploying without it would fail at compose interpolation. The spec needs to authorize what the implementation does.

**[MUST FIX-5] `errors.Is(err, errdefs.ErrConflict)` will not compile.**
- Context: Task 5 step 2 (`errs.go`):
  ```go
  return errors.Is(err, errdefs.ErrConflict)
  ```
  The `github.com/docker/docker/errdefs` package exports type-checker *interfaces* (e.g., `Conflict`) and helpers (`IsConflict(err) bool`). It does not export a sentinel value named `ErrConflict`. (Compare to `os.ErrExist`, which is a sentinel value.) The line will fail with `undefined: errdefs.ErrConflict`.
- Remediation: Delete that line — `errdefs.IsConflict(err)` already covers both wrapped and direct cases. The doc comment ("Some endpoints return a generic 409 wrapped as plain error") is incorrect; `errdefs.IsConflict` walks the wrap chain.

**[MUST FIX-6] Capitalization mismatch: `dockerc.WriteCachedSecret` (caller) vs `writeCachedSecret` (definition).**
- Context: Task 7 step 3 (`init.go`) calls `dockerc.WriteCachedSecret(name, val)` (exported). Task 5's `secret_cache.go` defines `writeCachedSecret` (unexported). Cross-package call to an unexported identifier will fail to compile.
- Remediation: Either rename to `WriteCachedSecret`/`ReadCachedSecret` in `secret_cache.go`, or move the call inside `dockerc` (e.g., have `EnsureSecret` perform the cache write internally when it actually creates the secret). The latter is cleaner — the cache is a `dockerc` implementation detail and `cmd/hm` should not know about it. **Note:** if MUST FIX-1 is resolved by deleting the cache, this finding becomes moot.

**[MUST FIX-7] No test verifies REQ-19's "no secret leak" claim.**
- Context: REQ-19's scenario says "no JSON log line, info line, error line, or stdout line SHALL contain the hex-encoded value of the rails_master_key or postgres_password secrets." The plan's verification checklist has `git grep -i 'master_key\|postgres_password'` but that greps the *source*, not runtime output. There is no automated test that captures stdout/stderr from `hm init` and asserts the generated secret value is absent.
- Remediation: Add a test in `cli/cmd/hm/init_test.go` (or a new `secrets_leak_test.go`) that:
  - Stubs `SecretGenerator.HexBytes` to return a known sentinel value `[]byte("DEADBEEF")` repeated to 64 chars
  - Captures stdout+stderr from a full `runInit` invocation (with stub adapters for swarm/network/secret/cert)
  - Asserts the sentinel is not in either buffer
  This is mandatory per WorkFort assessor convention 8a (test stubs match real behavior).

### Architecture

**[SHOULD FIX-1] Use `github.com/knadh/koanf/providers/env/v2` not v1.**
- Context: Task 1 pins `providers/env@v1.1.0`. v2 ships an `Opt`-struct API with `Prefix` and `TransformFunc`, which is the contemporary surface and matches the example provided in koanf's README. v1 is in maintenance.
- Remediation: Switch `go get` to `github.com/knadh/koanf/providers/env/v2@latest` and update Task 3's import + usage to the `Opt{Prefix:"HM_", TransformFunc:...}` shape.

**[SHOULD FIX-2] Pin `github.com/docker/docker` carefully or migrate to `github.com/moby/moby/client`.**
- Context: Docker v29 (released 2026) deprecates the `github.com/docker/docker` Go module path in favor of `github.com/moby/moby/client` and `github.com/moby/moby/api`. The plan pins v27.4.1 (which still uses `+incompatible` semantics due to the `v27.0.0` tag mishap). Pinning to v27 is fine for M1, but the planner should flag the migration as M1.5/M2 work and the import paths should be wrapped in a thin internal package so the eventual switch is mechanical.
- Remediation: Add a note in design.md "Risks" calling out the impending module path change. Confirm v27.4.1 actually exists (`go list -m -versions github.com/docker/docker`) before Task 1 runs — `+incompatible` versions are a known footgun.

**[SHOULD FIX-3] Use `confmap.Provider` instead of homegrown `mapProvider`.**
- Context: see MUST FIX-2. Even setting aside the broken `ReadBytes`, hand-rolling a Provider when the koanf-shipped one exists is unjustified novelty.
- Remediation: `import "github.com/knadh/koanf/providers/confmap"` and call `k.Load(confmap.Provider(defaults, "."), nil)`.

**[SHOULD FIX-4] `hm deploy` requires `--image` but spec does not.** (See MUST FIX-4 alternative (b) — paired with that finding; this is the planning-side issue).

**[SHOULD FIX-5] Stack name default uses `filepath.Base + TrimSuffix(filepath.Ext)` — fragile for files with dots.**
- Context: Task 8 step 3 derives stack-name as `strings.TrimSuffix(base, filepath.Ext(base))`. For `docker-stack.prod.yml`, this yields `docker-stack.prod`, which is fine. For `docker-stack.yaml.tmpl`, it yields `docker-stack.yaml`, which is misleading. ambiguities.md flagged this exact issue ("`--stack-name` derivation when basename collides").
- Remediation: Document the rule explicitly in `--help` text. Validate stack-name against the Docker Swarm allowed character set (`[a-zA-Z0-9][a-zA-Z0-9_.-]*`); error early with exit 1 if invalid. Add a test for `--stack-name` collisions.

**[SHOULD FIX-6] Plan never calls `dc.IsManager` in `hm init` — only in `hm deploy`.**
- Context: The spec's REQ-17/18 scenario "Node is not a Swarm manager" applies to `deploy`, but `hm init` running on a node that is *part of* an existing Swarm as a worker would silently fail with a confusing error (Swarm init returns "this node is already part of a swarm"). The init flow should detect this and print a specific message.
- Remediation: In `runInit`, after `dockerc.New`, call `dc.IsManager(ctx)`. If `false` AND the node is already in a swarm (Info.Swarm.LocalNodeState == "active"), error out with "this node is a Swarm worker; cannot bootstrap. Drain and `docker swarm leave` first."

**[SHOULD FIX-7] No unit test for the compose-go interpolation pre-pass actually substituting `${APP_DOMAIN}`.**
- Context: The whole point of using compose-go is to verify `${VAR}` resolves before sending services to the daemon. There is no unit test demonstrating it works against the example-app stack file.
- Remediation: Add a test in Task 5 that loads a fixture stack file containing `${APP_DOMAIN}`, calls `Deploy` (or a refactored `parseAndInterpolate` helper), and asserts the resulting `swarm.ServiceSpec.TaskTemplate.ContainerSpec.Labels["traefik.http.routers.example.rule"]` contains the literal substituted value.

**[SHOULD FIX-8] E2E test in Task 10 uses `nginx:latest` instead of the actual app image, so REQ-11/12 (env injection, healthcheck convergence) are not actually exercised end-to-end.**
- Context: Task 10 step 2: `--image nginx:latest`. The example-app stack expects a Rails app with `${POSTGRES_PASSWORD}` consumed at runtime; nginx will not consume the password and will not exercise the healthcheck path that REQ-12 demands.
- Remediation: Either build a tiny test image in `cli/tests/e2e/testdata/` that has a healthcheck and reads `POSTGRES_PASSWORD` from env, OR run against the actual example-app image (CI bakes it as a side-effect). State explicitly which one in `cli/tests/e2e/README.md`.

**[SHOULD FIX-9] tasks.md is 2111 lines vs WorkFort's 1500 guideline — split it.**
- Context: WorkFort planner conventions cap individual plan files at ~1500 lines for reviewability. The current tasks.md is 41% over. Most of the bulk is full inline Go code, which is *good* (per Convention 13.2 "Plans include full code blocks, not pseudocode"), but readability suffers.
- Remediation: Split into two files:
  - `tasks.md` — Tasks 1-6 (foundation + adapters + printer)
  - `tasks-commands.md` — Tasks 7-11 (commands + e2e + docs)
  Keep the cross-references and the verification checklist in `tasks.md`. This is justified by the fact that Tasks 1-6 are the implementer's morning, Tasks 7-11 their afternoon, and the file is too big to keep open in a single editor window comfortably.

### API

(Captured inline above in the API Compatibility table — MUST FIX-5 and MUST FIX-6 are the only API-level mismatches.)

### Dependencies

(Captured inline above in the Dependency Verification table — SHOULD FIX-1 and SHOULD FIX-2.)

### Testing

(Covered in MUST FIX-7, SHOULD FIX-7, SHOULD FIX-8 above.)

### Build

**[NICE TO HAVE-1] Add `mise run check` aggregating build+test+lint.**
- Context: Convenience for CI and local pre-commit.
- Remediation: Add `[tasks.check] depends = ["lint", "test", "build"]` to `.mise.toml`.

**[NICE TO HAVE-2] Embed build version in binary via `-ldflags`.**
- Context: `version.go` declares `var version = "dev"` but no Task wires `-ldflags="-X main.version=$(git describe)"` into `mise run build`. The version command will always print `dev`.
- Remediation: Update Task 1's build task to inject version + commit via `-ldflags`. Source from `git describe --tags --always` and `git rev-parse --short HEAD`.

**[NICE TO HAVE-3] Add `golangci-lint` config (`.golangci.yml`) with at minimum `errcheck`, `gosec`, `staticcheck`, `gofmt`, `govet`.**
- Context: Task 1 declares `mise run lint = golangci-lint run` but no config. Default lints are fine for a smoke test; for a security-sensitive CLI, enable `gosec` explicitly.
- Remediation: Commit `.golangci.yml` in Task 1 alongside `.mise.toml`.

**[NICE TO HAVE-4] Spec delta file for the new capability.**
- Context: OpenSpec convention says every change ships a `specs/<capability>/spec.md` delta. This change is "new capability" so the delta is just the full new spec. proposal.md says "All 21 requirements are new" and the spec lives at `openspec/specs/cli-bootstrap/spec.md`, but there is no `openspec/changes/m1-cli-bootstrap/specs/cli-bootstrap/spec.md` file showing the delta as REQ-1..REQ-21 with `(new)` markers.
- Remediation: Create the delta file with `(new)` annotations for each REQ. Low priority because the live spec already exists; useful for review history.

**[NICE TO HAVE-5] `cli/.mise.toml` does not pin `golangci-lint` version.**
- Context: `[tools] go = "1.26.0"` is pinned but the linter is not. Floating linter versions cause "passes locally, fails in CI" friction.
- Remediation: Add `golangci-lint = "1.64.0"` (or current) under `[tools]`.

## Verdict

**FAIL** — 7 MUST FIX items, primary blockers being (a) the on-disk plaintext secret cache that violates REQ-19, (b) the `Deploy`/`WaitForHealth` stubs that defer the actual hard work, and (c) compile errors (`mapProvider`, `errdefs.ErrConflict`, `WriteCachedSecret` capitalization). Plan structure, traceability, and convention compliance are otherwise excellent — once the MUST FIX items are addressed by the planner, this should reach PASS WITH NOTES on a re-assess.
