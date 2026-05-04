# Architecture

This document describes the full architecture of the Docker Deployment project: a Rails 8.1.3 application deployed to a single bare-metal server using Docker Swarm. It covers the current production state as well as the planned evolution toward process type splitting and an admin microservice.

---

## Table of Contents

- [1. Overview](#1-overview)
- [2. Current Architecture](#2-current-architecture)
  - [2.1 Infrastructure](#21-infrastructure)
  - [2.2 Application Stack](#22-application-stack)
  - [2.3 Service Topology](#23-service-topology)
  - [2.4 Traefik Ingress](#24-traefik-ingress)
  - [2.5 Database and Solid Adapters](#25-database-and-solid-adapters)
  - [2.6 Secret Management](#26-secret-management)
  - [2.7 Backup Strategy](#27-backup-strategy)
  - [2.8 CI/CD Pipeline](#28-cicd-pipeline)
- [3. Planned Architecture: Process Type Split](#3-planned-architecture-process-type-split)
  - [3.1 Motivation](#31-motivation)
  - [3.2 Process Types](#32-process-types)
  - [3.3 Implementation Approach](#33-implementation-approach)
  - [3.4 Traefik Routing Changes](#34-traefik-routing-changes)
  - [3.5 Deployment and Scaling](#35-deployment-and-scaling)
- [4. Planned Architecture: Admin Microservice](#4-planned-architecture-admin-microservice)
  - [4.1 Purpose](#41-purpose)
  - [4.2 Engine: Postgres/Barman](#42-engine-postgresbarman)
  - [4.3 Engine: Traefik](#43-engine-traefik)
  - [4.4 Engine: Apps](#44-engine-apps)
  - [4.5 Dashboard Architecture: Engine-Contributed Widgets](#45-dashboard-architecture-engine-contributed-widgets)
- [5. Hexagonal Architecture](#5-hexagonal-architecture)
  - [5.1 Principles](#51-principles)
  - [5.2 Ports (Interfaces)](#52-ports-interfaces)
  - [5.3 Adapters (Implementations)](#53-adapters-implementations)
  - [5.4 Directory Structure](#54-directory-structure)
  - [5.5 Testing Approach](#55-testing-approach)
- [6. Security Considerations](#6-security-considerations)
- [7. Technology Stack](#7-technology-stack)
- [8. UI Layer](#8-ui-layer)
- [9. Gem Dependencies](#9-gem-dependencies)
- [10. Packaging & Distribution](#10-packaging--distribution)
- [11. CLI: HarbourMaster CLI (Go)](#11-cli-harbourmaster-cli-go)
- [12. Network Architecture](#12-network-architecture)

---

## 1. Overview

This repository contains two things:

1. **A dummy Rails application** (in `example-app/`) — a reference implementation and deployment test harness, not a production application. It exercises the full deployment pipeline (Dockerfile, Docker Swarm, Traefik routing, Solid Queue workers, PostgreSQL, SSL, health checks) so that infrastructure changes can be validated before deploying real applications.

2. **Infrastructure and deployment configuration** — Docker Swarm stack definitions, Traefik proxy config, deployment scripts, CI/CD workflows, and comprehensive deployment documentation. These are the primary deliverables of this project.

The dummy app exists solely to prove that the infrastructure works end-to-end. The real production application will be the **HarbourMaster** admin microservice (see [ADMIN_SERVICE_PLAN.md](ADMIN_SERVICE_PLAN.md)), which manages Docker Swarm infrastructure through a unified dashboard.

The project deploys to a **single bare-metal Ubuntu 24.04 server** running **Docker Swarm in single-node mode**. The Swarm is initialized with `--advertise-addr 127.0.0.1` so that management traffic is bound to loopback and no external nodes can join.

This is an **intranet deployment** with no public internet exposure. The server sits behind an organization's network boundary; users access the application over the internal network only. This assumption informs many of the security and networking decisions throughout the architecture.

The design prioritizes simplicity and operational clarity: one server, one Swarm, one database, and as few moving parts as possible. Rails 8's Solid adapters (Queue, Cache, Cable) eliminate the need for Redis or any additional data store. Traefik handles ingress, SSL termination, and rate limiting with native Docker Swarm integration.

```
                    ┌─────────────────────────────────────────────────────┐
  Intranet          │  Ubuntu 24.04 — Docker Swarm (single node)         │
  Users             │                                                     │
    │               │  ┌───────────┐    ┌────────────┐    ┌──────────┐   │
    │  :443         │  │  Traefik   │───▶│    Web     │    │  Worker  │   │
    └──────────────▶│  │  v3.6     │    │ (Thruster  │    │ (Solid   │   │
                    │  │  SSL/RL   │    │  + Puma)   │    │  Queue)  │   │
                    │  └───────────┘    └─────┬──────┘    └────┬─────┘   │
                    │       ▲                  │                │         │
                    │   PEM certs              ▼                ▼         │
                    │   (volume)          ┌──────────────────────────┐    │
                    │                     │      PostgreSQL 17       │    │
                    │                     │  (data + Solid tables)   │    │
                    │                     └──────────────────────────┘    │
                    └─────────────────────────────────────────────────────┘
```

---

## 2. Current Architecture

### 2.1 Infrastructure

The production environment is a single Ubuntu 24.04 bare-metal server. Docker Swarm provides container orchestration even in single-node mode, giving us:

- **Service abstraction** — declarative service definitions in `example-app/docker-stack.yml`
- **Rolling updates** — zero-downtime deploys with `start-first` ordering
- **Secret management** — encrypted secrets mounted as files into containers
- **Replica management** — desired replica counts are automatically maintained
- **Overlay networking** — isolated networks for service-to-service communication
- **Health checks** — automatic restart of unhealthy containers

The Swarm is initialized with loopback advertising to prevent any other host on the intranet from joining:

```bash
docker swarm init --advertise-addr 127.0.0.1
```

### 2.2 Application Stack (Dummy / Test Harness)

The current Rails application is a **dummy/reference app** — both a deployment test harness and a **reference implementation** showing the canonical way to deploy a Rails application with HarbourMaster. Built with **Rails 8.1.3** and **Hotwire** (Turbo + Stimulus), it is not a production application. Its purpose is to validate every layer of the deployment infrastructure and to demonstrate the deployment patterns that any HarbourMaster-managed Rails application should follow:

- **Sample API endpoints** (`/api/health`, `/api/echo`, `/api/jobs`, `/api/notifications`) — validate Traefik routing, rate limiting, and request forwarding
- **A background job** (`DataCleanupJob`) — validates Solid Queue worker deployment and job execution
- **A mailer** — validates SMTP configuration in the Docker environment
- **A Stimulus controller** — validates the asset pipeline and Hotwire setup through Docker
- **A home page** — provides a visual smoke test for the full stack

The key architectural decision demonstrated by the dummy app is the use of Rails 8's Solid adapters, which eliminate the need for Redis or any external queue/cache system:

- **Solid Queue** — database-backed background job processing (replaces Sidekiq/Resque)
- **Solid Cache** — database-backed caching (replaces Redis/Memcached for cache)
- **Solid Cable** — database-backed Action Cable adapter (replaces Redis for WebSocket pub/sub)

All three adapters share the single PostgreSQL database. The project originally configured separate databases for each adapter (Rails 8.1 default) but consolidated to a single-database setup to simplify the Docker deployment. Explicit migrations for the Solid Queue, Solid Cache, and Solid Cable tables are included in the main migration set rather than relying on the adapters' default schema files.

The dummy app demonstrates the deployment patterns that any HarbourMaster-managed Rails application should follow: Docker multi-stage build, health check endpoint, entrypoint with DB readiness check, Solid Queue worker process, Traefik routing labels, rolling updates, and encrypted credentials via Docker secrets.

The real production application will be the **HarbourMaster** admin microservice (documented in [ADMIN_SERVICE_PLAN.md](ADMIN_SERVICE_PLAN.md)), which will use this same infrastructure pattern for its own deployment.

### 2.3 Service Topology

The Docker Swarm stack (`example-app/docker-stack.yml`) defines four services:

| Service    | Image                      | Replicas | Network(s)                  | Purpose                          |
|------------|----------------------------|----------|-----------------------------|----------------------------------|
| `traefik`  | `traefik:v3.6`             | 1        | `traefik_public`            | Ingress, SSL, rate limiting      |
| `web`      | `docker-deployment:latest` | 2        | `traefik_public`, `internal`| Rails app server (Thruster+Puma) |
| `worker`   | `docker-deployment:latest` | 1        | `internal`                  | Solid Queue job processor        |
| `db`       | `postgres:17`              | 1        | `internal`                  | PostgreSQL database              |

The `web` and `worker` services share the same Docker image. The `web` service runs the default entrypoint (Thruster wrapping Puma), while the `worker` service overrides the command to `./bin/jobs` (the Solid Queue runner).

On startup, the `web` entrypoint:
1. Reads the Docker secret `/run/secrets/rails_master_key` and exports it as `RAILS_MASTER_KEY`
2. Waits for the database to become ready using `pg_isready` (up to 30 seconds)
3. Runs `bin/rails db:prepare` to apply any pending migrations
4. Starts the application server

The `worker` entrypoint skips `db:prepare` and runs the Solid Queue process directly.

### 2.4 Traefik Ingress

[Traefik v3.6](https://doc.traefik.io/traefik/) serves as the reverse proxy and ingress controller. It uses the dedicated `providers.swarm` provider (not `providers.docker` with `swarmMode`, which was removed in Traefik v3).

**Static configuration** (`example-app/traefik/traefik.yml`):
- Two entrypoints: `web` (port 80, HTTP-to-HTTPS redirect) and `websecure` (port 443)
- Swarm provider watches the Docker socket for label-based routing configuration
- File provider watches `dynamic.yml` for TLS certificates and middleware definitions
- Dashboard disabled in production

**Dynamic configuration** (`example-app/traefik/dynamic.yml`):
- TLS certificate paths (`/certs/cert.pem` and `/certs/key.pem`, bind-mounted from `/srv/certs` on the host)
- Rate limiting middleware: 30 requests/minute with a burst of 50, applied to API routes

**Routing** (via Docker service labels on the `web` service):
- `web` router: matches `Host(APP_DOMAIN)` on the `websecure` entrypoint
- `web-api` router: matches `Host(APP_DOMAIN) && PathPrefix(/api)` with the `api-ratelimit` middleware

Both routers explicitly reference the same `web` backend service to avoid Traefik's router/service ambiguity error when multiple routers target the same Docker service.

Traefik watches for certificate file changes and reloads TLS configuration without restart. Certificate rotation is a simple file replacement on the host.

### 2.5 Database and Solid Adapters

PostgreSQL 17 runs as a single-replica Swarm service constrained to the manager node. Data is persisted in the `postgres_data` named volume, which survives stack removals.

The database serves multiple roles through a single-database configuration:

- **Primary application data** — Active Record models
- **Solid Queue tables** — `solid_queue_jobs`, `solid_queue_processes`, etc.
- **Solid Cache tables** — `solid_cache_entries`
- **Solid Cable tables** — `solid_cable_messages`
- **Active Storage tables** — `active_storage_blobs`, `active_storage_attachments`, `active_storage_variant_records`

This single-database approach was chosen over the Rails 8.1 default of separate databases because Docker's PostgreSQL image only creates one database from the `POSTGRES_DB` environment variable. Creating additional databases would require custom initialization scripts.

Connection string is passed via the `DATABASE_URL` environment variable, constructed from the `POSTGRES_PASSWORD` in the `.env` file.

### 2.6 Secret Management

Secrets follow a two-layer approach:

1. **Docker Swarm secrets** — The Rails master key is stored as an encrypted Swarm secret (`rails_master_key`) and mounted at `/run/secrets/rails_master_key` inside containers. The entrypoint script exports it as `RAILS_MASTER_KEY`.

2. **Rails encrypted credentials** — Application secrets (API keys, SMTP passwords, `secret_key_base`) are stored in `example-app/config/credentials.yml.enc`, which is committed to version control. The file can only be decrypted with the master key.

The `POSTGRES_PASSWORD` is managed separately via the `.env` file (not committed to version control) and interpolated into `example-app/docker-stack.yml`.

### 2.7 Backup Strategy

The current backup strategy uses `pg_dumpall` piped through gzip, managed by `example-app/scripts/backup-postgres.sh`:

- Backups are written to `/srv/backups/postgres/` on the host (bind-mounted as the `postgres_backups` volume)
- A retention policy prunes backups older than 14 days (configurable via `RETENTION_DAYS`)
- Automated nightly backups are configured via root's crontab
- Restoration via `example-app/scripts/restore-postgres.sh` scales web and worker to zero replicas before restoring

This approach is functional but limited: it produces full logical dumps only, with no support for incremental backups or point-in-time recovery. The planned Barman integration (see [section 4.2](#42-engine-postgresbarman)) will address these limitations.

### 2.8 CI/CD Pipeline

GitHub Actions handles continuous integration and image delivery:

1. **CI workflow** — runs `bin/rails test` on every push
2. **Docker build workflow** — builds the multi-stage production Dockerfile and pushes to GitHub Container Registry (GHCR) on pushes to `main`

Deployment is currently manual: pull or build the image on the server, then run `docker stack deploy`. The Swarm handles rolling updates automatically with `start-first` ordering — briefly running 3 web replicas (2 old + 1 new) during the transition, ensuring zero downtime.

---

## 3. Planned Architecture: Process Type Split

### 3.1 Motivation

The process type split applies to **any Rails application** deployed via this infrastructure, not just the dummy app. The dummy app validates the pattern; HarbourMaster (and any future production apps) will use the same approach.

The current architecture runs a single `web` service that handles both HTML views and API requests. As an application grows, separating these concerns provides:

- **Independent scaling** — API traffic can spike independently of web traffic; each can be scaled to match its load profile
- **Resource isolation** — a slow API request does not consume a Puma thread that could serve an HTML page
- **Targeted rate limiting** — API endpoints get strict rate limits while web requests remain unthrottled
- **Security boundaries** — the API process does not need to serve static assets or run Thruster
- **Deployment flexibility** — API-only changes can be validated without risking the web frontend

### 3.2 Process Types

The monolith will be split into three process types, all sharing the same Docker image:

| Process Type | Entrypoint               | HTTP Traffic           | Thruster | Asset Serving |
|--------------|--------------------------|------------------------|----------|---------------|
| **web**      | Thruster + Puma          | HTML, Turbo, Stimulus  | Yes      | Yes           |
| **api**      | Puma (bare)              | JSON API (`/api/*`)    | No       | No            |
| **worker**   | `./bin/jobs` (Solid Queue)| None                   | No       | No            |

**web** — Serves Hotwire views (HTML responses, Turbo Streams, Stimulus controllers). Runs behind Thruster for asset serving and automatic HTTP/2. Rejects any request matching `/api/*` with a 404, enforced by Rack middleware.

**api** — Serves JSON API endpoints exclusively (`/api/*`). Runs bare Puma without Thruster since it never serves static assets. Rejects any request not matching `/api/*`.

**worker** — Runs the Solid Queue background job processor. Accepts no HTTP traffic. Unchanged from the current architecture.

### 3.3 Implementation Approach

A single Docker image serves all three process types, differentiated by the `PROCESS_TYPE` environment variable:

```yaml
# example-app/docker-stack.yml (planned)
web:
  image: docker-deployment:latest
  environment:
    PROCESS_TYPE: web
    # ...

api:
  image: docker-deployment:latest
  environment:
    PROCESS_TYPE: api
    # ...

worker:
  image: docker-deployment:latest
  command: ["./bin/jobs"]
  environment:
    PROCESS_TYPE: worker
    # ...
```

**ProcessGuard Rack Middleware**

A Rack middleware inserted early in the stack enforces process boundaries:

```ruby
# app/middleware/process_guard.rb
class ProcessGuard
  def initialize(app)
    @app = app
    @process_type = ENV.fetch("PROCESS_TYPE", "web")
  end

  def call(env)
    path = env["PATH_INFO"]

    case @process_type
    when "web"
      # Reject API requests on the web process
      return [404, {}, ["Not Found"]] if path.start_with?("/api")
    when "api"
      # Reject non-API requests on the api process
      return [404, {}, ["Not Found"]] unless path.start_with?("/api")
    end

    @app.call(env)
  end
end
```

**Entrypoint changes:**
- The `bin/docker-entrypoint` script reads `PROCESS_TYPE` to decide startup behavior
- Only the `web` process runs `db:prepare` on deploy — the `api` and `worker` processes skip migrations to avoid race conditions
- The `web` process starts Thruster; the `api` process starts Puma directly

### 3.4 Traefik Routing Changes

Traefik routing splits traffic at the proxy level, before requests reach the application:

```yaml
# web service labels (planned)
- "traefik.http.routers.web.rule=Host(`${APP_DOMAIN}`) && !PathPrefix(`/api`)"
- "traefik.http.routers.web.service=web"
- "traefik.http.services.web.loadbalancer.server.port=80"

# api service labels (planned)
- "traefik.http.routers.api.rule=Host(`${APP_DOMAIN}`) && PathPrefix(`/api`)"
- "traefik.http.routers.api.middlewares=api-ratelimit@file"
- "traefik.http.routers.api.service=api"
- "traefik.http.services.api.loadbalancer.server.port=3000"
```

The `ProcessGuard` middleware acts as a second line of defense in case a request somehow bypasses the proxy routing rules. Defense in depth.

### 3.5 Deployment and Scaling

Each process type is independently scalable via Swarm replicas:

```bash
# Scale API to handle increased load
docker service scale docker-deployment_api=4

# Scale web independently
docker service scale docker-deployment_web=2

# Worker scaling is typically 1 unless job throughput demands more
docker service scale docker-deployment_worker=2
```

Deployment order matters:
1. The `web` service deploys first and runs `db:prepare`
2. Once the `web` service is healthy, `api` and `worker` can deploy in parallel
3. This ordering is managed by the entrypoint script, not by Swarm's deployment order

The `update_config` with `order: start-first` applies to each service independently, ensuring zero-downtime deploys across all process types.

---

## 4. Planned Architecture: Admin Microservice

### 4.1 Purpose

A separate Rails application for managing the deployment infrastructure. Rather than building admin functionality into the main application, a dedicated service provides:

- **Separation of concerns** — infrastructure management is a distinct domain from the business application
- **Independent deployment** — the admin service can be updated without touching the production app
- **Security isolation** — Docker socket access and database management tools are confined to a single, tightly controlled service
- **Different access patterns** — the admin service is used by operators, not end users

The admin service is structured as a Rails application with three Rails engines, each responsible for a distinct infrastructure domain. The engines follow hexagonal architecture principles (see [section 5](#5-hexagonal-architecture)).

### 4.2 Engine: Postgres/Barman

Manages database health, backups, and recovery. This engine replaces the current `pg_dumpall` backup scripts with [Barman](https://pgbarman.org/) (Backup and Recovery Manager for PostgreSQL).

**Capabilities:**

- **Health monitoring** — real-time PostgreSQL health checks, connection pool status, replication lag (if applicable)
- **Backup management** — schedule and monitor backups through Barman instead of shell scripts
- **Point-in-time recovery (PITR)** — Barman's WAL archiving enables recovery to any point in time, not just the last full dump
- **Incremental backups** — only changed data blocks are backed up after the initial full backup, drastically reducing backup time and storage for large databases
- **Restore operations** — guided restore workflow with safety checks (scale services to zero, confirm target backup, restore, verify, scale back up)

**Why Barman over pg_dumpall:**

| Capability                  | pg_dumpall (current) | Barman (planned)   |
|-----------------------------|----------------------|--------------------|
| Full backup                 | Yes                  | Yes                |
| Incremental backup          | No                   | Yes                |
| Point-in-time recovery      | No                   | Yes (WAL archiving)|
| Backup verification         | Manual               | Built-in           |
| Parallel backup/restore     | No                   | Yes                |
| Backup catalog & retention  | Basic (age-based)    | Policy-based       |

### 4.3 Engine: Traefik

Manages Traefik's dynamic configuration through its HTTP provider mechanism.

**How it works:**

Traefik v3 supports an [HTTP provider](https://doc.traefik.io/traefik/providers/http/) that polls an HTTP endpoint for configuration. Instead of managing configuration through file volumes (which have `fsnotify` reliability issues in Docker) or Docker labels (which require redeployment), the admin service exposes an HTTP endpoint that returns YAML configuration. Traefik polls this endpoint at a configurable interval.

```
┌─────────────┐  polls every 15s   ┌──────────────────┐
│   Traefik   │───────────────────▶│  Admin Service    │
│   v3.6      │◀───────────────────│  /traefik/config  │
│             │   returns YAML     │  (Traefik engine) │
└─────────────┘                    └──────────────────┘
```

**Capabilities:**

- **Dynamic configuration management** — modify routing rules, middleware, and TLS settings through a web UI
- **Rate limit management** — adjust rate limiting parameters without redeployment
- **Middleware configuration** — add, remove, or modify middleware chains
- **TLS certificate rotation** — manage certificate lifecycle and rotation
- **Configuration history** — track changes over time with audit logging

**Why HTTP provider over file provider:**

The current setup uses a file provider (`example-app/traefik/dynamic.yml` bind-mounted into the Traefik container). This works but has limitations:
- File changes require `fsnotify` events, which can be unreliable in Docker volumes
- No audit trail for configuration changes
- No validation before applying changes
- Editing YAML files directly is error-prone

The REST provider that existed in Traefik v2 was removed in v3. The HTTP provider is the v3 replacement: Traefik polls an endpoint and applies the returned configuration. The admin service becomes the source of truth for dynamic configuration.

### 4.4 Engine: Apps

The most complex engine. Manages the lifecycle of application services running in Docker Swarm.

**Capabilities:**

- **Service scaling** — adjust replica counts for web, api, and worker processes through the UI
- **Deployment management** — trigger rolling updates, monitor rollout progress, initiate rollbacks
- **Process type configuration** — manage `PROCESS_TYPE` environment variables and entrypoint behavior
- **Service health** — aggregate health check status across all replicas of each service
- **Log aggregation** — stream and search service logs through the UI

**Docker socket access:**

This engine requires access to the Docker socket (`/var/run/docker.sock`) to interact with the Swarm API. It uses the [docker-api](https://github.com/upserve/docker-api) Ruby gem to communicate with the Docker Engine API.

```yaml
# Admin service in example-app/docker-stack.yml (planned)
admin:
  image: admin-service:latest
  volumes:
    - /var/run/docker.sock:/var/run/docker.sock
  deploy:
    placement:
      constraints:
        - node.role == manager
```

The manager-node constraint is mandatory: only Swarm manager nodes can execute service management commands through the Docker API. On a single-node Swarm, the one node is both manager and worker, so this constraint is always satisfiable.

### 4.5 Dashboard Architecture: Engine-Contributed Widgets

The dashboard follows a progressive, engine-driven model inspired by microfrontend architecture:

```
Dashboard Shell (M3)
┌──────────────────────────────────────────────┐
│  void-nav-bar                                │
├──────────┬───────────────────────────────────┤
│          │  Widget Grid                      │
│  Sidebar │  ┌─────────┐  ┌─────────┐        │
│          │  │ Apps     │  │ Traefik │        │
│  (nav)   │  │ Widget   │  │ Widget  │        │
│          │  │ (M4)     │  │ (M6)    │        │
│          │  ├─────────┤  ├─────────┤        │
│          │  │ Postgres │  │ Actions │        │
│          │  │ Widget   │  │ Widget  │        │
│          │  │ (M8)     │  │ (M5)    │        │
│          │  └─────────┘  └─────────┘        │
└──────────┴───────────────────────────────────┘
```

**Widget Registration:**
Each engine registers its dashboard widget via a Rails engine initializer:
```ruby
# engines/harbour_master-apps/lib/harbour_master/apps/engine.rb
initializer "harbour_master.apps.dashboard_widgets" do
  HarbourMaster::Dashboard.register_widget(
    engine: :apps,
    partial: "harbour_master/apps/widgets/summary",
    position: :primary,
    priority: 10
  )
end
```

The dashboard controller collects registered widgets and renders them in the layout. Engines are decoupled — removing an engine simply removes its widget from the dashboard.

**Voidable + Module Federation:**
Voidable's Light DOM web components and Module Federation support enable each engine to deliver its dashboard widget as a self-contained web component. The dashboard shell imports and composes these components without tight coupling to engine internals.

---

## 5. Hexagonal Architecture

The admin microservice follows **hexagonal architecture** (also known as ports and adapters), ensuring that domain logic is decoupled from infrastructure concerns. This is particularly valuable for the admin service because it interfaces with multiple external systems (Docker, Traefik, Barman) that may change or be replaced.

### 5.1 Principles

1. **Domain logic lives in plain Ruby objects (POROs)**, not Active Record models or controllers. Business rules for managing services, configuring proxies, or orchestrating backups are expressed as pure domain objects with no framework dependencies.

2. **Active Record models are outbound persistence adapters only.** They implement the repository pattern, translating between domain entities and database rows. They do not contain business logic.

3. **Controllers and views are inbound adapters.** They are thin layers that translate HTTP requests into domain service calls and domain responses into HTML or JSON. A controller action should be 3-5 lines: parse input, call a domain service, render the result.

4. **Dependencies point inward.** Domain objects define the interfaces (ports) they need. Infrastructure code (adapters) implements those interfaces. Domain objects never import or reference adapters directly.

### 5.2 Ports (Interfaces)

Each port defines a contract that the domain layer depends on. Ports are Ruby modules with method signatures and documentation, located in `domain/ports/` within each engine.

| Port                     | Purpose                                      | Engine   |
|--------------------------|----------------------------------------------|----------|
| `ContainerOrchestrator`  | Manage containers and services (CRUD, scale, deploy) | Apps     |
| `ProxyConfigProvider`    | Manage proxy configuration (routes, middleware, TLS)  | Traefik  |
| `BackupManager`          | Manage database backups (create, list, restore)       | Postgres |

**Example port definition:**

```ruby
# engines/apps/app/domain/ports/container_orchestrator.rb
module Apps
  module Domain
    module Ports
      module ContainerOrchestrator
        def list_services
          raise NotImplementedError
        end

        def scale_service(service_name, replicas:)
          raise NotImplementedError
        end

        def deploy_service(service_name, image:)
          raise NotImplementedError
        end

        def service_status(service_name)
          raise NotImplementedError
        end
      end
    end
  end
end
```

### 5.3 Adapters (Implementations)

Adapters implement port interfaces using specific technologies. They live in `adapters/` within each engine and can be swapped without changing domain logic.

| Adapter                | Implements             | Technology         |
|------------------------|------------------------|--------------------|
| `DockerSwarmAdapter`   | `ContainerOrchestrator`| Docker API via docker-api gem |
| `TraefikHttpAdapter`   | `ProxyConfigProvider`  | Traefik HTTP provider protocol |
| `BarmanAdapter`        | `BackupManager`        | Barman CLI wrapper |

**Inbound adapters** (controllers, views, API endpoints) receive external input and translate it into domain service calls:

```
HTTP Request → Controller (inbound adapter) → Domain Service → Port → Adapter (outbound) → External System
```

**Outbound adapters** (database, Docker API, Traefik, Barman) implement port interfaces to interact with external systems:

```
Domain Service → Port interface → DockerSwarmAdapter → Docker Engine API
Domain Service → Port interface → BarmanAdapter → Barman CLI
Domain Service → Port interface → TraefikHttpAdapter → YAML configuration
```

### 5.4 Directory Structure

Each engine follows a consistent directory structure that separates domain logic from adapters:

```
engines/traefik/
  app/
    controllers/              # Inbound adapters (thin controllers)
      traefik/
        configs_controller.rb
        middlewares_controller.rb
    views/                    # Inbound adapters (UI templates)
      traefik/
        configs/
        middlewares/
    domain/                   # Core business logic (POROs)
      ports/                  # Interface definitions (Ruby modules)
        proxy_config_provider.rb
      services/               # Domain services (orchestrate business logic)
        update_rate_limit.rb
        rotate_certificate.rb
        generate_config.rb
      entities/               # Domain entities (value objects, aggregates)
        route.rb
        middleware_chain.rb
        tls_certificate.rb
    adapters/                 # Outbound adapters (infrastructure)
      traefik_http_adapter.rb
    models/                   # Active Record (persistence adapter only)
      traefik/
        configuration.rb
        middleware_record.rb
  config/
    routes.rb                 # Engine routes
  spec/ or test/
    domain/                   # Unit tests (no Rails boot needed)
    adapters/                 # Integration tests
    controllers/              # Routing tests (thin layer)
```

The same structure applies to the `apps` and `postgres` engines, each with their own ports, adapters, and domain objects.

### 5.5 Testing Approach

The hexagonal architecture enables a layered testing strategy:

**Domain objects — unit tests (fast, no Rails boot):**
- Domain services, entities, and value objects are plain Ruby
- Tests run without loading Rails, Active Record, or any framework
- Dependencies are injected as test doubles implementing the port interfaces
- These tests validate business rules in isolation

**Adapters — integration tests:**
- `DockerSwarmAdapter` tests run against a real Docker daemon (or a test Swarm)
- `BarmanAdapter` tests run against a Barman installation
- `TraefikHttpAdapter` tests validate YAML output format
- Active Record model tests verify persistence mapping

**Controllers — routing/contract tests:**
- Verify that HTTP requests reach the correct domain service
- Verify response format (HTML, JSON, YAML)
- Do not test business logic (that is covered by domain unit tests)
- Thin enough that exhaustive controller testing is unnecessary

This layering means the majority of tests are fast unit tests against domain objects, with a smaller set of slower integration tests for adapters, and minimal controller tests.

---

## 6. Security Considerations

### Docker Socket Access

The Apps engine requires mounting the Docker socket (`/var/run/docker.sock`) into the admin service container. This grants the container full control over the Docker daemon, which is **equivalent to root access on the host**. Any process that can write to the Docker socket can:

- Start privileged containers
- Mount any host filesystem path
- Access Docker secrets
- Modify or destroy any running service

**Mitigations:**

| Mitigation                    | Description                                                                 |
|-------------------------------|-----------------------------------------------------------------------------|
| Manager-node constraint       | The admin service only runs on Swarm manager nodes (`node.role == manager`) |
| Intranet-only deployment      | The server is not exposed to the public internet                            |
| IP allowlisting               | Admin service access restricted to specific internal IP ranges              |
| Authentication required       | Rails session-based authentication; no anonymous access                     |
| Read-only socket (partial)    | Where possible, mount the socket as read-only for read-only operations      |
| Audit logging                 | All Docker API calls through the admin service are logged                   |

### Admin Service Authentication

The admin service uses Rails session-based authentication combined with IP allowlisting:

- Sessions are stored server-side (database-backed via Active Record)
- IP allowlisting restricts access to known operator workstations/subnets
- Failed login attempts are rate-limited
- No API tokens or bearer authentication (reduces attack surface for an intranet tool)

### Authentication Architecture

The admin service supports pluggable authentication via the hexagonal ports & adapters pattern:

**Port: AuthenticationPort**
```ruby
module Ports
  module AuthenticationPort
    def authenticate(request) = raise NotImplementedError  # => AdminUser | nil
    def provider_name = raise NotImplementedError           # => String
    def sso? = raise NotImplementedError                    # => Boolean
  end
end
```

**Adapters:**
| Adapter | Strategy | Use Case |
|---------|----------|----------|
| `LocalAuthAdapter` | `has_secure_password` + bcrypt | Small teams, no identity provider |
| `SamlAuthAdapter` | `omniauth-saml` | Enterprise SAML 2.0 (Okta, Azure AD, ADFS) |
| `OidcAuthAdapter` | `omniauth_openid_connect` | Enterprise OIDC (Google Workspace, Auth0, Keycloak) |

**Strategy selection** via environment variable:
```
AUTH_STRATEGY=local    # Default — hashed passwords in DB
AUTH_STRATEGY=saml     # SAML 2.0 SSO
AUTH_STRATEGY=oidc     # OpenID Connect SSO
```

SSO configuration stored in Rails credentials:
```yaml
saml:
  idp_sso_target_url: https://login.example.com/saml
  idp_cert_fingerprint: AB:CD:...
  sp_entity_id: harbour-master
oidc:
  issuer: https://accounts.google.com
  client_id: xxx
  client_secret: xxx
```

**Why Rails 8 built-in + OmniAuth over Devise/Rodauth:**
- Devise is too heavy and coupled — it owns models, controllers, routes, and views, fighting hexagonal architecture
- Rodauth adds unnecessary complexity (Roda DSL, separate DB user) for an admin service
- Rails 8 built-in auth is lightweight, framework-native, and you own the code
- OmniAuth's strategy pattern maps directly to the adapter pattern

### Traefik HTTP Provider Security

The HTTP provider approach is more secure than shared volume mounts:

- **No shared filesystem** — Traefik reads configuration via HTTP, not from a volume that could be tampered with by other containers
- **Unidirectional** — Traefik pulls configuration; the admin service cannot push arbitrary commands to Traefik
- **Validatable** — the admin service validates configuration before serving it; invalid configs are rejected before Traefik sees them
- **Network-scoped** — the HTTP endpoint is only reachable from the Docker overlay network, not from outside the Swarm

### Credential Isolation

- The Rails master key is a Docker Swarm secret, never stored in environment variables or files on disk (except in the Swarm's encrypted Raft store)
- The PostgreSQL password is in a `.env` file on the host with restricted permissions, not committed to version control
- The admin service has its own separate master key and credentials file
- Docker socket access is confined to the admin service only; the main application containers never mount the socket

---

## 7. Technology Stack

| Component          | Technology                   | Version  | Purpose                                        |
|--------------------|------------------------------|----------|-------------------------------------------------|
| App Framework      | Rails                        | 8.1.3    | Web application framework                       |
| Frontend           | Hotwire (Turbo + Stimulus)   | —        | SPA-like interactivity without heavy JS          |
| Background Jobs    | Solid Queue                  | latest   | Database-backed job processing                   |
| Caching            | Solid Cache                  | latest   | Database-backed fragment/action caching          |
| WebSockets         | Solid Cable                  | latest   | Database-backed Action Cable adapter             |
| Database           | PostgreSQL                   | 17       | Primary data store for all services              |
| Orchestration      | Docker Swarm                 | 29.x     | Container orchestration and service management   |
| Ingress/Proxy      | Traefik                      | v3.6     | SSL termination, routing, rate limiting          |
| Backups (current)  | pg_dumpall + gzip            | —        | Full logical database backups                    |
| Backups (planned)  | Barman                       | —        | PITR, incremental backups, backup verification   |
| CI/CD              | GitHub Actions               | —        | Automated testing and image builds               |
| Container Registry | GHCR                         | —        | Docker image storage and distribution            |
| Authentication     | Rails 8 built-in + OmniAuth    | —      | Local auth + SAML/OIDC SSO                       |
| Testing            | RSpec 8.0 + Capybara + Cuprite | —      | Admin microservice testing                       |
| HTTP Client        | Faraday 2.14                 | —        | API calls to Docker/Traefik                      |
| Domain Types       | dry-struct, dry-monads, dry-types | —   | Hexagonal domain objects                         |
| UI Components      | Voidable 0.1 (voidable-hotwire gem + @voidable/ui-hotwire) | — | Lit 3 web component library |
| Queue Monitoring   | mission_control-jobs 1.1     | —        | Solid Queue dashboard                            |
| CLI                | Go + Cobra                   | —        | Bootstrap and manage HarbourMaster deployments   |
| Ruby Version       | Ruby (via mise)              | 4.0.3    | Application runtime                             |
| OS                 | Ubuntu                       | 24.04    | Host operating system                            |

---

## 8. UI Layer

### UI Layer: Voidable

The admin microservice uses [Voidable](https://github.com/VoidableUI/Voidable) for all user interface components.

**What it is:** A framework-agnostic web component library built on Lit 3 using Light DOM (no Shadow DOM). Ships 43 components with a strict theme-separation architecture.

**Rails Integration:**
- `voidable-hotwire` Ruby gem — Rails engine providing asset pipeline integration
- `@voidable/ui-hotwire` — Hotwire/Turbo/Stimulus adapter package
- Documentation: https://voidable.dev/frameworks/hotwire/

**Styling Architecture:**
- Three-tier CSS custom property token system (`--void-*`)
- No Tailwind dependency — all styling via theme tokens
- Tag+attribute CSS selectors (no BEM)
- Dark mode default with tone system via `color-mix()`

**Key Components for Admin UI:**
| Component | Admin Use Case |
|-----------|---------------|
| `void-table` | Service listings, job queues, backup history |
| `void-dialog` | Confirmation dialogs for scaling/restart actions |
| `void-drawer` | Side panels for service details |
| `void-tabs` | Engine navigation (Postgres, Traefik, Apps) |
| `void-toast` | Action feedback (scale succeeded, backup completed) |
| `void-nav-bar` | Main navigation |
| `void-card` | Dashboard status cards |
| `void-badge` / `void-status-dot` | Service health indicators |
| `void-spinner` / `void-progress` | Loading and operation progress |
| `void-alert` / `void-banner` | Warnings and system notifications |
| `void-switch` | Toggle settings (maintenance mode, queue pause) |
| `void-select` / `void-input` | Configuration forms |

**Turbo Integration:**
Voidable components work with Turbo Frames and Turbo Streams for real-time updates — critical for showing live service status, job queue changes, and scaling operations without full page reloads.

---

## 9. Gem Dependencies

Document the chosen gems for the admin microservice, organized by purpose.

### HTTP & API

- **faraday** (~> 2.14) — HTTP client for Traefik HTTP provider and Docker Engine API. Community standard, 1.17B downloads, rich middleware ecosystem.

### Docker Integration

- **docker-api** (~> 2.4) — Ruby client for Docker Engine API. Standard choice, maintained. Note: Docker Engine v29 requires API version >= 1.44.
- For Swarm-specific operations, may hit Engine API directly via Faraday over Unix socket for better ergonomics.

### Hexagonal Architecture / Domain

- **dry-struct** (~> 1.8) — Typed value objects and entities
- **dry-monads** (~> 1.10) — Result/Maybe monads for service return types
- **dry-types** (~> 1.9) — Type system underpinning dry-struct

### Testing

- **rspec-rails** (~> 8.0) — Testing framework. Chosen over Minitest for dry-rb ecosystem alignment and better hexagonal testing patterns (shared_examples, custom matchers for ports/adapters).
- **capybara** (~> 3.40) — System/integration testing
- **cuprite** — CDP-based Capybara driver (replaces Selenium). Faster, no browser driver binaries.
- **combustion** (~> 1.5) — Testing Rails engines in isolation

### Monitoring

- **mission_control-jobs** (~> 1.1) — Official 37signals Solid Queue monitoring dashboard. Production-proven (Basecamp, HEY).

### PostgreSQL/Barman

- **pg** (~> 1.6) — PostgreSQL adapter (standard)
- No Barman gem — rbarman abandoned (2017). Thin CLI wrapper via Open3.capture3.

### UI

- **voidable-hotwire** (~> 0.1) — Voidable web components for Rails/Hotwire integration
- **@voidable/ui-hotwire** — Turbo/Stimulus adapter (npm/importmap)
- **@voidable/theme** — Design tokens, resets, component styling

### Authentication

- **bcrypt** (~> 3.1) — Password hashing for local auth (used by has_secure_password)
- **omniauth** (~> 2.1) — Multi-strategy authentication framework
- **omniauth-saml** (~> 2.2) — SAML 2.0 strategy for enterprise SSO (Okta, Azure AD, etc.)
- **omniauth_openid_connect** (~> 0.8) — OIDC strategy for enterprise SSO (Google Workspace, etc.)

### Traefik Config

- No gem needed — Ruby's built-in YAML.dump / ERB templates sufficient for generating Traefik dynamic config.

> **Note:** The main Rails app (docker-deployment) uses Minitest (Rails default). The admin microservice uses RSpec for dry-rb ecosystem alignment. They are separate codebases.

---

## 10. Packaging & Distribution

### Engine Gems

Each engine will be published as an independent Ruby gem:

- `harbour_master-postgres` — PostgreSQL/Barman management engine
- `harbour_master-traefik` — Traefik configuration management engine
- `harbour_master-apps` — Application/service management engine

This allows users to:

- Use individual engines in their own Rails apps
- Compose only the engines they need
- Version engines independently

### Docker Image

A full-stack Docker image will also be published containing:

- The admin Rails app with all three engines pre-configured
- All dependencies (Barman CLI, pg_isready, etc.)
- Ready to deploy into an existing Docker Swarm

The Docker image provides a batteries-included option, while the gems provide flexibility for custom setups.

### Gem Structure

Each engine gem follows Rails engine conventions:

```
harbour_master-traefik/
  lib/
    harbour_master/
      traefik/
        engine.rb
    harbour_master-traefik.rb
  app/
    controllers/harbour_master/traefik/
    domain/harbour_master/traefik/
    adapters/harbour_master/traefik/
    models/harbour_master/traefik/
    views/harbour_master/traefik/
  config/
    routes.rb
  spec/
  harbour_master-traefik.gemspec
```

### Versioning

- Engines follow semver independently
- The full-stack Docker image pins specific engine versions
- A meta-gem `harbour_master` could bundle all engines for convenience

---

## 11. CLI: HarbourMaster CLI (Go)

### CLI: HarbourMaster CLI (Go)

A Go-based CLI tool for bootstrapping and interacting with HarbourMaster deployments.

**Primary Use Case: Bootstrapping**
The CLI handles the initial Docker Swarm setup that must happen before HarbourMaster itself can run:
- Initialize Docker Swarm (`docker swarm init --advertise-addr 127.0.0.1`)
- Create overlay networks
- Generate Docker secrets (Rails master key, PostgreSQL password)
- Generate self-signed TLS certificates for development
- Generate CSRs for production certificate requests
- Pull and deploy the HarbourMaster stack
- Create the initial admin user
- Verify the deployment is healthy

**Why Go:**
- Single static binary — no runtime dependencies on the target server
- Cross-compile for Linux amd64/arm64 from any dev machine
- Excellent Docker SDK (`github.com/docker/docker/client`)
- Can shell out to `docker` CLI as fallback
- Fast startup, low memory footprint

**Interaction with HarbourMaster:**
Once HarbourMaster is running, the CLI can also:
- Communicate with HarbourMaster's API for common operations (scale, deploy, backup)
- Provide a terminal-friendly interface for operators who prefer CLI over web UI
- Run health checks and diagnostics
- Manage TLS certificate rotation

**Distribution:**
- Published as GitHub releases (prebuilt binaries for linux/amd64, linux/arm64, darwin/amd64, darwin/arm64)
- Optional: Homebrew tap for macOS
- The CLI lives in this repository under `cli/` (Go module)

**Architecture:**
The CLI follows a similar ports & adapters approach:
- Commands (cobra) are inbound adapters
- Docker SDK client is an outbound adapter
- HarbourMaster API client (Faraday equivalent) is an outbound adapter
- Core logic is in plain Go packages

---

## 12. Network Architecture

### Docker Networks

The Swarm stack defines two overlay networks:

```
┌─────────────────────────────────────────────────────────────────┐
│  Docker Swarm                                                   │
│                                                                 │
│  ┌─────────────────── traefik_public (overlay) ───────────────┐ │
│  │                                                             │ │
│  │  ┌─────────┐      ┌─────┐     ┌─────┐     ┌───────┐      │ │
│  │  │ Traefik │      │ Web │     │ API │     │ Admin │      │ │
│  │  │  :80    │      │ :80 │     │:3000│     │ :3000 │      │ │
│  │  │  :443   │      │     │     │     │     │       │      │ │
│  │  └─────────┘      └──┬──┘     └──┬──┘     └───┬───┘      │ │
│  │                       │           │             │          │ │
│  └───────────────────────┼───────────┼─────────────┼──────────┘ │
│                          │           │             │            │
│  ┌─────────────────── internal (overlay, isolated) ───────────┐ │
│  │                       │           │             │           │ │
│  │  ┌──────┐      ┌─────┴──┐  ┌─────┴──┐   ┌─────┴───┐      │ │
│  │  │  DB  │      │  Web   │  │  API   │   │  Admin  │      │ │
│  │  │:5432 │◀─────│        │  │        │   │         │      │ │
│  │  │      │◀─────│        │  │        │   │         │      │ │
│  │  └──────┘      └────────┘  └────────┘   └─────────┘      │ │
│  │                                                            │ │
│  │  ┌────────┐                                                │ │
│  │  │ Worker │ (connects to DB, no HTTP exposure)             │ │
│  │  └────────┘                                                │ │
│  └────────────────────────────────────────────────────────────┘ │
│                                                                 │
│  Host ports: 80/tcp, 443/tcp (published by Traefik)            │
└─────────────────────────────────────────────────────────────────┘
```

**`traefik_public`** (overlay):
- Connects Traefik to the services it routes to (web, api, admin)
- Traefik publishes ports 80 and 443 on the host
- Services on this network are reachable by Traefik for load balancing

**`internal`** (overlay, `internal: true`):
- Service-to-service communication only
- PostgreSQL is attached only to this network and is not reachable from outside the Swarm
- The `internal: true` flag prevents any container on this network from reaching external networks
- Web, API, worker, and admin services all connect here to reach the database

### Port Exposure

Only two ports are published to the host network:

| Port | Protocol | Service | Purpose          |
|------|----------|---------|------------------|
| 80   | TCP      | Traefik | HTTP (redirects to HTTPS) |
| 443  | TCP      | Traefik | HTTPS (SSL termination)   |

PostgreSQL (5432) is never exposed to the host. It is reachable only from containers on the `internal` overlay network. This eliminates an entire class of database access attacks.

### Swarm Advertising

The Swarm is initialized with `--advertise-addr 127.0.0.1`, binding management traffic to the loopback interface. This means:

- No other machine on the intranet can join the Swarm (the management port is not reachable)
- All Swarm features (secrets, service updates, replica management) continue to work normally on the single node
- The Raft consensus store (which holds encrypted secrets) is not network-accessible

### DNS Resolution

Docker Swarm provides internal DNS resolution for service names. Within the overlay networks:

- `db` resolves to the PostgreSQL container's IP on the `internal` network
- `web` resolves to the VIP (Virtual IP) load-balanced across all web replicas
- Service-to-service communication uses these DNS names, not IP addresses

The `DATABASE_URL` uses the service name `db` as the hostname: `postgres://docker_deployment:PASSWORD@db:5432/docker_deployment_production`.

### Admin Service Network Placement

The planned admin service connects to both networks:

- **`traefik_public`** — so Traefik can route operator requests to it
- **`internal`** — so it can reach PostgreSQL for health monitoring and manage other services

It is constrained to manager nodes (`node.role == manager`) because it needs Docker socket access for service management operations.
