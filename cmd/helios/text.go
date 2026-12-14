package main

// Every message, prompt, heading, and help line the helios command shows a
// person lives here, grouped by command, so the wording can be changed in one
// place without reading the code that prints it.
//
// Most are format strings: keep each %s, %d, %q, %v, and %w, in the same
// order, when rewording one. A message that ends in \n is printed as is; one
// without is joined into a longer line, or returned as an error. Text that is
// also data, such as hook commands, file names, and what the site reads, is
// not here: changing it would break setups, not reword them.

// Shared across commands.
const (
	txtErrPrefix = "helios:" // before an error that stops a command

	// Flag help shared by several commands.
	txtFlagClaudeDirs = "Claude Code config directories, comma-separated"
	txtFlagCodexDirs  = "Codex home directories, comma-separated"
	txtFlagNoOpen     = "don't open a browser"

	// Nouns passed to plural, which adds an s for any count but 1.
	txtNounSession   = "session"
	txtNounProject   = "project"
	txtNounPrompt    = "prompt"
	txtNounLogFile   = "log file"
	txtNounEvent     = "event"
	txtNounRecord    = "record"
	txtNounProblem   = "problem"
	txtNounMinute    = "minute"
	txtNounOlderLine = "older line"
	txtNounAcpAgent  = "ACP agent"

	// Durations, counts, and times.
	txtMinutes      = "%dm"
	txtHoursMinutes = "%dh%02dm"
	txtAgoMinutes   = "%dm ago"
	txtAgoHours     = "%dh ago"
	txtAgoDays      = "%dd ago"
	txtMillions     = "%.1fM"
	txtThousands    = "%.1fk"
	txtKilobytes    = "%.1f kB"
	txtMegabytes    = "%.1f MB"
	txtNone         = "-" // an empty cell in a table
	txtDayFormat    = "Mon Jan 2"
	txtTimeFormat   = "15:04"

	// The tool table that setup prints.
	txtStatusOK                 = "ok: %s, newest %s"
	txtStatusNotInstalled       = "not installed"
	txtStatusInstalledNoSession = "installed, no sessions"
	txtStatusPluginAdded        = "plugin added, no sessions"
	txtStatusPluginNotAdded     = "installed, no plugin"
	txtStatusHooksAdded         = "hooks added, no sessions"
	txtStatusHooksNotAdded      = "installed, no hooks"
	txtStatusAmpAppOnly         = "app only (cloud threads)"

	// Said while setting up or removing hooks and plugins.
	txtNoTerminal          = "\n  (no terminal to ask in; rerun with -yes to apply)\n"
	txtSkipped             = "Skipped.\n"
	txtSkippedRerun        = "  Skipped. Run `helios setup` to add it later.\n"
	txtDone                = "Done.\n"
	txtCouldNotUpdate      = "  Could not update %s: %v\n"
	txtCouldNotWrite       = "  Could not write %s: %v\n"
	txtCouldNotWriteNL     = "\n  Could not write %s: %v\n"
	txtCouldNotRemove      = "\n  Could not remove %s: %v\n"
	txtRemovedHooksFrom    = "Removed hooks from %s\n"
	txtRemovedHooksFromNL  = "\n  Removed hooks from %s\n"
	txtUpdatedHookPath     = "\n  Updated hook path in %s\n"
	txtNotOurs             = "\n  %s was not made by helios; left it unchanged.\n"
	txtCreatesConfirm      = "  Create %s? [Y/n] "
	txtEditsConfirm        = "  Edit %s? [Y/n] "
	txtNotJSON             = "invalid JSON"
	txtUnknownShape        = "unrecognized format"
	txtUnknownHooksShape   = `unrecognized "hooks" format`
	txtUnknownHooksSetting = `unrecognized "hooks" setting`
	txtGoRun               = "running from `go run`; install helios first"

	// Talking to the site.
	txtServerSaidPrefix = "server said "
	txtServerSaid       = txtServerSaidPrefix + "%s: %s"
	txtServerUnreadable = "could not read the site's response: %w"
	txtCouldNotReach    = "could not reach %s: %w"
	txtSiteAnswered     = "site answered %s"
	txtNoSiteTime       = "site sent no time"
)

