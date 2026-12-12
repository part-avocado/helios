// The review app. What it shows depends on the visitor's level: a reviewer
// (2) looks a person up and reads their total for each project; a neoadmin
// (1) and a superadmin (0) read everything and manage reviewers and bans.
// The server decides what each may do. This page only leaves out what the
// server would refuse.
const $ = (id) => document.getElementById(id)
const view = $('view')
const root = document.documentElement
// The side menu stays folded to its icons for whoever folded it.
const SIDE = 'helios-review-side'
try {
	if (localStorage.getItem(SIDE) === 'closed') root.dataset.side = 'closed'
} catch {
	// Storage is blocked, so the choice lasts for this page only.
}
// The keys that go to the search box.
const KEYS = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘K' : 'Ctrl K'
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`)
const dur = (sec) => {
	const m = Math.round(sec / 60)
	return m < 60 ? `${m}m` : `${Math.floor(m / 60)}h ${String(m % 60).padStart(2, '0')}m`
}
const num = (n) => Number(n).toLocaleString()
const plural = (n, one, many = one + 's') => `${num(n)} ${n === 1 ? one : many}`
const when = (ms) => new Date(ms).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
const exact = (ms) => new Date(ms).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'medium' })
const longDate = (ms) => new Date(ms).toLocaleDateString(undefined, { dateStyle: 'long' })

// ago says how far from now a time is, such as "3 minutes ago" or "in 2 days".
function ago(ms) {
	const fmt = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' })
	const seconds = (ms - Date.now()) / 1000
	for (const [unit, size] of [['day', 86400], ['hour', 3600], ['minute', 60]]) {
		if (Math.abs(seconds) >= size) return fmt.format(Math.round(seconds / size), unit)
	}
	return 'just now'
}

const LEVELS = ['Superadmin', 'Neoadmin', 'Reviewer']
const CAN = [
	'see every account, add and remove neoadmins and reviewers, and ban anyone except other superadmins',
	'see every account, add and remove reviewers, and ban members and reviewers',
	'look people up by Slack ID and see their total and work blocks for each project',
]
// Who is signed in: {name, slack_id, level}.
let me = null

// api calls the review API as the signed-in visitor, and throws the server's
// own words when it refuses.
async function api(path, init) {
	const res = await fetch('/api/review' + path, { cache: 'no-store', ...init })
	if (res.status === 401) {
		location.href = '/login?next=' + encodeURIComponent('/review/')
		throw new Error('Signing you in again…')
	}
	if (!res.ok) throw new Error((await res.text()).trim() || `Request failed (${res.status}). Try again.`)
	return res.json()
}
const send = (method, path, body) => api(path, { method, body: body === undefined ? undefined : JSON.stringify(body) })

const badge = (level) => `<span class="badge l${level}">${LEVELS[level]}</span>`
const named = (name, slack) => `${name ? `<b>${esc(name)}</b> ` : ''}<code>${esc(slack)}</code>`
const head = (title, extra = '') => `<div class="dash-head"><h1>${title}</h1>${extra}</div>`
const notice = (title, text) => `<div class="empty"><h2>${esc(title)}</h2><p class="muted">${esc(text)}</p></div>`
// lookup is the search box at the top of a page. Whoever has the list of
// people finds one by name or Slack ID, as in Home's box. A reviewer has no
// list, and types a Slack ID.
const lookup = () => `<form class="lookup" role="search" data-form="find">
	<input name="q" autocomplete="off" spellcheck="false" required ${me.level === 2
		? 'aria-label="Slack ID" placeholder="Slack ID, such as U012ABCDEF"'
		: 'aria-label="Search people" placeholder="Name or Slack ID" role="combobox" aria-expanded="false" aria-autocomplete="list"'}>
	<button class="btn">Look up</button>
	${me.level === 2 ? '' : '<div class="rv-found" role="listbox" hidden></div>'}
