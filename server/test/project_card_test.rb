require "test_helper"

# A project card shares one project, and only it, whether its owner's profile is public or not.
class ProjectCardTest < ActiveSupport::TestCase
  test "a card shows its project's time and days, and nothing else of the person" do
    user = Auth.save_user("hca-#{SecureRandom.hex(4)}", "U#{SecureRandom.hex(5).upcase}", "Ada")
    computer = OpenSSL::PKey.generate_key("ED25519")
    now = Helios.now_ms
    # 02:00 UTC is still the day before in New York, where the card's owner lives.
    late = Time.at(now / 1000).utc.to_date.prev_day(2).to_time.to_i * 1000 + 2 * 3_600_000
    block = ->(key, name, start, seconds) { { project: { key: key, name: name }, start: Helios.iso(start), end: Helios.iso(start + 1_800_000), engaged_seconds: seconds, tools: ["amp"] } }
    blocks = [block.("/Users/ada/secret-game", "secret-game", late, 1500), block.("/Users/ada/other", "other", late + 3_600_000, 900)]
    payload = JSON.generate(
      account: Helios.b64url(computer.raw_public_key), generated_at: Helios.iso(now), expires_at: Helios.iso(now + 86_400_000), since: "", helios_version: "v9.9.9",
      report: { engaged_seconds: 2400, blocks: blocks }
    )
    Reports.store(user, JSON.generate(v: 1, payload: payload, key: Helios.b64url(computer.sign(nil, payload))), "upload")
    DB.run("UPDATE users SET profile_public = 0 WHERE id = ?", user.id)
    user = Auth.user_by_id(user.id)

    assert_raises(Refusal) { ProjectCard.save(user, { "key" => "/Users/ada/nope" }) }
    ProjectCard.save(user, { "key" => "/Users/ada/secret-game", "caption" => "Fixed double jump", "zone" => "America/New_York" })
    id = Profile.own_projects(user).find { |p| p[:key] == "/Users/ada/secret-game" }[:card][:id]
    assert_match ProjectCard::ID, id

    f = ProjectCard.facts(id, now)
    new_york_day = Time.at(late / 1000).in_time_zone("America/New_York").to_date.iso8601
    assert_equal({ new_york_day => 1500 }, f[:days], "the day is the owner's, and the other project's time is left out")
    svg = ProjectCard.svg(id, now)
    assert_includes svg, "secret-game"
    assert_includes svg, "Fixed double jump"
    assert_includes svg, "25m"
    refute_includes svg, "/Users/ada", "a folder's path stays private"
    refute_includes svg, "other"
    refute_includes svg, "@#{user.handle}", "a private profile's handle stays off the card"

    DB.run("UPDATE users SET profile_public = 1 WHERE id = ?", user.id)
    assert_includes ProjectCard.svg(id, now), "@#{user.handle}"

    # Saving again keeps the link; removing it kills the link, and making it again gives a new one.
    ProjectCard.save(user, { "key" => "/Users/ada/secret-game", "caption" => "" })
    assert_equal id, ProjectCard.mine(user.id)["/Users/ada/secret-game"][:id]
    refute_includes ProjectCard.svg(id, now), "Fixed double jump"
    ProjectCard.remove(user, id)
    assert_raises(Refusal) { ProjectCard.svg(id, now) }
    ProjectCard.save(user, { "key" => "/Users/ada/secret-game" })
    refute_equal id, ProjectCard.mine(user.id)["/Users/ada/secret-game"][:id]
  end
end
