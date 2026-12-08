-- Input read back from the prompt cache, kept apart from tokens_in as the
-- CLI's reports keep it. Days written before this have 0.
ALTER TABLE prompt_days ADD COLUMN tokens_cached INTEGER NOT NULL DEFAULT 0;
