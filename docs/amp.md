# Amp

> [!WARNING]
> Amp plugins are in beta, with limited support. Your data may be inaccurate, and submitting to YSWSes may fail. Tools that write logs to *your disk*, like Codex and Claude Code, are far more reliable.

Amp keeps threads on its servers, so helios can't read them from your computer. Instead, `helios setup` (or `helios setup amp`) writes a plugin to `~/.config/amp/plugins/helios.ts`.

The plugin records each thread's start, prompts, and end, and syncs to your site. It only covers Amp running **on this computer**, not on another computer, [Amp for Web](https://ampcode.com), or your phone.

To load it, start a new Amp thread, or run `plugins:reload` in an open one.

<a id="amp-cloud"></a>
## Cloud threads

Threads started in the Amp app or on [ampcode.com](https://ampcode.com) run in Amp's cloud, where the local plugin can't see them. A second plugin, [`helios-cloud.ts`](https://github.com/part-avocado/helios/blob/main/amp/helios-cloud.ts), runs inside your cloud threads and counts them. No computer needs to be on, and you don't need helios installed anywhere.

### Install

1. Open [Setup](https://helios.partavocado.cc/settings.html) and select "Be agentic".
2. Open **Amp cloud threads** ([direct link](../site/settings.html#amp-cloud)) and choose **Make a key for Amp cloud**. Copy the key: it's shown once.
3. Copy the prompt under the key and paste it into any Amp thread.
4. When Amp asks for `HELIOS_KEY`, paste the key. Amp asks in a private box, so the key stays out of the thread.

### The key

A sync key lets Amp send your hours to your site. It can't read your stats.

- It's listed under Settings, Setup, Sync keys, as “Cloud sessions”.
- Making a new key stops the old one. Set the new one as `HELIOS_KEY` in Amp.
- To stop counting, revoke it.

### Manual install

The prompt has Amp add three things to your Amp settings. To add them yourself:

| Item | Where in Amp | Value |
| --- | --- | --- |
| `helios-cloud.ts` | Your personal plugins | [The file](https://github.com/part-avocado/helios/blob/main/amp/helios-cloud.ts), unchanged. |
| `HELIOS_SERVER` | Secrets & Env Vars, as an environment variable | Your site's address, such as `https://helios.partavocado.cc`. |
| `HELIOS_KEY` | Secrets & Env Vars, as a secret | The key. |

<a id="amp-cloud-check"></a>
### Check

1. Start a new thread in the Amp app or on ampcode.com, send a prompt, and wait for Amp to finish.
2. Reload [Settings](../site/settings.html). You should see:

- Setup, Sync keys: the “Cloud sessions” key has a last-used time.
- Computers: an entry named “Cloud sessions”.
- Dashboard: the time.

If not:

| Problem | Fix |
| --- | --- |
| The key says “never used”. | Amp isn't running the plugin, or the plugin has no key. Check the three items above, with those exact names, then start a new thread. If a value is missing, the plugin only logs `helios: not counting this cloud thread`. |
| The key was used, but there's no “Cloud sessions” under Computers. | Time counts when a turn ends or you stop it, so wait for the turn. A new thread also downloads helios first, which can delay its first record. |
| It worked, then stopped. | The key was replaced or revoked. Make a new one under **Amp cloud threads** and set it as `HELIOS_KEY` in Amp. |
| A thread on your own computer isn't counted. | This plugin only runs in Amp's cloud. Local threads need the local plugin: `helios setup amp`. |

### What it sends

The plugin downloads helios and checks its checksum. helios runs at each prompt and when Amp finishes, and each run sends your site one line:

- **Every line:** time, thread, folder, repository, and the prompt's word counts and fingerprint. Never its text.
- **When Amp finishes:** also the turn's tokens and the lines its edits added and removed. Never the code.

Your site keeps these lines for a year.

At each turn end helios also sends your commits in the thread's repository, as `helios sync` does. They show in the review app's graphs and can be checked against GitHub.

### How it counts

When a turn ends or you stop it, helios in that thread reads back all your cloud lines from your site, counts them with the usual rules, and syncs the result.

- Time when several threads ran at once counts once.
- All cloud threads show as one computer: “Cloud sessions”.

> [!NOTE]
> Cloud time reaches your dashboard when a turn ends or you stop it. Days split at midnight UTC, because a cloud thread doesn't know your time zone.

### Threads on your Mac

The Mac app can run threads on your Mac instead of the cloud: open App Settings, Runner, turn it on, and pick “This Mac” when starting a thread. The local plugin records those.

<a id="agent-prompt"></a>
## Set up with a prompt

Your agent can set helios up for you.

1. On the dashboard, or under Settings, Setup, choose **Start setup** (or **Add a computer** if you already have one).
2. Choose **Let your agent do it**.
3. Paste the prompt into Claude Code, Codex, or Amp. Your server is already filled in.

The agent installs helios, runs `helios setup -yes` (an agent can't answer setup's questions), and runs `helios login`. Type the code it shows on the last setup step. The prompt holds no key, so nothing secret enters the thread.
