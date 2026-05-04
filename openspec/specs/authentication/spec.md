# Authentication Capability

## Purpose

The `authentication` capability delivers the complete authentication system for the HarbourMaster controller. It covers local password authentication, SAML 2.0 SSO, and OpenID Connect SSO — all selectable via a single environment variable (`AUTH_STRATEGY`). Authentication is a cross-cutting concern that every subsequent milestone depends on: every controller added from M3 onward inherits this complete, tested authentication system.

The capability follows hexagonal architecture: an `AuthenticationPort` interface defines the contract; three adapters (`LocalAuthAdapter`, `SamlAuthAdapter`, `OidcAuthAdapter`) implement it. The active adapter is selected at boot time from the environment. Rate limiting, IP allowlisting, JIT user provisioning, and session management complete the security layer.

Additionally, this capability delivers the controller Dockerfile, its Docker Swarm service definition, the database initialization script, and the Docker secret for the admin master key — making the controller deployable into the existing Swarm stack.

## Requirements

### AdminUser Model

- REQ-1: The system SHALL define an `AdminUser` Active Record model in the host application at `app/models/admin_user.rb` with the table name `admin_users`.
- REQ-2: The `AdminUser` model SHALL include `has_secure_password` for bcrypt password hashing via the `bcrypt` gem (~> 3.1).
- REQ-3: The `admin_users` table SHALL have the following columns: `id` (bigint primary key), `email` (string, NOT NULL), `password_digest` (string, NOT NULL), `provider` (string, nullable), `uid` (string, nullable), `failed_login_attempts` (integer, NOT NULL, default 0), `locked_until` (datetime, nullable), `last_login_at` (datetime, nullable), `last_login_ip` (string, nullable), `created_at` (datetime), `updated_at` (datetime).
- REQ-4: The system SHALL enforce a unique index on the `email` column.
- REQ-5: The system SHALL enforce a unique composite index on `[provider, uid]` where both values are non-null.
- REQ-6: The `AdminUser` model SHALL validate presence and uniqueness (case-insensitive) of `email`, and SHALL validate email format using `URI::MailTo::EMAIL_REGEXP`.
- REQ-7: The `AdminUser` model SHALL validate password length with a minimum of 12 characters on create, UNLESS the user is an SSO user (i.e., `provider` is present).
- REQ-8: The `AdminUser` model SHALL define a `sso_user?` instance method that returns `true` when `provider` is present, and `false` otherwise.

### AuthenticationPort Interface

- REQ-9: The system SHALL define an `AuthenticationPort` module at `app/domain/ports/authentication_port.rb` under the `Ports` namespace with three methods: `authenticate(request)` returning an `AdminUser` instance or `nil`, `provider_name` returning a `String`, and `sso?` returning a `Boolean`.
- REQ-10: Each method in `AuthenticationPort` SHALL raise `NotImplementedError` when called on the module directly, enforcing that adapters must provide implementations.

### LocalAuthAdapter

