require "net/http"

# Bridge is how the site reaches Cloudflare's D1 and R2 when it runs in a
# Cloudflare container behind the Worker in ../worker: the Worker holds the
# bindings, and runs what the site sends to D1_BRIDGE_URL, with the secret
# they share, BRIDGE_SECRET. The Worker also sends that secret with every
# request it passes on, so the site trusts what the Worker adds to them,
# such as where a visitor is.
module Bridge
  module_function

  def enabled? = !ENV["D1_BRIDGE_URL"].to_s.empty? && !secret.empty?

  def secret = ENV["BRIDGE_SECRET"].to_s

  # from_worker? says whether a request came through the Worker.
  def from_worker?(request) = !secret.empty? && ActiveSupport::SecurityUtils.secure_compare(request.headers["X-Helios-Bridge"].to_s, secret)

  # tally runs the block and returns its value with the calls it made to the
  # Worker, by kind ("d1" or "r2"): how many, and their milliseconds.
  def tally
    outer = Thread.current[:bridge_tally]
    Thread.current[:bridge_tally] = calls = Hash.new { |h, k| h[k] = { n: 0, ms: 0 } }
    [yield, calls]
  ensure
    Thread.current[:bridge_tally] = outer
  end

  # call posts JSON to the Worker and returns its JSON answer.
  def call(path, body, raw: false)
    started = Process.clock_gettime(Process::CLOCK_MONOTONIC, :millisecond)
    uri = URI(ENV.fetch("D1_BRIDGE_URL").sub(%r{/+\z}, "") + path)
    req = Net::HTTP::Post.new(uri)
    req["X-Helios-Bridge"] = secret
    if raw
      req["Content-Type"] = "application/octet-stream"
      req.body = body
    else
      req["Content-Type"] = "application/json"
      req.body = JSON.generate(body)
    end
    res = Net::HTTP.start(uri.host, uri.port, use_ssl: uri.scheme == "https", open_timeout: 10, read_timeout: 60) { |h| h.request(req) }
    raise "bridge #{path}: #{res.code} #{res.body.to_s[0, 300]}" unless res.code.to_i == 200 || (res.code.to_i == 404 && path.start_with?("/internal/r2/get"))
    return nil if res.code.to_i == 404
    raw ? res.body.to_s.b : JSON.parse(res.body)
  ensure
    if (calls = Thread.current[:bridge_tally])
      c = calls[path.start_with?("/internal/d1") ? "d1" : "r2"]
      c[:n] += 1
      c[:ms] += Process.clock_gettime(Process::CLOCK_MONOTONIC, :millisecond) - started
    end
  end
end
