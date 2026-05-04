# M2 Authentication

## Summary

Deliver the complete authentication system for the HarbourMaster controller: local password auth, SAML 2.0 SSO, and OpenID Connect SSO, all selectable via a single `AUTH_STRATEGY` environment variable. Additionally deliver the controller Dockerfile, Docker Swarm service definition, database initialization script, and Docker secret configuration — making the controller deployable into the existing Swarm stack.

## Motivation

Authentication is a cross-cutting concern that every subsequent milestone depends on. Every controller added from M3 onward inherits this complete, tested authentication system with strategy selection. Splitting auth across milestones would mean building on a partial layer then retrofitting SSO later. Delivering all three adapters now means the hexagonal `AuthenticationPort` contract is proven early and never needs breaking changes.

The deployment artifacts (Dockerfile, docker-stack.yml additions, entrypoint) are included because the controller cannot be tested in a production-like environment without them. Integration testing against the real Swarm stack validates the full boot sequence: secret reading, DB readiness, migration, and Traefik routing.

## Affected Specs

- `openspec/specs/authentication/spec.md` — **new capability**. All 94 requirements (REQ-1 through REQ-94) are new.

## Scope

### In scope

- `AdminUser` model with `has_secure_password`, migration, validations, SSO columns
- `AuthenticationPort` interface (`authenticate`, `provider_name`, `sso?`)
- Three adapters: `LocalAuthAdapter`, `SamlAuthAdapter`, `OidcAuthAdapter`
- Strategy selection initializer (`AUTH_STRATEGY` env var)
- OmniAuth configuration initializer (conditional SAML/OIDC middleware)
- `SessionsController` with login/logout
- `OmniauthCallbacksController` for SSO callbacks
- `ApplicationController` filters: `require_authentication`, `enforce_ip_allowlist`
- `LoginRateLimiter` concern (5/min per IP, 10/hour per email)
- `admin:create_user` rake task
- Login view with Voidable components (adapts for SSO vs local)
- Database-backed sessions (Active Record session store)
- Controller Dockerfile (multi-stage, ruby:4.0.3-slim, no Barman)
- Controller service definition in docker-stack.yml
- `scripts/init-admin-db.sql` for database creation
- `admin_master_key` Docker secret
- `bin/docker-entrypoint` (secret read, DB wait, db:prepare, exec CMD)
- OmniAuth routes for SSO callbacks

### Explicitly out of scope

- Dashboard shell (M3)
- Engine UI (M4+)
- Barman packages in Dockerfile (deferred to Postgres engine milestone)
- Self-registration (admin users are seeded via rake task or JIT-provisioned via SSO)
- Password reset flow (operators use rake task or SSO)
- Multi-factor authentication
- API token authentication

## Risks

| Risk | Mitigation |
|------|------------|
| `activerecord-session_store` compatibility with Rails 8.1 | Verify gem works with Rails 8.1; fall back to `stored_session` gem if needed |
| OmniAuth 2.x CSRF requirement | `omniauth-rails_csrf_protection` gem included; tested in integration specs |
| Ruby 4.0.3 compatibility with auth gems | Pin tested versions; verify in CI before merge |
| Single-replica rate limiting resets on deploy | Acceptable for intranet admin tool; documented as known limitation |

## Delivery Plan

Split into three sub-plans (A/B/C) to keep each under 15 tasks:

- **Plan A (Domain + Infrastructure layer):** Model, port, adapters, initializers, session store, rake task
- **Plan B (Web layer):** Controllers, views, routes, rate limiting, application filters
- **Plan C (Deployment layer):** Dockerfile, docker-stack.yml, entrypoint, DB init, secret
