---
type: plan
step: "2"
title: "M2 Authentication"
status: pending
assessment_status: passed
provenance:
  source: roadmap
  roadmap_step: "2"
dates:
  created: "2026-05-03"
  approved: null
  completed: null
related_plans: ["m1-cli-bootstrap"]
---

# M2 Authentication — Tasks

Implementation breakdown for the `authentication` capability (117 REQs). Tasks are organized into four sub-plans that each deliver testable functionality independently:

- **Plan A (Tasks 1-5):** Domain + Infrastructure layer — Model, port, adapters, initializers, session store
- **Plan B (Tasks 6-10):** Web layer — Controllers, views, routes, rate limiting, application filters
- **Plan C (Tasks 11-15):** Deployment layer — Dockerfile, docker-stack.yml, entrypoint, DB init, rake task
- **Plan D (Tasks 16-21):** API tokens + CLI auth — ApiToken model, bearer auth, token endpoints, `hm auth` commands

All build/test commands use `mise`. TDD flow: write failing test, verify fail, implement, verify pass, commit.

> **Working directory:** `controller/` (the HarbourMaster controller). Deployment artifacts (docker-stack.yml, init-admin-db.sql) live in `example-app/`.

---

## Prerequisites

Before Task 1 begins, the following must exist:

1. **Rails application scaffold** in `controller/`:
   - Gemfile includes `rspec-rails` in test/development group
   - RSpec configured (`rails generate rspec:install` completed)
   - `voidable-hotwire` gem included in Gemfile
   - Basic `config/database.yml` with test/development entries
   - `.ruby-version` matching 4.0.3

2. **M1 complete** (CLI bootstrap, docker-stack.yml with db service, Traefik, networks)

---

## Plan A: Domain + Infrastructure Layer

### Task 1: AdminUser Model and Migration

**Satisfies:** REQ-1, REQ-2, REQ-3, REQ-4, REQ-5, REQ-6, REQ-7, REQ-8

**Depends on:** Rails app scaffold (completed in project setup)

**Files:**
- Create: `app/models/admin_user.rb`
- Create: `db/migrate/YYYYMMDDHHMMSS_create_admin_users.rb`
- Modify: `Gemfile` (add `bcrypt`)
- Create: `spec/models/admin_user_spec.rb`

**Steps:**

1. Add `bcrypt` (~> 3.1) to Gemfile, run `bundle install`.

2. Write failing model spec (`spec/models/admin_user_spec.rb`):
   - Test schema: all columns exist with correct types and constraints
   - Test unique index on `email`
   - Test unique composite index on `[provider, uid]`
   - Test `has_secure_password` — password_digest populated with bcrypt hash
   - Test email validation: presence, uniqueness (case-insensitive), format (URI::MailTo::EMAIL_REGEXP)
   - Test password length validation: minimum 12 on create for local users
   - Test password validation skipped when `provider` present (SSO users)
   - Test `sso_user?` returns true when provider present, false otherwise

