# The dashboard

A timeline of the day by tool, an activity heatmap, daily totals, projects, tools, and recent work blocks. Use it [on the site](#account) with an account, or [on your computer](#local) without one.

## Graphs

- **Hover** a day, bar, or tool for details.
- **Click a day** or bar to list its work blocks and show that day on the timeline. On the yearly chart, a bar is a week.
- **Click a project** to show only that project. Click it again, or the chip at the top, to clear.

<a id="account"></a>
## Website

The [dashboard on the site](../site/dashboard.html) adds up all your computers. Only you and your server's reviewers can see it. Your [public profile](#profile) shows a summary to anyone.

1. Open the [dashboard](../site/dashboard.html) and choose **Sign in with Hack Club**. This creates your account.
2. Choose **Start setup** and run the command shown. Type the code your terminal prints and choose **Connect**.
3. On each other computer: Settings, Setup, **Add a computer**.
4. Keep working. The page fills in after the first sync. helios syncs each time a reply finishes, or when you stop one in Claude Code or Amp. Run `helios sync` to update now.

### Projects

[Projects](../site/projects.html) lists every project. Open one to see it alone and change:

- **Public**: whether your [public profile](#profile) names it.
- **Repositories**: the GitHub repositories linked to it.

### Settings

[Settings](../site/settings.html) has these panes:

| Pane | Purpose |
| --- | --- |
| Setup | Connect another computer, set up [Amp cloud threads](amp.md#amp-cloud), and manage sync keys. |
| Profile | Your [public profile](#profile): handle, visibility, and a README badge. |
| Computers | Each synced computer and its last sync. Remove one to drop its hours. |
| Data | Upload a stats file from a computer that can't reach the site: make it with `helios export -o stats.json` and upload it within 7 days. Or download your name, Slack ID, handle, and each computer's latest stats as one file. |
| API | Read keys, for a script or another site to read your stats. See [Public API](run-server.md#public-api). |
| Account | Name, Slack ID, and join date from Hack Club Auth. Sign out. Delete your account, which removes all your computers and stats from the site. |

A sync key is a password that lets one computer or cloud session send your hours. It can't read your stats. Each computer has its own, listed by computer ID; Amp cloud threads use one named "Cloud sessions". Revoking one stops only what uses it.

Sign out from the sidebar, or the top-right menu on a narrow window.

A computer syncs to one account. To move it to another, remove it under Computers first.

<a id="local"></a>
## Local

`helios dashboard` opens the same charts with live data from this computer, refreshed every 30 seconds. No account needed. It serves `localhost` only and refuses requests from other sites.

<a id="profile"></a>
## Public profile

Every account has a profile at `/@handle` that anyone can see without signing in.

- **Shown:** handle, join month, hours in the past year, a year of days, and projects.
- **Shown unless you turn it off:** your Slack picture.
- **Never shown:** your name, Slack ID, or any folder on your computer.

### Picture

The site looks up your picture from the Hack Club Slack each time you sign in. You see it in the menu and sidebar. Your profile shows it too, unless you turn off **Show my Slack picture on my profile** under Settings, Profile. **Update from Slack** looks it up again after you change it there. The picture is served from the site, so visitors' browsers never contact Slack.

### Which projects it names

- A repository on a public host, such as `github.com/you/site`, is public by default. The profile names it and links it.
- Other projects are only counted under "other projects" until you make them public.

Toggle **Public** on each project's page.

### Handle

Each account starts with a random handle, such as `u-3f9a0c12b4d1`, never based on your name. Changing it breaks the old address.

### Profile settings

Under Settings, Profile, you can:

- change your handle;
- make the profile private: turn off **Public profile**;
- show or hide your Slack picture;
- copy a badge of your hours for a README, linked to your profile.

A private profile answers "no such profile", the same as a banned or deleted account, so its address doesn't reveal that the account exists.

<a id="verification-keys"></a>
## Verification keys

Every sync and export is signed with your account's key (Ed25519). The signature covers the report's numbers, when it was made, and when it expires. Change anything and it no longer matches.

The site refuses a report that:

- is unsigned, or its signature doesn't match;
- is over 7 days old;
- is dated in the future, or has activity after it was made.

Each computer makes its key at its first sync or export and keeps it as `account.key` in the data folder. Settings lists computers by that key's ID, such as `td-4283292a8f76`.

> [!WARNING]
> A signature only proves a file wasn't edited after `helios export` made it. The key lives on your computer, so a file alone can't prove the numbers are real. For hours that count, [sync](sync.md).
