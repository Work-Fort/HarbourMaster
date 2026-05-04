# CLI Bootstrap Capability

## Purpose

The `cli-bootstrap` capability provides the `hm` Go CLI that takes a fresh Ubuntu 24.04 host with Docker installed and brings up the HarbourMaster-managed Docker Swarm stack end-to-end without any prior configuration on the server. It owns the chicken-and-egg moment of the system: Docker Swarm, the `traefik_public` overlay network, the Rails master key Docker secret, the PostgreSQL password Docker secret, and self-signed TLS material must all exist before the HarbourMaster admin service can run, but the admin service is what manages those resources at steady state. The CLI is the single static binary that bridges that gap, and it ships the stable command surface (`hm init`, `hm deploy`, `hm status`, `hm version`) that every later milestone extends.

## Requirements

### Bootstrap (`hm init`)

- REQ-1: The system SHALL initialize Docker Swarm with a configurable advertise address sourced (in precedence order: flag > env > config file > default) from `--advertise-addr`, `HM_ADVERTISE_ADDR`, the `advertise_addr` field in `$XDG_CONFIG_HOME/hm/config.yaml`, or the default value `127.0.0.1`.
- REQ-2: The system SHALL create the `traefik_public` overlay network with `Driver=overlay` and `Attachable=true` if it does not exist, and SHALL treat an existing network of that name as a successful no-op (no error, no recreation).
- REQ-3: The system SHALL generate cryptographically random secret material using Go's `crypto/rand` package; the system SHALL NOT fall back to `math/rand` under any condition.
- REQ-4: The system SHALL create a Docker Swarm secret named `rails_master_key` containing 32 random bytes hex-encoded as a 64-character ASCII string, and SHALL treat an existing secret of that name as a successful no-op (no rotation, no overwrite).
- REQ-5: The system SHALL create a Docker Swarm secret named `postgres_password` containing 32 random bytes hex-encoded as a 64-character ASCII string, and SHALL treat an existing secret of that name as a successful no-op (no rotation, no overwrite).
- REQ-6: The system SHALL generate a self-signed RSA-2048 X.509 certificate valid for 365 days, with Subject Alternative Names covering `DNS:<cert-domain>`, `DNS:*.<cert-domain>`, `DNS:localhost`, and `IP:127.0.0.1`, where `<cert-domain>` is sourced from `--cert-domain` (default: `localhost`).
- REQ-7: The system SHALL write the generated certificate to `<cert-dir>/cert.pem` with file mode `0644` and the matching private key to `<cert-dir>/key.pem` with file mode `0600`, where `<cert-dir>` is sourced from `--cert-dir` (default: `/srv/certs`).
- REQ-8: The system SHALL be idempotent: a second invocation of `hm init` against the same node SHALL exit `0` and report every resource (swarm, network, each secret, cert, key) as `skipped`.
- REQ-9: The system SHALL print a per-resource summary table to stdout listing each of the five resources (swarm, network/traefik_public, secret/rails_master_key, secret/postgres_password, cert) along with the literal status word `created` or `skipped`.

### Deploy (`hm deploy`)

- REQ-10: The system SHALL deploy a Docker stack from a compose file specified via `--stack-file`, using the Docker Engine SDK (`github.com/docker/docker/client`); the system SHALL NOT shell out to the `docker` binary.
- REQ-11: The system SHALL inject the environment variables `APP_DOMAIN` (sourced from `--domain`, default `localhost`) and `POSTGRES_PASSWORD` into the deploy environment so that compose-style `${VAR}` interpolation in the stack file resolves correctly. `POSTGRES_PASSWORD` SHALL be sourced from the `--postgres-password` flag or, when the flag is absent, the `HM_POSTGRES_PASSWORD` environment variable; the system SHALL NOT attempt to read the value back from the Swarm Raft store (Docker secrets are write-only by design) and SHALL NOT cache the plaintext value to disk. The CLI SHALL perform interpolation client-side using `compose-go` (the Swarm daemon does not interpolate `${VAR}` tokens). `APP_IMAGE` injection is governed by REQ-22.
- REQ-12: The system SHALL wait for every service in the deployed stack to converge to `running_replicas == desired_replicas`, and (where a service defines a `healthcheck` block) for the most recent task per replica to report `Status.Health.Status == "healthy"`, within a configurable timeout sourced from `--timeout` (default: `120s`).
- REQ-13: The system SHALL print a per-service status table to stdout including the columns: service name, `running/desired` replicas, task state, and health value (literal `healthy`, `unhealthy`, or `-` when no healthcheck is defined).

### Status (`hm status`)

