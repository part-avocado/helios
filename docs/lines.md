# Lines of code

## Commits

At each sync, helios sends your site one record per commit of yours, in each project with a git remote. A record holds the SHA, author time, and lines added and removed. Never the message or code.

Commits earn no time.

## GitHub check

Your profile links a public repository's latest commits. Once an hour the site asks GitHub which of them exist, so a reviewer can spot a claimed commit GitHub doesn't have.

For each commit GitHub has, the review app also:

- shows the linked GitHub account;
- marks it if its claimed time differs from GitHub's author date. The SHA pins that date, so a difference means the time was changed after the commit.

A private repository's commits show as not checked.

The check needs a `GITHUB_TOKEN` secret on the Worker. Without one, the review app says so.

## Report columns

Per project:

| Column | Meaning |
| --- | --- |
| **AGENT LINES** | Lines agents changed. |
| **KEPT** | Agent-added lines that later turned up in your commits. |
| **COMMITTED** | Lines your own commits added. |

The code itself is not kept.
