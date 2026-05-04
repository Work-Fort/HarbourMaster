require_relative "endpoints/authorize"

module OmniAuth
  module DeviceAuthorization
    class Middleware
      def initialize(app)
        @app        = app
        @config     = OmniAuth::DeviceAuthorization.configuration
        @config.validate!
        @authorize  = Endpoints::Authorize.new(@config)
      end

      def call(env)
        req    = Rack::Request.new(env)
        prefix = @config.path_prefix

        if req.post? && req.path == "#{prefix}/authorize"
          @authorize.call(env)
        else
          @app.call(env)
        end
      end
    end
  end
end
