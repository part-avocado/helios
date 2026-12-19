<a id="server"></a>
# Sync

`helios sync` sends your records to your account on the site: one per prompt and one per turn end. A record holds the time, word counts, tokens, lines, and the names of the [skills](skills.md) a turn loaded. Never prompt text or code.

Each sync also sends the computer's details, which reviewers see: operating system and version, processor architecture, model, and core count, and memory in whole gigabytes. Never its name, your username, serial numbers, or network addresses. `helios sync -dry-run` prints them.

The first sync sends the past year. Later syncs send only what changed.

## Connect a computer

```
helios login -server https://your-site
```

1. helios prints a code such as `BCDF-GHJK` and opens the site's connect page.
2. Sign in and type the code.
3. Check the source ID matches your terminal, then choose **Connect**.

helios saves a sync key for this computer and syncs. Settings, Setup on the site shows this command with your site filled in. Without `-server`, and with no site remembered, `helios login` signs in to `https://helios.partavocado.cc`.

A code lasts 10 minutes, works once, and must be typed. A link can't connect a computer, so nobody can send you one that connects their computer to your account.

> [!WARNING]
> Never type a code someone sent you. It would give their computer a sync key to your account. The connect page shows when and where each code was requested.

### Sync keys

A sync key lets one computer send your hours. It can also read your hours, but can't sign in or change your account or settings. Each source has its own, listed by source ID under Settings, Setup, Sync keys. Revoking one doesn't affect the rest.

### No browser

Run this, then type the code on any other device:

```
helios login -server https://your-site -no-open
```

Or make a sync key: under [Settings](../site/settings.html), Setup, Sync keys, name it and choose **New sync key**. The site shows the command, key included, once:

```
helios sync -server https://your-site -key tdk_…
```

<a id="auto-sync"></a>
## After the first sync

Once you log in, hooks sync in the background:

- **When a reply finishes or you stop one.**
- **Every 15 minutes while you work**, at your prompts.

Claude Code has no hook for stopping a reply, so that sync happens at your next prompt or when the session closes. Codex syncs through its `notify` program at each turn end.

A failed sync tries again at the next turn end, or within 15 minutes. A computer that isn't logged in doesn't sync.

To sync by hand, run `helios sync`. helios remembers the server and key.

### Turn off automatic sync

```
helios setup -auto-sync off
```

`helios sync -auto off` does the same. Hooks still send each prompt and turn end as it happens, so time still counts. Tokens, lines, and commits wait until you run `helios sync`. `-auto-sync on` turns it back on.

If the server asks for your sync key, it was revoked. Run `helios login` again.

<a id="force"></a>
## Refresh everything

```
helios sync -force
```

A forced sync rebuilds this computer's records from its logs and hook journal and sends the past year again. `--force` works too. The site replaces the records it has and recounts those days. Your dashboard updates within about 10 minutes.

Use it after a helios update that counts something differently, to apply it to past days.

A forced sync can't count time twice or lose any:

- **Records keep when they first reached the site**, so time seen as it happened stays witnessed.
- **A record replaces the one with the same time and session**, so nothing counts twice.
- **Records this computer can no longer rebuild stay**, such as sessions whose logs were deleted and other computers' records.
- **Submitted hours are locked.** Records dated before your latest [submission](dashboard.md#submit) stay as they are, and `helios sync -force` says how many it kept.
- **Every change is logged.** Your site's admins see each forced sync that changed a record, flagged when it moved time to another project.

A year can take several minutes. An older site only adds missing records, and `helios sync -force` says so. `helios sync -force -dry-run` prints everything it would send.

## Who sees your stats

- **You.** Everything.
- **Reviewers.** The hours you [submit](dashboard.md#submit): per project and day, witnessed and imported time apart.
- **Your site's admins** ([neoadmins and superadmins](run-server.md#review-app)). Everything you synced.
- **Anyone.** What your [public profile](dashboard.md#profile) shows.

Deleting your account doesn't delete what it sent: reviewers keep it. Signing in again starts a new, empty account.

## Credit

helios doesn't credit hours. To claim them, [submit](dashboard.md#submit) a project's hours and give the program the link. Programs read submissions through the [Submissions API](run-server.md#submissions-api) and decide what counts.

To host the site yourself, see [Running a server](run-server.md).
