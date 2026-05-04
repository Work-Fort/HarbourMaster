---
type: plan
step: "2.1b"
title: "omniauth-device_authorization gem — Endpoints, Callbacks, and Integration"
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
related_plans: ["tasks-part1", "tasks-part3"]
---

# omniauth-device_authorization Gem — Part 2: Endpoints, Callbacks, and Integration

Adds the verification page, token polling endpoint, authorization/denial callbacks, full middleware routing, integration tests, and README. After this plan, the gem is a complete standalone Rack middleware implementing RFC 8628.

All build/test commands use `bundle exec rspec`. TDD flow: write failing test, verify fail, implement, verify pass, commit.

> **Working directory:** `gems/omniauth-device_authorization/`
> **Depends on:** Part 1 (tasks-part1.md) must be complete.
>
> **Spec delta:** the `denied`-state branch on `POST /device/verify` (Task 1) renders a distinct user-facing message rather than the spec-literal "Invalid or expired code". This is recorded in `design.md` "Spec Deltas" Delta 2 and documented as a deliberate UX extension in the README "User-Facing Behaviour Notes" subsection (Task 5).

---

## Prerequisites

1. Part 1 complete: gem skeleton, config, storage, code generator/validator, authorize endpoint, middleware stub, CI workflow.
2. `bundle exec rspec` passes for all Part 1 specs.

---

## Task 1: Verification Page Endpoint

**Satisfies:** REQ-12, REQ-13, REQ-14, REQ-15, REQ-16, REQ-17, REQ-18

**Depends on:** Part 1 Task 4 (middleware router)

**Files:**
- Create: `lib/omniauth/device_authorization/endpoints/verify.rb`
- Create: `lib/omniauth/device_authorization/templates/verify.html.erb`
- Create: `spec/omniauth/device_authorization/endpoints/verify_spec.rb`
- Modify: `lib/omniauth/device_authorization/middleware.rb` (add verify route)

### Step 1: Write failing spec

Cover all REQ-12 through REQ-18:

**GET /device/verify (REQ-12, REQ-13, REQ-14):**
- Returns 200 with text/html content type
- Contains HTML5 form with text input named `user_code`, submit button
- Contains `<meta name="viewport">` tag, inline `<style>` tag
- Without query param: empty input value.
- With `user_code` query param: pre-fills input (REQ-13).
- XSS prevention (parameterized spec — assert each payload appears HTML-escaped in the rendered body, not as raw markup):
  - `<script>alert(1)</script>`
  - `"><script>alert(1)</script>` (attribute-breakout)
  - `<img src=x onerror=alert(1)>`
  - `javascript:alert(1)` (verify not echoed in any href/src context)
  - `\u003cscript\u003e` (Unicode escape)
  - `&lt;script&gt;` (already-encoded — should not be double-decoded)
  - `"`, `'`, `&`, `<`, `>` individually
- With CSRF generator configured: includes hidden `csrf_token` field (REQ-14).
- With custom CSS (REQ-17): uses replacement CSS
- With layout wrapper (REQ-18): wraps form fragment in layout callable, no duplicate `<!DOCTYPE>`
- With custom renderer (REQ-16): uses custom callable, returns its rack response triplet

**POST /device/verify (REQ-15):**
- Valid pending code: redirects 302 to `authentication_url?user_code=<code>`.
- Not found code: renders page with "Invalid or expired code" error message.
- Expired code: renders page with "Invalid or expired code" error message.
- Already authorized code: renders page with "This device has already been authorized".
- Denied code: renders page with "This device has been denied. Please request a new code." This is an intentional spec extension recorded in `design.md` "Spec Deltas" Delta 2: REQ-15 enumerates not-found/expired, pending, and already-authorized cases only, while the implementation adds a fourth user-facing message for the `denied` status. Rationale: the spec-literal "Invalid or expired code" message would invite users to retry with the same denied code; explicit denial UX prevents wasted user effort. The README "User-Facing Behaviour Notes" subsection (Task 5) surfaces this extension to gem consumers, and the `spec-writer` agent will refresh REQ-15 to enumerate the denied case after implementation lands.
- CSRF validation: rejects 403 with invalid token, accepts with valid token.

**POST format validation:**
- Invalid format user_code (injection payloads, wrong format, oversized): returns an **HTML** error page (not JSON) with the verification form re-rendered and an error message "Invalid user code format". Format validation runs BEFORE storage lookup. Spec asserts `storage.find_by_user_code` is NOT called when format validation fails (use a spy or counting double on storage).

### Step 2: Run test — verify RED

Run: `bundle exec rspec spec/omniauth/device_authorization/endpoints/verify_spec.rb`
Expected: RED.

### Step 3: Create the ERB template

Single template at `lib/omniauth/device_authorization/templates/verify.html.erb`. The same file renders both modes via a top-level `<% if has_layout -%> ... <% else -%> ... <% end -%>` switch:

- When `has_layout` is false: emits a full HTML5 document with `<!DOCTYPE html>`, `<head>` containing the viewport meta and inline `<style>` block, then `<body>` with the form (REQ-14).
- When `has_layout` is true: emits only the form fragment (no `<!DOCTYPE>`, no `<head>`, no `<style>`); the calling code wraps the fragment via `config.layout.call(fragment_html)` per REQ-18.

