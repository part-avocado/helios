# The rules that turn prompt records into engaged time, ported from
# internal/timeline/timeline.go and internal/sources/struggle.go. The Go and Ruby
# versions run the same cases (internal/timeline/testdata/credit.json), so
# they can't drift apart unnoticed.
#
# Time between two records of a session is credited like this: before a
# prompt, the last COMPOSE of the gap (reading the reply, writing the prompt);
# before agent output, the gap while it lies within WATCH of the last prompt,
# in full for the first WATCH_FULL and at half after that; before a prompt
# that follows a prompt (an interrupted turn), the first WATCH_FULL of the gap.
# Here each credited stretch is also marked witnessed when the site received
# the records at both of its ends within WITNESS of the time they claim.
# Then progress proves it (docs/time.md): within a project, a commit proves up
# to LEAD of credited time before it, and the first GRACE of credited time
# after a commit or a gap of REST counts too. The rest counts at 1/UNPROVEN.
#
# A record is a Hash with string keys, as the hub keeps it: t and arrived
# (Unix milliseconds), tool, session, project, human, and optionally judged,
# real, sim, low, in, out, cached, added, removed, sha, event, clamped, skew,
# and skills: the agent skills a turn loaded, as [{"name", "source"}].
module Timeline
  # The version of these rules, stamped on what they compute (prompt_days.rules).
  # 3: time on two projects at once is shared between them, and a day is held
  # to DAY_CAP. 4: time no commit proves counts at 1/UNPROVEN. 5: a day keeps
  # its part of a turn, and of a commit's proof, that crosses midnight, and
  # progress proves whole stretches before they're cut to the day, so the days
  # a run crosses add up to it, as in Go. Go has no version number: its rules
  # are these, worked out over its whole window. A sealed day keeps the version
  # it was last worked out under. 6: where projects overlap, each project's
  # share is witnessed only by its own records, and the day's witnessed and
  # unwitnessed time is its projects', even when capped.
  RULES = 6
  COMPOSE = 5 * 60_000
  WATCH_FULL = 3 * 60_000
  WATCH = 5 * 60_000
  # A record that reaches the site within this long of the time it claims was witnessed.
  WITNESS = 5 * 60_000
  # A clock correction moves a record's time by at most this much.
  MOST_CORRECTED = WITNESS
  FREE_PASSES = 2
  REPEAT_WINDOW = 5
  NOISE = 0.5
  # No one is credited more than this in a day, whatever their records say.
  DAY_CAP = 16 * 3_600_000
  # Engaged stretches closer than this are shown as one work block.
  BLOCK_GAP = 15 * 60_000
  LEAD = 2 * 3_600_000
  GRACE = 30 * 60_000
  REST = 3_600_000
  UNPROVEN = 4

  module_function

  # stable_sort sorts as JavaScript's Array.prototype.sort does: ties keep their order.
  def stable_sort(list, &key) = list.each_with_index.sort_by { |x, i| [key.call(x), i] }.map(&:first)

  def corrected(skew = 0) = (skew || 0).clamp(-MOST_CORRECTED, MOST_CORRECTED)

  def witnessed?(r) = r["arrived"] - (r["t"] + corrected(r["skew"])) <= WITNESS

  # timed says whether a record is a prompt or agent output, which time is credited between.
  def timed?(r) = !r["sha"] && r["event"] != "usage"

  # similar says whether two fingerprints are near-repeats: at most 10 of their 64 bits differ.
  def similar?(a, b)
    return false if a.nil? || b.nil? || a == "0" || b == "0" || a == "" || b == ""
    (Integer(a) ^ Integer(b)).to_s(2).count("1") <= 10
  end

  # kinds classifies one session's records, in time order: gibberish, the third
  # or later near-repeat of a request, and the third or later low-effort prompt
  # in a row earn nothing.
  def kinds(recs)
    recent = []
    low_run = 0
    recs.map do |r|
      next "agent" unless r["human"]
      sim = r["sim"]
      if sim.nil? || sim == "" || sim == "0"
        low_run = 0
        next "human"
      end
      k = "human"
      judged = r["judged"] || 0
      if judged != 0 && (judged - (r["real"] || 0)).fdiv(judged) > NOISE
        k = "noise"
      elsif r["low"]
        low_run += 1
        k = "autopilot" if low_run > FREE_PASSES
      else
        low_run = 0
        k = "repeat" if recent.count { |h| similar?(h, sim) } >= FREE_PASSES
      end
      recent << sim
      recent.shift if recent.length > REPEAT_WINDOW
      k
    end
  end

  # watched is the credit for agent work from a to b milliseconds after a prompt.
  def watched(a, b)
    at = lambda do |t|
      t = [t, WATCH].min
      t <= WATCH_FULL ? t : WATCH_FULL + ((t - WATCH_FULL) / 2).floor
    end
    at.call(b) - at.call(a)
  end

  # credit returns the stretches of one session in which the person was plausibly engaged.
  def credit(recs)
    ev = stable_sort(recs.select { |r| timed?(r) }) { |r| r["t"] }
    k = kinds(ev)
    out = []
    last_human = -1
    ev.each_index do |i|
      if i > 0
        prev = ev[i - 1]["t"]
        start = 0
        finish = 0
        if k[i] == "human"
          if k[i - 1] == "agent" && last_human >= 0
            start = [prev, ev[i]["t"] - COMPOSE].max
            finish = ev[i]["t"]
          elsif k[i - 1] == "human"
            start = prev
            finish = prev + [ev[i]["t"] - prev, WATCH_FULL, WATCH].min
          end
        elsif last_human >= 0
          from = ev[last_human]["t"]
          start = prev
          finish = start + watched(prev - from, [ev[i]["t"], from + WATCH].min - from)
        end
        out << { start: start, end: finish, witnessed: witnessed?(ev[i - 1]) && witnessed?(ev[i]) } if finish > start
      end
      last_human = i if k[i] == "human"
    end
    out
  end

  def merge(list)
    out = []
    stable_sort(list) { |s| s[:start] }.each do |x|
      last = out.last
      if last && x[:start] <= last[:end]
        last[:end] = [last[:end], x[:end]].max
      else
        out << { start: x[:start], end: x[:end] }
      end
    end
    out
  end

  # progress? says whether a record is a commit that changed lines, which proves the time around it.
  def progress?(r) = !!r["sha"] && (r["added"] || 0) + (r["removed"] || 0) > 0

  # commit_times lists the times of the progress records of each project.
  def commit_times(recs)
    out = {}
    recs.each { |r| (out[r["project"].to_s] ||= []) << r["t"] if progress?(r) }
    out
  end

  # unproven returns the parts of a project's merged stretches that no
  # progress proves, as unproven does in Go: not within LEAD of credited time
  # before a commit, nor within GRACE of credited time after one, after the
  # first stretch, or after a gap of REST. Each part lies within one stretch.
  def unproven(iv, progress)
    return [] if iv.empty?
    cum = [0]
    iv.each { |x| cum << cum.last + x[:end] - x[:start] }
    pos = lambda do |t|
      i = iv.index { |x| x[:end] > t }
      i.nil? ? cum.last : cum[i] + [0, t - iv[i][:start]].max
    end
    full = [[0, GRACE]]
    (1...iv.length).each { |i| full << [cum[i], cum[i] + GRACE] if iv[i][:start] - iv[i - 1][:end] >= REST }
    progress.each { |p| full << [pos.call(p) - LEAD, pos.call(p) + GRACE] }
    gaps = []
    at = 0
    full.sort_by(&:first).each do |from, to|
      gaps << [at, from] if from > at
      at = [at, to].max
    end
    gaps << [at, cum.last] if at < cum.last
    iv.each_with_index.flat_map do |x, i|
      gaps.filter_map do |g_from, g_to|
        from = [g_from, cum[i]].max
        to = [g_to, cum[i + 1]].min
        { start: x[:start] + from - cum[i], end: x[:start] + to - cum[i] } if to > from
      end
    end
  end

  # squeeze cuts a stretch where it crosses an unproven region and shrinks
  # each piece inside one toward the region's start, to 1/UNPROVEN of its
  # length, keeping the stretch's other keys.
  def squeeze(x, regions)
    out = []
    at = x[:start]
    regions.each do |g|
      next if g[:end] <= at || g[:start] >= x[:end]
      out << x.merge(start: at, end: g[:start]) if g[:start] > at
      from = [at, g[:start]].max
      to = [x[:end], g[:end]].min
      out << x.merge(start: g[:start] + (from - g[:start]) / UNPROVEN, end: g[:start] + (to - g[:start]) / UNPROVEN)
      at = to
    end
    out << x.merge(start: at, end: x[:end]) if x[:end] > at
    out.select { |s| s[:end] > s[:start] }
  end

  def clip(stretches, from, to) = stretches.map { |s| s.merge(start: [s[:start], from].max, end: [s[:end], to].min) }.select { |s| s[:end] > s[:start] }

  # prove cuts one project's stretches down where no progress proves them.
  def prove(stretches, progress)
    regions = unproven(merge(stretches), progress)
    regions.empty? ? stretches : stretches.flat_map { |s| squeeze(s, regions) }
  end

  # union merges stretches, with witnessed time winning where they overlap.
  def union(stretches)
    total = ->(l) { l.sum { |x| x[:end] - x[:start] } }
    all = total.call(merge(stretches))
    seen = total.call(merge(stretches.select { |s| s[:witnessed] }))
    { witnessed: seen, unwitnessed: all - seen }
  end

  # split_projects shares time between projects: where stretches of several
  # projects overlap, that time is divided equally between them. Each project's
  # share is witnessed when that project has a witnessed stretch then, so
  # another project's witnessed time doesn't vouch for it. Within a project,
  # witnessed time wins, as in union. The shares are whole milliseconds that
  # add up to the time all the stretches cover.
  def split_projects(by_project)
    shares = {}
    edges = []
    by_project.each do |project, list|
      shares[project] = { witnessed: 0.0, unwitnessed: 0.0 }
      list.each { |s| edges << [s[:start], 1, project, s[:witnessed]] << [s[:end], -1, project, s[:witnessed]] }
    end
    edges = stable_sort(edges) { |e| e[0] }
    open = {}
    seen = Hash.new(0)
    edges.each_with_index do |(t, delta, project, witnessed), i|
      n = (open[project] || 0) + delta
      n > 0 ? open[project] = n : open.delete(project)
      seen[project] += delta if witnessed
      nxt = edges[i + 1]&.first
      next if nxt.nil? || nxt == t || open.empty?
      open.each_key { |p| shares[p][seen[p] > 0 ? :witnessed : :unwitnessed] += (nxt - t).fdiv(open.size) }
    end
    all = merge(by_project.values.flatten).sum { |x| x[:end] - x[:start] }
    witnessed = js_round(shares.values.sum { |v| v[:witnessed] }).clamp(0, all)
    apportion(shares, :witnessed, witnessed)
    apportion(shares, :unwitnessed, all - witnessed)
    shares
  end

  # apportion rounds the key's values of the projects in place to whole numbers
  # that add up to total: each is rounded down, and what's left goes a unit at
  # a time to the largest remainders, ties to the project named first.
  def apportion(projects, key, total)
    order = projects.keys.sort_by(&:to_s)
    exact = order.to_h { |k| [k, projects[k][key]] }
    order.each { |k| projects[k][key] = exact[k].floor }
    left = total - projects.values.sum { |v| v[key] }
    by_rest = stable_sort(order) { |k| -(exact[k] - exact[k].floor) }
    by_rest.cycle.first(left).each { |k| projects[k][key] += 1 } if left > 0 && !order.empty?
    by_rest.reverse.select { |k| projects[k][key] > 0 }.first(-left).each { |k| projects[k][key] -= 1 } if left < 0
    projects
  end

  # js_round rounds as JavaScript's Math.round does: halves up.
  def js_round(x) = (x + 0.5).floor

  # cap_day holds a day's credited time to DAY_CAP, cutting unwitnessed time
  # first, and its projects keep adding up to it.
  def cap_day(t, span)
    sum = t[:witnessed] + t[:unwitnessed]
    return t if span > 86_400_000 || sum <= DAY_CAP
    witnessed = [t[:witnessed], DAY_CAP].min
    unwitnessed = DAY_CAP - witnessed
    wf = t[:witnessed] != 0 ? witnessed.fdiv(t[:witnessed]) : 1
    uf = t[:unwitnessed] != 0 ? unwitnessed.fdiv(t[:unwitnessed]) : 1
    t[:projects].each_value { |p| p[:witnessed] *= wf; p[:unwitnessed] *= uf }
    apportion(t[:projects], :witnessed, witnessed)
    apportion(t[:projects], :unwitnessed, unwitnessed)
    t[:witnessed] = witnessed
    t[:unwitnessed] = unwitnessed
    t[:uncapped] = sum
    t
  end

  # seconds is a day's totals in whole seconds, as the site keeps them, with
  # each project's witnessed and unwitnessed seconds adding up to the day's.
  def seconds(t)
    projects = t[:projects].transform_values { |p| { witnessed: p[:witnessed] / 1000.0, unwitnessed: p[:unwitnessed] / 1000.0, prompts: p[:prompts] } }
    witnessed = js_round(t[:witnessed] / 1000.0)
    unwitnessed = js_round((t[:witnessed] + t[:unwitnessed]) / 1000.0) - witnessed
    apportion(projects, :witnessed, witnessed)
    apportion(projects, :unwitnessed, unwitnessed)
    { witnessed: witnessed, unwitnessed: unwitnessed, uncapped: t[:uncapped] && js_round(t[:uncapped] / 1000.0), projects: projects }
  end

  def sessions_of(recs)
    by = {}
    recs.each { |r| (by["#{r["tool"]}\0#{r["session"]}"] ||= []) << r }
    by
  end

  # totals credits records by session, clips the stretches to [from, to), and adds them up.
  def totals(all_recs, from, to)
    recs = all_recs.reject { |r| r["sha"] }
    t = { witnessed: 0, unwitnessed: 0, prompts: 0, tokens_in: 0, tokens_out: 0, tokens_cached: 0, lines_added: 0, lines_removed: 0, projects: {} }
    by_project = {}
    sessions_of(recs).each_value do |list|
      sorted = stable_sort(list) { |r| r["t"] }
      k = kinds(sorted)
      project = sorted.find { |r| r["project"].to_s != "" }&.dig("project") || ""
      (by_project[project] ||= []).concat(credit(sorted))
      p = (t[:projects][project] ||= { witnessed: 0, unwitnessed: 0, prompts: 0 })
      sorted.each_with_index do |r, i|
        next if r["t"] < from || r["t"] >= to
        if k[i] == "human"
          t[:prompts] += 1
          p[:prompts] += 1
        end
        t[:tokens_in] += r["in"] || 0
        t[:tokens_out] += r["out"] || 0
        t[:tokens_cached] += r["cached"] || 0
        t[:lines_added] += r["added"] || 0
        t[:lines_removed] += r["removed"] || 0
      end
    end
    # Progress proves whole stretches, and only then are they cut to [from, to),
    # so the days a run crosses add up to the run, as in Go.
    commits = commit_times(all_recs)
    by_project.each_key { |project| by_project[project] = clip(prove(by_project[project], commits[project] || []), from, to) }
    # The day's witnessed and unwitnessed time is its projects', so they agree on which is which.
    split_projects(by_project).each do |project, share|
      t[:projects][project].merge!(share)
      t[:witnessed] += share[:witnessed]
      t[:unwitnessed] += share[:unwitnessed]
    end
    cap_day(t, to - from)
  end

  MAX_SKEW = 3_600_000
  SKEW_AGREE = 60_000
  SKEW_HOLD = 86_400_000

  # next_clock folds one reading, now minus the time the computer said it sent the batch, into its clock.
  def next_clock(clock, reading, now)
    return clock if reading.nil? || !reading.finite? || reading.abs > MAX_SKEW
    r = js_round(reading / 1000.0) * 1000
    clock ||= { "pin" => 0 }
    return { "pin" => clock["pin"] } if (r - clock["pin"]).abs <= SKEW_AGREE
    if !clock["cand"].nil? && !clock["since"].nil? && (r - clock["cand"]).abs <= SKEW_AGREE
      return now - clock["since"] >= SKEW_HOLD ? { "pin" => clock["cand"] } : clock
    end
    { "pin" => clock["pin"], "cand" => r, "since" => now }
  end

  # How long a different UTC offset must be the only one sent before an account's calendar moves to it.
  OFFSET_HOLD = 3 * 86_400_000

  # next_offset folds the UTC offset a batch names into the account's pin.
  def next_offset(was, offset, now)
    return { "pin" => offset, "seen" => now } unless was
    return { "pin" => was["pin"], "seen" => now } if offset == was["pin"]
    if was["cand"] == offset && !was["since"].nil?
      return now - was["since"] >= OFFSET_HOLD && now - (was["seen"] || 0) >= OFFSET_HOLD ? { "pin" => offset, "seen" => now } : was
    end
    was.merge("cand" => offset, "since" => now)
  end

  LONG_DAY = 16 * 3600
  QUICK = 15_000
  BREAK = 2 * 3_600_000
  MARATHON = 16 * 3_600_000
  ROLLING_DAY = 14 * 3_600_000

  def pct(n) = "#{js_round(n * 100)}%"
  def hours(ms) = "#{fmt_num(js_round(ms / 3_600_000.0 * 10) / 10.0)} hours"
  def fmt_num(x) = x == x.to_i ? x.to_i.to_s : x.to_s

  def most_in(spans, window)
    most = 0
    spans.each_index do |i|
      until_t = spans[i][:start] + window
      sum = 0
      j = i
      while j < spans.length && spans[j][:start] < until_t
        sum += [spans[j][:end], until_t].min - spans[j][:start]
        j += 1
      end
      most = [most, sum].max
    end
    most
  end

  def session_lists(recs) = sessions_of(recs).values.map { |l| stable_sort(l) { |r| r["t"] } }

  # flags looks for what a script that sends records live would leave behind.
  def flags(all, day_totals)
    recs = all.select { |r| timed?(r) }
    out = []
    long = day_totals.select { |d| d[:witnessed_seconds] >= LONG_DAY || d[:uncapped_seconds].to_i != 0 }
    if long.any?
      days = long.map { |d| d[:uncapped_seconds].to_i != 0 ? "#{d[:day]} (#{hours(d[:uncapped_seconds] * 1000)} recorded)" : d[:day] }.join(", ")
      out << { kind: "long-day", text: "16+ hours in a day on #{days}." }
    end
    prompts = stable_sort(recs.select { |r| r["human"] }) { |r| r["t"] }
    gaps = prompts.each_cons(2).map { |a, b| b["t"] - a["t"] }.select { |g| g < 30 * 60_000 }
    if gaps.length >= 10
      mean = gaps.sum.fdiv(gaps.length)
      sd = Math.sqrt(gaps.sum { |g| (g - mean)**2 } / gaps.length)
      if sd / mean < 0.05
        out << { kind: "steady-gaps", text: "#{gaps.length + 1} prompts at near-identical intervals (~#{js_round(mean / 1000)}s each)." }
      elsif gaps.length >= 20 && sd / mean < 0.15
        out << { kind: "even-gaps", text: "#{gaps.length + 1} prompts at even intervals (~#{js_round(mean / 1000)}s, ±#{js_round(sd / 1000)}s)." }
      end
    end
    turns = quick = asked = unanswered = 0
    session_lists(recs).each do |list|
      list.each_with_index do |r, i|
        next unless r["human"]
        asked += 1
        prev = i > 0 ? list[i - 1] : nil
        nxt = list[i + 1]
        if prev && !prev["human"]
          turns += 1
          quick += 1 if r["t"] - prev["t"] < QUICK
        end
        unanswered += 1 if nxt && nxt["human"]
      end
    end
    out << { kind: "quick-replies", text: "#{pct(quick.fdiv(turns))} of #{turns} prompts sent within 15s of the agent's reply." } if turns >= 30 && quick.fdiv(turns) > 0.3
    out << { kind: "unanswered", text: "#{pct(unanswered.fdiv(asked))} of #{asked} prompts sent before the agent replied." } if asked >= 20 && unanswered < asked && unanswered.fdiv(asked) > 0.25
    times = recs.map { |r| r["t"] }.sort
    longest = 0
    from = times[0] || 0
    (1..times.length).each do |i|
      if i == times.length || times[i] - times[i - 1] >= BREAK
        longest = [longest, times[i - 1] - from].max
        from = times[i] || 0
      end
    end
    out << { kind: "no-break", text: "Active for #{hours(longest)} without a 2-hour break." } if longest > MARATHON
    spans = []
    stable_sort(session_lists(recs).flat_map { |l| credit(l) }) { |s| s[:start] }.each do |st|
      last = spans.last
      if last && st[:start] <= last[:end]
        last[:end] = [last[:end], st[:end]].max
      else
        spans << { start: st[:start], end: st[:end] }
      end
    end
    most = most_in(spans, 24 * 3_600_000)
    out << { kind: "rolling-day", text: "#{hours(most)} credited within 24 hours." } if most > ROLLING_DAY
    out << { kind: "no-turn-ends", text: "#{prompts.length} prompts with no agent replies." } if prompts.length >= 5 && recs.none? { |r| !r["human"] }
    silent = recs.select { |r| !r["human"] && r["tool"] == "amp" && r["event"] == "agent.end" && (r["in"] || 0) == 0 && (r["out"] || 0) == 0 }
    out << { kind: "no-tokens", text: "#{silent.length} Amp turns ended with no tokens, which Amp always reports." } if silent.length >= 3
    skewed = recs.select { |r| (r["skew"] || 0).abs > WITNESS }
    if skewed.any?
      most_skew = skewed.map { |r| r["skew"].abs }.max
      out << { kind: "clock-skew", text: "#{skewed.length} record#{skewed.length == 1 ? "" : "s"} had a clock off by over 5m (up to #{js_round(most_skew / 60_000.0)}m); excess time is unwitnessed." }
    end
    clamped = all.count { |r| r["clamped"] }
    out << { kind: "clamped", text: "#{clamped} record#{clamped == 1 ? "" : "s"} exceeded 200M tokens or 1M lines and #{clamped == 1 ? "was" : "were"} capped." } if clamped > 0
    out
  end

  # blocks groups the credited time of records in [from, to) into work blocks
  # per project, as helios's reports do, and puts each record's prompts,
  # tokens, and lines in the block it falls in.
  def blocks(all_recs, from, to)
    recs = all_recs.reject { |r| r["sha"] }
    commits = commit_times(all_recs)
    by_project = {}
    sessions_of(recs).each_value do |list|
      sorted = stable_sort(list) { |r| r["t"] }
      project = sorted.find { |r| r["project"].to_s != "" }&.dig("project") || ""
      p = (by_project[project] ||= { s: [], whole: [], recs: [] })
      credit(sorted).each do |st|
        start = [st[:start], from].max
        finish = [st[:end], to].min
        p[:whole] << st.merge(tool: sorted[0]["tool"])
        p[:s] << { start: start, end: finish, tool: sorted[0]["tool"] } if finish > start
      end
      timed_recs = sorted.select { |r| timed?(r) }
      k = kinds(timed_recs)
      kind_of = timed_recs.each_with_index.to_h { |r, i| [r.object_id, k[i]] }
      sorted.each { |r| p[:recs] << [r, kind_of[r.object_id] || "agent"] if r["t"] >= from && r["t"] < to }
    end
    out = []
    by_project.each do |project, v|
      s = stable_sort(v[:s]) { |x| x[:start] }
      mine = []
      s.each do |x|
        b = mine.last
        if b && x[:start] - b[:end] < BLOCK_GAP
          b[:end] = [b[:end], x[:end]].max
          b[:tools] << x[:tool] unless b[:tools].include?(x[:tool])
        else
          mine << { project: project, start: x[:start], end: x[:end], engaged: 0, prompts: 0, in: 0, out: 0, cached: 0, added: 0, removed: 0, tools: [x[:tool]], skills: Hash.new(0) }
        end
      end
      # A block spans the clock time worked; engaged is what of it progress proved.
      proved = clip(prove(stable_sort(v[:whole]) { |x| x[:start] }, commits[project] || []), from, to)
      mine.each do |b|
        spans = proved.select { |x| x[:start] >= b[:start] && x[:end] <= b[:end] }
        b[:engaged] = merge(spans).sum { |x| x[:end] - x[:start] }
        b[:tool_ms] = tool_ms(spans)
      end
      v[:recs].each do |r, kind|
        b = mine.find { |bl| r["t"] >= bl[:start] && r["t"] <= bl[:end] + BLOCK_GAP } || mine.reverse.find { |bl| bl[:start] <= r["t"] }
        next unless b
        b[:prompts] += 1 if kind == "human"
        b[:in] += r["in"] || 0
        b[:out] += r["out"] || 0
        b[:cached] += r["cached"] || 0
        b[:added] += r["added"] || 0
        b[:removed] += r["removed"] || 0
        Array(r["skills"]).each { |s| b[:skills][[s["name"], s["source"]]] += 1 }
      end
      out.concat(mine)
    end
    stable_sort(out) { |b| b[:start] }
  end

  # tool_ms divides a block's credited stretches among the tools that earned
  # them, in milliseconds: a moment one tool alone was credited is that
  # tool's, and a moment several were is split evenly among them, as
  # toolSeconds does in Go (internal/timeline).
  def tool_ms(spans)
    cuts = spans.flat_map { |x| [x[:start], x[:end]] }.uniq.sort
    out = Hash.new(0.0)
    cuts.each_cons(2) do |from, to|
      tools = spans.select { |x| x[:start] <= from && x[:end] >= to }.map { |x| x[:tool] }.uniq
      tools.each { |t| out[t] += (to - from).fdiv(tools.length) }
    end
    out
  end
end
