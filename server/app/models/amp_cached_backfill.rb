# AmpCachedBackfill corrects Amp turns that helios's Amp plugins sent before
# they kept prompt-cache reads apart: their `in` held uncached input, cache
# writes, and cache reads together, and they sent no `cached`. Their whole
# `in` moves to `cached`, since cache reads are nearly all of it; the split is
# not recoverable. A turn the new plugins sent has `cached`, so it is left
# alone, and running this again changes nothing it already changed.
#
# The hub's lock holds only within one process, so this does not write days
# the site's hubs hold: those records change in the working copy, and their
# days are marked changed for the site's next flush to write. Days only in
# storage are rewritten here. A day a hub reads back from storage while this
# runs may keep its old counts; a second run fixes it.
module AmpCachedBackfill
  module_function

  OLD = "tool = 'amp' AND event = 'agent.end' AND (rec ->> 'in') > 0 AND (rec ->> 'cached') IS NULL"
  KEY = %r{\A(\d+)/prompts/(\d{4})/(\d\d-\d\d)\.ndjson\.gz\z}

  def old?(r) = r["tool"] == "amp" && r["event"] == "agent.end" && r["in"].to_i > 0 && !r.key?("cached")

  # fix returns r with its `in` moved to `cached`.
  def fix(r) = r.except("in").merge("cached" => r["in"])

  # run corrects every account's old Amp turns, or with dry_run only counts
  # them, and returns how many it found in hubs' working copies and in storage.
  def run(dry_run: false, log: ->(_) {})
    now = Helios.now_ms
    held = DB.first("SELECT COUNT(*) AS n FROM hub_recs WHERE #{OLD}")[:n]
    log.call("#{held} old Amp turns in hubs' working copies")
    unless dry_run || held == 0
      DB.batch([
        ["INSERT OR IGNORE INTO hub_dirty (user_id, day, since) SELECT DISTINCT user_id, day, ? FROM hub_recs WHERE #{OLD}", now],
        ["UPDATE hub_recs SET rec = json_set(json_remove(rec, '$.in'), '$.cached', rec ->> 'in') WHERE #{OLD}"]
      ])
    end
    # Events kept for cloud threads that have not counted them yet.
    relayed = "event = 'agent.end' AND (line ->> 'in') > 0 AND (line ->> 'cached') IS NULL"
    waiting = DB.first("SELECT COUNT(*) AS n FROM relayed_events WHERE #{relayed}")[:n]
    log.call("#{waiting} old Amp turns waiting for cloud threads")
    DB.run("UPDATE relayed_events SET line = json_set(json_remove(line, '$.in'), '$.cached', line ->> 'in') WHERE #{relayed}") unless dry_run || waiting == 0

    stored = 0
    Store.list("").each do |key|
      m = KEY.match(key) or next
      user_id, day = m[1].to_i, "#{m[2]}-#{m[3]}"
      # A day a hub holds was corrected above, and the hub writes it.
      next if DB.first("SELECT 1 AS y FROM hub_loaded WHERE user_id = ? AND day = ?", user_id, day)
      lines = (Store.get_text(key) || "").split("\n").reject(&:empty?)
      n = 0
      lines = lines.map do |line|
        r = JSON.parse(line)
        next line unless old?(r)
        n += 1
        Helios.json(fix(r))
      end
      next if n == 0
      stored += n
      log.call("#{key}: #{n}")
      next if dry_run
      hub = Hub.for(user_id)
      hub.synchronize { hub.write_day(day, lines) }
      lines.map { |l| JSON.parse(l)["computer"] }.uniq.each { |c| Reports.refresh_record_computer(user_id, c) }
    end
    log.call("#{stored} old Amp turns in stored days")
    { held: held, waiting: waiting, stored: stored }
  end
end
