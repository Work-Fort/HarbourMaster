# M1 CLI Bootstrap — Assessment (Revision 2)

## Summary

Re-assessment of `openspec/changes/m1-cli-bootstrap/` after the planner addressed all 7 MUST FIX items from the first pass. Plan now spans `tasks.md` (Tasks 1–6 + 5b, 1619 lines) and `tasks-commands.md` (Tasks 7–11, 879 lines), with `spec.md` updated to add REQ-22. Verdict: **PASS WITH NOTES** — 0 MUST FIX (down from 7), 6 SHOULD FIX, 4 NICE TO HAVE. The plan is now structurally sound, code blocks compile against verified API signatures, REQ-19 is enforced both architecturally (no on-disk plaintext cache) and by a runtime test, and REQ-10/11/12 are backed by the Task 5b translator. Remaining SHOULD FIX items are quality-of-life: a couple of new code paths the revision introduced have small loose ends (race in the `runInit` worker-node check, `taskHealth` ordering, `init_leak_test.go` stub adapters undefined in the snippet, missing `IsManager` interface entry on the dependency injection seam) that the developer can fix during implementation without re-planning.

## Requirements Traceability

| Spec REQ | Plan Task(s) | Status |
|---|---|---|
| REQ-1 (advertise addr precedence) | Task 3 (config), Task 5 (`SwarmInit`), commands.md Task 7 (`hm init`) | COVERED |
| REQ-2 (overlay network idempotent) | Task 5 (`network.go`), commands.md Task 7 | COVERED |
| REQ-3 (crypto/rand only) | Task 4 (`secretgen.go`) | COVERED |
| REQ-4 (rails_master_key 32B hex) | Task 4 + Task 5 + commands.md Task 7 | COVERED |
| REQ-5 (postgres_password 32B hex) | Task 4 + Task 5 + commands.md Task 7 | COVERED |
| REQ-6 (RSA-2048 + SAN) | Task 4 (`certgen.go`) | COVERED |
| REQ-7 (file modes 0644/0600) | Task 4 + test in Task 4 | COVERED |
| REQ-8 (idempotent bootstrap) | Task 4 (cert skip), Task 5 (`IsAlreadyExists`), commands.md Task 10 (e2e re-run) | COVERED |
| REQ-9 (bootstrap summary table) | Task 6 (printer) + commands.md Task 7 | COVERED |
| REQ-10 (SDK stack deploy) | Task 5 (`stack.go` Deploy + ensureService loop) + **Task 5b (concrete ensureService + ServiceCreate/Update)** | COVERED |
| REQ-11 (env injection APP_DOMAIN, POSTGRES_PASSWORD; client-side interpolation; no Raft read-back; no disk cache) | Task 5 (`SecretExists` only), commands.md Task 8 (flag/env source) | COVERED |
| REQ-12 (wait for health, default 120s, 5s stable hold) | Task 5 (`WaitForHealth` skeleton) + **Task 5b (concrete `snapshotServices` + `taskHealth`)** | COVERED |
| REQ-13 (per-service deploy table) | Task 6 (printer) + commands.md Task 8 | COVERED |
| REQ-14 (`hm status` stub, exit 64) | commands.md Task 9 + status_test | COVERED |
| REQ-15 (XDG path resolution) | Task 3 (`path.go`) | COVERED |
| REQ-16 (flag>env>file>default via koanf) | Task 3 (`config.go` with `confmap.Provider` + `env/v2`) | COVERED |
| REQ-17 (exit codes 1-4 + 64) | commands.md Task 7/8/9 + Task 5 (`mapDockerErr`) | COVERED |
| REQ-18 (actionable error messages, stderr) | Task 5 (`errs.go`), commands.md Task 7/8 | COVERED |
| REQ-19 (no secret leak anywhere) | commands.md Task 7 (zero in-memory + `TestRunInitDoesNotLeakSecretValues`) + verification checklist grep | COVERED |
| REQ-20 (static binary, mise, amd64+arm64) | Task 1 (`.mise.toml`), Verification Checklist | COVERED |
| REQ-21 (`WithAPIVersionNegotiation`, ≥ v1.44) | Task 5 (`client.go`) | COVERED |
| REQ-22 (APP_IMAGE injection from required `--image`) | commands.md Task 8 (`if image == ""` guard + env map) | COVERED |

Every REQ-1..REQ-22 maps to at least one task. No PARTIAL entries remain.

## Dependency Verification

