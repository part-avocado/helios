# Submitted hours. A person submits one project's hours on the site and
# hands the link to a program. The submission freezes that project's time
# from its previous submission, or its first record, to now: witnessed time
# and imported time apart, per day, with a copy of the records it counted.
# Reviewers and programs read submissions, not the person's logged time.
#
# After a submission, a forced sync can't change any of the person's records
# dated before it (Hub#add_locked), so time already submitted can't move to
# another project and be submitted twice. New records can still arrive for
# those days, such as history a first sync brings; they count as logged time,
# and only a later submission's own span is counted for it.
module Submissions
  DAY = Hub::DAY

  module_function

  # lock_query reads the time before which the person's records are locked: their latest submission.
  def lock_query(user_id) = ["SELECT MAX(submitted_at) AS t FROM submitted_hours WHERE user_id = ?", user_id]

  def previous(user_id, key) = DB.first("SELECT submitted_at FROM submitted_hours WHERE user_id = ? AND project_key = ? ORDER BY submitted_at DESC LIMIT 1", user_id, key)

  # count works out what submitting the project key at now would freeze. Days
  # wholly inside the span take the totals the dashboard shows (prompt_days),
  # under the rules they were last worked out by, as a sealed day keeps; the
  # days at either end of it are worked out again from their records, cut to
  # the span, under today's rules. Each day notes its rules' version. With records, it also returns every record it counted,
  # as stored, which reads each day's file.
  def count(user_id, key, now, records: false)
    from = previous(user_id, key)&.dig(:submitted_at) || 0
    edges = [now, *(from > 0 ? [from] : [])].flat_map { |t| [-DAY, 0, DAY].map { |n| Helios.day_of(t + n) } }.to_set
    rows = DB.all("SELECT day, projects, rules FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day >= ? ORDER BY day", user_id, Helios.day_of([from - DAY, 0].max))
    days = []
    kept = []
    rows.each do |row|
      totals = JSON.parse(row[:projects])[key] or next
      rules = row[:rules]
      edge = edges.include?(row[:day])
      lines = edge || records ? (Store.get_text(Hub.day_key(user_id, row[:day])) || "").split("\n").reject(&:empty?) : []
      recs = lines.map { |l| JSON.parse(l) }
      lo, hi = 0, Float::INFINITY
      if edge
        start = Hub.day_start(row[:day], recs)
        lo, hi = [start, from].max, [start + DAY, now].min
        next if hi <= lo
        # The days beside it complete the turns and proof that cross its edges (Hub#write_days).
        around = [-1, 1].flat_map { |n| (Store.get_text(Hub.day_key(user_id, Hub.shift(row[:day], n))) || "").split("\n").reject(&:empty?).map { |l| JSON.parse(l) } }
        p = Timeline.totals(recs + around, lo, hi)[:projects][key] or next
        totals = [Timeline.js_round(p[:witnessed] / 1000.0), Timeline.js_round(p[:unwitnessed] / 1000.0), p[:prompts]]
        rules = Timeline::RULES
      end
      totals = totals.first(3)
      next if totals.all?(0)
      days << [row[:day], *totals, rules]
      next unless records
      # A session's time goes to the first project its records name (Timeline.totals), and a commit to its own.
      ours = Timeline.sessions_of(recs.reject { |r| r["sha"] }).select { |_, list| (Timeline.stable_sort(list) { |r| r["t"] }.find { |r| r["project"].to_s != "" }&.dig("project") || "") == key }
      ours = ours.values.flatten.map(&:object_id).to_set
      lines.zip(recs).each { |line, r| kept << line if r["t"] >= lo && r["t"] < hi && (ours.include?(r.object_id) || (r["sha"] && r["project"] == key)) }
    end
    {
      from: from, to: now, days: days,
      witnessed_seconds: days.sum { |d| d[1] }, unwitnessed_seconds: days.sum { |d| d[2] }, prompts: days.sum { |d| d[3] },
      records: kept
    }
  end

  # preview is what the person would submit for the project now.
  def preview(user, key)
    raise Refusal.new(400, "Missing project.") unless key.is_a?(String) && !key.empty?
    Hub.for(user.id).flush
    c = count(user.id, key, Helios.now_ms)
    { project: Reports.name_of(key), from: c[:from] > 0 ? c[:from] : nil, witnessed_seconds: c[:witnessed_seconds], unwitnessed_seconds: c[:unwitnessed_seconds],
      prompts: c[:prompts], days: c[:days].length }
  end

  # create submits the project's hours, frozen from now on. Its hub's lock is
  # held from writing the records it counts until the submission is saved, so
  # no forced sync changes them in between.
  def create(user, key)
    raise Refusal.new(403, Staff.ban_message) if user.ban
    raise Refusal.new(400, "Missing project.") unless key.is_a?(String) && !key.empty?
    hub = Hub.for(user.id)
    id = hub.synchronize do
      hub.write_days
      now = Helios.now_ms
      c = count(user.id, key, now, records: true)
      if c[:days].empty?
        raise Refusal.new(409, c[:from] > 0 ? "No new time on this project since you last submitted it." : "No time on this project yet.")
      end
      id = Helios.random_token(12)
      text = c[:records].join("\n") + "\n"
      # Outside the person's own prefix, so deleting their account keeps it.
      records_key = "submissions/#{user.id}/#{id}.ndjson.gz"
      Store.put_text(records_key, text)
      DB.run(<<~SQL, id, user.id, key, Reports.name_of(key), c[:from], now, c[:witnessed_seconds], c[:unwitnessed_seconds], c[:prompts], Helios.json(c[:days]), c[:records].length, records_key, Helios.sha256_hex(text))
        INSERT INTO submitted_hours (id, user_id, project_key, project_name, from_t, submitted_at, witnessed_seconds, unwitnessed_seconds, prompts, days, records, records_key, records_sha256)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
      SQL
      id
    end
    shown(find(id), true)
  end

  def find(id) = id.to_s.match?(/\A[\w-]{1,40}\z/) ? DB.first("SELECT * FROM submitted_hours WHERE id = ?", id) : nil

  # own lists the person's submissions, the newest first.
  def own(user_id) = DB.all("SELECT * FROM submitted_hours WHERE user_id = ? ORDER BY submitted_at DESC", user_id).map { |r| shown(r, true) }

  # shown is a submission as the person, reviewers, and programs read it.
  # Reviewers (full false) see the project's name, not its key, which can be a folder on the person's computer.
  def shown(r, full)
    days = JSON.parse(r[:days])
    out = {
      id: r[:id], link: "/review/#/submission/#{r[:id]}", project: r[:project_name],
      from: r[:from_t] > 0 ? r[:from_t] : nil, submitted_at: r[:submitted_at],
      first_day: days.first&.first, last_day: days.last&.first,
      witnessed_seconds: r[:witnessed_seconds], unwitnessed_seconds: r[:unwitnessed_seconds], prompts: r[:prompts],
      days: days.map { |d, w, u, pr, rules| { date: d, witnessed_seconds: w, unwitnessed_seconds: u, prompts: pr, rules: rules } },
      records: r[:records], records_sha256: r[:records_sha256]
    }
    full ? out.merge(project_key: r[:project_key]) : out
  end
end
