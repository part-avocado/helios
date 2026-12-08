require_relative "boot"

require "rails"
require "active_model/railtie"
require "action_controller/railtie"
require "action_view/railtie"
require "rails/test_unit/railtie"

Bundler.require(*Rails.groups)

require_relative "../lib/middleware/guard"
require_relative "../lib/middleware/site_files"

# The helios website: the pages in ../site, sign-in, each person's synced
# stats in SQLite, and every report and record they sent in object storage
# (a folder, or an S3-compatible bucket such as Cloudflare R2).
module HeliosServer
  class Application < Rails::Application
    config.load_defaults 8.1
    config.autoload_lib(ignore: %w[assets tasks middleware])
    # Times are Unix milliseconds throughout, as on the Worker.
    config.time_zone = "UTC"

    # The website's pages, styles, and scripts. The Docker image copies them in.
    config.site_root = Pathname(ENV.fetch("HELIOS_SITE", File.expand_path("../../site", __dir__)))

    # Any host name: the site is reached by whatever address it is deployed under.
    config.hosts.clear
    # Every answer gets its headers from Guard (lib/middleware/guard.rb), not Rails' defaults.
    config.action_dispatch.default_headers = {}
    # Errors are answered by ApplicationController, in plain words, never Rails' error pages.
    config.exceptions_app = ->(env) { [500, { "content-type" => "text/plain; charset=utf-8" }, ["Something broke on our end. Try again in a moment.\n"]] }
    # Answers are never "not modified": they change with the visitor.
    config.middleware.delete Rack::ETag
    config.middleware.delete Rack::ConditionalGet
    # The pages of ../site, and the headers every answer carries.
    config.middleware.insert_before 0, Guard
    config.middleware.insert_after Guard, SiteFiles
    config.public_file_server.enabled = false

    config.cache_store = :memory_store, { size: 64 << 20 }
    config.generators.system_tests = nil
  end
end
