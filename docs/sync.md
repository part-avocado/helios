<a id="server"></a>
# Sync

`helios sync` sends your records to your account on the site: one per prompt and per turn end. A record holds its time, word counts, tokens, and lines. Never its text.

The first sync sends the past year. Later ones send only changes.

## Connect a computer

```
helios login -server https://your-site
```

1. helios prints a code such as `BCDF-GHJK` and opens the site's connect page.
2. Sign in and type the code.
3. Check that the computer ID on the page matches your terminal, then choose **Connect**.

Settings, Setup on the site shows this command with your site filled in, and takes the code on its last step.

helios then saves a sync key for this computer and syncs.

Sync keys:

- A password that lets one computer send your hours to the site.
- One per computer, listed by computer ID under Settings, Setup, Sync keys.
- Revoke one without touching the rest.

Codes:

- Last 10 minutes and work once.
- Must be typed, not followed from a link. So nobody can send you a link that connects their computer to your account.

> [!WARNING]
> Never type a code someone sent you. Allowing a code gives that computer a sync key to your account. The connect page shows the time and origin of each code request.

### No browser

Run this there, then type the code on any other device:

```
helios login -server https://your-site -no-open
```

Or make a sync key: under [Settings](../site/settings.html), Setup, Sync keys, name the key and choose **Make a sync key**. The site shows the command for that computer, key included, once:

```
helios sync -server https://your-site -key tdk_…
```

## After the first sync

helios remembers the server and key. Later, run just `helios sync`.

Hooks also sync in the background when a reply finishes or you stop one:

- **Amp** reports a stopped reply at once.
- **Claude Code** runs no hook on stop. That sync happens at your next prompt or when the session closes.
- **Codex** syncs through its `notify` program at each turn end.

The key only sends records. It can't read or change your account or settings.

If the server says it needs your sync key, run `helios login` again.

## Visibility

On the website, your stats are visible to you and to reviewers. Anyone can see what your [public profile](dashboard.md#profile) shows.

- **Reviewer:** per project, your total and a timeline of work blocks: start, end, prompts, tokens, and lines changed.
- **Neoadmins and superadmins:** everything you synced.

Deleting your account (Settings, Account) removes your stats. Admins keep your Slack ID and a record of what your computers reported, without project names.

## Credit

helios credits nothing. Programs that pay or credit hours read your time through the [Stats API](run-server.md#stats-api) and decide what counts.

To host the site yourself, see [Running a server](run-server.md).