// helios, the timeline (main.go).
const (
	// The commands people run. hook and relay are left out: tools run them,
	// and the docs cover them.
	txtUsage = `Usage: helios [flags]            show your timeline for the last 7 days

See your time:
  helios -since 30d         look further back
  helios -l                 keep the timeline on screen, updating as you work
  helios dashboard          open your stats in a browser

Set up and check:
  helios setup              find your AI tools and add hooks
  helios setup amp          set up only the tools you name: claude, codex, amp,
                            opencode, antigravity, copilot, cursor, fx, vibe, t3
  helios acp -- AGENT       count an ACP agent that an app such as T3 Code or
                            Zed runs: put this in front of its command
  helios status             show setup and sync status
  helios doctor             find problems and how to fix them
  helios ping               check that this machine's time reaches your site
  helios report             report a problem to the helios team

Your account:
  helios login -server URL  connect this computer to your account
  helios sync               send totals (time, prompts, tokens, lines; never text)
  helios export             save a signed report to upload on your site

Install:
  helios update             install the latest helios
  helios uninstall          remove hooks, plugins, PATH line, and helios

Run ` + "`helios help <command>`" + ` for a command's flags. Docs: https://github.com/part-avocado/helios/tree/main/docs

Flags:
`
	txtFlagClaudeDirsDefault = "Claude Code config directories, comma-separated (default: $CLAUDE_CONFIG_DIR, ~/.claude, ~/.config/claude)"
	txtFlagCodexDirsDefault  = "Codex home directories, comma-separated (default: $CODEX_HOME, ~/.codex)"
	txtFlagSince             = "how far back to look: 24h, 7d, 30d"
	txtFlagJSON              = "print JSON"
	txtFlagVerbose           = "list unreadable log files"
	txtFlagLive              = "live timeline (also -l)"
	txtFlagLiveShort         = "short for -live"
	txtFlagEvery             = "how often -live refreshes"
	txtFlagVersion           = "print version"

	txtUnknownCommand    = "helios: unknown command %q.\n"
	txtDidYouMean        = "Did you mean `helios %s`?\n"
	txtSeeHelp           = "Run `helios help` to list commands.\n"
	txtVersion           = "helios %s\n"
	txtLiveNoJSON        = "-live and -json can't be used together"
	txtBadSince          = "-since %q: use hours or days, such as 24h, 7d, or 90d"
	txtLastBackgroundErr = "\nThe last background %s failed %s. Run `helios doctor` to see why.\n"
	txtSkippedLogs       = "helios: could not read %s (-verbose lists them)\n"

	txtEmptyWindow    = "No activity in the last %s.\n"
	txtEmptyNoLogs    = "Run `helios setup` to check that helios finds your tools.\n"
	txtEmptyTryLonger = "Or look further back: `helios -since 30d`.\n"

	txtBarAnalyzing    = "Analyzing"
	txtBarSessions     = "sessions"
	txtBarProjectWords = "Reading project words"
	txtBarProjects     = "projects"
	txtBarPreparing    = "Preparing records"
	txtBarSending      = "Sending"
	txtBarRecords      = "records"

	txtBlocksHeader     = "TIME\tPROJECT\tACTIVE\tSPAN\tPROMPTS\tTOKENS IN/OUT\tTOOLS"
	txtProjectsHeader   = "PROJECT\tACTIVE\tSESSION TIME\tPROMPTS\tTOKENS IN/OUT\tLINES +/-\tKEPT\tCOMMITTED"
	txtTotalEngaged     = "\nActive: %s (%s, %s)\n"
)

// helios -live (live.go).
const (
	txtLiveHead       = "helios live - last %s - updated %s - every %s - Ctrl+C to quit"
	txtLiveTimeFormat = "15:04:05"
	txtLiveIdle       = "idle"
	txtLiveActive     = "active"
	txtLiveAgo        = "%s ago"
	txtLiveJustNow    = "just now"
	txtLiveStatus     = "%s in %s, last activity %s"
	txtLiveSkipped    = "could not read %s (helios -verbose lists them)"
	txtLiveHidden     = "  … %s hidden; make the window taller or shorten -since"
)

