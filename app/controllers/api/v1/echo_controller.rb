module Api
  module V1
    class EchoController < BaseController
      def create
        render json: {
          received: params.except(:controller, :action).to_unsafe_h,
          timestamp: Time.current.iso8601
        }
      end
    end
  end
end
