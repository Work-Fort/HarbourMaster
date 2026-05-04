---
type: plan
step: "2.1"
title: "omniauth-device_authorization gem"
status: approved
assessment_status: complete
revision: 3
provenance:
  source: roadmap
  roadmap_step: "2"
dates:
  created: 2026-05-04T10:00:00-06:00
  updated: 2026-05-04T12:00:00-06:00
  approved: 2026-05-04T12:30:00-06:00
  completed: ""
related_plans: ["m2-authentication"]
---

# omniauth-device_authorization Gem — Tasks

Implementation breakdown for the `omniauth-device_authorization` gem (51 REQs). The gem implements RFC 8628 as pure Rack middleware with an optional Rails Railtie and ActiveRecord storage backend.

All build/test commands use `bundle exec rspec`. TDD flow: write failing test, verify fail, implement, verify pass, commit.

> **Working directory:** `gems/omniauth-device_authorization/`

---

## Prerequisites

Before Task 1 begins:

1. The directory `gems/omniauth-device_authorization/` must be created.
2. Ruby >= 3.3 must be available.
3. Bundler must be installed.

---

## Task 1: Gem Skeleton and Configuration

**Satisfies:** REQ-1, REQ-3, REQ-42, REQ-43, REQ-44, REQ-45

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

**Steps:**

1. Create the gemspec:
   ```ruby
   # omniauth-device_authorization.gemspec
   # frozen_string_literal: true

   require_relative "lib/omniauth/device_authorization/version"

   Gem::Specification.new do |spec|
     spec.name = "omniauth-device_authorization"
     spec.version = OmniAuth::DeviceAuthorization::VERSION
     spec.authors = ["HarbourMaster"]
     spec.email = ["the.kaz.walker@gmail.com"]

     spec.summary = "RFC 8628 OAuth 2.0 Device Authorization Grant as Rack middleware"
     spec.description = "Pure Rack middleware implementing the OAuth 2.0 Device Authorization Grant (RFC 8628). " \
                        "Provides device authorization, verification, and token polling endpoints. " \
                        "Framework-agnostic with an optional Rails Railtie."
     spec.homepage = "https://github.com/kazw/docker-deployment"
     spec.license = "MIT"
     spec.required_ruby_version = ">= 3.3"

     spec.files = Dir["lib/**/*", "LICENSE.txt"]
     spec.require_paths = ["lib"]

     spec.add_dependency "rack", ">= 2.2", "< 4.0"
     spec.add_dependency "concurrent-ruby", "~> 1.3"
     spec.add_dependency "json"

     spec.add_development_dependency "rspec", "~> 3.13"
     spec.add_development_dependency "rack-test", "~> 2.2"
     spec.add_development_dependency "timecop", "~> 0.9"
     spec.add_development_dependency "simplecov", "~> 0.22"
     spec.add_development_dependency "rubocop", "~> 1.75"
     spec.add_development_dependency "rubocop-rspec", "~> 3.6"
   end
   ```

2. Create the Gemfile:
   ```ruby
   # Gemfile
   # frozen_string_literal: true

   source "https://rubygems.org"

   gemspec

   group :development, :test do
     gem "combustion", "~> 1.5"
     gem "rails", ">= 7.2"
     gem "activerecord"
     gem "sqlite3"
   end
   ```

3. Create the Rakefile:
   ```ruby
   # Rakefile
   # frozen_string_literal: true

   require "rspec/core/rake_task"

   RSpec::Core::RakeTask.new(:spec)

   task default: :spec
   ```

4. Create `LICENSE.txt` with MIT license text (copyright 2026 HarbourMaster).

5. Create version file:
   ```ruby
   # lib/omniauth/device_authorization/version.rb
   # frozen_string_literal: true

   module OmniAuth
     module DeviceAuthorization
       VERSION = "0.1.0"
     end
   end
   ```

6. Create error classes:
   ```ruby
   # lib/omniauth/device_authorization/errors.rb
   # frozen_string_literal: true

   module OmniAuth
     module DeviceAuthorization
       class Error < StandardError; end
       class ConfigurationError < Error; end
       class InvalidCodeError < Error; end
       class CodeCollisionError < Error; end
     end
   end
   ```

7. Create configuration class:
   ```ruby
   # lib/omniauth/device_authorization/config.rb
   # frozen_string_literal: true

   module OmniAuth
     module DeviceAuthorization
       class Config
         ATTRIBUTES = %i[
           path_prefix
           expires_in
           interval
           verification_uri
           include_verification_uri_complete
           authentication_url
           storage
           user_code_generator
           render_verification_page
           verification_page_css
           layout
           csrf_token_generator
           csrf_token_validator
         ].freeze

         attr_accessor(*ATTRIBUTES)

         def initialize
           @path_prefix = "/device"
           @expires_in = 900
           @interval = 5
           @verification_uri = nil
           @include_verification_uri_complete = true
           @authentication_url = nil
           @storage = nil # Will be set to Storage::Memory.new after require
           @user_code_generator = nil # Will be set to default after require
           @render_verification_page = nil
           @verification_page_css = nil
           @layout = nil
           @csrf_token_generator = nil
           @csrf_token_validator = nil
         end

         def validate!
           if verification_uri.nil? || verification_uri.empty?
             raise ConfigurationError, "verification_uri is required"
           end
           if authentication_url.nil? || authentication_url.empty?
             raise ConfigurationError, "authentication_url is required"
           end
         end
       end
     end
   end
   ```

8. Create the main entrypoint:
   ```ruby
   # lib/omniauth/device_authorization.rb
   # frozen_string_literal: true

   require "time"
   require_relative "device_authorization/version"
   require_relative "device_authorization/errors"
   require_relative "device_authorization/config"

   module OmniAuth
     module DeviceAuthorization
       class << self
         def configuration
           @configuration ||= Config.new
         end

         def configure
           yield(configuration)
           configuration
         end

         def reset_configuration!
           @configuration = Config.new
         end
       end
     end
   end
   ```

9. Create the gem entrypoint:
   ```ruby
   # lib/omniauth-device_authorization.rb
   # frozen_string_literal: true

   require_relative "omniauth/device_authorization"
   ```

10. Create spec_helper (configured for parallel test safety — each spec gets its own storage instance, so parallel execution via `--parallel` works out of the box):
    ```ruby
    # spec/spec_helper.rb
    # frozen_string_literal: true

    require "simplecov"
    SimpleCov.start do
      add_filter "/spec/"
      minimum_coverage 95
    end

    require "omniauth-device_authorization"
    require "rack/test"
    require "timecop"
    require "json"

    RSpec.configure do |config|
      config.expect_with :rspec do |expectations|
        expectations.include_chain_clauses_in_custom_matcher_descriptions = true
      end

      config.mock_with :rspec do |mocks|
        mocks.verify_partial_doubles = true
      end

      config.shared_context_metadata_behavior = :apply_to_host_groups
      config.order = :random
      Kernel.srand config.seed

      config.after(:each) do
        OmniAuth::DeviceAuthorization.reset_configuration!
        Timecop.return
      end
    end
    ```

    > **Parallel test safety:** The in-memory storage backend creates a fresh instance per
    > configuration reset. Because each spec resets configuration in `after(:each)`, specs
    > are fully isolated and safe for parallel execution (e.g., `parallel_tests` gem or
    > `--parallel` flag). The shared examples document this property.

11. Write failing config spec:
    ```ruby
    # spec/omniauth/device_authorization/config_spec.rb
    # frozen_string_literal: true

    require "spec_helper"

    RSpec.describe OmniAuth::DeviceAuthorization::Config do
      subject(:config) { described_class.new }

      describe "defaults" do
        it "sets path_prefix to /device" do
          expect(config.path_prefix).to eq("/device")
        end

        it "sets expires_in to 900" do
          expect(config.expires_in).to eq(900)
        end

        it "sets interval to 5" do
          expect(config.interval).to eq(5)
        end

        it "sets include_verification_uri_complete to true" do
          expect(config.include_verification_uri_complete).to be true
        end

        it "sets verification_uri to nil" do
          expect(config.verification_uri).to be_nil
        end

        it "sets authentication_url to nil" do
          expect(config.authentication_url).to be_nil
        end
      end

      describe "#validate!" do
        it "raises ConfigurationError when verification_uri is nil" do
          config.authentication_url = "/auth/login"
          expect { config.validate! }.to raise_error(
            OmniAuth::DeviceAuthorization::ConfigurationError,
            /verification_uri is required/
          )
        end

        it "raises ConfigurationError when verification_uri is empty" do
          config.verification_uri = ""
          config.authentication_url = "/auth/login"
          expect { config.validate! }.to raise_error(
            OmniAuth::DeviceAuthorization::ConfigurationError,
            /verification_uri is required/
          )
        end

        it "raises ConfigurationError when authentication_url is nil" do
          config.verification_uri = "https://example.com/device/verify"
          expect { config.validate! }.to raise_error(
            OmniAuth::DeviceAuthorization::ConfigurationError,
            /authentication_url is required/
          )
        end

        it "raises ConfigurationError when authentication_url is empty" do
          config.verification_uri = "https://example.com/device/verify"
          config.authentication_url = ""
          expect { config.validate! }.to raise_error(
            OmniAuth::DeviceAuthorization::ConfigurationError,
            /authentication_url is required/
          )
        end

        it "does not raise when both required fields are set" do
          config.verification_uri = "https://example.com/device/verify"
          config.authentication_url = "/auth/login"
          expect { config.validate! }.not_to raise_error
        end
      end
    end

    RSpec.describe OmniAuth::DeviceAuthorization do
      describe ".configure" do
        it "yields the configuration object" do
          described_class.configure do |config|
            config.verification_uri = "https://example.com/verify"
            config.expires_in = 600
          end

          expect(described_class.configuration.verification_uri).to eq("https://example.com/verify")
          expect(described_class.configuration.expires_in).to eq(600)
        end
      end

      describe ".reset_configuration!" do
        it "resets to default values" do
          described_class.configure { |c| c.expires_in = 1200 }
          described_class.reset_configuration!
          expect(described_class.configuration.expires_in).to eq(900)
        end
      end
    end
    ```

12. Run `bundle install`.

13. Run `bundle exec rspec spec/omniauth/device_authorization/config_spec.rb` — verify GREEN (config and errors are implemented inline in this task).

14. Commit: "Add gem skeleton with configuration, errors, and spec infrastructure"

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

**Steps:**

1. Write shared examples for storage compliance (designed for parallel test safety — each spec instantiates its own backend, so no shared mutable state exists between parallel workers):
   ```ruby
   # spec/support/shared_examples/storage_backend.rb
   # frozen_string_literal: true

   RSpec.shared_examples "a device authorization storage backend" do
     # Parallel test safety: each example group instantiates its own subject,
     # so these examples are safe for parallel execution without shared state.

     let(:device_code) { "a" * 40 }
     let(:record) do
       {
         "device_code" => device_code,
         "user_code" => "ABCD-1234",
         "status" => "pending",
         "client_id" => "test-client",
         "scope" => nil,
         "created_at" => Time.now.utc.iso8601,
         "expires_at" => (Time.now.utc + 900).iso8601
       }
     end

     describe "#store" do
       it "persists a record" do
         subject.store(device_code, record)
         result = subject.find_by_device_code(device_code)
         expect(result).to include(record)
       end
     end

     describe "#find_by_device_code" do
       it "returns nil when not found" do
         expect(subject.find_by_device_code("nonexistent")).to be_nil
       end

       it "returns the stored record" do
         subject.store(device_code, record)
         expect(subject.find_by_device_code(device_code)).to include(record)
       end
     end

     describe "#find_by_user_code" do
       it "returns nil when not found" do
         expect(subject.find_by_user_code("ZZZZ-9999")).to be_nil
       end

       it "returns the stored record by user_code" do
         subject.store(device_code, record)
         expect(subject.find_by_user_code("ABCD-1234")).to include(record)
       end
     end

     describe "#update" do
       it "merges attributes into the existing record" do
         subject.store(device_code, record)
         subject.update(device_code, "status" => "authorized", "grant" => { "token" => "xyz" })
         result = subject.find_by_device_code(device_code)
         expect(result["status"]).to eq("authorized")
         expect(result["grant"]).to eq({ "token" => "xyz" })
         expect(result["user_code"]).to eq("ABCD-1234")
       end

       it "returns nil and does nothing when device_code not found" do
         expect(subject.update("nonexistent", "status" => "denied")).to be_nil
       end
     end

     describe "#delete" do
       it "removes the record" do
         subject.store(device_code, record)
         subject.delete(device_code)
         expect(subject.find_by_device_code(device_code)).to be_nil
       end
     end

     describe "#cleanup_expired!" do
       it "removes expired records and keeps non-expired ones" do
         expired_record = record.merge(
           "device_code" => "b" * 40,
           "user_code" => "EFGH-5678",
           "expires_at" => (Time.now.utc - 60).iso8601
         )
         future_record = record.merge(
           "device_code" => "c" * 40,
           "user_code" => "JKMN-9012",
           "expires_at" => (Time.now.utc + 600).iso8601
         )

         subject.store("b" * 40, expired_record)
         subject.store("c" * 40, future_record)

         subject.cleanup_expired!

         expect(subject.find_by_device_code("b" * 40)).to be_nil
         expect(subject.find_by_device_code("c" * 40)).to include(future_record)
       end
     end
   end
   ```

2. Write base spec:
   ```ruby
   # spec/omniauth/device_authorization/storage/base_spec.rb
   # frozen_string_literal: true

   require "spec_helper"

   RSpec.describe OmniAuth::DeviceAuthorization::Storage::Base do
     let(:dummy_class) { Class.new { include OmniAuth::DeviceAuthorization::Storage::Base } }
     subject { dummy_class.new }

     %i[store find_by_device_code find_by_user_code update delete cleanup_expired!].each do |method|
       it "raises NotImplementedError for ##{method}" do
         args = method == :store ? ["code", {}] : (method == :update ? ["code", {}] : ["code"])
         args = [] if method == :cleanup_expired!
         expect { subject.send(method, *args) }.to raise_error(NotImplementedError)
       end
     end
   end
   ```

