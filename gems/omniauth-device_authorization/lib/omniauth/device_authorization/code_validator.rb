module OmniAuth
  module DeviceAuthorization
    module CodeValidator
      VALID_USER_CODE_PATTERN = /\A[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}-[ABCDEFGHJKMNPQRSTVWXYZ23456789]{4}\z/

      def self.valid_user_code?(code)
        return false unless code.is_a?(String)
        return false if code.length > 9

        VALID_USER_CODE_PATTERN.match?(code)
      end

      def self.validate_user_code!(code)
        return if valid_user_code?(code)

        raise InvalidCodeError, "Invalid user code format"
      end
    end
  end
end