// helios setup (setup.go, adapters.go, amp.go, opencode.go, antigravity.go, vibe.go, hooks.go).
const (
	txtSetupUsage = "Usage: helios setup [flags] [claude] [codex] [amp] [opencode] [antigravity] [copilot] [cursor] [fx] [vibe] [t3]\n" +
		"       Sets up every tool found, or only those named.\n" +
		"       helios setup [claude] [codex] [antigravity] [opencode] -project\n" +
		"       Records time from this repository's cloud sessions: Claude Code on the web,\n" +
		"       Codex cloud, and remote Antigravity or OpenCode.\n" +
		"\n"
	txtFlagYes             = "apply changes without asking"
	txtFlagRemoveHooks     = "remove hooks and plugins, keep helios (helios uninstall removes everything)"
	txtFlagSetupAutoUpdate = "whether to install new releases by itself, checked daily: `on|off` (default on)"
	txtFlagSetupAutoSync   = "whether to sync in the background once logged in: `on|off` (default on)"
	txtFlagProject         = "add hooks to this repository so its cloud sessions record time; commit them after (claude, codex, antigravity, opencode; default all)"

	txtSetupErrPrefix    = "helios setup:"
	txtSetupUnknownTool  = "unknown tool %q; use claude, codex, amp, opencode, antigravity, copilot, cursor, fx, vibe, or t3"
	txtSetupProjectOnly  = "helios setup: -project supports Claude Code, Codex, Antigravity, and OpenCode, not %s\n"
	txtSetupLooking      = "Looking for AI coding tools...\n\n"
	txtSetupUnreadable   = "\n  Skipped %s that could not be read (`helios -verbose` lists them).\n"
	txtSetupJournal      = "\n  Hook journal: %s from %s, in %s\n"
	txtSetupNoGit        = "\n  Note: git not installed; projects are grouped by folder.\n"
	txtSetupNoOpenCode   = "OpenCode not found. If its config is somewhere else, set OPENCODE_CONFIG_DIR.\n"
	txtSetupNoAntigrav   = "Antigravity not found (looked for its settings in %s).\n"
	txtSetupNoFx         = "fx not found. If its folder is somewhere else, set FX_HOME.\n"
	txtSetupNoVibe       = "Mistral Vibe not found. If its folder is somewhere else, set VIBE_HOME.\n"
	txtSetupNoT3         = "T3 Code not found. If its folder is somewhere else, set T3CODE_HOME.\n"
	txtSetupToolNotFound = "%s not found. If its logs are somewhere else, pass -%s-dir.\n"
	txtSetupNoTools      = "No supported tools found. If your logs are somewhere else, pass\n" +
		"-claude-dir or -codex-dir.\n"
	txtSetupDoneRemoved = "Done. helios itself is still installed; `helios uninstall` removes it.\n"
	txtSetupDone        = "Setup complete. Run `helios` to see your timeline.\n"
	txtSetupAuto        = "\nAuto-update: %s. Auto-sync: %s.\n" +
		"Change them with `helios setup -auto-update on|off -auto-sync on|off`; `helios doctor` shows both.\n"
	txtOn             = "on"
	txtOff            = "off"
	txtAutoSyncNoSite = "on, once you run `helios login`"

	// Claude Code's transcript retention.
	txtRetentionUnreadable = "\n  Could not read %s (%v).\n  To keep Claude Code history, set \"cleanupPeriodDays\": %d in it.\n"
	txtRetentionAsk        = "\n  Claude Code deletes transcripts after %d days, which drops older work from your stats.\n" +
		"  Keep them for %d days? This edits %s\n"
	txtRetentionConfirm = "  (backup saved next to it) [Y/n] "
	txtRetentionFailed  = "  Could not update: %v\n"
	txtRetentionUpdated = "  Updated.\n"

	// Claude Code hooks.
	txtClaudeUnreadable  = "\n  Could not read %s (%v); Claude Code hooks not set up.\n"
	txtClaudeSkipped     = "\n  Skipped Claude Code hooks: %v.\n"
	txtClaudeSetupFailed = "\n  Could not set up Claude Code hooks in %s: %v\n"
	txtClaudeInstalled   = "\n  Claude Code hooks: installed (%s)\n"
	txtClaudeAsk         = "\n  Add helios hooks to Claude Code? They save time and folder (never prompt text)\n" +
		"  to %s, so your history outlasts Claude Code's cleanup.\n"
	txtClaudeAdded = "  Added. New Claude Code sessions use them.\n"

	// Codex hooks and notify.
	txtCodexUnreadable   = "\n  Could not read %s (%v); Codex hooks not set up.\n"
	txtCodexSkipped      = "\n  Skipped Codex hooks: %v.\n"
	txtCodexSetupFailed  = "\n  Could not set up Codex hooks in %s: %v\n"
	txtCodexConfirm      = "\n  Add helios hooks to Codex? This edits %s [Y/n] "
	txtCodexAdded        = "  Added. One more step: in Codex, run /hooks and trust helios's hooks; Codex skips them until you do.\n"
	txtCodexInstalled    = "\n  Codex hooks: installed (%s). If Codex hasn't run them, trust them in /hooks.\n"
	txtCodexNotifyAdded  = "  Codex now syncs helios when a turn ends (notify in %s).\n"
	txtCodexNotifyTheirs = "config.toml already has a notify program, so helios left it unchanged. In Codex, trust helios's hooks in /hooks instead."

	// Cursor and Copilot hooks.
	txtCursorSetupFailed = "\n  Could not set up Cursor hooks in %s: %v\n"
	txtCursorInstalled   = "\n  Cursor hooks: installed (%s)\n"
	txtCursorConfirm     = "\n  Add helios hooks to Cursor? This edits %s [Y/n] "
	txtCursorAdded       = "  Added. Restart Cursor to load them.\n"
	txtCopilotRemoved    = "\n  Removed Copilot hooks (%s)\n"
	txtCopilotInstalled  = "\n  Copilot hooks: installed (%s)\n"
	txtCopilotConfirm    = "\n  Add helios hooks to GitHub Copilot? This writes %s [Y/n] "
	txtCopilotAdded      = "  Added. New Copilot sessions use them.\n"

	// fx hooks.
	txtFxSetupFailed = "\n  Could not set up fx hooks in %s: %v\n"
	txtFxSkipped     = "\n  Skipped the fx hooks: %v.\n"
	txtFxInstalled   = "\n  fx hooks: installed (%s)\n"
	txtFxConfirm     = "\n  Add helios hooks to fx? helios already reads fx's sessions; hooks sync each turn as it ends.\n" +
		"  This edits %s [Y/n] "
	txtFxAdded       = "  Added. fx runs them once you trust them with `fx hook trust`.\n"
	txtFxHooksOff    = "installed, but fx's hooks are off; fx's session logs still count"
	txtFxHooksOffFix = "In an fx that has hooks, run `fx config set experimental.hooks true` and `fx hook trust`."
	txtFxTurnOn      = "  fx hooks are off. Turn them on with `fx config set experimental.hooks true`, in an fx that has hooks.\n"

	txtT3SetupFailed = "\n  Could not set up T3 Code in %s: %v\n"
	txtT3Skipped     = "\n  Skipped T3 Code: %v.\n"
	txtT3Counted     = "\n  T3 Code: its Claude Code, Codex, OpenCode, fx, Antigravity, and Mistral Vibe threads count under those tools (%s)\n"
	txtT3Confirm     = "\n  Run T3 Code's %s through helios, so their prompts count? This edits %s [Y/n] "
	txtT3Added       = "  Done. T3 Code picks it up on its own; agents already running count from their next start.\n"
	txtT3Registry    = "  %s from the ACP Registry can't be counted. To count one, add it in T3 Code as a local command\n" +
		"  instead (Settings, Providers, Local ACP command), then rerun `helios setup t3`.\n"

	// Antigravity hooks.
	txtAntigravSkipped     = "\n  Skipped Antigravity hooks: %v.\n"
	txtAntigravSetupFailed = "\n  Could not set up Antigravity hooks in %s: %v\n"
	txtAntigravInstalled   = "\n  Antigravity hooks: installed (%s)\n"
	txtAntigravConfirm     = "\n  Add helios hooks to Antigravity? This edits %s [Y/n] "
	txtAntigravAdded       = "  Added. New Antigravity conversations use them (see Customizations, Hooks).\n"

	// Mistral Vibe hooks.
	txtVibeSkipped     = "\n  Skipped Mistral Vibe hooks: %v.\n"
	txtVibeSetupFailed = "\n  Could not set up Mistral Vibe hooks in %s: %v\n"
	txtVibeInstalled   = "\n  Mistral Vibe hooks: installed (%s)\n"
	txtVibeConfirm     = "\n  Add helios hooks to Mistral Vibe? This edits %s [Y/n] "
	txtVibeAdded       = "  Added. New Vibe sessions use them; restart open ones.\n"
	txtVibeInlineHooks = "its hooks are in a `hooks = [...]` array; write them as [[hooks]] tables and rerun"

	// The Amp plugin.
	txtAmpAppOnly = "\n  Amp app found (%s), but its threads run in Amp's cloud, where helios can't see them.\n" +
		"  To count them, either:\n" +
		"  - Add helios's cloud plugin to Amp (steps on your helios site: Settings, Setup, Amp).\n" +
		"  - Run threads here: in the app, turn on App Settings, Runner, then pick\n" +
		"    \"This Mac\" when you start a thread.\n"
	txtAmpRemoved   = "\n  Removed the Amp plugin (%s)\n"
	txtAmpSkipped   = "\n  Skipped the Amp plugin: %v.\n"
	txtAmpInstalled = "\n  Amp plugin: installed (%s)\n"
	txtAmpNotFound  = "\n  Amp not found. You can add the plugin now; Amp loads it once installed.\n"
	txtAmpAsk       = "\n  Add a helios plugin to Amp? It records time and folder (never prompt text).\n"
	txtAmpUpdated   = "\n  Updated the Amp plugin (%s)\n"
	txtAmpAdded     = "  Added. New Amp threads load it; in open ones, run `plugins: reload`.\n"

	// The OpenCode plugin.
	txtOpenCodeRemoved   = "\n  Removed the OpenCode plugin (%s)\n"
	txtOpenCodeSkipped   = "\n  Skipped the OpenCode plugin: %v.\n"
	txtOpenCodeInstalled = "\n  OpenCode plugin: installed (%s)\n"
	txtOpenCodeAsk       = "\n  Add a helios plugin to OpenCode? It records time and folder (never prompt text).\n" +
		"  Past OpenCode sessions can't be read; time counts from now.\n"
	txtOpenCodeSkippedRerun = "  Skipped. `helios setup opencode` brings it back.\n"
	txtOpenCodeUpdated      = "\n  Updated the OpenCode plugin (%s)\n"
	txtOpenCodeAdded        = "  Added. Restart OpenCode if it doesn't show up.\n"
)

