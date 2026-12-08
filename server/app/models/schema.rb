# Schema applies the SQL migrations in db/migrations, in order, each once, and
# notes them in d1_migrations as `wrangler d1 migrations apply` does. On
# Cloudflare, wrangler applies the same files to D1 when the Worker deploys,
# so either way the database has the same tables.
module Schema
  DIR = Rails.root.join("db/migrations")

  module_function

  def migrate!
    DB.run("CREATE TABLE IF NOT EXISTS d1_migrations (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT UNIQUE, applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL)")
    done = DB.all("SELECT name FROM d1_migrations").map { |r| r[:name] }
    Dir.children(DIR).select { |f| f.end_with?(".sql") }.sort.each do |file|
      next if done.include?(file)
      sql = DIR.join(file).read
      if DB.backend.is_a?(DB::Local)
        DB.backend.synchronize do
          db = DB.backend.db
          db.transaction
          db.execute_batch(sql)
          db.execute("INSERT INTO d1_migrations (name) VALUES (?)", [file])
          db.commit
        rescue
          db.rollback if db.transaction_active?
          raise
        end
      else
        raise "#{file} is not applied to D1. Run `npx wrangler d1 migrations apply DB --remote` in worker/."
      end
      Rails.logger.info("applied #{file}")
    end
  end
end
