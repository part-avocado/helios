require "test_helper"

# The dashboard's numbers run the same cases as `helios dashboard` in Go
# (internal/timeline/testdata/dashboard.json), so the site and the local
# dashboard add up time the same way.
class DashboardTest < ActiveSupport::TestCase
  CASES = JSON.parse(File.read(File.expand_path("../../internal/timeline/testdata/dashboard.json", __dir__)))

  # view is internal/timeline/dashboard_test.go's dashboardView.
  def view(s)
    s = JSON.parse(JSON.generate(s))
    s["hours"] = s["hours"].each_with_index.filter_map { |h, i| [i, h["engaged_seconds"], h["share"]] if h["engaged_seconds"] > 0 }
    bars = s["bars"]["bars"]
    s["bars"] = { "step" => s["bars"]["step"], "count" => bars.length, "nonzero" => bars.filter_map { |b| [b["date"], b["engaged_seconds"]] if b["engaged_seconds"] > 0 } }
    s
  end

  test "weekly goals count each day with any time, in the visitor's week and the one before" do
    zone = Dashboard.zone("America/New_York")
    at = ->(s) { (zone.parse(s).to_r * 1000).to_i }
    block = ->(key, from, to, engaged) { { key: key, name: key.split("/").last, s: at.(from), e: at.(to), engaged: engaged } }
    blocks = [
      block.("github.com/a/kite", "2026-12-13 23:30", "2026-12-13 23:50", 1200), # Sunday night here, Monday in UTC
      block.("github.com/a/kite", "2026-12-14 00:10", "2026-12-14 00:15", 300), # a five-minute visit
      block.("github.com/a/kite", "2026-12-16 09:00", "2026-12-16 09:02", 120),
      block.("github.com/a/orbit", "2026-12-15 10:00", "2026-12-15 11:00", 3000),
      block.("github.com/a/notes", "2026-12-16 10:00", "2026-12-16 11:00", 3000), # no goal
      block.("github.com/a/kite", "2026-12-06 23:30", "2026-12-06 23:50", 1200), # the Sunday before last week
      block.("github.com/a/kite", "2026-12-08 09:00", "2026-12-08 09:10", 600), # last week
      block.("github.com/a/kite", "2026-12-10 09:00", "2026-12-10 09:15", 900) # last week, after today's weekday
    ]
    got = Dashboard.goals(blocks, { "github.com/a/orbit" => 2, "github.com/a/kite" => 3, "github.com/a/new" => 1 }, zone: zone, now: at.("2026-12-16 12:00"))
    assert_equal "2026-12-14", got["week"]
    assert_equal [
      { "key" => "github.com/a/kite", "name" => "kite", "goal" => 3, "days" => [300, 0, 120, 0, 0, 0, 0], "last_days" => [0, 600, 0, 900, 0, 0, 1200] },
      { "key" => "github.com/a/orbit", "name" => "orbit", "goal" => 2, "days" => [0, 3000, 0, 0, 0, 0, 0], "last_days" => [0] * 7 },
      { "key" => "github.com/a/new", "name" => "github.com/a/new", "goal" => 1, "days" => [0] * 7, "last_days" => [0] * 7 }
    ], got["goals"], "the project worked on last first, and a goal without time yet last"
  end

  CASES.each do |c|
    test c["name"] do
      o = c["options"]
      got = view(Dashboard.summary(Dashboard.blocks(c["blocks"]), totals: c["totals"], range: o["range"], project: o["project"].presence,
        pick: o["pick"].presence && [o["pick"], o["span"]], zone: Dashboard.zone(c["tz"]), now: Helios.parse_time(c["now"])))
      c["expect"].each { |k, want| want.nil? ? assert_nil(got[k], k) : assert_equal(want, got[k], k) }
    end
  end
end