- REQ-14: The system SHALL register the `hm status` command in the M1 binary so the public command surface is stable from M1 onward; invoking `hm status` in M1 SHALL print exactly `hm status: not yet implemented (ships in M3)` to stderr and exit with code `64`.

### Cross-cutting

- REQ-15: The system SHALL load configuration from an XDG-compliant path: `$XDG_CONFIG_HOME/hm/config.yaml` when `XDG_CONFIG_HOME` is set and non-empty, otherwise `$HOME/.config/hm/config.yaml`; a missing file SHALL NOT be treated as an error.
- REQ-16: The system SHALL apply configuration source precedence so that values set via CLI flags override values set via `HM_*` environment variables, which override values from the YAML config file, which override built-in defaults; the env/file precedence SHALL be implemented with the `koanf` library.
- REQ-17: The system SHALL exit with code `0` on success and a non-zero code on failure, mapping each documented error scenario to a stable exit code in the range `1` to `4` plus `64`.
- REQ-18: The system SHALL print error messages with operator-actionable guidance (the next step the operator should take) for every documented failure scenario; error messages SHALL be written to stderr.
- REQ-19: The system SHALL never write secret material (Rails master key, PostgreSQL password, private key bytes) to stdout, stderr, the config file, or any log line, in any verbosity mode.
- REQ-20: The system SHALL compile as a fully static binary with `CGO_ENABLED=0` for the targets `linux/amd64` and `linux/arm64`; build invocation SHALL go through a `mise` task (`mise run build`) and SHALL NOT require raw `go build` invocations from operators or CI.
- REQ-21: The system SHALL negotiate the Docker Engine API version with the daemon at startup via `client.WithAPIVersionNegotiation()`; the system SHALL support any Docker Engine API ≥ `v1.44` (Docker 29.x ships `v1.47`).
- REQ-22: The system SHALL inject the environment variable `APP_IMAGE` into the deploy environment used by the compose-go interpolation pre-pass; the value SHALL be sourced from the `--image` flag of `hm deploy`, which SHALL be a required flag (invocations omitting it SHALL exit with code `1` and an actionable error). `APP_IMAGE` is the canonical hook through which the example-app stack (and any operator-authored stack) parameterizes the application container image without editing the stack file.

## Scenarios

### REQ-1: Configurable advertise address

#### Scenario: Default advertise address on a fresh host
- GIVEN Docker is installed and running, and no Swarm is active on the node
- AND the operator has set no `HM_ADVERTISE_ADDR` env var, no flag, and no config file
- WHEN the operator runs `hm init`
- THEN the system SHALL call the Docker Engine API `/swarm/init` endpoint with `AdvertiseAddr=127.0.0.1`
- AND the system SHALL print `swarm                  created   advertise-addr=127.0.0.1` to stdout
- AND the system SHALL exit with code `0`

#### Scenario: Flag overrides env var which overrides config file
- GIVEN a config file exists at `~/.config/hm/config.yaml` containing `advertise_addr: 10.0.0.1`
- AND the env var `HM_ADVERTISE_ADDR=10.0.0.2` is set
- WHEN the operator runs `hm init --advertise-addr 10.0.0.3`
- THEN the system SHALL call `/swarm/init` with `AdvertiseAddr=10.0.0.3`
- AND the system SHALL exit with code `0`

### REQ-2: Idempotent overlay network creation

#### Scenario: Network does not exist
- GIVEN Docker Swarm is initialized
- AND no network named `traefik_public` exists
- WHEN the operator runs `hm init`
- THEN the system SHALL call the Docker Engine API `/networks/create` with `Name=traefik_public`, `Driver=overlay`, `Attachable=true`
- AND the system SHALL print `network/traefik_public created` to stdout

#### Scenario: Network already exists
- GIVEN a network named `traefik_public` already exists with driver `overlay`
- WHEN the operator runs `hm init`
- THEN the system SHALL NOT recreate the network
- AND the system SHALL print `network/traefik_public skipped` to stdout
- AND the system SHALL exit with code `0`

### REQ-3, REQ-4, REQ-5: Cryptographically random secret generation

#### Scenario: Generate Rails master key
- GIVEN no Docker Swarm secret named `rails_master_key` exists
- WHEN the operator runs `hm init`
- THEN the system SHALL read 32 bytes from `crypto/rand.Reader`
- AND the system SHALL hex-encode those bytes producing a 64-character ASCII string
- AND the system SHALL call the Docker Engine API `/secrets/create` with `Name=rails_master_key` and the encoded value as the `Data` payload
- AND the system SHALL print `secret/rails_master_key created` to stdout
- AND the system SHALL NOT print the secret value to stdout, stderr, or any log line

