# Docker Swarm Deployment Reference Architecture

A Docker Swarm deployment reference architecture with a **dummy Rails 8.1 application** used as a test harness. The Rails app is not a production application -- it exists to validate the entire deployment pipeline end-to-end.

## Key Deliverables

- **Infrastructure configuration** -- Docker Swarm stack (`docker-stack.yml`), Traefik reverse proxy setup, PostgreSQL service with persistent storage
- **Deployment automation** -- scripts for backup/restore, CI/CD workflows (GitHub Actions for tests and image builds to GHCR)
- **Comprehensive documentation** -- complete clone-to-deployed guide, server preparation, SSL management, secret management, backup/restore procedures (see `docs/`)
- **Dummy app as test harness** -- a Rails 8.1.3 app with sample API endpoints, a background job, a mailer, and a Stimulus controller that validates every layer of the infrastructure (Dockerfile, Swarm services, Traefik routing, Solid Queue workers, PostgreSQL, SSL, health checks)

## Architecture

Single bare-metal Ubuntu 24.04 server running Docker Swarm in single-node mode. Traefik handles SSL termination, routing, and rate limiting. Rails 8 Solid adapters (Queue, Cache, Cable) eliminate the need for Redis.

```
                    +-----------------------------------------------------+
  Intranet          |  Ubuntu 24.04 -- Docker Swarm (single node)         |
  Users             |                                                     |
    |               |  +-----------+    +------------+    +----------+   |
    |  :443         |  |  Traefik   |--->|    Web     |    |  Worker  |   |
    +-------------->|  |  v3.6     |    | (Thruster  |    | (Solid   |   |
                    |  |  SSL/RL   |    |  + Puma)   |    |  Queue)  |   |
                    |  +-----------+    +-----+------+    +----+-----+   |
                    |       ^                  |                |         |
                    |   PEM certs              v                v         |
                    |   (volume)          +--------------------------+    |
                    |                     |      PostgreSQL 17       |    |
                    |                     |  (data + Solid tables)   |    |
                    |                     +--------------------------+    |
                    +-----------------------------------------------------+
```

## Documentation

All documentation lives in `docs/`:

- **[DEPLOYMENT.md](docs/DEPLOYMENT.md)** -- complete deployment guide
- **[ARCHITECTURE.md](docs/ARCHITECTURE.md)** -- full architecture documentation
- **[ADMIN_SERVICE_PLAN.md](docs/ADMIN_SERVICE_PLAN.md)** -- planned SwarmAdmin microservice (the real production app)

## Quick Start

See `docs/DEPLOYMENT.md` for the full clone-to-deployed walkthrough.
