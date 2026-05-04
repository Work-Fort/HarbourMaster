---
type: plan
step: "2.1a"
title: "omniauth-device_authorization gem — Core Foundation"
status: draft
assessment_status: needed
revision: 3
provenance:
  source: roadmap
  roadmap_step: "2"
dates:
  created: 2026-05-04T14:00:00-06:00
  updated: 2026-05-04T18:00:00-06:00
  approved: ""
  completed: ""
related_plans: ["m2-authentication", "tasks-part2", "tasks-part3"]
---

# omniauth-device_authorization Gem — Part 1: Core Foundation

Sets up the gem skeleton, storage layer, code generation, and the device authorization endpoint. After this plan, the gem can issue device codes and user codes via `POST /device/authorize`.

All build/test commands use `bundle exec rspec`. TDD flow: write failing test, verify fail, implement, verify pass, commit.

> **Working directory:** `gems/omniauth-device_authorization/`
>
> **Spec deltas:** This plan tracks `openspec/specs/device-authorization/spec.md` with three intentional deltas recorded in `design.md` ("Spec Deltas" section): rubocop / rubocop-rspec versions track latest stable, the `denied`-state branch on `POST /device/verify` (Part 2) renders a distinct message, and `last_polled_at` is initialised at authorize time. These are not silent divergences.

---

## Prerequisites

1. The directory `gems/omniauth-device_authorization/` must be created.
2. Ruby >= 3.3 must be available.
3. Bundler must be installed.

---

## Task 1: Gem Skeleton and Configuration

**Satisfies:** REQ-1, REQ-3, REQ-37, REQ-42, REQ-43, REQ-44, REQ-45

**Depends on:** none

**Files:**
- Create: `omniauth-device_authorization.gemspec`
- Create: `Gemfile`
- Create: `Rakefile`
- Create: `LICENSE.txt`
- Create: `lib/omniauth-device_authorization.rb`
- Create: `lib/omniauth/device_authorization.rb`
- Create: `lib/omniauth/device_authorization/version.rb`
- Create: `lib/omniauth/device_authorization/config.rb`
- Create: `lib/omniauth/device_authorization/errors.rb`
- Create: `spec/spec_helper.rb`
- Create: `spec/omniauth/device_authorization/config_spec.rb`

### Step 1: Create the gemspec

The gemspec declares the gem with runtime dependencies on `rack` (>= 2.2, < 4.0), `concurrent-ruby` (~> 1.3), and `json` (>= 2.0). Development dependencies: `rspec` (~> 3.13), `rack-test` (~> 2.2), `timecop` (~> 0.9), `simplecov` (~> 0.22), `rubocop` (~> 1.86), `rubocop-rspec` (~> 3.9).

Set `required_ruby_version` to `>= 3.3`. License: MIT. Author: HarbourMaster.

Concrete `add_dependency` lines (must match exactly):

```ruby
spec.add_dependency "rack", ">= 2.2", "< 4.0"
spec.add_dependency "concurrent-ruby", "~> 1.3"
spec.add_dependency "json", ">= 2.0"

spec.add_development_dependency "rspec", "~> 3.13"
spec.add_development_dependency "rack-test", "~> 2.2"
spec.add_development_dependency "timecop", "~> 0.9"
spec.add_development_dependency "simplecov", "~> 0.22"
spec.add_development_dependency "rubocop", "~> 1.86"
spec.add_development_dependency "rubocop-rspec", "~> 3.9"
```

### Step 2: Create the Gemfile

Source rubygems.org, `gemspec` directive. Development group adds `combustion` (~> 1.5) and `rails` (>= 7.2) for Railtie integration tests (Part 3). Do NOT include `activerecord` or `sqlite3` as standalone dependencies.

### Step 3: Create Rakefile

Standard `RSpec::Core::RakeTask` setup, default task `:spec`.

### Step 4: Create LICENSE.txt

MIT license, copyright 2026 HarbourMaster.

### Step 5: Create version file

`OmniAuth::DeviceAuthorization::VERSION = "0.1.0"` at `lib/omniauth/device_authorization/version.rb`.

### Step 6: Create error classes

Per REQ-45, define at `lib/omniauth/device_authorization/errors.rb`:
- `Error < StandardError`
- `ConfigurationError < Error`
- `InvalidCodeError < Error`
- `CodeCollisionError < Error`

