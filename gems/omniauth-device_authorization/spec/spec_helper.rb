require "simplecov"
SimpleCov.start do
  minimum_coverage 95
end

require "omniauth/device_authorization"
require "rack/test"
require "timecop"
require "json"

RSpec.configure do |config|
  config.after(:each) do
    OmniAuth::DeviceAuthorization.reset_configuration!
    Timecop.return
  end

  config.expect_with :rspec do |expectations|
    expectations.include_chain_clauses_in_custom_matcher_descriptions = true
  end

  config.mock_with :rspec do |mocks|
    mocks.verify_partial_doubles = true
  end

  config.shared_context_metadata_behavior = :apply_to_host_groups
end
