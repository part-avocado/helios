require "test_helper"

# The hub never loses a record while it writes days to storage: not one that
# arrives during the write, nor any when the write fails or the server
# restarts before it.
class HubTest < ActiveSupport::TestCase
  setup do
    @user = DB.first("INSERT INTO users (hca_id, api_key, created_at) VALUES (?, ?, ?) RETURNING id", "hca-#{SecureRandom.hex(4)}", "k-#{SecureRandom.hex(8)}", Helios.now_ms)[:id]
    @noon = Helios.now_ms / Hub::DAY * Hub::DAY + Hub::DAY / 2 - Hub::DAY
  end

  def line(session, t = @noon) = JSON.generate(t: Time.at(t / 1000.0).utc.iso8601(3), tool: "cursor", event: "turn_end", session: session, project: "p")
  def post(*sessions) = Hub.for(@user).add(Reports::CLOUD, 0, sessions.map { |s| line(s) })
  # storing runs the block with Store.put_text replaced by put, which is given the real one.
  def storing(put)
    real = Store.method(:put_text)
    Store.define_singleton_method(:put_text) { |*args| put.call(real, *args) }
    yield
  ensure
    Store.define_singleton_method(:put_text, real)
  end

  def stored = (Store.get_text(Hub.day_key(@user, Helios.day_of(@noon))) || "").split("\n").map { |l| JSON.parse(l)["session"] }.sort

  test "a failed write keeps the day, and the next flush writes every record" do
    post("a")
    post("b")
    Hub.for(@user).flush
    post("c")
    storing(->(*) { raise "storage is down" }) do
      assert_raises(RuntimeError) { Hub.for(@user).flush }
    end
    assert_equal %w[a b c], (Hub.for(@user).flush && stored)
  end

  test "a record that arrives while its day is being written is written too" do
    post("a")
    Hub.for(@user).flush
    post("b")
    writing = Queue.new
    release = Queue.new
    late = nil
    storing(->(real, *args) { writing << true; release.pop; real.call(*args) }) do
      flush = Thread.new { Rails.application.executor.wrap { Hub.for(@user).flush } }
      writing.pop
      late = Thread.new { Rails.application.executor.wrap { post("c") } }
      sleep 0.2
      assert late.alive?, "a record waits for the write in progress"
      release << true
      flush.join
      late.join
    end
    Hub.for(@user).flush
    assert_equal %w[a b c], stored
  end

  test "a recent day already in storage, as the Worker's hub left it, keeps its records when one more arrives" do
    Store.put_text(Hub.day_key(@user, Helios.day_of(@noon)), JSON.generate(t: @noon - 60_000, arrived: @noon - 60_000, tool: "cursor", session: "worker", project: "p", human: false, computer: "cloud", event: "turn_end", offset: 0) + "\n")
    post("rails")
    Hub.for(@user).flush
    assert_equal %w[rails worker], stored
  end

  test "a restart before the flush loses nothing" do
    post("a")
    Hub.for(@user).flush
    post("b")
    Hub.reset!
    Hub.flush_due(Helios.now_ms + Hub::FLUSH)
    assert_equal %w[a b], stored
  end
end
