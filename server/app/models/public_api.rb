# The public API: what anyone with an account can read about themselves from
# a script or another site, with a read key they make in Settings. Its
# answers allow any origin, and it takes no cookies. A banned person's keys
# read nothing.
module PublicApi
  MAX_KEYS = 20
  # How many read keys one site gets by signing in. Signing in again past this revokes the oldest.
  KEYS_PER_SITE = 5
  CORS = { "access-control-allow-origin" => "*", "access-control-allow-headers" => "Authorization, Content-Type", "access-control-allow-methods" => "GET, POST, OPTIONS", "access-control-max-age" => "86400" }.freeze

  module_function

  def keys(user) = DB.all("SELECT id, name, hint, site, created_at, last_used_at FROM user_keys WHERE user_id = ? ORDER BY id DESC", user.id)

  # create_key makes a person a read key and returns it, the only time it is shown.
  def create_key(user, body, site = "")
    name = (body["name"].nil? ? "" : AccountLog.js_string(body["name"])).strip[0, 60]
    raise Refusal.new(400, "Give it a name.") if name.empty?
    unless site.empty?
      DB.run("DELETE FROM user_keys WHERE user_id = ?1 AND site = ?2 AND id NOT IN (SELECT id FROM user_keys WHERE user_id = ?1 AND site = ?2 ORDER BY id DESC LIMIT #{KEYS_PER_SITE - 1})", user.id, site)
    end
    raise Refusal.new(409, "You’ve reached the limit of #{MAX_KEYS} keys. Revoke one under Settings, then API.") if DB.first("SELECT COUNT(*) AS n FROM user_keys WHERE user_id = ?", user.id)[:n] >= MAX_KEYS
    key = "tdp_" + Helios.random_token(24)
    row = DB.first("INSERT INTO user_keys (user_id, name, hash, hint, site, created_at) VALUES (?, ?, ?, ?, ?, ?) RETURNING id", user.id, name, Auth.key_hash(key), key[0, 9], site, Helios.now_ms)
    { id: row[:id], name: name, hint: key[0, 9], key: key }
  end

  def revoke_key(user, id)
    gone = id.match?(/\A\d{1,15}\z/) ? DB.run("DELETE FROM user_keys WHERE id = ? AND user_id = ?", id.to_i, user.id) : 0
    raise Refusal.new(404, "No such key.") if gone == 0
  end

  # repo returns a project's repository when its key is one on a public host.
  def repo(key)
    host = key[%r{\A([a-z0-9.-]+)(/[^/\s]+){2,}\z}i, 1]&.downcase
    labels = host ? host.split(".", -1) : []
    return nil if labels.length < 2 || labels.any? { |l| !l.match?(/\A[a-z0-9]([a-z0-9-]*[a-z0-9])?\z/) }
    return nil if !labels.last.match?(/\A[a-z]{2,}\z/) || %w[local lan home internal localhost localdomain corp intranet private].include?(labels.last)
    key
  end

  # answer answers /api/public/v1/ as [status, headers, body].
  def answer(request)
    call = "#{request.request_method} #{request.original_fullpath.split("?", 2).first.delete_prefix("/api/public/v1")}"
    return Profile.json($1) if call =~ %r{\AGET /users/([^/]+)\z}
    raise Refusal.new(401, "Send a read key as a bearer token. Make one on your helios site under Settings, then API.") unless request.headers["Authorization"].to_s.match?(/\ABearer tdp_/)
    user = Auth.user_key_user(request) or raise Refusal.new(401, "That read key is not valid. It may have been revoked.")
    raise Refusal.new(403, Staff.ban_message) if user.ban
    case call
    when "GET /me"
      { name: user.name, slack_id: user.slack_id, created_at: user.created_at, engaged_seconds: Reports.person_engaged(user.id), synced_at: Reports.computers(user.id).first&.dig(:synced_at) }
    when "GET /projects"
      seen = Reports.project_blocks(user.id).to_h { |p| [p[:key], p] }
      { projects: Reports.person_projects(user.id).map { |p| { name: p[:name], repo: repo(p[:key]), engaged_seconds: p[:engaged_seconds], first_active: seen[p[:key]]&.dig(:first_active), last_active: seen[p[:key]]&.dig(:last_active) } } }
    when "GET /days"
      per_day = Hash.new(0)
      Reports.person_days(user.id).each { |c| c.each { |d, s| per_day[d] += s } }
      since = request.query_parameters["since"].to_s
      { days: per_day.keys.sort.select { |d| d >= since }.map { |d| { date: d, engaged_seconds: per_day[d] } } }
    else
      raise Refusal.new(404, "Not found. Available calls: GET /me, /projects, /days, /users/{handle}, and /users/{handle}/badge.svg, and POST /token.")
    end
  end
end
