# Signed reports from `helios sync` and `helios export`: checking them,
# storing the latest one of each computer, and reading them back. Every report
# is also kept as it arrived, in object storage, for reviewers.
module Reports
  # The largest report accepted, the same as the Go server.
  MAX_REPORT_BYTES = 16 << 20
  CLOCK_SKEW = 5 * 60_000
  KEY_LIFETIME = 7 * 86_400_000
  REPORT_BYTES_PER_DAY = 16 * MAX_REPORT_BYTES
  KEPT_FORGED = 20
  # The name records from cloud sessions are kept under, and the ID of the computer they are shown as.
  CLOUD = "cloud"
  # The `since` of a computer that sends records, not reports.
  RECORDS = "records"
  BLOCKS_PER_PROJECT = 4000
  BLOCKS_PER_COMPUTER = 12_000
  FORGET_DAYS = 30

  # A refusal that reviewers should see, because the helios CLI never causes it.
  class FlaggedRefusal < Refusal; end
  # A report whose key does not match its contents.
  class ForgedRefusal < FlaggedRefusal; end

  module_function

  def refuse(why) = Refusal.new(400, why)

  # store checks a signed report the way `helios` itself does and keeps it as
  # the latest report of the computer that signed it. It returns the
  # computer's ID. Stored or refused, the report goes in the person's log.
  def store(user, body, event)
    entry = { "at" => Helios.now_ms, "event" => event, "computer_id" => "", "refusal" => "", "flagged" => 0, "generated_at" => nil, "helios_version" => "", "since" => "",
              "engaged_seconds" => 0, "prev_generated_at" => nil, "prev_since" => nil, "prev_engaged_seconds" => nil, "prev_helios_version" => nil,
              "past_added_seconds" => nil, "detail" => nil, "report_key" => nil }
    begin
      store!(user, body, entry)
    rescue Refusal => e
      refused = entry.merge("refusal" => e.message, "flagged" => e.is_a?(FlaggedRefusal) ? 1 : 0, "prev_generated_at" => nil, "prev_since" => nil,
                            "prev_engaged_seconds" => nil, "prev_helios_version" => nil, "past_added_seconds" => nil)
      logged = DB.batch([AccountLog.entry(user.id, refused), AccountLog.count_query(user.id)])
      if e.is_a?(ForgedRefusal)
        begin
          drop_old_forged(user.id, e.message)
        rescue => err
          Rails.logger.error("could not drop old forged reports: #{err.message}")
        end
      end
      archive_log(user.id, logged.last[:rows].first[:n])
      raise
    end
  end

  # archive_log archives a person's oldest log rows once there are enough; n is how many there are, when known.
  def archive_log(user_id, n = nil)
    AccountLog.archive(user_id, n)
  rescue => e
    Rails.logger.error("could not archive the log: #{e.message}")
  end

  # drop_old_forged deletes the kept copies of all but a person's newest KEPT_FORGED reports whose key didn't match.
  def drop_old_forged(user_id, refusal)
    rows = DB.all("SELECT id, report_key FROM account_log WHERE user_id = ? AND refusal = ? AND report_key IS NOT NULL ORDER BY id DESC LIMIT 200 OFFSET #{KEPT_FORGED}", user_id, refusal)
    return if rows.empty?
    Store.delete(rows.map { |r| r[:report_key] })
    DB.run("UPDATE account_log SET report_key = NULL WHERE user_id = ?1 AND id IN (SELECT value FROM json_each(?2))", user_id, JSON.generate(rows.map { |r| r[:id] }))
  end

  def store!(user, body, entry)
    signed = JSON.parse(body) rescue nil
    payload_text = signed.is_a?(Hash) && signed["v"] == 1 && signed["payload"].is_a?(String) && signed["key"].is_a?(String) ? signed["payload"] : nil
    p = payload_text && (JSON.parse(payload_text) rescue nil)
    raise refuse("Not a signed helios report. Run: helios export -o stats.json") unless p.is_a?(Hash)
    raise refuse("Old submission format. Submissions are no longer accepted.") if p["kind"].is_a?(String) ? p["kind"] != "" : !!p["kind"]
    public_key = Helios.from_b64url(p["account"].is_a?(String) ? p["account"] : "")
    signature = Helios.from_b64url(signed["key"])
    bytes = payload_text.b
    valid = false
    if public_key&.bytesize == 32 && signature&.bytesize == 64
      valid = begin
        OpenSSL::PKey.new_raw_public_key("ED25519", public_key).verify(nil, signature, bytes)
      rescue OpenSSL::PKey::PKeyError
        false
      end
    end
    id = public_key&.bytesize == 32 ? Helios.computer_id(public_key) : ""
    now = entry["at"]
    generated = Helios.parse_time(p["generated_at"].is_a?(String) ? p["generated_at"] : "")
    report = p["report"].is_a?(Hash) ? p["report"] : nil
    engaged_n = Helios.js_number(report&.dig("engaged_seconds"))
    engaged = engaged_n.is_a?(Numeric) && engaged_n.finite? ? Timeline.js_round(engaged_n) : 0
    # helios v1.3.0 and older name the version teardrop_version.
    version = p.key?("helios_version") ? p["helios_version"] : p["teardrop_version"]
    version = AccountLog.js_string(version.nil? ? "" : version)[0, 64]
    since = AccountLog.js_string(p["since"].nil? ? "" : p["since"])[0, 32]
    held = AccountLog.summarize(report, bytes.bytesize)
    cap = Helios.setting("REPORT_BYTES_PER_DAY", REPORT_BYTES_PER_DAY)
    # What the checks below need, read in one trip: on Cloudflare each is a trip through the Worker.
    # A computer a deleted account holds is stored under the computer's alias, as are the records it sends (Hub#named).
    aka = computer_alias(user.id, id)
    today, owners, sends, removed, removed_aka = DB.batch([
      ["SELECT COALESCE(SUM(json_extract(detail, '$.bytes')), 0) AS n FROM account_log WHERE user_id = ? AND at > ? AND event IN ('sync', 'upload')", user.id, now - 86_400_000],
      [<<~SQL, id, aka],
        SELECT c.id, c.user_id, c.public_key, c.generated_at, c.engaged_seconds, c.helios_version, c.since, c.days, c.projects, c.report_key,
        	(SELECT deleted_at IS NOT NULL FROM users WHERE id = c.user_id) AS gone
        FROM computers c WHERE c.id IN (?1, ?2)
      SQL
      ["SELECT 1 AS yes FROM prompt_days WHERE user_id = ?1 AND computer_id IN (?2, ?3) LIMIT 1", user.id, id, aka],
      AccountLog.removed_report_query(user.id, id),
      AccountLog.removed_report_query(user.id, aka)
    ]).map { |r| r[:rows] }
    today, sends, removed = today.first, sends.first, removed.first
    if owners.any? { |c| c[:id] == id && c[:gone] == 1 }
      id = aka
      removed = removed_aka.first
    end
    existing = owners.find { |c| c[:id] == id }&.except(:id, :gone)
    raise Refusal.new(429, "Daily report limit reached. Try again tomorrow.", { "Retry-After" => "3600" }) if (today&.dig(:n) || 0) + bytes.bytesize > cap
    entry.merge!("computer_id" => id, "generated_at" => generated, "helios_version" => version, "since" => since, "engaged_seconds" => engaged, "detail" => Helios.json(held))
    # Refused or not, it is kept as it arrived, written while the rest goes on.
    entry["report_key"] = kept_key = report_key(user.id, id, now)
    kept = Bridge.background { Store.put_text(kept_key, body) }
    raise ForgedRefusal.new(400, "Invalid report signature (contents modified).") unless valid && public_key
    raise FlaggedRefusal.new(400, "Retired cloud key. Cloud threads are counted on the server.") if id == Events.cloud_computer(user.id)[:id]

    expires = Helios.parse_time(p["expires_at"].is_a?(String) ? p["expires_at"] : "")
    raise refuse("Report timestamp is in the future. Check your computer’s clock.") unless generated && generated <= now + CLOCK_SKEW
    raise refuse("Report key expired. Run helios sync or export a new file.") unless expires && now < expires
    raise FlaggedRefusal.new(400, "Report key lifetime exceeds the allowed limit.") if expires - generated > KEY_LIFETIME
    blocks = report && report["blocks"].is_a?(Array) ? report["blocks"] : []
    if blocks.any? { |b| (e = Helios.parse_time(b.is_a?(Hash) && b["end"].is_a?(String) ? b["end"] : "")).nil? || e > generated + CLOCK_SKEW }
      raise refuse("Report contains activity dated after it was created.")
    end

    taken = FlaggedRefusal.new(409, "This computer is linked to another account. Remove it in Settings → Sources, then sync again.")
    stale = Refusal.new(409, "A newer report already exists for this computer.")
    existing_key = existing && existing[:user_id] == user.id ? existing[:report_key] : nil
    if sends || (existing && existing[:user_id] == user.id && existing[:since] == RECORDS)
      raise Refusal.new(409, "This computer already syncs live, so manual reports aren’t needed.")
    end
    named = existing && existing[:user_id] != user.id && existing[:public_key] == "" && existing[:since] == RECORDS ? existing : nil
    raise taken if existing && !named && (existing[:user_id] != user.id || existing[:public_key] != p["account"])
    raise stale if existing && !named && existing[:generated_at] >= generated
    if named
      DB.run("DELETE FROM computers WHERE id = ? AND user_id = ? AND public_key = ''", id, named[:user_id])
      existing = nil
    end

    days = AccountLog.day_totals(report)
    projects = AccountLog.project_totals(report)
    before = existing || removed
    if before
      entry["prev_generated_at"] = before[:generated_at]
      entry["prev_since"] = before[:since]
      entry["prev_engaged_seconds"] = before[:engaged_seconds]
      entry["prev_helios_version"] = before[:helios_version]
      entry["past_added_seconds"] = AccountLog.past_added(AccountLog.parse_days(existing[:days]), days, existing[:generated_at]) if existing && existing[:days] != "" && existing[:since] == since
    end
    comparable = existing && existing[:days] != "" && existing[:since] == since ? existing : nil
    detail = held.merge("full" => !comparable, "days" => AccountLog.day_changes(comparable && AccountLog.parse_days(comparable[:days]), days))
    detail.merge!(AccountLog.project_changes(comparable && Helios.parse_stored(comparable[:projects]), projects)) if !comparable || comparable[:projects] != ""
    entry["detail"] = Helios.json(detail)
    entry["flagged"] = AccountLog.findings(entry).any? ? 1 : 0

    # The latest report lives in storage alone, under a name of its own.
    latest_key = "#{user.id}/latest/#{id}-#{signed["key"][0, 16]}.json.gz"
    Store.put_text(latest_key, payload_text)
    results = DB.batch([
      [<<~SQL, id, user.id, p["account"], signed["key"], generated, now, version, engaged, since, Helios.json(days), Helios.json(projects), Helios.json(block_table(report)), latest_key, week_table(report, generated)],
        INSERT INTO computers (id, user_id, public_key, signature, generated_at, synced_at, helios_version, engaged_seconds, since, days, projects, blocks, report_key, week)
        VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14)
        ON CONFLICT (id) DO UPDATE SET signature = excluded.signature, generated_at = excluded.generated_at,
        	synced_at = excluded.synced_at, helios_version = excluded.helios_version, engaged_seconds = excluded.engaged_seconds,
        	since = excluded.since, days = excluded.days, projects = excluded.projects, blocks = excluded.blocks, report_key = excluded.report_key, week = excluded.week
        WHERE computers.user_id = excluded.user_id AND computers.public_key = excluded.public_key
        	AND computers.generated_at < excluded.generated_at
      SQL
      ["DELETE FROM report_chunks WHERE computer_id = ?1 AND EXISTS (SELECT 1 FROM computers WHERE id = ?1 AND signature = ?2)", id, signed["key"]],
      AccountLog.entry(user.id, entry, "EXISTS (SELECT 1 FROM computers WHERE id = ? AND signature = ?)", id, signed["key"]),
      AccountLog.count_query(user.id)
    ])
    archive_log(user.id, results.last[:rows].first[:n])
    if results[0][:changes] == 0
      Store.delete(latest_key)
      raise stale
    end
    Store.delete(existing_key) if existing_key && existing_key != latest_key
    id
  ensure
    # The reply, and a refusal's log entry, wait until the copy is kept.
    Bridge.wait(kept) if kept
  end

  # report_key names where a report is kept exactly as it arrived, compressed.
  def report_key(user_id, computer_id, at) = "#{user_id}/#{computer_id.empty? ? "unknown" : computer_id}/#{Helios.iso(at)}-#{SecureRandom.uuid[0, 8]}.json.gz"

  def gunzip_text(key) = Store.get_text(key)

  # kept_report_json returns the report behind one log row exactly as it was signed, or nil.
  def kept_report_json(entry_id)
    return nil unless entry_id.to_s.match?(/\A\d{1,15}\z/)
    row = AccountLog.row(entry_id.to_i)
    text = row && row["report_key"] && Store.get_text(row["report_key"])
    return nil unless text
    signed = JSON.parse(text)
    about = Helios.json("entry" => entry_id.to_i, "id" => row["computer_id"], "user_id" => row["user_id"], "synced_at" => row["at"], "refusal" => row["refusal"], "signature" => signed["key"])
    "#{about[0..-2]},\"report\":#{signed["payload"]}}"
  end

  # reports_json returns the latest report of each of a person's computers, as JSON text.
  # Each computer's report is made as latest_payload makes it, but what they
  # are made from is read in one trip: on Cloudflare each trip goes through
  # the Worker, so a trip per computer made the dashboard take seconds.
  # With skip_duplicate, the old Amp-cloud computer is left out when the same
  # time is in the records.
  def reports_json(user_id, skip_duplicate = false)
    list = DB.all(*reports_list_query(user_id, skip_duplicate))
    cloud = cloud_records(user_id)
    # Day totals, or an old report's chunks; a report in storage is read from there.
    read = list.reject { |c| c[:since] != RECORDS && c[:report_key] }.map do |c|
      c[:since] == RECORDS ? record_days_query(user_id, c[:id], true) : ["SELECT data FROM report_chunks WHERE computer_id = ? ORDER BY seq", c[:id]]
    end
    read << record_days_query(user_id, CLOUD, true) if cloud
    read = DB.batch(read).map { |r| r[:rows] }
    items = list.filter_map do |c|
      payload = if c[:since] == RECORDS then payload_of_days(read.shift, c[:synced_at])
      elsif c[:report_key] then Store.get_text(c[:report_key])
      else (chunks = read.shift).empty? ? nil : chunks.map { |r| r[:data] }.join
      end
      payload && "{\"id\":#{JSON.generate(c[:id])},\"synced_at\":#{c[:synced_at]},\"report\":#{payload}}"
    end
    items << "{\"id\":\"#{CLOUD}\",\"synced_at\":#{cloud[:synced_at]},\"report\":#{payload_of_days(read.shift, cloud[:synced_at])}}" if cloud
    "[#{items.join(",")}]"
  end

  def reports_list_query(user_id, skip_duplicate)
    [<<~SQL, user_id, skip_duplicate ? 1 : 0, Events.cloud_computer(user_id)[:id]]
      SELECT id, synced_at, since, report_key FROM computers WHERE user_id = ?1
      AND id != CASE WHEN ?2 AND EXISTS (SELECT 1 FROM prompt_days WHERE user_id = ?1 AND computer_id = 'cloud') THEN ?3 ELSE '' END ORDER BY id
    SQL
  end

  # dashboard_reads are what dashboard_json and dashboard_input read before
  # the reports themselves, to prefetch in one trip.
  def dashboard_reads(user_id) = [reports_list_query(user_id, true), cloud_records_query(user_id), *person_totals_queries(user_id)]

  # dashboard_json is a person's latest reports and day totals, as the members of a JSON object (GET /api/report).
  def dashboard_json(user_id)
    DB.prefetch(dashboard_reads(user_id)) do
      per_day = account_days(user_id)
      days = per_day.keys.sort.map { |d| { "date" => d, "engaged_seconds" => per_day[d] } }
      "\"days\":#{Helios.json(days)},\"computers\":#{reports_json(user_id, true)}"
    end
  end

  # dashboard_input is what Dashboard adds up for a person: each computer's
  # id and when it last synced, every work block in their latest reports, and
  # the account's day totals, where time on two computers at once counts once.
  def dashboard_input(user_id)
    DB.prefetch(dashboard_reads(user_id)) do
      computers = JSON.parse(reports_json(user_id, true))
      blocks = computers.flat_map do |c|
        report = c["report"].is_a?(Hash) ? c["report"]["report"] : nil
        Dashboard.blocks(report.is_a?(Hash) ? report["blocks"] : nil)
      end
      [computers.map { |c| { "id" => c["id"], "synced_at" => c["synced_at"] } }, blocks, account_days(user_id)]
    end
  end

  # account_days adds up a person's engaged seconds by date, from every computer and their records.
  def account_days(user_id)
    per_day = Hash.new(0)
    person_totals(user_id)[:days].each { |c| c.each { |date, s| per_day[date] += s } }
    per_day
  end

  def cloud_records(user_id)
    row = DB.first(*cloud_records_query(user_id))
    row[:n] > 0 ? { synced_at: row[:synced_at], engaged_seconds: row[:engaged_seconds] } : nil
  end

  def cloud_records_query(user_id) = ["SELECT COUNT(*) AS n, COALESCE(SUM(witnessed_seconds + unwitnessed_seconds), 0) AS engaged_seconds, COALESCE(MAX(updated_at), 0) AS synced_at FROM prompt_days WHERE user_id = ? AND computer_id = ?", user_id, CLOUD]

  def latest_payload(computer_id)
    row = DB.first("SELECT user_id, report_key, since, synced_at FROM computers WHERE id = ?", computer_id)
    return record_payload(row[:user_id], computer_id, row[:synced_at]) if row && row[:since] == RECORDS
    return Store.get_text(row[:report_key]) if row && row[:report_key]
    rows = DB.all("SELECT data FROM report_chunks WHERE computer_id = ? ORDER BY seq", computer_id)
    rows.empty? ? nil : rows.map { |r| r[:data] }.join
  end

  def record_days(user_id, computer_id, blocks = false) = DB.all(*record_days_query(user_id, computer_id, blocks))

  # record_days_query is record_days as a statement, to read in a batch with others.
  def record_days_query(user_id, computer_id, blocks = false)
    ["SELECT day, witnessed_seconds + unwitnessed_seconds AS s, projects, #{blocks ? "blocks, " : ""}updated_at FROM prompt_days WHERE user_id = ? AND computer_id = ? ORDER BY day DESC LIMIT 400", user_id, computer_id]
  end

  def name_of(key) = (key.split(%r{[\\/]}).reject(&:empty?).last || "")[0, 80].then { |n| n.empty? ? "unnamed" : n }

  # record_payload makes, from a computer's day totals and work blocks, the same shape of payload a synced report has.
  def record_payload(user_id, computer_id, synced_at) = payload_of_days(record_days(user_id, computer_id, true), synced_at)

  # payload_of_days is record_payload from day totals already read, with their blocks.
  def payload_of_days(rows, synced_at)
    projects = Hash.new(0)
    blocks = []
    rows.each do |d|
      JSON.parse(d[:projects]).each { |key, (w, u)| projects[key] += w + u }
      JSON.parse(d[:blocks]).each do |start, finish, engaged, prompts, tin, tout, added, removed, key, tools, cached, tool_seconds, skills|
        blocks << { "project" => { "key" => key, "name" => name_of(key) }, "start" => Helios.iso(start), "end" => Helios.iso(finish), "engaged_seconds" => engaged, "prompts" => prompts,
                    "tokens_in" => tin, "tokens_out" => tout, "tokens_cached" => cached || 0, "lines_added" => added, "lines_removed" => removed, "lines_kept" => 0,
                    "tools" => tools.to_s.empty? ? [] : tools.split(","), "tool_seconds" => tool_seconds || {},
                    "skills" => (skills || []).map { |name, source, uses| { "name" => name, "source" => source, "uses" => uses } } }
      end
    end
    report = {
      "engaged_seconds" => rows.sum { |d| d[:s] },
      "days" => rows.select { |d| d[:s] > 0 }.map { |d| { "date" => d[:day], "engaged_seconds" => d[:s] } }.reverse,
      "projects" => projects.map { |key, s| { "project" => { "key" => key, "name" => name_of(key) }, "engaged_seconds" => s } },
      "blocks" => blocks.reverse
    }
    Helios.json("account" => "", "generated_at" => Helios.iso(synced_at), "since" => RECORDS, "helios_version" => RECORDS, "report" => report)
  end

  def limit_blocks(stored)
    newest = Timeline.stable_sort(stored.values.flat_map { |p| p[4] }) { |b| b[0] }.last(BLOCKS_PER_COMPUTER).first&.first || 0
    stored.each_value { |p| p[4] = Timeline.stable_sort(p[4].select { |b| b[0] >= newest }) { |b| b[0] }.last(BLOCKS_PER_PROJECT) }
    stored
  end

  # stored_blocks gathers the work blocks in a computer's day totals by project.
  def stored_blocks(days)
    stored = {}
    days.each do |d|
      (Helios.parse_stored(d[:blocks]) || []).each do |start, finish, engaged, prompts, tin, tout, added, removed, key|
        p = (stored[key] ||= [name_of(key), start, finish, 0, []])
        p[1] = [p[1], start].min
        p[2] = [p[2], finish].max
        p[3] += engaged
        p[4] << [start, finish, engaged, prompts, tin, tout, added, removed, 0]
      end
    end
    limit_blocks(stored)
  end

  # refresh_record_computer updates the computers row of a computer that sends records from its day totals.
  def refresh_record_computer(user_id, computer_id)
    return unless computer_id.match?(/\Atd-[0-9a-f]{12}\z/)
    rows = record_days(user_id, computer_id, true)
    old = DB.first("SELECT user_id, report_key FROM computers WHERE id = ?", computer_id)
    return if rows.empty? || (old && old[:user_id] != user_id)
    days = {}
    projects = {}
    rows.each do |d|
      days[d[:day]] = d[:s] if d[:s] > 0
      JSON.parse(d[:projects]).each { |key, (w, u)| projects[key] = [name_of(key), (projects[key]&.last || 0) + w + u] if w + u > 0 }
    end
    synced = rows.map { |d| d[:updated_at] }.max
    DB.run(<<~SQL, computer_id, user_id, synced, RECORDS, rows.sum { |d| d[:s] }, Helios.json(days), Helios.json(projects), Helios.json(stored_blocks(rows)), week_of_days(rows, synced))
      INSERT INTO computers (id, user_id, public_key, signature, generated_at, synced_at, helios_version, engaged_seconds, since, days, projects, blocks, report_key, week)
      VALUES (?1, ?2, '', '', ?3, ?3, ?4, ?5, ?4, ?6, ?7, ?8, NULL, ?9)
      ON CONFLICT (id) DO UPDATE SET generated_at = excluded.generated_at, synced_at = excluded.synced_at, helios_version = excluded.helios_version,
      	engaged_seconds = excluded.engaged_seconds, since = excluded.since, days = excluded.days, projects = excluded.projects, blocks = excluded.blocks, report_key = NULL, week = excluded.week
      WHERE computers.user_id = excluded.user_id
    SQL
    Store.delete(old[:report_key]) if old&.dig(:report_key)
  end

  # computer_report_json returns the latest report of one computer exactly as it was signed, or nil.
  def computer_report_json(computer_id)
    first = DB.first("SELECT user_id, synced_at, signature FROM computers WHERE id = ?", computer_id)
    payload = first && latest_payload(computer_id)
    return nil unless payload
    about = Helios.json("id" => computer_id, "user_id" => first[:user_id], "synced_at" => first[:synced_at], "signature" => first[:signature])
    "#{about[0..-2]},\"report\":#{payload}}"
  end

  # person_totals adds up a person's time: their synced reports and the account's rollup of its records.
  # The old Amp-cloud computer is left out when the same time is in the records, as duplicate_cloud says, decided in the query so it all takes one trip.
  def person_totals(user_id)
    rows, rolled = DB.batch(person_totals_queries(user_id)).map { |r| r[:rows] }
    all = {}
    add = ->(key, name, seconds) { (all[key] ||= { key: key, name: name, engaged_seconds: 0 })[:engaged_seconds] += seconds }
    rows.each { |c| (Helios.parse_stored(c[:projects]) || {}).each { |key, (name, seconds)| add.call(key, name, seconds) } }
    days = {}
    rolled.each do |d|
      days[d[:day]] = d[:s] if d[:s] > 0
      JSON.parse(d[:projects]).each { |key, (w, u)| add.call(key, name_of(key), w + u) if w + u > 0 }
    end
    {
      engaged_seconds: rows.sum { |c| c[:engaged_seconds] } + rolled.sum { |d| d[:s] },
      days: [*rows.map { |c| AccountLog.parse_days(c[:days]) }, days],
      projects: Timeline.stable_sort(all.values) { |p| -p[:engaged_seconds] }
    }
  end

  def person_totals_queries(user_id)
    [[<<~SQL, user_id, RECORDS, Events.cloud_computer(user_id)[:id]], record_days_query(user_id, "")]
      SELECT engaged_seconds, days, projects FROM computers WHERE user_id = ?1 AND since != ?2
      AND id != CASE WHEN EXISTS (SELECT 1 FROM prompt_days WHERE user_id = ?1 AND computer_id = 'cloud') THEN ?3 ELSE '' END
      AND NOT EXISTS (SELECT 1 FROM prompt_days p WHERE p.user_id = ?1 AND p.computer_id = computers.id)
    SQL
  end

  def person_days(user_id) = person_totals(user_id)[:days]
  def person_projects(user_id) = person_totals(user_id)[:projects]
  def person_engaged(user_id) = person_totals(user_id)[:engaged_seconds]

  # capped_days lists the days a person's records added up to more than the 16 hours a day is credited.
  def capped_days(user_id) = DB.all(*capped_days_query(user_id))
  def capped_days_query(user_id) = ["SELECT day, uncapped_seconds FROM prompt_days WHERE user_id = ? AND computer_id = '' AND uncapped_seconds IS NOT NULL ORDER BY day DESC LIMIT 400", user_id]

  # block_table reads a report's work blocks into what the computers table keeps.
  def block_table(report)
    n = ->(v) { x = Helios.js_number(v); x.is_a?(Numeric) && x.finite? && x > 0 ? Timeline.js_round(x) : 0 }
    out = {}
    rows = []
    (report.is_a?(Hash) && report["blocks"].is_a?(Array) ? report["blocks"] : []).each do |b|
      b = AccountLog.obj(b)
      p = AccountLog.obj(b["project"])
      key = AccountLog.js_string(p["key"].nil? ? (p["name"].nil? ? "" : p["name"]) : p["key"])[0, 200]
      start = Helios.parse_time(AccountLog.js_string(b["start"].nil? ? "" : b["start"]))
      finish = Helios.parse_time(AccountLog.js_string(b["end"].nil? ? "" : b["end"]))
      next if key.empty? || start.nil? || finish.nil? || finish < start
      name = (p["name"].nil? ? "" : AccountLog.js_string(p["name"]))[0, 80]
      name = (key.split(%r{[\\/]}).reject(&:empty?).last || "")[0, 80] if name.empty?
      name = "unnamed" if name.empty?
      project = (out[key] ||= [name, start, finish, 0, []])
      engaged = n.call(b["engaged_seconds"])
      project[1] = [project[1], start].min
      project[2] = [project[2], finish].max
      project[3] += engaged
      rows << [key, [start, finish, engaged, *%w[prompts tokens_in tokens_out lines_added lines_removed lines_kept].map { |k| n.call(b[k]) }]]
    end
    Timeline.stable_sort(rows) { |r| r[1][0] }.last(BLOCKS_PER_COMPUTER).each { |key, row| out[key][4] << row }
    out.each_value { |p| p[4] = p[4].last(BLOCKS_PER_PROJECT) }
    out
  end

  # project_blocks gathers the work blocks of each of a person's computers by project, the most engaged first.
  def project_blocks(user_id)
    rows, cloud = DB.batch(project_blocks_queries(user_id)).map { |r| r[:rows] }
    dup = cloud.any? ? Events.cloud_computer(user_id)[:id] : ""
    all = {}
    add = lambda do |computer, stored|
      (stored || {}).each do |key, (name, first, last, engaged, blocks)|
        project = (all[key] ||= { key: key, name: name, engaged_seconds: 0, first_active: first, last_active: last, blocks: [] })
        project[:engaged_seconds] += engaged
        project[:first_active] = [project[:first_active], first].min
        project[:last_active] = [project[:last_active], last].max
        blocks.each { |b| project[:blocks] << [*b, computer] }
      end
    end
    rows.each_with_index do |row, computer|
      next if row[:id] == dup
      add.call(computer, row[:blocks] != "" ? Helios.parse_stored(row[:blocks]) : fill_blocks(row[:id]))
    end
    add.call(rows.length, stored_blocks(cloud)) if cloud.any?
    all.each_value { |p| p[:blocks] = Timeline.stable_sort(p[:blocks]) { |b| b[0] }.last(BLOCKS_PER_PROJECT) }
    Timeline.stable_sort(all.values) { |p| -p[:engaged_seconds] }
  end

  def project_blocks_queries(user_id) = [["SELECT id, blocks FROM computers WHERE user_id = ? ORDER BY synced_at DESC, id", user_id], record_days_query(user_id, CLOUD, true)]

  # WEEK_DAYS is how far back a computer's week (computers.week) goes from its
  # latest sync: the public profile shows the last 8 days of each person's blocks.
  WEEK_DAYS = 8

  # week_table is the computers.week of a report made at made: its blocks
  # that ended in the WEEK_DAYS before, as JSON.
  def week_table(report, made)
    blocks = Dashboard.blocks(report.is_a?(Hash) ? report["blocks"] : nil)
    week_json(blocks.map { |b| [b[:s], b[:e], b[:engaged].round, b[:key], b[:name], b[:tools].join(",")] }, made)
  end

  # week_of_days is week_table from a records computer's day totals, with their blocks.
  def week_of_days(rows, made)
    week_json(rows.flat_map do |d|
      (Helios.parse_stored(d[:blocks]) || []).map { |start, finish, engaged, _, _, _, _, _, key, tools| [start, finish, engaged, key, name_of(key), tools.to_s] }
    end, made)
  end

  def week_json(rows, made)
    from = made - WEEK_DAYS * 86_400_000
    Helios.json(Timeline.stable_sort(rows.select { |r| r[1] > from }) { |r| r[0] })
  end

  # week_queries read what a person's week is made of, to batch with a page's other reads.
  def week_queries(user_id)
    from = Time.at((Helios.now_ms - (WEEK_DAYS + 1) * 86_400_000) / 1000).utc.strftime("%Y-%m-%d")
    [["SELECT id, week FROM computers WHERE user_id = ? ORDER BY id", user_id],
      ["SELECT day, blocks FROM prompt_days WHERE user_id = ? AND computer_id = ? AND day >= ?", user_id, CLOUD, from]]
  end

  # week is each of a person's work blocks that ended in the last WEEK_DAYS
  # days, oldest first, as { s:, e:, engaged:, key:, name:, tools: }, from
  # what each sync saved (computers.week) and the account's cloud records.
  # A computer synced before that was saved has it filled in from its report, once.
  # The old Amp-cloud computer is left out when its time is in the records.
  def week(user_id, now)
    computers, cloud = DB.batch(week_queries(user_id)).map { |r| r[:rows] }
    dup = cloud.any? ? Events.cloud_computer(user_id)[:id] : ""
    rows = computers.flat_map do |c|
      next [] if c[:id] == dup
      Helios.parse_stored(c[:week] != "" ? c[:week] : fill_week(c[:id])) || []
    end
    rows += Helios.parse_stored(week_of_days(cloud, now)) || []
    from = now - WEEK_DAYS * 86_400_000
    Timeline.stable_sort(rows.select { |r| r[1] > from }) { |r| r[0] }.map do |s, e, engaged, key, name, tools|
      { s: s, e: e, engaged: engaged, key: key, name: name, tools: tools.to_s.empty? ? [] : tools.split(",") }
    end
  end

  def fill_week(computer_id)
    row = DB.first("SELECT generated_at FROM computers WHERE id = ?", computer_id)
    payload = Helios.parse_stored(latest_payload(computer_id) || "")
    table = week_table(payload&.dig("report"), row ? row[:generated_at] : Helios.now_ms)
    DB.run("UPDATE computers SET week = ? WHERE id = ? AND week = ''", table, computer_id)
    table
  end

  def fill_blocks(computer_id)
    table = block_table(Helios.parse_stored(latest_payload(computer_id) || "")&.dig("report"))
    DB.run("UPDATE computers SET blocks = ? WHERE id = ? AND blocks = ''", Helios.json(table), computer_id)
    table
  end

  # Computer details a newer `helios sync` sends (Records.about).
  DEVICE = %w[os os_version arch cpu cores memory_gb].freeze

  # computers lists a person's computers, the latest to sync first, each with
  # the helios version it last sent, or "" when unknown, and device: its
  # details, or nil when it never sent any.
  def computers(user_id)
    rows, cloud = DB.prefetch([computers_query(user_id), cloud_records_query(user_id)]) { [DB.all(*computers_query(user_id)), cloud_records(user_id)] }
    rows = rows.map do |c|
      about = c[:about] ? JSON.parse(c[:about]) : {}
      # A computer that sends records was stored with RECORDS for a version, which names no version.
      version = about["version"] || (c[:helios_version] == RECORDS ? "" : c[:helios_version])
      c.except(:about).merge(helios_version: version, device: about.slice(*DEVICE).presence)
    end
    return rows unless cloud
    dup = Events.cloud_computer(user_id)[:id]
    shown = rows.reject { |c| c[:id] == dup }
    shown << { id: CLOUD, synced_at: cloud[:synced_at], generated_at: cloud[:synced_at], helios_version: "", engaged_seconds: cloud[:engaged_seconds], device: nil }
    Timeline.stable_sort(shown) { |c| -c[:synced_at] }
  end

  def computers_query(user_id) = [<<~SQL, user_id]
    SELECT c.id, c.synced_at, c.generated_at, c.helios_version, c.engaged_seconds, m.v AS about
    FROM computers c LEFT JOIN hub_meta m ON m.user_id = c.user_id AND m.k = 'about:' || c.id
    WHERE c.user_id = ? ORDER BY c.synced_at DESC
  SQL

  # remove_computer forgets one of a person's computers and its latest report, and notes that in their log.
  def remove_computer(user_id, id)
    return false unless id.match?(/\Atd-[0-9a-f]{12}\z|\Acloud\z/)
    days = DB.all("SELECT day FROM prompt_days WHERE user_id = ? AND computer_id = ? ORDER BY day", user_id, id).map { |d| d[:day] }
    hub = Hub.for(user_id)
    records = 0
    (0...[days.length, 1].max).step(FORGET_DAYS) { |at| records += hub.forget_computer(id, days[at, FORGET_DAYS] || []) }
    DB.run("DELETE FROM prompt_days WHERE user_id = ? AND computer_id = ?", user_id, id) if days.any?
    row = id == CLOUD ? Events.cloud_computer(user_id)[:id] : id
    latest = DB.first("SELECT report_key FROM computers WHERE id = ? AND user_id = ?", row, user_id)
    Store.delete(latest[:report_key]) if latest&.dig(:report_key)
    results = DB.batch([
      AccountLog.removal(user_id, row),
      ["DELETE FROM computers WHERE id = ? AND user_id = ?", row, user_id],
      *(id == CLOUD ? [["DELETE FROM relayed_events WHERE user_id = ?", user_id]] : [])
    ])
    archive_log(user_id)
    results[1][:changes] > 0 || days.any? || records > 0
  end

  # computer_alias is the name one account's records are kept under when they name a computer ID another account holds.
  def computer_alias(user_id, computer_id) = "td-" + Helios.sha256("computer #{user_id} #{computer_id}")[0, 6].unpack1("H*")

  # delete_user closes a person's account: they, their sync keys, and their
  # profile stop working, and their Hack Club Auth and Slack IDs move aside,
  # so signing in again makes a new, empty account. What the account sent
  # stays for reviewers: its computers, records, log, and kept reports.
  def delete_user(user_id)
    DB.batch([
      AccountLog.deletion(user_id),
      # Before the Slack ID goes.
      *ConnectionKit.drop("SELECT ?1", "SELECT slack_id FROM users WHERE id = ?1 AND slack_id != ''", user_id),
      [<<~SQL, Auth.no_key, Helios.now_ms, user_id],
        UPDATE users SET hca_id = 'deleted:' || id || ':' || hca_id, former_slack_id = NULLIF(slack_id, ''), slack_id = '',
        	handle = NULL, avatar_url = NULL, api_key = ?1, deleted_at = ?2 WHERE id = ?3
      SQL
      ["DELETE FROM sync_keys WHERE user_id = ?", user_id],
      ["DELETE FROM user_keys WHERE user_id = ?", user_id],
      ["DELETE FROM sign_in_codes WHERE user_id = ?", user_id],
      ["DELETE FROM cli_logins WHERE user_id = ?", user_id]
    ])
    begin
      Hub.for(user_id).close
    rescue => e
      # The account is closed either way. Records the hub still holds are written by its next flush.
      Rails.logger.error(JSON.generate(message: "could not close a deleted account's hub", user: user_id, error: e.message))
    end
  end
end