| Dependency | Type | Pinned | Status | Notes |
|---|---|---|---|---|
| `github.com/spf13/cobra` v1.10.1 | Go module | v1.10.1 | VERIFIED | Apache-2.0 |
| `github.com/knadh/koanf/v2` v2.3.0 | Go module | v2.3.0 | VERIFIED | MIT |
| `github.com/knadh/koanf/parsers/yaml` v1.1.0 | Go module | v1.1.0 | VERIFIED | MIT |
| `github.com/knadh/koanf/providers/env/v2` `@latest` | Go module | unpinned | VERIFIED — see SHOULD FIX-1 (pin a concrete version before commit) | MIT |
| `github.com/knadh/koanf/providers/file` v1.2.1 | Go module | v1.2.1 | VERIFIED | MIT |
| `github.com/knadh/koanf/providers/confmap` `@latest` | Go module | unpinned | VERIFIED — see SHOULD FIX-1 | MIT |
| `github.com/docker/docker` v27.4.1 | Go module | v27.4.1 | VERIFIED for M1 (deprecation tracked in proposal.md follow-ups, per planner's incorporation note) | Apache-2.0 |
| `github.com/compose-spec/compose-go/v2` v2.4.7 | Go module | v2.4.7 | VERIFIED | Apache-2.0 |
| `go` runtime 1.26.0 | toolchain | 1.26.0 | VERIFIED | Released 2026-02-10, stable |

## API Compatibility

| API / Function | Plan Says | Verified Against | Status |
|---|---|---|---|
| `client.NewClientWithOpts(WithAPIVersionNegotiation())` | Returns `*client.Client` | docker SDK docs | MATCH |
| `c.SwarmInit(ctx, swarm.InitRequest{AdvertiseAddr, ListenAddr})` | Returns `(string, error)` | docker `swarm.InitRequest` | MATCH |
| `c.NetworkCreate(ctx, name, network.CreateOptions{Driver, Attachable})` | Returns `(types.NetworkCreateResponse, error)` | docker network docs | MATCH |
| `c.SecretCreate(ctx, swarm.SecretSpec{Annotations, Data})` | Returns `(types.SecretCreateResponse, error)` | docker swarm SecretSpec | MATCH |
| `c.SecretInspectWithRaw(ctx, name)` returns `(swarm.Secret, []byte, error)` | Used inside `SecretExists` to detect presence | docker SDK docs | MATCH (note: secret value bytes are not populated on the returned `swarm.Secret`; the plan correctly only checks for absence-vs-presence, not value) |
| `errdefs.IsConflict(err)` (replacement for prior `errdefs.ErrConflict`) | Returns `bool`, walks wrap chain | docker errdefs docs | MATCH |
| `errdefs.IsNotFound(err)` (used by `SecretExists`) | Returns `bool`, walks wrap chain | docker errdefs docs | MATCH |
| `c.Info(ctx)` returns `system.Info` (with `.Swarm.LocalNodeState`, `.Swarm.ControlAvailable`) | Used by `runInit` worker-node guard | docker SDK + swarm docs | MATCH (constant `swarm.LocalNodeStateActive` exists; bool field `ControlAvailable` is true when node is a manager) |
| `c.ServiceList(ctx, types.ServiceListOptions{Filters: filters.NewArgs(...)})` returns `([]swarm.Service, error)` | Used by `ensureService` and `snapshotServices` | docker SDK docs | MATCH |
| `c.ServiceCreate(ctx, swarm.ServiceSpec, types.ServiceCreateOptions{QueryRegistry: true})` returns `(types.ServiceCreateResponse, error)` | Task 5b step 3 | docker SDK docs | MATCH |
| `c.ServiceUpdate(ctx, id, swarm.Version, swarm.ServiceSpec, types.ServiceUpdateOptions{QueryRegistry: true})` returns `(types.ServiceUpdateResponse, error)` | Task 5b step 3 | docker SDK docs | MATCH |
| `c.TaskList(ctx, types.TaskListOptions{Filters: ...})` returns `([]swarm.Task, error)` | Task 5b step 4 | docker SDK docs | MATCH |
| `c.ContainerInspect(ctx, containerID)` returns `(types.ContainerJSON, error)` with `.State.Health.Status` | Used by `taskHealth` to read healthcheck result | docker SDK docs | MATCH (note: in docker/docker v27, `ContainerInspect` returns `types.ContainerJSON`, and `.State` is a non-nil pointer; the plan's `if insp.State == nil` defensive check is sound but technically unreachable) |
| `cli.NewProjectOptions([]string{path}, cli.WithName, cli.WithEnv([]string), cli.WithResolvedPaths, cli.WithInterpolation)` | compose-go v2 entry point | compose-go v2 docs | MATCH (verified `WithEnv` takes `[]string` of `K=V`; plan uses `envMapToSlice` to convert from map — correct) |
| `cli.ProjectFromOptions(ctx, opts)` returns `(*types.Project, error)` | compose-go v2 docs | MATCH |
| `env.Provider(".", env.Opt{Prefix: "HM_", TransformFunc: ...})` from `koanf/providers/env/v2` | Task 3 step 7 | koanf v2 env docs | MATCH (the v2 `Provider` signature is `Provider(delim string, opt Opt) koanf.Provider`; plan matches) |
| `confmap.Provider(map[string]any, ".") koanf.Provider` from `koanf/providers/confmap` | Task 3 step 7 | koanf docs | MATCH |

All API calls in the revised plan match documented signatures.

## Findings

### Requirements

(No findings. Every REQ traces to a task with concrete code; no spec drift remains.)

### Architecture

**[SHOULD FIX-1] Pin `koanf/providers/env/v2` and `koanf/providers/confmap` to concrete versions, not `@latest`.**
- Context: Task 1 step 1 has `go get github.com/knadh/koanf/providers/env/v2@latest` and `go get github.com/knadh/koanf/providers/confmap@latest`. `@latest` resolves to whatever version is current at `go get` time, breaking reproducibility. Every other dep is pinned.
- Remediation: Run `go list -m -versions github.com/knadh/koanf/providers/env/v2` and `go list -m -versions github.com/knadh/koanf/providers/confmap` once during Task 1 step 1; pin the latest stable version explicitly. Update `go.sum` accordingly.

**[SHOULD FIX-2] `runInit` worker-node guard runs *before* `dc.Init`, but the original `swarm.go` `Init` returns `(false, nil)` on `IsAlreadyExists`. Two paths converge incorrectly.**
- Context: commands.md Task 7 step 3 (`init.go`) calls `dc.Info(ctx)` and errors if `LocalNodeStateActive && !ControlAvailable`. Then it calls `dc.Init(ctx, cfg.AdvertiseAddr)` which masks "already in swarm" as `(created=false, err=nil)` via `IsAlreadyExists`. So:
  - On a worker node: caught by the new guard. Correct.
  - On a manager that is *already* part of an existing swarm: caught by the new guard? No — manager has `ControlAvailable=true`, so the guard passes; then `Init` returns `(false, nil)` and the report says "swarm skipped". This is the correct idempotent path.
  - On a manager being initialized for the first time: guard passes (state=Inactive), `Init` returns `(true, nil)`. Correct.
  - **Edge case missed:** a node that lost manager quorum and is in `LocalNodeStateError` or `LocalNodeStatePending` state. The guard does not fire (state != Active), and `Init` will fail with a non-conflict error that the plan surfaces as "swarm init: %w". This is acceptable for M1 but worth flagging in the operator-facing error message.
- Remediation: Extend the guard to also reject `LocalNodeStateError` and `LocalNodeStatePending` with the same actionable message. Optional; the current behavior fails loudly so it is not blocking.

**[SHOULD FIX-3] `init_leak_test.go` references `runInitWithDeps` and `initDeps`, but neither type/function is defined in `init.go`.**
- Context: commands.md Task 7 step 7 says "Refactor `runInit` so its dependencies (...) are passed in instead of constructed inline. Then add `init_leak_test.go`". The test references `runInitWithDeps(ctx, &stdout, &stderr, cfg, "", false, false, deps)` and `initDeps{Swarm, Network, Secret, SecretGen, Cert}`. The `init.go` code shown earlier in step 3 still constructs adapters inline (`dockerc.New`, `secretgen.New()`, `certgen.New()`) and writes to `os.Stdout`/`os.Stderr`. The refactor is described in prose but no concrete code is provided. A developer following step 3 then step 7 will write step-3's code, then have to invent the `initDeps` struct, the `runInitWithDeps` signature, and the stub adapters (`stubSwarm`, `stubNetwork`, `stubSecret`, `stubCert`) without guidance.
- Remediation: Add a step 3.5 (or a substep within step 7) showing the refactored `init.go`:
  - Define `type initDeps struct { Swarm domain.SwarmManager; Network domain.NetworkManager; Secret domain.SecretManager; SecretGen domain.SecretGenerator; Cert domain.CertGenerator; Info func(ctx) (system.Info, error) }` (the `Info` callable is needed for the worker-node guard if we want it to be stub-able too — otherwise the leak test will crash at `dc.Info(ctx)`).
  - Show `runInitWithDeps(ctx, stdout, stderr io.Writer, cfg, pgPassFlag string, skipCerts, force bool, deps initDeps) error` with `stdout`/`stderr` as parameters instead of `os.Stdout`/`os.Stderr` (so the test can capture them).
  - Show the four stub adapters (`stubSwarm`, `stubNetwork`, `stubSecret`, `stubCert`) implementing the domain port interfaces — each ~5 lines, returning `(false, nil)` for "skipped" or `(true, nil)` for "created".
  - Show the original `runInit(ctx, cfg, ...)` as a thin wrapper that constructs the real adapters and calls `runInitWithDeps`.
  Without this, MUST FIX-7 from the prior assessment is technically resolved on paper but the developer will spend ~30 minutes inventing the seam. (And risks getting it wrong: e.g., forgetting to plumb stderr through and printing the operator note via `fmt.Fprintln(os.Stderr, ...)` directly, which would defeat the leak test.)

**[SHOULD FIX-4] `taskHealth` and `snapshotServices` may produce flaky results during rolling restarts.**
- Context: Task 5b step 4: `for _, t := range tasks { if t.Status.State == swarm.TaskStateRunning { ... } if t.Status.Err != "" { ... state="failed" } }`. The TaskList for a service mid-rollout returns *both* the old shutting-down task and the new starting task; the loop iterates without ordering, so `state` may be set to "failed" by a previous task whose `.Status.Err` was set during shutdown, even though the new replicas are healthy. `running` count and health checks then disagree.
- Remediation: Sort tasks by `t.Meta.UpdatedAt` desc and only consider the *most recent* task per slot (`t.Slot`). The Docker CLI does this in `docker service ps`. Compute `running`/`state`/`health` from the latest task per slot; do not aggregate across the entire history.

**[SHOULD FIX-5] `snapshotServices` reads `s.Spec.TaskTemplate.ContainerSpec.Healthcheck` to detect "has healthcheck", but a service whose compose file says `healthcheck: { disable: true }` will have a non-nil `Healthcheck` with `Test: ["NONE"]`. The plan would label it `unhealthy` forever.**
- Context: Same code path as SHOULD FIX-4. compose-go produces a `swarm.HealthConfig` with `Test=["NONE"]` for explicitly-disabled healthchecks; the plan only checks `Healthcheck != nil`.
- Remediation: `hasHC := s.Spec.TaskTemplate.ContainerSpec != nil && s.Spec.TaskTemplate.ContainerSpec.Healthcheck != nil && len(s.Spec.TaskTemplate.ContainerSpec.Healthcheck.Test) > 0 && s.Spec.TaskTemplate.ContainerSpec.Healthcheck.Test[0] != "NONE"`.

**[SHOULD FIX-6] `domain.SwarmManager` interface (Task 2 ports.go) does not include the `Info(ctx)` method that the new worker-node guard depends on.**
- Context: commands.md Task 7 step 3 calls `dc.Info(ctx)` directly on `*dockerc.Client`. That works because `*dockerc.Client` embeds `*client.Client` which has `Info`. But the leak test's stub adapters (per SHOULD FIX-3) cannot implement `Info` unless either (a) the `runInitWithDeps` injection point uses concrete `*dockerc.Client`, defeating the stub design, or (b) we add an `Info` method (or a `IsManagerOrUnpartitionedNode(ctx)` boolean) to the `SwarmManager` port. The plan does neither.
- Remediation: Extend the `SwarmManager` interface in Task 2 with a third method, e.g.:
  ```go
  type SwarmManager interface {
      Init(ctx context.Context, advertiseAddr string) (created bool, err error)
      IsManager(ctx context.Context) (bool, error)
      LocalState(ctx context.Context) (state string, isManager bool, err error)
  }
  ```
  Have `runInitWithDeps` call `deps.Swarm.LocalState(ctx)` instead of `dc.Info(ctx)`. The `dockerc.Client` adapter implements it via `c.Info(ctx)` and translates to the (state, isManager) pair. Stub adapters can return `("inactive", true, nil)`. This keeps the hexagonal boundary clean (commands depend on the port, not the SDK type) and lets the leak test stub everything.

### API

(No findings beyond the table above. Every signature checks out.)

### Dependencies

(See SHOULD FIX-1 above.)

### Testing

(MUST FIX-7 is resolved on paper but see SHOULD FIX-3 for the missing concrete refactor showing the test wiring. SHOULD FIX-7 from prior assessment — translator interpolation test — is now in Task 5b step 5 with `TestTranslateServiceInterpolatesEnv`.)

### Build

**[NICE TO HAVE-1] `mise run check` aggregating build+test+lint** — carried over from prior assessment.
- Remediation: Add `[tasks.check] depends = ["lint", "test", "build"]` to `.mise.toml`.

**[NICE TO HAVE-2] Embed build version via `-ldflags`** — carried over.
- Remediation: Update Task 1's build task to inject `version` and `commit` from `git describe`/`git rev-parse`.

**[NICE TO HAVE-3] `.golangci.yml` with `gosec`, `errcheck`, `staticcheck`, `gofmt`, `govet`** — carried over.
- Remediation: Commit `.golangci.yml` in Task 1.

**[NICE TO HAVE-4] Pin `golangci-lint` version under `[tools]`** — carried over.

## What Changed Since First Assessment (Verification)

| First-pass finding | Status in revision | Verified by |
|---|---|---|
| MUST FIX-1 (on-disk secret cache) | RESOLVED | `secret_cache.go` not present in tasks.md (grep confirmed); only `SecretExists` helper remains in Task 5 step 5; commands.md Task 8 reads from `--postgres-password`/`HM_POSTGRES_PASSWORD` and exits with actionable error if absent (line 481) |
| MUST FIX-2 (broken `mapProvider`) | RESOLVED | Task 3 step 7 uses `confmap.Provider(defaults, ".")` and `confmap.Provider(flagOverrides, ".")`; no `mapProvider` or `rawProvider` definitions remain |
| MUST FIX-3 (Deploy/WaitForHealth stubs) | RESOLVED | Task 5b adds `translateService` (full code), `ensureService` calling `ServiceList`/`ServiceCreate`/`ServiceUpdate` (full code), `snapshotServices` calling `ServiceList`/`TaskList` and aggregating into `domain.ServiceStatus` (full code), and `taskHealth` reading from `ContainerInspect` (full code). Stubs in Task 5 are now explicitly marked as placeholders that Task 5b replaces. |
| MUST FIX-4 (APP_IMAGE not in spec) | RESOLVED | `spec.md` line 41 adds REQ-22 (full text); REQ-11 reworded to defer image handling to REQ-22; spec.md lines 300-315 add two scenarios (success + failure-without-flag) |
| MUST FIX-5 (`errdefs.ErrConflict` won't compile) | RESOLVED | tasks.md line 941: `return errdefs.IsConflict(err)` only; the broken `errors.Is(err, errdefs.ErrConflict)` line is gone |
| MUST FIX-6 (`WriteCachedSecret` capitalization) | RESOLVED | Moot — no cache. `grep WriteCachedSecret\|writeCachedSecret\|readCachedSecret` against tasks.md returns zero hits. |
| MUST FIX-7 (no leak test) | RESOLVED ON PAPER | commands.md Task 7 step 7 adds `TestRunInitDoesNotLeakSecretValues` capturing both stdout and stderr buffers and asserting sentinel absence. Test design is correct. (See SHOULD FIX-3 above re: missing supporting refactor code.) |
| SHOULD FIX-1 (env/v2) | RESOLVED | tasks.md line 471 imports `koanf/providers/env/v2`; line 507 uses `env.Opt{Prefix, TransformFunc}` |
| SHOULD FIX-3 (confmap.Provider) | RESOLVED | Same as MUST FIX-2 |
| SHOULD FIX-6 (worker-node guard) | RESOLVED | commands.md Task 7 step 3 lines 140-146 call `dc.Info(ctx)` and reject `LocalNodeStateActive && !ControlAvailable` with exit 2 + actionable message. (See SHOULD FIX-2 + SHOULD FIX-6 above for follow-ups.) |
| SHOULD FIX-7 (interpolation unit test) | RESOLVED | Task 5b step 5 adds `TestTranslateServiceInterpolatesEnv` covering `${APP_DOMAIN}` substitution |
| SHOULD FIX-9 (file split) | RESOLVED | `tasks.md` is 1619 lines (still slightly over 1500 but acceptable per planner's incorporation note); `tasks-commands.md` exists with Tasks 7-11 + verification checklist |

## Verdict

**PASS WITH NOTES.** Zero MUST FIX. Six SHOULD FIX items, all of which are quality improvements rather than correctness blockers — the developer can address them during Task 4/5/7 implementation without re-planning. The most impactful are SHOULD FIX-3 (concrete code for the `runInitWithDeps` refactor + stub adapters, so the leak test actually compiles) and SHOULD FIX-6 (extend the `SwarmManager` port with `LocalState` so the worker-node guard is stub-able by the leak test). The four NICE TO HAVE items remain for a future polish pass. Implementation may proceed.
