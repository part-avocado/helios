# The dashboard

Your day by tool, an activity heatmap, daily totals, projects, tools, [skills](skills.md), and recent work blocks. Use it [on the site](#account) with an account, or [on your computer](#local) without one.

## Graphs

- **Click a day** or bar to list its work blocks. On the yearly chart, a bar is a week.
- **Click a project** to show only that project.

## This week

Compare Monday through today with the same weekdays last week. On Wednesday, for example, both columns cover Monday through Wednesday. Your first week has just one column. Pick a project to narrow the recap. Changing the chart range doesn't change the comparison.

Click a time total to open the full week, or an active day or the longest work block to open that day. The longest block is the one with the most credited time. On the site, each project's goal shows how many days you worked toward it.

<a id="account"></a>
## Website

The [dashboard on the site](../site/dashboard.html) adds up all your sources. Only you and your server's [neoadmins and superadmins](run-server.md#review-app) can see it. Your [public profile](#profile) shows a summary to anyone.

1. Open the [dashboard](../site/dashboard.html) and choose **Sign in with Hack Club**.
2. Choose **Start setup**, **On my computer**, and run the command shown. Type the code your terminal prints, then choose **Continue** and **Connect**.
3. On each other computer: Settings, Setup, **Add one**.
4. Keep working. helios syncs each time a reply finishes or you stop one. Run `helios sync` to update now.

### Projects

[Projects](../site/projects.html) lists every project. Open one to change:

- **Public**: whether your [public profile](#profile) names it.
- **Repositories**: the GitHub repositories linked to it.

<a id="submit"></a>
### Submit hours

When a program asks for your hours, open the project and choose **Submit hours**. helios shows what you're submitting, then gives you a link to paste into the program's form.

- **What's in it:** the project's time since you last submitted it, or all of it the first time, split into witnessed time (reached the site as it happened) and imported time (reached the site later, such as history from your first sync).
- **It's frozen.** Later syncs don't change submitted hours, and a [forced sync](sync.md#force) can't move them to another project.
- **Reviewers see only what you submit**, not your other projects or logged time.

Your submissions and their links are listed under **Submitted hours** on the Projects page.

### Settings

[Settings](../site/settings.html) has these panes:

| Pane | Purpose |
| --- | --- |
| Setup | Add a source, set up [Amp cloud threads](amp.md#amp-cloud), and manage sync keys. |
| Profile | Your [public profile](#profile): handle, visibility, and a README badge. |
| Sources | Each synced source and its last sync. Removing one drops its hours. |
| Data | Download your name, Slack name, Slack ID, handle, and each source's latest stats as one file. |
| API | Read keys, for a script or another site to read your stats. See [Public API](run-server.md#public-api). |
| Theme | The site's look: Koichi Sato (the default), b2b saas, or Product-style. |
| Account | Slack name, Slack ID, join date, and role. Sign out. Delete your account; reviewers keep its data. |

A sync key lets one source send your hours. It can also read your hours, but can't sign in or change your account. Each source has its own, listed by source ID; Amp cloud threads use one named "Cloud sessions". Revoking one stops only that source.

A source syncs to one account. To move it to another, remove it under Sources first.

<a id="local"></a>
## Local

`helios dashboard` shows the same charts with live data from this computer, refreshed every 30 seconds. No account needed. It serves `localhost` only and refuses requests from other sites.

<a id="profile"></a>
## Public profile

Every account has a profile at `/@handle` that anyone can see.

- **Shown:** handle, join month, hours in the past year, a year of days, and projects.
- **Shown unless you turn it off:** your Slack picture.
- **Never shown:** your name, Slack name, Slack ID, or any folder on your computer.

### Picture

Your picture comes from the Hack Club Slack each time you sign in. To hide it from your profile, turn off **Show my Slack picture on my profile** under Settings, Profile. The site serves the picture itself, so visitors' browsers never contact Slack.

### Which projects it names

- Repositories on a public host, such as `github.com/you/site`, are public by default. The profile names and links them.
- Other projects count under "other projects" until you make them public.

Toggle **Public** on each project's page.

### Handle

Each account starts with a random handle, such as `u-3f9a0c12b4d1`, never based on your name. Changing it breaks the old address.

### Profile settings

Under Settings, Profile, you can:

- change your handle;
- make the profile private: turn off **Public profile**;
- show or hide your Slack picture;
- copy a README badge of your hours.

A private profile answers "no such profile", like a banned or deleted account.

<a id="project-cards"></a>
### Project cards

A card shares one project as a link and an image: its name, its time, the days you worked on it over the last 30 weeks, and a caption if you add one. It works with a private profile, and shows your handle only when your profile is public.

On a project's page, choose **Make card**. Copy the link, or the Markdown to put the image in a README. **Remove card** turns the link off; making it again gives a new link.

<a id="verification-keys"></a>
## Verification keys

Every sync is signed with your account's key (Ed25519). The signature covers the numbers, when they were made, and when they expire.

The site refuses a report that:

- is unsigned, or its signature doesn't match;
- is over 7 days old;
- is dated in the future, or has activity after it was made.

Each computer makes its key at its first sync, saved as `account.key` in the data folder. Settings lists sources by its ID, such as `td-4283292a8f76`.
