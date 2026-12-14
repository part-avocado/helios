# Runs one of the site's crediting rules (server/app/models/timeline.rb) on
# JSON, for scripts/timeline.ts: {"fn": "credit", "args": [...]} on stdin,
# the result as JSON on stdout. Records keep string keys, as the hub keeps
# them; stretches, totals, and day rows have symbol keys, as the site's code
# makes them.
require "json"
require_relative "../../server/app/models/timeline"

sym = ->(v) { JSON.parse(JSON.generate(v), symbolize_names: true) }
stretches = ->(list) { list.map { |s| sym.(s) } }

call = JSON.parse($stdin.read)
args = call["args"]
result =
  case call["fn"]
  when "credit" then Timeline.credit(args[0])
  when "union" then Timeline.union(stretches.(args[0]))
  when "flags" then Timeline.flags(args[0], args[1].map { |d| sym.(d) })
  when "next_clock" then Timeline.next_clock(args[0], args[1], args[2])
  when "next_offset" then Timeline.next_offset(args[0], args[1], args[2])
  when "split_projects" then Timeline.split_projects(args[0].transform_values { |l| stretches.(l) })
  when "cap_day"
    t = sym.(args[0].except("projects")).merge(projects: args[0]["projects"].transform_values { |p| sym.(p) })
    Timeline.cap_day(t, args[1])
  when "totals" then Timeline.totals(args[0], args[1], args[2])
  when "blocks" then Timeline.blocks(args[0], args[1], args[2])
  when "constants" then { RULES: Timeline::RULES, DAY_CAP: Timeline::DAY_CAP }
  else raise "no such rule: #{call["fn"]}"
  end
print JSON.generate(result)
