# When the site runs as a server, it brings its database up to date and then,
# once a minute, writes out each account's records that are due, and once an
# hour asks GitHub about claimed commits. On Cloudflare, the Worker's cron
# asks for both instead (POST /internal/tick), since the container may sleep.
Rails.application.config.after_initialize do
  next if Rails.env.test? || defined?(Rails::Console) || File.basename($PROGRAM_NAME) == "rake"
  next unless defined?(Puma) || ENV["HELIOS_TICK"] == "1"
  Schema.migrate! unless Bridge.enabled?
  next if Bridge.enabled?
  Thread.new do
    last_git = 0
    loop do
      sleep 60
      begin
        Rails.application.executor.wrap do
          Hub.flush_due
          if Helios.now_ms - last_git >= 3_600_000
            last_git = Helios.now_ms
            Git.check
            Avatar.fill_names(Avatar::FILL_PER_HOUR)
          end
        end
      rescue => e
        Rails.logger.error(JSON.generate(message: "background work failed", error: e.message))
      end
    end
  end
end
