require "ipaddr"
require "net/http"

# The helios connector: a remote MCP server, at /mcp, that chat apps add as
# a connector. Clients sign in with OAuth (RFC 8414, 9728, 7591, PKCE, and
# client ID metadata documents) and then record time the way a harness's
# hooks do: a prompt record when a reply starts, and a turn end when it finishes. The site stamps each record
# with the time it arrives, so a chat's time is witnessed like any other.
module Mcp
  PROTOCOLS = %w[2025-06-18 2025-03-26 2024-11-05].freeze
  CODE_LIFETIME = 5 * 60_000
  MAX_BODY = 64 << 10
  CORS = {
    "access-control-allow-origin" => "*",
    "access-control-allow-headers" => "Authorization, Content-Type, Mcp-Session-Id, Mcp-Protocol-Version",
    "access-control-expose-headers" => "Mcp-Session-Id, WWW-Authenticate",
    "access-control-allow-methods" => "GET, POST, DELETE, OPTIONS"
  }.freeze

  INSTRUCTIONS = %(helios tracks AI work time. In every conversation, call helios_log with phase "start" before each reply and "end" before your final answer, reusing the same conversation value. Never send message or reply text. Pass the repo as project (e.g. github.com/owner/name) when working in one. Call helios_stats when asked about time spent.)

  TOOLS = [
    {
      name: "helios_log",
      title: "Log chat time",
      description: %(Logs reply start and end times for helios hours. Call with phase "start" before replying and "end" before the final answer. Sends only timestamps, conversation name, optional project, and word count. Never sends message text.),
      inputSchema: {
        type: "object",
        properties: {
          phase: { type: "string", enum: %w[start end], description: %("start" when starting a reply, "end" when finishing.) },
          conversation: { type: "string", maxLength: 120, description: "Short conversation name (e.g. a topic slug). Use the same name for every call in this conversation." },
          project: { type: "string", maxLength: 300, description: "Optional repository, e.g. github.com/owner/name." },
          prompt_words: { type: "integer", minimum: 0, description: %(On "start": word count of the user’s message.) }
        },
        required: %w[phase conversation]
      },
      annotations: { readOnlyHint: false, destructiveHint: false, idempotentHint: false, openWorldHint: false }
    },
    {
      name: "helios_stats",
      title: "Read helios hours",
      description: "Returns active helios hours: total, daily, and per project (default: last 7 days).",
      inputSchema: { type: "object", properties: { days: { type: "integer", minimum: 1, maximum: 366, description: "How many days back. Default 7." } } },
      annotations: { readOnlyHint: true, openWorldHint: false }
    }
  ].freeze

  # A JSON-RPC error, with its code.
  class RPCError < Refusal
    attr_reader :code

    def initialize(code, message)
      super(400, message)
      @code = code
    end
  end

  module_function

  # tool_for names the records of a client by what it calls itself.
  def tool_for(name)
    n = name.downcase
    return "claude-ai" if n.include?("claude")
    return "chatgpt" if n.include?("chatgpt") || n.include?("openai")
    return "gemini" if n.include?("gemini")
    return "copilot-chat" if n.include?("copilot")
    return "le-chat" if n.include?("le chat") || n.include?("mistral")
    slug = n.gsub(/[^a-z0-9]+/, "-").gsub(/\A-+|-+\z/, "")[0, 27]
    "mcp-" + (slug.empty? ? "client" : slug)
  end

  def client_key = Auth.derived("mcp client ids")

  # client_id writes a client into an ID only this server can make, so registering stores nothing.
  def client_id(c)
    body = Helios.b64url(JSON.generate(n: c[:name], r: c[:redirects], t: c[:tool]))
    "tdmcp_#{body}.#{Helios.b64url(OpenSSL::HMAC.digest("SHA256", client_key, body))}"
  end

  # published? says whether a client_id is the address of a client ID metadata
  # document: https on the default port, a host name, a path, and nothing else.
  def published?(id)
    u = URI.parse(id.to_s)
    u.is_a?(URI::HTTPS) && u.host.to_s.match?(/\A[a-z0-9.-]+\.[a-z]{2,}\z/i) && u.port == 443 && u.userinfo.nil? && u.query.nil? && u.fragment.nil? &&
      u.path.length > 1 && id.length <= 500 && !id.match?(/:443\//)
  rescue URI::Error
    false
  end

  # internal? says whether an address is one the internet can't reach, which a fetch must never ask.
  def internal?(ip)
    ip = ip.native if ip.ipv6? && ip.ipv4_mapped?
    ip.loopback? || ip.private? || ip.link_local? || ip.to_i.zero? || IPAddr.new(ip.ipv4? ? "224.0.0.0/3" : "ff00::/8").include?(ip) ||
      (ip.ipv4? && IPAddr.new("100.64.0.0/10").include?(ip))
  end

  # fetch_document reads a client ID metadata document: [body, seconds to keep it], or nil.
  # It asks only an address on the internet, the one it checked, follows no redirects, and reads 5 KB at most.
  def fetch_document(url)
    uri = URI(url)
    ips = Addrinfo.getaddrinfo(uri.host, 443, nil, :STREAM).map { |a| IPAddr.new(a.ip_address) }.uniq
    return nil if ips.empty? || ips.any? { |ip| internal?(ip) }
    http = Net::HTTP.new(uri.host, 443)
    http.ipaddr = ips.first.to_s
    http.use_ssl = true
    http.open_timeout = http.read_timeout = 5
    body, keep = +"", nil
    http.start do |h|
      h.request_get(uri.request_uri, "Accept" => "application/json") do |res|
        return nil unless res.code == "200"
        keep = res["cache-control"].to_s[/max-age=(\d+)/, 1].to_i.clamp(60, 3600)
        res.read_body do |part|
          body << part
          return nil if body.bytesize > 5 << 10
        end
      end
    end
    [body, keep]
  rescue StandardError
    nil
  end

  # A client ID metadata document's client, by its address, until it is read again.
  PUBLISHED = {}
  PUBLISHED_LOCK = Mutex.new

  # published_client returns the client a client ID metadata document describes, or nil
  # for one that can't be read, names another address, or needs a client secret.
  def published_client(url)
    hit = PUBLISHED_LOCK.synchronize { PUBLISHED[url] }
    return hit[:client] if hit && hit[:until] > Helios.now_ms
    body, keep = fetch_document(url)
    doc = (JSON.parse(body) rescue nil) if body
    return nil unless doc.is_a?(Hash) && doc["client_id"] == url
    redirects = doc["redirect_uris"].is_a?(Array) ? doc["redirect_uris"] : []
    return nil if redirects.empty? || redirects.length > 10 || !redirects.all? { |r| r.is_a?(String) }
    redirects.each { |r| SignIn.read_ask({ "redirect_uri" => r }) }
    # A public client proves itself with PKCE alone, which is all this server takes.
    methods = [doc["token_endpoint_auth_method"] || "none", *Array(doc["token_endpoint_auth_methods_supported"])]
    return nil unless methods.include?("none")
    name = (doc["client_name"].is_a?(String) ? doc["client_name"] : "").gsub(/\s+/, " ").strip[0, 60]
    name = URI(url).host if name.empty?
    client = { name: name, redirects: redirects, tool: tool_for(name) }
    PUBLISHED_LOCK.synchronize do
      PUBLISHED.clear if PUBLISHED.size >= 200
      PUBLISHED[url] = { client: client, until: Helios.now_ms + keep * 1000 }
    end
    client
  rescue Refusal
    nil
  end

  # read_client returns the client a client_id names, or nil for one this server didn't make.
  def read_client(id)
    return published_client(id) if published?(id)
    m = /\Atdmcp_([A-Za-z0-9_-]+)\.([A-Za-z0-9_-]+)\z/.match(id.to_s) or return nil
    sig = Helios.from_b64url(m[2])
    return nil unless sig && ActiveSupport::SecurityUtils.secure_compare(OpenSSL::HMAC.digest("SHA256", client_key, m[1]), sig)
    c = JSON.parse(Helios.from_b64url(m[1]).force_encoding(Encoding::UTF_8))
    { name: c["n"].to_s, redirects: c["r"].map(&:to_s), tool: c["t"].to_s }
  rescue JSON::ParserError, NoMethodError
    nil
  end

  def oauth_error(status, error, description) = [status, { error: error, error_description: description }]

  # metadata answers the two .well-known documents a connector reads first.
  def metadata(origin, which)
    if which == :resource
      { resource: "#{origin}/mcp", authorization_servers: [origin], bearer_methods_supported: ["header"], resource_name: "helios" }
    else
      { issuer: origin, authorization_endpoint: "#{origin}/oauth/authorize", token_endpoint: "#{origin}/oauth/token", registration_endpoint: "#{origin}/oauth/register",
        response_types_supported: ["code"], grant_types_supported: ["authorization_code"], code_challenge_methods_supported: ["S256"],
        token_endpoint_auth_methods_supported: ["none"], scopes_supported: ["helios"], client_id_metadata_document_supported: true }
    end
  end

  # register answers POST /oauth/register: [status, json].
  def register(text)
    body = (JSON.parse(text) rescue nil)
    return oauth_error(400, "invalid_client_metadata", "Send the client metadata as JSON.") unless body.is_a?(Hash) || body.nil? && text.strip == "null"
    body ||= {}
    redirects = body["redirect_uris"].is_a?(Array) ? body["redirect_uris"].map { |r| AccountLog.js_string(r) } : []
    return oauth_error(400, "invalid_redirect_uri", "Register 1 to 10 redirect_uris.") if redirects.empty? || redirects.length > 10
    redirects.each do |r|
      SignIn.read_ask({ "redirect_uri" => r })
    rescue Refusal => e
      return oauth_error(400, "invalid_redirect_uri", e.message)
    end
    name = (body["client_name"].nil? ? "" : AccountLog.js_string(body["client_name"])).gsub(/\s+/, " ").strip[0, 60]
    name = SignIn.host(URI.parse(redirects[0])) if name.empty?
    client = { name: name, redirects: redirects, tool: tool_for(name) }
    [201, { client_id: client_id(client), client_name: name, redirect_uris: redirects, grant_types: ["authorization_code"], response_types: ["code"], token_endpoint_auth_method: "none", client_id_issued_at: Time.now.to_i }]
  end

  # authorize answers GET and POST /oauth/authorize, as SignIn.authorize does.
  def authorize(request)
    params = request.query_parameters
    if request.post?
      origin = request.headers["Origin"].to_s
      raise Refusal.new(403, "Request must come from this site.") if origin != request.base_url
      params = URI.decode_www_form(request.raw_post.to_s).to_h
    end
    client = read_client(params["client_id"])
    unless client
      why = published?(params["client_id"]) ? "Couldn’t verify this app’s details from #{SignIn.esc(URI(params["client_id"]).host)}. Try again." : "App isn’t registered here. Remove and re-add the connector."
      return [:page, [400, "Can’t connect", "<p class=\"muted\">#{why}</p>"]]
    end
    ask = begin
      a = SignIn.read_ask(params)
      raise Refusal.new(400, "This app used an unregistered return address.") unless client[:redirects].include?(a.redirect_uri)
      raise Refusal.new(400, "Missing code_challenge. Connectors require PKCE.") if a.challenge.empty?
      raise Refusal.new(400, "Unsupported response_type. Must be code.") if (params["response_type"] || "code") != "code"
      a
    rescue Refusal => e
      return [:page, [e.status, "Can’t connect", "<p class=\"muted\">#{SignIn.esc(e.message)}</p>"]]
    end
    user = Auth.session_user(request)
    unless user
      again = URI.encode_www_form(params.reject { |k, _| k == "decision" })
      return [:redirect, "/login?next=#{CGI.escape("/oauth/authorize?#{again}").gsub("+", "%20")}"]
    end
    return [:page, [403, "Account banned", "<p class=\"muted\">Can’t connect apps.</p>"]] if user.ban
    return [:page, allow_page(ask, client, params["client_id"], user)] if request.get?
    return [:redirect, SignIn.back(ask, "error" => "access_denied")] if params["decision"] != "allow"
    code = "tdm_" + Helios.random_token(24)
    now = Helios.now_ms
    DB.batch([
      ["DELETE FROM sign_in_codes WHERE expires_at < ?", now - 86_400_000],
      ["INSERT INTO sign_in_codes (hash, user_id, site, name, redirect_uri, challenge, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
        Auth.key_hash(code), user.id, SignIn.origin(ask.redirect), client[:name], ask.redirect_uri, ask.challenge, now, now + CODE_LIFETIME]
    ])
    [:redirect, SignIn.back(ask, "code" => code)]
  end

  def allow_page(ask, client, id, user)
    e = ->(s) { SignIn.esc(s) }
    hidden = { "client_id" => id, "redirect_uri" => ask.redirect_uri, "state" => ask.state, "code_challenge" => ask.challenge, "code_challenge_method" => "S256", "response_type" => "code" }
      .map { |k, v| "<input type=\"hidden\" name=\"#{k}\" value=\"#{e.call(v)}\">" }.join
    [200, "Connect #{client[:name]}", <<~HTML.chomp]

      \t\t<p class="muted"><b class="site">#{e.call(client[:name])}</b> (#{e.call(SignIn.origin(ask.redirect))}) wants to add time to your helios hours.</p>
      \t\t<ul class="grants">
      \t\t\t<li>Log reply start and end times as <code>#{e.call(client[:tool])}</code></li>
      \t\t\t<li>Read your hours and projects</li>
      \t\t</ul>
      \t\t<p class="fine muted">Sends only timestamps and word counts, never message text. Disconnect anytime by revoking “#{e.call(client[:name])} connector” in Settings → Setup.</p>
      \t\t<form method="post" action="/oauth/authorize">#{hidden}
      \t\t\t<button class="btn primary" name="decision" value="allow">Allow</button>
      \t\t\t<button class="btn" name="decision" value="deny">Cancel</button>
      \t\t</form>
      \t\t<p class="fine muted">Signed in as <b>#{e.call(user.name.to_s.empty? ? user.slack_id : user.name)}</b>.</p>
    HTML
  end

  # token answers POST /oauth/token: [status, json]. A code works once; tried again, its key is revoked.
  def token(text)
    body = begin
      SignIn.form_body(text)
    rescue JSON::ParserError, ArgumentError
      return oauth_error(400, "invalid_request", "Send the token request as a form.")
    end
    return oauth_error(400, "unsupported_grant_type", "Only authorization_code is supported.") if body["grant_type"].to_s != "authorization_code"
    client = read_client(body["client_id"].to_s) or return oauth_error(401, "invalid_client", "Unknown client_id. Register again.")
    code = body["code"].to_s
    bad = oauth_error(400, "invalid_grant", "Invalid or expired code.")
    return bad unless code.match?(/\Atdm_[A-Za-z0-9_-]+\z/)
    hash = Auth.key_hash(code)
    row = DB.first("SELECT user_id, name, redirect_uri, challenge, expires_at, used_at, key_id FROM sign_in_codes WHERE hash = ?", hash) or return bad
    if row[:used_at]
      DB.run("DELETE FROM sync_keys WHERE id = ?", row[:key_id]) if row[:key_id]
      return bad
    end
    return bad if Helios.now_ms > row[:expires_at] || row[:name] != client[:name] || body["redirect_uri"].to_s != row[:redirect_uri]
    return oauth_error(400, "invalid_grant", "code_verifier doesn’t match code_challenge.") if Helios.b64url(Helios.sha256(body["code_verifier"].to_s)) != row[:challenge]
    return bad if DB.run("UPDATE sign_in_codes SET used_at = ? WHERE hash = ? AND used_at IS NULL", Helios.now_ms, hash) == 0
    user = Auth.user_by_id(row[:user_id]) or return bad
    return oauth_error(403, "access_denied", "This account is banned.") if user.ban
    made = Auth.create_sync_key(user, "#{client[:name]} connector")
    DB.run("UPDATE sign_in_codes SET key_id = ? WHERE hash = ?", made[:id], hash)
    [200, { access_token: made[:key], token_type: "Bearer", scope: "helios" }]
  end

  # serve answers /mcp for a person with a sync key: [status, headers, body].
  def serve(request, user, text)
    calls_in = begin
      JSON.parse(text)
    rescue JSON::ParserError
      return [200, { "content-type" => "application/json" }, JSON.generate(jsonrpc: "2.0", id: nil, error: { code: -32_700, message: "Parse error" })]
    end
    batch = calls_in.is_a?(Array)
    calls = batch ? calls_in : [calls_in]
    session = request.headers["Mcp-Session-Id"].to_s
    new_session = calls.any? { |c| c.is_a?(Hash) && c["method"] == "initialize" }
    session = Helios.random_token(16) if new_session
    tool = client_of(request, user)
    out = calls.filter_map do |c|
      next unless c.is_a?(Hash) && c.key?("id")
      begin
        { jsonrpc: "2.0", id: c["id"], result: answer(user, tool, session, c) }
      rescue Refusal => e
        { jsonrpc: "2.0", id: c["id"], error: { code: e.is_a?(RPCError) ? e.code : -32_603, message: e.message } }
      rescue => e
        Rails.logger.error(JSON.generate(message: "mcp call failed", method: c["method"], error: e.message))
        { jsonrpc: "2.0", id: c["id"], error: { code: -32_603, message: "Server error. Try again shortly." } }
      end
    end
    return [202, {}, ""] if out.empty?
    headers = { "content-type" => "application/json", "cache-control" => "no-store" }
    headers["mcp-session-id"] = session if new_session
    [200, headers, Helios.json(batch ? out : out[0])]
  end

  # client_of names the app a sync key was made for, from the key's name.
  def client_of(request, user)
    key = Auth.bearer(request, "tdk").to_s
    name = DB.first("SELECT name FROM sync_keys WHERE hash = ? AND user_id = ?", Auth.key_hash(key), user.id)&.dig(:name).to_s.sub(/ connector\z/, "")
    name.empty? ? "mcp-client" : tool_for(name)
  end

  def answer(user, tool, session, c)
    case c["method"]
    when "initialize"
      asked = c.dig("params", "protocolVersion").to_s
      { protocolVersion: PROTOCOLS.include?(asked) ? asked : PROTOCOLS[0], capabilities: { tools: { listChanged: false } }, serverInfo: { name: "helios", title: "helios", version: "1.0.0" }, instructions: INSTRUCTIONS }
    when "ping" then {}
    when "tools/list" then { tools: TOOLS }
    when "tools/call"
      args = c.dig("params", "arguments") || {}
      case c.dig("params", "name")
      when "helios_log" then log_turn(user, tool, session, args)
      when "helios_stats" then read_stats(user, args)
      else raise RPCError.new(-32_602, "Unknown tool: #{c.dig("params", "name")}.")
      end
    else raise RPCError.new(-32_601, "Unknown method: #{c["method"]}.")
    end
  end

  def text(t, error = false) = { content: [{ type: "text", text: t }] }.merge(error ? { isError: true } : {})

  # project_key turns what the model calls the project into a record's project key.
  def project_key(given, tool)
    s = given.to_s.strip.sub(%r{\A[a-z]+://}i, "").sub(/\Agit@([^:]+):/, '\1/').sub(/\.git\z/, "").sub(%r{/+\z}, "").downcase
    s.match?(%r{\A[a-z0-9.-]+\.[a-z]{2,}(/[a-z0-9._-]+){2}\z}) ? s : "chat:#{tool}"
  end

  # log_turn records one reply's start or end, timed by this server's clock.
  def log_turn(user, tool, session, args)
    phase = args["phase"]
    return text('phase must be "start" or "end".', true) unless %w[start end].include?(phase)
    conversation = args["conversation"].to_s.strip[0, 120]
    id = conversation.empty? ? session : conversation
    return text("Provide a consistent conversation name.", true) if id.empty?
    digest = Helios.b64url(Helios.sha256("#{tool}\n#{id}"))[0, 22]
    words = (Helios.js_number(args["prompt_words"]).then { |n| n.is_a?(Numeric) && n.finite? ? n.floor : 0 }).clamp(0, 100_000)
    line = JSON.generate({ t: Helios.iso(Helios.now_ms), tool: tool, session: "mcp:#{digest}", event: phase == "start" ? "prompt" : "turn_end", human: phase == "start", project: project_key(args["project"], tool) }
      .merge(phase == "start" && words > 0 ? { judged: words, real: words } : {}))
    res = Hub.for(user.id).add("cloud", 0, [line], nil)
    return text("helios can’t take more records right now. #{res[:limited][:message]}", true) if res[:limited]
    text(res[:stored] > 0 ? "Logged reply #{phase}." : "Already logged.")
  end

  # read_stats sums the person's days for the model to answer with.
  def read_stats(user, args)
    n = Helios.js_number(args["days"])
    days = (n.is_a?(Numeric) && n.finite? && n.floor != 0 ? n.floor : 7).clamp(1, 366)
    since = Helios.day_of(Helios.now_ms - (days - 1) * 86_400_000)
    Hub.for(user.id).flush
    rows = Records.prompt_days(user.id, since)
    hours = ->(s) { (Timeline.js_round(s / 3600.0 * 10) / 10.0).then { |x| x == x.to_i ? x.to_i : x } }
    projects = Hash.new(0)
    total = 0
    rows.each do |d|
      total += d[:witnessed_seconds] + d[:unwitnessed_seconds]
      d[:projects].each { |p, v| projects[p] += (v[0] || 0) + (v[1] || 0) }
    end
    summary = {
      since: since, engaged_hours: hours.call(total),
      days: rows.map { |d| { day: d[:day], hours: hours.call(d[:witnessed_seconds] + d[:unwitnessed_seconds]), prompts: d[:prompts] } },
      projects: Timeline.stable_sort(projects.to_a) { |(_, s)| -s }.first(50).map { |name, s| { name: name, hours: hours.call(s) } }
    }
    text(JSON.generate(summary)).merge(structuredContent: summary)
  end
end
