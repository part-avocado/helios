require "test_helper"

# ConnectionKit: an outside review platform reads submitted hours with keys
# that hold only the scopes staff granted it, and never reads logged time.
class ConnectionKitTest < ActionDispatch::IntegrationTest
  setup do
    host! "localhost"
    @owner_slack = "U#{SecureRandom.hex(5).upcase}"
    @owner = Auth.save_user("dev:#{@owner_slack}", @owner_slack, "Owner")
    @admin = "U#{SecureRandom.hex(5).upcase}"
    DB.run("INSERT INTO reviewers (slack_id, level, note, added_by, added_at) VALUES (?, 1, '', 'U0ADMIN', ?)", @admin, Helios.now_ms)
    # A person with one submission, whose project key is a folder.
    @person_slack = "U#{SecureRandom.hex(5).upcase}"
    person = Auth.save_user("dev:#{@person_slack}", @person_slack, "Ada")
    @sub = SecureRandom.hex(8)
    Store.put_text("test-ck/#{@sub}", "{\"t\":1}\n")
    DB.run(<<~SQL, @sub, person.id, Helios.now_ms, Helios.sha256_hex("{\"t\":1}\n"), "test-ck/#{@sub}")
      INSERT INTO submitted_hours (id, user_id, project_key, project_name, from_t, submitted_at, witnessed_seconds, unwitnessed_seconds, prompts, days, records, records_key, records_sha256)
      VALUES (?1, ?2, '/home/ada/orbit', 'orbit', 0, ?3, 600, 60, 3, '[["2026-12-01",600,60,3,1]]', 1, ?5, ?4)
    SQL
  end

  teardown { ENV.delete("DEV_LOGIN") }

  def as(slack) = ENV["DEV_LOGIN"] = slack
  # stranger signs in someone with no review access: the platform's calls carry only its key.
  def stranger = as("U0STRANGER")
  def json = JSON.parse(response.body)
  def origin = { "Origin" => "http://localhost", "Content-Type" => "application/json" }
  def basic(id, key) = { "Authorization" => "Basic #{["#{id}:#{key}"].pack("m0")}" }

  def platform(requested)
    as(@owner_slack)
    post "/api/connectionkit/platforms", params: JSON.generate(name: "Ship Review", url: "https://ship.example", requested: requested), headers: origin
    assert_response 200
    json["client_id"]
  end

  def grant(id, scopes)
    as(@admin)
    post "/api/review/platforms/#{id}/grant", params: JSON.generate(scopes: scopes), headers: origin
    assert_response 200
    as(@owner_slack)
  end

  def key(id, scopes)
    post "/api/connectionkit/platforms/#{id}/keys", params: JSON.generate(name: "prod", scopes: scopes), headers: origin
    assert_response 200
    json
  end

  test "a key reads only the scopes it holds that staff granted, and never logged time" do
    id = platform(%w[submissions:link submissions:person bans:read])
    assert_equal "waiting", json["status"]
    post "/api/connectionkit/platforms/#{id}/keys", params: JSON.generate(name: "early", scopes: ["submissions:link"]), headers: origin
    assert_response 403

    grant(id, %w[submissions:link submissions:person])
    post "/api/connectionkit/platforms/#{id}/keys", params: JSON.generate(name: "too much", scopes: ["submissions:records"]), headers: origin
    assert_response 403
    link_only = key(id, ["submissions:link"])["key"]
    both = key(id, %w[submissions:link submissions:person])["key"]
    stranger

    get "/api/connectionkit/v1/submissions/#{@sub}", headers: basic(id, link_only)
    assert_response 200
    assert_equal [600, 60, "orbit"], json["submission"].values_at("witnessed_seconds", "unwitnessed_seconds", "project")
    refute json["person"].key?("id"), "no account number"
    refute json.key?("ban"), "no bans without bans:read"
    refute_includes response.body, "/home/ada", "no project key without projects:keys"

    get "/api/connectionkit/v1/submissions", params: { slack: @person_slack }, headers: basic(id, link_only)
    assert_response 403
    get "/api/connectionkit/v1/submissions", params: { slack: @person_slack }, headers: basic(id, both)
    assert_equal [@sub], json["submissions"].map { |s| s["id"] }
    get "/api/connectionkit/v1/submissions/#{@sub}/records", headers: basic(id, both)
    assert_response 403

    # Nothing here or in the review API reads logged time.
    get "/api/connectionkit/v1/stats", params: { slack: @person_slack }, headers: basic(id, both)
    assert_response 404
    get "/api/review/stats", params: { slack: @person_slack }, headers: basic(id, both)
    assert_response 403
    # The key works only with its own client ID.
    get "/api/connectionkit/v1/me", headers: basic("ck_other", both)
    assert_response 401

    # Taking a scope back from the platform takes it from its keys at once.
    grant(id, ["submissions:person"])
    stranger
    get "/api/connectionkit/v1/submissions/#{@sub}", headers: basic(id, both)
    assert_response 403
    get "/api/connectionkit/v1/me", headers: basic(id, both)
    assert_equal ["submissions:person"], json["scopes"]
  end

  test "rotating keeps the old key a day, and revoking or archiving stops keys" do
    id = platform(%w[submissions:link])
    grant(id, %w[submissions:link])
    old = key(id, ["submissions:link"])
    post "/api/connectionkit/platforms/#{id}/keys/#{old["id"]}/rotate", headers: origin
    assert_response 200
    fresh = json
    assert_equal [old["name"], ["submissions:link"]], fresh.values_at("name", "scopes")
    stranger
    get "/api/connectionkit/v1/me", headers: basic(id, old["key"])
    assert_response 200

    real = Helios.method(:now_ms)
    later = Helios.now_ms + ConnectionKit::ROTATE_GRACE + 1
    Helios.define_singleton_method(:now_ms) { later }
    begin
      get "/api/connectionkit/v1/me", headers: basic(id, old["key"])
      assert_response 401
      get "/api/connectionkit/v1/me", headers: basic(id, fresh["key"])
      assert_response 200
    ensure
      Helios.define_singleton_method(:now_ms, real)
    end

    as(@owner_slack)
    patch "/api/connectionkit/platforms/#{id}", params: JSON.generate(archived: true), headers: origin
    assert_equal "archived", json["status"]
    get "/api/connectionkit/v1/me", headers: basic(id, fresh["key"])
    assert_response 403
    patch "/api/connectionkit/platforms/#{id}", params: JSON.generate(archived: false), headers: origin
    get "/api/connectionkit/v1/me", headers: basic(id, fresh["key"])
    assert_response 200

    delete "/api/connectionkit/platforms/#{id}/keys/#{fresh["id"]}", headers: origin
    assert_response 200
    get "/api/connectionkit/v1/me", headers: basic(id, fresh["key"])
    assert_response 401
  end

  test "a ban or a deleted account takes the person off ConnectionKit for good" do
    banned_id = platform(%w[submissions:link])
    grant(banned_id, %w[submissions:link])
    made = key(banned_id, ["submissions:link"])
    # Someone else's platform, which the owner collaborates on.
    other_slack = "U#{SecureRandom.hex(5).upcase}"
    Auth.save_user("dev:#{other_slack}", other_slack, "Other")
    as(other_slack)
    post "/api/connectionkit/platforms", params: JSON.generate(name: "Other"), headers: origin
    other_id = json["client_id"]
    post "/api/connectionkit/platforms/#{other_id}/collaborators", params: JSON.generate(slack_id: @owner_slack), headers: origin
    assert_response 200

    as(@admin)
    post "/api/review/bans", params: JSON.generate(slack_id: @owner_slack, reason: "test"), headers: origin
    assert_response 200
    assert_nil DB.first("SELECT 1 AS y FROM ck_platforms WHERE id = ?", banned_id)
    assert_equal 0, DB.first("SELECT COUNT(*) AS n FROM ck_keys WHERE platform_id = ?", banned_id)[:n]
    assert_nil DB.first("SELECT 1 AS y FROM ck_collaborators WHERE slack_id = ?", @owner_slack)
    stranger
    get "/api/connectionkit/v1/me", headers: basic(banned_id, made["key"])
    assert_response 401
    # Lifting the ban brings nothing back.
    as(@admin)
    delete "/api/review/bans/#{DB.first("SELECT id FROM bans WHERE slack_id = ? AND lifted_at IS NULL", @owner_slack)[:id]}", headers: origin
    assert_response 200
    assert_nil DB.first("SELECT 1 AS y FROM ck_platforms WHERE id = ?", banned_id)

    # Deleting an account does the same, for its own platforms and others'.
    as(other_slack)
    post "/api/connectionkit/platforms/#{other_id}/collaborators", params: JSON.generate(slack_id: @owner_slack), headers: origin
    assert_response 200
    owned = platform([])
    Reports.delete_user(@owner.id)
    assert_nil DB.first("SELECT 1 AS y FROM ck_platforms WHERE id = ?", owned)
    assert_nil DB.first("SELECT 1 AS y FROM ck_collaborators WHERE slack_id = ?", @owner_slack)
    assert DB.first("SELECT 1 AS y FROM ck_platforms WHERE id = ?", other_id), "others' platforms stay"
  end

  test "collaborators manage keys but not the platform, within the limits" do
    id = platform(%w[submissions:link])
    grant(id, %w[submissions:link])
    friend = "U#{SecureRandom.hex(5).upcase}"
    post "/api/connectionkit/platforms/#{id}/collaborators", params: JSON.generate(slack_id: friend), headers: origin
    assert_response 200
    Auth.save_user("dev:#{friend}", friend, "Friend")

    as(friend)
    get "/api/connectionkit/platforms"
    assert_equal [["collaborator", id]], json["platforms"].map { |p| p.values_at("role", "client_id") }
    key(id, ["submissions:link"])
    patch "/api/connectionkit/platforms/#{id}", params: JSON.generate(name: "Mine now"), headers: origin
    assert_response 403
    post "/api/connectionkit/platforms/#{id}/collaborators", params: JSON.generate(slack_id: "U0SOMEONE"), headers: origin
    assert_response 403
    delete "/api/connectionkit/platforms/#{id}", headers: origin
    assert_response 403

    # A stranger sees nothing of it.
    as("U#{SecureRandom.hex(5).upcase}")
    get "/api/connectionkit/platforms/#{id}"
    assert_response 404

    as(@owner_slack)
    (ConnectionKit::MAX_COLLABORATORS - 1).times do
      post "/api/connectionkit/platforms/#{id}/collaborators", params: JSON.generate(slack_id: "U#{SecureRandom.hex(5).upcase}"), headers: origin
      assert_response 200
    end
    post "/api/connectionkit/platforms/#{id}/collaborators", params: JSON.generate(slack_id: "U#{SecureRandom.hex(5).upcase}"), headers: origin
    assert_response 409

    (ConnectionKit::MAX_OWNED - 1).times { |i| DB.run("INSERT INTO ck_platforms (id, owner_id, name, created_at) VALUES (?, ?, 'x', 0)", "ck_fill#{i}#{SecureRandom.hex(3)}", @owner.id) }
    post "/api/connectionkit/platforms", params: JSON.generate(name: "One too many"), headers: origin
    assert_response 409
  end
end
