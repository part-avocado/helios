<a id="server"></a>
# Sync

`helios sync` sends your records to your account on the site: one per prompt and one per turn end. A record holds the time, word counts, tokens, and lines. Never any text.

Each sync also sends a few details of the computer, which reviewers see next to it: the operating system and its version, the processor's architecture, model, and core count, and the memory in whole gigabytes. Never its name, your username, serial numbers, or network addresses. `helios sync -dry-run` prints them.

The first sync sends the past year. Later syncs send only what changed.

## Connect a computer

```
helios login -server https://your-site
```

1. helios prints a code such as `BCDF-GHJK` and opens the site's connect page.
2. Sign in and type the code.
3. Check the source ID on the page matches your terminal, then choose **Connect**.

helios saves a sync key for this computer and syncs. Settings, Setup on the site shows this command with your site filled in.

A code lasts 10 minutes, works once, and must be typed. A link can't connect a computer, so nobody can send you one that connects their computer to your account.

> [!WARNING]
> Never type a code someone sent you. It would give their computer a sync key to your account. The connect page shows when and where each code was requested.

### Sync keys

A sync key is a password that lets one computer send your hours. It can only upload: it can't read or change your account or settings. Each source has its own, listed by source ID under Settings, Setup, Sync keys. Revoke one without affecting the rest.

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

helios syncs by itself once you log in, so your dashboard stays current. Hooks start a sync in the background, and nothing waits for it:

- **When a reply finishes or you stop one.** Turns that end while a sync runs share the next one.
- **Every 15 minutes while you work**, at your prompts, even if no turn ends.

How each tool reports a stopped reply:

- **Amp** syncs a stopped reply at once.
- **Claude Code** has no hook for stopping, so that sync happens at your next prompt or when the session closes.
- **Codex** syncs through its `notify` program at each turn end.

Each time it sends only what changed. A sync that fails tries again at the next turn end, or within 15 minutes. Hooks fire only while you use a coding tool, so every day you work gets synced, and a day without work has nothing new to send. On a computer that isn't logged in, hooks don't sync.

To sync by hand, run `helios sync`. helios remembers the server and key.

### Turn off automatic sync

```
helios setup -auto-sync off
```

`helios sync -auto off` does the same. Hooks still send each prompt and turn end to the site as it happens, so the site can count it. Tokens, lines, and commits wait until you run `helios sync`. `-auto-sync on` turns it back on. `helios doctor` shows whether it's on.

If the server asks for your sync key, it was revoked. Run `helios login` again.

<a id="force"></a>
## Refresh everything

```
helios sync -force
```

A forced sync rebuilds this computer's records from its logs and hook journal and sends the past year again, as the first sync did. `--force` works too. The site replaces each record it already has with the one sent, then works out every day they fall on again. Your dashboard shows the result within about 10 minutes.

Use it after a helios update that counts something differently, such as how sessions map to projects, to apply it to past days.

A forced sync can't count time twice or lose any:

- **Each record keeps when it first reached the site**, so time it saw as it happened stays witnessed.
- **A record replaces the one with the same time and session**, so nothing counts twice.
- **Records this computer can no longer rebuild stay.** These include sessions whose logs were deleted and other computers' records.

A forced sync of a year can take several minutes. A site from before forced syncs only adds missing records, and `helios sync -force` says so. `helios sync -force -dry-run` prints everything it would send.

## Who sees your stats

- **You.** Everything.
- **Reviewers.** Per project, your total and your work blocks: start, end, prompts, tokens, and lines changed.
- **Your site's admins** ([neoadmins and superadmins](run-server.md#review-app)). Everything you synced.
- **Anyone.** What your [public profile](dashboard.md#profile) shows.

Deleting your account (Settings, Account) stops your sync keys and takes down your profile. Reviewers keep everything it sent. If you sign in again, you start with a new, empty account.

## Credit

helios doesn't credit hours. Programs that pay or credit hours read your time through the [Stats API](run-server.md#stats-api) and decide what counts.

To host the site yourself, see [Running a server](run-server.md).
