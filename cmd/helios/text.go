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
	txtNoTerminal          = "\n  (no terminal; rerun with -yes)\n"
	txtSkipped             = "Skipped.\n"
	txtSkippedRerun        = "  Skipped\n"
	txtDone                = "Done.\n"
	txtCouldNotUpdate      = "  Could not update %s: %v\n"
	txtCouldNotWrite       = "  Could not write %s: %v\n"
	txtCouldNotWriteNL     = "\n  Could not write %s: %v\n"
	txtCouldNotRemove      = "\n  Could not remove %s: %v\n"
	txtRemovedHooksFrom    = "Removed hooks from %s\n"
	txtRemovedHooksFromNL  = "\n  Removed hooks from %s\n"
	txtUpdatedHookPath     = "\n  Updated hook path in %s\n"
	txtNotOurs             = "\n  Skipped %s: not made by helios\n"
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
	txtServerUnreadable = "could not read site response: %w"
	txtCouldNotReach    = "could not reach %s: %w"
	txtSiteAnswered     = "site answered %s"
	txtNoSiteTime       = "site sent no time"
)

// helios, the timeline (main.go).
const (
	// The commands people run. hook and relay are left out: tools run them,
	// and the docs cover them.
	txtUsage = `Usage: helios [flags]            show your timeline for the last 7 days

Timeline:
  helios -since 30d         look further back
  helios -l                 keep a live timeline on screen
  helios dashboard          open your stats in a browser

Setup:
  helios setup              find your AI tools and add hooks
  helios setup amp          set up only the tools you name: claude, codex, amp,
                            opencode, antigravity, copilot, cursor, gemini,
                            qwen, windsurf, cline, zed, trae, kiro, junie,
                            kilo, augment, droid, qoder, crush, fx, vibe, t3
  helios acp -- AGENT       count an ACP agent (T3 Code, JetBrains); put this before its command
  helios status             show setup and sync status
  helios doctor             find and fix problems
  helios ping               check that your site receives this machine's time
  helios report             report a problem

Account:
  helios login              connect this computer
  helios sync               send totals (never text)

Install:
  helios update             install the latest version
  helios uninstall          remove hooks, plugins, and helios

` + "`helios help <command>`" + ` shows a command's flags. Docs: https://github.com/part-avocado/helios/tree/main/docs

Flags:
`
	txtFlagClaudeDirsDefault = "Claude Code config directories, comma-separated (default: $CLAUDE_CONFIG_DIR, ~/.claude, ~/.config/claude)"
	txtFlagCodexDirsDefault  = "Codex home directories, comma-separated (default: $CODEX_HOME, ~/.codex)"
	txtFlagSince             = "how far back: 24h, 7d, 30d"
	txtFlagJSON              = "print JSON"
	txtFlagVerbose           = "list unreadable log files"
	txtFlagLive              = "live timeline (also -l)"
	txtFlagLiveShort         = "short for -live"
	txtFlagEvery             = "how often -live refreshes"
	txtFlagVersion           = "print version"

	txtUnknownCommand    = "helios: unknown command %q.\n"
	txtDidYouMean        = "Did you mean `helios %s`?\n"
	txtSeeHelp           = "See `helios help`\n"
	txtVersion           = "helios %s\n"
	txtLiveNoJSON        = "-live can't be used with -json"
	txtBadSince          = "-since %q: use 24h, 7d, or 90d"
	txtLastBackgroundErr = "\nBackground %s failed %s. See `helios doctor`\n"
	txtSkippedLogs       = "helios: could not read %s (-verbose lists them)\n"

	txtEmptyWindow    = "No activity in the last %s.\n"
	txtEmptyNoLogs    = "Run `helios setup` to check your tools.\n"
	txtEmptyTryLonger = "Try `helios -since 30d`.\n"

	txtBarAnalyzing    = "Analyzing"
	txtBarSessions     = "sessions"
	txtBarProjectWords = "Reading project words"
	txtBarProjects     = "projects"
	txtBarPreparing    = "Preparing records"
	txtBarSending      = "Sending"
	txtBarRecords      = "records"

	txtBlocksHeader   = "TIME\tPROJECT\tACTIVE\tSPAN\tPROMPTS\tTOKENS IN/OUT\tTOOLS"
	txtProjectsHeader = "PROJECT\tACTIVE\tSESSION TIME\tPROMPTS\tTOKENS IN/OUT\tLINES +/-\tKEPT\tCOMMITTED"
	txtTotalEngaged   = "\nActive: %s (%s, %s)\n"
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
	txtLiveHidden     = "  … %s hidden; enlarge the window"
)

