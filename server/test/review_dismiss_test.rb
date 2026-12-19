require "test_helper"

# A neoadmin can dismiss a flagged report: reviewers then see it as never
# flagged, and neoadmins see who dismissed it and when.
class ReviewDismissTest < ActionDispatch::IntegrationTest
  setup do
    host! "localhost"
    @slack = "U#{SecureRandom.hex(5).upcase}"
    @user = Auth.save_user("dev:#{@slack}", @slack, "Ada")
    @reviewer, @admin = "U#{SecureRandom.hex(5).upcase}", "U#{SecureRandom.hex(5).upcase}"
    DB.run("INSERT INTO reviewers (slack_id, level, note, added_by, added_at) VALUES (?, 2, '', 'U0ADMIN', ?), (?, 1, '', 'U0ADMIN', ?)", @reviewer, 1, @admin, 1)
  end

  teardown { ENV.delete("DEV_LOGIN") }

  def as(slack) = ENV["DEV_LOGIN"] = slack
  def json = JSON.parse(response.body)
  def origin = { "Origin" => "http://localhost", "Content-Type" => "application/json" }
  def dismiss(id) = post("/api/review/entries/#{id}/dismiss", headers: origin)
  def flagged_for_reviewer = (as(@reviewer); get("/api/review/person", params: { slack: @slack }); json["flagged_reports"])

  test "dismissing a flag hides it from reviewers and tells neoadmins who did it" do
    # 450 rows, the oldest and the newest flagged; a sync's archiving moves the oldest 200 to storage.
    ids = (0...450).map do |i|
      DB.first("INSERT INTO account_log (user_id, at, event, computer_id, flagged) VALUES (?, ?, 'sync', 'td-000000000000', ?) RETURNING id", @user.id, i + 1, i == 0 || i == 449 ? 1 : 0)[:id]
    end
    AccountLog.archive(@user.id)
    assert_nil DB.first("SELECT id FROM account_log WHERE id = ?", ids[0]), "the oldest row is archived"
    assert_equal 2, flagged_for_reviewer

    # A reviewer can't dismiss, and an unflagged row can't be dismissed.
    dismiss(ids[449])
    assert_response 403
    as(@admin)
    dismiss(ids[1])
    assert_response 404

    dismiss(ids[449])
    assert_response 200
    dismiss(ids[0])
    assert_response 200
    dismiss(ids[0])
    assert_response 404, "an entry is dismissed once"
    assert_equal 0, flagged_for_reviewer

    as(@admin)
    get "/api/review/person", params: { id: @user.id, show: "flagged" }
    assert_equal [0, []], [json["counts"]["flagged"], json["log"]]
    [ids[449], ids[0]].each do |id|
      get "/api/review/entries", params: { id: @user.id, before: id + 1 }
      e = json["log"].first
      assert_equal [id, 0, @admin], e.values_at("id", "flagged", "dismissed_by")
      assert_kind_of Integer, e["dismissed_at"]
    end
  end
end
