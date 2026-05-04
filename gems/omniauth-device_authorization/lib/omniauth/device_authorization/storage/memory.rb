require "concurrent"

module OmniAuth
  module DeviceAuthorization
    module Storage
      class Memory
        include Base

        def initialize
          @store = Concurrent::Map.new
        end

        def store(device_code, record)
          @store[device_code] = record.dup
        end

        def find_by_device_code(device_code)
          rec = @store[device_code]
          rec&.dup
        end

        def find_by_user_code(user_code)
          @store.each_pair do |_dc, rec|
            return rec.dup if rec["user_code"] == user_code
          end
          nil
        end

        # NOTE: non-atomic read-modify-write; known limitation for high-contention
        # scenarios. Production deployments should use a database-backed backend
        # with row-level locking.
        def update(device_code, attributes)
          rec = @store[device_code]
          return nil unless rec

          @store[device_code] = rec.merge(attributes)
        end

        def delete(device_code)
          @store.delete(device_code)
        end

        def cleanup_expired!
          now = Time.now.utc
          expired_keys = []
          @store.each_pair do |dc, rec|
            expired_keys << dc if rec["expires_at"] && rec["expires_at"] < now
          end
          expired_keys.each { |dc| @store.delete(dc) }
        end
      end
    end
  end
end
