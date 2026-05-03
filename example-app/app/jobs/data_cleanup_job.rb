class DataCleanupJob < ApplicationJob
  queue_as :default

  def perform
    Rails.logger.info "[DataCleanupJob] Running cleanup at #{Time.current}"
    ActiveStorage::Blob.unattached.where("active_storage_blobs.created_at < ?", 2.days.ago).find_each(&:purge_later)
    Rails.logger.info "[DataCleanupJob] Cleanup complete"
  end
end
