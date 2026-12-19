# ConnectionKit: how outside review platforms read the hours people submitted.
# Each platform has a client ID (CK_CLIENT_ID), one owner, up to
# MAX_COLLABORATORS collaborators, and keys (CK_CLIENT_KEY), each with its own
# scopes. A neoadmin or superadmin grants each platform its scopes, and a key
# reads only the scopes it holds that are granted now. No scope reads logged
# time: a platform reads submissions, as a reviewer does (Review). Deleting an
# account or banning a person deletes the platforms they own and takes them
# off those they collaborate on (drop); lifting the ban brings nothing back.
#
# The owner sets which scopes the platform wants (requested). Dropping one
# drops it from the grant at once; adding one waits for staff, whose answer
# becomes both the grant and the request.
module ConnectionKit
  SCOPES = {
    "submissions:link" => "Read a submission from its link",
    "submissions:person" => "List anyone's submissions by Slack ID",
    "submissions:records" => "Download the records a submission counted",
    "projects:keys" => "See project keys, such as github.com/you/site",
    "bans:read" => "See bans and their reasons"
  }.freeze
  # The most platforms one person owns, archived ones too, and collaborates on.
  MAX_OWNED = 50
  MAX_SHARED = 150
  MAX_COLLABORATORS = 10
  MAX_KEYS = 20
  # How long a rotated key keeps working, so the platform can switch to the new one.
  ROTATE_GRACE = 24 * 3600 * 1000

  # The platforms a person owns or collaborates on, with ?1 their account and ?2 their Slack ID.
  THEIRS = "SELECT id FROM ck_platforms WHERE owner_id = ?1 UNION SELECT platform_id FROM ck_collaborators WHERE ?2 != '' AND slack_id = ?2"

  module_function

  def list(json) = JSON.parse(json.to_s.empty? ? "[]" : json)

  # scope_list reads scopes sent as a JSON array, in SCOPES order.
  def scope_list(value)
    raise Refusal.new(400, "Send scopes as a list.") unless value.nil? || value.is_a?(Array)
    names = (value || []).map { |s| AccountLog.js_string(s) }
    unknown = names - SCOPES.keys
    raise Refusal.new(400, "Unknown scope: #{unknown.first[0, 40]}.") if unknown.any?
    SCOPES.keys & names
  end

  def text(body, field, max)
    (body[field].nil? ? "" : AccountLog.js_string(body[field])).strip[0, max]
  end

  def site_url(body)
    url = text(body, "url", 200)
    raise Refusal.new(400, "Website must start with https://.") unless url.empty? || url.match?(%r{\Ahttps?://[^\s/]+\.[^\s]+\z}i)
    url
  end

  def status(p)
    return "archived" if p[:archived_at]
    return "waiting" if (p[:requested] - p[:granted]).any?
    p[:granted].any? ? "active" : "no_access"
  end

  # shown is a platform row as people read it, with its keys and collaborators.
  def shown(row, keys, collaborators, role = nil)
    p = row.slice(:name, :url, :granted_at, :archived_at, :created_at).merge(client_id: row[:id], requested: list(row[:requested]), granted: list(row[:granted]))
    p[:role] = role if role
    p[:owner] = { name: row[:owner_name], slack_id: row[:owner_slack] }
    p[:granted_by] = { name: row[:granted_by_name], slack_id: row[:granted_by] } if row[:granted_by]
    p[:keys] = keys.map { |k| k.slice(:id, :name, :hint, :created_at, :expires_at, :last_used_at).merge(scopes: list(k[:scopes]), created_by: { name: k[:created_by_name], slack_id: k[:created_by] }) }
    p[:collaborators] = collaborators.map { |c| c.slice(:slack_id, :name, :added_at) }
    p[:last_used_at] = keys.map { |k| k[:last_used_at] }.compact.max
    p.merge(status: status(p))
  end

  PLATFORM_COLUMNS = "p.*, o.slack_name AS owner_name, CASE WHEN o.deleted_at IS NULL THEN o.slack_id ELSE '' END AS owner_slack, #{Staff.name_of("p.granted_by")} AS granted_by_name"
  KEY_COLUMNS = "k.id, k.platform_id, k.name, k.scopes, k.hint, k.created_by, k.created_at, k.expires_at, k.last_used_at, #{Staff.name_of("k.created_by")} AS created_by_name"
  COLLABORATOR_COLUMNS = "c.platform_id, c.slack_id, c.added_at, #{Staff.name_of("c.slack_id")} AS name"

  # platforms returns those that ids, SQL with ?1 and ?2 for binds, picks out, each with its keys and collaborators.
  def platforms(ids, *binds)
    now = Helios.now_ms
    rows, keys, people = DB.batch([
      ["SELECT #{PLATFORM_COLUMNS} FROM ck_platforms p JOIN users o ON o.id = p.owner_id WHERE p.id IN (#{ids}) ORDER BY p.created_at DESC", *binds],
      ["SELECT #{KEY_COLUMNS} FROM ck_keys k WHERE k.platform_id IN (#{ids}) AND (k.expires_at IS NULL OR k.expires_at > #{now}) ORDER BY k.id DESC", *binds],
      ["SELECT #{COLLABORATOR_COLUMNS} FROM ck_collaborators c WHERE c.platform_id IN (#{ids}) ORDER BY c.added_at", *binds]
    ]).map { |r| r[:rows] }
    [rows, keys.group_by { |k| k[:platform_id] }, people.group_by { |c| c[:platform_id] }]
  end

  # mine lists the platforms a person owns or collaborates on, and the limits they work within.
  def mine(user)
    rows, keys, people = platforms(THEIRS, user.id, user.slack_id)
    list = rows.map { |r| shown(r, keys[r[:id]] || [], people[r[:id]] || [], r[:owner_id] == user.id ? "owner" : "collaborator") }
    {
      platforms: list,
      scopes: SCOPES.map { |name, text| { name: name, text: text } },
      limits: { owned: MAX_OWNED, shared: MAX_SHARED, collaborators: MAX_COLLABORATORS, keys: MAX_KEYS }
    }
  end

  # find returns one platform the person owns or collaborates on, and refuses
  # otherwise. With owner, only its owner may.
  def find(user, id, owner: false)
    raise Refusal.new(403, Staff.ban_message) if user.ban
    rows, keys, people = platforms("SELECT ?3 INTERSECT SELECT id FROM (#{THEIRS})", user.id, user.slack_id, id.to_s)
    row = rows.first or raise Refusal.new(404, "No such platform.")
    role = row[:owner_id] == user.id ? "owner" : "collaborator"
    raise Refusal.new(403, "Only the owner can do this.") if owner && role != "owner"
    shown(row, keys[row[:id]] || [], people[row[:id]] || [], role)
  end

  # create makes a platform the person owns, with a new client ID.
  def create(user, body)
    raise Refusal.new(403, Staff.ban_message) if user.ban
    name = text(body, "name", 60)
    raise Refusal.new(400, "Give it a name.") if name.empty?
    url = site_url(body)
    requested = scope_list(body["requested"])
    id = "ck_" + Helios.random_token(12)
    made = DB.run(<<~SQL, id, user.id, name, url, JSON.generate(requested), Helios.now_ms)
      INSERT INTO ck_platforms (id, owner_id, name, url, requested, created_at) SELECT ?1, ?2, ?3, ?4, ?5, ?6
      WHERE (SELECT COUNT(*) FROM ck_platforms WHERE owner_id = ?2) < #{MAX_OWNED}
    SQL
    raise Refusal.new(409, "Limit of #{MAX_OWNED} platforms reached. Delete one first.") if made == 0
    find(user, id)
  end

  # update changes a platform's name, website, wanted scopes, or whether it is archived. Owner only.
  def update(user, id, body)
    p = find(user, id, owner: true)
    changes = {}
    if body.key?("name")
      changes[:name] = text(body, "name", 60)
      raise Refusal.new(400, "Give it a name.") if changes[:name].empty?
    end
    changes[:url] = site_url(body) if body.key?("url")
    if body.key?("requested")
      requested = scope_list(body["requested"])
      changes[:requested] = JSON.generate(requested)
      changes[:granted] = JSON.generate(p[:granted] & requested)
    end
    changes[:archived_at] = body["archived"] == true ? (p[:archived_at] || Helios.now_ms) : nil if body.key?("archived")
    DB.run("UPDATE ck_platforms SET #{changes.keys.map { |k| "#{k} = ?" }.join(", ")} WHERE id = ?", *changes.values, p[:client_id]) if changes.any?
    find(user, id)
  end

  # delete removes a platform and its keys, which stop working at once. Owner only.
  def delete(user, id)
    p = find(user, id, owner: true)
    DB.batch([
      ["DELETE FROM ck_keys WHERE platform_id = ?", p[:client_id]],
      ["DELETE FROM ck_collaborators WHERE platform_id = ?", p[:client_id]],
      ["DELETE FROM ck_platforms WHERE id = ?", p[:client_id]]
    ])
  end

  # add_collaborator lets someone manage a platform's keys, by Slack ID. Owner only.
  def add_collaborator(user, id, body)
    p = find(user, id, owner: true)
    slack = Staff.slack_id(body["slack_id"])
    raise Refusal.new(409, "You own this platform.") if slack.casecmp?(user.slack_id.to_s)
    raise Refusal.new(409, "#{slack} is already a collaborator.") if p[:collaborators].any? { |c| c[:slack_id] == slack }
    raise Refusal.new(409, "Limit of #{MAX_COLLABORATORS} collaborators reached. Remove one first.") if p[:collaborators].length >= MAX_COLLABORATORS
    made = DB.run(<<~SQL, p[:client_id], slack, Helios.now_ms)
      INSERT OR IGNORE INTO ck_collaborators (platform_id, slack_id, added_at) SELECT ?1, ?2, ?3
      WHERE (SELECT COUNT(*) FROM ck_collaborators WHERE slack_id = ?2) < #{MAX_SHARED}
    SQL
    raise Refusal.new(409, "#{slack} already collaborates on #{MAX_SHARED} platforms.") if made == 0
    find(user, id)
  end

  # remove_collaborator takes someone off a platform: the owner removes anyone, and a collaborator leaves.
  def remove_collaborator(user, id, slack)
    p = find(user, id)
    slack = Staff.slack_id(slack)
    raise Refusal.new(403, "Only the owner can do this.") unless p[:role] == "owner" || slack.casecmp?(user.slack_id.to_s)
    gone = DB.run("DELETE FROM ck_collaborators WHERE platform_id = ? AND slack_id = ?", p[:client_id], slack)
    raise Refusal.new(404, "#{slack} is not a collaborator.") if gone == 0
  end

  def new_key(p, user, name, scopes)
    key = "cks_" + Helios.random_token(24)
    now = Helios.now_ms
    row = DB.batch([
      ["INSERT INTO ck_keys (platform_id, name, scopes, hash, hint, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id",
        p[:client_id], name, JSON.generate(scopes), Auth.key_hash(key), key[0, 9], user.slack_id, now],
      # Rotated keys past their end are no use to keep.
      ["DELETE FROM ck_keys WHERE platform_id = ? AND expires_at <= ?", p[:client_id], now]
    ]).first[:rows].first
    { id: row[:id], name: name, hint: key[0, 9], scopes: scopes, client_id: p[:client_id], key: key }
  end

  # create_key makes a key with some of the platform's granted scopes, and returns it, the only time it is shown.
  def create_key(user, id, body)
    p = find(user, id)
    raise Refusal.new(409, "This platform is archived.") if p[:archived_at]
    name = text(body, "name", 60)
    raise Refusal.new(400, "Give it a name.") if name.empty?
    scopes = scope_list(body["scopes"])
    raise Refusal.new(400, "Pick at least one scope.") if scopes.empty?
    missing = scopes - p[:granted]
    raise Refusal.new(403, "Not granted to this platform: #{missing.join(", ")}.") if missing.any?
    raise Refusal.new(409, "Limit of #{MAX_KEYS} keys reached. Revoke one first.") if p[:keys].length >= MAX_KEYS
    new_key(p, user, name, scopes)
  end

  # rotate_key makes a key to replace another, with its name and scopes. The
  # old key keeps working for ROTATE_GRACE, so the platform can switch.
  def rotate_key(user, id, key_id)
    p = find(user, id)
    raise Refusal.new(409, "This platform is archived.") if p[:archived_at]
    old = p[:keys].find { |k| k[:id].to_s == key_id } or raise Refusal.new(404, "No such key.")
    scopes = old[:scopes] & p[:granted]
    raise Refusal.new(403, "The platform no longer has any of this key's scopes.") if scopes.empty?
    made = new_key(p, user, old[:name], scopes)
    DB.run("UPDATE ck_keys SET expires_at = MIN(COALESCE(expires_at, ?1), ?1) WHERE id = ?2", Helios.now_ms + ROTATE_GRACE, old[:id])
    made.merge(replaces: old[:id], old_expires_at: [old[:expires_at], Helios.now_ms + ROTATE_GRACE].compact.min)
  end

  # revoke_key deletes a key, which stops working at once.
  def revoke_key(user, id, key_id)
    p = find(user, id)
    gone = key_id.match?(/\A\d{1,15}\z/) ? DB.run("DELETE FROM ck_keys WHERE id = ? AND platform_id = ?", key_id.to_i, p[:client_id]) : 0
    raise Refusal.new(404, "No such key.") if gone == 0
  end

  # drop is the statements that take people off ConnectionKit when their
  # account is deleted or they are banned: the platforms the accounts owners
  # picks out own, with their keys and collaborators, and wherever the Slack
  # IDs slacks picks out collaborate. Both are SQL with ?1 for value.
  def drop(owners, slacks, value)
    [
      ["DELETE FROM ck_collaborators WHERE slack_id IN (#{slacks})", value],
      ["DELETE FROM ck_keys WHERE platform_id IN (SELECT id FROM ck_platforms WHERE owner_id IN (#{owners}))", value],
      ["DELETE FROM ck_collaborators WHERE platform_id IN (SELECT id FROM ck_platforms WHERE owner_id IN (#{owners}))", value],
      ["DELETE FROM ck_platforms WHERE owner_id IN (#{owners})", value]
    ]
  end

  # ---- Staff

  # every lists every platform, for neoadmins and superadmins to grant.
  def every(actor)
    Staff.need(actor, 1)
    rows, keys, people = platforms("SELECT id FROM ck_platforms")
    { platforms: rows.map { |r| shown(r, keys[r[:id]] || [], people[r[:id]] || []) }, scopes: SCOPES.map { |name, text| { name: name, text: text } } }
  end

  # grant sets the scopes a platform's keys may use, which answers its owner's request.
  def grant(actor, id, body)
    Staff.need(actor, 1)
    scopes = scope_list(body["scopes"])
    changed = DB.run("UPDATE ck_platforms SET granted = ?1, requested = ?1, granted_by = ?2, granted_at = ?3 WHERE id = ?4", JSON.generate(scopes), actor.slack_id, Helios.now_ms, id.to_s)
    raise Refusal.new(404, "No such platform.") if changed == 0
    rows, keys, people = platforms("SELECT ?1", id.to_s)
    shown(rows.first, keys[id.to_s] || [], people[id.to_s] || [])
  end

  # ---- The API platforms call

  # authenticate returns the key a request carries, with HTTP Basic auth as
  # CK_CLIENT_ID:CK_CLIENT_KEY, and the scopes it may use now. It refuses a
  # key that is unknown, revoked, expired, or of an archived platform.
  def authenticate(request)
    sent = request.headers["Authorization"].to_s[/\ABasic ([A-Za-z0-9+\/]+=*)\z/, 1]
    id, key = sent && (sent.unpack1("m0") rescue "").split(":", 2)
    raise Refusal.new(401, "Send CK_CLIENT_ID and CK_CLIENT_KEY with HTTP Basic auth.") unless id.to_s.start_with?("ck_") && key.to_s.start_with?("cks_")
    hash = Auth.key_hash(key)
    row = Auth.seen("ck:#{hash}") { DB.first(<<~SQL, hash) }
      SELECT k.id, k.name, k.hint, k.scopes, k.expires_at, k.platform_id, p.name AS platform_name, p.granted, p.archived_at
      FROM ck_keys k JOIN ck_platforms p ON p.id = k.platform_id WHERE k.hash = ?
    SQL
    now = Helios.now_ms
    raise Refusal.new(401, "Invalid, revoked, or expired key.") if row.nil? || row[:platform_id] != id || (row[:expires_at] && row[:expires_at] <= now)
    raise Refusal.new(403, "This platform is archived.") if row[:archived_at]
    DB.run("UPDATE ck_keys SET last_used_at = ?1 WHERE id = ?2 AND (last_used_at IS NULL OR last_used_at < ?1 - 60000)", now, row[:id])
    row.merge(scopes: list(row[:scopes]) & list(row[:granted]))
  end

  # need refuses a call the key has no scope for.
  def need(key, scope)
    raise Refusal.new(403, "This key lacks the #{scope} scope.") unless key[:scopes].include?(scope)
  end

  # me is what a key is, for a platform to check its setup.
  def me(key)
    { client_id: key[:platform_id], platform: key[:platform_name], key: { name: key[:name], hint: key[:hint], expires_at: key[:expires_at] }, scopes: key[:scopes] }
  end

  # The review level whose answers a key gets: project keys only with projects:keys.
  def level(key) = key[:scopes].include?("projects:keys") ? 1 : 2

  # trimmed drops from an answer what the key may not read: the account number, and bans without bans:read.
  def trimmed(key, out)
    out = out.merge(person: out[:person].except(:id))
    key[:scopes].include?("bans:read") ? out : out.except(:ban)
  end

  def submission(key, id)
    need(key, "submissions:link")
    trimmed(key, Review.submission(level(key), id))
  end

  def submissions(key, slack)
    need(key, "submissions:person")
    raise Refusal.new(400, "Pass ?slack= with a Slack ID.") if slack.to_s.strip.empty?
    trimmed(key, Review.submissions(level(key), { "slack" => slack.to_s }))
  end

  def records(key, id)
    need(key, "submissions:records")
    Review.submission_records(id)
  end
end
