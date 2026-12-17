require "test_helper"

# The hourly check asks GitHub about each claimed commit. A commit is often
# pushed after the site first sees it, so one GitHub doesn't have yet is asked
# about again, and the copy an amend or rebase leaves behind reads as replaced.
class GitTest < ActiveSupport::TestCase
  test "a commit pushed after a check is found later, and the copy an amend left is replaced" do
    user = Auth.save_user("hca-#{SecureRandom.hex(4)}", "U#{SecureRandom.hex(5).upcase}", "Ada")
    key = "github.com/ada/#{SecureRandom.hex(4)}"
    t0 = (Helios.now_ms - 40 * 86_400_000).div(1000) * 1000
    kept, amended = "a" * 40, "b" * 40
    Git.remember(user.id, key, [
      { "sha" => amended, "t" => t0, "added" => 5, "removed" => 0, "seen" => t0 },
      { "sha" => kept, "t" => t0 + 400, "added" => 6, "removed" => 0, "seen" => t0 + 60_000 }
    ])

    pushed = []
    asked = []
    real = Http.method(:get)
    Http.define_singleton_method(:get) do |url, **|
      sha = url[%r{/commits/(\w+)\z}, 1]
      asked << sha if sha
      if url.end_with?("/repos/#{key.delete_prefix("github.com/")}") then Http::Response.new(200, {}, "{}")
      elsif sha && pushed.include?(sha) then Http::Response.new(200, {}, JSON.generate(commit: { author: { date: Helios.iso(t0) } }, author: { login: "ada" }))
      else Http::Response.new(404, {}, "{}")
      end
    end
    ENV["GITHUB_TOKEN"] = "test"
    commits = -> { Git.project_commits(user.id)[key][:commits].to_h { |c| [c["sha"], c] } }

    Git.check(t0 + 10 * 60_000)
    assert_equal [false, false], commits.call.values_at(kept, amended).map { |c| c["found"] }

    pushed << kept
    asked.clear
    Git.check(t0 + 2 * 3_600_000)
    assert_equal true, commits.call[kept]["found"], "a commit pushed after the first check is found on a later one"
    assert_equal "ada", commits.call[kept]["login"]
    assert_equal kept, commits.call[amended]["replaced_by"], "the amended copy shares its claimed second with the one GitHub has"
    assert_nil commits.call[kept]["replaced_by"]

    # It was last asked about at 2 hours old, so it waits 2 hours before the next ask.
    asked.clear
    Git.check(t0 + 3 * 3_600_000 + 1)
    refute_includes asked, amended
    Git.check(t0 + 4 * 3_600_000 + 5)
    assert_includes asked, amended

    # A month after the site first saw it, it's left alone.
    asked.clear
    Git.check(t0 + 31 * 86_400_000)
    refute_includes asked, amended
  ensure
    ENV.delete("GITHUB_TOKEN")
    Http.define_singleton_method(:get, real) if real
  end
end
