# Privacy

Chat logs and prompt text never leave your computer.

## Read

helios reads timestamps, token counts, line counts, and working folders from your logs.

Prompt text is only read in memory, to count recognized words. It is never stored, printed, or uploaded.

## Sent

Hooks and plugins, including Amp's cloud plugin, send your site each prompt's time, session, folder, repository, and word counts. Never its text.

Each upload names its helios version. `helios sync` also sends the computer's operating system and version, processor architecture, model, and core count, and memory rounded to gigabytes, so reviewers can tell your computers apart. Never the computer's name, your username, serial numbers, or network addresses.

## Kept

- **Records** are kept in R2 for good.
- **Reports** your computers send, with those counts and times, are kept for reviewers.
- **A deleted account's data** stays for reviewers to audit: its name, Slack ID, computers and their details, records, reports, project names, and log. Deleting your account stops your sync keys and takes down your public profile, and signing in again starts a new, empty account.
- **Your public profile** shows your hours, days, and named projects to anyone, unless you make it private.

## Check what's sent

- `helios sync -dry-run` prints the records and computer details the next sync would send, without sending.
- `helios hook -check <tool>` prints what a hook payload on stdin would record.