// helios setup -project (setup.go, projectsetup.go).
const (
	txtNotInRepoClaude  = "not in a git repository; run `helios setup claude -project` inside one"
	txtNotInRepo        = "not in a git repository; run `helios setup -project` inside one"
	txtProjectOnlyFor   = "-project supports Claude Code, Codex, Antigravity, and OpenCode"
	txtCouldNotRead     = "could not read %s: %v"
	txtCouldNotSetUpIn  = "could not set up hooks in %s: %v"
	txtCouldNotSetUp    = "could not set up %s: %v"
	txtProjectNoHooks   = "%s has no helios hooks.\n"
	txtProjectClaudeOK  = "Claude Code project hooks: installed (%s)\n"
	txtProjectToolOK    = "%s project hooks: installed (%s)\n"
	txtProjectClaudeAsk = "Add helios hooks to this repository's Claude Code settings? Where HELIOS_KEY\n" +
		"is set (such as a cloud environment), they install helios if needed and\n" +
		"record time. Elsewhere they do nothing.\n"
	txtProjectEditsConfirm = "Edit %s? [Y/n] "
	txtProjectToolConfirm  = "Add helios's %s hooks to this repository? They record time where HELIOS_KEY is set, and do nothing elsewhere. This writes %s [Y/n] "
	txtProjectClaudeAdded  = "Added to %s. Commit it, then add HELIOS_SERVER and HELIOS_KEY as secrets\n" +
		"in the cloud environment. Your own helios hooks won't double count.\n"
	txtProjectToolAdded = "Added to %s. Commit and push it.\n"
)