All user-provided values (`user_code`, `error`, `form_action`, `csrf_token`) are escaped with `ERB::Util.h()` to prevent XSS. Variables resolve through reader methods on a `Struct` rendering context (Step 4); this avoids `instance_eval { binding }` and works on Ruby 3.3, 3.4, 4.0 without local-variable scoping issues.

Template structure per REQ-14:
- HTML5 `<form>` with `method="post"` and `action` set to `<%= h form_action %>`.
- Text input named `user_code` with `value="<%= h user_code %>"` (REQ-13), `autocomplete="off"`, `autofocus`, placeholder `XXXX-XXXX`, plus `pattern` and `maxlength` attributes for client-side hint.
- Hidden `csrf_token` field rendered only when `csrf_token` is present.
- Error display `<div class="error"><%= h error %></div>` rendered only when `error` is present.
- Submit button.
- Inline CSS in the no-layout branch only (default `DEFAULT_CSS`, replaceable via REQ-17 `verification_page_css`).

### Step 4: Implement Endpoints::Verify

Class at `lib/omniauth/device_authorization/endpoints/verify.rb`:

- `DEFAULT_CSS` constant with minimal, accessible inline styles.
- `TEMPLATE_PATH` constant pointing to the single ERB template.
- `RenderContext` rendering struct (defined inside the class) with explicit reader methods for ERB:

  ```ruby
  RenderContext = Struct.new(
    :css, :form_action, :user_code, :error, :csrf_token, :has_layout, keyword_init: true
  ) do
    def get_binding
      binding
    end
  end
  ```

  Render with `ERB.new(File.read(TEMPLATE_PATH), trim_mode: "-").result(context.get_binding)`. Using `trim_mode: "-"` makes `<% -%>` strip trailing newlines deterministically across Ruby versions.

- `call(env)` dispatches on `env["REQUEST_METHOD"]` — `GET` to `handle_get`, `POST` to `handle_post`, anything else returns 405.

**GET handler (REQ-12, REQ-13):**
- Reads `user_code` from `Rack::Request#params` (default empty string).
- Calls `render_page(env, user_code: user_code, error: nil)`.

**POST handler (REQ-15):**
- CSRF validation first: if `config.csrf_token_validator` is configured, call it with `(env, params["csrf_token"])` (validators return boolean); on `false` return `[403, {"content-type" => "text/plain"}, ["Forbidden"]]`. Skip validation when no validator is configured.
- Read and strip `user_code` from form params.
- Format validation via `CodeValidator.valid_user_code?` — on failure, render the verification page HTML with error `"Invalid user code format"` (HTML response, not JSON). Storage lookup MUST NOT run when format validation fails.
- Storage lookup: `config.storage.find_by_user_code(user_code)`.
- Not found / expired (`Time.now.utc > record["expires_at"]`): render page with error `"Invalid or expired code"`.
- Status `pending`: redirect 302 to the `authentication_url` with `user_code` appended. The composition MUST handle an `authentication_url` that already contains a query string. Use `URI.parse(config.authentication_url)`, append the encoded `user_code` to `uri.query` (joining existing params with `&`), and emit `uri.to_s` as the `Location` header. Equivalent inline form:

  ```ruby
  separator = config.authentication_url.include?("?") ? "&" : "?"
  encoded = URI.encode_www_form_component(user_code)
  location = "#{config.authentication_url}#{separator}user_code=#{encoded}"
  ```

  Spec cases (REQ-15):
  - `authentication_url: "/auth/login"` → Location `"/auth/login?user_code=ABCD-1234"` (no existing `?`).
  - `authentication_url: "/auth/login?next=/x"` → Location `"/auth/login?next=/x&user_code=ABCD-1234"` (preserves existing query).
  - `authentication_url: "/auth/login?next=/x&fresh=1"` → Location `"/auth/login?next=/x&fresh=1&user_code=ABCD-1234"`.
- Status `authorized`: render page with success message `"This device has already been authorized"`.
- Status `denied`: render page with message `"This device has been denied. Please request a new code."` (the verify endpoint distinguishes denied from invalid so users get accurate UX feedback).
- Any other status: render page with error `"Invalid or expired code"` (defensive default).

**render_page:**
- If `config.render_verification_page` is set (REQ-16): delegate to it with `(env, locals)` where `locals` is `{ user_code:, error:, csrf_token: }`. Return its triplet directly.
- Otherwise:
  - Compute `csrf_token = config.csrf_token_generator&.call(env)`.
  - Compute `css = config.verification_page_css || DEFAULT_CSS`.
  - Determine `has_layout = !config.layout.nil?`.
  - Build `context = RenderContext.new(css:, form_action: "#{config.path_prefix}/verify", user_code:, error:, csrf_token:, has_layout:)`.
  - Render `body = ERB.new(File.read(TEMPLATE_PATH), trim_mode: "-").result(context.get_binding)`.
  - If `has_layout`: `body = config.layout.call(body)`.
  - Return `[200, {"content-type" => "text/html; charset=utf-8"}, [body]]`.

