# The people who review, and what they may do. There are three levels:
#
#   0, superadmin: the Slack IDs in the ADMINS variable. They can do everything.
#   1, neoadmin: sees everything, adds and removes reviewers, and bans people.
#   2, reviewer: looks a person up and sees their totals per project.
#
# Neoadmins and reviewers are listed in the reviewers table, by Slack ID. A
# person can add, remove, or ban only those below their own level. A ban has
# no length: it holds until someone lifts it.
module Staff
  # Someone with no place in the review app, who ranks below every reviewer.
  MEMBER = 3
  RANK_NAMES = %w[superadmin neoadmin reviewer member].freeze
  MAX_KEYS = 20
  LISTED = 500

  module_function

  # name_of is SQL for the name of whoever has the Slack ID in column, if they have signed in.
  def name_of(column) = "(SELECT name FROM users u WHERE u.slack_id = #{column} AND u.deleted_at IS NULL ORDER BY u.id LIMIT 1)"

  # slack_id reads a Slack ID as a person would paste it, such as u012abcdef or <@U012ABCDEF>.
  def slack_id(text)
    id = text.nil? ? "" : AccountLog.js_string(text).strip.sub(/\A<@/, "").sub(/>\z/, "").upcase
    raise Refusal.new(400, "That isn’t a Slack ID. Slack IDs look like U012ABCDEF. To get one, open the Slack profile, choose ⋮, then Copy member ID.") unless id.match?(/\A[UW][A-Z0-9]{2,20}\z/)
    id
  end

  # need returns the visitor's level, and refuses one who isn't at least at level.
  def need(actor, level)
    if actor.level.nil? || actor.level > level
      raise Refusal.new(403, ["Superadmins only.", "Neoadmins and superadmins only.", "Reviewers only."][level])
    end
    actor.level
  end

  # rank_of returns the level a Slack ID holds, whether or not they are banned.
  def rank_of(slack)
    return 0 if Auth.superadmins.include?(slack)
    level = DB.first(*rank_query(slack))&.dig(:level)
    [1, 2].include?(level) ? level : MEMBER
  end

  def rank_query(slack) = ["SELECT level FROM reviewers WHERE slack_id = ?", slack]

  def log(actor, action, slack, detail = "")
    ["INSERT INTO staff_log (at, by_slack_id, action, slack_id, detail) VALUES (?, ?, ?, ?, ?)", Helios.now_ms, actor.slack_id, action, slack, detail]
  end

  # team lists everyone who can review, and the latest changes to that list and to bans.
  def team
    admins = Auth.superadmins
    reviewers = DB.all(<<~SQL)
      SELECT r.slack_id, r.level, r.note, r.added_by, r.added_at, #{name_of("r.slack_id")} AS name, #{name_of("r.added_by")} AS added_by_name,
      	EXISTS (SELECT 1 FROM bans b WHERE b.slack_id = r.slack_id AND b.lifted_at IS NULL) AS banned
      FROM reviewers r ORDER BY r.level, r.added_at
    SQL
    names = DB.all("SELECT slack_id, name FROM users WHERE deleted_at IS NULL AND slack_id IN (SELECT value FROM json_each(?)) ORDER BY id", JSON.generate(admins))
    changes = DB.all("SELECT l.id, l.at, l.by_slack_id, l.action, l.slack_id, l.detail, #{name_of("l.by_slack_id")} AS by_name, #{name_of("l.slack_id")} AS name FROM staff_log l ORDER BY l.id DESC LIMIT #{LISTED}")
    {
      superadmins: admins.map { |s| { slack_id: s, name: names.find { |u| u[:slack_id] == s }&.dig(:name) } },
      reviewers: reviewers.reject { |r| admins.include?(r[:slack_id]) },
      log: changes
    }
  end

  # access returns the level a Slack ID holds and what the visitor may change of it.
  def access(actor, slack)
    mine = need(actor, 1)
    has = rank_of(slack)
    below = has > mine
    current = bans(slack).find { |b| b[:active] }
    {
      level: has == MEMBER ? nil : has,
      levels: below ? [1, 2].select { |l| l > mine && l != has } : [],
      remove: below && has != MEMBER,
      ban: below && !(current && current[:by_level] < mine),
      lift: !current.nil? && current[:by_level] >= mine
    }
  end

  # add_reviewer lets a person review, or changes the level of one who already does.
  def add_reviewer(actor, body)
    mine = need(actor, 1)
    slack = slack_id(body["slack_id"])
    level = Helios.js_number(body["level"])
    raise Refusal.new(400, "Choose reviewer or neoadmin.") unless [1, 2].include?(level)
    level = level.to_i
    raise Refusal.new(403, "Only a superadmin can add a neoadmin.") if level <= mine
    has = rank_of(slack)
    raise Refusal.new(409, "#{slack} is a superadmin. Superadmins are set in the ADMINS variable.") if has == 0
    raise Refusal.new(403, "#{slack} is a #{RANK_NAMES[has]}, and only a superadmin can change that.") if has <= mine
    note = (body["note"].nil? ? "" : AccountLog.js_string(body["note"])).strip[0, 200]
    DB.batch([
      [<<~SQL, slack, level, note, actor.slack_id, Helios.now_ms],
        INSERT INTO reviewers (slack_id, level, note, added_by, added_at) VALUES (?, ?, ?, ?, ?)
        ON CONFLICT (slack_id) DO UPDATE SET level = excluded.level, note = excluded.note, added_by = excluded.added_by, added_at = excluded.added_at
      SQL
      log(actor, has == MEMBER ? "add" : "change", slack, "as a #{RANK_NAMES[level]}#{has == MEMBER ? "" : ", was a #{RANK_NAMES[has]}"}")
    ])
    { slack_id: slack, level: level, name: DB.first("SELECT #{name_of("?1")} AS name", slack)&.dig(:name) }
  end

  # remove_reviewer ends a person's reviewing, and their API keys with it.
  def remove_reviewer(actor, id)
    mine = need(actor, 1)
    slack = slack_id(id)
    has = rank_of(slack)
    raise Refusal.new(404, "#{slack} is not a reviewer.") if has == MEMBER
    raise Refusal.new(403, "#{slack} is a superadmin. Remove them from the ADMINS variable instead.") if has == 0
    raise Refusal.new(403, "#{slack} is a neoadmin, and only a superadmin can remove one.") if has <= mine
    DB.batch([
      ["DELETE FROM reviewers WHERE slack_id = ?", slack],
      ["DELETE FROM review_keys WHERE slack_id = ?", slack],
      log(actor, "remove", slack, "was a #{RANK_NAMES[has]}")
    ])
  end

  BAN_COLUMNS = "b.id, b.slack_id, b.reason, b.by_slack_id, b.by_level, b.at, b.was_until, b.lifted_at, b.lifted_by, " \
    "#{name_of("b.slack_id")} AS name, #{name_of("b.by_slack_id")} AS by_name, #{name_of("b.lifted_by")} AS lifted_by_name"

  # The words a banned person is told. The reason is for reviewers only.
  def ban_message = "This account is banned until a reviewer lifts the ban. Until then, syncs, uploads, and cloud events are refused."

  # bans lists bans, newest first, each marked with whether it is in force.
  def bans(slack = "") = DB.all(*bans_query(slack)).map { |b| b.merge(active: b[:lifted_at].nil?) }
  def bans_query(slack = "") = ["SELECT #{BAN_COLUMNS} FROM bans b WHERE ?1 = '' OR b.slack_id = ?1 ORDER BY b.id DESC LIMIT #{LISTED}", slack]

  # issue_ban bans a person below the visitor's level until someone lifts the ban.
  def issue_ban(actor, body)
    mine = need(actor, 1)
    raise Refusal.new(400, "Bans don’t expire. Each one lasts until someone lifts it. Remove days from the request.") if body.key?("days")
    slack = slack_id(body["slack_id"])
    reason = (body["reason"].nil? ? "" : AccountLog.js_string(body["reason"])).strip[0, 500]
    raise Refusal.new(400, "Give a reason. Only reviewers see it, never the person.") if reason.empty?
    now = Helios.now_ms
    has = rank_of(slack)
    raise Refusal.new(403, "#{slack} is a #{RANK_NAMES[has]}. You can only ban people below your level.") if has <= mine
    current = bans(slack).find { |b| b[:active] }
    raise Refusal.new(403, "A superadmin banned them, so only a superadmin can change the ban.") if current && current[:by_level] < mine
    results = DB.batch([
      ["UPDATE bans SET lifted_at = ?1, lifted_by = ?2 WHERE slack_id = ?3 AND lifted_at IS NULL", now, actor.slack_id, slack],
      ["INSERT INTO bans (slack_id, reason, by_slack_id, by_level, at) VALUES (?, ?, ?, ?, ?) RETURNING id", slack, reason, actor.slack_id, mine, now],
      log(actor, "ban", slack, reason)
    ])
    DB.all("SELECT id FROM users WHERE slack_id = ? COLLATE NOCASE", slack).each { |u| Hub.for(u[:id]).close_public }
    { id: results[1][:rows].first[:id], slack_id: slack }
  end

  # lift_ban ends a ban early. Someone below the level of whoever issued it can't.
  def lift_ban(actor, id)
    mine = need(actor, 1)
    ban = id.match?(/\A\d{1,15}\z/) ? DB.first("SELECT * FROM bans WHERE id = ?", id.to_i) : nil
    raise Refusal.new(404, "No such ban, or it was already lifted.") if ban.nil? || !ban[:lifted_at].nil?
    raise Refusal.new(403, "A superadmin issued this ban, so only a superadmin can lift it.") if ban[:by_level] < mine
    DB.batch([["UPDATE bans SET lifted_at = ?, lifted_by = ? WHERE id = ?", Helios.now_ms, actor.slack_id, ban[:id]], log(actor, "unban", ban[:slack_id])])
  end

  # keys lists the visitor's own API keys, without the keys themselves.
  def keys(actor)
    need(actor, 2)
    DB.all("SELECT id, name, hint, created_at, last_used_at FROM review_keys WHERE slack_id = ? ORDER BY id DESC", actor.slack_id)
  end

  # create_key makes the visitor an API key and returns it, the only time it is shown.
  def create_key(actor, body)
    need(actor, 2)
    name = (body["name"].nil? ? "" : AccountLog.js_string(body["name"])).strip[0, 60]
    raise Refusal.new(400, "Give it a name.") if name.empty?
    have = DB.first("SELECT COUNT(*) AS n FROM review_keys WHERE slack_id = ?", actor.slack_id)[:n]
    raise Refusal.new(409, "You’ve reached the limit of #{MAX_KEYS} keys. Revoke one first.") if have >= MAX_KEYS
    key = "tdr_" + Helios.random_token(24)
    row = DB.first("INSERT INTO review_keys (slack_id, name, hash, hint, created_at) VALUES (?, ?, ?, ?, ?) RETURNING id", actor.slack_id, name, Auth.key_hash(key), key[0, 9], Helios.now_ms)
    { id: row[:id], name: name, hint: key[0, 9], key: key }
  end

  # revoke_key deletes one of the visitor's own API keys.
  def revoke_key(actor, id)
    need(actor, 2)
    gone = id.match?(/\A\d{1,15}\z/) ? DB.run("DELETE FROM review_keys WHERE id = ? AND slack_id = ?", id.to_i, actor.slack_id) : 0
    raise Refusal.new(404, "No such key.") if gone == 0
  end
end