</form>`

function say(el, text, ok = false) {
	el.textContent = text
	el.className = 'msg ' + (ok ? 'ok' : 'bad')
	el.hidden = false
}

// ---- Home

// Everyone that a search box looks through. A reviewer has no list, and looks a person up by Slack ID.
let everyone = []
const SEARCH = '<svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><circle cx="7" cy="7" r="4.5"/><path d="M10.5 10.5 14 14"/></svg>'
const asSlackID = (text) => text.trim().replace(/^<@|>$/g, '').toUpperCase()
const SLACK_ID = /^[UW][A-Z0-9]{4,}$/
// The words typed in a search box, and whether a person's name or Slack ID holds them all.
const wordsIn = (input) => (input?.value ?? '').toLowerCase().split(/\s+/).filter(Boolean)
const holds = (p, words) => words.every((w) => `${p.name} ${p.slack_id}`.toLowerCase().includes(w))
const personName = (p) => p.name || (p.deleted_at ? 'Deleted account' : 'No name')

function greeting() {
	const hour = new Date().getHours()
	return hour >= 5 && hour < 12 ? 'Good morning' : hour >= 12 && hour < 18 ? 'Good afternoon' : 'Good evening'
}

async function home() {
	const limited = me.level === 2
	let note = "To get a Slack ID, open their Slack profile, choose ⋮, then Copy member ID. Reviewers see each project's total and work blocks, but not computers, days, or the log."
	if (!limited) {
		everyone = (await api('/people')).people
		const flagged = everyone.filter((p) => p.flagged).length
		const last = Math.max(0, ...everyone.map((p) => p.synced_at ?? 0))
		note = [plural(everyone.length, 'person', 'people'), flagged ? `${num(flagged)} with flagged reports` : 'no flagged reports', last ? `last sync ${ago(last)}` : 'nothing synced yet'].join(' - ')
	}
	return `<div class="rv-home">
		<h1>${greeting()}${me.name ? `, ${esc(me.name)}` : ''}</h1>
		<form class="rv-find" role="search" data-form="find">
			<label>${SEARCH}<input id="find" name="q" autocomplete="off" spellcheck="false" ${limited
				? 'aria-label="Slack ID" placeholder="Slack ID, such as U012ABCDEF" required'
				: 'aria-label="Search people" placeholder="Search people…" role="combobox" aria-expanded="false" aria-controls="found" aria-autocomplete="list"'}><kbd>${KEYS}</kbd></label>
			<div class="rv-found" id="found" role="listbox" hidden></div>
		</form>
		<p class="note">${esc(note)}</p>
		${recentChips()}
	</div>`
}

// showFound lists, under a search box, the people whose name or Slack ID
// holds every word typed. Someone who never signed in is not among them, so
// a Slack ID that matches no one can still be looked up. On People the table
// is the list: it narrows to who matches, and the box under the search opens
// only when no one does.
async function showFound(form) {
	const input = form.elements.q, box = form.querySelector('.rv-found')
	if (!everyone.length) everyone = (await api('/people')).people
	const words = wordsIn(input)
	const table = view.querySelector('table.people')
	const hits = table ? drawPeople() : !words.length ? [] : everyone.filter((p) => holds(p, words))
	const rows = table ? [] : hits.slice(0, 8)
		.map((p) => `<a role="option" href="#/person/id:${p.id}"><span class="grow"><b>${esc(personName(p))}</b>${p.slack_id ? ` <code>${esc(p.slack_id)}</code>` : ''}</span>${p.banned ? '<span class="badge banned">Banned</span>' : ''}${p.flagged ? `<span class="badge flagged">${num(p.flagged)} flagged</span>` : ''}<small>${dur(p.engaged_seconds)}</small></a>`)
	const id = asSlackID(input.value)
	if (!hits.length && SLACK_ID.test(id)) rows.push(`<a role="option" href="#/person/${encodeURIComponent(id)}"><span class="grow">Look up Slack ID <code>${esc(id)}</code></span></a>`)
	box.innerHTML = rows.join('') || '<p>No match. To find someone who hasn\'t signed in, enter their Slack ID, such as U012ABCDEF.</p>'
	box.querySelector('a')?.setAttribute('aria-selected', 'true')
	box.hidden = !words.length || Boolean(table && hits.length)
	input.setAttribute('aria-expanded', String(!box.hidden))
}
// A search box lists people only for those who have the list. If the list
// can't be read, a Slack ID typed in full still opens its person.
const find = (form) => me.level < 2 && showFound(form).catch(() => {})


// ---- People

// How People's table is narrowed and ordered, kept while the app is open.
// The server lists people by their last sync, newest first.
const listing = { synced: false, by: '' }
const ORDERS = {
	'': ['Last sync, newest first', null],
	name: ['Name', (a, b) => personName(a).localeCompare(personName(b))],
	engaged: ['Engaged, most first', (a, b) => b.engaged_seconds - a.engaged_seconds],
	flagged: ['Flagged, most first', (a, b) => b.flagged - a.flagged],
}

// drawPeople fills People's table: who matches the words in the search box,
// only those who have synced if asked, in the order chosen. It returns them.
function drawPeople() {
	const words = wordsIn(view.querySelector('.lookup input'))
	const list = everyone.filter((p) => holds(p, words) && (!listing.synced || p.synced_at))
	if (ORDERS[listing.by][1]) list.sort(ORDERS[listing.by][1])
	$('people-rows').innerHTML = list.map((p) => `<tr data-id="${p.id}"${p.banned ? ' class="is-banned"' : ''}>
		<td><a href="#/person/id:${p.id}">${esc(personName(p))}</a>${p.banned ? ' <span class="badge banned">Banned</span>' : ''}</td>
		<td>${p.slack_id ? `<code>${esc(p.slack_id)}</code>` : '<span class="muted">none</span>'}</td>
		<td>${dur(p.engaged_seconds)}</td><td>${p.computers}</td>
		<td>${p.flagged ? `<a class="flag" href="#/person/id:${p.id}">${p.flagged}</a>` : '<span class="muted">0</span>'}</td>
		<td>${p.synced_at ? esc(ago(p.synced_at)) : '<span class="muted">never</span>'}</td>
	</tr>`).join('') || `<tr><td colspan="6" class="muted">${everyone.length ? 'No one matches.' : 'No one has signed in yet.'}</td></tr>`
	$('people-count').textContent = `${list.length < everyone.length ? `${num(list.length)} of ` : ''}${plural(everyone.length, 'person', 'people')}`
	labelCells(view)
	return list
}

async function people() {
	everyone = (await api('/people')).people
	afterDraw = drawPeople
	return head('People', `<span class="status" id="people-count"></span>${lookup()}`) + `<div class="panel">
		<div class="people-tools">
			<label class="check"><input type="checkbox" data-people="synced"${listing.synced ? ' checked' : ''}>Synced only</label>
			<label>Order<select data-people="by">${Object.entries(ORDERS).map(([by, [name]]) => `<option value="${by}"${by === listing.by ? ' selected' : ''}>${name}</option>`).join('')}</select></label>
		</div>
		<div class="table-scroll"><table class="data people stack">
			<thead><tr><th>Name</th><th>Slack ID</th><th>Active, past year</th><th>Sources</th><th>Flagged</th><th>Last sync</th></tr></thead>
			<tbody id="people-rows"></tbody>
		</table></div>
	</div>
	<p class="muted fine">Open a person to see their computers, projects, and reports. Type a name or Slack ID to filter.</p>`
}

// ---- One person

function projectTable(projects) {
	if (!projects.length) return '<p class="muted">No project time yet.</p>'
	const total = projects.reduce((sum, p) => sum + p.engaged_seconds, 0)
	return `<div class="table-scroll"><table class="data left stack">
		<tr><th>Project</th><th>Share</th><th>Active, past year</th></tr>
		${projects.map((p) => `<tr><td>${esc(p.name)}</td><td>${Math.round((100 * p.engaged_seconds) / total)}%</td><td>${dur(p.engaged_seconds)}</td></tr>`).join('')}
	</table></div>`
}

// ---- Project activity: graphs drawn from a project's work blocks

// A block, as the server sends it.
const B = { start: 0, end: 1, engaged: 2, prompts: 3, tin: 4, tout: 5, added: 6, removed: 7, kept: 8, computer: 9 }
const HOUR = 3600_000
const DAY_MS = 86400_000
const localDay = (ms) => {
	const d = new Date(ms)
	return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
// dayAt is the reviewer's midnight starting a YYYY-MM-DD day, k days on.
const dayAt = (day, k = 0) => {
	const [y, m, d] = day.split('-').map(Number)
	return new Date(y, m - 1, d + k).getTime()
}
const isDay = (s) => /^\d{4}-\d{2}-\d{2}$/.test(s ?? '')
const compact = (n) => (n >= 1e6 ? `${(n / 1e6).toFixed(1)}M` : n >= 1e4 ? `${Math.round(n / 1e3)}k` : num(n))
// perLocalDay adds up engaged time by day in the reviewer's time zone. A block
// that runs past midnight is split, its engaged time spread over its length.
function perLocalDay(blocks) {
	const per = new Map()
	for (const b of blocks) {
		const span = b[B.end] - b[B.start]
		for (let t = b[B.start]; ; ) {
			const next = Math.min(b[B.end], new Date(t).setHours(24, 0, 0, 0))
			const day = localDay(t)
			per.set(day, (per.get(day) ?? 0) + (span ? (b[B.engaged] * (next - t)) / span : b[B.engaged]))
			if (next >= b[B.end]) break
			t = next
		}
	}
	return per
}

// checks looks for what a reviewer should ask about in one project's blocks.
// Each check says what it found, and whether that is worth a look.
function checks(blocks) {
	const out = []
	// Time on this project counted on two computers at once: while k computers
	// are working at the same moment, k - 1 of them count it again.
	let overlap = 0
	const edges = []
	for (const b of blocks) edges.push([b[B.start], 1, b[B.computer]], [b[B.end], -1, b[B.computer]])
	edges.sort((a, b) => a[0] - b[0] || a[1] - b[1])
	const working = new Map()
	let last = 0
	for (const [at, step, c] of edges) {
		if (working.size > 1) overlap += (working.size - 1) * (at - last)
		last = at
		const n = (working.get(c) ?? 0) + step
		if (n > 0) working.set(c, n)
		else working.delete(c)
	}
	out.push(overlap > 15 * 60_000
		? ['bad', `${dur(overlap / 1000)} was double counted on two computers.`]
		: ['ok', 'No time double counted.'])
	// Long stretches with attention on almost every minute.
	const steady = blocks.filter((b) => b[B.end] - b[B.start] > 4 * HOUR && b[B.engaged] / ((b[B.end] - b[B.start]) / 1000) > 0.9)
	out.push(steady.length
		? ['bad', `${plural(steady.length, 'block')} over 4 hours with almost no breaks.`, 'Engaged more than 90% of the time. See them on the scatter below.']
		: ['ok', 'No long blocks without breaks.'])
	// Code that changed without anyone asking for it.
	const silent = blocks.filter((b) => b[B.added] + b[B.removed] > 0 && b[B.prompts] === 0)
	out.push(silent.length
		? ['warn', `${plural(silent.length, 'block')} changed code with no prompts.`, 'May be hand-written or pasted code.']
		: ['ok', 'Every block that changed code had prompts.'])
	// Many lines for little time.
	const engaged = blocks.reduce((s, b) => s + b[B.engaged], 0)
	const added = blocks.reduce((s, b) => s + b[B.added], 0)
	const pace = engaged ? added / (engaged / 3600) : 0
	out.push(pace > 1500
		? ['warn', `${num(Math.round(pace))} lines added per engaged hour.`, 'Unusually high, even for an agent. Often from generated or vendored files.']
		: ['ok', `${num(Math.round(pace))} lines added per engaged hour.`])
	// Days that are too long to be real.
	const long = [...perLocalDay(blocks)].filter(([, s]) => s > 14 * 3600)
	out.push(long.length
		? ['bad', `${plural(long.length, 'day')} over 14 hours on this project.`, 'In your time zone: ' + long.slice(0, 3).map(([d, s]) => `${dayName(d)}: ${dur(s)}`).join(', ')]
		: ['ok', 'No day over 14 hours.'])
	return out
}

// punchCard draws when in the week they work: a dot per weekday and hour,
// larger for more engaged time, from the whole year. Hours are the reviewer's.
function punchCard(blocks) {
	const grid = Array.from({ length: 7 }, () => new Array(24).fill(0))
	for (const b of blocks) {
		const span = b[B.end] - b[B.start]
		if (!span) continue
		// The engaged time is spread over the hours the block covered.
		for (let t = b[B.start]; t < b[B.end]; ) {
			const d = new Date(t)
			const next = Math.min(b[B.end], new Date(d).setMinutes(60, 0, 0))
			grid[(d.getDay() + 6) % 7][d.getHours()] += (b[B.engaged] * (next - t)) / span
			t = next
		}
	}
	const top = Math.max(1, ...grid.flat())
	const W = 720, cw = (W - 40) / 24, rh = 22
	const names = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']
	let dots = ''
	grid.forEach((row, r) => {
		dots += `<text x="0" y="${r * rh + 15}">${names[r]}</text>`
		row.forEach((s, h) => {
			const radius = s ? 1.5 + 8 * Math.sqrt(s / top) : 1
			dots += `<circle class="${s ? (h < 6 ? 'night' : 'dot') : 'none'}" cx="${(40 + h * cw + cw / 2).toFixed(1)}" cy="${r * rh + 11}" r="${radius.toFixed(1)}"><title>${names[r]} ${String(h).padStart(2, '0')}:00: ${s ? dur(s) : 'nothing'}</title></circle>`
		})
	})
	const hours = [0, 6, 12, 18, 23].map((h) => `<text x="${(40 + h * cw + cw / 2).toFixed(1)}" y="${7 * rh + 12}" text-anchor="middle">${String(h).padStart(2, '0')}</text>`).join('')
	return `<svg class="chart" viewBox="0 0 ${W} ${7 * rh + 16}" role="img" aria-label="Engaged time by weekday and hour">${dots}${hours}</svg>`
}

// blockScatter puts each block at its length across, and the share of it
// that was engaged up. Long blocks near the top had no breaks.
function blockScatter(blocks) {
	const W = 720, H = 200, left = 34, bottom = 20, most = 8 * 3600
	const dots = blocks.map((b) => {
		const wall = (b[B.end] - b[B.start]) / 1000
		const share = wall ? Math.min(1, b[B.engaged] / wall) : 1
		const x = left + (Math.min(wall, most) / most) * (W - left - 8)
		const y = 6 + (1 - share) * (H - bottom - 12)
		const odd = wall > 4 * 3600 && share > 0.9
		return `<circle class="${odd ? 'odd' : 'dot'}" cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" r="${odd ? 5 : 3.5}"><title>${esc(when(b[B.start]))}: ${dur(wall)} long, ${dur(b[B.engaged])} engaged (${Math.round(share * 100)}%), ${plural(b[B.prompts], 'prompt')}, ${num(b[B.added])} lines added</title></circle>`
	}).join('')
	const axis = [0, 2, 4, 6, 8].map((h) => `<text x="${left + (h / 8) * (W - left - 8)}" y="${H - 4}" text-anchor="middle">${h}h${h === 8 ? '+' : ''}</text>`).join('') +
		['100%', '50%', '0%'].map((t, i) => `<text x="0" y="${10 + i * ((H - bottom - 12) / 2)}">${t}</text>`).join('')
	const zone = `<rect class="zone" x="${left + 0.5 * (W - left - 8)}" y="6" width="${0.5 * (W - left - 8)}" height="${0.1 * (H - bottom - 12)}"/>`
	return `<svg class="chart" viewBox="0 0 ${W} ${H}" role="img" aria-label="Each block's length and how much of it was engaged">${zone}${axis}${dots}</svg>`
}

// ---- One project: every series on one time axis
//
// The chart draws what a project's blocks and commits hold, each series as
// a share of its own total, so their shapes line up and any can be laid over
// any other. Where one climbs and the others stay flat is worth a question.
// Below it, the same series per day. Lightweight Charts by TradingView draws
// them (vendor/, Apache 2.0). Its license asks for its notice and a link to
// tradingview.com on the page: the line under the chart is that, in place of
// the logo, which sat over the bars.

const SERIES = [
	{ id: 'added', name: 'Lines added', color: 'accent', on: true },
	{ id: 'removed', name: 'Lines removed', color: 'bad' },
	{ id: 'kept', name: 'Lines kept', color: 'good' },
	{ id: 'committed', name: 'Lines committed', color: 'important', on: true },
	{ id: 'engaged', name: 'Engaged time', color: 'warn', on: true },
	{ id: 'prompts', name: 'Prompts', color: 'pink', on: true },
	{ id: 'tokens', name: 'Tokens written', color: 'teal' },
]
const PALETTE = { pink: '#f472b6', teal: '#2dd4bf' }
const SHOWN = 'helios-review-series'
// Which series are on, for whoever chose them.
let shown = new Set(SERIES.filter((s) => s.on).map((s) => s.id))
try {
	const saved = JSON.parse(localStorage.getItem(SHOWN) ?? 'null')
	if (Array.isArray(saved)) shown = new Set(saved)
} catch {}
const fmt = (id, v) => (id === 'engaged' ? dur(v) : num(Math.round(v)))
// The charts' clock is UTC, so times move by the reviewer's offset to read as theirs.
const localSec = (ms) => Math.floor(ms / 1000) - new Date(ms).getTimezoneOffset() * 60

// series works out, for one project, each series' amount and running total
// in every step of time from its first moment to its last: a day, or an hour
// for a project shorter than ten days. Every step gets a point, quiet ones
// too, so the chart's evenly spaced points are evenly spaced in time.
function series(p) {
	const at = new Map()
	const put = (ms, id, v) => {
		if (!v) return
		const t = localSec(ms)
		const row = at.get(t) ?? {}
		row[id] = (row[id] ?? 0) + v
		at.set(t, row)
	}
	for (const b of p.blocks) {
		put(b[B.start], 'added', b[B.added])
		put(b[B.start], 'removed', b[B.removed])
		put(b[B.start], 'kept', b[B.kept])
		put(b[B.start], 'engaged', b[B.engaged])
		put(b[B.start], 'prompts', b[B.prompts])
		put(b[B.start], 'tokens', b[B.tout])
	}
	for (const c of p.commits ?? []) put(c.t, 'committed', c.added)
	const moments = [...at.keys()]
	const first = Math.min(...moments), last = Math.max(...moments)
	const step = last - first > 10 * 86400 ? 86400 : 3600
	const slot = (t) => Math.floor(t / step) * step
	const steps = new Map()
	if (moments.length) for (let t = slot(first); t <= last; t += step) steps.set(t, {})
	for (const [t, row] of at) {
		const into = steps.get(slot(t))
		for (const id in row) into[id] = (into[id] ?? 0) + row[id]
	}
	const times = [...steps.keys()]
	const total = Object.fromEntries(SERIES.map(({ id }) => [id, times.reduce((n, t) => n + (steps.get(t)[id] ?? 0), 0)]))
	const run = Object.fromEntries(SERIES.map(({ id }) => [id, []]))
	const sums = Object.fromEntries(SERIES.map(({ id }) => [id, 0]))
	for (const t of times) for (const { id } of SERIES) run[id].push((sums[id] += steps.get(t)[id] ?? 0))
	return { times, step, slot, unit: step === 3600 ? 'hour' : 'day', days: times.map((t) => [t, steps.get(t)]), total, run }
}

