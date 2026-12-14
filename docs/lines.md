# Lines of code

## Report columns

Per project:

| Column | Meaning |
| --- | --- |
| **AGENT LINES** | Lines agents changed. |
| **KEPT** | Lines agents added that later appeared in your commits. |
| **COMMITTED** | Lines your own commits added. |

Lines are compared by hash. The code itself isn't kept.

## Commits

Each sync sends one record per commit of yours, in each project with a git remote: the SHA, author time, and lines added and removed. Never the message or code.

Commits don't earn time.

## GitHub check

Once an hour, the site asks GitHub which of your commits in public repositories exist, so reviewers can spot one GitHub doesn't have.

For each commit GitHub has, the review app also:

- shows the linked GitHub account;
- flags it if its time differs from GitHub's author date, which means the time was changed.

Commits in private repositories show as not checked.

The check needs the site's [`GITHUB_TOKEN`](run-server.md#settings) setting. Without it, the review app says so.
