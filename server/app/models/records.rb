# Per-prompt records: what every harness sends, through `helios hook <tool>`,
# for each prompt and turn end as it happens. The account's Hub keeps them
# and the site works out the hours from them, crediting only time it saw
# arrive. Reading back: day totals from prompt_days.
module Records
  module_function

  # computer_of is the computer a batch comes from, as the client names it in a header.
  def computer_of(request) = request.headers["X-Helios-Computer"].to_s[/\Atd-[0-9a-f]{12}\z|\Acloud\z/] || "cloud"

  # relay hands a batch of records to the account's hub and returns how many
  # were new, and how many it refused as dated in the future. A batch from
  # `helios sync -force` (X-Helios-Force: 1) replaces the records the hub
  # already has, and replaced says how many it did. locked says how many it
  # kept as they were, dated before the account's latest submission.
  def relay(user, request, body)
    header = request.headers["X-Helios-UTC-Offset"]
    n = header.nil? || header == "" ? nil : Helios.js_number(header)
    offset = n.nil? || (n.is_a?(Float) && n.nan?) ? nil : Timeline.js_round(n).clamp(-720, 840)
    sent_at = Helios.parse_time(request.headers["X-Helios-Sent-At"].to_s)
    reading = sent_at.nil? ? nil : (Helios.now_ms - sent_at).to_f
    res = Hub.for(user.id).add(computer_of(request), offset, body.split("\n"), reading, about(request), force: request.headers["X-Helios-Force"] == "1")
    raise Refusal.new(429, res[:limited][:message], { "Retry-After" => res[:limited][:retry_after].to_s }) if res[:limited]
    res.slice(:stored, :future, :replaced, :locked)
  end

  # about is what a batch says of the computer it comes from: the helios
  # version every batch names, and, from `helios sync`, the
  # details X-Helios-Device carries. Only these known fields are kept, each
  # short, so nothing else a client adds is stored.
  def about(request)
    out = {}
    version = request.headers["X-Helios-Version"].to_s
    out["version"] = version if version.match?(/\A(v\d{1,4}\.\d{1,4}\.\d{1,4}[\w.+-]{0,20}|dev)\z/)
    device = Rack::Utils.parse_query(request.headers["X-Helios-Device"].to_s[0, 1024])
    %w[os os_version arch cpu].each do |k|
      v = device[k]
      out[k] = v.gsub(/[^\x20-\x7e]/, "").squeeze(" ").strip[0, 80] if v.is_a?(String) && !v.strip.empty?
    end
    { "cores" => 1024, "memory_gb" => 65_536 }.each do |k, most|
      n = device[k].to_s[/\A\d{1,6}\z/]&.to_i
      out[k] = n if n && n.between?(1, most)
    end
    out
  end

  # prompt_days returns a person's day totals from their records, oldest first.
  def prompt_days(user_id, since = "")
    DB.all("SELECT day, witnessed_seconds, unwitnessed_seconds, prompts, tokens_in, tokens_out, projects FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day >= ? ORDER BY day", user_id, since)
      .map { |r| r.merge(projects: JSON.parse(r[:projects])) }
  end
end
