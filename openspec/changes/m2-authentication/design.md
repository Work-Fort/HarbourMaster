# M2 Authentication — Design

## Architecture Overview

The authentication system follows hexagonal architecture as defined in `docs/ARCHITECTURE.md` section 5. An `AuthenticationPort` interface defines the contract; three adapters implement it. The active adapter is selected at boot time from the `AUTH_STRATEGY` environment variable.

```
HTTP Request
    │
    ▼
┌─────────────────────────────────┐
│ SessionsController (inbound)    │
│   - skip_before_action for new/create
│   - rate limiting (before_action)
│   - calls adapter via config    │
└────────────┬────────────────────┘
             │
             ▼
┌─────────────────────────────────┐
│ Rails.application.config        │
│   .auth_adapter                 │
│   (set by initializer)          │
└────────────┬────────────────────┘
             │
             ▼
┌─────────────────────────────────┐
│ AuthenticationPort              │
│   authenticate(request)         │
│   provider_name                 │
│   sso?                          │
└────────────┬────────────────────┘
             │
    ┌────────┼────────┐
    ▼        ▼        ▼
┌───────┐ ┌──────┐ ┌──────┐
│ Local │ │ SAML │ │ OIDC │
│Adapter│ │Adapt.│ │Adapt.│
└───┬───┘ └──┬───┘ └──┬───┘
    │        │        │
    ▼        ▼        ▼
┌─────────────────────────────────┐
│ AdminUser (Active Record)       │
│   has_secure_password           │
│   provider/uid columns          │
└─────────────────────────────────┘
```

## Key Technical Decisions

### 1. SSO Guard Location — Adapter, Not Model

**Decision:** `LocalAuthAdapter#authenticate` returns nil when the user is an SSO user (`sso_user? == true`).

**Rationale:** The model is a persistence adapter in hexagonal architecture. Policy decisions (who may authenticate via which mechanism) belong in the authentication adapter. This prevents bypass if `has_secure_password`'s `authenticate` method is called directly on the instance elsewhere.

**Reference:** `openspec/ambiguities.md` — "SSO user local login prevention"

### 2. Rate Limiting Storage — memory_store

**Decision:** Use `Rails.cache` with `:memory_store` for rate limit counters.

**Rationale:** The controller runs exactly 1 replica (REQ-85). `:memory_store` supports atomic `increment` operations and has no external dependencies. Counters reset on deploy (container recreation) — acceptable for an intranet tool.

**Configuration:**
```ruby
# config/environments/production.rb
config.cache_store = :memory_store
```

**Reference:** `openspec/ambiguities.md` — "Login rate limiter storage backend"

### 3. No Barman in M2 Dockerfile

**Decision:** The M2 Dockerfile installs only `postgresql-client-17`, `libpq-dev`, and `curl`. Barman packages are deferred.

**Rationale:** YAGNI — shipping untested dependencies increases image size without benefit. A Dockerfile rebuild when the Postgres engine ships is low-cost.

**Reference:** `openspec/ambiguities.md` — "Barman in M2 Dockerfile"

### 4. OmniAuth CSRF Protection

**Decision:** Include `omniauth-rails_csrf_protection` (~> 2.0) as a required dependency.

**Rationale:** OmniAuth 2.x requires POST for initiating auth flows (CVE-2015-9284 mitigation). Without this gem, OmniAuth POST routes are rejected by Rails' CSRF middleware. Version 2.0 is required for compatibility with the OmniAuth 2.1 series.

**Reference:** `openspec/ambiguities.md` — "omniauth-rails_csrf_protection gem inclusion"

### 5. Database-Backed Sessions

**Decision:** Use Active Record session store (via `activerecord-session_store` gem ~> 2.1) for server-side session storage. If `activerecord-session_store` is incompatible with Rails 8.1.3 at implementation time, switch to the `stored_session` gem (~> 0.4) which explicitly supports Rails 8+.

**Rationale:** Sessions must be revocable server-side. Cookie-store sessions (Rails default) cannot be remotely invalidated — a compromised cookie remains valid until expiry. The Active Record store also gives visibility into active sessions for future admin tooling.

**Compatibility gate:** At the start of implementation (Task 5), verify the gem's gemspec allows Rails 8.1. The `stored_session` gem is a drop-in alternative maintained for Rails 8+ specifically.

