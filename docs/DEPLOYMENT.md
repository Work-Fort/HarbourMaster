# Deployment Guide

This is the complete clone-to-deployed guide for this Rails 8.1.3 application. The app runs on a single bare-metal Ubuntu 24.04 server using Docker Swarm. Traefik handles ingress, SSL offloading, and rate limiting. Background jobs, caching, and Action Cable all use Solid adapters backed by PostgreSQL — no Redis required.

**Technology summary**

| Component       | Technology                          |
|-----------------|-------------------------------------|
| Language        | Ruby 4.0.3 (managed via mise)       |
| Framework       | Rails 8.1.3 + Hotwire               |
| Database        | PostgreSQL 17                       |
| Background jobs | Solid Queue (database-backed)       |
| Caching         | Solid Cache (database-backed)       |
| Action Cable    | Solid Cable (database-backed)       |
| Container runtime | Docker 29.x + Docker Swarm        |
| Ingress         | Traefik v3                          |
| Image registry  | GitHub Container Registry (GHCR)    |
| CI/CD           | GitHub Actions                      |

---

## 1. Local Development Setup

### 1.1 Install Ruby via mise

This project uses [mise](https://mise.jdx.dev/) to manage Ruby versions. Install mise if you haven't already, then pin Ruby 4.0.3:

```bash
mise use ruby@4.0.3
```

Verify:

```bash
ruby --version
# ruby 4.0.3 ...
```

### 1.2 Install gem dependencies

```bash
bundle install
```

### 1.3 Configure local PostgreSQL

The development configuration in `example-app/config/database.yml` connects as the `postgres` user with no password, relying on peer authentication via a Unix socket. This matches a standard Ubuntu/Debian PostgreSQL installation where the `postgres` system user owns the socket.

If your local PostgreSQL is not yet set up:

```bash
# Ubuntu/Debian
sudo apt install postgresql

# macOS (Homebrew)
brew install postgresql@17
brew services start postgresql@17
```

The development database is named `docker_deployment_development` and connects without a password under the `postgres` role. No additional configuration is needed on a default PostgreSQL install — peer auth is active by default.

If you get a peer authentication error, ensure your system user matches the `postgres` database role, or create a matching role:

```bash
sudo -u postgres createuser --superuser $USER
```

### 1.4 Create and migrate the databases

```bash
bin/rails db:create db:prepare
```

`db:prepare` is idempotent — it runs `db:migrate` if the schema exists, or `db:schema:load` on a fresh database. It also handles the auxiliary databases for Solid Queue, Solid Cache, and Solid Cable (defined in `config/database.yml` under the `production` block; development uses the primary database only).

### 1.5 Run the development server

```bash
bin/dev
```

This starts Puma and any Procfile.dev processes (e.g. CSS/JS watchers) concurrently via `overmind` or `foreman`. The app will be available at `http://localhost:3000`.

### 1.6 Run tests

```bash
bin/rails test
```

To run a specific file or test:

```bash
bin/rails test test/controllers/home_controller_test.rb
bin/rails test test/controllers/home_controller_test.rb:12
```

---

## 2. Building the Docker Image Locally

The `example-app/Dockerfile` is a multi-stage production build. It compiles gems, precompiles bootsnap caches, and runs `assets:precompile` — all in a disposable build stage — then copies only the runtime artifacts into the final slim image. The app runs as non-root user `rails` (UID/GID 1000).

### 2.1 Build the image

```bash
docker build -t docker-deployment:latest ./example-app
```

### 2.2 Tag for GHCR (for pushing to the registry later)

Replace `<owner>` with your GitHub username or organisation name:

```bash
docker tag docker-deployment:latest ghcr.io/<owner>/docker-deployment:latest
```

To push (requires `docker login ghcr.io` first):

```bash
docker push ghcr.io/<owner>/docker-deployment:latest
```

### 2.3 GitHub Actions automation

The repository includes a GitHub Actions workflow that builds and pushes the image to GHCR automatically on every push to `main`. You do not need to push images manually in the normal flow — the CI pipeline handles it. Building locally is useful for testing Dockerfile changes before committing, or for deploying to a server without internet access to GHCR.

---

## 3. Production Server Preparation (Ubuntu 24.04)

All commands in this section run on the production server as a user with `sudo` access.

### 3.1 Install Docker

```bash
# Remove any older Docker packages
sudo apt remove docker docker-engine docker.io containerd runc || true

# Install using the official convenience script
curl -fsSL https://get.docker.com | sudo sh

# Add your user to the docker group (re-login required to take effect)
sudo usermod -aG docker $USER
```

Verify:

```bash
docker version
# Client: Docker Engine ...
# Server: Docker Engine ...
```

### 3.2 Initialise Docker Swarm

This is a single-node deployment. The node acts as both manager and worker.

```bash
docker swarm init
```

If the server has multiple network interfaces, Docker may prompt you to specify one:

```bash
docker swarm init --advertise-addr <server-ip>
```

Verify:

```bash
docker node ls
# ID         HOSTNAME   STATUS   AVAILABILITY   MANAGER STATUS
# abc123 *   myserver   Ready    Active         Leader
```

### 3.3 Create required host directories

The Swarm stack uses bind-mount volumes for persistent state that lives outside the container lifecycle.

```bash
# SSL certificates — Traefik reads cert.pem and key.pem from here
sudo mkdir -p /srv/certs

# PostgreSQL backups — the backup script writes compressed dumps here
sudo mkdir -p /srv/backups/postgres
```

Set ownership so the backup script (run as root via cron) and Traefik (run as the Docker daemon user) can read/write:

```bash
sudo chmod 700 /srv/certs
sudo chmod 755 /srv/backups/postgres
```

### 3.4 Create the Rails master key secret

Rails encrypted credentials are decrypted at runtime using `example-app/config/master.key`. In production the container reads the key from a Docker secret mounted at `/run/secrets/rails_master_key` — the entrypoint script exports it as `RAILS_MASTER_KEY` automatically.

On the server, from the project directory (after cloning or copying files):

```bash
cat example-app/config/master.key | docker secret create rails_master_key -
```

Verify the secret was created:

```bash
docker secret ls
# ID         NAME               CREATED        UPDATED
# xyz789     rails_master_key   5 seconds ago  5 seconds ago
```

**Important:** Keep `example-app/config/master.key` out of version control (it is in `.gitignore`). Back it up securely — losing the master key means losing access to all encrypted credentials.

### 3.5 Set environment variables

Create a `.env` file in the same directory as `example-app/docker-stack.yml` on the server. Docker Swarm reads this file when deploying the stack.

```bash
cat > .env <<'EOF'
POSTGRES_PASSWORD=<generate-a-strong-random-password>
APP_DOMAIN=app.example.com
EOF
```

Generate a strong password:

```bash
openssl rand -base64 32
```

`example-app/docker-stack.yml` uses these variables for:
- `POSTGRES_PASSWORD` — PostgreSQL superuser password and the `DATABASE_URL` connection string passed to the Rails app
- `APP_DOMAIN` — Traefik routing rule (`Host(\`${APP_DOMAIN}\`)`) and the TLS SNI match

**Do not commit `.env` to version control.**

---

## 4. SSL Certificate Setup

Traefik reads TLS certificates from the `/certs` volume, which is bind-mounted from `/srv/certs` on the host. The dynamic configuration in `example-app/traefik/dynamic.yml` tells Traefik to watch for changes — when you replace the files, Traefik reloads them automatically without a restart.

### 4.1 Production certificates (CA-signed)

Use `example-app/scripts/generate-csr.sh` to generate a private key and Certificate Signing Request, then submit the CSR to your Certificate Authority.

```bash
# Usage: example-app/scripts/generate-csr.sh <domain> [output_dir]
sudo bash example-app/scripts/generate-csr.sh app.example.com /srv/certs
```

This creates:
- `/srv/certs/app.example.com.key` — 4096-bit RSA private key
- `/srv/certs/app.example.com.csr` — CSR with SAN for the domain and `www.` subdomain

The script prints the CSR contents to stdout so you can copy/paste it directly to your CA's web interface.

Once you receive the signed certificate from your CA:

```bash
# Save the signed cert as cert.pem
sudo cp /path/to/signed-cert.pem /srv/certs/cert.pem

# Rename the key to key.pem (Traefik expects these exact names)
sudo cp /srv/certs/app.example.com.key /srv/certs/key.pem

# Restrict private key permissions
sudo chmod 600 /srv/certs/key.pem
```

Traefik will detect the new files and reload within seconds (see `watch: true` in `example-app/traefik/dynamic.yml`).

### 4.2 Self-signed certificates (local testing)

For testing a local Docker Swarm deployment where a real certificate is not available:

```bash
# Usage: example-app/scripts/generate-self-signed-cert.sh <domain> [output_dir] [days]
bash example-app/scripts/generate-self-signed-cert.sh app.example.com /tmp/certs 365
```

This writes `cert.pem` and `key.pem` directly with the names Traefik expects. Copy them to the server:

```bash
sudo cp /tmp/certs/cert.pem /srv/certs/cert.pem
sudo cp /tmp/certs/key.pem  /srv/certs/key.pem
sudo chmod 600 /srv/certs/key.pem
```

Browsers will show a security warning for self-signed certificates. For testing with `curl`, use `-k` to skip certificate verification:

```bash
curl -k https://app.example.com/up
```

---

## 5. Deploying the Stack

### 5.1 Copy project files to the server

Either clone the repository:

```bash
git clone https://github.com/<owner>/docker-deployment.git
cd docker-deployment
```

Or copy files using `rsync`:

```bash
rsync -av --exclude='.git' ./ user@server:/home/user/docker-deployment/
```

### 5.2 Build the image on the server

If you are not pulling from GHCR, build the image directly on the server:

```bash
docker build -t docker-deployment:latest ./example-app
```

Alternatively, if GitHub Actions has already pushed to GHCR:

```bash
docker pull ghcr.io/<owner>/docker-deployment:latest
docker tag ghcr.io/<owner>/docker-deployment:latest docker-deployment:latest
```

### 5.3 Ensure the `.env` file is present

The file must be in the same directory as `example-app/docker-stack.yml`:

```bash
ls -la .env
cat .env  # confirm POSTGRES_PASSWORD and APP_DOMAIN are set
```

### 5.4 Deploy the stack

```bash
docker stack deploy -c example-app/docker-stack.yml docker-deployment
```

Docker Swarm will create the overlay networks, volumes, and services declared in `example-app/docker-stack.yml`. On first run it will also pull any images not already present locally.

### 5.5 Verify services are running

```bash
docker stack services docker-deployment
```

Expected output (all replicas should show `2/2`, `1/1`, etc.):

```
ID         NAME                        MODE         REPLICAS   IMAGE
abc123     docker-deployment_traefik   replicated   1/1        traefik:v3.6
def456     docker-deployment_web       replicated   2/2        docker-deployment:latest
ghi789     docker-deployment_worker    replicated   1/1        docker-deployment:latest
jkl012     docker-deployment_db        replicated   1/1        postgres:17
```

If a service is not reaching the expected replica count, check its logs (see section 10).

### 5.6 Check application logs

```bash
docker service logs docker-deployment_web
```

On a successful first boot you should see Rails startup messages and the output of `db:prepare` (which creates and migrates the database on first run).

---

## 6. Managing Secrets (Rails Encrypted Credentials)

### 6.1 How credentials work

Rails stores encrypted application secrets in `config/credentials.yml.enc`. The file is safe to commit to version control — it cannot be decrypted without `config/master.key`, which must never be committed.

At runtime, Rails looks for the master key in:
1. The `RAILS_MASTER_KEY` environment variable
2. The file `config/master.key`

The Docker entrypoint (`bin/docker-entrypoint`) reads the Docker secret from `/run/secrets/rails_master_key` and exports it as `RAILS_MASTER_KEY` before Rails starts:

```bash
if [ -f /run/secrets/rails_master_key ]; then
  export RAILS_MASTER_KEY=$(cat /run/secrets/rails_master_key)
fi
```

### 6.2 Editing credentials

```bash
EDITOR=vim bin/rails credentials:edit
```

This decrypts the credentials file, opens it in your editor, then re-encrypts and saves on exit. You can use any editor:

```bash
EDITOR=nano bin/rails credentials:edit
EDITOR=code bin/rails credentials:edit  # VS Code
```

### 6.3 What to store in credentials

Typical production secrets managed here:

```yaml
# config/credentials.yml.enc (decrypted view)
secret_key_base: <auto-generated-64-hex-chars>

smtp:
  address: smtp.example.com
  port: 587
  user_name: noreply@example.com
  password: <smtp-password>

# Any third-party API keys, webhook secrets, etc.
```

`DATABASE_URL` is passed as a plain environment variable in `docker-stack.yml` (not via credentials) because it contains the `POSTGRES_PASSWORD` which is managed separately.

### 6.4 Passing the master key to production containers

The master key is stored as a Docker secret (created in section 3.4). Docker Swarm mounts it at `/run/secrets/rails_master_key` inside every container that declares it. The `web` and `worker` services both declare:

```yaml
secrets:
  - rails_master_key
```

### 6.5 Regenerating credentials for a fresh deployment

If you need to start with a completely new credentials file (e.g. setting up a new environment or the master key was lost):

```bash
# Remove the existing encrypted file and key
rm config/credentials.yml.enc config/master.key

# Rails generates a new key pair on next edit
EDITOR=vim bin/rails credentials:edit
# Add your secrets, save and exit

# Update the Docker secret on the server
docker secret rm rails_master_key
cat config/master.key | docker secret create rails_master_key -

# Redeploy to pick up the new secret
docker stack deploy -c example-app/docker-stack.yml docker-deployment
```

---

## 7. Database Backup & Restore

The backup script connects to the running PostgreSQL container via `docker exec` and streams a `pg_dumpall` through gzip to the host directory `/srv/backups/postgres`. This directory is bind-mounted into the container as the `postgres_backups` volume. Backups older than `RETENTION_DAYS` (default: 14) are pruned automatically.

### 7.1 Manual backup

```bash
sudo bash example-app/scripts/backup-postgres.sh
```

The script prints the output filename and size on completion:

```
Backing up PostgreSQL to /srv/backups/postgres/backup_20260501_020000.sql.gz...
Backup complete: /srv/backups/postgres/backup_20260501_020000.sql.gz (4.2M)
Pruning backups older than 14 days...
Current backups:
  -rw-r--r-- 1 root root 4.4M May  1 02:00 /srv/backups/postgres/backup_20260501_020000.sql.gz
```

You can override defaults with environment variables:

```bash
RETENTION_DAYS=30 BACKUP_DIR=/mnt/external/backups sudo -E bash scripts/backup-postgres.sh
```

### 7.2 Automated nightly backup via cron

Add the following entry to root's crontab to run a backup every night at 02:00:

```bash
sudo crontab -e
```

Add this line (adjust the path to match where you cloned/copied the project):

```
0 2 * * * /home/user/docker-deployment/example-app/scripts/backup-postgres.sh >> /var/log/postgres-backup.log 2>&1
```

Verify the crontab is saved:

```bash
sudo crontab -l
```

### 7.3 Restore from backup

**Warning:** Restoring overwrites all current data. The restore script scales the `web` and `worker` services to zero replicas before restoring, then scales them back up when done.

```bash
sudo bash example-app/scripts/restore-postgres.sh /srv/backups/postgres/backup_YYYYMMDD_HHMMSS.sql.gz
```

The script prompts for confirmation before proceeding:

```
WARNING: This will restore from /srv/backups/postgres/backup_20260501_020000.sql.gz
All current data will be overwritten.
Continue? (y/N)
```

To list available backups:

```bash
ls -lh /srv/backups/postgres/backup_*.sql.gz
```

Or run the script without arguments — it prints available backups and exits:

```bash
sudo bash example-app/scripts/restore-postgres.sh
```

### 7.4 Backup storage

Backups are stored in `/srv/backups/postgres/` on the host. This path is declared as a bind-mount volume in `example-app/docker-stack.yml`:

```yaml
postgres_backups:
  driver: local
  driver_opts:
    type: none
    o: bind
    device: /srv/backups/postgres
```

Consider periodically copying backups off-server (e.g. to S3 or another host) for disaster recovery. The backup files are plain gzip-compressed SQL dumps and can be transferred with `rsync` or `scp`.

---

## 8. SSL Certificate Updates

Traefik watches `example-app/traefik/dynamic.yml` for changes (`watch: true` in `example-app/traefik/traefik.yml`). The dynamic config declares the certificate paths:

```yaml
tls:
  certificates:
    - certFile: /certs/cert.pem
      keyFile: /certs/key.pem
```

Because `/certs` is a bind-mount from `/srv/certs`, replacing the files on the host is sufficient — no container restart is required.

### 8.1 Replace certificates

```bash
# Copy the new certificate and key into place
sudo cp /path/to/new-cert.pem /srv/certs/cert.pem
sudo cp /path/to/new-key.pem  /srv/certs/key.pem
sudo chmod 600 /srv/certs/key.pem
```

Traefik detects the file change and reloads TLS configuration within a few seconds.

### 8.2 Verify the new certificate is active

Wait 10–15 seconds after replacing the files, then:

```bash
openssl s_client -connect app.example.com:443 -servername app.example.com < /dev/null 2>/dev/null \
  | openssl x509 -noout -dates
```

Expected output showing the new certificate's validity period:

```
notBefore=May  1 00:00:00 2026 GMT
notAfter=May  1 23:59:59 2027 GMT
```

To see the full certificate details including SANs:

```bash
openssl s_client -connect app.example.com:443 -servername app.example.com < /dev/null 2>/dev/null \
  | openssl x509 -noout -text | grep -A2 "Subject Alternative Name"
```

---

## 9. Updating the Application

### 9.1 Build a new image

**Option A — Build locally on the server:**

```bash
# Pull latest code
git pull origin main

# Rebuild the image
docker build -t docker-deployment:latest ./example-app
```

**Option B — Pull from GHCR (after GitHub Actions builds it):**

```bash
docker pull ghcr.io/<owner>/docker-deployment:latest
docker tag ghcr.io/<owner>/docker-deployment:latest docker-deployment:latest
```

### 9.2 Deploy the updated stack

```bash
docker stack deploy -c example-app/docker-stack.yml docker-deployment
```

Docker Swarm performs a rolling update automatically. The `update_config` in `example-app/docker-stack.yml` is:

```yaml
update_config:
  parallelism: 1     # update one replica at a time
  delay: 10s         # wait 10 seconds between replicas
  order: start-first # start the new container before stopping the old one
```

With `order: start-first`, Swarm briefly runs 3 `web` replicas during the update (2 old + 1 new), ensuring zero downtime. The new container must pass its healthcheck (`GET /up`) before the old one is removed.

### 9.3 Database migrations

Migrations are handled automatically by the entrypoint script. When the `web` service starts, it runs:

```bash
./bin/rails db:prepare
```

`db:prepare` checks whether the schema is up to date and runs any pending migrations. Because `order: start-first` means the new container starts before the old one stops, migrations run exactly once per deploy as the first new replica comes up.

For destructive migrations (e.g. dropping columns), follow the standard multi-deploy pattern: deploy code that is backward-compatible first, then deploy the schema change.

### 9.4 Monitor the update

```bash
# Watch service replica status
watch docker stack services docker-deployment

# Stream logs during the rollout
docker service logs -f docker-deployment_web
```

---

## 10. Monitoring & Troubleshooting

### 10.1 Check service status

```bash
docker stack services docker-deployment
```

Shows each service's desired vs. current replica count. If a service shows `0/2`, it is failing to start — check its logs immediately.

```bash
# List individual task (container) states including failed ones
docker stack ps docker-deployment
```

This shows the history of container starts/stops and the error message for any failed tasks.

### 10.2 View logs

```bash
# Tail logs for the web service (all replicas interleaved)
docker service logs -f docker-deployment_web

# Tail worker logs
docker service logs -f docker-deployment_worker

# Tail Traefik logs
docker service logs -f docker-deployment_traefik

# Show last 100 lines without following
docker service logs --tail 100 docker-deployment_web
```

### 10.3 Check application health

The Rails health endpoint returns HTTP 200 when the app and database are reachable:

```bash
curl https://app.example.com/up
```

The API health endpoint:

```bash
curl https://app.example.com/api/v1/health
```

For local testing with a self-signed certificate, add `-k`:

```bash
curl -k https://app.example.com/up
```

### 10.4 Access the Rails console

Find a running `web` container and open an interactive shell:

```bash
docker exec -it \
  $(docker ps --filter 'label=com.docker.swarm.service.name=docker-deployment_web' -q | head -1) \
  bin/rails console
```

From the console you can inspect records, run one-off tasks, and debug production issues interactively.

### 10.5 Common issues and fixes

**Services stuck in `Preparing` state**

Docker is pulling the image. Wait for the pull to complete. If it hangs, check that the image tag exists:

```bash
docker images | grep docker-deployment
```

**Web replicas restarting in a loop**

Check the logs for the error, then check:
- Is the `rails_master_key` secret correct? (`docker secret inspect rails_master_key`)
- Is the database reachable? (`docker service logs docker-deployment_db`)
- Does `DATABASE_URL` in `.env` have the correct password?

**Traefik returning 404 for all routes**

Traefik uses the `APP_DOMAIN` variable in the routing rule. Verify it matches the hostname you are connecting to:

```bash
grep APP_DOMAIN .env
```

Also confirm the `web` service labels are applied:

```bash
docker service inspect docker-deployment_web --pretty | grep -A20 Labels
```

**Rate limiting (429 Too Many Requests) on API endpoints**

The `api-ratelimit` middleware allows 30 requests/minute with a burst of 50, configured in `example-app/traefik/dynamic.yml`. This is applied to all routes including the main web router. If you are hitting the limit in testing, reduce the request rate or temporarily increase the `average` and `burst` values in `example-app/traefik/dynamic.yml` and redeploy.

**Database volume data after stack removal**

Named volumes (`postgres_data`) are not removed when you run `docker stack rm`. To fully reset the database:

```bash
docker stack rm docker-deployment
docker volume rm docker-deployment_postgres_data
```

Then redeploy — `db:prepare` will recreate the schema on next startup.

---

## Appendix: Known Issues and Solutions

This section documents the non-obvious problems encountered during the initial setup of this stack, along with the solutions that were applied. The current configuration already incorporates all of these fixes; this appendix explains the reasoning so that future maintainers understand why things are configured the way they are.

---

### 1. Traefik v3 Swarm Provider Config

**Problem:** Traefik v3 removed `swarmMode: true` from the `providers.docker` block. If you copy a v2 config that uses `providers.docker.swarmMode: true`, Traefik refuses to start with:

```
field not found, node: swarmMode
```

**Solution:** Use the dedicated `providers.swarm` provider instead of `providers.docker` with `swarmMode`. In `example-app/traefik/traefik.yml`:

```yaml
providers:
  swarm:
    endpoint: "unix:///var/run/docker.sock"
    exposedByDefault: false
    network: docker-deployment_traefik_public
    watch: true
```

---

### 2. Traefik Docker API Version Mismatch

**Problem:** Traefik v3.4 hardcodes Docker API version 1.24 in its Go HTTP client. Docker 29.x requires a minimum API version of 1.40. The stack fails to start with:

```
client version 1.24 is too old. Minimum supported API version is 1.40
```

Setting the `DOCKER_API_VERSION` environment variable on the Traefik container does **not** work with v3.4 because the Go Docker SDK ignores that variable when an explicit version is compiled in.

**Solution:** Upgrade to Traefik v3.6+, which auto-negotiates the API version with the Docker daemon. `docker-stack.yml` pins:

```yaml
image: traefik:v3.6
```

---

### 3. Traefik Router/Service Ambiguity

**Problem:** When two routers (e.g. `web` and `web-api`) are defined on the same Docker service via labels but no explicit service is declared, Traefik cannot determine which backend to use and logs:

```
Router web cannot be linked automatically with multiple Services
```

**Solution:** Declare exactly **one** service with the target port, then explicitly link every router to it using the `.service=` label. In `docker-stack.yml`:

```yaml
# One service definition
- "traefik.http.services.web.loadbalancer.server.port=80"

# Each router explicitly references it
- "traefik.http.routers.web.service=web"
- "traefik.http.routers.web-api.service=web"
```

---

### 4. Solid Queue/Cache/Cable Multi-Database vs Single-Database

**Problem:** Rails 8.1 defaults to separate databases for Solid Queue, Solid Cache, and Solid Cable in production (`queue`, `cache`, and `cable` entries in `database.yml`). When `DATABASE_URL` is set, those secondary databases are not created automatically by the PostgreSQL Docker image — it only creates the one database named in `POSTGRES_DB`. The result is a missing-table error on first boot:

```
PG::UndefinedTable: ERROR:  relation "solid_queue_jobs" does not exist
```

**Solution:** Switched to a single-database setup.

- Removed the multi-database entries (`queue:`, `cache:`, `cable:`) from the `production:` block of `config/database.yml`. The production block now has only a `primary:` key pointing at `DATABASE_URL`.
- Created explicit migrations for the Solid Queue, Solid Cache, and Solid Cable tables rather than relying on their default schema files (which only load if the dedicated databases are configured).
- Commented out `config.solid_queue.connects_to` in `config/environments/production.rb` so Solid Queue uses the primary database.

---

### 5. Docker Swarm Advertising on Intranet

**Problem:** `docker swarm init` without flags selects an advertise address from the available network interfaces and broadcasts Swarm management traffic on the local network. On an intranet server this is undesirable — other hosts on the network can attempt to join the swarm, and the address selection can be ambiguous on multi-interface machines.

**Solution:** Bind Swarm management to the loopback address so that no external node can reach the Swarm port:

```bash
docker swarm init --advertise-addr 127.0.0.1
```

This is a single-node deployment, so no other nodes need to join. All Swarm features (rolling updates, secrets, replica management) continue to work normally.

---

### 6. Docker Secrets to Environment Variables

**Problem:** Docker Swarm secrets are mounted as files inside the container at `/run/secrets/<name>`. Rails reads `RAILS_MASTER_KEY` from the environment, not from a file path, so the secret is invisible to Rails by default.

**Solution:** The `bin/docker-entrypoint` script reads the secret file and exports it as an environment variable before the Rails process starts:

```bash
if [ -f /run/secrets/rails_master_key ]; then
  export RAILS_MASTER_KEY=$(cat /run/secrets/rails_master_key)
fi
```

This runs before `exec "${@}"`, so the key is in the environment for every process the entrypoint spawns (server, one-off tasks, console sessions).

---

### 7. Database Readiness During Container Startup

**Problem:** When the Swarm stack is first deployed, the `web` and `worker` containers start at roughly the same time as the `db` container. PostgreSQL takes a few seconds to initialise, and the internal Docker DNS entry for `db` may not resolve immediately. Rails fails during `db:prepare` with a connection refused or host-not-found error.

**Solution:** The `bin/docker-entrypoint` script polls for database availability using `pg_isready` before proceeding:

```bash
if [ -n "$DATABASE_URL" ]; then
  echo "Waiting for database..."
  DB_HOST=$(ruby -e "require 'uri'; puts URI(ENV['DATABASE_URL']).host")
  DB_PORT=$(ruby -e "require 'uri'; puts URI(ENV['DATABASE_URL']).port || 5432")
  timeout=30
  while ! pg_isready -h "$DB_HOST" -p "$DB_PORT" -q 2>/dev/null; do
    timeout=$((timeout - 1))
    if [ $timeout -le 0 ]; then
      echo "Database not available after 30 seconds, proceeding anyway"
      break
    fi
    sleep 1
  done
fi
```

The `worker` container does not run `db:prepare` and is not affected by this directly; if it fails to connect on start it is automatically restarted by Swarm's restart policy.

---

### 8. IPv6 Connection Issues with curl

**Problem:** On a Linux host, `curl https://localhost` resolves `localhost` to `::1` (IPv6 loopback) first. Docker Swarm publishes ports on IPv4 (`0.0.0.0`) by default and does not listen on `::1`, so the connection times out.

**Solution:** Force IPv4 and supply the `Host` header so Traefik can apply its routing rules:

```bash
curl -k https://127.0.0.1 -H "Host: localhost"
```

For production domains:

```bash
curl -k https://127.0.0.1 -H "Host: app.example.com"
```

Alternatively, use `curl --ipv4` to force IPv4 resolution without changing the URL:

```bash
curl -k --ipv4 https://localhost
```

---

### 9. Solid Cache/Cable Database Config in Single-DB Mode

**Problem:** `config/cable.yml` and `config/cache.yml` referenced named databases (`cable`, `cache`) that don't exist in single-database production mode. After switching to a single-database setup (see issue 4), requests that hit Action Cable or Solid Cache failed because the adapters tried to connect to databases that were never created.

**Solution:** Change both configs to use the `primary` adapter in production so they share the same database as the rest of the application. In `config/cable.yml` and `config/cache.yml`, the production block should reference `primary` rather than a named database.

---

### 10. Missing ActiveStorage Migration

**Problem:** `DataCleanupJob` purges unattached ActiveStorage blobs, but no migration creates the `active_storage_*` tables. The job raises `PG::UndefinedTable` on first run because the `active_storage_blobs` and `active_storage_attachments` tables do not exist.

**Solution:** Run the ActiveStorage install generator to create the required migration:

```bash
bin/rails active_storage:install
bin/rails db:migrate
```

The generated migration is included in the normal migration set, so `db:prepare` picks it up automatically on fresh deployments.

---

### 11. Ambiguous Column Reference in DataCleanupJob

**Problem:** `DataCleanupJob` used an unqualified column reference `where("created_at < ?", ...)` when purging old ActiveStorage blobs. Because ActiveStorage internally joins the `active_storage_blobs` and `active_storage_attachments` tables, PostgreSQL raises:

```
PG::AmbiguousColumn: ERROR:  column reference "created_at" is ambiguous
```

**Solution:** Qualify the column with the table name:

```ruby
where("active_storage_blobs.created_at < ?", ...)
```

This removes the ambiguity and ensures the query targets the correct table.