### Step 7: Create configuration class

Per REQ-42, `Config` at `lib/omniauth/device_authorization/config.rb` with all 13 attributes from the spec's configuration table. Use `attr_accessor` for all attributes.

Defaults per REQ-42: `path_prefix: "/device"`, `expires_in: 900`, `interval: 5`, `include_verification_uri_complete: true`. All optional callables (`render_verification_page`, `verification_page_css`, `layout`, `csrf_token_generator`, `csrf_token_validator`) and `user_code_generator` default to `nil` at the `Config` layer.

**`user_code_generator` `nil` semantics (REQ-42 vs REQ-38/REQ-39):** the spec table lists this as "(default generator)". The gem honours that intent at the `CodeGenerator` layer, NOT at the `Config` layer: when `Config#user_code_generator` is `nil`, `CodeGenerator` falls back to its built-in XXXX-XXXX generator (Task 3). Hosts can therefore inspect or mutate `config.user_code_generator` without confusing the Config object with the generator service. Document this in the Step 11 spec.

**Storage default wiring (REQ-37, REQ-42):** `Config` requires `storage/memory` at the top of `config.rb` (after `errors`) and lazy-initializes the default backend via a reader override:

```ruby
def storage
  @storage ||= Storage::Memory.new
end
```

This makes `Config.new.storage` always return a `Storage::Memory` instance unless the host explicitly assigns one via `config.storage = backend_instance` (REQ-37). Lazy initialization avoids the order-of-requires fragility of post-construction mutation: the entrypoint's require order does not affect default storage availability.

`validate!` raises `ConfigurationError` per REQ-43 (missing `verification_uri`) and REQ-44 (missing `authentication_url`).

**Config freezing:** After `validate!` succeeds, freeze the config object. Override `freeze` to freeze mutable string attributes first, then call `super`, returning `self`:

```ruby
def freeze
  [path_prefix, verification_uri, authentication_url, verification_page_css].each do |s|
    s.freeze if s.is_a?(String)
  end
  super
end
```

The middleware constructor calls `@config.validate!` which then calls `@config.freeze`. Frozen-config + thread-safe storage gives the thread-safety property required by REQ-46.

### Step 8: Create the main entrypoint

`lib/omniauth/device_authorization.rb` — module with `.configuration`, `.configure`, `.reset_configuration!` class methods. Requires `version`, `errors`, `config` (which itself requires `storage/base` and `storage/memory`). The default storage backend is supplied by the lazy reader in `Config#storage`; the entrypoint does NOT mutate `@storage` post-construction.

### Step 9: Create gem entrypoint

`lib/omniauth-device_authorization.rb` — requires `omniauth/device_authorization`.

### Step 10: Create spec_helper

Configure simplecov (95% minimum), require the gem, rack/test, timecop, json. After each spec, reset configuration and return timecop. Parallel test safety: each spec gets its own storage instance via config reset.

### Step 11: Write failing config spec

Cover the full Config contract:

- All defaults from REQ-42 (`path_prefix == "/device"`, `expires_in == 900`, `interval == 5`, `include_verification_uri_complete == true`, optional callables `nil`).
- **`user_code_generator` defaults to `nil` at the Config layer:** `expect(Config.new.user_code_generator).to be_nil`. Add a comment in the spec asserting that "Task 3's `CodeGenerator` interprets `nil` as 'use the built-in default generator'." This is the documented contract bridging REQ-42 and REQ-38/39/40.
- **Default storage is `Storage::Memory`:** `expect(Config.new.storage).to be_a(OmniAuth::DeviceAuthorization::Storage::Memory)` and after `reset_configuration!`, `OmniAuth::DeviceAuthorization.configuration.storage` is also a `Storage::Memory`.
- **REQ-37 storage injection:** assigning `config.storage = backend_instance` returns that exact instance from the reader. Use a stub: `backend = double(:backend); config.storage = backend; expect(config.storage).to equal(backend)`.
- `validate!` error cases for REQ-43 (missing `verification_uri`) and REQ-44 (missing `authentication_url`); each raises `ConfigurationError` with a message naming the missing parameter.
- `validate!` succeeds when both required URIs are set; subsequent attribute mutation raises `FrozenError`. Test: configure both URIs, call `validate!` then `freeze`, then `expect { config.path_prefix << "x" }.to raise_error(FrozenError)`.
- `OmniAuth::DeviceAuthorization.configure { |c| ... }` DSL (REQ-3) yields the live config object.
- `reset_configuration!` returns a fresh, mutable Config with default storage restored.

