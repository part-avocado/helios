# The report

`helios` prints the last 7 days. `helios -since 30d` goes further back.

It shows two tables: work blocks, then project totals.

| Column | Meaning |
| --- | --- |
| ENGAGED | Time you spent working with your AI tools. The number that matters. |
| SPAN / SESSION TIME | Clock time from first to last activity. |
| PROMPTS | Prompts that earned time. |
| SKIPPED | Prompts that earned no time. |
| TOKENS IN/OUT | New input tokens the model read (uncached input plus cache writes) and tokens it wrote. Cache reads, where the model rereads the whole conversation on every tool call, are left out because they dwarf the rest; `-json` gives them as `tokens_cached`. |
| TOOLS | AI tools used in the block. |

Flags:

- `-l` or `--live`: stay on screen and update as you work. Ctrl-C quits.
- `-json`: print the report as JSON.

## Project names

A project is named by the first of these it has:

1. its git remote;
2. its repository folder;
3. its working folder.

So one repository adds up across tools and clones.

Folders in your home folder are written as `~/code/app`, and the home folder itself as `home`, so a project name never includes your username.

Older versions named projects by full folder path. Those projects show twice on your site: the old name holds time from before the change, the new name time since. Nothing is counted twice.
