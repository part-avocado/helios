# How time is counted

Helios counts time you spend working on a project with an AI tool, and gives full credit to time that leads to progress. Going in circles and leaving an agent running earn little. Your computer and the site use the same rules, and both run the cases on this page as tests.

## Time around each prompt

Helios reads when each prompt was sent and when the agent replied, never what they said. Between them it counts:

- **Watching the agent work:** the first 3 minutes after a prompt in full, then up to 2 more minutes at half.
- **Reading the reply and writing the next prompt:** up to 5 minutes before each prompt.
- **A prompt sent before the agent replied:** up to 3 minutes.

A session's first prompt gets no writing time, and gaps longer than these limits count only up to them. A day counts at most 16 hours.

## Prompts that earn nothing

- A prompt that is mostly words that aren't in a dictionary or in your project's files.
- A third near-copy of one of your last 5 prompts.
- A third short nudge in a row, such as "continue", "try again", or "still broken".

Asking twice is normal, so the first two copies or nudges still count.

## Progress

Commits are progress. On your computer, an agent edit counts as progress too once its lines are committed. Each project counts its own progress:

- **A commit proves the 2 hours before it.** Time you spent on the project in the 2 counted hours before a commit counts in full.
- **The first 30 minutes count anyway.** That is the first 30 counted minutes after a commit, after an hour away from the project, or when you start on it. Short bursts, new problems, and trying something out always count.
- **Everything else counts at a quarter**, until a commit proves it. Your time goes up when you commit.

A commit that changes no lines proves nothing. Commits are counted by the time git gives them. Reviewers see each commit and whether GitHub has it.

## Examples

| What you did | Clock time | Counted |
| --- | --- | --- |
| Re-asked the same bug every 2 minutes for 4 hours; committed nothing | 4h | 1h22m |
| Sent 30 unrelated prompts 8 minutes apart; committed nothing | 3h55m | 1h21m |
| The same 30 prompts, with a commit after each | 3h55m | 3h55m |
| The same 30 prompts, with one commit at the end | 3h55m | 2h51m |
| Hunted one bug for 90 minutes, then committed the fix | 1h32m | 1h32m |
| A prompt every minute, a commit every 20 | 1h59m | 1h59m |
| Read for 13 minutes between prompts, then committed | 2h17m | 1h05m (all the time counted) |
| Three 25-minute sessions, 2 hours apart, never committed | 1h15m | 1h15m |
| Switched projects every 20 minutes, committing before each switch | 2h | 1h54m (all the time counted) |
| The same switching, never committing | 2h | 1h13m |

The cases are in [`internal/timeline/testdata/progress.json`](https://github.com/part-avocado/helios/blob/main/internal/timeline/testdata/progress.json), with the exact seconds.

## What stays on your computer

Progress needs nothing new to leave your computer. Helios matches an agent's edits to your commits on your computer and sends only the commit's ID, time, and line counts, as it already did. Prompts never leave it.

## Where your computer and the site differ

- The site counts commits only in projects with a remote on GitHub or another host, since those are the commits it is sent. Your computer counts commits in any git folder.
- The site works out each day on its own, so a commit made after midnight doesn't prove the evening before on the site. Your computer looks across days.
- Only your computer can tell which agent edits were committed. The site goes by commits alone.