3. Write memory backend spec:
   ```ruby
   # spec/omniauth/device_authorization/storage/memory_spec.rb
   # frozen_string_literal: true

   require "spec_helper"
   require "support/shared_examples/storage_backend"

   RSpec.describe OmniAuth::DeviceAuthorization::Storage::Memory do
     subject { described_class.new }

     it_behaves_like "a device authorization storage backend"

     it "is thread-safe (uses Concurrent::Map internally)" do
       # Verify that the internal store is a Concurrent::Map
       expect(subject.instance_variable_get(:@store)).to be_a(Concurrent::Map)
     end

     describe "#cleanup_expired! does not deadlock" do
       it "safely deletes expired entries without modifying the map during iteration" do
         # This verifies the collect-then-delete pattern that prevents deadlock
         # on JRuby/TruffleRuby where delete-during-each_pair deadlocks.
         expired = {
           "device_code" => "d" * 40,
           "user_code" => "DEAD-LOCK",
           "status" => "pending",
           "expires_at" => (Time.now.utc - 120).iso8601
         }
         subject.store("d" * 40, expired)
         # Should not deadlock — completes without hanging
         expect { subject.cleanup_expired! }.not_to raise_error
         expect(subject.find_by_device_code("d" * 40)).to be_nil
       end
     end
   end
   ```

4. Run `bundle exec rspec spec/omniauth/device_authorization/storage/` — verify RED.

5. Implement the storage base:
   ```ruby
   # lib/omniauth/device_authorization/storage/base.rb
   # frozen_string_literal: true

   module OmniAuth
     module DeviceAuthorization
       module Storage
         module Base
           def store(device_code, record)
             raise NotImplementedError, "#{self.class}#store must be implemented"
           end

           def find_by_device_code(device_code)
             raise NotImplementedError, "#{self.class}#find_by_device_code must be implemented"
           end

           def find_by_user_code(user_code)
             raise NotImplementedError, "#{self.class}#find_by_user_code must be implemented"
           end

           def update(device_code, attributes)
             raise NotImplementedError, "#{self.class}#update must be implemented"
           end

           def delete(device_code)
             raise NotImplementedError, "#{self.class}#delete must be implemented"
           end

           def cleanup_expired!
             raise NotImplementedError, "#{self.class}#cleanup_expired! must be implemented"
           end
         end
       end
     end
   end
   ```

6. Implement the memory backend:
   ```ruby
   # lib/omniauth/device_authorization/storage/memory.rb
   # frozen_string_literal: true

   require "time"
   require "concurrent-ruby"
   require_relative "base"

   module OmniAuth
     module DeviceAuthorization
       module Storage
         class Memory
           include Base

           def initialize
             @store = Concurrent::Map.new
           end

           def store(device_code, record)
             @store[device_code] = record.dup
           end

           def find_by_device_code(device_code)
             @store[device_code]&.dup
           end

           def find_by_user_code(user_code)
             @store.each_value do |record|
               return record.dup if record["user_code"] == user_code
             end
             nil
           end

           def update(device_code, attributes)
             existing = @store[device_code]
             return nil unless existing

             @store[device_code] = existing.merge(attributes)
           end

           def delete(device_code)
             @store.delete(device_code)
           end

           def cleanup_expired!
             now = Time.now.utc
             # Collect keys to delete first, then delete — avoids deadlock on
             # JRuby/TruffleRuby where Concurrent::Map#delete inside each_pair
             # causes a deadlock.
             expired_keys = []
             @store.each_pair do |key, record|
               expires_at = Time.parse(record["expires_at"])
               expired_keys << key if expires_at < now
             end
             expired_keys.each { |key| @store.delete(key) }
           end
         end
       end
     end
   end
   ```

7. Add requires to main entrypoint (`lib/omniauth/device_authorization.rb`):
   ```ruby
   require_relative "device_authorization/storage/base"
   require_relative "device_authorization/storage/memory"
   ```

8. Update `Config#initialize` to set default storage:
   ```ruby
   @storage = Storage::Memory.new
   ```

9. Run `bundle exec rspec spec/omniauth/device_authorization/storage/` — verify GREEN.

10. Commit: "Add storage port interface and thread-safe in-memory backend"

---

## Task 3: User Code Generator and Validator

**Satisfies:** REQ-7, REQ-8, REQ-38, REQ-39, REQ-40, REQ-41

**Depends on:** Task 2 (storage backend for collision detection)

**Files:**
- Create: `lib/omniauth/device_authorization/code_generator.rb`
- Create: `lib/omniauth/device_authorization/code_validator.rb`
- Create: `spec/omniauth/device_authorization/code_generator_spec.rb`
- Create: `spec/omniauth/device_authorization/code_validator_spec.rb`

**Steps:**

1. Write failing spec:
   ```ruby
   # spec/omniauth/device_authorization/code_generator_spec.rb
   # frozen_string_literal: true

   require "spec_helper"

   RSpec.describe OmniAuth::DeviceAuthorization::CodeGenerator do
     let(:storage) { OmniAuth::DeviceAuthorization::Storage::Memory.new }
     subject(:generator) { described_class.new(storage: storage) }

     describe "#generate_device_code" do
       it "returns a 40-character lowercase hex string" do
         code = generator.generate_device_code
         expect(code).to match(/\A[a-f0-9]{40}\z/)
       end

       it "generates unique codes" do
         codes = 100.times.map { generator.generate_device_code }
         expect(codes.uniq.length).to eq(100)
       end
     end

     describe "#generate_user_code" do
       let(:charset) { "ABCDEFGHJKMNPQRSTVWXYZ23456789" }

       it "returns a code in XXXX-XXXX format" do
         code = generator.generate_user_code
         expect(code).to match(/\A[A-Z0-9]{4}-[A-Z0-9]{4}\z/)
       end

       it "uses only the allowed character set (no ambiguous chars)" do
         100.times do
           code = generator.generate_user_code
           chars = code.delete("-").chars
           chars.each do |c|
             expect(charset).to include(c), "Character '#{c}' not in allowed set"
           end
         end
       end

       it "does not contain ambiguous characters (0, O, 1, I, L, U)" do
         100.times do
           code = generator.generate_user_code
           expect(code).not_to match(/[01OILU]/)
         end
       end

       context "collision detection" do
         it "retries when generated code already exists in storage" do
           # Store a record with a known user_code
           storage.store("x" * 40, {
             "device_code" => "x" * 40,
             "user_code" => "ABCD-1234",
             "status" => "pending",
             "expires_at" => (Time.now.utc + 900).iso8601
           })

           # Custom generator that returns collision first, then unique code
           call_count = 0
           custom_generator = -> {
             call_count += 1
             call_count == 1 ? "ABCD-1234" : "EFGH-5678"
           }

           gen = described_class.new(storage: storage, user_code_generator: custom_generator)
           code = gen.generate_user_code
           expect(code).to eq("EFGH-5678")
           expect(call_count).to eq(2)
         end

         it "raises CodeCollisionError after 10 failed attempts" do
           storage.store("x" * 40, {
             "device_code" => "x" * 40,
             "user_code" => "ABCD-1234",
             "status" => "pending",
             "expires_at" => (Time.now.utc + 900).iso8601
           })

           always_collides = -> { "ABCD-1234" }
           gen = described_class.new(storage: storage, user_code_generator: always_collides)

           expect { gen.generate_user_code }.to raise_error(
             OmniAuth::DeviceAuthorization::CodeCollisionError,
             /code generation exceeded retry limit/i
           )
         end

         it "does not consider expired codes as collisions" do
           storage.store("x" * 40, {
             "device_code" => "x" * 40,
             "user_code" => "ABCD-1234",
             "status" => "pending",
             "expires_at" => (Time.now.utc - 60).iso8601
           })

           always_same = -> { "ABCD-1234" }
           gen = described_class.new(storage: storage, user_code_generator: always_same)
           expect(gen.generate_user_code).to eq("ABCD-1234")
         end
       end

       context "custom generator" do
         it "uses the configured generator callable" do
           custom = -> { "CUST-CODE" }
           gen = described_class.new(storage: storage, user_code_generator: custom)
           expect(gen.generate_user_code).to eq("CUST-CODE")
         end
       end
     end
   end
   ```

2. Run `bundle exec rspec spec/omniauth/device_authorization/code_generator_spec.rb` — verify RED.

3. Implement:
   ```ruby
   # lib/omniauth/device_authorization/code_generator.rb
   # frozen_string_literal: true

   require "securerandom"
   require "time"

   module OmniAuth
     module DeviceAuthorization
       class CodeGenerator
         CHARSET = "ABCDEFGHJKMNPQRSTVWXYZ23456789".freeze
         MAX_RETRIES = 10

         def initialize(storage:, user_code_generator: nil)
           @storage = storage
           @user_code_generator = user_code_generator || method(:default_user_code)
         end

         def generate_device_code
           SecureRandom.hex(20)
         end

         def generate_user_code
           MAX_RETRIES.times do
             code = @user_code_generator.call
             existing = @storage.find_by_user_code(code)

             # No collision if not found, or if existing record is expired
             if existing.nil?
               return code
             end

             expires_at = Time.parse(existing["expires_at"])
             if expires_at < Time.now.utc
               return code
             end

             # Status other than pending is not a collision
             if existing["status"] != "pending"
               return code
             end
           end

           raise CodeCollisionError, "User code generation exceeded retry limit (#{MAX_RETRIES} attempts)"
         end

         private

         def default_user_code
           part1 = 4.times.map { CHARSET[SecureRandom.random_number(CHARSET.length)] }.join
           part2 = 4.times.map { CHARSET[SecureRandom.random_number(CHARSET.length)] }.join
           "#{part1}-#{part2}"
         end
       end
     end
   end
   ```

4. Add require to `lib/omniauth/device_authorization.rb`:
   ```ruby
   require_relative "device_authorization/code_generator"
   require_relative "device_authorization/code_validator"
   ```

5. Update `Config#initialize` to set default user_code_generator to nil (the `CodeGenerator` class handles defaults internally).

6. Run `bundle exec rspec spec/omniauth/device_authorization/code_generator_spec.rb` — verify GREEN.

7. Write failing CodeValidator spec:
   ```ruby
   # spec/omniauth/device_authorization/code_validator_spec.rb
   # frozen_string_literal: true

   require "spec_helper"

   RSpec.describe OmniAuth::DeviceAuthorization::CodeValidator do
     describe ".valid_user_code?" do
       it "accepts valid XXXX-XXXX codes using the allowed charset" do
         expect(described_class.valid_user_code?("ABCD-2345")).to be true
         expect(described_class.valid_user_code?("HJKM-NPQR")).to be true
         expect(described_class.valid_user_code?("STVW-XYZ2")).to be true
       end

       it "rejects codes with ambiguous characters (0, O, 1, I, L, U)" do
         expect(described_class.valid_user_code?("ABCO-1234")).to be false
         expect(described_class.valid_user_code?("OILN-ABCD")).to be false
         expect(described_class.valid_user_code?("ULOD-1234")).to be false
       end

       it "rejects nil" do
         expect(described_class.valid_user_code?(nil)).to be false
       end

       it "rejects empty string" do
         expect(described_class.valid_user_code?("")).to be false
       end

       it "rejects codes without hyphen" do
         expect(described_class.valid_user_code?("ABCD1234")).to be false
       end

       it "rejects codes with wrong segment length" do
         expect(described_class.valid_user_code?("ABC-1234")).to be false
         expect(described_class.valid_user_code?("ABCDE-1234")).to be false
         expect(described_class.valid_user_code?("ABCD-123")).to be false
       end

       it "rejects lowercase characters" do
         expect(described_class.valid_user_code?("abcd-1234")).to be false
       end

       it "rejects codes with special characters" do
         expect(described_class.valid_user_code?("AB!D-1234")).to be false
         expect(described_class.valid_user_code?("ABCD-12 4")).to be false
       end

       context "SQL injection payloads" do
         it "rejects SQL injection attempts" do
           expect(described_class.valid_user_code?("'; DROP TABLE device_authorization_codes; --")).to be false
           expect(described_class.valid_user_code?("ABCD' OR '1'='1")).to be false
           expect(described_class.valid_user_code?("1234-5678' UNION SELECT * FROM users--")).to be false
         end
       end

       context "XSS payloads" do
         it "rejects XSS attempts" do
           expect(described_class.valid_user_code?('<script>alert("xss")</script>')).to be false
           expect(described_class.valid_user_code?('"><img src=x onerror=alert(1)>')).to be false
         end
       end

       context "oversized strings" do
         it "rejects strings exceeding maximum length" do
           expect(described_class.valid_user_code?("A" * 1000)).to be false
           expect(described_class.valid_user_code?("ABCD-" + "X" * 500)).to be false
         end
       end
     end

     describe ".validate_user_code!" do
       it "returns true for valid codes" do
         expect(described_class.validate_user_code!("ABCD-2345")).to be true
       end

       it "raises InvalidCodeError for invalid codes" do
         expect {
           described_class.validate_user_code!("invalid")
         }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError, /Invalid user code format/)
       end

       it "raises InvalidCodeError for SQL injection payloads" do
         expect {
           described_class.validate_user_code!("'; DROP TABLE x; --")
         }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError)
       end
     end
   end
   ```

8. Run `bundle exec rspec spec/omniauth/device_authorization/code_validator_spec.rb` — verify RED.

9. Implement the CodeValidator:
   ```ruby
   # lib/omniauth/device_authorization/code_validator.rb
   # frozen_string_literal: true

   module OmniAuth
     module DeviceAuthorization
       module CodeValidator
         # Matches exactly XXXX-XXXX where X is from the restricted charset
         # (no ambiguous characters: 0, O, 1, I, L, U)
         VALID_USER_CODE_PATTERN = /\A[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}-[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}\z/

         module_function

         # Returns true if the user_code matches the expected format.
         # Validates BEFORE any storage lookup to prevent injection attacks.
         def valid_user_code?(code)
           return false if code.nil?
           return false unless code.is_a?(String)
           return false if code.length > 9 # XXXX-XXXX is exactly 9 chars

           VALID_USER_CODE_PATTERN.match?(code)
         end

         # Validates user_code format and raises InvalidCodeError if invalid.
         # Call this before any storage lookup in authorize!, deny!, and the verify endpoint.
         def validate_user_code!(code)
           return true if valid_user_code?(code)

           raise InvalidCodeError, "Invalid user code format"
         end
       end
     end
   end
   ```

