require "test_helper"

# Where projects overlap, each project's share keeps the provenance of its own
# records, and the day's witnessed and imported time is its projects' added up.
class TimelineTest < ActiveSupport::TestCase
  DAY = 86_400_000
  H = 3_600_000
  IMPORTED = 3 * DAY

  # turn is a prompt at from seconds and the agent's reply at to seconds,
  # reaching the site as they happen, or days later when imported.
  def turn(session, project, from, to, imported: false)
    late = imported ? IMPORTED : 0
    [[from, true], [to, false]].map { |s, human| { "t" => s * 1000, "arrived" => s * 1000 + late, "tool" => "x", "session" => session, "project" => project, "human" => human } }
  end

  def split(recs) = Timeline.totals(recs, 0, DAY).then { |t| [t[:witnessed], t[:unwitnessed], t[:projects].transform_values { |p| [p[:witnessed], p[:unwitnessed]] }] }

  test "a live project doesn't make an overlapping imported one witnessed" do
    recs = turn("a", "A", 0, 120) + turn("b", "B", 0, 120, imported: true)
    assert_equal [60_000, 60_000, { "A" => [60_000, 0], "B" => [0, 60_000] }], split(recs)
    assert_equal split(recs), split(recs.reverse), "the order records come in changes nothing"
  end

  test "a partial overlap shares only the overlap, each project keeping its own provenance" do
    recs = turn("a", "A", 0, 120) + turn("b", "B", 60, 180, imported: true)
    assert_equal [90_000, 90_000, { "A" => [90_000, 0], "B" => [0, 90_000] }], split(recs)
    assert_equal split(recs), split(recs.reverse)
  end

  test "within a project witnessed time wins, and only that project's share" do
    # A is live for the first minute and imported for two; B is imported for both.
    recs = turn("a1", "A", 0, 60) + turn("a2", "A", 0, 120, imported: true) + turn("b", "B", 0, 120, imported: true)
    assert_equal [30_000, 90_000, { "A" => [30_000, 30_000], "B" => [0, 60_000] }], split(recs)
    assert_equal split(recs), split(recs.reverse)
  end

  test "shares that don't divide evenly still add up to the day, in milliseconds and in seconds" do
    # One second over three projects: a third each, only A's witnessed.
    recs = turn("a", "A", 0, 1) + turn("b", "B", 0, 1, imported: true) + turn("c", "C", 0, 1, imported: true)
    w, u, projects = split(recs)
    assert_equal [333, 667], [w, u]
    assert_equal [w, u], [projects.values.sum { |p| p[0] }, projects.values.sum { |p| p[1] }]
    s = Timeline.seconds(Timeline.totals(recs, 0, DAY))
    assert_equal [0, 1], [s[:witnessed], s[:unwitnessed]]
    assert_equal [0, 1], [s[:projects].values.sum { |p| p[:witnessed] }, s[:projects].values.sum { |p| p[:unwitnessed] }]
  end

  test "a capped day cuts the imported project, not the live one it overlapped" do
    # 18 hours on A live and on B imported at once, every minute of it engaged, and proven by an hourly commit on each.
    work = ->(session, project, imported) { (0...18 * 30).flat_map { |i| turn(session, project, H / 1000 + i * 120, H / 1000 + i * 120 + 60, imported: imported) } }
    commits = (1..19).flat_map { |h| %w[A B].map { |p| { "t" => h * H, "arrived" => h * H, "project" => p, "sha" => "#{p}#{h}", "added" => 1 } } }
    recs = work.("a", "A", false) + work.("b", "B", true) + commits
    # From the first prompt to the last reply, each project holding half.
    half = (539 * 120 + 60) * 1000 / 2
    t = Timeline.totals(recs, 0, DAY)
    assert_equal [half, Timeline::DAY_CAP - half, 2 * half], [t[:witnessed], t[:unwitnessed], t[:uncapped]]
    assert_equal({ "A" => [half, 0], "B" => [0, Timeline::DAY_CAP - half] }, t[:projects].transform_values { |p| [p[:witnessed], p[:unwitnessed]] })
  end

  test "a capped day's projects still add up to it" do
    # 18 hours witnessed, a millisecond more on c, and an hour imported on each: every project is cut by the same odd fraction.
    witnessed = { "a" => 6 * H, "b" => 6 * H, "c" => 6 * H + 1 }
    t = { witnessed: 18 * H + 1, unwitnessed: 3 * H, projects: witnessed.transform_values { |w| { witnessed: w, unwitnessed: H, prompts: 0 } } }
    Timeline.cap_day(t, DAY)
    assert_equal [Timeline::DAY_CAP, 0], [t[:witnessed], t[:unwitnessed]]
    assert_equal [Timeline::DAY_CAP, 0], [t[:projects].values.sum { |p| p[:witnessed] }, t[:projects].values.sum { |p| p[:unwitnessed] }]
    assert_equal 21 * H + 1, t[:uncapped]
  end
end
