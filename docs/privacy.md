# Privacy

Chat logs and prompt text never leave your computer.

## Read

helios reads timestamps, token counts, line counts, and working folders from your logs, and your commits from each project's git history.

Prompt text is read only in memory, to count recognized words and spot repeats. It is never stored, printed, or uploaded.

From Claude Code's and Codex's logs, and the transcript another tool's turn-end hook names, helios also reads which [skills](skills.md) each turn loaded, and checks them against the skills on this computer. Windsurf writes its transcripts to `~/.windsurf/transcripts` for helios's hook.

From [Zed](zed.md)'s log, helios reads only the lines that say a message was sent, a turn ended, or how many tokens a model call used. Those lines hold no prompt text.

To recognize a project's own words, helios saves the words in its files to the data folder. They stay on this computer.

## Sent

Hooks and plugins, including Amp's cloud plugin, send your site each prompt's time, session, folder, repository, word counts, and a fingerprint for spotting repeats. Never its text.

Hooks and `helios sync` send each skill a turn loaded by name and where it's from: personal, project, or plugin. Never its path, contents, arguments, or a list of installed skills.

`helios sync` sends each of your commits' ID, time, and lines added and removed. Never its message or code. For a GitHub repository, the site asks GitHub whether those commits exist, even if the repository is private.

Each upload names its helios version. `helios sync` also sends the computer's operating system and version, processor architecture, model, core count, and memory rounded to gigabytes, so reviewers can tell your computers apart. Never the computer's name, your username, serial numbers, or network addresses.

**Problem reports** go out only when you send one: **Report a problem** on the site, or `helios report`. The site's sends what you wrote, the page's address without its query, its look, your browser, its recent requests with how long each took, and its recent script errors. The CLI's sends what you wrote, helios's version, the OS, what `helios doctor` finds, recent sync errors, and the end of `sync.log`. Neither sends prompt text, stats, or file contents, and anything that looks like a key is removed. Each becomes an issue in the helios team's Linear, linked to your account; the site keeps only a count, so one account can send 5 a day.

## Kept

- **Records** are kept in R2 for good.
- **Reports** your computers send, with those counts and times, are kept for reviewers.
- **A deleted account's data** stays for reviewers to audit: its name, Slack name, Slack ID, computers and their details, records, reports, project names, and log. Deleting your account stops your sync keys and takes down your public profile, and signing in again starts a new, empty account.
- **Where you signed in from**: each `helios login` keeps the city and country it was asked from.
- **Your public profile** shows your hours, days, and named projects to anyone, unless you make it private.

## Check what's sent

- `helios sync -dry-run` prints the records and computer details the next sync would send, without sending.
- `helios hook -check <tool>` prints what a hook payload on stdin would record.
- `helios report -dry-run` prints the problem report it would send, without sending.
