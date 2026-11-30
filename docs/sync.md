<a id="server"></a>
# Sync

`helios sync` sends your records to your account on the site: one per prompt and one per turn end. A record holds the time, word counts, tokens, and lines. Never any text.

The first sync sends the past year. Later syncs send only what changed.

## Connect a computer

```
helios login -server https://your-site
```

1. helios prints a code such as `BCDF-GHJK` and opens the site's connect page.
2. Sign in and type the code.
3. Check the computer ID on the page matches your terminal, then choose **Connect**.

helios saves a sync key for this computer and syncs. Settings, Setup on the site shows this command with your site filled in.

A code lasts 10 minutes, works once, and must be typed. A link can't connect a computer, so nobody can send you one that connects their computer to your account.

> [!WARNING]
> Never type a code someone sent you. It would give their computer a sync key to your account. The connect page shows when and where each code was requested.

### Sync keys

A sync key is a password that lets one computer send your hours. It can only upload: it can't read or change your account or settings. Each computer has its own, listed by computer ID under Settings, Setup, Sync keys. Revoke one without affecting the rest.

### No browser

Run this, then type the code on any other device:

```
helios login -server https://your-site -no-open
```

Or make a sync key: under [Settings](../site/settings.html), Setup, Sync keys, name it and choose **Make a sync key**. The site shows the command, key included, once:

```
helios sync -server https://your-site -key tdk_…
```

## After the first sync

helios remembers the server and key, so later just run `helios sync`.

Hooks also sync in the background when a reply finishes or you stop one:

- **Amp** syncs a stopped reply at once.
- **Claude Code** has no hook for stopping, so that sync happens at your next prompt or when the session closes.
- **Codex** syncs through its `notify` program at each turn end.

If the server asks for your sync key, it was revoked. Run `helios login` again.

## Who sees your stats

- **You.** Everything.
- **Reviewers.** Per project, your total and your work blocks: start, end, prompts, tokens, and lines changed.
- **Neoadmins and superadmins.** Everything you synced.
- **Anyone.** What your [public profile](dashboard.md#profile) shows.

Deleting your account (Settings, Account) removes your stats. Admins keep your Slack ID and a record of what your computers reported, without project names.

## Credit

helios doesn't credit hours. Programs that pay or credit hours read your time through the [Stats API](run-server.md#stats-api) and decide what counts.

To host the site yourself, see [Running a server](run-server.md).