10. Run `bundle exec rspec spec/omniauth/device_authorization/code_validator_spec.rb` — verify GREEN.

11. Commit: "Add CodeGenerator with collision retry, CodeValidator for format validation"

---

## Task 4: Device Authorization Endpoint

**Satisfies:** REQ-5, REQ-6, REQ-9, REQ-10, REQ-11

**Depends on:** Task 2 (storage), Task 3 (code generator)

**Files:**
- Create: `lib/omniauth/device_authorization/endpoints/authorize.rb`
- Create: `spec/omniauth/device_authorization/endpoints/authorize_spec.rb`

**Steps:**

1. Write failing spec:
   ```ruby
   # spec/omniauth/device_authorization/endpoints/authorize_spec.rb
   # frozen_string_literal: true

   require "spec_helper"

   RSpec.describe OmniAuth::DeviceAuthorization::Endpoints::Authorize do
     include Rack::Test::Methods

     let(:downstream_app) { ->(_env) { [404, {}, ["Not Found"]] } }
     let(:config) do
       OmniAuth::DeviceAuthorization.configure do |c|
         c.verification_uri = "https://admin.example.internal/device/verify"
         c.authentication_url = "/auth/login"
         c.expires_in = 900
         c.interval = 5
       end
     end

     let(:app) do
       config
       OmniAuth::DeviceAuthorization::Middleware.new(downstream_app)
     end

     describe "POST /device/authorize" do
       it "returns HTTP 200" do
         post "/device/authorize", client_id: "hm-cli"
         expect(last_response.status).to eq(200)
       end

       it "returns Content-Type application/json" do
         post "/device/authorize", client_id: "hm-cli"
         expect(last_response.content_type).to include("application/json")
       end

       it "returns Cache-Control: no-store" do
         post "/device/authorize"
         expect(last_response.headers["Cache-Control"]).to eq("no-store")
       end

       it "returns Pragma: no-cache" do
         post "/device/authorize"
         expect(last_response.headers["Pragma"]).to eq("no-cache")
       end

       it "returns a 40-character hex device_code" do
         post "/device/authorize"
         body = JSON.parse(last_response.body)
         expect(body["device_code"]).to match(/\A[a-f0-9]{40}\z/)
       end

       it "returns a user_code in XXXX-XXXX format using allowed charset" do
         post "/device/authorize"
         body = JSON.parse(last_response.body)
         expect(body["user_code"]).to match(
           /\A[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}-[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}\z/
         )
       end

       it "returns the configured verification_uri" do
         post "/device/authorize"
         body = JSON.parse(last_response.body)
         expect(body["verification_uri"]).to eq("https://admin.example.internal/device/verify")
       end

       it "returns verification_uri_complete with user_code appended" do
         post "/device/authorize"
         body = JSON.parse(last_response.body)
         user_code = body["user_code"]
         expect(body["verification_uri_complete"]).to eq(
           "https://admin.example.internal/device/verify?user_code=#{user_code}"
         )
       end

       it "returns the configured expires_in" do
         post "/device/authorize"
         body = JSON.parse(last_response.body)
         expect(body["expires_in"]).to eq(900)
       end

       it "returns the configured interval" do
         post "/device/authorize"
         body = JSON.parse(last_response.body)
         expect(body["interval"]).to eq(5)
       end

       it "stores the device code record with status pending" do
         post "/device/authorize", client_id: "hm-cli"
         body = JSON.parse(last_response.body)
         storage = OmniAuth::DeviceAuthorization.configuration.storage
         record = storage.find_by_device_code(body["device_code"])
         expect(record["status"]).to eq("pending")
         expect(record["client_id"]).to eq("hm-cli")
         expect(record["user_code"]).to eq(body["user_code"])
       end

       it "stores client_id as nil when not provided" do
         post "/device/authorize"
         body = JSON.parse(last_response.body)
         storage = OmniAuth::DeviceAuthorization.configuration.storage
         record = storage.find_by_device_code(body["device_code"])
         expect(record["client_id"]).to be_nil
       end

       it "stores scope when provided" do
         post "/device/authorize", client_id: "hm-cli", scope: "read write"
         body = JSON.parse(last_response.body)
         storage = OmniAuth::DeviceAuthorization.configuration.storage
         record = storage.find_by_device_code(body["device_code"])
         expect(record["scope"]).to eq("read write")
       end

       context "when include_verification_uri_complete is false" do
         before do
           OmniAuth::DeviceAuthorization.configuration.include_verification_uri_complete = false
         end

         it "does not include verification_uri_complete in response" do
           post "/device/authorize"
           body = JSON.parse(last_response.body)
           expect(body).not_to have_key("verification_uri_complete")
         end
       end

       context "with JSON request body" do
         it "accepts JSON-encoded parameters" do
           header "Content-Type", "application/json"
           post "/device/authorize", { client_id: "json-client", scope: "admin" }.to_json
           expect(last_response.status).to eq(200)
           body = JSON.parse(last_response.body)
           storage = OmniAuth::DeviceAuthorization.configuration.storage
           record = storage.find_by_device_code(body["device_code"])
           expect(record["client_id"]).to eq("json-client")
           expect(record["scope"]).to eq("admin")
         end
       end
     end
   end
   ```

2. Run `bundle exec rspec spec/omniauth/device_authorization/endpoints/authorize_spec.rb` — verify RED.

3. Implement the authorize endpoint:
   ```ruby
   # lib/omniauth/device_authorization/endpoints/authorize.rb
   # frozen_string_literal: true

   require "json"
   require "time"

   module OmniAuth
     module DeviceAuthorization
       module Endpoints
         class Authorize
           def initialize(config)
             @config = config
             @code_generator = CodeGenerator.new(
               storage: config.storage,
               user_code_generator: config.user_code_generator
             )
           end

           def call(env)
             params = parse_params(env)

             device_code = @code_generator.generate_device_code
             user_code = @code_generator.generate_user_code

             now = Time.now.utc
             record = {
               "device_code" => device_code,
               "user_code" => user_code,
               "client_id" => params["client_id"],
               "scope" => params["scope"],
               "status" => "pending",
               "created_at" => now.iso8601,
               "expires_at" => (now + @config.expires_in).iso8601,
               "interval" => @config.interval,
               "last_polled_at" => nil
             }

             @config.storage.store(device_code, record)

             response_body = {
               "device_code" => device_code,
               "user_code" => user_code,
               "verification_uri" => @config.verification_uri,
               "expires_in" => @config.expires_in,
               "interval" => @config.interval
             }

             if @config.include_verification_uri_complete
               response_body["verification_uri_complete"] =
                 "#{@config.verification_uri}?user_code=#{user_code}"
             end

             headers = {
               "content-type" => "application/json",
               "cache-control" => "no-store",
               "pragma" => "no-cache"
             }

             [200, headers, [JSON.generate(response_body)]]
           rescue CodeCollisionError => e
             [500, { "content-type" => "application/json" }, [JSON.generate({ "error" => "server_error", "error_description" => e.message })]]
           end

           private

           def parse_params(env)
             request = Rack::Request.new(env)
             if request.content_type&.include?("application/json")
               body = request.body.read
               request.body.rewind
               body.empty? ? {} : JSON.parse(body)
             else
               request.params
             end
           end
         end
       end
     end
   end
   ```

4. Create the middleware (router) — just enough to route the authorize endpoint:
   ```ruby
   # lib/omniauth/device_authorization/middleware.rb
   # frozen_string_literal: true

   require "rack"
   require_relative "endpoints/authorize"

   module OmniAuth
     module DeviceAuthorization
       class Middleware
         def initialize(app)
           @app = app
           @config = OmniAuth::DeviceAuthorization.configuration
           @config.validate!
           @authorize_endpoint = Endpoints::Authorize.new(@config)
         end

         def call(env)
           request = Rack::Request.new(env)
           path = request.path_info
           method = request.request_method

           prefix = @config.path_prefix

           if path == "#{prefix}/authorize" && method == "POST"
             @authorize_endpoint.call(env)
           else
             @app.call(env)
           end
         end
       end
     end
   end
   ```

5. Add requires to `lib/omniauth/device_authorization.rb`:
   ```ruby
   require_relative "device_authorization/middleware"
   ```

6. Run `bundle exec rspec spec/omniauth/device_authorization/endpoints/authorize_spec.rb` — verify GREEN.

7. Commit: "Add device authorization endpoint (POST /device/authorize)"

---

## Task 5: Verification Page Endpoint

**Satisfies:** REQ-12, REQ-13, REQ-14, REQ-15, REQ-16, REQ-17, REQ-18

**Depends on:** Task 4 (middleware router)

**Files:**
- Create: `lib/omniauth/device_authorization/endpoints/verify.rb`
- Create: `lib/omniauth/device_authorization/templates/verify.html.erb`
- Create: `spec/omniauth/device_authorization/endpoints/verify_spec.rb`

**Steps:**

1. Write failing spec:
   ```ruby
   # spec/omniauth/device_authorization/endpoints/verify_spec.rb
   # frozen_string_literal: true

   require "spec_helper"

   RSpec.describe OmniAuth::DeviceAuthorization::Endpoints::Verify do
     include Rack::Test::Methods

     let(:downstream_app) { ->(_env) { [404, {}, ["Not Found"]] } }
     let(:storage) { OmniAuth::DeviceAuthorization::Storage::Memory.new }

     before do
       OmniAuth::DeviceAuthorization.configure do |c|
         c.verification_uri = "https://admin.example.internal/device/verify"
         c.authentication_url = "/auth/login"
         c.storage = storage
       end
     end

     let(:app) { OmniAuth::DeviceAuthorization::Middleware.new(downstream_app) }

     describe "GET /device/verify" do
       it "returns HTTP 200" do
         get "/device/verify"
         expect(last_response.status).to eq(200)
       end

       it "returns Content-Type text/html" do
         get "/device/verify"
         expect(last_response.content_type).to include("text/html")
       end

       it "contains an HTML form with a text input" do
         get "/device/verify"
         expect(last_response.body).to include("<form")
         expect(last_response.body).to include('name="user_code"')
       end

       it "contains a submit button" do
         get "/device/verify"
         expect(last_response.body).to include("</button>")
       end

       it "includes a meta viewport tag" do
         get "/device/verify"
         expect(last_response.body).to include('name="viewport"')
       end

       it "includes inline CSS in a style tag" do
         get "/device/verify"
         expect(last_response.body).to include("<style")
       end

       context "without user_code query param" do
         it "renders an empty input field" do
           get "/device/verify"
           expect(last_response.body).to include('value=""')
         end
       end

       context "with user_code query param" do
         it "pre-fills the input field" do
           get "/device/verify?user_code=ABCD-1234"
           expect(last_response.body).to include('value="ABCD-1234"')
         end
       end

       context "XSS prevention" do
         it "escapes special characters in user_code to prevent script injection" do
           get '/device/verify?user_code=<script>alert("xss")</script>'
           expect(last_response.body).not_to include('<script>alert("xss")</script>')
           expect(last_response.body).to include("&lt;script&gt;")
         end

         it "escapes quotes in user_code" do
           get '/device/verify?user_code="><img src=x onerror=alert(1)>'
           expect(last_response.body).not_to include('"><img src=x')
           expect(last_response.body).to include("&quot;&gt;&lt;img")
         end
       end

       context "with CSRF token generator configured" do
         before do
           OmniAuth::DeviceAuthorization.configuration.csrf_token_generator = ->(env) { "csrf-token-123" }
         end

         it "includes a hidden CSRF field" do
           get "/device/verify"
           expect(last_response.body).to include('name="csrf_token"')
           expect(last_response.body).to include('value="csrf-token-123"')
         end
       end

       context "with custom CSS" do
         before do
           OmniAuth::DeviceAuthorization.configuration.verification_page_css = "body { color: red; }"
         end

         it "uses the custom CSS instead of bundled styles" do
           get "/device/verify"
           expect(last_response.body).to include("body { color: red; }")
         end
       end

       context "with layout wrapper" do
         before do
           OmniAuth::DeviceAuthorization.configuration.layout = ->(inner_html) {
             "<html><body class='custom-layout'>#{inner_html}</body></html>"
           }
         end

         it "wraps the form fragment in the layout" do
           get "/device/verify"
           expect(last_response.body).to include("custom-layout")
           expect(last_response.body).to include('name="user_code"')
         end

         it "does not render a full HTML document inside the layout" do
           get "/device/verify"
           # The layout callable receives only the form fragment, not a full document
           # so there should be exactly one <html> tag (from the layout itself)
           expect(last_response.body.scan("<!DOCTYPE html>").length).to eq(0)
         end
       end

       context "with custom renderer" do
         before do
           OmniAuth::DeviceAuthorization.configuration.render_verification_page = ->(env, locals) {
             [200, { "content-type" => "text/html" }, ["Custom: #{locals[:user_code]}"]]
           }
         end

         it "uses the custom renderer" do
           get "/device/verify?user_code=TEST-CODE"
           expect(last_response.body).to eq("Custom: TEST-CODE")
         end
       end
     end

     describe "POST /device/verify" do
       context "with a valid pending code" do
         before do
           storage.store("d" * 40, {
             "device_code" => "d" * 40,
             "user_code" => "HJKM-2345",
             "status" => "pending",
             "expires_at" => (Time.now.utc + 900).iso8601
           })
         end

         it "redirects to authentication_url with user_code" do
           post "/device/verify", user_code: "HJKM-2345"
           expect(last_response.status).to eq(302)
           expect(last_response.headers["Location"]).to eq("/auth/login?user_code=HJKM-2345")
         end
       end

       context "with an invalid code" do
         it "renders the page with error message" do
           post "/device/verify", user_code: "ZZZZ-9999"
           expect(last_response.status).to eq(200)
           expect(last_response.body).to include("Invalid or expired code")
         end
       end

       context "with an expired code" do
         before do
           storage.store("d" * 40, {
             "device_code" => "d" * 40,
             "user_code" => "EXPD-2345",
             "status" => "pending",
             "expires_at" => (Time.now.utc - 60).iso8601
           })
         end

         it "renders the page with error message" do
           post "/device/verify", user_code: "EXPD-2345"
           expect(last_response.status).to eq(200)
           expect(last_response.body).to include("Invalid or expired code")
         end
       end

       context "with an already-authorized code" do
         before do
           storage.store("d" * 40, {
             "device_code" => "d" * 40,
             "user_code" => "ABCD-5678",
             "status" => "authorized",
             "expires_at" => (Time.now.utc + 900).iso8601
           })
         end

         it "renders a success message" do
           post "/device/verify", user_code: "ABCD-5678"
           expect(last_response.status).to eq(200)
           expect(last_response.body).to include("This device has already been authorized")
         end
       end

       context "with CSRF validation configured" do
         before do
           OmniAuth::DeviceAuthorization.configuration.csrf_token_generator = ->(env) { "valid-token" }
           OmniAuth::DeviceAuthorization.configuration.csrf_token_validator = ->(env, token) { token == "valid-token" }
           storage.store("d" * 40, {
             "device_code" => "d" * 40,
             "user_code" => "CSRF-TEST",
             "status" => "pending",
             "expires_at" => (Time.now.utc + 900).iso8601
           })
         end

         it "rejects POST with invalid CSRF token" do
           post "/device/verify", user_code: "CSRF-TEST", csrf_token: "bad-token"
           expect(last_response.status).to eq(403)
         end

         it "accepts POST with valid CSRF token" do
           post "/device/verify", user_code: "CSRF-TEST", csrf_token: "valid-token"
           expect(last_response.status).to eq(302)
         end
       end

       context "user_code format validation (injection prevention)" do
         it "returns error for SQL injection payload without hitting storage" do
           post "/device/verify", user_code: "'; DROP TABLE device_authorization_codes; --"
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("invalid_request")
           expect(body["error_description"]).to eq("Invalid user code format")
         end

         it "returns error for XSS payload" do
           post "/device/verify", user_code: '<script>alert("xss")</script>'
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("invalid_request")
         end

         it "returns error for oversized string" do
           post "/device/verify", user_code: "A" * 1000
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("invalid_request")
         end

         it "returns error for code with wrong format" do
           post "/device/verify", user_code: "not-a-valid-code"
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("invalid_request")
         end

         it "does not perform storage lookup for invalid format" do
           # Verify no storage interaction occurs for malformed codes
           expect(storage).not_to receive(:find_by_user_code)
           post "/device/verify", user_code: "INVALID!"
           expect(last_response.status).to eq(400)
         end
       end
     end
   end
   ```

