module Api
  module V1
    class NotificationsController < BaseController
      def create
        email = params.require(:email)
        NotificationMailer.welcome(email).deliver_later
        render json: { status: "enqueued", email: email }, status: :accepted
      end
    end
  end
end
