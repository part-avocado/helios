require "test_helper"

# Amp turns that counted cache writes as in move them to cached, for the one
# person and up to the time named, in hubs' working copies and stored days.
class AmpCachedBackfillTest < ActiveSupport::TestCase
  def user = DB.first("INSERT INTO users (hca_id, api_key, created_at) VALUES (?, ?, ?) RETURNING id", "hca-#{SecureRandom.hex(4)}", "k-#{SecureRandom.hex(8)}", Helios.now_ms)[:id]
  def turn(t, session, **use) = JSON.generate(t: Helios.iso(t), tool: "amp", event: "agent.end", session: session, project: "p", **use)
  def held(u) = DB.all("SELECT rec FROM hub_recs WHERE user_id = ? AND tool = 'amp'", u).to_h { |r| j = JSON.parse(r[:rec]); [j["session"], j.slice("in", "out", "cached")] }

  setup do
    @noon = Helios.now_ms / Hub::DAY * Hub::DAY + Hub::DAY / 2 - Hub::DAY
    @cut = @noon + 60_000
  end

  test "a person's turns before the update move in to cached; later turns, others' turns, and turns without cached stay" do
    me, other = user, user
    Hub.for(me).add(Reports::CLOUD, 0, [
      turn(@noon, "before", in: 3000, out: 40, cached: 70_000),
      turn(@noon + 120_000, "after", in: 8, out: 50, cached: 90_000),
      turn(@noon - 60_000, "oldest", in: 500, out: 9)
    ])
    Hub.for(other).add(Reports::CLOUD, 0, [turn(@noon, "theirs", in: 4000, out: 1, cached: 10)])

    AmpCachedBackfill.run(writes: [me, @cut])

    assert_equal({ "before" => { "out" => 40, "cached" => 73_000 }, "after" => { "in" => 8, "out" => 50, "cached" => 90_000 }, "oldest" => { "in" => 500, "out" => 9 } }, held(me))
    assert_equal({ "theirs" => { "in" => 4000, "out" => 1, "cached" => 10 } }, held(other))
    assert_equal 0, AmpCachedBackfill.run(writes: [me, @cut])[:held], "a second run finds nothing left"
  end

  test "a stored day no hub holds is rewritten" do
    me = user
    t = @noon - 20 * Hub::DAY
    key = Hub.day_key(me, Helios.day_of(t))
    recs = [{ t: t, arrived: t, tool: "amp", session: "s", event: "agent.end", project: "p", human: false, computer: "cloud", offset: 0, in: 2000, out: 5, cached: 100 },
            { t: t + 1000, arrived: t, tool: "amp", session: "s", event: "agent.start", project: "p", human: true, computer: "cloud", offset: 0 }]
    Store.put_text(key, recs.map { |r| JSON.generate(r) }.join("\n") + "\n")

    assert_equal 1, AmpCachedBackfill.run(dry_run: true, writes: [me, @cut])[:stored]
    assert_equal 2000, JSON.parse(Store.get_text(key).lines.first)["in"], "a dry run changes nothing"

    AmpCachedBackfill.run(writes: [me, @cut])
    first, second = Store.get_text(key).lines.map { |l| JSON.parse(l) }
    assert_equal [nil, 5, 2100], first.values_at("in", "out", "cached")
    assert_equal "agent.start", second["event"]
  end
end
