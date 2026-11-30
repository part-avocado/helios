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
	txtNoTerminal          = "\n  (no terminal to ask you on; rerun with -yes to apply)\n"
	txtSkipped             = "Skipped.\n"
	txtSkippedRerun        = "  Skipped. `helios setup` brings it back.\n"
	txtDone                = "Done.\n"
	txtCouldNotUpdate      = "  Could not update %s: %v\n"
	txtCouldNotWrite       = "  Could not write %s: %v\n"
	txtCouldNotWriteNL     = "\n  Could not write %s: %v\n"
	txtCouldNotRemove      = "\n  Could not remove %s: %v\n"
	txtRemovedHooksFrom    = "Removed hooks from %s\n"
	txtRemovedHooksFromNL  = "\n  Removed hooks from %s\n"
	txtUpdatedHookPath     = "\n  Updated hook path in %s\n"
	txtNotOurs             = "\n  %s is not helios's file; left alone.\n"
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
	txtServerUnreadable = "unreadable server response: %w"
	txtCouldNotReach    = "could not reach %s: %w"
	txtSiteAnswered     = "site answered %s"
	txtNoSiteTime       = "site sent no time"
)

// helios, the timeline (main.go).
const (
	// The commands people run. hook and relay are left out: tools run them,
	// and the docs cover them.
	txtUsage = `Usage: helios [flags]            show your timeline (-l for live)
       helios setup              find tools and install hooks
       helios setup amp          set up one tool: claude, codex, amp, opencode, copilot, or cursor
       helios dashboard          open live stats in the browser
       helios calibrate          show how time caps treat your logs (no upload)
       helios export             write a signed report to upload under Settings
       helios login -server URL  connect this computer to your account
       helios sync               upload counts (time, prompts, tokens, lines; no text)
       helios status             show setup and sync status
       helios doctor             find problems and fixes
       helios update             install the latest helios
       helios uninstall          remove hooks, plugins, PATH line, and helios

`
	txtFlagClaudeDirsDefault = "Claude Code config directories, comma-separated (default: $CLAUDE_CONFIG_DIR, ~/.claude, ~/.config/claude)"
	txtFlagCodexDirsDefault  = "Codex home directories, comma-separated (default: $CODEX_HOME, ~/.codex)"
	txtFlagSince             = "only events newer than this: 24h, 7d, 30d"
	txtFlagJSON              = "print JSON"
	txtFlagVerbose           = "list unreadable log files"
	txtFlagLive              = "live timeline (also -l)"
	txtFlagLiveShort         = "short for -live"
	txtFlagEvery             = "refresh interval for -live"
	txtFlagVersion           = "print version"

	txtUnknownCommand    = "helios: never heard of %q. Here's what I know:\n\n"
	txtVersion           = "helios %s\n"
	txtLiveNoJSON        = "-live can't be combined with -json"
	txtBadSince          = "-since %q: use 24h, 7d, or 30d"
	txtLastBackgroundErr = "\nThe last background %s failed %s. `helios doctor` knows why.\n"
	txtSkippedLogs       = "helios: %s unreadable (-verbose lists them)\n"

	txtEmptyWindow    = "Nothing in the last %s. Suspiciously quiet.\n"
	txtEmptyNoLogs    = "Run `helios setup` to see where helios looks.\n"
	txtEmptyTryLonger = "Or look further back: `helios -since 30d`.\n"

	txtBarAnalyzing = "Analyzing"
	txtBarSessions  = "sessions"

	txtBlocksHeader     = "TIME\tPROJECT\tENGAGED\tSPAN\tPROMPTS\tTOKENS IN/OUT\tTOOLS"
	txtProjectsHeader   = "PROJECT\tENGAGED\tSESSION TIME\tPROMPTS\tSKIPPED\tTOKENS IN/OUT\tLINES +/-\tKEPT\tCOMMITTED"
	txtTotalEngaged     = "\nEngaged: %s (%s, %s)\n"
	txtSkippedPrompts   = "%s skipped, no time counted:\n"
	txtSkippedNoise     = "  %d keyboard mashing\n"
	txtSkippedRepeat    = "  %d repeated (already asked twice in the last 5 prompts)\n"
	txtSkippedAutopilot = "  %d steering only (\"continue\", \"yes\", \"fix it\"), third in a row\n"
)

