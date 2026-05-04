require_relative "lib/omniauth/device_authorization/version"

Gem::Specification.new do |spec|
  spec.name          = "omniauth-device_authorization"
  spec.version       = OmniAuth::DeviceAuthorization::VERSION
  spec.authors       = ["HarbourMaster"]
  spec.email         = []
  spec.summary       = "RFC 8628 OAuth 2.0 Device Authorization Grant as Rack middleware"
  spec.description   = "Pure Rack middleware implementing the OAuth 2.0 Device Authorization Grant (RFC 8628)."
  spec.homepage      = ""
  spec.license       = "MIT"

  spec.required_ruby_version = ">= 3.3"

  spec.files         = Dir["lib/**/*", "LICENSE.txt", "README.md"]
  spec.require_paths = ["lib"]

  spec.add_dependency "rack", ">= 2.2", "< 4.0"
  spec.add_dependency "concurrent-ruby", "~> 1.3"
  spec.add_dependency "json", ">= 2.0"

  spec.add_development_dependency "rspec", "~> 3.13"
  spec.add_development_dependency "rack-test", "~> 2.2"
  spec.add_development_dependency "timecop", "~> 0.9"
  spec.add_development_dependency "simplecov", "~> 0.22"
  spec.add_development_dependency "rubocop", "~> 1.86"
  spec.add_development_dependency "rubocop-rspec", "~> 3.9"
end