#### Scenario: Rails master key secret already exists
- GIVEN a Docker Swarm secret named `rails_master_key` already exists
- WHEN the operator runs `hm init`
- THEN the system SHALL NOT call `/secrets/create` for that name
- AND the system SHALL NOT rotate or overwrite the existing secret value
- AND the system SHALL print `secret/rails_master_key skipped` to stdout
- AND the system SHALL exit with code `0`

#### Scenario: Generate PostgreSQL password
- GIVEN no Docker Swarm secret named `postgres_password` exists
- WHEN the operator runs `hm init`
- THEN the system SHALL read 32 bytes from `crypto/rand.Reader`
- AND the system SHALL hex-encode those bytes producing a 64-character ASCII string
- AND the system SHALL call `/secrets/create` with `Name=postgres_password` and that value as `Data`
- AND the system SHALL print `secret/postgres_password created` to stdout

### REQ-6, REQ-7: Self-signed TLS certificate generation

#### Scenario: Generate certificate for default domain
- GIVEN `--cert-dir` resolves to `/srv/certs` and `--cert-domain` resolves to `localhost`
- AND neither `/srv/certs/cert.pem` nor `/srv/certs/key.pem` exists
- WHEN the operator runs `hm init`
- THEN the system SHALL generate an RSA-2048 private key
- AND the system SHALL produce a self-signed X.509 certificate with Subject `CN=localhost`, NotAfter set 365 days from generation time, and SAN entries `DNS:localhost`, `DNS:*.localhost`, `IP:127.0.0.1`
- AND the system SHALL write the PEM-encoded certificate to `/srv/certs/cert.pem` with file mode `0644`
- AND the system SHALL write the PEM-encoded key to `/srv/certs/key.pem` with file mode `0600`
- AND the system SHALL print `cert/cert.pem          created   /srv/certs/cert.pem` and `cert/key.pem           created   /srv/certs/key.pem` to stdout

#### Scenario: Certificate already exists without --force
- GIVEN both `/srv/certs/cert.pem` and `/srv/certs/key.pem` exist
- WHEN the operator runs `hm init`
- THEN the system SHALL NOT regenerate or overwrite either file
- AND the system SHALL print `cert/cert.pem          skipped   /srv/certs/cert.pem` to stdout
- AND the system SHALL exit with code `0`

#### Scenario: Force regenerate existing certificate
- GIVEN both `/srv/certs/cert.pem` and `/srv/certs/key.pem` exist
- WHEN the operator runs `hm init --force`
- THEN the system SHALL overwrite both files with newly generated content preserving the file modes `0644` and `0600` respectively
- AND the system SHALL print `cert/cert.pem          created   /srv/certs/cert.pem` to stdout

### REQ-8: Idempotent bootstrap

#### Scenario: Re-running init on a fully bootstrapped node
- GIVEN a previous successful `hm init` has bootstrapped the node (swarm active, network present, both secrets present, certs present)
- WHEN the operator runs `hm init` a second time
- THEN the system SHALL exit with code `0`
- AND every resource line in the printed summary SHALL show the literal word `skipped`

### REQ-9: Bootstrap summary output

#### Scenario: First-run summary on a fresh node
- GIVEN no Swarm, no overlay network, no secrets, and no cert files exist
- WHEN the operator runs `hm init`
- THEN the system SHALL print to stdout, in this order, lines beginning with: `swarm`, `network/traefik_public`, `secret/rails_master_key`, `secret/postgres_password`, `cert/cert.pem`, `cert/key.pem`
- AND each line SHALL contain exactly one of the literal status words `created` or `skipped`

### REQ-10, REQ-11: Stack deployment via SDK

#### Scenario: Deploy example-app stack
- GIVEN the operator has run `hm init` successfully
- AND a stack file exists at `/srv/example-app/docker-stack.yml` referencing `${APP_DOMAIN}` and `${POSTGRES_PASSWORD}`
- WHEN the operator runs `hm deploy --stack-file /srv/example-app/docker-stack.yml --domain example.internal --image ghcr.io/org/docker-deployment:abc123`
- THEN the system SHALL read the value of the `postgres_password` Docker secret from the Swarm
- AND the system SHALL build a deploy environment containing `APP_DOMAIN=example.internal`, `POSTGRES_PASSWORD=<secret value>`, and `APP_IMAGE=ghcr.io/org/docker-deployment:abc123`
- AND the system SHALL invoke the Docker SDK stack-deploy operation against the daemon (no `os/exec` of `docker stack deploy`)
- AND the system SHALL exit with code `0` once all services converge

### REQ-12: Wait for service health