// helios hook (hooks.go). Only -check prints these; a hook run by a tool stays quiet.
const (
	txtHookPrefix      = "helios hook:"
	txtHookBadTool     = "helios hook: bad tool name %q; use lowercase letters, digits, and dashes\n"
	txtHookNotJSON     = "helios hook: stdin is not a JSON object\n"
	txtHookNotRecorded = "helios hook: not recorded: needs a session_id and an event: prompt, turn_end, session_start, session_end, or edit\n"
	txtHookCheck       = "kind: %s\nrecord: %s\n"
	txtHookCheckStdout = "stdout: %s\n"
)

// helios acp (acp.go). Its stdout is the agent's, so these go to stderr.
const (
	txtAcpUsage = "Usage: helios acp [-tool name] -- <agent command> [args...]\n" +
		"       Runs an ACP agent for an editor or app such as T3 Code or Zed, passes\n" +
		"       everything through unchanged, and records its prompts and turns.\n" +
		"\n"
	txtFlagAcpTool = "the tool name to record the agent's time under (default: from its command)"
	txtAcpPrefix   = "helios acp:"
	txtAcpCounted  = "helios acp: %s is counted from its own logs or hooks; passing it through without recording\n"
)

// helios dashboard (dashboard.go).
const (
	txtDashboardUsage = "Usage: helios dashboard [-addr 127.0.0.1:7878] [-no-open]\n" +
		"       Opens your stats from this computer in a browser. No account needed.\n" +
		"\n"
	txtFlagAddr          = "listen address (localhost only)"
	txtDashboardNotLocal = "-addr %s: localhost only, so your stats stay on this computer"
	txtDashboardURL      = "helios dashboard: %s\n"
	txtDashboardUpdates  = "Refreshes every 30 seconds. Ctrl+C to stop.\n"
	txtForbidden         = "forbidden"
	txtOpenLinkYourself  = "Open that link in your browser.\n"
)

// helios calibrate (calibrate.go).
const (
	txtCalibrateUsage = "Usage: helios calibrate [-since 30d]\n" +
		"       Shows how the gaps between prompts and agent output are counted. Nothing is uploaded.\n" +
		"\n"
	txtFlagCalibrateSince = "only events newer than this"
	txtCalibrateSessions  = "%s. Nothing is uploaded.\n\n"
	txtCalibrateHeader    = "Gap before\tcount\tmedian\t75%\t90%\tover cap\t"
	txtCalibrateGapPrompt = "a prompt"
	txtCalibrateGapAgent  = "agent output"
	txtCalibrateGrid      = "\nActive total by compose cap (rows) and watch cap (columns); * = current:\n"
	txtCalibrateInUse     = "*"
)

// helios export (export.go).
const (
	txtExportUsage = "Usage: helios export [-o stats.json] [-since 365d]\n" +
		"       Writes a signed report to upload on your site, under Settings, Data,\n" +
		"       from a computer that can't reach it.\n" +
		"\n"
	txtFlagExportSince   = "only events newer than this: 30d, 365d"
	txtFlagOut           = "output file (default: standard output)"
	txtExportSigned      = "Signed by account %s. Upload it on your site's Settings page before %s.\n"
	txtExportUntilFormat = "Mon Jan 2 15:04"
	txtKeyDamaged        = "%s is damaged; delete it to make a new account key"
	txtNotSigned         = "not a signed helios file"
	txtSignatureMismatch = "changed after signing (signature mismatch)"
	txtSignedInFuture    = "dated in the future; check your clock"
	txtSignedExpired     = "key expired on %s"
	txtSignedTooLong     = "key is valid longer than helios allows"
)

// helios login (login.go).
const (
	txtLoginUsage = "Usage: helios login -server https://your-site\n" +
		"       Connects this computer to your account with a code you enter on the site.\n" +
		"\n"
	txtFlagLoginServer = "your helios site, such as https://helios.example.org (remembered)"
	txtLoginNameSite   = "no site given. Run `helios login -server https://your-site`,\n" +
		"or copy the exact command from your site's dashboard or Settings, Setup"
	txtLoginConnected = "Connected to %s's account on %s.\n\n"
	txtLoginEnvKey    = "HELIOS_KEY is set, so helios ignores the key this login saved. Unset it, or set it to a sync key from your site's Settings page, then run `helios sync`"
	txtLoginDoctorTip = "\nRun `helios doctor` to check that your time reaches the site.\n"
	txtLoginNoLogin   = "%s has no `helios login` yet; copy the command from its Settings, Setup instead"
	txtLoginBadPage   = "%s sent an unexpected page (%q)"
	txtLoginPrompt    = "To connect this computer (%s), open\n\n    %s\n\nand enter this code:\n\n    %s\n\nWaiting for you to approve it on the site... (Ctrl+C to stop)\n\n"
	txtLoginBadKey    = "%s sent an unrecognized key"
	txtLoginDenied    = "not connected: it was cancelled on the site. Run `helios login` to try again"
	txtLoginExpired   = "not connected: the code timed out. Run `helios login` for a new one"
)

