# HarbourMaster Incremental Delivery Roadmap

This document lays out the incremental delivery plan for HarbourMaster, the admin microservice that manages Docker Swarm infrastructure through a unified dashboard. Each milestone delivers working, testable functionality that builds on the previous one. The example-app remains independently deployable at every milestone.

For full architectural context, see [ARCHITECTURE.md](ARCHITECTURE.md). For implementation details, see [ADMIN_SERVICE_PLAN.md](ADMIN_SERVICE_PLAN.md).

---

## Standalone Deployment Guarantee

The example-app is always deployable to Docker Swarm without HarbourMaster. Its scripts, docker-stack.yml, and Traefik configs are self-contained. HarbourMaster adds management UI and automation on top — it never removes the ability to deploy manually. Scripts in example-app/ are marked as "optional" when HarbourMaster replaces their functionality, but they are never deleted.

The example-app serves as:

1. **A reference implementation of deployment patterns** — demonstrates the canonical way to deploy a Rails application with Docker Swarm, Traefik, PostgreSQL, and Solid adapters
2. **A standalone deployment for users who don't want HarbourMaster** — operators who prefer shell scripts and YAML files can use the example-app as-is, forever
3. **A test fixture for validating HarbourMaster's management of real services** — HarbourMaster is tested against the example-app's running stack to verify that its Docker Swarm management, Traefik configuration, and PostgreSQL backup features work correctly with real services

This guarantee is enforced by a simple rule: every pull request that modifies example-app/ must include a passing deployment test that deploys the example-app stack without HarbourMaster present.

---

### CLI as First-Class Citizen

The Go CLI (`hm`) grows alongside HarbourMaster. Every milestone that adds web UI functionality also ships corresponding CLI commands. The CLI communicates with HarbourMaster's API, providing a terminal-friendly alternative for every operation. This ensures operators always have both a web UI and a CLI option.

---

### Progressive Dashboard

The dashboard is a shell that engines populate with their own widgets. Each engine registers dashboard components — summary cards, status indicators, quick actions, and notifications — that appear on the root dashboard page. This follows the microfrontend pattern: engines are independently deployable units that contribute UI to a shared surface.