### Step 12: Run tests — verify GREEN

Run: `bundle install && bundle exec rspec spec/omniauth/device_authorization/config_spec.rb`
Expected: GREEN (config and errors are implemented inline).

### Step 13: Commit

`feat(gem): add gem skeleton with configuration, errors, and spec infrastructure`

---

## Task 2: Storage Port and Memory Backend

**Satisfies:** REQ-33, REQ-34, REQ-35, REQ-36, REQ-37, REQ-46, REQ-47

**Depends on:** Task 1

**Files:**
- Create: `lib/omniauth/device_authorization/storage/base.rb`
- Create: `lib/omniauth/device_authorization/storage/memory.rb`
- Create: `spec/omniauth/device_authorization/storage/base_spec.rb`
- Create: `spec/omniauth/device_authorization/storage/memory_spec.rb`
- Create: `spec/support/shared_examples/storage_backend.rb`

### Step 1: Write shared examples for storage compliance

Per the spec's Test Tooling section, create `spec/support/shared_examples/storage_backend.rb` with `shared_examples "a device authorization storage backend"`. Cover all 6 methods from REQ-33: `store`, `find_by_device_code`, `find_by_user_code`, `update`, `delete`, `cleanup_expired!`. Include edge cases: nil returns for missing records, expired record cleanup.

### Step 2: Write base spec

Verify all 6 methods raise `NotImplementedError` per REQ-34 when called on a class that includes `Storage::Base`.

### Step 3: Write memory backend spec

Include the shared examples. Add specific tests:
- Internal store is a `Concurrent::Map` (REQ-47)
- `cleanup_expired!` uses collect-then-delete pattern (no deadlock on JRuby/TruffleRuby)

### Step 4: Run tests — verify RED

Run: `bundle exec rspec spec/omniauth/device_authorization/storage/`
Expected: RED (classes not implemented).

### Step 5: Implement Storage::Base

Module at `lib/omniauth/device_authorization/storage/base.rb` per REQ-33/REQ-34. All 6 methods raise `NotImplementedError`.

### Step 6: Implement Storage::Memory

Class at `lib/omniauth/device_authorization/storage/memory.rb` per REQ-35, REQ-46, REQ-47:
- Uses `Concurrent::Map` for thread-safe storage
- `store` and `find_by_*` return `.dup` copies to prevent shared references
- `cleanup_expired!` collects expired keys first, then deletes (avoids Concurrent::Map iteration deadlock)

**Race condition documentation:** The `update` method performs a non-atomic read-modify-write. Add a code comment documenting this as a known limitation of the in-memory backend for high-contention scenarios. Production deployments should use a database-backed backend with row-level locking.

### Step 7: Verify storage wiring (no Config change)

`Config` already requires `storage/memory` at the top of `config.rb` (Task 1 Step 7) and exposes the lazy reader `Config#storage` returning `Storage::Memory.new` on first access. The main entrypoint (`lib/omniauth/device_authorization.rb`) requires `config.rb`, which transitively loads both `storage/base` and `storage/memory`. No mutation of `@storage` happens in `initialize` — the lazy reader is the sole source of truth for the default backend.

Verify by running the Step 11 specs from Task 1: `Config.new.storage` is a `Storage::Memory`, and assigning `config.storage = backend` returns the assigned instance from the reader. No code change to `Config` is required at this step.

### Step 8: Run tests — verify GREEN

Run: `bundle exec rspec spec/omniauth/device_authorization/storage/`
Expected: GREEN.

### Step 9: Commit

`feat(storage): add storage port interface and thread-safe in-memory backend`

---

## Task 3: User Code Generator and Validator

**Satisfies:** REQ-7, REQ-8, REQ-38, REQ-39, REQ-40, REQ-41

**Depends on:** Task 2 (storage for collision detection)