// helios -live (live.go).
const (
	txtLiveHead       = "helios live - last %s - updated %s - every %s - Ctrl-C to quit"
	txtLiveTimeFormat = "15:04:05"
	txtLiveIdle       = "idle"
	txtLiveActive     = "active"
	txtLiveAgo        = "%s ago"
	txtLiveJustNow    = "just now"
	txtLiveStatus     = "%s in %s, last activity %s"
	txtLiveSkipped    = "%s unreadable (helios -verbose lists them)"
	txtLiveHidden     = "  … %s hidden; enlarge the window or shorten -since"
)

// helios setup (setup.go, adapters.go, amp.go, opencode.go, antigravity.go, hooks.go).
const (
	txtSetupUsage = "Usage: helios setup [flags] [claude] [codex] [amp] [opencode] [antigravity] [copilot] [cursor]\n" +
		"       Sets up every tool found, or only those named.\n" +
		"       helios setup [claude] [codex] [antigravity] [opencode] -project\n" +
		"       Sets up this repository's cloud sessions: Claude Code on the web,\n" +
		"       Codex cloud, and remote Antigravity or OpenCode.\n" +
		"\n"
	txtFlagYes         = "apply changes without asking"
	txtFlagRemoveHooks = "remove hooks and plugins, keep helios (helios uninstall removes everything)"
	txtFlagProject     = "add hooks to this repository, to commit, so its cloud sessions record time (claude, codex, antigravity, opencode; default all)"

	txtSetupErrPrefix    = "helios setup:"
	txtSetupUnknownTool  = "unknown tool %q; use claude, codex, amp, opencode, antigravity, copilot, or cursor"
	txtSetupProjectOnly  = "helios setup: -project supports Claude Code, Codex, Antigravity, and OpenCode, not %s\n"
	txtSetupLooking      = "Scanning for AI coding tools...\n\n"
	txtSetupUnreadable   = "\n  %s unreadable, skipped (`helios -verbose` lists them).\n"
	txtSetupJournal      = "\n  Hook journal: %s from %s in %s\n"
	txtSetupNoGit        = "\n  Note: git not installed; projects are grouped by folder.\n"
	txtSetupNoOpenCode   = "OpenCode not found. For a custom config location, set OPENCODE_CONFIG_DIR.\n"
	txtSetupNoAntigrav   = "Antigravity not found; its settings live in %s.\n"
	txtSetupToolNotFound = "%s not found. For a custom log location, pass -%s-dir.\n"
	txtSetupNoTools      = "No supported tools found. If yours keep logs somewhere custom, pass\n" +
		"-claude-dir or -codex-dir.\n"
	txtSetupDoneRemoved = "Done. The helios binary is yours to delete.\n"
	txtSetupDone        = "Setup complete. Run `helios` to see your timeline.\n"

	// Claude Code's transcript retention.
	txtRetentionUnreadable = "\n  Could not read %s (%v).\n  To keep Claude Code history, set \"cleanupPeriodDays\": %d in it.\n"
	txtRetentionAsk        = "\n  Claude Code deletes transcripts after %d days, removing older work from your stats.\n" +
		"  Keep them for %d days? This edits %s\n"
	txtRetentionConfirm = "  (backup saved next to it) [Y/n] "
	txtRetentionFailed  = "  Could not update: %v\n"
	txtRetentionUpdated = "  Updated.\n"

	// Claude Code hooks.
	txtClaudeUnreadable  = "\n  Could not read %s (%v); Claude Code hooks not set up.\n"
	txtClaudeSkipped     = "\n  Skipped Claude Code hooks: %v.\n"
	txtClaudeSetupFailed = "\n  Could not set up Claude Code hooks in %s: %v\n"
	txtClaudeInstalled   = "\n  Claude Code hooks: installed (%s)\n"
	txtClaudeAsk         = "\n  Add helios hooks to Claude Code? They record time and folder (never prompt text)\n" +
		"  in %s, so history survives transcript cleanup.\n"
	txtClaudeAdded = "  Added. New Claude Code sessions use them.\n"

	// Codex hooks and notify.
	txtCodexUnreadable   = "\n  Could not read %s (%v); Codex hooks not set up.\n"
	txtCodexSkipped      = "\n  Skipped Codex hooks: %v.\n"
	txtCodexSetupFailed  = "\n  Could not set up Codex hooks in %s: %v\n"
	txtCodexConfirm      = "\n  Add helios hooks to Codex? This edits %s [Y/n] "
	txtCodexAdded        = "  Added. One more step: in Codex, run /hooks and trust helios's hooks; Codex skips them until you do.\n"
	txtCodexInstalled    = "\n  Codex hooks: installed (%s). If Codex hasn't run them, trust them in /hooks.\n"
	txtCodexNotifyAdded  = "  Codex now syncs helios when a turn ends (notify in %s).\n"
	txtCodexNotifyTheirs = "config.toml already has a notify program; left alone. Trust helios's hooks in /hooks instead."

	// Cursor and Copilot hooks.
	txtCursorSetupFailed = "\n  Could not set up Cursor hooks in %s: %v\n"
	txtCursorInstalled   = "\n  Cursor hooks: installed (%s)\n"
	txtCursorConfirm     = "\n  Add helios hooks to Cursor? This edits %s [Y/n] "
	txtCursorAdded       = "  Added. Restart Cursor to load them.\n"
	txtCopilotRemoved    = "\n  Removed Copilot hooks (%s)\n"
	txtCopilotInstalled  = "\n  Copilot hooks: installed (%s)\n"
	txtCopilotConfirm    = "\n  Add helios hooks to GitHub Copilot? This writes %s [Y/n] "
	txtCopilotAdded      = "  Added. New Copilot sessions use them.\n"

	// Antigravity hooks.
	txtAntigravSkipped     = "\n  Skipped Antigravity hooks: %v.\n"
	txtAntigravSetupFailed = "\n  Could not set up Antigravity hooks in %s: %v\n"
	txtAntigravInstalled   = "\n  Antigravity hooks: installed (%s)\n"
	txtAntigravConfirm     = "\n  Add helios hooks to Antigravity? This edits %s [Y/n] "
	txtAntigravAdded       = "  Added. New Antigravity conversations use them (see Customizations, Hooks).\n"

	// The Amp plugin.
	txtAmpAppOnly = "\n  Amp app found (%s), but no threads run on this computer.\n" +
		"  App threads run in Amp's cloud, which helios can't see. To count them, either:\n" +
		"  - Add helios's cloud plugin to Amp (steps on your helios site: Settings, Setup, Amp).\n" +
		"  - Run threads here: in the app, turn on App Settings, Runner, then pick\n" +
		"    \"This Mac\" when you start a thread.\n"
	txtAmpRemoved   = "\n  Removed the Amp plugin (%s)\n"
	txtAmpSkipped   = "\n  Skipped the Amp plugin: %v.\n"
	txtAmpInstalled = "\n  Amp plugin: installed (%s)\n"
	txtAmpNotFound  = "\n  Amp not found. The plugin can be added now; Amp loads it once installed.\n"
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
		"is set, such as a cloud environment, they install helios if missing and\n" +
		"record time. Elsewhere they do nothing.\n"
	txtProjectEditsConfirm = "Edit %s? [Y/n] "
	txtProjectToolConfirm  = "Add helios's %s hooks to this repository? They record time where HELIOS_KEY is set, and do nothing elsewhere. This writes %s [Y/n] "
	txtProjectClaudeAdded  = "Added to %s. Commit it, and add HELIOS_SERVER and HELIOS_KEY as secrets\n" +
		"of the cloud environment. If your own Claude Code settings have helios's hooks,\n" +
		"each event is still recorded once.\n"
	txtProjectToolAdded = "Added to %s. Commit it and ship.\n"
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

// helios dashboard (dashboard.go).
const (
	txtFlagAddr          = "listen address (localhost only)"
	txtDashboardNotLocal = "-addr %s: localhost only, so your stats stay on this machine"
	txtDashboardURL      = "helios dashboard: %s\n"
	txtDashboardUpdates  = "Refreshes every 30 seconds. Ctrl+C to stop.\n"
	txtForbidden         = "forbidden"
	txtOpenLinkYourself  = "Open that link in your browser.\n"
)

// helios calibrate (calibrate.go).
const (
	txtFlagCalibrateSince = "only events newer than this"
	txtCalibrateSessions  = "%s. Read-only: nothing uploaded.\n\n"
	txtCalibrateHeader    = "Gap before\tcount\tmedian\t75%\t90%\tover cap\t"
	txtCalibrateGapPrompt = "a prompt"
	txtCalibrateGapAgent  = "agent output"
	txtCalibrateGrid      = "\nEngaged total by compose cap (rows) and watch cap (columns); * = in use:\n"
	txtCalibrateInUse     = "*"
)

// helios export (export.go).
const (
	txtFlagExportSince   = "only events newer than this: 30d, 365d"
	txtFlagOut           = "output file (default: standard output)"
	txtExportSigned      = "Signed by account %s. Key valid until %s; upload it under Settings on the website before then.\n"
	txtExportUntilFormat = "Mon Jan 2 15:04"
	txtKeyDamaged        = "%s is damaged; delete it to make a new account key"
	txtNotSigned         = "not a signed helios file"
	txtSignatureMismatch = "signature mismatch: changed after signing"
	txtSignedInFuture    = "dated in the future; check the clock"
	txtSignedExpired     = "key expired on %s"
	txtSignedTooLong     = "key is valid longer than helios allows"
)

// helios login (login.go).
const (
	txtLoginUsage = "Usage: helios login -server https://your-site\n" +
		"       Connects this computer to your account with a code you enter on the site.\n" +
		"\n"
	txtFlagLoginServer = "your helios site, such as https://helios.example.org (remembered)"
	txtLoginNameSite   = "no site named: helios login -server https://your-site\n" +
		"Copy the exact command from your site's dashboard, or Settings, Setup"
	txtLoginConnected = "You're in. Connected to %s's account on %s.\n\n"
	txtLoginEnvKey    = "HELIOS_KEY is set and overrides the key this login saved. Unset it, or set it to a sync key from the site's Settings page, then run `helios sync`"
	txtLoginDoctorTip = "\nTrust, but verify: `helios doctor` checks that your time reaches the site.\n"
	txtLoginNoLogin   = "%s has no `helios login` yet; copy the command from its Settings, Setup instead"
	txtLoginBadPage   = "%s sent an unexpected page (%q)"
	txtLoginPrompt    = "To connect this computer (%s), open\n\n    %s\n\nand enter this code:\n\n    %s\n\nWaiting for the site to approve... (Ctrl+C to stop)\n\n"
	txtLoginBadKey    = "%s sent an unrecognized key"
	txtLoginDenied    = "not connected: it was cancelled on the site. Run `helios login` to try again"
	txtLoginExpired   = "not connected: the code timed out. Run `helios login` for a fresh one"
)

// helios sync (sync.go, records.go).
const (
	txtFlagSyncServer = "server URL (remembered)"
	txtFlagSyncKey    = "sync key from the server's Settings page (remembered)"
	txtFlagQuiet      = "errors only (used by hooks)"
	txtFlagBackground = "skip if a background sync is running; sync again if a turn ended meanwhile (used by hooks)"
	txtFlagDryRun     = "print records as JSON lines; send nothing"

	txtBadServer     = "-server %q: use a URL such as https://helios.example.org"
	txtNoServer      = "no server set; run `helios login -server https://your-site`"
	txtSyncBusy      = "another sync is running"
	txtDryRunSummary = "Would send %s. Dry run: nothing sent.\n"
	txtSyncSent      = "Sent %s from this computer (%s); %d new.\n"
	txtSyncFuture    = "The site refused %s dated over 5 minutes ahead of its clock.\n"
	txtSeeDashboard  = "Dashboard: %s/dashboard\n"

	// What a clock that is off does to the person's time.
	txtClockAhead     = "ahead of"
	txtClockBehind    = "behind"
	txtClockSmallSkew = "Your clock is %s %s the site's. The site corrects for this, but takes a day to follow a clock change, and records sent meanwhile may not count. Set your clock to update automatically."
	txtClockFarAhead  = "Your clock is %s ahead of the site's. The site corrects at most 5 minutes and refuses records dated further ahead, so that time doesn't count. Set your clock to update automatically."
	txtClockFarBehind = "Your clock is %s behind the site's. The site corrects at most 5 minutes; past that, records look late and may earn no time. Set your clock to update automatically."
)

// helios relay (relay.go, cloud.go).
const (
	txtFlagCount        = "also count cloud threads and sync them"
	txtFlagRelayVerbose = "say what was sent, or why not"
	txtRelayNoKey       = "no sync key; set $HELIOS_KEY"
	txtRelaySent        = "Sent.\n"
	txtRelayFuture      = "The site refused %s dated over 5 minutes ahead of its clock. Run `helios sync` to compare clocks.\n"
	txtRelayCounted     = "Cloud threads counted and synced.\n"
	txtNoCloudKey       = "server sent no key for signing cloud threads"
)

// helios doctor and helios status (doctor.go).
const (
	txtStatusNeedsFix = "\nSomething's off. `helios doctor` has the details.\n"
	txtDoctorMarkOK   = "ok"
	txtDoctorMarkNote = "note"
	txtDoctorMarkFix  = "FIX"
	txtDoctorNothing  = "All clear. Nothing to fix.\n"
	txtDoctorToFix    = "%s to fix.\n"
	txtAnd            = " and "
	txtIsNot          = "is not"
	txtAreNot         = "are not"

	// What each check is called.
	txtCheckHelios    = "helios"
	txtCheckUpdate    = "Update"
	txtCheckCloud     = "Cloud mode"
	txtCheckSite      = "Site"
	txtCheckClock     = "Clock"
	txtCheckOutbox    = "Outbox"
	txtCheckWaiting   = "Waiting"
	txtCheckLastSync  = "Last sync"
	txtCheckLastError = "Last error"
	txtCheckClaude    = "Claude Code hooks"
	txtCheckCodex     = "Codex hooks"
	txtCheckNotify    = "Codex notify"
	txtCheckCursor    = "Cursor hooks"
	txtCheckCopilot   = "Copilot hooks"
	txtCheckAmp       = "Amp plugin"
	txtCheckOpenCode  = "OpenCode plugin"

	// What each check found, and what to do about it.
	txtHeliosNoPath      = "%s (%v)"
	txtHeliosFixPath     = "Install with the installer, so hooks have a fixed path."
	txtHeliosAt          = "%s at %s"
	txtUpdateOut         = "%s is out"
	txtUpdateFix         = "Run `helios update`."
	txtUpdateFixAuto     = "Auto-update installs it on the next background sync, or run `helios update`."
	txtUpdateLatestAuto  = "latest; auto-update on"
	txtUpdateLatest      = "latest"
	txtCloudOn           = "on (%s set): hooks send events straight to the site, as the computer \"cloud\""
	txtCloudOff          = "off: %s is set, but %s %s"
	txtCloudOffFix       = "Add %s as a secret of this environment to send time without a sign-in. Otherwise this machine counts as its own computer."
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
	txtLastErrorFix      = "Run `%s` to check if it still fails."
	txtCodexUntrusted    = "installed, but not run by Codex in two weeks of sessions"
	txtCodexUntrustedFix = "In Codex, run /hooks and trust helios's hooks. Until then, prompts count late."
	txtPluginOld         = "from an older helios"
	txtHookFixSetup      = "Run `helios setup %s`."
	txtHookMissing       = "not installed; prompts count late or not at all"
	txtHookGone          = "run %s, which is no longer there; nothing is recorded"
	txtHookOther         = "run another helios, at %s"
	txtHookOtherFix      = "Run `helios setup %s` with the helios you use."
	txtHookInstalled     = "installed"
)

// helios update (update.go).
const (
	txtUpdateUsage = "Usage: helios update [-check] [version]\n" +
		"       helios update -auto on|off\n" +
		"       Installs the latest helios, then runs `helios setup`.\n" +
		"       Name a version, such as v0.5.0, to install that one, even if older.\n" +
		"\n"
	txtFlagCheck = "only check for a newer version"
	txtFlagAuto  = "on: install new releases automatically, daily; off: only announce them"

	txtAutoOn          = "Auto-update on: new releases install daily, after a checksum and run check. The previous binary is kept beside it, ending in .old. Turn off with `helios update -auto off`.\n"
	txtAutoOff         = "Auto-update off. Manual mode: run `helios update` when a release lands.\n"
	txtAutoBad         = "-auto takes on or off, not %q"
	txtUpdateNoPath    = "%v, then `helios update` keeps it current"
	txtUpdateSetupErr  = "Updated, but setup tripped at the end. Run `helios setup` to finish.\n"
	txtUpdateIsLatest  = "helios %s is the latest. Nothing to do."
	txtUpdateIsOut     = "helios %s is out (you have %s). Grab it with `helios update`."
	txtUpdateBadPick   = "%q is not a version; use one such as v0.5.0"
	txtUpdateHavePick  = "helios %s is already installed. Nothing to do."
	txtUpdateNoRelease = "no helios release %s. See %s"
	txtUpdateNoReplace = "could not replace %s: %w. If helios was installed with admin rights, update it the same way"
	txtUpdateInstalled = "Installed helios %s, replacing %s (%s)."
	txtUpdateUpdated   = "Updated helios from %s to %s (%s). Fresh off the build."
	txtNoSuchRelease   = "no such release"
	txtLatestFailed    = "could not look up the latest version: %w"
	txtLatestAnswered  = "could not look up the latest version: %s answered %s"
	txtLatestNone      = "could not look up the latest version: %s has no release yet"
	txtSumsFailed      = "could not download %s/checksums.txt: server answered %d"
	txtNoAsset         = "this release has no helios for %s/%s"
	txtAssetFailed     = "could not download %s/%s: server answered %d"
	txtChecksumBad     = "the download got scrambled (checksum mismatch). Nothing changed; run it again"
	txtDownloadFailed  = "could not download %s: %w"
	txtDownloadTooBig  = "could not download %s: larger than expected"
	txtBarDownloading  = "Downloading"
	txtAutoUpdateErr   = "could not auto-update to %s: %w"
	txtTryTimedOut     = "timed out after 30 seconds"
	txtTryFailed       = "the downloaded helios did not run as %s (%v, said %q); nothing changed"
	txtSelfUpdated     = "helios updated itself from %s to %s. Run `helios setup` to update hooks and plugins. The previous binary is kept beside it, ending in .old."
	txtUpdateNotice    = "Psst: helios %s is out (this is %s). Run `helios update`."
)

// helios uninstall (uninstall.go).
const (
	txtUninstallUsage = "Usage: helios uninstall [-yes] [-keep-data]\n" +
		"       Removes hooks, plugins, the PATH entry, and this binary.\n" +
		"\n"
	txtFlagUninstallYes = "don't ask; also deletes the data folder unless -keep-data is set"
	txtFlagKeepData     = "keep the data folder"

	txtUninstallIntro = "Removes helios's hooks (Claude Code, Codex, Antigravity, Cursor, Copilot),\n" +
		"its Amp and OpenCode plugins, and the installer's PATH line.\n"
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
	txtUninstallNoBinary = "Done, almost: delete the helios binary yourself (%v).\n"
	txtUninstallDone     = "Done. helios is uninstalled. Reinstall any time.\n"
	txtUninstallWindows  = "Done, almost: delete %s after this window closes; Windows can't delete a running program.\n"
	txtUninstallOutro    = "Your site account keeps its data; remove this computer under Settings, Computers.\n" +
		"Claude Code's history setting and helios's backups (*.helios-backup) are left in place.\n"
	txtWinPathFailed  = "\n  Could not edit your Path (%v). Remove %s in Settings > Edit environment variables for your account.\n"
	txtWinPathRemoved = "\n  Removed %s from your Path\n"
)
