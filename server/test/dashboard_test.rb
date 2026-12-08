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

  CASES.each do |c|
    test c["name"] do
      o = c["options"]
      got = view(Dashboard.summary(Dashboard.blocks(c["blocks"]), totals: c["totals"], range: o["range"], project: o["project"].presence,
        pick: o["pick"].presence && [o["pick"], o["span"]], zone: Dashboard.zone(c["tz"]), now: Helios.parse_time(c["now"])))
      c["expect"].each { |k, want| want.nil? ? assert_nil(got[k], k) : assert_equal(want, got[k], k) }
    end
  end
end
