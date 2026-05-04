require_relative "errors"
require_relative "storage/base"
require_relative "storage/memory"

module OmniAuth
  module DeviceAuthorization
    class Config
      attr_accessor :path_prefix,
                    :expires_in,
                    :interval,
                    :verification_uri,
                    :include_verification_uri_complete,
                    :authentication_url,
                    :user_code_generator,
                    :render_verification_page,
                    :verification_page_css,
                    :layout,
                    :csrf_token_generator,
                    :csrf_token_validator

      def initialize
        @path_prefix                      = "/device"
        @expires_in                       = 900
        @interval                         = 5
        @verification_uri                 = nil
        @include_verification_uri_complete = true
        @authentication_url               = nil
        @user_code_generator              = nil
        @render_verification_page         = nil
        @verification_page_css            = nil
        @layout                           = nil
        @csrf_token_generator             = nil
        @csrf_token_validator             = nil
      end

      def storage
        @storage ||= Storage::Memory.new
      end

      def storage=(backend)
        @storage = backend
      end

      def validate!
        raise ConfigurationError, "verification_uri is required" unless @verification_uri
        raise ConfigurationError, "authentication_url is required" unless @authentication_url

        storage # ensure lazy @storage is initialized before freeze
        freeze
      end

      def freeze
        [@path_prefix, @verification_uri, @authentication_url, @verification_page_css].each do |s|
          s.freeze if s.is_a?(String)
        end
        super
      end
    end
  end
end
