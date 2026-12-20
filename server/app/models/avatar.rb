# Profile pictures and Slack usernames. Hack Club Auth gives neither, so
# they are looked up by the person's Slack ID when they sign in. The
# username comes from Slack itself, and only when a SLACK_TOKEN is set:
# AVATAR_LOOKUP, which Hack Club Auth's docs point to, gives a display name
# or the real name instead, so it is asked only for the picture. Only the
# picture's address is kept. The picture is served from this site, at
# /api/avatar/{handle}, so pages load nothing from another site, and no
# visitor's browser asks Slack for anything.
module Avatar
  # Where a picture may be fetched from: Slack's picture hosts, and Gravatar, which Slack falls back to.
  PICTURE_HOSTS = /\A(?:[a-z0-9-]+\.)*(?:slack-edge\.com|slack\.com|gravatar\.com)\z/
  # The largest picture passed on. Slack's are far smaller.
  MAX_BYTES = 1 << 20
  # The most missing Slack usernames the hourly work looks up, so it stays short.
  FILL_PER_HOUR = 200
  # Where Slack's Web API is; tests set SLACK_API to point it elsewhere.
  SLACK_API = "https://slack.com/api"

  module_function

  # picture_url returns url if it is an https address on a host pictures may come from, and otherwise nil.
  def picture_url(url)
    return nil unless url.is_a?(String) && url.length <= 1000
    u = URI.parse(url)
    u.scheme == "https" && u.userinfo.nil? && u.host.to_s.downcase.match?(PICTURE_HOSTS) ? u.to_s : nil
  rescue URI::Error
    nil
  end

  # find looks slack_id up on Slack and returns {picture:, name:}: the address
  # of their picture and their Slack username, each nil when not found. It never raises.
  def find(slack_id)
    found = { picture: nil, name: nil }
    return found unless slack_id.to_s.match?(/\A[UW][A-Z0-9]{2,30}\z/)
    token = Helios.env("SLACK_TOKEN")
    unless token.empty?
      api = Helios.env("SLACK_API").presence || SLACK_API
      body = Http.get("#{api}/users.info?user=#{slack_id}", headers: { "Authorization" => "Bearer #{token}" }, timeout: 3).json || {}
      u = body["ok"] ? body["user"] || {} : {}
      p = u["profile"] || {}
      found[:picture] = picture_url(p["image_192"] || p["image_512"] || p["image_72"])
      found[:name] = slack_name(u["name"])
      return found if found[:picture]
    end
    lookup = Helios.env("AVATAR_LOOKUP")
    return found if lookup.empty?
    res = Http.get("#{lookup.sub(%r{/+\z}, "")}/users/#{slack_id}", timeout: 3)
    return found unless res.ok?
    body = res.json || {}
    # cachet names the picture imageUrl; older versions of it, and lookups like it, name it image.
    found[:picture] = picture_url(body["imageUrl"] || body["image"])
    found
  rescue => e
    Rails.logger.error(JSON.generate(message: "Slack profile lookup failed", error: e.message))
    found
  end

  # fill_names looks up the Slack username of each live account that has
  # none yet, at most limit of them, newest first, and returns [found, tried]:
  # for accounts made before SLACK_TOKEN was set, or whose lookup failed.
  def fill_names(limit = nil)
    return [0, 0] if Helios.env("SLACK_TOKEN").empty?
    rows = DB.all("SELECT id, slack_id FROM users WHERE slack_name IS NULL AND deleted_at IS NULL AND slack_id != '' ORDER BY id DESC#{" LIMIT #{limit.to_i}" if limit}")
    found = rows.count do |r|
      name = find(r[:slack_id])[:name]
      DB.run("UPDATE users SET slack_name = ? WHERE id = ? AND slack_name IS NULL", name, r[:id]) if name
      name
    end
    [found, rows.length]
  end

  # slack_name returns text as a name to show, on one line and at most 80 characters, or nil when it holds none.
  def slack_name(text)
    name = text.is_a?(String) ? text.gsub(/\s+/, " ").strip[0, 80] : ""
    name.empty? ? nil : name
  end

  # path is where a person's picture is served, or nil. The version changes with the picture.
  def path(user)
    return nil if user.avatar_url.to_s.empty? || user.handle.to_s.empty?
    "/api/avatar/#{user.handle}?v=#{Helios.sha256(user.avatar_url)[0, 4].unpack1("H*")}"
  end

  # serve answers GET /api/avatar/{handle}: [status, headers, body]. The
  # picture goes to anyone when its owner's profile is public and they haven't
  # hidden it, and always to themselves; otherwise it is "not found".
  def serve(request, handle)
    none = Refusal.new(404, "No picture.")
    owner = handle.match?(/\A[a-z0-9-]{3,30}\z/) ? Auth.user_by_handle(handle) : nil
    raise none if owner.nil? || owner.avatar_url.to_s.empty?
    open = owner.profile_public && owner.avatar_public && !owner.ban
    raise none if !open && (Auth.session_user(request) rescue nil)&.id != owner.id
    # The address carries the picture's version. A public copy is kept an hour; a private one only by its owner's browser.
    picture(owner.avatar_url, open ? "public, max-age=3600" : "private, max-age=86400", none)
  end

  # serve_staff answers GET /api/review/avatar/{slack_id} for anyone in the
  # review app: the picture of the person with that Slack ID, shown next to
  # their name whether or not their profile shows it. The address has no
  # version, so a browser keeps it, or the lack of one, only an hour.
  def serve_staff(slack_id)
    none = Refusal.new(404, "No picture.", { "cache-control" => "private, max-age=3600" })
    owner = slack_id.match?(/\A[UW][A-Z0-9]{2,30}\z/) ? Auth.load("u.slack_id = ?2", slack_id) : nil
    raise none if owner.nil? || owner.avatar_url.to_s.empty?
    picture(owner.avatar_url, "private, max-age=3600", none)
  end

  # picture fetches the picture at url and returns it as [status, headers, body], or raises none.
  def picture(url, cache_control, none)
    url = picture_url(url) or raise none
    # A copy is kept a day, so Slack is asked rarely.
    type, body = Rails.cache.fetch("avatar:#{url}", expires_in: 1.day, skip_nil: true) do
      res = Http.get(url, timeout: 5)
      t = res.headers["content-type"].to_s
      res.ok? && t.split(";").first.to_s.strip.match?(%r{\Aimage/(png|jpeg|gif|webp)\z}) && res.body.bytesize <= MAX_BYTES ? [t, res.body] : nil
    rescue
      nil
    end
    raise none unless body
    [200, { "content-type" => type, "cache-control" => cache_control }, body]
  end
end
