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
  # Worker, by kind ("d1" or "r2"): how many, their milliseconds, and for d1
  # how many of those D1 itself took (in).
  def tally
    outer = Thread.current[:bridge_tally]
    Thread.current[:bridge_tally] = calls = Hash.new { |h, k| h[k] = { n: 0, ms: 0, in: 0 } }
    [yield, calls]
  ensure
    Thread.current[:bridge_tally] = outer
  end

  # background runs job in a thread of its own, as part of the calling
  # request: its calls count toward the request's tally, and its connection
  # closes with it. wait returns its value, or raises what it raised.
  def background(&job)
    tally = Thread.current[:bridge_tally]
    Thread.new do
      Thread.current.report_on_exception = false
      Thread.current[:bridge_tally] = tally
      job.call
    ensure
      close_connections
    end
  end

  def wait(thread) = ActiveSupport::Dependencies.interlock.permit_concurrent_loads { thread.value }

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
    res = begin
      connection(uri).request(req)
    rescue
      close_connections
      raise
    end
    raise "bridge #{path}: #{res.code} #{res.body.to_s[0, 300]}" unless res.code.to_i == 200 || (res.code.to_i == 404 && path.start_with?("/internal/r2/get"))
    return nil if res.code.to_i == 404
    raw ? res.body.to_s.b : JSON.parse(res.body)
  ensure
    if (calls = Thread.current[:bridge_tally])
      c = calls[path.start_with?("/internal/d1") ? "d1" : "r2"]
      c[:n] += 1
      c[:ms] += Process.clock_gettime(Process::CLOCK_MONOTONIC, :millisecond) - started
      c[:in] += res["x-helios-d1-ms"].to_i if res
    end
  end

  # connection is this thread's open connection to the Worker, opened on first
  # use and kept: on Cloudflare a new one per call cost more than the call.
  # Net::HTTP opens it again if the Worker closed it while it sat idle.
  def connection(uri)
    h = Thread.current[:bridge_http]
    return h if h&.started? && h.address == uri.host && h.port == uri.port
    close_connections
    h = Net::HTTP.new(uri.host, uri.port)
    h.use_ssl = uri.scheme == "https"
    h.open_timeout, h.read_timeout, h.keep_alive_timeout = 10, 60, 30
    Thread.current[:bridge_http] = h.tap(&:start)
  end

  # close_connections closes this thread's connection to the Worker, as one
  # that failed or whose thread ends must be.
  def close_connections
    h = Thread.current[:bridge_http]
    Thread.current[:bridge_http] = nil
    h.finish if h&.started?
  rescue IOError
    nil
  end
end