// helios setup (setup.go, adapters.go, amp.go, opencode.go, antigravity.go, vibe.go, hooks.go).
const (
	txtSetupUsage = "Usage: helios setup [flags] [claude] [codex] [amp] [opencode] [antigravity] [copilot] [cursor] [gemini] [qwen] [windsurf] [cline]\n" +
		"         [zed] [trae] [kiro] [junie] [kilo] [augment] [droid] [qoder] [crush] [fx] [vibe] [t3]\n" +
		"       Signs in, then sets up every tool found, or only those named.\n" +
		"       helios setup [claude] [codex] [antigravity] [opencode] -project\n" +
		"       Records this repository's cloud sessions.\n" +
		"\n"
	txtFlagYes             = "apply without asking (default; -yes=false asks before each change)"
	txtFlagSetupServer     = "your helios site, to sign in to (remembered)"
	txtFlagRemoveHooks     = "remove hooks and plugins, keep helios"
	txtFlagSetupAutoUpdate = "install updates automatically: `on|off` (default on)"
	txtFlagSetupAutoSync   = "sync automatically after login: `on|off` (default on)"
	txtFlagProject         = "add hooks for this repository's cloud sessions (claude, codex, antigravity, opencode; default all)"

	txtSetupErrPrefix    = "helios setup:"
	txtSetupUnknownTool  = "unknown tool %q; use claude, codex, amp, opencode, antigravity, copilot, cursor, gemini, qwen, windsurf, cline, zed, trae, kiro, junie, kilo, augment, droid, qoder, crush, fx, vibe, or t3"
	txtSetupProjectOnly  = "helios setup: -project doesn't support %s\n"
	txtSetupLooking      = "Looking for tools...\n\n"
	txtSetupSignIn       = "Sign in to %s to continue. New here? Signing in makes your account.\n\n"
	txtSetupKeyNoSite    = "HELIOS_KEY is set but no site is: set HELIOS_SERVER to the site the key is from, or pass -server URL"
	txtSetupNoKey        = "sign in to %s first: run `helios setup` in a terminal, or set HELIOS_KEY to a sync key from Settings"
	txtSetupUnreadable   = "\n  Could not read %s (`helios -verbose` lists them)\n"
	txtSetupJournal      = "\n  Hook journal: %s from %s, in %s\n"
	txtSetupNoGit        = "\n  No git; projects grouped by folder\n"
	txtSetupNoOpenCode   = "OpenCode not found (set OPENCODE_CONFIG_DIR)\n"
	txtSetupNoAntigrav   = "Antigravity not found in %s\n"
	txtSetupNoFx         = "fx not found (set FX_HOME)\n"
	txtSetupNoVibe       = "Mistral Vibe not found (set VIBE_HOME)\n"
	txtSetupNoTool       = "%s not found\n"
	txtSetupNoT3         = "T3 Code not found (set T3CODE_HOME)\n"
	txtSetupNoPaseo      = "Paseo not found (set PASEO_HOME)\n"
	txtSetupToolNotFound = "%s not found (pass -%s-dir)\n"
	txtSetupNoTools      = "No supported tools found (pass -claude-dir or -codex-dir)\n"
	txtSetupDoneRemoved  = "Done. helios is still installed.\n"
	txtSetupDone         = "Setup complete\n"
	txtSetupAuto         = "\nAuto-update: %s. Auto-sync: %s.\n"
	txtOn                = "on"
	txtOff               = "off"
	txtAutoSyncNoSite    = "on, after `helios login`"

	// Claude Code's transcript retention.
	txtRetentionUnreadable = "\n  Could not read %s (%v). Set \"cleanupPeriodDays\": %d to keep history.\n"
	txtRetentionAsk        = "\n  Claude Code deletes transcripts after %d days.\n" +
		"  Keep them for %d days? This edits %s\n"
	txtRetentionConfirm = "  (with backup) [Y/n] "
	txtRetentionFailed  = "  Could not update: %v\n"
	txtRetentionUpdated = "  Updated.\n"

	// Claude Code hooks.
	txtClaudeUnreadable  = "\n  Skipped Claude Code hooks: could not read %s (%v)\n"
	txtClaudeSkipped     = "\n  Skipped Claude Code hooks: %v.\n"
	txtClaudeSetupFailed = "\n  Could not set up Claude Code hooks in %s: %v\n"
	txtClaudeInstalled   = "\n  Claude Code hooks: installed (%s)\n"
	txtClaudeAsk         = "\n  Add helios hooks to Claude Code? They save time and folder (never prompt text) to %s.\n"
	txtClaudeAdded       = "  Added (new sessions only)\n"

	// Codex hooks and notify.
	txtCodexUnreadable   = "\n  Skipped Codex hooks: could not read %s (%v)\n"
	txtCodexSkipped      = "\n  Skipped Codex hooks: %v.\n"
	txtCodexSetupFailed  = "\n  Could not set up Codex hooks in %s: %v\n"
	txtCodexConfirm      = "\n  Add hooks to Codex? This edits %s [Y/n] "
	txtCodexAdded        = "  Added. Run /hooks in Codex to trust them.\n"
	txtCodexInstalled    = "\n  Codex hooks: installed (%s). Trust them in Codex's /hooks.\n"
	txtCodexNotifyAdded  = "  Codex notify added (%s)\n"
	txtCodexNotifyTheirs = "config.toml already has a notify program; left unchanged. Trust helios's hooks in /hooks instead."

	// Cursor and Copilot hooks.
	txtCursorSetupFailed = "\n  Could not set up Cursor hooks in %s: %v\n"
	txtCursorInstalled   = "\n  Cursor hooks: installed (%s)\n"
	txtCursorConfirm     = "\n  Add hooks to Cursor? This edits %s [Y/n] "
	txtCursorAdded       = "  Added. Restart Cursor.\n"
	txtCopilotRemoved    = "\n  Removed Copilot hooks (%s)\n"
	txtCopilotInstalled  = "\n  Copilot hooks: installed (%s)\n"
	txtCopilotConfirm    = "\n  Add hooks to GitHub Copilot? This writes %s [Y/n] "
	txtCopilotAdded      = "  Added (new sessions only)\n"

	// Hooks of Gemini CLI, Qwen Code, Windsurf, and Cline: %s is the tool.
	txtHooksSkipped     = "\n  Skipped %s hooks: %v.\n"
	txtHooksSetupFailed = "\n  Could not set up %s hooks in %s: %v\n"
	txtHooksInstalled   = "\n  %s hooks: installed (%s)\n"
	txtHooksConfirm     = "\n  Add hooks to %s? This edits %s [Y/n] "
	txtHooksAdded       = "  Added (new sessions only)\n"
	txtOwnConfirm       = "\n  Add hooks to %s? This writes %s [Y/n] "
	txtClineConfirm     = "\n  Add hooks to Cline? This writes hook files in %s [Y/n] "
	txtClineTheirs      = "\n  %s is your own Cline hook; left unchanged, so Cline isn't counted for that event.\n"

	// Zed (zed.go): helios has no hooks there, only two settings.
	txtZedInstalled = "\n  Zed: set up (%s)\n"
	txtZedConfirm   = "\n  Count Zed's agents? This adds the helios context server and the \"client\" log level to %s [Y/n] "
	txtZedAdded     = "  Added. Zed picks it up at once.\n"
	txtZedNameTaken = `a context server named "helios" that isn't helios's is there`
	txtZedLogOff    = "installed, but Zed isn't logging its agent events"

	// fx hooks.
	txtFxSetupFailed = "\n  Could not set up fx hooks in %s: %v\n"
	txtFxSkipped     = "\n  Skipped the fx hooks: %v.\n"
	txtFxInstalled   = "\n  fx hooks: installed (%s)\n"
	txtFxConfirm     = "\n  Add hooks to fx? This edits %s [Y/n] "
	txtFxAdded       = "  Added. Run `fx hook trust`.\n"
	txtFxHooksOff    = "installed, fx hooks off"
	txtFxHooksOffFix = "In an fx with hooks, run `fx config set experimental.hooks true` and `fx hook trust`."
	txtFxTurnOn      = "  fx hooks are off. In an fx with hooks, run `fx config set experimental.hooks true`.\n"

	txtT3SetupFailed = "\n  Could not set up T3 Code in %s: %v\n"
	txtT3Skipped     = "\n  Skipped T3 Code: %v.\n"
	txtT3Counted     = "\n  T3 Code: its threads count under the tool they use (%s)\n"
	txtT3Confirm     = "\n  Count T3 Code's %s? This edits %s [Y/n] "
	txtT3Added       = "  Done. Running agents count from their next start.\n"
	txtT3Registry    = "  %s from the ACP Registry can't be counted. Add as a Local ACP command in T3 Code, then rerun `helios setup t3`.\n"

	txtPaseoSetupFailed = "\n  Could not set up Paseo in %s: %v\n"
	txtPaseoSkipped     = "\n  Skipped Paseo: %v.\n"
	txtPaseoCounted     = "\n  Paseo: its agents count under the tool they use (%s)\n"
	txtPaseoConfirm     = "\n  Count Paseo's %s? This edits %s [Y/n] "
	txtPaseoAdded       = "  Done. Run `paseo reload`; running agents count from their next start.\n"

	// Antigravity hooks.
	txtAntigravSkipped     = "\n  Skipped Antigravity hooks: %v.\n"
	txtAntigravSetupFailed = "\n  Could not set up Antigravity hooks in %s: %v\n"
	txtAntigravInstalled   = "\n  Antigravity hooks: installed (%s)\n"
	txtAntigravConfirm     = "\n  Add hooks to Antigravity? This edits %s [Y/n] "
	txtAntigravAdded       = "  Added (new conversations only)\n"

	// Mistral Vibe hooks.
	txtVibeSkipped     = "\n  Skipped Mistral Vibe hooks: %v.\n"
	txtVibeSetupFailed = "\n  Could not set up Mistral Vibe hooks in %s: %v\n"
	txtVibeInstalled   = "\n  Mistral Vibe hooks: installed (%s)\n"
	txtVibeConfirm     = "\n  Add hooks to Mistral Vibe? This edits %s [Y/n] "
	txtVibeAdded       = "  Added. Restart open Vibe sessions.\n"
	txtVibeInlineHooks = "a `hooks = [...]` array isn't supported; use [[hooks]] tables"

	// The Amp plugin.
	txtAmpAppOnly = "\n  Amp app found (%s), but helios can't see its cloud threads.\n" +
		"  Add the cloud plugin (Settings, Setup, Amp), or run threads on \"This Mac\" (App Settings, Runner).\n"
	txtAmpRemoved   = "\n  Removed the Amp plugin (%s)\n"
	txtAmpSkipped   = "\n  Skipped the Amp plugin: %v.\n"
	txtAmpInstalled = "\n  Amp plugin: installed (%s)\n"
	txtAmpNotFound  = "\n  Amp not found. The plugin loads once Amp is installed.\n"
	txtAmpAsk       = "\n  Add helios plugin to Amp? It records time, folder, and counts, never prompt text.\n"
	txtAmpUpdated   = "\n  Updated the Amp plugin (%s)\n"
	txtAmpAdded     = "  Added. Run `plugins: reload` in open threads.\n"

	// The OpenCode plugin.
	txtOpenCodeRemoved      = "\n  Removed the OpenCode plugin (%s)\n"
	txtOpenCodeSkipped      = "\n  Skipped the OpenCode plugin: %v.\n"
	txtOpenCodeInstalled    = "\n  OpenCode plugin: installed (%s)\n"
	txtOpenCodeAsk          = "\n  Add helios plugin to OpenCode? It records time, folder, and counts from now on, never prompt text.\n"
	txtOpenCodeSkippedRerun = "  Skipped\n"
	txtOpenCodeUpdated      = "\n  Updated the OpenCode plugin (%s)\n"
	txtOpenCodeAdded        = "  Added. Restart OpenCode.\n"
)

