Rails.application.routes.draw do
  get "up" => "rails/health#show", as: :rails_health_check

  root "home#index"

  namespace :api do
    namespace :v1 do
      get  "health",       to: "health#show"
      post "echo",         to: "echo#create"
      post "job",          to: "jobs#create"
      post "notification", to: "notifications#create"
    end
  end
end
