require "test_helper"

# A public profile's week lists the last days' work blocks, naming a
# project only when the profile shows it.
class ProfileTest < ActiveSupport::TestCase
  test "the week has recent blocks with their tools, and names only shown projects" do
    user = Auth.save_user("hca-#{SecureRandom.hex(4)}", "U#{SecureRandom.hex(5).upcase}", "Ada")
    computer = OpenSSL::PKey.generate_key("ED25519")
    now = Helios.now_ms
    block = ->(key, name, hours_ago, tools) do
      start = now - hours_ago * 3_600_000
      { project: { key: key, name: name }, start: Helios.iso(start), end: Helios.iso(start + 1_800_000), engaged_seconds: 1200, tools: tools }
    end
    blocks = [
      block.("github.com/ada/engine", "engine", 30, ["amp"]),
      block.("/Users/ada/secret-plans", "secret-plans", 5, ["claude-code", "codex"]),
      block.("github.com/ada/engine", "engine", 10 * 24, ["cursor"])
    ]
    payload = JSON.generate(
      account: Helios.b64url(computer.raw_public_key), generated_at: Helios.iso(now), expires_at: Helios.iso(now + 86_400_000), since: "", helios_version: "v9.9.9",
      report: { engaged_seconds: 3600, blocks: blocks }
    )
    Reports.store(user, JSON.generate(v: 1, payload: payload, key: Helios.b64url(computer.sign(nil, payload))), "upload")

    # The week comes from the copy saved when the report arrived, so a view opens no report.
    without_reports = lambda do |&blk|
      real = Store.method(:get_text)
      Store.define_singleton_method(:get_text) { |*| raise "a profile view read a stored report" }
      blk.call
    ensure
      Store.define_singleton_method(:get_text, real)
    end
    week = without_reports.call { JSON.parse(Helios.json(Profile.json(user.handle)))["week"] }
    assert_equal 2, week.length, "a block from ten days ago is left out"
    assert_equal({ "engaged_seconds" => 1200, "tools" => ["amp"], "project" => "engine" }, week[0].except("start", "end"))
    assert_equal({ "engaged_seconds" => 1200, "tools" => ["claude-code", "codex"] }, week[1].except("start", "end"), "a folder's name stays private")
    assert_equal now - 5 * 3_600_000, week[1]["start"]

    # A computer synced before the copy was saved gets it filled in from its report, once.
    DB.run("UPDATE computers SET week = '' WHERE user_id = ?", user.id)
    assert_equal week, JSON.parse(Helios.json(Profile.json(user.handle)))["week"]
    refute_equal "", DB.first("SELECT week FROM computers WHERE user_id = ?", user.id)[:week]
    assert_equal week, without_reports.call { JSON.parse(Helios.json(Profile.json(user.handle)))["week"] }

    # A weekly goal is kept beside the project's other settings, which setting it leaves alone.
    Profile.update_project(user, { "key" => "github.com/ada/engine", "public" => false })
    Profile.update_project(user, { "key" => "github.com/ada/engine", "goal" => 3 })
    engine = Profile.own_projects(user).find { |p| p[:key] == "github.com/ada/engine" }
    assert_equal [3, false], [engine[:goal], engine[:shown]]
    assert_equal({ "github.com/ada/engine" => 3 }, Profile.goals(user.id))
    [0, 8, 2.5, "3"].each do |bad|
      assert_raises(Refusal, "goal #{bad.inspect}") { Profile.update_project(user, { "key" => "github.com/ada/engine", "goal" => bad }) }
    end
    Profile.update_project(user, { "key" => "github.com/ada/engine", "goal" => nil })
    assert_equal({}, Profile.goals(user.id))
  end
end
