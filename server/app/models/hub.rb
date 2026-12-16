# Hub: what was the Worker's UserHub Durable Object. One per account takes
# every prompt and turn record the person's harnesses send, as they happen.
# It stamps when each one arrived, drops repeats, and keeps a working copy of
# the days that are not sealed, in the hub_* tables. Within FLUSH of a record
# arriving it writes each changed day to storage, one compressed file per
# person per day, and puts that day's totals in prompt_days. A computer's
# first records are written at once, so a dashboard waiting on its first
# sync shows them on its next poll. A day is sealed SEAL after it ends, and
# its working copy is dropped; a record for a day the working copy doesn't
# hold reads the day back from storage first. Records never hold prompt or
# reply text.
#
# One account's work runs one piece at a time, under its lock, as a Durable
# Object's did. Live views are WebSockets this process holds (Live).
class Hub
  FLUSH = 10 * 60_000
  SEAL = 48 * 3_600_000
  DAY = 86_400_000
  CLOCK_SKEW = 5 * 60_000
  MAX_LINE = 2000
  MAX_PUBLIC_SOCKETS = 50
  PUBLIC_MESSAGES = 30
  LIVE_FOR = 5000
  # Days read back from storage are written to the working copy this many
  # lines to a statement, and about this many bytes to a trip.
  LOAD_LINES = 1000
  LOAD_BYTES = 1 << 20
  MAX_TOKENS = 200_000_000
  MAX_LINES = 1_000_000

  @hubs = {}
  @lock = Mutex.new

  class << self
    # for returns the account's hub.
    def for(user_id) = @lock.synchronize { @hubs[user_id.to_i] ||= new(user_id.to_i) }

    def reset! = @lock.synchronize { @hubs.clear }

    # flush_due writes the days of every account whose oldest unwritten record is FLUSH old.
    def flush_due(now = Helios.now_ms)
      DB.all("SELECT user_id FROM hub_dirty GROUP BY user_id HAVING MIN(since) <= ?", now - FLUSH).each do |r|
        self.for(r[:user_id]).flush
      rescue => e
        Rails.logger.error(JSON.generate(message: "could not flush a hub", user: r[:user_id], error: e.message))
      end
    end

    # flush_all writes every account's days now (local runs only, from scripts/seed).
    def flush_all = DB.all("SELECT DISTINCT user_id FROM hub_dirty").each { |r| self.for(r[:user_id]).flush }
  end

  attr_reader :user_id

  def initialize(user_id)
    @user_id = user_id
    @lock = Monitor.new
    @names = {}
    @sent = nil
    @shown = nil
  end

  def synchronize(&) = @lock.synchronize(&)

  def meta(k) = DB.first("SELECT v FROM hub_meta WHERE user_id = ? AND k = ?", user_id, k)&.dig(:v)
  def set_meta(k, v) = DB.run("INSERT OR REPLACE INTO hub_meta (user_id, k, v) VALUES (?, ?, ?)", user_id, k, v)

  def self.dig_number(v) = v.is_a?(Numeric) && v.finite? && v > 0 ? [v.round, 1e12.to_i].min : 0
  def self.text(v, max) = v.is_a?(String) ? v[0, max] : ""

  # A record names at most this many skills, each by a name of the shape
  # helios's parser keeps (internal/sources/claude.go) and where it was installed.
  MAX_SKILLS = 20
  SKILL_NAME = /\A[A-Za-z0-9][A-Za-z0-9._:-]{0,99}\z/
  SKILL_SOURCES = %w[personal project plugin].freeze

  # skills keeps the skills a record names that look like one, and nothing else about them.
  def self.skills(v)
    Array(v).first(MAX_SKILLS).filter_map do |s|
      next unless s.is_a?(Hash) && s["name"].is_a?(String) && s["name"].match?(SKILL_NAME) && SKILL_SOURCES.include?(s["source"])
      { "name" => s["name"], "source" => s["source"] }
    end
  end

  # day_key is the storage name of one person's records of one day.
  def self.day_key(user_id, day) = "#{user_id}/prompts/#{day[0, 4]}/#{day[5..]}.ndjson.gz"

  # add keeps the records in lines, sent from computer, whose clock is
  # offset_sent minutes ahead of UTC. It returns how many were new, how many it
  # refused for a time ahead of this clock, and, past the account's limits,
  # limited: what to say and in how many seconds to try again. about is what
  # the batch says of its computer (Records.about), kept as about:<computer>.
  # With force, from `helios sync -force`, a record already kept is replaced
  # by the one sent, and replaced says how many were; locked says how many it
  # kept as they were, since a submission covers them.
  def add(computer, offset_sent, lines, reading = nil, about = {}, force: false)
    result = synchronize { add_locked(computer, offset_sent, lines, reading, about, force) }
    # A computer's first records are written at once, so its stats show without waiting for the flush.
    flush if result.delete(:first)
    result
  end

  def add_locked(computer, offset_sent, lines, reading, about = {}, force = false)
    now = Helios.now_ms
    kept = []
    future = 0
    computer = named(computer)
    today = Helios.day_of(now)
    # On Cloudflare each database call is a trip through the Worker, so what
    # the batch needs to know is read in one trip here, and what it changes
    # is written with the records at the end.
    first_sql = computer == Reports::CLOUD ? ["SELECT NOT EXISTS (SELECT 1 FROM prompt_days WHERE user_id = ?1) AS y", user_id] :
      ["SELECT NOT EXISTS (SELECT 1 FROM prompt_days WHERE user_id = ?1 AND computer_id = ?2) AND NOT EXISTS (SELECT 1 FROM hub_recs WHERE user_id = ?1 AND computer = ?2) AS y", user_id, computer]
    known, firsts = DB.batch([
      ["SELECT k, v FROM hub_meta WHERE user_id = ? AND k IN (?, ?, ?, ?, ?, ?)", user_id, "uploads", "offset", "recent:#{today}", "old:#{today}", "clock:#{computer}", "about:#{computer}"],
      first_sql
    ]).map { |r| r[:rows] }
    known = known.to_h { |r| [r[:k], r[:v]] }
    later = []
    set = ->(k, v) { later << ["INSERT OR REPLACE INTO hub_meta (user_id, k, v) VALUES (?, ?, ?)", user_id, k, v] }
    # The computer's version and details, written with the batch, and only when they changed. A batch
    # without details, such as a hook's, keeps the ones its last sync sent.
    if computer != Reports::CLOUD && about.any?
      was_about = known["about:#{computer}"]
      kept_about = was_about ? JSON.parse(was_about) : {}
      kept_about = kept_about.slice("version") if about.key?("os")
      now_about = JSON.generate(kept_about.merge(about))
      set.("about:#{computer}", now_about) if now_about != was_about
    end
    # Uploads left in the account's burst, topped up one a second.
    burst = Helios.setting("UPLOAD_BURST", 1000)
    had = known["uploads"]
    bucket = had ? JSON.parse(had) : { "n" => burst, "at" => now }
    uploads = [burst, bucket["n"] + [0, now - bucket["at"]].max / 1000.0].min
    set.("uploads", JSON.generate(n: uploads < 1 ? uploads : uploads - 1, at: now))
    if uploads < 1
      DB.batch(later)
      return { stored: 0, future: 0, records: [], limited: { message: "Too many uploads at once. Try again shortly.", retry_after: (1 - uploads).ceil } }
    end
    first = firsts.first[:y] == 1
    pinned = known["offset"]
    was = pinned && JSON.parse(pinned)
    pin = offset_sent.nil? || computer == Reports::CLOUD ? (was || { "pin" => 0 }) : Timeline.next_offset(was, offset_sent, now)
    pin = pin.merge("seen" => was["seen"]) if was && pin["seen"] && was["seen"] && pin["seen"] - was["seen"] < 3_600_000
    unpinned = !was && (offset_sent.nil? || computer == Reports::CLOUD)
    set.("offset", JSON.generate(pin)) if !unpinned && JSON.generate(pin) != pinned
    offset = pin["pin"]
    caps = { "recent" => Helios.setting("RECENT_RECORDS_PER_DAY", 30_000), "old" => Helios.setting("OLD_RECORDS_PER_DAY", 100_000) }
    if @sent.nil? || @sent[:day] != today
      @sent = { day: today, "recent" => known["recent:#{today}"].to_i, "old" => known["old:#{today}"].to_i }
      later << ["DELETE FROM hub_meta WHERE user_id = ? AND (k LIKE 'recent:%' OR k LIKE 'old:%') AND k NOT IN (?, ?)", user_id, "recent:#{today}", "old:#{today}"]
    end
    limited = nil
    skew = 0
    if computer != Reports::CLOUD
      key = "clock:#{computer}"
      was_clock = known[key]
      clock = Timeline.next_clock(was_clock && JSON.parse(was_clock), reading, now)
      if clock
        set.(key, JSON.generate(clock))
        skew = clock["pin"]
      end
    end

    # The records are checked here and written together at the end.
    checked = []
    lines.each do |line|
      next if line.strip.empty? || line.length > MAX_LINE
      ev = JSON.parse(line) rescue next
      next unless ev.is_a?(Hash)
      t = ev["t"].is_a?(String) ? Helios.parse_time(ev["t"]) : nil
      tool, session, event = Hub.text(ev["tool"], 32), Hub.text(ev["session"], 200), Hub.text(ev["event"], 64)
      next if !tool.match?(/\A[a-z0-9][a-z0-9-]{0,31}\z/) || session.empty? || event.empty? || t.nil? || t <= 0
      if t + Timeline.corrected(skew) > now + CLOCK_SKEW
        future += 1
        next
      end
      # The fingerprint is a 64-bit number: read from the text, so it is never rounded.
      sim = line[/"sim":\s*"?(\d{1,20})/, 1]
      tin, tout, cached, added, removed = %w[in out cached added removed].map { |k| Hub.dig_number(ev[k]) }
      clamped = tin > MAX_TOKENS || tout > MAX_TOKENS || cached > MAX_TOKENS || added > MAX_LINES || removed > MAX_LINES
      project = [Hub.text(ev["project"], 500), Hub.text(ev["git"], 500), Hub.text(ev["cwd"], 500)].find { |s| !s.empty? } || ""
      rec = { "t" => t, "arrived" => now, "tool" => tool, "session" => session, "event" => event, "human" => ev["human"] == true && event != "usage", "project" => project }
      if ev["human"] == true
        rec.merge!("judged" => Hub.dig_number(ev["judged"]), "real" => Hub.dig_number(ev["real"]), "low" => ev["low"] == true)
        rec["sim"] = sim if sim && sim != "0"
      end
      rec.merge!("in" => [tin, MAX_TOKENS].min, "out" => [tout, MAX_TOKENS].min) if tin > 0 || tout > 0
      rec["cached"] = [cached, MAX_TOKENS].min if cached > 0
      rec.merge!("added" => [added, MAX_LINES].min, "removed" => [removed, MAX_LINES].min) if added > 0 || removed > 0
      rec["clamped"] = true if clamped
      skills = Hub.skills(ev["skills"])
      rec["skills"] = skills if skills.any?
      rec["skew"] = skew if skew.abs >= 1000
      rec["sha"] = ev["sha"] if event == "commit" && ev["sha"].is_a?(String) && ev["sha"].match?(/\A[0-9a-f]{40}\z/)
      next if event == "commit" && !rec["sha"]
      checked << [rec, now - t <= SEAL ? "recent" : "old", Helios.day_of(t, offset)]
    end
    # The records' days are read back from storage first, once, so a day this
    # hub has not held yet (one the Worker's hub wrote, or one written before
    # the database was replaced) keeps what it had. So are the sealed days either side of them.
    days = checked.map(&:last).uniq
    near = days.flat_map do |day|
      [-2 * DAY, -DAY, DAY, 2 * DAY].map { |n| Helios.day_of(Helios.parse_time(day) + n) }
        .select { |d| now - (Helios.parse_time(d) + DAY - offset * 60_000) > SEAL }
    end
    load_days(days + near)
    pending = []
    checked.each do |rec, kind, day|
      if @sent[kind] >= caps[kind]
        midnight = Helios.parse_time(today) + DAY
        limited = {
          message: "Daily limit of #{caps[kind].to_i.to_s.reverse.scan(/\d{1,3}/).join(",").reverse} #{kind == "recent" ? "recent" : "older"} records reached. Resets at midnight UTC.",
          retry_after: ((midnight - now) / 1000.0).ceil
        }
        break
      end
      # Counted now, so the limit holds within this batch; repeats are taken back below.
      @sent[kind] += 1
      pending << [rec, kind, day]
    end

    # Each record, and then its day marked as changed if the record was new, all in one transaction.
    # A turn's usage is sent again as the turn grows, and the latest counts,
    # in the day and offset it was first filed under, which the insert reads
    # from the row it replaces, so they cost no trip of their own. A stored
    # record's offset is its last member, so it is written as SQL text.
    row = "FROM hub_recs WHERE user_id = ?1 AND computer = ?2 AND tool = ?3 AND session = ?4 AND event = ?5 AND t = ?6"
    # A forced sync replaces what a record says, in one more trip: the stored
    # records it names are read first. Each keeps when it arrived, which decides
    # whether its time was witnessed, and the day, offset, and clock correction
    # it was filed with, so no time counts twice. One the same as stored costs
    # nothing, and none is ever removed. A record dated before the account's
    # latest submission is locked: it stays as stored. The rest that change
    # are noted in the account log, flagged when a record moves to another
    # project. Every day it names is written again, with its totals worked out afresh.
    had = {}
    locked_before = 0
    if force && pending.any?
      keys = pending.map { |rec, _, _| [rec["tool"], rec["session"], rec["event"], rec["t"]] }
      stored_rows, lock = DB.batch([[<<~SQL, user_id, computer, JSON.generate(keys)], Submissions.lock_query(user_id)]).map { |r| r[:rows] }
        SELECT h.tool, h.session, h.event, h.t, h.arrived, h.day, h.rec FROM json_each(?3) j JOIN hub_recs h ON h.user_id = ?1 AND h.computer = ?2
        	AND h.tool = json_extract(j.value, '$[0]') AND h.session = json_extract(j.value, '$[1]') AND h.event = json_extract(j.value, '$[2]') AND h.t = json_extract(j.value, '$[3]')
      SQL
      stored_rows.each { |r| had[[r[:tool], r[:session], r[:event], r[:t]]] = r }
      locked_before = lock.first&.dig(:t) || 0
    end
    writes = []
    refreshed = Set.new
    locked = 0
    # What the replaced records changed: their days, and per day each move from one project to another.
    changed_days = Set.new
    moves = Hash.new(0)
    # Where each pending record's write is in writes, or :replaced, :same, or :locked.
    ways = pending.map do |rec, kind, day|
      key = [user_id, computer, rec["tool"], rec["session"], rec["event"], rec["t"]]
      if (old = had[key.drop(2)])
        was = JSON.parse(old[:rec])
        now_rec = rec.merge("arrived" => was["arrived"] || old[:arrived]).except("skew")
        now_rec["skew"] = was["skew"] if was.key?("skew")
        now_rec["computer"] = computer
        now_rec["offset"] = was["offset"] if was.key?("offset")
        refreshed << old[:day]
        if now_rec == was || old[:t] < locked_before
          @sent[kind] -= 1
          next :same if now_rec == was
          locked += 1
          next :locked
        end
        changed_days << old[:day]
        moves[[old[:day], was["project"], now_rec["project"]]] += 1 if was["project"] != now_rec["project"]
        writes << ["UPDATE hub_recs SET rec = ?7 #{row.delete_prefix("FROM hub_recs ")}", *key, Helios.json(now_rec)]
        next :replaced
      end
      stored = rec.merge("computer" => computer, "offset" => offset)
      write = if rec["event"] == "usage"
        ["INSERT OR REPLACE INTO hub_recs (user_id, computer, tool, session, event, t, arrived, day, rec) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, " \
          "COALESCE((SELECT day #{row}), ?8), ?9 || COALESCE((SELECT CAST(rec ->> 'offset' AS INTEGER) #{row}), ?10) || '}')",
          *key, now, day, Helios.json(stored).delete_suffix("#{Helios.json(offset)}}"), offset]
      else
        ["INSERT OR IGNORE INTO hub_recs (user_id, computer, tool, session, event, t, arrived, day, rec) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9)", *key, now, day, Helios.json(stored)]
      end
      writes << write << ["INSERT OR IGNORE INTO hub_dirty (user_id, day, since) SELECT ?1, (SELECT day #{row}), ?7 WHERE changes() > 0", *key, now]
      writes.length - 2
    end
    writes.concat(refreshed.map { |d| ["INSERT OR IGNORE INTO hub_dirty (user_id, day, since) VALUES (?, ?, ?)", user_id, d, now] })
    replacing = ways.count(:replaced)
    if replacing > 0 || locked > 0
      moved = Timeline.stable_sort(moves.to_a) { |((d, _, _), _)| d }.map { |(d, from, to), n| [d, from, to, n] }
      detail = { "replaced" => replacing, "locked" => locked, "locked_before" => locked_before, "days" => changed_days.sort, "moved" => moved.first(AccountLog::MAX_PROJECT_CHANGES) }
      detail["more_moved"] = moved.length - AccountLog::MAX_PROJECT_CHANGES if moved.length > AccountLog::MAX_PROJECT_CHANGES
      writes << AccountLog.entry(user_id, { "at" => now, "event" => "rewrite", "computer_id" => computer, "refusal" => "", "flagged" => moved.any? ? 1 : 0,
        "helios_version" => about["version"].to_s, "since" => "", "engaged_seconds" => 0, "detail" => Helios.json(detail) })
    end
    # The day's counts go with them as if every record were new; a batch with repeats corrects them after.
    counts = -> { %w[recent old].map { |k| ["INSERT OR REPLACE INTO hub_meta (user_id, k, v) VALUES (?, ?, ?)", user_id, "#{k}:#{today}", @sent[k].to_s] } }
    later.concat(counts.()) if pending.any?
    done = DB.batch(writes + later)
    replaced = 0
    repeats = false
    pending.zip(ways).each do |(rec, kind, _), way|
      case way
      when :same, :locked then next
      when :replaced then replaced += 1
      else
        if done[way][:changes] == 0
          @sent[kind] -= 1
          repeats = true
        else
          kept << rec
        end
      end
    end
    DB.batch(counts.()) if repeats
    AccountLog.archive(user_id) if replacing > 0 || locked > 0
    if kept.any? || replaced > 0
      @shown = nil
      broadcast
    end
    result = { stored: kept.length, future: future, records: kept, first: first && kept.any? }
    if force
      result[:replaced] = replaced
      result[:locked] = locked
    end
    result[:limited] = limited if limited
    result
  end

  # named returns the name a computer's records are kept under: its own ID,
  # or, when another account's computer already holds that ID, a stand-in.
  def named(computer)
    return computer if computer == Reports::CLOUD
    return @names[computer] if @names[computer]
    kept = meta("name:#{computer}")
    return @names[computer] = kept if kept
    row = DB.first("SELECT user_id FROM computers WHERE id = ?", computer) or return computer
    name = row[:user_id] == user_id ? computer : Reports.computer_alias(user_id, computer)
    set_meta("name:#{computer}", name) if name != computer
    @names[computer] = name
  end

  # load_days reads days' records back from storage into the working copy,
  # once. The days known to be loaded are kept here too, so a batch of
  # records asks the database about its days once, in one trip, and writes
  # the days it read in as few: a forced sync or a first one names a year of them.
  def load_days(days)
    days = days.uniq.reject { |d| (@loaded ||= Set.new).include?(d) }
    return if days.empty?
    held = DB.all("SELECT day FROM hub_loaded WHERE user_id = ? AND day IN (SELECT value FROM json_each(?))", user_id, JSON.generate(days)).map { |r| r[:day] }
    statements, size = [], 0
    (days - held).each do |day|
      lines = (read_day(day) || "").split("\n").reject(&:empty?)
      # Each line is kept as it was stored: parsing it here would round its large numbers.
      lines.each_slice(LOAD_LINES) do |slice|
        statements << [<<~SQL, user_id, day, JSON.generate(slice)]
          INSERT OR IGNORE INTO hub_recs (user_id, computer, tool, session, event, t, arrived, day, rec)
          SELECT ?1, value ->> '$.computer', value ->> '$.tool', value ->> '$.session', value ->> '$.event', value ->> '$.t', value ->> '$.arrived', ?2, value FROM json_each(?3)
        SQL
      end
      # A day's records and the note that it is loaded go in one trip, so a failure leaves neither.
      statements << ["INSERT OR IGNORE INTO hub_loaded (user_id, day) VALUES (?, ?)", user_id, day]
      size += lines.sum(&:bytesize)
      next if size < LOAD_BYTES
      DB.batch(statements)
      statements, size = [], 0
    end
    DB.batch(statements)
    @loaded.merge(days)
  end

  def load_day(day) = load_days([day])

  def read_day(day) = Store.get_text(Hub.day_key(user_id, day))

  # flush writes every changed day to storage and its totals to the database,
  # then forgets the working copy of sealed days. It returns the days it wrote.
  def flush = synchronize { write_days }

  # A turn or a commit's proof can cross midnight, so a day is worked out with
  # the records of the days beside it, and a changed day with records within
  # Timeline::LEAD of an edge works out the day across that edge again too:
  # one the working copy holds, after the person's latest submission.
  def write_days
    dirty = DB.all("SELECT day FROM hub_dirty WHERE user_id = ? ORDER BY day", user_id).map { |r| r[:day] }
    held = dirty.to_h { |day| [day, held_lines(day)] }
    near = dirty.flat_map { |day| edges_worked(day, held[day]) }.uniq - dirty
    near = after_lock(near).select { |d| (held[d] = held_lines(d)).any? }
    days = (dirty + near).sort
    days.each do |day|
      write_day(day, held[day], [-1, 1].flat_map { |n| beside(Hub.shift(day, n), held) })
      DB.run("DELETE FROM hub_dirty WHERE user_id = ? AND day = ?", user_id, day)
    end
    touched = days.flat_map { |day| DB.all("SELECT DISTINCT computer FROM hub_recs WHERE user_id = ? AND day = ?", user_id, day).map { |r| r[:computer] } }.uniq
    touched.each do |c|
      Reports.refresh_record_computer(user_id, c)
    rescue => e
      Rails.logger.error(JSON.generate(message: "could not refresh a computer from its records", user: user_id, computer: c, error: e.message))
    end
    # Sealed days live in storage alone from here on.
    sealed = Helios.day_of(Helios.now_ms - SEAL - DAY)
    DB.run("DELETE FROM hub_recs WHERE user_id = ? AND day < ? AND day NOT IN (SELECT day FROM hub_dirty WHERE user_id = ?)", user_id, sealed, user_id)
    DB.run("DELETE FROM hub_loaded WHERE user_id = ? AND day NOT IN (SELECT DISTINCT day FROM hub_recs WHERE user_id = ?)", user_id, user_id)
    @loaded = nil
    days
  end

  def held_lines(day) = DB.all("SELECT rec FROM hub_recs WHERE user_id = ? AND day = ? ORDER BY t, computer, tool, session, event", user_id, day).map { |r| r[:rec] }

  # beside is a neighboring day's records: those of a day being written, or from
  # the working copy, or else storage, which alone holds a sealed day; none for a day not begun.
  def beside(day, held)
    return held[day] if held.key?(day)
    lines = held_lines(day)
    lines = (read_day(day) || "").split("\n").reject(&:empty?) if lines.empty? && day <= Helios.day_of(Helios.now_ms + DAY)
    held[day] = lines
  end

  # edges_worked is the days across each edge of day that its records come within Timeline::LEAD of.
  def edges_worked(day, lines)
    recs = lines.map { |l| JSON.parse(l) }
    start = Hub.day_start(day, recs)
    times = recs.map { |r| r["t"] }
    [*(times.any? { |t| t < start + Timeline::LEAD } ? [Hub.shift(day, -1)] : []), *(times.any? { |t| t >= start + DAY - Timeline::LEAD } ? [Hub.shift(day, 1)] : [])]
  end

  # after_lock leaves out the days up to the person's latest submission, which stay as they were worked out.
  def after_lock(days)
    lock = days.any? ? DB.first(*Submissions.lock_query(user_id))&.dig(:t) : nil
    lock ? days.select { |d| d > Helios.day_of(lock) } : days
  end

  def self.shift(day, n) = Helios.day_of(Helios.parse_time(day) + n * DAY)

  # day_start is when a day of records begins. Records are filed in a day by
  # the offset the account had then; the day's window is the one most were filed under.
  def self.day_start(day, recs)
    seen = Hash.new(0)
    recs.each { |r| seen[r["offset"] || 0] += 1 }
    offset = Timeline.stable_sort(seen.to_a) { |(_, n)| -n }.first&.first || 0
    Helios.parse_time(day) - offset * 60_000
  end

  # write_day writes one day's records to storage, and its totals and commits
  # to the database. around is the records of the days beside it, which only
  # complete the turns and proof that cross its edges.
  def write_day(day, lines, around = [])
    body = lines.join("\n") + "\n"
    Store.put_text(Hub.day_key(user_id, day), body)
    hash = Helios.sha256_hex(body)
    recs = lines.map { |l| JSON.parse(l) }
    from = Hub.day_start(day, recs)
    all = recs + around.map { |l| JSON.parse(l) }
    rows = [["", all]] + recs.map { |r| r["computer"] }.uniq.map { |c| [c, all.select { |r| r["computer"] == c }] }
    now = Helios.now_ms
    DB.batch(rows.map do |computer, list|
      s = Timeline.totals(list, from, from + DAY)
      projects = s[:projects].transform_values { |p| [Timeline.js_round(p[:witnessed] / 1000.0), Timeline.js_round(p[:unwitnessed] / 1000.0), p[:prompts]] }
      day_blocks = computer == "" ? [] : Timeline.blocks(list, from, from + DAY).map do |b|
        [b[:start], b[:end], Timeline.js_round(b[:engaged] / 1000.0), b[:prompts], b[:in], b[:out], b[:added], b[:removed], b[:project], b[:tools].join(","), b[:cached], b[:tool_ms].transform_values { |ms| Timeline.js_round(ms / 1000.0) }, b[:skills].map { |(name, source), n| [name, source, n] }]
      end
      [<<~SQL, user_id, computer, day, Timeline.js_round(s[:witnessed] / 1000.0), Timeline.js_round(s[:unwitnessed] / 1000.0), s[:prompts], s[:tokens_in], s[:tokens_out], s[:lines_added], s[:lines_removed],
        INSERT INTO prompt_days (user_id, computer_id, day, witnessed_seconds, unwitnessed_seconds, prompts, tokens_in, tokens_out, lines_added, lines_removed, projects, sha256, rules, updated_at, blocks, uncapped_seconds, tokens_cached)
        VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15, ?16, ?17)
        ON CONFLICT (user_id, computer_id, day) DO UPDATE SET witnessed_seconds = ?4, unwitnessed_seconds = ?5, prompts = ?6, tokens_in = ?7,
        	tokens_out = ?8, lines_added = ?9, lines_removed = ?10, projects = ?11, sha256 = ?12, rules = ?13, updated_at = ?14, blocks = ?15, uncapped_seconds = ?16, tokens_cached = ?17
      SQL
        Helios.json(projects), computer == "" ? hash : "", Timeline::RULES, now, Helios.json(day_blocks), s[:uncapped] ? Timeline.js_round(s[:uncapped] / 1000.0) : nil, s[:tokens_cached]]
    end)
    commits = {}
    recs.each { |r| (commits[r["project"]] ||= []) << { "sha" => r["sha"], "t" => r["t"], "added" => r["added"] || 0, "removed" => r["removed"] || 0, "seen" => r["arrived"] } if r["sha"] }
    commits.each { |project, list| Git.remember(user_id, project, list) }
  end

  # live works out what a dashboard shows from the working copy.
  def live(now = Helios.now_ms)
    # Commits stay in, since they prove the time before them.
    recs = DB.all("SELECT rec FROM hub_recs WHERE user_id = ? AND t >= ? ORDER BY t", user_id, now - 2 * DAY).map { |r| JSON.parse(r[:rec]) }.select { |r| Timeline.timed?(r) || Timeline.progress?(r) }
    last = recs.reverse.find { |r| Timeline.timed?(r) }
    offset = last&.dig("offset") || 0
    day = Helios.day_of(now, offset)
    from = Helios.parse_time(day) - offset * 60_000
    s = Timeline.totals(recs.select { |r| r["t"] >= from - Timeline::WATCH }, from, from + DAY)
    {
      "working" => last && now - last["t"] < Timeline::WATCH ? { "tool" => last["tool"], "project" => last["project"], "since" => last["t"], "kind" => last["human"] ? "prompt" : "agent" } : nil,
      "today" => { "day" => day, "witnessed_seconds" => Timeline.js_round(s[:witnessed] / 1000.0), "unwitnessed_seconds" => Timeline.js_round(s[:unwitnessed] / 1000.0), "prompts" => s[:prompts] }
    }
  end

  # view is what one kind of socket is sent: a profile's visitors never learn the project.
  def view(tag)
    now = Helios.now_ms
    @shown = { at: now, live: live(now) } if @shown.nil? || now - @shown[:at] > LIVE_FOR
    l = @shown[:live]
    return l if tag == "owner" || l["working"].nil?
    l.merge("working" => l["working"].slice("tool", "since", "kind"))
  end

  def broadcast
    %w[owner public].each do |tag|
      sockets = Live.sockets(user_id, tag)
      next if sockets.empty?
      msg = JSON.generate(view(tag))
      sockets.each { |ws| ws.send(msg) }
    end
  end

  # close_public closes every visitor's socket, when the profile stops being one anyone may see.
  def close_public = Live.sockets(user_id, "public").each { |ws| ws.close(1000, "This profile is no longer public.") }

  # forget_computer removes one computer's records on the days given, and any
  # day the working copy holds some, and works those days out again without it.
  def forget_computer(computer, days)
    removed = synchronize do
      days.each { |d| load_day(d) }
      n = 0
      DB.all("SELECT DISTINCT day FROM hub_recs WHERE user_id = ? AND computer = ?", user_id, computer).each do |r|
        n += DB.run("DELETE FROM hub_recs WHERE user_id = ? AND computer = ? AND day = ?", user_id, computer, r[:day])
        DB.run("INSERT OR IGNORE INTO hub_dirty (user_id, day, since) VALUES (?, ?, ?)", user_id, r[:day], Helios.now_ms)
      end
      DB.run("DELETE FROM hub_meta WHERE user_id = ? AND k IN (?, ?)", user_id, "clock:#{computer}", "about:#{computer}")
      @names.delete(computer)
      @shown = nil
      n
    end
    flush
    removed
  end

  # close ends the hub of a deleted account: its live views close, and the
  # records it holds are written to storage, which keeps them from then on.
  def close
    synchronize do
      Live.sockets(user_id).each { |ws| ws.close(1000, "This account was deleted.") }
      write_days
      DB.batch(%w[hub_recs hub_loaded].map { |t| ["DELETE FROM #{t} WHERE user_id = ?", user_id] })
      @shown = nil
    end
  end
end
