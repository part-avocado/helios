# What reviewers read. A reviewer gets the hours a person submitted
# (Submissions) and no more. Neoadmins and superadmins get everyone with an
# account, and one person's logged time, computers, and log. Who is which is in Staff.
module Review
  PEOPLE_LIMIT = 1000
  LOG_PAGE = 200
  # How many of the newest entries a person's page shows before the reviewer searches.
  LOG_LATEST = 5
  LOG_DOWNLOAD = 100_000
  # The longest a calendar day gets, when the clocks go back, in seconds.
  LONGEST_DAY = 25 * 3600
  FLAG_DAYS = 400

  # The Slack ID an account has, or had when it was deleted (Reports.delete_user).
  SLACK = "CASE WHEN u.deleted_at IS NULL THEN u.slack_id ELSE COALESCE(u.former_slack_id, '') END"
  # The accounts that have, or had when deleted, the Slack ID ?1.
  SAME_SLACK = "(u.slack_id = ?1 COLLATE NOCASE OR u.former_slack_id = ?1 COLLATE NOCASE)"

  module_function

  # people lists everyone with an account, those who synced most recently first.
  def people
    # One trip to the database: on Cloudflare each is a call through the bridge.
    results, rolled, twice, clouds = DB.batch([[<<~SQL], [<<~SQL2], [<<~SQL3], [<<~SQL4]]).map { |r| r[:rows] }
      SELECT u.id, u.slack_name AS name, #{SLACK} AS slack_id, u.created_at, u.deleted_at, COUNT(c.id) AS computers,
      	COALESCE(SUM(CASE WHEN c.since != 'records' THEN c.engaged_seconds ELSE 0 END), 0) AS engaged_seconds, MAX(c.synced_at) AS synced_at,
      	(SELECT COUNT(*) FROM account_log l WHERE l.user_id = u.id AND l.flagged = 1) + (SELECT COALESCE(SUM(a.flagged), 0) FROM log_archives a WHERE a.user_id = u.id) AS flagged,
      	EXISTS (SELECT 1 FROM bans b WHERE b.slack_id = #{SLACK} AND #{SLACK} != '' AND b.lifted_at IS NULL) AS banned
      FROM users u LEFT JOIN computers c ON c.user_id = u.id
      GROUP BY u.id ORDER BY synced_at DESC NULLS LAST, u.created_at DESC LIMIT #{PEOPLE_LIMIT}
    SQL
      SELECT user_id, SUM(witnessed_seconds + unwitnessed_seconds) AS n FROM prompt_days WHERE computer_id = '' GROUP BY user_id
    SQL2
      SELECT c.id, c.user_id, c.engaged_seconds, EXISTS (SELECT 1 FROM prompt_days p WHERE p.user_id = c.user_id AND p.computer_id = c.id) AS own
      FROM computers c WHERE c.since != 'records' AND c.user_id IN (SELECT DISTINCT user_id FROM prompt_days WHERE computer_id = '')
    SQL3
      SELECT DISTINCT user_id FROM prompt_days WHERE computer_id = 'cloud'
    SQL4
    by_id = results.to_h { |p| [p[:id], p] }
    rolled.each do |r|
      by_id[r[:user_id]][:engaged_seconds] += r[:n] if by_id[r[:user_id]]
    end
    cloudy = {}
    clouds.each do |r|
      cloudy[r[:user_id]] = Events.cloud_computer(r[:user_id])[:id] if by_id[r[:user_id]] && twice.any? { |c| c[:user_id] == r[:user_id] }
    end
    twice.each do |c|
      person = by_id[c[:user_id]]
      person[:engaged_seconds] -= c[:engaged_seconds] if person && (c[:own] == 1 || cloudy[c[:user_id]] == c[:id])
    end
    results
  end

  # lookup finds the person a reviewer asked for, by Slack user ID or, with
  # by_number, by account number. A Slack ID finds its account, or when it has
  # none, the latest account deleted with it.
  def lookup(params, by_number = true)
    id = by_number ? params["id"].to_s : ""
    slack = params["slack"].to_s.strip
    columns = "SELECT u.id, u.slack_name AS name, #{SLACK} AS slack_id, u.created_at, u.deleted_at FROM users u"
    who = if id.match?(/\A\d{1,15}\z/) then DB.first("#{columns} WHERE u.id = ?", id.to_i)
    elsif !slack.empty? then DB.first("#{columns} WHERE #{SAME_SLACK} ORDER BY u.deleted_at IS NOT NULL, u.id DESC LIMIT 1", slack)
    end
    raise Refusal.new(404, slack.empty? ? "No such person." : "No account found for Slack ID #{slack[0, 32]}.") unless who
    who
  end

  # accounts_query lists the other accounts with who's Slack ID: deleted ones, or the one it has now.
  def accounts_query(who) = ["SELECT u.id, u.created_at, u.deleted_at FROM users u WHERE ?1 != '' AND #{SAME_SLACK} AND u.id != ?2 ORDER BY u.id DESC", who[:slack_id], who[:id]]

  # with_commits adds to each project's work blocks the commits its computers reported, for the graphs.
  def with_commits(user_id, full)
    git = Git.project_commits(user_id)
    Reports.project_blocks(user_id).map do |p|
      p.merge(
        commit_checks: !Helios.env("GITHUB_TOKEN").empty?,
        commits: (git[p[:key]]&.dig(:commits) || []).map do |c|
          { t: c["t"], added: c["added"], removed: c["removed"], found: c.fetch("found", nil), author_t: c["author_t"], moved: Git.moved?(c), replaced: !c["replaced_by"].nil? }
            .merge(full ? { sha: c["sha"], login: c["login"], replaced_by: c["replaced_by"] } : {})
        end
      )
    end
  end

  # explain turns a log row into what a reviewer reads.
  def explain(e)
    e = e.transform_keys(&:to_s)
    row = e.except("report_key")
    row.merge("detail" => Helios.parse_stored(e["detail"]), "has_report" => !e["report_key"].nil?,
      "findings" => e["refusal"].to_s != "" ? [] : AccountLog.findings(e), "remarks" => AccountLog.remarks(e))
  end

  # dismiss clears the flag of one flagged log row, in the database or its
  # archive, and notes who dismissed it and when. Reviewers then see it as a
  # row that was never flagged; neoadmins and superadmins see who dismissed it.
  def dismiss(actor, id)
    at = Helios.now_ms
    return if DB.run("UPDATE account_log SET flagged = 0, dismissed_by = ?, dismissed_at = ? WHERE id = ? AND flagged = 1", actor.slack_id, at, id) > 0
    a = DB.first("SELECT key FROM log_archives WHERE first_id <= ?1 AND last_id >= ?1", id)
    rows = a ? AccountLog.read_archive(a[:key]) : []
    row = rows.find { |r| r["id"] == id && r["flagged"] == 1 }
    raise Refusal.new(404, "No flagged entry #{id}.") unless row
    row.merge!("flagged" => 0, "dismissed_by" => actor.slack_id, "dismissed_at" => at)
    AccountLog.write_archive(a[:key], rows)
    DB.run("UPDATE log_archives SET flagged = flagged - 1 WHERE key = ? AND flagged > 0", a[:key])
  end

  # full_log returns everything in one person's log that the filter in params asks for (see AccountLog.filter).
  def full_log(params)
    who = lookup(params)
    f = AccountLog.filter(params)
    rows = DB.prefetch([AccountLog.page_query(who[:id], f, LOG_DOWNLOAD), AccountLog.archives_query(who[:id])]) { AccountLog.page(who[:id], f, LOG_DOWNLOAD) }
    { person: who, downloaded_at: Helios.now_ms, log: rows.first(LOG_DOWNLOAD).map { |r| explain(r) } }
  end

  # entries returns a page of one person's log that the filter in params asks
  # for, and the row ID the next page starts past. It takes the person's
  # account number, so it reads the database once.
  def entries(params)
    id = params["id"].to_s
    raise Refusal.new(400, "Pass the account number as id.") unless id.match?(/\A\d{1,15}\z/)
    f = AccountLog.filter(params)
    rows = DB.prefetch([AccountLog.page_query(id.to_i, f, LOG_PAGE), AccountLog.archives_query(id.to_i)]) { AccountLog.page(id.to_i, f, LOG_PAGE) }
    log_page(rows, LOG_PAGE)
  end

  # log_page draws up to limit of rows for a reviewer, and where the next page starts.
  def log_page(rows, limit)
    page = rows.first(limit)
    { log: page.map { |r| explain(r) }, more: rows.length > limit ? page.last["id"] : nil }
  end

  # person returns what a neoadmin needs about one person: computers, findings, and a page of their log.
  def person(actor, params)
    if params["id"].to_s.empty? && !params["slack"].to_s.empty?
      slack = Staff.slack_id(params["slack"])
      unless DB.first("SELECT 1 AS y FROM users u WHERE #{SAME_SLACK}", slack)
        return { signed_in: false, person: { slack_id: slack }, access: Staff.access(actor, slack), bans: Staff.bans(slack) }
      end
    end
    who = lookup(params)
    # The latest few entries, until the reviewer searches the log.
    limit = AccountLog.filtered?(params) ? LOG_PAGE : LOG_LATEST
    f = AccountLog.filter(params)
    log_sql = AccountLog.page_query(who[:id], f, limit)
    counts_sql = ["SELECT COUNT(*) AS entries, COALESCE(SUM(flagged), 0) AS flagged, COALESCE(SUM(refusal != ''), 0) AS refused FROM account_log WHERE user_id = ?", who[:id]]
    unchecked_sql = [<<~SQL, who[:id]]
      SELECT COALESCE(SUM(engaged_seconds), 0) AS seconds FROM account_log
      WHERE user_id = ?1 AND refusal = '' AND event != 'remove' AND prev_generated_at IS NULL
      	AND computer_id IN (SELECT id FROM computers WHERE user_id = ?1)
    SQL
    # Everything below reads in this one trip.
    reads = [log_sql, counts_sql, unchecked_sql, *person_reads(who), Reports.capped_days_query(who[:id]), AccountLog.archives_query(who[:id]), AccountLog.logged_computers_query(who[:id]), submitted_query(who[:id])]
    reads.push(Staff.rank_query(who[:slack_id]), accounts_query(who)) if who[:slack_id] != ""
    DB.prefetch(reads) do
      log = AccountLog.page(who[:id], f, limit)
      counts = DB.first(*counts_sql)
      unchecked = DB.first(*unchecked_sql)
      their_computers = Reports.computers(who[:id])
      totals = Reports.person_totals(who[:id])
      capped = Reports.capped_days(who[:id])
      their_bans = who[:slack_id] != "" ? Staff.bans(who[:slack_id]) : []
      access = who[:slack_id] != "" ? Staff.access(actor, who[:slack_id]) : nil
      accounts = who[:slack_id] != "" ? DB.all(*accounts_query(who)) : []
      activity = params.key?("before") ? [] : with_commits(who[:id], true)
      archived = AccountLog.archive_totals(who[:id])
      archived_unchecked = their_computers.sum { |c| archived[:unchecked][c[:id]] || 0 }
      per_day = Hash.new(0)
      totals[:days].each { |c| c.each { |date, s| per_day[date] += s } }
      cut = capped.to_h { |d| [d[:day], d[:uncapped_seconds]] }
      impossible = (per_day.keys.select { |d| per_day[d] > LONGEST_DAY } | cut.keys).sort.reverse.map do |date|
        per_day[date] > LONGEST_DAY ? "#{date}: #{AccountLog.dur(per_day[date])} across computers (over 24h)." :
          "#{date}: #{AccountLog.dur(cut[date])} recorded (capped at 16h)."
      end
      {
        signed_in: true,
        person: who,
        access: access,
        # The person's other accounts: those they deleted, and the one they have now.
        accounts: accounts,
        computers: their_computers,
        # Computers the log names that the person removed, to pick in the log's filter.
        removed_computers: (AccountLog.logged_computers(who[:id]) - their_computers.map { |c| c[:id] }).sort,
        projects: totals[:projects],
        activity: activity,
        submissions: submitted(who[:id], true),
        bans: their_bans,
        counts: { entries: counts[:entries] + archived[:entries], flagged: counts[:flagged] + archived[:flagged], refused: counts[:refused] + archived[:refused] },
        unchecked_seconds: unchecked[:seconds] + archived_unchecked,
        impossible_days: impossible,
        **log_page(log, limit)
      }
    end
  end

  # person_reads are the reads person and summary both make through helpers, to prefetch in one trip.
  def person_reads(who)
    [Reports.computers_query(who[:id]), Reports.cloud_records_query(who[:id]), *Reports.person_totals_queries(who[:id]),
      Git.project_commits_query(who[:id]), *Reports.project_blocks_queries(who[:id]), Staff.bans_query(who[:slack_id])]
  end

  # summary returns what a reviewer may see of one person: who they are, whether they are banned or flagged, and the hours they submitted.
  def summary(params)
    who = lookup(params, false)
    flagged_sql = ["SELECT (SELECT COUNT(*) FROM account_log WHERE user_id = ?1 AND flagged = 1) + (SELECT COALESCE(SUM(flagged), 0) FROM log_archives WHERE user_id = ?1) AS n", who[:id]]
    DB.prefetch([flagged_sql, accounts_query(who), Staff.bans_query(who[:slack_id]), submitted_query(who[:id])]) do
      ban = Staff.bans(who[:slack_id]).find { |b| b[:active] }
      {
        limited: true,
        person: who.slice(:name, :slack_id, :created_at, :deleted_at),
        flagged_reports: DB.first(*flagged_sql)[:n],
        # How many other accounts with this Slack ID were deleted, which a neoadmin can read.
        deleted_accounts: DB.all(*accounts_query(who)).count { |a| a[:deleted_at] },
        ban: ban && { reason: ban[:reason], at: ban[:at] },
        submissions: submitted(who[:id], false)
      }
    end
  end

  def submitted_query(user_id) = ["SELECT * FROM submitted_hours WHERE user_id = ? ORDER BY submitted_at DESC", user_id]
  def submitted(user_id, full) = DB.all(*submitted_query(user_id)).map { |r| Submissions.shown(r, full).except(:days) }

  # submissions lists the hours one person submitted, the newest first, with what a reviewer needs to trust them.
  def submissions(level, params)
    who = lookup(params, level < 2)
    ban = who[:slack_id] != "" ? Staff.bans(who[:slack_id]).find { |b| b[:active] } : nil
    { person: who.slice(:slack_id, :name, :created_at, :deleted_at), ban: ban && { reason: ban[:reason], at: ban[:at] }, submissions: submitted(who[:id], level < 2) }
  end

  # submission is one submission, as a program reads it from the link the
  # person handed in, with the person, any ban, and the project's earlier submissions.
  def submission(level, id)
    r = Submissions.find(id) or raise Refusal.new(404, "No such submission.")
    who = DB.first("SELECT u.id, u.slack_name AS name, #{SLACK} AS slack_id, u.created_at, u.deleted_at FROM users u WHERE u.id = ?", r[:user_id])
    ban = who[:slack_id] != "" ? Staff.bans(who[:slack_id]).find { |b| b[:active] } : nil
    earlier = DB.all("SELECT * FROM submitted_hours WHERE user_id = ? AND project_key = ? AND submitted_at < ? ORDER BY submitted_at DESC", r[:user_id], r[:project_key], r[:submitted_at])
    {
      person: level < 2 ? who : who.except(:id),
      ban: ban && { reason: ban[:reason], at: ban[:at] },
      submission: Submissions.shown(r, level < 2).merge(sessions: submission_sessions(r)),
      earlier: earlier.map { |e| Submissions.shown(e, level < 2).except(:days) }
    }
  end

  # Group only the frozen records, without exposing session IDs or computer details.
  def submission_sessions(r)
    text = Store.get_text(r[:records_key]) or return nil
    records = text.each_line.filter_map do |line|
      next if line.strip.empty?
      rec = JSON.parse(line)
      rec unless rec["sha"]
    end
    Timeline.sessions_of(records).values.map do |list|
      uses = Hash.new(0)
      list.each { |rec| Hub.skills(rec["skills"]).each { |skill| uses[skill] += 1 } }
      skills = uses.sort_by { |s, n| [-n, s["name"], s["source"]] }.map { |s, n| s.merge("uses" => n) }
      { tool: list.first["tool"], first_at: list.map { |rec| rec["t"] }.min, skills: skills }
    end.sort_by { |s| -s[:first_at] }
  end

  # submission_records is the copy of the records a submission counted, for neoadmins.
  def submission_records(id)
    r = Submissions.find(id) or raise Refusal.new(404, "No such submission.")
    Store.get_text(r[:records_key]) or raise Refusal.new(404, "The records of this submission are missing.")
  end

  def day?(s) = s.match?(/\A\d{4}-\d{2}-\d{2}\z/) && !Helios.parse_time(s).nil?

  def project_name(key) = key.split(%r{[\\/]}).reject(&:empty?).last || key

  # stats is what neoadmins read through the protected API: one person's
  # logged time, witnessed and unwitnessed, from start to end, per project
  # and per day. Reviewers and the programs they run read submissions instead.
  def stats(level, params)
    raise Refusal.new(403, "Reviewers read submitted hours: GET /api/review/submissions?slack=<Slack ID>, or the submission link the person handed in.") if level > 1
    who = lookup(params)
    start = params["start"].presence || "0000-01-01"
    finish = params["end"].presence || "9999-12-31"
    { "start" => start, "end" => finish }.each { |name, v| raise Refusal.new(400, "Invalid #{name} date (use YYYY-MM-DD).") unless day?(v) }
    raise Refusal.new(400, "start is after end.") if start > finish
    wanted = params["project"].to_s.split(",").map(&:strip).reject(&:empty?)
    picked = ->(key) { wanted.empty? || wanted.include?(project_name(key)) || wanted.include?(key) }
    # The person's hub writes what it holds first, so the answer is up to the moment.
    Hub.for(who[:id]).flush
    rows = DB.all("SELECT day, witnessed_seconds, unwitnessed_seconds, prompts, projects, uncapped_seconds FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day BETWEEN ? AND ? ORDER BY day", who[:id], start, finish)
    their_bans = who[:slack_id] != "" ? Staff.bans(who[:slack_id]) : []
    projects = {}
    days = []
    rows.each do |row|
      theirs = JSON.parse(row[:projects]).select { |key, _| picked.call(key) }
      theirs.each do |key, (w, u, pr)|
        p = (projects[key] ||= { key: key, name: project_name(key), witnessed_seconds: 0, unwitnessed_seconds: 0, prompts: 0, first_day: row[:day], last_day: row[:day] })
        p[:witnessed_seconds] += w
        p[:unwitnessed_seconds] += u
        p[:prompts] += pr
        p[:last_day] = row[:day]
      end
      sum = ->(i) { theirs.sum { |_, v| v[i] } }
      day = wanted.any? ? { date: row[:day], witnessed_seconds: sum.call(0), unwitnessed_seconds: sum.call(1), prompts: sum.call(2) } :
        { date: row[:day], witnessed_seconds: row[:witnessed_seconds], unwitnessed_seconds: row[:unwitnessed_seconds], prompts: row[:prompts] }
      next unless day[:witnessed_seconds] != 0 || day[:unwitnessed_seconds] != 0 || day[:prompts] != 0
      days << (row[:uncapped_seconds] ? day.merge(uncapped_seconds: row[:uncapped_seconds]) : day)
    end
    ban = their_bans.find { |b| b[:active] }
    total = ->(k) { days.sum { |d| d[k] } }
    out = {
      person: who.slice(:slack_id, :name, :created_at, :deleted_at),
      ban: ban && { reason: ban[:reason], at: ban[:at] },
      start: params["start"].presence,
      end: params["end"].presence,
      witnessed_seconds: total.call(:witnessed_seconds),
      unwitnessed_seconds: total.call(:unwitnessed_seconds),
      prompts: total.call(:prompts),
      projects: Timeline.stable_sort(projects.values) { |p| -p[:witnessed_seconds] },
      days: days
    }
    out[:flags] = record_flags(who[:id], days, picked) if params["flags"] == "true"
    out
  end

  # record_flags reads the records of the days given, of the projects picked, and flags them.
  def record_flags(user_id, days, picked)
    raise Refusal.new(400, "Flags cover at most #{FLAG_DAYS} days (requested #{days.length}).") if days.length > FLAG_DAYS
    recs = []
    days.each do |d|
      text = Store.get_text(Hub.day_key(user_id, d[:date])) or next
      text.split("\n").reject(&:empty?).each { |line| r = JSON.parse(line); recs << r if picked.call(r["project"]) }
    end
    Timeline.flags(recs, days.map { |d| { day: d[:date], witnessed_seconds: d[:witnessed_seconds], uncapped_seconds: d[:uncapped_seconds] } })
  end
end
