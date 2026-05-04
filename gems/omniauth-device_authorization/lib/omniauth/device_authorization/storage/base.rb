module OmniAuth
  module DeviceAuthorization
    module Storage
      module Base
        def store(_device_code, _record)
          raise NotImplementedError, "#{self.class}#store not implemented"
        end

        def find_by_device_code(_device_code)
          raise NotImplementedError, "#{self.class}#find_by_device_code not implemented"
        end

        def find_by_user_code(_user_code)
          raise NotImplementedError, "#{self.class}#find_by_user_code not implemented"
        end

        def update(_device_code, _attributes)
          raise NotImplementedError, "#{self.class}#update not implemented"
        end

        def delete(_device_code)
          raise NotImplementedError, "#{self.class}#delete not implemented"
        end

        def cleanup_expired!
          raise NotImplementedError, "#{self.class}#cleanup_expired! not implemented"
        end
      end
    end
  end
end
