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
#
# Amp plugins from ee253f7 until eb52a75 sent `cached`, but only cache reads:
# their `in` still held cache writes. Nothing in such a turn tells it from a
# later one, so run(writes:) names one person and the time their plugin was
# updated, and moves the `in` of their Amp turns before then into `cached`.
module AmpCachedBackfill
  module_function

  KEY = %r{\A(\d+)/prompts/(\d{4})/(\d\d-\d\d)\.ndjson\.gz\z}

  # old? says whether r is a turn this run corrects: with writes, [user_id, ms], one of theirs from before ms.
  def old?(r, writes = nil)
    return false unless r["tool"] == "amp" && r["event"] == "agent.end" && r["in"].to_i > 0
    writes ? r.key?("cached") && r["t"].to_i < writes[1] : !r.key?("cached")
  end

  # fix returns r with its `in` moved to `cached`.
  def fix(r) = r.except("in").merge("cached" => r["cached"].to_i + r["in"].to_i)

  # run corrects every account's old Amp turns, or with writes ([user_id,
  # ms]) that person's turns that counted cache writes as in, or with dry_run
  # only counts them, and returns how many it found in hubs' working copies
  # and in storage.
  def run(dry_run: false, log: ->(_) {}, writes: nil)
    now = Helios.now_ms
    base = "tool = 'amp' AND event = 'agent.end' AND (rec ->> 'in') > 0"
    held_sql, binds = writes ? ["#{base} AND (rec ->> 'cached') IS NOT NULL AND user_id = ? AND t < ?", writes] : ["#{base} AND (rec ->> 'cached') IS NULL", []]
    moved = ->(col) { "json_set(json_remove(#{col}, '$.in'), '$.cached', coalesce(#{col} ->> 'cached', 0) + (#{col} ->> 'in'))" }
    held = DB.first("SELECT COUNT(*) AS n FROM hub_recs WHERE #{held_sql}", *binds)[:n]
    log.call("#{held} old Amp turns in hubs' working copies")
    unless dry_run || held == 0
      DB.batch([
        ["INSERT OR IGNORE INTO hub_dirty (user_id, day, since) SELECT DISTINCT user_id, day, ? FROM hub_recs WHERE #{held_sql}", now, *binds],
        ["UPDATE hub_recs SET rec = #{moved.("rec")} WHERE #{held_sql}", *binds]
      ])
    end
    # Events kept for cloud threads that have not counted them yet; their t is an ISO time.
    relayed, rbinds = writes ? ["event = 'agent.end' AND (line ->> 'in') > 0 AND (line ->> 'cached') IS NOT NULL AND user_id = ? AND t < ?", [writes[0], Helios.iso(writes[1])]] :
                               ["event = 'agent.end' AND (line ->> 'in') > 0 AND (line ->> 'cached') IS NULL", []]
    waiting = DB.first("SELECT COUNT(*) AS n FROM relayed_events WHERE #{relayed}", *rbinds)[:n]
    log.call("#{waiting} old Amp turns waiting for cloud threads")
    DB.run("UPDATE relayed_events SET line = #{moved.("line")} WHERE #{relayed}", *rbinds) unless dry_run || waiting == 0

    stored = 0
    Store.list("").each do |key|
      m = KEY.match(key) or next
      user_id, day = m[1].to_i, "#{m[2]}-#{m[3]}"
      next if writes && user_id != writes[0]
      # A day a hub holds was corrected above, and the hub writes it.
      next if DB.first("SELECT 1 AS y FROM hub_loaded WHERE user_id = ? AND day = ?", user_id, day)
      lines = (Store.get_text(key) || "").split("\n").reject(&:empty?)
      n = 0
      lines = lines.map do |line|
        r = JSON.parse(line)
        next line unless old?(r, writes)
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
