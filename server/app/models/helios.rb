require "base64"
require "digest"
require "openssl"
require "securerandom"
require "zlib"

# Small helpers shared by the rest: the settings, time as Unix milliseconds,
# and the encodings the site uses.
module Helios
  DAY = 86_400_000

  # The settings, from the environment, as the Worker had them in
  # wrangler.jsonc. Each is read when it is needed, so a test can change it.
  DEFAULTS = {
    "HCA_URL" => "https://auth.hackclub.com",
    "GITHUB_API" => "https://api.github.com",
    "AVATAR_LOOKUP" => "https://cachet.dunkirk.sh",
    "MIN_VERSION" => "",
    "UPLOAD_BURST" => "1000",
    "RECENT_RECORDS_PER_DAY" => "30000",
    "OLD_RECORDS_PER_DAY" => "100000",
    "REPORT_BYTES_PER_DAY" => "",
    "LINEAR_TEAM" => "",
    "LINEAR_LABELS" => "",
    "DEV_LOGIN" => ""
  }.freeze

  module_function

  # env returns a setting, '' when it is unset and has no default.
  def env(name)
    ENV.fetch(name) { DEFAULTS.fetch(name, "") }.to_s
  end

  # setting returns a setting as a positive number, else fallback.
  def setting(name, fallback)
    n = Float(env(name), exception: false)
    n && n > 0 ? n : fallback
  end

  def now_ms = (Time.now.to_r * 1000).floor

  # iso writes Unix milliseconds as JavaScript's toISOString does.
  def iso(ms) = Time.at(Rational(ms.to_i, 1000)).utc.strftime("%Y-%m-%dT%H:%M:%S.%LZ")

  # day_of returns the calendar day a time falls on, at a UTC offset in minutes.
  def day_of(t, offset = 0) = Time.at(Rational(t.to_i + offset.to_i * 60_000, 1000)).utc.strftime("%Y-%m-%d")

  ISO = /\A([+-]\d{6}|\d{4})(?:-(\d\d)(?:-(\d\d))?)?(?:[T ](\d\d):(\d\d)(?::(\d\d)(?:[.,](\d+))?)?\s*(Z|[+-]\d\d(?::?\d\d)?)?)?\z/i

  # parse_time reads a date or time as JavaScript's Date.parse reads ISO 8601,
  # in Unix milliseconds, or nil where Date.parse gives NaN. A time without a
  # zone is UTC, as on the Worker.
  def parse_time(text)
    m = ISO.match(text.to_s.strip) or return nil
    year, month, day = m[1].to_i, (m[2] || 1).to_i, (m[3] || 1).to_i
    hour, min, sec = m[4].to_i, m[5].to_i, m[6].to_i
    return nil if month < 1 || month > 12 || day < 1 || day > 31 || hour > 24 || min > 59 || sec > 59
    return nil if hour == 24 && (min > 0 || sec > 0 || m[7].to_s.to_i > 0)
    ms = m[7] ? m[7][0, 3].ljust(3, "0").to_i : 0
    zone = 0
    if m[8] && m[8].upcase != "Z"
      sign = m[8].start_with?("-") ? -1 : 1
      digits = m[8].delete("+:-")
      zone = sign * (digits[0, 2].to_i * 60 + digits[2, 2].to_i)
    end
    return nil if Date.valid_date?(year, month, day) == false
    t = Time.utc(year, month, day, 0, 0, 0)
    (t.to_i * 1000) + (hour * 3600 + min * 60 + sec) * 1000 + ms - zone * 60_000
  end

  def b64url(bytes) = Base64.urlsafe_encode64(bytes, padding: false)

  # from_b64url returns nil for text that isn't base64url.
  def from_b64url(text)
    return nil unless text.is_a?(String) && text.match?(/\A[A-Za-z0-9_-]*\z/)
    Base64.urlsafe_decode64(text + "=" * ((4 - text.length % 4) % 4))
  rescue ArgumentError
    nil
  end

  def random_token(bytes) = b64url(SecureRandom.random_bytes(bytes))

  def sha256_hex(text) = Digest::SHA256.hexdigest(text)

  def sha256(bytes) = Digest::SHA256.digest(bytes)

  # computer_id is a computer's td- ID, from its public key.
  def computer_id(public_key) = "td-" + sha256(public_key)[0, 6].unpack1("H*")

  def gzip(text)
    io = StringIO.new("".b)
    gz = Zlib::GzipWriter.new(io)
    gz.write(text)
    gz.close
    io.string
  end

  def gunzip(bytes) = Zlib.gunzip(bytes).force_encoding(Encoding::UTF_8)

  # json writes a value as JavaScript's JSON.stringify does: whole floats as whole numbers.
  def json(value) = JSON.generate(plain(value))

  def plain(value)
    case value
    when Float then value.finite? && value == value.round ? value.to_i : value
    when Hash then value.each_with_object({}) { |(k, v), h| h[k.to_s] = plain(v) unless v.equal?(UNDEFINED) }
    when Array then value.map { |v| plain(v) }
    else value
    end
  end

  # UNDEFINED marks a key JSON.stringify would leave out.
  UNDEFINED = Object.new.freeze

  # parse_json reads JSON this server stored, or nil.
  def parse_stored(text)
    text.nil? || text == "" ? nil : JSON.parse(text)
  rescue JSON::ParserError
    nil
  end

  # js_number reads a value as JavaScript's Number() does, for the values JSON holds.
  def js_number(v)
    case v
    when Integer, Float then v
    when true then 1
    when false, nil then 0
    when String
      s = v.strip
      return 0 if s.empty?
      Float(s, exception: false) || Float::NAN
    else Float::NAN
    end
  end
end
