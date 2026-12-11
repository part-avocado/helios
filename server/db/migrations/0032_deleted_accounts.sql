-- A deleted account keeps its records and log for reviewers, but lets go of
-- the person: their Hack Club Auth ID and Slack ID move aside, so signing in
-- again makes a new account, and a Slack ID names one account at a time.
-- former_slack_id is the Slack ID a deleted account had, for reviewers to find it by.
ALTER TABLE users ADD COLUMN former_slack_id TEXT;
CREATE INDEX users_former_slack ON users (former_slack_id) WHERE former_slack_id IS NOT NULL;
UPDATE users SET former_slack_id = NULLIF(slack_id, ''), slack_id = '', hca_id = 'deleted:' || id || ':' || hca_id
	WHERE deleted_at IS NOT NULL AND hca_id NOT LIKE 'deleted:%';
