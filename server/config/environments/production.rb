Rails.application.configure do
  config.enable_reloading = false
  config.eager_load = true
  config.consider_all_requests_local = false
  config.log_tags = [:request_id]
  config.logger = ActiveSupport::TaggedLogging.logger(STDOUT)
  config.log_level = ENV.fetch("RAILS_LOG_LEVEL", "info")
  config.active_support.report_deprecations = false
  # SECRET_KEY_BASE is unused: sessions are signed with SESSION_SECRET.
  config.secret_key_base = ENV["SECRET_KEY_BASE"].presence || ENV["SESSION_SECRET"].presence || "unset"
end
