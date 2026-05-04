require "spec_helper"

RSpec.describe OmniAuth::DeviceAuthorization::Storage::Base do
  let(:concrete_class) do
    Class.new { include OmniAuth::DeviceAuthorization::Storage::Base }
  end
  subject { concrete_class.new }

  it "raises NotImplementedError on #store" do
    expect { subject.store("code", {}) }.to raise_error(NotImplementedError)
  end

  it "raises NotImplementedError on #find_by_device_code" do
    expect { subject.find_by_device_code("code") }.to raise_error(NotImplementedError)
  end

  it "raises NotImplementedError on #find_by_user_code" do
    expect { subject.find_by_user_code("ABCD-1234") }.to raise_error(NotImplementedError)
  end

  it "raises NotImplementedError on #update" do
    expect { subject.update("code", {}) }.to raise_error(NotImplementedError)
  end

  it "raises NotImplementedError on #delete" do
    expect { subject.delete("code") }.to raise_error(NotImplementedError)
  end

  it "raises NotImplementedError on #cleanup_expired!" do
    expect { subject.cleanup_expired! }.to raise_error(NotImplementedError)
  end
end
