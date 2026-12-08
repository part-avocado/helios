# Puma runs the site as one process with a pool of threads. Keep it to one
# process (no WEB_CONCURRENCY): each account's records go through its Hub, one
# piece at a time, under a lock in this process, and live views are sockets
# this process holds.
threads_count = ENV.fetch("RAILS_MAX_THREADS", 5)
threads threads_count, threads_count
port ENV.fetch("PORT", 3000)
plugin :tmp_restart
pidfile ENV["PIDFILE"] if ENV["PIDFILE"]
