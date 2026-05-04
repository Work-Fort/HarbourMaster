require_relative "device_authorization/version"
require_relative "device_authorization/errors"
require_relative "device_authorization/config"
require_relative "device_authorization/code_generator"
require_relative "device_authorization/code_validator"
require_relative "device_authorization/endpoints/authorize"
require_relative "device_authorization/middleware"

module OmniAuth
  module DeviceAuthorization
    class << self
      def configuration
        @configuration ||= Config.new
      end

      def configure
        yield configuration
      end

      def reset_configuration!
        @configuration = Config.new
      end
    end
  end
end
