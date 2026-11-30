# The dashboard

An activity heatmap, daily totals, projects, tools, and recent work blocks. Open it [on the website](#account) with an account, or [on your computer](#local) without one.

## Graphs

- **Hover** a day, bar, or tool for details.
- **Click a day** or a bar to list its work blocks. On the yearly chart, a bar is a week.
- **Click a project** to filter everything to it. Click it again, or the chip at the top, to clear.

<a id="account"></a>
## Website

The [dashboard on the website](../site/dashboard.html) adds up every computer you code on. Only you and your server's reviewers see it. Your [public profile](#profile) shows a summary to anyone.

1. Open the [dashboard](../site/dashboard.html) and choose **Sign in with Hack Club**. The first sign-in creates your account.
2. Choose **Start setup** and run the command shown. Type the code your terminal prints on the last step and choose **Connect**.
3. Repeat on each computer: Settings, Setup, **Add a computer**.
4. Keep working. The page fills in at the first sync. helios syncs each time a reply finishes or you stop one in Claude Code or Amp. `helios sync` updates it at once.

### Projects

[Projects](../site/projects.html) lists every project. Open one to see it alone. Its page has two settings:

- **Public**: whether your [public profile](#profile) names it.
- **Repositories**: the GitHub repositories linked to it. Add or remove them.

### Settings

[Settings](../site/settings.html) panes:

| Pane | Purpose |
| --- | --- |
| Setup | Connect another computer, set up [Amp cloud threads](amp.md#amp-cloud), and manage sync keys. |
| Profile | Your [public profile](#profile): handle, visibility, and a README badge. |
| Computers | Each synced computer and its last sync. Remove one to drop its hours. |
| Data | Upload a stats file from a computer that can't reach the website: make it with `helios export -o stats.json` and upload within 7 days. Or download your name, Slack ID, handle, and each computer's latest stats as one file. |
| API | Read keys, for a script or another site to read your stats. See [Public API](run-server.md#public-api). |
| Account | Name, Slack ID, and member-since date from Hack Club Auth. Sign out. Delete your account, which removes every computer and all your stats from the site. |

Sync keys:

- A sync key is a password that lets one computer or cloud session send your hours. It can't read your stats.
- Each computer has its own, listed by computer ID. Amp cloud threads use one named "Cloud sessions".
- Revoking one stops only what uses it.

Sign out from the sidebar, or the top-right menu on a narrow window.

A computer syncs to one account. To move it, remove it under Computers first.

<a id="local"></a>
## Local

`helios dashboard` opens the same charts with live data from this computer, refreshed every 30 seconds. No account. It runs on `localhost` only and refuses requests from other sites.

<a id="profile"></a>
## Public profile

Every account has a profile at `/@handle`, open to anyone without sign-in.

- **Shown:** handle, join month, hours in the past year, a year of days, and projects.
- **Never shown:** your name, Slack ID, or any folder on your computer.

### Projects named

- A repository on a public host, such as `github.com/you/site`, is public by default. The profile names it and links its repositories.
- Any other project is only counted among "other projects" until you make it public.

Toggle **Public** on each project's page.

### Handle

Each account starts with a neutral handle, such as `u-3f9a0c12b4d1`, never made from your name. Changing it breaks the old address.

### Profile settings

Under Settings, Profile:

- change your handle;
- make the profile private: turn off **Anyone can see my profile**;
- copy a badge of your hours for a README, linked to your profile.

A private profile answers "no such profile", like a banned or deleted account. Its address doesn't reveal that the account exists.

<a id="verification-keys"></a>
## Verification keys

Every sync and export carries a verification key: an Ed25519 signature by your account over the report's numbers, its creation time, and its expiry. Change anything and the key no longer matches.

The website refuses a report that:

- has no key, or a key that doesn't match;
- is over 7 days old;
- is dated in the future, or holds activity after its creation time.

Each computer's key is made at its first sync or export and kept as `account.key` in helios's data folder. Settings lists computers by that key's ID, such as `td-4283292a8f76`.

> [!WARNING]
> Verification proves a file wasn't edited after `helios export` made it. The account key lives on your computer, so a file alone can't prove the numbers are real. For hours that count, [sync](sync.md).
