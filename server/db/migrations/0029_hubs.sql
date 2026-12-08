-- What each account's UserHub Durable Object kept in its own storage, now
-- that the site runs on Rails: the working copy of the records of days not
-- yet sealed, the days not yet written to object storage, the sealed days
-- read back for a late record, and the hub's own settings (its upload
-- bucket, pinned offset, clocks, and record counts). Times are Unix
-- milliseconds.
CREATE TABLE hub_recs (
	user_id INTEGER NOT NULL,
	computer TEXT NOT NULL,
	tool TEXT NOT NULL,
	session TEXT NOT NULL,
	event TEXT NOT NULL,
	t INTEGER NOT NULL,
	arrived INTEGER NOT NULL,
	day TEXT NOT NULL,
	rec TEXT NOT NULL, -- the record as JSON, as it is written to the day's file
	PRIMARY KEY (user_id, computer, tool, session, event, t)
);
CREATE INDEX hub_recs_day ON hub_recs (user_id, day);
CREATE INDEX hub_recs_t ON hub_recs (user_id, t);

CREATE TABLE hub_dirty (
	user_id INTEGER NOT NULL,
	day TEXT NOT NULL,
	since INTEGER NOT NULL, -- when its oldest unwritten record arrived
	PRIMARY KEY (user_id, day)
);

CREATE TABLE hub_loaded (
	user_id INTEGER NOT NULL,
	day TEXT NOT NULL,
	PRIMARY KEY (user_id, day)
);

CREATE TABLE hub_meta (
	user_id INTEGER NOT NULL,
	k TEXT NOT NULL,
	v TEXT NOT NULL,
	PRIMARY KEY (user_id, k)
);

-- Logins started per address, and wrong codes typed per person, in a
-- minute, which a Cloudflare rate limit counted before.
CREATE TABLE rate_limits (
	key TEXT NOT NULL,
	window INTEGER NOT NULL, -- the minute, as Unix milliseconds / 60000
	n INTEGER NOT NULL,
	PRIMARY KEY (key, window)
);
