require "digest"

# SiteFiles serves the files in ../site, as Cloudflare serves a Worker's
# static assets: /dashboard is dashboard.html, /review/ is review/index.html,
# and a page asked for by its file name is sent to its tidy address. The
# addresses that need the app (WORKER_FIRST) go to it first, and it reads
# the files it serves from here with SiteFiles.fetch.
class SiteFiles
  WORKER_FIRST = [
    %r{\A/api/}, %r{\A/auth/}, %r{\A/review/}, %r{\A/@},
    *%w[/logout /authorize /connect /login /login.html /dashboard /dashboard.html /projects /projects.html
      /settings /settings.html /review /people /person / /index.html /docs /docs.html /speculation-rules.json]
  ].freeze

  # Files in ../site that are not part of the website.
  IGNORED = %w[site.go .assetsignore].freeze

  TYPES = {
    ".html" => "text/html; charset=utf-8", ".css" => "text/css; charset=utf-8", ".js" => "text/javascript; charset=utf-8",
    ".json" => "application/json", ".svg" => "image/svg+xml", ".png" => "image/png", ".txt" => "text/plain; charset=utf-8"
  }.freeze

  def initialize(app)
    @app = app
  end

  def call(env)
    path = env["PATH_INFO"].to_s
    if %w[GET HEAD].include?(env["REQUEST_METHOD"]) && !self.class.worker_first?(path)
      res = self.class.fetch(path)
      return res unless res[0] == 404
    end
    @app.call(env)
  end

  def self.worker_first?(path)
    WORKER_FIRST.any? { |p| p.is_a?(Regexp) ? p.match?(path) : p == path }
  end

  # fetch answers a path from the files alone: the file, a redirect to its
  # tidy address, or 404 with nothing.
  def self.fetch(path)
    path = Rack::Utils.unescape_path(path)
    return not_found if path.include?("\0") || path.split("/").include?("..")
    if path.end_with?("/")
      return file(path + "index.html") if file?(path + "index.html")
      return redirect(path.chomp("/")) if path != "/" && file?(path.chomp("/") + ".html")
    elsif path.end_with?("/index.html") || path == "/index.html"
      return redirect(path.delete_suffix("index.html")) if file?(path)
    elsif path.end_with?("/index")
      return redirect(path.delete_suffix("index")) if file?(path + ".html")
    elsif path.end_with?(".html")
      return redirect(path.delete_suffix(".html")) if file?(path)
    else
      return file(path) if file?(path)
      return file(path + ".html") if file?(path + ".html")
      return redirect(path + "/") if file?(path + "/index.html")
    end
    not_found
  end

  def self.root = Rails.application.config.site_root

  def self.file?(path)
    return false if IGNORED.include?(File.basename(path))
    full = root.join(path.delete_prefix("/"))
    full.file? && full.realpath.to_s.start_with?(root.realpath.to_s)
  rescue Errno::ENOENT
    false
  end

  def self.file(path)
    data = root.join(path.delete_prefix("/")).binread
    type = TYPES[File.extname(path)] || "application/octet-stream"
    [200, { "content-type" => type, "etag" => %("#{Digest::SHA256.hexdigest(data)[0, 32]}"), "cache-control" => "public, max-age=0, must-revalidate" }, [data]]
  end

  def self.redirect(to)
    [307, { "location" => to, "cache-control" => "no-store" }, []]
  end

  def self.not_found = [404, { "content-type" => "text/plain; charset=utf-8" }, []]
end
