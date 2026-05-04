require "spec_helper"

RSpec.describe OmniAuth::DeviceAuthorization::CodeValidator do
  describe ".valid_user_code?" do
    valid_codes = %w[ABCD-2345 HHJK-2345 ABCD-EFGH ZZZZ-9999 RSTV-WX23]

    valid_codes.each do |code|
      it "accepts #{code}" do
        expect(described_class.valid_user_code?(code)).to be(true)
      end
    end

    it "rejects nil" do
      expect(described_class.valid_user_code?(nil)).to be(false)
    end

    it "rejects empty string" do
      expect(described_class.valid_user_code?("")).to be(false)
    end

    it "rejects wrong length (too short)" do
      expect(described_class.valid_user_code?("ABC-1234")).to be(false)
    end

    it "rejects wrong length (too long)" do
      expect(described_class.valid_user_code?("ABCDE-12345")).to be(false)
    end

    it "rejects lowercase" do
      expect(described_class.valid_user_code?("abcd-1234")).to be(false)
    end

    it "rejects hyphen in wrong position" do
      expect(described_class.valid_user_code?("ABCDE1234")).to be(false)
    end

    it "rejects leading whitespace" do
      expect(described_class.valid_user_code?(" ABCD-1234")).to be(false)
    end

    it "rejects trailing whitespace" do
      expect(described_class.valid_user_code?("ABCD-1234 ")).to be(false)
    end

    it "rejects ambiguous character O" do
      expect(described_class.valid_user_code?("ABCO-1234")).to be(false)
    end

    it "rejects ambiguous character 0" do
      expect(described_class.valid_user_code?("ABC0-1234")).to be(false)
    end

    it "rejects ambiguous character I" do
      expect(described_class.valid_user_code?("ABCI-1234")).to be(false)
    end

    it "rejects ambiguous character 1" do
      expect(described_class.valid_user_code?("ABC1-1234")).to be(false)
    end

    it "rejects ambiguous character L" do
      expect(described_class.valid_user_code?("ABCL-1234")).to be(false)
    end

    it "rejects ambiguous character U" do
      expect(described_class.valid_user_code?("ABCU-1234")).to be(false)
    end

    it "rejects special characters" do
      expect(described_class.valid_user_code?("AB!D-1234")).to be(false)
    end

    it "rejects injection input: SQL injection" do
      expect(described_class.valid_user_code?("' OR 1=1 --")).to be(false)
    end

    it "rejects injection input: XSS" do
      expect(described_class.valid_user_code?("<script>alert(1)</script>")).to be(false)
    end

    it "rejects injection input: javascript scheme" do
      expect(described_class.valid_user_code?("javascript:alert(1)")).to be(false)
    end

    it "rejects injection input: SQL quote bypass" do
      expect(described_class.valid_user_code?("\" or '1'='1")).to be(false)
    end

    it "rejects injection input: null byte prefix" do
      expect(described_class.valid_user_code?("%00ABCD-1234")).to be(false)
    end

    it "rejects multi-megabyte strings" do
      expect(described_class.valid_user_code?("A" * 1_000_000)).to be(false)
    end

    it "rejects non-String input" do
      expect(described_class.valid_user_code?(12_345)).to be(false)
    end
  end

  describe ".validate_user_code!" do
    it "does not raise for a valid code" do
      expect { described_class.validate_user_code!("ABCD-2345") }.not_to raise_error
    end

    it "raises InvalidCodeError for an invalid code" do
      expect { described_class.validate_user_code!("INVALID") }
        .to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError)
    end

    it "raises InvalidCodeError with exactly 'Invalid user code format'" do
      expect { described_class.validate_user_code!("INVALID") }
        .to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError, "Invalid user code format")
    end

    it "does not echo user input in error messages" do
      payload = "<script>alert(1)</script>"
      expect { described_class.validate_user_code!(payload) }
        .to raise_error(OmniAuth::DeviceAuthorization::InvalidCodeError) { |e|
          expect(e.message).to eq("Invalid user code format")
          expect(e.message).not_to include("script")
          expect(e.message).not_to include("<")
          expect(e.message).not_to include(payload)
        }
    end
  end
end
