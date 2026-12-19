# Public profiles, at /@handle: what anyone can read about a person without
# signing in. A profile shows the handle, never the name or Slack ID, and
# names a project only when it is a public repository or its owner chose to
# show it. Folders on a person's computer are never shown.
module Profile
  # A handle: 3 to 30 lowercase letters, digits, and hyphens, starting and ending with a letter or digit.
  # The theme experiments a person can pick in Settings: '' is none picked,
  # which shows sato (site/theme.js), "current" is the site's own look, and
  # each other one names its folder in site/themes.
  LOOKS = ["", "current", "sato", "product"].freeze
  HANDLE = /\A[a-z0-9](?:[a-z0-9-]{1,28})[a-z0-9]\z/
  MAX_REPOS = 10

  module_function

  # visible_owner returns whose profile /@handle is, or nil when no one may see it.
  def visible_owner(handle)
    return nil unless handle.downcase.match?(HANDLE)
    user = Auth.user_by_handle(handle)
    user && user.profile_public && !user.ban ? user : nil
  end

  # choices returns a person's choices for their projects, by project key.
  def choices(user_id)
    DB.all(*choices_query(user_id)).to_h do |r|
      [r[:project_key], { shown: r[:shown] == 1 }.merge(r[:repos].nil? ? {} : { repos: JSON.parse(r[:repos]) }, r[:goal].nil? ? {} : { goal: r[:goal] })]
    end
  end

  def choices_query(user_id) = ["SELECT project_key, shown, repos, goal FROM project_settings WHERE user_id = ?", user_id]

  # goals is how many days a week the person wants to work on each project that has a goal, by project key.
  def goals(user_id) = choices(user_id).filter_map { |key, c| [key, c[:goal]] if c[:goal] }.to_h

  def shown?(key, choices) = choices.dig(key, :shown).nil? ? !PublicApi.repo(key).nil? : choices[key][:shown]

  def repos_of(key, choices) = choices.dig(key, :repos) || (PublicApi.repo(key) ? [PublicApi.repo(key)] : [])

  # github_repo reads a GitHub repository as typed, and returns github.com/owner/name, or nil.
  def github_repo(text)
    m = %r{\A(?:(?:https?://)?(?:www\.)?github\.com[/:]|git@github\.com:)?([A-Za-z0-9][A-Za-z0-9-]{0,38})/([\w.-]{1,100}?)(?:\.git)?/?\z}.match(text.strip)
    return nil if m.nil? || m[2] == "." || m[2] == ".."
    "github.com/#{m[1]}/#{m[2]}"
  end

  # json answers GET /api/public/v1/users/{handle}.
  def json(handle)
    user = visible_owner(handle) or raise Refusal.new(404, "No such profile.")
    now = Helios.now_ms
    totals, ch, git, blocks = DB.prefetch([*Reports.person_totals_queries(user.id), choices_query(user.id), Git.project_commits_query(user.id), *Reports.week_queries(user.id)]) do
      [Reports.person_totals(user.id), choices(user.id), Git.project_commits(user.id), Reports.week(user.id, now)]
    end
    per_day = Hash.new(0)
    totals[:days].each { |c| c.each { |date, s| per_day[date] += s } }
    named, unnamed = totals[:projects].partition { |p| shown?(p[:key], ch) }
    {
      handle: user.handle,
      avatar: user.avatar_public ? Avatar.path(user) : nil,
      joined: Helios.iso(user.created_at)[0, 7],
      engaged_seconds: totals[:engaged_seconds],
      days: per_day.keys.sort.map { |d| { date: d, engaged_seconds: per_day[d] } },
      projects: named.map do |p|
        repos = repos_of(p[:key], ch)
        g = PublicApi.repo(p[:key]) && repos[0] == PublicApi.repo(p[:key]) ? git[p[:key]] : nil
        { name: p[:name], repo: repos[0], repos: repos, engaged_seconds: p[:engaged_seconds] }
          .merge(g ? { checked: g[:checked], commits: g[:commits].reject { |c| c["replaced_by"] }.first(5).map { |c| { sha: c["sha"], t: c["t"], found: c.fetch("found", nil) } } } : {})
      end,
      other_projects: { count: unnamed.length, engaged_seconds: unnamed.sum { |p| p[:engaged_seconds] } },
      week: week(blocks, ch)
    }
  end

  # week is each work block that ended in the last Reports::WEEK_DAYS days
  # (Reports.week, saved as each sync arrived), oldest first: when it ran,
  # its engaged time, and its tools, and its project's name only when the
  # profile shows that project. The viewer's page splits them into its own days.
  def week(blocks, choices)
    blocks.map do |b|
      { start: b[:s], end: b[:e], engaged_seconds: b[:engaged].round, tools: b[:tools] }.merge(shown?(b[:key], choices) ? { project: b[:name] } : {})
    end
  end

  def escape_xml(s) = s.gsub(/[&<>"']/, "&" => "&amp;", "<" => "&lt;", ">" => "&gt;", '"' => "&quot;", "'" => "&apos;")

  # badge answers GET /api/public/v1/users/{handle}/badge.svg: the profile's hours, in all or in one project it names.
  def badge(handle, project)
    user = visible_owner(handle) or raise Refusal.new(404, "No such profile.")
    label = "helios"
    if project
      ch = choices(user.id)
      asked = github_repo(project)&.downcase
      p = Reports.person_projects(user.id).find do |x|
        shown?(x[:key], ch) && (PublicApi.repo(x[:key]) == project || x[:name] == project || repos_of(x[:key], ch).any? { |r| r.downcase == asked })
      end
      raise Refusal.new(404, "That profile has no such project.") unless p
      label = "helios: #{p[:name]}"
      seconds = p[:engaged_seconds]
    else
      seconds = Reports.person_engaged(user.id)
    end
    # The same "44h 45m" the profile page shows.
    value = AccountLog.dur(seconds)
    w = ->(s) { Timeline.js_round(s.length * 7 + 12) }
    lw, vw = w.call(label), w.call(value)
    l, v = escape_xml(label), escape_xml(value)
    num = ->(x) { x == x.to_i ? x.to_i.to_s : x.to_s }
    <<~SVG.chomp
      <svg xmlns="http://www.w3.org/2000/svg" width="#{lw + vw}" height="20" role="img" aria-label="#{l}: #{v}"><title>#{l}: #{v}</title>
      <clipPath id="r"><rect width="#{lw + vw}" height="20" rx="3"/></clipPath>
      <g clip-path="url(#r)"><rect width="#{lw}" height="20" fill="#555"/><rect x="#{lw}" width="#{vw}" height="20" fill="#2f81f7"/></g>
      <g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" font-size="11"><text x="#{num.call(lw / 2.0)}" y="14">#{l}</text><text x="#{num.call(lw + vw / 2.0)}" y="14">#{v}</text></g>
      </svg>
    SVG
  end

  # own is what the owner sees of their profile in Settings.
  def own(user) = { look: user.look, handle: user.handle, public: user.profile_public, avatar: Avatar.path(user), avatar_public: user.avatar_public, projects: own_projects(user) }

  # own_projects is each of the owner's projects, with whether their profile shows it, the repositories linked to it, and its card (ProjectCard), if made.
  def own_projects(user)
    ch, projects, cards = DB.prefetch([choices_query(user.id), *Reports.person_totals_queries(user.id), ProjectCard.mine_query(user.id)]) do
      [choices(user.id), Reports.person_projects(user.id), ProjectCard.mine(user.id)]
    end
    projects.map do |p|
      { key: p[:key], name: p[:name], repo: repos_of(p[:key], ch)[0], repos: repos_of(p[:key], ch), engaged_seconds: p[:engaged_seconds], shown: shown?(p[:key], ch),
        goal: ch.dig(p[:key], :goal), card: cards[p[:key]] }
    end
  end

  # update_project changes one of the owner's projects: public, repos, and goal, days a week from 1 to 7, or null for none.
  def update_project(user, body)
    key = body["key"]
    raise Refusal.new(400, "Missing project key.") unless key.is_a?(String)
    raise Refusal.new(404, "No such project.") unless Reports.person_projects(user.id).any? { |p| p[:key] == key }
    ch = choices(user.id)
    shown = shown?(key, ch)
    repos = ch.dig(key, :repos)
    if body.key?("public")
      raise Refusal.new(400, "Set public to true or false.") unless [true, false].include?(body["public"])
      shown = body["public"]
    end
    if body.key?("repos")
      raise Refusal.new(400, "Send repos as a list, such as [\"github.com/you/site\"].") unless body["repos"].is_a?(Array)
      seen = {}
      repos = []
      body["repos"].each do |r|
        one = r.is_a?(String) ? github_repo(r) : nil
        raise Refusal.new(400, "Invalid GitHub repo: #{AccountLog.js_string(r)[0, 80]}. Use github.com/owner/name.") unless one
        next if seen[one.downcase]
        seen[one.downcase] = true
        repos << one
      end
      raise Refusal.new(400, "Limit of #{MAX_REPOS} repositories per project.") if repos.length > MAX_REPOS
    end
    goal = ch.dig(key, :goal)
    if body.key?("goal")
      raise Refusal.new(400, "Set goal to 1–7 days, or null.") unless body["goal"].nil? || (body["goal"].is_a?(Integer) && body["goal"].between?(1, 7))
      goal = body["goal"]
    end
    DB.run("INSERT INTO project_settings (user_id, project_key, shown, repos, goal) VALUES (?1, ?2, ?3, ?4, ?5) ON CONFLICT (user_id, project_key) DO UPDATE SET shown = ?3, repos = ?4, goal = ?5",
      user.id, key, shown ? 1 : 0, repos && JSON.generate(repos), goal)
  end

  # update changes the owner's handle, whether the profile is public, and which projects it names.
  def update(user, body)
    changes = []
    if body.key?("handle")
      handle = AccountLog.js_string(body["handle"]).strip.downcase
      raise Refusal.new(400, "Handles must be 3–30 letters, digits, or hyphens, starting and ending with a letter or digit.") unless handle.match?(HANDLE)
      raise Refusal.new(409, "Handle is already taken.") if DB.first("SELECT 1 AS y FROM users WHERE handle = ? AND id != ?", handle, user.id)
      changes << ["UPDATE users SET handle = ? WHERE id = ?", handle, user.id]
    end
    if body.key?("public")
      raise Refusal.new(400, "Set public to true or false.") unless [true, false].include?(body["public"])
      changes << ["UPDATE users SET profile_public = ? WHERE id = ?", body["public"] ? 1 : 0, user.id]
    end
    if body.key?("avatar_public")
      raise Refusal.new(400, "Set avatar_public to true or false.") unless [true, false].include?(body["avatar_public"])
      changes << ["UPDATE users SET avatar_public = ? WHERE id = ?", body["avatar_public"] ? 1 : 0, user.id]
    end
    if body["refresh_avatar"] == true || (body["avatar_public"] == true && user.avatar_url.to_s.empty?)
      found = Avatar.find(user.slack_id)
      changes << ["UPDATE users SET slack_name = ? WHERE id = ?", found[:name], user.id] if found[:name]
      if found[:picture] then changes << ["UPDATE users SET avatar_url = ? WHERE id = ?", found[:picture], user.id]
      elsif body["refresh_avatar"] == true then raise Refusal.new(404, "No Slack profile picture found. Set one on Slack first.")
      end
    end
    if body.key?("look")
      raise Refusal.new(400, "Set look to one of: #{LOOKS.map { |l| l.empty? ? '""' : l }.join(", ")}.") unless LOOKS.include?(body["look"])
      changes << ["UPDATE users SET look = ? WHERE id = ?", body["look"], user.id]
    end
    if body.key?("projects")
      projects = body["projects"]
      raise Refusal.new(400, "projects must map project keys to true or false.") unless projects.is_a?(Hash)
      theirs = Reports.person_projects(user.id).map { |p| p[:key] }
      projects.each do |key, shown|
        raise Refusal.new(400, "projects must map project keys to true or false.") unless [true, false].include?(shown)
        raise Refusal.new(404, "No such project.") unless theirs.include?(key)
        changes << ["INSERT INTO project_settings (user_id, project_key, shown) VALUES (?1, ?2, ?3) ON CONFLICT (user_id, project_key) DO UPDATE SET shown = ?3", user.id, key, shown ? 1 : 0]
      end
    end
    return if changes.empty?
    begin
      DB.batch(changes)
    rescue => e
      raise Refusal.new(409, "Handle is already taken.") if e.message.include?("UNIQUE")
      raise
    end
    Hub.for(user.id).close_public if body["public"] == false
  end
end
