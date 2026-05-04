module HarbourMaster
  module Postgres
    class Engine < ::Rails::Engine
      isolate_namespace HarbourMaster::Postgres

      config.autoload_paths << root.join("app/domain")
      config.autoload_paths << root.join("app/adapters")
    end
  end
end
