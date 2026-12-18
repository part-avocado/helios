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

Or install the [desktop app](desktop-app.md).

## 2. Set up

The installer runs `helios setup`, which signs you in to your helios site, making your account if you're new, then makes these changes without asking:

- Keep Claude Code transcripts past 30 days.
- Add hooks or plugins to Claude Code, Codex, Amp, OpenCode, Antigravity, Mistral Vibe, Copilot, Cursor, Gemini CLI, Qwen Code, Windsurf, Cline, Zed, Trae, Kiro, Junie, Kilo Code, Augment, Factory Droid, Qoder, Crush, fx, and T3 Code.

Then work as usual. See [helios setup](setup.md).

## 3. See your time

On this computer:

- `helios`: timeline and project totals.
- `helios dashboard`: charts in your browser.

On the site, for all your sources:

1. Open the [dashboard](../site/dashboard.html) and choose **Sign in with Hack Club**.
2. Choose **Start setup**, **On my computer**, then **Do it yourself**, and run the command shown. Or choose **Let your agent do it** and paste the prompt into your agent.
3. Type the code your terminal prints and choose **Continue**. Check the source ID matches, then choose **Connect**.
4. On each other computer: Settings, Setup, **Add one**.

Only use Amp in its app or on ampcode.com? See [Amp cloud threads](amp.md#amp-cloud). Agents on a remote machine: see [Remote sessions](cloud.md).

Something not counting? Run `helios doctor`, then see [Troubleshooting](troubleshooting.md).
