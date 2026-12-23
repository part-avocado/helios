require "test_helper"

# Submitting a project's hours freezes them: reviewers see what was submitted
# and nothing else, with witnessed and imported time apart, and a forced sync
# can't move submitted time to another project.
class SubmissionsTest < ActionDispatch::IntegrationTest
  ORBIT = "github.com/ada/orbit"

  setup do
    host! "localhost"
    @slack = "U#{SecureRandom.hex(5).upcase}"
    @user = Auth.save_user("dev:#{@slack}", @slack, "Ada")
    @t = Helios.now_ms / Hub::DAY * Hub::DAY + Hub::DAY / 2 - 9 * Hub::DAY
    @day = Helios.day_of(@t)
    # Each test's own: a computer ID another account holds is filed under a stand-in (Hub#named).
    @computer = "td-#{SecureRandom.hex(6)}"
  end

  teardown do
    ENV.delete("DEV_LOGIN")
  end

  def as(slack) = ENV["DEV_LOGIN"] = slack
  def json = JSON.parse(response.body)
  def origin = { "Origin" => "http://localhost", "Content-Type" => "application/json" }

  # rec is a record as the hub keeps it, min minutes into the day's noon, reaching the site late minutes after.
  def rec(session, min, event, project, late: 0) =
    { t: @t + min * 60_000, arrived: @t + (min + late) * 60_000, tool: "codex", session: session, event: event, human: event == "prompt", project: project, computer: @computer, offset: 0 }

  # sealed puts records in storage as a day the hub sealed long ago, and works out its totals.
  def sealed(recs)
    Store.put_text(Hub.day_key(@user.id, @day), recs.map { |r| JSON.generate(r) }.join("\n") + "\n")
    hub = Hub.for(@user.id)
    hub.load_day(@day)
    DB.run("INSERT OR IGNORE INTO hub_dirty (user_id, day, since) VALUES (?, ?, ?)", @user.id, @day, Helios.now_ms)
    hub.flush
  end

  test "a submission freezes a project's hours, and reviewers see only it" do
    sealed([
      # Seen as it happened: 3 minutes witnessed.
      rec("w", 0, "prompt", ORBIT), rec("w", 3, "turn_end", ORBIT),
      # Imported three days later, such as a first sync's history: 2 minutes unwitnessed.
      rec("i", 60, "prompt", ORBIT, late: 3 * 1440), rec("i", 62, "turn_end", ORBIT, late: 3 * 1440),
      # Another project, never submitted.
      rec("k", 120, "prompt", "kite"), rec("k", 124, "turn_end", "kite")
    ])

    as(@slack)
    get "/api/submissions/preview", params: { project: ORBIT }
    assert_equal [180, 120, 2], json.values_at("witnessed_seconds", "unwitnessed_seconds", "prompts")
    post "/api/submissions", params: JSON.generate(project: ORBIT), headers: origin
    assert_response 200
    sub = json
    assert_equal ["orbit", 180, 120, 2, 4, [{ "date" => @day, "witnessed_seconds" => 180, "unwitnessed_seconds" => 120, "prompts" => 2, "rules" => Timeline::RULES }]],
      sub.values_at("project", "witnessed_seconds", "unwitnessed_seconds", "prompts", "records", "days")
    post "/api/submissions", params: JSON.generate(project: ORBIT), headers: origin
    assert_response 409

    # A forced sync can't move the submitted records to kite, and the log says it tried.
    moved = [["w", 0, "prompt"], ["w", 3, "turn_end"]].map { |s, m, e| JSON.generate(t: Helios.iso(@t + m * 60_000), tool: "codex", event: e, session: s, project: "kite", human: e == "prompt") }
    res = Hub.for(@user.id).add(@computer, 0, moved, nil, {}, force: true)
    assert_equal [0, 2], res.values_at(:replaced, :locked)
    Hub.for(@user.id).flush
    totals = JSON.parse(DB.first("SELECT projects FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day = ?", @user.id, @day)[:projects])
    assert_equal [180, 120], totals[ORBIT].first(2), "logged time stays on orbit"
    entry = Review.explain(DB.first("SELECT * FROM account_log WHERE user_id = ? AND event = 'rewrite'", @user.id))
    assert_equal 0, entry["flagged"]
    assert_match "Kept 2 records unchanged", entry["remarks"].join

    # A reviewer finds the person's submissions, not their logged projects.
    reviewer = "U#{SecureRandom.hex(5).upcase}"
    DB.run("INSERT INTO reviewers (slack_id, level, note, added_by, added_at) VALUES (?, 2, '', 'U0ADMIN', ?)", reviewer, Helios.now_ms)
    as(reviewer)
    get "/api/review/person", params: { slack: @slack }
    body = json
    assert_equal [sub["id"]], body["submissions"].map { |s| s["id"] }
    refute body.key?("projects")
    refute_includes response.body, "kite"
    refute_includes response.body, ORBIT, "a reviewer sees the project's name, not its key"
    get "/api/review/submissions/#{sub["id"]}"
    assert_equal [180, 120], json["submission"].values_at("witnessed_seconds", "unwitnessed_seconds")
    assert_equal @slack, json["person"]["slack_id"]
    get "/api/review/stats", params: { slack: @slack }
    assert_response 403
    get "/api/review/submissions/#{sub["id"]}/records"
    assert_response 403

    # A neoadmin can download the records it counted, which match the hash it was saved with.
    admin = "U#{SecureRandom.hex(5).upcase}"
    DB.run("INSERT INTO reviewers (slack_id, level, note, added_by, added_at) VALUES (?, 1, '', 'U0ADMIN', ?)", admin, Helios.now_ms)
    as(admin)
    get "/api/review/submissions/#{sub["id"]}/records"
    assert_response 200
    assert_equal sub["records_sha256"], Helios.sha256_hex(response.body)
    assert_equal %w[i i w w], response.body.split("\n").map { |l| JSON.parse(l)["session"] }.sort
  end

  test "reviewers see skill loads by submitted session without private identifiers" do
    skill = { name: "lint", source: "project" }
    sealed([
      rec("private-id", 0, "prompt", ORBIT),
      rec("private-id", 1, "usage", ORBIT).merge(skills: [skill, skill.merge(source: "plugin")]),
      rec("private-id", 2, "turn_end", ORBIT).merge(skills: [skill]),
      rec("second", 3, "prompt", ORBIT), rec("second", 4, "turn_end", ORBIT),
      rec("other", 5, "prompt", "kite").merge(skills: [skill]), rec("other", 6, "turn_end", "kite")
    ])
    sub = Submissions.create(@user, ORBIT)
    reviewer = "U#{SecureRandom.hex(5).upcase}"
    DB.run("INSERT INTO reviewers (slack_id, level, note, added_by, added_at) VALUES (?, 2, '', 'U0ADMIN', ?)", reviewer, Helios.now_ms)
    as(reviewer)
    get "/api/review/submissions/#{sub[:id]}"
    assert_response 200
    assert_equal [
      { "tool" => "codex", "first_at" => @t + 180_000, "skills" => [] },
      { "tool" => "codex", "first_at" => @t, "skills" => [
        { "name" => "lint", "source" => "project", "uses" => 2 },
        { "name" => "lint", "source" => "plugin", "uses" => 1 }
      ] }
    ], json["submission"]["sessions"]
    refute_includes response.body, "private-id"
    refute_includes response.body, @computer
  end

  test "projects worked at once keep their own provenance in every total, and older submissions stay as frozen" do
    real = Helios.method(:now_ms)
    clock = ->(t) { Helios.define_singleton_method(:now_ms) { t } }
    noon = real.call / Hub::DAY * Hub::DAY + Hub::DAY / 2
    # A submission frozen under the old rules, where kite's imported minute counted as witnessed.
    legacy = { id: "legacy-#{SecureRandom.hex(4)}", project_key: "kite", project_name: "kite", from_t: 0, submitted_at: noon - 5 * Hub::DAY, witnessed_seconds: 60, unwitnessed_seconds: 60,
      prompts: 1, days: Helios.json([[Helios.day_of(noon - 6 * Hub::DAY), 60, 60, 1, 5]]), records: 2, records_key: "x", records_sha256: "x" }
    DB.run("INSERT INTO submitted_hours (user_id, #{legacy.keys.join(", ")}) VALUES (?#{", ?" * legacy.size})", @user.id, *legacy.values)
    before = Submissions.own(@user.id)

    line = ->(session, project, min, event) { JSON.generate(t: Helios.iso(noon + min * 60_000), tool: "codex", event: event, session: session, project: project, human: event == "prompt") }
    send = ->(at, lines) { clock.(noon + at * 60_000); Hub.for(@user.id).add(@computer, 0, lines) }
    # Two minutes on orbit as they happen, and the same two minutes on kite, imported ten minutes later.
    send.(0, [line.("o", ORBIT, 0, "prompt")])
    send.(2, [line.("o", ORBIT, 2, "turn_end")])
    send.(12, [line.("k", "kite", 0, "prompt"), line.("k", "kite", 2, "turn_end")])

    assert_equal [60, 60], Hub.for(@user.id).live(noon + 12 * 60_000)["today"].values_at("witnessed_seconds", "unwitnessed_seconds"), "today on the dashboard"
    as(@slack)
    get "/api/submissions/preview", params: { project: ORBIT }
    assert_equal [60, 0], json.values_at("witnessed_seconds", "unwitnessed_seconds")
    get "/api/submissions/preview", params: { project: "kite" }
    assert_equal [0, 60], json.values_at("witnessed_seconds", "unwitnessed_seconds")
    sub = Submissions.create(@user, "kite")
    assert_equal [0, 60, Timeline::RULES], [sub[:witnessed_seconds], sub[:unwitnessed_seconds], sub[:days][0][:rules]]

    row = DB.first("SELECT witnessed_seconds, unwitnessed_seconds, projects FROM prompt_days WHERE user_id = ? AND computer_id = '' AND day = ?", @user.id, Helios.day_of(noon))
    assert_equal [60, 60, { ORBIT => [60, 0, 1], "kite" => [0, 60, 1] }], [row[:witnessed_seconds], row[:unwitnessed_seconds], JSON.parse(row[:projects])], "the day's totals"
    assert_equal before, Submissions.own(@user.id).reject { |s| s[:id] == sub[:id] }
  ensure
    Helios.define_singleton_method(:now_ms, real)
  end

  test "a project's next submission covers only the time after the last one" do
    now = Helios.now_ms
    real = Helios.method(:now_ms)
    clock = ->(t) { Helios.define_singleton_method(:now_ms) { t } }
    line = ->(session, at, event) { JSON.generate(t: Helios.iso(at), tool: "codex", event: event, session: session, project: ORBIT, human: event == "prompt") }
    # send hands the hub a record as it happens, min minutes from now.
    send = ->(session, min, event) { clock.(now + min * 60_000); Hub.for(@user.id).add(@computer, 0, [line.(session, now + min * 60_000, event)]) }
    # Three witnessed minutes before the first submission.
    send.("a", -30, "prompt")
    send.("a", -27, "turn_end")
    clock.(now)
    first = Submissions.create(@user, ORBIT)
    assert_equal 180, first[:witnessed_seconds]

    # Two more on the same day, an hour later.
    send.("b", 50, "prompt")
    send.("b", 52, "turn_end")
    clock.(now + 60 * 60_000)
    second = Submissions.create(@user, ORBIT)
    assert_equal [120, 0, first[:submitted_at]], [second[:witnessed_seconds], second[:unwitnessed_seconds], second[:from]]
    assert_equal 2, second[:records]
  ensure
    Helios.define_singleton_method(:now_ms, real)
  end
end