This maps to how Voidable (the project's UI library) supports Module Federation — each engine can deliver its own web components that the dashboard shell composes at runtime. As engines are built (M4-M9), the dashboard grows richer without modifying the shell.

The dashboard shell (M3) provides:
- Application layout (navigation, sidebar, content area)
- Widget mounting points with a registration API
- System-level status (Docker socket, PostgreSQL connectivity)

Each engine provides:
- A dashboard widget (summary card with key metrics)
- Optional: quick-action buttons, notification badges, alert banners

---

## Milestone Dependency Chain

```
M0: Foundation (Current)
 └─▶ M1: Go CLI (Bootstrap)
      └─▶ M2: Authentication
           └─▶ M3: Dashboard Shell
                └─▶ M4: Apps Engine (Read-Only)
                     └─▶ M5: Apps Engine (Write Operations)
                          └─▶ M6: Traefik Engine (Read + HTTP Provider)
                               └─▶ M7: Traefik Engine (Write Operations)
                                    └─▶ M8: Postgres Engine (Health + Monitoring)
                                         └─▶ M9: Postgres Engine (Backup/Restore)
```

Auth is a cross-cutting concern and belongs early in the dependency chain. All authentication strategies (local, SAML, OIDC) are delivered in M2 so that every subsequent milestone inherits a complete, tested authentication layer. The Dashboard Shell in M3 delivers the layout and widget mounting infrastructure — it assumes authentication is already done. Engines then progressively populate the dashboard with their own widgets (M4-M9).

---

## Milestone 0: Foundation (Current)

The current state of the project. Everything needed to deploy the example-app to Docker Swarm exists and works. The HarbourMaster Rails application has been scaffolded with engine skeletons and hexagonal directory structures in place.

- **Delivers:** A working Docker Swarm deployment of the example-app with Traefik ingress, TLS offloading, rate limiting, PostgreSQL, Solid Queue workers, and manual backup/restore scripts. A scaffolded HarbourMaster Rails application with three engine skeletons and gem dependencies installed.
- **Builds:** Rails 8.1.3 app scaffold at `/home/kazw/Work/harbour-master`, three mountable engine skeletons (`harbour_master-postgres`, `harbour_master-traefik`, `harbour_master-apps`), hexagonal directory structure (`domain/ports/`, `domain/services/`, `domain/entities/`, `adapters/`), Gemfile with dry-rb, docker-api, faraday, voidable-hotwire, rspec-rails, and authentication gems.
- **Tests:** Example-app deploys successfully to Docker Swarm. All four services (traefik, web, worker, db) start and pass health checks. Traefik routes HTTPS traffic to the web service. Rate limiting applies to `/api` routes. Backup and restore scripts execute successfully.
- **Docs:** ARCHITECTURE.md, ADMIN_SERVICE_PLAN.md, DEPLOYMENT.md are complete and current.
- **Example-app:** Fully deployable standalone with manual scripts. All scripts functional: `backup-postgres.sh`, `restore-postgres.sh`, `generate-csr.sh`, `generate-self-signed-cert.sh`.
- **Depends on:** Nothing — this is the starting state.

---

## Milestone 1: Go CLI (Bootstrap)

The first milestone to build after Foundation. The CLI solves the chicken-and-egg problem: Docker Swarm must be running before HarbourMaster can deploy, but HarbourMaster is what manages Docker Swarm. A single Go binary with no runtime dependencies on the target server is the entry point for the entire system — it bootstraps Docker Swarm, creates networks, generates secrets, and deploys the stack. Everything else depends on the infrastructure this CLI sets up.

- **Delivers:** `harbourmaster init` — single command to bootstrap an entire Docker Swarm deployment from scratch. `harbourmaster generate-certs` — generate self-signed TLS certificates or CSRs. `harbourmaster status` — verify deployment health. A statically compiled binary with no runtime dependencies — copy it to a fresh server and run it.
- **Builds:**
  - Go module at `cli/` directory with `go.mod`
  - Cobra command structure: `harbourmaster` root, `init`, `generate-certs`, `status` subcommands
  - `init` command sequence: check Docker installed, `docker swarm init --advertise-addr 127.0.0.1`, create overlay networks, generate and store Docker secrets (Rails master key, admin master key, PostgreSQL password), create host directories (`/srv/certs`, `/srv/backups/postgres`, `/srv/barman`), pull Docker images, deploy stack via `docker stack deploy`, wait for all services healthy, create initial admin user via rake task
  - `generate-certs` command: self-signed cert generation (replaces `generate-self-signed-cert.sh`), CSR generation (replaces `generate-csr.sh`)
  - `status` command: check Swarm status, list services with health, verify Traefik routing, test PostgreSQL connectivity
  - Docker SDK client (`github.com/docker/docker/client`) for Swarm operations
  - Graceful error handling with clear messages at each step
  - Cross-compilation targets: `linux/amd64`, `linux/arm64`
- **Tests:**
  - Unit: Command argument parsing, certificate generation logic, secret generation
  - Integration: Docker SDK calls with test Docker daemon (CI uses Docker-in-Docker)
  - E2E: Full `harbourmaster init` against a clean Docker installation
- **Docs:** Add CLI installation and usage documentation. Update DEPLOYMENT.md to reference CLI as the recommended bootstrap method while keeping manual steps as an alternative. Add CLI architecture section to ARCHITECTURE.md.
- **Example-app:** Simplifies initial setup that currently requires following DEPLOYMENT.md manually. The CLI automates what operators previously did by hand. Manual deployment remains fully documented and functional.
- **Depends on:** Milestone 0.

---

## Milestone 2: Authentication

All authentication — local password auth, SAML 2.0 SSO, and OpenID Connect SSO — is delivered in a single milestone. Auth is a cross-cutting concern that every subsequent milestone depends on. Splitting it across early and late milestones would mean building features for months on a partial auth layer, then retrofitting SSO later. Instead, the full `AuthenticationPort` with all three adapters ships here, so every controller added from M3 onward inherits a complete, tested authentication system with strategy selection via a single environment variable.

- **Delivers:** Complete authentication system with three strategies selectable via `AUTH_STRATEGY` environment variable (`local`, `saml`, `oidc`). Local authentication with email + password. SAML 2.0 SSO integration (Okta, Azure AD, ADFS). OpenID Connect SSO integration (Google Workspace, Auth0, Keycloak). JIT (Just-In-Time) user provisioning for SSO users. IP allowlisting. Login rate limiting. Login page with Voidable components that adapts to show SSO buttons when SSO is configured. `admin:create_user` rake task for seeding admin users.
- **Builds:**
  - `AdminUser` model with `has_secure_password`, migration, validations, `provider` and `uid` columns for SSO users, `sso_user?` method, unique index on `[provider, uid]`
  - `AuthenticationPort` — `authenticate`, `provider_name`, `sso?` interface methods
  - `LocalAuthAdapter` — password auth via `has_secure_password`, implements `AuthenticationPort`
  - `SamlAuthAdapter` — OmniAuth SAML strategy, finds or creates `AdminUser` by provider+uid, implements `AuthenticationPort`
  - `OidcAuthAdapter` — OmniAuth OIDC strategy, finds or creates `AdminUser` by provider+uid, implements `AuthenticationPort`
  - `config/initializers/authentication.rb` — strategy selection from `AUTH_STRATEGY` env var, instantiates the correct adapter
  - `config/initializers/omniauth.rb` — OmniAuth provider configuration from Rails credentials
  - `SessionsController` — login/logout with session management
  - `OmniauthCallbacksController` — handles SSO callback, establishes session
  - `ApplicationController` — `require_authentication` and `enforce_ip_allowlist` before_action filters
  - `LoginRateLimiter` concern — 5/min per IP, 10/hour per email
  - `admin:create_user` rake task for seeding admin users
  - Login view with Voidable components (`void-input`, `void-button`, `void-alert` for flash messages) — shows SSO button when `AUTH_STRATEGY` is `saml` or `oidc`
  - SSO configuration stored in Rails encrypted credentials (`saml:`, `oidc:` keys)
  - Admin Dockerfile (multi-stage build with `postgresql-client-17`)
  - Admin service definition in docker-stack.yml with Docker socket mount, manager-node constraint, Traefik labels for `admin.APP_DOMAIN`
  - `scripts/init-admin-db.sql` — creates `harbour_master_production` database on first PostgreSQL boot
  - `admin_master_key` Docker secret
- **Tests:**
  - Domain unit: AdminUser validations, password hashing, session management. Each adapter implements `AuthenticationPort`. `LocalAuthAdapter` authenticates correctly. SSO adapters handle OmniAuth auth hash.
  - Controller request: Login success/failure, rate limiting enforcement, IP allowlist rejection. OmniAuth callback creates session, failure redirects to login.
  - Shared examples: `AuthenticationPort` compliance spec (all three adapters respond to all port methods)
  - System (Capybara + Cuprite): Full local login flow, SSO redirect triggers correctly
  - Security: JIT provisioning creates `AdminUser` with random password, SSO users cannot log in via password form
- **Docs:** Add authentication configuration guide (local auth setup, SAML setup with Okta/Azure AD, OIDC setup with Google/Auth0). Update ARCHITECTURE.md section 4.1 to reflect implemented state. Update security section of ARCHITECTURE.md. Add troubleshooting section for common SSO issues. Add HarbourMaster deployment steps to DEPLOYMENT.md.
- **Example-app:** Unchanged — all scripts remain functional, no modifications to docker-stack.yml beyond adding the admin service definition. The example-app deploys and operates identically with or without the admin service. SSO is a HarbourMaster-only feature with no impact on the example-app.
- **Depends on:** Milestone 1.

---

## Milestone 3: Dashboard Shell

The dashboard shell — the container that engines will populate with widgets. Authentication is already complete from M2, so this milestone focuses on delivering the application layout, empty widget mounting points, and basic system-level status. This is the shell, not the content. Engines progressively contribute dashboard widgets starting in M4.

- **Delivers:** The dashboard shell: application layout (Voidable `void-nav-bar`, sidebar navigation, content area), empty widget slots with a registration API for engines to mount into, and basic system status (Docker socket reachable, PostgreSQL up and accepting connections). Fully protected by the authentication system delivered in M2. Deployed alongside the example-app in Docker Swarm.
- **Builds:**
  - `DashboardController#show` — renders widget grid from registered engine widgets, plus system status checks (Docker socket connectivity, PostgreSQL health via `pg_isready`)
  - `HarbourMaster::Dashboard` module — widget registration API (`register_widget`, `registered_widgets`) that engines use to contribute dashboard components
  - Application layout with Voidable `void-nav-bar`, sidebar, content area with widget mounting points
  - System status cards with `void-card` and `void-status-dot` for Docker and PostgreSQL health indicators
  - Docker initializer (`config/initializers/docker.rb`) — Docker API connectivity check on boot
  - CLI: `hm status` — system health summary from terminal (Docker socket, PostgreSQL, service counts)
- **Tests:**
  - Integration: Docker socket connectivity check, PostgreSQL health check
  - Unit: Widget registration API accepts and returns widget definitions
  - Controller request: GET /dashboard returns 200 with system status cards, unauthenticated requests redirect to login
  - System (Capybara + Cuprite): Dashboard renders with layout and system status after login
  - CLI: `hm status` integration tests
- **Docs:** Update ARCHITECTURE.md dashboard section. Add dashboard usage documentation.
- **Example-app:** Unchanged — all scripts remain functional. The example-app deploys and operates identically with or without the admin service.
- **Depends on:** Milestone 2.

---

## Milestone 4: Apps Engine (Read-Only)

The Apps engine gains read-only visibility into all Docker Swarm services. Operators can see every service, its replicas, health status, and live logs from the browser instead of running `docker service ls`, `docker service ps`, and `docker service logs` over SSH.

- **Delivers:** A services dashboard listing all Swarm services with their image, replica counts (desired vs running), health status, and last update time. A detail view for each service showing individual tasks/containers and their states. Live log tailing via Turbo Streams — operators can watch service logs in real time from the browser. **Dashboard widget:** a "Services" summary card on the root dashboard — service count, health overview across all services.
- **Builds:**
  - `ContainerOrchestrator` port — `list_services`, `service_status`, `stream_logs` methods
  - `DockerSwarmAdapter` — implements `ContainerOrchestrator` using `docker-api` gem for service listing and Faraday Unix socket client for log streaming
  - `SwarmService` entity (dry-struct) — id, name, image, replicas_desired, replicas_running, ports, labels, updated_at
  - `ServiceTask` entity — id, service_id, node_id, status, desired_state, container_id, error, started_at
  - `DeploymentStatus` entity — service_name, state, tasks, update_progress, message
  - `ListServices` domain service — fetches all services, maps to entities
  - `StreamLogs` domain service — enumerates log lines via Docker API streaming
  - `HarbourMaster::Apps::ServicesController` — index (service list), show (service detail)
  - `HarbourMaster::Apps::LogsController` — show (Turbo Stream log tailing)
  - Views: service list with `void-table`, `void-status-dot` for health, `void-badge` for replica counts, `void-drawer` for log panel
  - Engine routes at `/apps`
  - CLI: `hm services` — list all services; `hm logs <service>` — tail service logs
- **Tests:**
  - Domain unit: SwarmService entity construction, ListServices with injected double
  - Adapter integration: DockerSwarmAdapter with WebMock stubs for Docker API responses
  - Shared examples: `ContainerOrchestrator` compliance spec (responds to all port methods)
  - Controller request: GET /apps/services returns 200 with service data
  - System: Service list page renders, log viewer opens in drawer
  - CLI: `hm services` and `hm logs <service>` integration tests
- **Docs:** Add Apps engine usage documentation. Update ARCHITECTURE.md section 4.4 to reflect implemented read-only state.
- **Example-app:** Unchanged — all scripts remain functional. No modifications to example-app files. Operators can still use `docker service ls` and `docker service logs` directly.
- **Depends on:** Milestone 3.

---

## Milestone 5: Apps Engine (Write Operations)

The Apps engine gains write capabilities. Operators can scale services, trigger rolling deployments with new image tags, and roll back to previous versions — all through the browser with audit logging.

- **Delivers:** Scale controls on the service detail page (change replica count). Deploy controls (update image tag to trigger rolling deployment). Rollback button to revert to the previous service specification. Full audit logging of every write operation with operator identity, timestamp, action, and parameters. **Dashboard widget:** a "Recent Actions" widget on the root dashboard — last 5 audit log entries, quick-action buttons (scale, deploy).
- **Builds:**
  - `ContainerOrchestrator` port additions — `scale_service`, `deploy_service`, `rollback_service` methods
  - `DockerSwarmAdapter` write methods — scale via Docker API service update, deploy via image update, rollback via `PreviousSpec`
  - `ScaleService` domain service — validates replica count, delegates to adapter, returns Result monad
  - `TriggerDeploy` domain service — validates image tag format, initiates rolling update
  - `RollbackService` domain service — reverts to previous spec via Docker API
  - `AuditLog` Active Record model — records action, service_name, admin_user, parameters, response_status, timestamp
  - `ServicesController` additions — `scale`, `deploy`, `rollback` actions
  - Views: scale form with `void-input` for replica count, deploy form with `void-input` for image tag, rollback button with `void-dialog` confirmation, audit log table with `void-table`
  - Turbo Stream updates for deployment progress
  - CLI: `hm scale <service> <count>`, `hm deploy <service> <image>`, `hm rollback <service>`
- **Tests:**
  - Domain unit: ScaleService validates input and delegates, TriggerDeploy validates image tag
  - Adapter integration: DockerSwarmAdapter scale/deploy/rollback with WebMock
  - Controller request: POST /apps/services/:id/scale, POST /apps/services/:id/deploy, POST /apps/services/:id/rollback
  - System: Scale service flow end-to-end, deploy with progress tracking
  - Audit: Every write operation creates an AuditLog record
  - CLI: `hm scale`, `hm deploy`, and `hm rollback` integration tests
- **Docs:** Update Apps engine documentation with write operations. Add operational runbook for scaling and deployment via HarbourMaster.
- **Example-app:** Unchanged — manual deployment via `docker stack deploy` and scaling via `docker service scale` still work. Operators can choose either method. No scripts are affected.
- **Depends on:** Milestone 4.

---

## Milestone 6: Traefik Engine (Read + HTTP Provider)

The Traefik engine implements the HTTP provider endpoint and read-only configuration display. Traefik polls HarbourMaster for its dynamic configuration instead of reading from `dynamic.yml`. Operators can see the current Traefik configuration (routers, middlewares, TLS) in the browser.

- **Delivers:** An HTTP provider endpoint (`GET /traefik/provider`) that returns YAML configuration to Traefik. A configuration dashboard showing current routers, middleware chains, and TLS certificate details. Configuration versioning — every config state is saved with a version number, timestamp, and the operator who made the change. **Dashboard widget:** a "Routing" widget on the root dashboard — router count, active middlewares, TLS cert expiry warning.
- **Builds:**
  - `ProxyConfigProvider` port — `current_config`, `apply_config`, `config_versions`, `rollback_to` methods
  - `TraefikHttpAdapter` — DB-backed implementation of ProxyConfigProvider, reads/writes configuration from `harbour_master_traefik_configurations` table
  - `Route` entity — name, rule, entrypoints, service, tls, middlewares, priority
  - `MiddlewareChain` entity — name, type (rateLimit, headers, ipAllowList, etc.), config hash
  - `TlsCertificate` entity — cert_path, key_path, domains, not_after, auto_renew
  - `DynamicConfig` entity — version, routes, middlewares, tls_certificates, created_at, created_by
  - `GenerateConfig` domain service — builds YAML from entity graph using Ruby `YAML.dump`
  - `HarbourMaster::Traefik::ProviderController` — `show` action returning `application/x-yaml`, `verify_internal_network` filter
  - `HarbourMaster::Traefik::ConfigsController` — `show` (current config), `history` (version list)
  - `Configuration` Active Record model — version, config_data (JSONB), created_by, active flag
  - Migration: `create_harbour_master_traefik_configurations`
  - Views: config display with `void-table` for routers, `void-card` for middleware details, `void-tabs` for routers/middlewares/TLS sections
  - Traefik static config update — add `providers.http.endpoint` pointing to `http://admin:3000/traefik/provider`
  - Seed initial configuration from existing `dynamic.yml` content
  - CLI: `hm traefik config` — show current config; `hm traefik routers` — list routers
- **Tests:**
  - Domain unit: GenerateConfig produces valid YAML, Route/MiddlewareChain entity construction
  - Adapter integration: TraefikHttpAdapter reads/writes DB, generates correct YAML
  - Controller request: GET /traefik/provider returns 200 with YAML content type, rejects external IPs with 403
  - Shared examples: ProxyConfigProvider compliance spec
  - Integration: Traefik successfully polls the HTTP provider and applies configuration
  - CLI: `hm traefik config` and `hm traefik routers` integration tests
- **Docs:** Add Traefik engine documentation. Update ARCHITECTURE.md section 4.3 to reflect HTTP provider implementation. Document migration path from file provider to HTTP provider.
- **Example-app:** `traefik/dynamic.yml` becomes optional — the HTTP provider takes over dynamic configuration delivery. The file remains in the repository as fallback documentation and for users who deploy without HarbourMaster. No scripts are affected.
- **Depends on:** Milestone 5.

---

## Milestone 7: Traefik Engine (Write Operations)

The Traefik engine gains write capabilities. Operators can modify rate limits, add/remove middleware, manage TLS certificates, and roll back configuration changes — all through the browser.

- **Delivers:** Rate limit editing (requests/period, burst size) via the UI. Middleware management (add, edit, remove middleware chains). TLS certificate management (upload new certs, view expiry dates, rotate certificates). Configuration diff view (compare any two versions). Rollback to any previous configuration version. **Dashboard widget:** config change notifications on the root dashboard.
- **Builds:**
  - `UpdateRateLimit` domain service — modifies rateLimit middleware parameters, creates new config version
  - `RotateCertificate` domain service — updates TLS certificate paths, triggers Traefik reload via config version bump
  - `HarbourMaster::Traefik::MiddlewaresController` — index, edit, update, create, destroy
  - `HarbourMaster::Traefik::ConfigsController` additions — `edit`, `update`, `rollback`, `diff` actions
  - `MiddlewareRecord` Active Record model — persists middleware definitions
  - Views: middleware list with `void-table`, edit form with `void-input`/`void-select`, TLS certificate upload form, diff view showing side-by-side comparison, rollback button with `void-dialog` confirmation
  - Config diff logic — compares two DynamicConfig versions and highlights changes
  - CLI: `hm traefik set-rate-limit <router> <avg> <burst>`, `hm traefik rotate-cert`
- **Tests:**
  - Domain unit: UpdateRateLimit validates parameters, RotateCertificate validates cert paths
  - Adapter integration: TraefikHttpAdapter applies updated config, version increments correctly
  - Controller request: POST /traefik/middlewares, PUT /traefik/configs/:version/rollback
  - System: Edit rate limit flow, rollback to previous config
  - CLI: `hm traefik set-rate-limit` and `hm traefik rotate-cert` integration tests
- **Docs:** Update Traefik engine documentation with write operations. Add operational runbook for certificate rotation via HarbourMaster.
- **Example-app:** `scripts/generate-csr.sh` and `scripts/generate-self-signed-cert.sh` become optional — HarbourMaster's TLS certificate management can handle certificate lifecycle. The scripts remain functional for users who deploy without HarbourMaster or prefer CLI-based certificate management.
- **Depends on:** Milestone 6.

---

## Milestone 8: Postgres Engine (Health + Monitoring)

The Postgres engine provides real-time database health visibility. Operators can see PostgreSQL status, connection counts, disk usage, and server metrics in the browser instead of running `psql` queries or checking `pg_isready` over SSH.

- **Delivers:** A database health dashboard showing PostgreSQL version, connectivity status, active/max connections, database size, and server uptime. Real-time health indicator on the main dashboard. Warning alerts when connection count is high or disk usage exceeds thresholds. **Dashboard widget:** a "Database" widget on the root dashboard — connection count, disk usage, replication status.
- **Builds:**
  - `BackupManager` port — `check_health` method (backup methods stubbed for Milestone 9)
  - `BarmanAdapter` — implements `check_health` via direct `pg` gem queries (Barman not yet required for health checks)
  - `ServerStatus` entity — pg_version, is_ready, connections_active, connections_max, database_size_bytes, uptime_seconds, replication_lag_bytes
  - `CheckServerHealth` domain service — queries PostgreSQL directly for real-time health data
  - `PgHealthCheck` utility — wraps `pg` gem queries for version, connections, size, uptime
  - `HarbourMaster::Postgres::HealthController` — `show` action
  - Views: server status with `void-card` and `void-status-dot`, connection gauge, disk usage indicator, `void-alert` for threshold warnings
  - Dashboard integration — Postgres health card on root dashboard shows live status
  - Turbo Frame for auto-refreshing health data
  - CLI: `hm db status`, `hm db connections`
- **Tests:**
  - Domain unit: CheckServerHealth returns ServerStatus entity, handles connection failure gracefully
  - Adapter integration: PgHealthCheck queries against test PostgreSQL instance
  - Controller request: GET /postgres/health returns 200 with health data
  - Shared examples: BackupManager compliance spec (check_health method)
  - CLI: `hm db status` and `hm db connections` integration tests
- **Docs:** Add Postgres engine health monitoring documentation. Update ARCHITECTURE.md section 4.2 to reflect implemented health monitoring.
- **Example-app:** Unchanged — no scripts affected. Database health was previously only available via SSH + `psql`.
- **Depends on:** Milestone 7.

---

## Milestone 9: Postgres Engine (Backup/Restore)

The Postgres engine gains full Barman integration for backup management. Operators can list backups, trigger new backups, monitor backup progress, configure retention policies, and run guided restore workflows — all through the browser.

- **Delivers:** Backup catalog showing all backups with type (full/incremental), status, size, and timestamps. Create backup button (full or incremental). Restore workflow with safety confirmations (scales services to zero, restores, verifies, scales back). Retention policy configuration (retention window, minimum redundancy, WAL retention). Live progress updates during backup and restore operations via Turbo Streams. **Dashboard widget:** a "Backups" widget on the root dashboard — last backup time, next scheduled, backup health.
- **Builds:**
  - `BarmanCli` wrapper — thin `Open3.capture3` wrapper with `Dry::Monads::Result` returns, timeout handling
  - `BarmanAdapter` full implementation — `list_backups`, `create_backup`, `restore_backup`, `current_retention_policy`, `update_retention_policy`
  - `Backup` entity — id, type, status, size_bytes, server_name, begin_time, end_time, WAL positions, error
  - `RetentionPolicy` entity — retention_period_days, minimum_redundancy, wal_retention_days
  - `ListBackups` domain service — queries Barman, parses output, maps to entities
  - `CreateBackup` domain service — triggers full or incremental backup
  - `RestoreBackup` domain service — multi-step orchestration: validate backup exists, confirm with operator, scale web/worker to 0, run Barman recover, verify database, scale services back
  - `HarbourMaster::Postgres::BackupsController` — index (list), create (trigger backup), show (detail)
  - `HarbourMaster::Postgres::RestoresController` — new (confirm form), create (execute restore)
  - `HarbourMaster::Postgres::SettingsController` — edit/update retention policy
  - `BackupRecord` Active Record model — persists backup metadata for history
  - `Setting` Active Record model — key-value store for retention policy configuration
  - Views: backup list with `void-table` and `void-badge` for status, create backup button, restore wizard with `void-dialog` multi-step confirmation, retention policy form with `void-input`, `void-progress` for backup/restore progress via Turbo Stream
  - Barman configuration generation from database settings to `/etc/barman.d/main.conf`
  - Dockerfile update — install `barman` and `barman-cli` packages
  - CLI: `hm db backup`, `hm db restore <backup-id>`, `hm db backups` — list backups
- **Tests:**
  - Domain unit: ListBackups parses backup output, RestoreBackup validates safety checks, CreateBackup handles full/incremental
  - Adapter integration: BarmanCli with stubbed Open3 (success/failure/timeout scenarios), BarmanAdapter end-to-end with stubbed CLI
  - Shared examples: BackupManager full compliance spec
  - Controller request: GET /postgres/backups, POST /postgres/backups, POST /postgres/restores
  - System: Backup list page renders, create backup flow, restore confirmation dialog
  - CLI: `hm db backup`, `hm db restore`, and `hm db backups` integration tests
- **Docs:** Update Postgres engine documentation with backup/restore operations. Add backup strategy comparison (pg_dumpall vs Barman). Add operational runbook for restore procedures.
- **Example-app:** `scripts/backup-postgres.sh` and `scripts/restore-postgres.sh` become optional — HarbourMaster's Barman integration provides superior backup management (incremental backups, PITR, backup verification). The scripts remain functional for users who deploy without HarbourMaster or need emergency manual backup/restore.
- **Depends on:** Milestone 8.

---

## Future Milestones

These milestones are planned but not yet scheduled. They will be refined based on operational experience with Milestones 0-9.

### Gem Extraction and Publishing

- Finalize engine gemspecs with version, authors, dependencies, and metadata
- Add per-engine CI workflows (each engine tested in isolation via Combustion)
- Publish to RubyGems: `harbour_master-postgres`, `harbour_master-traefik`, `harbour_master-apps`
- Create meta-gem `harbour_master` that bundles all three engines
- Semantic versioning for each engine independently

### Docker Image Publishing

- Publish full-stack Docker image to GHCR with semver tags
- Automated image builds on tagged releases via GitHub Actions
- Multi-architecture builds (linux/amd64, linux/arm64)
- Image size optimization and security scanning

### Multi-Node Swarm Support

- Extend Apps engine to display node information and task placement
- Node health monitoring and drain operations
- Service constraint management via UI
- Rolling updates across multiple nodes with progress tracking

### Monitoring and Alerting Integrations

- Webhook notifications for key events (deployment started, backup failed, service unhealthy)
- Integration with common alerting systems (PagerDuty, Slack, email)
- Metrics export (Prometheus-compatible endpoint)
- Historical metrics storage and trend visualization

### Process Type Split Management

- UI support for managing the web/api/worker process type split described in ARCHITECTURE.md section 3
- Traefik routing rule management for split processes
- Independent scaling controls per process type
- ProcessGuard middleware configuration

---

## Script Deprecation Tracker

This table tracks when each example-app script becomes optional (HarbourMaster provides equivalent or better functionality) and confirms that no script is ever deleted.

| Script | Purpose | Becomes Optional | Replacement | Status |
|--------|---------|-----------------|-------------|--------|
| `scripts/backup-postgres.sh` | Full logical backup via pg_dumpall | Milestone 9 | Barman integration (full + incremental + PITR) | Active |
| `scripts/restore-postgres.sh` | Restore from pg_dumpall backup | Milestone 9 | Guided restore workflow with safety checks | Active |
| `scripts/generate-csr.sh` | Generate CSR for production TLS cert | Milestone 7 | TLS certificate management UI | Active |
| `scripts/generate-self-signed-cert.sh` | Generate self-signed cert for development | Milestone 7 | TLS certificate management UI + CLI generate-certs | Active |
| `traefik/dynamic.yml` | Traefik dynamic configuration | Milestone 6 | HTTP provider endpoint (GET /traefik/provider) | Active |

**Legend:**
- **Active** — Script is the primary method; HarbourMaster does not yet replace it
- **Optional** — HarbourMaster provides equivalent functionality; script remains as fallback
- **Deprecated** — Script is documented as legacy; users are encouraged to use HarbourMaster instead (but script still works)
