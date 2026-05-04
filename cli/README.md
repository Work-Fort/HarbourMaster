# hm — HarbourMaster CLI

Static Go binary that bootstraps a Docker Swarm node and deploys application stacks. Ships in M1 of the HarbourMaster roadmap.

## Build

```sh
mise run build       # produces bin/hm (CGO_ENABLED=0)
mise run test        # unit tests with -race
mise run test-e2e    # e2e suite (requires a Docker daemon; uses build tag `e2e`)
mise run lint        # golangci-lint
```

Cross-compile:

```sh
GOOS=linux GOARCH=arm64 mise run build
```

## Configuration

`hm` loads configuration from `$XDG_CONFIG_HOME/hm/config.yaml` (or `$HOME/.config/hm/config.yaml`). Source precedence: flag > `HM_*` env > YAML > built-in defaults.

| Key             | Default               | Env var              | Flag               |
| --------------- | --------------------- | -------------------- | ------------------ |
| `advertise_addr`| `127.0.0.1`           | `HM_ADVERTISE_ADDR`  | `--advertise-addr` |
| `cert_dir`      | `/srv/certs`          | `HM_CERT_DIR`        | `--cert-dir`       |
| `default_domain`| `localhost`           | `HM_DEFAULT_DOMAIN`  | `--cert-domain` / `--domain` |
| `docker_socket` | `/var/run/docker.sock`| `HM_DOCKER_SOCKET`   | (not exposed)      |

## Commands

### `hm init`

Bootstraps a fresh Ubuntu host: `docker swarm init`, creates the `traefik_public` overlay network, generates `rails_master_key` and `postgres_password` Swarm secrets (32 random bytes hex-encoded), and writes a self-signed RSA-2048 cert.

```sh
sudo hm init
sudo hm init --advertise-addr 10.0.0.5 --cert-domain example.internal
sudo hm init --skip-certs
sudo hm init --postgres-password "$(openssl rand -hex 32)"
```

`hm init` is idempotent: the second invocation reports every resource as `skipped` and exits 0.

When `hm init` generates `postgres_password` itself, it prints a one-line note to stderr reminding the operator to capture the value (Swarm secrets are write-only by design and cannot be read back). The recommended pattern:

```sh
export HM_POSTGRES_PASSWORD="$(openssl rand -hex 32)"
sudo -E hm init --postgres-password "$HM_POSTGRES_PASSWORD"
sudo -E hm deploy \
  --stack-file /srv/example-app/docker-stack.yml \
  --image ghcr.io/your-org/docker-deployment:latest
```

### `hm deploy`

Deploys a Docker stack via the Engine SDK (no `os/exec` of `docker stack deploy`). Performs `${VAR}` interpolation against `APP_DOMAIN`, `APP_IMAGE`, and `POSTGRES_PASSWORD` before submitting the stack, then polls until every service converges to its desired replica count and (where defined) reports a `healthy` healthcheck.

```sh
sudo -E hm deploy \
  --stack-file /srv/example-app/docker-stack.yml \
  --image ghcr.io/your-org/docker-deployment:latest \
  --domain example.internal \
  --timeout 180s
```

`--image` is required. `--postgres-password` (or `HM_POSTGRES_PASSWORD`) is required because Swarm does not expose secret values to clients. Use `--no-wait` to submit and exit without polling.

### `hm status`

Stub in M1 — exits with code 64 and prints `hm status: not yet implemented (ships in M3)` to stderr. The command surface is registered so later milestones can extend it without breaking.

### `hm version`

Prints version, commit, and Go runtime.

## Exit codes

| Code | Meaning                                                    |
| ---- | ---------------------------------------------------------- |
| 0    | Success                                                    |
| 1    | Bad invocation (missing required flag, stack file missing) |
| 2    | Docker unavailable / wrong node role                       |
| 3    | Image pull failure                                         |
| 4    | Deploy timeout                                             |
| 64   | Subcommand not implemented in this build                   |