// spark is a card's small picture: lines added, engaged time, and lines
// committed, each as a share of its total, over the project's life.
function spark(p) {
	const W = 260, H = 56
	const s = series(p)
	if (s.times.length < 2) return `<svg class="spark" viewBox="0 0 ${W} ${H}"></svg>`
	const t0 = s.times[0], t1 = s.times.at(-1)
	const path = (id) => s.total[id] ? `<path class="s-${id}" d="${s.times.map((t, i) => `${i ? 'L' : 'M'}${(((t - t0) / (t1 - t0)) * (W - 4) + 2).toFixed(1)},${(H - 3 - (s.run[id][i] / s.total[id]) * (H - 6)).toFixed(1)}`).join('')}"/>` : ''
	return `<svg class="spark" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" aria-hidden="true">${path('engaged')}${path('committed')}${path('added')}</svg>`
}

// projectCards lists a person's projects, each a link to its own page.
function projectCards(projects, base, c) {
	if (!projects.length) return '<div class="panel"><p class="muted">No work blocks yet. Their computers haven\'t synced any, or synced before the site stored blocks.</p></div>'
	const shown = projects.map((p, i) => [c.cropped ? cropBlocks(p, c) : p, i]).filter(([p]) => !c.cropped || p.blocks.length || p.commits.length)
	if (!shown.length) return '<div class="panel"><p class="muted">No work on these days.</p></div>'
	return `<section class="pcards">${shown.map(([p, i]) => {
		const sum = (k) => p.blocks.reduce((s, b) => s + b[k], 0)
		if (c.cropped) p.engaged_seconds = sum(B.engaged)
		// What the project's page would ask about, so a reviewer knows which to open first.
		const found = checks(p.blocks).filter(([kind]) => kind !== 'ok')
		const flag = found.length ? `<span class="pcard-flag ${found.some(([kind]) => kind === 'bad') ? 'bad' : 'warn'}" title="${esc(found.map(([, text]) => text).join('\n'))}">${found.length} to check</span>` : ''
		return `<div class="pcard-wrap" data-i="${i}"><a class="pcard" href="${base}/p/${i}${c.query}">
			<div class="pcard-top"><b>${esc(p.name)}</b>${flag}<small>${esc(longDate(p.blocks.at(-1)?.[B.end] ?? Date.now()))}</small></div>
			${spark(p)}
			<div class="pcard-nums"><span>${dur(p.engaged_seconds)}</span><span>+${compact(sum(B.added))} lines</span><span>${plural(sum(B.prompts), 'prompt')}</span><span>${plural(p.commits?.length ?? 0, 'commit')}</span></div>
		</a><button class="pcard-add" type="button" data-tally-toggle="${i}" aria-pressed="false">+</button></div>`
	}).join('')}</section>`
}

// ---- Crops: a stretch of time in the address, ?from=…&to=…
//
// Person and project pages crop to whole days (YYYY-MM-DD), in the
// reviewer's time zone. Both ends are included, and either may be left open.
function readCrop(query, kind) {
	const q = new URLSearchParams(query)
	let from = isDay(q.get('from')) ? q.get('from') : '', to = isDay(q.get('to')) ? q.get('to') : ''
	if (from && to && from > to) [from, to] = [to, from]
	const lo = from ? dayAt(from, 0) : -Infinity, hi = to ? dayAt(to, 1) : Infinity
	const query2 = new URLSearchParams({ ...(from && { from }), ...(to && { to }) }).toString()
	return { kind, from, to, lo, hi, cropped: Boolean(from || to), query: query2 ? '?' + query2 : '' }
}
// cropBlocks keeps a project's blocks that touch the crop and its commits made in it.
const cropBlocks = (p, c) => ({ ...p, blocks: p.blocks.filter((b) => b[B.end] > c.lo && b[B.start] < c.hi), commits: (p.commits ?? []).filter((x) => x.t >= c.lo && x.t < c.hi), cropped: c.cropped })
// cropBar draws the crop's controls for a page whose data runs from first to
// last, in the crop's own units. extra is more buttons; whole names the page.
function cropBar(here, c, first, last, note, extra, whole) {
	return `<form class="rv-form pcrop" data-form="crop" data-here="${esc(here)}" data-kind="${c.kind}" data-first="${first}" data-last="${last}">
		<label>From<input type="${c.kind}" name="from" value="${c.from}" min="${first}" max="${last}"></label>
		<label>To<input type="${c.kind}" name="to" value="${c.to}" min="${first}" max="${last}"></label>
		<div class="pcrop-btns">
			<button class="btn small" type="button" data-crop="earlier" title="Previous period" aria-label="Earlier">◀</button>
			<button class="btn small" type="button" data-crop="later" title="Next period" aria-label="Later">▶</button>
			${extra}
			${c.cropped ? `<button class="btn small" type="button" data-crop="all">${whole}</button>` : ''}
		</div>
		<span class="pcrop-note${c.cropped ? ' on' : ''}">${note}</span>
	</form>`
}
const dayButtons = (what) => [1, 7, 30].map((n) => `<button class="btn small" type="button" data-crop="${n}" title="The last ${n === 1 ? 'day' : `${n} days`} of the crop, or of ${what}">${n}d</button>`).join('')
// spanOf is the first and last day a person's or project's blocks and commits touch.
function spanOf(projects) {
	const moments = projects.flatMap((p) => [...p.blocks.flatMap((b) => [b[B.start], b[B.end]]), ...(p.commits ?? []).map((c) => c.t)])
	return moments.length ? [localDay(Math.min(...moments)), localDay(Math.max(...moments))] : null
}

// hostCheck says what GitHub made of a claimed commit. Its date is the
// author date, which the SHA pins, so one that differs from the claimed time
// was changed after the commit was made.
const hostCheck = (c) =>
	c.found === false ? 'Not found'
	: c.found !== true ? 'Not checked'
	: c.moved ? `<span title="Claimed ${esc(exact(c.t))}">Found, but GitHub dates it ${esc(exact(c.author_t))}</span>`
	: 'Found'

// projectPage is one project, alone: its numbers, the chart, its checks, and
// its commits. A crop narrows all of them to the blocks that touch its days
// and the commits made in them.
function projectPage(name, back, whole, here, query) {
	const c = readCrop(query, 'date')
	const p = cropBlocks(whole, c)
	const { cropped } = p
	const span = spanOf([whole])
	const note = cropped
		? p.blocks.length || p.commits.length
			? `${plural(p.blocks.length, 'block')} of ${num(whole.blocks.length)}, ${plural(p.commits.length, 'commit')} of ${num(whole.commits?.length ?? 0)}`
			: 'Nothing on these days.'
		: 'The whole project.'
	const crop = span ? cropBar(here, c, ...span, note, dayButtons('the project') + '<button class="btn small" type="button" data-crop="view" title="Crop to the days the chart shows. Scroll the chart to zoom.">Crop to chart</button>', 'Whole project') : ''
	const bl = p.blocks
	const sum = (i) => bl.reduce((s, b) => s + b[i], 0)
	const commits = [...(p.commits ?? [])].sort((a, b) => b.t - a.t)
	const found = commits.filter((c) => c.found === true).length, missing = commits.filter((c) => c.found === false).length, shifted = commits.filter((c) => c.moved).length
	const repo = /^github\.com\//.test(p.key ?? '') ? 'https://' + p.key : ''
	const { total } = series(p)
	afterDraw = () => drawProject(p)
	return `<div class="review project">
		<nav class="crumbs"><a href="${back}${c.query}" title="Back to ${esc(name)} (U)">${esc(name)}</a><span>/</span><button type="button" class="crumb-pick" data-palette title="Switch project (⌘K)">${esc(p.name)}<svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"><path d="m4 6 4 4 4-4"/></svg></button>${projectNav(c)}</nav>
		${head(esc(p.name), `${p.key && p.key !== p.name ? `<span class="status"><code>${esc(p.key)}</code></span>` : ''}<button class="btn small tally-btn" type="button" data-tally-toggle="${ctx.at}"></button>`)}
		${crop}
		<div class="act-facts">${[
			['Engaged', dur(sum(B.engaged))],
			['Blocks', num(bl.length)],
			['Prompts', `${num(sum(B.prompts))}<small>${compact(sum(B.tin))} tokens in, ${compact(sum(B.tout))} out</small>`],
			['Lines', `+${compact(sum(B.added))} -${compact(sum(B.removed))}<small>${compact(sum(B.kept))} kept</small>`],
			['Commits', `${num(commits.length)}<small>${!commits.length ? 'none reported' : p.commit_checks === false ? 'not checked on this site' : `${num(found)} found on GitHub${missing ? `, ${num(missing)} missing` : ''}${shifted ? `, ${num(shifted)} dated differently` : ''}`}</small>`],
			['Active', bl.length ? `${esc(longDate(bl[0][B.start]))}<small>to ${esc(longDate(bl.at(-1)[B.end]))}</small>` : '-'],
		].map(([k, x]) => `<div><span>${k}</span><b>${x}</b></div>`).join('')}</div>
		<div class="panel pchart-panel">
			<div class="pchart-top"><div class="pchips" role="group" aria-label="Series to draw">${SERIES.map((s) => `<button type="button" data-series="${s.id}" aria-pressed="${shown.has(s.id)}" style="--c: var(--s-${s.id})"${total[s.id] ? '' : ` class="empty" title="${cropped ? 'None on these days' : 'None in this project'}"`}><i></i>${s.name}${total[s.id] ? '' : ': none'}</button>`).join('')}</div>${cutButton()}</div>
			<div class="plegend" id="plegend"></div>
			<div class="pchart" id="pchart"></div>
			<p class="muted fine">Top: each series' running total, as a percent of its final total. Bottom: each series per day (per hour for projects under 10 days). Times are in your time zone. Scroll to zoom, drag to pan, hover for numbers. Chart by <a href="https://www.tradingview.com/" rel="noopener" target="_blank">TradingView Lightweight Charts™</a>, copyright (c) 2025 TradingView, Inc.</p>
		</div>
		<ul class="act-checks">${checks(bl).map(([kind, text, more]) => `<li class="${kind}"><b>${esc(text)}</b>${more ? ` <span>${esc(more)}</span>` : ''}</li>`).join('')}</ul>
		<div class="act-grid">
			<figure><figcaption>Work times <small>weekday and hour in your time zone, orange before 6:00</small></figcaption>${punchCard(bl)}</figure>
			<figure><figcaption>Blocks: length and share engaged <small>red: over 4 hours, engaged over 90%</small></figcaption>${blockScatter(bl)}</figure>
		</div>
		${commits.length ? `<div class="panel"><h2>Commits <small>newest first, last ${commits.length} stored</small></h2>
			${p.commit_checks === false ? '<p class="muted">Commits are not checked against GitHub because the Worker has no <code>GITHUB_TOKEN</code> secret.</p>' : ''}
			<div class="table-scroll tall"><table class="data left stack">
			<tr><th>Claimed time</th><th>Lines</th><th>On GitHub</th>${commits[0].sha ? '<th>GitHub account</th><th>Commit</th>' : ''}</tr>
			${commits.map((c) => `<tr><td>${esc(when(c.t))}</td><td>+${num(c.added)} −${num(c.removed)}</td><td class="${c.found === false || c.moved ? 'bad' : ''}">${hostCheck(c)}</td>${c.sha ? `<td>${c.login ? `<a href="https://github.com/${esc(c.login)}" rel="nofollow noopener" target="_blank">@${esc(c.login)}</a>` : c.found ? '<span class="muted">none linked</span>' : ''}</td><td>${repo ? `<a href="${esc(repo)}/commit/${esc(c.sha)}" rel="nofollow noopener" target="_blank"><code>${esc(c.sha.slice(0, 7))}</code></a>` : `<code>${esc(c.sha.slice(0, 7))}</code>`}</td>` : ''}</tr>`).join('')}
		</table></div></div>` : ''}
		<p class="muted fine">From each computer's latest work blocks and reported commits. All numbers are self-reported.</p>
	</div>`
}