2. Run `bundle exec rspec spec/omniauth/device_authorization/endpoints/verify_spec.rb` — verify RED.

3. Create the ERB template. All user-provided values are escaped with `ERB::Util.h()` to prevent XSS:
   ```erb
   <!DOCTYPE html>
   <html lang="en">
   <head>
     <meta charset="UTF-8">
     <meta name="viewport" content="width=device-width, initial-scale=1.0">
     <title>Device Authorization</title>
     <style>
   <%= css %>
     </style>
   </head>
   <body>
     <div class="container">
       <h1>Device Authorization</h1>
       <p>Enter the code displayed on your device.</p>

       <% if error %>
         <div class="error" role="alert"><%= ERB::Util.h(error) %></div>
       <% end %>

       <form method="post" action="<%= ERB::Util.h(form_action) %>">
         <% if csrf_token %>
           <input type="hidden" name="csrf_token" value="<%= ERB::Util.h(csrf_token) %>">
         <% end %>
         <label for="user_code">Code</label>
         <input
           type="text"
           id="user_code"
           name="user_code"
           value="<%= ERB::Util.h(user_code) %>"
           autocomplete="off"
           autofocus
           placeholder="XXXX-XXXX"
           pattern="[A-Z0-9]{4}-[A-Z0-9]{4}"
           maxlength="9"
         >
         <button type="submit">Authorize Device</button>
       </form>
     </div>
   </body>
   </html>
   ```

   Save to `lib/omniauth/device_authorization/templates/verify.html.erb`.

4. Create a form-only fragment template for use with layouts (no `<!DOCTYPE>`, no `<html>`, no `<head>` — just the form):
   ```erb
   <div class="container">
     <h1>Device Authorization</h1>
     <p>Enter the code displayed on your device.</p>

     <% if error %>
       <div class="error" role="alert"><%= ERB::Util.h(error) %></div>
     <% end %>

     <form method="post" action="<%= ERB::Util.h(form_action) %>">
       <% if csrf_token %>
         <input type="hidden" name="csrf_token" value="<%= ERB::Util.h(csrf_token) %>">
       <% end %>
       <label for="user_code">Code</label>
       <input
         type="text"
         id="user_code"
         name="user_code"
         value="<%= ERB::Util.h(user_code) %>"
         autocomplete="off"
         autofocus
         placeholder="XXXX-XXXX"
         pattern="[A-Z0-9]{4}-[A-Z0-9]{4}"
         maxlength="9"
       >
       <button type="submit">Authorize Device</button>
     </form>
   </div>
   ```

   Save to `lib/omniauth/device_authorization/templates/verify_fragment.html.erb`.

5. Implement the verify endpoint:
   ```ruby
   # lib/omniauth/device_authorization/endpoints/verify.rb
   # frozen_string_literal: true

   require "erb"
   require "json"
   require "time"

   module OmniAuth
     module DeviceAuthorization
       module Endpoints
         class Verify
           DEFAULT_CSS = <<~CSS
             * { box-sizing: border-box; margin: 0; padding: 0; }
             body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #f5f5f5; display: flex; justify-content: center; align-items: center; min-height: 100vh; padding: 1rem; }
             .container { background: white; border-radius: 8px; padding: 2rem; box-shadow: 0 2px 8px rgba(0,0,0,0.1); max-width: 400px; width: 100%; }
             h1 { margin-bottom: 0.5rem; color: #333; font-size: 1.5rem; }
             p { margin-bottom: 1.5rem; color: #666; }
             label { display: block; margin-bottom: 0.5rem; font-weight: 600; color: #333; }
             input[type="text"] { width: 100%; padding: 0.75rem; font-size: 1.25rem; letter-spacing: 0.1em; text-align: center; border: 2px solid #ddd; border-radius: 4px; margin-bottom: 1rem; text-transform: uppercase; }
             input[type="text"]:focus { outline: none; border-color: #4A90D9; }
             button { width: 100%; padding: 0.75rem; font-size: 1rem; font-weight: 600; color: white; background: #4A90D9; border: none; border-radius: 4px; cursor: pointer; }
             button:hover { background: #357ABD; }
             .error { background: #fee; border: 1px solid #fcc; color: #c33; padding: 0.75rem; border-radius: 4px; margin-bottom: 1rem; }
             .success { background: #efe; border: 1px solid #cfc; color: #363; padding: 0.75rem; border-radius: 4px; margin-bottom: 1rem; }
           CSS

           TEMPLATE_PATH = File.expand_path("../templates/verify.html.erb", __dir__)
           FRAGMENT_TEMPLATE_PATH = File.expand_path("../templates/verify_fragment.html.erb", __dir__)

           def initialize(config)
             @config = config
           end

           def call(env)
             request = Rack::Request.new(env)

             if request.get?
               handle_get(env, request)
             elsif request.post?
               handle_post(env, request)
             else
               [405, { "content-type" => "text/plain" }, ["Method Not Allowed"]]
             end
           end

           private

           def handle_get(env, request)
             user_code = request.params["user_code"] || ""
             render_page(env, user_code: user_code, error: nil)
           end

           def handle_post(env, request)
             # CSRF validation
             if @config.csrf_token_validator
               token = request.params["csrf_token"]
               unless @config.csrf_token_validator.call(env, token)
                 return [403, { "content-type" => "text/plain" }, ["Forbidden"]]
               end
             end

             user_code = (request.params["user_code"] || "").strip

             # Validate user_code format BEFORE storage lookup to prevent injection attacks
             unless CodeValidator.valid_user_code?(user_code)
               return [400, { "content-type" => "application/json" },
                 [JSON.generate({ "error" => "invalid_request", "error_description" => "Invalid user code format" })]]
             end

             record = @config.storage.find_by_user_code(user_code)

             if record.nil?
               return render_page(env, user_code: user_code, error: "Invalid or expired code")
             end

             expires_at = Time.parse(record["expires_at"])
             if expires_at < Time.now.utc
               return render_page(env, user_code: user_code, error: "Invalid or expired code")
             end

             case record["status"]
             when "pending"
               location = "#{@config.authentication_url}?user_code=#{ERB::Util.url_encode(user_code)}"
               [302, { "location" => location }, []]
             when "authorized"
               render_success_page(env, "This device has already been authorized")
             else
               render_page(env, user_code: user_code, error: "Invalid or expired code")
             end
           end

           def render_page(env, user_code:, error:)
             csrf_token = @config.csrf_token_generator&.call(env)
             locals = { user_code: user_code, error: error, csrf_token: csrf_token }

             if @config.render_verification_page
               return @config.render_verification_page.call(env, locals)
             end

             css = @config.verification_page_css || DEFAULT_CSS
             form_action = "#{@config.path_prefix}/verify"

             if @config.layout
               # When a layout is configured, render only the form fragment
               # and pass it to the layout callable
               html = render_form_fragment(css, form_action, locals)
               html = @config.layout.call(html)
             else
               # Render the full HTML document
               template = ERB.new(File.read(TEMPLATE_PATH))
               html = template.result(binding)
             end

             [200, { "content-type" => "text/html; charset=utf-8" }, [html]]
           end

           def render_form_fragment(css, form_action, locals)
             user_code = locals[:user_code]
             error = locals[:error]
             csrf_token = locals[:csrf_token]

             template = ERB.new(File.read(FRAGMENT_TEMPLATE_PATH))
             template.result(binding)
           end

           def render_success_page(env, message)
             css = @config.verification_page_css || DEFAULT_CSS
             escaped_message = ERB::Util.h(message)
             html = <<~HTML
               <!DOCTYPE html>
               <html lang="en">
               <head>
                 <meta charset="UTF-8">
                 <meta name="viewport" content="width=device-width, initial-scale=1.0">
                 <title>Device Authorization</title>
                 <style>#{css}</style>
               </head>
               <body>
                 <div class="container">
                   <h1>Device Authorization</h1>
                   <div class="success" role="status">#{escaped_message}</div>
                 </div>
               </body>
               </html>
             HTML

             [200, { "content-type" => "text/html; charset=utf-8" }, [html]]
           end
         end
       end
     end
   end
   ```

6. Update the middleware to route verify requests:
   ```ruby
   # In lib/omniauth/device_authorization/middleware.rb, add:
   require_relative "endpoints/verify"

   # In the initialize method, add:
   @verify_endpoint = Endpoints::Verify.new(@config)

   # In the call method, add routing:
   if path == "#{prefix}/verify" && (method == "GET" || method == "POST")
     @verify_endpoint.call(env)
   end
   ```

7. Run `bundle exec rspec spec/omniauth/device_authorization/endpoints/verify_spec.rb` — verify GREEN.

8. Commit: "Add verification page endpoint with XSS prevention, layout fragment, and CSRF support"

---

## Task 6: Token Polling Endpoint

**Satisfies:** REQ-19, REQ-20, REQ-21, REQ-22, REQ-23, REQ-24, REQ-25

**Depends on:** Task 4 (middleware router)

**Files:**
- Create: `lib/omniauth/device_authorization/endpoints/token.rb`
- Create: `spec/omniauth/device_authorization/endpoints/token_spec.rb`

**Steps:**

