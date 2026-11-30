# The report

`helios` prints the last 7 days. `helios -since 30d` goes further back.

Two tables: work blocks, then project totals.

| Column | Meaning |
| --- | --- |
| ENGAGED | Time you were plausibly involved. The number that matters. |
| SPAN / SESSION TIME | Wall-clock time from first to last activity. |
| PROMPTS | Prompts that counted. |
| SKIPPED | Prompts that earned no time. |
| TOKENS IN/OUT | Tokens the model read (cached included) and wrote. |
| TOOLS | AI tools used in the block. |

Flags:

- `-l` or `--live`: stay on screen and update as you work. Ctrl-C quits.
- `-json`: print the report as data.

## Project names

A project is named by the first of these it has:

1. git remote;
2. repository folder;
3. working folder.

So one repository adds up across tools and clones.

Folders under your home folder are written from it, as `~/code/app`. The home folder itself is `home`. The project key never names your account on the computer.

Older versions used the full folder path as the key. Those projects show twice on your site: the old key holds time before the change, the new key holds time since. No time counts twice.
