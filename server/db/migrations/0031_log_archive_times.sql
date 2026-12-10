-- When the first and last row of each log archive arrived, so a reviewer's
-- search for a span of time skips archives outside it without reading them.
-- NULL for archives made before this column, which are read to find out.
ALTER TABLE log_archives ADD COLUMN first_at INTEGER;
ALTER TABLE log_archives ADD COLUMN last_at INTEGER;
-- JSON: the IDs of the computers the archive's rows name, so a reviewer can
-- pick a removed computer without reading it. NULL for archives made before
-- this column; their unchecked keys stand in.
ALTER TABLE log_archives ADD COLUMN computers TEXT;
