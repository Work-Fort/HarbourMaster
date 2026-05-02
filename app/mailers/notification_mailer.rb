class NotificationMailer < ApplicationMailer
  def welcome(email)
    @email = email
    mail to: email, subject: "Welcome to Docker Deployment"
  end
end
