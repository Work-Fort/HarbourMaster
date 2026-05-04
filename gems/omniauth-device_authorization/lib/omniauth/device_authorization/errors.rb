module OmniAuth
  module DeviceAuthorization
    class Error < StandardError; end
    class ConfigurationError < Error; end
    class InvalidCodeError < Error; end
    class CodeCollisionError < Error; end
  end
end