// helios sync (sync.go, records.go).
const (
	txtSyncUsage = "Usage: helios sync [-dry-run] [-force]\n" +
		"       helios sync -server URL -key KEY   the first time, without helios login\n" +
		"       helios sync -auto on|off\n" +
		"       Sends this computer's records to your site: time, prompts, tokens, and lines. Never text.\n" +
		"\n"
	txtFlagSyncServer = "your helios site URL (remembered)"
	txtFlagSyncKey    = "sync key from your site's Settings page (remembered)"
	txtFlagQuiet      = "errors only (used by hooks)"
	txtFlagBackground = "skip if a background sync is running; sync again if a turn ended meanwhile (used by hooks)"
	txtFlagDryRun     = "print records as JSON lines; send nothing"
	txtFlagForce      = "send the past year's records again, rebuilt from this computer's logs, and have the site replace the ones it has. It keeps when each arrived and removes none"
	txtFlagSyncAuto   = "whether hooks sync in the background once this computer is logged in: `on|off` (default on). Off, records from transcripts wait for helios sync"

	txtAutoSyncOn  = "Auto-sync on. Once this computer is logged in, helios syncs in the background when a turn ends, and every 15 minutes while you work. Turn off with `helios sync -auto off`.\n"
	txtAutoSyncOff = "Auto-sync off. Hooks still send each prompt and turn end to the site as it happens, but tokens, lines, and commits wait until you run `helios sync`.\n"

	txtBadServer     = "-server %q: use a URL such as https://helios.example.org"
	txtNoServer      = "no site set; run `helios login -server https://your-site`"
	txtSyncBusy      = "another sync is running"
	txtSyncNotFound  = "no helios site answered at %s (%w). If your site moved, run `helios login -server` with its new address"
	txtDryRunSummary = "Would send %s, and these computer details: %s\nDry run: nothing sent.\n"
	txtSyncSent      = "Sent %s from this computer (%s); %d new.\n"
	txtSyncForced    = "Sent %s from this computer (%s); %d new, %d replaced. The site works out those days again within about 10 minutes.\n"
	txtSyncForceOld  = "This site can't replace records yet: it kept the ones it had and added only the missing ones.\n"
	txtSyncFuture    = "The site rejected %s dated more than 5 minutes ahead of its clock.\n"
	txtSeeDashboard  = "Dashboard: %s/dashboard\n"

	// What a clock that is off does to the person's time.
	txtClockAhead     = "ahead of"
	txtClockBehind    = "behind"
	txtClockSmallSkew = "Your clock is %s %s the site's. The site adjusts for this, but after a clock change, time sent in the next day may not count. Set your clock to update automatically."
	txtClockFarAhead  = "Your clock is %s ahead of the site's. The site rejects time from clocks more than 5 minutes ahead. Set your clock to update automatically."
	txtClockFarBehind = "Your clock is %s behind the site's. From a clock more than 5 minutes behind, some time may not count. Set your clock to update automatically."
)

// helios relay (relay.go, cloud.go).
const (
	txtFlagCount        = "also count cloud threads and sync them"
	txtFlagRelayVerbose = "say what was sent, or why not"
	txtRelayNoKey       = "no sync key; set $HELIOS_KEY"
	txtRelaySent        = "Sent.\n"
	txtRelayFuture      = "The site rejected %s dated more than 5 minutes ahead of its clock. Run `helios sync` to compare clocks.\n"
	txtRelayCounted     = "Cloud threads counted and synced.\n"
	txtNoCloudKey       = "site sent no key for signing cloud threads"
)

