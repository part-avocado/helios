# `helios login` connects a computer without anyone copying its sync key.
# The CLI asks for a login (POST /api/v1/login) and shows its person a short
# code. Signed in on the site, they type the code at /connect, check the
# computer's ID, and allow it. The CLI, polling GET /api/v1/login/{code} with
# a secret code of its own, then gets a sync key of its own, once.
module Connect
  LIFETIME = 10 * 60_000
  # Letters for the typed code: no vowels, so it spells nothing, and none that look alike.
  LETTERS = "BCDFGHJKLMNPQRSTVWXZ23456789"
  # Logins started per address, and wrong codes per person, in a minute.
  LIMIT = 10

  module_function

  def typed(s) = s.to_s.upcase.gsub(/[^A-Z0-9]/, "")

  # limit counts one more for key in the current minute, and says whether it is within LIMIT.
  def limit(key)
    window = Helios.now_ms / 60_000
    DB.run("DELETE FROM rate_limits WHERE window < ?", window)
    DB.first("INSERT INTO rate_limits (key, window, n) VALUES (?, ?, 1) ON CONFLICT (key, window) DO UPDATE SET n = n + 1 RETURNING n", key, window)[:n] <= LIMIT
  end

  # start answers POST /api/v1/login from the CLI, which names its computer.
  def start(request, text, ip, place)
    raise Refusal.new(429, "Too many logins from this address. Wait a minute, then run `helios login` again.", { "Retry-After" => "60" }) unless limit("ip:#{ip}")
    body = begin
      JSON.parse(text.empty? ? "{}" : text)
    rescue JSON::ParserError
      raise Refusal.new(400, 'Send {"computer": "td-..."} as JSON.')
    end
    computer = body.is_a?(Hash) && body["computer"].is_a?(String) && body["computer"].match?(/\Atd-[0-9a-f]{12}\z/) ? body["computer"] : ""
    raise Refusal.new(400, "Send the computer’s td- ID.") if computer.empty?
    code = "tdl_" + Helios.random_token(24)
    short = SecureRandom.random_bytes(8).bytes.map { |b| LETTERS[b % LETTERS.length] }.join
    now = Helios.now_ms
    DB.batch([
      ["DELETE FROM cli_logins WHERE expires_at < ? AND allowed_at IS NULL", now - 86_400_000],
      ["INSERT INTO cli_logins (hash, user_code_hash, computer_id, created_at, expires_at, place) VALUES (?, ?, ?, ?, ?, ?)", Auth.key_hash(code), Auth.key_hash(short), computer, now, now + LIFETIME, place.presence&.slice(0, 200)]
    ])
    { code: code, user_code: "#{short[0, 4]}-#{short[4..]}", url: "#{request.base_url}/connect", expires_in: LIFETIME / 1000, interval: 2 }
  end

  # poll answers GET /api/v1/login/{code}: pending, denied, or the key, once.
  def poll(code)
    gone = Refusal.new(410, "This login expired or was already used. Run `helios login` again.")
    raise gone unless code.match?(/\Atdl_[A-Za-z0-9_-]+\z/)
    hash = Auth.key_hash(code)
    row = DB.first("SELECT user_id, computer_id, expires_at, allowed_at, denied_at, collected_at FROM cli_logins WHERE hash = ?", hash)
    raise gone if row.nil? || row[:collected_at] || Helios.now_ms > row[:expires_at]
    return { status: "denied" } if row[:denied_at]
    return { status: "pending" } if row[:allowed_at].nil? || row[:user_id].nil?
    raise gone if DB.run("UPDATE cli_logins SET collected_at = ? WHERE hash = ? AND collected_at IS NULL", Helios.now_ms, hash) == 0
    user = Auth.user_by_id(row[:user_id]) or raise gone
    raise Refusal.new(403, "This account is banned, so you can’t connect computers to it.") if user.ban
    begin
      made = Auth.create_sync_key(user, row[:computer_id], true)
      { status: "done", key: made[:key], name: user.name, handle: user.handle }
    rescue
      DB.run("UPDATE cli_logins SET collected_at = NULL WHERE hash = ?", hash)
      raise
    end
  end

  # page answers GET and POST /connect as [kind, value], as SignIn.authorize does.
  def page(request)
    user = Auth.session_user(request)
    return [:redirect, "/login?next=#{CGI.escape("/connect")}"] unless user
    return [:page, [403, "Account banned", "<p class=\"muted\">A banned account can’t connect computers.</p>"]] if user.ban
    return [:page, code_page(200, "")] if request.get?
    Auth.same_origin(request)
    form = URI.decode_www_form(request.raw_post.to_s).to_h
    short = typed(form["user_code"])
    row = short.length == 8 ? DB.first("SELECT hash, computer_id, created_at, expires_at, allowed_at, denied_at, place FROM cli_logins WHERE user_code_hash = ?", Auth.key_hash(short)) : nil
    if row.nil? || Helios.now_ms > row[:expires_at] || row[:allowed_at] || row[:denied_at]
      return [:page, code_page(429, "Too many wrong codes. Try again in a minute.")] unless limit("user:#{user.id}")
      return [:page, code_page(400, "That code is wrong or expired. Check your terminal, or run `helios login` again. Codes last 10 minutes.")]
    end
    case form["decision"]
    when "deny"
      DB.run("UPDATE cli_logins SET denied_at = ? WHERE hash = ? AND allowed_at IS NULL", Helios.now_ms, row[:hash])
      [:page, [200, "Not connected", "<p class=\"muted\">You cancelled. The computer isn’t connected.</p>"]]
    when "allow"
      allowed = DB.run("UPDATE cli_logins SET user_id = ?, allowed_at = ? WHERE hash = ? AND allowed_at IS NULL AND denied_at IS NULL", user.id, Helios.now_ms, row[:hash])
      return [:page, code_page(400, "That code was already used. Run `helios login` again.")] if allowed == 0
      [:page, [200, "Computer connected!", "<p class=\"muted\">Computer <b class=\"site\">#{SignIn.esc(row[:computer_id])}</b> is connected. You can go back to your terminal.</p>\n\t\t<a class=\"btn primary\" href=\"/dashboard.html\">Open dashboard</a>"]]
    else
      [:page, allow_page(short, row[:computer_id], row[:created_at], row[:place], user.name.to_s.empty? ? user.slack_id : user.name)]
    end
  end

  def code_page(status, error)
    err = error.empty? ? "" : "<p class=\"msg bad\" role=\"alert\">#{SignIn.esc(error).gsub(/`([^`]+)`/, '<code>\1</code>')}</p>"
    [status, "Connect a computer", <<~HTML.chomp]

      \t\t<p class="muted">Enter the code from <code>helios login</code>.</p>
      \t\t#{err}
      \t\t<form method="post" action="/connect">
      \t\t\t<input name="user_code" aria-label="Terminal code" autocomplete="off" autocapitalize="characters" spellcheck="false" placeholder="XXXX-XXXX" maxlength="12" required autofocus>
      \t\t\t<button class="btn primary">Continue</button>
      \t\t</form>
      \t\t<p class="fine muted">Only enter a code from your own terminal. Entering someone else’s code gives them access to your account.</p>
    HTML
  end

  def allow_page(short, computer, asked, place, who)
    minutes = (Helios.now_ms - asked) / 60_000
    whenever = minutes < 1 ? "just now" : "#{minutes} minute#{minutes == 1 ? "" : "s"} ago"
    from = place ? ", from near <b>#{SignIn.esc(place)}</b>" : ""
    [200, "Connect this computer?", <<~HTML.chomp]

      \t\t<p class="muted">Computer <b class="site">#{SignIn.esc(computer)}</b> asked to connect to your account #{whenever}#{from}. Check that <code>helios login</code> shows the same ID and that you just ran it. If not, cancel.</p>
      \t\t<ul class="grants">
      \t\t\t<li>Gets a sync key to send records as you</li>
      \t\t\t<li>Disconnect it any time: revoke its key under Settings, then Setup</li>
      \t\t</ul>
      \t\t<form method="post" action="/connect">
      \t\t\t<input type="hidden" name="user_code" value="#{SignIn.esc(short)}">
      \t\t\t<button class="btn primary" name="decision" value="allow">Connect</button>
      \t\t\t<button class="btn" name="decision" value="deny">Cancel</button>
      \t\t</form>
      \t\t<p class="fine muted">Signed in as <b>#{SignIn.esc(who)}</b>.</p>
    HTML
  end
end
