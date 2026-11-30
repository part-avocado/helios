# Privacy

Chat logs and prompt text never leave your computer.

## Read

helios reads timestamps, token counts, line counts, and working folders from your logs.

Prompt text is only read in memory, to count recognized words. It is never stored, printed, or uploaded.

## Sent

Hooks and plugins, including Amp's cloud plugin, send your site each prompt's time, session, folder, repository, and word counts. Never its text.

## Kept

- **Records** are kept in R2 for good.
- **Reports** your computers send, with those counts and times, are kept for reviewers. Deleting your account deletes them.
- **Your public profile** shows your hours, days, and named projects to anyone, unless you make it private.

## Check what's sent

- `helios sync -dry-run` prints the records the next sync would send, without sending.
- `helios hook -check <tool>` prints what a hook payload on stdin would record.
