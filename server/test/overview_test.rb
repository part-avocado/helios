require "test_helper"

# The whole site's numbers, which only superadmins read. Each test empties
# the tables they are added up from first, since every account counts.
class OverviewTest < ActionDispatch::IntegrationTest
  MINUTE = 60_000

  setup do
    host! "localhost"
    @admins = ENV["ADMINS"]
    ENV["ADMINS"] = @super = "U#{SecureRandom.hex(5).upcase}"
    DB.batch([["DELETE FROM computers"], ["DELETE FROM prompt_days"], ["UPDATE users SET deleted_at = 1, handle = NULL"]])
  end

  teardown do
    ENV["ADMINS"] = @admins
    ENV.delete("DEV_LOGIN")
  end

  # person makes an account with hours of time from long ago, in no project or block.
  def person(handle, seconds: 50 * 3600)
    slack = "U#{SecureRandom.hex(5).upcase}"
    user = Auth.save_user("dev:#{slack}", slack, handle)
    DB.run("UPDATE users SET handle = ? WHERE id = ?", handle, user.id)
    DB.run("INSERT INTO prompt_days (user_id, computer_id, day, witnessed_seconds, unwitnessed_seconds, prompts, tokens_in, tokens_out, lines_added, lines_removed, projects, sha256, rules, updated_at) VALUES (?, '', '2026-01-01', ?, 0, 0, 0, 0, 0, 0, '{}', '', 6, 1)", user.id, seconds)
    user
  end

  # computer keeps a report of blocks, each [project, first minute, last minute, active minutes].
  def computer(user, blocks, id: "td-#{SecureRandom.hex(6)}")
    by = blocks.group_by(&:first)
    table = by.to_h { |key, list| [key, [key, 0, 0, 0, list.map { |_, s, e, active| [s * MINUTE, e * MINUTE, active * 60, 1, 0, 0, 0, 0, 0] }]] }
    projects = by.to_h { |key, list| [key, [key, list.sum(&:last) * 60]] }
    DB.run("INSERT INTO computers (id, user_id, public_key, signature, generated_at, synced_at, helios_version, engaged_seconds, since, days, projects, blocks) VALUES (?, ?, '', '', 1, 1, 'v1', ?, '2026-01-01', '{}', ?, ?)",
      id, user.id, blocks.sum(&:last) * 60, JSON.generate(projects), JSON.generate(table))
  end

  # day keeps one day's totals of an account's records: its own row and its cloud row.
  def day(user, project, blocks)
    seconds = blocks.sum(&:last) * 60
    rows = { "" => [], "cloud" => blocks.map { |s, e, active| [s * MINUTE, e * MINUTE, active * 60, 1, 0, 0, 0, 0, project, "amp"] } }
    rows.each do |id, kept|
      DB.run("INSERT INTO prompt_days (user_id, computer_id, day, witnessed_seconds, unwitnessed_seconds, prompts, tokens_in, tokens_out, lines_added, lines_removed, projects, sha256, rules, updated_at, blocks) VALUES (?, ?, '2026-12-01', ?, 60, 1, 0, 0, 0, 0, ?, '', 6, 1, ?)",
        user.id, id, seconds - 60, JSON.generate(project => [seconds - 60, 60, 1]), JSON.generate(kept))
    end
  end

  def overview
    ENV["DEV_LOGIN"] = @super
    get "/api/review/overview"
    assert_response 200
    JSON.parse(response.body)
  end

  test "adds up everyone's time, sessions, and blocks against the standard arc" do
    standard, ada, gone = person("partavocado"), person("ada"), person("gone")
    arc = Overview::STANDARD[:project]
    # The standard: 10 minutes all active, and 100 minutes half active. A second project isn't part of it.
    computer(standard, [[arc, 0, 10, 10], [arc, 1000, 1100, 50], ["other", 2000, 2010, 5]])
    # Ada: two projects at once, then 14 minutes away, which is one session of 0 to 40; then exactly 15 away, a second.
    computer(ada, [["kite", 0, 20, 12], [arc, 10, 16, 6], ["kite", 34, 40, 3], ["kite", 55, 65, 8]])
    # The cloud's records, and the old cloud computer that holds the same time, which counts once.
    day(ada, "orbit", [[5000, 5100, 90]])
    computer(ada, [["orbit", 5000, 5100, 90]], id: Events.cloud_computer(ada.id)[:id])
    computer(gone, [["kite", 0, 600, 600]])
    DB.run("UPDATE users SET deleted_at = 1 WHERE id = ?", gone.id)

    s = overview
    # The superadmin's own account has no time, so it isn't counted.
    assert_equal [2, 100 * 3600 + (65 + 29 + 90) * 60], s.values_at("users", "engaged_seconds")
    assert_equal 5, s["projects"], "a repository two people work on is one each"
    assert_equal [50 * 3600 + 92 * 60, 2208], s.values_at("seconds_per_person", "seconds_per_project")
    # Sessions of 10, 100, 10, 40, 10, and 100 minutes.
    assert_equal({ "count" => 6, "average_seconds" => 45 * 60, "median_seconds" => 25 * 60 }, s["sessions"])

    b = s["blocks"]
    assert_equal [2, 55 * 60, 0.75], b["standard"].values_at("count", "average_seconds", "active")
    # Others: 10m at 50%, 20m at 60%, 6m at 100% (Ada on the same repository), 6m at 50%, 10m at 80%, 100m at 90%.
    assert_equal [6, 1520, 0.7167], b["others"].values_at("count", "average_seconds", "active")
    # Where both have blocks: four of 5 to 15 minutes, 70% against 100%, and one of 90 to 120, 90% against 50%.
    assert_equal ((4 * (0.7 - 1) + 0.4) / 5).round(4), b["difference"]
    assert_equal [[5, 1.0, 0.7], [15, nil, 0.6], [90, 0.5, 0.9]],
      b["steps"].select { |x| x["others"]["count"] > 0 }.map { |x| [x["from_minutes"], x["standard"]["active"], x["others"]["active"]] }
  end

  test "people are ranked by how far their blocks lie from the arc, either way" do
    arc = Overview::STANDARD[:project]
    many = ->(n, project, length, active, from = 0) { Array.new(n) { |i| [project, from + i * 1000, from + i * 1000 + length, active] } }
    # The arc: 100% at 10 minutes and 50% at 100.
    computer(person("partavocado"), [[arc, 0, 10, 10], [arc, 1000, 1100, 50]])
    # 40 points under it at 10 minutes and 40 over it at 100, which cancel out in the difference alone.
    computer(person("flat"), many.(5, "a", 10, 6) + many.(5, "a", 100, 90, 9000))
    # Longer than any standard block: 45 points over the arc's last point, and 20 under it, which is expected.
    computer(person("marathon"), many.(5, "b", 400, 380))
    computer(person("slow"), many.(5, "c", 400, 120))
    # Under 50 hours, which only this list has.
    computer(person("close", seconds: 0), many.(5, "d", 10, 9))
    # Too few blocks to say.
    computer(person("few"), many.(4, "e", 400, 400))
    person("quiet")

    s = overview
    people = s["people"]
    assert_equal [6, 24], [s["users"], s["blocks"]["others"]["count"]]
    assert_equal 2700, people[2]["engaged_seconds"]
    banned = DB.first("SELECT slack_id FROM users WHERE handle = 'slow'")[:slack_id]
    slacks = %w[marathon flat close slow].map { |h| DB.first("SELECT slack_id FROM users WHERE handle = ?", h)[:slack_id] }
    assert_equal slacks, people.map { |p| p["slack_id"] }
    assert_equal [[5, 0.45, 0.45], [10, 0.4, 0.0], [5, 0.1, -0.1], [5, 0.0, 0.0]], people.map { |p| p.values_at("blocks", "deviation", "difference") }
    assert_equal [5, 0.6], people[1]["steps"][1].values_at("count", "active")

    DB.run("INSERT INTO bans (slack_id, reason, by_slack_id, by_level, at) VALUES (?, 'Faked hours', 'U0SUPER', 0, 1)", banned)
    assert_equal slacks - [banned], overview["people"].map { |p| p["slack_id"] }
  end

  test "accounts banned or under 50 hours count for nothing" do
    computer(person("ada"), [["kite", 0, 20, 12]])
    before = overview
    banned, short = person("banned"), person("short", seconds: 49 * 3600)
    computer(banned, [["kite", 0, 600, 600]])
    DB.run("INSERT INTO bans (slack_id, reason, by_slack_id, by_level, at) VALUES (?, 'Faked hours', 'U0SUPER', 0, 1)", banned.slack_id)
    # A minute short of 50 hours.
    computer(short, [["orbit", 0, 100, 59]])
    assert_equal before.except("people"), overview.except("people")

    # Exactly 50 hours, and a lifted ban.
    computer(short, [["orbit", 200, 201, 1]])
    DB.run("UPDATE bans SET lifted_at = 2, lifted_by = 'U0SUPER' WHERE slack_id = ?", banned.slack_id)
    s = overview
    assert_equal [1, 1], [before["users"], before["sessions"]["count"]]
    assert_equal [3, 150 * 3600 + (12 + 600) * 60, 3, 4], [s["users"], s["engaged_seconds"], s["projects"], s["sessions"]["count"]]
  end

  test "an empty site has zeros and no arc" do
    s = overview
    assert_equal [0, 0, 0], [s["engaged_seconds"], s["seconds_per_person"], s["sessions"]["average_seconds"]]
    assert_equal [0, nil, nil], [s["blocks"]["standard"]["count"], s["blocks"]["others"]["active"], s["blocks"]["difference"]]
  end

  test "only superadmins can read it" do
    neo, reviewer, member = Array.new(3) { "U#{SecureRandom.hex(5).upcase}" }
    DB.run("INSERT INTO reviewers (slack_id, level, note, added_by, added_at) VALUES (?, 1, '', 'U0SUPER', 1), (?, 2, '', 'U0SUPER', 1)", neo, reviewer)
    [neo, reviewer, member].each do |slack|
      ENV["DEV_LOGIN"] = slack
      get "/api/review/overview"
      assert_response 403
      refute_includes response.body, "standard"
    end
  end
end
