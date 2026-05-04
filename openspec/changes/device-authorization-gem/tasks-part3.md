---
type: plan
step: "2.1c"
title: "omniauth-device_authorization gem — Rails Integration (Railtie)"
status: draft
assessment_status: needed
revision: 4
provenance:
  source: roadmap
  roadmap_step: "2"
dates:
  created: 2026-05-04T14:00:00-06:00
  updated: 2026-05-04T20:00:00-06:00
  approved: ""
  completed: ""
related_plans: ["tasks-part1", "tasks-part2"]
---

# omniauth-device_authorization Gem — Part 3: Rails Integration (Railtie)

Adds the optional Railtie that auto-configures the middleware for Rails applications, including CSRF auto-configuration using `ActionController::RequestForgeryProtection`. After this plan, the gem is fully usable in both standalone Rack apps and Rails applications.

All build/test commands use `bundle exec rspec`. TDD flow: write failing test, verify fail, implement, verify pass, commit.

> **Working directory:** `gems/omniauth-device_authorization/`
> **Depends on:** Part 1 and Part 2 must be complete.
>
> **Rails 7.2 API constraints (verified against actionpack 7.2.0 / railties 7.2.0 source):**
> 1. `Rails::Configuration::MiddlewareStackProxy` (returned by `app.middleware` during initializer execution) is a command recorder. It exposes only `insert_before`, `insert_after`, `swap`, `use`, `delete`, `move_before`, `move_after`, `unshift`, `merge_into`, and `+`. There is NO `middlewares` reader at initializer time. The actual `ActionDispatch::MiddlewareStack` is built lazily on first `Rails.application` access.
> 2. `ActionDispatch::MiddlewareStack#index_of` (called from `insert_after` / `insert_before`) invokes `klass.name` on the target argument. `String#name` does NOT exist; passing a string raises `NoMethodError`. Insertion targets MUST be class constants.
> 3. `commit_csrf_token(request)` is PUBLIC (defined at line 346, before the module-level `private` keyword at line 355 of `actionpack/lib/action_controller/metal/request_forgery_protection.rb` v7.2.0). `form_authenticity_token` (line 461) and `valid_authenticity_token?` (line 488) are PRIVATE. The plan re-publishes them via `public` declarations on `CsrfHelper` to avoid `NoMethodError: private method`.
> 4. `Rails::Application::Configuration#session_store` reader resolves a Symbol via `ActionDispatch::Session.resolve_store` and returns the resolved CLASS (e.g. `ActionDispatch::Session::CookieStore`), not the Symbol that was written. The plan's `pick_session_middleware_class` matches `when Class` for the live reader and the legacy Symbol arms exist only as a defensive fallback for direct callers that bypass the reader (documented in the source).
> 5. Railtie initializers run by default BEFORE Rails' `:load_config_initializers` step. A Railtie initializer that reads `app.config.<your_namespace>` MUST declare `after: :load_config_initializers` if the host is expected to populate values from `config/initializers/*.rb` (the canonical Rails idiom — see Devise's `devise.omniauth` initializer for an in-the-wild example). Without this ordering, the host's initializer values silently fail to propagate.
>
> The Railtie design below works within these constraints by probing `Rails.application.config` (api_only, session_store) to decide insertion strategy, by using class constants for `insert_after` targets, and by ordering both initializers explicitly via `after:` / `before:` so values written in `config/initializers/device_authorization.rb` reach the gem before middleware insertion.

---

## Prerequisites

1. Parts 1 and 2 complete: full gem with all endpoints, callbacks, middleware, integration tests, README.
2. `bundle exec rspec` passes for all Part 1 + Part 2 specs.
3. `combustion` (~> 1.5) and `rails` (>= 7.2) are in the Gemfile dev group (set up in Part 1).

---

## Task 1: Railtie with CSRF Auto-Configuration

**Satisfies:** REQ-4, REQ-48, REQ-49, REQ-50, REQ-51

**Depends on:** Parts 1 and 2

**Files:**
- Create: `lib/omniauth/device_authorization/railtie.rb`
- Create: `lib/omniauth/device_authorization/csrf_helper.rb`
- Modify: `lib/omniauth-device_authorization.rb` (conditional require)
- Create: `spec/omniauth/device_authorization/railtie_spec.rb`
- Create: `spec/omniauth/device_authorization/railtie_insert_spec.rb`
- Create: `spec/rails_helper.rb`
- Create: `spec/integration/railtie_spec.rb`
- Create: `spec/internal/config/routes.rb`
- Create: `spec/internal/config/initializers/device_authorization.rb` (canary for `after: :load_config_initializers`)
- Create: `spec/internal/app/controllers/application_controller.rb`

### Step 1: Write conditional loading unit spec

Create `spec/omniauth/device_authorization/railtie_spec.rb`:
- When `Rails::Railtie` is NOT defined: requiring the railtie file does not raise (REQ-51)
- The file uses `if defined?(Rails::Railtie)` guard

### Step 2: Create combustion test infrastructure

**rails_helper.rb:** Initialize combustion with `:action_controller` only — the gem has no ActiveRecord models so `:active_record` is intentionally omitted, and Combustion 1.5 only loads files for the modules requested. Configure `device_authorization.verification_uri = "https://app.example.test/device/verify"` and `device_authorization.authentication_url = "/auth/login"` plus the session middleware so `ActionDispatch::Session::CookieStore` is functional.

