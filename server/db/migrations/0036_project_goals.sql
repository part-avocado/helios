-- How many days a week a person wants to work on a project, 1 to 7. NULL is
-- no goal. Any day with active time on the project counts toward it.
ALTER TABLE project_settings ADD COLUMN goal INTEGER;
