RSpec.shared_examples "a device authorization storage backend" do
  let(:device_code) { "a" * 40 }
  let(:record) do
    {
      "device_code" => device_code,
      "user_code"   => "ABCD-1234",
      "status"      => "pending",
      "created_at"  => Time.now.utc,
      "expires_at"  => Time.now.utc + 900
    }
  end
  let(:expired_record) do
    {
      "device_code" => "b" * 40,
      "user_code"   => "EFGH-5678",
      "status"      => "pending",
      "created_at"  => Time.now.utc - 1000,
      "expires_at"  => Time.now.utc - 100
    }
  end

  describe "#store and #find_by_device_code" do
    it "stores and retrieves a record" do
      subject.store(device_code, record)
      expect(subject.find_by_device_code(device_code)).to include("user_code" => "ABCD-1234")
    end

    it "returns nil for unknown device code" do
      expect(subject.find_by_device_code("unknown")).to be_nil
    end
  end

  describe "#find_by_user_code" do
    it "retrieves a record by user code" do
      subject.store(device_code, record)
      expect(subject.find_by_user_code("ABCD-1234")).to include("device_code" => device_code)
    end

    it "returns nil for unknown user code" do
      expect(subject.find_by_user_code("XXXX-9999")).to be_nil
    end
  end

  describe "#update" do
    it "merges attributes into an existing record" do
      subject.store(device_code, record)
      subject.update(device_code, "status" => "authorized")
      expect(subject.find_by_device_code(device_code)["status"]).to eq("authorized")
    end

    it "returns nil for unknown device code" do
      expect(subject.update("unknown", "status" => "authorized")).to be_nil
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
    it "removes expired records" do
      subject.store(device_code, record)
      subject.store(expired_record["device_code"], expired_record)
      subject.cleanup_expired!
      expect(subject.find_by_device_code(expired_record["device_code"])).to be_nil
    end

    it "keeps non-expired records" do
      subject.store(device_code, record)
      subject.store(expired_record["device_code"], expired_record)
      subject.cleanup_expired!
      expect(subject.find_by_device_code(device_code)).not_to be_nil
    end
  end
end
