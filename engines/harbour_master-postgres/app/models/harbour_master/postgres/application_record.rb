module HarbourMaster
  module Postgres
    class ApplicationRecord < ActiveRecord::Base
      self.abstract_class = true
    end
  end
end