**Files:**
- Create: `lib/omniauth/device_authorization/code_generator.rb`
- Create: `lib/omniauth/device_authorization/code_validator.rb`
- Create: `spec/omniauth/device_authorization/code_generator_spec.rb`
- Create: `spec/omniauth/device_authorization/code_validator_spec.rb`

### Step 1: Write failing CodeGenerator spec

Test `generate_device_code` returns 40-char lowercase hex (REQ-7). Test `generate_user_code` returns XXXX-XXXX format using restricted charset `ABCDEFGHJKMNPQRSTVWXYZ23456789` (REQ-8, REQ-39). Test collision detection: retries on collisions (REQ-41), raises `CodeCollisionError` after 10 attempts, does not consider expired codes as collisions. Test custom generator callable (REQ-38, REQ-40).

### Step 2: Run test — verify RED

Run: `bundle exec rspec spec/omniauth/device_authorization/code_generator_spec.rb`
Expected: RED.

### Step 3: Implement CodeGenerator

Class at `lib/omniauth/device_authorization/code_generator.rb`:
- Constructor takes `storage:` and optional `user_code_generator:` keyword args
- `generate_device_code`: `SecureRandom.hex(20)` per REQ-7
- `generate_user_code`: calls the generator callable, checks storage for collisions, retries up to 10 times per REQ-41, considers only non-expired pending records as collisions
- Default generator produces XXXX-XXXX from `CHARSET` using `SecureRandom.random_number`

### Step 4: Run test — verify GREEN

Run: `bundle exec rspec spec/omniauth/device_authorization/code_generator_spec.rb`
Expected: GREEN.

### Step 5: Write failing CodeValidator spec

Module `CodeValidator` with `.valid_user_code?` and `.validate_user_code!`. Cover:

- Accepts valid XXXX-XXXX codes drawn from the restricted charset.
- Rejects ambiguous chars (0, O, 1, I, L, U), nil, empty string, wrong length, lowercase, hyphen position errors, leading/trailing whitespace, special chars.
- Rejects injection-style inputs: `"' OR 1=1 --"`, `"<script>alert(1)</script>"`, `"javascript:alert(1)"`, `"\" or '1'='1"`, `"%00ABCD-1234"`, multi-megabyte strings.
- `validate_user_code!` raises `InvalidCodeError` with the fixed message `"Invalid user code format"`.
- **Error message hygiene:** the raised error's `.message` MUST NOT include any portion of the offending input. Spec example:
  ```ruby
  it "does not echo user input in error messages" do
    payload = "<script>alert(1)</script>"
    expect { described_class.validate_user_code!(payload) }
      .to raise_error(InvalidCodeError) { |e|
        expect(e.message).to eq("Invalid user code format")
        expect(e.message).not_to include("script")
        expect(e.message).not_to include("<")
        expect(e.message).not_to include(payload)
      }
  end
  ```

### Step 6: Run test — verify RED

Run: `bundle exec rspec spec/omniauth/device_authorization/code_validator_spec.rb`
Expected: RED.

### Step 7: Implement CodeValidator

Module at `lib/omniauth/device_authorization/code_validator.rb`:
- `VALID_USER_CODE_PATTERN` regex matching exactly XXXX-XXXX with restricted charset
- `.valid_user_code?` returns false for nil, non-String, length > 9, or non-matching
- `.validate_user_code!` raises `InvalidCodeError` with message exactly `"Invalid user code format"` (no user-supplied values in the error message)

### Step 8: Run test — verify GREEN

Run: `bundle exec rspec spec/omniauth/device_authorization/code_validator_spec.rb`
Expected: GREEN.

### Step 9: Wire into main entrypoint

Add requires for `code_generator` and `code_validator` to `lib/omniauth/device_authorization.rb`.

### Step 10: Commit

`feat(codes): add CodeGenerator with collision retry, CodeValidator for format validation`

---

## Task 4: Device Authorization Endpoint and Middleware Router

**Satisfies:** REQ-2, REQ-5, REQ-6, REQ-9, REQ-10, REQ-11, REQ-37

**Depends on:** Task 2 (storage), Task 3 (code generator)

**Files:**
- Create: `lib/omniauth/device_authorization/endpoints/authorize.rb`
- Create: `lib/omniauth/device_authorization/middleware.rb`
- Create: `spec/omniauth/device_authorization/endpoints/authorize_spec.rb`
- Create: `spec/support/shared_examples/no_cache_endpoint.rb`