// What the chart on the page draws, so the series buttons and the theme switch can reach it.
let drawn = null
// Which series the one lower pane shows on a phone.
let lone = ''

// drawProject draws the open project's chart into #pchart, over the stretch
// of time given, as a redraw keeps the reviewer's zoom.
function drawProject(p, range = null) {
	clearCharts()
	const el = $('pchart')
	if (!el || !window.LightweightCharts) return
	const LW = window.LightweightCharts
	const css = getComputedStyle(root)
	const v = (n) => css.getPropertyValue('--' + n).trim()
	const color = (c) => PALETTE[c] ?? v(c)
	for (const s of SERIES) el.closest('.panel').style.setProperty('--s-' + s.id, color(s.color))
	const s = series(p)
	const on = SERIES.filter(({ id }) => shown.has(id) && s.total[id])
	// A phone has room for one lower pane, not one per series: its strip is a
	// list to pick which series it shows.
	const narrow = el.clientWidth < 600
	const below = narrow ? on.filter(({ id }) => id === (on.some((x) => x.id === lone) ? lone : on[0].id)) : on
	// A pane of days or hours is a strip of HEAD for its name, then its bars.
	const TOP = 280, PANE = 108, HEAD = 28
	el.style.setProperty('--head', `${HEAD}px`)
	el.style.height = `${TOP + below.length * PANE + 30}px`
	const chart = LW.createChart(el, {
		autoSize: true,
		layout: { background: { type: 'solid', color: v('panel') }, textColor: v('muted'), fontFamily: v('sans'), fontSize: 12, attributionLogo: false, panes: { separatorColor: v('line'), separatorHoverColor: v('line-2') } },
		grid: { vertLines: { visible: false }, horzLines: { color: v('line') } },
		rightPriceScale: { borderVisible: false },
		timeScale: { borderColor: v('line'), timeVisible: s.step === 3600, rightOffset: 4 },
		crosshair: { mode: 0, vertLine: { color: v('line-2'), labelBackgroundColor: v('panel-2') }, horzLine: { color: v('line-2'), labelBackgroundColor: v('panel-2') } },
	})
	const pct = { type: 'custom', minMove: 0.1, formatter: (x) => `${Math.round(x)}%` }
	const whole = () => ({ priceRange: { minValue: 0, maxValue: 100 } })
	// The series turned on that have anything to draw: each a line on top, and its own pane of days below.
	drawn = { chart, p, s, line: {}, color: {} }
	on.forEach(({ id, color: c }) => {
		const line = chart.addSeries(LW.LineSeries, { color: color(c), lineWidth: 2, lineType: 1, priceFormat: pct, autoscaleInfoProvider: whole, lastValueVisible: false, priceLineVisible: false, crosshairMarkerRadius: 3 })
		line.setData(s.times.map((t, i) => ({ time: t, value: (100 * s.run[id][i]) / s.total[id] })))
		drawn.line[id] = line
		drawn.color[id] = color(c)
		const k = below.findIndex((x) => x.id === id)
		if (k < 0) return
		// The bars stop short of the pane's name. The name's strip hides a grid
		// line behind it, so the scale leaves that line's number out too.
		const clear = (base) => {
			const r = base()
			return r && { ...r, margins: { above: HEAD + 4, below: 0 } }
		}
		const bars = chart.addSeries(LW.HistogramSeries, { color: color(c), autoscaleInfoProvider: clear, lastValueVisible: false, priceLineVisible: false }, k + 1)
		const hidden = (x) => (bars.priceToCoordinate(x) ?? PANE) < HEAD
		// Engaged time is drawn in hours, so the scale's numbers land on whole hours and quarters, not odd minutes.
		const per = id === 'engaged' ? 3600 : 1
		bars.applyOptions({ priceFormat: { type: 'custom', minMove: per === 1 ? 1 : 0.25, formatter: (x) => (hidden(x) ? '' : fmt(id, x * per)) } })
		bars.priceScale().applyOptions({ scaleMargins: { top: 0, bottom: 0 } })
		bars.setData(s.days.filter(([, d]) => d[id]).map(([t, d]) => ({ time: t, value: d[id] / per })))
	})
	// Each commit is a dot on the committed line, red when the host doesn't have it.
	if (drawn.line.committed) LW.createSeriesMarkers(drawn.line.committed, (p.commits ?? []).map((c) => ({ time: s.slot(localSec(c.t)), position: 'inBar', shape: 'circle', size: 0.3, color: c.found === false || c.moved ? v('bad') : color('important') })).sort((a, b) => a.time - b.time))
	// The top pane gets TOP of the height and each day pane PANE, however wide the page is.
	const panes = chart.panes()
	panes[0]?.setStretchFactor(TOP)
	for (const pane of panes.slice(1)) pane.setStretchFactor(PANE)
	chart.priceScale('right', 0).applyOptions({ scaleMargins: { top: 0.06, bottom: 0.04 } })
	// Each lower pane is named in a strip across the top of its plot, put there
	// once the panes are laid out, and again when the plot changes width or
	// the reviewer drags a pane taller.
	el.insertAdjacentHTML('beforeend', below.map(({ id, name }) => narrow && on.length > 1
		? `<label class="plabel" style="--c: var(--s-${id})" hidden><i></i><select data-pane aria-label="Series this pane shows">${on.map((o) => `<option value="${o.id}"${o.id === id ? ' selected' : ''}>${o.name} per ${s.unit}</option>`).join('')}</select></label>`
		: `<span class="plabel" style="--c: var(--s-${id})" hidden><i></i>${name} per ${s.unit}</span>`).join(''))
	const labels = [...el.querySelectorAll('.plabel')]
	const place = () => {
		let top = 0
		panes.forEach((pane, k) => {
			if (k) {
				labels[k - 1].style.top = `${top}px`
				labels[k - 1].style.width = `${chart.timeScale().width()}px`
				labels[k - 1].hidden = false
			}
			top += pane.getHeight() + 1
		})
	}
	const later = () => drawn?.chart === chart && requestAnimationFrame(() => requestAnimationFrame(() => drawn?.chart === chart && place()))
	later()
	// A page that changes width past a phone's draws again, with the panes that width gets.
	chart.timeScale().subscribeSizeChange(() => (el.clientWidth < 600 !== narrow ? requestAnimationFrame(redraw) : later()))
	el.onpointermove = (e) => e.buttons && later()
	// On a phone, months of days are a solid fence: start on the last 45 steps.
	if (range) chart.timeScale().setVisibleLogicalRange(range)
	else if (narrow && s.times.length > 45) chart.timeScale().setVisibleLogicalRange({ from: s.times.length - 45, to: s.times.length + 2 })
	else chart.timeScale().fitContent()
	chart.subscribeCrosshairMove((param) => legend(param.time))
	legend()
	// The tally's cuts, over the chart, and dragging across it to make them (tools.js).
	chartCuts()
}

// legend writes what the chart shows at a moment: each series' running total
// and share by then, and that day's amount. With no moment, the totals.
function legend(time) {
	const box = $('plegend')
	if (!box || !drawn) return
	const { s } = drawn
	// The last moment at or before the one pointed at.
	let i = s.times.length - 1
	if (time != null) {
		let lo = 0, hi = s.times.length - 1
		i = -1
		while (lo <= hi) {
			const mid = (lo + hi) >> 1
			if (s.times[mid] <= time) (i = mid), (lo = mid + 1)
			else hi = mid - 1
		}
	}
	const dayStart = time == null ? null : s.days.findLast(([t]) => t <= time)
	const sameDay = dayStart && time - dayStart[0] < s.step ? dayStart[1] : null
	const label = time == null ? 'Totals' : new Date((time + new Date(time * 1000).getTimezoneOffset() * 60) * 1000).toLocaleString(undefined, s.step === 3600 ? { dateStyle: 'medium', timeStyle: 'short' } : { dateStyle: 'medium' })
	box.innerHTML = `<b>${esc(label)}</b>` + SERIES.filter(({ id }) => shown.has(id) && s.total[id]).map(({ id, name }) => {
		const so = i < 0 ? 0 : s.run[id][i]
		return `<span data-series="${id}" style="--c: var(--s-${id})"><i></i>${name} <b>${fmt(id, so)}</b>${time == null ? '' : `<small>${Math.round((100 * so) / s.total[id])}%${sameDay ? `, ${fmt(id, sameDay[id] ?? 0)} that ${s.unit}` : ''}</small>`}</span>`
	}).join('')
}

