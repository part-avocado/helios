# Quick start

## 1. Install

macOS, Linux, or Git Bash on Windows:

```
curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | sh
```

Windows (PowerShell):

```
irm https://raw.githubusercontent.com/part-avocado/helios/main/install.ps1 | iex
```

## 2. Set up

The installer runs `helios setup`. It lists the tools it found and asks before each change:

- Keep Claude Code transcripts past 30 days.
- Add hooks or plugins to Claude Code, Codex, Amp, OpenCode, Copilot, and Cursor.

Answer yes to each. Details: [helios setup](setup.md).

Then use your tools as usual.

## 3. See your time

### This computer

- `helios`: timeline and project totals.
- `helios dashboard`: charts in your browser.

No account. Nothing leaves your computer.

### Website

All your computers in one place:

1. Open the [dashboard](../site/dashboard.html) and choose **Sign in with Hack Club**. The first sign-in creates your account.
2. Choose **Start setup**, then **Do it yourself**. Run the command shown: the install command again (harmless), then `helios login`.
3. Your terminal prints a code. Type it on the last setup step, check that the computer ID matches your terminal, and choose **Connect**.
4. Repeat on each computer: Settings, Setup, **Add a computer**. Each one then syncs by itself.

Only use Amp in its app or on ampcode.com? No computer needed: see [Amp cloud threads](amp.md#amp-cloud).