#### Scenario: Service has healthcheck and converges
- GIVEN a stack containing a service `web` with `replicas: 2` and a `healthcheck` block, and a service `worker` with `replicas: 1` and no healthcheck
- WHEN the operator runs `hm deploy --stack-file <path> --image <image>` and waits
- THEN the system SHALL poll `/services/<id>` and `/tasks?filters=service=<id>` at intervals not exceeding 5 seconds
- AND the system SHALL consider deployment complete only when `web` reports `running_replicas=2`, `desired_replicas=2`, and the most recent task per replica has `Status.Health.Status="healthy"`, AND `worker` reports `running_replicas=1, desired_replicas=1` for at least 5 consecutive seconds
- AND the system SHALL exit with code `0`

#### Scenario: Deploy timeout
- GIVEN a service fails to become healthy
- WHEN the operator runs `hm deploy --stack-file <path> --image <image> --timeout 30s` and the timeout elapses before convergence
- THEN the system SHALL print `Error: deploy timed out after 30s. Failing services: <list>` to stderr including each service that did not converge along with its last task error from `Status.Err`
- AND the system SHALL exit with code `4`

#### Scenario: --no-wait skips health convergence
- GIVEN the stack file is valid
- WHEN the operator runs `hm deploy --stack-file <path> --image <image> --no-wait`
- THEN the system SHALL invoke the Docker SDK stack-deploy operation
- AND the system SHALL NOT poll service health
- AND the system SHALL exit with code `0` immediately after the deploy call returns

### REQ-13: Per-service deploy report

#### Scenario: Successful deployment status table
- GIVEN deployment of a stack containing services `traefik`, `db`, `web`, `worker` succeeds
- WHEN convergence completes
- THEN the system SHALL print a table to stdout containing one row per service
- AND each row SHALL contain the columns: service name, `<running>/<desired>` replicas, task state (one of `running`, `pending`, `failed`), health (one of `healthy`, `unhealthy`, or the literal `-` when the service has no healthcheck)

### REQ-14: hm status interface only in M1

#### Scenario: Invoking status in the M1 binary
- GIVEN the M1 build of `hm`
- WHEN the operator runs `hm status`
- THEN the system SHALL print exactly `hm status: not yet implemented (ships in M3)` to stderr
- AND the system SHALL exit with code `64`

### REQ-15: XDG configuration path

#### Scenario: XDG_CONFIG_HOME is set
- GIVEN the env var `XDG_CONFIG_HOME=/home/op/cfg` is set
- AND a file exists at `/home/op/cfg/hm/config.yaml`
- WHEN any `hm` subcommand runs
- THEN the system SHALL load configuration from `/home/op/cfg/hm/config.yaml`

#### Scenario: XDG_CONFIG_HOME is unset
- GIVEN the env var `XDG_CONFIG_HOME` is unset
- AND `HOME=/home/op`
- AND a file exists at `/home/op/.config/hm/config.yaml`
- WHEN any `hm` subcommand runs
- THEN the system SHALL load configuration from `/home/op/.config/hm/config.yaml`

#### Scenario: No config file present
- GIVEN no file exists at the resolved XDG path
- WHEN any `hm` subcommand runs
- THEN the system SHALL apply built-in defaults
- AND the system SHALL NOT print any error or warning about a missing config file
- AND the system SHALL exit with code `0` on otherwise-successful operations

### REQ-16: Configuration precedence

#### Scenario: Flag wins over env wins over file wins over default
- GIVEN the config file sets `cert_dir: /a`
- AND the env var `HM_CERT_DIR=/b` is set
- WHEN the operator runs `hm init --cert-dir /c`
- THEN the system SHALL write the certificate to `/c/cert.pem`
- AND the system SHALL exit with code `0`

### REQ-17, REQ-18: Exit codes and actionable error messages

#### Scenario: Docker socket missing
- GIVEN no socket file exists at `/var/run/docker.sock`
- WHEN the operator runs `hm init`
- THEN the system SHALL print exactly `Error: Docker socket not found at /var/run/docker.sock. Install Docker and try again.` to stderr
- AND the system SHALL exit with code `2`

#### Scenario: Docker daemon not running
- GIVEN the socket file exists but connecting to it returns connection refused
- WHEN the operator runs `hm init`
- THEN the system SHALL print exactly `Error: cannot connect to Docker at /var/run/docker.sock. Is the daemon running? Try: systemctl start docker` to stderr
- AND the system SHALL exit with code `2`

