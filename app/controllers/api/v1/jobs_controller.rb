module Api
  module V1
    class JobsController < BaseController
      def create
        DataCleanupJob.perform_later
        render json: { status: "enqueued", job: "DataCleanupJob" }, status: :accepted
      end
    end
  end
end