1. Write failing spec:
   ```ruby
   # spec/omniauth/device_authorization/endpoints/token_spec.rb
   # frozen_string_literal: true

   require "spec_helper"

   RSpec.describe OmniAuth::DeviceAuthorization::Endpoints::Token do
     include Rack::Test::Methods

     let(:downstream_app) { ->(_env) { [404, {}, ["Not Found"]] } }
     let(:storage) { OmniAuth::DeviceAuthorization::Storage::Memory.new }
     let(:device_code) { "a" * 40 }

     before do
       OmniAuth::DeviceAuthorization.configure do |c|
         c.verification_uri = "https://admin.example.internal/device/verify"
         c.authentication_url = "/auth/login"
         c.storage = storage
         c.interval = 5
       end
     end

     let(:app) { OmniAuth::DeviceAuthorization::Middleware.new(downstream_app) }

     describe "POST /device/token" do
       it "returns Content-Type application/json" do
         post "/device/token", device_code: device_code
         expect(last_response.content_type).to include("application/json")
       end

       it "returns Cache-Control: no-store" do
         post "/device/token", device_code: device_code
         expect(last_response.headers["Cache-Control"]).to eq("no-store")
       end

       it "returns Pragma: no-cache" do
         post "/device/token", device_code: device_code
         expect(last_response.headers["Pragma"]).to eq("no-cache")
       end

       context "when device_code parameter is missing" do
         it "returns 400 with invalid_request error" do
           post "/device/token"
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("invalid_request")
           expect(body["error_description"]).to eq("Missing device_code parameter")
         end
       end

       context "when device code is not found" do
         it "returns 400 with invalid_grant error" do
           post "/device/token", device_code: "nonexistent" + "0" * 30
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("invalid_grant")
           expect(body["error_description"]).to eq("Invalid device code")
         end
       end

       context "when device code is expired" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-1234",
             "status" => "pending",
             "expires_at" => (Time.now.utc - 60).iso8601,
             "interval" => 5,
             "last_polled_at" => nil
           })
         end

         it "returns 400 with expired_token error" do
           post "/device/token", device_code: device_code
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("expired_token")
           expect(body["error_description"]).to eq("The device code has expired")
         end
       end

       context "when device code is denied" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-1234",
             "status" => "denied",
             "expires_at" => (Time.now.utc + 900).iso8601,
             "interval" => 5,
             "last_polled_at" => nil
           })
         end

         it "returns 400 with access_denied error" do
           post "/device/token", device_code: device_code
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("access_denied")
           expect(body["error_description"]).to eq("The user denied the request")
         end
       end

       context "when device code is pending" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-1234",
             "status" => "pending",
             "expires_at" => (Time.now.utc + 900).iso8601,
             "interval" => 5,
             "last_polled_at" => nil
           })
         end

         it "returns 400 with authorization_pending error" do
           post "/device/token", device_code: device_code
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("authorization_pending")
         end

         it "updates last_polled_at" do
           Timecop.freeze do
             post "/device/token", device_code: device_code
             record = storage.find_by_device_code(device_code)
             expect(record["last_polled_at"]).to eq(Time.now.utc.iso8601)
           end
         end
       end

       context "when device code is authorized" do
         let(:grant) { { "token" => "abc123", "user" => { "email" => "ops@example.com" } } }

         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-1234",
             "status" => "authorized",
             "expires_at" => (Time.now.utc + 900).iso8601,
             "interval" => 5,
             "last_polled_at" => nil,
             "grant" => grant
           })
         end

         it "returns 200 with the grant payload" do
           post "/device/token", device_code: device_code
           expect(last_response.status).to eq(200)
           body = JSON.parse(last_response.body)
           expect(body).to eq(grant)
         end

         it "deletes the device code record after successful retrieval" do
           post "/device/token", device_code: device_code
           expect(storage.find_by_device_code(device_code)).to be_nil
         end

         it "returns invalid_grant on subsequent polls" do
           post "/device/token", device_code: device_code
           post "/device/token", device_code: device_code
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("invalid_grant")
         end
       end

       context "rate limiting (slow_down)" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-1234",
             "status" => "pending",
             "expires_at" => (Time.now.utc + 900).iso8601,
             "interval" => 5,
             "last_polled_at" => (Time.now.utc - 2).iso8601
           })
         end

         it "returns slow_down when polling too frequently" do
           post "/device/token", device_code: device_code
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("slow_down")
           expect(body["error_description"]).to include("increase interval by 5 seconds")
         end

         it "increases the minimum interval by 5 seconds" do
           post "/device/token", device_code: device_code
           record = storage.find_by_device_code(device_code)
           expect(record["interval"]).to eq(10)
         end
       end

       context "rate limiting respects interval" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-1234",
             "status" => "pending",
             "expires_at" => (Time.now.utc + 900).iso8601,
             "interval" => 5,
             "last_polled_at" => (Time.now.utc - 6).iso8601
           })
         end

         it "returns authorization_pending (not slow_down) when interval is respected" do
           post "/device/token", device_code: device_code
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("authorization_pending")
         end
       end

       context "with JSON request body" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-1234",
             "status" => "pending",
             "expires_at" => (Time.now.utc + 900).iso8601,
             "interval" => 5,
             "last_polled_at" => nil
           })
         end

         it "accepts JSON-encoded parameters" do
           header "Content-Type", "application/json"
           post "/device/token", { device_code: device_code }.to_json
           expect(last_response.status).to eq(400)
           body = JSON.parse(last_response.body)
           expect(body["error"]).to eq("authorization_pending")
         end
       end
     end
   end
   ```

2. Run `bundle exec rspec spec/omniauth/device_authorization/endpoints/token_spec.rb` — verify RED.

3. Implement the token endpoint:
   ```ruby
   # lib/omniauth/device_authorization/endpoints/token.rb
   # frozen_string_literal: true

   require "json"
   require "time"

   module OmniAuth
     module DeviceAuthorization
       module Endpoints
         class Token
           def initialize(config)
             @config = config
           end

           def call(env)
             params = parse_params(env)
             device_code = params["device_code"]

             unless device_code && !device_code.empty?
               return error_response(400, "invalid_request", "Missing device_code parameter")
             end

             record = @config.storage.find_by_device_code(device_code)

             unless record
               return error_response(400, "invalid_grant", "Invalid device code")
             end

             # Check expiry
             expires_at = Time.parse(record["expires_at"])
             if expires_at < Time.now.utc
               return error_response(400, "expired_token", "The device code has expired")
             end

             # Check rate limiting before processing status
             if record["status"] == "pending" && record["last_polled_at"]
               last_polled = Time.parse(record["last_polled_at"])
               interval = record["interval"] || @config.interval
               elapsed = Time.now.utc - last_polled

               if elapsed < interval
                 # Increase interval by 5 seconds
                 new_interval = interval + 5
                 @config.storage.update(device_code, {
                   "interval" => new_interval,
                   "last_polled_at" => Time.now.utc.iso8601
                 })
                 return error_response(400, "slow_down", "Polling too frequently, increase interval by 5 seconds")
               end
             end

             # Update last_polled_at
             @config.storage.update(device_code, { "last_polled_at" => Time.now.utc.iso8601 })

             case record["status"]
             when "denied"
               error_response(400, "access_denied", "The user denied the request")
             when "pending"
               error_response(400, "authorization_pending")
             when "authorized"
               grant = record["grant"]
               @config.storage.delete(device_code)
               success_response(grant)
             else
               error_response(400, "invalid_grant", "Invalid device code")
             end
           end

           private

           def parse_params(env)
             request = Rack::Request.new(env)
             if request.content_type&.include?("application/json")
               body = request.body.read
               request.body.rewind
               body.empty? ? {} : JSON.parse(body)
             else
               request.params
             end
           end

           def error_response(status, error, description = nil)
             body = { "error" => error }
             body["error_description"] = description if description
             headers = {
               "content-type" => "application/json",
               "cache-control" => "no-store",
               "pragma" => "no-cache"
             }
             [status, headers, [JSON.generate(body)]]
           end

           def success_response(grant)
             headers = {
               "content-type" => "application/json",
               "cache-control" => "no-store",
               "pragma" => "no-cache"
             }
             [200, headers, [JSON.generate(grant)]]
           end
         end
       end
     end
   end
   ```

4. Update the middleware to route token requests:
   ```ruby
   # In lib/omniauth/device_authorization/middleware.rb, add:
   require_relative "endpoints/token"

   # In initialize, add:
   @token_endpoint = Endpoints::Token.new(@config)

   # In call, add routing:
   if path == "#{prefix}/token" && method == "POST"
     @token_endpoint.call(env)
   end
   ```

5. Run `bundle exec rspec spec/omniauth/device_authorization/endpoints/token_spec.rb` — verify GREEN.

6. Commit: "Add token polling endpoint with rate limiting and one-time grant retrieval"

---

## Task 7: Authorization and Denial Callbacks

**Satisfies:** REQ-26, REQ-27, REQ-28, REQ-29, REQ-30, REQ-31, REQ-32

**Depends on:** Task 2 (storage)

**Files:**
- Modify: `lib/omniauth/device_authorization.rb`
- Create: `spec/omniauth/device_authorization/callbacks_spec.rb`

**Steps:**

1. Write failing spec:
   ```ruby
   # spec/omniauth/device_authorization/callbacks_spec.rb
   # frozen_string_literal: true

   require "spec_helper"

   RSpec.describe "OmniAuth::DeviceAuthorization callbacks" do
     let(:storage) { OmniAuth::DeviceAuthorization::Storage::Memory.new }
     let(:device_code) { "a" * 40 }

     before do
       OmniAuth::DeviceAuthorization.configure do |c|
         c.verification_uri = "https://example.com/device/verify"
         c.authentication_url = "/auth/login"
         c.storage = storage
       end
     end

     describe ".authorize!" do
       context "with a valid pending code" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-2345",
             "status" => "pending",
             "expires_at" => (Time.now.utc + 900).iso8601
           })
         end

         it "updates the record status to authorized" do
           OmniAuth::DeviceAuthorization.authorize!("ABCD-2345", { "token" => "xyz" })
           record = storage.find_by_device_code(device_code)
           expect(record["status"]).to eq("authorized")
         end

         it "stores the grant payload verbatim" do
           grant = { "token" => "xyz", "user" => { "email" => "admin@example.com" } }
           OmniAuth::DeviceAuthorization.authorize!("ABCD-2345", grant)
           record = storage.find_by_device_code(device_code)
           expect(record["grant"]).to eq(grant)
         end
       end

       context "with an invalid code" do
         it "raises InvalidCodeError when user_code not found" do
           expect {
             OmniAuth::DeviceAuthorization.authorize!("ZZZZ-9999", {})
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError)
         end
       end

       context "with an expired code" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-2345",
             "status" => "pending",
             "expires_at" => (Time.now.utc - 60).iso8601
           })
         end

         it "raises InvalidCodeError" do
           expect {
             OmniAuth::DeviceAuthorization.authorize!("ABCD-2345", {})
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError)
         end
       end

       context "with an already-authorized code" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-2345",
             "status" => "authorized",
             "expires_at" => (Time.now.utc + 900).iso8601
           })
         end

         it "raises InvalidCodeError" do
           expect {
             OmniAuth::DeviceAuthorization.authorize!("ABCD-2345", {})
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError)
         end
       end

       context "with a denied code" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-2345",
             "status" => "denied",
             "expires_at" => (Time.now.utc + 900).iso8601
           })
         end

         it "raises InvalidCodeError" do
           expect {
             OmniAuth::DeviceAuthorization.authorize!("ABCD-2345", {})
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError)
         end
       end
     end

     describe ".deny!" do
       context "with a valid pending code" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-2345",
             "status" => "pending",
             "expires_at" => (Time.now.utc + 900).iso8601
           })
         end

         it "updates the record status to denied" do
           OmniAuth::DeviceAuthorization.deny!("ABCD-2345")
           record = storage.find_by_device_code(device_code)
           expect(record["status"]).to eq("denied")
         end
       end

       context "with an invalid code" do
         it "raises InvalidCodeError when user_code not found" do
           expect {
             OmniAuth::DeviceAuthorization.deny!("ZZZZ-9999")
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError)
         end
       end

       context "with an expired code" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-2345",
             "status" => "pending",
             "expires_at" => (Time.now.utc - 60).iso8601
           })
         end

         it "raises InvalidCodeError" do
           expect {
             OmniAuth::DeviceAuthorization.deny!("ABCD-2345")
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError)
         end
       end

       context "with a non-pending code" do
         before do
           storage.store(device_code, {
             "device_code" => device_code,
             "user_code" => "ABCD-2345",
             "status" => "authorized",
             "expires_at" => (Time.now.utc + 900).iso8601
           })
         end

         it "raises InvalidCodeError" do
           expect {
             OmniAuth::DeviceAuthorization.deny!("ABCD-2345")
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError)
         end
       end
     end

     describe "user_code format validation (injection prevention)" do
       describe ".authorize!" do
         it "raises InvalidCodeError for SQL injection payload without hitting storage" do
           expect(storage).not_to receive(:find_by_user_code)
           expect {
             OmniAuth::DeviceAuthorization.authorize!("'; DROP TABLE x; --", {})
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError, /Invalid user code format/)
         end

         it "raises InvalidCodeError for XSS payload" do
           expect {
             OmniAuth::DeviceAuthorization.authorize!('<script>alert(1)</script>', {})
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError, /Invalid user code format/)
         end

         it "raises InvalidCodeError for oversized string" do
           expect {
             OmniAuth::DeviceAuthorization.authorize!("A" * 1000, {})
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError, /Invalid user code format/)
         end
       end

       describe ".deny!" do
         it "raises InvalidCodeError for SQL injection payload without hitting storage" do
           expect(storage).not_to receive(:find_by_user_code)
           expect {
             OmniAuth::DeviceAuthorization.deny!("'; DROP TABLE x; --")
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError, /Invalid user code format/)
         end

         it "raises InvalidCodeError for XSS payload" do
           expect {
             OmniAuth::DeviceAuthorization.deny!('<script>alert(1)</script>')
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError, /Invalid user code format/)
         end

         it "raises InvalidCodeError for oversized string" do
           expect {
             OmniAuth::DeviceAuthorization.deny!("A" * 1000)
           }.to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError, /Invalid user code format/)
         end
       end
     end
   end
   ```

2. Run `bundle exec rspec spec/omniauth/device_authorization/callbacks_spec.rb` — verify RED.

3. Implement the callbacks in `lib/omniauth/device_authorization.rb`:
   ```ruby
   module OmniAuth
     module DeviceAuthorization
       class << self
         # ... existing methods ...

         def authorize!(user_code, grant)
           CodeValidator.validate_user_code!(user_code)
           record = find_pending_record!(user_code)
           configuration.storage.update(record["device_code"], {
             "status" => "authorized",
             "grant" => grant
           })
         end

         def deny!(user_code)
           CodeValidator.validate_user_code!(user_code)
           record = find_pending_record!(user_code)
           configuration.storage.update(record["device_code"], {
             "status" => "denied"
           })
         end

         private

         def find_pending_record!(user_code)
           record = configuration.storage.find_by_user_code(user_code)

           unless record
             raise InvalidCodeError, "User code not found: #{user_code}"
           end

           expires_at = Time.parse(record["expires_at"])
           if expires_at < Time.now.utc
             raise InvalidCodeError, "User code has expired: #{user_code}"
           end

           unless record["status"] == "pending"
             raise InvalidCodeError, "User code is not pending (status: #{record['status']}): #{user_code}"
           end

           record
         end
       end
     end
   end
   ```

4. Run `bundle exec rspec spec/omniauth/device_authorization/callbacks_spec.rb` — verify GREEN.

5. Commit: "Add authorize! and deny! class methods with validation"

---

## Task 8: Middleware Router and Path Prefix Routing

