// The projects page: every project worked on in the range picked, as a card,
// with the time spent on it. A card opens the dashboard for just that
// project. The server adds up each project (/api/dashboard, through
// reports.js): on the hosted site from the visitor's synced stats, from
// `helios dashboard` from this computer's. The page shows at once, and the
// cards fill in as they arrive, with a small note while they are fetched.
const hosted = 'hosted' in document.documentElement.dataset
const params = new URLSearchParams(location.search)
// Set when a reviewer opens someone else's projects, as on the dashboard.
const viewing = hosted ? params.get('user') : null
let data = null // the server's latest answer
let live = false // whether `helios dashboard` has answered
let days = rangeFrom(params)
let query = params.get('q') || ''
// The GitHub repositories the visitor linked to each of their projects, by key, once loaded.
let linked = new Map()
// The visitor's own projects from /api/projects, by key: their repositories and whether their profile shows them.
let owned = new Map()
// The hours the visitor submitted (/api/submissions), the newest first, once loaded.
let submitted = []

// A project named by its repository, such as github.com/owner/name, links to it.
const REPO = /^(github\.com|gitlab\.com|codeberg\.org|bitbucket\.org)\/[\w.-]+\/[\w.-]+$/
const repoOf = (key) => (REPO.test(key) ? key : '')

const LINK = '<svg viewBox="0 0 16 16" width="13" height="13" aria-hidden="true"><path d="M9 2.5h4.5V7M13.5 2.5 7.5 8.5M12 9.5v3a1 1 0 0 1-1 1H3.5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h3" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>'

// The page shows one of three things: the projects, that there are none yet,
// or a notice. It starts on the projects, which fill in when they arrive.
function reveal(id) {
	for (const part of ['content', 'empty', 'notice']) $(part).hidden = part !== id
	$('range').hidden = id !== 'content'
}

function notice(title, html, retry = false) {
	reveal('notice')
	$('status').textContent = ''
	$('notice-title').textContent = title
	$('notice-text').innerHTML = html
	$('notice-actions').hidden = !retry
}

// dashURL is the dashboard for one project, for the same person and range.
function dashURL(key) {
	const q = new URLSearchParams()
	if (viewing) q.set('user', viewing)
	q.set('project', key)
	if (days !== 30) q.set('days', String(days))
	return 'dashboard.html?' + q
}

function card(p, max) {
	const repos = linked.get(p.key) ?? (repoOf(p.key) ? [repoOf(p.key)] : [])
	const repo = repos[0]
	const tools = p.tools.map((tool) => `<span class="tag">${esc(tool === 'unknown' ? t('dash.unknownTool') : tool)}</span>`).join('')
	return `<article class="project-card">
		<h2><a class="open" href="${esc(dashURL(p.key))}" title="${esc(t('projects.open', { name: p.name }))}">${esc(p.name)}</a></h2>
		<p class="key">${repo ? `<a class="repo" href="https://${esc(repo)}" rel="nofollow noopener" title="${esc(t('projects.repo', { repo }))}"><span>${esc(repo)}</span>${LINK}</a>${repos.length > 1 ? ` <span class="muted">+${repos.length - 1}</span>` : ''}` : `<span title="${esc(p.key)}">${esc(p.key)}</span>`}</p>
		<div class="time"><b>${dur(p.engaged_seconds)}</b><span class="muted">${t('projects.share', { pct: p.share + '%' })}</span></div>
		<div class="track" aria-hidden="true"><div class="fill" style="width:${max ? (p.engaged_seconds / max) * 100 : 0}%"></div></div>
		<dl class="facts-row">
			<div><dt>${t('dash.col.prompts')}</dt><dd>${count(p.prompts)}</dd></div>
			<div><dt>${t('projects.lastActive')}</dt><dd title="${esc(new Date(p.last_active).toLocaleString(LANG))}">${esc(ago(p.last_active))}</dd></div>
		</dl>
		<p class="tools">${tools}</p>
		${hosted && !viewing ? `<button class="btn small submit" type="button" data-submit="${esc(p.key)}">${t('submit.button')}</button>` : ''}
	</article>`
}

function render() {
	if (!data) return
	if (!data.has_data) return showEmpty()
	reveal('content')
	// The server sends the projects in range, the most engaged first; the search only narrows them.
	const inRange = data.projects.filter((p) => p.engaged_seconds > 0)
	const words = query.toLowerCase().split(/\s+/).filter(Boolean)
	const shown = inRange.filter((p) => words.every((w) => (p.name + ' ' + p.key).toLowerCase().includes(w)))
	const max = Math.max(0, ...inRange.map((p) => p.engaged_seconds))
	$('cards').innerHTML = shown.map((p) => card(p, max)).join('')
	$('count').textContent = shown.length || !words.length ? tn('projects.count', shown.length) : ''
	$('none').hidden = shown.length > 0
	$('none').textContent = inRange.length ? t('projects.noMatch', { q: query.trim() }) : t('projects.noneInRange')
	renderSubmitted()
	heliosRendered('projects', { data, shown, linked, owned, submitted })
}

// renderSubmitted lists the hours the visitor submitted, each with the link to hand a program.
function renderSubmitted(fresh = '') {
	$('submitted').hidden = !submitted.length
	$('submitted-list').innerHTML = submitted.map((s) => `<article class="submitted${s.id === fresh ? ' fresh' : ''}">
		<div class="submitted-head"><b>${esc(s.project)}</b><span class="muted">${esc(t('submit.on', { date: new Date(s.submitted_at).toLocaleDateString(LANG, { dateStyle: 'medium' }) }))}</span></div>
		<dl class="facts-row">
			<div><dt>${t('submit.witnessed')}</dt><dd>${dur(s.witnessed_seconds)}</dd></div>
			<div><dt title="${esc(t('submit.importedHint'))}">${t('submit.imported')}</dt><dd>${dur(s.unwitnessed_seconds)}</dd></div>
			<div><dt>${t('dash.col.prompts')}</dt><dd>${count(s.prompts)}</dd></div>
		</dl>
		${s.id === fresh ? `<p class="msg ok">${t('submit.done')}</p>` : ''}
		${cmd(location.origin + s.link, 'plain')}
	</article>`).join('')
}

