require "test_helper"

class NotificationMailerTest < ActionMailer::TestCase
  test "welcome" do
    mail = NotificationMailer.welcome("user@example.com")
    assert_equal "Welcome to Docker Deployment", mail.subject
    assert_equal [ "user@example.com" ], mail.to
    assert_equal [ "from@example.com" ], mail.from
    assert_match "user@example.com", mail.body.encoded
  end
end
