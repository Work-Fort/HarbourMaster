require "spec_helper"

RSpec.describe OmniAuth::DeviceAuthorization::CodeGenerator do
  let(:storage) { OmniAuth::DeviceAuthorization::Storage::Memory.new }
  subject(:generator) { described_class.new(storage: storage) }

  describe "#generate_device_code (REQ-7)" do
    it "returns a 40-character lowercase hexadecimal string" do
      code = generator.generate_device_code
      expect(code).to match(/\A[a-f0-9]{40}\z/)
    end

    it "returns unique values on successive calls" do
      codes = Array.new(10) { generator.generate_device_code }
      expect(codes.uniq.size).to eq(10)
    end
  end

  describe "#generate_user_code (REQ-8, REQ-39)" do
    it "returns a string in XXXX-XXXX format" do
      code = generator.generate_user_code
      expect(code).to match(/\A[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}-[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}\z/)
    end

    it "does not include ambiguous characters (0, O, 1, I, L, U)" do
      100.times do
        code = generator.generate_user_code
        expect(code).not_to match(/[01OILU]/)
      end
    end
  end

  describe "collision detection (REQ-41)" do
    it "retries when the generated user code collides with a pending record" do
      now = Time.now.utc
      storage.store("dc1", {
        "device_code" => "dc1",
        "user_code"   => "ABCD-1234",
        "status"      => "pending",
        "created_at"  => now,
        "expires_at"  => now + 900
      })

      call_count = 0
      collision_then_unique = lambda do
        call_count += 1
        call_count == 1 ? "ABCD-1234" : "EFGH-5678"
      end

      gen = described_class.new(storage: storage, user_code_generator: collision_then_unique)
      result = gen.generate_user_code
      expect(result).to eq("EFGH-5678")
      expect(call_count).to eq(2)
    end

    it "raises CodeCollisionError after 10 failed attempts (REQ-41)" do
      now = Time.now.utc
      storage.store("dc1", {
        "device_code" => "dc1",
        "user_code"   => "AAAA-1111",
        "status"      => "pending",
        "created_at"  => now,
        "expires_at"  => now + 900
      })

      always_collide = -> { "AAAA-1111" }
      gen = described_class.new(storage: storage, user_code_generator: always_collide)
      expect { gen.generate_user_code }
        .to raise_error(OmniAuth::DeviceAuthorization::CodeCollisionError)
    end

    it "does not consider expired codes as collisions" do
      now = Time.now.utc
      storage.store("dc1", {
        "device_code" => "dc1",
        "user_code"   => "AAAA-1111",
        "status"      => "pending",
        "created_at"  => now - 1000,
        "expires_at"  => now - 100
      })

      always_expired_code = -> { "AAAA-1111" }
      gen = described_class.new(storage: storage, user_code_generator: always_expired_code)
      expect { gen.generate_user_code }.not_to raise_error
    end
  end

  describe "custom generator callable (REQ-38, REQ-40)" do
    it "uses the custom generator when provided" do
      custom_gen = -> { "ZZZZ-9999" }
      gen = described_class.new(storage: storage, user_code_generator: custom_gen)
      expect(gen.generate_user_code).to eq("ZZZZ-9999")
    end

    it "falls back to built-in XXXX-XXXX generator when user_code_generator is nil" do
      gen = described_class.new(storage: storage, user_code_generator: nil)
      code = gen.generate_user_code
      expect(code).to match(/\A[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}-[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}\z/)
    end
  end
end
