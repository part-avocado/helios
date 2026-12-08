# Profile pictures. Hack Club Auth gives no picture, so a person's Slack one
# is looked up by their Slack ID when they sign in: from Slack itself when a
# SLACK_TOKEN is set, and otherwise from AVATAR_LOOKUP, which Hack Club
# Auth's docs point to. Only its address is kept. The picture is served from
# this site, at /api/avatar/{handle}, so pages load nothing from another
# site, and no visitor's browser asks Slack for anything.
module Avatar
  # Where a picture may be fetched from: Slack's picture hosts, and Gravatar, which Slack falls back to.
  PICTURE_HOSTS = /\A(?:[a-z0-9-]+\.)*(?:slack-edge\.com|slack\.com|gravatar\.com)\z/
  # The largest picture passed on. Slack's are far smaller.
  MAX_BYTES = 1 << 20

  module_function

  # picture_url returns url if it is an https address on a host pictures may come from, and otherwise nil.
  def picture_url(url)
    return nil unless url.is_a?(String) && url.length <= 1000
    u = URI.parse(url)
    u.scheme == "https" && u.userinfo.nil? && u.host.to_s.downcase.match?(PICTURE_HOSTS) ? u.to_s : nil
  rescue URI::Error
    nil
  end

  # find returns the address of the Slack picture of slack_id, or nil. It never raises.
  def find(slack_id)
    return nil unless slack_id.to_s.match?(/\A[UW][A-Z0-9]{2,30}\z/)
    token = Helios.env("SLACK_TOKEN")
    unless token.empty?
      body = Http.get("https://slack.com/api/users.info?user=#{slack_id}", headers: { "Authorization" => "Bearer #{token}" }, timeout: 3).json || {}
      p = body["ok"] ? body.dig("user", "profile") : nil
      found = picture_url(p && (p["image_192"] || p["image_512"] || p["image_72"]))
      return found if found
    end
    lookup = Helios.env("AVATAR_LOOKUP")
    return nil if lookup.empty?
    res = Http.get("#{lookup.sub(%r{/+\z}, "")}/users/#{slack_id}", timeout: 3)
    res.ok? ? picture_url((res.json || {})["image"]) : nil
  rescue => e
    Rails.logger.error(JSON.generate(message: "profile picture lookup failed", error: e.message))
    nil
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
    url = picture_url(owner.avatar_url) or raise none
    # A copy is kept a day, so Slack is asked rarely.
    type, body = Rails.cache.fetch("avatar:#{url}", expires_in: 1.day, skip_nil: true) do
      res = Http.get(url, timeout: 5)
      t = res.headers["content-type"].to_s
      res.ok? && t.split(";").first.to_s.strip.match?(%r{\Aimage/(png|jpeg|gif|webp)\z}) && res.body.bytesize <= MAX_BYTES ? [t, res.body] : nil
    rescue
      nil
    end
    raise none unless body
    # The address carries the picture's version. A public copy is kept an hour; a private one only by its owner's browser.
    [200, { "content-type" => type, "cache-control" => open ? "public, max-age=3600" : "private, max-age=86400" }, body]
  end
end
