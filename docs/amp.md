# Amp

> [!WARNING]
> Amp plugins are in beta with limited support. Your data may be inaccurate, and submitting to YSWSes may fail. Codex, Claude Code, and other tools that write files to *your disk* track far more reliably.

Amp keeps threads on its servers, so helios can't read them from your computer. `helios setup` (or `helios setup amp`) writes a plugin to `~/.config/amp/plugins/helios.ts` instead.

The plugin:

- covers Amp running **on this computer**;
- records each thread's start, prompts, and end, and syncs to your site;
- doesn't cover Amp on another computer, [Amp for Web](https://ampcode.com), or your phone.

To load it, start a new Amp thread, or run `plugins:reload` in an open one.

<a id="amp-cloud"></a>
## Cloud threads

Threads started in the Amp app or on [ampcode.com](https://ampcode.com) run on Orbs, which the first plugin can't see. A second plugin, [`helios-cloud.ts`](https://github.com/part-avocado/helios/blob/main/amp/helios-cloud.ts), runs inside your cloud threads and counts them.

No computer needs to be on, and helios needn't be installed anywhere.

### Install

1. Open [Setup](https://helios.partavocado.cc/settings.html) and select "Be agentic".
2. Open **Amp cloud threads** ([direct link](../site/settings.html#amp-cloud)) and choose **Make a key for Amp cloud**. Copy the key: it shows once.
3. Copy the prompt under the key and paste it into any Amp thread.
4. When Amp asks for `HELIOS_KEY`, paste the key. Amp asks in a private box, so the key stays out of the thread.

### The key

A sync key: a password that lets Amp send your hours to your site. It can't read your stats.

- **Location:** Settings, Setup, Sync keys, as “Cloud sessions”.
- **Replace:** a new key stops the old one. Set the new one as `HELIOS_KEY` in Amp.
- **Stop counting:** revoke it.

### Manual install

The prompt has Amp add three things to your Amp settings. To add them by hand:

| Item | Location in Amp | Value |
| --- | --- | --- |
| `helios-cloud.ts` | Your personal plugins | [The file](https://github.com/part-avocado/helios/blob/main/amp/helios-cloud.ts), unchanged. |
| `HELIOS_SERVER` | Secrets & Env Vars, as an environment variable | Your site's address, such as `https://helios.partavocado.cc`. |
| `HELIOS_KEY` | Secrets & Env Vars, as a secret | The key. |

<a id="amp-cloud-check"></a>
### Check

1. Start a new thread in the Amp app or on ampcode.com, send a prompt, and wait for Amp to finish.
2. Reload [Settings](../site/settings.html). Expect all three:

- Setup, Sync keys: the “Cloud sessions” key shows a last-used time.
- Computers: an entry named “Cloud sessions”.
- Dashboard: the time.

Otherwise:

| Symptom | Cause and fix |
| --- | --- |
| The key says “never used”. | Amp isn't running the plugin, or the plugin has no key. Check all three items above, with those exact names, then start a new thread. With a value missing, the plugin only logs `helios: not counting this cloud thread`. |
| Key used, but no “Cloud sessions” under Computers. | Time counts when a turn ends or you stop it. Wait for the turn. A new thread also downloads helios first, which can delay its first record. |
| Worked, then stopped. | The key was replaced or revoked. Make a new one under **Amp cloud threads** and set it as `HELIOS_KEY` in Amp. |
| A thread on your own computer isn't counted. | This plugin runs only in Amp's cloud. Local threads need the first plugin: `helios setup amp`. |

### Data sent

In a cloud thread, the plugin downloads helios and checks it against the release's checksum. It runs helios at each prompt and when Amp finishes. Each run sends your site one line:

- **Every line:** time, thread, folder, repository, and the prompt's word counts and fingerprint. Never its text.
- **When Amp finishes:** also the turn's tokens and the lines its edits added and removed. Never the code.

Your site keeps these lines for a year.

At each turn end helios also sends your commits in the thread's repository, as `helios sync` does. They show in the review app's graphs and can be checked against GitHub.

### Counting

When Amp finishes a turn or you stop it, the helios in that thread:

1. reads all your cloud lines back from your site;
2. counts them with the usual rules;
3. syncs the result.

- Threads that ran side by side are counted together. Overlap counts once.
- All cloud threads show as one entry under Settings, Computers: “Cloud sessions”.

> [!NOTE]
> Cloud time reaches your dashboard when a turn ends or you stop it. Days split at midnight UTC, because a cloud thread doesn't know your time zone.

### Threads on your Mac

The Mac app can run threads on your Mac instead of the cloud. Open App Settings, Runner, turn it on, and pick “This Mac” when starting a thread. The first plugin records those.

<a id="agent-prompt"></a>
## Set up with a prompt

The site can hand setup to your agent.

1. On the dashboard before your first sync, or under Settings, Setup, choose **Start setup** (**Add a computer** once you have one).
2. Choose **Let your agent do it**.
3. Paste the prompt into Claude Code, Codex, or Amp. Your server is filled in.

The agent then:

1. installs helios;
2. runs `helios setup -yes`, adding hooks and the plugin without asking;
3. runs `helios login` and shows a code, which you type on the last setup step;
4. shows the result.

`-yes` matters because an agent can't answer setup's questions. The prompt holds no key, so nothing secret enters the thread.
