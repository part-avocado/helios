# Troubleshooting

Start with `helios doctor`. It checks the usual causes below and prints a fix for each problem.

## “No Claude Code, Codex, or Amp sessions found”

- Run `helios setup` to see where helios looked.
- Logs elsewhere, such as inside WSL on Windows? Pass `-claude-dir` or `-codex-dir`.
- Last session over a week ago? Try `-since 30d`.

## “helios: command not found”

Open a new terminal so the PATH change applies.

On Windows, the PowerShell window you installed from already has it. Restart other terminals that were open.

## “skipped N log files that could not be read”

`helios -verbose` lists them. Usually a tool is still writing them. The rest of the report is unaffected.

## My time doesn't show on the website

1. Run `helios status`: the synced account, records waiting to send, and the last sync.
2. Not connected? On the site, open Settings, Setup, and follow the steps.
3. On the site, open Settings, Computers, which lists each synced computer and its last sync. If this one is missing, run `helios sync` and read its output.

If the server says it needs your sync key, the key was revoked. Run `helios login` again.

## My Amp cloud threads aren't counted

See [Check](amp.md#amp-cloud-check). The “Cloud sessions” key under Settings, Setup shows whether Amp reached your site.

## “Your clock is N minutes ahead of (or behind) the site's”

The site expects each computer's clock to be close to its own. `helios sync` warns at 2 minutes apart.

Turn on automatic time in your system's date and time settings. Then sync again.

## My hours look too low or too high

Compare ENGAGED with how long you think you worked, and [open an issue](https://github.com/part-avocado/helios/issues) with the numbers.
