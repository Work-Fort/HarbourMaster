# Ambiguity Report

Decisions surfaced while writing `openspec/specs/cli-bootstrap/spec.md`. The spec-writer made each call below; the project owner should confirm or override before implementation begins.

## Stack-file `${VAR}` interpolation responsibility

**Source says:** The team-lead's task brief says `hm deploy` "Sets required environment variables (APP_DOMAIN, POSTGRES_PASSWORD from secret)" and "Runs `docker stack deploy`." The example-app stack file references `${APP_DOMAIN}` and `${POSTGRES_PASSWORD}` directly.
**Ambiguity:** It is not specified whether the CLI must perform `${VAR}` substitution itself before sending the stack file to the daemon, or whether the Docker SDK's stack-deploy path handles compose-style interpolation natively.
**Decision made:** REQ-11 specifies that the CLI builds the env and relies on the daemon-side compose processing to resolve `${VAR}` tokens, matching the behavior of the `docker` CLI. Plan-level investigation will confirm whether the SDK call needs an explicit interpolation pre-pass.
**Alternative interpretation:** The CLI implements its own interpolator over the YAML before deploying.
**Impact if wrong:** Deploys silently succeed but services start with literal `${APP_DOMAIN}` strings as Traefik host rules — Traefik routing breaks, no error surfaced.

## Existing-secret behavior — skip vs rotate

**Source says:** The team-lead's brief lists "Secret already exists (not an error — skip)" under error scenarios.
**Ambiguity:** "Skip" could mean (a) leave the existing secret value untouched, or (b) overwrite with a freshly generated value but treat the prior existence as non-fatal.
**Decision made:** REQ-4 and REQ-5 specify skip = leave existing value untouched (no rotation). This preserves continuity for redeploys; rotation forces redeploy of every consumer.
**Alternative interpretation:** Always regenerate so `hm init --force` is unnecessary for secret rotation.
**Impact if wrong:** Operators expecting `hm init` to refresh secrets get stale values; or operators expecting stable secrets get every consumer service redeployed unexpectedly.

## `hm status` exit code in M1

**Source says:** Brief states "this ships with M3 but define the interface now." CLI conventions document exit codes 1-4 for operational failures but do not assign a code for "not yet implemented."
**Decision made:** REQ-14 specifies exit code `64` (modeled on `EX_USAGE` from sysexits.h) so it is unambiguously distinct from real failures (1-4).
**Alternative interpretation:** Exit `0` (the command "succeeded" by surfacing its placeholder), or exit `1` (treat as a generic failure).
**Impact if wrong:** CI scripts that branch on `hm status` exit codes get the wrong signal during the M1→M3 window.

## `--cert-dir` default for non-Linux operator workstations

**Source says:** The brief specifies "configurable cert directory" without a default. The example-app stack mounts `/srv/certs` on the server.
**Decision made:** REQ-7 defaults `--cert-dir` to `/srv/certs` to match the server-side mount path. Operators running `hm` on macOS workstations will need to override.
**Alternative interpretation:** Default to `$XDG_DATA_HOME/hm/certs` or the current working directory for portability.
**Impact if wrong:** macOS operators get permission-denied errors writing to `/srv/certs` and must always pass `--cert-dir`.

## `--stack-name` derivation when `--stack-file` basename collides

**Source says:** The brief does not mention stack name. The `docker stack deploy` API requires a stack name.
**Decision made:** A `--stack-name` flag is implied; default is the basename of `--stack-file` without extension. REQ-10 covers the deploy itself but does not explicitly require this flag — the planner should make it explicit in tasks.md.
**Alternative interpretation:** Require `--stack-name` to be explicit (no default), or hardcode to `harbourmaster`.
**Impact if wrong:** Two stack files with the same basename in different directories overwrite each other's deployments without warning.

## `traefik_public` network attachable flag

**Source says:** Brief says "Creates overlay network (traefik_public)" without specifying flags. The example-app `docker-stack.yml` declares it as `driver: overlay` with no `attachable` flag.
**Decision made:** REQ-2 specifies `Attachable=true` so external standalone containers (e.g., a one-off troubleshooting container) can join the network. This matches Swarm best practice for shared overlay networks.
**Alternative interpretation:** Leave `Attachable=false` (the Docker default) for stricter isolation.
**Impact if wrong:** Future debugging via `docker run --network=traefik_public ...` fails; or, alternately, looser network boundary than intended.

## `internal` overlay network creation

**Source says:** The example-app stack declares both `traefik_public` and `internal` networks. The brief mentions creating `traefik_public` but is silent on `internal`.
**Decision made:** Per the spec, `hm init` does NOT pre-create `internal`; it is created by `docker stack deploy` via the stack file's `networks` block (with `internal: true`). This is documented in the Purpose discussion of REQ-2 implicitly — the planner should make sure the design.md echoes this.
**Alternative interpretation:** `hm init` pre-creates both networks.
**Impact if wrong:** Either redundant pre-creation (harmless, just confusing) or stack deploy fails because the network is missing (would not happen with current Docker behavior, but worth flagging).

## Log format default

**Source says:** CLI conventions document mentions `slog` for "structured logging (JSON output)" but the brief does not specify the operator-facing format.
**Decision made:** REQ-19's scenario notes `--log-format=json` exists; the spec implies the default is human-readable text on stdout with structured JSON only when the flag is set. This is consistent with operator-friendly defaults.
**Alternative interpretation:** Always emit JSON to stderr (more parseable, less friendly).
**Impact if wrong:** Operators reading bootstrap output get JSON they did not ask for; or CI parsers fail because they expected JSON.
