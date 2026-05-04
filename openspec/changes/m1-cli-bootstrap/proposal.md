# M1 CLI Bootstrap

## Summary

Introduce the `hm` Go CLI as a single static binary that bootstraps a fresh Docker Swarm node, generates the Docker secrets and TLS material the example-app stack needs, deploys the stack, and waits for service health convergence. Ships the stable command surface (`hm init`, `hm deploy`, `hm status`, `hm version`) that every subsequent milestone will extend.

## Motivation

Today, bringing up the example-app stack on a fresh Ubuntu 24.04 server requires an operator to run six manual steps from `docs/DEPLOYMENT.md` — `docker swarm init`, `docker network create`, two manual secret generations piped into `docker secret create`, the `generate-self-signed-cert.sh` script, and a final `docker stack deploy`. Each step has its own failure mode; the sequence has no idempotency guarantees; and rerunning after a partial failure means manually checking which resources already exist. M1 collapses that sequence into `hm init && hm deploy --stack-file <path> --image <image>`, with idempotency, structured error reporting, and stable exit codes so it can run unattended in CI.

This is also the foundation step for the HarbourMaster milestone chain. Every subsequent milestone (M2 auth, M3 dashboard shell, M4-M9 engines) assumes the Swarm and its bootstrap state already exist. The CLI is the chicken-and-egg solution: HarbourMaster manages Docker Swarm at steady state, but Swarm must exist before HarbourMaster can deploy. The CLI is the only piece of the system that runs without HarbourMaster present.

## Affected Specs

- `openspec/specs/cli-bootstrap/spec.md` — **new capability**. This proposal introduces the spec; there is no prior version to delta against. All 21 requirements (REQ-1 through REQ-21) are new.

## Scope

### In scope
- New Go module at `cli/` with hexagonal layout (`internal/domain`, `internal/infra`, `internal/config`)
- Cobra command tree: `hm init`, `hm deploy`, `hm status` (stub), `hm version`
- Docker Engine SDK adapter (Swarm init, network create, secret create, stack deploy, service inspect)
- `crypto/rand` + `crypto/x509` cert/secret generators
- koanf-based config loader honoring XDG paths and the `HM_*` env-var convention
- `mise` tasks for `build`, `test`, `lint` (no raw `go` invocations)
- Unit tests at every layer plus an end-to-end test in `cli/tests/e2e/` that runs `hm init` twice (idempotency) followed by `hm deploy` against the example-app stack inside a DinD container

### Explicitly out of scope
- `hm status` full implementation (M3 — only the stub command is shipped in M1)
- Authentication against the HarbourMaster API (M2)
- App lifecycle commands: `hm services`, `hm logs`, `hm scale`, `hm rollback` (M4-M5)
- Traefik commands (M6-M7)
- Database commands (M8-M9)
- Secret rotation — `hm init` skips existing secrets, never overwrites them
- Production CSR generation (deferred to a later cert-management story)
- Windows builds (Linux amd64/arm64 only for M1; macOS targets are a release-pass concern)
