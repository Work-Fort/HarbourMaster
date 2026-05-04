require "securerandom"

module OmniAuth
  module DeviceAuthorization
    class CodeGenerator
      CHARSET = "ABCDEFGHJKMNPQRSTVWXYZ23456789"

      def initialize(storage:, user_code_generator: nil)
        @storage            = storage
        @user_code_generator = user_code_generator
      end

      def generate_device_code
        SecureRandom.hex(20)
      end

      def generate_user_code
        generator = @user_code_generator || method(:default_user_code)
        10.times do
          candidate = generator.call
          existing  = @storage.find_by_user_code(candidate)
          if existing.nil? || expired?(existing)
            return candidate
          end
        end
        raise CodeCollisionError, "Failed to generate a unique user code after 10 attempts"
      end

      private

      def default_user_code
        part = -> { Array.new(4) { CHARSET[SecureRandom.random_number(CHARSET.length)] }.join }
        "#{part.call}-#{part.call}"
      end

      def expired?(record)
        record["expires_at"] && record["expires_at"] < Time.now.utc
      end
    end
  end
end
