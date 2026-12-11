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

The installer runs `helios setup`, which asks before each change:

- Keep Claude Code transcripts past 30 days.
- Add hooks or plugins to Claude Code, Codex, Amp, OpenCode, Antigravity, Mistral Vibe, Copilot, and Cursor.

Say yes to each, then use your tools as usual. Details: [helios setup](setup.md).

## 3. See your time

On this computer, with no account (nothing leaves your computer):

- `helios`: timeline and project totals.
- `helios dashboard`: charts in your browser.

On the site, for all your sources:

1. Open the [dashboard](../site/dashboard.html) and choose **Sign in with Hack Club**. This creates your account.
2. Choose **Start setup**, then **Do it yourself**, and run the command shown. Or choose **Let your agent do it** and paste the prompt into your agent.
3. Type the code your terminal prints, check the source ID matches, and choose **Connect**.
4. On each other computer: Settings, Setup, **Add one**.

Only use Amp in its app or on ampcode.com? You don't need a computer: see [Amp cloud threads](amp.md#amp-cloud). Agents in the cloud or on a remote machine: see [Remote sessions](cloud.md).

Something not counting? Run `helios doctor`, then see [Troubleshooting](troubleshooting.md).
