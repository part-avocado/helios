# How time is counted

Helios estimates time spent working with an AI tool from the timing of prompts, replies and commits. It can't tell whether you watched an agent work or walked away, or whether a commit solved the problem.

## Time around each prompt

Helios reads when each prompt was sent and when the agent replied, never what they said. Between them it counts:

- **Watching the agent work:** the first 3 minutes after a prompt in full, then up to 2 more minutes at half.
- **Reading the reply and writing the next prompt:** up to 5 minutes before each prompt.
- **A prompt sent before the agent replied:** up to 3 minutes.

A session's first prompt gets no writing time, and gaps longer than these limits count only up to them. The site counts at most 16 hours a day.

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

A commit that changes no lines proves nothing. Even one changed line can count. Helios uses the time git gives the commit. The site doesn't require GitHub to confirm it before counting time. Neoadmins and superadmins can [check the evidence](run-server.md#audit).

## Examples

| What you did | Clock time | Counted |
| --- | --- | --- |
| Sent a distinct prompt every 2 minutes for 4 hours; committed nothing | 4h | 1h22m |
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

### A commit after midnight

Start at 22:00. Send 30 prompts 8 minutes apart, each answered in 3 minutes. The last reply arrives at 01:55. With no commit, the first 30 minutes count in full and the remaining 205 at a quarter: **1h 21m 15s**. Midnight doesn't restart the first 30 minutes.

Now add one commit to that project at 00:04. It reaches back to 22:04, and the first 4 minutes were already covered. Another 30 minutes count in full after the commit. The remaining 81 minutes count at a quarter. Both the local counter and site rules v5 and later give **2h 54m 15s**: the site credits 2h to the first day and 54m 15s to the second.

<a id="rules"></a>
## Which rules counted a day?

The [Submissions API](run-server.md#submissions-api) gives each day a `rules` number. These changes build on one another:

| Site rules | What changed |
| --- | --- |
| v3 | Split simultaneous time between projects and cap a day at 16 hours, cutting imported time first. |
| v4 | Count time outside the first 30 minutes and commit coverage at a quarter. |
| v5 | Use neighboring days to finish turns and apply commit credit before splitting time at midnight. Earlier versions could miss credit across that boundary. |
| v6 | Decide whether time was witnessed separately for each project. Round the shares so they add up to the day's totals. |

A sealed day keeps the version that last counted it. When you submit, the site reuses stored totals for interior days and recounts days near the submission boundaries under the current rules. One submission can therefore include several versions. Once submitted, those totals stay frozen, even after a rules change.

<a id="witnessed"></a>
## Witnessed and imported time

For each stretch, the site compares the arrival of **both** records with their timestamps, allowing up to 5 minutes of clock correction. If neither arrived more than 5 minutes late, the stretch is **witnessed**. Otherwise it's **imported** (`unwitnessed_seconds`), as with a first sync or a delayed upload after working offline.

These labels describe delivery. A live agent can run unattended, and an offline session can be productive. If two projects overlap for two minutes and only one was live, each gets one minute. The live project's minute is witnessed and the other is imported. Before v6, both minutes could appear witnessed. Frozen totals won't change.

## What stays on your computer

Progress needs nothing new to leave your computer. Helios matches an agent's edits to your commits on your computer and sends only the commit's ID, time, and line counts, as it already did. Prompts never leave it.

## Where your computer and the site differ

- The site counts commits only in projects with a remote on GitHub or another host, since those are the commits it is sent. Your computer counts commits in any git folder.
- Your computer works across its whole reporting window without a rules number. The site stores daily totals under the [rules above](#rules).
- Only your computer can tell which agent edits were committed. The site goes by commits alone.
