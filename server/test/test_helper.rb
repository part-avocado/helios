ENV["RAILS_ENV"] ||= "test"
require "tmpdir"
# Each run has a database and storage folder of its own.
TEST_DIR = Dir.mktmpdir("helios-test-")
ENV["DATABASE_PATH"] = File.join(TEST_DIR, "db.sqlite3")
ENV["STORAGE_PATH"] = File.join(TEST_DIR, "objects")
ENV["D1_BRIDGE_URL"] = ""
require_relative "../config/environment"
require "rails/test_help"

Schema.migrate!
Minitest.after_run { FileUtils.rm_rf(TEST_DIR) }
