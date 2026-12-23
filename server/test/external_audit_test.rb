require "test_helper"

# An outside auditor checks submitted hours through the review app (HEL-7): a
# superadmin grants them a place, they open the submission link and check its
# totals and commits against the records it froze, and once their access is
# removed, neither their session nor their review key reads anything.
class ExternalAuditTest < ActionDispatch::IntegrationTest
  ORBIT = "github.com/ada/orbit"
  SHA = "0123456789abcdef0123456789abcdef01234567"

  setup do
    host! "localhost"
    @admin, @auditor, @slack = 3.times.map { "U#{SecureRandom.hex(5).upcase}" }
    ENV["ADMINS"] = @admin
    @user = Auth.save_user("dev:#{@slack}", @slack, "Ada")
    @t = Helios.now_ms / Hub::DAY * Hub::DAY + Hub::DAY / 2 - 9 * Hub::DAY
    @day = Helios.day_of(@t)
    @computer = "td-#{SecureRandom.hex(6)}"
  end

  teardown do
    ENV.delete("DEV_LOGIN")
    ENV.delete("ADMINS")
  end

  def as(slack) = ENV["DEV_LOGIN"] = slack
  def json = JSON.parse(response.body)
  def origin = { "Origin" => "http://localhost", "Content-Type" => "application/json" }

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

  # grant has the superadmin give the auditor a level, as the Team page does.
  def grant(level)
    as(@admin)
    post "/api/review/team", params: JSON.generate(slack_id: @auditor, level: level, note: "HEL-7 audit"), headers: origin
    assert_response 200
    as(@auditor)
  end

  test "an auditor granted access checks a submission's totals and commits, and loses every read when removed" do
    sealed([
      # 3 minutes seen as they happened, ending in a commit.
      rec("w", 0, "prompt", ORBIT), rec("w", 3, "turn_end", ORBIT),
      rec("w", 3, "commit", ORBIT).merge(sha: SHA, added: 12, removed: 2),
      # 2 minutes imported three days late.
      rec("i", 60, "prompt", ORBIT, late: 3 * 1440), rec("i", 62, "turn_end", ORBIT, late: 3 * 1440),
      # Another project, never submitted.
      rec("k", 120, "prompt", "kite"), rec("k", 124, "turn_end", "kite")
    ])
    sub = Submissions.create(@user, ORBIT)
    assert_equal [180, 120, 2], sub.values_at(:witnessed_seconds, :unwitnessed_seconds, :prompts)

    # Before the grant, the auditor is an ordinary account.
    as(@auditor)
    get "/review/"
    assert_redirected_to "/dashboard"
    get "/api/review/submissions/#{sub[:id]}"
    assert_response 403

    # As a reviewer, the link opens and shows the submission's totals, but not the records or the person's history.
    grant(2)
    get sub[:link].split("#").first
    assert_response 200
    get "/api/review/submissions/#{sub[:id]}"
    assert_response 200
    shown = json["submission"]
    assert_equal [180, 120, 2, 5, sub[:records_sha256]], shown.values_at("witnessed_seconds", "unwitnessed_seconds", "prompts", "records", "records_sha256")
    refute_includes response.body, ORBIT
    get "/api/review/submissions/#{sub[:id]}/records"
    assert_response 403
    get "/api/review/log", params: { id: @user.id }
    assert_response 403
    get "/api/review/person", params: { slack: @slack }
    assert_response 200
    refute json.key?("activity"), "a reviewer sees no commits or logged time"

    # A review key, for the auditor's own scripts, reads the same.
    post "/api/review/keys", params: JSON.generate(name: "audit"), headers: origin
    key = { "Authorization" => "Bearer #{json["key"]}" }
    get "/api/review/submissions/#{sub[:id]}", headers: key
    assert_response 200

    # As a neoadmin, the auditor downloads the records, which match the hash and recount to the totals.
    grant(1)
    get "/api/review/submissions/#{sub[:id]}/records", headers: key
    assert_response 200
    assert_equal shown["records_sha256"], Helios.sha256_hex(response.body)
    recs = response.body.split("\n").map { |l| JSON.parse(l) }
    assert_equal 5, recs.length
    refute(recs.any? { |r| r["project"] == "kite" })
    recount = Timeline.totals(recs, @t - Hub::DAY / 2, @t + Hub::DAY / 2)[:projects][ORBIT]
    assert_equal [180_000, 120_000, 2], recount.values_at(:witnessed, :unwitnessed, :prompts)
    assert_equal [[SHA, 12, 2]], recs.select { |r| r["sha"] }.map { |r| r.values_at("sha", "added", "removed") }

    # The commit the records hold is the one the person's page shows, and their log is readable.
    get "/api/review/person", params: { id: @user.id }
    assert_response 200
    commits = json["activity"].find { |p| p["key"] == ORBIT }["commits"]
    assert_equal [[SHA, @t + 3 * 60_000, 12, 2]], commits.map { |c| c.values_at("sha", "t", "added", "removed") }
    get "/api/review/log", params: { id: @user.id }
    assert_response 200

    # Removing the auditor ends their session's access and deletes their key.
    as(@admin)
    delete "/api/review/team/#{@auditor}", headers: origin
    assert_response 200
    as(@auditor)
    get "/review/"
    assert_redirected_to "/dashboard"
    ["/api/review/submissions/#{sub[:id]}", "/api/review/submissions/#{sub[:id]}/records", "/api/review/person?slack=#{@slack}", "/api/review/log?id=#{@user.id}"].each do |path|
      get path
      assert_response 403, path
      get path, headers: key
      assert_response 401, path
    end

    # The Team page's log keeps who granted and removed the access.
    as(@admin)
    get "/api/review/team"
    assert_equal [["add", @admin], ["change", @admin], ["remove", @admin]],
      json["log"].select { |l| l["slack_id"] == @auditor }.reverse.map { |l| l.values_at("action", "by_slack_id") }
  end
end
