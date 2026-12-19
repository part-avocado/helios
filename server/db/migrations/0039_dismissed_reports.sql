-- A neoadmin or superadmin can dismiss a flagged log row: its flagged goes
-- back to 0, so it counts and shows as never flagged to reviewers, and who
-- dismissed it and when are kept here for neoadmins and superadmins. Rows
-- already archived keep the same two fields in their archive.
ALTER TABLE account_log ADD COLUMN dismissed_by TEXT; -- Slack ID
ALTER TABLE account_log ADD COLUMN dismissed_at INTEGER; -- Unix milliseconds
