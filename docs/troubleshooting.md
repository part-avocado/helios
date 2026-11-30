# Troubleshooting

Start with `helios doctor`. It checks the common causes below and prints a fix for each problem.

## “No Claude Code, Codex, or Amp sessions found”

- Run `helios setup` to see where helios looked.
- Logs somewhere else, such as inside WSL on Windows? Pass `-claude-dir` or `-codex-dir`.
- Last session over a week ago? Try `-since 30d`.

## “helios: command not found”

Open a new terminal so the PATH change applies. On Windows, the PowerShell window you installed from already works; restart any others.

## “skipped N log files that could not be read”

Usually a tool is still writing them. `helios -verbose` lists them. The rest of the report is fine.

## My time doesn't show on the site

1. Run `helios status` to see the synced account, records waiting to send, and the last sync.
2. Not connected? On the site, open Settings, Setup, and follow the steps.
3. On the site, open Settings, Computers. If this computer is missing, run `helios sync` and read its output.

If the server asks for your sync key, it was revoked. Run `helios login` again.

## My Amp cloud threads aren't counted

See [Check](amp.md#amp-cloud-check). The “Cloud sessions” key under Settings, Setup shows whether Amp reached your site.

## “Your clock is N minutes ahead of (or behind) the site's”

Your computer's clock is off. `helios sync` warns at 2 minutes. Turn on automatic time in your system's date and time settings, then sync again.

## My hours look too low or too high

[Open an issue](https://github.com/part-avocado/helios/issues) with your ENGAGED time and how long you think you worked.