**Migration:**
```ruby
class CreateSessions < ActiveRecord::Migration[8.1]
  def change
    create_table :sessions do |t|
      t.string :session_id, null: false
      t.text :data
      t.timestamps
    end
    add_index :sessions, :session_id, unique: true
    add_index :sessions, :updated_at
  end
end
```

**Reference:** `openspec/ambiguities.md` — "Session store — cookie vs database-backed"

### 6. AUTH_STRATEGY in docker-stack.yml

**Decision:** Include `AUTH_STRATEGY=${AUTH_STRATEGY:-local}` in the controller service environment, defaulting to `local`.

**Rationale:** Operators can switch to SSO by setting the variable in their `.env` file without modifying the stack file.

**Reference:** `openspec/ambiguities.md` — "AUTH_STRATEGY env var in docker-stack.yml"

### 7. SSO Login View — No Hybrid Form

**Decision:** When `AUTH_STRATEGY` is `saml` or `oidc`, the login view shows ONLY an SSO button. No email/password fields.

**Rationale:** The architecture explicitly selects one strategy via env var. Hybrid mode is architecturally inconsistent with single-strategy selection. If the IdP is down, the operator changes `AUTH_STRATEGY=local` and redeploys.

**Reference:** `openspec/ambiguities.md` — "Login view behavior when AUTH_STRATEGY is SSO"

### 8. Email Update on Every SSO Login

**Decision:** SSO adapters update `email` from `auth_hash.info.email` on every login, not just on first provisioning.

**Rationale:** The `uid` is the stable identifier. Emails change (name changes, domain migrations). Keeping stale emails confuses operators and produces incorrect audit logs.

**Reference:** `openspec/ambiguities.md` — "AdminUser email update on subsequent SSO logins"

### 9. IP Allowlist Applies to Authenticated Routes Only

**Decision:** The IP allowlist (`enforce_ip_allowlist`) is skipped on login and logout endpoints (`SessionsController#new`, `#create`, `OmniauthCallbacksController#callback`, `#failure`). It protects only post-authentication resources.

**Rationale:** The login page must remain accessible from any IP so operators can diagnose connectivity. Brute-force attacks from non-allowlisted IPs are mitigated by `LoginRateLimiter` (5/min per IP, 10/hour per email). Blocking the login page would prevent operators from even discovering whether the service is reachable during allowlist misconfiguration.

## Gem Versions (Verified 2026-05-03)

| Gem | Version Constraint | Latest Verified | Notes |
|-----|-------------------|-----------------|-------|
| `bcrypt` | ~> 3.1 | 3.1.22 | CVE-2026-33306 fix (Mar 2026) |
| `omniauth` | ~> 2.1 | 2.1.4 | Oct 2025 release |
| `omniauth-saml` | ~> 2.2 | 2.2.4 | May 2025 release |
| `omniauth_openid_connect` | ~> 0.8 | 0.8.x | Active fork under omniauth org |
| `omniauth-rails_csrf_protection` | ~> 2.0 | 2.0.1 | Required for OmniAuth 2.1 compatibility |
| `activerecord-session_store` | ~> 2.1 | 2.2.0 | Rails 8.1 compat must be verified at implementation time; fallback: `stored_session` ~> 0.4 |

```ruby
gem "bcrypt", "~> 3.1"
gem "omniauth", "~> 2.1"
gem "omniauth-saml", "~> 2.2"
gem "omniauth_openid_connect", "~> 0.8"
gem "omniauth-rails_csrf_protection", "~> 2.0"
gem "activerecord-session_store", "~> 2.1"  # or stored_session ~> 0.4 if incompatible with Rails 8.1
```

## Directory Structure (M2 additions)

