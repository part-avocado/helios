# Amp

> [!WARNING]
> Amp plugins are in beta with limited support. Stats may be inaccurate and YSWS submissions may fail. Codex and Claude Code are more reliable because they save logs locally.

Amp stores threads on its servers. To count threads on this computer, run `helios setup` or `helios setup amp`. This installs `~/.config/amp/plugins/helios.ts`. Start a new thread or run `plugins: reload` in an open thread.

The plugin records thread starts, prompts, and thread ends and syncs them to your site. Other computers need their own setup. For [Amp for Web](https://ampcode.com) or your phone, use the cloud plugin.

<a id="amp-cloud"></a>
## Amp cloud threads

The Amp app and [ampcode.com](https://ampcode.com) use a separate plugin, [`helios-cloud.ts`](https://github.com/part-avocado/helios/blob/main/amp/helios-cloud.ts). It runs in the cloud without a local install or a computer left on.

### Install

1. Open [Settings](../site/settings.html#amp-cloud), Setup, **Amp app or ampcode.com**.
2. Choose **Make the key**. Copy it now. It only appears once.
3. Paste the prompt below the key into any Amp thread.
4. When Amp asks for `HELIOS_KEY`, paste the key **only in the private box**. Keep it out of the thread.

### The key

Amp uses the key to send your hours and read back your cloud events. It can't sign in or change your account.

Find "Cloud sessions" in Settings, Setup, Sync keys. **Making a new key disables the old one.** Update `HELIOS_KEY` in Amp. To stop tracking, revoke the key.

### Manual install

To set up Amp without the prompt, add these in Amp settings:

| Item | Where | Value |
| --- | --- | --- |
| `helios-cloud.ts` | Personal plugins | [Plugin file](https://github.com/part-avocado/helios/blob/main/amp/helios-cloud.ts), unchanged |
| `HELIOS_SERVER` | Secrets & Env Vars, environment variable | Your site's address, such as `https://helios.partavocado.cc` |
| `HELIOS_KEY` | Secrets & Env Vars, secret | Your sync key |

<a id="amp-cloud-check"></a>
### Check

Send a prompt in a new thread in the Amp app or on ampcode.com. When Amp finishes, reload [Settings](../site/settings.html). Look for a last-used time under Setup, Sync keys and "Cloud sessions" under Sources. Check your time on the dashboard.

| Problem | Fix |
| --- | --- |
| Key says "never used" | Check all three names and values above, then start a new thread. Missing settings log `helios: not counting this cloud thread`. |
| Key used but "Cloud sessions" missing | Finish or stop the turn. The first record may take longer while the plugin downloads helios. |
| Tracking stopped | If the key was replaced or revoked, make a new one in Settings, Setup, **Amp app or ampcode.com**. Update `HELIOS_KEY` in Amp. |
| Local thread missing | Install the local plugin with `helios setup amp`. |

### What it sends

The plugin downloads helios and verifies its checksum. At each prompt and turn end, helios sends the time, thread, folder, repository, and prompt word counts and fingerprint. Your site keeps these events for a year.

At turn end, helios also sends token counts, lines added and removed, and commit details as in `helios sync`. Reviewers can see commits in graphs and check them against GitHub. helios never sends prompt text or code.

### How it counts

When a turn finishes or you stop it, helios reads your cloud events from the site and updates the dashboard. Overlapping time counts once. All threads share one source, "Cloud sessions". Days start at midnight UTC.

### Threads on your Mac

In the Mac app, turn on App Settings, Runner. Choose **This Mac** when starting a thread. The local plugin counts it.

<a id="agent-prompt"></a>
## Set up with a prompt

1. On the dashboard or in Settings, Setup, choose **Start setup**, or **Add one** if you already have a source.
2. Choose **On my computer**, then **Let your agent do it**.
3. Paste the prompt into Claude Code, Codex, or Amp. It includes your server address and no key.

The agent installs helios and runs `helios setup -yes` and `helios login`. Enter the code it shows in the last setup step on your site.
