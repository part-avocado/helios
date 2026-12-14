# The account log: every report a person's computers sent, every computer
# they removed, and every forced sync that changed records the site already
# held, with what the server noticed about each. Reviewers read it.
#
# The numbers in a report come from the person's own computer, so the server
# can't prove them. What it can do is compare each report with the one before
# it, using its own clock, and flag the ones that don't add up. Entries and
# details are Hashes with string keys, as they are stored.
module AccountLog
  DAY = 86_400_000
  # How many of a person's newest log rows stay in the database. Older ones move to storage, ARCHIVE at a time.
  LOG_KEPT = 200
  ARCHIVE = 200
  # Seconds a report may be off by before it is flagged, for clocks that disagree.
  SLACK = 300
  # Seconds of engaged time a report may add from before the report before it.
  WATCHED = 240
  MAX_DAYS = 400
  MAX_PROJECTS = 300
  MAX_PROJECT_CHANGES = 100

  COLUMNS = %w[user_id at event computer_id refusal flagged generated_at helios_version since engaged_seconds prev_generated_at prev_since
    prev_engaged_seconds prev_helios_version past_added_seconds detail report_key].freeze

  module_function

  # count reads a number that should be a whole, positive one.
  def count(value)
    n = Helios.js_number(value)
    n.is_a?(Numeric) && n.finite? && n > 0 ? Timeline.js_round(n) : 0
  end

  def dur(seconds)
    m = Timeline.js_round([0, seconds].max / 60.0)
    m < 60 ? "#{m}m" : "#{m / 60}h #{(m % 60).to_s.rjust(2, "0")}m"
  end

  def list(v) = v.is_a?(Array) ? v : []
  def obj(v) = v.is_a?(Hash) ? v : {}
  def str(v) = v.is_a?(String) ? v : ""

  # day_totals reads a report's engaged seconds per date. A report from before
  # helios 0.4 has none, so its work blocks are added up, by UTC start date.
  def day_totals(report)
    report = obj(report)
    all = {}
    add = lambda do |date, engaged|
      seconds = count(engaged)
      all[date] = (all[date] || 0) + seconds if date.is_a?(String) && date.match?(/\A\d{4}-\d{2}-\d{2}\z/) && seconds > 0
    end
    if report["days"].is_a?(Array)
      report["days"].each { |d| add.call(obj(d)["date"], obj(d)["engaged_seconds"]) }
    elsif report["blocks"].is_a?(Array)
      report["blocks"].each do |b|
        start = Helios.parse_time(str(obj(b)["start"]))
        add.call(Helios.day_of(start), obj(b)["engaged_seconds"]) if start
      end
    end
    all.keys.sort.last(MAX_DAYS).to_h { |d| [d, all[d]] }
  end

  def js_string(v)
    case v
    when nil then "null"
    when Hash then "[object Object]"
    when Array then v.map { |x| x.nil? ? "" : js_string(x) }.join(",")
    when Float then v == v.round && v.finite? ? v.to_i.to_s : v.to_s
    else v.to_s
    end
  end

  # project_totals reads each project's engaged seconds from a report: {key => [name, seconds]}, its largest projects.
  def project_totals(report)
    report = obj(report)
    all = {}
    add = lambda do |project, engaged|
      p = obj(project)
      key = js_string(p["key"].nil? ? (p["name"].nil? ? "" : p["name"]) : p["key"])[0, 200]
      seconds = count(engaged)
      next if key.empty? || seconds == 0
      name = p["name"].nil? ? "" : js_string(p["name"])[0, 80]
      all[key] = [name.empty? ? key[0, 80] : name, (all[key]&.last || 0) + seconds]
    end
    list(report["projects"]).each { |p| add.call(obj(p)["project"], obj(p)["engaged_seconds"]) }
    list(report["blocks"]).each { |b| add.call(obj(b)["project"], obj(b)["engaged_seconds"]) } if all.empty?
    Timeline.stable_sort(all.to_a) { |(_, v)| -v[1] }.first(MAX_PROJECTS).to_h
  end

  # summarize counts what a report holds.
  def summarize(report, bytes)
    report = obj(report)
    d = { "bytes" => bytes, "blocks" => 0, "first_block" => nil, "last_block" => nil, "active_days" => 0, "project_count" => 0, "prompts" => 0, "skipped_prompts" => 0,
          "tokens_in" => 0, "tokens_out" => 0, "lines_added" => 0, "lines_removed" => 0, "lines_kept" => 0, "tools" => [] }
    tools = []
    list(report["blocks"]).each do |b|
      b = obj(b)
      d["blocks"] += 1
      start = Helios.parse_time(str(b["start"]))
      finish = Helios.parse_time(str(b["end"]))
      d["first_block"] = [d["first_block"] || start, start].min if start
      d["last_block"] = [d["last_block"] || finish, finish].max if finish
      %w[prompts tokens_in tokens_out lines_added lines_removed lines_kept].each { |k| d[k] += count(b[k]) }
      list(b["tools"]).each { |t| tools << js_string(t)[0, 40] if tools.uniq.size < 20 }
    end
    list(report["projects"]).each { |p| p = obj(p); d["skipped_prompts"] += count(p["noise_prompts"]) + count(p["repeat_prompts"]) + count(p["autopilot_prompts"]) }
    d["tools"] = tools.uniq.sort
    d["active_days"] = day_totals(report).size
    d["project_count"] = project_totals(report).size
    d
  end

  # day_changes lists the days whose totals differ between two reports, newest first.
  def day_changes(before, now)
    first = now.keys.min || ""
    (before.to_h.keys | now.keys).select { |date| date >= first }.map { |date| [date, before.to_h[date] || 0, now[date] || 0] }
      .reject { |_, was, is| was == is }.sort_by { |c| c[0] }.reverse
  end

  # project_changes lists the projects whose totals differ between two reports, the largest change first.
  def project_changes(before, now)
    was = before.to_h
    all = (was.keys | now.keys).map { |k| [now[k]&.first || was[k]&.first || k, was[k]&.last || 0, now[k]&.last || 0] }.reject { |_, a, b| a == b }
    all = Timeline.stable_sort(all) { |c| -(c[2] - c[1]).abs }
    out = { "projects" => all.first(MAX_PROJECT_CHANGES) }
    out["more_projects"] = all.length - MAX_PROJECT_CHANGES if all.length > MAX_PROJECT_CHANGES
    out
  end

  def parse_days(stored) = Helios.parse_stored(stored) || {}

  # past_added returns how many seconds a report added to days that were already over when the report before it was made.
  def past_added(before, now, before_generated_at)
    over = Helios.day_of(before_generated_at - DAY)
    first = now.keys.min or return 0
    added = (before.keys | now.keys).sum { |date| date >= first && date < over ? (now[date] || 0) - (before[date] || 0) : 0 }
    [0, added].max
  end

  def comparable?(e) = !e["prev_generated_at"].nil? && !e["prev_engaged_seconds"].nil? && e["prev_since"] == e["since"]

  # findings lists what is wrong with a stored report, in words for a reviewer.
  def findings(e)
    return rewrite_findings(Helios.parse_stored(e["detail"]).to_h) if e["event"] == "rewrite"
    out = []
    out << "Added #{dur(e["past_added_seconds"])} to days that had already ended." if (e["past_added_seconds"] || 0) > SLACK
    if comparable?(e) && !Helios.parse_stored(e["detail"]).to_h["cloud"]
      added = e["engaged_seconds"] - e["prev_engaged_seconds"]
      passed = (e["at"] - e["prev_generated_at"]) / 1000.0
      out << "Added #{dur(added)} active time, but only #{dur(passed)} elapsed since the previous report." if added > passed + WATCHED + SLACK
    end
    out
  end

  # rewrite_findings lists the records a forced sync moved from one project to another.
  def rewrite_findings(d)
    out = list(d["moved"]).map { |day, from, to, n| "#{day}: moved #{n} #{n == 1 ? "record" : "records"} from #{from.to_s.empty? ? "no project" : from} to #{to.to_s.empty? ? "no project" : to}." }
    out << "#{d["more_moved"]} more moves not listed." if d["more_moved"].to_i > 0
    out
  end

  # remarks lists what else a reviewer should know about a log row. None of it is a fault.
  def remarks(e)
    return [] if e["refusal"].to_s != ""
    if e["event"] == "rewrite"
      d = Helios.parse_stored(e["detail"]).to_h
      days = list(d["days"])
      out = []
      out << "Forced sync replaced #{d["replaced"]} #{d["replaced"] == 1 ? "record" : "records"} on #{days.length == 1 ? days[0] : "#{days.length} days (#{days.first} to #{days.last})"}." if d["replaced"].to_i > 0
      out << "Kept #{d["locked"]} #{d["locked"] == 1 ? "record" : "records"} unchanged: dated before the latest submission (#{Helios.iso(d["locked_before"])})." if d["locked"].to_i > 0
      return out
    end
    return ["Removed in Settings (#{dur(e["engaged_seconds"])})."] if e["event"] == "remove"
    return ["Account deleted in Settings (#{dur(e["engaged_seconds"])} total)."] if e["event"] == "delete"
    out = []
    out << "Counted from Amp cloud threads (clock not checked)." if Helios.parse_stored(e["detail"]).to_h["cloud"]
    if e["prev_generated_at"].nil?
      out << "First sync: #{dur(e["engaged_seconds"])} prior history (unchecked)." if e["engaged_seconds"] > 0
    elsif !comparable?(e)
      out << (e["prev_since"].to_s != "" ? "Covers #{e["since"].to_s.empty? ? "unknown window" : e["since"]} vs. previous #{e["prev_since"]}; can’t compare." :
        "Previous report predates this log; can’t compare.")
    elsif e["past_added_seconds"].nil?
      out << "Computer was removed and re-added; can’t compare."
    end
    if !e["prev_helios_version"].nil? && e["prev_helios_version"] != e["helios_version"]
      out << "helios version changed (#{e["prev_helios_version"].to_s.empty? ? "unknown" : e["prev_helios_version"]} → #{e["helios_version"].to_s.empty? ? "unknown" : e["helios_version"]}); past days may count differently."
    end
    out << (e["helios_version"].to_s.empty? ? "Unreleased unnamed build." : "Unreleased build: helios #{e["helios_version"]}.") unless e["helios_version"].to_s.match?(/\Av\d+\.\d+\.\d+\z/)
    out << "Made #{dur((e["at"] - e["generated_at"]) / 1000.0)} before it arrived." if !e["generated_at"].nil? && e["at"] - e["generated_at"] > 3_600_000
    out
  end

  # read_archive returns the rows of one archive of the log, oldest first.
  def read_archive(key)
    text = Store.get_text(key) or return []
    # Archives written before 0030_helios_names keep the old column names.
    text.split("\n").reject(&:empty?).map { |l| JSON.parse(l).transform_keys { |k| k.sub("teardrop_version", "helios_version") } }
  end

  def write_archive(key, rows) = Store.put_text(key, rows.map { |r| Helios.json(r) }.join("\n") + "\n")

  def stringify(row) = row.transform_keys(&:to_s)

  # archive moves a person's oldest log rows to storage once the database holds more than LOG_KEPT + ARCHIVE.
  def archive(user_id, n = nil)
    n ||= DB.first(*count_query(user_id))[:n]
    return if n <= LOG_KEPT + ARCHIVE
    rows = DB.all("SELECT * FROM account_log WHERE user_id = ? ORDER BY id LIMIT #{ARCHIVE}", user_id).map { |r| stringify(r) }
    first, last = rows.first&.dig("id"), rows.last&.dig("id")
    return if first.nil? || last.nil?
    # Outside the person's own prefix, so deleting their account keeps their log.
    key = "log/#{user_id}/#{first.to_s.rjust(15, "0")}-#{last}.ndjson.gz"
    write_archive(key, rows)
    unchecked = Hash.new(0)
    rows.each { |r| unchecked[r["computer_id"]] += r["engaged_seconds"] if r["refusal"] == "" && r["event"] != "remove" && r["prev_generated_at"].nil? && r["computer_id"] != "" }
    DB.batch([
      ["INSERT OR IGNORE INTO log_archives (user_id, key, first_id, last_id, rows, flagged, refused, unchecked, archived_at, first_at, last_at, computers) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
        user_id, key, first, last, rows.length, rows.count { |r| r["flagged"] != 0 }, rows.count { |r| r["refusal"] != "" }, JSON.generate(unchecked), Helios.now_ms,
        rows.map { |r| r["at"] }.min, rows.map { |r| r["at"] }.max, JSON.generate(rows.map { |r| r["computer_id"] }.reject(&:empty?).uniq)],
      ["DELETE FROM account_log WHERE user_id = ? AND id >= ? AND id <= ?", user_id, first, last]
    ])
  end

  # filter reads which of a person's log rows a reviewer asked for: show
  # (flagged or refused), computer (IDs split by commas), from and to (Unix
  # milliseconds, both kept), and order (oldest, or the newest first). A page
  # after the first starts past the row ID before, or with order=oldest after.
  def filter(params)
    ms = ->(k) { params[k].to_s.match?(/\A\d{1,15}\z/) ? params[k].to_i : nil }
    oldest = params["order"].to_s == "oldest"
    { show: params["show"].to_s, computers: params["computer"].to_s.split(",").map(&:strip).reject(&:empty?).uniq.first(50),
      from: ms.call("from") || 0, to: ms.call("to") || 2**53 - 1, oldest: oldest, cursor: ms.call(oldest ? "after" : "before") || (oldest ? 0 : 2**53 - 1) }
  end

  # filtered? says whether a reviewer narrowed the log at all, or asked past its first page.
  def filtered?(params) = %w[show computer from to order before after].any? { |k| params[k].to_s != "" }

  # keep? says whether a log row is one filter asks for.
  def keep?(r, f)
    (f[:oldest] ? r["id"] > f[:cursor] : r["id"] < f[:cursor]) && r["at"] >= f[:from] && r["at"] <= f[:to] &&
      (f[:computers].empty? || f[:computers].include?(r["computer_id"])) &&
      (f[:show] != "flagged" || r["flagged"] == 1) && (f[:show] != "refused" || r["refusal"] != "")
  end

  # page_query reads up to limit + 1 of the rows filter asks for that are still in the database, in its order.
  def page_query(user_id, f, limit)
    show = { "flagged" => "AND flagged = 1", "refused" => "AND refusal != ''" }[f[:show]] || ""
    [<<~SQL, user_id, f[:cursor], JSON.generate(f[:computers]), f[:from], f[:to]]
      SELECT * FROM account_log WHERE user_id = ?1 AND id #{f[:oldest] ? ">" : "<"} ?2 AND at >= ?4 AND at <= ?5
      	AND (?3 = '[]' OR computer_id IN (SELECT value FROM json_each(?3))) #{show}
      ORDER BY id #{f[:oldest] ? "ASC" : "DESC"} LIMIT #{limit + 1}
    SQL
  end

  # page returns up to limit + 1 of the rows filter asks for, from the
  # database and then from storage, in its order. Read page_query and
  # archives_query in the same trip first, with DB.prefetch.
  def page(user_id, f, limit)
    rows = DB.all(*page_query(user_id, f, limit)).map { |r| stringify(r) }
    # Archived rows are older than every row in the database.
    return rows if !f[:oldest] && rows.length > limit
    older = archived_rows(user_id, f, limit + 1 - (f[:oldest] ? 0 : rows.length))
    f[:oldest] ? (older + rows).first(limit + 1) : rows + older
  end

  # archived_rows returns up to limit of a person's archived log rows that filter asks for, in its order.
  # Archives whose counts or times show they hold none are not read.
  def archived_rows(user_id, f, limit)
    out = []
    archives = DB.all(*archives_query(user_id))
    (f[:oldest] ? archives.reverse : archives).each do |a|
      break if out.length >= limit
      next if f[:oldest] ? a[:last_id] <= f[:cursor] : a[:first_id] >= f[:cursor]
      next if (f[:show] == "flagged" && a[:flagged] == 0) || (f[:show] == "refused" && a[:refused] == 0)
      next if a[:first_at] && (a[:last_at] < f[:from] || a[:first_at] > f[:to])
      rows = read_archive(a[:key]).select { |r| keep?(r, f) }
      out.concat(f[:oldest] ? rows : rows.reverse)
    end
    out.first(limit)
  end

  # archives_query reads a person's log archives, the newest first.
  def archives_query(user_id) = ["SELECT key, first_id, last_id, first_at, last_at, rows, flagged, refused, unchecked, computers FROM log_archives WHERE user_id = ? ORDER BY last_id DESC", user_id]

  # row returns one log row by ID, from the database or its archive.
  def row(id)
    r = DB.first("SELECT * FROM account_log WHERE id = ?", id)
    return stringify(r) if r
    a = DB.first("SELECT key FROM log_archives WHERE first_id <= ? AND last_id >= ?", id, id)
    a && read_archive(a[:key]).find { |x| x["id"] == id }
  end

  # logged_computers_query reads the computers a person's log names that are still in the database.
  def logged_computers_query(user_id) = ["SELECT DISTINCT computer_id FROM account_log WHERE user_id = ? AND computer_id != ''", user_id]

  # logged_computers returns every computer a person's log names, archived rows too, without reading an archive.
  def logged_computers(user_id)
    ids = DB.all(*logged_computers_query(user_id)).map { |r| r[:computer_id] }
    DB.all(*archives_query(user_id)).each { |a| ids.concat(a[:computers] ? JSON.parse(a[:computers]) : JSON.parse(a[:unchecked]).keys) }
    ids.uniq
  end

  # archive_totals returns how many of a person's archived rows there are, flagged, and refused, and each computer's unchecked seconds in them.
  def archive_totals(user_id)
    rows = DB.all(*archives_query(user_id))
    unchecked = Hash.new(0)
    rows.each { |r| JSON.parse(r[:unchecked]).each { |c, s| unchecked[c] += s } }
    { entries: rows.sum { |r| r[:rows] }, flagged: rows.sum { |r| r[:flagged] }, refused: rows.sum { |r| r[:refused] }, unchecked: unchecked }
  end

  # entry returns the statement that adds e to a person's log. Given when, a
  # condition with ? for each of its values, the row is only added if it holds.
  def entry(user_id, e, condition = "1", *values)
    row = [user_id, *COLUMNS.drop(1).map { |c| e[c] }]
    ["INSERT INTO account_log (#{COLUMNS.join(", ")}) SELECT #{row.map { "?" }.join(", ")} WHERE #{condition}", *row, *values]
  end

  # removal returns the statement that notes the removal of one of a person's
  # computers. It must run before the computer is deleted.
  def removal(user_id, computer_id) = [<<~SQL, Helios.now_ms, user_id, computer_id]
    INSERT INTO account_log (user_id, at, event, computer_id, generated_at, helios_version, since, engaged_seconds)
    SELECT user_id, ?1, 'remove', id, generated_at, helios_version, since, engaged_seconds
    FROM computers WHERE user_id = ?2 AND id = ?3
  SQL

  # deletion returns the statement that notes the deletion of the account, with its computers' total.
  def deletion(user_id) = [<<~SQL, user_id, Helios.now_ms]
    INSERT INTO account_log (user_id, at, event, engaged_seconds)
    SELECT ?1, ?2, 'delete', COALESCE(SUM(engaged_seconds), 0) FROM computers WHERE user_id = ?1
  SQL

  # removed_report is the last report of a computer the person removed.
  def removed_report(user_id, computer_id) = DB.first(*removed_report_query(user_id, computer_id))
  def removed_report_query(user_id, computer_id) = ["SELECT generated_at, since, engaged_seconds, helios_version FROM account_log WHERE user_id = ? AND computer_id = ? AND event = 'remove' ORDER BY id DESC LIMIT 1", user_id, computer_id]

  # count_query counts a person's log rows that are not archived yet.
  def count_query(user_id) = ["SELECT COUNT(*) AS n FROM account_log WHERE user_id = ?", user_id]
end
