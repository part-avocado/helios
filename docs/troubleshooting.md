# Troubleshooting

Start with `helios doctor`. It checks the common causes below and prints a fix for each problem.

## “No activity in the last 7d”

- Run `helios setup` to see where helios looked, and which tools have hooks.
- Logs somewhere else, such as inside WSL on Windows? Pass `-claude-dir` or `-codex-dir`.
- Last session over a week ago? Try `-since 30d`.

## “helios: command not found”

Open a new terminal so the PATH change applies. On Windows, the PowerShell window you installed from already works; restart any others.

## “skipped N log files that could not be read”

Usually a tool is still writing them. `helios -verbose` lists them. The rest of the report is fine.

## My time doesn't show on the site

1. Run `helios status` to see the synced account, records waiting to send, and the last sync.
2. Not connected? On the site, open Settings, Setup, and follow the steps.
3. On the site, open Settings, Sources. If this computer is missing, run `helios sync` and read its output.

If the server asks for your sync key, it was revoked. Run `helios login` again.

## My Amp cloud threads aren't counted

See [Check](amp.md#amp-cloud-check). The “Cloud sessions” key under Settings, Setup shows whether Amp reached your site.

## My Claude Code on the web sessions aren't counted

See [Check](claude-code.md#claude-code-web-check). Ask Claude to run `~/.local/bin/helios ping` in the session: it says what is missing.

## “Your clock is N minutes ahead of (or behind) the site's”

Your computer's clock is off. `helios sync` warns at 2 minutes. Turn on automatic time in your system's date and time settings, then sync again.

## Codex prompts count late or not at all

Codex ignores new hooks until you trust them. Open Codex, run `/hooks`, and trust helios's. `helios doctor` flags hooks Codex hasn't run in two weeks.

## “unknown command”

Run `helios help` to list commands, and `helios help <command>`, such as `helios help sync`, for one command's flags.

## My hours look too low or too high

[Open an issue](https://github.com/part-avocado/helios/issues) with your ACTIVE time and how long you think you worked.

## Still stuck

Report it. On the site, choose **Report a problem** in the account menu or the footer. On your computer, run `helios report`. What you write reaches the helios team with a short trace that helps find the cause. Without an account, or on a site that doesn't take reports, open an issue on [GitHub](https://github.com/part-avocado/helios/issues).
