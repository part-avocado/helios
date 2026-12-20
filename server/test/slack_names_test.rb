require "test_helper"

# The site names people by their Slack username, which only Slack itself
# gives. cachet gives a display name, or the real name, so its name is never
# used. An account made before SLACK_TOKEN was set gets its username from the
# hourly work.
class SlackNamesTest < ActiveSupport::TestCase
  test "people are named by their Slack username, filled in once a token is set" do
    slack_id = "U#{SecureRandom.hex(5).upcase}"
    real = Http.method(:get)
    Http.define_singleton_method(:get) do |url, **|
      if url == "https://slack.test/api/users.info?user=#{slack_id}"
        Http::Response.new(200, {}, JSON.generate(ok: true, user: { name: "ada.l", real_name: "Ada Lovelace", profile: { display_name: "Countess" } }))
      elsif url == "https://cachet.test/users/#{slack_id}"
        Http::Response.new(200, {}, JSON.generate(displayName: "Ada Lovelace", imageUrl: "https://avatars.slack-edge.com/ada_512.png"))
      else real.call(url)
      end
    end
    ENV["AVATAR_LOOKUP"] = "https://cachet.test"
    ENV["SLACK_API"] = "https://slack.test/api"
    ENV["SLACK_TOKEN"] = ""

    slack = Avatar.find(slack_id)
    assert_nil slack[:name], "cachet's name is a display name or the real name, not the username"
    assert_equal "https://avatars.slack-edge.com/ada_512.png", slack[:picture]
    user = Auth.save_user("hca-#{SecureRandom.hex(4)}", slack_id, "Ada Lovelace", slack[:picture], slack[:name])
    assert_equal [0, 0], Avatar.fill_names, "without a token there is no username to find"

    ENV["SLACK_TOKEN"] = "xoxb-test"
    Avatar.fill_names
    assert_equal "ada.l", Auth.load("u.id = ?2", user.id).slack_name
  ensure
    Http.define_singleton_method(:get, real) if real
    %w[AVATAR_LOOKUP SLACK_API SLACK_TOKEN].each { |k| ENV.delete(k) }
  end
end
