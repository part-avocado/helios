# Store keeps what the Worker kept in R2: every report as it arrived, each
# person's records one compressed file per day, and the account log's older
# rows. They go in a folder (STORAGE_PATH, storage/objects by default), or,
# when STORAGE_BUCKET is set, in an S3-compatible bucket such as R2 itself,
# with STORAGE_ENDPOINT, STORAGE_ACCESS_KEY_ID, STORAGE_SECRET_ACCESS_KEY, and
# STORAGE_REGION. On Cloudflare they go in the Worker's R2 bucket, through
# the bridge. Keys are the same as the Worker used, so a bucket can be copied over.
module Store
  module_function

  def backend
    @backend ||=
      if Bridge.enabled? then R2.new
      elsif !ENV["STORAGE_BUCKET"].to_s.empty? then Bucket.new
      else Folder.new(ENV.fetch("STORAGE_PATH") { Rails.root.join("storage/objects").to_s })
      end
  end

  # reset forgets the backend, so the next call reads the settings again.
  def reset! = @backend = nil

  def get(key) = backend.get(key)
  def put(key, bytes) = backend.put(key, bytes)
  def delete(keys) = Array(keys).each { |k| backend.delete(k) }
  def list(prefix) = backend.list(prefix)

  # get_text reads a gzipped object as text, or nil.
  def get_text(key)
    bytes = get(key)
    bytes && Helios.gunzip(bytes)
  end

  def put_text(key, text) = put(key, Helios.gzip(text))

  class Folder
    def initialize(root)
      @root = Pathname(root)
    end

    def path(key)
      raise ArgumentError, "bad key #{key}" if key.split("/").any? { |p| p == ".." || p.empty? }
      @root.join(key)
    end

    def get(key)
      path(key).binread
    rescue Errno::ENOENT, Errno::EISDIR
      nil
    end

    def put(key, bytes)
      p = path(key)
      p.dirname.mkpath
      tmp = p.dirname.join(".#{p.basename}.#{SecureRandom.hex(4)}")
      tmp.binwrite(bytes)
      File.rename(tmp, p)
    end

    def delete(key)
      path(key).delete
    rescue Errno::ENOENT
      nil
    end

    def list(prefix)
      dir = prefix.include?("/") ? prefix[0..prefix.rindex("/")] : ""
      base = @root.join(dir)
      return [] unless base.directory?
      Dir.glob("**/*", base: base).filter_map do |rel|
        key = dir + rel
        key if key.start_with?(prefix) && File.file?(base.join(rel)) && !File.basename(rel).start_with?(".")
      end.sort
    end
  end

  class R2
    def q(key) = "?key=#{CGI.escape(key)}"
    def get(key) = Bridge.call("/internal/r2/get#{q(key)}", "", raw: true)
    def put(key, bytes) = Bridge.call("/internal/r2/put#{q(key)}", bytes, raw: true)
    def delete(key) = Bridge.call("/internal/r2/delete#{q(key)}", {})
    def list(prefix) = Bridge.call("/internal/r2/list?prefix=#{CGI.escape(prefix)}", {})["keys"]
  end

  class Bucket
    def initialize
      require "aws-sdk-s3"
      @name = ENV.fetch("STORAGE_BUCKET")
      @client = Aws::S3::Client.new(
        endpoint: ENV["STORAGE_ENDPOINT"].presence,
        region: ENV.fetch("STORAGE_REGION", "auto"),
        access_key_id: ENV["STORAGE_ACCESS_KEY_ID"],
        secret_access_key: ENV["STORAGE_SECRET_ACCESS_KEY"],
        force_path_style: true
      )
    end

    def get(key)
      @client.get_object(bucket: @name, key: key).body.read
    rescue Aws::S3::Errors::NoSuchKey
      nil
    end

    def put(key, bytes) = @client.put_object(bucket: @name, key: key, body: bytes)

    def delete(key) = @client.delete_object(bucket: @name, key: key)

    def list(prefix)
      keys = []
      token = nil
      loop do
        page = @client.list_objects_v2(bucket: @name, prefix: prefix, continuation_token: token)
        keys.concat(page.contents.map(&:key))
        break unless page.is_truncated
        token = page.next_continuation_token
      end
      keys
    end
  end
end
