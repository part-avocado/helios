-- users.slack_name now holds the person's Slack username, which only Slack
-- itself gives (with a SLACK_TOKEN). The names kept so far came from cachet,
-- which gives a display name, or the real name when there is none, so they
-- are cleared and looked up again: at sign-in and hourly
-- (Avatar.fill_names). Deleted accounts keep theirs for reviewers' records.
UPDATE users SET slack_name = NULL WHERE deleted_at IS NULL;