```
harbour-master/                         (existing Rails app)
├── app/
│   ├── adapters/
│   │   ├── local_auth_adapter.rb       [NEW]
│   │   ├── saml_auth_adapter.rb        [NEW]
│   │   └── oidc_auth_adapter.rb        [NEW]
│   ├── controllers/
│   │   ├── application_controller.rb   [MODIFY]
│   │   ├── concerns/
│   │   │   └── login_rate_limiter.rb   [NEW]
│   │   ├── sessions_controller.rb      [NEW]
│   │   └── omniauth_callbacks_controller.rb [NEW]
│   ├── domain/
│   │   └── ports/
│   │       └── authentication_port.rb  [NEW]
│   ├── models/
│   │   └── admin_user.rb              [NEW]
│   └── views/
│       └── sessions/
│           └── new.html.erb           [NEW]
├── bin/
│   └── docker-entrypoint             [NEW]
├── config/
│   ├── initializers/
│   │   ├── authentication.rb          [NEW]
│   │   └── omniauth.rb               [NEW]
│   └── routes.rb                      [MODIFY]
├── db/
│   └── migrate/
│       ├── XXXX_create_admin_users.rb [NEW]
│       └── XXXX_create_sessions.rb    [NEW]
├── lib/
│   └── tasks/
│       └── admin.rake                 [NEW]
├── Dockerfile                         [NEW]
└── spec/
    ├── models/
    │   └── admin_user_spec.rb         [NEW]
    ├── adapters/
    │   ├── local_auth_adapter_spec.rb [NEW]
    │   ├── saml_auth_adapter_spec.rb  [NEW]
    │   └── oidc_auth_adapter_spec.rb  [NEW]
    ├── controllers/
    │   ├── sessions_controller_spec.rb [NEW]
    │   └── omniauth_callbacks_controller_spec.rb [NEW]
    ├── concerns/
    │   └── login_rate_limiter_spec.rb [NEW]
    ├── domain/
    │   └── ports/
    │       └── authentication_port_spec.rb [NEW]
    ├── requests/
    │   ├── authentication_spec.rb     [NEW]
    │   └── ip_allowlist_spec.rb       [NEW]
    ├── support/
    │   └── shared_examples/
    │       └── authentication_port.rb [NEW]
    └── system/
        └── login_spec.rb             [NEW]

docker-deployment/example-app/        (deployment repo)
├── scripts/
│   └── init-admin-db.sql             [NEW]
└── docker-stack.yml                  [MODIFY]
```

## Session Management Flow

```
Local Login:
  POST /session → SessionsController#create
    → rate limit check (LoginRateLimiter)
    → adapter.authenticate(request)
    → set session[:admin_user_id]
    → update last_login_at/last_login_ip
    → redirect to root_path

SSO Login:
  POST /session → SessionsController#create
    → adapter.sso? == true
    → redirect to /auth/{provider}
    → OmniAuth middleware handles OAuth/SAML flow
    → GET/POST /auth/{provider}/callback
    → OmniauthCallbacksController#callback
    → adapter.authenticate(request)  [reads omniauth.auth env]
    → set session[:admin_user_id]
    → redirect to root_path

Logout:
  DELETE /session → SessionsController#destroy
    → reset_session
    → redirect to new_session_path
```

## Deployment Architecture

```
┌─────────────────────────────────────────────────────────────┐
│ Docker Swarm                                                 │
│                                                              │
│  ┌─────────┐  admin.APP_DOMAIN  ┌─────────────────────────┐│
│  │ Traefik │ ──────────────────▶│ controller               ││
│  │ :443    │                    │ (harbour-master:latest)  ││
│  └─────────┘                    │ Port 3000               ││
│                                 │                          ││
│  Secrets:                       │ ENV:                     ││
│  - admin_master_key ────────────│ - RAILS_MASTER_KEY       ││
│  (mounted /run/secrets/)        │ - DATABASE_URL           ││
│                                 │ - AUTH_STRATEGY          ││
│                                 │ - ADMIN_ALLOWED_CIDRS    ││
│  ┌──────────────┐              │                          ││
│  │ PostgreSQL   │◀─────────────│ (via internal network)   ││
│  │ harbour_     │              └─────────────────────────┘│
│  │ master_      │                                          │
│  │ production   │                                          │
│  └──────────────┘                                          │
└─────────────────────────────────────────────────────────────┘
```

## Testing Strategy

| Layer | What | How |
|-------|------|-----|
| Model unit | AdminUser validations, `sso_user?`, password hashing | RSpec model specs |
| Port compliance | All adapters respond to port methods | Shared examples |
| Adapter unit | LocalAuth success/failure/SSO-guard, SAML/OIDC JIT provisioning | RSpec with mocked requests |
| Controller request | Login flow, logout, rate limiting, IP allowlist | Request specs |
| System | Full local login flow, SSO redirect | Capybara + Cuprite |
| Integration | Dockerfile builds, entrypoint reads secrets | Docker build in CI |