// helios doctor and helios status (doctor.go).
const (
	txtDoctorUsage = "Usage: helios doctor\n" +
		"       Checks everything that affects whether your time counts, and says how to fix each problem.\n" +
		"\n"
	txtStatusUsage = "Usage: helios status\n" +
		"       Shows the synced account, each tool's hooks, records waiting to send, and the last sync.\n" +
		"\n"
	txtStatusNeedsFix = "\nSomething needs fixing. Run `helios doctor` for details.\n"
	txtDoctorMarkOK   = "ok"
	txtDoctorMarkNote = "note"
	txtDoctorMarkFix  = "FIX"
	txtDoctorNothing  = "No problems found.\n"
	txtDoctorToFix    = "%s to fix.\n"
	txtAnd            = " and "
	txtIsNot          = "is not"
	txtAreNot         = "are not"

	// What each check is called.
	txtCheckHelios     = "helios"
	txtCheckUpdate     = "Update"
	txtCheckCloud      = "Cloud mode"
	txtCheckSite       = "Site"
	txtCheckClock      = "Clock"
	txtCheckOutbox     = "Outbox"
	txtCheckWaiting    = "Waiting"
	txtCheckLastSync   = "Last sync"
	txtCheckAutoUpdate = "Auto-update"
	txtCheckAutoSync   = "Auto-sync"
	txtCheckLastError  = "Last error"
	txtCheckClaude     = "Claude Code hooks"
	txtCheckCodex      = "Codex hooks"
	txtCheckNotify     = "Codex notify"
	txtCheckCursor     = "Cursor hooks"
	txtCheckCopilot    = "Copilot hooks"
	txtCheckAmp        = "Amp plugin"
	txtCheckOpenCode   = "OpenCode plugin"
	txtCheckFx         = "fx hooks"
	txtCheckVibe       = "Mistral Vibe hooks"

	// What each check found, and what to do about it.
	txtHeliosNoPath      = "%s (%v)"
	txtHeliosFixPath     = "Reinstall with the installer so hooks have a fixed path."
	txtHeliosAt          = "%s at %s"
	txtUpdateOut         = "%s is out"
	txtUpdateFix         = "Run `helios update`."
	txtUpdateFixAuto     = "Auto-update installs it within a day, after your next prompt, or run `helios update`."
	txtAutoUpdateOff     = "off; helios only tells you about new releases"
	txtAutoUpdateOnFix   = "Run `helios setup -auto-update on` to install them by itself."
	txtAutoUpdateNotYet  = "on; first check after your next prompt"
	txtAutoUpdateChecked = "on; last checked %s"
	txtAutoSyncOffNote   = "off; tokens, lines, and commits wait for `helios sync`"
	txtAutoSyncOnFix     = "Run `helios setup -auto-sync on` to sync in the background."
	txtAutoSyncOnNote    = "on; syncs when a turn ends, and every 15 minutes while you work"
	txtUpdateLatestAuto  = "latest; auto-update on"
	txtUpdateLatest      = "latest"
	txtCloudOn           = "on (%s set): hooks send time straight to the site as the source \"cloud\""
	txtCloudOff          = "off: %s is set, but %s %s"
	txtCloudOffFix       = "Add %s as a secret of this environment to send time without signing in. Otherwise this environment counts as a separate source."
	txtSiteNoKey         = "%s is set, but no sync key"
	txtSiteNoKeyCloud    = "Add HELIOS_KEY, a sync key from the site's Settings page, as a secret of this environment."
	txtSiteFixLogin      = "Run `helios login -server %s`."
	txtSiteSignedIn      = "signed in as %s (@%s) on %s"
	txtClockMatches      = "matches the site's"
	txtSiteBadEnvKey     = "%s does not know the sync key in HELIOS_KEY"
	txtSiteBadEnvKeyFix  = "Replace HELIOS_KEY with a sync key from the site's Settings page, or unset it and run `helios login -server %s`."
	txtSiteBadKey        = "%s does not know this computer's sync key"
	txtSiteBadKeyFix     = "Run `helios login -server %s` to reconnect."
	txtSiteOld           = "%s is older than this helios; account and clock not checked"
	txtSiteUnreachable   = "could not reach %s: %s"
	txtSiteUnreachFix    = "Check your connection, then rerun `helios doctor`."
	txtOutboxFull        = "full; new records are dropped"
	txtOutboxFullFix     = "Run `helios relay -verbose` to send what is waiting and see errors."
	txtWaitingRecords    = "%s not sent yet"
	txtWaitingFix        = "Run `helios relay -verbose` to send them and see errors."
	txtWaitingNothing    = "nothing"
	txtLastSyncNever     = "never"
	txtLastSyncFix       = "Run `helios sync`."
	txtLastErrorFailed   = "%s failed %s: %s"
	txtLastErrorFix      = "Run `%s` to see if it still fails."
	txtCodexUntrusted    = "installed, but Codex has not run them in two weeks"
	txtCodexUntrustedFix = "In Codex, run /hooks and trust helios's hooks. Until then, prompts count late."
	txtPluginOld         = "from an older helios"
	txtHookFixSetup      = "Run `helios setup %s`."
	txtHookMissing       = "not installed; prompts count late or not at all"
	txtHookGone          = "point to %s, which is no longer there; nothing is recorded"
	txtHookOther         = "point to another helios, at %s"
	txtHookOtherFix      = "Run `helios setup %s` with the helios you use."
	txtHookInstalled     = "installed"
)

// helios report (problem.go).
const (
	txtReportUsage = "Usage: helios report [-m TEXT] [-dry-run]\n" +
		"       Reports a problem to the helios team through your site, with a short trace from this\n" +
		"       computer to help find it. Never prompt text, keys, or file contents.\n" +
		"\n"
	txtFlagReportMessage = "what went wrong; without it, helios asks"
	txtFlagReportDryRun  = "print what would be sent, and send nothing"
	txtReportAsk         = "What went wrong? Write it, then press Enter on an empty line:\n"
	txtReportEmpty       = "nothing to report: say what went wrong with -m, or type it when asked"
	txtReportNoTerminal  = "no terminal to ask in: say what went wrong with -m"
	txtReportSent        = "Sent. Thanks.\n"
	txtReportOff         = "%s doesn't take reports. Open an issue at https://github.com/part-avocado/helios/issues instead, and paste what `helios report -dry-run` prints"
)

// helios ping (ping.go).
const (
	txtPingUsage = "Usage: helios ping\n" +
		"       Checks that time recorded here reaches your site: the sync key, the clock,\n" +
		"       and whether your agent's hooks have run. Your site's Settings page shows the ping.\n" +
		"\n"
	txtPingSeen           = "Your site saw this ping, from the sync key %q.\n"
	txtCheckSendsAs       = "Sends as"
	txtCheckHooksRan      = "Hooks ran"
	txtSendsAsCloud       = "the source \"cloud\" (%s set): hooks send time straight to the site"
	txtSendsAsComputer    = "this computer, %s"
	txtJustNow            = "just now"
	txtHooksRan           = "%s, %s"
	txtHooksAgain         = "Send your agent a prompt, then run `helios ping` again."
	txtHooksNever         = "not yet on this machine"
	txtHooksNeverCloud    = "never on this machine, so nothing here is counted"
	txtHooksNeverCloudFix = "Run `helios ping` from your agent, not a terminal. If it still fails, add the install line to this environment's setup script, or run `helios setup -project` in the repository and commit it. Then start a new session."
)

