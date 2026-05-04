module HarbourMaster
  module Traefik
    class ApplicationRecord < ActiveRecord::Base
      self.abstract_class = true
    end
  end
end
