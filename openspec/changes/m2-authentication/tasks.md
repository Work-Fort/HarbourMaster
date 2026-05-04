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

Implementation breakdown for the `authentication` capability (94 REQs). Tasks are organized into three sub-plans that each deliver testable functionality independently:

- **Plan A (Tasks 1-5):** Domain + Infrastructure layer — Model, port, adapters, initializers, session store
- **Plan B (Tasks 6-10):** Web layer — Controllers, views, routes, rate limiting, application filters
- **Plan C (Tasks 11-15):** Deployment layer — Dockerfile, docker-stack.yml, entrypoint, DB init, rake task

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

### System Tests

- [ ] Full local login flow (Capybara): visit login, fill form, submit, see dashboard
- [ ] Flash messages render in void-alert components
- [ ] SSO mode shows only SSO button (no email/password fields)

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

### Manual Verification (post-deploy)

- [ ] `docker stack deploy` with controller succeeds
- [ ] Controller healthcheck passes (`curl http://localhost:3000/up`)
- [ ] Traefik routes `admin.APP_DOMAIN` to controller
- [ ] Login with seeded user works end-to-end
- [ ] Rate limiting triggers after threshold
- [ ] IP allowlist blocks external IPs when configured