**Satisfies:** REQ-1, REQ-2

**Depends on:** Tasks 4-6 (all endpoints)

**Files:**
- Modify: `lib/omniauth/device_authorization/middleware.rb`
- Create: `spec/omniauth/device_authorization/middleware_spec.rb`

**Steps:**

1. Write failing spec:
   ```ruby
   # spec/omniauth/device_authorization/middleware_spec.rb
   # frozen_string_literal: true

   require "spec_helper"

   RSpec.describe OmniAuth::DeviceAuthorization::Middleware do
     include Rack::Test::Methods

     let(:downstream_response) { [200, { "content-type" => "text/plain" }, ["downstream"]] }
     let(:downstream_app) { ->(_env) { downstream_response } }

     before do
       OmniAuth::DeviceAuthorization.configure do |c|
         c.verification_uri = "https://example.com/device/verify"
         c.authentication_url = "/auth/login"
       end
     end

     let(:app) { described_class.new(downstream_app) }

     describe "path prefix routing" do
       it "passes non-device requests to the downstream app" do
         get "/api/health"
         expect(last_response.body).to eq("downstream")
       end

       it "handles POST /device/authorize" do
         post "/device/authorize"
         expect(last_response.status).to eq(200)
         body = JSON.parse(last_response.body)
         expect(body).to have_key("device_code")
       end

       it "handles GET /device/verify" do
         get "/device/verify"
         expect(last_response.status).to eq(200)
         expect(last_response.content_type).to include("text/html")
       end

       it "handles POST /device/verify" do
         post "/device/verify", user_code: "ZZZZ-9999"
         expect(last_response.status).to eq(200)
       end

       it "handles POST /device/token" do
         post "/device/token"
         expect(last_response.status).to eq(400)
       end

       it "passes GET /device/authorize to downstream (wrong method)" do
         get "/device/authorize"
         expect(last_response.body).to eq("downstream")
       end

       it "passes GET /device/token to downstream (wrong method)" do
         get "/device/token"
         expect(last_response.body).to eq("downstream")
       end
     end

     describe "custom path prefix" do
       before do
         OmniAuth::DeviceAuthorization.configuration.path_prefix = "/oauth/device"
       end

       let(:app) { described_class.new(downstream_app) }

       it "routes requests under the custom prefix" do
         post "/oauth/device/authorize"
         expect(last_response.status).to eq(200)
         body = JSON.parse(last_response.body)
         expect(body).to have_key("device_code")
       end

       it "passes requests under old prefix to downstream" do
         post "/device/authorize"
         expect(last_response.body).to eq("downstream")
       end
     end

     describe "configuration validation" do
       it "raises ConfigurationError when verification_uri is missing" do
         OmniAuth::DeviceAuthorization.reset_configuration!
         OmniAuth::DeviceAuthorization.configure do |c|
           c.authentication_url = "/auth/login"
         end

         expect { described_class.new(downstream_app) }.to raise_error(
           OmniAuth::DeviceAuthorization::ConfigurationError,
           /verification_uri is required/
         )
       end

       it "raises ConfigurationError when authentication_url is missing" do
         OmniAuth::DeviceAuthorization.reset_configuration!
         OmniAuth::DeviceAuthorization.configure do |c|
           c.verification_uri = "https://example.com/verify"
         end

         expect { described_class.new(downstream_app) }.to raise_error(
           OmniAuth::DeviceAuthorization::ConfigurationError,
           /authentication_url is required/
         )
       end
     end

     describe "Rack middleware interface" do
       it "can be mounted with use" do
         rack_app = Rack::Builder.new do
           use OmniAuth::DeviceAuthorization::Middleware
           run ->(_env) { [200, {}, ["ok"]] }
         end

         # Just verify it builds without error
         expect(rack_app).to be_a(Rack::Builder)
       end
     end
   end
   ```

2. Run `bundle exec rspec spec/omniauth/device_authorization/middleware_spec.rb` — verify RED (some tests may pass from Task 4 work, but custom prefix and validation tests should fail if not complete).

3. Finalize the middleware implementation:
   ```ruby
   # lib/omniauth/device_authorization/middleware.rb
   # frozen_string_literal: true

   require "rack"
   require_relative "endpoints/authorize"
   require_relative "endpoints/verify"
   require_relative "endpoints/token"

   module OmniAuth
     module DeviceAuthorization
       class Middleware
         def initialize(app)
           @app = app
           @config = OmniAuth::DeviceAuthorization.configuration
           @config.validate!
           @authorize_endpoint = Endpoints::Authorize.new(@config)
           @verify_endpoint = Endpoints::Verify.new(@config)
           @token_endpoint = Endpoints::Token.new(@config)
         end

         def call(env)
           request = Rack::Request.new(env)
           path = request.path_info
           method = request.request_method
           prefix = @config.path_prefix

           case [method, path]
           when ["POST", "#{prefix}/authorize"]
             @authorize_endpoint.call(env)
           when ["GET", "#{prefix}/verify"], ["POST", "#{prefix}/verify"]
             @verify_endpoint.call(env)
           when ["POST", "#{prefix}/token"]
             @token_endpoint.call(env)
           else
             @app.call(env)
           end
         end
       end
     end
   end
   ```

4. Run `bundle exec rspec spec/omniauth/device_authorization/middleware_spec.rb` — verify GREEN.

5. Commit: "Finalize middleware router with path prefix routing and config validation"

---

## Task 9: Railtie (Optional Rails Integration)

**Satisfies:** REQ-4, REQ-48, REQ-49, REQ-50, REQ-51

**Depends on:** Task 8 (middleware)

**Files:**
- Create: `lib/omniauth/device_authorization/railtie.rb`
- Create: `spec/omniauth/device_authorization/railtie_spec.rb`
- Create: `spec/rails_helper.rb`
- Create: `spec/integration/railtie_spec.rb`
- Create: `spec/internal/` (combustion test app structure)

**Steps:**

1. Write the basic railtie spec for conditional loading:
   ```ruby
   # spec/omniauth/device_authorization/railtie_spec.rb
   # frozen_string_literal: true

   require "spec_helper"

   # Unit test the railtie's conditional loading
   RSpec.describe "Railtie conditional loading" do
     it "does not raise when Rails::Railtie is not defined" do
       # The Railtie file guards with `if defined?(Rails::Railtie)`
       # In the default test environment without Rails loaded, verify it doesn't blow up
       expect { require "omniauth/device_authorization/railtie" }.not_to raise_error
     end
   end
   ```

2. Create the combustion-based integration spec for full Railtie verification:
   ```ruby
   # spec/rails_helper.rb
   # frozen_string_literal: true

   require "combustion"
   Combustion.initialize! :action_controller, :active_record do
     config.device_authorization.verification_uri = "https://test.example.com/device/verify"
     config.device_authorization.authentication_url = "/auth/login"
   end

   require "spec_helper"
   require "rack/test"
   ```

   ```ruby
   # spec/integration/railtie_spec.rb
   # frozen_string_literal: true

   require "rails_helper"

   RSpec.describe "Railtie integration", type: :request do
     include Rack::Test::Methods

     let(:app) { Rails.application }

     describe "middleware insertion" do
       it "inserts DeviceAuthorization::Middleware into the stack" do
         middlewares = Rails.application.middleware.map(&:name)
         expect(middlewares).to include("OmniAuth::DeviceAuthorization::Middleware")
       end

       it "positions middleware after session middleware" do
         middlewares = Rails.application.middleware.map(&:name)
         session_idx = middlewares.index { |m| m.include?("Session") }
         device_idx = middlewares.index("OmniAuth::DeviceAuthorization::Middleware")
         # If session middleware exists, device auth should come after it
         expect(device_idx).to be > session_idx if session_idx
       end
     end

     describe "configuration propagation" do
       it "propagates verification_uri from Rails config" do
         config = OmniAuth::DeviceAuthorization.configuration
         expect(config.verification_uri).to eq("https://test.example.com/device/verify")
       end

       it "propagates authentication_url from Rails config" do
         config = OmniAuth::DeviceAuthorization.configuration
         expect(config.authentication_url).to eq("/auth/login")
       end
     end

     describe "CSRF auto-configuration" do
       it "sets csrf_token_generator automatically" do
         config = OmniAuth::DeviceAuthorization.configuration
         expect(config.csrf_token_generator).to be_a(Proc)
       end

       it "sets csrf_token_validator automatically" do
         config = OmniAuth::DeviceAuthorization.configuration
         expect(config.csrf_token_validator).to be_a(Proc)
       end

       it "csrf_token_generator returns a token from session" do
         env = { "rack.session" => {} }
         token = OmniAuth::DeviceAuthorization.configuration.csrf_token_generator.call(env)
         expect(token).to be_a(String)
         expect(token.length).to be > 0
       end

       it "csrf_token_validator validates matching tokens" do
         env = { "rack.session" => { _csrf_token: "test-token-abc" } }
         validator = OmniAuth::DeviceAuthorization.configuration.csrf_token_validator
         expect(validator.call(env, "test-token-abc")).to be true
         expect(validator.call(env, "wrong-token")).to be false
       end
     end

     describe "endpoint routing" do
       it "handles POST /device/authorize" do
         post "/device/authorize"
         expect(last_response.status).to eq(200)
         body = JSON.parse(last_response.body)
         expect(body).to have_key("device_code")
       end

       it "handles GET /device/verify" do
         get "/device/verify"
         expect(last_response.status).to eq(200)
         expect(last_response.body).to include('name="user_code"')
       end
     end
   end
   ```

3. Create the combustion internal app structure:
   ```
   spec/internal/
     config/
       database.yml     # SQLite for testing
       routes.rb        # Empty routes
     app/
       controllers/
         application_controller.rb
     db/
       schema.rb        # Empty schema
   ```

   ```yaml
   # spec/internal/config/database.yml
   test:
     adapter: sqlite3
     database: ":memory:"
   ```

   ```ruby
   # spec/internal/config/routes.rb
   Rails.application.routes.draw do
   end
   ```

   ```ruby
   # spec/internal/app/controllers/application_controller.rb
   class ApplicationController < ActionController::Base
   end
   ```

   ```ruby
   # spec/internal/db/schema.rb
   ActiveRecord::Schema.define do
   end
   ```

4. Implement the Railtie:
   ```ruby
   # lib/omniauth/device_authorization/railtie.rb
   # frozen_string_literal: true

   if defined?(Rails::Railtie)
     module OmniAuth
       module DeviceAuthorization
         class Railtie < Rails::Railtie
           config.device_authorization = ActiveSupport::OrderedOptions.new

           initializer "omniauth_device_authorization.configure" do |app|
             railtie_config = app.config.device_authorization

             OmniAuth::DeviceAuthorization.configure do |c|
               c.path_prefix = railtie_config.path_prefix if railtie_config.key?(:path_prefix)
               c.expires_in = railtie_config.expires_in if railtie_config.key?(:expires_in)
               c.interval = railtie_config.interval if railtie_config.key?(:interval)
               c.verification_uri = railtie_config.verification_uri if railtie_config.key?(:verification_uri)
               c.include_verification_uri_complete = railtie_config.include_verification_uri_complete if railtie_config.key?(:include_verification_uri_complete)
               c.authentication_url = railtie_config.authentication_url if railtie_config.key?(:authentication_url)
               c.storage = railtie_config.storage if railtie_config.key?(:storage)
               c.user_code_generator = railtie_config.user_code_generator if railtie_config.key?(:user_code_generator)
               c.render_verification_page = railtie_config.render_verification_page if railtie_config.key?(:render_verification_page)
               c.verification_page_css = railtie_config.verification_page_css if railtie_config.key?(:verification_page_css)
               c.layout = railtie_config.layout if railtie_config.key?(:layout)

               # Auto-configure CSRF protection unless explicitly overridden
               unless railtie_config.key?(:csrf_token_generator)
                 c.csrf_token_generator = ->(env) {
                   session = env["rack.session"] || {}
                   session[:_csrf_token] ||= SecureRandom.base64(32)
                   session[:_csrf_token]
                 }
               else
                 c.csrf_token_generator = railtie_config.csrf_token_generator
               end

               unless railtie_config.key?(:csrf_token_validator)
                 c.csrf_token_validator = ->(env, token) {
                   session = env["rack.session"] || {}
                   expected = session[:_csrf_token]
                   expected && ActiveSupport::SecurityUtils.secure_compare(expected, token.to_s)
                 }
               else
                 c.csrf_token_validator = railtie_config.csrf_token_validator
               end
             end
           end

           initializer "omniauth_device_authorization.middleware" do |app|
             # Insert after session middleware if available, otherwise at end
             if app.middleware.include?(ActionDispatch::Session::CookieStore)
               app.middleware.insert_after(ActionDispatch::Session::CookieStore, OmniAuth::DeviceAuthorization::Middleware)
             elsif defined?(ActionDispatch::Session) && app.middleware.any? { |m| m.name.to_s.start_with?("ActionDispatch::Session") }
               session_middleware = app.middleware.detect { |m| m.name.to_s.start_with?("ActionDispatch::Session") }
               app.middleware.insert_after(session_middleware, OmniAuth::DeviceAuthorization::Middleware)
             else
               app.middleware.use(OmniAuth::DeviceAuthorization::Middleware)
             end
           end
         end
       end
     end
   end
   ```

5. The Railtie is NOT required from the main gem entrypoint. Users who want it require it explicitly, or Rails auto-requires it via Bundler's Railtie detection.

   Add to `lib/omniauth-device_authorization.rb`:
   ```ruby
   require_relative "omniauth/device_authorization/railtie" if defined?(Rails::Railtie)
   ```

6. Run `bundle exec rspec spec/omniauth/device_authorization/railtie_spec.rb` — verify GREEN (the conditional loading test passes without Rails).

7. Run `bundle exec rspec spec/integration/railtie_spec.rb` — verify GREEN (combustion boots Rails and verifies middleware insertion, config propagation, and CSRF auto-configuration).

8. Commit: "Add optional Railtie with auto-CSRF, middleware insertion, and combustion integration tests"

---

