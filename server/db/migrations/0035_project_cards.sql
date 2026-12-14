-- Project cards, at /c/{id}: one project's time and the days it was worked
-- on, which its owner shares as a link or an image. A card exists only once
-- its owner makes it, and works whether their profile is public or not.
-- Making it again after removing it gives a new link, so an old one stays dead.
CREATE TABLE project_cards (
	id TEXT PRIMARY KEY, -- in the link: 12 random lowercase letters and digits
	user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	project_key TEXT NOT NULL,
	caption TEXT NOT NULL DEFAULT '', -- the owner's own words, such as "Fixed double jump"
	zone TEXT NOT NULL DEFAULT 'UTC', -- the owner's time zone, which decides the days on the card
	created_at INTEGER NOT NULL,
	UNIQUE (user_id, project_key)
);
