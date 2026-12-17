# Commits. A person's computer sends a `commit` record for each of their
# commits in a project with a remote (sha, author time, lines added and
# removed; never the message or code). The hub folds them into project_git,
# and an hourly check asks GitHub which claimed commits exist, and for each
# one found, its author date and the GitHub account it is linked to. The SHA
# pins the author date, so a claimed time GitHub disagrees with was changed
# after the commit was made. A commit is a Hash with string keys: sha, t,
# added, removed, seen, and once checked found, author_t, and login, or, while
# GitHub doesn't have it, asked: when the check last asked.
module Git
  # How many commits a project's row keeps.
  RECENT = 50
  # How often a project is checked again.
  EVERY = 3_600_000
  # How many projects one run checks, and how much of GitHub's hourly allowance it leaves alone.
  BATCH = 40
  RESERVE = 200
  # How long after the site first sees a commit GitHub doesn't have it keeps
  # asking, since a commit is often pushed hours or days after it's made, and
  # the longest it waits between asks.
  PUSH_WINDOW = 30 * 86_400_000
  MOST_BETWEEN = 86_400_000

  module_function

  # moved is whether GitHub dates a found commit differently from its claimed time, which git keeps to the second.
  def moved?(c) = !c["author_t"].nil? && c["author_t"].div(1000) != c["t"].div(1000)

  # due says whether the check should ask GitHub about a commit now: one never
  # asked about, one found before dates were kept, or one not found yet that
  # may have been pushed since. That one waits as long as it had gone unfound
  # when last asked, up to MOST_BETWEEN, so a commit amended away costs a few
  # dozen asks rather than one an hour.
  def due?(c, now)
    return true if !c.key?("found") || (c["found"] && !c.key?("author_t"))
    return false if c["found"]
    seen = c["seen"] || c["t"]
    asked = c["asked"] || seen
    now - seen < PUSH_WINDOW && now - asked >= (asked - seen).clamp(0, MOST_BETWEEN)
  end

  # replaced gives each commit GitHub doesn't have, but whose claimed second
  # it has in another commit, that commit's SHA as replaced_by. An amend or a
  # rebase keeps the author time, so the copy it left behind proves the same
  # time as the commit that replaced it.
  def replaced(commits)
    kept = commits.select { |c| c["found"] }.to_h { |c| [c["t"].div(1000), c["sha"]] }
    commits.map { |c| c["found"] == false && (by = kept[c["t"].div(1000)]) ? c.merge("replaced_by" => by) : c }
  end

  # remember merges new commits into a project's row.
  def remember(user_id, project, commits)
    row = DB.first("SELECT recent, claimed FROM project_git WHERE user_id = ? AND project_key = ?", user_id, project)
    have = JSON.parse(row&.dig(:recent) || "[]").to_h { |c| [c["sha"], c] }
    added = 0
    commits.each do |c|
      next if have.key?(c["sha"])
      have[c["sha"]] = c
      added += 1
    end
    return if added == 0
    recent = Timeline.stable_sort(have.values) { |c| -c["t"] }.first(RECENT)
    DB.run(<<~SQL, user_id, project, added, Helios.json(recent))
      INSERT INTO project_git (user_id, project_key, claimed, recent) VALUES (?1, ?2, ?3, ?4)
      ON CONFLICT (user_id, project_key) DO UPDATE SET claimed = claimed + ?3, recent = ?4, checked_at = NULL
    SQL
  end

  # repo_of returns owner/repo for a github.com project key, else nil.
  def repo_of(key) = key[%r{\Agithub\.com/([\w.-]+/[\w.-]+)\z}, 1]

  # check asks GitHub which unchecked commits exist, for projects not checked
  # in the last hour. Without GITHUB_TOKEN it does nothing. It stops when
  # GitHub's remaining allowance runs low, and returns how many projects it checked.
  def check(now = Helios.now_ms)
    token = Helios.env("GITHUB_TOKEN")
    return 0 if token.empty?
    api = (Helios.env("GITHUB_API").presence || "https://api.github.com").sub(%r{/+\z}, "")
    rows = DB.all(<<~SQL, now - EVERY)
      SELECT user_id, project_key, recent FROM project_git WHERE project_key LIKE 'github.com/%' AND (checked_at IS NULL OR checked_at < ?)
      ORDER BY checked_at NULLS FIRST LIMIT #{BATCH}
    SQL
    ask = lambda do |path|
      res = Http.get(api + path, headers: { "Authorization" => "Bearer #{token}", "Accept" => "application/vnd.github+json", "User-Agent" => "helios" })
      left = Integer(res.headers["x-ratelimit-remaining"] || (RESERVE + 1), exception: false) || RESERVE + 1
      { status: res.status, low: left <= RESERVE, body: res.status == 200 ? res.json : nil }
    end
    checked = 0
    rows.each do |row|
      repo = repo_of(row[:project_key])
      recent = JSON.parse(row[:recent])
      if repo
        # A repository GitHub won't show (private, or gone) leaves its commits unchecked.
        r = ask.call("/repos/#{repo}")
        if r[:status] == 200
          recent.select { |c| due?(c, now) }.each do |c|
            q = ask.call("/repos/#{repo}/commits/#{c["sha"]}")
            if q[:status] == 200
              got = q[:body] || {}
              date = Helios.parse_time(got.dig("commit", "author", "date"))
              c["found"] = true
              c["author_t"] = date if date
              c["login"] = got.dig("author", "login")
            elsif [404, 422].include?(q[:status])
              c["found"] = false
              c["asked"] = now
            end
            break if q[:low]
          end
        end
        break if r[:low]
      end
      DB.run("UPDATE project_git SET checked_at = ?, recent = ?, found = ? WHERE user_id = ? AND project_key = ?",
        now, Helios.json(recent), recent.count { |c| c["found"] }, row[:user_id], row[:project_key])
      checked += 1
    end
    checked
  end

  # project_commits returns a person's commits per project key, for their profile and dashboard.
  def project_commits_query(user_id) = ["SELECT project_key, checked_at, recent FROM project_git WHERE user_id = ?", user_id]

  def project_commits(user_id)
    DB.all(*project_commits_query(user_id))
      .to_h { |r| [r[:project_key], { checked: !r[:checked_at].nil?, commits: replaced(JSON.parse(r[:recent])) }] }
  end
end