// helios update (update.go).
const (
	txtUpdateUsage = "Usage: helios update [-check] [version]\n" +
		"       helios update -auto on|off\n" +
		"       Installs the latest helios, then runs `helios setup`.\n" +
		"       Name a version, such as v0.5.0, to install that one, even if older.\n" +
		"\n"
	txtFlagCheck = "only check for a newer version"
	txtFlagAuto  = "whether to install new releases by itself, checked daily: `on|off` (default on). Off, helios only tells you about them"

	txtFlagUpdateBackground = "look for a release if the daily look is due, and install it if auto-update is on (used by hooks)"

	txtAutoOn          = "Auto-update on. helios checks daily and installs new releases once they pass a checksum and test run. The old binary is kept next to it, ending in .old. Turn off with `helios update -auto off`.\n"
	txtAutoOff         = "Auto-update off. helios still checks daily and tells you about new releases; run `helios update` to install them.\n"
	txtAutoBad         = "%s takes on or off, not %q"
	txtUpdateNoPath    = "%v, then `helios update` keeps it current"
	txtUpdateSetupErr  = "Updated, but setup failed. Run `helios setup` to finish.\n"
	txtUpdateIsLatest  = "helios %s is the latest version."
	txtUpdateIsOut     = "helios %s is out (you have %s). Run `helios update` to install it."
	txtUpdateBadPick   = "%q is not a version; use one such as v0.5.0"
	txtUpdateHavePick  = "helios %s is already installed."
	txtUpdateNoRelease = "no helios release %s; see %s"
	txtUpdateNoReplace = "could not replace %s: %w. If you installed helios with admin rights, update it the same way"
	txtUpdateInstalled = "Installed helios %s, replacing %s (%s)."
	txtUpdateUpdated   = "Updated helios from %s to %s (%s)."
	txtNoSuchRelease   = "no such release"
	txtLatestFailed    = "could not look up the latest version: %w"
	txtLatestAnswered  = "could not look up the latest version: %s answered %s"
	txtLatestNone      = "could not look up the latest version: %s has no release yet"
	txtSumsFailed      = "could not download %s/checksums.txt: server answered %d"
	txtNoAsset         = "this release has no helios for %s/%s"
	txtAssetFailed     = "could not download %s/%s: server answered %d"
	txtChecksumBad     = "the download was corrupted (checksum mismatch). Nothing changed; try again"
	txtDownloadFailed  = "could not download %s: %w"
	txtDownloadTooBig  = "could not download %s: larger than expected"
	txtBarDownloading  = "Downloading"
	txtAutoUpdateErr   = "could not auto-update to %s: %w"
	txtTryTimedOut     = "timed out after 30 seconds"
	txtTryFailed       = "the downloaded helios did not run as %s (%v, said %q); nothing changed"
	txtSelfUpdated     = "helios updated itself from %s to %s. Run `helios setup` to update hooks and plugins. The old binary is kept next to it, ending in .old."
	txtUpdateNotice    = "helios %s is out (you have %s). Run `helios update`."
)

// helios uninstall (uninstall.go).
const (
	txtUninstallUsage = "Usage: helios uninstall [-yes] [-keep-data]\n" +
		"       Removes hooks, plugins, the PATH entry, and this binary.\n" +
		"\n"
	txtFlagUninstallYes = "don't ask; also deletes the data folder unless -keep-data is set"
	txtFlagKeepData     = "keep the data folder"

	txtUninstallIntro = "Removes helios's hooks (Claude Code, Codex, Antigravity, Cursor, Copilot, fx,\n" +
		"Mistral Vibe), its Amp and OpenCode plugins, and the installer's PATH line.\n"
	txtUninstallThenDelete = "Then deletes %s.\n"
	txtUninstallWaiting    = "\n%s not sent yet. To send them first, stop here and run\n" +
		"`helios relay -verbose` and `helios sync`.\n"
	txtUninstallConfirm   = "Uninstall helios? [Y/n] "
	txtUninstallUnchanged = "Nothing changed.\n"
	txtProfileEditFailed  = "\n  Could not edit %s: %v. Delete the lines under %q in it.\n"
	txtProfileRemoved     = "\n  Removed the PATH line from %s\n"
	txtProfileNotFound    = "\n  No installer PATH line for %s in your shell startup files. If you added one, delete it.\n"
	txtKeepDataAsk        = "\nKeep the data folder, %s?\n" +
		"It holds the hook journal and this computer's account key.\n"
	txtKeepDataConfirm   = "Keep it if you might reinstall. [Y/n] "
	txtDataKept          = "\n  Kept %s\n"
	txtDataDeleteFailed  = "\n  Could not delete %s: %v\n"
	txtDataDeleted       = "\n  Deleted %s\n"
	txtUninstallNoBinary = "Almost done: delete the helios binary yourself (%v).\n"
	txtUninstallDone     = "Done. helios is uninstalled.\n"
	txtUninstallWindows  = "Almost done: delete %s after this window closes. Windows can't delete a running program.\n"
	txtUninstallOutro    = "Your data stays on your site. To remove this computer, go to Settings, Sources.\n" +
		"Claude Code's history setting and helios's backups (*.helios-backup) stay in place.\n"
	txtWinPathFailed  = "\n  Could not edit your Path (%v). Remove %s in Settings > Edit environment variables for your account.\n"
	txtWinPathRemoved = "\n  Removed %s from your Path\n"
)
