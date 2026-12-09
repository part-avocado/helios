require "websocket/driver"

# Live holds the WebSockets of open dashboards and profiles, by account and
# by kind: "owner" for a person's own dashboard, "public" for their profile's
# visitors. A hub sends each one the live state when a record arrives.
module Live
  @sockets = Hash.new { |h, k| h[k] = [] }
  @lock = Mutex.new

  module_function

  def add(user_id, socket) = @lock.synchronize { @sockets[user_id] << socket }
  def remove(user_id, socket) = @lock.synchronize { @sockets[user_id].delete(socket) }

  def sockets(user_id, tag = nil) = @lock.synchronize { @sockets[user_id].select { |s| tag.nil? || s.tag == tag } }

  # Socket is one open WebSocket, read on a thread of its own.
  class Socket
    attr_reader :tag, :env, :url

    def initialize(env, io, user_id, tag)
      @env = env
      @io = io
      @user_id = user_id
      @tag = tag
      @url = "#{env["rack.url_scheme"] == "https" ? "wss" : "ws"}://#{env["HTTP_HOST"]}#{env["PATH_INFO"]}"
      @seen = nil
      @write = Mutex.new
      @driver = WebSocket::Driver.rack(self)
      @driver.on(:open) { Live.add(@user_id, self); send(JSON.generate(Hub.for(@user_id).synchronize { Hub.for(@user_id).view(@tag) })) }
      @driver.on(:message) { |_| message }
      @driver.on(:close) { finish }
    end

    def write(data)
      @write.synchronize { @io.write(data) }
    rescue IOError, SystemCallError
      finish
    end

    def send(text) = @driver.text(text)

    def close(code = 1000, reason = "")
      @driver.close(reason, code)
      finish
    end

    def run
      @driver.start
      Thread.new do
        loop { @driver.parse(@io.readpartial(4096)) }
      rescue IOError, SystemCallError, EOFError
        finish
      ensure
        Bridge.close_connections
      end
    end

    # message answers anything a page sends with the current state. A visitor's socket that asks over and over is closed.
    def message
      if @tag != "owner"
        now = Helios.now_ms
        @seen = @seen.nil? || now - @seen[0] > 60_000 ? [now, 1] : [@seen[0], @seen[1] + 1]
        return close(1008, "Too many messages.") if @seen[1] > Hub::PUBLIC_MESSAGES
      end
      hub = Hub.for(@user_id)
      send(JSON.generate(hub.synchronize { hub.view(@tag) }))
    end

    def finish
      Live.remove(@user_id, self)
      @io.close unless @io.closed?
    rescue IOError
      nil
    end
  end
end
