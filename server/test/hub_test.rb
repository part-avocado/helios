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

  test "a block's time goes to the tools that earned it, not evenly to each" do
    rec = ->(tool, session, min, human) { JSON.generate(t: Time.at((@noon + min * 60_000) / 1000.0).utc.iso8601(3), tool: tool, event: human ? "prompt" : "turn_end", session: session, project: "p", human: human) }
    # Codex is credited from 0 to 4 minutes in, and Claude Code from 1 to 3: they share two minutes.
    Hub.for(@user).add(Reports::CLOUD, 0, [rec.("codex", "x", 0, true), rec.("codex", "x", 1, false), rec.("codex", "x", 30, false), rec.("claude-code", "y", 1, true), rec.("claude-code", "y", 3, false)])
    Hub.for(@user).flush
    _, blocks, totals = Reports.dashboard_input(@user)
    tools = Dashboard.summary(blocks, totals: totals, range: 7, project: nil, pick: nil, zone: Dashboard.zone("UTC"), now: Helios.now_ms)["tools"]
    assert_equal [["codex", 180], ["claude-code", 60]], tools.map { |t| [t["tool"], t["engaged_seconds"]] }
  end

  test "the skills a turn loaded reach the dashboard by name and source, and nothing else about them" do
    rec = ->(min, event, extra = {}) { JSON.generate({ t: Time.at((@noon + min * 60_000) / 1000.0).utc.iso8601(3), tool: "claude-code", event: event, session: "s", project: "p", human: event == "prompt" }.merge(extra)) }
    skills = [{ name: "review", source: "project", path: "/home/ada/client/.claude/skills/review", args: "secret.go" }, { name: "tools:lint", source: "plugin" },
      { name: "review", source: "project" }, { name: "../etc", source: "project" }, { name: "odd", source: "bundled" }, "notes"]
    Hub.for(@user).add(Reports::CLOUD, 0, [rec.(0, "prompt"), rec.(0, "usage", skills: skills), rec.(2, "turn_end")])
    Hub.for(@user).flush
    stored = Store.get_text(Hub.day_key(@user, Helios.day_of(@noon)))
    refute_match(/secret|ada|\.\.|odd|notes/, stored, "only a well-formed name and a known source are kept")
    _, blocks, totals = Reports.dashboard_input(@user)
    got = Dashboard.summary(blocks, totals: totals, range: 7, project: nil, pick: nil, zone: Dashboard.zone("UTC"), now: Helios.now_ms)["skills"]
    assert_equal [{ "name" => "review", "source" => "project", "uses" => 2 }, { "name" => "tools:lint", "source" => "plugin", "uses" => 1 }], got
  end

  test "a turn across midnight keeps its time on both days, even when its end arrives after its start was written" do
    midnight = @noon + Hub::DAY / 2
    rec = ->(t, event, human) { JSON.generate(t: Time.at(t / 1000.0).utc.iso8601(3), tool: "amp", event: event, session: "T-1", project: "p", human: human, judged: 6, real: 6) }
    seconds = ->(day) { r = DB.first("SELECT witnessed_seconds + unwitnessed_seconds AS s FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day = ?", @user, day); r && r[:s] }
    # Prompted 3 minutes before midnight; the reply ends a minute after it.
    Hub.for(@user).add(Reports::CLOUD, 0, [rec.(midnight - 180_000, "UserPromptSubmit", true)])
    Hub.for(@user).flush
    Hub.for(@user).add(Reports::CLOUD, 0, [rec.(midnight + 60_000, "Stop", false)])
    Hub.for(@user).flush
    # Watched in full for 3 minutes, then at half: the same 210 seconds as the turn at noon.
    assert_equal [180, 30], [seconds.(Helios.day_of(midnight - 1)), seconds.(Helios.day_of(midnight))]
    assert_equal Timeline::RULES, DB.first("SELECT rules FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day = ?", @user, Helios.day_of(midnight - 1))[:rules]
  end

  test "a day up to the latest submission isn't worked out again for a turn that crosses into the next" do
    midnight = @noon + Hub::DAY / 2
    rec = ->(t, event, human) { JSON.generate(t: Time.at(t / 1000.0).utc.iso8601(3), tool: "amp", event: event, session: "T-2", project: "p", human: human, judged: 6, real: 6) }
    Hub.for(@user).add(Reports::CLOUD, 0, [rec.(midnight - 180_000, "UserPromptSubmit", true)])
    Hub.for(@user).flush
    before = DB.first("SELECT * FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day = ?", @user, Helios.day_of(midnight - 1))
    DB.run("INSERT INTO submitted_hours (id, user_id, project_key, project_name, from_t, submitted_at, witnessed_seconds, unwitnessed_seconds, prompts, days, records, records_key, records_sha256) VALUES (?, ?, 'p', 'p', 0, ?, 0, 0, 1, '[]', 1, 'k', 'h')",
      SecureRandom.hex(4), @user, midnight - 30_000)
    Hub.for(@user).add(Reports::CLOUD, 0, [rec.(midnight + 60_000, "Stop", false)])
    Hub.for(@user).flush
    assert_equal before, DB.first("SELECT * FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day = ?", @user, Helios.day_of(midnight - 1))
  end

  test "a restart before the flush loses nothing" do
    post("a")
    Hub.for(@user).flush
    post("b")
    Hub.reset!
    Hub.flush_due(Helios.now_ms + Hub::FLUSH)
    assert_equal %w[a b], stored
  end

  test "a forced sync replaces what records say, keeps when they arrived, and removes none" do
    computer = "td-0123456789ab"
    t = @noon - 9 * Hub::DAY
    day = Helios.day_of(t)
    kept = ->(session, min, event, project) { { t: t + min * 60_000, arrived: t + min * 60_000, tool: "codex", session: session, event: event, human: event == "prompt", project: project, computer: computer, offset: 0 } }
    # Seen as they happened, and sealed in storage since. This computer can no longer rebuild "gone".
    Store.put_text(Hub.day_key(@user, day), [kept.("a", 0, "prompt", "old"), kept.("a", 20, "turn_end", "old"), kept.("gone", 30, "prompt", "p"), kept.("gone", 35, "turn_end", "p")].map { |r| JSON.generate(r) }.join("\n") + "\n")
    sent = ->(session, min, event, project = "new") { JSON.generate(t: Time.at((t + min * 60_000) / 1000.0).utc.iso8601(3), tool: "codex", event: event, session: session, project: project, human: event == "prompt") }
    lines = [sent.("a", 0, "prompt"), sent.("a", 20, "turn_end"), sent.("b", 120, "prompt", "late")]

    res = Hub.for(@user).add(computer, 0, lines, nil, {}, force: true)
    assert_equal [1, 2], [res[:stored], res[:replaced]]
    Hub.for(@user).flush
    recs = Store.get_text(Hub.day_key(@user, day)).split("\n").map { |l| JSON.parse(l) }
    assert_equal [%w[a new], %w[a new], %w[gone p], %w[gone p], %w[b late]], recs.map { |r| [r["session"], r["project"]] }
    assert_equal [t, t + 20 * 60_000], recs.first(2).map { |r| r["arrived"] }
    totals = DB.first("SELECT witnessed_seconds, unwitnessed_seconds, projects FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day = ?", @user, day)
    witnessed, unwitnessed = JSON.parse(totals[:projects])["new"]
    assert_operator witnessed, :>, 0
    assert_equal 0, unwitnessed, "the replaced turn is still witnessed"
    refute_includes JSON.parse(totals[:projects]).keys, "old"
    log = DB.all("SELECT * FROM account_log WHERE user_id = ? AND event = 'rewrite'", @user).map { |r| Review.explain(r) }
    assert_equal 1, log.length
    assert_equal [1, computer], [log[0]["flagged"], log[0]["computer_id"]]
    assert_equal ["#{day}: moved 2 records from old to new."], log[0]["findings"]

    again = Hub.for(@user).add(computer, 0, lines, nil, {}, force: true)
    assert_equal [0, 0], [again[:stored], again[:replaced]]
    assert_equal 1, DB.first("SELECT COUNT(*) AS n FROM account_log WHERE user_id = ?", @user)[:n], "a forced sync that changes nothing leaves no entry"
  end
end
