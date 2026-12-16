-- ConnectionKit: how an outside review platform reads the hours people
-- submitted (submitted_hours), and nothing of their logged time. Times are
-- Unix milliseconds. Scopes are JSON arrays of names from ConnectionKit::SCOPES.

-- One platform each, with its own client ID (CK_CLIENT_ID). Anyone with an
-- account can make one and asks for scopes; a neoadmin or superadmin grants
-- them. Its keys read only what is granted now.
CREATE TABLE ck_platforms (
	id TEXT PRIMARY KEY, -- the client ID: ck_ and random characters
	owner_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	url TEXT NOT NULL DEFAULT '', -- the platform's website, for staff to check
	requested TEXT NOT NULL DEFAULT '[]', -- scopes the owner asks for
	granted TEXT NOT NULL DEFAULT '[]', -- scopes staff allow
	granted_by TEXT, -- Slack ID
	granted_at INTEGER,
	archived_at INTEGER, -- while set, its keys read nothing
	created_at INTEGER NOT NULL
);
CREATE INDEX ck_platforms_owner ON ck_platforms (owner_id);

-- People who manage a platform's keys beside its owner, by Slack ID, so they
-- can be added before they first sign in.
CREATE TABLE ck_collaborators (
	platform_id TEXT NOT NULL REFERENCES ck_platforms (id) ON DELETE CASCADE,
	slack_id TEXT NOT NULL,
	added_at INTEGER NOT NULL,
	PRIMARY KEY (platform_id, slack_id)
);
CREATE INDEX ck_collaborators_person ON ck_collaborators (slack_id);

-- A platform's keys (CK_CLIENT_KEY), each with its own scopes. Only a key's
-- hash is kept. A rotated key keeps working until expires_at.
CREATE TABLE ck_keys (
	id INTEGER PRIMARY KEY,
	platform_id TEXT NOT NULL REFERENCES ck_platforms (id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	scopes TEXT NOT NULL,
	hash TEXT NOT NULL UNIQUE, -- SHA-256 of the key
	hint TEXT NOT NULL, -- how the key starts
	created_by TEXT NOT NULL, -- Slack ID
	created_at INTEGER NOT NULL,
	expires_at INTEGER,
	last_used_at INTEGER
);
CREATE INDEX ck_keys_platform ON ck_keys (platform_id);
