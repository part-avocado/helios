require "test_helper"

# A deleted account keeps what it sent for reviewers, and the person who
# deleted it starts over with an empty account when they sign in again.
class AccountDeletionTest < ActiveSupport::TestCase
  setup do
    @hca = "hca-#{SecureRandom.hex(4)}"
    @slack = "U#{SecureRandom.hex(5).upcase}"
    @computer = OpenSSL::PKey.generate_key("ED25519")
  end

  def sign_in = Auth.save_user(@hca, @slack, "Ada")

  # report is a signed report from @computer with seconds of work today.
  def report(seconds, at = Helios.now_ms)
    start = at - seconds * 1000 - 60_000
    payload = JSON.generate(
      account: Helios.b64url(@computer.raw_public_key), generated_at: Helios.iso(at), expires_at: Helios.iso(at + 86_400_000), since: "", helios_version: "v9.9.9",
      report: { engaged_seconds: seconds, blocks: [{ project: { key: "github.com/ada/engine", name: "engine" }, start: Helios.iso(start), end: Helios.iso(start + seconds * 1000), engaged_seconds: seconds }] }
    )
    JSON.generate(v: 1, payload: payload, key: Helios.b64url(@computer.sign(nil, payload)))
  end

  def records_line(session) = JSON.generate(t: Helios.iso(Helios.now_ms - 60_000), tool: "cursor", event: "turn_end", session: session, project: "p")

  test "signing in again after deleting makes a new, empty account, and the old one keeps its data for reviewers" do
    old = sign_in
    machine = Reports.store(old, report(3600), "upload")
    Hub.for(old.id).add(Reports::CLOUD, 0, [records_line("a")])
    Auth.create_sync_key(old, "laptop", false)
    Reports.delete_user(old.id)

    assert_nil Auth.user_by_id(old.id), "the deleted account no longer signs in"
    assert_equal 0, DB.first("SELECT COUNT(*) AS n FROM sync_keys WHERE user_id = ?", old.id)[:n]
    fresh = sign_in
    refute_equal old.id, fresh.id
    assert_equal [], Reports.computers(fresh.id)
    assert_equal 0, Reports.person_engaged(fresh.id)
    assert_equal 0, DB.first("SELECT COUNT(*) AS n FROM account_log WHERE user_id = ?", fresh.id)[:n]

    # The same computer syncs to the new account instead of being refused as another account's.
    again = Reports.store(fresh, report(600, Helios.now_ms + 1000), "upload")
    refute_equal machine, again
    assert_equal 600, Reports.person_engaged(fresh.id)
    assert_equal 1, Hub.for(fresh.id).add(machine, 0, [records_line("b")])[:stored]

    # The old account's computer, time, records, and log stay, and reviewers find it.
    assert_equal [machine, Reports::CLOUD].sort, Reports.computers(old.id).map { |c| c[:id] }.sort
    assert_equal 3600, Reports.person_engaged(old.id)
    assert_includes Store.get_text(Hub.day_key(old.id, Helios.day_of(Helios.now_ms - 60_000))).to_s, "\"a\""
    assert_equal %w[delete upload], DB.all("SELECT event FROM account_log WHERE user_id = ? ORDER BY id DESC", old.id).map { |r| r[:event] }
    assert_equal fresh.id, Review.lookup({ "slack" => @slack })[:id], "a Slack ID finds the account it has now"
    assert_equal [old.id], Review.person(Auth::User.new(id: 0, slack_id: "UNEOADMIN", level: 1), { "slack" => @slack })[:accounts].map { |a| a[:id] }
    deleted = Review.lookup({ "id" => old.id.to_s })
    assert_equal @slack, deleted[:slack_id]
    refute_nil deleted[:deleted_at]
  end
end

# A banned person can't delete their account to start over without the ban.
class BannedDeletionTest < ActionDispatch::IntegrationTest
  test "a banned account can't be deleted" do
    slack = "U#{SecureRandom.hex(5).upcase}"
    ENV["DEV_LOGIN"] = slack
    host! "localhost"
    DB.run("INSERT INTO bans (slack_id, reason, by_slack_id, by_level, at) VALUES (?, 'testing', 'U0ADMIN', 0, ?)", slack, Helios.now_ms)
    delete "/api/account", headers: { "Origin" => "http://localhost" }
    assert_response 403
    assert_match "banned", response.body
    assert_nil DB.first("SELECT deleted_at FROM users WHERE slack_id = ?", slack)[:deleted_at]
  ensure
    ENV.delete("DEV_LOGIN")
  end
end
