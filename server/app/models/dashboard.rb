# Dashboard: every number the dashboard and projects pages show, added up
# from a person's work blocks and day totals, so the pages only lay them out.
# The pages say what is picked (the range, a project, a day or week) and the
# visitor's time zone, which decides where their days and hours begin.
#
# `helios dashboard` adds up its own report the same way, in Go
# (internal/timeline/dashboard.go); both run the cases in
# internal/timeline/testdata/dashboard.json.
module Dashboard
  RANGES = [7, 30, 365].freeze
  SPANS = [1, 7].freeze
  DAY = 86_400_000
  HOUR = 3_600_000
  # Blocks listed under the charts: the latest in the range, or a picked day's or week's.
  LISTED = 25
  LISTED_PICKED = 100
  # How far back the activity heatmap goes.
  HEATMAP_DAYS = 371

  module_function

  # zone returns the time zone a page named, or UTC for one it doesn't know.
  def zone(name) = ActiveSupport::TimeZone[name.to_s] || ActiveSupport::TimeZone["UTC"]

  # blocks reads report blocks as they are signed: start and end as ISO times.
  # A block without a project or readable times is left out.
  def blocks(list)
    num = ->(v) { v.is_a?(Numeric) && v.finite? ? v : 0 }
    Array(list).filter_map do |b|
      next unless b.is_a?(Hash) && b["project"].is_a?(Hash)
      s, e = Helios.parse_time(b["start"].to_s), Helios.parse_time(b["end"].to_s)
      next if s.nil? || e.nil?
      key = b["project"]["key"].to_s
      { key: key, name: (b["project"]["name"] || key).to_s, s: s, e: e, engaged: num.(b["engaged_seconds"]), prompts: num.(b["prompts"]),
        tin: num.(b["tokens_in"]), tout: num.(b["tokens_out"]), tcached: num.(b["tokens_cached"]), tools: Array(b["tools"]).map(&:to_s),
        tool_seconds: (b["tool_seconds"].is_a?(Hash) ? b["tool_seconds"] : {}).to_h { |t, v| [t.to_s, num.(v)] },
        skills: Array(b["skills"]).filter_map { |s| [s["name"], s["source"], num.(s["uses"])] if Hub.skills([s]).any? } }
    end
  end

  # tool_time is each tool's engaged seconds in a block: as its report counted
  # them, or, in a report from before helios counted them, the block's time
  # split evenly among its tools.
  def tool_time(b)
    return b[:tool_seconds] unless b[:tool_seconds].empty?
    names = b[:tools].empty? ? ["unknown"] : b[:tools]
    names.each_with_object(Hash.new(0.0)) { |t, h| h[t] += b[:engaged].to_f / names.length }
  end

  # summary adds up blocks (from blocks) for the page. totals are the day
  # totals by date, which count time on two projects or computers at once only
  # once, or nil to add up blocks instead. range is days; project is a project
  # key, or nil for all; pick is [date, span] or nil.
  def summary(all, totals:, range:, project:, pick:, zone:, now:)
    range = RANGES.include?(range) ? range : 30
    date = dates(zone)
    start = ->(d) { (zone.local(d.year, d.month, d.day).to_r * 1000).to_i }
    today = Date.parse(date.(now))
    first = today - (range - 1)
    from = start.(first)

    named = all.find { |b| b[:key] == project }
    only = named && project
    scoped = only ? all.select { |b| b[:key] == only } : all
    in_range = scoped.select { |b| b[:e] >= from }
    totals = nil if only

    # The numbers add up a window: the range, or the day or week picked,
    # which narrows every number but the bars and heatmap it is picked from.
    in_window = ->(b) { b[:e] >= from }
    win_first, win_last = first, today
    picked = pick && SPANS.include?(pick[1]) && (Date.iso8601(pick[0]) rescue nil)
    if picked
      pfrom, pto = start.(picked), start.(picked + pick[1])
      in_window = ->(b) { b[:s] >= pfrom && b[:s] < pto }
      win_first, win_last = picked, picked + (pick[1] - 1)
    end
    window = scoped.select(&in_window)
    # by_day is engaged seconds by date, from the first day to the last.
    by_day = lambda do |blocks, d0, d1|
      if totals
        (d0..d1).each_with_object(Hash.new(0)) { |d, h| h[d.iso8601] = totals[d.iso8601] if totals[d.iso8601].to_i > 0 }
      else
        blocks.each_with_object(Hash.new(0)) { |b, h| d = date.(b[:s]); h[d] += b[:engaged] if d >= d0.iso8601 }
      end
    end
    per_day = by_day.(in_range, first, today)
    win_day = picked ? by_day.(window, win_first, win_last) : per_day

    hours = Array.new(24, 0.0)
    tools = Hash.new(0.0)
    skills = Hash.new(0)
    sums = { engaged: 0, prompts: 0, tin: 0, tout: 0, tcached: 0 }
    window.each do |b|
      sums.each_key { |k| sums[k] += b[k] }
      Array(b[:skills]).each { |name, source, uses| skills[[name, source]] += uses }
      spread(b, zone) { |h, share| hours[h] += share }
      tool_time(b).each { |t, s| tools[t] += s }
    end
    sums[:engaged] = win_day.values.sum if totals

    # The day the Today and Streak cards are about: today, or with a day or
    # week picked, its last day, so a past pick shows that day's time and
    # the streak it ended.
    last = [win_last, today].min
    last_secs = totals ? totals[last.iso8601].to_f : scoped.sum { |b| date.(b[:s]) == last.iso8601 ? b[:engaged] : 0 }
    # Streak: days in a row with work, ending on that day, or yesterday when there is none yet today.
    worked = scoped.map { |b| date.(b[:s]) }.to_set
    streak = 0
    d = worked.include?(last.iso8601) || last != today ? last : today - 1
    (streak += 1; d -= 1) while worked.include?(d.iso8601)

    step = range > 90 ? 7 : 1
    n = range / step
    first_bar = first + (range - n * step)
    bar_of = (0...n).each_with_object({}) { |i, h| step.times { |j| h[(first_bar + i * step + j).iso8601] = i } }
    projects = project_totals(all, in_window, n, ->(b) { bar_of[date.(b[:s])] })
    top = only ? projects.find { |p| p["key"] == only } : projects.first

    bars = Array.new(n) do |i|
      d = first_bar + i * step
      { "date" => d.iso8601, "engaged_seconds" => (0...step).sum { |j| per_day[(d + j).iso8601] }.round }
    end

    heat = totals ? totals.select { |_, s| s.to_i > 0 } : scoped.each_with_object(Hash.new(0)) { |b, h| h[date.(b[:s])] += b[:engaged] }
    heat = heat.select { |k, s| k > (today - HEATMAP_DAYS).iso8601 && k <= today.iso8601 && s > 0 }.sort

    listed = Timeline.stable_sort(window) { |b| -b[:s] }.first(picked ? LISTED_PICKED : LISTED)

    hour_total = hours.sum
    tool_total = tools.values.sum
    {
      "today" => today.iso8601,
      "first" => first.iso8601,
      "has_data" => !all.empty?,
      "project" => only && { "key" => only, "name" => named[:name] },
      "engaged_seconds" => sums[:engaged].round,
      "today_seconds" => last_secs.round,
      "active_days" => win_day.count { |_, s| s > 0 },
      "streak" => streak,
      "prompts" => sums[:prompts].round,
      "tokens_in" => sums[:tin].round,
      "tokens_out" => sums[:tout].round,
      "tokens_cached" => sums[:tcached].round,
      "top" => top && top.slice("key", "name", "engaged_seconds"),
      "hours" => hours.map { |s| { "engaged_seconds" => s.round, "share" => share(s, hour_total) } },
      "tools" => tools.sort_by { |t, s| [-s, t] }.map { |t, s| { "tool" => t, "engaged_seconds" => s.round, "share" => share(s, tool_total) } },
      "projects" => projects,
      "bars" => { "step" => step, "bars" => bars },
      "heatmap" => heat.map { |k, s| { "date" => k, "engaged_seconds" => s.round } },
      "pick" => picked ? { "date" => picked.iso8601, "span" => pick[1], "engaged_seconds" => window.sum { |b| b[:engaged] }.round } : nil,
      "day" => day(scoped, totals, picked && pick[1] == 1 ? picked : nil, today, start, date),
      "blocks" => listed.map { |b| block(b) },
      # The agent skills loaded in the window, the most used first.
      "skills" => skills.sort_by { |(name, source), n| [-n, name, source] }.map { |(name, source), n| { "name" => name, "source" => source, "uses" => n.round } },
      "recap" => recap(scoped, totals, today, start, date)
    }
  end

  # recap is this week so far, Monday through today, beside last week through
  # the same weekday, on the project picked or all of them, whatever the range
  # or pick. earlier says whether any time came before this week: without it,
  # this is the first week, with no last week to compare it with.
  def recap(scoped, totals, today, start, date)
    monday = today - (today.cwday - 1)
    n = (today - monday).to_i + 1
    period = lambda do |m|
      from, to = start.(m), start.(m + n)
      inside = scoped.select { |b| b[:s] >= from && b[:s] < to }
      days = Array.new(n) { |i| totals ? totals[(m + i).iso8601].to_f : 0.0 }
      inside.each { |b| days[(Date.iso8601(date.(b[:s])) - m).to_i] += b[:engaged] } unless totals
      longest = inside.min_by { |b| [-b[:engaged], b[:s]] }
      { "engaged_seconds" => days.sum.round, "active_days" => days.count(&:positive?), "days" => days.map(&:round), "longest" => longest && block(longest) }
    end
    { "week" => monday.iso8601, "earlier" => scoped.any? { |b| b[:s] < start.(monday) }, "this" => period.(monday), "last" => period.(monday - 7) }
  end

  # goals is this week's progress, Monday to Sunday in zone, on each project
  # with a goal (key => days a week): its active seconds each day, so any day
  # with time on it, however short, counts, and last_days is the week before,
  # to compare with. The project worked on last comes first.
  def goals(all, goals, zone:, now:)
    return { "week" => nil, "goals" => [] } if goals.empty?
    date = dates(zone)
    today = Date.parse(date.(now))
    monday = today - (today.cwday - 1)
    before = monday - 7
    from = (zone.local(before.year, before.month, before.day).to_r * 1000).to_i
    last = Hash.new(0)
    names = {}
    per_day = Hash.new { |h, k| h[k] = Array.new(14, 0.0) }
    all.each do |b|
      next unless goals.key?(b[:key])
      last[b[:key]] = [last[b[:key]], b[:e]].max
      names[b[:key]] = b[:name]
      next if b[:s] < from
      i = Date.parse(date.(b[:s])) - before
      per_day[b[:key]][i] += b[:engaged] if i.between?(0, 13)
    end
    list = goals.map do |key, goal|
      days = per_day.key?(key) ? per_day[key].map(&:round) : Array.new(14, 0)
      { "key" => key, "name" => names[key] || key, "goal" => goal, "days" => days[7..], "last_days" => days[0, 7] }
    end
    { "week" => monday.iso8601, "goals" => list.sort_by { |g| [-last[g["key"]], g["key"]] } }
  end

  # dates returns what turns a time into its date in zone. It asks the zone
  # once for each of its offsets, and writes each date once: asking the zone
  # for each block's date was most of the time a summary took.
  def dates(zone)
    offsets = []
    names = {}
    lambda do |ms|
      s = ms.div(1000)
      found = offsets.find { |from, to, _| s >= from && s < to }
      unless found
        period = zone.tzinfo.period_for(Time.at(s).utc)
        found = [period.start_transition&.timestamp_value || -Float::INFINITY, period.end_transition&.timestamp_value || Float::INFINITY, period.utc_total_offset]
        offsets << found
      end
      names[(s + found[2]).div(86_400)] ||= Time.at(s + found[2]).utc.strftime("%Y-%m-%d")
    end
  end

  # spread shares a block's engaged time out over the hours of the day it spans, in zone.
  def spread(b, zone)
    span = [1, b[:e] - b[:s]].max
    t = b[:s]
    loop do
      local = zone.at(Rational(t, 1000))
      hour_start = t - ((local.min * 60 + local.sec) * 1000 + t % 1000)
      nxt = [b[:e], hour_start + HOUR].min
      yield local.hour, b[:engaged].to_f * [nxt - t, b[:e] > b[:s] ? 0 : 1].max / span
      break if nxt <= t || nxt >= b[:e]
      t = nxt
    end
  end

  # project_totals adds up each project's blocks in the window, the most engaged first, with when it was last worked on at all,
  # each tool's time, and its time in each of the n bars, where bar_of says which bar a block counts in, if any.
  def project_totals(all, in_window, n, bar_of)
    last = Hash.new(0)
    per_bar = Hash.new { |h, k| h[k] = Array.new(n, 0.0) }
    all.each do |b|
      last[b[:key]] = [last[b[:key]], b[:e]].max
      i = bar_of.(b)
      per_bar[b[:key]][i] += b[:engaged] if i
    end
    out = {}
    all.each do |b|
      next unless in_window.(b)
      p = (out[b[:key]] ||= { "key" => b[:key], "name" => b[:name], "engaged_seconds" => 0, "prompts" => 0, "tokens_in" => 0, "tokens_out" => 0, "tokens_cached" => 0, tools: Hash.new(0.0) })
      p["engaged_seconds"] += b[:engaged]
      p["prompts"] += b[:prompts]
      p["tokens_in"] += b[:tin]
      p["tokens_out"] += b[:tout]
      p["tokens_cached"] += b[:tcached]
      tool_time(b).each { |t, s| p[:tools][t] += s }
    end
    total = out.values.sum { |p| p["engaged_seconds"] }
    out.values.map do |p|
      tools = p.delete(:tools)
      p.merge("tools" => tools.sort_by { |t, s| [-s, t] }.map(&:first), "last_active" => last[p["key"]], "share" => share(p["engaged_seconds"], total),
        "tool_seconds" => tools.transform_values(&:round), "bars" => per_bar.key?(p["key"]) ? per_bar[p["key"]].map(&:round) : Array.new(n, 0))
        .tap { |x| %w[engaged_seconds prompts tokens_in tokens_out tokens_cached].each { |k| x[k] = x[k].round } }
    end.sort_by { |p| [-p["engaged_seconds"], -p["last_active"], p["key"]] }
  end

  # day is one day's blocks, each cut at midnight with its engaged time shared
  # out by the part kept: the picked day, or today, or, with nothing yet
  # today, the latest day with work.
  def day(scoped, totals, picked, today, start, date)
    return nil if scoped.empty?
    d = picked || today
    if !picked && scoped.none? { |b| b[:e] > start.(today) }
      d = Date.iso8601(date.(scoped.max_by { |b| b[:s] }[:s]))
    end
    from, to = start.(d), start.(d + 1)
    cut = scoped.select { |b| b[:s] < to && (b[:e] > from || b[:s] >= from) }.map do |b|
      s, e = [b[:s], from].max, [b[:e], to].min
      part = b[:e] > b[:s] ? (e - s).to_f / (b[:e] - b[:s]) : 1.0
      engaged = b[:e] > b[:s] ? b[:engaged].to_f * part : b[:engaged]
      { "project" => { "key" => b[:key], "name" => b[:name] }, "tools" => b[:tools].empty? ? ["unknown"] : b[:tools], "start" => s, "end" => e, "engaged_seconds" => engaged,
        "tool_seconds" => tool_time(b).transform_values { |v| (v * part).round } }
    end
    cut = Timeline.stable_sort(cut) { |b| b["start"] }
    total = totals&.key?(d.iso8601) ? totals[d.iso8601] : cut.sum { |b| b["engaged_seconds"] }
    cut.each { |b| b["engaged_seconds"] = b["engaged_seconds"].round }
    { "date" => d.iso8601, "engaged_seconds" => total.round, "blocks" => cut }
  end

  def block(b)
    { "project" => { "key" => b[:key], "name" => b[:name] }, "start" => b[:s], "end" => b[:e], "engaged_seconds" => b[:engaged].round, "prompts" => b[:prompts].round,
      "tokens_in" => b[:tin].round, "tokens_out" => b[:tout].round, "tokens_cached" => b[:tcached].round, "tools" => b[:tools] }
  end

  def share(v, of) = of > 0 ? (v * 100.0 / of).round : 0
end
