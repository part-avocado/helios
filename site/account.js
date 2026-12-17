// Shared by the pages that need an account: the dashboard and settings.
const $ = (id) => document.getElementById(id)

// showBan puts a ban on this account at the top of the page. A ban lasts
// until a reviewer lifts it. The person is not told why: the reason is for reviewers.
function showBan(ban) {
	$('ban-banner').hidden = !ban
	if (!ban) return
	$('ban-text').textContent = t('ban.text')
}
const esc = (s) => String(s).replace(/[&<>\"']/g, (c) => `&#${c.charCodeAt(0)};`)
const dur = (sec) => {
	const m = Math.round(sec / 60)
	if (sec > 0 && m === 0) return t('common.underMinute')
	return m < 60 ? t('common.minutesShort', { m }) : t('common.hoursShort', { h: Math.floor(m / 60), m: String(m % 60).padStart(2, '0') })
}

// liveFeed follows a person's live state: whether they are at it now, and
// today's witnessed time. It holds a WebSocket open to wsPath, which the site
// pushes to as each prompt or turn end arrives, and without one asks path
// every 30 seconds while the tab is visible. onState gets each state. The
// site says nothing when work stops, so "working now" is dropped here, 5
// minutes after the record it came from, the longest one record keeps it up.
const LIVE_FOR = 5 * 60000
function liveFeed(path, wsPath, report) {
	let socket = null, timer = 0, retry = 1000, stale = 0
	const onState = (s) => {
		clearTimeout(stale)
		// By this clock: for half a minute at least and 5 minutes at most, should it and the record's clock disagree.
		if (s && s.working) stale = setTimeout(() => report({ ...s, working: null }), Math.min(LIVE_FOR, Math.max(30000, s.working.since + LIVE_FOR - Date.now())))
		report(s)
	}
	const ask = async () => {
		clearTimeout(timer)
		if (!socket && document.visibilityState === 'visible') {
			try {
				const res = await fetch(path, { cache: 'no-store' })
				if (res.ok) onState(await res.json())
			} catch {}
		}
		timer = setTimeout(ask, 30000)
	}
	const open = () => {
		let ws
		try {
			ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}${wsPath}`)
		} catch {
			return ask()
		}
		ws.onopen = () => { socket = ws; retry = 1000 }
		ws.onmessage = (e) => { try { onState(JSON.parse(e.data)) } catch {} }
		ws.onclose = () => {
			socket = null
			ask()
			setTimeout(open, retry = Math.min(retry * 2, 60000))
		}
	}
	document.addEventListener('visibilitychange', () => {
		if (document.visibilityState !== 'visible') return
		if (socket) socket.send('state')
		else ask()
	})
	// A page rendered ahead of a click (see SPECULATION_RULES in the Worker) opens nothing until it is shown.
	const start = () => (open(), ask())
	if (document.prerendering) document.addEventListener('prerenderingchange', start, { once: true })
	else start()
}

// liveText says what a live state shows, as HTML.
function liveText(s, withProject) {
	const time = s.today && s.today.witnessed_seconds ? dur(s.today.witnessed_seconds) : ''
	if (!s.working) return time ? t('live.todayOnly', { time }) : ''
	const where = withProject && s.working.project ? t('live.in', { project: esc(s.working.project.split('/').pop()) }) : ''
	const today = time ? t('live.witnessed', { time }) : ''
	return `<span class="dot live"></span><span>${t('live.working', { where, tool: esc(s.working.tool), today })}</span>`
}

// ago says how long before now a time was, such as "3 minutes ago".
function ago(ms) {
	const fmt = new Intl.RelativeTimeFormat(LANG, { numeric: 'auto' })
	const seconds = (ms - Date.now()) / 1000
	for (const [unit, size] of [['day', 86400], ['hour', 3600], ['minute', 60]]) {
		if (Math.abs(seconds) >= size) return fmt.format(Math.round(seconds / size), unit)
	}
	return t('common.justNow')
}

// api calls this site's API as the signed-in visitor. It throws the server's
// own message when the server refuses, and sends a visitor whose sign-in has
// run out to sign in again.
async function api(path, init) {
	const res = await fetch(path, { cache: 'no-store', ...init })
	if (res.status === 401) {
		location.href = '/login?next=' + encodeURIComponent(location.pathname + location.search + location.hash)
		throw new Error(t('api.signingIn'))
	}
	if (!res.ok) throw new Error((await res.text()).trim() || t('api.serverAnswered', { status: res.status }))
	return res.json()
}

const INSTALL = 'https://raw.githubusercontent.com/part-avocado/helios/main/install'
// The name of the sync key made for cloud sessions.
const CLOUD_KEY = 'Cloud sessions'
// setupCommands are the one line to paste on each OS: install (or update),
// then connect to this site. install.ps1 puts helios on this session's
// PATH; install.sh only on a new terminal's, so its own path is named.
function setupCommands() {
	return {
		sh: `curl -fsSL ${INSTALL}.sh | sh && ~/.local/bin/helios login -server ${location.origin}`,
		ps: `irm ${INSTALL}.ps1 | iex; helios login -server ${location.origin}`,
	}
}

// The desktop app's installers for each install tab, from its latest release
// (helios-sdk), which publishes each under a name without its version too.
const APP_DOWNLOAD = 'https://github.com/part-avocado/helios-sdk/releases/latest/download/helios-app_'
const APP_FILES = { mac: ['macos.dmg'], linux: ['amd64.deb', 'linux_amd64.tar.gz'], windows: ['windows_amd64_setup.exe'] }
const DOWNLOAD_ICON = '<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M8 2.5v8M4.5 7 8 10.5 11.5 7M3 13.5h10" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>'
const appDownloads = (os) => `<div class="setup-app"><span>${t('setup.app.or')}</span><b>${t('setup.app')}</b>${APP_FILES[os].map((f) =>
	`<a class="btn small" href="${APP_DOWNLOAD}${f}">${DOWNLOAD_ICON}${f.slice(f.indexOf('.'))}</a>`).join('')}</div>`

// A command, or a prompt, in a box with a Copy button.
const cmd = (text, kind = '') => `<div class="cmd ${kind}"><code>${esc(text)}</code><button class="copy" type="button">${t('common.copy')}</button></div>`
const promptBox = (text) => `<div class="prompt"><code>${esc(text)}</code><button class="copy" type="button">${t('common.copy')}</button></div>`

// Where a person's agent runs decides how its time reaches this site, so
// setup starts by asking, then shows that path's steps one at a time. A
// path's name is also a hash of the settings page: settings.html#amp-cloud
// opens the steps for Amp's cloud threads.
const SETUP_PATHS = ['computer', 'claude-code-web', 'amp-cloud', 'cloud-machine', 'chat-apps']
// The sync key each cloud path makes. Making one again replaces the last, so
// a cloud environment needs the newest key only.
const PATH_KEYS = { 'claude-code-web': 'Claude Code on the web', 'amp-cloud': CLOUD_KEY, 'cloud-machine': 'Cloud machines' }
// What an agent on a cloud machine is asked to run, to show it is set up.
// The installer puts helios there, which may not be on the agent's PATH.
const PING_PROMPT = 'Run ~/.local/bin/helios ping and show me its output.'

// renderSetup fills el with the setup steps: an opening card, the question
// of where the person's agent runs, and then that path's steps. A computer
// connects with `helios login` and a code typed on the last step, which posts
// to /connect. Each other path makes a sync key here, says where to put it,
// and ends on a step that waits for the key's first use, such as from
// `helios ping`, and then says it is done. With again, for a person who has
// connected something already, the opening card says so. With start, one of
// SETUP_PATHS, the steps open at that path's first step.
function renderSetup(el, again = false, start = null) {
	const { sh, ps } = setupCommands()
	// What to paste into an agent so it does the setup itself. The questions
	// helios setup asks are answered up front, since an agent can't answer them.
	const prompt = t('setup.agentPrompt', {
		sh: `curl -fsSL ${INSTALL}.sh | HELIOS_NO_SETUP=1 sh`,
		ps: `$env:HELIOS_NO_SETUP=1; irm ${INSTALL}.ps1 | iex`,
		connect: `helios login -server ${location.origin}`,
	})
	const cloudInstall = `curl -fsSL ${INSTALL}.sh | HELIOS_CLOUD=1 sh`

	let path = SETUP_PATHS.includes(start) ? start : null
	let mode = 'self' // or 'agent', on a computer
	let os = null // the tab picked on the install step, kept when coming back to it
	let made = null // the key made on this visit for path, shown once
	let wait = 0 // the timer of a step that waits to hear from a key
	let now = -1 // the step shown

	const keyText = () => made ? made.key : t('setup.key.placeholder')
	const install = () => mode === 'agent'
		? `<p>${t('setup.agent.p')}</p>${promptBox(prompt)}`
		: `<p>${t('setup.install.p')}</p>
			<div class="cmdbox setup-cmd" data-tabs${os ? ` data-default="${os}"` : ''}>
				<div class="tabs" role="tablist">
					<button type="button" data-tab="mac" role="tab">${t('os.mac')}</button>
					<button type="button" data-tab="linux" role="tab">${t('os.linux')}</button>
					<button type="button" data-tab="windows" role="tab">${t('os.windows')}</button>
				</div>
				<div class="tab-panel" data-tab="mac">${cmd(sh)}${appDownloads('mac')}</div>
				<div class="tab-panel" data-tab="linux">${cmd(sh)}${appDownloads('linux')}</div>
				<div class="tab-panel" data-tab="windows">${cmd(ps, 'ps')}${appDownloads('windows')}</div>
			</div>`
	// The step that makes path's key, which later steps fill in.
	const keyStep = {
		h: () => t('setup.key.h'),
		body: () => `<p>${t('setup.key.p')}</p>
			<p><button class="btn small${made ? '' : ' primary'}" type="button" data-make-key>${t(made ? 'setup.key.again' : 'setup.key.make')}</button></p>
			${made ? `<div class="cmdbox">${cmd(made.key, 'plain')}</div><p class="fine">${t('setup.key.made', { name: esc(PATH_KEYS[path]) })}</p>` : ''}
			<p class="fine" data-key-note role="status" hidden></p>`,
		next: () => t('setup.next'),
	}
	// The last step of a path: what to do, and a line that waits for the site to hear from it.
	const checkStep = (body) => ({
		h: () => t('setup.check.h'),
		body: () => `${body()}<div class="setup-wait" data-wait role="status"><span class="dot live"></span><span>${t('setup.check.waiting')}</span></div>`,
		waits: true,
	})
	// Each path's steps after the first question.
	const paths = {
		computer: [
			{
				h: () => t('setup.choose.h'),
				body: () => `<div class="setup-choices">
						<button type="button" class="setup-choice" data-mode="self"><b>${t('setup.mode.self')}</b><span>${t('setup.choose.self')}</span></button>
						<button type="button" class="setup-choice" data-mode="agent"><b>${t('setup.mode.agent')}</b><span>${t('setup.choose.agent')}</span></button>
					</div>`,
			},
			{ h: () => t(mode === 'agent' ? 'setup.agentStep.h' : 'setup.install.h'), body: install, next: () => t(mode === 'agent' ? 'setup.pasted' : 'setup.ran') },
			{
				h: () => t('setup.tools.step.h'),
				body: () => `<p>${t('setup.tools.step.p')}</p>
					<div class="cmdbox tools" data-tabs data-default="claude">
						<div class="tabs" role="tablist">
							<button type="button" data-tab="claude" role="tab">Claude Code</button>
							<button type="button" data-tab="codex" role="tab">Codex</button>
							<button type="button" data-tab="amp" role="tab">Amp</button>
						</div>
						<div class="tab-panel" data-tab="claude"><p>${t('setup.tools.claude')}</p></div>
						<div class="tab-panel" data-tab="codex"><p>${t('setup.tools.codex')}</p></div>
						<div class="tab-panel" data-tab="amp"><p>${t('setup.tools.amp1')}</p>${cmd('helios setup amp')}<p>${t('setup.tools.amp2')}</p></div>
					</div>`,
				next: () => t('setup.next'),
			},
			{
				h: () => t('setup.connect.h'),
				body: () => `<p>${t('setup.connect.p')}</p>
					<form class="code-form fieldrow" method="post" action="/connect">
						<input name="user_code" aria-label="${esc(t('setup.connect.label'))}" autocomplete="off" autocapitalize="characters" spellcheck="false" placeholder="XXXX-XXXX" maxlength="12" required>
						<button class="btn primary">${t('setup.connect.go')}</button>
					</form>
					<p class="callout warning">${t('setup.connect.fine')}</p>
					<p class="fine">${t('setup.connect.ping')}</p>
					<p class="fine">${t('setup.connect.app')}</p><div class="cmdbox">${cmd(`helios login -server ${location.origin}`, 'plain')}</div>`,
			},
		],
		'claude-code-web': [
			keyStep,
			{
				h: () => t('setup.web.vars.h'),
				body: () => `<p>${t('setup.web.vars.p')}</p>${promptBox(`HELIOS_SERVER=${location.origin}\nHELIOS_KEY=${keyText()}`)}<p class="fine">${t('setup.web.vars.fine')}</p>`,
				next: () => t('setup.next'),
			},
			{
				h: () => t('setup.web.net.h'),
				body: () => `<p>${t('setup.web.net.p')}</p><div class="cmdbox">${cmd(location.host, 'plain')}</div><p class="fine">${t('setup.web.net.fine')}</p>`,
				next: () => t('setup.next'),
			},
			{
				h: () => t('setup.web.script.h'),
				body: () => `<p>${t('setup.web.script.p')}</p><div class="cmdbox">${cmd(cloudInstall, 'plain')}</div><p class="fine">${t('setup.web.script.fine')}</p>`,
				next: () => t('setup.saved'),
			},
			checkStep(() => `<p>${t('setup.web.check.p')}</p>${promptBox(PING_PROMPT)}<p class="fine">${t('setup.web.check.fine')}</p>`),
		],
		'amp-cloud': [
			keyStep,
			{
				h: () => t('setup.cloud.step2.h'),
				body: () => `<p>${t('setup.cloud.step2.p')}</p>${promptBox(t('setup.cloudPrompt', { origin: location.origin }))}`,
				next: () => t('setup.pasted'),
			},
			{ h: () => t('setup.amp.key.h'), body: () => `<p>${t('setup.amp.key.p')}</p>`, next: () => t('setup.next') },
			checkStep(() => `<p>${t('setup.amp.check.p')}</p><p class="fine">${t('setup.amp.check.fine')}</p>`),
		],
		'cloud-machine': [
			keyStep,
			{
				h: () => t('setup.vm.vars.h'),
				body: () => `<p>${t('setup.vm.vars.p')}</p>${promptBox(`HELIOS_SERVER=${location.origin}\nHELIOS_KEY=${keyText()}\nHELIOS_CLOUD=1`)}<p class="fine">${t('setup.vm.vars.fine', { host: esc(location.host) })}</p>`,
				next: () => t('setup.next'),
			},
			{
				h: () => t('setup.vm.install.h'),
				body: () => `<p>${t('setup.vm.install.p')}</p><div class="cmdbox">${cmd(cloudInstall, 'plain')}</div><p class="fine">${t('setup.vm.install.fine')}</p>`,
				next: () => t('setup.saved'),
			},
			checkStep(() => `<p>${t('setup.vm.check.p')}</p>${promptBox(PING_PROMPT)}`),
		],
		'chat-apps': [
			{
				h: () => t('setup.chat.add.h'),
				body: () => `<p>${t('setup.chat.add.p')}</p><div class="cmdbox">${cmd(location.origin + '/mcp', 'plain')}</div>
					<dl class="setup-apps">${['Claude', 'ChatGPT'].map((app) => `<div><dt>${app}</dt><dd>${t(`setup.chat.add.${app.toLowerCase()}`)}</dd></div>`).join('')}</dl>
					<p class="fine">${t('setup.chat.add.fine')}</p>`,
				next: () => t('setup.next'),
			},
			checkStep(() => `<p>${t('setup.chat.check.p')}</p>${promptBox(t('setup.chat.check.prompt'))}`),
		],
	}
	const where = {
		h: () => t('setup.where.h'),
		body: () => `<div class="setup-choices setup-where">${SETUP_PATHS.map((p) => `<button type="button" class="setup-choice" data-path="${p}"><b>${t(`setup.where.${p}`)}</b><span>${t(`setup.where.${p}.p`)}</span></button>`).join('')}</div>`,
	}
	const steps = () => [where, ...paths[path ?? 'computer']]

	// listen waits for the site to hear from path's key, or for a chat app's
	// first connection, from what the keys were when the step opened, and then
	// says the path is done. The site's own times are compared, so this
	// browser's clock doesn't matter.
	const listen = async (before) => {
		const box = el.querySelector('[data-wait]')
		if (!box) return
		try {
			const { keys } = await api('/api/sync-keys')
			if (!before) before = new Map(keys.map((k) => [k.id, k.last_used_at ?? 0]))
			else {
				const named = keys.filter((k) => k.name === PATH_KEYS[path])
				const heard = (named.length ? named : keys).find((k) => before.has(k.id) ? (k.last_used_at ?? 0) > before.get(k.id) : path === 'chat-apps' || k.last_used_at)
				if (heard) {
					box.classList.add('done')
					box.innerHTML = `<span class="check" aria-hidden="true">✓</span><span>${t('setup.check.heard', { name: esc(heard.name) })} ${t(`setup.done.${path}`)}</span>`
					box.closest('.setup-flow').querySelector('.setup-nav').insertAdjacentHTML('beforeend', `<button class="btn primary" type="button" data-go="-1">${t('setup.finish')}</button>`)
					document.dispatchEvent(new Event('sync-keys-changed'))
					return
				}
			}
		} catch {}
		wait = setTimeout(() => listen(before), 4000)
	}

	// show puts step at on the page; -1 is the opening card.
	const show = (at, focus = true) => {
		clearTimeout(wait)
		now = at
		if (at < 0) {
			el.innerHTML = `<div class="setup-flow setup-intro">
				<h2 tabindex="-1">${t(again ? 'setup.start.againH' : 'setup.start.h')}</h2>
				<p class="muted">${t(again ? 'setup.start.againP' : 'setup.start.p')}</p>
				<button class="btn primary" type="button" data-go="0">${t(again ? 'setup.start.againGo' : 'setup.intro.go')}</button>
			</div>`
		} else {
			const all = steps()
			const step = all[at]
			el.innerHTML = `<div class="setup-flow">
				<div class="setup-progress">
					<span>${path ? t('setup.progressPath', { n: at + 1, total: all.length, path: t(`setup.where.${path}`) }) : t('setup.progress', { n: at + 1, total: all.length })}</span>
					<ol aria-hidden="true">${all.map((_, i) => `<li class="${i < at ? 'done' : i === at ? 'now' : ''}"></li>`).join('')}</ol>
				</div>
				<h3 tabindex="-1">${step.h()}</h3>
				<div class="setup-body">${step.body()}</div>
				<div class="setup-nav">
					<button class="btn" type="button" data-go="${at - 1}">${t('setup.back')}</button>
					${step.next ? `<button class="btn primary" type="button" data-go="${at + 1}">${step.next()}</button>` : ''}
				</div>
			</div>`
			if (step.waits) listen(null)
		}
		initTabs(el)
		for (const b of el.querySelectorAll('.setup-cmd .tabs button')) b.addEventListener('click', () => (os = b.dataset.tab))
		if (!focus) return
		// The code is what the last step is for; elsewhere the step's title, so a screen reader reads it.
		const code = el.querySelector('input[name="user_code"]')
		;(code || el.querySelector('h2, h3')).focus()
	}

	// makeKey makes path's key, replacing the last one of its name, and shows it on this step.
	const makeKey = async (button) => {
		button.disabled = true
		try {
			made = await api('/api/sync-keys', { method: 'POST', body: JSON.stringify({ name: PATH_KEYS[path], replace: true }) })
			// A key made when the one for Amp's cloud was named after Amp goes too.
			if (path === 'amp-cloud') {
				const { keys } = await api('/api/sync-keys').catch(() => ({ keys: [] }))
				for (const k of keys) if (k.name === 'Amp cloud') await api('/api/sync-keys/' + k.id, { method: 'DELETE' }).catch(() => {})
			}
			document.dispatchEvent(new Event('sync-keys-changed')) // so a list of them shows it
			show(now)
		} catch (err) {
			const note = el.querySelector('[data-key-note]')
			Object.assign(note, { textContent: err.message, hidden: false })
			button.disabled = false
		}
	}

	el.onclick = (e) => {
		const choice = e.target.closest('[data-path]')
		if (choice) {
			if (path !== choice.dataset.path) made = null
			path = choice.dataset.path
			return show(1)
		}
		const how = e.target.closest('[data-mode]')
		if (how) {
			mode = how.dataset.mode
			return show(2)
		}
		const make = e.target.closest('[data-make-key]')
		if (make) return makeKey(make)
		const go = e.target.closest('[data-go]')
		if (go) show(Number(go.dataset.go))
	}
	if (path) show(1, false)
	else show(-1, false)
}