// helios setup -project (setup.go, projectsetup.go).
const (
	txtNotInRepoClaude     = "not in a git repository"
	txtNotInRepo           = "not in a git repository"
	txtProjectOnlyFor      = "-project supports Claude Code, Codex, Antigravity, and OpenCode"
	txtCouldNotRead        = "could not read %s: %v"
	txtCouldNotSetUpIn     = "could not set up hooks in %s: %v"
	txtCouldNotSetUp       = "could not set up %s: %v"
	txtProjectNoHooks      = "%s has no helios hooks.\n"
	txtProjectClaudeOK     = "Claude Code project hooks: installed (%s)\n"
	txtProjectToolOK       = "%s project hooks: installed (%s)\n"
	txtProjectClaudeAsk    = "Add helios hooks to this repository's Claude Code settings? Where HELIOS_KEY is set, they install helios and run it.\n"
	txtProjectEditsConfirm = "Edit %s? [Y/n] "
	txtProjectToolConfirm  = "Add %s hooks to this repository? Where HELIOS_KEY is set, they install helios and run it. This writes %s [Y/n] "
	txtProjectClaudeAdded  = "Added to %s. Commit it, then add HELIOS_SERVER and HELIOS_KEY as secrets in the cloud environment.\n"
	txtProjectToolAdded    = "Added to %s. Commit and push.\n"
)

