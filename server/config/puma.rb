# Puma runs the site as one process with a pool of threads. Keep it to one
# process (no WEB_CONCURRENCY): each account's records go through its Hub, one
# piece at a time, under a lock in this process, and live views are sockets
# this process holds.
#
# Most threads spend their time waiting: on the database, which on Cloudflare
# is a trip through the Worker, or on an account's Hub while another of its
# uploads runs. So there are enough of them that pages still find a free one
# while uploads wait.
threads_count = ENV.fetch("RAILS_MAX_THREADS", 16)
threads threads_count, threads_count
# A deploy stops this process before it starts the new one, and the site is
# down in between, so a stop waits for requests in progress for only so long.
# One cut short loses nothing: an upload's records are written in one
# transaction or not at all, and helios sends them again.
force_shutdown_after 10
port ENV.fetch("PORT", 3000)
plugin :tmp_restart
pidfile ENV["PIDFILE"] if ENV["PIDFILE"]
