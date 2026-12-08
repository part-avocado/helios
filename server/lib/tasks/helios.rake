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
end