```ruby
# spec/rails_helper.rb
ENV["RAILS_ENV"] ||= "test"
require "combustion"
require "rack/test"

Combustion.path = "spec/internal"
Combustion.initialize! :action_controller do
  # Combustion's Application class already sets `secret_key_base = SecureRandom.hex`
  # in its constructor. We override with a deterministic value so masked CSRF
  # token failures during debugging are reproducible across runs.
  config.secret_key_base = "test" * 16

  # Combustion 1.5's ActionController configurer sets
  # `allow_forgery_protection = false` for ergonomic test setups. We re-enable
  # it explicitly so CSRF round-trip tests in Step 3 exercise the same path
  # as production. The gem's middleware-level CSRF check is independent of
  # this flag, but flipping it here prevents drift if Rails internals change.
  config.action_controller.allow_forgery_protection = true

  config.session_store :cookie_store, key: "_da_test_session"
  config.middleware.use ActionDispatch::Cookies
  config.middleware.use ActionDispatch::Session::CookieStore, key: "_da_test_session"

  config.device_authorization.verification_uri = "https://app.example.test/device/verify"
  config.device_authorization.authentication_url = "/auth/login"
end
```

The integration spec uses `Rack::Test::Methods` directly against `Rails.application`, so the `rspec/rails` require is intentionally omitted. Smaller footprint and one fewer dev dependency to manage.

**spec/internal/ structure:** only files needed by `:action_controller`:

- `config/routes.rb` — empty `Rails.application.routes.draw {}`.
- `config/initializers/device_authorization.rb` — sets `Rails.application.config.device_authorization.path_prefix = "/dev-auth"`. This file is the canary fixture for the `after: :load_config_initializers` ordering. Combustion runs `:load_config_initializers` like a real Rails app, so this initializer fires AFTER the gem's Railtie definition and BEFORE the gem's configure initializer (because of the `after:` option on the latter). If the ordering ever regresses, the integration spec asserting `OmniAuth::DeviceAuthorization.configuration.path_prefix == "/dev-auth"` fails.
- `app/controllers/application_controller.rb` — minimal `ApplicationController < ActionController::Base`.

No `database.yml` or `db/schema.rb` is needed; ActiveRecord is not initialized. If a future test wants AR (for instance, to verify a custom AR-backed storage backend), add them at that point.

### Step 3: Write combustion-based integration spec and unit-level fallback spec

