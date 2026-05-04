# omniauth-device_authorization Gem — Design Decisions

## Overview

This document captures the key technical decisions for the `omniauth-device_authorization` gem, which implements RFC 8628 (OAuth 2.0 Device Authorization Grant) as pure Rack middleware.

## Architecture

### Pure Rack, No OmniAuth Runtime Dependency

The gem is implemented as standalone Rack middleware. Despite the namespace (`OmniAuth::DeviceAuthorization`), it does not depend on `omniauth` at runtime. This allows it to be used in any Rack application regardless of authentication framework. The OmniAuth namespace is chosen for ecosystem discoverability and to signal that it complements OmniAuth-based flows.

### Endpoint Decomposition

Each HTTP endpoint is extracted into its own class under `lib/omniauth/device_authorization/endpoints/`:
- `Authorize` — handles `POST /device/authorize`
- `Verify` — handles `GET /device/verify` and `POST /device/verify`
- `Token` — handles `POST /device/token`

The `Middleware` class acts as a router, dispatching to the appropriate endpoint based on path and HTTP method. This keeps each endpoint class focused and testable in isolation.

### Storage Port Pattern

The storage layer follows the Ports & Adapters (hexagonal) pattern:
- `Storage::Base` defines the interface (port) with abstract methods that raise `NotImplementedError`
- `Storage::Memory` is the default adapter using `Concurrent::Map`
- Custom backends (Redis, database-backed) implement the same interface

This decoupling allows the gem to ship without a Redis dependency while enabling production-grade backends via configuration.

### Thread Safety Strategy

- **Storage access**: The in-memory backend uses `Concurrent::Map` which provides atomic reads/writes without explicit locking.
- **Configuration**: Frozen after middleware initialization. The `Config` object is built during `configure` and then frozen, making it safe for concurrent reads.
- **Rate limiting state**: Stored in the storage backend alongside the device code record (`last_polled_at`, `interval` fields), inheriting the backend's thread-safety guarantees.

### User Code Generation

The default generator uses `SecureRandom.random_number` to select characters from the RFC 8628-recommended reduced alphabet (excluding ambiguous chars: 0, O, 1, I, L, U). The format `XXXX-XXXX` provides ~33 bits of entropy, which is acceptable given the short lifetime (15 min default) and rate limiting.

Collision detection queries the storage backend before returning a code. Up to 10 retries prevent infinite loops in pathological cases.

### Verification Page Rendering

The default verification page uses Ruby's stdlib `ERB` to avoid template engine dependencies. Three extension points are provided:
1. `render_verification_page` — replace the entire renderer
2. `verification_page_css` — replace only the CSS
3. `layout` — wrap the default form fragment in a layout

This layered approach gives host applications full control without forcing them to rewrite the entire page.

### CSRF Protection Delegation

CSRF protection is not built-in but delegated to the host application via two callables:
- `csrf_token_generator` — produces a token for the form hidden field
- `csrf_token_validator` — validates the submitted token

The Railtie auto-configures these using Rails' built-in CSRF machinery. Non-Rails apps must configure them explicitly or handle CSRF upstream in their middleware stack.

## Dependency Decisions

| Gem | Chosen Version | Rationale |
|-----|---------------|-----------|
| `rack` | >= 2.2, < 4.0 | Supports both Rack 2.x (still common) and Rack 3.x (current: 3.2.6) |
| `concurrent-ruby` | ~> 1.3 | Latest stable (1.3.6); provides `Concurrent::Map` for thread-safe storage |
| `rspec` | ~> 3.13 | Latest stable (3.13.2); avoids 4.0 beta |
| `rack-test` | ~> 2.2 | Latest (2.2.0); full Rack 3.x compatibility |
| `timecop` | ~> 0.9 | Latest (0.9.11); time travel for expiry tests |
| `simplecov` | ~> 0.22 | Latest stable for coverage reporting |
| `rubocop` | ~> 1.75 | Recent stable for style enforcement |
| `rubocop-rspec` | ~> 3.6 | RSpec-specific cops (latest: 3.9.0) |
| `combustion` | ~> 1.5 | Latest (1.5.0); Rails engine testing in isolation |

## File Layout Rationale

```
lib/
  omniauth/
    device_authorization.rb           # Public API: configure, authorize!, deny!
    device_authorization/
      version.rb                      # Single source of truth for VERSION
      config.rb                       # Configuration DSL and validation
      middleware.rb                   # Rack middleware (router)
      code_generator.rb              # User code generation with collision retry
      errors.rb                      # Error class hierarchy
      storage/
        base.rb                      # Port interface
        memory.rb                    # Default adapter
      endpoints/
        authorize.rb                 # POST /device/authorize
        verify.rb                    # GET+POST /device/verify
        token.rb                     # POST /device/token
      templates/
        verify.html.erb              # Default verification page
      railtie.rb                     # Optional Rails integration
  omniauth-device_authorization.rb   # Gem entrypoint (requires main module)
```

The namespace mirrors OmniAuth conventions (`OmniAuth::Strategies::*` pattern) while the file layout follows standard gem conventions.

## Testing Strategy

- **Endpoint specs** use `rack-test` against the middleware mounted on a dummy 404 app. This tests the full request/response cycle without a real HTTP server.
- **Storage specs** use shared examples (`shared_examples "a device authorization storage backend"`) so custom backends can validate compliance by including the same examples.
- **Time-dependent tests** use `timecop` to freeze/travel time for expiry and rate-limiting scenarios.
- **Railtie tests** use `combustion` to boot a minimal Rails app in-process.
- **Coverage target**: >= 95% line coverage via `simplecov`.

## Security Considerations

- Device codes: 160 bits of entropy (`SecureRandom.hex(20)`), computationally infeasible to brute-force.
- User codes: ~33 bits of entropy, mitigated by short TTL and `slow_down` enforcement.
- Grant payload: stored only until first retrieval, then deleted (REQ-24).
- User code format validation before storage lookup prevents injection attacks.
- No logging of device codes or user codes at any level.
