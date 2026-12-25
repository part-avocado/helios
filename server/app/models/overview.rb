# Overview: the whole site's numbers, for superadmins: how many people and
# hours, how long they sit down to work, and how active their work blocks are
# next to the standard arc. Every number is about the accounts with MIN_HOURS
# or more in all; only the list of how far each person lies from the arc has
# smaller ones too, as a new account may be a fake one. Banned accounts are
# left out, until the ban is lifted, and deleted ones, since a person who
# signs up again may sync the same time again.
#
# The arc is the % active of blocks by their length. The standard is the one
# the blocks of STANDARD's project draw: short blocks are nearly all active,
# and longer ones less so. It is read afresh each time, so it moves as that
# project does.
#
# The database adds everything up, so the blocks of everyone never leave it.
module Overview
  STANDARD = { handle: "partavocado", project: "github.com/part-avocado/helios" }.freeze
  # An account with less time than this in all is only in the list of people.
  MIN_HOURS = 50
  # A person with fewer blocks to compare isn't in that list: one odd block would decide where they are.
  MIN_BLOCKS = 5
  # Where each step of block length begins, in minutes. The last has no end.
  STEPS = [0, 5, 15, 30, 45, 60, 90, 120, 180, 240].freeze

  # Every work block of the accounts in ?2, from each computer's latest
  # report and the account's cloud records, but for the computers in ?1. A
  # block of no length has no % active, so it is left out.
  BLOCKS = <<~SQL
    blocks AS MATERIALIZED (
    	SELECT user_id, project, s, e, engaged FROM (
    		SELECT c.user_id, p.key AS project, b.value ->> 0 AS s, b.value ->> 1 AS e, b.value ->> 2 AS engaged
    		FROM computers c, json_each(CASE c.blocks WHEN '' THEN '{}' ELSE c.blocks END) p, json_each(p.value, '$[4]') b
    		WHERE c.id NOT IN (SELECT value FROM json_each(?1))
    		UNION ALL
    		SELECT d.user_id, b.value ->> 8, b.value ->> 0, b.value ->> 1, b.value ->> 2
    		FROM prompt_days d, json_each(d.blocks) b WHERE d.computer_id = '#{Reports::CLOUD}'
    	) WHERE e > s AND user_id IN (SELECT value FROM json_each(?2))
    )
  SQL

  module_function

  def summary
    old_cloud, counted_twice = duplicates
    everyone = DB.all(*people_query(counted_twice))
    people = everyone.select { |p| p[:seconds] >= MIN_HOURS * 3600 }
    ids, all_ids = [people, everyone].map { |l| JSON.generate(l.map { |p| p[:user_id] }) }
    projects, sessions, steps, names = DB.batch([
      projects_query(counted_twice, ids), sessions_query(old_cloud, ids), steps_query(old_cloud, all_ids),
      ["SELECT id, slack_name AS name, slack_id FROM users WHERE id IN (SELECT value FROM json_each(?))", all_ids]
    ]).map { |r| r[:rows] }
    projects = projects.first
    seconds = everyone.to_h { |p| [p[:user_id], p[:seconds]] }
    counted = steps.select { |r| seconds[r[:user_id]] >= MIN_HOURS * 3600 }
    total = people.sum { |p| p[:seconds] }
    {
      min_hours: MIN_HOURS,
      min_blocks: MIN_BLOCKS,
      users: people.length,
      engaged_seconds: total,
      # Each person's project is one project, so a repository two people share is two.
      projects: projects[:projects],
      seconds_per_person: per(total, people.length),
      seconds_per_project: per(projects[:seconds], projects[:projects]),
      sessions: sessions.first,
      blocks: blocks(counted),
      people: deviations(steps, counted, names.map { |n| n.merge(engaged_seconds: seconds[n[:id]]) })
    }
  end

  def per(sum, n) = n > 0 ? sum.fdiv(n).round : 0

  # duplicates lists the computers whose time is also in the records: the old
  # Amp-cloud computers, whose blocks are too, and with them those that sent
  # reports before records, as Reports.person_totals leaves out.
  def duplicates
    rows = DB.all(<<~SQL, Reports::RECORDS)
      SELECT c.id, c.user_id,
      	EXISTS (SELECT 1 FROM prompt_days p WHERE p.user_id = c.user_id AND p.computer_id = c.id) AS own,
      	EXISTS (SELECT 1 FROM prompt_days p WHERE p.user_id = c.user_id AND p.computer_id = '#{Reports::CLOUD}') AS cloud
      FROM computers c WHERE c.since != ? AND c.user_id IN (SELECT user_id FROM prompt_days)
    SQL
    old_cloud = rows.select { |c| c[:cloud] == 1 && Events.cloud_computer(c[:user_id])[:id] == c[:id] }.map { |c| c[:id] }
    [old_cloud, old_cloud | rows.select { |c| c[:own] == 1 }.map { |c| c[:id] }].map { |ids| JSON.generate(ids) }
  end

  # people_query lists the accounts with any time, but for banned and deleted ones, each with its time in all.
  def people_query(skip) = [<<~SQL, skip, Reports::RECORDS]
    SELECT user_id, SUM(s) AS seconds FROM (
    	SELECT user_id, engaged_seconds AS s FROM computers WHERE since != ?2 AND id NOT IN (SELECT value FROM json_each(?1))
    	UNION ALL
    	SELECT user_id, witnessed_seconds + unwitnessed_seconds FROM prompt_days WHERE computer_id = ''
    ) WHERE user_id IN (SELECT id FROM users WHERE deleted_at IS NULL AND slack_id NOT IN (SELECT slack_id FROM bans WHERE lifted_at IS NULL))
    GROUP BY user_id HAVING SUM(s) > 0
  SQL

  def projects_query(skip, ids) = [<<~SQL, skip, Reports::RECORDS, ids]
    SELECT COUNT(*) AS projects, COALESCE(SUM(s), 0) AS seconds FROM (
    	SELECT user_id, project, SUM(s) AS s FROM (
    		SELECT c.user_id, p.key AS project, p.value ->> 1 AS s
    		FROM computers c, json_each(CASE c.projects WHEN '' THEN '{}' ELSE c.projects END) p
    		WHERE c.since != ?2 AND c.id NOT IN (SELECT value FROM json_each(?1))
    		UNION ALL
    		SELECT d.user_id, p.key, (p.value ->> 0) + (p.value ->> 1) FROM prompt_days d, json_each(d.projects) p WHERE d.computer_id = ''
    	) WHERE user_id IN (SELECT value FROM json_each(?3)) GROUP BY user_id, project HAVING SUM(s) > 0
    )
  SQL

  # A session is one person's work on any project and computer, until a break
  # of BLOCK_GAP, which also ends a block.
  def sessions_query(skip, ids) = [<<~SQL, skip, ids, Timeline::BLOCK_GAP]
    WITH #{BLOCKS.chomp},
    spans AS (SELECT DISTINCT user_id, s, e FROM blocks),
    follows AS (SELECT *, MAX(e) OVER (PARTITION BY user_id ORDER BY s, e ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS was FROM spans),
    numbered AS (SELECT *, SUM(was IS NULL OR s - was >= ?3) OVER (PARTITION BY user_id ORDER BY s, e ROWS UNBOUNDED PRECEDING) AS n FROM follows),
    sessions AS (SELECT (MAX(e) - MIN(s)) / 1000.0 AS secs FROM numbered GROUP BY user_id, n),
    ranked AS (SELECT secs, ROW_NUMBER() OVER (ORDER BY secs) AS i, COUNT(*) OVER () AS n FROM sessions)
    SELECT COUNT(*) AS count, CAST(ROUND(COALESCE(AVG(secs), 0)) AS INTEGER) AS average_seconds,
    	CAST(ROUND(COALESCE(AVG(CASE WHEN i IN ((n + 1) / 2, (n + 2) / 2) THEN secs END), 0)) AS INTEGER) AS median_seconds
    FROM ranked
  SQL

  # steps_query adds up each person's blocks by step of length, the standard's apart from the rest.
  def steps_query(skip, ids)
    step = STEPS.each_with_index.drop(1).reverse.map { |m, i| "WHEN secs >= #{m * 60} THEN #{i}" }.join(" ")
    [<<~SQL, skip, ids, STANDARD[:handle], STANDARD[:project]]
      WITH #{BLOCKS.chomp},
      sized AS (
      	SELECT user_id, (e - s) / 1000.0 AS secs, MIN(1.0, engaged * 1000.0 / (e - s)) AS share,
      		project = ?4 AND user_id IN (SELECT id FROM users WHERE handle = ?3) AS standard FROM blocks
      )
      SELECT user_id, standard, CASE #{step} ELSE 0 END AS step, COUNT(*) AS n, SUM(secs) AS secs, SUM(share) AS share FROM sized GROUP BY 1, 2, 3
    SQL
  end

  # blocks is the averages and arc of the standard's blocks and of everyone
  # else's, and how many points more active the others' are than the
  # standard's of the same length: over the steps both have, weighted by the
  # others' blocks. Averages alone would mix that with who works longer blocks.
  def blocks(rows)
    standard, others = [1, 0].map { |k| by_step(rows.select { |r| r[:standard] == k }) }
    both = others.keys & standard.keys
    n = both.sum { |i| others[i][:n] }
    gap = both.sum { |i| others[i][:share] - standard[i][:share] / standard[i][:n] * others[i][:n] }
    { standard: averages(standard.values).merge(STANDARD), others: averages(others.values), difference: n > 0 ? (gap / n).round(4) : nil,
      steps: STEPS.each_with_index.map { |m, i| { from_minutes: m, to_minutes: STEPS[i + 1], standard: averages([standard[i]].compact), others: averages([others[i]].compact) } } }
  end

  # deviations is how far each person's blocks lie from the standard arc, the
  # farthest first: deviation is the gap at each step, either way, averaged by
  # their blocks, so being above the arc at one length and below it at another
  # doesn't cancel out, as it does in difference. Where the standard has no
  # blocks of a length, its nearest shorter step stands in. The arc falls with
  # length, so there only being more active than that counts. The arc is the one
  # that blocks shows, from the rows counted there.
  def deviations(rows, counted, names)
    arc = by_step(counted.select { |r| r[:standard] == 1 }).transform_values { |r| r[:share] / r[:n] }
    mine = rows.select { |r| r[:standard] == 0 }.group_by { |r| r[:user_id] }
    people = names.filter_map do |who|
      steps = by_step(mine[who[:id]] || [])
      gaps = steps.filter_map do |i, r|
        from = arc.keys.select { |k| k <= i }.max or next
        gap = r[:share] / r[:n] - arc[from]
        [r[:n], from == i ? gap : [gap, 0].max]
      end
      n = gaps.sum(&:first)
      next if n < MIN_BLOCKS
      who.merge(blocks: n, deviation: (gaps.sum { |k, g| k * g.abs } / n).round(4), difference: (gaps.sum { |k, g| k * g } / n).round(4),
        steps: STEPS.each_index.map { |i| averages([steps[i]].compact) })
    end
    Timeline.stable_sort(people) { |p| -p[:deviation] }
  end

  def by_step(rows) = rows.group_by { |r| r[:step] }.transform_values { |l| %i[n secs share].to_h { |k| [k, l.sum { |r| r[k] }] } }

  def averages(rows)
    n = rows.sum { |r| r[:n] }
    { count: n, average_seconds: n > 0 ? (rows.sum { |r| r[:secs] } / n).round : nil, active: n > 0 ? (rows.sum { |r| r[:share] } / n).round(4) : nil }
  end
end
