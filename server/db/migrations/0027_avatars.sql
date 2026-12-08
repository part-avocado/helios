-- Profile pictures, from the person's Hack Club Slack account. Hack Club Auth
-- gives no picture, so it is looked up by Slack ID when they sign in (see
-- src/avatar.ts) and served from this site, never linked to directly.

-- The address of their Slack picture, or NULL when there is none.
ALTER TABLE users ADD COLUMN avatar_url TEXT;
-- Whether their public profile shows it: yes unless its owner turns it off
-- in Settings. They always see it themselves.
ALTER TABLE users ADD COLUMN avatar_public INTEGER NOT NULL DEFAULT 1;
