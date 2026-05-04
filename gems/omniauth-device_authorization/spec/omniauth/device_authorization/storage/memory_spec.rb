require "spec_helper"
require "support/shared_examples/storage_backend"

RSpec.describe OmniAuth::DeviceAuthorization::Storage::Memory do
  subject { described_class.new }

  it_behaves_like "a device authorization storage backend"

  describe "implementation details" do
    it "uses a Concurrent::Map internally (REQ-47)" do
      store = subject.instance_variable_get(:@store)
      expect(store).to be_a(Concurrent::Map)
    end

    it "cleanup_expired! uses collect-then-delete pattern (no in-place mutation)" do
      now = Time.now.utc
      subject.store("dc1", {
        "user_code" => "AAAA-1111", "status" => "pending",
        "created_at" => now - 1000, "expires_at" => now - 100
      })
      subject.store("dc2", {
        "user_code" => "BBBB-2222", "status" => "pending",
        "created_at" => now - 100, "expires_at" => now + 800
      })
      expect { subject.cleanup_expired! }.not_to raise_error
      expect(subject.find_by_device_code("dc1")).to be_nil
      expect(subject.find_by_device_code("dc2")).not_to be_nil
    end

    it "store returns a dup so mutations to returned value don't affect stored record" do
      record = { "user_code" => "ABCD-1234", "status" => "pending" }
      subject.store("dc1", record)
      retrieved = subject.find_by_device_code("dc1")
      retrieved["status"] = "mutated"
      expect(subject.find_by_device_code("dc1")["status"]).to eq("pending")
    end
  end
end
