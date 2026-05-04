require "json"

module OmniAuth
  module DeviceAuthorization
    module Endpoints
      class Authorize
        def initialize(config)
          @config    = config
          @generator = CodeGenerator.new(
            storage:             config.storage,
            user_code_generator: config.user_code_generator
          )
        end

        def call(env)
          params = parse_params(env)
          now    = Time.now.utc

          device_code = @generator.generate_device_code
          user_code   = @generator.generate_user_code

          record = {
            "device_code"    => device_code,
            "user_code"      => user_code,
            "client_id"      => params["client_id"],
            "scope"          => params["scope"],
            "status"         => "pending",
            "created_at"     => now,
            "expires_at"     => now + @config.expires_in,
            "interval"       => @config.interval,
            "last_polled_at" => now
          }
          @config.storage.store(device_code, record)

          body = {
            "device_code"    => device_code,
            "user_code"      => user_code,
            "verification_uri" => @config.verification_uri,
            "expires_in"     => @config.expires_in,
            "interval"       => @config.interval
          }
          if @config.include_verification_uri_complete
            body["verification_uri_complete"] = "#{@config.verification_uri}?user_code=#{user_code}"
          end

          headers = {
            "Content-Type"  => "application/json",
            "Cache-Control" => "no-store",
            "Pragma"        => "no-cache"
          }
          [200, headers, [JSON.generate(body)]]
        rescue CodeCollisionError => e
          err_body = JSON.generate("error" => "server_error", "error_description" => e.message)
          [500, { "Content-Type" => "application/json" }, [err_body]]
        end

        private

        def parse_params(env)
          req = Rack::Request.new(env)
          content_type = env["CONTENT_TYPE"].to_s
          if content_type.include?("application/json")
            body = req.body.read
            body.empty? ? {} : JSON.parse(body)
          else
            req.params
          end
        end
      end
    end
  end
end