Create `spec/integration/railtie_spec.rb`. Use `Rack::Test::Methods` against `Rails.application` so the full middleware stack (including `ActionDispatch::Cookies`, `ActionDispatch::Session::CookieStore`, and the gem's middleware) runs end-to-end.

**Middleware insertion (REQ-48) — full Rails app via combustion:**

After Rails boot, `Rails.application.middleware` returns the actual `ActionDispatch::MiddlewareStack` (not the proxy), which DOES respond to enumeration via `each` / `to_a`. Use that to assert position:

```ruby
it "inserts the gem middleware after ActionDispatch::Session::CookieStore" do
  classes = Rails.application.middleware.map(&:klass)
  session_idx = classes.index(ActionDispatch::Session::CookieStore)
  gem_idx = classes.index(OmniAuth::DeviceAuthorization::Middleware)
  expect(session_idx).not_to be_nil
  expect(gem_idx).not_to be_nil
  expect(gem_idx).to be > session_idx
end
```

`#klass` is the documented public method on `ActionDispatch::MiddlewareStack::Middleware` items; the post-boot stack is the real `MiddlewareStack` and is safe to traverse.

**API-only / no-session app handling (REQ-48 fallback) — unit-level test, NOT a second combustion harness:**

Combustion's `Combustion.initialize!` builds a single `Combustion::Application < Rails::Application`. Rails applications are singletons (`Rails.application`); a second `Combustion.initialize!` in the same process would fail or no-op. The fallback path is therefore covered by a unit spec that drives `Railtie.insert_middleware` directly with a stubbed `app` object.

```ruby
# spec/omniauth/device_authorization/railtie_insert_spec.rb
RSpec.describe OmniAuth::DeviceAuthorization::Railtie, "#insert_middleware" do
  let(:proxy)  { instance_double(Rails::Configuration::MiddlewareStackProxy) }
  let(:config) { OpenStruct.new(api_only: api_only, session_store: session_store) }
  let(:app)    { OpenStruct.new(middleware: proxy, config: config) }

  context "full Rails app (api_only=false, session_store=:cookie_store)" do
    let(:api_only) { false }
    let(:session_store) { :cookie_store }

    it "inserts after ActionDispatch::Session::CookieStore" do
      expect(proxy).to receive(:insert_after)
        .with(ActionDispatch::Session::CookieStore, OmniAuth::DeviceAuthorization::Middleware)
      described_class.insert_middleware(app)
    end
  end

  context "api-only app (api_only=true)" do
    let(:api_only) { true }
    let(:session_store) { nil }

    it "appends to the end of the stack and warns" do
      expect(proxy).to receive(:use).with(OmniAuth::DeviceAuthorization::Middleware)
      expect(Rails.logger).to receive(:warn).with(/No session middleware detected/)
      described_class.insert_middleware(app)
    end
  end

  context "active_record session store (real Rails reader returns a class)" do
    # `Rails::Application::Configuration#session_store` resolves the Symbol via
    # `ActionDispatch::Session.resolve_store(:active_record_store)` and returns
    # the resolved class. This stub matches what the live reader returns rather
    # than the Symbol the host wrote into the writer.
    let(:api_only) { false }
    let(:active_record_store_class) { Class.new }
    let(:session_store) { active_record_store_class }

    it "inserts after the resolved session store class" do
      expect(proxy).to receive(:insert_after)
        .with(active_record_store_class, OmniAuth::DeviceAuthorization::Middleware)
      described_class.insert_middleware(app)
    end
  end

  context "session_store reader returns nil (e.g. session middleware disabled)" do
    let(:api_only) { false }
    let(:session_store) { nil }

    it "appends to the end of the stack and warns when CookieStore is loaded as fallback" do
      # When the reader returns nil but the app is not api-only, the source
      # falls back to CookieStore if the constant is loaded; in this stubbed
      # environment ActionDispatch::Session::CookieStore IS loaded (combustion
      # boot in rails_helper triggered it), so the fallback insert_after fires.
      expect(proxy).to receive(:insert_after)
        .with(ActionDispatch::Session::CookieStore, OmniAuth::DeviceAuthorization::Middleware)
      described_class.insert_middleware(app)
    end
  end
end
```

The unit test exercises the probe-based decision logic in isolation. The combustion integration spec covers the happy-path full-Rails case end-to-end. Together they cover REQ-48's primary path and the api-only fallback without needing two combustion harnesses.

Document in both specs that api-only Rails apps SHOULD configure `csrf_token_generator` / `csrf_token_validator` manually, and the README cross-references this.

**Configuration propagation (REQ-49):**

- `verification_uri` from `Rails.application.config.device_authorization` propagates to `OmniAuth::DeviceAuthorization.configuration.verification_uri` after boot.
- `authentication_url` propagates correctly.
- An attribute that is NOT set on `Rails.application.config.device_authorization` (neither in `Combustion.initialize!` nor in any `config/initializers/*.rb`) does NOT call the configure-DSL setter (verified by asserting an unset attribute such as `expires_in` keeps its default `900` — i.e. the default is preserved, not overwritten with `nil`). `path_prefix` is set by the canary fixture below, so use a different attribute for this default-preservation check.

**User-initializer path (REQ-49) — load-bearing test for `after: :load_config_initializers`:**

The combustion `Combustion.initialize!` block writes config at the application-config layer, which Rails sets up BEFORE Railtie initializers run. That path does not exercise the documented user-facing pattern (writing config in `config/initializers/device_authorization.rb`), and it does not catch the failure mode where the gem's configure initializer ran before `:load_config_initializers`.

The integration spec MUST include a fixture `spec/internal/config/initializers/device_authorization.rb` that writes a value `Combustion.initialize!` did NOT set, and assert that value reaches `OmniAuth::DeviceAuthorization.configuration` after boot. This is the only test that proves the `after: :load_config_initializers` ordering is wired correctly. Without it, removing the `after:` option from the source would still pass the rest of the suite — a silent regression that breaks every README-following user.

```ruby
# spec/integration/railtie_spec.rb (excerpt — alongside the existing post-boot spec)

describe "configuration set via config/initializers/*.rb" do
  it "propagates to OmniAuth::DeviceAuthorization.configuration after boot" do
    # `path_prefix` is intentionally NOT set inside `Combustion.initialize!`,
    # so its only path to the gem config is through the
    # spec/internal/config/initializers/device_authorization.rb fixture.
    # If the gem's configure initializer ran before `:load_config_initializers`,
    # the assertion below fails because the fixture's write happens later.
    expect(OmniAuth::DeviceAuthorization.configuration.path_prefix).to eq("/dev-auth")
  end
end
```

The fixture file:

```ruby
# spec/internal/config/initializers/device_authorization.rb
Rails.application.config.device_authorization.path_prefix = "/dev-auth"
```

Add `path_prefix` to the verification checklist's "config propagation via user initializer" item so the assessor and TPM know which attribute is the canary for the ordering guarantee.

**CSRF auto-configuration (REQ-50):**

Test the **generator** end-to-end using a real GET request:

- Issue `GET /device/verify` through `Rack::Test`. Parse the rendered HTML and extract the hidden input's `value`. Assert the value is a non-empty string (proves `form_authenticity_token` ran successfully without `NoMethodError` and produced a token from a populated session).

Test the **validator** via a GET → POST round-trip (this is the load-bearing CSRF test):

1. `GET /device/verify` — store the response cookies and extract the masked CSRF token from the hidden input.
2. `POST /device/verify` with `user_code=ABCD-1234`, the masked CSRF token in the `csrf_token` form field, and the cookies from step 1 included in the request.
3. Assert the response is NOT 403 (the validator accepted the token). Because `ABCD-1234` does not exist in storage in this spec, the response will be the verification page with "Invalid or expired code" — a 200 HTML page, not a 403. Assert `last_response.status` is 200 and the body contains "Invalid or expired code". The 200 OK proves CSRF passed.
4. Negative case: repeat the POST WITHOUT a CSRF token (or with a tampered token) and assert 403.

The round-trip test is the only test that exercises `commit_csrf_token` correctly — a unit-level "generator returns a string" test passes even when the token is never persisted to the session. Mark this spec block with a comment explaining its load-bearing purpose so future maintainers don't simplify it away.

**CSRF override behavior (REQ-50 "unless explicitly overridden"):**

- In an isolated example (use `before(:each)` with `OmniAuth::DeviceAuthorization.reset_configuration!` and a fresh combustion-style app config object), configure `app.config.device_authorization.csrf_token_generator = ->(_env) { "custom-token" }` and re-run the configure initializer; assert `OmniAuth::DeviceAuthorization.configuration.csrf_token_generator.call({})` returns `"custom-token"`. The Railtie did NOT overwrite the host's value.
- Repeat for `csrf_token_validator`.
- Explicit-nil opt-out: configure `app.config.device_authorization.csrf_token_generator = nil` and run the initializer; assert `OmniAuth::DeviceAuthorization.configuration.csrf_token_generator` is `nil` (NOT replaced with the auto-config callable). Same for the validator. This honors a host-app's deliberate opt-out (e.g., the gem is mounted under an existing CSRF gateway).

**Endpoint routing through Rails:**

- `POST /device/authorize` returns 200 with `device_code` in JSON body.
- `GET /device/verify` returns 200 with form HTML containing a hidden `csrf_token` field.

### Step 4: Run unit spec — verify RED

At this point, no railtie source file exists. The conditional-loading spec (Step 1) requires the file under guard, so it cannot yet load.

Run: `bundle exec rspec spec/omniauth/device_authorization/railtie_spec.rb`
Expected: RED (file not yet created — `LoadError: cannot load such file`). The TDD ordering is: write specs in Steps 1 and 3 → run RED here → implement in Step 5 → run GREEN in Step 7.

### Step 5: Implement the CsrfHelper and Railtie

**Create `lib/omniauth/device_authorization/csrf_helper.rb`** (separate file so it can be unit-tested in isolation and so `defined?(Rails::Railtie)` guards do not cover it directly — but the file IS only required from the railtie, so no Rails-free environment loads it):

```ruby
require "action_controller"
require "action_dispatch"

module OmniAuth
  module DeviceAuthorization
    # Lightweight wrapper that exposes Rails' CSRF API without a full controller.
    #
    # `form_authenticity_token` and `valid_authenticity_token?` are PRIVATE
    # methods on `ActionController::RequestForgeryProtection`. The
    # `helper_method` declaration in Rails only re-publishes them to view
    # contexts, not to external receivers — calling `helper.form_authenticity_token`
    # raises `NoMethodError`. We re-publish them as public methods inside this
    # class so the lambdas in the Railtie can call them on `helper` directly.
    #
    # CSRF token persistence in Rails 7.1+ is decoupled from generation:
    # `form_authenticity_token` populates `request.env[CSRF_TOKEN]` but the
    # token is only written to the session by `commit_csrf_token(request)`,
    # which the controller lifecycle normally calls after the action returns.
    # Because we run inside Rack middleware (no controller lifecycle), we MUST
    # call `commit_csrf_token` ourselves immediately after generating a token,
    # otherwise the masked token rendered into the verify page won't unmask
    # against any real_csrf_token on the subsequent POST.
    class CsrfHelper
      include ActionController::RequestForgeryProtection

      public :form_authenticity_token, :valid_authenticity_token?, :commit_csrf_token

      attr_reader :request

      def initialize(env)
        @request = ActionDispatch::Request.new(env)
      end

      def session
        request.session
      end

      def protect_against_forgery?
        true
      end

      def cookie_jar
        request.cookie_jar
      end
    end
  end
end
```

The `public :form_authenticity_token, :valid_authenticity_token?, :commit_csrf_token` declaration explicitly re-publishes the inherited private methods. This documents intent and guards against a Rails change that hardens visibility further. (Equivalent fix: call via `helper.send(:form_authenticity_token)`; we prefer the `public` declaration for readability.)

**Create `lib/omniauth/device_authorization/railtie.rb`** with the `if defined?(Rails::Railtie)` guard per REQ-51:

```ruby
if defined?(Rails::Railtie)
  require_relative "csrf_helper"

  module OmniAuth
    module DeviceAuthorization
      class Railtie < Rails::Railtie
        config.device_authorization = ActiveSupport::OrderedOptions.new

        # Attributes that may be propagated from Rails config to the gem config.
        CONFIG_ATTRS = %i[
          path_prefix expires_in interval verification_uri
          include_verification_uri_complete authentication_url storage
          user_code_generator render_verification_page verification_page_css
          layout csrf_token_generator csrf_token_validator
        ].freeze

        # `after: :load_config_initializers` is load-bearing.
        #
        # Railtie initializers default to running BEFORE Rails'
        # `:load_config_initializers` step — the step that executes
        # `config/initializers/*.rb`. The README directs users to write
        # `Rails.application.config.device_authorization.verification_uri = ...`
        # in such an initializer; without `after: :load_config_initializers`,
        # this initializer would observe an empty `app.config.device_authorization`
        # and the gem would later crash with `ConfigurationError` (REQ-43/REQ-44).
        #
        # This ordering matches the canonical Rails idiom (see Devise's
        # `devise.omniauth` initializer, which uses the same `after:` option for
        # the same reason).
        initializer "omniauth_device_authorization.configure",
                    after: :load_config_initializers do |app|
          railtie_config = app.config.device_authorization
          OmniAuth::DeviceAuthorization.configure do |c|
            CONFIG_ATTRS.each do |attr|
              # Only assign if the host explicitly set the attribute — this
              # preserves gem defaults for unset keys AND honors `nil` opt-outs.
              c.public_send("#{attr}=", railtie_config[attr]) if railtie_config.key?(attr)
            end

            # CSRF auto-configuration: only auto-set when the host did NOT set
            # the key. `key?` is false for unset keys; if the host set a value
            # (including nil for explicit opt-out), the previous block already
            # assigned and the `key?` guards below short-circuit.
            unless railtie_config.key?(:csrf_token_generator)
              c.csrf_token_generator = lambda do |env|
                helper = CsrfHelper.new(env)
                token = helper.form_authenticity_token
                helper.commit_csrf_token(helper.request)
                token
              end
            end

            unless railtie_config.key?(:csrf_token_validator)
              c.csrf_token_validator = lambda do |env, token|
                helper = CsrfHelper.new(env)
                helper.valid_authenticity_token?(helper.session, token)
              end
            end
          end
        end

        # Middleware insertion runs AFTER the configure step (so the gem config
        # is populated) and BEFORE `:build_middleware_stack` (the step that
        # freezes the recorded operations into the live `MiddlewareStack`).
        # `before: :build_middleware_stack` is the same constraint Devise's
        # omniauth initializer uses for its middleware insert.
        initializer "omniauth_device_authorization.middleware",
                    after: "omniauth_device_authorization.configure",
                    before: :build_middleware_stack do |app|
          self.class.insert_middleware(app)
        end

        # The middleware insertion runs at initializer time, when
        # `app.middleware` returns a `Rails::Configuration::MiddlewareStackProxy`
        # — a command recorder that exposes only `insert_after`, `insert_before`,
        # `swap`, `use`, `delete`, `move_before`, `move_after`, `unshift`,
        # `merge_into`. There is NO `middlewares` reader at this point; the
        # actual `ActionDispatch::MiddlewareStack` is built lazily later.
        #
        # We therefore CANNOT inspect the live stack to choose a target.
        # Instead, we probe `Rails.application.config` flags that tell us what
        # the stack will look like when it is built:
        #
        #   - `config.api_only`      → true when generated with `rails new --api`;
        #                               the default stack omits Cookies + Session.
        #   - `config.session_store` → Reader returns the resolved CLASS (e.g.
        #                               `ActionDispatch::Session::CookieStore`),
        #                               NOT the Symbol that was written. Rails
        #                               resolves Symbols via
        #                               `ActionDispatch::Session.resolve_store`
        #                               at write time. The `case` arms below
        #                               match `when Class` for the live reader;
        #                               the Symbol arms are kept for direct
        #                               callers that bypass the resolver
        #                               (e.g. tests stubbing `app.config`).
        #
        # We then pass class CONSTANTS (not strings) to `insert_after` because
        # `ActionDispatch::MiddlewareStack#index_of` calls `klass.name` on the
        # target argument; `String` does not respond to `.name`, so a string
        # target raises `NoMethodError` at stack-build time.
        def self.insert_middleware(app)
          target = pick_session_middleware_class(app)
          if target
            app.middleware.insert_after(target, OmniAuth::DeviceAuthorization::Middleware)
          else
            app.middleware.use(OmniAuth::DeviceAuthorization::Middleware)
            warn_no_session_middleware
          end
        end

        # Returns a class constant the gem's middleware can be inserted after,
        # or nil for the api-only / no-session path.
        def self.pick_session_middleware_class(app)
          return nil if app.config.respond_to?(:api_only) && app.config.api_only
          store = app.config.session_store if app.config.respond_to?(:session_store)
          case store
          when :cookie_store, ActionDispatch::Session::CookieStore
            ActionDispatch::Session::CookieStore
          when :cache_store, ActionDispatch::Session::CacheStore
            defined?(ActionDispatch::Session::CacheStore) ? ActionDispatch::Session::CacheStore : nil
          when :mem_cache_store, ActionDispatch::Session::MemCacheStore
            defined?(ActionDispatch::Session::MemCacheStore) ? ActionDispatch::Session::MemCacheStore : nil
          when :active_record_store
            # `ActiveRecord::SessionStore` is a separate gem; only resolve when present.
            defined?(ActiveRecord::SessionStore::Session) ? ActiveRecord::SessionStore::Session : nil
          when Class
            store
          else
            # Symbol we don't recognise: fall back to CookieStore if the constant is loaded
            # (standard for full-stack Rails) so we still target a real session middleware.
            defined?(ActionDispatch::Session::CookieStore) ? ActionDispatch::Session::CookieStore : nil
          end
        end

        def self.warn_no_session_middleware
          return unless defined?(Rails) && Rails.respond_to?(:logger) && Rails.logger
          Rails.logger.warn(
            "[omniauth-device_authorization] No session middleware detected. " \
            "CSRF auto-configuration requires a session; if your app is api-only " \
            "or uses a custom session layer, configure csrf_token_generator and " \
            "csrf_token_validator manually."
          )
        end
      end
    end
  end
end
```

This implementation satisfies all REQ-50 sub-clauses:

- **Auto-configures when host does not set the attribute**: `unless railtie_config.key?(:csrf_token_generator)` (and validator) is true only when the host didn't touch the key. Default behavior, REQ-50 first half.
- **Does not overwrite when host sets a value**: if the host wrote `config.device_authorization.csrf_token_generator = ->(env) { "custom" }`, the propagation block above assigns it, and the auto-config `unless` check is false, so the auto-config callable does not replace the custom one. REQ-50 "unless explicitly overridden".
- **Honors explicit `nil` opt-out**: if the host wrote `config.device_authorization.csrf_token_generator = nil`, the propagation block assigns `nil`, and the auto-config `unless` check is also false (because `key?` is true). The gem ends with `csrf_token_generator == nil`, meaning no CSRF generation in the verify page.
- **Calls `commit_csrf_token` after generation**: required so the token rendered into the form is actually written to the session/cookie storage strategy. Without this call, the validator on the subsequent POST cannot match the masked token against any real_csrf_token. This is the load-bearing fix that the GET → POST round-trip integration test in Step 3 verifies.
- **Uses public re-published methods on `CsrfHelper`**: avoids `NoMethodError: private method` from `ActionController::RequestForgeryProtection`.

**Middleware insertion initializer (REQ-48):**

The `insert_middleware` flow uses a probe-based decision, not stack traversal, because `MiddlewareStackProxy` does not expose the recorded operations during initializer execution:

1. **api-only:** if `app.config.api_only` is true, append the gem's middleware to the end via `proxy.use`. Emit a logger warning that CSRF auto-config will be degraded.
2. **standard `:cookie_store`:** insert after `ActionDispatch::Session::CookieStore` (the class constant — Rails has it loaded by the time the initializer runs in a non-api app).
3. **other named session store:** map `app.config.session_store` Symbol to the corresponding class constant if defined (`:cache_store`, `:mem_cache_store`, `:active_record_store`). For unrecognised symbols on a non-api app, fall back to `CookieStore` if it's loaded (standard for full-stack Rails).
4. **explicit class:** if `app.config.session_store` was set to a class (some apps do this), pass it through directly.
5. **no session class resolvable:** append + warn (same as api-only fallback).

All `insert_after` calls pass a class constant — never a string — to avoid the `String#name` NoMethodError documented in the preamble.

**Engine-mode caveat:** the Railtie targets full Rails applications. Engines that include this gem inherit the Railtie, but the engine's own middleware stack is separate from the host application's; the initializer above operates on the host `app` only. Engine integrators MUST mount the gem's middleware into their engine's stack manually. Document this in the README (Task 2).

### Step 6: Update gem entrypoint for conditional loading

In `lib/omniauth-device_authorization.rb`, add:
```ruby
require_relative "omniauth/device_authorization/railtie" if defined?(Rails::Railtie)
```

This ensures the Railtie is loaded when Rails is present but the gem has no hard dependency on Rails per REQ-51.

### Step 7: Run integration spec — verify GREEN

Run: `bundle exec rspec spec/integration/railtie_spec.rb`
Expected: GREEN (combustion boots Rails and verifies all Railtie behavior).

### Step 8: Commit

`feat(railtie): add optional Railtie with CSRF auto-configuration via RequestForgeryProtection`

---

## Task 2: Update README with Rails Integration

**Satisfies:** REQ-4 (documentation)

**Depends on:** Task 1

**Files:**
- Modify: `README.md`

### Step 1: Add Rails Integration section to README

Add a section documenting:

- The Railtie auto-inserts middleware when the gem is loaded in a Rails app's Gemfile.
- Configuration via `Rails.application.config.device_authorization.<param>` in an initializer (REQ-49).
- CSRF protection is auto-configured using Rails' built-in `ActionController::RequestForgeryProtection` (REQ-50). The gem persists the generated CSRF token to the session via `commit_csrf_token` so a GET-rendered token validates against the subsequent POST.
- To **override** CSRF behavior, explicitly set `csrf_token_generator` and `csrf_token_validator` in the Rails config; to **opt out** entirely, set both to `nil`.
- The Railtie is loaded only when `Rails::Railtie` is defined (REQ-51); the gem has no hard Rails dependency.
- **Version compatibility note:** "Rails Railtie integration requires Rails 7.2+. Rails 7.0 used a different CSRF persistence lifecycle (token persisted at generation time); Rails 7.1+ split generation from persistence via `commit_csrf_token`. The gem's auto-configuration is tested against Rails 7.2 and Rails 8.x."
- **API-only / no-session apps:** if your Rails app omits session middleware (e.g., `--api` mode), the Railtie cannot auto-configure CSRF. The gem will append its middleware to the end of the stack and emit a `Rails.logger.warn` line. Configure `csrf_token_generator` and `csrf_token_validator` manually, or rely on an upstream CSRF gateway.
- **Engine mode caveat:** the Railtie targets full Rails applications. Engines that include this gem must mount `OmniAuth::DeviceAuthorization::Middleware` into their engine's middleware stack manually; the Railtie's auto-insertion only operates on the host application.

Concrete initializer example:

```ruby
# config/initializers/device_authorization.rb
Rails.application.config.device_authorization.tap do |c|
  c.verification_uri      = "https://app.example.com/device/verify"
  c.authentication_url    = Rails.application.routes.url_helpers.new_user_session_path
  # Optional: override the in-memory backend with a custom backend in production.
  # c.storage = MyApp::DeviceAuthStorage.new
  # Optional: opt out of CSRF auto-config (e.g., when behind a CSRF gateway).
  # c.csrf_token_generator = nil
  # c.csrf_token_validator = nil
end
```

Do NOT document an ActiveRecord backend or a Rails generator — these are not in scope for this gem.

### Step 2: Commit

`docs(readme): add Rails Railtie integration documentation`

---

## Task 3: Final Full Suite Verification

**Satisfies:** All REQs (final validation)

**Depends on:** Tasks 1-2

**Files:** none (verification only)

### Step 1: Run full test suite

Run: `bundle exec rspec --format documentation`
Expected: All specs pass (0 failures), including Part 1, Part 2, and Part 3 specs.

### Step 2: Verify coverage

Check simplecov output: >= 95% line coverage.

### Step 3: Verify gem builds

Run: `gem build omniauth-device_authorization.gemspec`
Expected: Produces a valid `.gem` file with no warnings.

### Step 4: Verify no hard Rails dependency

Confirm that `require "omniauth-device_authorization"` works in a non-Rails Ruby environment without errors. The Railtie guard (`if defined?(Rails::Railtie)`) prevents any Rails code from loading.

### Step 5: Commit (if any fixes needed)

Only if verification reveals issues. Otherwise no commit needed.

---

## Verification Checklist (Part 3)

Run after all tasks complete:

- [ ] `bundle exec rspec` — all Parts 1 + 2 + 3 specs pass (0 failures)
- [ ] Railtie conditional loading: no error when Rails is not defined (REQ-51)
- [ ] Middleware insertion (REQ-48): post-boot `Rails.application.middleware` (real `ActionDispatch::MiddlewareStack`) contains the gem's middleware after `ActionDispatch::Session::CookieStore` in the combustion harness
- [ ] Middleware insertion: implementation uses `MiddlewareStackProxy` API only (no `proxy.middlewares` traversal); `insert_after` receives class constants, never strings
- [ ] Middleware insertion fallback (api-only): unit-level spec drives `Railtie.insert_middleware` with `config.api_only = true`; asserts `proxy.use(gem_middleware)` and a `Rails.logger.warn` line are emitted
- [ ] Middleware insertion fallback (named session store): unit-level spec stubs `session_store` reader with the resolved CLASS Rails actually returns (NOT a Symbol — the live reader resolves Symbols via `ActionDispatch::Session.resolve_store`); asserts `insert_after` receives that exact class. A separate context covers `session_store` returning `nil`, falling back to `CookieStore`. No duplicate `stub_const` calls.
- [ ] Initializer ordering (REQ-49): `omniauth_device_authorization.configure` initializer declares `after: :load_config_initializers`. `omniauth_device_authorization.middleware` declares `after: "omniauth_device_authorization.configure", before: :build_middleware_stack`. Comments in the source document why each ordering option is load-bearing.
- [ ] User-initializer integration test (REQ-49): `spec/internal/config/initializers/device_authorization.rb` writes `path_prefix = "/dev-auth"`; integration spec asserts `OmniAuth::DeviceAuthorization.configuration.path_prefix == "/dev-auth"` after Combustion boots. This is the regression guard for the ordering option above.
- [ ] Combustion test infrastructure: `allow_forgery_protection = true` set explicitly so CSRF round-trip exercises the production path; `secret_key_base` annotated as deterministic for debug reproducibility; only one combustion harness in the process (api-only fallback covered by unit spec)
- [ ] Config propagation (REQ-49): host-set values reach gem config; unset attributes preserve gem defaults (no `nil`-overwrite)
- [ ] CSRF generator: uses `ActionController::RequestForgeryProtection#form_authenticity_token` via `CsrfHelper`'s public re-publish; calls `commit_csrf_token` immediately after generation so the token is persisted to the session
- [ ] CSRF validator: uses `ActionController::RequestForgeryProtection#valid_authenticity_token?` via `CsrfHelper`'s public re-publish; correctly handles Rails' masked/unmasked token comparison
- [ ] CSRF GET → POST round-trip integration test: form-rendered masked token validates successfully on subsequent POST with the same session cookie; tampered token returns 403
- [ ] CSRF auto-config is overridable (REQ-50): host-set `csrf_token_generator` / `csrf_token_validator` are NOT replaced by the Railtie
- [ ] CSRF auto-config opt-out: explicit `nil` from the host is preserved (NOT replaced with the auto-config callable)
- [ ] Core gem CSRF is framework-agnostic: callables accept `(env)` / `(env, token)` — any Rack framework can provide implementations
- [ ] Endpoint routing through Rails: authorize and verify endpoints work end-to-end
- [ ] README documents Railtie usage (REQ-4), the Rails 7.2+ version requirement, the api-only / no-session caveat, and the engine-mode caveat; does NOT document an ActiveRecord backend or a Rails generator
- [ ] Integration spec uses `Rack::Test::Methods` directly against `Rails.application` (no `rspec/rails` require); `rspec-rails` is NOT a dev dependency
- [ ] simplecov >= 95% line coverage across all parts
- [ ] `gem build` produces valid .gem with no warnings
- [ ] No hard dependency on Rails or any framework gem (REQ-51)

---

## Requirements Traceability (All Parts)

| Spec REQ | Plan Part | Task | Status |
|---|---|---|---|
| REQ-1 | Part 1 Task 4, Part 2 Task 4 | Middleware class, `use` | COVERED |
| REQ-2 | Part 1 Task 4, Part 2 Task 4 | Path prefix routing, passthrough | COVERED |
| REQ-3 | Part 1 Task 1 | Configure DSL | COVERED |
| REQ-4 | Part 3 Task 1 | Railtie | COVERED |
| REQ-5 | Part 1 Task 4 | POST /device/authorize, JSON | COVERED |
| REQ-6 | Part 1 Task 4 | Optional client_id, scope | COVERED |
| REQ-7 | Part 1 Task 3 | device_code 40-char hex | COVERED |
| REQ-8 | Part 1 Task 3 | user_code XXXX-XXXX, restricted charset | COVERED |
| REQ-9 | Part 1 Task 4 | 200 response with all fields | COVERED |
| REQ-10 | Part 1 Task 4 | Store record with pending status | COVERED |
| REQ-11 | Part 1 Task 4 | Cache-Control/Pragma headers | COVERED |
| REQ-12 | Part 2 Task 1 | GET /device/verify HTML page | COVERED |
| REQ-13 | Part 2 Task 1 | Pre-fill user_code from query param | COVERED |
| REQ-14 | Part 2 Task 1 | HTML5 form, inline CSS, viewport, CSRF | COVERED |
| REQ-15 | Part 2 Task 1 | POST /device/verify: lookup + redirect/error/success | COVERED |
| REQ-16 | Part 2 Task 1 | Custom renderer via render_verification_page | COVERED |
| REQ-17 | Part 2 Task 1 | Custom CSS via verification_page_css | COVERED |
| REQ-18 | Part 2 Task 1 | Layout wrapper | COVERED |
| REQ-19 | Part 2 Task 2 | POST /device/token, JSON | COVERED |
| REQ-20 | Part 2 Task 2 | Missing device_code -> 400 | COVERED |
| REQ-21 | Part 2 Task 2 | Status-based responses | COVERED |
| REQ-22 | Part 2 Task 2 | Rate limiting slow_down + interval increase | COVERED |
| REQ-23 | Part 2 Task 2 | last_polled_at update | COVERED |
| REQ-24 | Part 2 Task 2 | Delete after successful retrieval | COVERED |
| REQ-25 | Part 2 Task 2 | Cache-Control/Pragma on token endpoint | COVERED |
| REQ-26 | Part 2 Task 3 | authorize! class method | COVERED |
| REQ-27 | Part 2 Task 3 | Grant passthrough, any JSON Hash | COVERED |
| REQ-28 | Part 2 Task 3 | authorize! raises InvalidCodeError | COVERED |
| REQ-29 | Part 2 Task 3 | authorize! sets status to authorized | COVERED |
| REQ-30 | Part 2 Task 3 | deny! class method | COVERED |
| REQ-31 | Part 2 Task 3 | deny! raises InvalidCodeError | COVERED |
| REQ-32 | Part 2 Task 3 | deny! sets status to denied | COVERED |
| REQ-33 | Part 1 Task 2 | Storage::Base interface | COVERED |
| REQ-34 | Part 1 Task 2 | Base methods raise NotImplementedError | COVERED |
| REQ-35 | Part 1 Task 2 | Storage::Memory with Concurrent::Map | COVERED |
| REQ-36 | Part 2 Task 5 | README documents Memory limitation | COVERED |
| REQ-37 | Part 1 Task 1 | Storage configurable via config | COVERED |
| REQ-38 | Part 1 Task 3 | User code generator callable interface | COVERED |
| REQ-39 | Part 1 Task 3 | Default XXXX-XXXX format | COVERED |
| REQ-40 | Part 1 Task 3 | Generator configurable | COVERED |
| REQ-41 | Part 1 Task 3 | Collision retry, max 10, CodeCollisionError | COVERED |
| REQ-42 | Part 1 Task 1 | All config parameters with defaults | COVERED |
| REQ-43 | Part 1 Task 1, Part 2 Task 4 | ConfigurationError if verification_uri missing | COVERED |
| REQ-44 | Part 1 Task 1, Part 2 Task 4 | ConfigurationError if authentication_url missing | COVERED |
| REQ-45 | Part 1 Task 1 | Error class hierarchy | COVERED |
| REQ-46 | Part 1 Task 2 | Thread-safe middleware | COVERED |
| REQ-47 | Part 1 Task 2 | Concurrent::Map for Memory backend | COVERED |
| REQ-48 | Part 3 Task 1 | Railtie inserts after ActionDispatch::Session | COVERED |
| REQ-49 | Part 3 Task 1 | Railtie config via Rails.application.config | COVERED |
| REQ-50 | Part 3 Task 1 | Railtie auto-sets CSRF using RequestForgeryProtection | COVERED |
| REQ-51 | Part 3 Task 1 | Railtie conditional on defined?(Rails::Railtie) | COVERED |
| CI matrix | Part 1 Task 5 | Ruby 3.3, 3.4, 4.0 | COVERED |
