require "spec_helper"

RSpec.describe OmniAuth::DeviceAuthorization::Config do
  subject(:config) { described_class.new }

  describe "defaults (REQ-42)" do
    it { expect(config.path_prefix).to eq("/device") }
    it { expect(config.expires_in).to eq(900) }
    it { expect(config.interval).to eq(5) }
    it { expect(config.include_verification_uri_complete).to be(true) }
    it { expect(config.render_verification_page).to be_nil }
    it { expect(config.verification_page_css).to be_nil }
    it { expect(config.layout).to be_nil }
    it { expect(config.csrf_token_generator).to be_nil }
    it { expect(config.csrf_token_validator).to be_nil }
    it { expect(config.verification_uri).to be_nil }
    it { expect(config.authentication_url).to be_nil }

    # user_code_generator defaults to nil at the Config layer.
    # Task 3's CodeGenerator interprets nil as "use the built-in default generator".
    it "has user_code_generator defaulting to nil at the Config layer" do
      expect(config.user_code_generator).to be_nil
    end
  end

  describe "default storage (REQ-37, REQ-42)" do
    it "returns a Storage::Memory instance by default" do
      expect(config.storage).to be_a(OmniAuth::DeviceAuthorization::Storage::Memory)
    end

    it "lazy-initializes storage on each fresh Config" do
      expect(described_class.new.storage).to be_a(OmniAuth::DeviceAuthorization::Storage::Memory)
    end

    it "returns assigned backend when storage is explicitly set (REQ-37)" do
      backend = double(:backend)
      config.storage = backend
      expect(config.storage).to equal(backend)
    end
  end

  describe "global configuration (REQ-3)" do
    it "yields the live config object" do
      OmniAuth::DeviceAuthorization.configure do |c|
        c.verification_uri = "https://example.com/verify"
      end
      expect(OmniAuth::DeviceAuthorization.configuration.verification_uri)
        .to eq("https://example.com/verify")
    end
  end

  describe "reset_configuration!" do
    it "returns a fresh mutable Config with default storage" do
      OmniAuth::DeviceAuthorization.configure do |c|
        c.verification_uri = "https://example.com/verify"
      end
      OmniAuth::DeviceAuthorization.reset_configuration!
      fresh = OmniAuth::DeviceAuthorization.configuration
      expect(fresh.verification_uri).to be_nil
      expect(fresh.storage).to be_a(OmniAuth::DeviceAuthorization::Storage::Memory)
    end
  end

  describe "#validate! (REQ-43, REQ-44)" do
    it "raises ConfigurationError when verification_uri is missing (REQ-43)" do
      config.authentication_url = "https://example.com/auth"
      expect { config.validate! }
        .to raise_error(OmniAuth::DeviceAuthorization::ConfigurationError, /verification_uri/)
    end

    it "raises ConfigurationError when authentication_url is missing (REQ-44)" do
      config.verification_uri = "https://example.com/verify"
      expect { config.validate! }
        .to raise_error(OmniAuth::DeviceAuthorization::ConfigurationError, /authentication_url/)
    end

    context "when both required URIs are set" do
      before do
        config.verification_uri   = "https://example.com/verify"
        config.authentication_url = "https://example.com/auth"
      end

      it "does not raise" do
        expect { config.validate! }.not_to raise_error
      end

      it "freezes the config after validate!" do
        config.validate!
        expect(config).to be_frozen
      end

      it "raises FrozenError on string attribute mutation after validate!" do
        config.validate!
        expect { config.path_prefix << "x" }.to raise_error(FrozenError)
      end
    end
  end
end
