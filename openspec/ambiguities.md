# Ambiguity Report

Decisions surfaced while writing OpenSpec capability specs. The spec-writer made each call below; the project owner should confirm or override before implementation begins.

---

# Milestone 1: CLI Bootstrap

Decisions surfaced while writing `openspec/specs/cli-bootstrap/spec.md`.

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

---

# Milestone 2: Authentication

Decisions surfaced while writing `openspec/specs/authentication/spec.md`.

## SSO user local login prevention — adapter vs model responsibility

**Source says:** ROADMAP says "SSO users cannot log in via password form" and ADMIN_SERVICE_PLAN shows the `LocalAuthAdapter` simply checking `user&.authenticate(password)` without an SSO guard.
**Ambiguity:** Should the SSO-user guard live in the adapter (return nil for SSO users) or in the model (override `authenticate` to return false for SSO users)?
**Decision made:** REQ-13 places the guard in `LocalAuthAdapter#authenticate` — it returns nil when the found user has `sso_user? == true`. This keeps the model a simple persistence layer (hexagonal principle) and the policy decision in the adapter.
**Alternative interpretation:** Override `authenticate` in the model to return `false` when `provider` is present.
**Impact if wrong:** If placed in the model, the guard might be bypassed by code that calls `has_secure_password`'s `authenticate` method directly on the instance.

## Login rate limiter storage backend

**Source says:** ADMIN_SERVICE_PLAN section 8.10 uses `Rails.cache.increment` for rate limiting. The project scaffolding skips Solid Cache (`--skip-solid`).
**Ambiguity:** Without Solid Cache, what backs `Rails.cache`? The spec uses `Rails.cache.increment` which requires an atomic increment operation. Rails' default `:file_store` does not support atomic increments; `:memory_store` supports it but is per-process (not shared across replicas).
**Decision made:** REQ-59 and REQ-60 use `Rails.cache` without specifying the store, since the admin service runs a single replica (REQ-85). `:memory_store` is sufficient for single-process rate limiting. The implementation should configure `config.cache_store = :memory_store` in production for this purpose.
**Alternative interpretation:** Use database-backed counters in the `admin_users` table or a dedicated `login_attempts` table for persistence across restarts.
**Impact if wrong:** Rate limit counters reset on every deploy (containers recreated). Acceptable for an intranet admin tool with a single replica, but would be insufficient if replicas increase.

## Barman in M2 Dockerfile — include or defer?

**Source says:** ROADMAP line 120 says the Admin Dockerfile includes `postgresql-client-17` and is multi-stage. ADMIN_SERVICE_PLAN section 7.1 shows the Dockerfile installing `barman` and `barman-cli`. However, the Postgres engine (Barman integration) ships in a later milestone.
**Ambiguity:** Should M2's Dockerfile include Barman packages (anticipating future milestones) or only what M2 needs?
**Decision made:** REQ-75 specifies that M2's Dockerfile installs only `postgresql-client-17`, `libpq-dev`, and `curl`. Barman packages are deferred to the milestone that delivers the Postgres engine. This keeps the M2 image smaller and avoids shipping untested dependencies.
**Alternative interpretation:** Include Barman now to avoid a Dockerfile change later.
**Impact if wrong:** An additional Docker image rebuild is required when the Postgres engine milestone ships. This is low-cost and aligns with YAGNI.

## omniauth-rails_csrf_protection gem inclusion

**Source says:** Neither the ROADMAP nor ADMIN_SERVICE_PLAN explicitly mentions CSRF protection for OmniAuth. However, OmniAuth 2.x requires POST for initiating auth flows (CVE-2015-9284 mitigation), and Rails needs `omniauth-rails_csrf_protection` to make this work with Rails' built-in CSRF protection.
**Ambiguity:** Is this gem assumed or must it be explicitly specified?
**Decision made:** The spec's Architecture Constraints section lists `omniauth-rails_csrf_protection` (~> 1.0) as a required gem. Without it, OmniAuth POST routes will be rejected by Rails' CSRF middleware.
**Alternative interpretation:** Handle CSRF manually by skipping verification on OmniAuth routes.
**Impact if wrong:** OmniAuth POST initiations fail with `ActionController::InvalidAuthenticityToken` in production.

## Session store — cookie vs database-backed

**Source says:** ARCHITECTURE.md section 6 says "Sessions are stored server-side (database-backed via Active Record)" but ADMIN_SERVICE_PLAN does not explicitly configure a session store.
**Ambiguity:** Should the spec mandate Active Record session store, or leave it as a cookie store (Rails default)?
**Decision made:** The Security Constraints section requires database-backed sessions (Active Record session store) so sessions can be invalidated server-side. This matches ARCHITECTURE.md's security section.
**Alternative interpretation:** Use Rails default cookie store (encrypted, tamper-proof, but not revocable server-side).
**Impact if wrong:** Cookie-store sessions cannot be remotely invalidated — a compromised session cookie remains valid until expiry.

## AUTH_STRATEGY env var in docker-stack.yml

**Source says:** ROADMAP says "AUTH_STRATEGY env var selects adapter" and ADMIN_SERVICE_PLAN section 10.1 shows admin service environment but does not include AUTH_STRATEGY.
**Ambiguity:** Should the docker-stack.yml include AUTH_STRATEGY as a configurable environment variable?
**Decision made:** REQ-80 includes `AUTH_STRATEGY=${AUTH_STRATEGY:-local}` in the admin service environment, defaulting to `local` if unset. This allows operators to configure SSO by setting the variable in their `.env` file without modifying the stack file.
**Alternative interpretation:** Omit from docker-stack.yml; operators must set it via a custom override.
**Impact if wrong:** If omitted, the default works (local auth), but switching to SSO requires stack file modification rather than simple env var configuration.

## Login view behavior when AUTH_STRATEGY is SSO

**Source says:** ROADMAP says "Login view... adapts to show SSO buttons when SSO is configured." ADMIN_SERVICE_PLAN section 8.8 shows the `create` action redirecting to OmniAuth when `adapter.sso?` is true.
**Ambiguity:** For SSO mode, should the login page show ONLY an SSO button, or should it show both email/password fields AND an SSO button (hybrid)?
**Decision made:** REQ-69 specifies that when SSO is configured, the login view shows an SSO button that submits the form to trigger the redirect. REQ-70 specifies that local mode shows only email/password fields without an SSO button. The SSO-mode login page does NOT show email/password fields — it only shows the SSO button, since local login is disabled when SSO is active.
**Alternative interpretation:** Show both (hybrid mode allowing either local or SSO login on the same page).
**Impact if wrong:** If hybrid mode is desired, admins cannot fall back to local auth when the IdP is down. However, the architecture explicitly selects one strategy via env var, making hybrid mode architecturally inconsistent.

## AdminUser email update on subsequent SSO logins

**Source says:** ADMIN_SERVICE_PLAN shows `find_or_create_by!(provider: "saml", uid: auth_hash.uid)` with email set only in the creation block.
**Ambiguity:** If an SSO user's email changes in the IdP, should subsequent logins update the stored email?
**Decision made:** ~~Email not updated on subsequent logins.~~ **OVERRIDDEN by project owner:** The uid is the stable identifier independent of the email. Emails change (name changes, domain migrations). The spec (REQ-18, REQ-23) now mandates that email is updated from `auth_hash.info.email` on every login to reflect IdP changes.
**Alternative interpretation:** Only set email on first provisioning.
**Impact if wrong:** Stale emails in the admin user list confuse operators; audit logs reference outdated addresses.
