-- Each person's Slack display name, which the site shows wherever it names
-- them. It is looked up by Slack ID when they sign in, with their picture
-- (see app/models/avatar.rb). NULL until it is found. users.name keeps the
-- name Hack Club Auth gives, for reviewers' records and the person's export.
ALTER TABLE users ADD COLUMN slack_name TEXT;
