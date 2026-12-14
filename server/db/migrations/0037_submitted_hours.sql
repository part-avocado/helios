-- Submitted hours: one project's time, frozen when the person submits it on
-- the site (Submissions). Each covers from the project's previous submission,
-- or its first record, to submitted_at. Reviewers and programs read these, not
-- the person's logged time. Once a submission exists, a forced sync can no
-- longer change any record dated before it. The records it counted are in
-- storage at records_key, outside the person's own prefix, so deleting the
-- account keeps them. Times are Unix milliseconds. (The submissions table is
-- the earlier submit flow, kept untouched since 0b20584.)
CREATE TABLE submitted_hours (
	id TEXT PRIMARY KEY, -- random; the last part of the link the person hands a program
	user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	project_key TEXT NOT NULL,
	project_name TEXT NOT NULL,
	from_t INTEGER NOT NULL, -- 0 for a project's first submission
	submitted_at INTEGER NOT NULL,
	-- Time whose records reached the site within 5 minutes of the time they
	-- claim, and time imported later, such as a first sync's history.
	witnessed_seconds INTEGER NOT NULL,
	unwitnessed_seconds INTEGER NOT NULL,
	prompts INTEGER NOT NULL,
	-- JSON: [[YYYY-MM-DD, witnessed s, unwitnessed s, prompts, rules]], rules
	-- being the version of the counting rules that worked the day out (prompt_days.rules).
	-- Submitted hours are never worked out again, under these rules or newer ones.
	days TEXT NOT NULL,
	records INTEGER NOT NULL,
	records_key TEXT NOT NULL,
	records_sha256 TEXT NOT NULL -- of the records' text before compression
);
CREATE INDEX submitted_hours_user ON submitted_hours (user_id, project_key, submitted_at);