#### Scenario: Permission denied on Docker socket
- GIVEN connecting to the socket returns `permission denied` (EACCES)
- WHEN the operator runs `hm init`
- THEN the system SHALL print exactly `Error: permission denied on /var/run/docker.sock. Add your user to the 'docker' group or run as root.` to stderr
- AND the system SHALL exit with code `2`

#### Scenario: Stack file missing
- GIVEN no file exists at `/srv/missing.yml`
- WHEN the operator runs `hm deploy --stack-file /srv/missing.yml --image foo:latest`
- THEN the system SHALL print exactly `Error: stack file not found: /srv/missing.yml` to stderr
- AND the system SHALL exit with code `1`

#### Scenario: Stack file is not valid YAML
- GIVEN the file at `/srv/bad.yml` is not parseable as YAML
- WHEN the operator runs `hm deploy --stack-file /srv/bad.yml --image foo:latest`
- THEN the system SHALL print to stderr a message beginning `Error: stack file /srv/bad.yml is not valid YAML:` followed by the underlying parser error
- AND the system SHALL exit with code `1`

#### Scenario: Image pull failure during deploy
- GIVEN the image `ghcr.io/org/missing:tag` cannot be pulled (e.g. `pull access denied`)
- WHEN the operator runs `hm deploy --stack-file <path> --image ghcr.io/org/missing:tag`
- THEN the system SHALL print to stderr a message beginning `Error: failed to pull image ghcr.io/org/missing:tag for service` followed by the service name and the daemon's reason string
- AND the system SHALL exit with code `3`

#### Scenario: Node is not a Swarm manager
- GIVEN the node is a Swarm worker, not a manager
- WHEN the operator runs `hm deploy --stack-file <path> --image <image>`
- THEN the system SHALL print exactly `Error: this node is not a Swarm manager. Run 'hm init' first.` to stderr
- AND the system SHALL exit with code `2`

### REQ-19: Secret material never logged

#### Scenario: Verbose mode does not leak secrets
- GIVEN the operator runs `hm init --log-format=json` after generating new secrets
- WHEN any subsequent command runs
- THEN no JSON log line, info line, error line, or stdout line SHALL contain the hex-encoded value of the `rails_master_key` or `postgres_password` secrets
- AND no log or stdout line SHALL contain the PEM-encoded private key bytes from `/srv/certs/key.pem`

### REQ-20: Static binary build

#### Scenario: Build via mise produces a static binary
- GIVEN a clean checkout of the repository
- WHEN a developer or CI runs `mise run build`
- THEN the build SHALL invoke `go build` with `CGO_ENABLED=0` set in the environment
- AND the resulting binary at `cli/bin/hm` SHALL produce no dynamic library dependencies when inspected with `ldd` (output: `not a dynamic executable`)

#### Scenario: Cross-compile for arm64
- GIVEN a clean checkout of the repository
- WHEN a developer or CI runs `mise run build` with `GOOS=linux GOARCH=arm64` in the environment
- THEN the build SHALL produce a `linux/arm64` ELF binary at `cli/bin/hm`
- AND `CGO_ENABLED=0` SHALL be applied so the binary remains static

### REQ-21: Docker API version negotiation

#### Scenario: Negotiate against Docker 29.x
- GIVEN a Docker daemon running Engine API `v1.47`
- WHEN any `hm` subcommand initializes its Docker client
- THEN the system SHALL construct the Docker client with `client.WithAPIVersionNegotiation()`
- AND the system SHALL successfully complete API calls to that daemon without specifying a hardcoded API version

### REQ-22: APP_IMAGE injection from --image

#### Scenario: Deploy with --image injects APP_IMAGE
- GIVEN a stack file at `/srv/example-app/docker-stack.yml` containing the literal token `${APP_IMAGE}` in any service's `image:` field
- AND the operator has run `hm init` successfully
- AND the operator passes `--postgres-password <value>` (or sets `HM_POSTGRES_PASSWORD`)
- WHEN the operator runs `hm deploy --stack-file /srv/example-app/docker-stack.yml --image ghcr.io/org/docker-deployment:abc123`
- THEN the system SHALL include the entry `APP_IMAGE=ghcr.io/org/docker-deployment:abc123` in the environment passed to the compose-go interpolation pre-pass
- AND the resulting `swarm.ServiceSpec.TaskTemplate.ContainerSpec.Image` for the parameterized service(s) SHALL equal `ghcr.io/org/docker-deployment:abc123`
- AND the system SHALL exit with code `0` once all services converge

#### Scenario: Deploy without --image fails fast
- GIVEN any stack file
- WHEN the operator runs `hm deploy --stack-file <path>` without supplying `--image`
- THEN the system SHALL print exactly `Error: --image is required` to stderr
- AND the system SHALL exit with code `1`