// helios hook (hooks.go). Only -check prints these; a hook run by a tool stays quiet.
const (
	txtHookPrefix      = "helios hook:"
	txtHookBadTool     = "helios hook: bad tool name %q; use lowercase letters, digits, and dashes\n"
	txtHookNotJSON     = "helios hook: stdin is not a JSON object\n"
	txtHookNotRecorded = "helios hook: not recorded: needs a session_id and an event: prompt, turn_end, session_start, session_end, or edit\n"
	txtHookExcluded    = "helios hook: skipped %s because HELIOS_EXCLUDE_PROJECTS covers this folder\n"
	txtHookCheck       = "kind: %s\nrecord: %s\n"
	txtHookCheckStdout = "stdout: %s\n"
)

// helios zed (zed.go), which Zed runs as a context server. Its stdout is the protocol's.
const (
	txtZedUsage = "helios zed is the context server Zed starts to count its agents. Run `helios setup zed` to add it to Zed.\n"
)

// helios acp (acp.go). Its stdout is the agent's, so these go to stderr.
const (
	txtAcpUsage = "Usage: helios acp [-tool name] -- <agent command> [args...]\n" +
		"       Runs an ACP agent for an app such as T3 Code or a JetBrains IDE and records its prompts and turns.\n" +
		"\n"
	txtFlagAcpTool = "tool name to record the agent under (default: from its command)"
	txtAcpPrefix   = "helios acp:"
	txtAcpCounted  = "helios acp: %s is already counted from its own logs or hooks; not recording\n"
)

