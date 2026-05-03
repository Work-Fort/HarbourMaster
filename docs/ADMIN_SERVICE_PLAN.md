# Admin Microservice Implementation Plan

A comprehensive implementation plan for the HarbourMaster microservice: a Rails application with three mountable engines (Postgres, Traefik, Apps) following hexagonal architecture. The service manages Docker Swarm infrastructure through a unified dashboard with live updates via Hotwire.

---

## Table of Contents

- [1. Project Scaffolding](#1-project-scaffolding)
- [2. Engine Creation](#2-engine-creation)
- [3. Hexagonal Directory Structure](#3-hexagonal-directory-structure)
- [4. Core Domain Objects](#4-core-domain-objects)
- [5. Traefik HTTP Provider Endpoint](#5-traefik-http-provider-endpoint)
- [6. Docker Socket Integration](#6-docker-socket-integration)
- [7. Barman CLI Wrapper](#7-barman-cli-wrapper)
- [8. Authentication](#8-authentication)
- [9. Voidable Integration](#9-voidable-integration)
- [10. Docker Swarm Deployment](#10-docker-swarm-deployment)
- [11. Testing Strategy](#11-testing-strategy)
- [12. Build Sequence](#12-build-sequence)
- [Appendix A: File Tree](#appendix-a-file-tree)
- [Appendix B: Key Design Decisions](#appendix-b-key-design-decisions)

---

## 1. Project Scaffolding

The admin microservice lives at `/home/kazw/Work/harbour-master`, a sibling directory to the main `docker-deployment` project. It is a separate Git repository with its own Gemfile, credentials, and deployment lifecycle.

### 1.1 Rails New

Generate a lean Rails application, skipping components that are not needed:

```bash
cd /home/kazw/Work
rails new harbour-master \
  --skip-test \
  --skip-action-mailbox \
  --skip-action-text \
  --skip-active-storage \
  --skip-kamal \
  --skip-solid \
  --database=postgresql
```

Flag rationale:

| Flag                     | Reason                                                        |
|--------------------------|---------------------------------------------------------------|
| `--skip-test`            | RSpec replaces Minitest (see section 11)                      |
| `--skip-action-mailbox`  | No email processing in an admin tool                          |
| `--skip-action-text`     | No rich text editing                                          |
| `--skip-active-storage`  | No file uploads                                               |
| `--skip-kamal`           | Deployed via Docker Swarm stack, not Kamal                    |
| `--skip-solid`           | No Solid Queue/Cache/Cable — this is a lightweight admin tool |
| `--database=postgresql`  | Matches the existing infrastructure                           |

### 1.2 Ruby Version

Pin Ruby 4.0.3 via mise:

```bash
cd /home/kazw/Work/harbour-master
mise use ruby@4.0.3
```

This creates a `.tool-versions` file (or updates `mise.toml`) in the project root, ensuring all contributors use the same Ruby version.

### 1.3 RSpec Setup

Replace Minitest with RSpec immediately after scaffolding:

```ruby
# Gemfile
group :development, :test do
  gem "rspec-rails", "~> 8.0"
  gem "factory_bot_rails", "~> 6.4"
end

group :test do
  gem "capybara", "~> 3.40"
  gem "cuprite", "~> 0.15"
  gem "combustion", "~> 1.5"
  gem "webmock", "~> 3.24"
end
```

```bash
bundle install
bin/rails generate rspec:install
```

### 1.4 Core Gem Dependencies

```ruby
# Gemfile

# Domain layer
gem "dry-struct", "~> 1.8"
gem "dry-monads", "~> 1.10"
gem "dry-types", "~> 1.9"

# Docker integration
gem "docker-api", "~> 2.4"
gem "faraday", "~> 2.14"

# PostgreSQL
gem "pg", "~> 1.6"

# UI
gem "voidable-hotwire", "~> 0.1"

# Queue monitoring
gem "mission_control-jobs", "~> 1.1"

# Authentication
gem "bcrypt", "~> 3.1"
gem "omniauth", "~> 2.1"
gem "omniauth-saml", "~> 2.2"
gem "omniauth_openid_connect", "~> 0.8"
```

### 1.5 Git Init

```bash
cd /home/kazw/Work/harbour-master
git init
git add .
git commit -m "Initial Rails scaffold"
```

---

## 2. Engine Creation

Three mountable Rails engines encapsulate the three infrastructure domains. Each engine is a standalone gem that can eventually be published to RubyGems independently.

### 2.1 Generate Engines

```bash
cd /home/kazw/Work/harbour-master

rails plugin new engines/harbour_master-postgres \
  --mountable --skip-test --full

rails plugin new engines/harbour_master-traefik \
  --mountable --skip-test --full

rails plugin new engines/harbour_master-apps \
  --mountable --skip-test --full
```

### 2.2 Mount Engines

```ruby
# config/routes.rb
Rails.application.routes.draw do
  mount HarbourMaster::Postgres::Engine, at: "/postgres"
  mount HarbourMaster::Traefik::Engine, at: "/traefik"
  mount HarbourMaster::Apps::Engine, at: "/apps"

  root "dashboard#show"
end
```

### 2.3 Gemspec Configuration

Each engine gets a gemspec configured for eventual publishing:

```ruby
# engines/harbour_master-traefik/harbour_master-traefik.gemspec
Gem::Specification.new do |spec|
  spec.name        = "harbour_master-traefik"
  spec.version     = HarbourMaster::Traefik::VERSION
  spec.authors     = ["Kaz Walker"]
  spec.email       = ["the.kaz.walker@gmail.com"]
  spec.homepage    = "https://github.com/kazw/harbour_master-traefik"
  spec.summary     = "Traefik configuration management engine for HarbourMaster"
  spec.description = "Rails engine providing dynamic Traefik configuration " \
                     "management via HTTP provider, with UI and audit trail."
  spec.license     = "MIT"

  spec.required_ruby_version = ">= 4.0.0"

  spec.add_dependency "rails", ">= 8.1"
  spec.add_dependency "dry-struct", "~> 1.8"
  spec.add_dependency "dry-monads", "~> 1.10"
  spec.add_dependency "dry-types", "~> 1.9"
  spec.add_dependency "faraday", "~> 2.14"
end
```

### 2.4 Wire Engines into Host App

```ruby
# Gemfile
gem "harbour_master-postgres", path: "engines/harbour_master-postgres"
gem "harbour_master-traefik", path: "engines/harbour_master-traefik"
gem "harbour_master-apps", path: "engines/harbour_master-apps"
```

---

## 3. Hexagonal Directory Structure

Each engine follows a consistent directory layout that separates domain logic (POROs) from Rails framework concerns (controllers, models, views) and infrastructure adapters.

### 3.1 Layout Per Engine

```
engines/harbour_master-<name>/
  app/
    controllers/harbour_master/<name>/       # Inbound adapters (thin controllers)
    views/harbour_master/<name>/             # Inbound adapters (UI templates)
    domain/harbour_master/<name>/            # Core business logic (POROs)
      ports/                              # Interface definitions (Ruby modules)
      services/                           # Domain services (orchestrate logic)
      entities/                           # Value objects, aggregates
      types/                              # dry-types definitions
    adapters/harbour_master/<name>/          # Outbound adapters (infrastructure)
    models/harbour_master/<name>/            # Active Record (persistence only)
  config/
    routes.rb
  lib/
    harbour_master/
      <name>/
        engine.rb
    harbour_master-<name>.rb
  spec/
    domain/
    adapters/
    controllers/
    system/
  harbour_master-<name>.gemspec
```

### 3.2 Autoload Configuration

The `app/domain` directory is not autoloaded by Rails by default. Each engine must register it explicitly:

```ruby
# engines/harbour_master-traefik/lib/harbour_master/traefik/engine.rb
module HarbourMaster
  module Traefik
    class Engine < ::Rails::Engine
      isolate_namespace HarbourMaster::Traefik

      initializer "harbour_master.traefik.autoload_domain" do |app|
        domain_path = root.join("app", "domain")
        Rails.autoloaders.main.push_dir(domain_path, namespace: HarbourMaster::Traefik)
      end
    end
  end
end
```

This ensures that `HarbourMaster::Traefik::Domain::Ports::ProxyConfigProvider` resolves from `app/domain/harbour_master/traefik/domain/ports/proxy_config_provider.rb` without require statements.

### 3.3 Dependency Direction

Dependencies point inward toward the domain:

```
Controllers (inbound) ──▶ Domain Services ──▶ Ports (interfaces)
                                                    ▲
                                                    │
                                              Adapters (outbound)
```

- Controllers call domain services, never adapters directly.
- Domain services depend on port interfaces, never on concrete adapter classes.
- Adapters implement ports and are injected via constructor arguments or Rails configuration.

---

## 4. Core Domain Objects

### 4.1 Traefik Engine

**Port: `ProxyConfigProvider`**

```ruby
# engines/harbour_master-traefik/app/domain/harbour_master/traefik/ports/proxy_config_provider.rb
module HarbourMaster
  module Traefik
    module Ports
      module ProxyConfigProvider
        # @return [DynamicConfig] the current Traefik dynamic configuration
        def current_config
          raise NotImplementedError
        end

        # @param config [DynamicConfig]
        # @return [Dry::Monads::Result]
        def apply_config(config)
          raise NotImplementedError
        end

        # @return [Array<DynamicConfig>] configuration history
        def config_versions
          raise NotImplementedError
        end

        # @param version [Integer]
        # @return [Dry::Monads::Result]
        def rollback_to(version)
          raise NotImplementedError
        end
      end
    end
  end
end
```

**Entities:**

```ruby
# entities/route.rb
module HarbourMaster
  module Traefik
    module Entities
      class Route < Dry::Struct
        attribute :name, Types::Strict::String
        attribute :rule, Types::Strict::String
        attribute :entrypoints, Types::Strict::Array.of(Types::Strict::String)
        attribute :service, Types::Strict::String
        attribute :tls, Types::Strict::Bool.default(true)
        attribute :middlewares, Types::Strict::Array.of(Types::Strict::String).default([].freeze)
        attribute :priority, Types::Strict::Integer.default(0)
      end
    end
  end
end

# entities/middleware_chain.rb
class MiddlewareChain < Dry::Struct
  attribute :name, Types::Strict::String
  attribute :type, Types::Strict::String.enum(
    "rateLimit", "headers", "ipAllowList", "stripPrefix",
    "addPrefix", "redirectScheme", "basicAuth", "compress"
  )
  attribute :config, Types::Strict::Hash
end

# entities/tls_certificate.rb
class TlsCertificate < Dry::Struct
  attribute :cert_path, Types::Strict::String
  attribute :key_path, Types::Strict::String
  attribute :domains, Types::Strict::Array.of(Types::Strict::String)
  attribute :not_after, Types::Strict::Time
  attribute :auto_renew, Types::Strict::Bool.default(false)
end

# entities/dynamic_config.rb
class DynamicConfig < Dry::Struct
  attribute :version, Types::Strict::Integer
  attribute :routes, Types::Strict::Array.of(Route)
  attribute :middlewares, Types::Strict::Array.of(MiddlewareChain)
  attribute :tls_certificates, Types::Strict::Array.of(TlsCertificate)
  attribute :created_at, Types::Strict::Time
  attribute :created_by, Types::Strict::String
end
```

**Services:**

| Service              | Purpose                                                    |
|----------------------|------------------------------------------------------------|
| `GenerateConfig`     | Builds YAML from current DB state for Traefik HTTP provider |
| `UpdateRateLimit`    | Modifies rate limit middleware parameters                    |
| `RotateCertificate`  | Updates TLS certificate paths and triggers reload           |

**Adapter: `TraefikHttpAdapter`**

Implements `ProxyConfigProvider` by reading/writing configuration from the database and generating YAML output via `YAML.dump`. No external HTTP calls needed — the adapter is the data source that Traefik polls.

### 4.2 Apps Engine

**Port: `ContainerOrchestrator`**

```ruby
# engines/harbour_master-apps/app/domain/harbour_master/apps/ports/container_orchestrator.rb
module HarbourMaster
  module Apps
    module Ports
      module ContainerOrchestrator
        # @return [Array<SwarmService>]
        def list_services
          raise NotImplementedError
        end

        # @param service_name [String]
        # @param replicas [Integer]
        # @return [Dry::Monads::Result]
        def scale_service(service_name, replicas:)
          raise NotImplementedError
        end

        # @param service_name [String]
        # @param image [String]
        # @return [Dry::Monads::Result]
        def deploy_service(service_name, image:)
          raise NotImplementedError
        end

        # @param service_name [String]
        # @return [DeploymentStatus]
        def service_status(service_name)
          raise NotImplementedError
        end

        # @param service_name [String]
        # @param since [Time, nil]
        # @param follow [Boolean]
        # @return [Enumerator<String>]
        def stream_logs(service_name, since: nil, follow: false)
          raise NotImplementedError
        end
      end
    end
  end
end
```

**Entities:**

```ruby
# entities/swarm_service.rb
class SwarmService < Dry::Struct
  attribute :id, Types::Strict::String
  attribute :name, Types::Strict::String
  attribute :image, Types::Strict::String
  attribute :replicas_desired, Types::Strict::Integer
  attribute :replicas_running, Types::Strict::Integer
  attribute :ports, Types::Strict::Array.of(Types::Strict::Hash)
  attribute :labels, Types::Strict::Hash
  attribute :updated_at, Types::Strict::Time
end

# entities/service_task.rb
class ServiceTask < Dry::Struct
  attribute :id, Types::Strict::String
  attribute :service_id, Types::Strict::String
  attribute :node_id, Types::Strict::String
  attribute :status, Types::Strict::String.enum(
    "new", "pending", "assigned", "accepted", "preparing",
    "ready", "starting", "running", "complete", "shutdown",
    "failed", "rejected", "orphaned", "remove"
  )
  attribute :desired_state, Types::Strict::String
  attribute :container_id, Types::Strict::String.optional
  attribute :error, Types::Strict::String.optional
  attribute :started_at, Types::Strict::Time.optional
end

# entities/deployment_status.rb
class DeploymentStatus < Dry::Struct
  attribute :service_name, Types::Strict::String
  attribute :state, Types::Strict::String.enum("running", "updating", "rollback", "paused")
  attribute :tasks, Types::Strict::Array.of(ServiceTask)
  attribute :update_progress, Types::Strict::Float.optional
  attribute :message, Types::Strict::String.optional
end
```

**Services:**

| Service          | Purpose                                                     |
|------------------|-------------------------------------------------------------|
| `ListServices`   | Fetches all Swarm services with current replica status      |
| `ScaleService`   | Changes replica count for a named service                   |
| `TriggerDeploy`  | Initiates a rolling update with a new image tag             |
| `StreamLogs`     | Streams container logs via Docker API with Turbo Streams    |

**Adapter: `DockerSwarmAdapter`**

```ruby
# engines/harbour_master-apps/app/adapters/harbour_master/apps/docker_swarm_adapter.rb
module HarbourMaster
  module Apps
    class DockerSwarmAdapter
      include Ports::ContainerOrchestrator

      def initialize(
        socket_path: "/var/run/docker.sock",
        api_version: "1.47",
        read_timeout: 30,
        write_timeout: 30
      )
        @socket_path = socket_path
        @api_version = api_version
        @read_timeout = read_timeout
        @write_timeout = write_timeout

        configure_docker_api
        configure_faraday_client
      end

      def list_services
        Docker::Service.all.map { |svc| map_to_entity(svc) }
      end

      def scale_service(service_name, replicas:)
        service = find_service!(service_name)
        spec = service.info["Spec"]
        spec["Mode"]["Replicated"]["Replicas"] = replicas
        service.update(spec)
        audit_log(:scale, service_name, replicas: replicas)
        Dry::Monads::Success(replicas)
      rescue Docker::Error::NotFoundError => e
        Dry::Monads::Failure(e.message)
      end

      def stream_logs(service_name, since: nil, follow: false)
        # Uses Faraday Unix socket client for streaming
        # docker-api gem does not support Swarm service log streaming
        Enumerator.new do |yielder|
          path = "/v#{@api_version}/services/#{service_name}/logs"
          params = { stdout: true, stderr: true, follow: follow }
          params[:since] = since.to_i if since

          @faraday.get(path, params) do |req|
            req.options.on_data = proc { |chunk, _| yielder << chunk }
          end
        end
      end

      private

      def configure_docker_api
        Docker.url = "unix://#{@socket_path}"
        Docker.options = {
          read_timeout: @read_timeout,
          write_timeout: @write_timeout
        }
      end

      def configure_faraday_client
        @faraday = Faraday.new(url: "http+unix://#{CGI.escape(@socket_path)}") do |f|
          f.adapter :net_http_unix
          f.options.timeout = @read_timeout
        end
      end

      def audit_log(action, service_name, **details)
        Rails.logger.info(
          "[DockerSwarmAdapter] action=#{action} " \
          "service=#{service_name} #{details.map { |k, v| "#{k}=#{v}" }.join(" ")}"
        )
      end
    end
  end
end
```

Docker Engine API v1.44+ is required (Docker 29.x ships API 1.47). The `docker-api` gem handles most operations, but Swarm-specific endpoints (service logs, service inspect with status) use a direct Faraday Unix socket client for better control over streaming and response parsing.

### 4.3 Postgres Engine

**Port: `BackupManager`**

```ruby
# engines/harbour_master-postgres/app/domain/harbour_master/postgres/ports/backup_manager.rb
module HarbourMaster
  module Postgres
    module Ports
      module BackupManager
        # @return [Array<Backup>]
        def list_backups
          raise NotImplementedError
        end

        # @param type [Symbol] :full or :incremental
        # @return [Dry::Monads::Result<Backup>]
        def create_backup(type: :full)
          raise NotImplementedError
        end

        # @param backup_id [String]
        # @param target_time [Time, nil] for PITR
        # @return [Dry::Monads::Result]
        def restore_backup(backup_id, target_time: nil)
          raise NotImplementedError
        end

        # @return [ServerStatus]
        def check_health
          raise NotImplementedError
        end

        # @return [RetentionPolicy]
        def current_retention_policy
          raise NotImplementedError
        end

        # @param policy [RetentionPolicy]
        # @return [Dry::Monads::Result]
        def update_retention_policy(policy)
          raise NotImplementedError
        end
      end
    end
  end
end
```

**Entities:**

```ruby
# entities/backup.rb
class Backup < Dry::Struct
  attribute :id, Types::Strict::String
  attribute :type, Types::Strict::String.enum("full", "incremental")
  attribute :status, Types::Strict::String.enum("done", "running", "failed", "waiting")
  attribute :size_bytes, Types::Strict::Integer.optional
  attribute :server_name, Types::Strict::String
  attribute :begin_time, Types::Strict::Time.optional
  attribute :end_time, Types::Strict::Time.optional
  attribute :begin_wal, Types::Strict::String.optional
  attribute :end_wal, Types::Strict::String.optional
  attribute :error, Types::Strict::String.optional
end

# entities/server_status.rb
class ServerStatus < Dry::Struct
  attribute :pg_version, Types::Strict::String
  attribute :is_ready, Types::Strict::Bool
  attribute :connections_active, Types::Strict::Integer
  attribute :connections_max, Types::Strict::Integer
  attribute :database_size_bytes, Types::Strict::Integer
  attribute :uptime_seconds, Types::Strict::Integer
  attribute :replication_lag_bytes, Types::Strict::Integer.optional
end

# entities/retention_policy.rb
class RetentionPolicy < Dry::Struct
  attribute :retention_period_days, Types::Strict::Integer
  attribute :minimum_redundancy, Types::Strict::Integer.default(1)
  attribute :wal_retention_days, Types::Strict::Integer
end
```

**Services:**

| Service              | Purpose                                                    |
|----------------------|------------------------------------------------------------|
| `ListBackups`        | Queries Barman for backup catalog with status              |
| `CreateBackup`       | Triggers a new full or incremental backup                  |
| `RestoreBackup`      | Orchestrates restore with safety checks (scale to zero)    |
| `CheckServerHealth`  | Combines Barman status + direct pg health checks           |

**Adapter: `BarmanAdapter`**

```ruby
# engines/harbour_master-postgres/app/adapters/harbour_master/postgres/barman_adapter.rb
module HarbourMaster
  module Postgres
    class BarmanAdapter
      include Ports::BackupManager

      SERVER_NAME = "main"

      def initialize(barman_cli: BarmanCli.new, pg_connection: nil)
        @cli = barman_cli
        @pg = pg_connection || PG.connect(ENV["DATABASE_URL"])
      end

      def list_backups
        result = @cli.run("list-backups", SERVER_NAME, "--minimal")
        return Dry::Monads::Failure(result.error) if result.failure?

        parse_backup_list(result.value!)
      end

      def create_backup(type: :full)
        cmd = type == :incremental ? "backup --incremental" : "backup"
        result = @cli.run(cmd, SERVER_NAME)
        result.fmap { |output| parse_backup_detail(output) }
      end

      def check_health
        barman_status = @cli.run("check", SERVER_NAME)
        pg_status = query_pg_status

        Entities::ServerStatus.new(
          pg_version: pg_status[:version],
          is_ready: pg_status[:ready],
          connections_active: pg_status[:active_connections],
          connections_max: pg_status[:max_connections],
          database_size_bytes: pg_status[:database_size],
          uptime_seconds: pg_status[:uptime],
          replication_lag_bytes: pg_status[:replication_lag]
        )
      end

      private

      def query_pg_status
        {
          version: @pg.exec("SHOW server_version").first["server_version"],
          ready: pg_isready?,
          active_connections: @pg.exec(
            "SELECT count(*) FROM pg_stat_activity WHERE state = 'active'"
          ).first["count"].to_i,
          max_connections: @pg.exec("SHOW max_connections").first["max_connections"].to_i,
          database_size: @pg.exec(
            "SELECT pg_database_size(current_database())"
          ).first["pg_database_size"].to_i,
          uptime: @pg.exec(
            "SELECT extract(epoch FROM current_timestamp - pg_postmaster_start_time())::int"
          ).first["extract"].to_i,
          replication_lag: nil
        }
      end

      def pg_isready?
        system("pg_isready", "-q")
      end
    end
  end
end
```

No Barman gem exists (rbarman was abandoned in 2017). All Barman interaction goes through a thin CLI wrapper using `Open3.capture3`.

### 4.4 Authentication (Host App)

**Port: `AuthenticationPort`**

```ruby
# app/domain/ports/authentication_port.rb
module Ports
  module AuthenticationPort
    def authenticate(request) = raise NotImplementedError  # => AdminUser | nil
    def provider_name = raise NotImplementedError           # => String
    def sso? = raise NotImplementedError                    # => Boolean
  end
end
```

The `AuthenticationPort` lives in the host app (not in an engine) because authentication is a cross-cutting concern that applies to all engines. Three adapters implement this port: `LocalAuthAdapter`, `SamlAuthAdapter`, and `OidcAuthAdapter`. See [section 8](#8-authentication) for full adapter implementations.

---

## 5. Traefik HTTP Provider Endpoint

### 5.1 How It Works

Traefik v3's [HTTP provider](https://doc.traefik.io/traefik/providers/http/) polls an HTTP endpoint for dynamic configuration. The admin service exposes `GET /traefik/provider` which returns `application/x-yaml`. This replaces the current file provider (`traefik/dynamic.yml`).

```
┌─────────────┐  polls every 15s   ┌──────────────────┐
│   Traefik   │───────────────────▶│  Admin Service    │
│   v3.6      │◀───────────────────│  GET /traefik/    │
│             │   application/     │     provider      │
│             │   x-yaml           │                   │
└─────────────┘                    └──────────────────┘
```

### 5.2 Traefik Static Configuration Change

```yaml
# traefik/traefik.yml (updated)
providers:
  swarm:
    endpoint: "unix:///var/run/docker.sock"
    exposedByDefault: false
    network: docker-deployment_traefik_public
    watch: true
  http:
    endpoint: "http://admin:3000/traefik/provider"
    pollInterval: "15s"
    pollTimeout: "5s"
```

### 5.3 Provider Controller

```ruby
# engines/harbour_master-traefik/app/controllers/harbour_master/traefik/provider_controller.rb
module HarbourMaster
  module Traefik
    class ProviderController < ActionController::API
      before_action :verify_internal_network

      # GET /traefik/provider
      # Returns the current dynamic configuration as YAML
      def show
        config = GenerateConfig.new(
          provider: TraefikHttpAdapter.new
        ).call

        response.headers["Content-Type"] = "application/x-yaml"
        render plain: config.value!
      end

      private

      def verify_internal_network
        # Only accept requests from Docker overlay network
        # Traefik connects over the internal network
        allowed_ranges = [
          IPAddr.new("10.0.0.0/8"),
          IPAddr.new("172.16.0.0/12"),
          IPAddr.new("192.168.0.0/16"),
          IPAddr.new("127.0.0.0/8")
        ]

        client_ip = IPAddr.new(request.remote_ip)
        unless allowed_ranges.any? { |range| range.include?(client_ip) }
          head :forbidden
        end
      end
    end
  end
end
```

### 5.4 Authentication Bypass

The provider endpoint skips session authentication. It is an internal-only endpoint called by Traefik over the Docker overlay network. The `verify_internal_network` filter ensures only requests from private IP ranges are accepted. This endpoint is never exposed to users.

### 5.5 Configuration Versioning

Every configuration change is persisted with a version number, timestamp, and the admin user who made the change. This enables:

- **Audit trail** — who changed what and when
- **Rollback** — revert to any previous configuration version
- **Diff view** — compare configurations in the UI

```ruby
# Migration
class CreateTraefikConfigurations < ActiveRecord::Migration[8.1]
  def change
    create_table :harbour_master_traefik_configurations do |t|
      t.integer :version, null: false
      t.jsonb :config_data, null: false, default: {}
      t.string :created_by, null: false
      t.string :change_description
      t.boolean :active, null: false, default: false
      t.timestamps
    end

    add_index :harbour_master_traefik_configurations, :version, unique: true
    add_index :harbour_master_traefik_configurations, :active
  end
end
```

---

## 6. Docker Socket Integration

### 6.1 Socket Mount

The admin service mounts the Docker socket with read-write access. Read-write is required because the Apps engine needs to scale services and trigger deployments.

```yaml
# In docker-stack.yml (admin service)
volumes:
  - /var/run/docker.sock:/var/run/docker.sock
```

### 6.2 docker-api Gem Configuration

```ruby
# config/initializers/docker.rb
Docker.url = "unix:///var/run/docker.sock"
Docker.options = {
  read_timeout: 30,
  write_timeout: 30
}

# Verify connectivity on boot
begin
  Docker.version
  Rails.logger.info "[Docker] Connected to Docker Engine #{Docker.version["Version"]} " \
                    "(API #{Docker.version["ApiVersion"]})"
rescue Excon::Error => e
  Rails.logger.error "[Docker] Failed to connect to Docker socket: #{e.message}"
end
```

### 6.3 Faraday Unix Socket Client

For Swarm-specific endpoints not covered by the `docker-api` gem (service logs, node info, task listing), a Faraday client connects directly over the Unix socket:

```ruby
# config/initializers/docker_faraday.rb
DOCKER_FARADAY = Faraday.new(
  url: "http+unix://#{CGI.escape("/var/run/docker.sock")}"
) do |f|
  f.adapter :net_http_unix
  f.options.timeout = 30
  f.options.open_timeout = 5
  f.response :json
  f.response :raise_error
end
```

### 6.4 API Version Requirements

Docker Engine API v1.44+ is required (Docker 29.x ships v1.47). The adapter explicitly sets the API version in requests to avoid version negotiation issues:

```ruby
# All requests include the version prefix
DOCKER_FARADAY.get("/v1.47/services")
DOCKER_FARADAY.get("/v1.47/services/#{id}/logs", stdout: true, stderr: true)
DOCKER_FARADAY.post("/v1.47/services/#{id}/update", body)
```

### 6.5 Audit Logging

All Docker API calls are audit-logged. Every action through the adapter records:

- Timestamp
- Admin user who initiated the action
- API endpoint called
- Parameters sent
- Response status

```ruby
# Example audit log entry
[2026-05-01T14:32:15Z] user=admin@example.com action=scale_service
  service=docker-deployment_web replicas=3 status=200 duration=145ms
```

---

## 7. Barman CLI Wrapper

### 7.1 Dockerfile Installation

Barman and its CLI tools are installed via apt in the admin service Dockerfile:

```dockerfile
# Dockerfile (admin service)
FROM ruby:4.0.3-slim AS base

# Install system dependencies including Barman
RUN apt-get update -qq && \
    apt-get install --no-install-recommends -y \
      barman \
      barman-cli \
      postgresql-client-17 \
      libpq-dev \
      curl \
    && rm -rf /var/lib/apt/lists/*
```

### 7.2 BarmanCli Class

A thin wrapper around `Open3.capture3` that provides a clean interface and Result monad returns:

```ruby
# engines/harbour_master-postgres/app/adapters/harbour_master/postgres/barman_cli.rb
module HarbourMaster
  module Postgres
    class BarmanCli
      include Dry::Monads[:result]

      BARMAN_BIN = "/usr/bin/barman"
      DEFAULT_TIMEOUT = 300 # 5 minutes

      def initialize(bin_path: BARMAN_BIN, timeout: DEFAULT_TIMEOUT)
        @bin_path = bin_path
        @timeout = timeout
      end

      # Runs a barman command and returns a Result monad
      # @param command [String] the barman subcommand (e.g., "list-backups")
      # @param args [Array<String>] additional arguments
      # @return [Dry::Monads::Result<String>]
      def run(command, *args)
        full_command = [@bin_path, command, *args]

        Rails.logger.info "[BarmanCli] Running: #{full_command.join(" ")}"

        stdout, stderr, status = Open3.capture3(
          *full_command,
          timeout: @timeout
        )

        if status.success?
          Rails.logger.info "[BarmanCli] Success: #{command}"
          Success(stdout)
        else
          Rails.logger.error "[BarmanCli] Failed: #{command} — #{stderr}"
          Failure("barman #{command} failed: #{stderr}")
        end
      rescue Errno::ENOENT
        Failure("barman binary not found at #{@bin_path}")
      rescue Timeout::Error
        Failure("barman #{command} timed out after #{@timeout}s")
      end

      # Convenience methods for common operations
      def list_backups(server)
        run("list-backups", server, "--minimal")
      end

      def backup(server, incremental: false)
        args = [server]
        args << "--incremental" if incremental
        run("backup", *args)
      end

      def recover(server, backup_id, target_dir, target_time: nil)
        args = [server, backup_id, target_dir]
        if target_time
          args += ["--target-time", target_time.iso8601]
        end
        run("recover", *args)
      end

      def check(server)
        run("check", server)
      end

      def diagnose
        run("diagnose")
      end
    end
  end
end
```

### 7.3 Barman Configuration

Barman configuration is generated from database settings and written to `/etc/barman.d/main.conf`:

```ini
; /etc/barman.d/main.conf (generated)
[main]
description = "Production PostgreSQL"
conninfo = host=db port=5432 user=barman dbname=docker_deployment_production
streaming_conninfo = host=db port=5432 user=streaming_barman
backup_method = postgres
streaming_archiver = on
slot_name = barman
retention_policy = RECOVERY WINDOW OF 14 DAYS
minimum_redundancy = 1
```

The admin service generates this file from settings stored in its own database, allowing operators to modify retention policies and connection parameters through the UI without editing config files.

### 7.4 Direct pg Health Checks

In addition to Barman, the Postgres engine queries PostgreSQL directly for real-time health data:

```ruby
# Direct health queries via pg gem
class PgHealthCheck
  def initialize(connection_string: ENV["DATABASE_URL"])
    @conn = PG.connect(connection_string)
  end

  def ready?
    system("pg_isready", "-h", host, "-p", port.to_s, "-q")
  end

  def active_connections
    @conn.exec("SELECT count(*) FROM pg_stat_activity WHERE state = 'active'")
           .first["count"].to_i
  end

  def database_size
    @conn.exec("SELECT pg_database_size(current_database())")
           .first["pg_database_size"].to_i
  end

  def replication_status
    @conn.exec("SELECT * FROM pg_stat_replication").to_a
  end
end
```

---

## 8. Authentication

The admin service supports pluggable authentication: local password auth via Rails 8's built-in authentication generator, and enterprise SSO via OmniAuth strategies. The active strategy is selected by a single environment variable.

### 8.1 Design Principles

- Local auth uses Rails 8 authentication generator (`has_secure_password`, session management)
- SSO via OmniAuth strategies (`omniauth-saml`, `omniauth_openid_connect`)
- `AUTH_STRATEGY` env var selects the active adapter (`local`, `saml`, or `oidc`)
- `AuthenticationPort` interface with three adapters (hexagonal pattern)
- OmniAuth callback controller handles SSO responses, creates/finds AdminUser, establishes session
- AdminUser model gains optional fields: `provider` (string), `uid` (string) for SSO users
- IP allowlisting remains as an additional layer on top of auth
- Rate limiting on local login (5/min per IP, 10/hour per email)
- No self-registration for local auth (seeded via rake task)
- SSO users auto-provisioned on first login (JIT provisioning)

### 8.2 AuthenticationPort (Interface)

```ruby
# app/domain/ports/authentication_port.rb
module Ports
  module AuthenticationPort
    def authenticate(request) = raise NotImplementedError  # => AdminUser | nil
    def provider_name = raise NotImplementedError           # => String
    def sso? = raise NotImplementedError                    # => Boolean
  end
end
```

### 8.3 Adapters

**LocalAuthAdapter** — password-based authentication via `has_secure_password`:

```ruby
# app/adapters/local_auth_adapter.rb
class LocalAuthAdapter
  include Ports::AuthenticationPort

  def authenticate(request)
    user = AdminUser.find_by(email: request.params[:email])
    user if user&.authenticate(request.params[:password])
  end

  def provider_name = "local"
  def sso? = false
end
```

**SamlAuthAdapter** — SAML 2.0 SSO via OmniAuth:

```ruby
# app/adapters/saml_auth_adapter.rb
class SamlAuthAdapter
  include Ports::AuthenticationPort

  def authenticate(request)
    auth_hash = request.env["omniauth.auth"]
    return nil unless auth_hash

    AdminUser.find_or_create_by!(provider: "saml", uid: auth_hash.uid) do |user|
      user.email = auth_hash.info.email
      user.password = SecureRandom.hex(32)  # placeholder for has_secure_password
    end
  end

  def provider_name = "saml"
  def sso? = true
end
```

**OidcAuthAdapter** — OpenID Connect SSO via OmniAuth:

```ruby
# app/adapters/oidc_auth_adapter.rb
class OidcAuthAdapter
  include Ports::AuthenticationPort

  def authenticate(request)
    auth_hash = request.env["omniauth.auth"]
    return nil unless auth_hash

    AdminUser.find_or_create_by!(provider: "oidc", uid: auth_hash.uid) do |user|
      user.email = auth_hash.info.email
      user.password = SecureRandom.hex(32)
    end
  end

  def provider_name = "oidc"
  def sso? = true
end
```

### 8.4 Strategy Selection

```ruby
# config/initializers/authentication.rb
Rails.application.config.auth_adapter = case ENV.fetch("AUTH_STRATEGY", "local")
when "saml"  then SamlAuthAdapter.new
when "oidc"  then OidcAuthAdapter.new
else              LocalAuthAdapter.new
end
```

### 8.5 OmniAuth Initializer

```ruby
# config/initializers/omniauth.rb
Rails.application.config.middleware.use OmniAuth::Builder do
  case ENV.fetch("AUTH_STRATEGY", "local")
  when "saml"
    saml_config = Rails.application.credentials.saml
    provider :saml,
      idp_sso_target_url: saml_config[:idp_sso_target_url],
      idp_cert_fingerprint: saml_config[:idp_cert_fingerprint],
      sp_entity_id: saml_config[:sp_entity_id]
  when "oidc"
    oidc_config = Rails.application.credentials.oidc
    provider :openid_connect,
      name: :oidc,
      issuer: oidc_config[:issuer],
      client_options: {
        identifier: oidc_config[:client_id],
        secret: oidc_config[:client_secret],
        redirect_uri: "https://#{ENV.fetch("APP_DOMAIN")}/auth/oidc/callback"
      }
  end
end
```

### 8.6 OmniAuth Callback Controller

```ruby
# app/controllers/omniauth_callbacks_controller.rb
class OmniauthCallbacksController < ApplicationController
  skip_before_action :require_authentication

  def callback
    adapter = Rails.application.config.auth_adapter
    user = adapter.authenticate(request)

    if user
      user.update(last_login_at: Time.current, last_login_ip: request.remote_ip)
      session[:admin_user_id] = user.id
      redirect_to root_path, notice: "Signed in via #{adapter.provider_name.upcase}"
    else
      redirect_to new_session_path, alert: "SSO authentication failed"
    end
  end

  def failure
    redirect_to new_session_path, alert: "Authentication failed: #{params[:message]}"
  end
end
```

### 8.7 AdminUser Model

```ruby
# app/models/admin_user.rb
class AdminUser < ApplicationRecord
  has_secure_password

  validates :email, presence: true, uniqueness: true,
            format: { with: URI::MailTo::EMAIL_REGEXP }
  validates :password, length: { minimum: 12 }, on: :create, unless: :sso_user?

  def sso_user?
    provider.present?
  end
end
```

```ruby
# Migration
class CreateAdminUsers < ActiveRecord::Migration[8.1]
  def change
    create_table :admin_users do |t|
      t.string :email, null: false
      t.string :password_digest, null: false
      t.string :provider                          # "saml", "oidc", or nil for local
      t.string :uid                               # SSO provider user ID
      t.integer :failed_login_attempts, null: false, default: 0
      t.datetime :locked_until
      t.datetime :last_login_at
      t.string :last_login_ip
      t.timestamps
    end

    add_index :admin_users, :email, unique: true
    add_index :admin_users, [:provider, :uid], unique: true
  end
end
```

### 8.8 Session-Based Auth (Local)

```ruby
# app/controllers/sessions_controller.rb
class SessionsController < ApplicationController
  skip_before_action :require_authentication, only: [:new, :create]
  before_action :enforce_rate_limit, only: [:create]

  def new
    # Login form — shows SSO button if AUTH_STRATEGY != "local"
  end

  def create
    adapter = Rails.application.config.auth_adapter

    if adapter.sso?
      # Redirect to OmniAuth provider
      redirect_to "/auth/#{adapter.provider_name}", allow_other_host: true
    else
      user = adapter.authenticate(request)

      if user
        user.update(
          failed_login_attempts: 0,
          last_login_at: Time.current,
          last_login_ip: request.remote_ip
        )
        session[:admin_user_id] = user.id
        redirect_to root_path
      else
        target = AdminUser.find_by(email: params[:email])
        target&.increment!(:failed_login_attempts)
        flash.now[:alert] = "Invalid email or password"
        render :new, status: :unprocessable_entity
      end
    end
  end

  def destroy
    reset_session
    redirect_to new_session_path
  end
end
```

### 8.9 IP Allowlisting

```ruby
# app/controllers/application_controller.rb
class ApplicationController < ActionController::Base
  before_action :require_authentication
  before_action :enforce_ip_allowlist

  private

  def require_authentication
    unless current_admin_user
      redirect_to new_session_path
    end
  end

  def current_admin_user
    @current_admin_user ||= AdminUser.find_by(id: session[:admin_user_id])
  end
  helper_method :current_admin_user

  def enforce_ip_allowlist
    allowed_cidrs = Rails.application.config.admin_allowed_cidrs
    return if allowed_cidrs.blank? # No restriction if not configured

    client_ip = IPAddr.new(request.remote_ip)
    unless allowed_cidrs.any? { |cidr| IPAddr.new(cidr).include?(client_ip) }
      head :forbidden
    end
  end
end
```

Configuration via environment variable or Rails credentials:

```ruby
# config/application.rb
config.admin_allowed_cidrs = ENV.fetch("ADMIN_ALLOWED_CIDRS", "")
  .split(",")
  .map(&:strip)
  .reject(&:empty?)
```

### 8.10 Rate Limiting

Login attempts are rate limited at two levels:

- **5 per minute per IP** — prevents brute force from a single source
- **10 per hour per email** — prevents distributed brute force against a single account

```ruby
# app/controllers/concerns/login_rate_limiter.rb
module LoginRateLimiter
  extend ActiveSupport::Concern

  private

  def enforce_rate_limit
    if ip_rate_limited? || email_rate_limited?
      head :too_many_requests
    end
  end

  def ip_rate_limited?
    key = "login_ip:#{request.remote_ip}"
    count = Rails.cache.increment(key, 1, expires_in: 1.minute, initial: 0)
    count > 5
  end

  def email_rate_limited?
    return false if params[:email].blank?
    key = "login_email:#{params[:email].downcase}"
    count = Rails.cache.increment(key, 1, expires_in: 1.hour, initial: 0)
    count > 10
  end
end
```

### 8.11 Seed via Rake Task

No self-registration for local auth. Admin users are seeded via rake task. SSO users are auto-provisioned on first login (JIT provisioning).

```ruby
# lib/tasks/admin.rake
namespace :admin do
  desc "Create a local admin user"
  task :create_user, [:email, :password] => :environment do |_t, args|
    user = AdminUser.create!(
      email: args[:email],
      password: args[:password],
      password_confirmation: args[:password]
    )
    puts "Created admin user: #{user.email}"
  end
end
```

```bash
bin/rails admin:create_user[admin@example.com,supersecurepassword]
```

---

## 9. Voidable Integration

### 9.1 Installation

The `voidable-hotwire` gem auto-pins importmap entries and provides asset pipeline integration:

```ruby
# Gemfile
gem "voidable-hotwire", "~> 0.1"
```

```bash
bundle install
bin/rails voidable:install
```

This sets up:
- Importmap pins for `@voidable/ui-hotwire` and `@voidable/theme`
- CSS custom property tokens (`--void-*`)
- Hotwire/Turbo/Stimulus adapter

### 9.2 Layout Structure

The admin application uses a sidebar + top nav layout:

```erb
<%# app/views/layouts/application.html.erb %>
<!DOCTYPE html>
<html lang="en" data-void-theme="dark">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>HarbourMaster</title>
  <%= csrf_meta_tags %>
  <%= csp_meta_tag %>
  <%= stylesheet_link_tag "application" %>
  <%= javascript_importmap_tags %>
</head>
<body>
  <void-nav-bar position="top">
    <span slot="brand">HarbourMaster</span>
    <void-nav-item href="<%= root_path %>">Dashboard</void-nav-item>
    <void-nav-item href="<%= postgres_path %>">Postgres</void-nav-item>
    <void-nav-item href="<%= traefik_path %>">Traefik</void-nav-item>
    <void-nav-item href="<%= apps_path %>">Apps</void-nav-item>
    <span slot="actions">
      <void-badge><%= current_admin_user&.email %></void-badge>
      <%= button_to "Logout", session_path, method: :delete %>
    </span>
  </void-nav-bar>

  <main>
    <% if flash[:alert] %>
      <void-alert type="error"><%= flash[:alert] %></void-alert>
    <% end %>
    <% if flash[:notice] %>
      <void-alert type="success"><%= flash[:notice] %></void-alert>
    <% end %>

    <%= yield %>
  </main>
</body>
</html>
```

### 9.3 Key Components

| Component          | Admin Use Case                                              |
|--------------------|-------------------------------------------------------------|
| `void-nav-bar`     | Top navigation with engine links                            |
| `void-card`        | Dashboard status cards (service counts, backup status)      |
| `void-table`       | Service listings, backup history, config history            |
| `void-badge`       | Service replica counts, backup types                        |
| `void-status-dot`  | Service health indicators (green/yellow/red)                |
| `void-button`      | Actions (scale, deploy, backup, restore)                    |
| `void-dialog`      | Confirmation dialogs for destructive actions                |
| `void-alert`       | Flash messages, system warnings                             |
| `void-spinner`     | Loading states during async operations                      |
| `void-tabs`        | Sub-navigation within each engine page                      |
| `void-toast`       | Action feedback (scale succeeded, backup completed)         |
| `void-progress`    | Deploy rollout progress, backup progress                    |
| `void-drawer`      | Side panel for service detail view, log viewer              |
| `void-tag`         | Labels for service metadata, Docker labels                  |

### 9.4 Dashboard Pages

**Root Dashboard (`/`)** — System summary:

```erb
<%# app/views/dashboard/show.html.erb %>
<h1>System Overview</h1>

<div class="dashboard-grid">
  <void-card>
    <span slot="title">Services</span>
    <void-status-dot status="<%= @services_healthy ? "success" : "warning" %>">
      <%= @services_running %>/<%= @services_total %> running
    </void-status-dot>
  </void-card>

  <void-card>
    <span slot="title">Database</span>
    <void-status-dot status="<%= @db_healthy ? "success" : "error" %>">
      <%= @db_size %> &middot; <%= @db_connections %> connections
    </void-status-dot>
  </void-card>

  <void-card>
    <span slot="title">Last Backup</span>
    <void-status-dot status="<%= @last_backup_fresh ? "success" : "warning" %>">
      <%= time_ago_in_words(@last_backup_time) %> ago
    </void-status-dot>
  </void-card>

  <void-card>
    <span slot="title">Traefik</span>
    <void-status-dot status="success">
      Config v<%= @traefik_config_version %>
    </void-status-dot>
  </void-card>
</div>
```

**Postgres (`/postgres`)** — Server status, backup list, restore workflow, retention settings.

**Traefik (`/traefik`)** — Dynamic config editor, router list, middleware management, TLS certificates, config version history with diff view.

**Apps (`/apps`)** — Service list with replica counts, scale controls, deploy triggers, log streaming panel.

### 9.5 Turbo Streams for Live Updates

Critical real-time features use Turbo Streams:

```ruby
# Log tailing via Turbo Stream
# app/controllers/harbour_master/apps/logs_controller.rb
def show
  service_name = params[:service_name]
  response.headers["Content-Type"] = "text/vnd.turbo-stream.html"

  adapter = DockerSwarmAdapter.new
  adapter.stream_logs(service_name, follow: true).each do |line|
    render turbo_stream: turbo_stream.append(
      "log-output",
      partial: "harbour_master/apps/logs/line",
      locals: { line: line }
    )
  end
end
```

Other live update targets:

- Deploy progress — task status updates as containers roll out
- Backup monitoring — progress updates during backup/restore operations
- Service health — status dot color changes when health checks fail

---

## 10. Docker Swarm Deployment

### 10.1 Integration with Existing Stack

The admin service is added to the existing `docker-stack.yml` as a new service, not deployed as a separate stack. This allows it to share overlay networks and access the same PostgreSQL instance.

```yaml
# Addition to docker-stack.yml
  admin:
    image: harbour-master:latest
    environment:
      RAILS_ENV: production
      DATABASE_URL: postgres://docker_deployment:${POSTGRES_PASSWORD}@db:5432/harbour_master_production
      RAILS_LOG_TO_STDOUT: "1"
      ADMIN_ALLOWED_CIDRS: "${ADMIN_ALLOWED_CIDRS:-}"
    secrets:
      - admin_master_key
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - barman_data:/srv/barman
    networks:
      - traefik_public
      - internal
    deploy:
      replicas: 1
      placement:
        constraints:
          - node.role == manager
      update_config:
        parallelism: 1
        order: start-first
      labels:
        - "traefik.enable=true"
        - "traefik.http.services.admin.loadbalancer.server.port=3000"
        - "traefik.http.routers.admin.rule=Host(`admin.${APP_DOMAIN}`)"
        - "traefik.http.routers.admin.entrypoints=websecure"
        - "traefik.http.routers.admin.tls=true"
        - "traefik.http.routers.admin.service=admin"
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:3000/up"]
      interval: 30s
      timeout: 5s
      retries: 3
      start_period: 40s
```

### 10.2 Key Deployment Decisions

**Single replica** — The admin service runs one replica. It manages infrastructure state and connects to the Docker socket, which is node-local. Multiple replicas would create split-brain issues with socket-based operations.

**Manager node constraint** — `node.role == manager` is mandatory because only manager nodes can execute Swarm management API calls. On a single-node Swarm this constraint is always satisfied.

**Separate database** — The admin service uses its own database (`harbour_master_production`) rather than sharing the application database. This requires an init script on the PostgreSQL container:

```sql
-- scripts/init-admin-db.sql
-- Executed by PostgreSQL on first boot via /docker-entrypoint-initdb.d/
CREATE DATABASE harbour_master_production;
GRANT ALL PRIVILEGES ON DATABASE harbour_master_production TO docker_deployment;
```

Mount the init script in the `db` service:

```yaml
# db service addition
volumes:
  - postgres_data:/var/lib/postgresql/data
  - ./scripts/init-admin-db.sql:/docker-entrypoint-initdb.d/20-admin-db.sql:ro
```

### 10.3 New Docker Secret

```bash
# Generate and store the admin master key
rails secret | head -c 64 | docker secret create admin_master_key -
```

Add to the secrets section of `docker-stack.yml`:

```yaml
secrets:
  rails_master_key:
    external: true
  admin_master_key:
    external: true
```

### 10.4 Barman Data Volume

Barman stores backup data and WAL files in `/srv/barman`:

```yaml
# New volume in docker-stack.yml
volumes:
  barman_data:
    driver: local
    driver_opts:
      type: none
      o: bind
      device: /srv/barman
```

Create the host directory:

```bash
sudo mkdir -p /srv/barman
sudo chown 1000:1000 /srv/barman  # Match the rails user UID in the container
```

### 10.5 Traefik Labels

The admin service is routed via a subdomain (`admin.APP_DOMAIN`). No Thruster — this is an internal tool, so Puma listens directly on port 3000. Traefik handles SSL termination.

### 10.6 Admin Dockerfile

```dockerfile
# Dockerfile for harbour-master
FROM ruby:4.0.3-slim AS base

WORKDIR /rails

# Install system dependencies
RUN apt-get update -qq && \
    apt-get install --no-install-recommends -y \
      barman \
      barman-cli \
      postgresql-client-17 \
      libpq-dev \
      curl \
    && rm -rf /var/lib/apt/lists/*

# Set production environment
ENV RAILS_ENV="production" \
    BUNDLE_DEPLOYMENT="1" \
    BUNDLE_PATH="/usr/local/bundle" \
    BUNDLE_WITHOUT="development:test"

# --- Build stage ---
FROM base AS build

RUN apt-get update -qq && \
    apt-get install --no-install-recommends -y \
      build-essential \
      git \
      pkg-config \
    && rm -rf /var/lib/apt/lists/*

COPY Gemfile Gemfile.lock ./
COPY engines/ engines/
RUN bundle install && \
    rm -rf ~/.bundle/ "${BUNDLE_PATH}"/ruby/*/cache

COPY . .

RUN bundle exec bootsnap precompile --gemfile app/ lib/ engines/
RUN SECRET_KEY_BASE_DUMMY=1 ./bin/rails assets:precompile

# --- Runtime stage ---
FROM base

COPY --from=build "${BUNDLE_PATH}" "${BUNDLE_PATH}"
COPY --from=build /rails /rails

# Create non-root user
RUN groupadd --system --gid 1000 rails && \
    useradd rails --uid 1000 --gid 1000 --create-home --shell /bin/bash && \
    chown -R rails:rails db log storage tmp

USER 1000:1000

ENTRYPOINT ["/rails/bin/docker-entrypoint"]

EXPOSE 3000
CMD ["./bin/rails", "server", "-b", "0.0.0.0", "-p", "3000"]
```

---

## 11. Testing Strategy

### 11.1 Four Test Layers

The hexagonal architecture enables a testing pyramid where the fastest, most numerous tests cover the domain layer, and slower integration tests cover adapters and system flows.

```
          ┌───────────┐
          │  System   │  Few: critical flows only (Capybara + Cuprite)
          │   specs   │
         ┌┴───────────┴┐
         │  Controller  │  Thin: routing and response format (request specs)
         │    specs     │
        ┌┴─────────────┴┐
        │   Adapter      │  Integration: WebMock, stubbed Open3, real DB
        │    specs       │
       ┌┴───────────────┴┐
       │   Domain unit    │  Many: fast, no Rails boot, inject doubles
       │     specs        │
       └─────────────────┘
```

### 11.2 Domain Unit Tests

Domain services, entities, and value objects are plain Ruby. Tests run without loading Rails, Active Record, or any framework code:

```ruby
# spec/domain/harbour_master/traefik/services/generate_config_spec.rb
require "harbour_master/traefik/services/generate_config"
require "harbour_master/traefik/entities/route"
require "harbour_master/traefik/entities/dynamic_config"

RSpec.describe HarbourMaster::Traefik::Services::GenerateConfig do
  subject(:service) { described_class.new(provider: provider) }

  let(:provider) { instance_double(HarbourMaster::Traefik::Ports::ProxyConfigProvider) }

  describe "#call" do
    it "generates valid YAML from the current configuration" do
      config = HarbourMaster::Traefik::Entities::DynamicConfig.new(
        version: 1,
        routes: [
          HarbourMaster::Traefik::Entities::Route.new(
            name: "web",
            rule: "Host(`app.example.com`)",
            entrypoints: ["websecure"],
            service: "web",
            tls: true
          )
        ],
        middlewares: [],
        tls_certificates: [],
        created_at: Time.now,
        created_by: "admin@example.com"
      )

      allow(provider).to receive(:current_config).and_return(config)

      result = service.call
      expect(result).to be_success

      yaml = YAML.safe_load(result.value!)
      expect(yaml.dig("http", "routers", "web", "rule")).to eq("Host(`app.example.com`)")
    end
  end
end
```

### 11.3 Adapter Integration Tests

Adapters are tested with appropriate stubbing for their external dependencies:

```ruby
# spec/adapters/harbour_master/apps/docker_swarm_adapter_spec.rb
require "rails_helper"
require "webmock/rspec"

RSpec.describe HarbourMaster::Apps::DockerSwarmAdapter do
  subject(:adapter) { described_class.new(socket_path: "/var/run/docker.sock") }

  describe "#list_services" do
    it "returns an array of SwarmService entities" do
      stub_request(:get, %r{/services})
        .to_return(
          status: 200,
          body: [
            {
              "ID" => "svc123",
              "Spec" => {
                "Name" => "docker-deployment_web",
                "TaskTemplate" => {
                  "ContainerSpec" => { "Image" => "docker-deployment:latest" }
                },
                "Mode" => { "Replicated" => { "Replicas" => 2 } }
              }
            }
          ].to_json,
          headers: { "Content-Type" => "application/json" }
        )

      services = adapter.list_services
      expect(services).to be_an(Array)
      expect(services.first).to be_a(HarbourMaster::Apps::Entities::SwarmService)
      expect(services.first.name).to eq("docker-deployment_web")
    end
  end
end

# spec/adapters/harbour_master/postgres/barman_cli_spec.rb
require "rails_helper"

RSpec.describe HarbourMaster::Postgres::BarmanCli do
  subject(:cli) { described_class.new }

  describe "#list_backups" do
    it "returns backup list on success" do
      allow(Open3).to receive(:capture3).and_return(
        ["20260501T020000 - DONE\n", "", instance_double(Process::Status, success?: true)]
      )

      result = cli.list_backups("main")
      expect(result).to be_success
      expect(result.value!).to include("20260501T020000")
    end

    it "returns failure on barman error" do
      allow(Open3).to receive(:capture3).and_return(
        ["", "ERROR: server 'main' not found\n", instance_double(Process::Status, success?: false)]
      )

      result = cli.list_backups("main")
      expect(result).to be_failure
    end
  end
end
```

### 11.4 Controller Request Specs

Controllers are thin routing layers. Request specs verify that HTTP requests reach the correct domain service and return the correct format:

```ruby
# spec/requests/harbour_master/traefik/provider_spec.rb
require "rails_helper"

RSpec.describe "GET /traefik/provider", type: :request do
  it "returns YAML content type" do
    get "/traefik/provider", headers: { "REMOTE_ADDR" => "10.0.0.1" }

    expect(response).to have_http_status(:ok)
    expect(response.content_type).to include("application/x-yaml")
  end

  it "rejects requests from external IPs" do
    get "/traefik/provider", headers: { "REMOTE_ADDR" => "203.0.113.1" }

    expect(response).to have_http_status(:forbidden)
  end
end
```

### 11.5 System Specs

Critical user flows are tested end-to-end with Capybara and Cuprite (Chrome DevTools Protocol, no Selenium):

```ruby
# spec/system/login_spec.rb
require "rails_helper"

RSpec.describe "Admin login", type: :system do
  before do
    driven_by :cuprite
    create(:admin_user, email: "admin@example.com", password: "supersecurepassword")
  end

  it "allows login with valid credentials" do
    visit new_session_path
    fill_in "Email", with: "admin@example.com"
    fill_in "Password", with: "supersecurepassword"
    click_button "Sign in"

    expect(page).to have_content("System Overview")
  end
end
```

### 11.6 Engine Isolation with Combustion

Each engine can be tested in isolation using [Combustion](https://github.com/pat/combustion), which provides a minimal Rails application for engine specs:

```ruby
# engines/harbour_master-traefik/spec/spec_helper.rb
require "combustion"

Combustion.initialize! :all do
  config.active_record.legacy_connection_handling = false
end

require "rspec/rails"
```

### 11.7 Shared Examples for Port Compliance

Each adapter must satisfy its port contract. Shared examples enforce this:

```ruby
# spec/support/shared_examples/container_orchestrator.rb
RSpec.shared_examples "a ContainerOrchestrator" do
  it { is_expected.to respond_to(:list_services) }
  it { is_expected.to respond_to(:scale_service).with(1).argument.and_keywords(:replicas) }
  it { is_expected.to respond_to(:deploy_service).with(1).argument.and_keywords(:image) }
  it { is_expected.to respond_to(:service_status).with(1).argument }
  it { is_expected.to respond_to(:stream_logs).with(1).argument.and_keywords(:since, :follow) }

  describe "#list_services" do
    it "returns an array" do
      expect(subject.list_services).to be_an(Array)
    end
  end
end

# Usage in adapter spec
RSpec.describe HarbourMaster::Apps::DockerSwarmAdapter do
  subject { described_class.new }
  it_behaves_like "a ContainerOrchestrator"
end
```

### 11.8 CI Configuration

```yaml
# .github/workflows/ci.yml
name: CI
on: [push, pull_request]

jobs:
  test:
    runs-on: ubuntu-latest
    services:
      postgres:
        image: postgres:17
        env:
          POSTGRES_USER: harbour_master
          POSTGRES_PASSWORD: test
          POSTGRES_DB: harbour_master_test
        ports:
          - 5432:5432
        options: >-
          --health-cmd "pg_isready -U harbour_master"
          --health-interval 10s
          --health-timeout 5s
          --health-retries 5

    env:
      DATABASE_URL: postgres://harbour_master:test@localhost:5432/harbour_master_test
      RAILS_ENV: test

    steps:
      - uses: actions/checkout@v4
      - uses: ruby/setup-ruby@v1
        with:
          ruby-version: "4.0.3"
          bundler-cache: true
      - run: bundle exec rails db:prepare
      - run: bundle exec rspec
```

---

## 12. Build Sequence

Development is organized into six phases. Each phase delivers a working increment that can be deployed and tested independently.

### Phase 1: Foundation

**Goal:** A running Rails application with authentication, engine skeletons, and the dashboard layout.

| Step | Task                                    | Details                                                    |
|------|-----------------------------------------|------------------------------------------------------------|
| 1.1  | Scaffold Rails app                      | `rails new` with skip flags (section 1.1)                  |
| 1.2  | Configure RSpec                         | Install rspec-rails, factory_bot, capybara, cuprite         |
| 1.3  | Add dry-rb gems                         | dry-struct, dry-monads, dry-types                           |
| 1.4  | Generate engine skeletons               | Three engines with mountable and --skip-test flags          |
| 1.5  | Wire engines into host app              | Gemfile path references, mount in routes.rb                 |
| 1.6  | Set up hexagonal directories            | Create domain/ports/services/entities/types/adapters dirs   |
| 1.7  | Configure autoloading                   | Register app/domain as autoload path in each engine.rb      |
| 1.8  | Create AdminUser model                  | has_secure_password, migration, validations                 |
| 1.9  | Build session authentication            | Login/logout controllers, session management                |
| 1.10 | Add IP allowlisting                     | before_action filter, configurable CIDR list                |
| 1.11 | Add login rate limiting                 | Per-IP and per-email rate limits                            |
| 1.12 | Create admin seed rake task             | `admin:create_user[email,password]`                         |
| 1.13 | Install voidable-hotwire                | Run installer, configure importmap and theme                |
| 1.14 | Build layout with void-nav-bar          | Sidebar + top nav, engine navigation                        |
| 1.15 | Create dashboard controller and view    | System summary page at root                                 |

**Deliverable:** Login-protected dashboard with navigation to three empty engine pages.

### Phase 2: Traefik Engine

**Goal:** Manage Traefik dynamic configuration through the UI and serve it via HTTP provider.

| Step | Task                                    | Details                                                    |
|------|-----------------------------------------|------------------------------------------------------------|
| 2.1  | Define ProxyConfigProvider port         | Module with method signatures                               |
| 2.2  | Create Traefik entities                 | Route, MiddlewareChain, TlsCertificate, DynamicConfig       |
| 2.3  | Implement GenerateConfig service        | Builds YAML from entity graph                               |
| 2.4  | Implement UpdateRateLimit service       | Modifies middleware chain parameters                        |
| 2.5  | Implement RotateCertificate service     | Updates TLS cert paths                                      |
| 2.6  | Build TraefikHttpAdapter                | DB-backed implementation of ProxyConfigProvider              |
| 2.7  | Create provider endpoint                | GET /traefik/provider returning YAML                        |
| 2.8  | Add verify_internal_network filter      | IP range check for provider endpoint                        |
| 2.9  | Create configuration versioning         | Migration, version tracking, audit trail                    |
| 2.10 | Build config editor UI                  | void-table for routes, void-dialog for editing              |
| 2.11 | Build middleware management UI          | List, add, edit, remove middleware chains                    |
| 2.12 | Build config history UI                 | Version list with diff view and rollback button             |
| 2.13 | Write domain unit tests                 | GenerateConfig, entities, services                          |
| 2.14 | Write adapter integration tests         | TraefikHttpAdapter with real DB                             |
| 2.15 | Write request specs                     | Provider endpoint content type, auth bypass                 |

**Deliverable:** Working Traefik HTTP provider endpoint with configuration management UI.

### Phase 3: Apps Engine

**Goal:** Manage Docker Swarm services through the UI with live log streaming.

| Step | Task                                    | Details                                                    |
|------|-----------------------------------------|------------------------------------------------------------|
| 3.1  | Define ContainerOrchestrator port       | Module with method signatures                               |
| 3.2  | Create Apps entities                    | SwarmService, ServiceTask, DeploymentStatus                 |
| 3.3  | Build DockerSwarmAdapter                | docker-api gem + Faraday Unix socket client                 |
| 3.4  | Implement ListServices                  | Fetches services with replica status                        |
| 3.5  | Implement ScaleService                  | Changes replica count via Docker API                        |
| 3.6  | Implement TriggerDeploy                 | Rolling update with new image                               |
| 3.7  | Implement StreamLogs                    | Faraday streaming over Unix socket                          |
| 3.8  | Build service list UI                   | void-table with status dots, scale controls                 |
| 3.9  | Build deploy UI                         | Deploy trigger with progress tracking                       |
| 3.10 | Build log streaming panel               | Turbo Stream log tailing in void-drawer                     |
| 3.11 | Add audit logging                       | Log all Docker API calls with user, action, params          |
| 3.12 | Write domain unit tests                 | Services with injected doubles                              |
| 3.13 | Write adapter integration tests         | WebMock for Docker API calls                                |
| 3.14 | Write shared examples                   | ContainerOrchestrator compliance specs                      |
| 3.15 | Write system specs                      | Scale service flow, log viewer                              |

**Deliverable:** Service management dashboard with live log streaming and audit trail.

### Phase 4: Postgres Engine

**Goal:** Manage PostgreSQL health and Barman backups through the UI.

| Step | Task                                    | Details                                                    |
|------|-----------------------------------------|------------------------------------------------------------|
| 4.1  | Define BackupManager port               | Module with method signatures                               |
| 4.2  | Create Postgres entities                | Backup, ServerStatus, RetentionPolicy                       |
| 4.3  | Build BarmanCli wrapper                 | Open3.capture3 with Result monads                           |
| 4.4  | Build BarmanAdapter                     | Implements BackupManager via BarmanCli                      |
| 4.5  | Implement ListBackups                   | Parse barman list-backups output                            |
| 4.6  | Implement CreateBackup                  | Trigger full or incremental backup                          |
| 4.7  | Implement RestoreBackup                 | Safety checks, scale to zero, restore, scale back           |
| 4.8  | Implement CheckServerHealth             | Barman check + direct pg queries                            |
| 4.9  | Build server status UI                  | void-card with health indicators                            |
| 4.10 | Build backup list UI                    | void-table with backup history, status badges               |
| 4.11 | Build restore workflow UI               | Guided restore with confirmation dialog                     |
| 4.12 | Build retention settings UI             | Form for policy configuration                               |
| 4.13 | Add backup monitoring Turbo Stream      | Live progress updates during backup/restore                 |
| 4.14 | Write domain unit tests                 | Services with stubbed BarmanCli                             |
| 4.15 | Write adapter integration tests         | Stubbed Open3 for BarmanCli                                 |
| 4.16 | Write shared examples                   | BackupManager compliance specs                              |

**Deliverable:** Backup management dashboard with health monitoring and restore workflow.

### Phase 5: Deploy

**Goal:** Production-ready deployment into the existing Docker Swarm stack.

| Step | Task                                    | Details                                                    |
|------|-----------------------------------------|------------------------------------------------------------|
| 5.1  | Write admin Dockerfile                  | Multi-stage build with Barman, pg_client                    |
| 5.2  | Update docker-stack.yml                 | Add admin service with socket mount, constraints            |
| 5.3  | Create DB init script                   | `scripts/init-admin-db.sql` for separate database           |
| 5.4  | Create admin_master_key secret          | Docker secret for admin credentials                         |
| 5.5  | Create /srv/barman host directory       | Barman data volume                                          |
| 5.6  | Configure Traefik HTTP provider         | Update traefik.yml to add HTTP provider endpoint            |
| 5.7  | Add Traefik labels for admin subdomain  | Route admin.APP_DOMAIN to admin service                     |
| 5.8  | Write admin docker-entrypoint           | Read secret, wait for DB, run db:prepare                    |
| 5.9  | Run full system test suite              | Capybara + Cuprite against deployed stack                   |
| 5.10 | Write deployment documentation          | Update DEPLOYMENT.md with admin service sections            |

**Deliverable:** Admin service running in production alongside the main application.

### Phase 6: Publish

**Goal:** Extract engines as publishable gems and Docker image.

| Step | Task                                    | Details                                                    |
|------|-----------------------------------------|------------------------------------------------------------|
| 6.1  | Finalize engine gemspecs                | Version, authors, dependencies, metadata                    |
| 6.2  | Add per-engine CI workflows             | Each engine tested in isolation via Combustion               |
| 6.3  | Publish to RubyGems                     | `gem push harbour_master-postgres`, traefik, apps              |
| 6.4  | Create meta-gem `harbour_master`           | Bundles all three engines for convenience                    |
| 6.5  | Publish Docker image                    | Push to GHCR with semver tags                                |
| 6.6  | Tag release                             | Git tag + GitHub release with changelog                      |

**Deliverable:** Published gems and Docker image for community use.

---

## Appendix A: File Tree

Complete file tree for `/home/kazw/Work/harbour-master/`:

```
harbour-master/
├── .github/
│   └── workflows/
│       └── ci.yml
├── .tool-versions                          # mise: ruby 4.0.3
├── Dockerfile
├── Gemfile
├── Gemfile.lock
├── Rakefile
├── app/
│   ├── controllers/
│   │   ├── application_controller.rb       # Auth, IP allowlist
│   │   ├── concerns/
│   │   │   └── login_rate_limiter.rb
│   │   ├── dashboard_controller.rb
│   │   └── sessions_controller.rb
│   ├── models/
│   │   ├── admin_user.rb                   # has_secure_password
│   │   └── application_record.rb
│   └── views/
│       ├── dashboard/
│       │   └── show.html.erb
│       ├── layouts/
│       │   └── application.html.erb        # void-nav-bar layout
│       └── sessions/
│           └── new.html.erb
├── bin/
│   ├── docker-entrypoint
│   ├── rails
│   ├── rake
│   └── setup
├── config/
│   ├── application.rb
│   ├── credentials.yml.enc
│   ├── database.yml
│   ├── environments/
│   │   ├── development.rb
│   │   ├── production.rb
│   │   └── test.rb
│   ├── importmap.rb
│   ├── initializers/
│   │   ├── docker.rb                       # Docker API config
│   │   └── docker_faraday.rb               # Faraday Unix socket
│   ├── puma.rb
│   └── routes.rb                           # Engine mounts
├── db/
│   ├── migrate/
│   │   ├── 001_create_admin_users.rb
│   │   └── 002_create_traefik_configurations.rb
│   ├── schema.rb
│   └── seeds.rb
├── engines/
│   ├── harbour_master-apps/
│   │   ├── app/
│   │   │   ├── adapters/
│   │   │   │   └── harbour_master/
│   │   │   │       └── apps/
│   │   │   │           └── docker_swarm_adapter.rb
│   │   │   ├── controllers/
│   │   │   │   └── harbour_master/
│   │   │   │       └── apps/
│   │   │   │           ├── logs_controller.rb
│   │   │   │           └── services_controller.rb
│   │   │   ├── domain/
│   │   │   │   └── harbour_master/
│   │   │   │       └── apps/
│   │   │   │           ├── entities/
│   │   │   │           │   ├── deployment_status.rb
│   │   │   │           │   ├── service_task.rb
│   │   │   │           │   └── swarm_service.rb
│   │   │   │           ├── ports/
│   │   │   │           │   └── container_orchestrator.rb
│   │   │   │           ├── services/
│   │   │   │           │   ├── list_services.rb
│   │   │   │           │   ├── scale_service.rb
│   │   │   │           │   ├── stream_logs.rb
│   │   │   │           │   └── trigger_deploy.rb
│   │   │   │           └── types/
│   │   │   │               └── types.rb
│   │   │   ├── models/
│   │   │   │   └── harbour_master/
│   │   │   │       └── apps/
│   │   │   │           └── audit_log.rb
│   │   │   └── views/
│   │   │       └── harbour_master/
│   │   │           └── apps/
│   │   │               ├── logs/
│   │   │               │   ├── _line.html.erb
│   │   │               │   └── show.html.erb
│   │   │               └── services/
│   │   │                   ├── _service.html.erb
│   │   │                   ├── index.html.erb
│   │   │                   └── show.html.erb
│   │   ├── config/
│   │   │   └── routes.rb
│   │   ├── lib/
│   │   │   ├── harbour_master/
│   │   │   │   └── apps/
│   │   │   │       └── engine.rb
│   │   │   └── harbour_master-apps.rb
│   │   ├── spec/
│   │   │   ├── adapters/
│   │   │   │   └── docker_swarm_adapter_spec.rb
│   │   │   ├── domain/
│   │   │   │   ├── entities/
│   │   │   │   │   └── swarm_service_spec.rb
│   │   │   │   └── services/
│   │   │   │       ├── list_services_spec.rb
│   │   │   │       └── scale_service_spec.rb
│   │   │   ├── controllers/
│   │   │   │   └── services_controller_spec.rb
│   │   │   └── spec_helper.rb
│   │   └── harbour_master-apps.gemspec
│   ├── harbour_master-postgres/
│   │   ├── app/
│   │   │   ├── adapters/
│   │   │   │   └── harbour_master/
│   │   │   │       └── postgres/
│   │   │   │           ├── barman_adapter.rb
│   │   │   │           └── barman_cli.rb
│   │   │   ├── controllers/
│   │   │   │   └── harbour_master/
│   │   │   │       └── postgres/
│   │   │   │           ├── backups_controller.rb
│   │   │   │           ├── health_controller.rb
│   │   │   │           └── settings_controller.rb
│   │   │   ├── domain/
│   │   │   │   └── harbour_master/
│   │   │   │       └── postgres/
│   │   │   │           ├── entities/
│   │   │   │           │   ├── backup.rb
│   │   │   │           │   ├── retention_policy.rb
│   │   │   │           │   └── server_status.rb
│   │   │   │           ├── ports/
│   │   │   │           │   └── backup_manager.rb
│   │   │   │           ├── services/
│   │   │   │           │   ├── check_server_health.rb
│   │   │   │           │   ├── create_backup.rb
│   │   │   │           │   ├── list_backups.rb
│   │   │   │           │   └── restore_backup.rb
│   │   │   │           └── types/
│   │   │   │               └── types.rb
│   │   │   ├── models/
│   │   │   │   └── harbour_master/
│   │   │   │       └── postgres/
│   │   │   │           ├── backup_record.rb
│   │   │   │           └── setting.rb
│   │   │   └── views/
│   │   │       └── harbour_master/
│   │   │           └── postgres/
│   │   │               ├── backups/
│   │   │               │   ├── _backup.html.erb
│   │   │               │   ├── index.html.erb
│   │   │               │   └── show.html.erb
│   │   │               ├── health/
│   │   │               │   └── show.html.erb
│   │   │               └── settings/
│   │   │                   └── edit.html.erb
│   │   ├── config/
│   │   │   └── routes.rb
│   │   ├── lib/
│   │   │   ├── harbour_master/
│   │   │   │   └── postgres/
│   │   │   │       └── engine.rb
│   │   │   └── harbour_master-postgres.rb
│   │   ├── spec/
│   │   │   ├── adapters/
│   │   │   │   ├── barman_adapter_spec.rb
│   │   │   │   └── barman_cli_spec.rb
│   │   │   ├── domain/
│   │   │   │   ├── entities/
│   │   │   │   │   └── backup_spec.rb
│   │   │   │   └── services/
│   │   │   │       ├── create_backup_spec.rb
│   │   │   │       └── list_backups_spec.rb
│   │   │   ├── controllers/
│   │   │   │   └── backups_controller_spec.rb
│   │   │   └── spec_helper.rb
│   │   └── harbour_master-postgres.gemspec
│   └── harbour_master-traefik/
│       ├── app/
│       │   ├── adapters/
│       │   │   └── harbour_master/
│       │   │       └── traefik/
│       │   │           └── traefik_http_adapter.rb
│       │   ├── controllers/
│       │   │   └── harbour_master/
│       │   │       └── traefik/
│       │   │           ├── configs_controller.rb
│       │   │           ├── middlewares_controller.rb
│       │   │           └── provider_controller.rb
│       │   ├── domain/
│       │   │   └── harbour_master/
│       │   │       └── traefik/
│       │   │           ├── entities/
│       │   │           │   ├── dynamic_config.rb
│       │   │           │   ├── middleware_chain.rb
│       │   │           │   ├── route.rb
│       │   │           │   └── tls_certificate.rb
│       │   │           ├── ports/
│       │   │           │   └── proxy_config_provider.rb
│       │   │           ├── services/
│       │   │           │   ├── generate_config.rb
│       │   │           │   ├── rotate_certificate.rb
│       │   │           │   └── update_rate_limit.rb
│       │   │           └── types/
│       │   │               └── types.rb
│       │   ├── models/
│       │   │   └── harbour_master/
│       │   │       └── traefik/
│       │   │           ├── configuration.rb
│       │   │           └── middleware_record.rb
│       │   └── views/
│       │       └── harbour_master/
│       │           └── traefik/
│       │               ├── configs/
│       │               │   ├── _config.html.erb
│       │               │   ├── edit.html.erb
│       │               │   ├── history.html.erb
│       │               │   └── show.html.erb
│       │               ├── middlewares/
│       │               │   ├── _middleware.html.erb
│       │               │   ├── edit.html.erb
│       │               │   └── index.html.erb
│       │               └── provider/
│       │                   └── show.yaml.erb
│       ├── config/
│       │   └── routes.rb
│       ├── lib/
│       │   ├── harbour_master/
│       │   │   └── traefik/
│       │   │       └── engine.rb
│       │   └── harbour_master-traefik.rb
│       ├── spec/
│       │   ├── adapters/
│       │   │   └── traefik_http_adapter_spec.rb
│       │   ├── domain/
│       │   │   ├── entities/
│       │   │   │   ├── dynamic_config_spec.rb
│       │   │   │   └── route_spec.rb
│       │   │   └── services/
│       │   │       └── generate_config_spec.rb
│       │   ├── controllers/
│       │   │   └── provider_controller_spec.rb
│       │   └── spec_helper.rb
│       └── harbour_master-traefik.gemspec
├── lib/
│   └── tasks/
│       └── admin.rake                      # admin:create_user
├── scripts/
│   └── init-admin-db.sql
├── spec/
│   ├── rails_helper.rb
│   ├── spec_helper.rb
│   ├── support/
│   │   └── shared_examples/
│   │       ├── backup_manager.rb
│   │       ├── container_orchestrator.rb
│   │       └── proxy_config_provider.rb
│   └── system/
│       └── login_spec.rb
└── tmp/
```

---

## Appendix B: Key Design Decisions

| Decision                | Choice                                | Rationale                                                                                                |
|-------------------------|---------------------------------------|----------------------------------------------------------------------------------------------------------|
| **Project location**    | `/home/kazw/Work/harbour-master`         | Sibling to docker-deployment, separate Git repo. Independent deploy cycle, no coupling to app codebase.   |
| **Test framework**      | RSpec 8.0                             | dry-rb ecosystem alignment (shared_examples, custom matchers for ports). Main app uses Minitest; separate codebases, separate choices. |
| **Capybara driver**     | Cuprite                               | Chrome DevTools Protocol — faster than Selenium, no browser driver binaries to manage.                    |
| **Engine isolation**    | Combustion                            | Tests each engine in isolation with a minimal Rails app. Catches missing dependencies early.               |
| **Barman integration**  | Open3.capture3 CLI wrapper            | No maintained Barman gem exists (rbarman abandoned 2017). CLI wrapper is thin, testable via stubbed Open3. |
| **Docker API**          | docker-api gem + Faraday Unix socket  | docker-api for standard operations. Faraday for Swarm-specific streaming (service logs, task events).     |
| **Traefik config**      | HTTP provider (replaces file provider)| Eliminates fsnotify reliability issues in Docker volumes. Adds validation, audit trail, and rollback.     |
| **Authentication**      | Rails 8 built-in + OmniAuth           | Hexagonal fit — OmniAuth's strategy pattern maps to adapters. Devise too heavy, Rodauth too complex for admin service. |
| **Database**            | Separate DB (harbour_master_production)  | Clean separation from app data. Init script on first boot. Own migration history.                         |
| **UI framework**        | Voidable (voidable-hotwire gem)       | Framework-agnostic Lit 3 web components. Light DOM, no Shadow DOM. Turbo Stream compatible.               |
| **Asset pipeline**      | Importmap (Rails default)             | No Node.js build step. voidable-hotwire auto-pins. Appropriate for admin tool with minimal custom JS.     |
| **Deployment**          | Same docker-stack.yml, not separate   | Shares overlay networks and DB service. Single `docker stack deploy` manages everything.                   |
| **Admin HTTP port**     | Puma on 3000 (no Thruster)            | Internal tool does not need Thruster's asset serving or HTTP/2. Traefik handles SSL.                       |
