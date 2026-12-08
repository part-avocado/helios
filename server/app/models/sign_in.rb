# "Sign in with helios": another site sends a person to /authorize with
# where to send them back. They see what the site will read and choose Allow,
# and the site gets a code that it trades once, at POST /api/public/v1/token,
# for a read key of theirs. Also the pages of their own that sign-in, /connect,
# and connectors show.
module SignIn
  CODE_LIFETIME = 5 * 60_000

  # A request to sign in, as the site sent it.
  Ask = Struct.new(:redirect, :redirect_uri, :state, :name, :challenge, keyword_init: true)

  module_function

  def esc(s) = s.to_s.gsub(/[&<>"']/) { |c| "&##{c.ord};" }

  # read_ask checks what a site sent, and raises a Refusal the person sees for anything that can't be sent back.
  def read_ask(params)
    redirect_uri = params["redirect_uri"].to_s
    redirect = begin
      u = URI.parse(redirect_uri)
      raise URI::InvalidURIError unless u.scheme && u.host
      u
    rescue URI::Error
      raise Refusal.new(400, "The site that sent you here didn’t say where to send you back, so you can’t sign in to it with helios.")
    end
    local = %w[localhost 127.0.0.1 [::1] ::1].include?(redirect.host)
    unless (redirect.scheme == "https" || (redirect.scheme == "http" && local)) && redirect.userinfo.nil? && redirect.fragment.nil? && redirect_uri.length <= 2000
      raise Refusal.new(400, "The site that sent you here gave a return address helios can’t use. It must use https.")
    end
    challenge = params["code_challenge"].to_s
    if !challenge.empty? && (!challenge.match?(/\A[A-Za-z0-9_-]{43}\z/) || (params["code_challenge_method"] || "S256") != "S256")
      raise Refusal.new(400, "The site that sent you here sent a code_challenge helios can’t check. It must be S256.")
    end
    state = params["state"].to_s
    raise Refusal.new(400, "The site that sent you here sent a state longer than 500 characters.") if state.length > 500
    host = redirect.port == redirect.default_port ? redirect.host : "#{redirect.host}:#{redirect.port}"
    name = params["name"].to_s.gsub(/\s+/, " ").strip[0, 60]
    Ask.new(redirect: redirect, redirect_uri: redirect_uri, state: state, name: name.empty? ? host : name, challenge: challenge)
  end

  def origin(uri) = "#{uri.scheme}://#{uri.host}#{uri.port == uri.default_port ? "" : ":#{uri.port}"}"
  def host(uri) = "#{uri.host}#{uri.port == uri.default_port ? "" : ":#{uri.port}"}"

  # back is where the person goes back to the site, with what it asked to get back.
  def back(ask, add)
    to = ask.redirect.dup
    query = URI.decode_www_form(to.query.to_s).to_h
    add.each { |k, v| query[k] = v }
    query["state"] = ask.state unless ask.state.empty?
    to.query = URI.encode_www_form(query)
    to.to_s
  end

  # authorize answers GET and POST /authorize, as [kind, value]: [:page, [status, title, body]] or [:redirect, to].
  def authorize(request)
    params = request.query_parameters
    if request.post?
      Auth.same_origin(request)
      params = URI.decode_www_form(request.raw_post.to_s).to_h
    end
    ask = begin
      read_ask(params)
    rescue Refusal => e
      return [:page, [e.status, "Can’t sign in", "<p class=\"muted\">#{esc(e.message)}</p>"]]
    end
    user = Auth.session_user(request)
    unless user
      again = URI.encode_www_form(params.reject { |k, _| k == "decision" })
      return [:redirect, "/login?next=#{CGI.escape("/authorize?#{again}").gsub("+", "%20")}"]
    end
    if user.ban
      return [:page, [403, "Account banned", "<p class=\"muted\">A banned account can’t sign in to other sites.</p>\n\t\t\t<a class=\"btn\" href=\"#{esc(back(ask, "error" => "access_denied"))}\">Back to #{esc(host(ask.redirect))}</a>"]]
    end
    return [:page, allow_page(ask, user)] if request.get?
    return [:redirect, back(ask, "error" => "access_denied")] if params["decision"] != "allow"
    code = "tdc_" + Helios.random_token(24)
    now = Helios.now_ms
    DB.batch([
      ["DELETE FROM sign_in_codes WHERE expires_at < ?", now - 86_400_000],
      ["INSERT INTO sign_in_codes (hash, user_id, site, name, redirect_uri, challenge, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
        Auth.key_hash(code), user.id, origin(ask.redirect), ask.name, ask.redirect_uri, ask.challenge, now, now + CODE_LIFETIME]
    ])
    [:redirect, back(ask, "code" => code)]
  end

  def allow_page(ask, user)
    hidden = { "redirect_uri" => ask.redirect_uri, "state" => ask.state, "name" => ask.name, "code_challenge" => ask.challenge }.map { |k, v| "<input type=\"hidden\" name=\"#{k}\" value=\"#{esc(v)}\">" }.join
    [200, "Sign in to #{ask.name}", <<~HTML.chomp]

      \t\t<p class="muted"><b class="site">#{esc(origin(ask.redirect))}</b> wants to read your helios stats.</p>
      \t\t<ul class="grants">
      \t\t\t<li>Your name and Slack ID</li>
      \t\t\t<li>Your projects, repositories, and hours</li>
      \t\t\t<li>Your hours per day</li>
      \t\t</ul>
      \t\t<p class="fine muted">It can’t change anything and never sees your folders. Revoke it any time under Settings, then API.</p>
      \t\t<form method="post" action="/authorize">#{hidden}
      \t\t\t<button class="btn primary" name="decision" value="allow">Allow</button>
      \t\t\t<button class="btn" name="decision" value="deny">Cancel</button>
      \t\t</form>
      \t\t<p class="fine muted">Signed in as <b>#{esc(user.name.to_s.empty? ? user.slack_id : user.name)}</b>.</p>
    HTML
  end

  # page is a page of its own, with the look of the sign-in page.
  def page(title, body)
    <<~HTML.chomp
      <!doctype html>
      <html lang="en">
      <head>
      \t<meta charset="utf-8">
      \t<meta name="viewport" content="width=device-width, initial-scale=1">
      \t<title>#{esc(title)} - helios</title>
      \t<link rel="icon" href="/favicon.svg">
      \t<link rel="preconnect" href="https://fonts.googleapis.com">
      \t<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
      \t<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Spline+Sans:wght@400;500;600;700&family=Spline+Sans+Mono:wght@400;500&display=swap">
      \t<link rel="stylesheet" href="/base.css">
      \t<link rel="stylesheet" href="/style.css">
      \t<script src="/theme.js"></script>
      </head>
      <body>
      <main class="signin">
      \t<div>
      \t\t<div class="card authorize">
      \t\t\t<img class="logo" src="/logo.png" alt="">
      \t\t\t<h1>#{esc(title)}</h1>
      \t\t\t#{body}
      \t\t</div>
      \t\t<p class="back">with <a href="/">helios</a></p>
      \t</div>
      </main>
      </body>
      </html>
    HTML
  end

  # form_body reads a request body that is JSON or a form.
  def form_body(text)
    text.lstrip.start_with?("{") ? (JSON.parse(text) || {}) : URI.decode_www_form(text).to_h
  end

  # trade_code answers POST /api/public/v1/token: a code from /authorize becomes a new read key, once.
  def trade_code(text)
    body = begin
      form_body(text)
    rescue JSON::ParserError, ArgumentError
      raise Refusal.new(400, "Send code and redirect_uri as JSON or as a form.")
    end
    code = body["code"].to_s
    bad = Refusal.new(400, "That code is not valid. It may have expired or been used already. Send the person to /authorize again.")
    raise bad unless code.match?(/\Atdc_[A-Za-z0-9_-]+\z/)
    hash = Auth.key_hash(code)
    row = DB.first("SELECT user_id, site, name, redirect_uri, challenge, expires_at, used_at, key_id FROM sign_in_codes WHERE hash = ?", hash) or raise bad
    if row[:used_at]
      DB.run("DELETE FROM user_keys WHERE id = ?", row[:key_id]) if row[:key_id]
      raise bad
    end
    raise bad if Helios.now_ms > row[:expires_at]
    raise Refusal.new(400, "redirect_uri doesn’t match the one this code was made for.") if body["redirect_uri"].to_s != row[:redirect_uri]
    if row[:challenge] != "" && Helios.b64url(Helios.sha256(body["code_verifier"].to_s)) != row[:challenge]
      raise Refusal.new(400, "code_verifier does not match the code_challenge.")
    end
    raise bad if DB.run("UPDATE sign_in_codes SET used_at = ? WHERE hash = ? AND used_at IS NULL", Helios.now_ms, hash) == 0
    user = Auth.user_by_id(row[:user_id]) or raise bad
    raise Refusal.new(403, "This account is banned, so it can’t sign in to other sites.") if user.ban
    made = PublicApi.create_key(user, { "name" => row[:name] }, row[:site])
    DB.run("UPDATE sign_in_codes SET key_id = ? WHERE hash = ?", made[:id], hash)
    { key: made[:key], token_type: "Bearer", name: user.name, slack_id: user.slack_id }
  end
end
