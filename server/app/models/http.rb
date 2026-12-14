require "net/http"

# Http asks other servers: Hack Club Auth, GitHub, where profile pictures are, and Linear.
module Http
  Response = Struct.new(:status, :headers, :body) do
    def ok? = status >= 200 && status < 300

    def json
      JSON.parse(body)
    rescue JSON::ParserError, TypeError
      nil
    end
  end

  module_function

  def get(url, headers: {}, timeout: 10) = request(Net::HTTP::Get, url, headers: headers, timeout: timeout)

  # post sends a form, or body as it is.
  def post(url, form: nil, body: nil, headers: {}, timeout: 10) = request(Net::HTTP::Post, url, form: form, body: body, headers: headers, timeout: timeout)

  def request(kind, url, form: nil, body: nil, headers: {}, timeout: 10)
    uri = URI(url)
    req = kind.new(uri)
    headers.each { |k, v| req[k] = v }
    req.set_form_data(form) if form
    req.body = body if body
    res = Net::HTTP.start(uri.host, uri.port, use_ssl: uri.scheme == "https", open_timeout: timeout, read_timeout: timeout) { |h| h.request(req) }
    Response.new(res.code.to_i, res.each_header.to_h, res.body.to_s)
  end
end