### Step 5: Update middleware routing

Add verify route to `Middleware#call`: `GET|POST <prefix>/verify` dispatches to `Endpoints::Verify`.

### Step 6: Run test — verify GREEN

Run: `bundle exec rspec spec/omniauth/device_authorization/endpoints/verify_spec.rb`
Expected: GREEN.

### Step 7: Commit

`feat(verify): add verification page endpoint with XSS prevention, CSRF, and layout support`

---

## Task 2: Token Polling Endpoint

**Satisfies:** REQ-19, REQ-20, REQ-21, REQ-22, REQ-23, REQ-24, REQ-25

**Depends on:** Part 1 Task 4 (middleware router)

**Files:**
- Create: `lib/omniauth/device_authorization/endpoints/token.rb`
- Create: `lib/omniauth/device_authorization/request_parser.rb`
- Create: `spec/omniauth/device_authorization/endpoints/token_spec.rb`
- Create: `spec/omniauth/device_authorization/request_parser_spec.rb`
- Modify: `lib/omniauth/device_authorization/middleware.rb` (add token route)

### Step 1: Write failing spec for the request parser

Create `spec/omniauth/device_authorization/request_parser_spec.rb` covering `RequestParser.parse(env)`:

- `Content-Type: application/x-www-form-urlencoded` body `device_code=abc` returns `{ "device_code" => "abc" }`.
- `Content-Type: application/json` body `{"device_code":"abc"}` returns `{ "device_code" => "abc" }`.
- `Content-Type: application/json; charset=utf-8` body `{"device_code":"abc"}` returns `{ "device_code" => "abc" }` (media type discrimination ignores params).
- `Content-Type: application/json` body `{` (malformed) returns `{}` (callers treat as missing param).
- `Content-Type: application/json` body `[1,2,3]` (Array body) returns `{}` (only Hash bodies are honored).
- `Content-Type: application/json` body `{}` returns `{}`.
- No `Content-Type` header, body `device_code=abc`, falls back to `Rack::Request#params` semantics.
- After parsing, `env["rack.input"]` is rewound (subsequent `read` returns full body) — required so middlewares downstream of the parser can re-read.

### Step 2: Implement RequestParser

Create `lib/omniauth/device_authorization/request_parser.rb`:

```ruby
require "json"
require "rack"

module OmniAuth
  module DeviceAuthorization
    module RequestParser
      JSON_MEDIA_TYPE = "application/json"

      def self.parse(env)
        request = Rack::Request.new(env)
        media = request.media_type # strips ;charset, returns nil if no Content-Type
        if media == JSON_MEDIA_TYPE
          parse_json_body(env)
        else
          request.params
        end
      end

      def self.parse_json_body(env)
        input = env["rack.input"]
        return {} unless input
        body = input.read
        input.rewind if input.respond_to?(:rewind)
        return {} if body.nil? || body.empty?
        parsed = JSON.parse(body)
        parsed.is_a?(Hash) ? parsed : {}
      rescue JSON::ParserError
        {}
      end
    end
  end
end
```

The parser is a discrimination function with explicit Hash-body discipline: malformed JSON, JSON Arrays, JSON scalars all degrade to `{}` so the caller's "missing param" branch handles them. This is shared by both authorize and token endpoints; the explicit refactor of `Endpoints::Authorize` to call `RequestParser.parse(env)` is performed in Task 4 Step 3 below (with a re-run of Part 1 authorize specs and a parity-spec extension covering malformed JSON / JSON Array bodies). Wire the require into `lib/omniauth/device_authorization.rb` after `code_validator`.

### Step 3: Run parser spec — verify GREEN

Run: `bundle exec rspec spec/omniauth/device_authorization/request_parser_spec.rb`
Expected: GREEN.

### Step 4: Write failing token endpoint spec

Cover the full REQ-19 through REQ-25 contract. Structure the spec as nested `context` blocks per scenario; **every context** invokes `it_behaves_like "a no-cache endpoint"` so REQ-25's "on all responses" rule is enforced for missing-param, not-found, expired, denied, pending, slow_down, and authorized paths alike (REQ-25).

Top-level expectations:

- `Content-Type: application/json` on every response (REQ-19).
- Missing `device_code` → 400 with body `{"error":"invalid_request","error_description":"Missing device_code parameter"}` (REQ-20). Both empty form body and absent `device_code` JSON key trigger this branch.
- JSON request bodies parsed via `RequestParser` (mirrors authorize endpoint behavior). Cover the same malformed/Array/charset cases as the parser spec but at the endpoint level: malformed JSON → treated as missing param.

**Status precedence (REQ-21 + REQ-22 interaction).** Order of checks in the implementation, asserted explicitly by spec contexts:

