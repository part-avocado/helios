# Per-prompt records: what every harness sends, through `helios hook <tool>`,
# for each prompt and turn end as it happens. The account's Hub keeps them
# and the site works out the hours from them, crediting only time it saw
# arrive. Reading back: day totals from prompt_days.
module Records
  module_function

  # computer_of is the computer a batch comes from, as the client names it in a header.
  def computer_of(request) = request.headers["X-Helios-Computer"].to_s[/\Atd-[0-9a-f]{12}\z|\Acloud\z/] || "cloud"

  # relay hands a batch of records to the account's hub and returns how many
  # were new, and how many it refused as dated in the future.
  def relay(user, request, body)
    header = request.headers["X-Helios-UTC-Offset"]
    n = header.nil? || header == "" ? nil : Helios.js_number(header)
    offset = n.nil? || (n.is_a?(Float) && n.nan?) ? nil : Timeline.js_round(n).clamp(-720, 840)
    sent_at = Helios.parse_time(request.headers["X-Helios-Sent-At"].to_s)
    reading = sent_at.nil? ? nil : (Helios.now_ms - sent_at).to_f
    res = Hub.for(user.id).add(computer_of(request), offset, body.split("\n"), reading)
    raise Refusal.new(429, res[:limited][:message], { "Retry-After" => res[:limited][:retry_after].to_s }) if res[:limited]
    { stored: res[:stored], future: res[:future] }
  end

  # prompt_days returns a person's day totals from their records, oldest first.
  def prompt_days(user_id, since = "")
    DB.all("SELECT day, witnessed_seconds, unwitnessed_seconds, prompts, tokens_in, tokens_out, projects FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day >= ? ORDER BY day", user_id, since)
      .map { |r| r.merge(projects: JSON.parse(r[:projects])) }
  end
end
