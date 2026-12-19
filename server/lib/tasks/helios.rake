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

  desc "Look up the Slack name of each account that has none yet, as signing in does. Deleted accounts are left as they are"
  task slack_names: :environment do
    Schema.migrate!
    rows = DB.all("SELECT id, slack_id FROM users WHERE slack_name IS NULL AND deleted_at IS NULL AND slack_id != ''")
    found = rows.count do |r|
      name = Avatar.find(r[:slack_id])[:name]
      DB.run("UPDATE users SET slack_name = ? WHERE id = ? AND slack_name IS NULL", name, r[:id]) if name
      name
    end
    puts "Found #{found} of #{rows.length} Slack names."
  end

  desc "Move old Amp turns' input to cached tokens (AmpCachedBackfill). USER_ID=id BEFORE=iso-time moves that person's turns that counted cache writes as in. DRY_RUN=1 only counts them"
  task amp_cached_backfill: :environment do
    writes = nil
    if ENV["USER_ID"] || ENV["BEFORE"]
      before = Helios.parse_time(ENV["BEFORE"].to_s) or abort "BEFORE must be an ISO time, such as 2026-12-09T20:36:08Z"
      writes = [Integer(ENV["USER_ID"].to_s), before]
    end
    AmpCachedBackfill.run(dry_run: ENV["DRY_RUN"] == "1", log: ->(s) { puts s }, writes: writes)
  end
end
