# Privacy

Chat logs and prompt text never leave your computer.

## Read

Timestamps, token counts, line counts, and working folders, from your logs.

Prompt text is only scored in memory, to count recognized words. It is never stored, printed, or uploaded.

## Sent

- **Amp's cloud.** The plugin sends your website each prompt's time, thread, folder, repository, and word counts. Never its text.
- **Every other harness.** Its hooks send the same kind of record.

## Kept

- **Records.** Kept in R2 for good.
- **Reports.** Each report your computers send, with those counts and times, kept for reviewers. Deleting your account deletes them.
- **Public profile.** Shows your hours, days, and named projects to anyone, unless you make it private.

## Check

To see exactly what leaves your computer:

- `helios sync -dry-run` prints the records the next sync would send, and sends nothing.
- Pipe a hook payload into `helios hook -check <tool>`.
