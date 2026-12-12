-- The theme experiment a person picked in Settings: '' for the site as it is,
-- or the name of a folder in site/themes, such as 'sato'. Every page is
-- marked with it (Pages.serve), from the row that says who is signed in.
ALTER TABLE users ADD COLUMN look TEXT NOT NULL DEFAULT '';