### Step 1: Create shared no-cache endpoint example

Create `spec/support/shared_examples/no_cache_endpoint.rb` with `shared_examples "a no-cache endpoint"` that verifies `Cache-Control: no-store` and `Pragma: no-cache` response headers. This shared example will be included in the authorize endpoint spec and in every context of the token endpoint spec (REQ-11, REQ-25).

### Step 2: Write failing spec

Test per REQ-5 (POST, JSON response), REQ-6 (optional client_id/scope), REQ-9 (all response fields), REQ-10 (stored record with pending status), REQ-11 (Cache-Control/Pragma headers via shared example), REQ-2 (pass-through routing). Include:

- JSON request body parsing (`Content-Type: application/json` with body `{"client_id":"hm-cli","scope":"read"}`).
- Form-encoded request body parsing.
- `verification_uri_complete` presence/absence per `config.include_verification_uri_complete`.
- **Configured-backend integration (REQ-37):** in a context that sets `config.storage = Storage::Memory.new` to a fresh instance, after `POST /device/authorize` the stored record SHALL be retrievable via `config.storage.find_by_device_code(returned_device_code)` and SHALL have `status == "pending"` and the same `user_code` returned in the JSON response.
- **Stored record schema includes `last_polled_at` (cross-plan contract for Part 2 REQ-22/REQ-23):** the stored record's `last_polled_at` SHALL equal `created_at` at authorize time. This treats authorize-time as the baseline poll so the first token poll is gated by `interval` measured from creation. The decision is recorded in `design.md` "Spec Deltas" Delta 3.

  ```ruby
  it "initialises last_polled_at to created_at" do
    post "/device/authorize"
    record = config.storage.find_by_device_code(JSON.parse(last_response.body)["device_code"])
    expect(record["last_polled_at"]).to eq(record["created_at"])
  end
  ```

- **REQ-2 pass-through:** mount the middleware on a downstream Rack app `-> (_env) { [404, {}, ["Not Found"]] }`. Spec asserts:

  ```ruby
  it "passes non-prefixed paths through to the downstream app" do
    get "/api/health"
    expect(last_response.status).to eq(404)
    expect(last_response.body).to eq("Not Found")
  end
  ```

- **REQ-2 custom `path_prefix`:** with `config.path_prefix = "/oauth/device"`:

  ```ruby
  it "routes the configured prefix to the gem" do
    post "/oauth/device/authorize"
    expect(last_response.status).to eq(200)
    expect(JSON.parse(last_response.body)).to include("device_code", "user_code")
  end

  it "passes the default prefix through when a custom prefix is set" do
    post "/device/authorize"
    expect(last_response.status).to eq(404)
  end
  ```

### Step 3: Run test — verify RED

Run: `bundle exec rspec spec/omniauth/device_authorization/endpoints/authorize_spec.rb`
Expected: RED.

### Step 4: Implement Endpoints::Authorize