// helios dashboard (dashboard.go).
const (
	txtDashboardUsage = "Usage: helios dashboard [-addr 127.0.0.1:7878] [-no-open]\n" +
		"       Opens your stats in a browser.\n" +
		"\n"
	txtFlagAddr          = "listen address (localhost only)"
	txtDashboardNotLocal = "-addr %s: localhost only"
	txtDashboardURL      = "helios dashboard: %s\n"
	txtDashboardUpdates  = "Ctrl+C to stop.\n"
	txtForbidden         = "forbidden"
	txtOpenLinkYourself  = "Open that link in your browser.\n"
)

// helios calibrate (calibrate.go).
const (
	txtCalibrateUsage = "Usage: helios calibrate [-since 30d]\n" +
		"       Shows how the gaps between prompts and agent output are counted.\n" +
		"\n"
	txtFlagCalibrateSince = "only events newer than this"
	txtCalibrateSessions  = "%s\n\n"
	txtCalibrateHeader    = "Gap before\tcount\tmedian\t75%\t90%\tover cap\t"
	txtCalibrateGapPrompt = "a prompt"
	txtCalibrateGapAgent  = "agent output"
	txtCalibrateGrid      = "\nActive total by compose cap (rows) and watch cap (columns); * = current:\n"
	txtCalibrateInUse     = "*"
)

// account.key (records.go).
const txtKeyDamaged = "%s is damaged; delete it to make a new account key"

// helios login (login.go).
const (
	txtLoginUsage = "Usage: helios login [-server https://your-site]   default https://helios.partavocado.cc\n" +
		"\n"
	txtFlagLoginServer = "your helios site, e.g. https://helios.example.org (remembered)"
	txtLoginConnected  = "Connected to %s's account on %s.\n\n"
	txtLoginEnvKey     = "HELIOS_KEY is set, so helios ignores this login's key. Unset it or set a sync key from Settings, then run `helios sync`."
	txtLoginDoctorTip  = "\nCheck with `helios doctor`.\n"
	txtLoginNoLogin    = "%s doesn't support `helios login`; copy the command from Settings, Setup"
	txtLoginBadPage    = "%s sent an unexpected page (%q)"
	txtLoginPrompt     = "To connect this computer (%s), open\n\n    %s\n\nand enter this code:\n\n    %s\n\nWaiting for approval on the site... (Ctrl+C to stop)\n\n"
	txtLoginBadKey     = "%s sent an unrecognized key"
	txtLoginDenied     = "not connected: cancelled on the site. Run `helios login` to try again"
	txtLoginExpired    = "not connected: code timed out. Run `helios login` again"
)

