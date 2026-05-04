module HarbourMaster
  module Traefik
    class Engine < ::Rails::Engine
      isolate_namespace HarbourMaster::Traefik

      config.autoload_paths << root.join("app/domain")
      config.autoload_paths << root.join("app/adapters")
    end
  end
end
