-- The last teardrop names become helios: the version a computer reports, and
-- the name the site signs its own staff log entries with.
ALTER TABLE computers RENAME COLUMN teardrop_version TO helios_version;
ALTER TABLE account_log RENAME COLUMN teardrop_version TO helios_version;
ALTER TABLE account_log RENAME COLUMN prev_teardrop_version TO prev_helios_version;
UPDATE staff_log SET by_slack_id = 'helios' WHERE by_slack_id = 'teardrop';