// submit submits one project's hours, after the visitor confirms what they are.
async function submit(btn) {
	const key = btn.dataset.submit
	btn.disabled = true
	try {
		const p = await api('/api/submissions/preview?project=' + encodeURIComponent(key))
		const since = p.from ? t('submit.sinceLast', { date: new Date(p.from).toLocaleString(LANG, { dateStyle: 'medium', timeStyle: 'short' }) }) : t('submit.sinceStart')
		if (!confirm(t('submit.confirm', { name: p.project, witnessed: dur(p.witnessed_seconds), imported: dur(p.unwitnessed_seconds), since }))) return
		const made = await api('/api/submissions', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ project: key }) })
		submitted = [made, ...submitted]
		renderSubmitted(made.id)
		$('submitted').scrollIntoView({ behavior: 'smooth', block: 'start' })
	} catch (e) {
		alert(e.message)
	} finally {
		btn.disabled = false
	}
}

function showEmpty() {
	if (viewing) return notice(t('dash.notice.nothingSynced'), t('dash.notice.noComputers'))
	reveal('empty')
	$('empty-text').innerHTML = hosted ? t('projects.empty.hosted') : t('projects.empty.local')
}

// syncURL keeps the range and the search in the address, so the view can be linked and reloaded.
function syncURL() {
	const url = new URL(location.href)
	if (days !== 30) url.searchParams.set('days', String(days))
	else url.searchParams.delete('days')
	if (query.trim()) url.searchParams.set('q', query.trim())
	else url.searchParams.delete('q')
	if (url.href !== location.href) history.replaceState(history.state, '', url)
}

let timer = 0
const again = (fn, ms) => {
	clearTimeout(timer)
	timer = setTimeout(fn, ms)
}

// load asks for the projects of the range picked, and shows them. On the
// hosted site it asks again every five minutes; from `helios dashboard`,
// every 30 seconds, as the logs grow.
async function load() {
	clearTimeout(timer)
	let body
	// Asked for alongside the numbers, not after them, so the page waits for one call.
	const mine = hosted && !viewing ? api('/api/projects').catch(() => null) : null
	const subs = hosted && !viewing ? api('/api/submissions').catch(() => null) : null
	try {
		body = await summary({ days, user: viewing })
		if (!body) return // overtaken by a newer range, whose answer is on its way
	} catch (e) {
		if (hosted) {
			if (data) $('status').textContent = t('dash.status.unreachable')
			else notice(viewing ? t('dash.notice.cannotLoadThese') : t('dash.notice.cannotLoadYour'), esc(e.message), true)
			return again(load, 15000)
		}
		if (!live) return notice(t('dash.notice.liveOnComputer'), t('dash.notice.liveHowTo'))
		$('status').textContent = t('dash.status.lostContact')
		return again(load, 5000)
	}
	if (hosted) {
		if (viewing) {
			$('title').textContent = body.person.name ? t('projects.for', { name: body.person.name }) : t('projects.theirs')
			document.querySelector('.nav .links .active')?.classList.remove('active')
		} else {
			showBan(body.ban)
			const [own, sent] = await Promise.all([mine, subs])
			if (sent) submitted = sent.submissions
			if (own) {
				linked = new Map(own.projects.map((p) => [p.key, p.repos]))
				owned = new Map(own.projects.map((p) => [p.key, p]))
			}
		}
		if (!body.computers.length) {
			data = null
			$('status').textContent = ''
			showEmpty()
			return again(load, 10000) // so the projects appear as soon as the first sync lands
		}
		const last = Math.max(...body.computers.map((c) => c.synced_at))
		const stale = Date.now() - last > 3 * 86400000
		$('status').innerHTML = `<span class="dot${stale ? ' old' : ''}"></span>${t('dash.status.synced', { ago: esc(ago(last)), from: tn('common.computer', body.computers.length) })}`
	} else {
		live = true
		$('status').innerHTML = `<span class="dot live"></span>${t('dash.status.live', { time: new Date().toLocaleTimeString(LANG) })}`
	}
	data = body
	render()
	again(load, hosted ? 5 * 60000 : 30000)
}

for (const b of document.querySelectorAll('#range button')) {
	b.setAttribute('aria-pressed', String(Number(b.dataset.days) === days))
	b.addEventListener('click', () => {
		days = Number(b.dataset.days)
		for (const o of document.querySelectorAll('#range button')) o.setAttribute('aria-pressed', String(o === b))
		syncURL()
		load()
	})
}
$('search').value = query
$('search').addEventListener('input', () => {
	query = $('search').value
	syncURL()
	render()
})
$('search').addEventListener('keydown', (e) => {
	if (e.key === 'Escape' && $('search').value) {
		$('search').value = query = ''
		syncURL()
		render()
	}
})
$('notice-retry').addEventListener('click', () => load())
$('cards').addEventListener('click', (e) => {
	const btn = e.target.closest('[data-submit]')
	if (btn) submit(btn)
})

// On the site the first answer is quick, so the page waits for it. From
// helios dashboard on a computer with years of logs, the first count can
// take seconds, so the page shows at once and says it is fetching.
if (!hosted) ready()
load().finally(ready)
