require "spec_helper"
require "support/shared_examples/no_cache_endpoint"

RSpec.describe OmniAuth::DeviceAuthorization::Endpoints::Authorize do
  include Rack::Test::Methods

  let(:config) do
    OmniAuth::DeviceAuthorization::Config.new.tap do |c|
      c.verification_uri   = "https://example.com/device/verify"
      c.authentication_url = "https://example.com/auth"
    end
  end
  let(:downstream) { ->(_env) { [404, {}, ["Not Found"]] } }
  let(:app) do
    OmniAuth::DeviceAuthorization::Middleware.new(downstream)
  end

  before do
    OmniAuth::DeviceAuthorization.configure do |c|
      c.verification_uri   = "https://example.com/device/verify"
      c.authentication_url = "https://example.com/auth"
    end
  end

  describe "POST /device/authorize (REQ-5, REQ-9)" do
    before { post "/device/authorize" }

    it "returns 200" do
      expect(last_response.status).to eq(200)
    end

    it "sets Content-Type to application/json" do
      expect(last_response.content_type).to include("application/json")
    end

    it_behaves_like "a no-cache endpoint"

    it "returns a device_code as 40-char lowercase hex (REQ-7)" do
      body = JSON.parse(last_response.body)
      expect(body["device_code"]).to match(/\A[a-f0-9]{40}\z/)
    end

    it "returns a user_code in XXXX-XXXX restricted charset format (REQ-8)" do
      body = JSON.parse(last_response.body)
      expect(body["user_code"]).to match(/\A[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}-[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}\z/)
    end

    it "returns verification_uri (REQ-9)" do
      body = JSON.parse(last_response.body)
      expect(body["verification_uri"]).to eq("https://example.com/device/verify")
    end

    it "includes verification_uri_complete by default (REQ-9)" do
      body = JSON.parse(last_response.body)
      user_code = body["user_code"]
      expect(body["verification_uri_complete"]).to eq(
        "https://example.com/device/verify?user_code=#{user_code}"
      )
    end

    it "returns expires_in (REQ-9)" do
      body = JSON.parse(last_response.body)
      expect(body["expires_in"]).to eq(900)
    end

    it "returns interval (REQ-9)" do
      body = JSON.parse(last_response.body)
      expect(body["interval"]).to eq(5)
    end
  end

  describe "verification_uri_complete omission" do
    before do
      OmniAuth::DeviceAuthorization.configure do |c|
        c.verification_uri               = "https://example.com/device/verify"
        c.authentication_url             = "https://example.com/auth"
        c.include_verification_uri_complete = false
      end
      post "/device/authorize"
    end

    it "omits verification_uri_complete when disabled" do
      body = JSON.parse(last_response.body)
      expect(body).not_to have_key("verification_uri_complete")
    end
  end

  describe "JSON body parsing (REQ-6)" do
    before do
      post "/device/authorize",
           JSON.generate("client_id" => "hm-cli", "scope" => "read"),
           "CONTENT_TYPE" => "application/json"
    end

    it "stores client_id from JSON body" do
      body    = JSON.parse(last_response.body)
      storage = OmniAuth::DeviceAuthorization.configuration.storage
      record  = storage.find_by_device_code(body["device_code"])
      expect(record["client_id"]).to eq("hm-cli")
    end

    it "stores scope from JSON body" do
      body    = JSON.parse(last_response.body)
      storage = OmniAuth::DeviceAuthorization.configuration.storage
      record  = storage.find_by_device_code(body["device_code"])
      expect(record["scope"]).to eq("read")
    end
  end

  describe "form-encoded body parsing (REQ-6)" do
    before do
      post "/device/authorize", "client_id=hm-cli&scope=write"
    end

    it "stores client_id from form body" do
      body    = JSON.parse(last_response.body)
      storage = OmniAuth::DeviceAuthorization.configuration.storage
      record  = storage.find_by_device_code(body["device_code"])
      expect(record["client_id"]).to eq("hm-cli")
    end
  end

  describe "stored record (REQ-10)" do
    before { post "/device/authorize" }

    let(:stored_record) do
      body    = JSON.parse(last_response.body)
      storage = OmniAuth::DeviceAuthorization.configuration.storage
      storage.find_by_device_code(body["device_code"])
    end

    it "has status pending" do
      expect(stored_record["status"]).to eq("pending")
    end

    it "has matching user_code" do
      body = JSON.parse(last_response.body)
      expect(stored_record["user_code"]).to eq(body["user_code"])
    end

    it "has created_at" do
      expect(stored_record["created_at"]).not_to be_nil
    end

    it "has expires_at = created_at + expires_in" do
      expect(stored_record["expires_at"]).to be_within(2).of(
        stored_record["created_at"] + 900
      )
    end

    it "initialises last_polled_at to created_at (design.md Delta 3)" do
      expect(stored_record["last_polled_at"]).to eq(stored_record["created_at"])
    end

    it "stores nil client_id when not provided" do
      expect(stored_record["client_id"]).to be_nil
    end
  end

  describe "configured-backend integration (REQ-37)" do
    let(:fresh_storage) { OmniAuth::DeviceAuthorization::Storage::Memory.new }

    before do
      OmniAuth::DeviceAuthorization.configure do |c|
        c.verification_uri   = "https://example.com/device/verify"
        c.authentication_url = "https://example.com/auth"
        c.storage            = fresh_storage
      end
      post "/device/authorize"
    end

    it "stores the record in the configured backend" do
      body   = JSON.parse(last_response.body)
      record = fresh_storage.find_by_device_code(body["device_code"])
      expect(record).not_to be_nil
      expect(record["status"]).to eq("pending")
      expect(record["user_code"]).to eq(body["user_code"])
    end
  end

  describe "pass-through routing (REQ-2)" do
    it "passes non-prefixed paths through to the downstream app" do
      get "/api/health"
      expect(last_response.status).to eq(404)
      expect(last_response.body).to eq("Not Found")
    end
  end

  describe "custom path_prefix (REQ-2)" do
    let(:app) do
      OmniAuth::DeviceAuthorization.configure do |c|
        c.verification_uri   = "https://example.com/device/verify"
        c.authentication_url = "https://example.com/auth"
        c.path_prefix        = "/oauth/device"
      end
      OmniAuth::DeviceAuthorization::Middleware.new(downstream)
    end

    it "routes the configured prefix to the gem" do
      post "/oauth/device/authorize"
      expect(last_response.status).to eq(200)
      expect(JSON.parse(last_response.body)).to include("device_code", "user_code")
    end

    it "passes the default prefix through when a custom prefix is set" do
      post "/device/authorize"
      expect(last_response.status).to eq(404)
    end
  end
end