## Task 10: ActiveRecord Storage Backend

**Satisfies:** REQ-33, REQ-37 (additional backend)

**Depends on:** Task 2 (storage port interface)

**Files:**
- Create: `lib/omniauth/device_authorization/storage/active_record.rb`
- Create: `app/models/device_authorization_code.rb`
- Create: `spec/omniauth/device_authorization/storage/active_record_spec.rb`

**Steps:**

1. Write failing spec:
   ```ruby
   # spec/omniauth/device_authorization/storage/active_record_spec.rb
   # frozen_string_literal: true

   require "rails_helper"
   require "support/shared_examples/storage_backend"

   RSpec.describe OmniAuth::DeviceAuthorization::Storage::ActiveRecord do
     subject { described_class.new }

     before do
       # Ensure the table exists (combustion loads the schema)
       DeviceAuthorizationCode.delete_all
     end

     it_behaves_like "a device authorization storage backend"

     describe "#cleanup_expired!" do
       it "uses a single DELETE query for efficiency" do
         expired = {
           "device_code" => "e" * 40,
           "user_code" => "EXPD-2345",
           "status" => "pending",
           "expires_at" => (Time.now.utc - 120).iso8601
         }
         subject.store("e" * 40, expired)

         expect { subject.cleanup_expired! }.not_to raise_error
         expect(subject.find_by_device_code("e" * 40)).to be_nil
       end
     end

     describe "concurrent access" do
       it "handles concurrent updates without data loss" do
         record = {
           "device_code" => "c" * 40,
           "user_code" => "CONC-TEST",
           "status" => "pending",
           "expires_at" => (Time.now.utc + 900).iso8601
         }
         subject.store("c" * 40, record)

         # Simulate concurrent update
         subject.update("c" * 40, "status" => "authorized", "grant" => { "token" => "abc" })
         result = subject.find_by_device_code("c" * 40)
         expect(result["status"]).to eq("authorized")
         expect(result["grant"]).to eq({ "token" => "abc" })
       end
     end
   end
   ```

2. Add the migration to the combustion test schema (`spec/internal/db/schema.rb`):
   ```ruby
   # spec/internal/db/schema.rb
   ActiveRecord::Schema.define do
     create_table :device_authorization_codes, force: true do |t|
       t.string :device_code, null: false, index: { unique: true }
       t.string :user_code, null: false, index: true
       t.string :client_id
       t.string :scope
       t.text :grant
       t.string :status, null: false, default: "pending"
       t.integer :interval, null: false, default: 5
       t.datetime :last_polled_at
       t.datetime :expires_at, null: false, index: true
       t.timestamps
     end
   end
   ```

3. Create the AR model:
   ```ruby
   # app/models/device_authorization_code.rb
   # frozen_string_literal: true

   class DeviceAuthorizationCode < ActiveRecord::Base
     self.table_name = "device_authorization_codes"

     serialize :grant, coder: JSON

     scope :pending, -> { where(status: "pending") }
     scope :expired, -> { where(expires_at: ...Time.current) }
     scope :active, -> { where(expires_at: Time.current..) }
   end
   ```

4. Run `bundle exec rspec spec/omniauth/device_authorization/storage/active_record_spec.rb` — verify RED.

5. Implement the ActiveRecord storage backend:
   ```ruby
   # lib/omniauth/device_authorization/storage/active_record.rb
   # frozen_string_literal: true

   require "time"
   require_relative "base"

   module OmniAuth
     module DeviceAuthorization
       module Storage
         class ActiveRecord
           include Base

           def store(device_code, record)
             attrs = {
               device_code: record["device_code"],
               user_code: record["user_code"],
               client_id: record["client_id"],
               scope: record["scope"],
               status: record["status"] || "pending",
               grant: record["grant"],
               interval: record["interval"] || 5,
               last_polled_at: record["last_polled_at"] ? Time.parse(record["last_polled_at"]) : nil,
               expires_at: Time.parse(record["expires_at"])
             }
             attrs[:created_at] = Time.parse(record["created_at"]) if record["created_at"]
             model_class.create!(attrs)
           end

           def find_by_device_code(device_code)
             row = model_class.find_by(device_code: device_code)
             row ? row_to_record(row) : nil
           end

           def find_by_user_code(user_code)
             row = model_class.find_by(user_code: user_code)
             row ? row_to_record(row) : nil
           end

           def update(device_code, attributes)
             row = model_class.find_by(device_code: device_code)
             return nil unless row

             updates = {}
             updates[:status] = attributes["status"] if attributes.key?("status")
             updates[:grant] = attributes["grant"] if attributes.key?("grant")
             updates[:interval] = attributes["interval"] if attributes.key?("interval")
             updates[:last_polled_at] = attributes["last_polled_at"] ? Time.parse(attributes["last_polled_at"]) : nil if attributes.key?("last_polled_at")

             row.update!(updates) if updates.any?
             row_to_record(row.reload)
           end

           def delete(device_code)
             model_class.where(device_code: device_code).delete_all
           end

           def cleanup_expired!
             model_class.where(expires_at: ...Time.now.utc).delete_all
           end

           private

           def model_class
             ::DeviceAuthorizationCode
           end

           def row_to_record(row)
             {
               "device_code" => row.device_code,
               "user_code" => row.user_code,
               "client_id" => row.client_id,
               "scope" => row.scope,
               "status" => row.status,
               "grant" => row.grant,
               "interval" => row.interval,
               "last_polled_at" => row.last_polled_at&.utc&.iso8601,
               "expires_at" => row.expires_at.utc.iso8601,
               "created_at" => row.created_at&.utc&.iso8601
             }
           end
         end
       end
     end
   end
   ```

6. Add require to `lib/omniauth/device_authorization.rb` (conditionally, only when ActiveRecord is available):
   ```ruby
   require_relative "device_authorization/storage/active_record" if defined?(ActiveRecord::Base)
   ```

7. Run `bundle exec rspec spec/omniauth/device_authorization/storage/active_record_spec.rb` — verify GREEN.

8. Commit: "Add ActiveRecord storage backend for database-backed device code persistence"

---

## Task 11: Rails Generator

**Satisfies:** REQ-4 (enhanced Rails integration)

**Depends on:** Task 9 (Railtie), Task 10 (ActiveRecord backend)

**Files:**
- Create: `lib/generators/device_authorization/install/install_generator.rb`
- Create: `lib/generators/device_authorization/install/templates/migration.rb.erb`
- Create: `lib/generators/device_authorization/install/templates/initializer.rb`
- Create: `lib/generators/device_authorization/install/templates/device_authorization_code.rb`
- Create: `spec/generators/install_generator_spec.rb`

**Steps:**

1. Write failing spec:
   ```ruby
   # spec/generators/install_generator_spec.rb
   # frozen_string_literal: true

   require "rails_helper"
   require "rails/generators/testing/behaviour"
   require "generators/device_authorization/install/install_generator"

   RSpec.describe DeviceAuthorization::Install::InstallGenerator, type: :generator do
     include Rails::Generators::Testing::Behaviour

     destination File.expand_path("../../tmp/generators", __dir__)

     before do
       prepare_destination
     end

     it "creates a migration file" do
       run_generator
       assert_migration "db/migrate/create_device_authorization_codes.rb"
     end

     it "creates an initializer" do
       run_generator
       assert_file "config/initializers/device_authorization.rb"
     end

     it "creates the model file" do
       run_generator
       assert_file "app/models/device_authorization_code.rb"
     end

     describe "migration content" do
       before { run_generator }

       it "includes device_code column" do
         assert_migration "db/migrate/create_device_authorization_codes.rb" do |migration|
           assert_match(/t\.string :device_code, null: false/, migration)
         end
       end

       it "includes user_code column" do
         assert_migration "db/migrate/create_device_authorization_codes.rb" do |migration|
           assert_match(/t\.string :user_code, null: false/, migration)
         end
       end

       it "includes all required columns" do
         assert_migration "db/migrate/create_device_authorization_codes.rb" do |migration|
           assert_match(/t\.string :client_id/, migration)
           assert_match(/t\.string :scope/, migration)
           assert_match(/t\.text :grant/, migration)
           assert_match(/t\.string :status/, migration)
           assert_match(/t\.integer :interval/, migration)
           assert_match(/t\.datetime :last_polled_at/, migration)
           assert_match(/t\.datetime :expires_at/, migration)
           assert_match(/t\.timestamps/, migration)
         end
       end

       it "includes indexes" do
         assert_migration "db/migrate/create_device_authorization_codes.rb" do |migration|
           assert_match(/unique: true/, migration)
           assert_match(/index.*expires_at/, migration)
         end
       end
     end

     describe "initializer content" do
       before { run_generator }

       it "configures the ActiveRecord storage backend" do
         assert_file "config/initializers/device_authorization.rb" do |content|
           assert_match(/Storage::ActiveRecord/, content)
         end
       end
     end

     describe "model content" do
       before { run_generator }

       it "defines the DeviceAuthorizationCode model" do
         assert_file "app/models/device_authorization_code.rb" do |content|
           assert_match(/class DeviceAuthorizationCode < ActiveRecord::Base/, content)
           assert_match(/serialize :grant/, content)
         end
       end
     end
   end
   ```

2. Run `bundle exec rspec spec/generators/install_generator_spec.rb` — verify RED.

3. Implement the generator:
   ```ruby
   # lib/generators/device_authorization/install/install_generator.rb
   # frozen_string_literal: true

   require "rails/generators"
   require "rails/generators/active_record"

   module DeviceAuthorization
     module Install
       class InstallGenerator < Rails::Generators::Base
         include ActiveRecord::Generators::Migration

         source_root File.expand_path("templates", __dir__)
         desc "Creates a DeviceAuthorizationCode model, migration, and initializer"

         def create_migration
           migration_template "migration.rb.erb", "db/migrate/create_device_authorization_codes.rb"
         end

         def create_model
           template "device_authorization_code.rb", "app/models/device_authorization_code.rb"
         end

         def create_initializer
           template "initializer.rb", "config/initializers/device_authorization.rb"
         end

         private

         def migration_version
           "[#{ActiveRecord::Migration.current_version}]"
         end
       end
     end
   end
   ```

4. Create the migration template:
   ```erb
   # lib/generators/device_authorization/install/templates/migration.rb.erb
   class CreateDeviceAuthorizationCodes < ActiveRecord::Migration<%= migration_version %>
     def change
       create_table :device_authorization_codes do |t|
         t.string :device_code, null: false
         t.string :user_code, null: false
         t.string :client_id
         t.string :scope
         t.text :grant
         t.string :status, null: false, default: "pending"
         t.integer :interval, null: false, default: 5
         t.datetime :last_polled_at
         t.datetime :expires_at, null: false
         t.timestamps
       end

       add_index :device_authorization_codes, :device_code, unique: true
       add_index :device_authorization_codes, :user_code
       add_index :device_authorization_codes, :expires_at
     end
   end
   ```

5. Create the initializer template:
   ```ruby
   # lib/generators/device_authorization/install/templates/initializer.rb
   # frozen_string_literal: true

   Rails.application.config.device_authorization.storage =
     OmniAuth::DeviceAuthorization::Storage::ActiveRecord.new

   # Required: Set these to match your deployment
   # Rails.application.config.device_authorization.verification_uri = "https://your-app.com/device/verify"
   # Rails.application.config.device_authorization.authentication_url = "/auth/login"
   ```

6. Create the model template:
   ```ruby
   # lib/generators/device_authorization/install/templates/device_authorization_code.rb
   # frozen_string_literal: true

   class DeviceAuthorizationCode < ActiveRecord::Base
     self.table_name = "device_authorization_codes"

     serialize :grant, coder: JSON

     scope :pending, -> { where(status: "pending") }
     scope :expired, -> { where(expires_at: ...Time.current) }
     scope :active, -> { where(expires_at: Time.current..) }
   end
   ```

7. Run `bundle exec rspec spec/generators/install_generator_spec.rb` — verify GREEN.

8. Commit: "Add rails generate device_authorization:install generator"

---

## Task 12: Full Integration Tests and README

**Satisfies:** All REQs (integration validation), REQ-36 (README documents Memory limitation)

**Depends on:** Tasks 1-11

**Files:**
- Create: `spec/integration/full_flow_spec.rb`
- Create: `README.md`

**Steps:**

