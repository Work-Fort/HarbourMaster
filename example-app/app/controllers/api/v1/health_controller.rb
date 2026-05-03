module Api
  module V1
    class HealthController < BaseController
      def show
        render json: {
          status: "ok",
          timestamp: Time.current.iso8601,
          version: Rails.application.config.version
        }
      end
    end
  end
end