Class at `lib/omniauth/device_authorization/endpoints/authorize.rb`:
- Constructor takes `config`, creates `CodeGenerator` with `config.storage` and `config.user_code_generator` (passing `nil` triggers `CodeGenerator`'s built-in default)
- `call(env)`: parses params (form-encoded or JSON), generates device_code and user_code, stores record per REQ-10, builds response per REQ-9, sets no-cache headers per REQ-11
- Stored record fields: `device_code`, `user_code`, `client_id`, `scope`, `status: "pending"`, `created_at`, `expires_at` (= `created_at + config.expires_in`), `interval` (= `config.interval`), `last_polled_at` (= `created_at` so the first poll is gated by `interval` from creation)
- Rescues `CodeCollisionError` and returns 500 JSON error

### Step 5: Create initial Middleware (router stub)

Class at `lib/omniauth/device_authorization/middleware.rb` per REQ-1, REQ-2:
- Constructor takes `app`, reads config, calls `validate!` (which freezes config), creates endpoint instances
- `call(env)`: routes `POST <prefix>/authorize` to the authorize endpoint, passes all other requests to downstream app

This is a minimal router that will be extended in Part 2 with verify and token routes.

### Step 6: Wire into main entrypoint

Add requires for `endpoints/authorize` and `middleware`.

### Step 7: Run test — verify GREEN

Run: `bundle exec rspec spec/omniauth/device_authorization/endpoints/authorize_spec.rb`
Expected: GREEN.

### Step 8: Commit

`feat(authorize): add device authorization endpoint (POST /device/authorize)`

---

## Task 5: CI Workflow

**Satisfies:** Spec Test Tooling requirement ("CI SHALL run the test suite against Ruby 3.3, 3.4, and 4.0")

**Depends on:** Task 1

**Files:**
- Create: `.github/workflows/ci.yml`

### Step 1: Create GitHub Actions workflow

Create `.github/workflows/ci.yml` with:
- Trigger on push and pull_request for paths matching `gems/omniauth-device_authorization/**`
- Matrix strategy: Ruby 3.3, 3.4, 4.0
- Steps: checkout, setup-ruby (with bundler-cache), run `bundle exec rspec` in the gem directory
- Set working-directory to `gems/omniauth-device_authorization`

The workflow uses tag-pinned actions (`actions/checkout@v4`, `ruby/setup-ruby@v1`). SHA pinning is a project-wide policy decision; this workflow follows the existing repo convention of tag-pinning. Operators can swap to commit-SHA pins by updating the `uses:` lines if/when the policy changes.

```yaml
name: omniauth-device_authorization CI

on:
  push:
    paths: ['gems/omniauth-device_authorization/**']
  pull_request:
    paths: ['gems/omniauth-device_authorization/**']

jobs:
  test:
    runs-on: ubuntu-latest
    strategy:
      fail-fast: false
      matrix:
        ruby: ['3.3', '3.4', '4.0']
    steps:
      - uses: actions/checkout@v4
      - uses: ruby/setup-ruby@v1
        with:
          ruby-version: ${{ matrix.ruby }}
          bundler-cache: true
          working-directory: gems/omniauth-device_authorization
      - name: Run tests
        working-directory: gems/omniauth-device_authorization
        run: bundle exec rspec
```

### Step 2: Commit

`chore(ci): add CI workflow with Ruby 3.3, 3.4, 4.0 matrix`

---

## Verification Checklist (Part 1)

Run after all tasks complete:

- [ ] `bundle exec rspec` — all Part 1 specs pass (0 failures)
- [ ] Config: defaults (REQ-42), default storage is `Storage::Memory` via lazy reader (no constructor mutation), REQ-37 injection of custom backend, `user_code_generator` defaults to `nil` at Config layer (CodeGenerator interprets nil), validation (REQ-43, REQ-44), configure DSL (REQ-3), reset, freeze + FrozenError on string mutation
- [ ] Storage::Base: all methods raise NotImplementedError (REQ-34)
- [ ] Storage::Memory: shared examples pass (REQ-35), thread-safe Concurrent::Map (REQ-47), cleanup no deadlock, race condition documented in code comment
- [ ] CodeGenerator: device code 40-char hex (REQ-7), user code XXXX-XXXX (REQ-8, REQ-39), restricted charset, collision retry 10x (REQ-41), custom callable (REQ-38, REQ-40), `nil` user_code_generator at Config falls back to built-in default
- [ ] CodeValidator: accepts valid, rejects invalid/injection/XSS/oversized; `InvalidCodeError.message` is exactly `"Invalid user code format"` and does NOT echo any input
- [ ] Endpoints::Authorize: 200 JSON (REQ-5), optional client_id/scope (REQ-6), all fields (REQ-9), storage record incl. `last_polled_at == created_at` (REQ-10 + design.md Delta 3), no-cache headers via shared example (REQ-11), writes to the configured backend (REQ-37)
- [ ] Middleware: routes authorize endpoint (REQ-1), passes non-matching paths through to downstream app (REQ-2 pass-through spec), custom `path_prefix` routes correctly (REQ-2 custom prefix spec)
- [ ] CI workflow: Ruby 3.3, 3.4, 4.0 matrix (spec Test Tooling)
- [ ] `gem build omniauth-device_authorization.gemspec` produces a valid .gem file
- [ ] No `activerecord` or `sqlite3` in Gemfile
- [ ] `gemspec` declares `json >= 2.0`, `rubocop ~> 1.86`, `rubocop-rspec ~> 3.9` (spec deltas recorded in `design.md` "Spec Deltas" Delta 1)