// helios sync (sync.go, records.go).
const (
	txtSyncUsage = "Usage: helios sync [-dry-run] [-force]\n" +
		"       helios sync -server URL -key KEY   the first time, without helios login\n" +
		"       helios sync -auto on|off\n" +
		"       Sends this computer's records to your site. Never text.\n" +
		"\n"
	txtFlagSyncServer = "your helios site URL (remembered)"
	txtFlagSyncKey    = "sync key from Settings (remembered)"
	txtFlagQuiet      = "errors only (used by hooks)"
	txtFlagBackground = "used by hooks"
	txtFlagDryRun     = "print records as JSON lines; send nothing"
	txtFlagForce      = "resend the past year's records from this computer's logs, replacing the site's copies"
	txtFlagSyncAuto   = "sync automatically after login: `on|off` (default on)"

	// Settings read from the environment, listed after sync's flags as the flags are.
	txtEnvExcludeProjects = "Skip these project folders, one absolute path per line."
	txtEnvDeviceDetails   = "Set to 0 to omit hardware details."

	txtAutoSyncOn  = "Auto-sync on\n"
	txtAutoSyncOff = "Auto-sync off; run `helios sync` to send tokens, lines, and commits.\n"

	txtBadServer     = "-server %q: use a URL such as https://helios.example.org"
	txtNoServer      = "no site set; run `helios login` to sign in to https://helios.partavocado.cc or another site"
	txtSyncBusy      = "another sync is running"
	txtSyncNotFound  = "no helios site at %s (%w); if it moved, run `helios login -server` with the new address"
	txtDryRunSummary = "Would send %s, and these computer details: %s\nDry run: nothing sent.\n"
	txtSyncSent      = "Sent %s from this computer (%s); %d new.\n"
	txtSyncForced    = "Sent %s from this computer (%s); %d new, %d replaced.\n"
	txtSyncForceOld  = "This site can't replace records yet; only missing ones were added.\n"
	txtSyncLocked    = "Kept %s as they were: hours you submitted cover them.\n"
	txtSyncFuture    = "The site rejected %s dated more than 5 minutes ahead of its clock.\n"
	txtSeeDashboard  = "Dashboard: %s/dashboard\n"

	// What a clock that is off does to the person's time.
	txtClockAhead     = "ahead of"
	txtClockBehind    = "behind"
	txtClockSmallSkew = "Your clock is %s %s the site's. Time sent in the day after a clock change may not count. Set your clock to update automatically."
	txtClockFarAhead  = "Your clock is %s ahead of the site's; the site rejects time from clocks over 5 minutes ahead. Set your clock to update automatically."
	txtClockFarBehind = "Your clock is %s behind the site's; some time may not count from clocks over 5 minutes behind. Set your clock to update automatically."
)

// helios relay (relay.go).
const (
	txtFlagRelayVerbose = "say what was sent, or why not"
	txtRelayNoKey       = "no sync key; set $HELIOS_KEY"
	txtRelaySent        = "Sent.\n"
	txtRelayFuture      = "The site rejected %s dated more than 5 minutes ahead of its clock. Run `helios sync` to compare clocks.\n"
)

