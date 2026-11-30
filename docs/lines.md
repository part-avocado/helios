# Lines of code

## Report columns

Per project:

| Column | Meaning |
| --- | --- |
| **AGENT LINES** | Lines agents changed. |
| **KEPT** | Lines agents added that later appeared in your commits. |
| **COMMITTED** | Lines your own commits added. |

Lines are compared by hash. The code itself is not kept.

## Commits

At each sync, helios sends your site one record per commit of yours, in each project with a git remote: the SHA, author time, and lines added and removed. Never the message or code.

Commits don't earn time.

## GitHub check

Once an hour, the site asks GitHub which of your claimed commits in public repositories exist. A reviewer can then spot a commit GitHub doesn't have.

For each commit GitHub has, the review app also:

- shows the linked GitHub account;
- flags it if its claimed time differs from GitHub's author date. The SHA fixes that date, so a difference means the time was changed.

Commits in private repositories show as not checked.

The check needs a `GITHUB_TOKEN` secret on the Worker. Without one, the review app says so.
