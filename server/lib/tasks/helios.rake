namespace :helios do
  desc "Apply the SQL migrations in db/migrations to the database"
  task migrate: :environment do
    Schema.migrate!
  end

  desc "Write every account's records out now, as the minute's work would"
  task flush: :environment do
    Schema.migrate!
    Hub.flush_all
  end

  desc "Move old Amp turns' input to cached tokens (AmpCachedBackfill). DRY_RUN=1 only counts them"
  task amp_cached_backfill: :environment do
    AmpCachedBackfill.run(dry_run: ENV["DRY_RUN"] == "1", log: ->(s) { puts s })
  end
end