// helios doctor and helios status (doctor.go).
const (
	txtDoctorUsage = "Usage: helios doctor\n" +
		"       Checks what affects your time and how to fix it.\n" +
		"\n"
	txtStatusUsage = "Usage: helios status\n" +
		"       Shows account, tool hooks, pending records, and last sync.\n" +
		"\n"
	txtStatusNeedsFix = "\nNeeds fixing. See `helios doctor`.\n"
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
	txtCheckHooks      = "%s hooks" // a connector's (connectors.go): %s is the tool
	txtCheckWindsurf   = "Windsurf hooks"
	txtCheckCline      = "Cline hooks"
	txtCheckZed        = "Zed"

	// What each check found, and what to do about it.
	txtHeliosNoPath      = "%s (%v)"
	txtHeliosFixPath     = "Reinstall with the installer to fix the hook path."
	txtHeliosAt          = "%s at %s"
	txtUpdateOut         = "%s is out"
	txtUpdateFix         = "Run `helios update`."
	txtUpdateFixAuto     = "Auto-update will install it soon, or run `helios update`."
	txtAutoUpdateOff     = "off"
	txtAutoUpdateOnFix   = "Run `helios setup -auto-update on`."
	txtAutoUpdateNotYet  = "on; not checked yet"
	txtAutoUpdateChecked = "on; last checked %s"
	txtAutoSyncOffNote   = "off; tokens, lines, and commits wait for `helios sync`"
	txtAutoSyncOnFix     = "Run `helios setup -auto-sync on`."
	txtAutoSyncOnNote    = "on"
	txtUpdateLatestAuto  = "latest; auto-update on"
	txtUpdateLatest      = "latest"
	txtCloudOn           = "on (%s set)"
	txtCloudOff          = "off: %s is set, but %s %s"
	txtCloudOffFix       = "Add %s as a secret of this environment."
	txtSiteNoKey         = "%s is set, but no sync key"
	txtSiteNoKeyCloud    = "Add HELIOS_KEY, a sync key from Settings, as a secret of this environment."
	txtSiteFixLogin      = "Run `helios login -server %s`."
	txtSiteSignedIn      = "signed in as %s (@%s) on %s"
	txtClockMatches      = "matches the site's"
	txtSiteBadEnvKey     = "%s does not recognize the sync key in HELIOS_KEY"
	txtSiteBadEnvKeyFix  = "Replace HELIOS_KEY with a sync key from Settings, or unset it and run `helios login -server %s`."
	txtSiteBadKey        = "%s does not recognize this computer's sync key"
	txtSiteBadKeyFix     = "Run `helios login -server %s` to reconnect."
	txtSiteOld           = "%s is older than this helios; account and clock not checked"
	txtSiteUnreachable   = "could not reach %s: %s"
	txtSiteUnreachFix    = "Check your connection and try again."
	txtOutboxFull        = "full; new records are dropped"
	txtOutboxFullFix     = "Run `helios relay -verbose` to send and see errors."
	txtWaitingRecords    = "%s not sent yet"
	txtWaitingFix        = "Run `helios relay -verbose` to send and see errors."
	txtWaitingNothing    = "nothing"
	txtLastSyncNever     = "never"
	txtLastSyncFix       = "Run `helios sync`."
	txtLastErrorFailed   = "%s failed %s: %s"
	txtLastErrorFix      = "Run `%s` to see if it still fails."
	txtCodexUntrusted    = "installed, but Codex has not run them in two weeks"
	txtCodexUntrustedFix = "Run /hooks in Codex and trust helios's hooks."
	txtPluginOld         = "from an older helios"
	txtHookFixSetup      = "Run `helios setup %s`."
	txtHookMissing       = "not installed; prompts count late or not at all"
	txtHookGone          = "point to %s, which is gone; nothing is recorded"
	txtHookOther         = "point to another helios, at %s"
	txtHookOtherFix      = "Run `helios setup %s` with the helios you use."
	txtHookInstalled     = "installed"
)

// helios report (problem.go).
const (
	txtReportUsage = "Usage: helios report [-m TEXT] [-dry-run]\n" +
		"       Sends a problem report with a short trace through your site.\n" +
		"       Never includes prompt text, keys, or file contents.\n" +
		"\n"
	txtFlagReportMessage = "what went wrong"
	txtFlagReportDryRun  = "print the report without sending it"
	txtReportAsk         = "What went wrong? End with an empty line:\n"
	txtReportEmpty       = "nothing to report; use -m or type it when asked"
	txtReportNoTerminal  = "no terminal to ask in; use -m"
	txtReportSent        = "Sent\n"
	txtReportOff         = "%s doesn't take reports. Open an issue at https://github.com/part-avocado/helios/issues and paste what `helios report -dry-run` prints"
)

// helios ping (ping.go).
const (
	txtPingUsage = "Usage: helios ping\n" +
		"       Checks that time recorded here reaches your site.\n" +
		"\n"
	txtPingSeen           = "Your site received this ping from sync key %q.\n"
	txtCheckSendsAs       = "Sends as"
	txtCheckHooksRan      = "Hooks ran"
	txtSendsAsCloud       = "source \"cloud\" (%s set)"
	txtSendsAsComputer    = "this computer, %s"
	txtJustNow            = "just now"
	txtHooksRan           = "%s, %s"
	txtHooksAgain         = "Prompt your agent, then run `helios ping` again."
	txtHooksNever         = "not yet on this machine"
	txtHooksNeverCloud    = "never on this machine, so nothing here is counted"
	txtHooksNeverCloudFix = "Run `helios ping` from your agent, not a terminal. If it still fails, add the install line to this environment's setup script, or run `helios setup -project` and commit. Then start a new session."
)

