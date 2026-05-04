# Device Authorization Gem Capability

## Purpose

The `omniauth-device_authorization` gem implements RFC 8628 (OAuth 2.0 Device Authorization Grant) as pure Rack middleware. It provides the three HTTP endpoints that enable CLI clients on input-constrained or browserless devices to authenticate users via a secondary device (e.g., the user's phone or laptop). The gem is designed to complement OmniAuth but does not depend on it — it delegates actual user authentication to the host application, which may use OmniAuth, Devise, Warden, or any other mechanism.

The gem lives at `gems/omniauth-device_authorization/` in this monorepo and is published independently to RubyGems. It is framework-agnostic (pure Rack) with an optional Railtie for Rails auto-configuration.

This capability satisfies the device-side requirements implied by the authentication spec's REQ-109 through REQ-117 (CLI `hm auth login` using the device authorization flow for SSO scenarios), providing the server-side complement that the CLI polls against.

## Requirements

### Middleware Registration

- REQ-1: The gem SHALL expose a Rack middleware class `OmniAuth::DeviceAuthorization::Middleware` that can be inserted into any Rack middleware stack via `use OmniAuth::DeviceAuthorization::Middleware`.
- REQ-2: The middleware SHALL intercept requests matching the configured path prefix (default: `/device`) and pass all non-matching requests unchanged to the downstream app.
- REQ-3: The gem SHALL provide a configuration DSL accessible via `OmniAuth::DeviceAuthorization.configure { |config| ... }` that accepts all configurable parameters defined in this spec.
- REQ-4: The gem SHALL provide an optional Railtie at `omniauth/device_authorization/railtie.rb` that automatically inserts the middleware into the Rails middleware stack when the gem is loaded in a Rails application, configurable via `Rails.application.config.device_authorization`.

### Device Authorization Endpoint

- REQ-5: The middleware SHALL respond to `POST <prefix>/authorize` (default: `POST /device/authorize`) with `Content-Type: application/json`.
- REQ-6: The endpoint SHALL accept an optional `client_id` parameter from the request body (form-encoded or JSON) and an optional `scope` parameter; both SHALL be stored with the device code record but neither is required.
- REQ-7: The endpoint SHALL generate a `device_code` as a 40-character lowercase hexadecimal string produced by `SecureRandom.hex(20)`.
- REQ-8: The endpoint SHALL generate a `user_code` using the configured code generator; the default generator SHALL produce an 8-character code in the format `XXXX-XXXX` (4 alphanumeric uppercase characters, hyphen, 4 alphanumeric uppercase characters) using the character set `ABCDEFGHJKMNPQRSTVWXYZ23456789` (excluding ambiguous characters 0, O, 1, I, L, U).
- REQ-9: The endpoint SHALL return HTTP 200 with a JSON response body containing the following fields:
  - `device_code` (string, REQUIRED) — the generated device verification code
  - `user_code` (string, REQUIRED) — the generated end-user verification code
  - `verification_uri` (string, REQUIRED) — the configured verification page URI
  - `verification_uri_complete` (string, OPTIONAL) — `verification_uri` with the `user_code` appended as a query parameter (`?user_code=XXXX-XXXX`), included only when `config.include_verification_uri_complete` is `true` (default: `true`)
  - `expires_in` (integer, REQUIRED) — seconds until the device code expires
  - `interval` (integer, REQUIRED) — minimum polling interval in seconds
- REQ-10: The endpoint SHALL store the device code record in the configured storage backend with status `pending`, the generated `user_code`, the `client_id`, the `scope`, a `created_at` timestamp, and an `expires_at` timestamp computed as `Time.now.utc + config.expires_in`.
- REQ-11: The endpoint SHALL set the response headers `Cache-Control: no-store` and `Pragma: no-cache`.

### Verification Page Endpoint

- REQ-12: The middleware SHALL respond to `GET <prefix>/verify` (default: `GET /device/verify`) with an HTML page where the user can enter their `user_code`.
- REQ-13: When the request includes a `user_code` query parameter, the page SHALL pre-fill the code input field with that value.
- REQ-14: The default verification page SHALL be rendered using Ruby's stdlib `ERB` and SHALL include:
  - An HTML5 document with a `<form>` containing a text input for the user code and a submit button
  - Inline CSS (bundled within a `<style>` tag) providing minimal, accessible styling
  - A `<meta name="viewport">` tag for mobile responsiveness
  - CSRF protection via a hidden field when `config.csrf_token_generator` is configured
- REQ-15: The middleware SHALL respond to `POST <prefix>/verify` (default: `POST /device/verify`) to handle form submission; the action SHALL look up the `user_code` in the storage backend and:
  - If the user code is not found or expired: render the verification page with an error message "Invalid or expired code"
  - If the user code is found and pending: redirect to the configured authentication URL (`config.authentication_url`), passing the `user_code` as a query parameter
  - If the user code is already authorized: render a success message "This device has already been authorized"
- REQ-16: The verification page renderer SHALL be replaceable via `config.render_verification_page = callable` where `callable` is any object responding to `#call(env, locals)` and returning a Rack response triplet `[status, headers, body]`. The `locals` hash SHALL contain `:user_code`, `:error`, and `:csrf_token`.
- REQ-17: The default CSS SHALL be replaceable via `config.verification_page_css = "..."` (a CSS string that replaces the bundled styles).
- REQ-18: The default HTML SHALL be wrappable via `config.layout = callable` where `callable` responds to `#call(inner_html)` and returns a complete HTML string; when configured, the default template renders only the form fragment and passes it to the layout callable.

### Token Polling Endpoint

- REQ-19: The middleware SHALL respond to `POST <prefix>/token` (default: `POST /device/token`) with `Content-Type: application/json`.
- REQ-20: The endpoint SHALL require a `device_code` parameter in the request body (form-encoded or JSON); if absent, the endpoint SHALL return HTTP 400 with JSON body `{ "error": "invalid_request", "error_description": "Missing device_code parameter" }`.
- REQ-21: The endpoint SHALL look up the device code in the storage backend and respond according to the following rules:
  - **Not found**: HTTP 400 with body `{ "error": "invalid_grant", "error_description": "Invalid device code" }`
  - **Expired** (current time > `expires_at`): HTTP 400 with body `{ "error": "expired_token", "error_description": "The device code has expired" }`
  - **Denied** (status is `denied`): HTTP 400 with body `{ "error": "access_denied", "error_description": "The user denied the request" }`
  - **Pending** (status is `pending`): HTTP 400 with body `{ "error": "authorization_pending" }`
  - **Authorized** (status is `authorized`): HTTP 200 with body containing the `grant` payload that was provided when the device code was authorized (see REQ-27)
- REQ-22: The endpoint SHALL enforce rate limiting per device code: if the time elapsed since the last poll for the same device code is less than the configured interval, the endpoint SHALL return HTTP 400 with body `{ "error": "slow_down", "error_description": "Polling too frequently, increase interval by 5 seconds" }` and SHALL increase the minimum interval for that device code by 5 seconds (per RFC 8628 Section 3.5).
- REQ-23: The endpoint SHALL update a `last_polled_at` timestamp on the device code record with each poll request to enforce rate limiting.
- REQ-24: Upon successful authorization response (HTTP 200), the endpoint SHALL delete the device code record from storage (one-time retrieval; subsequent polls for the same device code SHALL return `invalid_grant`).
- REQ-25: The endpoint SHALL set the response headers `Cache-Control: no-store` and `Pragma: no-cache` on all responses.

### Authorization Callback

- REQ-26: The gem SHALL expose a class method `OmniAuth::DeviceAuthorization.authorize!(user_code, grant)` that marks a pending device code as authorized and associates the provided `grant` data.
- REQ-27: The `grant` parameter SHALL be any JSON-serializable Hash; the gem SHALL NOT interpret or validate its contents — it is passed through verbatim as the response body of the token polling endpoint upon successful authorization.
- REQ-28: `authorize!` SHALL look up the device code by `user_code` in the storage backend; if the user code is not found, is expired, or has a status other than `pending`, the method SHALL raise `OmniAuth::DeviceAuthorization::InvalidCodeError` with a descriptive message.
- REQ-29: Upon successful authorization, `authorize!` SHALL update the device code record's status to `authorized` and store the `grant` payload.

### Denial Callback

- REQ-30: The gem SHALL expose a class method `OmniAuth::DeviceAuthorization.deny!(user_code)` that marks a pending device code as denied.
- REQ-31: `deny!` SHALL look up the device code by `user_code` in the storage backend; if the user code is not found, is expired, or has a status other than `pending`, the method SHALL raise `OmniAuth::DeviceAuthorization::InvalidCodeError`.
- REQ-32: Upon successful denial, `deny!` SHALL update the device code record's status to `denied`.

### Storage Backend Interface

- REQ-33: The gem SHALL define a storage backend interface (port) as a Ruby module `OmniAuth::DeviceAuthorization::Storage::Base` specifying the following methods:
  - `store(device_code, record)` — persist a device code record (Hash with string keys)
  - `find_by_device_code(device_code)` — retrieve a record by device code, return `nil` if not found
  - `find_by_user_code(user_code)` — retrieve a record by user code, return `nil` if not found
  - `update(device_code, attributes)` — merge attributes into an existing record
  - `delete(device_code)` — remove a record
  - `cleanup_expired!` — remove all records where `expires_at` is in the past
- REQ-34: Each method in the `Base` module SHALL raise `NotImplementedError` when called directly, enforcing that backends must provide implementations.
- REQ-35: The gem SHALL ship a default in-memory storage backend `OmniAuth::DeviceAuthorization::Storage::Memory` that implements the interface using a thread-safe `Concurrent::Map` (from the `concurrent-ruby` gem).
- REQ-36: The in-memory backend SHALL NOT be recommended for production multi-process deployments; the gem's README SHALL document this limitation.
- REQ-37: The storage backend SHALL be configurable via `config.storage = backend_instance`.

### User Code Generator Interface

- REQ-38: The gem SHALL define a user code generator interface as any object responding to `#call` that returns a String.
- REQ-39: The default generator SHALL produce codes in the format `XXXX-XXXX` as specified in REQ-8.
- REQ-40: The generator SHALL be configurable via `config.user_code_generator = callable`.
- REQ-41: The gem SHALL retry code generation up to 10 times if a generated user code collides with an existing pending code in storage; after 10 failed attempts, it SHALL raise `OmniAuth::DeviceAuthorization::CodeCollisionError`.

### Configuration Parameters

- REQ-42: The gem SHALL support the following configuration parameters with their specified defaults:

| Parameter | Type | Default | Description |
|-----------|------|---------|-------------|
| `path_prefix` | String | `"/device"` | URL path prefix for all endpoints |
| `expires_in` | Integer | `900` (15 minutes) | Device code lifetime in seconds |
| `interval` | Integer | `5` | Minimum polling interval in seconds |
| `verification_uri` | String | (REQUIRED, no default) | Full URI shown to user for code entry |
| `include_verification_uri_complete` | Boolean | `true` | Include `verification_uri_complete` in response |
| `authentication_url` | String | (REQUIRED, no default) | URL to redirect user to after code entry |
| `storage` | Object | `Storage::Memory.new` | Storage backend instance |
| `user_code_generator` | Callable | (default generator) | User code generation callable |
| `render_verification_page` | Callable/nil | `nil` (use default) | Custom page renderer |
| `verification_page_css` | String/nil | `nil` (use bundled) | Custom CSS for default page |
| `layout` | Callable/nil | `nil` (no wrapping) | Layout wrapper for default page |
| `csrf_token_generator` | Callable/nil | `nil` (no CSRF) | Returns CSRF token from env |
| `csrf_token_validator` | Callable/nil | `nil` (no validation) | Validates CSRF token, returns boolean |

- REQ-43: The gem SHALL raise `OmniAuth::DeviceAuthorization::ConfigurationError` at middleware initialization if `verification_uri` is not configured.
- REQ-44: The gem SHALL raise `OmniAuth::DeviceAuthorization::ConfigurationError` at middleware initialization if `authentication_url` is not configured.

### Error Classes

- REQ-45: The gem SHALL define the following error classes under the `OmniAuth::DeviceAuthorization` namespace:
  - `Error` — base error class (inherits `StandardError`)
  - `ConfigurationError` — raised for invalid configuration (inherits `Error`)
  - `InvalidCodeError` — raised when `authorize!` or `deny!` receives an invalid/expired/non-pending code (inherits `Error`)
  - `CodeCollisionError` — raised when code generation exceeds retry limit (inherits `Error`)

### Thread Safety

- REQ-46: The middleware SHALL be thread-safe; all mutable shared state (storage backend access, configuration reads) SHALL be protected by appropriate synchronization primitives or use thread-safe data structures.
- REQ-47: The in-memory storage backend SHALL use `Concurrent::Map` from the `concurrent-ruby` gem for thread-safe key-value storage without explicit locking.

### Railtie (Optional Rails Integration)

- REQ-48: When loaded in a Rails application, the Railtie SHALL automatically insert `OmniAuth::DeviceAuthorization::Middleware` into the middleware stack after `ActionDispatch::Session` (or at the end if session middleware is not present).
- REQ-49: The Railtie SHALL allow configuration via `Rails.application.config.device_authorization` using the same parameter names as the configure DSL.
- REQ-50: The Railtie SHALL automatically set `csrf_token_generator` to a callable that extracts the Rails CSRF token from the request environment, and `csrf_token_validator` to a callable that validates it using `ActionController::RequestForgeryProtection`, unless explicitly overridden in configuration.
- REQ-51: The Railtie SHALL be loaded only when `defined?(Rails::Railtie)` is true; the gem SHALL NOT have a hard dependency on Rails or any Rails component.

## Scenarios

### REQ-5, REQ-7, REQ-8, REQ-9: Device authorization request

#### Scenario: Successful device authorization request
- GIVEN the middleware is configured with `verification_uri: "https://admin.example.internal/device/verify"` and `expires_in: 900` and `interval: 5`
- WHEN a `POST /device/authorize` request arrives with body `client_id=hm-cli`
- THEN the response status SHALL be `200`
- AND the response `Content-Type` header SHALL be `application/json`
- AND the response `Cache-Control` header SHALL be `no-store`
- AND the JSON body SHALL contain `device_code` as a 40-character hex string matching `/\A[a-f0-9]{40}\z/`
- AND the JSON body SHALL contain `user_code` as a string matching `/\A[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}-[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}\z/`
- AND the JSON body SHALL contain `verification_uri` equal to `"https://admin.example.internal/device/verify"`
- AND the JSON body SHALL contain `verification_uri_complete` equal to `"https://admin.example.internal/device/verify?user_code=<the_user_code>"`
- AND the JSON body SHALL contain `expires_in` equal to `900`
- AND the JSON body SHALL contain `interval` equal to `5`

#### Scenario: Device authorization request without client_id
- GIVEN the middleware is configured with valid settings
- WHEN a `POST /device/authorize` request arrives with an empty body
- THEN the response status SHALL be `200`
- AND the JSON body SHALL contain all required fields (`device_code`, `user_code`, `verification_uri`, `expires_in`, `interval`)
- AND the stored record SHALL have `client_id` as `nil`

### REQ-12, REQ-13, REQ-14: Verification page

#### Scenario: Verification page without pre-filled code
- GIVEN the middleware is configured
- WHEN a `GET /device/verify` request arrives with no query parameters
- THEN the response status SHALL be `200`
- AND the response `Content-Type` header SHALL be `text/html`
- AND the body SHALL contain an HTML form with a text input for user code entry
- AND the text input SHALL be empty

#### Scenario: Verification page with pre-filled code
- GIVEN the middleware is configured
- WHEN a `GET /device/verify?user_code=ABCD-1234` request arrives
- THEN the response status SHALL be `200`
- AND the text input SHALL have its value attribute set to `"ABCD-1234"`

### REQ-15: Verification form submission

#### Scenario: Valid pending code submitted
- GIVEN a device code exists in storage with `user_code: "HJKM-2345"` and status `pending`
- AND the middleware is configured with `authentication_url: "/auth/login"`
- WHEN a `POST /device/verify` request arrives with body `user_code=HJKM-2345`
- THEN the response status SHALL be `302`
- AND the `Location` header SHALL be `"/auth/login?user_code=HJKM-2345"`

#### Scenario: Invalid code submitted
- GIVEN no device code exists with `user_code: "ZZZZ-9999"`
- WHEN a `POST /device/verify` request arrives with body `user_code=ZZZZ-9999`
- THEN the response status SHALL be `200`
- AND the body SHALL contain the text "Invalid or expired code"

#### Scenario: Already-authorized code submitted
- GIVEN a device code exists with `user_code: "ABCD-5678"` and status `authorized`
- WHEN a `POST /device/verify` request arrives with body `user_code=ABCD-5678`
- THEN the response status SHALL be `200`
- AND the body SHALL contain the text "This device has already been authorized"

### REQ-19, REQ-20, REQ-21: Token polling

#### Scenario: Missing device_code parameter
- GIVEN the middleware is configured
- WHEN a `POST /device/token` request arrives with an empty body
- THEN the response status SHALL be `400`
- AND the JSON body SHALL equal `{ "error": "invalid_request", "error_description": "Missing device_code parameter" }`

#### Scenario: Unknown device code
- GIVEN no record exists for device code `"aabbccdd..."` (40 hex chars)
- WHEN a `POST /device/token` request arrives with body `device_code=aabbccdd...`
- THEN the response status SHALL be `400`
- AND the JSON body SHALL contain `"error": "invalid_grant"`

#### Scenario: Pending authorization
- GIVEN a device code exists with status `pending` and has not expired
- WHEN a `POST /device/token` request arrives with the correct `device_code`
- THEN the response status SHALL be `400`
- AND the JSON body SHALL equal `{ "error": "authorization_pending" }`
- AND the response `Cache-Control` header SHALL be `no-store`

#### Scenario: Expired device code
- GIVEN a device code exists with `expires_at` in the past
- WHEN a `POST /device/token` request arrives with the correct `device_code`
- THEN the response status SHALL be `400`
- AND the JSON body SHALL contain `"error": "expired_token"`

#### Scenario: Access denied
- GIVEN a device code exists with status `denied`
- WHEN a `POST /device/token` request arrives with the correct `device_code`
- THEN the response status SHALL be `400`
- AND the JSON body SHALL contain `"error": "access_denied"`

#### Scenario: Successful authorization
- GIVEN a device code exists with status `authorized` and grant payload `{ "token": "abc123", "user": { "email": "ops@example.com" } }`
- WHEN a `POST /device/token` request arrives with the correct `device_code`
- THEN the response status SHALL be `200`
- AND the JSON body SHALL equal `{ "token": "abc123", "user": { "email": "ops@example.com" } }`
- AND a subsequent poll with the same `device_code` SHALL return HTTP 400 with `"error": "invalid_grant"`

### REQ-22: Rate limiting (slow_down)

#### Scenario: Client polls too frequently
- GIVEN a device code exists with status `pending`, configured `interval: 5`, and `last_polled_at` was 2 seconds ago
- WHEN a `POST /device/token` request arrives with the correct `device_code`
- THEN the response status SHALL be `400`
- AND the JSON body SHALL contain `"error": "slow_down"`
- AND the device code record's minimum interval SHALL be increased to `10` seconds

#### Scenario: Client respects interval
- GIVEN a device code exists with status `pending`, configured `interval: 5`, and `last_polled_at` was 6 seconds ago
- WHEN a `POST /device/token` request arrives with the correct `device_code`
- THEN the response status SHALL be `400`
- AND the JSON body SHALL contain `"error": "authorization_pending"` (not `"slow_down"`)

### REQ-26, REQ-27, REQ-28: Authorization callback

#### Scenario: Authorize a pending device code
- GIVEN a device code exists with `user_code: "ABCD-1234"` and status `pending`
- WHEN `OmniAuth::DeviceAuthorization.authorize!("ABCD-1234", { "token" => "xyz", "user" => { "email" => "admin@example.com" } })` is called
- THEN the device code record's status SHALL be updated to `authorized`
- AND the device code record SHALL store the grant payload verbatim

#### Scenario: Authorize with invalid code raises error
- GIVEN no device code exists with `user_code: "ZZZZ-0000"`
- WHEN `OmniAuth::DeviceAuthorization.authorize!("ZZZZ-0000", {})` is called
- THEN `OmniAuth::DeviceAuthorization::InvalidCodeError` SHALL be raised

#### Scenario: Authorize an already-authorized code raises error
- GIVEN a device code exists with `user_code: "ABCD-1234"` and status `authorized`
- WHEN `OmniAuth::DeviceAuthorization.authorize!("ABCD-1234", {})` is called
- THEN `OmniAuth::DeviceAuthorization::InvalidCodeError` SHALL be raised

### REQ-30, REQ-31, REQ-32: Denial callback

#### Scenario: Deny a pending device code
- GIVEN a device code exists with `user_code: "ABCD-1234"` and status `pending`
- WHEN `OmniAuth::DeviceAuthorization.deny!("ABCD-1234")` is called
- THEN the device code record's status SHALL be updated to `denied`

#### Scenario: Deny with expired code raises error
- GIVEN a device code exists with `user_code: "ABCD-1234"` and `expires_at` in the past
- WHEN `OmniAuth::DeviceAuthorization.deny!("ABCD-1234")` is called
- THEN `OmniAuth::DeviceAuthorization::InvalidCodeError` SHALL be raised

### REQ-35, REQ-37: Storage backend

#### Scenario: In-memory storage stores and retrieves
- GIVEN an `OmniAuth::DeviceAuthorization::Storage::Memory` instance
- WHEN `store("abc123", { "user_code" => "ABCD-1234", "status" => "pending" })` is called
- AND `find_by_device_code("abc123")` is called
- THEN the returned record SHALL equal the stored Hash

#### Scenario: In-memory storage cleanup
- GIVEN an in-memory storage instance containing two records: one with `expires_at` in the past and one with `expires_at` in the future
- WHEN `cleanup_expired!` is called
- THEN only the non-expired record SHALL remain

### REQ-41: User code collision retry

#### Scenario: Code collision triggers retry
- GIVEN the storage backend contains a pending record with `user_code: "ABCD-1234"`
- AND the user code generator is configured to return `"ABCD-1234"` on the first call and `"EFGH-5678"` on the second call
- WHEN a `POST /device/authorize` request arrives
- THEN the generated `user_code` SHALL be `"EFGH-5678"` (the non-colliding value)

#### Scenario: Excessive collisions raise error
- GIVEN the user code generator always returns `"ABCD-1234"`
- AND the storage backend contains a pending record with `user_code: "ABCD-1234"`
- WHEN a `POST /device/authorize` request arrives
- THEN the response status SHALL be `500`
- AND the response body SHALL indicate a server error (code generation failed)

### REQ-2: Path prefix routing

#### Scenario: Non-device requests pass through
- GIVEN the middleware is configured with `path_prefix: "/device"`
- WHEN a `GET /api/health` request arrives
- THEN the middleware SHALL pass the request to the downstream Rack app unchanged
- AND the downstream app's response SHALL be returned to the client

#### Scenario: Custom path prefix
- GIVEN the middleware is configured with `path_prefix: "/oauth/device"`
- WHEN a `POST /oauth/device/authorize` request arrives
- THEN the device authorization endpoint SHALL handle the request
- AND a `POST /device/authorize` request SHALL pass through to the downstream app

### REQ-16: Custom verification page renderer

#### Scenario: Custom renderer replaces default page
- GIVEN `config.render_verification_page` is set to `-> (env, locals) { [200, {"content-type" => "text/html"}, ["Custom: #{locals[:user_code]}"]] }`
- WHEN a `GET /device/verify?user_code=TEST-CODE` request arrives
- THEN the response body SHALL be `"Custom: TEST-CODE"`
- AND the default ERB template SHALL NOT be rendered

### REQ-48, REQ-49: Railtie integration

#### Scenario: Automatic middleware insertion in Rails
- GIVEN a Rails application with `gem "omniauth-device_authorization"` in its Gemfile
- AND `config.device_authorization.verification_uri = "https://app.example.com/device/verify"` in an initializer
- WHEN the Rails application boots
- THEN `OmniAuth::DeviceAuthorization::Middleware` SHALL be present in the middleware stack
- AND it SHALL be positioned after session middleware

## Architecture Constraints

### Layer Placement

| Component | Layer | Location |
|-----------|-------|----------|
| `OmniAuth::DeviceAuthorization::Middleware` | Infrastructure (inbound adapter) | `lib/omniauth/device_authorization/middleware.rb` |
| `OmniAuth::DeviceAuthorization::Storage::Base` | Domain (port interface) | `lib/omniauth/device_authorization/storage/base.rb` |
| `OmniAuth::DeviceAuthorization::Storage::Memory` | Infrastructure (outbound adapter) | `lib/omniauth/device_authorization/storage/memory.rb` |
| `OmniAuth::DeviceAuthorization::Config` | Configuration | `lib/omniauth/device_authorization/config.rb` |
| `OmniAuth::DeviceAuthorization::CodeGenerator` | Domain (service) | `lib/omniauth/device_authorization/code_generator.rb` |
| `OmniAuth::DeviceAuthorization::Railtie` | Infrastructure (framework adapter) | `lib/omniauth/device_authorization/railtie.rb` |
| Default verification page template | Infrastructure (view) | `lib/omniauth/device_authorization/templates/verify.html.erb` |

### Dependency Rules

- The middleware (inbound adapter) SHALL depend on the storage port interface, never on a concrete storage implementation directly; the concrete backend is injected via configuration.
- The storage port (`Storage::Base`) SHALL have no dependencies on Rack, Rails, or any gem.
- The `CodeGenerator` SHALL depend only on Ruby's stdlib (`SecureRandom`) and the storage port for collision detection.
- The Railtie SHALL be loaded conditionally and SHALL NOT be required by the main gem entrypoint.
- The gem SHALL NOT depend on OmniAuth at runtime (it complements OmniAuth but operates independently); the `omniauth` gem is a development/test dependency only.

### Gem Dependencies

| Gem | Version Constraint | Purpose |
|-----|-------------------|---------|
| `rack` | >= 2.2, < 4.0 | Rack interface compatibility (supports Rack 2.x and 3.x) |
| `concurrent-ruby` | ~> 1.3 | Thread-safe data structures for in-memory storage |
| `json` | >= 2.0 | JSON parsing and generation (stdlib in Ruby 3.x+) |

#### Development Dependencies

| Gem | Version Constraint | Purpose |
|-----|-------------------|---------|
| `rspec` | ~> 3.13 | Test framework |
| `rack-test` | ~> 2.2 | Rack application testing |
| `timecop` | ~> 0.9 | Time manipulation for expiry tests |
| `simplecov` | ~> 0.22 | Code coverage reporting |
| `rubocop` | ~> 1.75 | Style enforcement |
| `rubocop-rspec` | ~> 3.6 | RSpec-specific style rules |
| `combustion` | ~> 1.5 | Rails engine testing in isolation |
| `rails` | >= 7.2 | Railtie integration tests |

### File Structure

```
gems/omniauth-device_authorization/
  lib/
    omniauth/
      device_authorization.rb                     # Main entrypoint, configure DSL
      device_authorization/
        version.rb                               # VERSION constant
        config.rb                                # Configuration object
        middleware.rb                            # Rack middleware
        code_generator.rb                        # Default user code generator
        errors.rb                                # Error classes
        storage/
          base.rb                                # Storage port interface
          memory.rb                              # In-memory implementation
        endpoints/
          authorize.rb                           # POST /device/authorize handler
          verify.rb                              # GET/POST /device/verify handler
          token.rb                               # POST /device/token handler
        templates/
          verify.html.erb                        # Default verification page
        railtie.rb                               # Optional Rails integration
    omniauth-device_authorization.rb             # Gem entrypoint (requires main module)
  spec/
    omniauth/device_authorization/
      middleware_spec.rb
      config_spec.rb
      code_generator_spec.rb
      storage/
        memory_spec.rb
        base_spec.rb
      endpoints/
        authorize_spec.rb
        verify_spec.rb
        token_spec.rb
      railtie_spec.rb
    spec_helper.rb
    rails_helper.rb                              # For Railtie tests (combustion)
  omniauth-device_authorization.gemspec
  Gemfile
  Rakefile
  LICENSE.txt
  README.md
```

### Security Constraints

- The device code (`SecureRandom.hex(20)`) SHALL provide 160 bits of entropy, making brute-force guessing computationally infeasible within the code's lifetime.
- The user code character set (24 characters, 8 positions with hyphen separator) provides approximately 33 bits of entropy; combined with the short expiry window (default 15 minutes) and limited retry space, this is acceptable per RFC 8628 Section 6.1.
- The middleware SHALL NOT log device codes or user codes at any log level in production.
- The grant payload returned by the token endpoint is passed through from the host application; the gem SHALL NOT store or cache it beyond the single retrieval (REQ-24 mandates deletion after successful retrieval).
- The `slow_down` enforcement (REQ-22) mitigates brute-force user code guessing via the polling endpoint; each rejected poll increases the required interval.
- The middleware SHALL validate that `user_code` input matches the expected format before performing a storage lookup, preventing injection attacks on storage backends.
- CSRF protection on the verification page form submission SHALL be the responsibility of the host application (the gem provides hooks via `csrf_token_generator` and `csrf_token_validator` configuration, and the Railtie auto-configures these for Rails apps).

### Test Tooling Requirements

- All specs SHALL run without a running Rails application (except Railtie integration tests which use `combustion`).
- Storage backend compliance SHALL be verified via a shared RSpec example group (`shared_examples "a device authorization storage backend"`) that any custom backend can include to validate its implementation.
- Endpoint specs SHALL use `rack-test` to make requests against the middleware mounted on a minimal Rack app (`-> (env) { [404, {}, ["Not Found"]] }`).
- Time-dependent tests (expiry, rate limiting) SHALL use `timecop` or equivalent to control `Time.now`.
- The test suite SHALL achieve >= 95% line coverage as reported by `simplecov`.
- CI SHALL run the test suite against Ruby 3.3, 3.4, and 4.0.
