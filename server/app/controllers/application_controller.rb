# The helios website. The pages are the files in ../site (SiteFiles). This
# adds accounts: sign-in with Hack Club Auth, each person's synced reports,
# and the API the pages and the CLI use. The review app, at /review/, is the
# files in ../site/review and the API under /api/review/. Every request
# comes to `route`, which reads the method and path as the Worker did.
class ApplicationController < ActionController::API
  include ActionController::Cookies

  # Whether tick has looked up missing Slack usernames since the app started.
  @@named_since_start = false

  # Every reply says in Server-Timing how long the app took and how much of
  # it went to D1 and R2 through the bridge; the Worker logs it.
  around_action do |_, action|
    started = Process.clock_gettime(Process::CLOCK_MONOTONIC, :millisecond)
    _, calls = Bridge.tally { action.call }
    parts = [%(app;dur=#{Process.clock_gettime(Process::CLOCK_MONOTONIC, :millisecond) - started})]
    calls.each do |kind, c|
      parts << %(#{kind};desc="#{c[:n]} calls";dur=#{c[:ms]})
      parts << %(#{kind}-inside;dur=#{c[:in]}) if kind == "d1"
    end
    response.headers["server-timing"] = [response.headers["server-timing"], *parts].compact.join(", ")
  end

  # Pages that need an account.
  PAGES = %w[dashboard projects settings connectionkit].freeze
  # Addresses the review app had before it moved to /review/, and ones a reviewer might try.
  REVIEW_ALIASES = %w[review reviews reviewer admin people person].freeze
  # Pages anyone can read. A signed-in visitor sees them with their account menu.
  PUBLIC = ["", "index", "docs"].freeze

  # What a browser may load ahead of a click, so the next page shows at once.
  SPECULATION_RULES = JSON.generate(prerender: [{
    where: { and: [
      { href_matches: "/*" },
      { not: { href_matches: ["/logout", "/auth/*", "/api/*", "/authorize", "/connect", "/review/*", "/login", "/login.html"] } },
      { not: { selector_matches: "[download], [rel~=nofollow], [target]" } }
    ] },
    eagerness: "moderate"
  }])

  # Rails tries the handler declared last first, so Refusal comes after StandardError.
  rescue_from StandardError do |e|
    Rails.logger.error(JSON.generate(message: "request failed", path: raw_path, error: e.message, stack: e.backtrace&.first(8)))
    reply(500, { "content-type" => "text/plain; charset=utf-8" }, "Server error. Try again shortly.\n")
  end

  rescue_from Refusal do |e|
    reply(e.status, { "content-type" => "text/plain; charset=utf-8", "cache-control" => "no-store" }.merge(e.headers), "#{e.message}\n")
  end

  def route
    path = raw_path
    method = request.request_method
    call = "#{method} #{path}"
    page = path.delete_prefix("/").delete_suffix(".html")
    # A page answers HEAD as it answers GET; Rack::Head drops the body. The API stays GET only.
    view = %w[GET HEAD].include?(method)

    return reply(200, { "content-type" => "application/speculationrules+json", "cache-control" => "public, max-age=3600" }, SPECULATION_RULES) if view && path == "/speculation-rules.json"
    return up if view && path == "/up"
    # The bridge's own calls: the hourly and per-minute work, sent by the Worker's cron.
    return tick if call == "POST /internal/tick"
    return flush_hub if call == "POST /internal/flush"
    # The home page and docs work without an account, or even before the secrets are set.
    return serve_page(path, visitor) if view && PUBLIC.include?(page)
    # Public profiles. One no one may see is "not found", the same as one that doesn't exist.
    if view && path.start_with?("/@")
      owner = Profile.visible_owner(path[2..])
      status, headers, body = Pages.serve("/profile", visitor)
      return reply(owner ? status : 404, headers, body.join)
    end
    # Project cards, which work whether their owner's profile is public or not.
    if view && (m = %r{\A/c/([^/]+)\z}.match(path))
      title = ProjectCard.title(m[1])
      status, headers, body = Pages.serve("/card", visitor)
      html = body.join
      html = Pages.fill(html, "card-title", SignIn.esc(title)) if title
      return reply(title ? status : 404, headers, html)
    end

    missing = %w[SESSION_SECRET HCA_CLIENT_ID HCA_CLIENT_SECRET ADMINS].select { |n| Helios.env(n).empty? }
    if missing.any? && Helios.env("DEV_LOGIN").empty?
      raise Refusal.new(503, "Server not configured. Set #{missing.join(", ")} in your environment (Docker -e/env file or Cloudflare Worker Settings → Variables and Secrets).")
    end

    # The connector chat apps add: its OAuth, and the MCP server.
    return json(Mcp.metadata(request.base_url, :resource), headers: Mcp::CORS) if method == "GET" && path.start_with?("/.well-known/oauth-protected-resource")
    return json(Mcp.metadata(request.base_url, :server), headers: Mcp::CORS) if method == "GET" && path.start_with?("/.well-known/oauth-authorization-server")
    if method == "OPTIONS" && %w[/oauth/register /oauth/token].include?(path)
      return reply(204, { "access-control-allow-origin" => "*", "access-control-allow-headers" => "Content-Type", "access-control-allow-methods" => "POST, OPTIONS" }, "")
    end
    if call == "POST /oauth/register"
      status, value = Mcp.register(read_text(16 << 10))
      return json(value, status: status, headers: { "access-control-allow-origin" => "*" })
    end
    return outcome(Mcp.authorize(request)) if path == "/oauth/authorize" && %w[GET POST].include?(method)
    if call == "POST /oauth/token"
      status, value = Mcp.token(read_text(16 << 10))
      return json(value, status: status, headers: { "access-control-allow-origin" => "*" })
    end
    return mcp if path == "/mcp"

    # The CLI, which sends a sync key.
    if call == "POST /api/v1/reports"
      user = need_key
      id = Reports.store(user, read_text(Reports::MAX_REPORT_BYTES), "sync")
      return json(account: id, url: "#{request.base_url}/dashboard")
    end
    # Amp's cloud plugin sends events, and harnesses send their records.
    if call == "POST /api/v1/events"
      user = need_key
      body = read_text(Events::MAX_EVENTS_BYTES)
      cloud = (request.headers["X-Helios-Computer"] || "cloud") == "cloud"
      records = Records.relay(user, request, body)
      stored = cloud ? Events.hold(user, body) : 0
      reply = { stored: stored, records: records[:stored] }
      reply[:dropped_future] = records[:future] if records[:future] > 0
      reply[:replaced] = records[:replaced] if records[:replaced]
      reply[:locked] = records[:locked] if records[:locked].to_i > 0
      return json(reply)
    end
    # `helios report`.
    return json(Problems.report(need_key, read_text(Problems::MAX_BODY), via: "cli", base_url: request.base_url)) if call == "POST /api/v1/problems"
    return json(Connect.start(request, read_text(4 << 10), client_ip, place)) if call == "POST /api/v1/login"
    return json(Connect.poll(path.delete_prefix("/api/v1/login/"))) if method == "GET" && path.start_with?("/api/v1/login/")
    if call == "GET /api/v1/whoami"
      user = need_key
      return json(name: user.shown_name, handle: user.handle, time: Helios.iso(Helios.now_ms))
    end
    if call == "POST /api/v1/ping"
      user = need_key
      return json(name: user.shown_name, handle: user.handle, time: Helios.iso(Helios.now_ms), key: Auth.touch_key(request))
    end
    raise Refusal.new(404, "Removed. Cloud threads are counted on the server.") if call == "GET /api/v1/cloud" || call == "GET /api/v1/events"
    raise Refusal.new(410, "This version can’t submit. Submit hours on the site’s Projects page.") if path == "/api/v1/submissions"

    # Signing in and out.
    if call == "GET /auth/hca"
      to, set = Auth.start_sign_in(request)
      return redirect(to, set)
    end
    if call == "GET /auth/callback"
      to, set = Auth.finish_sign_in(request)
      return redirect(to, set)
    end
    if call == "POST /logout"
      Auth.same_origin(request)
      return redirect("/", [Auth.clear_session(request)])
    end

    # Sign in with helios, and connecting a computer by its code.
    return outcome(SignIn.authorize(request)) if path == "/authorize" && %w[GET POST].include?(method)
    return outcome(Connect.page(request)) if path == "/connect" && %w[GET POST].include?(method)

    if view && REVIEW_ALIASES.include?(page)
      q = request.query_parameters
      who = page != "person" ? "" : (q["slack"] || (q.key?("id") ? "id:#{q["id"]}" : ""))
      return redirect("/review/" + (who.empty? ? "" : "#/person/#{ERB::Util.url_encode(who)}"))
    end
    return review_api if path.start_with?("/api/review/")
    if method == "GET" && (m = %r{\A/api/public/v1/users/([^/]+)/live\z}.match(path))
      owner = Profile.visible_owner(m[1]) or raise Refusal.new(404, "No such profile.")
      return live_view(owner.id, "public")
    end
    return reply(*Avatar.serve(request, $1)) if method == "GET" && path =~ %r{\A/api/avatar/([^/]+)\z}
    return public_api if path.start_with?("/api/public/v1/")
    return connection_kit_api if path.start_with?("/api/connectionkit/v1/")

    user = Auth.session_user(request)
    if view && page == "login"
      return user ? redirect("/dashboard") : reply(*SiteFiles.fetch(path))
    end
    if view && PAGES.include?(page)
      return redirect("/login?next=#{ERB::Util.url_encode(request.original_fullpath)}") unless user
      return serve_page(path, user)
    end
    if view && path.start_with?("/review/")
      return redirect("/login?next=#{ERB::Util.url_encode("/review/")}") unless user
      return redirect("/dashboard") if user.level.nil?
      return serve_page(path, user)
    end

    # The API the pages use, with the visitor's session.
    return reply(404, { "content-type" => "text/plain; charset=utf-8" }, "Not found\n") unless path.start_with?("/api/")
    raise Refusal.new(401, "Sign in first.") unless user
    Auth.same_origin(request) unless method == "GET"
    own_api(user, call, path)
  end

  private

  # raw_path is the path as it was asked for: the router drops a trailing slash from request.path.
  def raw_path = request.original_fullpath.split("?", 2).first

  def own_api(user, call, path)
    method = request.request_method
    # Local runs only: save every hub's records now, not ten minutes on (scripts/seed).
    if call == "POST /api/dev/flush" && Auth.dev_login(request) != ""
      ids = DB.all("SELECT id FROM users").map { |u| u[:id] }
      ids.each { |id| Hub.for(id).flush }
      return json(flushed: ids.length)
    end
    case call
    when "GET /api/me"
      cloud = Events.cloud_computer(user.id)[:id]
      all = Reports.computers(user.id).map { |c| c.merge(cloud: c[:id] == cloud || c[:id] == "cloud") }
      return json(name: user.slack_name, slack_id: user.slack_id, handle: user.handle, avatar: Avatar.path(user), profile_public: user.profile_public, admin: user.admin, look: user.look,
        level: user.level, ban: own_ban(user), created_at: user.created_at, computers: all)
    when "GET /api/live", "GET /api/live/ws"
      Auth.same_origin(request) if call == "GET /api/live/ws"
      return live_view(user.id, "owner")
    when "GET /api/report"
      other = request.query_parameters["user"]
      return json_text("{\"ban\":#{Helios.json(own_ban(user))},#{Reports.dashboard_json(user.id)}}") if other.nil? || other.empty?
      Staff.need(user, 1)
      person = other.match?(/\A\d+\z/) ? DB.first("SELECT id, slack_name AS name, slack_id FROM users WHERE id = ?", other.to_i) : nil
      raise Refusal.new(404, "No such person.") unless person
      return json_text("{\"person\":#{Helios.json(person)},#{Reports.dashboard_json(person[:id])}}")
    when "GET /api/dashboard"
      # Every number the dashboard and projects pages show, for what they picked (Dashboard).
      # Each part's time is sent as Server-Timing, to find where a slow one goes.
      clock = -> { Process.clock_gettime(Process::CLOCK_MONOTONIC, :millisecond) }
      started = clock.()
      q = request.query_parameters
      other = q["user"].to_s
      about = if other.empty? then { "ban" => own_ban(user) }
      else
        Staff.need(user, 1)
        person = other.match?(/\A\d+\z/) ? DB.first("SELECT id, slack_name AS name, slack_id FROM users WHERE id = ?", other.to_i) : nil
        raise Refusal.new(404, "No such person.") unless person
        { "person" => person }
      end
      computers, blocks, totals = Reports.dashboard_input(person ? person[:id] : user.id)
      read = clock.()
      summary = Dashboard.summary(blocks, totals: totals, range: q["days"].to_i, project: q["project"].presence, pick: q["pick"].presence && [q["pick"], q["span"].to_i],
        zone: Dashboard.zone(q["tz"]), now: Helios.now_ms)
      # Weekly goals are the owner's own, so a reviewer's view leaves them out.
      summary.merge!(Dashboard.goals(blocks, Profile.goals(user.id), zone: Dashboard.zone(q["tz"]), now: Helios.now_ms)) unless person
      summed = clock.()
      body = Helios.json(about.merge("computers" => computers).merge(summary))
      done = clock.()
      timing = %(read;dur=#{read - started}, sum;dur=#{summed - read}, encode;dur=#{done - summed}, blocks;desc="#{blocks.length}")
      return reply(200, { "content-type" => "application/json", "cache-control" => "no-store", "server-timing" => timing }, body)
    when "POST /api/problems" then return json(Problems.report(user, read_text(Problems::MAX_SITE_BODY), via: "website", base_url: request.base_url))
    when "GET /api/export"
      profile = Helios.json(name: user.name, slack_name: user.slack_name, slack_id: user.slack_id, handle: user.handle, created_at: user.created_at)
      body = "{\"exported_at\":#{Helios.now_ms},\"profile\":#{profile},\"computers\":#{Reports.reports_json(user.id)}}"
      return reply(200, { "content-type" => "application/json", "content-disposition" => 'attachment; filename="helios-data.json"', "cache-control" => "no-store" }, body)
    when "DELETE /api/account"
      # A banned person keeps their account, so a new one can't leave the ban behind.
      raise Refusal.new(403, "This account is banned, so it can’t be deleted. A reviewer can lift the ban.") if user.ban
      Reports.delete_user(user.id)
      return json({}, cookies: [Auth.clear_session(request)])
    when "GET /api/sync-keys" then return json(keys: Auth.sync_keys(user))
    when "POST /api/sync-keys"
      body = json_body
      return json(Auth.create_sync_key(user, body["name"].nil? ? "" : AccountLog.js_string(body["name"]), body["replace"] == true))
    when "GET /api/submissions" then return json(submissions: Submissions.own(user.id))
    when "GET /api/submissions/preview" then return json(Submissions.preview(user, request.query_parameters["project"]))
    when "POST /api/submissions" then return json(Submissions.create(user, json_body["project"]))
    when "GET /api/projects" then return json(projects: Profile.own_projects(user))
    when "POST /api/projects"
      Profile.update_project(user, loose_body(64 << 10, "Expected a JSON object."))
      return json(projects: Profile.own_projects(user))
    when "POST /api/cards"
      ProjectCard.save(user, loose_body(16 << 10, "Expected a JSON object."))
      return json(projects: Profile.own_projects(user))
    when "GET /api/profile" then return json(Profile.own(user))
    when "POST /api/profile"
      Profile.update(user, loose_body(64 << 10, "Expected a JSON object."))
      return json(Profile.own(Auth.user_by_id(user.id)))
    when "GET /api/keys" then return json(keys: PublicApi.keys(user))
    when "POST /api/keys"
      body = (JSON.parse(read_text(16 << 10)) rescue nil)
      return json(PublicApi.create_key(user, body.is_a?(Hash) ? body : {}))
    end
    return connection_kit_own(user, method, path.delete_prefix("/api/connectionkit/platforms")) if path.match?(%r{\A/api/connectionkit/platforms(/|\z)})
    if method == "DELETE" && path.start_with?("/api/sync-keys/")
      Auth.revoke_sync_key(user, path.delete_prefix("/api/sync-keys/"))
      return json({})
    end
    if method == "DELETE" && path.start_with?("/api/cards/")
      ProjectCard.remove(user, path.delete_prefix("/api/cards/"))
      return json(projects: Profile.own_projects(user))
    end
    if method == "DELETE" && path.start_with?("/api/keys/")
      PublicApi.revoke_key(user, path.delete_prefix("/api/keys/"))
      return json({})
    end
    if method == "DELETE" && path.start_with?("/api/computers/")
      raise Refusal.new(404, "No such source.") unless Reports.remove_computer(user.id, path.delete_prefix("/api/computers/"))
      return json({})
    end
    raise Refusal.new(404, "Not found")
  end

  # review_api answers the review app, and reviewers' own tools, with a session or a review key.
  def review_api
    path = raw_path.delete_prefix("/api/review")
    method = request.request_method
    call = "#{method} #{path}"
    by_key = request.headers["Authorization"].to_s.match?(/\ABearer tdr_/)
    actor = by_key ? Auth.review_key_user(request) : Auth.session_user(request)
    raise Refusal.new(401, by_key ? "Invalid or revoked review key." : "Sign in or send a review key.") unless actor
    Auth.same_origin(request) if !by_key && method != "GET"
    level = Staff.need(actor, 2)
    params = request.query_parameters
    rest = lambda do |prefix|
      CGI.unescape(path.delete_prefix(prefix).gsub("+", "%2B"))
    rescue ArgumentError
      raise Refusal.new(400, "Invalid address.")
    end

    return json(name: actor.slack_name, slack_id: actor.slack_id, level: level, by_key: by_key) if call == "GET /me"
    return reply(*Avatar.serve_staff(rest.("/avatar/"))) if method == "GET" && path.start_with?("/avatar/")
    return json(Review.stats(level, params)) if call == "GET /stats"
    return json(level == 2 ? Review.summary(params) : Review.person(actor, params)) if call == "GET /person"
    return json(Review.submissions(level, params)) if call == "GET /submissions"
    if method == "GET" && (m = %r{\A/submissions/([\w-]{1,40})(/records)?\z}.match(path))
      return json(Review.submission(level, m[1])) unless m[2]
      Staff.need(actor, 1)
      return reply(200, { "content-type" => "application/x-ndjson", "content-disposition" => %(attachment; filename="helios-submission-#{m[1]}.ndjson"), "cache-control" => "no-store" }, Review.submission_records(m[1]))
    end
    if path == "/keys" || path.start_with?("/keys/")
      raise Refusal.new(403, "Sign in to manage keys (API keys can’t).") if by_key
      return json(keys: Staff.keys(actor)) if call == "GET /keys"
      return json(Staff.create_key(actor, json_body)) if call == "POST /keys"
      if method == "DELETE" && path.start_with?("/keys/")
        Staff.revoke_key(actor, rest.call("/keys/"))
        return json({})
      end
    end
    Staff.need(actor, 1)
    if path == "/platforms" || path.start_with?("/platforms/")
      raise Refusal.new(403, "Sign in to grant access (API keys can’t).") if by_key
      return json(ConnectionKit.every(actor)) if call == "GET /platforms"
      m = %r{\A/platforms/(ck_[\w-]{1,40})/grant\z}.match(path)
      return json(ConnectionKit.grant(actor, m[1], json_body)) if m && method == "POST"
    end
    case call
    when "GET /people" then return json(people: Review.people)
    when "GET /overview"
      Staff.need(actor, 0)
      return json(Overview.summary)
    when "GET /report"
      entry = params["entry"]
      report = entry.nil? ? Reports.computer_report_json(params["computer"].to_s) : Reports.kept_report_json(entry)
      raise Refusal.new(404, entry.nil? ? "No such computer." : "No report stored for this entry.") unless report
      return json_text(report)
    when "GET /entries" then return json(Review.entries(params))
    when "GET /log"
      log = Review.full_log(params)
      return json(log, headers: { "content-disposition" => %(attachment; filename="helios-log-#{log[:person][:id]}.json") })
    when "GET /team" then return json(Staff.team)
    when "POST /team" then return json(Staff.add_reviewer(actor, json_body))
    when "GET /bans" then return json(bans: Staff.bans)
    when "POST /bans" then return json(Staff.issue_ban(actor, json_body))
    end
    if method == "POST" && (m = %r{\A/entries/(\d{1,15})/dismiss\z}.match(path))
      Review.dismiss(actor, m[1].to_i)
      return json({})
    end
    if method == "DELETE" && path.start_with?("/team/")
      Staff.remove_reviewer(actor, rest.call("/team/"))
      return json({})
    end
    if method == "DELETE" && path.start_with?("/bans/")
      Staff.lift_ban(actor, rest.call("/bans/"))
      return json({})
    end
    raise Refusal.new(404, "Not found")
  end

  # public_api answers /api/public/v1/. Every answer, refusals too, may be read by any origin.
  def public_api
    call = "#{request.request_method} #{raw_path.delete_prefix("/api/public/v1")}"
    status, headers, body =
      begin
        if request.request_method == "OPTIONS" then [204, {}, ""]
        elsif call == "POST /token" then [200, { "content-type" => "application/json", "cache-control" => "no-store" }, Helios.json(SignIn.trade_code(read_text(16 << 10)))]
        elsif call =~ %r{\AGET /users/([^/]+)/badge\.svg\z}
          [200, { "content-type" => "image/svg+xml; charset=utf-8", "cache-control" => "public, max-age=300" }, Profile.badge($1, request.query_parameters["project"])]
        elsif call =~ %r{\AGET /cards/([^/]+)\.svg\z}
          [200, { "content-type" => "image/svg+xml; charset=utf-8", "cache-control" => "public, max-age=300" }, ProjectCard.svg($1)]
        elsif call =~ %r{\AGET /users/([^/]+)\z}
          [200, { "content-type" => "application/json", "cache-control" => "public, max-age=60" }, Helios.json(Profile.json($1))]
        else [200, { "content-type" => "application/json", "cache-control" => "no-store" }, Helios.json(PublicApi.answer(request))]
        end
      rescue Refusal => e
        [e.status, { "content-type" => "text/plain; charset=utf-8", "cache-control" => "no-store" }, "#{e.message}\n"]
      end
    reply(status, headers.merge(PublicApi::CORS), body)
  end

  # connection_kit_own answers the ConnectionKit page: the platforms a person
  # owns or collaborates on, their collaborators, and their keys.
  def connection_kit_own(user, method, rest)
    return json(ConnectionKit.mine(user)) if method == "GET" && rest == ""
    return json(ConnectionKit.create(user, json_body)) if method == "POST" && rest == ""
    m = %r{\A/(ck_[\w-]{1,40})(?:/(keys|collaborators)(?:/([\w-]{1,40})(/rotate)?)?)?\z}.match(rest) or raise Refusal.new(404, "Not found")
    id, part, item, rotate = m.captures
    case [method, part, item.nil?, rotate.nil?]
    when ["GET", nil, true, true] then json(ConnectionKit.find(user, id))
    when ["PATCH", nil, true, true] then json(ConnectionKit.update(user, id, json_body))
    when ["DELETE", nil, true, true] then ConnectionKit.delete(user, id); json({})
    when ["POST", "collaborators", true, true] then json(ConnectionKit.add_collaborator(user, id, json_body))
    when ["DELETE", "collaborators", false, true] then ConnectionKit.remove_collaborator(user, id, item); json({})
    when ["POST", "keys", true, true] then json(ConnectionKit.create_key(user, id, json_body))
    when ["POST", "keys", false, false] then json(ConnectionKit.rotate_key(user, id, item))
    when ["DELETE", "keys", false, true] then ConnectionKit.revoke_key(user, id, item); json({})
    else raise Refusal.new(404, "Not found")
    end
  end

  # connection_kit_api answers /api/connectionkit/v1/, for outside review
  # platforms with a ConnectionKit key. It reads submissions only, and sends
  # no CORS headers: the key belongs on the platform's server.
  def connection_kit_api
    path = raw_path.delete_prefix("/api/connectionkit/v1")
    raise Refusal.new(405, "Only GET.") unless request.request_method == "GET"
    key = ConnectionKit.authenticate(request)
    return json(ConnectionKit.me(key)) if path == "/me"
    return json(ConnectionKit.submissions(key, request.query_parameters["slack"])) if path == "/submissions"
    if (m = %r{\A/submissions/([\w-]{1,40})(/records)?\z}.match(path))
      return json(ConnectionKit.submission(key, m[1])) unless m[2]
      return reply(200, { "content-type" => "application/x-ndjson", "content-disposition" => %(attachment; filename="helios-submission-#{m[1]}.ndjson"), "cache-control" => "no-store" }, ConnectionKit.records(key, m[1]))
    end
    raise Refusal.new(404, "Not found. Available: GET /me, /submissions?slack=, /submissions/{id}, /submissions/{id}/records.")
  end

  # mcp answers /mcp, for a client with a sync key.
  def mcp
    return reply(204, Mcp::CORS, "") if request.request_method == "OPTIONS"
    user = Auth.key_user(request)
    unless user
      return reply(401, Mcp::CORS.merge("content-type" => "text/plain; charset=utf-8", "www-authenticate" => %(Bearer resource_metadata="#{request.base_url}/.well-known/oauth-protected-resource")), "Connect this app to helios first.\n")
    end
    raise Refusal.new(403, Staff.ban_message) if user.ban
    case request.request_method
    when "GET" then reply(405, Mcp::CORS.merge("allow" => "POST", "content-type" => "text/plain; charset=utf-8"), "This endpoint only accepts POST.\n")
    when "DELETE" then reply(204, Mcp::CORS, "")
    when "POST"
      status, headers, body = Mcp.serve(request, user, read_text(Mcp::MAX_BODY))
      reply(status, Mcp::CORS.merge(headers), body)
    else reply(405, Mcp::CORS.merge("content-type" => "text/plain; charset=utf-8"), "Not allowed\n")
    end
  end

  # live_view answers a live request: a WebSocket that hears of each record as it arrives, or its state once.
  def live_view(user_id, tag)
    hub = Hub.for(user_id)
    unless request.headers["Upgrade"].to_s.casecmp?("websocket")
      raise Refusal.new(426, "Open this as a WebSocket.") if raw_path.end_with?("/ws")
      return json_text(JSON.generate(hub.synchronize { hub.view(tag) }))
    end
    if tag == "public" && Live.sockets(user_id, "public").length >= Hub::MAX_PUBLIC_SOCKETS
      raise Refusal.new(429, "Too many people are watching live. Try again shortly.", { "Retry-After" => "30" })
    end
    raise Refusal.new(500, "WebSockets aren’t supported on this server.") unless request.env["rack.hijack"]
    request.env["rack.hijack"].call
    Live::Socket.new(request.env, request.env["rack.hijack_io"], user_id, tag).run
    self.status = 101
    self.response_body = []
  end

  # need_key returns whose sync key the CLI sent, and says how to get one otherwise.
  def need_key
    user = Auth.key_user(request) or raise Refusal.new(401, "Missing or invalid sync key. Run `helios login -server #{request.base_url}`.")
    raise Refusal.new(403, Staff.ban_message) if user.ban
    min = Helios.env("MIN_VERSION")
    if self.class.too_old?(request.headers["X-Helios-Version"], min)
      raise Refusal.new(426, "Requires helios #{min} or newer. Run `helios update`.")
    end
    user
  end

  public

  # too_old? reports whether the CLI version sent is below min. A build that says "dev" is let through.
  def self.too_old?(sent, min)
    parse = ->(v) { m = /\Av(\d+)\.(\d+)\.(\d+)\z/.match(v.to_s) and m.captures.map(&:to_i) }
    want = parse.call(min)
    return false if want.nil? || sent == "dev"
    have = parse.call(sent) or return true
    (have <=> want) < 0
  end

  private

  # tick runs what the Worker's cron and alarms ran: flushing hubs whose records are due, and, hourly, the commit check and the missing Slack usernames.
  # The usernames are also looked up on the first tick after the app starts, so a deploy, or a new SLACK_TOKEN, names people within a minute.
  def tick
    raise Refusal.new(404, "Not found") unless Bridge.from_worker?(request) || Auth.dev_login(request) != ""
    Hub.flush_due
    hourly = request.query_parameters["git"] == "1"
    checked = hourly ? Git.check : 0
    started = !@@named_since_start
    @@named_since_start = true
    named = hourly || started ? Avatar.fill_names(Avatar::FILL_PER_HOUR).first : 0
    json(flushed: true, checked: checked, named: named)
  end

  # up says whether the site is up: it answers, and so does its database. For uptime monitors.
  def up
    DB.first("SELECT 1 AS y")
    json(up: true)
  rescue => e
    Rails.logger.error(JSON.generate(message: "up: the database did not answer", error: e.message))
    json({ up: false }, status: 503)
  end

  # flush_hub writes one account's records out now, for tests and operators, and returns the days it wrote.
  def flush_hub
    raise Refusal.new(404, "Not found") unless Bridge.from_worker?(request)
    json(Hub.for(request.query_parameters["user"].to_i).flush)
  end

  # own_ban is what a person is told of their own ban: that it holds until it is lifted.
  def own_ban(user) = user.ban ? { until: nil } : nil

  def visitor = (Auth.session_user(request) rescue nil)

  # client_ip and place are the visitor's address and city, as Cloudflare or a proxy in front says.
  def client_ip = (Bridge.from_worker?(request) ? request.headers["CF-Connecting-IP"] : nil) || request.remote_ip.to_s

  def place
    return nil unless Bridge.from_worker?(request)
    [request.headers["X-Helios-City"], request.headers["X-Helios-Country"]].compact.reject(&:empty?).join(", ").presence
  end

  def serve_page(path, user)
    status, headers, body = Pages.serve(path, user)
    reply(status, headers, body.join)
  end

  # outcome answers what SignIn, Connect, and Mcp decide: a page of its own, or a redirect.
  def outcome((kind, value))
    return redirect(value) if kind == :redirect
    status, title, body = value
    reply(status, { "content-type" => "text/html; charset=utf-8", "cache-control" => "no-store" }, SignIn.page(title, body))
  end

  # read_text reads a request body of at most max bytes, and refuses a larger one.
  def read_text(max)
    limit = max >= 1 << 20 ? "#{max >> 20} MB" : "#{max >> 10} KB"
    too_large = Refusal.new(413, "Too large (limit: #{limit}).")
    raise too_large if request.content_length.to_i > max
    io = request.body
    io.rewind if io.respond_to?(:rewind)
    data = io.read(max + 1).to_s.dup
    raise too_large if data.bytesize > max
    data.force_encoding(Encoding::UTF_8).scrub
  end

  # json_body reads a small JSON object from a request.
  def json_body
    value = JSON.parse(read_text(16 << 10))
    return value if value.is_a?(Hash)
    return {} if value.is_a?(Array)
    raise Refusal.new(400, "Expected a JSON object.")
  rescue JSON::ParserError
    raise Refusal.new(400, "Expected a JSON object.")
  end

  def loose_body(max, message)
    value = JSON.parse(read_text(max))
    value.is_a?(Hash) ? value : {}
  rescue JSON::ParserError
    raise Refusal.new(400, message)
  end

  def reply(status, headers, body)
    self.status = status
    headers.each { |k, v| response.headers[k.to_s.downcase] = v }
    request.env["helios.cache_control"] = response.headers["cache-control"]
    self.response_body = body.is_a?(Array) ? body : [body]
  end

  def json(value = nil, status: 200, headers: {}, cookies: [], **fields)
    value = fields if value.nil?
    reply(status, { "content-type" => "application/json", "cache-control" => "no-store" }.merge(headers), Helios.json(value))
    response.headers["set-cookie"] = cookies if cookies.any?
  end

  def json_text(text) = reply(200, { "content-type" => "application/json", "cache-control" => "no-store" }, text)

  def redirect(to, cookies = [])
    reply(302, { "location" => to, "cache-control" => "no-store" }, "")
    response.headers["set-cookie"] = cookies if cookies.any?
  end
end
