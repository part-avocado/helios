-- Each computer's work blocks from the last days before its latest sync, read
-- out of its report once when it arrives, so a public profile's week reads
-- this instead of every report. JSON: [[start, end, engaged seconds, project
-- key, project name, "tool,tool"], ...], oldest first. '' until it is filled in.
ALTER TABLE computers ADD COLUMN week TEXT NOT NULL DEFAULT '';