3. Run spec — verify RED (model and migration don't exist).

4. Generate migration:
   ```ruby
   class CreateAdminUsers < ActiveRecord::Migration[8.1]
     def change
       create_table :admin_users do |t|
         t.string :email, null: false
         t.string :password_digest, null: false
         t.string :provider
         t.string :uid
         t.integer :failed_login_attempts, null: false, default: 0
         t.datetime :locked_until
         t.datetime :last_login_at
         t.string :last_login_ip
         t.timestamps
       end
       add_index :admin_users, :email, unique: true
       add_index :admin_users, [:provider, :uid], unique: true,
                 where: "provider IS NOT NULL AND uid IS NOT NULL"
     end
   end
   ```

5. Create model:
   ```ruby
   class AdminUser < ApplicationRecord
     has_secure_password

     validates :email, presence: true,
               uniqueness: { case_sensitive: false },
               format: { with: URI::MailTo::EMAIL_REGEXP }
     validates :password, length: { minimum: 12 }, on: :create, unless: :sso_user?

     def sso_user?
       provider.present?
     end
   end
   ```

6. Run `bin/rails db:migrate`.

7. Run spec — verify GREEN.

8. Commit: "Add AdminUser model with has_secure_password and SSO columns"

---

### Task 2: AuthenticationPort Interface

**Satisfies:** REQ-9, REQ-10

**Depends on:** none

**Files:**
- Create: `app/domain/ports/authentication_port.rb`
- Create: `spec/domain/ports/authentication_port_spec.rb`
- Create: `spec/support/shared_examples/authentication_port.rb`

**Steps:**

1. Write port spec that verifies each method raises `NotImplementedError` when called on the module directly:
   ```ruby
   RSpec.describe Ports::AuthenticationPort do
     let(:dummy_class) { Class.new { include Ports::AuthenticationPort } }
     subject { dummy_class.new }

     it "raises NotImplementedError for authenticate" do
       expect { subject.authenticate(double) }.to raise_error(NotImplementedError)
     end

     it "raises NotImplementedError for provider_name" do
       expect { subject.provider_name }.to raise_error(NotImplementedError)
     end

     it "raises NotImplementedError for sso?" do
       expect { subject.sso? }.to raise_error(NotImplementedError)
     end
   end
   ```

2. Write shared examples for adapter compliance:
   ```ruby
   RSpec.shared_examples "an AuthenticationPort adapter" do
     it { is_expected.to respond_to(:authenticate).with(1).argument }
     it { is_expected.to respond_to(:provider_name).with(0).arguments }
     it { is_expected.to respond_to(:sso?).with(0).arguments }

     describe "#provider_name" do
       it "returns a String" do
         expect(subject.provider_name).to be_a(String)
       end
     end

     describe "#sso?" do
       it "returns a Boolean" do
         expect(subject.sso?).to be_in([true, false])
       end
     end
   end
   ```

3. Run specs — verify RED.

4. Implement the port:
   ```ruby
   module Ports
     module AuthenticationPort
       def authenticate(request)
         raise NotImplementedError, "#{self.class}#authenticate must be implemented"
       end

       def provider_name
         raise NotImplementedError, "#{self.class}#provider_name must be implemented"
       end

       def sso?
         raise NotImplementedError, "#{self.class}#sso? must be implemented"
       end
     end
   end
   ```

5. Ensure `app/domain` is in the autoload paths (verify `config/application.rb` or the host app engine config includes it).

6. Run specs — verify GREEN.

7. Commit: "Add AuthenticationPort interface with NotImplementedError contract"

---

### Task 3: LocalAuthAdapter

**Satisfies:** REQ-11, REQ-12, REQ-13, REQ-14, REQ-15, REQ-27

**Depends on:** Task 1 (AdminUser), Task 2 (AuthenticationPort)

**Files:**
- Create: `app/adapters/local_auth_adapter.rb`
- Create: `spec/adapters/local_auth_adapter_spec.rb`

**Steps:**

1. Write adapter spec:
   - It behaves like "an AuthenticationPort adapter"
   - `provider_name` returns `"local"`
   - `sso?` returns `false`
   - Successful authentication: user exists, password matches, returns user
   - Failed authentication: wrong password, returns nil
   - Failed authentication: user not found, returns nil
   - SSO user guard: user has `provider` set, returns nil even if password matches
   - SSO user guard: only applies when `sso_user?` is true (REQ-13)

2. Run spec — verify RED.

3. Implement:
   ```ruby
   class LocalAuthAdapter
     include Ports::AuthenticationPort

     def authenticate(request)
       user = AdminUser.find_by(email: request.params[:email])
       return nil unless user
       return nil if user.sso_user?
       user.authenticate(request.params[:password]) || nil
     end

     def provider_name
       "local"
     end

     def sso?
       false
     end
   end
   ```

   Note: `has_secure_password`'s `authenticate` returns false on failure (not nil), so the `|| nil` ensures consistent nil return.

4. Run spec — verify GREEN.

5. Commit: "Add LocalAuthAdapter with SSO user guard"

---

### Task 4: SamlAuthAdapter and OidcAuthAdapter

**Satisfies:** REQ-16, REQ-17, REQ-18, REQ-19, REQ-20, REQ-21, REQ-22, REQ-23, REQ-24, REQ-25, REQ-26

**Depends on:** Task 1 (AdminUser), Task 2 (AuthenticationPort)

**Files:**
- Create: `app/adapters/saml_auth_adapter.rb`
- Create: `app/adapters/oidc_auth_adapter.rb`
- Create: `spec/adapters/saml_auth_adapter_spec.rb`
- Create: `spec/adapters/oidc_auth_adapter_spec.rb`

**Steps:**

1. Write SAML adapter spec:
   - It behaves like "an AuthenticationPort adapter"
   - `provider_name` returns `"saml"`
   - `sso?` returns `true`
   - With auth hash present: new user — creates AdminUser with provider/uid/email and random password
   - With auth hash present: existing user — returns existing user, updates email
   - Without auth hash: returns nil
   - JIT provisioned user has 64-char hex password (`SecureRandom.hex(32)`)

2. Write OIDC adapter spec (same structure, `"oidc"` provider):
   - It behaves like "an AuthenticationPort adapter"
   - `provider_name` returns `"oidc"`
   - `sso?` returns `true`
   - Same JIT provisioning scenarios with provider "oidc"

3. Run specs — verify RED.

4. Implement SamlAuthAdapter:
   ```ruby
   class SamlAuthAdapter
     include Ports::AuthenticationPort

     def authenticate(request)
       auth_hash = request.env["omniauth.auth"]
       return nil unless auth_hash

       user = AdminUser.find_or_create_by!(provider: "saml", uid: auth_hash.uid) do |u|
         u.email = auth_hash.info.email
         u.password = SecureRandom.hex(32)
       end
       user.update!(email: auth_hash.info.email) unless user.email == auth_hash.info.email
       user
     end

     def provider_name
       "saml"
     end

     def sso?
       true
     end
   end
   ```

5. Implement OidcAuthAdapter (identical pattern, `"oidc"` provider):
   ```ruby
   class OidcAuthAdapter
     include Ports::AuthenticationPort

     def authenticate(request)
       auth_hash = request.env["omniauth.auth"]
       return nil unless auth_hash

       user = AdminUser.find_or_create_by!(provider: "oidc", uid: auth_hash.uid) do |u|
         u.email = auth_hash.info.email
         u.password = SecureRandom.hex(32)
       end
       user.update!(email: auth_hash.info.email) unless user.email == auth_hash.info.email
       user
     end

     def provider_name
       "oidc"
     end

     def sso?
       true
     end
   end
   ```

6. Run specs — verify GREEN.

7. Commit: "Add SamlAuthAdapter and OidcAuthAdapter with JIT provisioning"

---

### Task 5: Initializers and Session Store

**Satisfies:** REQ-28, REQ-29, REQ-30, REQ-31, REQ-32, REQ-33, REQ-34, REQ-35, REQ-36

**Depends on:** Task 3 (LocalAuthAdapter), Task 4 (SSO adapters)

**Files:**
- Create: `config/initializers/authentication.rb`
- Create: `config/initializers/omniauth.rb`
- Modify: `Gemfile` (add omniauth gems + activerecord-session_store)
- Create: `db/migrate/YYYYMMDDHHMMSS_create_sessions.rb`
- Modify: `config/application.rb` (session store config, ADMIN_ALLOWED_CIDRS config)
- Create: `spec/initializers/authentication_spec.rb`

**Steps:**

1. **Decision gate — session store gem compatibility:** Verify `activerecord-session_store` 2.2.0 is compatible with Rails 8.1.3 by checking the gem's gemspec `rails` dependency constraint (`bundle exec gem specification activerecord-session_store` or check the GitHub gemspec). If the constraint excludes Rails 8.1, switch to the `stored_session` gem (~> 0.4) which explicitly supports Rails 8+. Proceed with whichever gem passes. The rest of this task uses `activerecord-session_store` as the default; substitute `stored_session` if the decision gate selects it.

2. Add gems to Gemfile:
   ```ruby
   gem "omniauth", "~> 2.1"
   gem "omniauth-saml", "~> 2.2"
   gem "omniauth_openid_connect", "~> 0.8"
   gem "omniauth-rails_csrf_protection", "~> 2.0"
   gem "activerecord-session_store", "~> 2.1"
   ```
   Run `bundle install`.

3. Write initializer spec that tests strategy selection:
   - `AUTH_STRATEGY=saml` → `Rails.application.config.auth_adapter` is `SamlAuthAdapter`
   - `AUTH_STRATEGY=oidc` → `OidcAuthAdapter`
   - `AUTH_STRATEGY=local` → `LocalAuthAdapter`
   - `AUTH_STRATEGY` unset → `LocalAuthAdapter`
   - `AUTH_STRATEGY=unknown` → `LocalAuthAdapter`

4. Run spec — verify RED.

5. Implement authentication initializer:
   ```ruby
   # config/initializers/authentication.rb
   Rails.application.config.auth_adapter = case ENV.fetch("AUTH_STRATEGY", "local")
   when "saml" then SamlAuthAdapter.new
   when "oidc"  then OidcAuthAdapter.new
   else              LocalAuthAdapter.new
   end
   ```

6. Implement OmniAuth initializer:
   ```ruby
   # config/initializers/omniauth.rb
   case ENV.fetch("AUTH_STRATEGY", "local")
   when "saml"
     Rails.application.config.middleware.use OmniAuth::Builder do
       saml_config = Rails.application.credentials.saml
       provider :saml,
         idp_sso_target_url: saml_config[:idp_sso_target_url],
         idp_cert_fingerprint: saml_config[:idp_cert_fingerprint],
         sp_entity_id: saml_config[:sp_entity_id]
     end
   when "oidc"
     Rails.application.config.middleware.use OmniAuth::Builder do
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
   # When AUTH_STRATEGY is "local" or unrecognized, no OmniAuth middleware is added.
   ```

7. Create sessions migration:
   ```ruby
   class CreateSessions < ActiveRecord::Migration[8.1]
     def change
       create_table :sessions do |t|
         t.string :session_id, null: false
         t.text :data
         t.timestamps
       end
       add_index :sessions, :session_id, unique: true
       add_index :sessions, :updated_at
     end
   end
   ```

8. Configure session store in `config/application.rb`:
   ```ruby
   config.session_store :active_record_store, key: "_harbour_master_session"
   ```

9. Configure ADMIN_ALLOWED_CIDRS in `config/application.rb`:
   ```ruby
   config.admin_allowed_cidrs = ENV.fetch("ADMIN_ALLOWED_CIDRS", "")
     .split(",")
     .map(&:strip)
     .reject(&:empty?)
   ```

10. Configure cache store for rate limiting in `config/environments/production.rb`:
    ```ruby
    config.cache_store = :memory_store
    ```

11. Run `bin/rails db:migrate`.

12. Run spec — verify GREEN.

13. Commit: "Add authentication initializer, OmniAuth config, and AR session store"

---

## Plan B: Web Layer

### Task 6: ApplicationController Filters

**Satisfies:** REQ-50, REQ-51, REQ-52, REQ-53, REQ-54, REQ-55, REQ-56, REQ-57

**Depends on:** Task 1 (AdminUser), Task 5 (ADMIN_ALLOWED_CIDRS config)

**Files:**
- Modify: `app/controllers/application_controller.rb`
- Create: `spec/requests/authentication_spec.rb`
- Create: `spec/requests/ip_allowlist_spec.rb`

**Steps:**

1. Write request specs:
   - Unauthenticated request to protected path → redirects to `new_session_path`
   - Authenticated request (valid session) → proceeds (200)
   - `current_admin_user` returns the user from session
   - IP allowlist disabled (empty ADMIN_ALLOWED_CIDRS) → all IPs allowed
   - IP allowlist enabled, allowed IP → proceeds
   - IP allowlist enabled, disallowed IP → 403 Forbidden, empty body

2. Run specs — verify RED.

3. Implement ApplicationController:
   ```ruby
   class ApplicationController < ActionController::Base
     before_action :require_authentication
     before_action :enforce_ip_allowlist

     private

     def require_authentication
       @current_admin_user = AdminUser.find_by(id: session[:admin_user_id])
       redirect_to new_session_path unless @current_admin_user
     end

     def current_admin_user
       @current_admin_user
     end
     helper_method :current_admin_user

     def enforce_ip_allowlist
       allowed_cidrs = Rails.application.config.admin_allowed_cidrs
       return if allowed_cidrs.blank?

       client_ip = IPAddr.new(request.remote_ip)
       unless allowed_cidrs.any? { |cidr| IPAddr.new(cidr).include?(client_ip) }
         head :forbidden
       end
     end
   end
   ```

4. Run specs — verify GREEN.

5. Commit: "Add require_authentication and enforce_ip_allowlist to ApplicationController"

---

### Task 7: LoginRateLimiter Concern

**Satisfies:** REQ-58, REQ-59, REQ-60, REQ-61, REQ-62

**Depends on:** Task 5 (memory_store cache config)

**Files:**
- Create: `app/controllers/concerns/login_rate_limiter.rb`
- Create: `spec/concerns/login_rate_limiter_spec.rb`

**Steps:**

1. Write concern spec (using an anonymous controller or direct test of the concern methods):
   - 5th request from same IP within 1 minute → allowed
   - 6th request from same IP within 1 minute → 429
   - 10th request with same email within 1 hour → allowed
   - 11th request with same email within 1 hour → 429
   - Email rate limit skipped when `params[:email]` is blank
   - IP and email limits are independent

2. Run spec — verify RED.

3. Implement:
   ```ruby
   module LoginRateLimiter
     extend ActiveSupport::Concern

     private

     def enforce_login_rate_limit
       if ip_rate_exceeded? || email_rate_exceeded?
         head :too_many_requests
       end
     end

     def ip_rate_exceeded?
       key = "login_ip:#{request.remote_ip}"
       # increment auto-initializes absent keys to the amount (1), so first call returns 1.
       # Threshold >5 triggers on the 6th attempt.
       count = Rails.cache.increment(key, 1, expires_in: 1.minute)
       count > 5
     end

     def email_rate_exceeded?
       return false if params[:email].blank?
       key = "login_email:#{params[:email].downcase}"
       # increment auto-initializes absent keys to the amount (1), so first call returns 1.
       # Threshold >10 triggers on the 11th attempt.
       count = Rails.cache.increment(key, 1, expires_in: 1.hour)
       count > 10
     end
   end
   ```

4. Run spec — verify GREEN.

5. Commit: "Add LoginRateLimiter concern with IP and email rate limits"

---

### Task 8: SessionsController

**Satisfies:** REQ-37, REQ-38, REQ-39, REQ-40, REQ-41, REQ-42, REQ-43

**Depends on:** Task 3 (LocalAuthAdapter), Task 6 (ApplicationController), Task 7 (LoginRateLimiter)

**Files:**
- Create: `app/controllers/sessions_controller.rb`
- Create: `spec/requests/sessions_spec.rb`
- Modify: `config/routes.rb` (add session routes)

**Steps:**

1. Add session routes to `config/routes.rb`:
   ```ruby
   resource :session, only: [:new, :create, :destroy]
   ```

2. Verify that `config/routes.rb` includes the Rails health endpoint (required by the Docker healthcheck in Task 13):
   ```ruby
   get "up" => "rails/health#show", as: :rails_health_check
   ```
   Rails 8+ generates this by default. If absent, add it.

3. Write request specs:
   - `GET /session/new` → renders login form (200)
   - `POST /session` with valid local credentials → redirects to root, sets session
   - `POST /session` with valid local credentials → updates `failed_login_attempts`, `last_login_at`, `last_login_ip`
   - `POST /session` with invalid credentials → renders new (422), sets flash alert
   - `POST /session` with invalid credentials → increments `failed_login_attempts`
   - `POST /session` when SSO adapter → redirects to `/auth/{provider_name}`
   - `DELETE /session` → resets session, redirects to new_session_path
   - Rate limiting applied to create action

4. Run specs — verify RED.

5. Implement:
   ```ruby
   class SessionsController < ApplicationController
     include LoginRateLimiter

     skip_before_action :require_authentication, only: [:new, :create]
     # IP allowlist protects post-authentication resources only. Login/logout
     # endpoints are accessible from any IP — brute force is mitigated by
     # LoginRateLimiter. This allows operators to diagnose connectivity from
     # non-allowlisted locations by verifying the login page loads.
     skip_before_action :enforce_ip_allowlist, only: [:new, :create]
     before_action :enforce_login_rate_limit, only: [:create]

     def new
     end

     def create
       adapter = Rails.application.config.auth_adapter

       if adapter.sso?
         redirect_to "/auth/#{adapter.provider_name}", allow_other_host: true
       else
         user = adapter.authenticate(request)

         if user
           user.update!(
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

6. Run specs — verify GREEN.

7. Commit: "Add SessionsController with local auth and SSO redirect"

---

### Task 9: OmniauthCallbacksController and Routes

**Satisfies:** REQ-44, REQ-45, REQ-46, REQ-47, REQ-48, REQ-49, REQ-71, REQ-72

**Depends on:** Task 4 (SSO adapters), Task 6 (ApplicationController)

**Files:**
- Create: `app/controllers/omniauth_callbacks_controller.rb`
- Modify: `config/routes.rb` (add OmniAuth routes)
- Create: `spec/requests/omniauth_callbacks_spec.rb`

**Steps:**

1. Add OmniAuth routes to `config/routes.rb`:
   ```ruby
   get "/auth/:provider/callback", to: "omniauth_callbacks#callback"
   post "/auth/:provider/callback", to: "omniauth_callbacks#callback"
   get "/auth/failure", to: "omniauth_callbacks#failure"
   ```

2. Write request specs:
   - Successful SSO callback: auth hash present → sets session, redirects to root with notice
   - Failed SSO callback: auth hash nil → redirects to login with alert "SSO authentication failed"
   - OmniAuth failure: → redirects to login with alert containing message param
   - Callback updates `last_login_at` and `last_login_ip`
   - Callback skips `require_authentication`

3. Run specs — verify RED.

4. Implement:
   ```ruby
   class OmniauthCallbacksController < ApplicationController
     skip_before_action :require_authentication, only: [:callback, :failure]
     skip_before_action :enforce_ip_allowlist, only: [:callback, :failure]

     def callback
       adapter = Rails.application.config.auth_adapter
       user = adapter.authenticate(request)

       if user
         user.update!(last_login_at: Time.current, last_login_ip: request.remote_ip)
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

5. Run specs — verify GREEN.

6. Commit: "Add OmniauthCallbacksController with callback and failure handling"

---

### Task 10: Login View with Voidable Components

**Satisfies:** REQ-67, REQ-68, REQ-69, REQ-70

**Depends on:** Task 8 (SessionsController), Voidable gem installed (project setup)

**Files:**
- Create: `app/views/sessions/new.html.erb`
- Create: `spec/system/login_spec.rb`

**Steps:**

1. Write system spec:
   - Local auth: page shows `void-input` for email, `void-input` for password, `void-button` "Sign in"
   - Local auth: no SSO button displayed
   - SSO auth (saml): page shows `void-button` "Sign in with SAML"
   - SSO auth (oidc): page shows `void-button` "Sign in with OIDC"
   - Flash alert displayed in `void-alert` with type "error"
   - Flash notice displayed in `void-alert` with type "success"

2. Run specs — verify RED.

3. Implement login view:
   ```erb
   <%# app/views/sessions/new.html.erb %>
   <div class="login-container">
     <h1>HarbourMaster</h1>

     <% if flash[:alert] %>
       <void-alert type="error"><%= flash[:alert] %></void-alert>
     <% end %>
     <% if flash[:notice] %>
       <void-alert type="success"><%= flash[:notice] %></void-alert>
     <% end %>

     <% adapter = Rails.application.config.auth_adapter %>

     <%= form_with url: session_path, method: :post do |f| %>
       <% if adapter.sso? %>
         <void-button type="submit">
           Sign in with <%= adapter.provider_name.upcase %>
         </void-button>
       <% else %>
         <void-input
           type="email"
           name="email"
           label="Email"
           required
         ></void-input>

         <void-input
           type="password"
           name="password"
           label="Password"
           required
         ></void-input>

         <void-button type="submit">Sign in</void-button>
       <% end %>
     <% end %>
   </div>
   ```

4. Run specs — verify GREEN.

5. Commit: "Add login view with Voidable components adapting to auth strategy"

---

## Plan C: Deployment Layer

### Task 11: Controller Dockerfile

**Satisfies:** REQ-73, REQ-74, REQ-75, REQ-76, REQ-77, REQ-78

**Depends on:** Plan A and Plan B complete (app code exists to build)

**Files:**
- Create: `Dockerfile` (in harbour-master root)

**Steps:**

1. Create multi-stage Dockerfile:
   ```dockerfile
   # syntax=docker/dockerfile:1
   ARG RUBY_VERSION=4.0.3

   # --- Base stage ---
   FROM ruby:${RUBY_VERSION}-slim AS base

   WORKDIR /rails

   ENV RAILS_ENV="production" \
       BUNDLE_DEPLOYMENT="1" \
       BUNDLE_PATH="/usr/local/bundle" \
       BUNDLE_WITHOUT="development:test"

   RUN apt-get update -qq && \
       apt-get install --no-install-recommends -y \
         postgresql-client-17 \
         libpq-dev \
         curl \
       && rm -rf /var/lib/apt/lists/*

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

   RUN groupadd --system --gid 1000 rails && \
       useradd rails --uid 1000 --gid 1000 --create-home --shell /bin/bash && \
       chown -R rails:rails db log storage tmp

   USER 1000:1000

   ENTRYPOINT ["/rails/bin/docker-entrypoint"]

   EXPOSE 3000
   CMD ["./bin/rails", "server", "-b", "0.0.0.0", "-p", "3000"]
   ```

2. Verify build succeeds: `docker build -t harbour-master:latest .` (use timeout 300s).

3. Verify runtime stage does NOT contain build-essential, git, or pkg-config:
   ```bash
   docker run --rm harbour-master:latest dpkg -l | grep -E "build-essential|^ii\s+git\s|pkg-config"
   # Should return empty
   ```

4. Verify user is 1000:
   ```bash
   docker run --rm harbour-master:latest id
   # Should show uid=1000(rails) gid=1000(rails)
   ```

5. Commit: "Add multi-stage Dockerfile for controller"

---

### Task 12: Docker Entrypoint Script

**Satisfies:** REQ-93, REQ-94

**Depends on:** Task 11 (Dockerfile references this file)

**Files:**
- Create: `bin/docker-entrypoint`

**Steps:**

1. Create entrypoint script:
   ```bash
   #!/bin/bash
   set -e

   # 1. Read Docker secret and export as RAILS_MASTER_KEY
   if [ -f /run/secrets/admin_master_key ]; then
     export RAILS_MASTER_KEY=$(cat /run/secrets/admin_master_key)
   fi

   # 2. Wait for database to become ready (up to 30 seconds)
   echo "Waiting for database..."
   for i in $(seq 1 30); do
     if pg_isready -h "${DATABASE_HOST:-db}" -U "${DATABASE_USER:-docker_deployment}" -q; then
       echo "Database is ready."
       break
     fi
     if [ "$i" -eq 30 ]; then
       echo "ERROR: Database not ready after 30 seconds" >&2
       exit 1
     fi
     sleep 1
   done

   # 3. Run database migrations
   ./bin/rails db:prepare

   # 4. Execute the CMD
   exec "$@"
   ```

2. Make executable: `chmod +x bin/docker-entrypoint`.

3. Verify the script is syntactically valid: `bash -n bin/docker-entrypoint`.

4. Commit: "Add docker-entrypoint with secret reading and DB readiness check"

---

### Task 13: Controller Service in docker-stack.yml

**Satisfies:** REQ-79, REQ-80, REQ-81, REQ-82, REQ-83, REQ-84, REQ-85, REQ-86, REQ-87, REQ-88, REQ-92

**Depends on:** Task 11 (Dockerfile built), Task 12 (entrypoint exists)

**Files:**
- Modify: `example-app/docker-stack.yml` (add controller service + secret)

**Steps:**

1. Add `admin` service definition to docker-stack.yml:
   ```yaml
   admin:
     image: harbour-master:latest
     environment:
       RAILS_ENV: production
       DATABASE_URL: postgres://docker_deployment:${POSTGRES_PASSWORD}@db:5432/harbour_master_production
       RAILS_LOG_TO_STDOUT: "1"
       ADMIN_ALLOWED_CIDRS: "${ADMIN_ALLOWED_CIDRS:-}"
       AUTH_STRATEGY: "${AUTH_STRATEGY:-local}"
     secrets:
       - admin_master_key
     volumes:
       - /var/run/docker.sock:/var/run/docker.sock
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

2. Add `admin_master_key` to the `secrets` section:
   ```yaml
   secrets:
     rails_master_key:
       external: true
     admin_master_key:
       external: true
   ```

3. Verify YAML is valid: `docker stack config` or `docker compose config` against the file.

4. Commit: "Add controller service to docker-stack.yml with Traefik labels and healthcheck"

---

### Task 14: Database Initialization Script

**Satisfies:** REQ-89, REQ-90, REQ-91

**Depends on:** Task 13 (docker-stack.yml references this script)

**Files:**
- Create: `example-app/scripts/init-admin-db.sql`
- Modify: `example-app/docker-stack.yml` (add volume mount to db service)

**Steps:**

1. Create SQL script:
   ```sql
   CREATE DATABASE harbour_master_production;
   GRANT ALL PRIVILEGES ON DATABASE harbour_master_production TO docker_deployment;
   ```

2. Add volume mount to `db` service in docker-stack.yml:
   ```yaml
   volumes:
     - postgres_data:/var/lib/postgresql/data
     - ./scripts/init-admin-db.sql:/docker-entrypoint-initdb.d/20-admin-db.sql:ro
   ```

3. Verify SQL syntax is valid (no trailing whitespace issues).

4. Commit: "Add init-admin-db.sql for admin database creation on first boot"

---

### Task 15: admin:create_user Rake Task

**Satisfies:** REQ-63, REQ-64, REQ-65, REQ-66

**Depends on:** Task 1 (AdminUser model)

**Files:**
- Create: `lib/tasks/admin.rake`
- Create: `spec/tasks/admin_rake_spec.rb`

**Steps:**

1. Write rake task spec:
   - Creates user with valid email and password (12+ chars) → prints success message
   - Raises error when email already taken
   - Raises error when password too short
   - Invocable as `admin:create_user[email,password]`

2. Run spec — verify RED.

3. Implement:
   ```ruby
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

4. Run spec — verify GREEN.

5. Commit: "Add admin:create_user rake task for seeding local admin users"

---

## Plan D: API Tokens + CLI Authentication

### Task 16: ApiToken Model and Migration

**Satisfies:** REQ-95, REQ-96, REQ-97, REQ-98, REQ-99, REQ-100

**Depends on:** Task 1 (AdminUser model)

**Files:**
- Create: `controller/app/models/api_token.rb`
- Create: `controller/db/migrate/YYYYMMDDHHMMSS_create_api_tokens.rb`
- Create: `controller/spec/models/api_token_spec.rb`

**Steps:**

1. Write failing model spec (`spec/models/api_token_spec.rb`):
   ```ruby
   require "rails_helper"

   RSpec.describe ApiToken do
     let(:admin_user) { AdminUser.create!(email: "ops@example.com", password: "securepassword1", password_confirmation: "securepassword1") }

     describe "schema" do
       it "has the expected columns" do
         token = described_class.new
         expect(token).to respond_to(:admin_user_id, :token_digest, :name, :expires_at, :last_used_at, :last_used_ip)
       end

       it "requires admin_user_id" do
         token = described_class.new(name: "test", token_digest: "abc")
         expect(token).not_to be_valid
       end

       it "requires name" do
         token = described_class.new(admin_user: admin_user, token_digest: Digest::SHA256.hexdigest("x"))
         expect(token).not_to be_valid
       end

       it "enforces unique index on token_digest" do
         digest = Digest::SHA256.hexdigest("shared")
         described_class.create!(admin_user: admin_user, name: "first", token_digest: digest)
         dup = described_class.new(admin_user: admin_user, name: "second", token_digest: digest)
         expect { dup.save!(validate: false) }.to raise_error(ActiveRecord::RecordNotUnique)
       end
     end

     describe "#expired?" do
       it "returns false when expires_at is nil (non-expiring)" do
         token = described_class.new(expires_at: nil)
         expect(token.expired?).to be false
       end

       it "returns false when expires_at is in the future" do
         token = described_class.new(expires_at: 1.day.from_now)
         expect(token.expired?).to be false
       end

       it "returns true when expires_at is in the past" do
         token = described_class.new(expires_at: 1.day.ago)
         expect(token.expired?).to be true
       end
     end

     describe ".authenticate" do
       it "returns the associated AdminUser for a valid, non-expired token" do
         plaintext = SecureRandom.hex(32)
         digest = Digest::SHA256.hexdigest(plaintext)
         described_class.create!(admin_user: admin_user, name: "valid", token_digest: digest, expires_at: nil)

         result = described_class.authenticate(plaintext)
         expect(result).to eq(admin_user)
       end

       it "updates last_used_at and last_used_ip on successful auth" do
         plaintext = SecureRandom.hex(32)
         digest = Digest::SHA256.hexdigest(plaintext)
         record = described_class.create!(admin_user: admin_user, name: "track", token_digest: digest)

         freeze_time do
           described_class.authenticate(plaintext, ip: "10.0.0.1")
           record.reload
           expect(record.last_used_at).to eq(Time.current)
           expect(record.last_used_ip).to eq("10.0.0.1")
         end
       end

       it "returns nil for an expired token" do
         plaintext = SecureRandom.hex(32)
         digest = Digest::SHA256.hexdigest(plaintext)
         described_class.create!(admin_user: admin_user, name: "expired", token_digest: digest, expires_at: 1.hour.ago)

         expect(described_class.authenticate(plaintext)).to be_nil
       end

       it "returns nil for an invalid token" do
         expect(described_class.authenticate("nonexistent")).to be_nil
       end
     end
   end
   ```

2. Run spec — verify RED (model and migration don't exist).

3. Generate migration:
   ```ruby
   class CreateApiTokens < ActiveRecord::Migration[8.1]
     def change
       create_table :api_tokens do |t|
         t.references :admin_user, null: false, foreign_key: true
         t.string :token_digest, null: false
         t.string :name, null: false
         t.datetime :expires_at
         t.datetime :last_used_at
         t.string :last_used_ip
         t.timestamps
       end
       add_index :api_tokens, :token_digest, unique: true
     end
   end
   ```

4. Create model:
   ```ruby
   class ApiToken < ApplicationRecord
     belongs_to :admin_user

     validates :name, presence: true
     validates :token_digest, presence: true, uniqueness: true

     def expired?
       expires_at.present? && expires_at.past?
     end

     def self.authenticate(plaintext_token, ip: nil)
       digest = Digest::SHA256.hexdigest(plaintext_token)
       token = find_by(token_digest: digest)
       return nil unless token
       return nil if token.expired?

       token.update!(last_used_at: Time.current, last_used_ip: ip)
       token.admin_user
     end
   end
   ```

5. Run `bin/rails db:migrate`.

6. Run spec — verify GREEN.

7. Commit: "Add ApiToken model with SHA-256 digest storage and expiry support"

---

### Task 17: ApiTokensController (Create, Destroy, and DestroyCurrent)

**Satisfies:** REQ-101, REQ-102, REQ-103, REQ-104

**Depends on:** Task 16 (ApiToken model), Task 6 (ApplicationController with require_authentication)

**Files:**
- Create: `controller/app/controllers/api_tokens_controller.rb`
- Modify: `controller/config/routes.rb` (add token routes)
- Create: `controller/spec/requests/api_tokens_spec.rb`

**Steps:**

1. Add routes to `config/routes.rb`:
   ```ruby
   resources :api_tokens, only: [:create, :destroy] do
     collection do
       delete :current, action: :destroy_current
     end
   end
   ```

   This produces:
   - `POST /api_tokens` → `api_tokens#create`
   - `DELETE /api_tokens/:id` → `api_tokens#destroy`
   - `DELETE /api_tokens/current` → `api_tokens#destroy_current`

   The `current` collection route must be declared so Rails does not interpret `"current"` as an `:id` parameter.

2. Write request spec:
   ```ruby
   require "rails_helper"

   RSpec.describe "ApiTokens", type: :request do
     let(:admin_user) { AdminUser.create!(email: "ops@example.com", password: "securepassword1", password_confirmation: "securepassword1") }

     before do
       post session_path, params: { email: admin_user.email, password: "securepassword1" }
     end

     describe "POST /api_tokens" do
       it "creates a token and returns plaintext in response" do
         post api_tokens_path, params: { name: "deploy-key" }
         expect(response).to have_http_status(:created)
         body = JSON.parse(response.body)
         expect(body["token"]).to match(/\A[0-9a-f]{64}\z/)
         expect(body["name"]).to eq("deploy-key")
         expect(body["expires_at"]).to be_nil
       end

       it "stores only the SHA-256 digest in the database" do
         post api_tokens_path, params: { name: "ci" }
         body = JSON.parse(response.body)
         plaintext = body["token"]
         digest = Digest::SHA256.hexdigest(plaintext)
         expect(ApiToken.find_by(token_digest: digest)).to be_present
       end

       it "accepts an optional expires_at parameter" do
         expires = 30.days.from_now.iso8601
         post api_tokens_path, params: { name: "temp", expires_at: expires }
         body = JSON.parse(response.body)
         expect(body["expires_at"]).to be_present
       end

       it "requires authentication (no session → 302)" do
         reset!
         post api_tokens_path, params: { name: "unauth" }
         expect(response).to have_http_status(:found)
       end
     end

     describe "DELETE /api_tokens/:id" do
       it "destroys the token and returns 204" do
         post api_tokens_path, params: { name: "ephemeral" }
         token_id = ApiToken.last.id
         delete api_token_path(token_id)
         expect(response).to have_http_status(:no_content)
         expect(ApiToken.find_by(id: token_id)).to be_nil
       end

       it "cannot destroy another user's token" do
         other_user = AdminUser.create!(email: "other@example.com", password: "securepassword1", password_confirmation: "securepassword1")
         other_token = ApiToken.create!(admin_user: other_user, name: "other", token_digest: Digest::SHA256.hexdigest("other"))
         delete api_token_path(other_token.id)
         expect(response).to have_http_status(:not_found)
       end
     end

     describe "DELETE /api_tokens/current" do
       it "destroys the token identified by the bearer Authorization header and returns 204" do
         # Create token via session, then switch to bearer auth for the destroy call
         post api_tokens_path, params: { name: "cli-token" }
         body = JSON.parse(response.body)
         plaintext = body["token"]

         delete current_api_tokens_path, headers: { "Authorization" => "Bearer #{plaintext}" }
         expect(response).to have_http_status(:no_content)
         digest = Digest::SHA256.hexdigest(plaintext)
         expect(ApiToken.find_by(token_digest: digest)).to be_nil
       end

       it "returns 401 when called without a bearer token" do
         delete current_api_tokens_path
         expect(response).to have_http_status(:unauthorized)
       end
     end
   end
   ```

3. Run specs — verify RED.

4. Implement controller:
   ```ruby
   class ApiTokensController < ApplicationController
     def create
       plaintext = SecureRandom.hex(32)
       digest = Digest::SHA256.hexdigest(plaintext)

       token = current_admin_user.api_tokens.create!(
         name: params.require(:name),
         token_digest: digest,
         expires_at: params[:expires_at]
       )

       render json: {
         token: plaintext,
         name: token.name,
         expires_at: token.expires_at&.iso8601
       }, status: :created
     end

     def destroy
       token = current_admin_user.api_tokens.find_by!(id: params[:id])
       token.destroy!
       head :no_content
     rescue ActiveRecord::RecordNotFound
       head :not_found
     end

     # Destroys the token that authenticated this request (via bearer token).
     # The CLI uses this because it does not know the token's database ID.
     def destroy_current
       bearer = request.headers["Authorization"]&.match(/\ABearer\s+(.+)\z/)&.captures&.first
       unless bearer
         render json: { error: "Bearer token required" }, status: :unauthorized
         return
       end

       digest = Digest::SHA256.hexdigest(bearer)
       token = ApiToken.find_by(token_digest: digest)
       if token
         token.destroy!
       end
       head :no_content
     end
   end
   ```

   Note: `destroy_current` deliberately returns 204 even when the token is not found (idempotent logout). This prevents the caller from learning whether a given token was valid.

5. Add `has_many :api_tokens, dependent: :destroy` to `AdminUser` model.

6. Run specs — verify GREEN.

7. Commit: "Add ApiTokensController with create, destroy, and destroy_current (DELETE /api_tokens/current)"

---

### Task 18: Bearer Authentication in ApplicationController

**Satisfies:** REQ-105, REQ-106, REQ-107, REQ-108

**Depends on:** Task 16 (ApiToken.authenticate), Task 6 (ApplicationController)

**Files:**
- Modify: `controller/app/controllers/application_controller.rb`
- Create: `controller/spec/requests/bearer_auth_spec.rb`

**Steps:**

1. Write request spec:
   ```ruby
   require "rails_helper"

   RSpec.describe "Bearer Authentication", type: :request do
     let(:admin_user) { AdminUser.create!(email: "ops@example.com", password: "securepassword1", password_confirmation: "securepassword1") }
     let(:plaintext) { SecureRandom.hex(32) }
     let!(:api_token) do
       ApiToken.create!(
         admin_user: admin_user,
         name: "test-token",
         token_digest: Digest::SHA256.hexdigest(plaintext)
       )
     end

     context "with valid bearer token" do
       it "authenticates the request" do
         get root_path, headers: { "Authorization" => "Bearer #{plaintext}" }
         expect(response).to have_http_status(:ok)
       end

       it "updates last_used_at on the token" do
         freeze_time do
           get root_path, headers: { "Authorization" => "Bearer #{plaintext}" }
           api_token.reload
           expect(api_token.last_used_at).to eq(Time.current)
         end
       end
     end

     context "with invalid bearer token" do
       it "returns 401 with JSON error" do
         get root_path, headers: { "Authorization" => "Bearer invalid_token" }
         expect(response).to have_http_status(:unauthorized)
         body = JSON.parse(response.body)
         expect(body["error"]).to eq("Invalid or expired token")
       end
     end

     context "with expired bearer token" do
       before { api_token.update!(expires_at: 1.hour.ago) }

       it "returns 401 with JSON error" do
         get root_path, headers: { "Authorization" => "Bearer #{plaintext}" }
         expect(response).to have_http_status(:unauthorized)
         body = JSON.parse(response.body)
         expect(body["error"]).to eq("Invalid or expired token")
       end
     end

     context "without Authorization header" do
       it "falls back to session authentication" do
         # No session, no header → redirect to login
         get root_path
         expect(response).to redirect_to(new_session_path)
       end

       it "uses session when valid session exists" do
         post session_path, params: { email: admin_user.email, password: "securepassword1" }
         get root_path
         expect(response).to have_http_status(:ok)
       end
     end

     context "bearer auth + IP allowlist" do
       it "applies IP allowlist equally to bearer-authenticated requests" do
         allow(Rails.application.config).to receive(:admin_allowed_cidrs).and_return(["10.0.0.0/8"])
         get root_path, headers: { "Authorization" => "Bearer #{plaintext}", "REMOTE_ADDR" => "203.0.113.50" }
         expect(response).to have_http_status(:forbidden)
       end
     end
   end
   ```

2. Run specs — verify RED.

3. Update `ApplicationController#require_authentication`:
   ```ruby
   class ApplicationController < ActionController::Base
     before_action :require_authentication
     before_action :enforce_ip_allowlist

     private

     def require_authentication
       if bearer_token.present?
         authenticate_with_bearer_token
       else
         authenticate_with_session
       end
     end

     def authenticate_with_bearer_token
       @current_admin_user = ApiToken.authenticate(bearer_token, ip: request.remote_ip)
       unless @current_admin_user
         render json: { error: "Invalid or expired token" }, status: :unauthorized
       end
     end

     def authenticate_with_session
       @current_admin_user = AdminUser.find_by(id: session[:admin_user_id])
       redirect_to new_session_path unless @current_admin_user
     end

     def bearer_token
       request.headers["Authorization"]&.match(/\ABearer\s+(.+)\z/)&.captures&.first
     end

     def current_admin_user
       @current_admin_user
     end
     helper_method :current_admin_user

     def enforce_ip_allowlist
       allowed_cidrs = Rails.application.config.admin_allowed_cidrs
       return if allowed_cidrs.blank?

       client_ip = IPAddr.new(request.remote_ip)
       unless allowed_cidrs.any? { |cidr| IPAddr.new(cidr).include?(client_ip) }
         head :forbidden
       end
     end
   end
   ```

4. Run specs — verify GREEN.

5. Commit: "Add bearer token authentication with session fallback to ApplicationController"

---

### Task 19: CLI `hm auth login` Command

**Satisfies:** REQ-109, REQ-110, REQ-111, REQ-112, REQ-113

**Depends on:** Task 17 (token issuance endpoint and `GET /auth/strategy` endpoint), existing CLI structure (M1)

**Files:**
- Create: `cli/cmd/hm/auth.go`
- Create: `cli/cmd/hm/auth_test.go`
- Create: `cli/internal/credentials/credentials.go`
- Create: `cli/internal/credentials/credentials_test.go`
- Modify: `cli/cmd/hm/root.go` (register auth command group)

**Steps:**

1. Create the credentials package (`cli/internal/credentials/credentials.go`):
   ```go
   package credentials

   import (
       "fmt"
       "os"
       "path/filepath"

       "gopkg.in/yaml.v3"
   )

   // Credentials holds the data stored in the local credentials file.
   // Name is the API token name as reported by the controller (e.g. "hm-cli-hostname").
   type Credentials struct {
       Token         string `yaml:"token"`
       Name          string `yaml:"name"`
       User          string `yaml:"user"`
       ControllerURL string `yaml:"controller_url"`
   }

   // Path returns the credentials file path:
   // $XDG_CONFIG_HOME/hm/credentials.yaml or $HOME/.config/hm/credentials.yaml
   func Path() string {
       if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
           return filepath.Join(x, "hm", "credentials.yaml")
       }
       return filepath.Join(os.Getenv("HOME"), ".config", "hm", "credentials.yaml")
   }

   // Load reads and parses the credentials file.
   func Load() (*Credentials, error) {
       data, err := os.ReadFile(Path())
       if err != nil {
           return nil, fmt.Errorf("reading credentials: %w", err)
       }
       var creds Credentials
       if err := yaml.Unmarshal(data, &creds); err != nil {
           return nil, fmt.Errorf("parsing credentials: %w", err)
       }
       return &creds, nil
   }

   // Save writes credentials to disk with mode 0600.
   func Save(creds *Credentials) error {
       data, err := yaml.Marshal(creds)
       if err != nil {
           return fmt.Errorf("marshaling credentials: %w", err)
       }
       dir := filepath.Dir(Path())
       if err := os.MkdirAll(dir, 0700); err != nil {
           return fmt.Errorf("creating config dir: %w", err)
       }
       if err := os.WriteFile(Path(), data, 0600); err != nil {
           return fmt.Errorf("writing credentials: %w", err)
       }
       return nil
   }

   // Remove deletes the credentials file.
   func Remove() error {
       return os.Remove(Path())
   }
   ```

2. Write unit tests for credentials package (`cli/internal/credentials/credentials_test.go`):
   - `TestSave_CreatesFileWithMode0600`
   - `TestLoad_ReadsCredentials` (includes `Name` field)
   - `TestLoad_ReturnsErrorWhenMissing`
   - `TestPath_UsesXDGWhenSet`
   - `TestPath_FallsBackToHome`
   - `TestRemove_DeletesFile`

3. Run tests — verify RED, then implement (code above), verify GREEN.

4. Add a `GET /auth/strategy` endpoint to the controller (required by the SSO detection step below). Add this route and action alongside Task 17's work. The endpoint is unauthenticated (used before login) and returns the active auth strategy:

   Route (add to `config/routes.rb`):
   ```ruby
   get "auth/strategy", to: "auth_strategy#show"
   ```

   Controller (`app/controllers/auth_strategy_controller.rb`):
   ```ruby
   class AuthStrategyController < ApplicationController
     skip_before_action :require_authentication
     skip_before_action :enforce_ip_allowlist

     def show
       strategy = case Rails.application.config.auth_adapter
                  when SamlAuthAdapter then "saml"
                  when OidcAuthAdapter then "oidc"
                  else "local"
                  end
       render json: { strategy: strategy }
     end
   end
   ```

   Write a request spec (`spec/requests/auth_strategy_spec.rb`) covering:
   - Returns `{ "strategy": "local" }` when `AUTH_STRATEGY=local`
   - Returns `{ "strategy": "saml" }` when adapter is `SamlAuthAdapter`
   - Returns `{ "strategy": "oidc" }` when adapter is `OidcAuthAdapter`
   - Does not require authentication (unauthenticated request → 200)

5. Create auth command group (`cli/cmd/hm/auth.go`).

   Add required Go dependencies:
   - `go get golang.org/x/term` — for masked password input in local auth flow
   - The project uses `gopkg.in/yaml.v3`; confirm it is already in `go.mod`, or add it with `go get gopkg.in/yaml.v3`.

   ```go
   package main

   import (
       "bufio"
       "context"
       "encoding/json"
       "fmt"
       "io"
       "net"
       "net/http"
       "net/http/cookiejar"
       "net/url"
       "os"
       "os/exec"
       "runtime"
       "strings"
       "time"

       "github.com/spf13/cobra"
       "golang.org/x/term"

       "github.com/kazw/docker-deployment/cli/internal/credentials"
   )

   func newAuthCmd() *cobra.Command {
       cmd := &cobra.Command{
           Use:   "auth",
           Short: "Manage authentication with the HarbourMaster controller",
       }
       cmd.AddCommand(newAuthLoginCmd())
       cmd.AddCommand(newAuthLogoutCmd())
       cmd.AddCommand(newAuthWhoamiCmd())
       return cmd
   }

   func newAuthLoginCmd() *cobra.Command {
       var controllerURL string

       cmd := &cobra.Command{
           Use:   "login",
           Short: "Authenticate with the controller and store an API token",
           Long: `Authenticate with the HarbourMaster controller.

   For local auth: prompts for email and password, creates a session, then
   requests an API token for CLI use.

   For SSO auth (SAML or OIDC): opens the controller's login URL in your
   default browser, starts a temporary local HTTP server to receive the
   token callback, and stores the received token locally.

   Note: Non-expiring tokens are convenient but should be rotated periodically.`,
           RunE: func(cmd *cobra.Command, _ []string) error {
               if controllerURL == "" {
                   controllerURL = os.Getenv("HM_CONTROLLER_URL")
               }
               if controllerURL == "" {
                   return errExit{code: 1, msg: "controller URL required: use --controller-url or set HM_CONTROLLER_URL"}
               }
               return runAuthLogin(cmd.Context(), os.Stdin, os.Stdout, os.Stderr, controllerURL)
           },
       }
       cmd.Flags().StringVar(&controllerURL, "controller-url", "", "Controller base URL (e.g. https://admin.example.com)")
       return cmd
   }

   // authStrategyResponse mirrors the JSON shape of GET /auth/strategy.
   type authStrategyResponse struct {
       Strategy string `json:"strategy"`
   }

   // detectAuthStrategy queries the controller to determine the active auth strategy.
   func detectAuthStrategy(ctx context.Context, controllerURL string) (string, error) {
       req, err := http.NewRequestWithContext(ctx, http.MethodGet, controllerURL+"/auth/strategy", nil)
       if err != nil {
           return "", fmt.Errorf("building strategy request: %w", err)
       }
       resp, err := http.DefaultClient.Do(req)
       if err != nil {
           return "", fmt.Errorf("querying auth strategy: %w", err)
       }
       defer resp.Body.Close()
       var sr authStrategyResponse
       if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
           return "", fmt.Errorf("parsing strategy response: %w", err)
       }
       return sr.Strategy, nil
   }

   func runAuthLogin(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, controllerURL string) error {
       strategy, err := detectAuthStrategy(ctx, controllerURL)
       if err != nil {
           return fmt.Errorf("could not determine controller auth strategy: %w", err)
       }

       switch strategy {
       case "saml", "oidc":
           return runAuthLoginSSO(ctx, stdout, stderr, controllerURL)
       default:
           return runAuthLoginLocal(ctx, stdin, stdout, stderr, controllerURL)
       }
   }

   // runAuthLoginLocal implements the email/password flow for local auth.
   func runAuthLoginLocal(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, controllerURL string) error {
       reader := bufio.NewReader(stdin)

       fmt.Fprint(stdout, "Email: ")
       email, err := reader.ReadString('\n')
       if err != nil {
           return fmt.Errorf("reading email: %w", err)
       }
       email = strings.TrimSpace(email)

       fmt.Fprint(stdout, "Password: ")
       passwordBytes, err := term.ReadPassword(int(os.Stdin.Fd()))
       if err != nil {
           return fmt.Errorf("reading password: %w", err)
       }
       password := string(passwordBytes)
       fmt.Fprintln(stdout) // newline after hidden input

       // Create HTTP client with cookie jar for session management
       jar, _ := cookiejar.New(nil)
       client := &http.Client{Jar: jar}

       // Step 1: Authenticate via session endpoint
       sessionURL := controllerURL + "/session"
       form := url.Values{}
       form.Set("email", email)
       form.Set("password", password)

       resp, err := client.PostForm(sessionURL, form)
       if err != nil {
           return fmt.Errorf("login request failed: %w", err)
       }
       resp.Body.Close()

       if resp.StatusCode == http.StatusTooManyRequests {
           return errExit{code: 1, msg: "rate limited — try again later"}
       }
       if resp.StatusCode == http.StatusUnprocessableEntity || resp.StatusCode >= 400 {
           return errExit{code: 1, msg: "authentication failed — check email and password"}
       }

       // Step 2: Request an API token
       tokenName := fmt.Sprintf("hm-cli-%s", hostname())
       tokenURL := controllerURL + "/api_tokens"
       tokenForm := url.Values{}
       tokenForm.Set("name", tokenName)

       tokenResp, err := client.PostForm(tokenURL, tokenForm)
       if err != nil {
           return fmt.Errorf("token creation request failed: %w", err)
       }
       defer tokenResp.Body.Close()

       if tokenResp.StatusCode != http.StatusCreated {
           return errExit{code: 1, msg: "failed to create API token"}
       }

       var tokenResult struct {
           Token string `json:"token"`
           Name  string `json:"name"`
       }
       if err := json.NewDecoder(tokenResp.Body).Decode(&tokenResult); err != nil {
           return fmt.Errorf("parsing token response: %w", err)
       }

       // Step 3: Save credentials
       creds := &credentials.Credentials{
           Token:         tokenResult.Token,
           Name:          tokenResult.Name,
           User:          email,
           ControllerURL: controllerURL,
       }
       if err := credentials.Save(creds); err != nil {
           return fmt.Errorf("saving credentials: %w", err)
       }

       fmt.Fprintf(stdout, "Authenticated as %s\n", email)
       fmt.Fprintf(stdout, "Token stored at %s\n", credentials.Path())
       return nil
   }

   // runAuthLoginSSO implements the browser-redirect flow for SAML and OIDC auth.
   //
   // Flow:
   //  1. Start a temporary local HTTP server on a random port (the callback server).
   //  2. Open the controller's /auth/cli endpoint in the default browser, passing the
   //     callback URL as a query parameter.
   //  3. The controller completes the SSO flow, issues an API token, and redirects
   //     the browser to the callback URL with the token and user details as query params.
   //  4. The callback server receives the redirect, extracts the token, stores credentials,
   //     and shuts down.
   func runAuthLoginSSO(ctx context.Context, stdout, stderr io.Writer, controllerURL string) error {
       // Channel through which the callback handler passes the received credentials.
       credsCh := make(chan *credentials.Credentials, 1)
       errCh := make(chan error, 1)

       // Pick a random available port.
       listener, err := net.Listen("tcp", "127.0.0.1:0")
       if err != nil {
           return fmt.Errorf("starting callback server: %w", err)
       }
       port := listener.Addr().(*net.TCPAddr).Port
       callbackURL := fmt.Sprintf("http://localhost:%d/callback", port)

       // Start the callback HTTP server.
       mux := http.NewServeMux()
       server := &http.Server{Handler: mux}
       mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
           token := r.URL.Query().Get("token")
           name := r.URL.Query().Get("name")
           user := r.URL.Query().Get("user")
           if token == "" || user == "" {
               http.Error(w, "missing token or user in callback", http.StatusBadRequest)
               errCh <- fmt.Errorf("controller callback missing required parameters")
               return
           }
           fmt.Fprintln(w, "Authentication successful. You may close this tab.")
           credsCh <- &credentials.Credentials{
               Token:         token,
               Name:          name,
               User:          user,
               ControllerURL: controllerURL,
           }
           // Shut down the server after responding.
           go func() { _ = server.Shutdown(context.Background()) }()
       })

       go func() {
           if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
               errCh <- fmt.Errorf("callback server error: %w", err)
           }
       }()

       // Open the browser to the controller's CLI login endpoint.
       loginURL := fmt.Sprintf("%s/auth/cli?callback=%s", controllerURL, url.QueryEscape(callbackURL))
       fmt.Fprintf(stdout, "Opening browser to: %s\n", loginURL)
       if err := openBrowser(loginURL); err != nil {
           fmt.Fprintf(stderr, "Could not open browser automatically. Visit the URL above to complete login.\n")
       }

       // Wait for the callback or context cancellation (30-second timeout).
       timeoutCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
       defer cancel()

       select {
       case creds := <-credsCh:
           if err := credentials.Save(creds); err != nil {
               return fmt.Errorf("saving credentials: %w", err)
           }
           fmt.Fprintf(stdout, "Authenticated as %s\n", creds.User)
           fmt.Fprintf(stdout, "Token stored at %s\n", credentials.Path())
           return nil
       case err := <-errCh:
           return err
       case <-timeoutCtx.Done():
           _ = server.Shutdown(context.Background())
           return errExit{code: 1, msg: "timed out waiting for browser authentication"}
       }
   }

   // openBrowser opens the given URL in the operator's default browser.
   func openBrowser(rawURL string) error {
       var cmd *exec.Cmd
       switch runtime.GOOS {
       case "darwin":
           cmd = exec.Command("open", rawURL)
       case "windows":
           cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
       default: // linux and others
           cmd = exec.Command("xdg-open", rawURL)
       }
       return cmd.Start()
   }

   func hostname() string {
       h, _ := os.Hostname()
       if h == "" {
           return "unknown"
       }
       return h
   }
   ```

6. Controller-side: add the `GET /auth/cli` endpoint that initiates the SSO flow for CLI clients and, after the SSO callback, issues a token and redirects to the callback URL. Add this to `OmniauthCallbacksController` or a dedicated `CliAuthController`.

   Route (add to `config/routes.rb`):
   ```ruby
   get "auth/cli", to: "cli_auth#initiate"
   ```

   Controller (`app/controllers/cli_auth_controller.rb`):
   ```ruby
   class CliAuthController < ApplicationController
     skip_before_action :require_authentication
     skip_before_action :enforce_ip_allowlist

     # Stores the CLI callback URL in the session and redirects to the SSO provider.
     # The OmniauthCallbacksController#callback action reads :cli_callback_url from
     # the session after SSO completes and, if present, issues a token and redirects
     # back to the CLI instead of the browser dashboard.
     def initiate
       callback = params.require(:callback)
       # Validate that the callback is a localhost URL to prevent open redirect.
       uri = URI.parse(callback)
       unless uri.host == "localhost" || uri.host == "127.0.0.1"
         render plain: "Invalid callback host — must be localhost", status: :bad_request
         return
       end
       session[:cli_callback_url] = callback
       adapter = Rails.application.config.auth_adapter
       redirect_to "/auth/#{adapter.provider_name}", allow_other_host: true
     end
   end
   ```

   Update `OmniauthCallbacksController#callback` to handle the CLI flow when `:cli_callback_url` is present in the session:
   ```ruby
   def callback
     adapter = Rails.application.config.auth_adapter
     user = adapter.authenticate(request)

     if user
       user.update!(last_login_at: Time.current, last_login_ip: request.remote_ip)
       session[:admin_user_id] = user.id

       if (cli_callback = session.delete(:cli_callback_url))
         # CLI SSO flow: issue a token and redirect back to the local callback server.
         plaintext = SecureRandom.hex(32)
         digest = Digest::SHA256.hexdigest(plaintext)
         token_name = "hm-cli-sso"
         user.api_tokens.create!(name: token_name, token_digest: digest)

         callback_uri = URI.parse(cli_callback)
         callback_uri.query = URI.encode_www_form(token: plaintext, name: token_name, user: user.email)
         redirect_to callback_uri.to_s, allow_other_host: true
       else
         redirect_to root_path, notice: "Signed in via #{adapter.provider_name.upcase}"
       end
     else
       session.delete(:cli_callback_url)
       redirect_to new_session_path, alert: "SSO authentication failed"
     end
   end
   ```

   Write request specs (`spec/requests/cli_auth_spec.rb`) covering:
   - `GET /auth/cli?callback=http://localhost:9999/callback` stores callback URL in session and redirects to `/auth/{provider}`
   - Rejects non-localhost callback URLs with 400
   - After SSO callback with `:cli_callback_url` in session: creates an API token, redirects to callback URL with `token`, `name`, and `user` params
   - After SSO callback without `:cli_callback_url`: normal browser redirect to root (no regression)

7. Register in `root.go`:
   ```go
   root.AddCommand(newAuthCmd())
   ```

8. Write integration tests (`cli/cmd/hm/auth_test.go`) using `httptest.Server` to simulate the controller:
   - `TestAuthLoginLocal_StoresToken`: verifies email/password flow, credentials written with mode 0600, `Name` field populated
   - `TestAuthLoginLocal_BadCredentials`: server returns 422, verifies exit 1 with message
   - `TestAuthLoginSSO_ReceivesToken`: httptest server simulates `/auth/strategy` returning `"saml"` and then serves a `/auth/cli` redirect; test drives the SSO callback by calling the local callback server URL directly with token params; verifies credentials stored
   - `TestAuthLoginSSO_Timeout`: httptest server never calls back; verify timeout path exits with code 1

9. Run `go test -run TestAuthLogin ./cmd/hm/...` — verify GREEN.

10. Commit: "Add hm auth login with local and SSO browser callback flows"

---

### Task 20: CLI `hm auth logout` and `hm auth whoami` Commands

**Satisfies:** REQ-114, REQ-115

**Depends on:** Task 19 (auth command group, credentials package)

**Files:**
- Modify: `cli/cmd/hm/auth.go` (add logout and whoami implementations)
- Modify: `cli/cmd/hm/auth_test.go` (add tests)

**Steps:**

1. Add `newAuthLogoutCmd()` implementation:
   ```go
   func newAuthLogoutCmd() *cobra.Command {
       return &cobra.Command{
           Use:   "logout",
           Short: "Revoke the stored token and remove credentials",
           RunE: func(cmd *cobra.Command, _ []string) error {
               return runAuthLogout(cmd.Context(), os.Stdout, os.Stderr)
           },
       }
   }

   func runAuthLogout(ctx context.Context, stdout, stderr io.Writer) error {
       creds, err := credentials.Load()
       if err != nil {
           // No credentials file — nothing to do
           fmt.Fprintln(stdout, "No credentials found — already logged out.")
           return nil
       }

       // Revoke the token on the controller
       client := &http.Client{}
       req, err := http.NewRequestWithContext(ctx, http.MethodDelete, creds.ControllerURL+"/api_tokens/current", nil)
       if err == nil {
           req.Header.Set("Authorization", "Bearer "+creds.Token)
           resp, err := client.Do(req)
           if err != nil {
               fmt.Fprintf(stderr, "Warning: could not revoke token on controller: %v\n", err)
           } else {
               resp.Body.Close()
               if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
                   fmt.Fprintf(stderr, "Warning: token revocation returned HTTP %d\n", resp.StatusCode)
               }
           }
       }

       // Remove local credentials
       if err := credentials.Remove(); err != nil {
           return fmt.Errorf("removing credentials file: %w", err)
       }

       fmt.Fprintln(stdout, "Logged out successfully.")
       return nil
   }
   ```

2. Add `newAuthWhoamiCmd()` implementation:
   ```go
   func newAuthWhoamiCmd() *cobra.Command {
       return &cobra.Command{
           Use:   "whoami",
           Short: "Print the currently authenticated user",
           RunE: func(cmd *cobra.Command, _ []string) error {
               return runAuthWhoami(os.Stdout, os.Stderr)
           },
       }
   }

   func runAuthWhoami(stdout, stderr io.Writer) error {
       creds, err := credentials.Load()
       if err != nil {
           fmt.Fprintln(stderr, "Not authenticated")
           return errExit{code: 1, msg: "Not authenticated"}
       }
       fmt.Fprintf(stdout, "Authenticated as: %s\n", creds.User)
       fmt.Fprintf(stdout, "Token name: %s\n", creds.Name)
       fmt.Fprintf(stdout, "Controller: %s\n", creds.ControllerURL)
       return nil
   }
   ```

3. Write tests:
   - `TestAuthWhoami_WithCredentials`: writes credentials file (with `Name` field), verifies output contains email and token name
   - `TestAuthWhoami_WithoutCredentials`: no file exists, verifies stderr "Not authenticated", exit 1
   - `TestAuthLogout_RevokesAndRemoves`: sets up httptest server, verifies `DELETE /api_tokens/current` called with correct bearer token, file removed
   - `TestAuthLogout_NoCredentials`: no file, prints "already logged out", no error

4. Run `go test -run TestAuth ./cmd/hm/...` — verify GREEN.

5. Commit: "Add hm auth logout (token revocation) and hm auth whoami commands"

---

### Task 21: Bearer Token Injection in CLI HTTP Client

**Satisfies:** REQ-116, REQ-117

**Depends on:** Task 19 (credentials package), existing CLI commands (M1 complete)

**Files:**
- Create: `cli/internal/controllerc/client.go`
- Create: `cli/internal/controllerc/client_test.go`
- Modify: `cli/cmd/hm/root.go` (add auth error handling helper)

**Steps:**

1. Create controller HTTP client (`cli/internal/controllerc/client.go`):
   ```go
   package controllerc

   import (
       "fmt"
       "net/http"
       "os"

       "github.com/kazw/docker-deployment/cli/internal/credentials"
   )

   // Client wraps http.Client with automatic bearer token injection.
   type Client struct {
       HTTPClient *http.Client
       creds      *credentials.Credentials
   }

   // New creates a Client that reads credentials from the standard path.
   // Returns an error if no credentials file exists.
   func New() (*Client, error) {
       creds, err := credentials.Load()
       if err != nil {
           return nil, fmt.Errorf("authentication required — run `hm auth login` first")
       }
       return &Client{
           HTTPClient: &http.Client{},
           creds:      creds,
       }, nil
   }

   // BaseURL returns the controller URL from stored credentials.
   func (c *Client) BaseURL() string {
       return c.creds.ControllerURL
   }

   // Do executes an HTTP request with the bearer token injected.
   // If the response is 401, it prints an auth-required message to stderr
   // and returns an AuthError.
   func (c *Client) Do(req *http.Request) (*http.Response, error) {
       req.Header.Set("Authorization", "Bearer "+c.creds.Token)
       resp, err := c.HTTPClient.Do(req)
       if err != nil {
           return nil, err
       }
       if resp.StatusCode == http.StatusUnauthorized {
           resp.Body.Close()
           fmt.Fprintln(os.Stderr, "Authentication required. Run `hm auth login` first.")
           return nil, &AuthError{}
       }
       return resp, nil
   }

   // AuthError indicates that the controller rejected the token.
   type AuthError struct{}

   func (e *AuthError) Error() string {
       return "authentication required"
   }
   ```

2. Write unit tests (`cli/internal/controllerc/client_test.go`):
   - `TestClient_InjectsBearer`: httptest server, verifies Authorization header present
   - `TestClient_Returns401AsAuthError`: httptest server returns 401, verifies AuthError and stderr message
   - `TestNew_ReturnsErrorWhenNoCredentials`: no credentials file, verifies error message

3. Add auth error handling helper to `root.go`:
   ```go
   func handleAuthErr(err error) error {
       var authErr *controllerc.AuthError
       if errors.As(err, &authErr) {
           return errExit{code: 1, msg: "Authentication required. Run `hm auth login` first."}
       }
       return err
   }
   ```

4. Run `go test -run TestClient ./internal/controllerc/...` — verify GREEN.

5. Run full CLI test suite: `go test ./...` — verify GREEN.

6. Commit: "Add controllerc package with bearer token injection and 401 handling"

---

## Verification Checklist

Run after all tasks complete. Every item must pass before M2 is marked complete.

### Unit Tests

- [ ] `bin/rails spec` — all specs pass (0 failures)
- [ ] AdminUser model: validations, has_secure_password, sso_user?, indexes
- [ ] AuthenticationPort: raises NotImplementedError for all methods
- [ ] LocalAuthAdapter: authenticates, rejects wrong password, guards SSO users
- [ ] SamlAuthAdapter: JIT provisions, updates email, returns nil without auth hash
- [ ] OidcAuthAdapter: JIT provisions, updates email, returns nil without auth hash
- [ ] Shared examples: all three adapters satisfy port compliance
- [ ] ApiToken model: expired?, authenticate (valid/expired/invalid), unique digest index
- [ ] `go test ./...` — all Go tests pass (credentials package, controllerc, auth commands)

### Request Tests

- [ ] Unauthenticated request → redirect to login
- [ ] Authenticated request → proceeds
- [ ] IP allowlist: disabled → all pass; enabled → blocks disallowed IPs (403)
- [ ] Login success → session set, redirects, updates user fields
- [ ] Login failure → 422, flash alert, increments failed_attempts
- [ ] SSO mode → redirects to /auth/{provider}
- [ ] Logout → resets session, redirects
- [ ] Rate limit: 6th IP request → 429; 11th email request → 429
- [ ] OmniAuth callback success → session set, redirects with notice
- [ ] OmniAuth callback failure → redirects with alert
- [ ] OmniAuth failure route → redirects with message
- [ ] POST /api_tokens → 201 with plaintext token in response
- [ ] POST /api_tokens stores SHA-256 digest only (plaintext not persisted)
- [ ] DELETE /api_tokens/:id → 204, token removed
- [ ] DELETE /api_tokens/:id for another user's token → 404
- [ ] DELETE /api_tokens/current with valid bearer token → 204, token destroyed
- [ ] DELETE /api_tokens/current without bearer token → 401
- [ ] Bearer token in Authorization header → authenticates request
- [ ] Invalid bearer token → 401 JSON error
- [ ] Expired bearer token → 401 JSON error
- [ ] No Authorization header → falls back to session auth
- [ ] Bearer auth subject to IP allowlist

### System Tests

- [ ] Full local login flow (Capybara): visit login, fill form, submit, see dashboard
- [ ] Flash messages render in void-alert components
- [ ] SSO mode shows only SSO button (no email/password fields)

### CLI Tests

- [ ] `hm auth login` (local) prompts for email/password, stores token with mode 0600, `Name` field populated
- [ ] `hm auth login` (local) fails gracefully with bad credentials
- [ ] `hm auth login` (SSO) detects SSO strategy, opens browser to `/auth/cli?callback=...`, stores received token
- [ ] `hm auth login` (SSO) times out gracefully if no callback received within 5 minutes
- [ ] `hm auth whoami` prints email and token name when credentials exist
- [ ] `hm auth whoami` prints "Not authenticated" to stderr and exits 1 when no credentials
- [ ] `hm auth logout` calls `DELETE /api_tokens/current` with bearer token, removes credentials file
- [ ] `controllerc.Client` injects Bearer header on all requests
- [ ] `controllerc.Client` returns AuthError on HTTP 401

### Deployment Tests

- [ ] `docker build -t harbour-master:latest .` succeeds
- [ ] Runtime image runs as UID 1000
- [ ] Runtime image does not contain build-essential/git/pkg-config
- [ ] `bin/docker-entrypoint` is syntactically valid bash
- [ ] `bin/docker-entrypoint` pg_isready targets correct host (`-h db`)
- [ ] `docker-stack.yml` passes `docker compose config` validation
- [ ] `GET /up` returns 200 (health endpoint exists)
- [ ] `init-admin-db.sql` contains exactly the required SQL statements
- [ ] `admin:create_user` rake task creates user successfully

### Requirement Traceability

| REQ | Task | Verified By |
|-----|------|-------------|
| REQ-1 to REQ-8 | Task 1 | Model spec |
| REQ-9 to REQ-10 | Task 2 | Port spec |
| REQ-11 to REQ-15 | Task 3 | Adapter spec |
| REQ-16 to REQ-25 | Task 4 | Adapter specs |
| REQ-26 | Task 4 | Adapter specs (JIT provisioning random password) |
| REQ-27 | Task 3 | LocalAuthAdapter spec (SSO user guard) |
| REQ-28 to REQ-31 | Task 5 | Initializer spec |
| REQ-32 to REQ-36 | Task 5 | Initializer spec + manual SSO test |
| REQ-37 to REQ-43 | Task 8 | Sessions request spec |
| REQ-44 to REQ-49 | Task 9 | OmniAuth callbacks request spec |
| REQ-50 to REQ-57 | Task 6 | Auth + IP allowlist request specs |
| REQ-58 to REQ-62 | Task 7 | Rate limiter spec |
| REQ-63 to REQ-66 | Task 15 | Rake task spec |
| REQ-67 to REQ-70 | Task 10 | System spec |
| REQ-71 to REQ-72 | Task 9 | Routing spec |
| REQ-73 to REQ-78 | Task 11 | Docker build verification |
| REQ-79 to REQ-88 | Task 13 | docker-stack.yml validation |
| REQ-89 to REQ-91 | Task 14 | SQL file content check |
| REQ-92 to REQ-93 | Task 12, 13 | Entrypoint + stack config |
| REQ-94 | Task 12 | Entrypoint script review |
| REQ-95 to REQ-100 | Task 16 | ApiToken model spec |
| REQ-101 to REQ-104 | Task 17 | ApiTokensController request spec (create, destroy, destroy_current) |
| REQ-105 to REQ-108 | Task 18 | Bearer auth request spec |
| REQ-109 to REQ-113 | Task 19 | CLI auth login tests (local + SSO flows) + credentials test |
| REQ-114 | Task 20 | CLI auth logout test (DELETE /api_tokens/current) |
| REQ-115 | Task 20 | CLI auth whoami test (email + token name output) |
| REQ-116 to REQ-117 | Task 21 | controllerc client test |

### Manual Verification (post-deploy)

- [ ] `docker stack deploy` with controller succeeds
- [ ] Controller healthcheck passes (`curl http://localhost:3000/up`)
- [ ] Traefik routes `admin.APP_DOMAIN` to controller
- [ ] Login with seeded user works end-to-end
- [ ] Rate limiting triggers after threshold
- [ ] IP allowlist blocks external IPs when configured
- [ ] `hm auth login` (local auth) against running controller succeeds and token is stored
- [ ] `hm auth login` (SSO auth) opens browser, completes SSO flow, token stored automatically
- [ ] `hm auth whoami` shows correct email and token name after login
- [ ] Bearer-authenticated request to protected endpoint succeeds
- [ ] `hm auth logout` revokes token via `DELETE /api_tokens/current` (subsequent bearer request returns 401)