// focusSeries makes one series' line stand out while its button or legend
// entry is under the pointer, as the lines often lie on top of each other:
// it is drawn thicker and last, and the others fade. No id puts them back.
function focusSeries(id) {
	if (!drawn) return
	const one = id in drawn.line
	for (const [k, line] of Object.entries(drawn.line)) {
		const c = drawn.color[k]
		line.applyOptions({ color: one && k !== id && /^#[0-9a-f]{6}$/i.test(c) ? c + '40' : c, lineWidth: one && k === id ? 3 : 2 })
	}
	if (one) drawn.line[id].setSeriesOrder(drawn.chart.panes()[0].getSeries().length - 1)
}
view.addEventListener('pointerover', (e) => {
	const el = e.target.closest?.('.pchart-panel [data-series]')
	if (el) focusSeries(el.dataset.series)
})
view.addEventListener('pointerout', (e) => {
	if (e.target.closest?.('.pchart-panel [data-series]')) focusSeries('')
})

function clearCharts() {
	drawn?.chart.remove()
	drawn = null
	for (const el of document.querySelectorAll('.plabel')) el.remove()
}

// redraw draws the open project again, keeping the stretch of time in view.
const redraw = () => drawn && drawProject(drawn.p, drawn.chart.timeScale().getVisibleLogicalRange())

// The theme switch redraws the chart in the new colors.
new MutationObserver(redraw).observe(root, { attributes: true, attributeFilter: ['data-theme'] })

const banForm = (slack = '') => `<form class="rv-form" data-form="ban">
	${slack ? `<input type="hidden" name="slack_id" value="${esc(slack)}">` : '<label>Slack ID<input name="slack_id" placeholder="U012ABCDEF" autocomplete="off" spellcheck="false" required></label>'}
	<label class="grow">Reason (only reviewers see it)<input name="reason" maxlength="500" autocomplete="off" required></label>
	<button class="btn danger">Ban until lifted</button>
</form>
<p class="msg" role="alert" hidden></p>`

// ended says how a ban that is over ended: lifted by someone, or, for one
// from before bans lost their length, run out at the end it was given.
const ended = (b) => (b.lifted_by ? `. Lifted by ${named(b.lifted_by_name, b.lifted_by)}, ${esc(ago(b.lifted_at))}.` : `. It expired ${esc(ago(b.lifted_at))}.`)

// banRow draws one ban. withName names the person and links to their account
// view, where bans are issued and lifted; canLift offers to lift one in force.
const banRow = (b, withName, canLift = false) => `<div class="item">
	<div class="grow">${withName ? `<a href="#/person/${encodeURIComponent(b.slack_id)}">${named(b.name, b.slack_id)}</a> ` : ''}<span class="badge${b.active ? ' banned' : ''}">${b.active ? 'Banned until lifted' : b.lifted_by ? 'Lifted' : 'Expired'}</span>
		<div class="sub">${esc(b.reason)}</div>
		<div class="sub">By ${named(b.by_name, b.by_slack_id)}, ${esc(ago(b.at))}${b.active ? '.' : ended(b)}${b.active && b.was_until ? ` It was set to end ${esc(when(b.was_until))}. Bans no longer end on their own, so lift it then if that still applies.` : ''}</div>
	</div>
	${b.active && canLift ? `<button class="btn small" type="button" data-lift="${b.id}">Lift</button>` : ''}
</div>`

// accessPanel shows a person's place in the review app, and offers the
// changes the visitor may make to it, as the server reported them.
function accessPanel(slack, a) {
	const has = a.level == null ? '<p class="muted">No review access.</p>' : `<p>${badge(a.level)} <span class="muted">They can ${CAN[a.level]}.</span></p>`
	const form = a.levels.length ? `<form class="rv-form" data-form="add">
		<input type="hidden" name="slack_id" value="${esc(slack)}">
		<label>${a.level == null ? 'Make them' : 'Change to'}<select name="level">${a.levels.map((l) => `<option value="${l}">${LEVELS[l]}</option>`).join('')}</select></label>
		<label class="grow">Note for other admins<input name="note" maxlength="200" autocomplete="off" placeholder="Optional"></label>
		<button class="btn primary">${a.level == null ? 'Add' : 'Change'}</button>
	</form>` : ''
	const remove = a.remove ? `<button class="btn small danger" type="button" data-remove="${esc(slack)}">Remove access</button>` : ''
	const none = form || remove ? '' : `<p class="muted fine">${a.level === 0 ? 'Superadmins are set in the ADMINS variable, not here.' : 'You can only change access for people below your level.'}</p>`
	return `<div class="panel" data-area>
		<h2>Access</h2>
		${has}${form}${remove}${none}
		<p class="msg" role="alert" hidden></p>
	</div>`
}

// banPanel lists a person's bans, with the form to ban them when the visitor may.
function banPanel(slack, a, theirBans) {
	const form = !slack ? '<p class="muted">This account has no Slack ID, so it can\'t be banned. Bans use Slack IDs.</p>'
		: a.ban ? banForm(slack)
		: `<p class="muted fine">${a.level != null && a.level <= me.level ? 'You can only ban people below your level.' : 'A superadmin banned them, so only a superadmin can lift it.'}</p>`
	return `<div class="panel" data-area>
		<h2>Bans</h2>
		${form}
		${theirBans.length ? `<div class="list">${theirBans.map((x) => banRow(x, false, a.lift)).join('')}</div>` : ''}
		${a.ban ? '' : '<p class="msg" role="alert" hidden></p>'}
	</div>`
}

// What a neoadmin or superadmin sees of a Slack ID that has never signed in:
// only their access and bans, so they can be added or banned before they arrive.
function unknownView(b) {
	const slack = b.person.slack_id
	const ban = b.bans.find((x) => x.active)
	return `<div class="review">
		<a class="back" href="#/people"><svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M10 3L5 8l5 5"/></svg>All people</a>
		${head(`<code>${esc(slack)}</code>`, `<span class="status">Hasn't signed in yet</span>${ban ? '<span class="badge banned">Banned</span>' : ''}${lookup()}`)}
		${ban ? banBanner(ban) : ''}
		<div class="panels">${accessPanel(slack, b.access)}${banPanel(slack, b.access, b.bans)}</div>
		<p class="muted fine">No account has this Slack ID yet. Changes here apply when they first sign in.</p>
	</div>`
}

// banBanner says, as loudly as the page can, that a person is banned, with
// the reason, which only reviewers see.
const banBanner = (ban) => `<div class="ban-banner" role="alert">
	<svg viewBox="0 0 16 16" width="30" height="30" aria-hidden="true"><circle cx="8" cy="8" r="6"/><path d="m3.8 3.8 8.4 8.4"/></svg>
	<div><h2>Banned until lifted</h2><p>${esc(ban.reason)}</p><p class="fine">They can see they're banned, but not why. Their new data is refused.</p></div>
</div>`

// projectsSection leads a person's page: a card per project, each opening
// that project alone. Without work blocks, the synced totals stand in.
const projectsSection = (b) => `<h2 class="section">Projects <small>${b.activity.length ? `open one to review it<span class="spark-key"><i class="s-added"></i>lines added<i class="s-engaged"></i>engaged time<i class="s-committed"></i>lines committed</span>` : ''}</small></h2>` +
	(b.activity.length ? projectTools(b.activity.length) + projectCards(b.activity, open.base, open.crop) : `<div class="panel">${projectTable(b.projects)}</div>`)

// personCrop is what a crop on a person's page changes: its bar, their
// engaged time and projects on those days from the work blocks, and which of
// the days that don't add up fall in it. The log and account aren't cropped.
function personCrop(b) {
	const c = open.crop
	const span = spanOf(b.activity ?? [])
	const kept = (b.activity ?? []).map((p) => cropBlocks(p, c)).filter((p) => p.blocks.length || p.commits.length)
	const engaged = kept.reduce((n, p) => n + p.blocks.reduce((s, x) => s + x[B.engaged], 0), 0)
	const days = (b.impossible_days ?? []).filter((d) => !c.cropped || (d.slice(0, 10) >= (c.from || '0') && d.slice(0, 10) <= (c.to || '9')))
	const note = c.cropped ? `${plural(kept.length, 'project')} with work on these days. The log isn't cropped.` : 'Everything they synced.'
	return { c, engaged, projects: kept.length, days, bar: span ? cropBar(open.base, c, ...span, note, dayButtons('their work'), 'Everything') : '' }
}

// What a reviewer sees of a person: who they are and each project's total.
function summaryView(b) {
	const p = b.person
	const name = personName(p)
	const k = personCrop(b)
	return `<div class="review">
		<a class="back" href="#/"><svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M10 3L5 8l5 5"/></svg>Look up someone else</a>
		${head(esc(name), `<span class="status"><button type="button" class="copyable" data-copy="${esc(p.slack_id)}" title="Copy Slack ID"><code>${esc(p.slack_id)}</code></button></span>${b.ban ? '<span class="badge banned">Banned</span>' : ''}`)}
		${b.ban ? banBanner(b.ban) : ''}
		${k.bar}
		<div class="stats">
			<div class="stat"><div class="label">Engaged, as synced</div><div class="value">${dur(k.c.cropped ? k.engaged : b.engaged_seconds)}</div><div class="hint">${k.c.cropped ? 'on these days, from work blocks' : 'in the past year'}</div></div>
			<div class="stat"><div class="label">Projects</div><div class="value">${k.c.cropped ? k.projects : b.projects.length}</div><div class="hint">${k.c.cropped ? 'with work on these days' : 'with time in the past year'}</div></div>
			<div class="stat"><div class="label">Last sync</div><div class="value">${b.synced_at ? esc(ago(b.synced_at)) : 'never'}</div><div class="hint">joined ${esc(longDate(p.created_at))}</div></div>
			<div class="stat"><div class="label">Flagged reports</div><div class="value${b.flagged_reports ? ' bad' : ''}">${b.flagged_reports}</div><div class="hint">${b.flagged_reports ? 'ask a neoadmin to read them' : 'nothing stood out'}</div></div>
		</div>
		${projectsSection(b)}
		<p class="muted fine">Totals are self-reported: they show activity, not proof. Time on two computers at once may be double counted.${p.deleted_at ? ' Account deleted: nothing more will arrive.' : ''}${b.deleted_accounts ? ` This Slack ID also had ${plural(b.deleted_accounts, 'deleted account')}, which a neoadmin can read.` : ''}</p>
	</div>`
}

const X = '<svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>'
const EVENTS = { sync: 'Sync', upload: 'File upload', remove: 'Computer removed', delete: 'Account deleted' }
const size = (bytes) => (bytes < 1024 ? `${bytes} bytes` : bytes < 1048576 ? `${(bytes / 1024).toFixed(1)} KB` : `${(bytes / 1048576).toFixed(1)} MB`)
const signed = (seconds) => `${seconds < 0 ? '-' : '+'}${dur(Math.abs(seconds))}`
// A date as the person's computer wrote it, which is in that computer's time zone.
const dayName = (date) => {
	const [y, m, d] = date.split('-').map(Number)
	return new Date(y, m - 1, d).toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric', year: 'numeric' })
}

// changes draws the days or projects a report changed, or all it held.
function changes(title, first, rows, full, more = 0) {
	if (!rows?.length) return ''
	const top = full ? `<tr><th>${first}</th><th>Engaged</th></tr>` : `<tr><th>${first}</th><th>Before</th><th>Now</th><th>Change</th></tr>`
	const body = rows.map(([name, was, is]) => `<tr><td>${esc(first === 'Day' ? dayName(name) : name)}</td>` +
		(full ? `<td>${dur(is)}</td>` : `<td>${dur(was)}</td><td>${dur(is)}</td><td class="${is < was ? 'down' : 'up'}">${signed(is - was)}</td>`) + '</tr>').join('')
	return `<h4>${title} <small>${rows.length + more}</small></h4><div class="scrollbox"><table class="data mini">${top}${body}</table></div>` +
		(more ? `<p class="remark">And ${plural(more, 'more project')} with smaller changes.</p>` : '')
}

// entry draws one log row: what happened, what the server made of it, a link
// to the report itself when it is kept, and under Details what the server
// noted about it.
function entry(e) {
	const gone = e.event === 'remove' || e.event === 'delete'
	const state = e.refusal ? 'refused' : e.flagged ? 'flagged' : gone ? 'removed' : 'stored'
	const label = e.event === 'delete' ? 'Deleted' : { refused: 'Refused', flagged: 'Flagged', removed: 'Removed', stored: 'Stored' }[state]
	const compared = !e.refusal && !gone && e.prev_engaged_seconds != null && e.prev_since === e.since
	const change = compared ? e.engaged_seconds - e.prev_engaged_seconds : null
	const iso = (ms) => (ms == null ? 'unknown' : new Date(ms).toISOString())
	const d = e.detail
	const raw = [
		['arrived', iso(e.at)],
		['made', e.generated_at == null ? 'unknown' : `${iso(e.generated_at)}, ${dur((e.at - e.generated_at) / 1000)} before it arrived`],
		['window', e.since || 'unknown'],
		['total', `${num(e.engaged_seconds)}s (${dur(e.engaged_seconds)})`],
		['previous report', e.prev_engaged_seconds == null ? 'none' : `${num(e.prev_engaged_seconds)}s (${dur(e.prev_engaged_seconds)}) over ${e.prev_since || 'unknown'}, made ${iso(e.prev_generated_at)}`],
		...(compared ? [['change', `${signed(change)} in the ${dur((e.at - e.prev_generated_at) / 1000)} since the previous report`]] : []),
		['added to past days', e.past_added_seconds == null ? 'not compared' : `${num(e.past_added_seconds)}s (${dur(e.past_added_seconds)})`],
		['helios', (e.helios_version || 'unknown') + (e.prev_helios_version != null && e.prev_helios_version !== e.helios_version ? `, was ${e.prev_helios_version || 'unknown'}` : '')],
		...(d ? [
			['size', size(d.bytes)],
			['work blocks', d.blocks ? `${num(d.blocks)}, from ${iso(d.first_block)} to ${iso(d.last_block)}` : '0'],
			['days with time', num(d.active_days)],
			['projects', num(d.project_count)],
			['prompts', `${num(d.prompts)}, plus ${num(d.skipped_prompts)} skipped`],
			['tokens', `${num(d.tokens_in)} read, ${num(d.tokens_out)} written`],
			['lines', `${num(d.lines_added)} added, ${num(d.lines_removed)} removed, ${num(d.lines_kept)} kept`],
			['tools', d.tools.join(', ') || 'none named'],
		] : []),
	]
	// What the report held, at a glance.
	const held = d && !gone ? [
		plural(d.blocks, 'work block'),
		plural(d.prompts, 'prompt'),
		plural(d.tokens_in + d.tokens_out, 'token'),
		...(d.days ? [d.full ? plural(d.days.length, 'day') : `${plural(d.days.length, 'day')} changed`] : []),
		size(d.bytes),
	].join(' - ') : ''
	return `<li class="${state}${e.refusal && e.flagged ? ' flagged' : ''}">
		<div class="line">
			<span class="mark">${label}</span>
			<b>${EVENTS[e.event] ?? esc(e.event)}</b>
			${e.computer_id ? `<button type="button" class="link" data-computer="${esc(e.computer_id)}" title="Show only this computer's history"><code>${esc(e.computer_id)}</code></button>` : ''}
			<span class="num">${gone || (e.refusal && !e.engaged_seconds) ? '' : dur(e.engaged_seconds)}${change == null ? '' : ` <span class="muted">(${signed(change)})</span>`}</span>
			<time datetime="${iso(e.at)}" title="${esc(ago(e.at))}">${esc(exact(e.at))}</time>
		</div>
		${e.findings.map((f) => `<p class="finding">${esc(f)}</p>`).join('')}
		${e.refusal ? `<p class="${e.flagged ? 'finding' : 'remark'}">${esc(e.refusal)}</p>` : ''}
		${e.remarks.map((r) => `<p class="remark">${esc(r)}</p>`).join('')}
		${held || e.has_report ? `<p class="held">${held}${e.has_report ? `${held ? ' - ' : ''}<a href="/api/review/report?entry=${e.id}" target="_blank" rel="noopener" title="This report exactly as it arrived, with every work block">Full report</a>` : ''}</p>` : ''}
		<details><summary>Details</summary>
			<dl>${raw.map(([k, v]) => `<div><dt>${k}</dt><dd>${esc(v)}</dd></div>`).join('')}</dl>
			${d ? changes(d.full ? 'Every day in this report' : 'Days that changed', 'Day', d.days, d.full) : ''}
			${d ? changes(d.full ? 'Every project in this report' : 'Projects that changed', 'Project', d.projects, d.full, d.more_projects) : ''}
			${d && !d.full && d.days && !d.days.length ? '<p class="remark">No days changed since the previous report.</p>' : ''}
		</details>
	</li>`
}

// Which person is open, and how their log is narrowed. Until the reviewer
// searches or filters it, the log shows only the latest few entries.
const fresh = (who) => ({ who, id: '', ids: [], removed: [], devices: {}, show: '', computers: [], from: '', to: '', order: '', searched: false })
let open = fresh('')
// logQuery is the log's filters as the review API takes them. From and to are
// minutes in the reviewer's time zone, to's minute kept whole.
function logQuery(extra = {}) {
	const at = (v, end) => (v ? String(new Date(v).getTime() + (end ? 59_999 : 0)) : '')
	const q = { show: open.show, computer: open.computers.join(','), from: at(open.from), to: at(open.to, true), order: open.searched ? open.order || 'newest' : '', ...extra }
	return new URLSearchParams(Object.entries(q).filter(([, v]) => v)).toString()
}
const and = (q) => (q ? '&' + q : '')
const personPath = () => `/person?${open.who}${and(logQuery())}`
const narrowed = () => Boolean(open.show || open.computers.length || open.from || open.to)

// logPanel draws the log's filters and a page of its entries, from a body with log and more.
function logPanel(b) {
	const ids = [...new Set([...open.ids, ...open.removed, ...open.computers])]
	const gone = new Set(open.removed)
	const picked = open.computers.length === 0 ? 'All computers' : open.computers.length === 1 ? open.computers[0] : `${open.computers.length} computers`
	const none = narrowed() ? 'No entries match these filters.' : 'Nothing logged yet. Entries appear as they sync.'
	return `<div class="panel wide" id="log-panel">
		<div class="log-head">
			<h2>Log</h2>
			<a class="btn small" id="download" href="/api/review/log?${open.who}${and(narrowed() ? logQuery() : '')}" title="${narrowed() ? 'Every entry these filters find' : 'Every entry'}, with all of its details, as one JSON file">Download log</a>
			<div class="seg" role="group" aria-label="Which entries">
				${[['', 'All'], ['flagged', 'Flagged'], ['refused', 'Refused']].map(([value, label]) => `<button type="button" data-show="${value}" aria-pressed="${open.show === value}">${label}</button>`).join('')}
			</div>
		</div>
		<form class="rv-form log-filters" data-form="log">
			<label>From<input type="datetime-local" name="from" value="${esc(open.from)}"></label>
			<label>To<input type="datetime-local" name="to" value="${esc(open.to)}"></label>
			<label>Order<select name="order"><option value="newest">Newest first</option><option value="oldest"${open.order === 'oldest' ? ' selected' : ''}>Oldest first</option></select></label>
			<div class="log-pick"><span>Computers</span><details><summary${open.computers.length ? ' class="on"' : ''}>${esc(picked)}</summary><div class="log-pick-list">
				${ids.map((id) => `<label class="check"><input type="checkbox" name="computer" value="${esc(id)}"${open.computers.includes(id) ? ' checked' : ''}><span class="who"><span><code>${esc(id)}</code>${gone.has(id) ? ' <small>removed</small>' : ''}</span>${open.devices[id] ? `<span class="device">${open.devices[id]}</span>` : ''}</span></label>`).join('') || '<p class="muted">None.</p>'}
			</div></details></div>
			<div class="rv-actions"><button class="btn small primary">Search</button>${narrowed() || open.searched ? '<button class="btn small" type="button" data-log-clear>Clear</button>' : ''}</div>
		</form>
		<ol class="log" id="log">${b.log.map(entry).join('') || `<li class="none muted">${none}</li>`}</ol>
		${open.searched || narrowed() ? `<button class="btn small" id="more" data-cursor="${b.more ?? ''}"${b.more ? '' : ' hidden'}>${open.order === 'oldest' ? 'Newer entries' : 'Older entries'}</button>`
			: b.more ? '<p class="muted fine log-latest">The latest 5 entries. Search or filter to see more.</p>' : ''}
	</div>`
}

// readLogForm takes the filters typed in the log's form, which a tab or a
// computer's link applies along with its own.
function readLogForm() {
	const form = view.querySelector('[data-form="log"]')
	if (!form) return
	open.from = form.elements.from.value
	open.to = form.elements.to.value
	open.order = form.elements.order.value
	open.computers = new FormData(form).getAll('computer')
}

// refreshLog reads the log again with its filters and draws it in place, without the rest of the page.
let logTurn = 0
async function refreshLog() {
	const panel = $('log-panel')
	if (!panel) return
	const mine = ++logTurn
	panel.setAttribute('aria-busy', 'true')
	try {
		const body = await api(`/entries?id=${open.id}${and(logQuery())}`)
		if (mine !== logTurn) return
		$('log-panel').outerHTML = logPanel(body)
		for (const b of view.querySelectorAll('td.acts [data-computer]')) b.closest('tr').classList.toggle('sel', open.computers.includes(b.dataset.computer))
	} catch (err) {
		panel.removeAttribute('aria-busy')
		alert(err.message)
	}
}

// device describes a computer, as HTML, from the details its helios sends on
// sync, such as "macOS 14.5 · Apple M2 · ARM64 · 8 cores · 16 GB RAM". The cloud
// and computers on a helios too old to send them have none.
const OS_NAMES = { darwin: 'macOS', windows: 'Windows', linux: 'Linux' }
const ARCHES = { amd64: 'x86-64', 386: 'x86', arm64: 'ARM64', arm: 'ARM' }
function device(c) {
	const d = c.device
	if (!d) return c.id === 'cloud' ? 'Cloud sessions. No computer details.' : 'No details yet. They arrive with its first sync from a newer helios.'
	const os = d.os === 'linux' ? d.os_version || 'Linux' : [OS_NAMES[d.os] ?? d.os, d.os_version].filter(Boolean).join(' ')
	// Brand marks and clock speeds make CPU names long without telling them apart.
	const cpu = d.cpu?.replace(/\((R|TM)\)|\bCPU\b|@ .*$/gi, '').replace(/\s+/g, ' ').trim()
	// Each detail stays on one line; the line breaks between them.
	return [os, cpu, ARCHES[d.arch] ?? d.arch, d.cores && plural(d.cores, 'core'), d.memory_gb && `${num(d.memory_gb)} GB RAM`].filter(Boolean).map((x) => `<span>${esc(x)}</span>`).join('\u00a0· ')
}

// What a neoadmin or superadmin sees of a person: everything.
function fullView(b) {
	const { person: p, computers, counts } = b
	const name = personName(p)
	const engaged = computers.reduce((sum, c) => sum + c.engaged_seconds, 0)
	const ban = b.bans.find((x) => x.active)
	const banned = Boolean(ban)
	const k = personCrop(b)
	const days = k.days
	const facts = [
		['Name', esc(name)],
		['Slack ID', p.slack_id ? `<code>${esc(p.slack_id)}</code>` : 'None'],
		['Joined', esc(longDate(p.created_at))],
		['Account', `#${p.id}`],
		...(p.deleted_at ? [['Deleted', esc(longDate(p.deleted_at)) + '. Its records and log are kept.']] : []),
		...(b.accounts?.length ? [['Other accounts', b.accounts.map((a) => `<a href="#/person/id:${a.id}">#${a.id}</a> ${a.deleted_at ? `deleted ${esc(longDate(a.deleted_at))}` : 'now'}`).join('<br>')]] : []),
	]
	return `<div class="review">
		<a class="back" href="#/people"><svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M10 3L5 8l5 5"/></svg>All people</a>
		${head(esc(name), `<span class="status">${p.slack_id ? `<button type="button" class="copyable" data-copy="${esc(p.slack_id)}" title="Copy Slack ID"><code>${esc(p.slack_id)}</code></button>` : 'No Slack ID'}</span>${banned ? '<span class="badge banned">Banned</span>' : ''}${lookup()}`)}
		${ban ? banBanner(ban) : ''}
		${k.bar}
		<div class="stats">
			<div class="stat"><div class="label">Engaged, as synced</div><div class="value">${dur(k.c.cropped ? k.engaged : engaged)}</div><div class="hint">${k.c.cropped ? 'on these days, from work blocks' : computers.length === 1 ? 'from 1 computer' : `from ${computers.length} computers`}</div></div>
			<div class="stat"><div class="label">Unchecked</div><div class="value">${dur(b.unchecked_seconds)}</div><div class="hint">past history sent on first sync</div></div>
			<div class="stat"><div class="label">Flagged reports</div><div class="value${counts.flagged ? ' bad' : ''}">${counts.flagged}</div><div class="hint">${counts.flagged ? 'read these first' : 'nothing stood out'}</div></div>
			<div class="stat"><div class="label">Refused reports</div><div class="value">${counts.refused}</div><div class="hint">of ${counts.entries} log entries</div></div>
		</div>
		${days.length ? `<div class="panel attention"><h2>Days that don't add up <small>${num(days.length)}</small></h2><ul>${days.slice(0, 5).map((d) => `<li>${esc(d)}</li>`).join('')}</ul>${days.length > 5 ? `<details><summary>${plural(days.length - 5, 'more day')}</summary><ul>${days.slice(5).map((d) => `<li>${esc(d)}</li>`).join('')}</ul></details>` : ''}</div>` : ''}
		${projectsSection(b)}
		<h2 class="section">Account and log</h2>
		<div class="panels">
			<div class="panel">
				<h2>Account</h2>
				<dl class="facts">${facts.map(([k, v]) => `<div><dt>${k}</dt><dd>${v}</dd></div>`).join('')}</dl>
				<a class="btn small" href="/dashboard?user=${p.id}">Open dashboard</a>
			</div>
			<div class="panel">
				<h2>Computers</h2>
				<div class="table-scroll"><table class="data stack">
					<tr><th>Computer</th><th>Active</th><th>Version</th><th>Last sync</th><th></th></tr>
					${computers.map((c) => `<tr${open.computers.includes(c.id) ? ' class="sel"' : ''}><td><code>${esc(c.id)}</code><div class="device${c.device ? '' : ' none'}" title="${esc(c.device?.cpu ?? '')}">${device(c)}</div></td><td>${dur(c.engaged_seconds)}</td>
						<td>${esc(c.helios_version || 'unknown')}</td><td title="${esc(exact(c.synced_at))}">${esc(ago(c.synced_at))}</td>
						<td class="acts"><button type="button" class="link" data-computer="${esc(c.id)}">History</button><a href="/api/review/report?computer=${encodeURIComponent(c.id)}" target="_blank" rel="noopener" title="Its latest report in full, with every work block">Full report</a></td></tr>`).join('') ||
					`<tr><td colspan="5" class="muted">${p.deleted_at ? 'None. They deleted their account.' : 'None. They signed in but haven\'t synced.'}</td></tr>`}
				</table></div>
			</div>
			${p.slack_id && !p.deleted_at ? accessPanel(p.slack_id, b.access) : ''}
			${banPanel(p.slack_id, b.access ?? { ban: false, lift: false }, b.bans)}
			${logPanel(b)}
		</div>
		<p class="muted fine">Each entry is one report from one computer. Details shows the server's notes. Full report shows the report as it arrived. Reports contain counts and times, never prompt text. Numbers are self-reported: activity, not proof. A flag means a report doesn't match the previous one. Read it, then ask the person.</p>
	</div>`
}

// person draws #/person/<who>, or with /p/<n> one of their projects alone.
async function person(arg) {
	const [path, query = ''] = arg.split('?')
	const [whoArg, project] = path.split('/p/')
	const who = whoArg.startsWith('id:') ? `id=${encodeURIComponent(whoArg.slice(3))}` : `slack=${encodeURIComponent(whoArg)}`
	if (open.who !== who) open = fresh(who)
	open.base = '#/person/' + encodeURIComponent(whoArg).replace('%3A', ':')
	let body
	try {
		body = await api(personPath())
	} catch (e) {
		return head('No one found', lookup()) + notice('No one found', e.message)
	}
	if (body.signed_in && !body.limited) Object.assign(open, { id: body.person.id, ids: body.computers.map((c) => c.id), removed: body.removed_computers ?? [], devices: Object.fromEntries(body.computers.map((c) => [c.id, c.device ? device(c) : ''])) })
	const one = project != null && body.activity?.[Number(project)]
	open.crop = readCrop(query, 'date')
	setContext(body, open.who, open.base, one ? Number(project) : null, open.crop)
	if (one) return projectPage(personName(body.person), open.base, one, `${open.base}/p/${project}`, query)
	return body.limited ? summaryView(body) : body.signed_in ? fullView(body) : unknownView(body)
}

// ---- Reviewers

async function team() {
	const t = await api('/team')
	const row = (r) => `<div class="item">
		<div class="grow"><a href="#/person/${encodeURIComponent(r.slack_id)}">${named(r.name, r.slack_id)}</a>${r.banned ? ' <span class="badge banned">Banned</span>' : ''}
			<div class="sub">${r.name == null ? 'Hasn\'t signed in yet. ' : ''}Added by ${named(r.added_by_name, r.added_by)}, ${esc(ago(r.added_at))}${r.note ? `: ${esc(r.note)}` : ''}</div>
		</div>
	</div>`
	const list = (level, none) => t.reviewers.filter((r) => r.level === level).map(row).join('') || `<div class="item"><div class="grow muted">${none}</div></div>`
	const ACTIONS = { add: 'added', change: 'changed', remove: 'removed', ban: 'banned', unban: 'lifted the ban on', permanent: 'removed the end date from the ban on', approve: 'approved a submission by', adjust: 'adjusted a submission by', reject: 'rejected a submission by', accept: 'accepted time for' }
	return head('Reviewers', lookup()) + `<div class="panel">
		<p class="muted">To add, change, or remove someone, open their account: search above or pick them below. They don't need to have signed in. To get a Slack ID, open their Slack profile, choose ⋮, then Copy member ID.</p>
		<h2>Superadmins ${badge(0)}</h2>
		<p class="muted">They can ${CAN[0]}. Set in the Worker's <code>ADMINS</code> variable in the Cloudflare dashboard.</p>
		<div class="list">${t.superadmins.map((s) => `<div class="item"><div class="grow">${named(s.name, s.slack_id)}${s.name == null ? '<div class="sub">Hasn\'t signed in yet.</div>' : ''}</div></div>`).join('') || '<div class="item"><div class="grow muted">None. ADMINS is empty.</div></div>'}</div>
		<h2>Neoadmins ${badge(1)}</h2>
		<p class="muted">They can ${CAN[1]}. Only a superadmin can add or remove one.</p>
		<div class="list">${list(1, 'None yet.')}</div>
		<h2>Reviewers ${badge(2)}</h2>
		<p class="muted">They can ${CAN[2]}.</p>
		<div class="list">${list(2, 'None yet.')}</div>
	</div>
	<div class="panel">
		<h2>Changes</h2>
		${t.log.length ? `<div class="table-scroll"><table class="data left stack">
			<tr><th>By</th><th>Action</th><th>Time</th></tr>
			${t.log.map((l) => `<tr><td>${named(l.by_name, l.by_slack_id)}</td><td>${ACTIONS[l.action] ?? esc(l.action)} ${named(l.name, l.slack_id)}${l.detail ? ` <span class="muted">${esc(l.detail)}</span>` : ''}</td><td title="${esc(exact(l.at))}">${esc(ago(l.at))}</td></tr>`).join('')}
		</table></div>` : '<p class="muted">Nothing yet. Team changes and bans appear here.</p>'}
	</div>`
}

// ---- Bans

async function banList() {
	const { bans } = await api('/bans')
	const now = bans.filter((b) => b.active)
	const past = bans.filter((b) => !b.active)
	return head('Bans', lookup()) + `<div class="panel">
		<p class="muted">Bans last until someone lifts them. A banned person can't sync, upload, or send cloud events. They see that they're banned, but not the reason. Banned reviewers can't review. To ban someone or lift a ban, open their account: search above or pick them below. You can only ban people below your level.</p>
	</div>
	<div class="panel">
		<h2>In force</h2>
		<div class="list">${now.slice(0, 5).map((b) => banRow(b, true)).join('') || '<div class="item"><div class="grow muted">No one is banned.</div></div>'}</div>
		${now.length > 5 ? `<details class="more"><summary>${plural(now.length - 5, 'more ban')} in force</summary><div class="list">${now.slice(5).map((b) => banRow(b, true)).join('')}</div></details>` : ''}
		${past.length ? `<details class="more"><summary>Past <small>${num(past.length)}</small></summary><div class="list">${past.map((b) => banRow(b, true)).join('')}</div></details>` : ''}
	</div>`
}

// ---- API keys

async function keyList() {
	const { keys } = await api('/keys')
	const all = [
		['GET /api/review/stats?slack=U012ABCDEF&start=…&end=…', `A person's witnessed and unwitnessed time: total, per project, and per day between two optional dates, plus their ban.${me.level === 2 ? ' Project names only.' : ''} Optional: project, flags=true.`],
		['GET /api/review/person?slack=U012ABCDEF', me.level === 2 ? "A person's total and work-block timeline for each project." : "Everything about a person: computers, projects, bans, and a page of their log. Optional: id, and the log filters below."]]
	if (me.level < 2) all.push(
		['GET /api/review/people', 'Everyone with an account.'],
		['GET /api/review/log?slack=…', "A person's whole log, or with the log filters, the entries they find."],
		['GET /api/review/entries?id=…', 'A page of 200 log entries. Log filters: show (flagged or refused), computer (IDs, comma-separated), from and to (Unix ms), order (newest or oldest), and before or after (the more of the last page).'],
		['GET /api/review/report?entry=… or ?computer=…', 'One report in full, as it was signed.'],
		['GET /api/review/team', 'Reviewers and changes to the team.'],
		['POST /api/review/team', 'Add a reviewer: {"slack_id", "level", "note"}.'],
		['DELETE /api/review/team/U012ABCDEF', 'Remove a reviewer.'],
		['GET /api/review/bans', 'Every ban.'],
		['POST /api/review/bans', 'Ban someone until lifted: {"slack_id", "reason"}. Requests with days are refused.'],
		['DELETE /api/review/bans/12', 'Lift a ban.'],
	)
	return head('API keys') + `<div class="panel" data-area>
		<h2>Make a key</h2>
		<p class="muted">A key lets a script or bot call the review API as you. As a ${LEVELS[me.level].toLowerCase()}, it can ${CAN[me.level]}. It has your access level, and stops working if you're removed or banned.</p>
		<form class="rv-form" data-form="key">
			<label class="grow">Name<input name="name" maxlength="60" autocomplete="off" placeholder="review bot" required></label>
			<button class="btn primary">Make key</button>
		</form>
		<p class="msg" role="alert" hidden></p>
		<div class="list">${keys.map((k) => `<div class="item">
			<div class="grow"><b>${esc(k.name)}</b> <code>${esc(k.hint)}…</code>
				<div class="sub">Made ${esc(ago(k.created_at))} - ${k.last_used_at ? `last used ${esc(ago(k.last_used_at))}` : 'never used'}</div></div>
			<button class="btn small danger" type="button" data-revoke="${k.id}" data-name="${esc(k.name)}">Revoke</button>
		</div>`).join('') || '<div class="item"><div class="grow muted">No keys.</div></div>'}</div>
	</div>
	<div class="panel">
		<h2>Usage</h2>
		<p class="muted">Send it as a bearer token. Responses are JSON; errors are plain text.</p>
		<div class="cmdbox"><div class="cmd"><code>curl -H "Authorization: Bearer $KEY" "${esc(location.origin)}/api/review/stats?slack=U012ABCDEF&amp;start=2026-01-01&amp;end=2026-03-31"</code><button class="copy" type="button">Copy</button></div></div>
		<div class="table-scroll"><table class="data left api">
			<tr><th>Call</th><th>Description</th></tr>
			${all.map(([call, what]) => `<tr><td>${esc(call)}</td><td>${esc(what)}</td></tr>`).join('')}
		</table></div>
		<p class="muted fine">Make and revoke keys here. A key can't make or revoke keys.</p>
	</div>`
}

// ---- Getting around

const ROUTES = { home, people, person, team, bans: banList, keys: keyList }
let turn = 0
// What a page draws once it is on screen, such as a project's chart.
let afterDraw = null

// route draws the page the address names, such as #/person/U012ABCDEF. An
// address that names no page, or one this visitor has none of, leads Home.
async function route() {
	const mine = ++turn
	const [name = '', ...rest] = location.hash.replace(/^#\/?/, '').split('/')
	const arg = decodeURIComponent(rest.join('/'))
	const page = !(name in ROUTES) || (name === 'people' && me.level === 2) || (name === 'person' && !arg) ? 'home' : name
	// A person is under People for those who have the list, and under Home for a reviewer.
	const marked = page !== 'person' ? page : me.level === 2 ? 'home' : 'people'
	for (const a of document.querySelectorAll('.rv-nav a')) {
		if (a.dataset.page === marked) a.setAttribute('aria-current', 'page')
		else a.removeAttribute('aria-current')
	}
	let html
	afterDraw = null
	try {
		html = await ROUTES[page](arg)
	} catch (e) {
		html = notice('Couldn’t load this page', e.message)
	}
	if (mine !== turn) return
	document.body.dataset.page = page
	clearCharts()
	view.innerHTML = html
	labelCells(view)
	afterDraw?.()
	arrangeCards()
	drawTally()
	heliosRendered('review', { route: page })
	if (page === 'home' && matchMedia('(pointer: fine)').matches) $('find')?.focus()
}

// act carries out a change, then draws the page again. A refusal is shown
// beside what was pressed, in the server's own words.
async function act(el, change) {
	const msg = el.closest('[data-area]')?.querySelector('.msg')
	try {
		await change()
		await route()
	} catch (e) {
		if (msg) say(msg, e.message)
		else alert(e.message)
	}
}

view.addEventListener('submit', (e) => {
	const form = e.target.closest('[data-form]')
	if (!form) return
	e.preventDefault()
	const fields = Object.fromEntries(new FormData(form))
	const kind = form.dataset.form
	if (kind === 'crop') return cropTo(form, fields.from, fields.to)
	if (kind === 'log') {
		readLogForm()
		open.searched = true
		return refreshLog()
	}
	// A search box opens the person marked in its list, or the first one left
	// in People's table. A reviewer, or anyone before the list has loaded,
	// opens the Slack ID typed.
	if (kind === 'find') {
		const id = asSlackID(fields.q)
		const picked = me.level < 2 && (form.querySelector('[aria-selected="true"]') ?? view.querySelector('table.people tr[data-id] a'))
		const to = picked ? picked.getAttribute('href') : me.level === 2 || SLACK_ID.test(id) ? '#/person/' + encodeURIComponent(id) : ''
		if (to) location.hash = to
	}
	if (kind === 'add') act(form, () => send('POST', '/team', fields))
	if (kind === 'ban') act(form, () => send('POST', '/bans', fields))
	if (kind === 'key') {
		act(form, async () => {
			const made = await send('POST', '/keys', fields)
			$('key-value').textContent = made.key
			$('key-dialog').showModal()
		})
	}
})

view.addEventListener('click', async (e) => {
	const btn = e.target.closest('button')
	if (!btn) return
	const d = btn.dataset
	if ('remove' in d && confirm(`Remove ${d.remove} from the reviewers? Their API keys stop working too.`)) act(btn, () => send('DELETE', '/team/' + encodeURIComponent(d.remove)))
	if ('lift' in d && confirm('Lift this ban now?')) act(btn, () => send('DELETE', '/bans/' + d.lift))
	if ('revoke' in d && confirm(`Revoke "${d.name}"? It stops working at once.`)) act(btn, () => send('DELETE', '/keys/' + d.revoke))
	// A project chart's series, on or off, remembered for the next project.
	if ('series' in d && drawn) {
		const on = !shown.has(d.series)
		if (on) shown.add(d.series)
		else shown.delete(d.series)
		btn.setAttribute('aria-pressed', String(on))
		redraw()
		try {
			localStorage.setItem(SHOWN, JSON.stringify([...shown]))
		} catch {}
		return
	}
	// A project's crop: move it, size it, take the chart's view, or drop it.
	if ('crop' in d) {
		const form = btn.form, f = form.dataset
		const from = form.elements.from.value || f.first, to = form.elements.to.value || f.last
		const len = Math.round((dayAt(to) - dayAt(from)) / DAY_MS) + 1
		const shift = (k) => cropTo(form, localDay(dayAt(from, k)), localDay(dayAt(to, k)))
		if (d.crop === 'earlier') shift(-len)
		else if (d.crop === 'later') shift(len)
		else if (d.crop === 'all') cropTo(form, '', '')
		else if (d.crop === 'view') {
			if (!drawn?.s.times.length) return
			const { times } = drawn.s, r = drawn.chart.timeScale().getVisibleLogicalRange()
			const at = (i) => new Date(times[Math.min(times.length - 1, Math.max(0, i))] * 1000).toISOString().slice(0, 10)
			cropTo(form, at(Math.ceil(r.from)), at(Math.floor(r.to)))
		} else cropTo(form, localDay(dayAt(to, 1 - Number(d.crop))), to)
		return
	}
	// A person's log: which entries, which computer, and older ones.
	if ('show' in d || 'computer' in d || 'logClear' in d) {
		readLogForm()
		if ('show' in d) open.show = d.show
		if ('computer' in d) open.computers = open.computers.length === 1 && open.computers[0] === d.computer ? [] : [d.computer]
		if ('logClear' in d) Object.assign(open, fresh(open.who), { id: open.id, ids: open.ids, removed: open.removed, devices: open.devices })
		else open.searched = true
		await refreshLog()
		if ('computer' in d) $('log-panel')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
	}
	if (btn.id === 'more') {
		btn.setAttribute('aria-busy', 'true')
		try {
			const body = await api(`/entries?id=${open.id}${and(logQuery({ [open.order === 'oldest' ? 'after' : 'before']: d.cursor }))}`)
			$('log').insertAdjacentHTML('beforeend', body.log.map(entry).join(''))
			d.cursor = body.more ?? ''
			btn.hidden = !body.more
		} catch (err) {
			alert(err.message)
		}
		btn.removeAttribute('aria-busy')
	}
})

// cropTo shows the open project over the days from and to, either of which
// may be empty, in place: the page keeps its scroll, and Back skips it.
let keepScroll = false
function cropTo(form, from, to) {
	const q = new URLSearchParams()
	if (from) q.set('from', from)
	if (to) q.set('to', to)
	keepScroll = true
	location.replace(form.dataset.here + (q.size ? '?' + q : ''))
}
view.addEventListener('change', (e) => {
	const form = e.target.closest('[data-form="crop"]')
	if (form) cropTo(form, form.elements.from.value, form.elements.to.value)
	// On a phone, the series the chart's one lower pane shows.
	if ('pane' in e.target.dataset) {
		lone = e.target.value
		redraw()
	}
	// People's table: only those who have synced, and its order.
	const narrowing = e.target.dataset.people
	if (narrowing) {
		listing[narrowing] = e.target.type === 'checkbox' ? e.target.checked : e.target.value
		drawPeople()
	}
})

// A search box: typing lists people, the arrow keys move through them, and Escape puts the list away.
view.addEventListener('input', (e) => {
	const form = e.target.closest?.('[data-form="find"]')
	if (form) find(form)
})
view.addEventListener('keydown', (e) => {
	const form = e.target.closest?.('[data-form="find"]')
	const box = form?.querySelector('.rv-found')
	if (!box) return
	const options = [...box.querySelectorAll('a')]
	if (e.key === 'Escape') {
		e.target.value = ''
		box.hidden = true
		find(form)
	}
	if ((e.key !== 'ArrowDown' && e.key !== 'ArrowUp') || !options.length) return
	e.preventDefault()
	const at = options.findIndex((a) => a.getAttribute('aria-selected') === 'true')
	const next = (at + (e.key === 'ArrowDown' ? 1 : -1) + options.length) % options.length
	options.forEach((a, i) => a.setAttribute('aria-selected', String(i === next)))
})

// The side menu: its search button, the button that folds it, and on a phone the one that opens it.
document.addEventListener('click', (e) => {
	if (e.target.closest('[data-search], [data-palette]')) {
		delete root.dataset.menu
		return openPalette()
	}
	if (e.target.closest('.rv-side a')) delete root.dataset.menu
	if (!e.target.closest('[data-side-toggle]')) return
	if (matchMedia('(max-width: 760px)').matches) {
		if ('menu' in root.dataset) delete root.dataset.menu
		else root.dataset.menu = 'open'
		return
	}
	const closed = root.dataset.side !== 'closed'
	if (closed) root.dataset.side = 'closed'
	else delete root.dataset.side
	try {
		localStorage.setItem(SIDE, closed ? 'closed' : 'open')
	} catch {}
})
document.addEventListener('keydown', (e) => {
	if (!(e.metaKey || e.ctrlKey) || e.altKey || e.key.toLowerCase() !== 'k') return
	e.preventDefault()
	openPalette()
})

// Copy buttons copy the text next to them.
document.addEventListener('click', async (e) => {
	const btn = e.target.closest?.('.copy')
	if (!btn) return
	try {
		await navigator.clipboard.writeText(btn.parentElement.querySelector('code').textContent)
		btn.textContent = 'Copied'
	} catch {
		btn.textContent = 'Select and copy'
	}
	setTimeout(() => (btn.textContent = 'Copy'), 1500)
})

async function start() {
	try {
		me = await api('/me')
	} catch (e) {
		view.innerHTML = notice('Couldn’t open review', e.message)
		return
	}
	$('me').innerHTML = `<span>${esc(me.name || me.slack_id)}</span>${badge(me.level)}`
	for (const el of document.querySelectorAll('.rv-nav [data-min]')) el.hidden = me.level > Number(el.dataset.min)
	for (const el of document.querySelectorAll('[data-keys]')) el.textContent = KEYS
	// A new address is a new page, so it opens at its top.
	addEventListener('hashchange', () => route().then(() => (keepScroll ? (keepScroll = false) : scrollTo(0, 0))))
	route()
}
start()