1. Parse → missing `device_code` → `invalid_request`.
2. Lookup → not found → `invalid_grant`.
3. Expired (`Time.now.utc > record["expires_at"]`) → `expired_token`.
4. Status `denied` → `access_denied`.
5. Status `authorized` → 200 with `record["grant"]`; delete record (REQ-24).
6. Status `pending`: rate-limit gate. If `Time.now.utc < record["last_polled_at"] + record["interval"]`, set `record["interval"] += 5`, set `record["last_polled_at"] = Time.now.utc`, persist via `storage.update`, return `slow_down`. Otherwise update `record["last_polled_at"] = Time.now.utc`, persist, return `authorization_pending`.

Terminal states (denied / expired / authorized) MUST short-circuit before any rate-limit check. Add specific specs:

- `denied` record polled within the configured interval → `access_denied` (NOT `slow_down`); `record["last_polled_at"]` is unchanged after the call (no need to extend the rate-limit window for a terminated request).
- `expired` record polled within the configured interval → `expired_token` (NOT `slow_down`).
- `authorized` record polled within the configured interval → 200 with grant body, record deleted, subsequent poll → `invalid_grant`.

**Rate limiting (REQ-22, REQ-23) timing rules:**

- First poll after creation (record's `last_polled_at == created_at`, polled at `created_at + 1s`, configured interval 5s) → `slow_down`. After the response, `record["interval"] == 10` and `record["last_polled_at"]` equals the poll time.
- Cumulative slow_down growth: starting at `interval = 5`, three consecutive in-window polls SHALL produce intervals 10, 15, 20 (each `slow_down` increments by 5); each response also updates `last_polled_at` to the current poll time so the next legal-poll deadline is `last_polled_at + new_interval`.
- After waiting past the cumulative interval, the next poll on a `pending` record returns `authorization_pending` (not `slow_down`); `last_polled_at` is updated to that poll time.
- Per REQ-23, `last_polled_at` is updated on every `pending` poll (slow_down OR authorization_pending), but NOT on terminal-state polls (denied/expired/authorized) — those bypass the rate-limit branch.

**One-time retrieval (REQ-24):** the first 200 response deletes the record; the subsequent poll falls through to the not-found branch and returns `invalid_grant` (verify the response body, not just the status).

**JSON request body acceptance** (mirrors parser spec): `Content-Type: application/json` body `{"device_code":"<code>"}` produces the same response as form-encoded; malformed JSON body → `invalid_request`; JSON Array body → `invalid_request`.

**`rack.input` rewind regression coverage at the endpoint level (REQ-2 passthrough interaction):**

The parser spec (Step 1) asserts `rack.input` is rewound after `RequestParser.parse_json_body`. Add an endpoint-level spec that verifies the rewind contract holds when the token endpoint is the first reader. Without this, a future change that bypasses or removes the rewind would not be caught by the parser unit spec because the parser may still be tested in isolation.

```ruby
it "leaves rack.input rewound for downstream readers after a JSON-bodied POST" do
  header "Content-Type", "application/json"
  body = JSON.generate({"device_code" => "abc"})
  post "/device/token", body
  # Re-read rack.input to ensure the endpoint did not leave it consumed.
  rewound = last_request.env["rack.input"]
  rewound.rewind if rewound.respond_to?(:rewind)
  expect(rewound.read).to eq(body)
end
```

Add the equivalent assertion to the authorize-endpoint parity spec (Task 4 Step 3).

### Step 5: Run token spec — verify RED

Run: `bundle exec rspec spec/omniauth/device_authorization/endpoints/token_spec.rb`
Expected: RED.

### Step 6: Implement Endpoints::Token

Class at `lib/omniauth/device_authorization/endpoints/token.rb`:

```ruby
require "json"
require "rack"
require_relative "../request_parser"

module OmniAuth
  module DeviceAuthorization
    module Endpoints
      class Token
        NO_CACHE_HEADERS = {
          "content-type"  => "application/json",
          "cache-control" => "no-store",
          "pragma"        => "no-cache"
        }.freeze

        def initialize(config)
          @config = config
        end

        def call(env)
          params = RequestParser.parse(env)
          device_code = params["device_code"]
          return error(400, "invalid_request", "Missing device_code parameter") if device_code.nil? || device_code.empty?

          record = storage.find_by_device_code(device_code)
          return error(400, "invalid_grant", "Invalid device code") if record.nil?

          now = Time.now.utc
          return error(400, "expired_token", "The device code has expired") if now > record["expires_at"]

          case record["status"]
          when "denied"
            error(400, "access_denied", "The user denied the request")
          when "authorized"
            grant = record["grant"]
            storage.delete(device_code)
            json_response(200, grant)
          when "pending"
            handle_pending(device_code, record, now)
          else
            error(400, "invalid_grant", "Invalid device code")
          end
        end

        private

        def handle_pending(device_code, record, now)
          last = record["last_polled_at"] || record["created_at"]
          interval = record["interval"] || @config.interval
          if now < last + interval
            new_interval = interval + 5
            storage.update(device_code, "interval" => new_interval, "last_polled_at" => now)
            error(400, "slow_down", "Polling too frequently, increase interval by 5 seconds")
          else
            storage.update(device_code, "last_polled_at" => now)
            error(400, "authorization_pending", nil)
          end
        end

        def storage
          @config.storage
        end

        def error(status, code, description)
          body = { "error" => code }
          body["error_description"] = description if description
          json_response(status, body)
        end

        def json_response(status, body)
          [status, NO_CACHE_HEADERS.dup, [JSON.generate(body)]]
        end
      end
    end
  end
end
```

Notes that satisfy the spec:

- Terminal states (`denied`, `authorized`) short-circuit before the rate-limit gate (REQ-21 precedence).
- `expired_token` short-circuits before status checks because expiry is independent of state (an expired authorized record cannot be retrieved).
- On the `pending` branch, `last_polled_at` is updated for both the `slow_down` and the normal response (REQ-23 "with each poll request").
- On `slow_down`, `interval` is increased by 5 *and* `last_polled_at` is reset, so the next legal-poll deadline grows monotonically. Three consecutive in-window polls produce intervals 10, 15, 20 as specified.
- Headers are duplicated per response so callers cannot mutate the frozen constant.

### Step 7: Update middleware routing

Add token route to `Middleware#call`: `POST <prefix>/token` dispatches to `Endpoints::Token`. Wire `request_parser` into `lib/omniauth/device_authorization.rb` requires.

### Step 8: Run token spec — verify GREEN

Run: `bundle exec rspec spec/omniauth/device_authorization/endpoints/token_spec.rb`
Expected: GREEN, including all rate-limit cumulative-growth and terminal-state-precedence specs and the no-cache shared example in every scenario context.

### Step 9: Commit

`feat(token): add token polling endpoint with rate limiting, terminal-state precedence, and JSON parser`

---

## Task 3: Authorization and Denial Callbacks

**Satisfies:** REQ-26, REQ-27, REQ-28, REQ-29, REQ-30, REQ-31, REQ-32

**Depends on:** Part 1 Task 2 (storage)

**Files:**
- Modify: `lib/omniauth/device_authorization.rb` (add `authorize!` and `deny!` class methods)
- Create: `spec/omniauth/device_authorization/callbacks_spec.rb`

### Step 1: Write failing spec

Test `OmniAuth::DeviceAuthorization.authorize!(user_code, grant)`:
- Valid pending code with a Hash grant: updates status to `authorized`, stores grant verbatim, returns the updated record (REQ-26, REQ-27, REQ-29).
- Not found code: raises `InvalidCodeError` (REQ-28).
- Expired code: raises `InvalidCodeError` (REQ-28).
- Already authorized code: raises `InvalidCodeError` (REQ-28).
- Denied code: raises `InvalidCodeError` (REQ-28).

**Grant type guard (REQ-27 input contract):**
REQ-27 specifies the `grant` parameter is a JSON-serializable Hash. The gem MUST refuse non-Hash inputs at the boundary so it never serializes a JSON scalar/Array as the token-endpoint response body.

- `authorize!("ABCD-1234", nil)` raises `ArgumentError` with message `"grant must be a Hash"`.
- `authorize!("ABCD-1234", [])` raises `ArgumentError`.
- `authorize!("ABCD-1234", "string")` raises `ArgumentError`.
- `authorize!("ABCD-1234", { "token" => "x" })` succeeds.
- The `ArgumentError` is raised BEFORE format validation and BEFORE storage lookup (verify on a stub storage that `find_by_user_code` is not called when the grant is invalid).

Test `OmniAuth::DeviceAuthorization.deny!(user_code)`:
- Valid pending code: updates status to `denied` (REQ-30, REQ-32).
- Not found code: raises `InvalidCodeError` (REQ-31).
- Expired code: raises `InvalidCodeError` (REQ-31).
- Non-pending code (already authorized OR already denied): raises `InvalidCodeError` (REQ-31).

**Format validation (injection prevention):**
- `authorize!` and `deny!` with SQL injection / XSS payloads (`"<script>alert(1)</script>"`, `"' OR 1=1 --"`, multi-megabyte strings, lowercase, ambiguous chars) raise `InvalidCodeError` with the fixed message `"Invalid user code format"` (matches Part 1 CodeValidator).
- Verify storage lookup does NOT run for malformed user codes.

**Error message hygiene:**
Error messages MUST NOT include user codes, internal status enum values, or any other request-derived data. Use these exact strings:

- Not found: `"Device authorization code not found"`.
- Expired: `"Device authorization code has expired"`.
- Not pending (called from `authorize!`): `"Device authorization code is not in a state that can be authorized"`.
- Not pending (called from `deny!`): `"Device authorization code is not in a state that can be denied"`.
- Format validation: `"Invalid user code format"` (raised by `CodeValidator`).

For each error, assert the raised `InvalidCodeError.message` matches the literal string and does NOT include the input user_code or the record's `status` value.

### Step 2: Run test — verify RED

Run: `bundle exec rspec spec/omniauth/device_authorization/callbacks_spec.rb`
Expected: RED.

### Step 3: Implement authorize! and deny!

Add to `OmniAuth::DeviceAuthorization` module in `lib/omniauth/device_authorization.rb`:

```ruby
def self.authorize!(user_code, grant)
  raise ArgumentError, "grant must be a Hash" unless grant.is_a?(Hash)
  record = find_pending_record!(user_code, action: :authorize)
  configuration.storage.update(record["device_code"], "status" => "authorized", "grant" => grant)
end

def self.deny!(user_code)
  record = find_pending_record!(user_code, action: :deny)
  configuration.storage.update(record["device_code"], "status" => "denied")
end

def self.find_pending_record!(user_code, action:)
  CodeValidator.validate_user_code!(user_code) # raises InvalidCodeError("Invalid user code format")
  record = configuration.storage.find_by_user_code(user_code)
  raise InvalidCodeError, "Device authorization code not found" if record.nil?
  raise InvalidCodeError, "Device authorization code has expired" if Time.now.utc > record["expires_at"]
  unless record["status"] == "pending"
    message = action == :authorize ?
      "Device authorization code is not in a state that can be authorized" :
      "Device authorization code is not in a state that can be denied"
    raise InvalidCodeError, message
  end
  record
end
private_class_method :find_pending_record!
```

Notes:

- `authorize!` checks the grant type *first* so a malformed grant never causes a storage lookup or partial mutation.
- `find_pending_record!` calls `CodeValidator.validate_user_code!` (Part 1 Task 3) before any storage interaction — injection payloads cannot reach the backend.
- Error messages are static strings; they never include the input `user_code` or the record's internal `status` value, satisfying the error-message hygiene rules.
- The `action:` keyword argument selects the appropriate "is not in a state that can be authorized/denied" message without leaking the actual status enum.

### Step 4: Run test — verify GREEN

Run: `bundle exec rspec spec/omniauth/device_authorization/callbacks_spec.rb`
Expected: GREEN.

### Step 5: Commit

`feat(callbacks): add authorize! and deny! class methods with format validation`

---

## Task 4: Complete Middleware Router, Path Prefix, and Authorize-Endpoint Parser Refactor

**Satisfies:** REQ-1, REQ-2, REQ-5, REQ-6, REQ-43, REQ-44

**Depends on:** Tasks 1-3 (all endpoints)

**Files:**
- Modify: `lib/omniauth/device_authorization/middleware.rb`
- Modify: `lib/omniauth/device_authorization/endpoints/authorize.rb`
- Modify: `spec/omniauth/device_authorization/endpoints/authorize_spec.rb`
- Create: `spec/omniauth/device_authorization/middleware_spec.rb`

### Step 1: Write failing middleware spec

Test the complete middleware:
- Rack middleware class usable via `use` (REQ-1)
- Routes `POST <prefix>/authorize` to authorize endpoint
- Routes `GET <prefix>/verify` and `POST <prefix>/verify` to verify endpoint
- Routes `POST <prefix>/token` to token endpoint
- Passes non-matching requests to downstream app unchanged (REQ-2) — repeats Part 1 Task 4 expectations now that all three endpoints are present
- Custom path prefix: `path_prefix: "/oauth/device"` routes correctly, default paths pass through
- Config validation: raises `ConfigurationError` at initialization for missing `verification_uri` (REQ-43) and missing `authentication_url` (REQ-44)

### Step 2: Run middleware spec — verify RED

Run: `bundle exec rspec spec/omniauth/device_authorization/middleware_spec.rb`
Expected: RED.

### Step 3: Refactor `Endpoints::Authorize` to use `RequestParser` (cross-plan amendment)

The Part 1 implementation of `Endpoints::Authorize` parses params inline. With `RequestParser` introduced in Task 2, both endpoints SHALL share the same parsing strategy so malformed JSON, JSON Arrays, and `application/json; charset=utf-8` headers behave identically across the gem.

1. **Modify `lib/omniauth/device_authorization/endpoints/authorize.rb`:** replace the inline param-reading code in `#call` with `params = OmniAuth::DeviceAuthorization::RequestParser.parse(env)`. Read `client_id` and `scope` from this Hash. Add `require_relative "../request_parser"` at the top of the file.

2. **Extend `spec/omniauth/device_authorization/endpoints/authorize_spec.rb`** with parity contexts that mirror the parser-spec edge cases at the endpoint level:

   ```ruby
   context "with Content-Type: application/json; charset=utf-8" do
     it "accepts the JSON body" do
       header "Content-Type", "application/json; charset=utf-8"
       post "/device/authorize", JSON.generate({"client_id" => "hm-cli"})
       expect(last_response.status).to eq(200)
       record = config.storage.find_by_device_code(JSON.parse(last_response.body)["device_code"])
       expect(record["client_id"]).to eq("hm-cli")
     end
   end

   context "with malformed JSON body" do
     it "treats it as missing params and returns 200 with nil client_id/scope" do
       header "Content-Type", "application/json"
       post "/device/authorize", "{not-json"
       expect(last_response.status).to eq(200)
       record = config.storage.find_by_device_code(JSON.parse(last_response.body)["device_code"])
       expect(record["client_id"]).to be_nil
       expect(record["scope"]).to be_nil
     end
   end

   context "with JSON Array body" do
     it "ignores the body (Hash-only discipline)" do
       header "Content-Type", "application/json"
       post "/device/authorize", "[1,2,3]"
       expect(last_response.status).to eq(200)
       record = config.storage.find_by_device_code(JSON.parse(last_response.body)["device_code"])
       expect(record["client_id"]).to be_nil
     end
   end
   ```

3. **Re-run Part 1 authorize specs** to verify the refactor is non-regressing:

   `bundle exec rspec spec/omniauth/device_authorization/endpoints/authorize_spec.rb`
   Expected: GREEN, including the original Part 1 spec cases AND the new parity contexts.

### Step 4: Complete the middleware

Update `lib/omniauth/device_authorization/middleware.rb`:
- Constructor creates all three endpoint instances (authorize, verify, token)
- `call(env)` routes based on path and method matching against `@config.path_prefix`
- All non-matching paths pass through to `@app.call(env)`

The middleware is already partially implemented from Part 1 Task 4. This step completes routing for verify and token endpoints.

### Step 5: Run middleware spec — verify GREEN

Run: `bundle exec rspec spec/omniauth/device_authorization/middleware_spec.rb`
Expected: GREEN.

### Step 6: Commit

`feat(middleware): complete routing for all endpoints with path prefix support and unify request parsing`

---

## Task 5: Full Integration Tests and README

**Satisfies:** All REQs (integration validation), REQ-36 (README documents Memory limitation)

**Depends on:** Tasks 1-4

**Files:**
- Create: `spec/integration/full_flow_spec.rb`
- Create: `README.md`

### Step 1: Write integration specs

End-to-end tests covering the full device authorization lifecycle per the spec's Scenarios section:

**Authorization flow:**
1. `POST /device/authorize` with `client_id` — get device_code, user_code
2. `POST /device/token` with device_code — get `authorization_pending`
3. `GET /device/verify?user_code=<code>` — verify page with pre-filled code
4. `POST /device/verify` with user_code — redirect to authentication_url
5. `OmniAuth::DeviceAuthorization.authorize!(user_code, grant)` — authorize
6. `POST /device/token` (after interval) — get grant payload (200)
7. `POST /device/token` again — get `invalid_grant` (one-time retrieval per REQ-24)

**Denial flow:**
1. Authorize request, get codes
2. `deny!(user_code)`
3. Poll — get `access_denied`

**Expiry flow:**
1. Authorize request, get codes
2. Time travel past expiry
3. Poll — get `expired_token`

**Rate limiting flow (cumulative slow_down growth):**
1. Authorize request → record created with `interval = 5`.
2. Poll within window → second poll receives `slow_down`; verify `record["interval"] == 10`.
3. Time-travel forward by 6 seconds (less than the new 10s interval) → third poll receives `slow_down`; verify `record["interval"] == 15`.
4. Time-travel forward by 10 seconds (less than new 15s interval) → fourth poll receives `slow_down`; verify `record["interval"] == 20`.
5. Time-travel forward by 21 seconds (past the cumulative interval) → fifth poll receives `authorization_pending` (not `slow_down`); verify `record["last_polled_at"]` updated to current time.
6. Verify `last_polled_at` was updated on every poll in steps 2-5 (REQ-23 "with each poll request").

### Step 2: Run integration tests — verify GREEN

Run: `bundle exec rspec spec/integration/full_flow_spec.rb`
Expected: GREEN.

### Step 3: Create README.md

Document per REQ-36 (Memory limitation) and for general usability:

- Installation.
- Quick Start: `config.ru` example for any Rack app, including a stub `authentication_url` controller and a host-level CSRF gateway example.
- Configuration table — all 13 parameters from REQ-42, referencing the spec for details. The table MUST document the CSRF callable arities so hosts implementing custom CSRF can match them on first attempt:
  - `csrf_token_generator.call(env) -> String|nil` — receives the Rack `env` Hash, returns a token string (or `nil` to skip rendering the hidden field).
  - `csrf_token_validator.call(env, submitted_token) -> Boolean` — receives the Rack `env` Hash and the token submitted in the form's `csrf_token` field; returns `true` to accept, `false` to render 403 Forbidden.
- Endpoint reference — `POST /device/authorize`, `GET/POST /device/verify`, `POST /device/token`.
- Authorization callbacks — `authorize!(user_code, grant)`, `deny!(user_code)`. Document that `grant` MUST be a Hash; non-Hash grants raise `ArgumentError`.
- Custom verification page renderer (REQ-16), CSS (REQ-17), layout (REQ-18).
- Custom storage backends — implement `Storage::Base`; thread-safety is the backend's responsibility.
- Custom code generators (REQ-38, REQ-40).
- Thread safety — middleware is thread-safe, default Memory backend uses `Concurrent::Map` (REQ-46, REQ-47); custom backends MUST guarantee their own thread safety.
- **In-memory backend limitation (REQ-36):** "The in-memory storage backend is NOT suitable for multi-process production deployments. Use a database-backed or Redis-backed custom backend in production."
- Security considerations — no logging of codes, format validation prevents storage-side injection, error messages never echo input, CSRF protection delegated to the host application.

**Standalone Rack vs. Rails (mode comparison subsection):** explicitly call out the differences so readers do not assume Rails-style auto-configuration in standalone mode:

| Concern | Standalone Rack | Rails (Railtie, Part 3) |
|---|---|---|
| Middleware insertion | Host calls `use OmniAuth::DeviceAuthorization::Middleware` | Auto-inserted after session middleware (REQ-48) |
| CSRF protection | Host MUST configure `csrf_token_generator` and `csrf_token_validator`, OR mount the gem behind a CSRF-enforcing layer | Auto-configured using `ActionController::RequestForgeryProtection` (REQ-50); overridable per-attribute |
| Session middleware | Host responsibility — gem does NOT mount one | Provided by Rails (`ActionDispatch::Session::*`); Railtie inserts gem after it |
| Configuration | `OmniAuth::DeviceAuthorization.configure { \|c\| ... }` | `Rails.application.config.device_authorization.<attr> = ...` (REQ-49) |
| Storage backend thread safety | Host responsibility for any custom backend | Same; Rails does not change the contract |

**User-Facing Behaviour Notes (subsection):** include a labelled section in the README documenting deliberate spec extensions so consumers are not surprised by behaviour that exceeds the literal RFC/spec wording:

- **Denied-state message on `POST /device/verify`:** when a user submits a code whose status is `denied`, the verification page renders "This device has been denied. Please request a new code." rather than the generic "Invalid or expired code". This is a deliberate UX extension over REQ-15: it prevents users from retrying with a code that will never succeed. The spec will be refreshed to enumerate this case (see `design.md` "Spec Deltas" Delta 2).
- **`last_polled_at` initialisation:** the authorize endpoint stores `last_polled_at = created_at`, so the very first poll after authorize is gated by `interval` measured from creation. This reduces racy "authorize-then-immediately-poll" patterns. Recorded as Delta 3 in `design.md`.

- Cross-reference Part 3 documentation for Rails-specific setup (initializer example, version compatibility).

Do NOT document an ActiveRecord backend or a Rails generator — these are not in the gem's scope. Do mention that Rails integration is available via the optional Railtie (Part 3 work).

### Step 4: Run full test suite

Run: `bundle exec rspec`
Expected: All specs GREEN, simplecov >= 95% coverage.

### Step 5: Commit

`feat(integration): add full lifecycle integration tests and README`

---

## Verification Checklist (Part 2)

Run after all tasks complete:

- [ ] `bundle exec rspec` — all Part 1 + Part 2 specs pass (0 failures)
- [ ] Verify endpoint GET: renders HTML form (REQ-12), pre-fills code (REQ-13), viewport/style/CSRF (REQ-14), parameterized XSS payload list all escaped
- [ ] Verify endpoint POST: lookup + redirect/error/success per REQ-15; denied status renders "This device has been denied" (recorded delta in `design.md` Delta 2); custom renderer (REQ-16); custom CSS (REQ-17); layout wrapper (REQ-18)
- [ ] Verify POST redirect: `?` vs `&` separator chosen based on whether `authentication_url` already contains a query string; spec covers all three cases (no query / single param / multiple params)
- [ ] Verify POST format validation: returns HTML error page (not JSON) for bad format; storage lookup is NOT called for malformed user codes
- [ ] Verify template: single ERB template renders both layout and no-layout modes via `has_layout` switch; rendered through a `Struct` binding context, not `instance_eval { binding }`
- [ ] RequestParser: form-encoded, JSON Hash, JSON with charset param, malformed JSON → `{}`, JSON Array → `{}`, JSON empty body → `{}`; `rack.input` rewound after parse
- [ ] Token endpoint: JSON responses (REQ-19), missing device_code (REQ-20), all status codes (REQ-21), terminal-state precedence (denied/expired/authorized short-circuit before rate limit), `slow_down` cumulative growth 5 → 10 → 15 → 20 (REQ-22), `last_polled_at` updated on every pending poll including slow_down (REQ-23), one-time retrieval/delete (REQ-24), `Cache-Control: no-store` + `Pragma: no-cache` asserted in EVERY context block (REQ-25), `rack.input` rewind regression spec
- [ ] Authorize endpoint refactored to use `RequestParser` (Task 4 Step 3): Part 1 specs still GREEN; new parity contexts cover `application/json; charset=utf-8`, malformed JSON, JSON Array; rewind regression spec passes
- [ ] Callbacks: authorize! (REQ-26-29) including `ArgumentError` on non-Hash grant; deny! (REQ-30-32); format validation before storage lookup; error messages match exact static strings and never echo user_code or status
- [ ] Middleware: complete routing (REQ-1, REQ-2), custom prefix, passthrough, config validation (REQ-43, REQ-44)
- [ ] Integration: full auth flow, denial flow, expiry flow, multi-step rate-limit flow with cumulative slow_down growth
- [ ] README: Memory limitation documented (REQ-36); Standalone Rack vs Rails comparison section present; CSRF callable arities documented in the configuration table; "User-Facing Behaviour Notes" subsection lists the denied-message and last_polled_at deltas; no references to ActiveRecord backend or Rails generator
- [ ] simplecov >= 95% line coverage
- [ ] `gem build omniauth-device_authorization.gemspec` — valid .gem
- [ ] No runtime dependency on `omniauth`, `rails`, or any framework gem
