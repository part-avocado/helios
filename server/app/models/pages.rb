# Pages serves a page of the site. It marks every page as served here, with
# data-web, which `helios dashboard` does not, so the nav offers a visitor
# who is not signed in a way to sign in rather than this computer's
# dashboard. For a signed-in visitor it marks the page, so it shows their
# account menu from the first paint, whether the site takes problem reports
# (data-problems, see Problems), and the theme experiment they picked
# in Settings, as data-look, which site/theme.js loads. The Worker did this
# with HTMLRewriter; the markers it fills are simple, empty elements, so the
# page is edited as text and is otherwise sent as it is in ../site.
module Pages
  module_function

  # serve returns [status, headers, body] for path, as the files answer it,
  # with the page marked for user. Anything but a page is passed on as it is.
  def serve(path, user)
    status, headers, body = SiteFiles.fetch(path)
    return [status, headers, body] unless headers["content-type"].to_s.include?("text/html")
    html = body.join.force_encoding(Encoding::UTF_8)
    headers = headers.except("etag")
    unless user
      return [status, headers, [mark(html, ["data-web"])]]
    end
    attrs = ["data-web", "data-hosted"]
    attrs << "data-staff" unless user.level.nil?
    attrs << "data-problems" if Problems.enabled?
    html = mark(html, attrs)
    html = html.sub(/<html\b([^>]*)>/) { "<html#{set_attr($1, "data-look", user.look)}>" } if Profile::LOOKS.include?(user.look) && !user.look.empty?
    name = user.handle.to_s.empty? ? user.shown_name.to_s.presence || "Account" : "@#{user.handle}"
    initial = (user.handle.to_s.empty? ? user.shown_name.to_s : user.handle).each_char.find { |c| c.match?(/[\p{L}\p{N}]/) } || "?"
    picture = Avatar.path(user)
    %w[account-name account-name-full side-name].each { |id| html = fill(html, id, SignIn.esc(name)) }
    %w[account-initial side-initial].each { |id| html = fill(html, id, SignIn.esc(initial) + (picture ? %(<img src="#{picture}" alt="" decoding="async">) : "")) }
    html = html.gsub(/<a\b([^>]*\bdata-own-profile\b[^>]*)>/) { "<a#{set_attr($1, "href", "/@#{user.handle}")}>" } unless user.handle.to_s.empty?
    [status, headers.merge("cache-control" => "private, no-store"), [html]]
  end

  def mark(html, attrs)
    html.sub(/<html\b([^>]*)>/) { "<html#{attrs.reduce($1) { |a, name| set_attr(a, name, "") }}>" }
  end

  # set_attr sets one attribute in the attribute text of a start tag.
  def set_attr(attrs, name, value)
    text = value.empty? ? name : %(#{name}="#{SignIn.esc(value)}")
    attrs.match?(/(?<=\s)#{name}(?:="[^"]*")?(?=[\s>\/]|\z)/) ? attrs.sub(/(?<=\s)#{name}(?:="[^"]*")?(?=[\s>\/]|\z)/, text) : "#{attrs} #{text}"
  end

  # fill sets the content of the element with this id.
  def fill(html, id, content)
    html.gsub(/<(\w+)(\s[^>]*\bid="#{id}"[^>]*)>.*?<\/\1>/m) { "<#{$1}#{$2}>#{content}</#{$1}>" }
  end
end