// helios update (update.go).
const (
	txtUpdateUsage = "Usage: helios update [-check] [version]\n" +
		"       helios update -auto on|off\n" +
		"       Installs the latest helios and runs `helios setup`.\n" +
		"       Add a version, like v0.5.0, to install that one instead (even if older).\n" +
		"\n"
	txtFlagCheck = "only check for a newer version"
	txtFlagAuto  = "install updates automatically: `on|off` (default on)"

	txtFlagUpdateBackground = "used by hooks"

	txtAutoOn          = "Auto-update on\n"
	txtAutoOff         = "Auto-update off\n"
	txtAutoBad         = "%s takes on or off, not %q"
	txtUpdateNoPath    = "%v, then `helios update` keeps it current"
	txtUpdateSetupErr  = "Updated, but setup failed. Run `helios setup` to finish.\n"
	txtUpdateIsLatest  = "helios %s is the latest"
	txtUpdateIsOut     = "helios %s is out (you have %s). Run `helios update`."
	txtUpdateBadPick   = "%q is not a version; use one such as v0.5.0"
	txtUpdateHavePick  = "helios %s is already installed."
	txtUpdateNoRelease = "no helios release %s; see %s"
	txtUpdateNoReplace = "could not replace %s: %w. If you installed with admin rights, update the same way"
	txtUpdateInstalled = "Installed helios %s, replacing %s (%s)"
	txtUpdateUpdated   = "Updated from %s to %s (%s)"
	txtNoSuchRelease   = "no such release"
	txtLatestFailed    = "could not look up the latest version: %w"
	txtLatestAnswered  = "could not look up the latest version: %s answered %s"
	txtLatestNone      = "could not look up the latest version: %s has no release yet"
	txtSumsFailed      = "could not download %s/checksums.txt: server answered %d"
	txtNoAsset         = "this release has no helios for %s/%s"
	txtAssetFailed     = "could not download %s/%s: server answered %d"
	txtChecksumBad     = "download corrupted (checksum mismatch); nothing changed"
	txtDownloadFailed  = "could not download %s: %w"
	txtDownloadTooBig  = "could not download %s: larger than expected"
	txtBarDownloading  = "Downloading"
	txtAutoUpdateErr   = "could not auto-update to %s: %w"
	txtTryTimedOut     = "timed out after 30 seconds"
	txtTryFailed       = "the downloaded helios did not run as %s (%v, said %q); nothing changed"
	txtSelfUpdated     = "Autoupdated from %s to %s"
	txtUpdateNotice    = "helios %s is out (you have %s). Run `helios update`."
)

// helios uninstall (uninstall.go).
const (
	txtUninstallUsage = "Usage: helios uninstall [-yes] [-keep-data]\n" +
		"       Removes hooks, plugins, the PATH entry, and this binary.\n" +
		"\n"
	txtFlagUninstallYes = "don't ask (deletes the data folder unless -keep-data)"
	txtFlagKeepData     = "keep the data folder"

	txtUninstallIntro      = "Removes helios's hooks, its Amp and OpenCode plugins, and the installer's PATH line.\n"
	txtUninstallThenDelete = "Then deletes %s.\n"
	txtUninstallWaiting    = "\n%s not sent yet. To send them first, stop and run `helios relay -verbose` and `helios sync`.\n"
	txtUninstallConfirm    = "Uninstall helios? [Y/n] "
	txtUninstallUnchanged  = "Nothing changed.\n"
	txtProfileEditFailed   = "\n  Could not edit %s: %v. Delete the lines under %q in it.\n"
	txtProfileRemoved      = "\n  Removed the PATH line from %s\n"
	txtProfileNotFound     = "\n  No installer PATH line for %s in your shell startup files.\n"
	txtKeepDataAsk         = "\nKeep the data folder, %s?\n" +
		"It holds the hook journal and this computer's account key.\n"
	txtKeepDataConfirm   = "Keep it? [Y/n] "
	txtDataKept          = "\n  Kept %s\n"
	txtDataDeleteFailed  = "\n  Could not delete %s: %v\n"
	txtDataDeleted       = "\n  Deleted %s\n"
	txtUninstallNoBinary = "Almost done: delete the helios binary yourself (%v).\n"
	txtUninstallDone     = "helios uninstalled\n"
	txtUninstallWindows  = "Almost done: delete %s after closing this window.\n"
	txtUninstallOutro    = "Your data stays on your site; remove this computer in Settings, Sources.\n"
	txtWinPathFailed     = "\n  Could not edit your Path (%v). Remove %s in Settings > Edit environment variables for your account.\n"
	txtWinPathRemoved    = "\n  Removed %s from your Path\n"
)
