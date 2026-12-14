# Events from Amp threads that run in Amp's cloud. The cloud plugin sends
# them with the person's sync key, and the site keeps them for a year. Time
# is counted from the records the same upload makes (Records.relay).
module Events
  # The largest upload of events accepted.
  MAX_EVENTS_BYTES = 512 << 10
  MAX_LINE_CHARS = 2000
  # How many events one person may send in a day.
  MAX_A_DAY = 10_000
  CLOCK_SKEW = 5 * 60_000
  MAX_AGE = 30 * 86_400_000
  # How long events are kept: a day longer than the year a report covers.
  KEPT_FOR = 366 * 86_400_000

  module_function

  # hold keeps the journal lines in body, one per line, and returns how many were new.
  def hold(user, body)
    now = Helios.now_ms
    rows = []
    body.split("\n").each do |line|
      next if line.strip.empty? || line.length > MAX_LINE_CHARS
      ev = JSON.parse(line) rescue next
      next unless ev.is_a?(Hash) && ev["tool"] == "amp" && ev["session"].is_a?(String) && ev["t"].is_a?(String) && ev["event"].is_a?(String)
      at = Helios.parse_time(ev["t"])
      next if ev["session"].empty? || ev["session"].length > 200 || ev["event"].empty? || ev["event"].length > 64 || at.nil? || at > now + CLOCK_SKEW || at < now - MAX_AGE
      # The line is kept as sent: parsing it here would round its large numbers.
      rows << { session: ev["session"], t: ev["t"], event: ev["event"], line: line }
    end
    return 0 if rows.empty?
    # One trip: the day's limit is checked in the insert, and the count after tells whether it held.
    day = "SELECT COUNT(*) FROM relayed_events WHERE user_id = ?1 AND received_at > ?2 - 86400000"
    _, added, after = DB.batch([
      # Events from before the year a report covers are no longer counted.
      ["DELETE FROM relayed_events WHERE user_id = ? AND received_at < ?", user.id, now - KEPT_FOR],
      [<<~SQL, user.id, now, JSON.generate(rows), rows.length, MAX_A_DAY],
        INSERT OR IGNORE INTO relayed_events (user_id, received_at, session, t, event, line)
        SELECT ?1, ?2, value ->> 'session', value ->> 't', value ->> 'event', value ->> 'line' FROM json_each(?3)
        WHERE (#{day}) + ?4 <= ?5
      SQL
      ["#{day.sub("COUNT(*)", "COUNT(*) AS n")}", user.id, now]
    ])
    raise Refusal.new(429, "Daily cloud event limit reached.") if after[:rows].first[:n] - added[:changes] + rows.length > MAX_A_DAY
    added[:changes]
  end

  # cloud_computer returns the ID of the computer a person's cloud threads
  # once synced as, before the server counted them. Its key was handed to
  # every sync key, so reports signed with it are refused (Reports.store!);
  # its last report stays as history.
  def cloud_computer(user_id)
    seed = Auth.derived("cloud computer #{user_id}")
    { id: Helios.computer_id(OpenSSL::PKey.new_raw_private_key("ED25519", seed).raw_public_key) }
  end
end