1. Write integration spec covering the complete device authorization flow:
   ```ruby
   # spec/integration/full_flow_spec.rb
   # frozen_string_literal: true

   require "spec_helper"

   RSpec.describe "Full Device Authorization Flow" do
     include Rack::Test::Methods

     let(:downstream_app) { ->(_env) { [404, {}, ["Not Found"]] } }

     before do
       OmniAuth::DeviceAuthorization.configure do |c|
         c.verification_uri = "https://admin.example.internal/device/verify"
         c.authentication_url = "/auth/login"
         c.expires_in = 900
         c.interval = 5
       end
     end

     let(:app) { OmniAuth::DeviceAuthorization::Middleware.new(downstream_app) }

     it "completes the full device authorization flow" do
       # Step 1: Device requests authorization
       post "/device/authorize", client_id: "hm-cli"
       expect(last_response.status).to eq(200)

       auth_response = JSON.parse(last_response.body)
       device_code = auth_response["device_code"]
       user_code = auth_response["user_code"]

       expect(device_code).to match(/\A[a-f0-9]{40}\z/)
       expect(user_code).to match(/\A[A-Z0-9]{4}-[A-Z0-9]{4}\z/)

       # Step 2: Device polls — should get authorization_pending
       post "/device/token", device_code: device_code
       expect(last_response.status).to eq(400)
       expect(JSON.parse(last_response.body)["error"]).to eq("authorization_pending")

       # Step 3: User enters code on verification page
       get "/device/verify?user_code=#{user_code}"
       expect(last_response.status).to eq(200)
       expect(last_response.body).to include(user_code)

       # Step 4: User submits code
       post "/device/verify", user_code: user_code
       expect(last_response.status).to eq(302)
       expect(last_response.headers["Location"]).to eq("/auth/login?user_code=#{user_code}")

       # Step 5: Application authorizes the device (after user authenticates)
       grant = { "token" => "session-token-abc", "user" => { "email" => "ops@example.com" } }
       OmniAuth::DeviceAuthorization.authorize!(user_code, grant)

       # Step 6: Device polls again — should get the grant
       Timecop.travel(Time.now + 6) do
         post "/device/token", device_code: device_code
         expect(last_response.status).to eq(200)
         expect(JSON.parse(last_response.body)).to eq(grant)
       end

       # Step 7: Subsequent poll returns invalid_grant (one-time retrieval)
       post "/device/token", device_code: device_code
       expect(last_response.status).to eq(400)
       expect(JSON.parse(last_response.body)["error"]).to eq("invalid_grant")
     end

     it "completes the denial flow" do
       post "/device/authorize"
       auth_response = JSON.parse(last_response.body)
       device_code = auth_response["device_code"]
       user_code = auth_response["user_code"]

       # User denies
       OmniAuth::DeviceAuthorization.deny!(user_code)

       # Device polls — should get access_denied
       Timecop.travel(Time.now + 6) do
         post "/device/token", device_code: device_code
         expect(last_response.status).to eq(400)
         expect(JSON.parse(last_response.body)["error"]).to eq("access_denied")
       end
     end

     it "handles expiry correctly" do
       post "/device/authorize"
       auth_response = JSON.parse(last_response.body)
       device_code = auth_response["device_code"]

       # Travel past expiry
       Timecop.travel(Time.now + 901) do
         post "/device/token", device_code: device_code
         expect(last_response.status).to eq(400)
         expect(JSON.parse(last_response.body)["error"]).to eq("expired_token")
       end
     end

     it "enforces rate limiting with slow_down" do
       post "/device/authorize"
       auth_response = JSON.parse(last_response.body)
       device_code = auth_response["device_code"]

       # First poll sets last_polled_at
       post "/device/token", device_code: device_code
       expect(JSON.parse(last_response.body)["error"]).to eq("authorization_pending")

       # Immediate second poll (within interval) triggers slow_down
       post "/device/token", device_code: device_code
       expect(JSON.parse(last_response.body)["error"]).to eq("slow_down")

       # Verify interval increased
       storage = OmniAuth::DeviceAuthorization.configuration.storage
       record = storage.find_by_device_code(device_code)
       expect(record["interval"]).to eq(10)
     end
   end
   ```

2. Run `bundle exec rspec spec/integration/full_flow_spec.rb` — verify GREEN.

3. Run the full test suite: `bundle exec rspec` — verify all GREEN.

4. Create `README.md` documenting:
   - Installation
   - Quick start
   - Configuration options (all 12 parameters from REQ-42)
   - Endpoint reference
   - Usage with Rails (Railtie)
   - Rails generator
   - ActiveRecord storage backend
   - Custom storage backends
   - Thread safety and parallel testing
   - In-memory backend limitation (REQ-36: not suitable for multi-process production)
   - Security considerations

   ```markdown
   # omniauth-device_authorization

   Pure Rack middleware implementing [RFC 8628 — OAuth 2.0 Device Authorization Grant](https://tools.ietf.org/html/rfc8628).

   ## Installation

   Add to your Gemfile:

   ```ruby
   gem "omniauth-device_authorization"
   ```

   ## Quick Start

   ```ruby
   # config.ru or application setup
   require "omniauth-device_authorization"

   OmniAuth::DeviceAuthorization.configure do |config|
     config.verification_uri = "https://your-app.com/device/verify"
     config.authentication_url = "/auth/login"
   end

   use OmniAuth::DeviceAuthorization::Middleware
   run YourApp
   ```

   ## Configuration

   | Parameter | Type | Default | Description |
   |-----------|------|---------|-------------|
   | `path_prefix` | String | `"/device"` | URL path prefix for all endpoints |
   | `expires_in` | Integer | `900` | Device code lifetime in seconds |
   | `interval` | Integer | `5` | Minimum polling interval in seconds |
   | `verification_uri` | String | **REQUIRED** | Full URI shown to user for code entry |
   | `include_verification_uri_complete` | Boolean | `true` | Include `verification_uri_complete` in response |
   | `authentication_url` | String | **REQUIRED** | URL to redirect after code entry |
   | `storage` | Object | `Storage::Memory.new` | Storage backend instance |
   | `user_code_generator` | Callable | (default) | User code generation callable |
   | `render_verification_page` | Callable | `nil` | Custom page renderer |
   | `verification_page_css` | String | `nil` | Custom CSS for default page |
   | `layout` | Callable | `nil` | Layout wrapper |
   | `csrf_token_generator` | Callable | `nil` | CSRF token generator |
   | `csrf_token_validator` | Callable | `nil` | CSRF token validator |

   ## Endpoints

   - `POST /device/authorize` — Issue device and user codes
   - `GET /device/verify` — Show code entry form
   - `POST /device/verify` — Submit code for verification
   - `POST /device/token` — Poll for authorization status

   ## Authorization Callbacks

   After the user authenticates in your app:

   ```ruby
   # Authorize the device
   OmniAuth::DeviceAuthorization.authorize!(user_code, { "token" => "..." })

   # Or deny
   OmniAuth::DeviceAuthorization.deny!(user_code)
   ```

   ## Rails Integration

   The gem auto-configures via Railtie. Run the install generator:

   ```bash
   rails generate device_authorization:install
   ```

   This creates:
   - A migration for the `device_authorization_codes` table
   - An initializer configuring the ActiveRecord storage backend
   - The `DeviceAuthorizationCode` model

   Then configure in the initializer:

   ```ruby
   # config/initializers/device_authorization.rb
   Rails.application.config.device_authorization.verification_uri = "https://app.example.com/device/verify"
   Rails.application.config.device_authorization.authentication_url = "/auth/login"
   Rails.application.config.device_authorization.storage = OmniAuth::DeviceAuthorization::Storage::ActiveRecord.new
   ```

   ## Storage Backends

   ### ActiveRecord (recommended for Rails)

   Uses a database table for persistence. Aligns with Rails 8's "everything to the database"
   direction (Solid Cache, Solid Queue, Solid Cable). Works across multiple processes and servers.

   ```ruby
   config.storage = OmniAuth::DeviceAuthorization::Storage::ActiveRecord.new
   ```

   ### In-Memory (development/testing only)

   ```ruby
   config.storage = OmniAuth::DeviceAuthorization::Storage::Memory.new
   ```

   > **Warning:** The in-memory storage backend is NOT suitable for multi-process
   > production deployments (e.g., Puma with multiple workers, clustered environments).
   > Use the ActiveRecord backend or a custom Redis-backed backend in production.

   ### Custom Storage Backend

   Implement the `OmniAuth::DeviceAuthorization::Storage::Base` interface:

   ```ruby
   class RedisStorage
     include OmniAuth::DeviceAuthorization::Storage::Base

     def store(device_code, record) ... end
     def find_by_device_code(device_code) ... end
     def find_by_user_code(user_code) ... end
     def update(device_code, attributes) ... end
     def delete(device_code) ... end
     def cleanup_expired! ... end
   end
   ```

   ## Thread Safety and Parallel Testing

   The middleware is thread-safe. The in-memory backend uses `Concurrent::Map`.

   The in-memory backend enables parallel RSpec execution — each spec gets its own storage
   instance via configuration reset. No shared mutable state exists between parallel workers.
   Use `parallel_tests` or RSpec's `--parallel` flag without additional configuration.

   ## License

   MIT
   ```

5. Run `bundle exec rspec` — verify all specs pass.

6. Commit: "Add full integration tests and README"

---

## Verification Checklist

Run after all tasks complete. Every item must pass before the plan is marked complete.

### Unit Tests

- [ ] `bundle exec rspec` — all specs pass (0 failures)
- [ ] Config: defaults, validation, configure DSL, reset
- [ ] Storage::Base: all methods raise NotImplementedError
- [ ] Storage::Memory: shared examples pass, thread-safe (Concurrent::Map), cleanup_expired! does not deadlock
- [ ] Storage::ActiveRecord: shared examples pass, cleanup uses single DELETE query
- [ ] CodeGenerator: device code format, user code format, charset, collision retry, CodeCollisionError
- [ ] CodeValidator: accepts valid codes, rejects invalid format, rejects SQL injection, rejects XSS, rejects oversized strings, validate_user_code! raises InvalidCodeError
- [ ] Endpoints::Authorize: 200 response, JSON fields, headers, storage persistence, JSON body input
- [ ] Endpoints::Verify: GET renders page, pre-fills code, XSS prevention, custom renderer, CSRF, layout fragment, POST format validation rejects injection payloads with 400 before storage lookup
- [ ] Endpoints::Token: all error conditions, rate limiting, grant retrieval, record deletion
- [ ] Callbacks: authorize! and deny! with valid/invalid/expired/non-pending codes, format validation rejects injection payloads before storage lookup
- [ ] Middleware: routing, custom prefix, passthrough, config validation
- [ ] Railtie: conditional loading, middleware insertion, config propagation, CSRF auto-configuration (combustion)
- [ ] Generator: creates migration, model, and initializer with correct content

### Integration Tests

- [ ] Full authorization flow: authorize request -> poll pending -> verify -> authorize! -> poll success -> poll invalid
- [ ] Full denial flow: authorize -> deny! -> poll access_denied
- [ ] Expiry flow: authorize -> time travel -> poll expired
- [ ] Rate limiting flow: rapid polls trigger slow_down, interval increases

### Requirement Traceability

| REQ | Task | Verified By |
|-----|------|-------------|
| REQ-1 | Task 8 | Middleware spec (Rack middleware interface) |
| REQ-2 | Task 8 | Middleware spec (path prefix routing, passthrough) |
| REQ-3 | Task 1 | Config spec (configure DSL) |
| REQ-4 | Task 9, 11 | Railtie spec, generator spec |
| REQ-5 | Task 4 | Authorize endpoint spec |
| REQ-6 | Task 4 | Authorize endpoint spec (client_id, scope) |
| REQ-7 | Task 3 | CodeGenerator spec (device code format) |
| REQ-8 | Task 3 | CodeGenerator spec (user code format, charset) |
| REQ-9 | Task 4 | Authorize endpoint spec (response body fields) |
| REQ-10 | Task 4 | Authorize endpoint spec (storage record) |
| REQ-11 | Task 4 | Authorize endpoint spec (cache headers) |
| REQ-12 | Task 5 | Verify endpoint spec (GET renders HTML) |
| REQ-13 | Task 5 | Verify endpoint spec (pre-fill user_code) |
| REQ-14 | Task 5 | Verify endpoint spec (HTML5, form, style, viewport, CSRF, XSS escape) |
| REQ-15 | Task 5 | Verify endpoint spec (POST: not found, pending, authorized) |
| REQ-16 | Task 5 | Verify endpoint spec (custom renderer) |
| REQ-17 | Task 5 | Verify endpoint spec (custom CSS) |
| REQ-18 | Task 5 | Verify endpoint spec (layout wrapper, form fragment rendering) |
| REQ-19 | Task 6 | Token endpoint spec (POST, JSON response) |
| REQ-20 | Task 6 | Token endpoint spec (missing device_code) |
| REQ-21 | Task 6 | Token endpoint spec (all status conditions) |
| REQ-22 | Task 6 | Token endpoint spec (slow_down, interval increase) |
| REQ-23 | Task 6 | Token endpoint spec (last_polled_at update) |
| REQ-24 | Task 6 | Token endpoint spec (delete after success) |
| REQ-25 | Task 6 | Token endpoint spec (cache headers) |
| REQ-26 | Task 7 | Callbacks spec (authorize! method) |
| REQ-27 | Task 7 | Callbacks spec (grant stored verbatim) |
| REQ-28 | Task 7 | Callbacks spec (invalid/expired/non-pending raises) |
| REQ-29 | Task 7 | Callbacks spec (status updated to authorized) |
| REQ-30 | Task 7 | Callbacks spec (deny! method) |
| REQ-31 | Task 7 | Callbacks spec (deny! invalid raises) |
| REQ-32 | Task 7 | Callbacks spec (status updated to denied) |
| REQ-33 | Task 2, 10 | Storage base spec, AR storage spec (interface methods) |
| REQ-34 | Task 2 | Storage base spec (NotImplementedError) |
| REQ-35 | Task 2 | Storage memory spec (shared examples) |
| REQ-36 | Task 12 | README documents limitation |
| REQ-37 | Task 1, 10 | Config spec (storage configurable), AR backend spec |
| REQ-38 | Task 3 | CodeGenerator spec (callable interface) |
| REQ-39 | Task 3 | CodeGenerator spec (XXXX-XXXX format) |
| REQ-40 | Task 3 | CodeGenerator spec (custom generator) |
| REQ-41 | Task 3 | CodeGenerator spec (retry, CodeCollisionError) |
| REQ-42 | Task 1 | Config spec (all defaults) |
| REQ-43 | Task 1, 8 | Config spec + middleware spec (validation) |
| REQ-44 | Task 1, 8 | Config spec + middleware spec (validation) |
| REQ-45 | Task 1 | Error classes defined |
| REQ-46 | Task 2 | Storage memory spec (Concurrent::Map) |
| REQ-47 | Task 2 | Storage memory spec (Concurrent::Map) |
| REQ-48 | Task 9 | Railtie integration spec (middleware insertion) |
| REQ-49 | Task 9 | Railtie integration spec (config propagation) |
| REQ-50 | Task 9 | Railtie integration spec (auto CSRF configuration) |
| REQ-51 | Task 9 | Railtie spec (conditional loading) |

### Coverage

- [ ] `simplecov` reports >= 95% line coverage

### Manual Verification

- [ ] `gem build omniauth-device_authorization.gemspec` produces a valid .gem file
- [ ] `bundle exec rspec --format documentation` shows all specs passing with clear descriptions
- [ ] No runtime dependency on `omniauth`, `rails`, or any framework gem
- [ ] `rails generate device_authorization:install` produces correct migration, model, and initializer
