# Problems: what a person reports with "Report a problem" on the site or
# `helios report` on their computer. Each report becomes an issue in the
# site's Linear team, with who sent it, a link to them in the review app, what
# they wrote, and the trace they were shown before sending: on the site, the
# page's recent requests with their Server-Timing and its recent errors; from
# the CLI, its version, OS, doctor checks, and recent sync errors. From the
# site it may carry pictures too, which go to Linear's storage. Nothing is
# kept here but a count, for the limits.
#
# It needs a LINEAR_API_KEY secret and LINEAR_TEAM, the team's key, such as
# "HEL". LINEAR_LABELS names labels to put on each issue, comma-separated.
# Without the key or team, the site offers GitHub issues instead.
module Problems
  MAX_BODY = 32 << 10
  MAX_TEXT = 4000
  # Pictures a report from the site may carry: PNG or JPEG, which is all the
  # popup sends, since it redraws each one to drop its metadata, such as where
  # a photo was taken. Each goes to Linear's storage and shows in the issue.
  MAX_IMAGES = 4
  MAX_IMAGE = 5 << 20
  IMAGE_TYPES = { "image/png" => ["png", "\x89PNG\r\n\x1a\n".b], "image/jpeg" => ["jpg", "\xFF\xD8\xFF".b] }.freeze
  # The site's body: the text, and the pictures in base64.
  MAX_SITE_BODY = MAX_BODY + MAX_IMAGES * (MAX_IMAGE * 4 / 3 + 64)
  # The trace, as the issue shows it. Both callers send far less.
  MAX_TRACE = 16 << 10
  # Reports a day: per account, and for the whole site, so many accounts can't flood Linear either.
  PER_ACCOUNT = 5
  PER_SITE = 200
  LINEAR_API = "https://api.linear.app/graphql"
  # Keys this site and Linear make, and bearer tokens, which never go to Linear.
  SECRET = /\b(?:td[a-z]_[A-Za-z0-9_-]{16,}|lin_(?:api|oauth)_[A-Za-z0-9]{16,})|(?<=Bearer )[^\s"']+/

  module_function

  def enabled? = !Helios.env("LINEAR_API_KEY").empty? && !Helios.env("LINEAR_TEAM").empty?

  # report files what user sent (JSON: description, and trace, an object) as
  # a Linear issue, and returns its identifier, such as HEL-12. via says from
  # where: "website" or "cli".
  def report(user, text, via:, base_url:)
    raise Refusal.new(503, "Reports are disabled on this site. Open an issue at https://github.com/part-avocado/helios/issues.") unless enabled?
    raise Refusal.new(403, Staff.ban_message) if user.ban
    body = (JSON.parse(text) rescue nil)
    raise Refusal.new(400, 'Send {"description": "...", "trace": {...}} as JSON.') unless body.is_a?(Hash) && body["description"].is_a?(String) && (body["trace"].nil? || body["trace"].is_a?(Hash))
    description = redact(body["description"].strip)
    raise Refusal.new(400, "Describe what happened.") if description.empty?
    raise Refusal.new(413, "Too long (max #{MAX_TEXT} characters).") if description.length > MAX_TEXT
    trace = body["trace"] && redact(JSON.pretty_generate(body["trace"]))
    raise Refusal.new(413, "Trace too large.") if trace && trace.bytesize > MAX_TRACE
    images = images(body["images"])
    now = Helios.now_ms
    limit!(user.id, now)
    who = [user.slack_name.presence, user.handle.presence && "@#{user.handle}"].compact.join(" ").presence || "account #{user.id}"
    markdown = <<~MD
      #{via == "cli" ? "CLI" : "Website"} report by [#{who.gsub(/[\[\]]/, "")}](#{base_url}/review/#/person/id:#{user.id}), account #{user.id}.

      #{fence(description, "text")}
    MD
    begin
      urls = images.each_with_index.map { |(type, bytes), i| upload("image-#{i + 1}.#{IMAGE_TYPES[type][0]}", type, bytes) }
      markdown += "\n**Images:**\n\n#{urls.each_with_index.map { |url, i| "![Image #{i + 1}](#{url})" }.join("\n\n")}\n" if urls.any?
      markdown += "\n**Trace:**\n\n#{fence(trace, "json")}\n" if trace
      { id: create_issue(description.lines.first.strip.truncate(80), markdown) }
    rescue Refusal
      unlimit!(user.id, now)
      raise
    end
  end

  # limit! counts one more report from user_id today (UTC), and refuses one
  # past either limit, in one trip. The window is the minute the day ends, so
  # the cleanup in Connect.limit drops the counts once it passes. The site's
  # count is only raised for a report within its account's limit.
  def limit!(user_id, now = Helios.now_ms)
    window = (now / Helios::DAY + 1) * 1440
    mine, site = DB.batch([
      ["INSERT INTO rate_limits (key, window, n) VALUES (?1, ?2, 1) ON CONFLICT (key, window) DO UPDATE SET n = n + 1 RETURNING n", "problem:#{user_id}", window],
      [<<~SQL, "problem:#{user_id}", window, PER_ACCOUNT]
        INSERT INTO rate_limits (key, window, n) SELECT 'problem:site', ?2, 1 WHERE (SELECT n FROM rate_limits WHERE key = ?1 AND window = ?2) <= ?3
        ON CONFLICT (key, window) DO UPDATE SET n = n + 1 RETURNING n
      SQL
    ]).map { |r| r[:rows].first&.dig(:n) }
    raise Refusal.new(429, "Daily limit of #{PER_ACCOUNT} reports reached. Try again tomorrow.", { "Retry-After" => "3600" }) if mine > PER_ACCOUNT
    raise Refusal.new(429, "Site report limit reached for today. Try tomorrow or open an issue at https://github.com/part-avocado/helios/issues.", { "Retry-After" => "3600" }) if site.nil? || site > PER_SITE
  end

  # unlimit! takes back the count limit! added for a report that didn't reach
  # Linear, so trying again after a failure doesn't use up the day's reports.
  def unlimit!(user_id, now)
    window = (now / Helios::DAY + 1) * 1440
    DB.batch(["problem:#{user_id}", "problem:site"].map { |key| ["UPDATE rate_limits SET n = n - 1 WHERE key = ?1 AND window = ?2", key, window] })
  end

  # redact takes out anything that looks like a key, should one be pasted or logged.
  def redact(text) = text.gsub(SECRET, "[removed]")

  # fence puts text in a code block Linear shows as it is, so what a person wrote can't add links or pictures to the issue.
  def fence(text, lang)
    ticks = "`" * [3, (text.scan(/`+/).map(&:length).max || 0) + 1].max
    "#{ticks}#{lang}\n#{text}\n#{ticks}"
  end

  # images reads the pictures a report carries, [{"type", "data" in base64}],
  # as [type, bytes] pairs, and refuses any that isn't the PNG or JPEG it says it is.
  def images(list)
    return [] if list.nil?
    raise Refusal.new(400, "Send images as a list.") unless list.is_a?(Array)
    raise Refusal.new(413, "Up to #{MAX_IMAGES} images.") if list.length > MAX_IMAGES
    list.map do |image|
      type = image.is_a?(Hash) && image["type"]
      bytes = image.is_a?(Hash) && image["data"].is_a?(String) && (Base64.strict_decode64(image["data"]) rescue nil)
      raise Refusal.new(415, "Images must be PNG or JPEG.") unless IMAGE_TYPES.key?(type) && bytes&.start_with?(IMAGE_TYPES[type][1])
      raise Refusal.new(413, "Image too large (max #{MAX_IMAGE >> 20} MB).") if bytes.bytesize > MAX_IMAGE
      [type, bytes]
    end
  end

  # upload puts a file in Linear's storage, and returns its address for the issue.
  def upload(name, type, bytes)
    data = linear(<<~GQL, type: type, name: name, size: bytes.bytesize)
      mutation($type: String!, $name: String!, $size: Int!) { fileUpload(contentType: $type, filename: $name, size: $size) { uploadFile { uploadUrl assetUrl headers { key value } } } }
    GQL
    file = data.dig("fileUpload", "uploadFile") or raise failed("fileUpload gave no upload address")
    headers = { "Content-Type" => type, "Cache-Control" => "public, max-age=31536000" }.merge(file["headers"].to_a.to_h { |h| [h["key"], h["value"]] })
    res = Http.request(Net::HTTP::Put, file["uploadUrl"], body: bytes, headers: headers, timeout: 20)
    raise failed("Linear's storage answered #{res.status} to an upload") unless res.ok?
    file["assetUrl"].to_s.match?(%r{\Ahttps?://[^\s()]+\z}) ? file["assetUrl"] : raise(failed("fileUpload gave an odd asset address"))
  rescue IOError, SystemCallError, Timeout::Error, OpenSSL::SSL::SSLError, SocketError => e
    raise failed("could not upload an image to Linear: #{e.message}")
  end

  def create_issue(title, description)
    team, labels = where
    data = linear(<<~GQL, input: { teamId: team, title: title, description: description, labelIds: labels })
      mutation($input: IssueCreateInput!) { issueCreate(input: $input) { success issue { identifier } } }
    GQL
    data.dig("issueCreate", "issue", "identifier") or raise failed("issueCreate did not make an issue")
  end

  # where is the Linear team's ID and the labels' IDs, looked up once for each setting.
  def where
    names = Helios.env("LINEAR_LABELS").split(",").map(&:strip).reject(&:empty?)
    setting = [Helios.env("LINEAR_TEAM"), names]
    return @where if @where_for == setting
    data = linear(<<~GQL, team: setting[0], labels: names)
      query($team: String!, $labels: [String!]) {
        teams(filter: { key: { eqIgnoreCase: $team } }) { nodes { id } }
        issueLabels(first: 100, filter: { name: { in: $labels } }) { nodes { id name team { id } } }
      }
    GQL
    team = data.dig("teams", "nodes", 0, "id") or raise failed("no team has the key #{setting[0]} (LINEAR_TEAM)")
    labels = data.dig("issueLabels", "nodes").to_a.select { |l| l["team"].nil? || l.dig("team", "id") == team }
    missing = names - labels.map { |l| l["name"] }
    Rails.logger.warn(JSON.generate(message: "Linear has no such labels for the team (LINEAR_LABELS)", labels: missing)) if missing.any?
    @where_for = setting
    @where = [team, labels.map { |l| l["id"] }.uniq]
  end

  # linear asks Linear's GraphQL API, and returns its data.
  def linear(query, variables)
    res = Http.post(Helios.env("LINEAR_API").presence || LINEAR_API, body: JSON.generate(query: query, variables: variables),
      headers: { "Authorization" => Helios.env("LINEAR_API_KEY"), "Content-Type" => "application/json" }, timeout: 10)
    data = res.json
    return data["data"] if res.ok? && data.is_a?(Hash) && data["errors"].nil? && data["data"]
    raise failed("Linear answered #{res.status}: #{Array(data.is_a?(Hash) ? data["errors"] : nil).map { |e| e["message"] }.join("; ").presence || res.body.to_s[0, 200]}")
  rescue IOError, SystemCallError, Timeout::Error, OpenSSL::SSL::SSLError, SocketError => e
    raise failed("could not reach Linear: #{e.message}")
  end

  # failed logs why a report didn't reach Linear, and is what the person is told.
  def failed(why)
    Rails.logger.error(JSON.generate(message: "a problem report did not reach Linear", error: why))
    Refusal.new(502, "Failed to send report. Try again shortly.")
  end
end
