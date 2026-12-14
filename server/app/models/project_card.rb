# Project cards: one project's time and the days it was worked on, which its
# owner shares as a link (/c/{id}) or an image (/api/public/v1/cards/{id}.svg).
# A card shows only the project's name, the owner's caption, its time, and its
# days, and the handle only when the profile is public. Making a card is the
# owner's choice to share that much, so it works with a private profile too.
module ProjectCard
  ID = /\A[a-z0-9]{12}\z/
  MAX_CAPTION = 40
  # The weeks of days the card shows, the latest holding today, as on the profile.
  WEEKS = 30
  # The card's colors: the site's dusk theme (site/base.css), and its five heat steps from none to the most.
  BG, TEXT, MUTED, FAINT, ACCENT = "#0b0d1a", "#f4f1ea", "#9aa0b8", "#6c7190", "#f3a66b"
  HEAT = ["#1b1e30", "#584441", "#8b654f", "#bf855d", ACCENT].freeze
  FONT = "-apple-system,BlinkMacSystemFont,Segoe UI,Helvetica,Arial,sans-serif"

  module_function

  def mine_query(user_id) = ["SELECT id, project_key, caption FROM project_cards WHERE user_id = ?", user_id]

  # mine returns the owner's cards by project key.
  def mine(user_id) = DB.all(*mine_query(user_id)).to_h { |r| [r[:project_key], { id: r[:id], caption: r[:caption] }] }

  # save makes the owner's card for one of their projects, or changes its caption.
  # zone, the owner's time zone, decides which day each block counts on.
  def save(user, body)
    key = body["key"]
    raise Refusal.new(400, "Missing project key.") unless key.is_a?(String)
    raise Refusal.new(404, "No such project.") unless Reports.person_projects(user.id).any? { |p| p[:key] == key }
    caption = body["caption"].nil? ? nil : AccountLog.js_string(body["caption"]).strip
    raise Refusal.new(400, "Captions are up to #{MAX_CAPTION} characters.") if caption && caption.length > MAX_CAPTION
    zone = Dashboard.zone(body["zone"]).tzinfo.identifier
    DB.run(<<~SQL, SecureRandom.alphanumeric(12, chars: [*"a".."z", *"0".."9"]), user.id, key, caption, zone, Helios.now_ms)
      INSERT INTO project_cards (id, user_id, project_key, caption, zone, created_at) VALUES (?1, ?2, ?3, coalesce(?4, ''), ?5, ?6)
      ON CONFLICT (user_id, project_key) DO UPDATE SET caption = coalesce(?4, project_cards.caption), zone = ?5
    SQL
  end

  # remove deletes one of the owner's cards. Its link stops working.
  def remove(user, id)
    raise Refusal.new(404, "No such card.") if DB.run("DELETE FROM project_cards WHERE id = ? AND user_id = ?", id, user.id) == 0
  end

  # find returns a card and its owner, or refuses one that is gone, or whose owner is banned or deleted.
  def find(id)
    row = id.to_s.match?(ID) ? DB.first("SELECT id, user_id, project_key, caption, zone FROM project_cards WHERE id = ?", id) : nil
    user = row && Auth.user_by_id(row[:user_id])
    raise Refusal.new(404, "No such card.") unless user && !user.ban
    [row, user]
  end

  # facts is what a card shows: the project's name and time, the owner's caption, its engaged seconds by date in the owner's zone, and the handle when the profile is public.
  def facts(id, now)
    row, user = find(id)
    projects, blocks = DB.prefetch([*Reports.person_totals_queries(user.id), *Reports.project_blocks_queries(user.id)]) do
      [Reports.person_projects(user.id), Reports.project_blocks(user.id)]
    end
    p = projects.find { |x| x[:key] == row[:project_key] } or raise Refusal.new(404, "No such card.")
    date = Dashboard.dates(Dashboard.zone(row[:zone]))
    days = Hash.new(0)
    (blocks.find { |x| x[:key] == row[:project_key] }&.dig(:blocks) || []).each { |b| days[date.(b[0])] += b[2] }
    { name: p[:name], caption: row[:caption], engaged_seconds: p[:engaged_seconds], days: days, today: Date.iso8601(date.(now)),
      handle: user.profile_public ? user.handle : nil }
  end

  # title names a card's page, or is nil for no card.
  def title(id)
    "#{facts(id, Helios.now_ms)[:name]} · helios"
  rescue Refusal
    nil
  end

  # clip shortens text to about units narrow letters, a wide one such as a kanji counting as two.
  def clip(text, units)
    used = 0
    out = text.each_char.take_while { |c| (used += c.ord >= 0x2E80 ? 2 : 1) <= units }.join
    out.length < text.length ? out.rstrip + "…" : out
  end

  # svg answers GET /api/public/v1/cards/{id}.svg: the card as an image, which
  # GitHub shows in a README as it shows the profile badge.
  def svg(id, now = Helios.now_ms)
    f = facts(id, now)
    first = f[:today] - f[:today].wday - 7 * (WEEKS - 1)
    shown = (first..f[:today]).map { |d| f[:days][d.iso8601] }
    max = shown.max.to_f
    cells = shown.each_with_index.map do |s, i|
      level = s > 0 ? [(s * 4 / max).ceil, 4].min : 0
      %(<rect x="#{20 + i / 7 * 14}" y="#{74 + i % 7 * 14}" width="11" height="11" rx="2" fill="#{HEAT[level]}"/>)
    end
    active = f[:days].count { |_, s| s > 0 }
    e = ->(s) { Profile.escape_xml(s) }
    name, time, days = e.(clip(f[:name], 26)), e.(AccountLog.dur(f[:engaged_seconds])), "#{active} #{active == 1 ? "day" : "days"}"
    w = 40 + WEEKS * 14 - 3
    <<~SVG.chomp
      <svg xmlns="http://www.w3.org/2000/svg" width="#{w}" height="200" viewBox="0 0 #{w} 200" role="img" aria-label="#{name}: #{time}, #{days}"><title>#{name}: #{time}, #{days}</title>
      <rect width="#{w}" height="200" rx="12" fill="#{BG}"/>
      <g font-family="#{FONT}">
      <text x="20" y="36" font-size="17" font-weight="600" fill="#{TEXT}">#{name}</text>
      #{f[:caption].empty? ? "" : %(<text x="20" y="57" font-size="13" fill="#{MUTED}">#{e.(clip(f[:caption], 42))}</text>)}
      <text x="#{w - 20}" y="38" font-size="22" font-weight="700" fill="#{ACCENT}" text-anchor="end">#{time}</text>
      <text x="#{w - 20}" y="57" font-size="12" fill="#{MUTED}" text-anchor="end">#{days}</text>
      #{cells.join}
      <circle cx="24" cy="184" r="4" fill="#{ACCENT}"/><text x="33" y="188" font-size="11" fill="#{FAINT}">helios</text>
      #{f[:handle] ? %(<text x="#{w - 20}" y="188" font-size="11" fill="#{FAINT}" text-anchor="end">@#{e.(f[:handle])}</text>) : ""}
      </g>
      </svg>
    SVG
  end
end
