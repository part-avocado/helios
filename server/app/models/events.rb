# Events from Amp threads that run in Amp's cloud. The cloud plugin sends
# them with the person's sync key, and the site keeps them for a year. No
# computer of the person's is needed: when a cloud thread finishes a turn,
# the helios that the plugin runs there reads all of the person's cloud
# events back, counts them, and syncs the result as their cloud computer.
# The server keeps the events and never works out time from them itself.
module Events
  # The largest upload of events accepted.
  MAX_EVENTS_BYTES = 512 << 10
  MAX_LINE_CHARS = 2000
  # How many events one person may send in a day.
  MAX_A_DAY = 10_000
  # How many events one answer hands over.
  PAGE = 2000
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
    raise Refusal.new(429, "This account hit today’s cloud event limit. The rest will be sent again later.") if after[:rows].first[:n] - added[:changes] + rows.length > MAX_A_DAY
    added[:changes]
  end

  # The DER of an Ed25519 private key, up to its 32 bytes.
  PKCS8_ED25519 = [0x30, 0x2e, 0x02, 0x01, 0x00, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x04, 0x22, 0x04, 0x20].pack("C*")

  # cloud_computer returns the signing key of the computer a person's cloud
  # threads sync as, and that computer's ID. Every cloud thread of theirs
  # gets the same key, and it stays the same when they make a new sync key.
  def cloud_computer(user_id)
    seed = Auth.derived("cloud computer #{user_id}")
    public_key = OpenSSL::PKey.new_raw_private_key("ED25519", seed).raw_public_key
    { key: Helios.b64url(seed), id: Helios.computer_id(public_key) }
  end

  # read answers a cloud thread that is about to count: the person's kept
  # events after the one numbered `after`, oldest first, and the key to sign
  # the result with.
  def read(user, params)
    after = params["after"].to_s.match?(/\A\d{1,15}\z/) ? params["after"].to_i : 0
    rows = DB.all("SELECT id, line FROM relayed_events WHERE user_id = ? AND id > ? ORDER BY id LIMIT #{PAGE}", user.id, after)
    { key: cloud_computer(user.id)[:key], last: rows.last&.dig(:id) || after, lines: rows.map { |r| r[:line] } }
  end
end
