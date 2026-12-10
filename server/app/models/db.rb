# DB runs the site's SQL. The SQL is SQLite's, the same the site ran on
# Cloudflare D1, with `?` or numbered `?1` placeholders. Rows come back as
# hashes with symbol keys.
#
# The database is a SQLite file (DATABASE_PATH), or, on Cloudflare, the D1
# database the Worker in ../worker binds, which it runs this SQL on for us
# (D1_BRIDGE_URL and BRIDGE_SECRET; see Bridge).
module DB
  module_function

  def backend
    @backend ||= Bridge.enabled? ? D1.new : Local.new(ENV.fetch("DATABASE_PATH") { Rails.root.join("storage", "#{Rails.env}.sqlite3").to_s })
  end

  def reset! = (@backend&.close; @backend = nil; Auth.forget_seen)

  # all returns every row a query gives.
  def all(sql, *binds) = batch([[sql, *binds]]).first[:rows]

  def first(sql, *binds) = all(sql, *binds).first

  # run runs a statement and returns how many rows it changed.
  def run(sql, *binds) = batch([[sql, *binds]]).first[:changes]

  # batch runs statements as one, as D1's batch does: all of them or none.
  # Each is [sql, *binds]; it returns each one's {rows:, changes:}. Inside
  # prefetch, statements it read are answered from what it read. A change to
  # who someone is drops the people Auth keeps.
  def batch(statements)
    return [] if statements.empty?
    read = Thread.current[:db_prefetched]
    return statements.map { |s| read[key(s)].merge(rows: read[key(s)][:rows].map(&:dup)) } if read && statements.all? { |s| read.key?(key(s)) }
    begin
      backend.batch(statements)
    ensure
      Auth.forget_seen(statements)
    end
  end

  # prefetch reads statements in one trip and runs the block, in which each
  # of those reads is answered from that trip. On Cloudflare every trip goes
  # through the Worker, so a page that reads many things through helpers that
  # each read one names those reads here first. A read it didn't name goes to
  # the database as usual, so a name that drifts from a helper's only costs a
  # trip. Name only reads: a write in the block doesn't change their answers.
  def prefetch(statements)
    outer = Thread.current[:db_prefetched]
    results = batch(statements)
    Thread.current[:db_prefetched] = (outer || {}).merge(statements.map { |s| key(s) }.zip(results).to_h)
    yield
  ensure
    Thread.current[:db_prefetched] = outer
  end

  def key(statement) = [statement[0], *statement.drop(1).map { |v| value(v) }]

  def value(v)
    case v
    when true then 1
    when false then 0
    when Float then v.finite? && v == v.round ? v.to_i : v
    when String then v.encoding == Encoding::UTF_8 ? v : v.dup.force_encoding(Encoding::UTF_8)
    when Symbol then v.to_s
    else v
    end
  end

  # Local is a SQLite file, one connection shared by every thread.
  class Local
    def initialize(path)
      require "sqlite3"
      FileUtils.mkdir_p(File.dirname(path)) unless path == ":memory:"
      @db = SQLite3::Database.new(path)
      @db.busy_timeout = 5000
      @db.execute("PRAGMA journal_mode = WAL") unless path == ":memory:"
      @db.execute("PRAGMA foreign_keys = ON")
      @lock = Monitor.new
    end

    attr_reader :db

    def close = @db.close

    def synchronize(&) = @lock.synchronize(&)

    def batch(statements)
      @lock.synchronize do
        @db.transaction if statements.length > 1 && !@db.transaction_active?
        out = statements.map { |sql, *binds| exec(sql, binds) }
        @db.commit if statements.length > 1 && @db.transaction_active?
        out
      rescue
        @db.rollback if statements.length > 1 && @db.transaction_active?
        raise
      end
    end

    def exec(sql, binds)
      stmt = @db.prepare(sql)
      binds.each_with_index { |v, i| stmt.bind_param(i + 1, DB.value(v)) }
      cols = stmt.columns.map(&:to_sym)
      rows = []
      while (row = stmt.step)
        rows << cols.zip(row).to_h
      end
      { rows: rows, changes: sql.match?(/\A\s*(INSERT|UPDATE|DELETE|REPLACE)/i) ? @db.changes : 0 }
    ensure
      stmt&.close
    end
  end

  # D1 is the Worker's D1 database, reached through the bridge.
  class D1
    def close = nil

    def batch(statements)
      body = { statements: statements.map { |sql, *binds| { sql: sql, params: binds.map { |v| DB.value(v) } } } }
      res = Bridge.call("/internal/d1", body)
      res.map { |r| { rows: r["rows"].map { |row| row.transform_keys(&:to_sym) }, changes: r["changes"].to_i } }
    end
  end
end
