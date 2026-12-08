# Guard adds, to every answer, the headers that stop another site from
# showing these pages in a frame, a page from loading scripts that are not
# this site's, a browser from guessing an answer's type, and a link out of the
# site from carrying the address the visitor was on. A WebSocket's answer goes
# back as it was made.
class Guard
  # What a page may load: scripts, data, and sockets from this site only, and
  # nothing from a plugin, so text that got into a page as markup can't run or
  # send what the page shows elsewhere. Styles may also be written in the page:
  # the charts and the review app's graphs set style attributes in the markup
  # they build. The typefaces come from Google Fonts.
  CONTENT_POLICY = [
    "default-src 'self'",
    "script-src 'self'",
    "style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
    "font-src 'self' https://fonts.gstatic.com",
    "img-src 'self' data:",
    "connect-src 'self'",
    "object-src 'none'",
    "base-uri 'self'",
    "frame-ancestors 'none'"
  ].join("; ")

  def initialize(app)
    @app = app
  end

  def call(env)
    status, headers, body = @app.call(env)
    return [status, headers, body] if status == 101 || status == -1 || env["rack.hijack_io"]
    # Rails rewrites Cache-Control in its own order; the controller left the header as it was written.
    headers["cache-control"] = env["helios.cache_control"] if env["helios.cache_control"]
    headers["x-frame-options"] = "DENY"
    headers["content-security-policy"] = CONTENT_POLICY
    headers["x-content-type-options"] = "nosniff"
    headers["referrer-policy"] = "strict-origin-when-cross-origin"
    headers["speculation-rules"] = '"/speculation-rules.json"' if headers["content-type"].to_s.include?("text/html")
    [status, headers, body]
  end
end
