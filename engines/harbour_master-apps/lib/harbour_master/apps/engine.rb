module HarbourMaster
  module Apps
    class Engine < ::Rails::Engine
      isolate_namespace HarbourMaster::Apps

      config.autoload_paths << root.join("app/domain")
      config.autoload_paths << root.join("app/adapters")
    end
  end
end
