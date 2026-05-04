require_relative "device_authorization/version"
require_relative "device_authorization/errors"
require_relative "device_authorization/config"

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
