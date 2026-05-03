# Rails Docker Deployment — Requirements & Tracking

## Project Overview

A **Docker Swarm deployment infrastructure project** with a **dummy Rails application** serving as a reference implementation and deployment test harness. The dummy app validates the full deployment pipeline (Dockerfile, Docker Swarm, Traefik routing, Solid Queue workers, PostgreSQL, SSL, health checks) on a single bare-metal Ubuntu 24.04 server. Traefik handles ingress with rate limiting and SSL offloading.

The primary deliverables are the infrastructure configs, deployment automation, and documentation — not the Rails app itself. The real production application will be the HarbourMaster admin microservice (see `docs/ADMIN_SERVICE_PLAN.md`).

## Architecture

```
Internet
  │
  ▼
┌─────────────────────────────────────────────┐
│  Docker Swarm (single node)                 │
│                                             │
│  ┌─────────┐    ┌──────┐    ┌────────┐     │
│  │ Traefik  │───▶│ Web  │    │ Worker │     │
│  │ (SSL/RL) │    │(Puma)│    │(SolidQ)│     │
│  └─────────┘    └──┬───┘    └───┬────┘     │
│       ▲             │            │          │
│   PEM certs         ▼            ▼          │
│   (volume)      ┌────────────────────┐      │
│                 │    PostgreSQL       │      │
│                 │  (data + backups)   │      │
│                 └────────────────────┘      │
└─────────────────────────────────────────────┘
```

## Technology Stack

| Component         | Technology                    | Version  |
|-------------------|-------------------------------|----------|
| Language          | Ruby (via mise)               | 4.0.3    |
| Framework         | Rails + Hotwire               | 8.1.3    |
| Database          | PostgreSQL                    | 17 (Docker) |
| Background Jobs   | Solid Queue (database-backed) | latest   |
| Caching           | Solid Cache (database-backed) | latest   |
| Action Cable      | Solid Cable (database-backed) | latest   |
| Email             | Action Mailer                 | built-in |
| Secret Management | Rails Encrypted Credentials   | built-in |
| Container Runtime | Docker + Docker Swarm         | 29.x    |
| Ingress           | Traefik                       | 3.x     |
| CI/CD             | GitHub Actions                | —       |
| Image Registry    | GitHub Container Registry     | —       |

## Key Design Decisions

- **No Redis/Valkey needed**: Rails 8 Solid adapters (Queue, Cache, Cable) are all database-backed
- **Single-node Swarm**: Simpler than Kubernetes for a single server, still gives us service orchestration, rolling updates, and secret management
- **Traefik over Nginx**: Native Docker Swarm integration, built-in rate limiting, automatic service discovery
- **PEM certs via volume**: No ACME/Let's Encrypt dependency — manual cert management with documented rotation procedure
- **PostgreSQL in Swarm**: Self-contained deployment; backup script copies dumps to a host-mounted directory volume

## Requirements

### Deployment Validation Features (Dummy Rails App)
- [x] Ruby 4.0.3 managed by mise
- [x] Rails 8.1.3 with Hotwire (Turbo + Stimulus) — validates asset pipeline and Hotwire through Docker
- [x] PostgreSQL as database (local dev instance, Dockerized in prod) — validates database connectivity
- [x] Solid Queue for background jobs — validates worker process deployment
- [x] Solid Cache for caching — validates Solid adapter setup
- [x] Action Mailer with a simple email — validates SMTP configuration
- [x] A simple background job (DataCleanupJob) — validates Solid Queue worker execution
- [x] Simple API endpoints (health, echo, jobs, notifications) — validates Traefik routing and rate limiting
- [x] Rails encrypted credentials for secret management — validates Docker Swarm secret mounting
- [x] letter_opener for dev email, SMTP placeholder for prod

### Docker & Deployment
- [x] Multi-stage production Dockerfile
- [x] .dockerignore
- [x] Docker Swarm stack (docker-stack.yml)
- [x] Local Docker build instructions (no registry required)
- [x] PostgreSQL service in Swarm with persistent volume
- [x] PostgreSQL backup script → directory-backed volume
- [x] Backup restore procedure documented

### Traefik Ingress
- [x] SSL offloading with PEM certs loaded via volume
- [x] Rate limiting middleware on API endpoints
- [x] SSL certificate update/rotation instructions
- [x] Traefik dashboard (optional, secured)

### CI/CD
- [x] GitHub Actions: CI (tests)
- [x] GitHub Actions: Docker build & push to GHCR
- [x] Instructions for building image locally without GHCR

### Documentation
- [x] Complete clone-to-deployed guide
- [x] Local development setup
- [x] Production server preparation (Ubuntu 24.04)
- [x] Docker Swarm initialization
- [x] Stack deployment procedure
- [x] SSL certificate management
- [x] Backup and restore procedures
- [x] Secret/credential management
- [x] Updating and redeploying

### Testing
- [x] Build Docker image locally
- [x] Deploy to local Docker Swarm
- [x] Verify all services start
- [x] Test API endpoints
- [x] Verify Traefik routing and rate limiting

All 5 endpoints have been tested and pass. Note: SMTP/mailer delivery fails in local Docker, which is expected — no mail server is configured in the local environment.