- REQ-11: The system SHALL define a `LocalAuthAdapter` class at `app/adapters/local_auth_adapter.rb` that includes `Ports::AuthenticationPort`.
- REQ-12: `LocalAuthAdapter#authenticate(request)` SHALL look up an `AdminUser` by `email` from `request.params[:email]`, call `authenticate(request.params[:password])` on the found user (using `has_secure_password`'s authenticate method), and return the user on success or `nil` on failure.
- REQ-13: `LocalAuthAdapter#authenticate` SHALL return `nil` when the found user is an SSO user (i.e., `sso_user?` returns true), preventing SSO users from logging in via the password form.
- REQ-14: `LocalAuthAdapter#provider_name` SHALL return the literal string `"local"`.
- REQ-15: `LocalAuthAdapter#sso?` SHALL return `false`.

### SamlAuthAdapter

- REQ-16: The system SHALL define a `SamlAuthAdapter` class at `app/adapters/saml_auth_adapter.rb` that includes `Ports::AuthenticationPort`.
- REQ-17: `SamlAuthAdapter#authenticate(request)` SHALL extract the OmniAuth auth hash from `request.env["omniauth.auth"]`, and SHALL return `nil` if the auth hash is absent.
- REQ-18: When the auth hash is present, `SamlAuthAdapter#authenticate` SHALL call `AdminUser.find_or_create_by!(provider: "saml", uid: auth_hash.uid)` and set `email` from `auth_hash.info.email` and `password` to `SecureRandom.hex(32)` (a random 64-character placeholder) on the creation block. On subsequent logins (user already exists), the adapter SHALL update `email` from `auth_hash.info.email` to reflect any changes in the IdP.
- REQ-19: `SamlAuthAdapter#provider_name` SHALL return the literal string `"saml"`.
- REQ-20: `SamlAuthAdapter#sso?` SHALL return `true`.

### OidcAuthAdapter

- REQ-21: The system SHALL define an `OidcAuthAdapter` class at `app/adapters/oidc_auth_adapter.rb` that includes `Ports::AuthenticationPort`.
- REQ-22: `OidcAuthAdapter#authenticate(request)` SHALL extract the OmniAuth auth hash from `request.env["omniauth.auth"]`, and SHALL return `nil` if the auth hash is absent.
- REQ-23: When the auth hash is present, `OidcAuthAdapter#authenticate` SHALL call `AdminUser.find_or_create_by!(provider: "oidc", uid: auth_hash.uid)` and set `email` from `auth_hash.info.email` and `password` to `SecureRandom.hex(32)` on the creation block. On subsequent logins (user already exists), the adapter SHALL update `email` from `auth_hash.info.email` to reflect any changes in the IdP.
- REQ-24: `OidcAuthAdapter#provider_name` SHALL return the literal string `"oidc"`.
- REQ-25: `OidcAuthAdapter#sso?` SHALL return `true`.

### JIT User Provisioning

- REQ-26: When an SSO adapter creates a new `AdminUser` via `find_or_create_by!`, the password field SHALL be set to `SecureRandom.hex(32)` — a cryptographically random 64-character string that satisfies `has_secure_password` validation but is never disclosed or usable for local login.
- REQ-27: JIT-provisioned SSO users SHALL NOT be able to authenticate via the local password form; `LocalAuthAdapter#authenticate` SHALL reject any user where `sso_user?` is `true` (per REQ-13).

### Strategy Selection Initializer

- REQ-28: The system SHALL define an initializer at `config/initializers/authentication.rb` that reads the `AUTH_STRATEGY` environment variable and instantiates the corresponding adapter, storing it in `Rails.application.config.auth_adapter`.
- REQ-29: When `AUTH_STRATEGY` is `"saml"`, the initializer SHALL instantiate `SamlAuthAdapter.new`.
- REQ-30: When `AUTH_STRATEGY` is `"oidc"`, the initializer SHALL instantiate `OidcAuthAdapter.new`.
- REQ-31: When `AUTH_STRATEGY` is `"local"`, absent, or any unrecognized value, the initializer SHALL instantiate `LocalAuthAdapter.new` as the default.

### OmniAuth Configuration Initializer

- REQ-32: The system SHALL define an initializer at `config/initializers/omniauth.rb` that conditionally configures OmniAuth middleware based on the `AUTH_STRATEGY` environment variable.
- REQ-33: When `AUTH_STRATEGY` is `"saml"`, the initializer SHALL configure the `omniauth-saml` provider (~> 2.2) with `idp_sso_target_url`, `idp_cert_fingerprint`, and `sp_entity_id` sourced from `Rails.application.credentials.saml`.
- REQ-34: When `AUTH_STRATEGY` is `"oidc"`, the initializer SHALL configure the `omniauth_openid_connect` provider (~> 0.8) with `name: :oidc`, `issuer`, and `client_options` (`identifier`, `secret`, `redirect_uri`) sourced from `Rails.application.credentials.oidc`. The `redirect_uri` SHALL be constructed as `"https://#{ENV.fetch("APP_DOMAIN")}/auth/oidc/callback"`.
- REQ-35: When `AUTH_STRATEGY` is `"local"`, the initializer SHALL NOT add any OmniAuth middleware to the Rack stack.
- REQ-36: SSO credentials SHALL be stored in Rails encrypted credentials under the keys `saml:` and `oidc:` respectively, decrypted at runtime using the `admin_master_key` Docker secret.

### SessionsController

- REQ-37: The system SHALL define a `SessionsController` at `app/controllers/sessions_controller.rb` with actions `new`, `create`, and `destroy`.
- REQ-38: The `new` and `create` actions SHALL skip the `require_authentication` before_action filter.
- REQ-39: The `create` action SHALL include rate limiting enforcement (via `LoginRateLimiter`) as a before_action.
- REQ-40: When the active adapter returns `sso? == true`, the `create` action SHALL redirect to `/auth/#{adapter.provider_name}` with `allow_other_host: true` to initiate the OmniAuth flow.
- REQ-41: When the active adapter returns `sso? == false` (local auth), the `create` action SHALL call `adapter.authenticate(request)` and, on success, SHALL set `session[:admin_user_id]` to the user's ID, update `failed_login_attempts` to 0, set `last_login_at` to `Time.current`, set `last_login_ip` to `request.remote_ip`, and redirect to `root_path`.
- REQ-42: On local auth failure, the `create` action SHALL increment `failed_login_attempts` on the target AdminUser (if found by email), set `flash.now[:alert]` to `"Invalid email or password"`, and render the `new` template with HTTP status `422` (Unprocessable Entity).
- REQ-43: The `destroy` action SHALL call `reset_session` and redirect to `new_session_path`.

### OmniauthCallbacksController

- REQ-44: The system SHALL define an `OmniauthCallbacksController` at `app/controllers/omniauth_callbacks_controller.rb` with actions `callback` and `failure`.
- REQ-45: The `callback` action SHALL skip `require_authentication`.
- REQ-46: The `callback` action SHALL call `Rails.application.config.auth_adapter.authenticate(request)` to find or create the AdminUser from the OmniAuth auth hash.
- REQ-47: On successful authentication, the `callback` action SHALL update `last_login_at` and `last_login_ip` on the user, set `session[:admin_user_id]`, and redirect to `root_path` with notice `"Signed in via #{adapter.provider_name.upcase}"`.
- REQ-48: On authentication failure (adapter returns nil), the `callback` action SHALL redirect to `new_session_path` with alert `"SSO authentication failed"`.
- REQ-49: The `failure` action SHALL redirect to `new_session_path` with alert `"Authentication failed: #{params[:message]}"`.

### ApplicationController Filters

- REQ-50: The `ApplicationController` SHALL define a `before_action :require_authentication` that redirects unauthenticated requests to `new_session_path`.
- REQ-51: The `require_authentication` filter SHALL look up the current user via `AdminUser.find_by(id: session[:admin_user_id])` and cache it in `@current_admin_user`.
- REQ-52: The `ApplicationController` SHALL expose a `current_admin_user` helper method available in views via `helper_method`.
- REQ-53: The `ApplicationController` SHALL define a `before_action :enforce_ip_allowlist` that runs after authentication.
- REQ-54: The `enforce_ip_allowlist` filter SHALL read allowed CIDR ranges from `Rails.application.config.admin_allowed_cidrs`.
- REQ-55: When `admin_allowed_cidrs` is empty or blank, the IP allowlist SHALL be disabled (all IPs permitted).
- REQ-56: When `admin_allowed_cidrs` is configured and the client IP (from `request.remote_ip`) does not match any configured CIDR, the system SHALL respond with HTTP `403 Forbidden` (via `head :forbidden`) with no response body.
- REQ-57: The `admin_allowed_cidrs` configuration SHALL be sourced from the `ADMIN_ALLOWED_CIDRS` environment variable, parsed as a comma-separated list of CIDR strings, with whitespace stripped and empty entries rejected.

### LoginRateLimiter

- REQ-58: The system SHALL define a `LoginRateLimiter` concern at `app/controllers/concerns/login_rate_limiter.rb` included in `SessionsController`.
- REQ-59: The rate limiter SHALL enforce a maximum of 5 login attempts per minute per client IP address, using `Rails.cache` with a key format of `"login_ip:#{request.remote_ip}"` and an expiry of 1 minute.
- REQ-60: The rate limiter SHALL enforce a maximum of 10 login attempts per hour per email address (case-insensitive), using `Rails.cache` with a key format of `"login_email:#{params[:email].downcase}"` and an expiry of 1 hour.
- REQ-61: When either rate limit is exceeded, the system SHALL respond with HTTP `429 Too Many Requests` (via `head :too_many_requests`) with no response body.
- REQ-62: The email-based rate limit check SHALL be skipped when `params[:email]` is blank.

### admin:create_user Rake Task

- REQ-63: The system SHALL define a rake task `admin:create_user` at `lib/tasks/admin.rake` that accepts two arguments: `email` and `password`.
- REQ-64: The rake task SHALL create an `AdminUser` with the provided email and password (using `password_confirmation` matching `password`), and SHALL print `"Created admin user: #{user.email}"` to stdout on success.
- REQ-65: The rake task SHALL raise an error (allowing Rails' default error display) if validation fails (e.g., password too short, email already taken).
- REQ-66: The rake task SHALL be invocable as `bin/rails admin:create_user[email@example.com,password123456]`.

### Login View

- REQ-67: The system SHALL define a login view at `app/views/sessions/new.html.erb` that renders a login form.
- REQ-68: The login form SHALL use Voidable components: `void-input` for email and password fields, `void-button` for the submit button, and `void-alert` for flash messages (`:alert` displayed as error type, `:notice` as success type).
- REQ-69: When `AUTH_STRATEGY` is `"saml"` or `"oidc"` (i.e., `Rails.application.config.auth_adapter.sso?` returns true), the login view SHALL display an SSO button (a `void-button` labeled with the provider name in uppercase, e.g., "Sign in with SAML") that submits the form to trigger the OmniAuth redirect.
- REQ-70: When `AUTH_STRATEGY` is `"local"`, the login view SHALL display the email field, password field, and a "Sign in" submit button without any SSO button.

### OmniAuth Routes

- REQ-71: The system SHALL configure routes so that `GET /auth/:provider/callback` and `POST /auth/:provider/callback` route to `OmniauthCallbacksController#callback`.
- REQ-72: The system SHALL configure a route so that `GET /auth/failure` routes to `OmniauthCallbacksController#failure`.

### Controller Dockerfile

- REQ-73: The system SHALL define a multi-stage Dockerfile for the controller.
- REQ-74: The Dockerfile base stage SHALL use `ruby:4.0.3-slim` as the base image.
- REQ-75: The Dockerfile SHALL install the following system packages in the base stage: `postgresql-client-17`, `libpq-dev`, and `curl`. Barman packages (`barman`, `barman-cli`) are NOT included in M2.
- REQ-76: The Dockerfile build stage SHALL install `build-essential`, `git`, and `pkg-config`, copy the Gemfile, Gemfile.lock, and `engines/` directory, run `bundle install`, copy the remaining application code, run `bootsnap precompile`, and run `assets:precompile` with `SECRET_KEY_BASE_DUMMY=1`.
- REQ-77: The Dockerfile runtime stage SHALL copy the bundle path and application from the build stage, create a non-root `rails` user with UID/GID 1000, set `USER 1000:1000`, define the entrypoint as `/rails/bin/docker-entrypoint`, expose port 3000, and set the default CMD to `["./bin/rails", "server", "-b", "0.0.0.0", "-p", "3000"]`.
- REQ-78: The Dockerfile SHALL set environment variables `RAILS_ENV=production`, `BUNDLE_DEPLOYMENT=1`, `BUNDLE_PATH=/usr/local/bundle`, and `BUNDLE_WITHOUT=development:test` in the base stage.

### Controller Service in docker-stack.yml

- REQ-79: The system SHALL define an `admin` service in `docker-stack.yml` using the image `harbour-master:latest`.
- REQ-80: The `admin` service SHALL set environment variables: `RAILS_ENV=production`, `DATABASE_URL=postgres://docker_deployment:${POSTGRES_PASSWORD}@db:5432/harbour_master_production`, `RAILS_LOG_TO_STDOUT=1`, `ADMIN_ALLOWED_CIDRS=${ADMIN_ALLOWED_CIDRS:-}`, and `AUTH_STRATEGY=${AUTH_STRATEGY:-local}`.
- REQ-81: The `admin` service SHALL reference the `admin_master_key` Docker secret.
- REQ-82: The `admin` service SHALL mount the Docker socket as a volume: `/var/run/docker.sock:/var/run/docker.sock`.
- REQ-83: The `admin` service SHALL connect to both `traefik_public` and `internal` overlay networks.
- REQ-84: The `admin` service SHALL be constrained to manager nodes via `deploy.placement.constraints: ["node.role == manager"]`.
- REQ-85: The `admin` service SHALL run exactly 1 replica.
- REQ-86: The `admin` service SHALL configure `deploy.update_config` with `parallelism: 1` and `order: start-first`.
- REQ-87: The `admin` service SHALL define Traefik deploy labels: `traefik.enable=true`, `traefik.http.services.admin.loadbalancer.server.port=3000`, `traefik.http.routers.admin.rule=Host(\`admin.${APP_DOMAIN}\`)`, `traefik.http.routers.admin.entrypoints=websecure`, `traefik.http.routers.admin.tls=true`, `traefik.http.routers.admin.service=admin`.
- REQ-88: The `admin` service SHALL define a healthcheck: `test: ["CMD", "curl", "-f", "http://localhost:3000/up"]`, `interval: 30s`, `timeout: 5s`, `retries: 3`, `start_period: 40s`.

### Database Initialization Script

- REQ-89: The system SHALL provide a script at `scripts/init-admin-db.sql` that creates the `harbour_master_production` database and grants all privileges to the `docker_deployment` user.
- REQ-90: The SQL script SHALL contain exactly: `CREATE DATABASE harbour_master_production;` followed by `GRANT ALL PRIVILEGES ON DATABASE harbour_master_production TO docker_deployment;`.
- REQ-91: The `db` service in `docker-stack.yml` SHALL mount this script as `/docker-entrypoint-initdb.d/20-admin-db.sql:ro` so PostgreSQL executes it on first boot.

### admin_master_key Docker Secret

- REQ-92: The system SHALL declare `admin_master_key` as an external Docker secret in the `secrets` section of `docker-stack.yml`.
- REQ-93: The controller entrypoint script (`bin/docker-entrypoint`) SHALL read `/run/secrets/admin_master_key` and export it as `RAILS_MASTER_KEY` before starting the Rails server.

### Controller Docker Entrypoint

- REQ-94: The system SHALL provide an entrypoint script at `bin/docker-entrypoint` that: (1) reads the Docker secret from `/run/secrets/admin_master_key` and exports it as `RAILS_MASTER_KEY`, (2) waits for the database to become ready using `pg_isready` with a timeout of up to 30 seconds, (3) runs `bin/rails db:prepare` to apply pending migrations, and (4) executes the CMD.

### API Token Model

- REQ-95: The system SHALL define an `ApiToken` Active Record model at `controller/app/models/api_token.rb` with the table name `api_tokens`.
- REQ-96: The `api_tokens` table SHALL have the following columns: `id` (bigint primary key), `admin_user_id` (bigint, NOT NULL, foreign key), `token_digest` (string, NOT NULL), `name` (string, NOT NULL), `expires_at` (datetime, nullable — null means non-expiring), `last_used_at` (datetime, nullable), `last_used_ip` (string, nullable), `created_at` (datetime), `updated_at` (datetime).
- REQ-97: The system SHALL store only the SHA-256 digest of the token in `token_digest`; the plaintext token SHALL be returned exactly once at creation time and never stored or retrievable.
- REQ-98: The `ApiToken` model SHALL define an `expired?` method that returns `true` when `expires_at` is present and in the past, `false` otherwise (including when `expires_at` is nil).
- REQ-99: The `ApiToken` model SHALL define a class method `authenticate(plaintext_token)` that computes the SHA-256 digest, finds the matching token, verifies it is not expired, updates `last_used_at` and `last_used_ip`, and returns the associated `AdminUser` or `nil`.
- REQ-100: The system SHALL enforce a unique index on `token_digest`.

### Token Issuance Endpoint

- REQ-101: The system SHALL define an `ApiTokensController` at `controller/app/controllers/api_tokens_controller.rb` with actions `create` and `destroy`.
- REQ-102: The `create` action SHALL require an authenticated session (session-based auth), accept parameters `name` (required) and `expires_at` (optional), generate a cryptographically random token via `SecureRandom.hex(32)`, store its SHA-256 digest, and return JSON `{ token: "<plaintext>", name: "<name>", expires_at: "<iso8601 or null>" }` with HTTP 201.
- REQ-103: The `destroy` action SHALL require an authenticated session, find the token by ID belonging to the current user, delete it, and return HTTP 204.
- REQ-104: The plaintext token SHALL be returned only in the `create` response; no endpoint SHALL ever return it again.

### Bearer Authentication for API Requests

- REQ-105: The `ApplicationController` SHALL support bearer token authentication as an alternative to session authentication. When a request includes an `Authorization: Bearer <token>` header, the system SHALL authenticate via `ApiToken.authenticate(token)` instead of checking `session[:admin_user_id]`.
- REQ-106: Bearer authentication SHALL take precedence when the `Authorization` header is present; session authentication SHALL be used as fallback when no `Authorization` header is present.
- REQ-107: When bearer authentication fails (invalid token, expired token), the system SHALL respond with HTTP 401 Unauthorized with JSON body `{ error: "Invalid or expired token" }`.
- REQ-108: The IP allowlist (REQ-53–57) SHALL apply equally to bearer-authenticated requests.

### CLI Authentication Commands (Go)

- REQ-109: The CLI SHALL provide an `hm auth login` command that authenticates the operator and stores the resulting API token locally.
- REQ-110: For local auth (`AUTH_STRATEGY=local`), `hm auth login` SHALL prompt for email and password on stdin, POST them to the controller's session creation endpoint, then request a token from the token issuance endpoint, and store the token locally.
- REQ-111: For SSO auth (`AUTH_STRATEGY=saml` or `AUTH_STRATEGY=oidc`), `hm auth login` SHALL open the operator's default browser to the controller's login URL with a callback parameter, start a temporary local HTTP server to receive the token callback, and store the received token locally.
- REQ-112: The CLI SHALL store credentials in `$XDG_CONFIG_HOME/hm/credentials.yaml` (or `$HOME/.config/hm/credentials.yaml` when `XDG_CONFIG_HOME` is unset) with format: `token: <plaintext>`, `user: <email>`, `controller_url: <url>`.
- REQ-113: The credentials file SHALL have file mode `0600` (owner read/write only).
- REQ-114: The CLI SHALL provide an `hm auth logout` command that revokes the stored token by calling the controller's token destroy endpoint, then deletes the local credentials file.
- REQ-115: The CLI SHALL provide an `hm auth whoami` command that reads the local credentials file and prints the stored user email and token name to stdout. If no credentials file exists, it SHALL print "Not authenticated" to stderr and exit with code 1.
- REQ-116: All CLI commands that communicate with the controller (M3 onward: `hm status`, `hm services`, etc.) SHALL read the stored token from the credentials file and include it as `Authorization: Bearer <token>` in requests to the controller.
- REQ-117: When a CLI command receives HTTP 401 from the controller, it SHALL print "Authentication required. Run `hm auth login` first." to stderr and exit with code 1.

## Scenarios

### REQ-1, REQ-2, REQ-3: AdminUser model creation

#### Scenario: AdminUser model has correct schema
- GIVEN the database migrations have been applied
- WHEN inspecting the `admin_users` table schema
- THEN the table SHALL contain columns: `id` (bigint), `email` (string NOT NULL), `password_digest` (string NOT NULL), `provider` (string nullable), `uid` (string nullable), `failed_login_attempts` (integer NOT NULL default 0), `locked_until` (datetime nullable), `last_login_at` (datetime nullable), `last_login_ip` (string nullable), `created_at` (datetime), `updated_at` (datetime)
- AND a unique index SHALL exist on `email`
- AND a unique index SHALL exist on `[provider, uid]`

#### Scenario: AdminUser password is hashed
- GIVEN an AdminUser is created with email `admin@example.com` and password `securepassword1`
- WHEN the record is saved to the database
- THEN `password_digest` SHALL contain a bcrypt hash (starting with `$2a$`)
- AND the plaintext password SHALL NOT be stored in any column

### REQ-6, REQ-7: AdminUser validations

#### Scenario: Email validation rejects invalid format
- GIVEN an AdminUser with email `not-an-email`
- WHEN validation runs
- THEN the record SHALL be invalid with an error on the `email` attribute

#### Scenario: Password minimum length enforced for local users
- GIVEN an AdminUser with `provider` nil and password `short` (5 characters)
- WHEN validation runs on create
- THEN the record SHALL be invalid with an error on `password` indicating minimum length of 12

#### Scenario: Password validation skipped for SSO users
- GIVEN an AdminUser with `provider: "saml"` and password `SecureRandom.hex(32)`
- WHEN validation runs on create
- THEN the record SHALL be valid regardless of the random password meeting human-readable criteria

### REQ-11 through REQ-15: LocalAuthAdapter

#### Scenario: Successful local authentication
- GIVEN an AdminUser exists with email `admin@example.com`, password `correctpassword`, and `provider` nil
- AND the request contains `params[:email] = "admin@example.com"` and `params[:password] = "correctpassword"`
- WHEN `LocalAuthAdapter.new.authenticate(request)` is called
- THEN the method SHALL return the AdminUser instance

#### Scenario: Failed local authentication with wrong password
- GIVEN an AdminUser exists with email `admin@example.com`
- AND the request contains `params[:email] = "admin@example.com"` and `params[:password] = "wrongpassword"`
- WHEN `LocalAuthAdapter.new.authenticate(request)` is called
- THEN the method SHALL return `nil`

#### Scenario: SSO user cannot authenticate via local adapter
- GIVEN an AdminUser exists with email `sso@example.com`, `provider: "saml"`, `uid: "12345"`
- AND the request contains `params[:email] = "sso@example.com"` and `params[:password]` matching the stored hash
- WHEN `LocalAuthAdapter.new.authenticate(request)` is called
- THEN the method SHALL return `nil`

### REQ-16 through REQ-20: SamlAuthAdapter

#### Scenario: SAML authentication with new user (JIT provisioning)
- GIVEN no AdminUser exists with `provider: "saml"` and `uid: "saml-user-123"`
- AND the request contains `env["omniauth.auth"]` with `uid: "saml-user-123"` and `info.email: "new@example.com"`
- WHEN `SamlAuthAdapter.new.authenticate(request)` is called
- THEN the method SHALL create a new AdminUser with `provider: "saml"`, `uid: "saml-user-123"`, `email: "new@example.com"`, and a random 64-character password
- AND SHALL return the newly created AdminUser instance

#### Scenario: SAML authentication with existing user (email updated)
- GIVEN an AdminUser exists with `provider: "saml"`, `uid: "saml-user-123"`, and `email: "old@example.com"`
- AND the request contains `env["omniauth.auth"]` with `uid: "saml-user-123"` and `info.email: "new@example.com"`
- WHEN `SamlAuthAdapter.new.authenticate(request)` is called
- THEN the method SHALL return the existing AdminUser without creating a new record
- AND the AdminUser's `email` SHALL be updated to `"new@example.com"`

#### Scenario: SAML authentication without auth hash
- GIVEN the request does NOT contain `env["omniauth.auth"]`
- WHEN `SamlAuthAdapter.new.authenticate(request)` is called
- THEN the method SHALL return `nil`

### REQ-21 through REQ-25: OidcAuthAdapter

#### Scenario: OIDC authentication with new user (JIT provisioning)
- GIVEN no AdminUser exists with `provider: "oidc"` and `uid: "oidc-user-456"`
- AND the request contains `env["omniauth.auth"]` with `uid: "oidc-user-456"` and `info.email: "oidcuser@example.com"`
- WHEN `OidcAuthAdapter.new.authenticate(request)` is called
- THEN the method SHALL create a new AdminUser with `provider: "oidc"`, `uid: "oidc-user-456"`, `email: "oidcuser@example.com"`, and a random 64-character password
- AND SHALL return the newly created AdminUser instance

### REQ-28 through REQ-31: Strategy selection

#### Scenario: AUTH_STRATEGY=saml selects SamlAuthAdapter
- GIVEN `ENV["AUTH_STRATEGY"] = "saml"`
- WHEN the Rails application boots and initializers run
- THEN `Rails.application.config.auth_adapter` SHALL be an instance of `SamlAuthAdapter`

#### Scenario: AUTH_STRATEGY=oidc selects OidcAuthAdapter
- GIVEN `ENV["AUTH_STRATEGY"] = "oidc"`
- WHEN the Rails application boots and initializers run
- THEN `Rails.application.config.auth_adapter` SHALL be an instance of `OidcAuthAdapter`

#### Scenario: AUTH_STRATEGY unset defaults to LocalAuthAdapter
- GIVEN `ENV["AUTH_STRATEGY"]` is not set
- WHEN the Rails application boots and initializers run
- THEN `Rails.application.config.auth_adapter` SHALL be an instance of `LocalAuthAdapter`

#### Scenario: AUTH_STRATEGY=unknown defaults to LocalAuthAdapter
- GIVEN `ENV["AUTH_STRATEGY"] = "unknown_value"`
- WHEN the Rails application boots and initializers run
- THEN `Rails.application.config.auth_adapter` SHALL be an instance of `LocalAuthAdapter`

### REQ-37 through REQ-43: SessionsController

#### Scenario: Successful local login
- GIVEN an AdminUser exists with email `admin@example.com` and password `securepassword1`
- AND `AUTH_STRATEGY=local`
- WHEN a POST request is made to the sessions create path with `email: "admin@example.com"` and `password: "securepassword1"`
- THEN the response SHALL redirect to `root_path`
- AND `session[:admin_user_id]` SHALL equal the user's ID
- AND the user's `failed_login_attempts` SHALL be reset to 0
- AND the user's `last_login_at` SHALL be updated to the current time
- AND the user's `last_login_ip` SHALL be updated to the request IP

#### Scenario: Failed local login
- GIVEN an AdminUser exists with email `admin@example.com`
- AND `AUTH_STRATEGY=local`
- WHEN a POST request is made with `email: "admin@example.com"` and `password: "wrong"`
- THEN the response SHALL render the `new` template with HTTP status 422
- AND `flash.now[:alert]` SHALL equal `"Invalid email or password"`
- AND the user's `failed_login_attempts` SHALL be incremented by 1

#### Scenario: SSO strategy redirects to provider
- GIVEN `AUTH_STRATEGY=saml`
- WHEN a POST request is made to the sessions create path
- THEN the response SHALL redirect to `/auth/saml`

#### Scenario: Logout
- GIVEN an authenticated session exists
- WHEN a DELETE request is made to the sessions destroy path
- THEN the session SHALL be reset (all session data cleared)
- AND the response SHALL redirect to `new_session_path`

### REQ-44 through REQ-49: OmniauthCallbacksController

#### Scenario: Successful SSO callback
- GIVEN `AUTH_STRATEGY=saml`
- AND the OmniAuth auth hash is present in `request.env["omniauth.auth"]` with valid user data
- WHEN a GET request is made to `/auth/saml/callback`
- THEN the response SHALL redirect to `root_path`
- AND `session[:admin_user_id]` SHALL be set to the authenticated user's ID
- AND the flash notice SHALL equal `"Signed in via SAML"`

#### Scenario: Failed SSO callback
- GIVEN `AUTH_STRATEGY=oidc`
- AND `request.env["omniauth.auth"]` is nil (authentication failed upstream)
- WHEN a GET request is made to `/auth/oidc/callback`
- THEN the response SHALL redirect to `new_session_path`
- AND the flash alert SHALL equal `"SSO authentication failed"`

#### Scenario: OmniAuth failure handler
- GIVEN an OmniAuth failure occurs with message `"invalid_credentials"`
- WHEN a GET request is made to `/auth/failure?message=invalid_credentials`
- THEN the response SHALL redirect to `new_session_path`
- AND the flash alert SHALL equal `"Authentication failed: invalid_credentials"`

### REQ-50 through REQ-52: require_authentication filter

#### Scenario: Unauthenticated request redirected to login
- GIVEN no session exists (session[:admin_user_id] is nil)
- WHEN a GET request is made to any protected path (e.g., `root_path`)
- THEN the response SHALL redirect to `new_session_path` with HTTP status 302

#### Scenario: Authenticated request proceeds
- GIVEN a valid session exists with `session[:admin_user_id]` pointing to an existing AdminUser
- WHEN a GET request is made to a protected path
- THEN the response SHALL proceed normally (HTTP 200)
- AND `current_admin_user` SHALL return the AdminUser instance

### REQ-53 through REQ-57: IP allowlisting

#### Scenario: IP allowlist disabled when not configured
- GIVEN `ADMIN_ALLOWED_CIDRS` is empty or unset
- AND the user is authenticated
- WHEN a request arrives from any IP address
- THEN the request SHALL proceed normally (not blocked)

#### Scenario: Request from allowed IP proceeds
- GIVEN `ADMIN_ALLOWED_CIDRS=10.0.0.0/8,192.168.1.0/24`
- AND the user is authenticated
- WHEN a request arrives from IP `10.5.3.1`
- THEN the request SHALL proceed normally

#### Scenario: Request from disallowed IP is rejected
- GIVEN `ADMIN_ALLOWED_CIDRS=10.0.0.0/8`
- AND the user is authenticated
- WHEN a request arrives from IP `203.0.113.50`
- THEN the response SHALL be HTTP 403 Forbidden
- AND the response body SHALL be empty

### REQ-58 through REQ-62: LoginRateLimiter

#### Scenario: IP rate limit exceeded
- GIVEN 5 POST requests to the login path have been made from IP `10.0.0.1` within the last 60 seconds
- WHEN a 6th POST request arrives from IP `10.0.0.1`
- THEN the response SHALL be HTTP 429 Too Many Requests
- AND the response body SHALL be empty

#### Scenario: IP rate limit not exceeded
- GIVEN 4 POST requests to the login path have been made from IP `10.0.0.1` within the last 60 seconds
- WHEN a 5th POST request arrives from IP `10.0.0.1`
- THEN the request SHALL proceed to authentication logic (not rate limited)

#### Scenario: Email rate limit exceeded
- GIVEN 10 POST requests with `email: "victim@example.com"` have been made within the last hour (from any IPs)
- WHEN an 11th POST request arrives with `email: "victim@example.com"`
- THEN the response SHALL be HTTP 429 Too Many Requests

#### Scenario: Email rate limit skipped when email blank
- GIVEN `params[:email]` is blank
- WHEN the rate limiter checks email rate
- THEN the email-based rate limit check SHALL be skipped (only IP rate limit applies)

### REQ-63 through REQ-66: admin:create_user rake task

#### Scenario: Create admin user successfully
- GIVEN no AdminUser with email `new@example.com` exists
- WHEN the operator runs `bin/rails admin:create_user[new@example.com,securepassword1]`
- THEN an AdminUser SHALL be created with email `new@example.com` and a bcrypt-hashed password
- AND stdout SHALL contain `"Created admin user: new@example.com"`

#### Scenario: Create admin user with validation failure
- GIVEN an AdminUser with email `existing@example.com` already exists
- WHEN the operator runs `bin/rails admin:create_user[existing@example.com,password123456]`
- THEN the task SHALL raise an error indicating the email has already been taken

### REQ-67 through REQ-70: Login view

#### Scenario: Local auth login form
- GIVEN `AUTH_STRATEGY=local`
- WHEN a user visits the login page
- THEN the page SHALL render a `void-input` for email, a `void-input` for password (with type password), and a `void-button` with text "Sign in"
- AND no SSO button SHALL be displayed

#### Scenario: SSO login form shows provider button
- GIVEN `AUTH_STRATEGY=saml`
- WHEN a user visits the login page
- THEN the page SHALL render a `void-button` labeled "Sign in with SAML"
- AND the form SHALL submit to trigger the OmniAuth redirect

#### Scenario: Flash alert displayed
- GIVEN a flash alert message `"Invalid email or password"` is set
- WHEN the login page renders
- THEN the page SHALL display a `void-alert` component with type `"error"` containing the message

### REQ-73 through REQ-78: Controller Dockerfile

#### Scenario: Multi-stage build produces minimal image
- GIVEN the Dockerfile is built
- WHEN the runtime stage is inspected
- THEN it SHALL be based on `ruby:4.0.3-slim`
- AND it SHALL contain `postgresql-client-17`, `libpq-dev`, and `curl`
- AND it SHALL NOT contain `build-essential`, `git`, or `pkg-config`
- AND the running process SHALL execute as UID 1000 (non-root)
- AND port 3000 SHALL be exposed

### REQ-79 through REQ-88: Admin service in docker-stack.yml

#### Scenario: Admin service is routable via Traefik
- GIVEN the Docker stack is deployed with `APP_DOMAIN=example.internal`
- WHEN an HTTPS request is made to `admin.example.internal`
- THEN Traefik SHALL route the request to the controller on port 3000

#### Scenario: Controller health check
- GIVEN the controller is running
- WHEN Docker executes the health check
- THEN it SHALL curl `http://localhost:3000/up`
- AND the service SHALL be marked healthy when the endpoint returns HTTP 200

### REQ-89 through REQ-91: Database initialization

#### Scenario: Database created on first PostgreSQL boot
- GIVEN the PostgreSQL container starts for the first time with no existing data
- WHEN the init scripts in `/docker-entrypoint-initdb.d/` execute
- THEN the `harbour_master_production` database SHALL be created
- AND the `docker_deployment` user SHALL have all privileges on that database

### REQ-92, REQ-93, REQ-94: Admin master key and entrypoint

#### Scenario: Entrypoint reads master key from secret
- GIVEN the Docker secret `admin_master_key` is mounted at `/run/secrets/admin_master_key`
- WHEN the controller container starts
- THEN the entrypoint script SHALL export `RAILS_MASTER_KEY` with the contents of the secret file
- AND Rails SHALL be able to decrypt `config/credentials.yml.enc`

#### Scenario: Entrypoint waits for database
- GIVEN the PostgreSQL service is still starting
- WHEN the controller container starts
- THEN the entrypoint SHALL poll `pg_isready` until the database responds (up to 30 seconds)
- AND once ready, the entrypoint SHALL run `bin/rails db:prepare`
- AND then execute the CMD (`./bin/rails server -b 0.0.0.0 -p 3000`)

### REQ-95 through REQ-100: ApiToken model

#### Scenario: Token created with expiry
- GIVEN an authenticated admin user
- WHEN a token is created with `name: "ci-deploy"` and `expires_at: "2026-06-01T00:00:00Z"`
- THEN the `api_tokens` table SHALL contain a record with the SHA-256 digest of the plaintext token
- AND `expired?` SHALL return `false` before the expiry date
- AND `expired?` SHALL return `true` after the expiry date

#### Scenario: Non-expiring token
- GIVEN an authenticated admin user
- WHEN a token is created with `name: "automation"` and `expires_at: nil`
- THEN `expired?` SHALL return `false` regardless of the current time

#### Scenario: Token authentication
- GIVEN a valid, non-expired API token exists
- WHEN `ApiToken.authenticate(plaintext_token)` is called with the correct plaintext
- THEN it SHALL return the associated AdminUser
- AND `last_used_at` SHALL be updated to the current time

#### Scenario: Expired token rejected
- GIVEN an API token exists with `expires_at` in the past
- WHEN `ApiToken.authenticate(plaintext_token)` is called
- THEN it SHALL return `nil`

### REQ-101 through REQ-104: Token issuance

#### Scenario: Create token via API
- GIVEN an authenticated session for admin user `ops@example.com`
- WHEN a POST request is made to the token creation endpoint with `name: "deploy-key"`
- THEN the response SHALL be HTTP 201
- AND the response body SHALL contain `token` (64-character hex string), `name`, and `expires_at`
- AND the plaintext token SHALL NOT be retrievable from any subsequent request

#### Scenario: Revoke token
- GIVEN an authenticated session and an existing token belonging to the current user
- WHEN a DELETE request is made to the token destroy endpoint
- THEN the response SHALL be HTTP 204
- AND subsequent bearer auth with that token SHALL return 401

### REQ-105 through REQ-108: Bearer authentication

#### Scenario: Valid bearer token authenticates
- GIVEN a valid, non-expired API token for user `ops@example.com`
- WHEN a request is made with header `Authorization: Bearer <token>`
- THEN the request SHALL proceed as authenticated
- AND `current_admin_user` SHALL return the token's associated AdminUser

#### Scenario: Expired bearer token rejected
- GIVEN an expired API token
- WHEN a request is made with header `Authorization: Bearer <token>`
- THEN the response SHALL be HTTP 401
- AND the body SHALL be `{ "error": "Invalid or expired token" }`

#### Scenario: Missing token falls back to session
- GIVEN no `Authorization` header is present
- AND a valid session exists
- WHEN a request is made
- THEN session-based authentication SHALL be used

### REQ-109 through REQ-117: CLI authentication

#### Scenario: hm auth login (local)
- GIVEN `AUTH_STRATEGY=local` and the controller is running
- WHEN the operator runs `hm auth login` and provides valid credentials
- THEN a token SHALL be created on the controller
- AND the credentials file SHALL be written to `$XDG_CONFIG_HOME/hm/credentials.yaml` with mode 0600

#### Scenario: hm auth logout
- GIVEN a valid credentials file exists
- WHEN the operator runs `hm auth logout`
- THEN the token SHALL be revoked on the controller
- AND the credentials file SHALL be deleted

#### Scenario: hm auth whoami
- GIVEN a credentials file exists with `user: ops@example.com`
- WHEN the operator runs `hm auth whoami`
- THEN stdout SHALL contain `ops@example.com`

#### Scenario: No credentials file
- GIVEN no credentials file exists
- WHEN the operator runs `hm auth whoami`
- THEN stderr SHALL contain "Not authenticated"
- AND the exit code SHALL be 1

## Architecture Constraints

### Layer Placement

| Component | Layer | Location |
|-----------|-------|----------|
| `AdminUser` | Persistence (outbound adapter) | `app/models/admin_user.rb` |
| `AuthenticationPort` | Domain (port interface) | `app/domain/ports/authentication_port.rb` |
| `LocalAuthAdapter` | Infrastructure (outbound adapter) | `app/adapters/local_auth_adapter.rb` |
| `SamlAuthAdapter` | Infrastructure (outbound adapter) | `app/adapters/saml_auth_adapter.rb` |
| `OidcAuthAdapter` | Infrastructure (outbound adapter) | `app/adapters/oidc_auth_adapter.rb` |
| `SessionsController` | Infrastructure (inbound adapter) | `app/controllers/sessions_controller.rb` |
| `OmniauthCallbacksController` | Infrastructure (inbound adapter) | `app/controllers/omniauth_callbacks_controller.rb` |
| `ApplicationController` | Infrastructure (inbound adapter) | `app/controllers/application_controller.rb` |
| `LoginRateLimiter` | Infrastructure (inbound adapter concern) | `app/controllers/concerns/login_rate_limiter.rb` |
| Login view | Infrastructure (inbound adapter) | `app/views/sessions/new.html.erb` |
| Authentication initializer | Configuration | `config/initializers/authentication.rb` |
| OmniAuth initializer | Configuration | `config/initializers/omniauth.rb` |
| `ApiToken` | Persistence (outbound adapter) | `controller/app/models/api_token.rb` |
| `ApiTokensController` | Infrastructure (inbound adapter) | `controller/app/controllers/api_tokens_controller.rb` |

### Dependency Rules

- Controllers (inbound adapters) SHALL call adapters only through `Rails.application.config.auth_adapter`, never instantiating adapters directly.
- The `AuthenticationPort` module SHALL have no dependencies on Rails, Active Record, or any gem.
- Adapters SHALL depend on the port interface (include `Ports::AuthenticationPort`) and MAY depend on Active Record (`AdminUser`) and external gems (`omniauth`).
- The `AdminUser` model is a persistence adapter; domain logic (port selection, strategy routing) SHALL NOT reside in the model.

### Gem Dependencies

| Gem | Version | Purpose |
|-----|---------|---------|
| `bcrypt` | ~> 3.1 | Password hashing (has_secure_password) |
| `omniauth` | ~> 2.1 | Multi-strategy authentication framework |
| `omniauth-saml` | ~> 2.2 | SAML 2.0 strategy |
| `omniauth_openid_connect` | ~> 0.8 | OpenID Connect strategy |
| `omniauth-rails_csrf_protection` | ~> 2.0 | CSRF protection for OmniAuth POST routes |

### Security Constraints

- The system SHALL use database-backed sessions (Active Record session store) — not cookie-only sessions — so sessions can be invalidated server-side.
- The system SHALL support bearer token authentication for CLI access. Tokens are issued via session-authenticated endpoints only — there is no direct username/password-to-token exchange without first establishing a session.
- SSO credentials (IdP URLs, client secrets, cert fingerprints) SHALL be stored exclusively in Rails encrypted credentials, never in environment variables or plaintext files.
- The random password assigned to JIT-provisioned SSO users SHALL be generated with `SecureRandom.hex(32)` (cryptographically secure) and SHALL never be disclosed to the user or logged.
- API tokens SHALL be stored as SHA-256 digests only; plaintext tokens are returned once at creation and never persisted.
- The credentials file at `$XDG_CONFIG_HOME/hm/credentials.yaml` SHALL have file mode `0600`.
- Non-expiring tokens are permitted but SHOULD be documented as a security trade-off in the CLI help text.
