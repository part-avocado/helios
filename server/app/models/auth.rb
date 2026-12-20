# Who is asking: sign-in with Hack Club Auth, the session cookie it leaves,
# the sync keys that `helios sync` sends, and the keys reviewers make.
module Auth
  SESSION_COOKIE = "helios_session"
  STATE_COOKIE = "helios_state"
  SESSION_SECONDS = 30 * 86_400
  STATE_SECONDS = 600
  # The most sync keys one person has.
  MAX_SYNC_KEYS = 50
  # The name an account's old key takes when it joins the person's other sync keys.
  OLD_KEY_NAME = "Legacy account key"

  # A person with an account. level is their place in the review app: 0 for
  # a superadmin, 1 for a neoadmin, 2 for a reviewer, nil for none; a banned
  # person has none. ban is the ban in force on them, as {reason:}, or nil.
  # slack_name is their Slack username, or nil before it is found;
  # shown_name is what the site calls them: that name, or their Slack ID.
  User = Struct.new(:id, :slack_id, :name, :slack_name, :handle, :profile_public, :avatar_url, :avatar_public, :api_key, :created_at, :admin, :level, :ban, :look, keyword_init: true) do
    def shown_name = slack_name.to_s.empty? ? slack_id : slack_name
  end

  # Selects a User's columns, with the level the reviewers table gives them and
  # the ban on them that is in force. A condition on users u follows it, with
  # ?2 standing for its value.
  USER_QUERY = <<~SQL
    SELECT u.id, u.slack_id, u.name, u.slack_name, u.handle, u.profile_public, u.avatar_url, u.avatar_public, u.api_key, u.created_at, u.look,
    	(SELECT r.level FROM reviewers r WHERE r.slack_id = u.slack_id) AS reviewer_level,
    	(SELECT json_object('reason', b.reason) FROM bans b
    	 WHERE b.slack_id = u.slack_id AND b.lifted_at IS NULL ORDER BY b.id DESC LIMIT 1) AS ban
    	FROM users u WHERE u.deleted_at IS NULL AND
  SQL

  # How long who a session or sync key belongs to is kept, on Cloudflare,
  # where asking D1 is a trip through the Worker on every request. Every
  # change to who someone is (WHO_CHANGES) clears what was kept at once, and
  # the one container is the only writer, so this only matters for a change
  # made to D1 from outside the app.
  SEEN_FOR = 60_000
  # The writes that change a User, or which keys work, and what they may read. Noting a key's latest use doesn't.
  WHO_CHANGES = /\A\s*(?:INSERT|UPDATE|DELETE|REPLACE)\b(?!\s+\w+\s+SET\s+last_used_at\b)[^;]*?\b(?:users|reviewers|bans|sync_keys|user_keys|review_keys|ck_platforms|ck_keys)\b/i
  @seen = {}
  @seen_lock = Mutex.new
  @seen_version = 0

  module_function

  # seen returns the person the block finds for key, kept SEEN_FOR on
  # Cloudflare. A person found while a change was being written isn't kept.
  def seen(key)
    return yield unless Bridge.enabled?
    now = Process.clock_gettime(Process::CLOCK_MONOTONIC, :millisecond)
    version, kept = @seen_lock.synchronize { [@seen_version, @seen[key]] }
    return kept[1].dup if kept && kept[0] > now
    user = yield
    @seen_lock.synchronize do
      @seen.clear if @seen.length >= 50_000
      @seen[key] = [now + SEEN_FOR, user.dup] if user && version == @seen_version
    end
    user
  end

  # forget_seen drops every person seen, after statements that change who someone is.
  def forget_seen(statements = nil)
    return if statements && statements.none? { |sql, *| sql.match?(WHO_CHANGES) }
    @seen_lock.synchronize { @seen.clear; @seen_version += 1 }
  end

  # superadmins lists the Slack IDs in ADMINS.
  def superadmins = Helios.env("ADMINS").split(/[\s,]+/).reject(&:empty?)

  # load returns the first person that where picks out: SQL about users u, with ?2 standing for value.
  def load(where, value) = user_of(DB.first("#{USER_QUERY} #{where} ORDER BY u.id LIMIT 1", nil, value))

  # user_of turns a row USER_QUERY gave into a User, or nil for none.
  def user_of(row)
    return nil unless row
    admin = row[:slack_id] != "" && superadmins.include?(row[:slack_id])
    # A superadmin can't be banned, so a ban from before they were one doesn't hold.
    ban = admin || row[:ban].nil? ? nil : JSON.parse(row[:ban]).transform_keys(&:to_sym)
    level = admin ? 0 : ban ? nil : [1, 2].include?(row[:reviewer_level]) ? row[:reviewer_level] : nil
    User.new(id: row[:id], slack_id: row[:slack_id], name: row[:name], slack_name: row[:slack_name], handle: row[:handle] || "", profile_public: row[:profile_public] == 1,
      avatar_url: row[:avatar_url], avatar_public: row[:avatar_public] == 1, api_key: row[:api_key], created_at: row[:created_at], admin: admin, level: level, ban: ban, look: row[:look].to_s)
  end

  def new_key = "tdk_" + Helios.random_token(24)

  # no_key fills users.api_key, which once held each account's own sync key.
  # Sync keys are all in sync_keys now, so this is a placeholder no key matches.
  def no_key = "none_" + Helios.random_token(24)

  # derived returns 32 bytes only this server can make for label, the same each time.
  def derived(label) = OpenSSL::HMAC.digest("SHA256", Helios.env("SESSION_SECRET"), label)

  # sign returns value with a signature only this server can make.
  def sign(value) = "#{value}.#{Helios.b64url(OpenSSL::HMAC.digest("SHA256", Helios.env("SESSION_SECRET"), value))}"

  # unsign returns the value inside signed, or nil if this server didn't sign it.
  def unsign(signed)
    dot = signed.to_s.rindex(".")
    sig = dot && Helios.from_b64url(signed[(dot + 1)..])
    return nil unless sig
    value = signed[0...dot]
    ActiveSupport::SecurityUtils.secure_compare(OpenSSL::HMAC.digest("SHA256", Helios.env("SESSION_SECRET"), value), sig) ? value : nil
  end

  # dev_login is the Slack user ID every visitor is signed in as, on localhost only.
  def dev_login(request) = %w[localhost 127.0.0.1].include?(request.host) ? Helios.env("DEV_LOGIN") : ""

  # save_user creates the person's account on their first sign-in and updates it after.
  # A deleted account let go of its hca_id (Reports.delete_user), so signing in again makes a new one.
  # A picture or Slack username not found this time leaves the one found before.
  def save_user(hca_id, slack_id, name, avatar = nil, slack_name = nil)
    row = DB.first(<<~SQL, hca_id, slack_id, name, no_key, Helios.now_ms, avatar, slack_name)
      INSERT INTO users (hca_id, slack_id, name, api_key, created_at, handle, avatar_url, slack_name) VALUES (?, ?, ?, ?, ?, 'u-' || lower(hex(randomblob(6))), ?, ?)
      ON CONFLICT (hca_id) DO UPDATE SET slack_id = excluded.slack_id, name = excluded.name,
      	handle = coalesce(users.handle, excluded.handle), avatar_url = coalesce(excluded.avatar_url, users.avatar_url),
      	slack_name = coalesce(excluded.slack_name, users.slack_name)
      RETURNING id
    SQL
    load("u.id = ?2", row[:id])
  end

  def cookie(request, name) = request.cookies[name].to_s

  # session_user returns who is signed in on request, or nil.
  def session_user(request)
    dev = dev_login(request)
    return save_user("dev:#{dev}", dev, "Local tester", nil, "Local tester") if dev != ""
    id, expires = unsign(cookie(request, SESSION_COOKIE)).to_s.split(".").map { |x| Integer(x, exception: false) }
    return nil if !id || !expires || id == 0 || expires == 0 || Time.now.to_i > expires
    seen("session:#{id}") { load("u.id = ?2", id) }
  end

  def user_by_id(id) = load("u.id = ?2", id)

  def user_by_handle(handle) = load("u.handle = ?2", handle.downcase)

  def bearer(request, prefix)
    request.headers["Authorization"].to_s[/\ABearer (#{prefix}_[A-Za-z0-9_-]+)\z/, 1]
  end

  def key_hash(key) = Helios.sha256_hex(key)

  # key_user returns whose sync key request carries, or nil.
  def key_user(request)
    key = bearer(request, "tdk") or return nil
    # An account's own key from before there were sync keys joins its other sync keys the first time it is used.
    # One trip: whose own key it is, whose sync key it is, and marking that sync key used.
    # Kept a minute, as seen does, so its latest use is noted about once a minute, as it was before.
    hash = key_hash(key)
    seen("sync:#{hash}") do
      own, synced = DB.batch([
        ["#{USER_QUERY} u.api_key = ?2 ORDER BY u.id LIMIT 1", nil, key],
        ["#{USER_QUERY} u.id = (SELECT user_id FROM sync_keys WHERE hash = ?2) ORDER BY u.id LIMIT 1", nil, hash],
        ["UPDATE sync_keys SET last_used_at = ?1 WHERE hash = ?2 AND (last_used_at IS NULL OR last_used_at < ?1 - 60000)", Helios.now_ms, hash]
      ]).map { |r| user_of(r[:rows].first) }
      adopt_old_key(own) if own
      own || synced
    end
  end

  # touch_key marks the sync key the request carries as used now, and returns its name.
  def touch_key(request)
    key = bearer(request, "tdk") or return ""
    DB.first("UPDATE sync_keys SET last_used_at = ?1 WHERE hash = ?2 RETURNING name", Helios.now_ms, key_hash(key))&.dig(:name) || ""
  end

  # adopt_old_key moves an account's own sync key, from before there were sync keys, into sync_keys.
  def adopt_old_key(user)
    return unless user.api_key.to_s.start_with?("tdk_")
    DB.batch([
      ["INSERT OR IGNORE INTO sync_keys (user_id, name, hash, hint, created_at, last_used_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6)",
        user.id, OLD_KEY_NAME, key_hash(user.api_key), user.api_key[0, 9], user.created_at, Helios.now_ms],
      ["UPDATE users SET api_key = ?1 WHERE id = ?2 AND api_key = ?3", no_key, user.id, user.api_key]
    ])
    user.api_key = ""
  end

  # sync_keys lists a person's sync keys, newest first, without the keys.
  def sync_keys(user)
    adopt_old_key(user)
    DB.all("SELECT id, name, hint, created_at, last_used_at FROM sync_keys WHERE user_id = ? ORDER BY id DESC", user.id)
  end

  # create_sync_key makes a person a sync key named name, and returns it, the
  # only time it is shown. With replace, it replaces their key of that name.
  def create_sync_key(user, name, replace = false)
    name = name.to_s.strip[0, 60]
    raise Refusal.new(400, "Give it a name.") if name.empty?
    key = new_key
    hint = key[0, 9]
    hash = key_hash(key)
    made = DB.batch([
      [<<~SQL, user.id, name, hash, hint, Helios.now_ms, replace ? 1 : 0],
        INSERT INTO sync_keys (user_id, name, hash, hint, created_at) SELECT ?1, ?2, ?3, ?4, ?5
        WHERE (SELECT COUNT(*) FROM sync_keys WHERE user_id = ?1 AND (?6 = 0 OR name != ?2)) < #{MAX_SYNC_KEYS} RETURNING id
      SQL
      ["DELETE FROM sync_keys WHERE ?4 = 1 AND user_id = ?1 AND name = ?2 AND hash != ?3 AND EXISTS (SELECT 1 FROM sync_keys WHERE hash = ?3)", user.id, name, hash, replace ? 1 : 0]
    ]).first[:rows].first
    raise Refusal.new(409, "Limit of #{MAX_SYNC_KEYS} sync keys reached. Revoke one in Settings → Setup.") unless made
    { id: made[:id], name: name, hint: hint, key: key }
  end

  # revoke_sync_key deletes one of a person's sync keys, which stops working at once.
  def revoke_sync_key(user, id)
    gone = id.match?(/\A\d{1,15}\z/) ? DB.run("DELETE FROM sync_keys WHERE id = ? AND user_id = ?", id.to_i, user.id) : 0
    raise Refusal.new(404, "No such key.") if gone == 0
  end

  # user_key_user returns the person whose read key request carries, or nil.
  def user_key_user(request)
    key = bearer(request, "tdp") or return nil
    seen("read:#{key_hash(key)}") do
      row = DB.first("SELECT id, user_id FROM user_keys WHERE hash = ?", key_hash(key)) or next nil
      DB.run("UPDATE user_keys SET last_used_at = ?1 WHERE id = ?2 AND (last_used_at IS NULL OR last_used_at < ?1 - 60000)", Helios.now_ms, row[:id])
      load("u.id = ?2", row[:user_id])
    end
  end

  # review_key_user returns the reviewer whose review key request carries, or nil.
  def review_key_user(request)
    key = bearer(request, "tdr") or return nil
    seen("review:#{key_hash(key)}") do
      row = DB.first("SELECT id, slack_id FROM review_keys WHERE hash = ?", key_hash(key)) or next nil
      DB.run("UPDATE review_keys SET last_used_at = ?1 WHERE id = ?2 AND (last_used_at IS NULL OR last_used_at < ?1 - 60000)", Helios.now_ms, row[:id])
      load("u.slack_id = ?2", row[:slack_id])
    end
  end

  # local_path returns next if it is a path on this site, and otherwise the dashboard.
  def local_path(nxt) = nxt.to_s.match?(%r{\A/(?![/\\])}) ? nxt : "/dashboard"

  # set_cookie makes a cookie that scripts can't read and other sites can't send with a POST.
  def set_cookie(request, name, value, max_age)
    "#{name}=#{value}; Path=/; Max-Age=#{max_age}; HttpOnly; SameSite=Lax#{request.scheme == "https" ? "; Secure" : ""}"
  end

  def clear_session(request) = set_cookie(request, SESSION_COOKIE, "", 0)

  # start_sign_in sends the visitor to Hack Club Auth: where to, and the cookies to set.
  def start_sign_in(request)
    nxt = local_path(request.query_parameters["next"])
    return [nxt, []] if dev_login(request) != ""
    return ["/login?error=setup", []] if Helios.env("HCA_CLIENT_ID").empty?
    state = Helios.random_token(16)
    signed = sign(Helios.b64url("#{state}|#{nxt}"))
    query = URI.encode_www_form(response_type: "code", client_id: Helios.env("HCA_CLIENT_ID"), redirect_uri: "#{request.base_url}/auth/callback", scope: "openid profile slack_id", state: state)
    ["#{Helios.env("HCA_URL")}/oauth/authorize?#{query}", [set_cookie(request, STATE_COOKIE, signed, STATE_SECONDS)]]
  end

  # finish_sign_in handles the visitor coming back from Hack Club Auth.
  def finish_sign_in(request)
    clear_state = set_cookie(request, STATE_COOKIE, "", 0)
    saved = Helios.from_b64url(unsign(cookie(request, STATE_COOKIE)).to_s)
    state, nxt = saved.to_s.force_encoding(Encoding::UTF_8).split("|", 2)
    params = request.query_parameters
    return ["/login?error=expired", [clear_state]] if state.to_s.empty? || params["state"] != state
    code = params["code"].to_s
    return ["/login?error=cancelled", [clear_state]] if code.empty?
    begin
      who = hca_identity(code, "#{request.base_url}/auth/callback")
    rescue => e
      Rails.logger.error(JSON.generate(message: "Hack Club Auth sign-in failed", error: e.message))
      return ["/login?error=failed", [clear_state]]
    end
    slack_id = who["slack_id"].to_s
    name = (who["name"] || who["nickname"] || "").to_s.strip
    slack = Avatar.find(slack_id)
    user = save_user(who["sub"], slack_id, name, Avatar.picture_url(who["picture"]) || slack[:picture], slack[:name])
    expires = Time.now.to_i + SESSION_SECONDS
    session = sign("#{user.id}.#{expires}")
    [local_path(nxt), [clear_state, set_cookie(request, SESSION_COOKIE, session, SESSION_SECONDS)]]
  end

  # hca_identity trades a sign-in code for the person it belongs to.
  def hca_identity(code, redirect_uri)
    res = Http.post("#{Helios.env("HCA_URL")}/oauth/token", form: { grant_type: "authorization_code", client_id: Helios.env("HCA_CLIENT_ID"), client_secret: Helios.env("HCA_CLIENT_SECRET"), code: code, redirect_uri: redirect_uri })
    token = res.json || {}
    raise "token: #{res.status} #{token["error"]}" unless token["access_token"].is_a?(String)
    info_res = Http.get("#{Helios.env("HCA_URL")}/oauth/userinfo", headers: { "Authorization" => "Bearer #{token["access_token"]}" })
    info = info_res.json || {}
    raise "userinfo: #{info_res.status}" unless info_res.ok? && info["sub"].to_s != ""
    info.merge("sub" => info["sub"].to_s)
  end

  # same_origin refuses a request that changes something unless this site's own pages sent it.
  def same_origin(request)
    raise Refusal.new(403, "This request did not come from this site.") if request.headers["Origin"] != request.base_url
  end
end
