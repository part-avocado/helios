// The review app. What it shows depends on the visitor's level: a reviewer
// (2) looks a person up and reads the hours they submitted; a neoadmin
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
	'view all accounts, add or remove neoadmins and reviewers, and ban anyone except superadmins',
	'view all accounts, add or remove reviewers, and ban members and reviewers',
	'look up submitted hours by Slack ID or submission link',
]
// Who is signed in: {name, slack_id, level}.
let me = null

// api calls the review API as the signed-in visitor, and throws the server's
// own words when it refuses.
async function api(path, init) {
	const res = await fetch('/api/review' + path, { cache: 'no-store', ...init })
	if (res.status === 401) {
		location.href = '/login?next=' + encodeURIComponent('/review/')
		throw new Error('Signing you in again...')
	}
	if (!res.ok) throw new Error((await res.text()).trim() || `Request failed (${res.status}). Try again.`)
	return res.json()
}
const send = (method, path, body) => api(path, { method, body: body === undefined ? undefined : JSON.stringify(body) })

const badge = (level) => `<span class="badge l${level}">${LEVELS[level]}</span>`
// named draws a person: their Slack picture, then label (their Slack name
// unless given), cut short when long, with the name and Slack ID on hover.
// With no label, the Slack ID stands in. The first letter shows under the
// picture, and alone when there is none.
const named = (name, slack, label = name) => {
	const shown = label || slack || '?'
	const initial = [...shown].find((c) => /[\p{L}\p{N}]/u.test(c)) ?? '?'
	const hover = [label, slack].filter(Boolean).join(' · ')
	const pic = slack ? `<img src="/api/review/avatar/${encodeURIComponent(slack)}" alt="" loading="lazy" decoding="async">` : ''
	return `<span class="who" title="${esc(hover)}"><span class="avatar" aria-hidden="true">${esc(initial)}${pic}</span>${label ? `<b>${esc(label)}</b>` : `<code>${esc(slack)}</code>`}</span>`
}
// A picture that fails to load (most often, the person has none) leaves the first letter under it.
addEventListener('error', (e) => e.target instanceof HTMLImageElement && e.target.closest('.who') && e.target.remove(), true)
const head = (title, extra = '') => `<div class="dash-head"><h1>${title}</h1>${extra}</div>`
const notice = (title, text) => `<div class="empty"><h2>${esc(title)}</h2><p class="muted">${esc(text)}</p></div>`
// lookup is the search box at the top of a page. Whoever has the list of
// people finds one by name or Slack ID, as in Home's box. A reviewer has no
// list, and types a Slack ID.
const lookup = () => `<form class="lookup fieldrow" role="search" data-form="find">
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
// listedName is what named shows for a person in a list: the Slack ID stands in for a missing name, except on a deleted account.
const listedName = (p) => p.name || (p.deleted_at || !p.slack_id ? personName(p) : '')

function greeting() {
	const hour = new Date().getHours()
	return hour >= 5 && hour < 12 ? 'Good morning' : hour >= 12 && hour < 18 ? 'Good afternoon' : 'Good evening'
}

async function home() {
	const limited = me.level === 2
	let note = 'Slack profile → ⋮ → Copy member ID'
	if (!limited) {
		everyone = (await api('/people')).people
		const flagged = everyone.filter((p) => p.flagged).length
		const last = Math.max(0, ...everyone.map((p) => p.synced_at ?? 0))
		note = [plural(everyone.length, 'person', 'people'), flagged ? `${num(flagged)} with flagged reports` : 'no flagged reports', last ? `last sync ${ago(last)}` : 'no syncs'].join(' - ')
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
		.map((p) => `<a role="option" href="#/person/id:${p.id}"><span class="grow">${named(p.name, p.slack_id, listedName(p))}</span>${p.banned ? '<span class="badge banned">Banned</span>' : ''}${p.flagged ? `<span class="badge flagged">${num(p.flagged)} flagged</span>` : ''}<small>${dur(p.engaged_seconds)}</small></a>`)
	const id = asSlackID(input.value)
	if (!hits.length && SLACK_ID.test(id)) rows.push(`<a role="option" href="#/person/${encodeURIComponent(id)}"><span class="grow">Look up <code>${esc(id)}</code></span></a>`)
	box.innerHTML = rows.join('') || '<p>No matches. Try a Slack ID.</p>'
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
	'': ['Latest sync', null],
	name: ['Name', (a, b) => personName(a).localeCompare(personName(b))],
	engaged: ['Most active time', (a, b) => b.engaged_seconds - a.engaged_seconds],
	flagged: ['Most flagged reports', (a, b) => b.flagged - a.flagged],
}

// drawPeople fills People's table: who matches the words in the search box,
// only those who have synced if asked, in the order chosen. It returns them.
function drawPeople() {
	const words = wordsIn(view.querySelector('.lookup input'))
	const list = everyone.filter((p) => holds(p, words) && (!listing.synced || p.synced_at))
	if (ORDERS[listing.by][1]) list.sort(ORDERS[listing.by][1])
	$('people-rows').innerHTML = list.map((p) => `<tr data-id="${p.id}"${p.banned ? ' class="is-banned"' : ''}>
		<td><a href="#/person/id:${p.id}">${named(p.name, p.slack_id, listedName(p))}</a>${p.banned ? ' <span class="badge banned">Banned</span>' : ''}</td>
		<td>${p.slack_id ? `<code>${esc(p.slack_id)}</code>` : '<span class="muted">none</span>'}</td>
		<td>${dur(p.engaged_seconds)}</td><td>${p.computers}</td>
		<td>${p.flagged ? `<a class="flag" href="#/person/id:${p.id}">${p.flagged}</a>` : '<span class="muted">0</span>'}</td>
		<td>${p.synced_at ? esc(ago(p.synced_at)) : '<span class="muted">never</span>'}</td>
	</tr>`).join('') || `<tr><td colspan="6" class="muted">${everyone.length ? 'No matches' : 'No sign-ins yet'}</td></tr>`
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
			<label>Sort by<select data-people="by">${Object.entries(ORDERS).map(([by, [name]]) => `<option value="${by}"${by === listing.by ? ' selected' : ''}>${name}</option>`).join('')}</select></label>
		</div>
		<div class="table-scroll"><table class="data people stack">
			<thead><tr><th>Name</th><th>Slack ID</th><th>Active, past year</th><th>Sources</th><th>Flagged</th><th>Last sync</th></tr></thead>
			<tbody id="people-rows"></tbody>
		</table></div>
	</div>`
}

// ---- Stats: the whole site's numbers, for superadmins

const percent = (share) => (share == null ? '-' : `${Math.round(share * 100)}%`)
// points is a difference in % active, such as "+4 pts".
const points = (d) => {
	const n = Math.round(d * 100)
	return `${n > 0 ? '+' : n < 0 ? '−' : ''}${plural(Math.abs(n), 'pt')}`
}
const stepName = (s) => (s.to_minutes == null ? `Over ${s.from_minutes / 60}h` : s.to_minutes <= 60 ? `${s.from_minutes}–${s.to_minutes}m` : `${s.from_minutes / 60}–${s.to_minutes / 60}h`)

// arcChart draws % active by block length: the standard arc, and over it the
// blocks of everyone else, or of the person named, a point per step at its
// average length. It reads as blockScatter does, but ends at 4h, where the
// arc's last step starts.
function arcChart(steps, whose = 'Everyone else') {
	const W = 720, H = 240, left = 54, bottom = 24, most = 4 * 3600
	const x = (secs) => left + (Math.min(secs, most) / most) * (W - left - 16)
	const y = (share) => 8 + (1 - share) * (H - bottom - 16)
	const line = (who, name) => {
		const at = steps.filter((s) => s[who].count)
		return `<path class="arc ${who}" d="${at.map((s, i) => `${i ? 'L' : 'M'}${x(s[who].average_seconds).toFixed(1)},${y(s[who].active).toFixed(1)}`).join('')}"/>` +
			at.map((s) => `<circle class="arc ${who}" cx="${x(s[who].average_seconds).toFixed(1)}" cy="${y(s[who].active).toFixed(1)}" r="4"><title>${name}, ${stepName(s)}: ${percent(s[who].active)} active · ${plural(s[who].count, 'block')}</title></circle>`).join('')
	}
	const axis = [0, 1, 2, 3, 4].map((h) => `<text x="${x(h * 3600)}" y="${H - 4}" text-anchor="middle">${h}h${h === 4 ? '+' : ''}</text>`).join('') +
		[1, 0.5, 0].map((s) => `<line class="guide" x1="${left}" x2="${W - 16}" y1="${y(s)}" y2="${y(s)}"/><text x="0" y="${y(s) + 4}">${s * 100}%</text>`).join('')
	return `<svg class="chart" viewBox="0 0 ${W} ${H}" role="img" aria-label="Percent active by block length, against the standard arc">${axis}${line('standard', 'Standard arc')}${line('others', esc(whose))}</svg>`
}

// deviation is the graph of how far each person's blocks lie from the
// standard arc: the people, the arc's steps, and who is picked. Pointing at a
// dot picks its person, and a click holds them, so the pointer can leave.
let deviation = null
function deviationChart(people) {
	const W = 720, H = 300, left = 54, bottom = 40
	const most = Math.max(10, ...people.map((p) => p.blocks)), top = Math.max(0.2, Math.ceil(Math.max(...people.map((p) => p.deviation)) * 10) / 10)
	const x = (n) => left + (n / most) * (W - left - 16)
	const y = (d) => 10 + (1 - d / top) * (H - bottom - 10)
	const axis = [0, 0.5, 1].map((k) => `<line class="guide" x1="${left}" x2="${W - 16}" y1="${y(k * top)}" y2="${y(k * top)}"/><text x="0" y="${y(k * top) + 4}">${Math.round(k * top * 100)} pts</text>` +
		`<text x="${x(k * most)}" y="${H - 20}" text-anchor="${k === 1 ? 'end' : 'middle'}">${num(Math.round(k * most))}</text>`).join('') + `<text x="${(left + W - 16) / 2}" y="${H - 2}" text-anchor="middle">Blocks compared</text>`
	return `<svg class="chart dev-chart" viewBox="0 0 ${W} ${H}" role="img" aria-label="Each person's deviation from the standard arc, by blocks compared">${axis}${people.map((p, i) => `<circle class="dot" data-i="${i}" cx="${x(p.blocks).toFixed(1)}" cy="${y(p.deviation).toFixed(1)}" r="6"/>`).join('')}<text class="dev-name"></text></svg>`
}
// deviationWay says which way a person's blocks lie from the arc.
const deviationWay = (p) => {
	const n = Math.round(p.difference * 100)
	return n ? `${plural(Math.abs(n), 'pt')} ${n > 0 ? 'more' : 'less'} active overall` : 'as active overall'
}
// pickDeviation shows one person of the graph: their dot's name, their numbers, and their own arc.
function pickDeviation(i, held) {
	const p = deviation.people[i]
	Object.assign(deviation, { picked: i, held })
	const chart = view.querySelector('.dev-chart'), label = chart.querySelector('.dev-name')
	for (const c of chart.querySelectorAll('circle')) c.classList.toggle('picked', Number(c.dataset.i) === i)
	const dot = chart.querySelector('circle.picked')
	// The last dot drawn is on top.
	label.before(dot)
	const right = dot.cx.baseVal.value > 360
	label.setAttribute('x', dot.cx.baseVal.value + (right ? -12 : 12))
	label.setAttribute('y', dot.cy.baseVal.value + 4)
	label.setAttribute('text-anchor', right ? 'end' : 'start')
	label.textContent = p.name || p.slack_id
	$('dev-who').value = i
	$('dev-person').innerHTML = `<figcaption><a href="#/person/id:${p.id}">${named(p.name, p.slack_id)}</a>
		<small>${plural(Math.round(p.deviation * 100), 'pt')} from the arc · ${deviationWay(p)} · ${plural(p.blocks, 'block')} compared · ${dur(p.engaged_seconds)} in all</small></figcaption>
		${arcChart(deviation.steps.map((s, k) => ({ ...s, others: p.steps[k] })), p.name || p.slack_id)}
		<a class="btn small" href="#/person/id:${p.id}">Open person</a>`
}
// deviationAt is the dot nearest the pointer, or -1 when none is close.
function deviationAt(e) {
	let best = -1, near = 24
	for (const c of e.target.closest('.dev-chart').querySelectorAll('circle')) {
		const r = c.getBoundingClientRect(), d = Math.hypot(r.x + r.width / 2 - e.clientX, r.y + r.height / 2 - e.clientY)
		if (d < near) (near = d), (best = Number(c.dataset.i))
	}
	return best
}
view.addEventListener('pointermove', (e) => {
	if (!e.target.closest('.dev-chart') || deviation.held) return
	const i = deviationAt(e)
	if (i >= 0 && i !== deviation.picked) pickDeviation(i, false)
})
view.addEventListener('click', (e) => {
	if (!e.target.closest('.dev-chart')) return
	const i = deviationAt(e)
	if (i < 0 || (deviation.held && i === deviation.picked)) deviation.held = false
	else pickDeviation(i, true)
})
view.addEventListener('change', (e) => {
	if (e.target.id === 'dev-who') pickDeviation(Number(e.target.value), true)
})

async function stats() {
	const s = await api('/overview')
	const { standard, others, difference, steps } = s.blocks
	deviation = { people: s.people, steps }
	if (s.people.length) afterDraw = () => pickDeviation(0, false)
	const card = (label, value, hint) => `<div class="stat"><div class="label">${label}</div><div class="value">${value}</div><div class="hint">${hint}</div></div>`
	const row = (name, b) => `<tr><td>${name}</td><td>${num(b.count)}</td><td>${b.count ? dur(b.average_seconds) : '-'}</td><td>${percent(b.active)}</td></tr>`
	const source = `${esc(standard.handle)}’s ${esc(standard.project.split('/').pop())}`
	return head('Stats') + `<div class="stats six">
		${card('Total hours', `${num(Math.round(s.engaged_seconds / 3600))}h`, `accounts with ${s.min_hours}+ hours`)}
		${card('Users', num(s.users), `with ${s.min_hours}+ hours`)}
		${card('Average per person', dur(s.seconds_per_person), 'active time')}
		${card('Average per project', dur(s.seconds_per_project), `${plural(s.projects, 'project')}, counted per person`)}
		${card('Average session', dur(s.sessions.average_seconds), `median ${dur(s.sessions.median_seconds)} · ${plural(s.sessions.count, 'session')}`)}
		${card('% active vs standard', difference == null ? '-' : points(difference), difference == null ? 'no blocks to compare' : 'for blocks of the same length')}
	</div>
	<div class="panel">
		<h2>Block length and % active <small>against the standard arc</small></h2>
		${standard.count ? '' : `<p class="muted">No standard arc: no counted account has blocks from ${source} project.</p>`}
		<p class="arc-key muted"><span class="standard"><i></i>Standard arc: ${source}</span><span class="others"><i></i>Everyone else</span></p>
		${arcChart(steps)}
		<div class="table-scroll"><table class="data stack arc-table">
			<tr><th>Average</th><th>Blocks</th><th>Block length</th><th>% active</th></tr>
			${row('Standard', standard)}${row('Everyone else', others)}
		</table></div>
	</div>
	${s.people.length ? `<div class="panel">
		<div class="dev-head"><h2>Deviation from the standard arc <small>higher is farther</small></h2>
			<label>Person<select id="dev-who">${s.people.map((p, i) => `<option value="${i}">${esc(p.name || p.slack_id)} · ${plural(Math.round(p.deviation * 100), 'pt')}</option>`).join('')}</select></label></div>
		<div class="act-grid">
			<figure><figcaption>Everyone <small>point at a dot to see that person, click to keep them</small></figcaption>${deviationChart(s.people)}</figure>
			<figure id="dev-person"></figure>
		</div>
		<p class="muted fine">Deviation is the average gap in % active, above or below the arc, between a person’s blocks and standard blocks of the same length. Blocks longer than any standard one count only if they are more active than the arc’s last point. A large gap is a reason to look, not proof of fraud, and few blocks make it less certain. Accounts under ${s.min_hours} hours are included here, but not people with fewer than ${s.min_blocks} blocks to compare.</p>
	</div>` : ''}
	<div class="panel">
		<h2>By block length</h2>
		<div class="table-scroll"><table class="data stack arc-table">
			<tr><th>Length</th><th>Standard blocks</th><th>Standard</th><th>Other blocks</th><th>Everyone else</th><th>Difference</th></tr>
			${steps.map((x) => `<tr><td>${stepName(x)}</td><td>${num(x.standard.count)}</td><td>${percent(x.standard.active)}</td><td>${num(x.others.count)}</td><td>${percent(x.others.active)}</td><td>${x.standard.count && x.others.count ? points(x.others.active - x.standard.active) : '-'}</td></tr>`).join('')}
		</table></div>
	</div>
	<p class="muted fine">The standard arc is worked out again from the latest synced blocks each time this page loads. A block is work on one project without a 15-minute break. A session is a person’s work across all projects without one. Deleted and banned accounts are left out, and outside the deviation graph, so are accounts under ${s.min_hours} total hours.</p>`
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
		? ['bad', `${dur(overlap / 1000)} double-counted across computers`]
		: ['ok', 'At most 15 minutes double-counted across computers'])
	// Long stretches with attention on almost every minute.
	const steady = blocks.filter((b) => b[B.end] - b[B.start] > 4 * HOUR && b[B.engaged] / ((b[B.end] - b[B.start]) / 1000) > 0.9)
	out.push(steady.length
		? ['bad', `${plural(steady.length, 'block')} over 4h with almost no idle time`, 'Over 90% active']
		: ['ok', 'No blocks longer than 4h were more than 90% active'])
	// Code that changed without anyone asking for it.
	const silent = blocks.filter((b) => b[B.added] + b[B.removed] > 0 && b[B.prompts] === 0)
	out.push(silent.length
		? ['warn', `${plural(silent.length, 'block')} with code changes but no prompts`, 'Possibly typed or pasted']
		: ['ok', 'All blocks with code changes had prompts'])
	// Many lines for little time.
	const engaged = blocks.reduce((s, b) => s + b[B.engaged], 0)
	const added = blocks.reduce((s, b) => s + b[B.added], 0)
	const pace = engaged ? added / (engaged / 3600) : 0
	out.push(pace > 1500
		? ['warn', `${num(Math.round(pace))} lines added per active hour`, 'High rate · Check for generated or vendored files']
		: ['ok', `${num(Math.round(pace))} lines added per active hour`])
	// Days that are too long to be real.
	const long = [...perLocalDay(blocks)].filter(([, s]) => s > 14 * 3600)
	out.push(long.length
		? ['bad', `${plural(long.length, 'day')} over 14h`, long.slice(0, 3).map(([d, s]) => `${dayName(d)}: ${dur(s)}`).join(' · ') + ' (your time zone)']
		: ['ok', 'No days over 14h'])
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
			dots += `<circle class="${s ? (h < 6 ? 'night' : 'dot') : 'none'}" cx="${(40 + h * cw + cw / 2).toFixed(1)}" cy="${r * rh + 11}" r="${radius.toFixed(1)}"><title>${names[r]} ${String(h).padStart(2, '0')}:00 · ${s ? dur(s) : 'No activity'}</title></circle>`
		})
	})
	const hours = [0, 6, 12, 18, 23].map((h) => `<text x="${(40 + h * cw + cw / 2).toFixed(1)}" y="${7 * rh + 12}" text-anchor="middle">${String(h).padStart(2, '0')}</text>`).join('')
	return `<svg class="chart" viewBox="0 0 ${W} ${7 * rh + 16}" role="img" aria-label="Active time by weekday and hour">${dots}${hours}</svg>`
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
		return `<circle class="${odd ? 'odd' : 'dot'}" cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" r="${odd ? 5 : 3.5}"><title>${esc(when(b[B.start]))} · ${dur(wall)} total · ${dur(b[B.engaged])} active (${Math.round(share * 100)}%) · ${plural(b[B.prompts], 'prompt')} · +${num(b[B.added])} lines</title></circle>`
	}).join('')
	const axis = [0, 2, 4, 6, 8].map((h) => `<text x="${left + (h / 8) * (W - left - 8)}" y="${H - 4}" text-anchor="middle">${h}h${h === 8 ? '+' : ''}</text>`).join('') +
		['100%', '50%', '0%'].map((t, i) => `<text x="0" y="${10 + i * ((H - bottom - 12) / 2)}">${t}</text>`).join('')
	const zone = `<rect class="zone" x="${left + 0.5 * (W - left - 8)}" y="6" width="${0.5 * (W - left - 8)}" height="${0.1 * (H - bottom - 12)}"/>`
	return `<svg class="chart" viewBox="0 0 ${W} ${H}" role="img" aria-label="Block length and percent active">${zone}${axis}${dots}</svg>`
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
	{ id: 'engaged', name: 'Active time', color: 'warn', on: true },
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
	if (!shown.length) return '<div class="panel"><p class="muted">No activity in this range</p></div>'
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
	return `<form class="rv-form fieldrow compact pcrop" data-form="crop" data-here="${esc(here)}" data-kind="${c.kind}" data-first="${first}" data-last="${last}">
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
const dayButtons = (what) => [1, 7, 30].map((n) => `<button class="btn small" type="button" data-crop="${n}" title="${n === 1 ? 'Last day' : `Last ${n} days`} of the selected range or, if none, of ${what}">${n}d</button>`).join('')
// spanOf is the first and last day a person's or project's blocks and commits touch.
function spanOf(projects) {
	const moments = projects.flatMap((p) => [...p.blocks.flatMap((b) => [b[B.start], b[B.end]]), ...(p.commits ?? []).map((c) => c.t)])
	return moments.length ? [localDay(Math.min(...moments)), localDay(Math.max(...moments))] : null
}

// hostCheck says what GitHub made of a claimed commit. Its date is the
// author date, which the SHA pins, so one that differs from the claimed time
// was changed after the commit was made. One GitHub doesn't have that shares
// its claimed second with one it has is what an amend or rebase left behind.
const hostCheck = (c, repo) =>
	c.replaced ? (c.replaced_by ? `Likely replaced by ${repo ? `<a href="${esc(repo)}/commit/${esc(c.replaced_by)}" rel="nofollow noopener" target="_blank"><code>${esc(c.replaced_by.slice(0, 7))}</code></a>` : `<code>${esc(c.replaced_by.slice(0, 7))}</code>`}` : 'Likely replaced')
	: c.found === false ? 'Not found'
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
			: 'No activity in this range'
		: 'All dates'
	const crop = span ? cropBar(here, c, ...span, note, dayButtons('the project') + '<button class="btn small" type="button" data-crop="view" title="Crop to visible days">Crop to chart</button>', 'Whole project') : ''
	const bl = p.blocks
	const sum = (i) => bl.reduce((s, b) => s + b[i], 0)
	const commits = [...(p.commits ?? [])].sort((a, b) => b.t - a.t)
	const found = commits.filter((c) => c.found === true).length, missing = commits.filter((c) => c.found === false && !c.replaced).length, replaced = commits.filter((c) => c.replaced).length, shifted = commits.filter((c) => c.moved).length
	const repo = /^github\.com\//.test(p.key ?? '') ? 'https://' + p.key : ''
	const { total } = series(p)
	afterDraw = () => drawProject(p)
	return `<div class="review project">
		<nav class="crumbs"><a href="${back}${c.query}" title="Back to ${esc(name)} (U)">${esc(name)}</a><span>/</span><button type="button" class="crumb-pick" data-palette title="Switch project (⌘K)">${esc(p.name)}<svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"><path d="m4 6 4 4 4-4"/></svg></button>${projectNav(c)}</nav>
		${head(esc(p.name), `${p.key && p.key !== p.name ? `<span class="status"><code>${esc(p.key)}</code></span>` : ''}<button class="btn small tally-btn" type="button" data-tally-toggle="${ctx.at}"></button>`)}
		${crop}
		<div class="act-facts">${[
			['Active time', dur(sum(B.engaged))],
			['Blocks', num(bl.length)],
			['Prompts', `${num(sum(B.prompts))}<small>${compact(sum(B.tin))} tokens in, ${compact(sum(B.tout))} out</small>`],
			['Lines', `+${compact(sum(B.added))} -${compact(sum(B.removed))}<small>${compact(sum(B.kept))} kept</small>`],
			['Commits', `${num(commits.length)}<small>${!commits.length ? 'none reported' : p.commit_checks === false ? 'not checked' : `${num(found)} found on GitHub${missing ? `, ${num(missing)} missing` : ''}${replaced ? `, ${num(replaced)} likely replaced` : ''}${shifted ? `, ${num(shifted)} dated differently` : ''}`}</small>`],
			['Active', bl.length ? `${esc(longDate(bl[0][B.start]))}<small>to ${esc(longDate(bl.at(-1)[B.end]))}</small>` : '-'],
		].map(([k, x]) => `<div><span>${k}</span><b>${x}</b></div>`).join('')}</div>
		<div class="panel pchart-panel">
			<div class="pchart-top"><div class="pchips" role="group" aria-label="Chart series">${SERIES.map((s) => `<button type="button" data-series="${s.id}" aria-pressed="${shown.has(s.id)}" style="--c: var(--s-${s.id})"${total[s.id] ? '' : ` class="none" title="${cropped ? 'No data in range' : 'No project data'}"`}><i></i>${s.name}${total[s.id] ? '' : ': none'}</button>`).join('')}</div>${cutButton()}</div>
			<div class="plegend" id="plegend"></div>
			<div class="pchart" id="pchart"></div>
			<p class="muted fine">${matchMedia('(pointer: coarse)').matches ? 'Pinch to zoom, swipe sideways to move.' : `${KEYS[0] === '⌘' ? '⌘' : 'Ctrl'} + scroll or pinch to zoom, drag to move.`} All times in your time zone. Chart by <a href="https://www.tradingview.com/" rel="noopener" target="_blank">TradingView Lightweight Charts™</a>, copyright (c) 2025 TradingView, Inc.</p>
		</div>
		<ul class="act-checks">${checks(bl).map(([kind, text, more]) => `<li class="${kind}"><b>${esc(text)}</b>${more ? ` <span>${esc(more)}</span>` : ''}</li>`).join('')}</ul>
		<div class="act-grid">
			<figure><figcaption>Work times <small>your time zone · orange before 6 AM</small></figcaption>${punchCard(bl)}</figure>
			<figure><figcaption>Block length and % active <small>red: over 4h and over 90% active</small></figcaption>${blockScatter(bl)}</figure>
		</div>
		${commits.length ? `<div class="panel"><h2>Commits <small>last ${commits.length} stored, newest first</small></h2>
			${p.commit_checks === false ? '<p class="muted">Commits haven\'t been checked against GitHub</p>' : ''}
			<div class="table-scroll tall"><table class="data left stack">
			<tr><th>Claimed time</th><th>Lines</th><th>On GitHub</th>${commits[0].sha ? '<th>GitHub account</th><th>Commit</th>' : ''}</tr>
			${commits.map((c) => `<tr><td>${esc(when(c.t))}</td><td>+${num(c.added)} −${num(c.removed)}</td><td class="${(c.found === false && !c.replaced) || c.moved ? 'bad' : ''}">${hostCheck(c, repo)}</td>${c.sha ? `<td>${c.login ? `<a href="https://github.com/${esc(c.login)}" rel="nofollow noopener" target="_blank">@${esc(c.login)}</a>` : c.found ? '<span class="muted">none linked</span>' : ''}</td><td>${repo ? `<a href="${esc(repo)}/commit/${esc(c.sha)}" rel="nofollow noopener" target="_blank"><code>${esc(c.sha.slice(0, 7))}</code></a>` : `<code>${esc(c.sha.slice(0, 7))}</code>`}</td>` : ''}</tr>`).join('')}
		</table></div></div>` : ''}
		<p class="muted fine">Totals use each computer’s latest work blocks and commits. All figures are self-reported.</p>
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
		// The chart never pans or zooms out past the project's first and last step.
		timeScale: { borderColor: v('line'), timeVisible: s.step === 3600, fixLeftEdge: true, fixRightEdge: true },
		crosshair: { mode: 0, vertLine: { color: v('line-2'), labelBackgroundColor: v('panel-2') }, horzLine: { color: v('line-2'), labelBackgroundColor: v('panel-2') } },
		// The wheel and an up-and-down swipe scroll the page, not the chart (see el.onwheel).
		handleScroll: { mouseWheel: false, vertTouchDrag: false },
		handleScale: { mouseWheel: false },
	})
	// Over the chart, Ctrl or ⌘ with the wheel, or a trackpad pinch, zooms
	// around the pointer, and a sideways swipe or Shift-wheel moves along.
	// Any other wheel scrolls the page. Safari on a Mac pinches with gesture
	// events instead; on a phone the chart reads the touches itself.
	let gesture = 0
	const zoom = (x, k) => {
		const ts = chart.timeScale(), r = ts.getVisibleLogicalRange(), at = ts.coordinateToLogical(x)
		if (r && at != null) ts.setVisibleLogicalRange({ from: at - (at - r.from) * k, to: at + (r.to - at) * k })
	}
	el.onwheel = (e) => {
		const px = e.deltaMode === 1 ? 32 : e.deltaMode === 2 ? el.clientWidth : 1
		const dx = (e.shiftKey && !e.deltaX ? e.deltaY : e.deltaX) * px, dy = e.shiftKey ? 0 : e.deltaY * px
		const pinch = e.ctrlKey || e.metaKey
		if (!pinch && Math.abs(dx) <= Math.abs(dy)) return
		e.preventDefault()
		if (pinch) return gesture || zoom(e.clientX - el.getBoundingClientRect().left, Math.exp(Math.max(-40, Math.min(40, dy)) / 100))
		const ts = chart.timeScale(), r = ts.getVisibleLogicalRange(), d = r && (dx * (r.to - r.from)) / ts.width()
		if (r) ts.setVisibleLogicalRange({ from: r.from + d, to: r.to + d })
	}
	el.ongesturestart = el.ongesturechange = el.ongestureend = navigator.maxTouchPoints ? null : (e) => {
		e.preventDefault()
		if (e.type === 'gesturechange') zoom(e.clientX - el.getBoundingClientRect().left, gesture / e.scale)
		gesture = e.type === 'gestureend' ? 0 : e.scale
	}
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
	if (drawn.line.committed) LW.createSeriesMarkers(drawn.line.committed, (p.commits ?? []).map((c) => ({ time: s.slot(localSec(c.t)), position: 'inBar', shape: 'circle', size: 0.3, color: (c.found === false && !c.replaced) || c.moved ? v('bad') : color('important') })).sort((a, b) => a.time - b.time))
	// The top pane gets TOP of the height and each day pane PANE, however wide the page is.
	const panes = chart.panes()
	panes[0]?.setStretchFactor(TOP)
	for (const pane of panes.slice(1)) pane.setStretchFactor(PANE)
	chart.priceScale('right', 0).applyOptions({ scaleMargins: { top: 0.06, bottom: 0.04 } })
	// Each lower pane is named in a strip across the top of its plot, put there
	// once the panes are laid out, and again when the plot changes width or
	// the reviewer drags a pane taller.
	el.insertAdjacentHTML('beforeend', below.map(({ id, name }) => narrow && on.length > 1
		? `<label class="plabel" style="--c: var(--s-${id})" hidden><i></i><select data-pane aria-label="Lower chart series">${on.map((o) => `<option value="${o.id}"${o.id === id ? ' selected' : ''}>${o.name} per ${s.unit}</option>`).join('')}</select></label>`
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

const banForm = (slack = '') => `<form class="rv-form fieldrow" data-form="ban">
	${slack ? `<input type="hidden" name="slack_id" value="${esc(slack)}">` : '<label>Slack ID<input name="slack_id" placeholder="U012ABCDEF" autocomplete="off" spellcheck="false" required></label>'}
	<label class="grow">Reason (reviewers only)<input name="reason" maxlength="500" autocomplete="off" required></label>
	<button class="btn danger">Ban until lifted</button>
</form>
<p class="msg" role="alert" hidden></p>`

// ended says how a ban that is over ended: lifted by someone, or, for one
// from before bans lost their length, run out at the end it was given.
const ended = (b) => (b.lifted_by ? `. Lifted by ${named(b.lifted_by_name, b.lifted_by)}, ${esc(ago(b.lifted_at))}.` : `. Expired ${esc(ago(b.lifted_at))}.`)

// banRow draws one ban. withName names the person and links to their account
// view, where bans are issued and lifted; canLift offers to lift one in force.
const banRow = (b, withName, canLift = false) => `<div class="item">
	<div class="grow">${withName ? `<a href="#/person/${encodeURIComponent(b.slack_id)}">${named(b.name, b.slack_id)}</a> ` : ''}<span class="badge${b.active ? ' banned' : ''}">${b.active ? 'Banned until lifted' : b.lifted_by ? 'Lifted' : 'Expired'}</span>
		<div class="sub">${esc(b.reason)}</div>
		<div class="sub">By ${named(b.by_name, b.by_slack_id)}, ${esc(ago(b.at))}${b.active ? '.' : ended(b)}${b.active && b.was_until ? ` Originally set to end ${esc(when(b.was_until))}. This ban won't expire automatically.` : ''}</div>
	</div>
	${b.active && canLift ? `<button class="btn small" type="button" data-lift="${b.id}">Lift ban</button>` : ''}
</div>`

// accessPanel shows a person's place in the review app, and offers the
// changes the visitor may make to it, as the server reported them.
function accessPanel(slack, a) {
	const has = a.level == null ? '<p class="muted">No review access</p>' : `<p>${badge(a.level)} <span class="muted">They can ${CAN[a.level]}.</span></p>`
	const form = a.levels.length ? `<form class="rv-form fieldrow" data-form="add">
		<input type="hidden" name="slack_id" value="${esc(slack)}">
		<label>${a.level == null ? 'Level' : 'Change to'}<select name="level">${a.levels.map((l) => `<option value="${l}">${LEVELS[l]}</option>`).join('')}</select></label>
		<label class="grow">Admin note<input name="note" maxlength="200" autocomplete="off" placeholder="Optional"></label>
		<button class="btn primary">${a.level == null ? 'Add' : 'Change'}</button>
	</form>` : ''
	const remove = a.remove ? `<button class="btn small danger" type="button" data-remove="${esc(slack)}">Remove access</button>` : ''
	const none = form || remove ? '' : `<p class="muted fine">${a.level === 0 ? 'Set superadmins in the ADMINS variable' : 'You can only change access for people below your level.'}</p>`
	return `<div class="panel" data-area>
		<h2>Access</h2>
		${has}${form}${remove}${none}
		<p class="msg" role="alert" hidden></p>
	</div>`
}

// banPanel lists a person's bans, with the form to ban them when the visitor may.
function banPanel(slack, a, theirBans) {
	const form = !slack ? '<p class="muted">Can\'t ban without a Slack ID</p>'
		: a.ban ? banForm(slack)
		: `<p class="muted fine">${a.level != null && a.level <= me.level ? 'You can only ban people below your level.' : 'Only superadmins can lift this ban'}</p>`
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
		${head(`<code>${esc(slack)}</code>`, `<span class="status">Never signed in</span>${ban ? '<span class="badge banned">Banned</span>' : ''}${lookup()}`)}
		${ban ? banBanner(ban) : ''}
		<div class="panels">${accessPanel(slack, b.access)}${banPanel(slack, b.access, b.bans)}</div>
		<p class="muted fine">Changes apply at first sign-in</p>
	</div>`
}

// banBanner says, as loudly as the page can, that a person is banned, with
// the reason, which only reviewers see.
const banBanner = (ban) => `<div class="ban-banner" role="alert">
	<svg viewBox="0 0 16 16" width="30" height="30" aria-hidden="true"><circle cx="8" cy="8" r="6"/><path d="m3.8 3.8 8.4 8.4"/></svg>
	<div><h2>Banned until lifted</h2><p>${esc(ban.reason)}</p><p class="fine">They see the ban, not the reason. New data is blocked.</p></div>
</div>`

// projectsSection leads a person's page: a card per project, each opening
// that project alone. Without work blocks, the synced totals stand in.
const projectsSection = (b) => `<h2 class="section">Projects <small>${b.activity.length ? `<span class="spark-key"><i class="s-added"></i>lines added<i class="s-engaged"></i>active time<i class="s-committed"></i>lines committed</span>` : ''}</small></h2>` +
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
	const note = c.cropped ? `${plural(kept.length, 'active project')} in this range · The log keeps its own filters` : 'All synced work'
	return { c, engaged, projects: kept.length, days, bar: span ? cropBar(open.base, c, ...span, note, dayButtons('their work'), 'Everything') : '' }
}

// submittedTable lists submissions, the newest first, each opening its page.
function submittedTable(list) {
	if (!list.length) return '<p class="muted">Nothing submitted yet.</p>'
	return `<div class="table-scroll"><table class="data left stack">
		<tr><th>Project</th><th>Submitted</th><th>Witnessed</th><th>Imported</th><th>Prompts</th></tr>
		${list.map((s) => `<tr><td><a href="#/submission/${esc(s.id)}">${esc(s.project)}</a></td><td title="${esc(exact(s.submitted_at))}">${esc(when(s.submitted_at))}</td>
			<td>${dur(s.witnessed_seconds)}</td><td>${dur(s.unwitnessed_seconds)}</td><td>${num(s.prompts)}</td></tr>`).join('')}
	</table></div>`
}
const submittedSection = (list) => `<h2 class="section">Submitted hours <small>${list.length}</small></h2><div class="panel">${submittedTable(list)}</div>`

// What a reviewer sees of a person: who they are, whether they are banned or flagged, and the hours they submitted.
function summaryView(b) {
	const p = b.person
	const name = personName(p)
	const subs = b.submissions
	return `<div class="review">
		<a class="back" href="#/"><svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M10 3L5 8l5 5"/></svg>Find someone else</a>
		${head(named(p.name, p.slack_id, name), `<span class="status"><button type="button" class="copyable" data-copy="${esc(p.slack_id)}" title="Copy Slack ID"><code>${esc(p.slack_id)}</code></button></span>${b.ban ? '<span class="badge banned">Banned</span>' : ''}`)}
		${b.ban ? banBanner(b.ban) : ''}
		<div class="stats">
			<div class="stat"><div class="label">Witnessed, submitted</div><div class="value">${dur(subs.reduce((n, s) => n + s.witnessed_seconds, 0))}</div><div class="hint">reached the site as it happened</div></div>
			<div class="stat"><div class="label">Imported, submitted</div><div class="value">${dur(subs.reduce((n, s) => n + s.unwitnessed_seconds, 0))}</div><div class="hint">reached the site later</div></div>
			<div class="stat"><div class="label">Joined</div><div class="value">${esc(new Date(p.created_at).toLocaleDateString(undefined, { dateStyle: 'medium' }))}</div><div class="hint"></div></div>
			<div class="stat"><div class="label">Flagged reports</div><div class="value${b.flagged_reports ? ' bad' : ''}">${b.flagged_reports}</div><div class="hint">${b.flagged_reports ? 'ask a neoadmin to review them' : ''}</div></div>
		</div>
		${submittedSection(subs)}
		<p class="muted fine">You see only the hours this person submitted.${p.deleted_at ? ' Account deleted.' : ''}${b.deleted_accounts ? ` Neoadmins can view ${plural(b.deleted_accounts, 'other deleted account')} for this Slack ID.` : ''}</p>
	</div>`
}

function sessionSkills(sessions) {
	if (!sessions?.length) return `<p class="muted">${sessions ? 'No sessions in these records.' : 'Session records unavailable.'}</p>`
	return `<div class="table-scroll tall"><table class="data left stack">
		<tr><th>Session</th><th>First record (your time)</th><th>Skills</th><th>Loads</th></tr>
		${sessions.map(({ tool, first_at, skills }, i) => `<tr>
			<td>#${num(sessions.length - i)} · ${esc(tool)}</td><td>${esc(exact(first_at))}</td>
			<td class="session-skills">${skills.map((s) => `<span><code>${esc(s.name)}</code><span class="tag">${esc(s.source)}</span> × ${num(s.uses)}</span>`).join('') || '<span class="muted">None recorded</span>'}</td>
			<td>${num(skills.reduce((n, s) => n + s.uses, 0))}</td>
		</tr>`).join('')}
	</table></div>`
}

// submission draws #/submission/<id>: one project's hours as the person
// submitted them, frozen, with witnessed and imported time apart.
async function submission(id) {
	let b
	try {
		b = await api('/submissions/' + encodeURIComponent(id))
	} catch (e) {
		return head('No such submission', lookup()) + notice('No such submission', e.message)
	}
	const { submission: s, person: p } = b
	const back = p.id != null ? `#/person/id:${p.id}` : `#/person/${encodeURIComponent(p.slack_id)}`
	const span = s.first_day === s.last_day ? dayName(s.first_day) : `${dayName(s.first_day)} – ${dayName(s.last_day)}`
	const facts = [
		['Person', `<a href="${back}">${named(p.name, p.slack_id, listedName(p))}</a> <button type="button" class="copyable" data-copy="${esc(p.slack_id)}" title="Copy Slack ID"><code>${esc(p.slack_id)}</code></button>`],
		['Submitted', `<time title="${esc(new Date(s.submitted_at).toISOString())}">${esc(exact(s.submitted_at))}</time>`],
		['Covers', s.from ? `From the submission of ${esc(exact(s.from))}` : 'Everything before it: the first submission of this project'],
		...(s.project_key ? [['Project key', `<code>${esc(s.project_key)}</code>`]] : []),
		['Records', `${num(s.records)}${me.level < 2 ? ` · <a href="/api/review/submissions/${esc(s.id)}/records">Download</a>` : ''}`],
		['Records SHA-256', `<code class="hash">${esc(s.records_sha256)}</code>`],
	]
	return `<div class="review">
		<a class="back" href="${back}"><svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M10 3L5 8l5 5"/></svg>${esc(personName(p))}</a>
		${head(esc(s.project), `<span class="status">Submitted hours</span>${b.ban ? '<span class="badge banned">Banned</span>' : ''}`)}
		${b.ban ? banBanner(b.ban) : ''}
		<div class="stats">
			<div class="stat"><div class="label">Witnessed</div><div class="value">${dur(s.witnessed_seconds)}</div><div class="hint">reached the site as it happened</div></div>
			<div class="stat"><div class="label">Imported</div><div class="value">${dur(s.unwitnessed_seconds)}</div><div class="hint">reached the site later, such as a first sync</div></div>
			<div class="stat"><div class="label">Prompts</div><div class="value">${num(s.prompts)}</div><div class="hint">that earned time</div></div>
			<div class="stat"><div class="label">Days</div><div class="value">${num(s.days.length)}</div><div class="hint">${esc(span)}</div></div>
		</div>
		<div class="panels">
			<div class="panel">
				<h2>By day</h2>
				<div class="table-scroll"><table class="data stack">
					<tr><th>Day</th><th>Witnessed</th><th>Imported</th><th>Prompts</th></tr>
					${s.days.map((d) => `<tr><td>${esc(dayName(d.date))}</td><td>${dur(d.witnessed_seconds)}</td><td>${dur(d.unwitnessed_seconds)}</td><td>${num(d.prompts)}</td></tr>`).join('')}
				</table></div>
			</div>
			<div class="panel">
				<h2>Submission</h2>
				<dl class="facts">${facts.map(([k, v]) => `<div><dt>${k}</dt><dd>${v}</dd></div>`).join('')}</dl>
			</div>
			<div class="panel wide"><h2>Skills by session</h2>${sessionSkills(s.sessions)}</div>
			${b.earlier.length ? `<div class="panel wide"><h2>Earlier submissions of this project <small>${b.earlier.length}</small></h2>${submittedTable(b.earlier)}</div>` : ''}
		</div>
		<p class="muted fine">Frozen when submitted: later syncs don't change these hours. Days are on the person's clock.</p>
	</div>`
}

const X = '<svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>'
const EVENTS = { sync: 'Sync', upload: 'File upload', remove: 'Computer removed', delete: 'Account deleted', rewrite: 'Forced sync' }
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
		(more ? `<p class="remark">${plural(more, 'more project')} with smaller changes</p>` : '')
}

// entry draws one log row: what happened, what the server made of it, a link
// to the report itself when it is kept, and under Details what the server
// noted about it.
function entry(e) {
	if (e.event === 'rewrite') return rewriteEntry(e)
	const gone = e.event === 'remove' || e.event === 'delete'
	const state = e.refusal ? 'refused' : e.flagged ? 'flagged' : gone ? 'removed' : 'stored'
	const label = e.event === 'delete' ? 'Deleted' : { refused: 'Refused', flagged: 'Flagged', removed: 'Removed', stored: 'Stored' }[state]
	const compared = !e.refusal && !gone && e.prev_engaged_seconds != null && e.prev_since === e.since
	const change = compared ? e.engaged_seconds - e.prev_engaged_seconds : null
	const iso = (ms) => (ms == null ? 'unknown' : new Date(ms).toISOString())
	const d = e.detail
	const raw = [
		['received', iso(e.at)],
		['created', e.generated_at == null ? 'unknown' : `${iso(e.generated_at)} · Received ${dur((e.at - e.generated_at) / 1000)} later`],
		['window', e.since || 'unknown'],
		['total', `${num(e.engaged_seconds)}s (${dur(e.engaged_seconds)})`],
		['previous report', e.prev_engaged_seconds == null ? 'none' : `${num(e.prev_engaged_seconds)}s (${dur(e.prev_engaged_seconds)}) · ${e.prev_since || 'unknown'} · created ${iso(e.prev_generated_at)}`],
		...(compared ? [['change', `${signed(change)} in ${dur((e.at - e.prev_generated_at) / 1000)} since last report`]] : []),
		['added to past days', e.past_added_seconds == null ? 'not compared' : `${num(e.past_added_seconds)}s (${dur(e.past_added_seconds)})`],
		['helios', (e.helios_version || 'unknown') + (e.prev_helios_version != null && e.prev_helios_version !== e.helios_version ? ` → ${e.helios_version || 'unknown'}` : '')],
		...(d ? [
			['size', size(d.bytes)],
			['work blocks', d.blocks ? `${num(d.blocks)} · ${iso(d.first_block)}–${iso(d.last_block)}` : '0'],
			['active days', num(d.active_days)],
			['projects', num(d.project_count)],
			['prompts', `${num(d.prompts)} · ${num(d.skipped_prompts)} skipped`],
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
			${e.computer_id ? `<button type="button" class="link" data-computer="${esc(e.computer_id)}" title="Filter by this computer"><code>${esc(e.computer_id)}</code></button>` : ''}
			<span class="num">${gone || (e.refusal && !e.engaged_seconds) ? '' : dur(e.engaged_seconds)}${change == null ? '' : ` <span class="muted">(${signed(change)})</span>`}</span>
			<time datetime="${iso(e.at)}" title="${esc(ago(e.at))}">${esc(exact(e.at))}</time>
		</div>
		${findings(e)}
		${e.refusal ? `<p class="${e.flagged ? 'finding' : 'remark'}">${esc(e.refusal)}</p>` : ''}
		${e.remarks.map((r) => `<p class="remark">${esc(r)}</p>`).join('')}
		${dismissal(e)}
		${held || e.has_report ? `<p class="held">${held}${e.has_report ? `${held ? ' - ' : ''}<a href="/api/review/report?entry=${e.id}" target="_blank" rel="noopener" title="Original report with all work blocks">Full report</a>` : ''}</p>` : ''}
		<details><summary>Details</summary>
			<dl>${raw.map(([k, v]) => `<div><dt>${k}</dt><dd>${esc(v)}</dd></div>`).join('')}</dl>
			${d ? changes(d.full ? 'All days' : 'Changed days', 'Day', d.days, d.full) : ''}
			${d ? changes(d.full ? 'All projects' : 'Changed projects', 'Project', d.projects, d.full, d.more_projects) : ''}
			${d && !d.full && d.days && !d.days.length ? '<p class="remark">No days changed since last report</p>' : ''}
		</details>
	</li>`
}

// findings draws what the server found in an entry, no longer as a warning once it is dismissed.
const findings = (e) => e.findings.map((f) => `<p class="${e.dismissed_at ? 'remark' : 'finding'}">${esc(f)}</p>`).join('')

// dismissal draws a flagged entry's Dismiss button, or who dismissed it and when.
function dismissal(e) {
	if (e.dismissed_at) return `<p class="remark">Dismissed by <code>${esc(e.dismissed_by)}</code> <time datetime="${new Date(e.dismissed_at).toISOString()}" title="${esc(exact(e.dismissed_at))}">${esc(ago(e.dismissed_at))}</time></p>`
	return e.flagged ? `<p><button class="btn small" type="button" data-dismiss="${e.id}">Dismiss</button></p>` : ''
}

// rewriteEntry draws a forced sync that changed records the site already
// held: flagged when it moved time from one project to another.
function rewriteEntry(e) {
	const d = e.detail ?? {}
	const iso = new Date(e.at).toISOString()
	return `<li class="${e.flagged ? 'flagged' : 'stored'}">
		<div class="line">
			<span class="mark">${e.flagged ? 'Flagged' : d.replaced ? 'Changed' : 'Kept'}</span>
			<b>${EVENTS.rewrite}</b>
			<button type="button" class="link" data-computer="${esc(e.computer_id)}" title="Filter by this computer"><code>${esc(e.computer_id)}</code></button>
			<span class="num">${plural(d.replaced ?? 0, 'record')} replaced</span>
			<time datetime="${iso}" title="${esc(ago(e.at))}">${esc(exact(e.at))}</time>
		</div>
		${findings(e)}
		${e.remarks.map((r) => `<p class="remark">${esc(r)}</p>`).join('')}
		${dismissal(e)}
		${d.days?.length ? `<details><summary>Details</summary><dl>
			<div><dt>received</dt><dd>${esc(iso)}</dd></div>
			<div><dt>helios</dt><dd>${esc(e.helios_version || 'unknown')}</dd></div>
			<div><dt>days changed</dt><dd>${esc(d.days.join(', '))}</dd></div>
		</dl></details>` : ''}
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
	const none = narrowed() ? 'No matching entries' : 'No log entries'
	return `<div class="panel wide" id="log-panel">
		<div class="log-head">
			<h2>Log</h2>
			<a class="btn small" id="download" href="/api/review/log?${open.who}${and(narrowed() ? logQuery() : '')}" title="${narrowed() ? 'Matching entries' : 'All entries'} with details (JSON)">Download log</a>
			<div class="seg" role="group" aria-label="Entry status">
				${[['', 'All'], ['flagged', 'Flagged'], ['refused', 'Refused']].map(([value, label]) => `<button type="button" data-show="${value}" aria-pressed="${open.show === value}">${label}</button>`).join('')}
			</div>
		</div>
		<form class="rv-form fieldrow compact log-filters" data-form="log">
			<label>From<input type="datetime-local" name="from" value="${esc(open.from)}"></label>
			<label>To<input type="datetime-local" name="to" value="${esc(open.to)}"></label>
			<label>Sort by<select name="order"><option value="newest">Newest first</option><option value="oldest"${open.order === 'oldest' ? ' selected' : ''}>Oldest first</option></select></label>
			<div class="log-pick"><span>Computers</span><details><summary${open.computers.length ? ' class="on"' : ''}>${esc(picked)}</summary><div class="log-pick-list">
				${ids.map((id) => `<label class="check"><input type="checkbox" name="computer" value="${esc(id)}"${open.computers.includes(id) ? ' checked' : ''}><span class="who"><span><code>${esc(id)}</code>${gone.has(id) ? ' <small>removed</small>' : ''}</span>${open.devices[id] ? `<span class="device">${open.devices[id]}</span>` : ''}</span></label>`).join('') || '<p class="muted">No computers</p>'}
			</div></details></div>
			<div class="rv-actions"><button class="btn small primary"><svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="7" cy="7" r="4.5"/><path d="M10.5 10.5 14 14"/></svg>Search</button>${narrowed() || open.searched ? '<button class="btn small" type="button" data-log-clear>Clear</button>' : ''}</div>
		</form>
		<ol class="log" id="log">${b.log.map(entry).join('') || `<li class="none muted">${none}</li>`}</ol>
		${open.searched || narrowed() ? `<button class="btn small" id="more" data-cursor="${b.more ?? ''}"${b.more ? '' : ' hidden'}>${open.order === 'oldest' ? 'Newer entries' : 'Older entries'}</button>`
			: b.more ? '<p class="muted fine log-latest">Latest 5 entries · Search or filter for more</p>' : ''}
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
	if (!d) return c.id === 'cloud' ? 'Cloud sessions' : 'No device details'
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
		...(p.deleted_at ? [['Deleted', esc(longDate(p.deleted_at)) + ' · Records and log retained']] : []),
		...(b.accounts?.length ? [['Other accounts', b.accounts.map((a) => `<a href="#/person/id:${a.id}">#${a.id}</a> ${a.deleted_at ? `deleted ${esc(longDate(a.deleted_at))}` : 'now'}`).join('<br>')]] : []),
	]
	return `<div class="review">
		<a class="back" href="#/people"><svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M10 3L5 8l5 5"/></svg>All people</a>
		${head(named(p.name, p.slack_id, name), `<span class="status">${p.slack_id ? `<button type="button" class="copyable" data-copy="${esc(p.slack_id)}" title="Copy Slack ID"><code>${esc(p.slack_id)}</code></button>` : 'No Slack ID'}</span>${banned ? '<span class="badge banned">Banned</span>' : ''}${lookup()}`)}
		${ban ? banBanner(ban) : ''}
		${k.bar}
		<div class="stats">
			<div class="stat"><div class="label">Synced active time</div><div class="value">${dur(k.c.cropped ? k.engaged : engaged)}</div><div class="hint">${k.c.cropped ? 'from work blocks in this date range' : computers.length === 1 ? 'from 1 computer' : `from ${computers.length} computers`}</div></div>
			<div class="stat"><div class="label">Unchecked</div><div class="value">${dur(b.unchecked_seconds)}</div><div class="hint">history from first sync</div></div>
			<div class="stat"><div class="label">Flagged reports</div><div class="value${counts.flagged ? ' bad' : ''}">${counts.flagged}</div><div class="hint"></div></div>
			<div class="stat"><div class="label">Refused reports</div><div class="value">${counts.refused}</div><div class="hint">of ${counts.entries} log entries</div></div>
		</div>
		${days.length ? `<div class="panel attention"><h2>Days over the time limit <small>${num(days.length)}</small></h2><ul>${days.slice(0, 5).map((d) => `<li>${esc(d)}</li>`).join('')}</ul>${days.length > 5 ? `<details><summary>${plural(days.length - 5, 'more day')}</summary><ul>${days.slice(5).map((d) => `<li>${esc(d)}</li>`).join('')}</ul></details>` : ''}</div>` : ''}
		${submittedSection(b.submissions)}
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
						<td class="acts"><button type="button" class="link" data-computer="${esc(c.id)}">History</button><a href="/api/review/report?computer=${encodeURIComponent(c.id)}" target="_blank" rel="noopener" title="Latest report with all work blocks">Full report</a></td></tr>`).join('') ||
					`<tr><td colspan="5" class="muted">${p.deleted_at ? 'Account deleted' : 'Signed in, never synced'}</td></tr>`}
				</table></div>
			</div>
			${p.slack_id && !p.deleted_at ? accessPanel(p.slack_id, b.access) : ''}
			${banPanel(p.slack_id, b.access ?? { ban: false, lift: false }, b.bans)}
			${logPanel(b)}
		</div>
		<p class="muted fine">Each computer reports counts and times, never prompt text. Flags mark discrepancies with its previous report. Check with the person before drawing conclusions.</p>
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

// Everyone on the team, superadmins first, as the server listed them, and how
// the list is narrowed and ordered, kept while the app is open.
let crew = []
const crewView = { q: '', role: '', by: '' }
const CREW_ORDERS = {
	'': ['Role', null],
	newest: ['Newest', (a, b) => (b.added_at ?? 0) - (a.added_at ?? 0)],
	name: ['Name', (a, b) => (a.name ?? a.slack_id).localeCompare(b.name ?? b.slack_id)],
}
// Whom the visitor may remove: those below their level, but never a superadmin.
const removable = (r) => r.level > me.level
// The level a new person gets when the visitor adds them: a neoadmin adds reviewers only.
const ADDABLE = () => [2, 1].filter((l) => l > me.level)
const canLine = (level) => `Can ${CAN[level]}`

// drawCrew fills the team table with who matches the search and role, in the order chosen.
function drawCrew() {
	const words = wordsIn($('crew-find'))
	const list = crew.filter((r) => (crewView.role === '' || r.level === Number(crewView.role)) &&
		words.every((w) => `${r.name ?? ''} ${r.slack_id} ${r.note ?? ''} ${r.added_by_name ?? ''}`.toLowerCase().includes(w)))
	if (CREW_ORDERS[crewView.by][1]) list.sort(CREW_ORDERS[crewView.by][1])
	$('crew-rows').innerHTML = list.map((r) => `<tr>
		<td><div class="crew-name">${removable(r) ? `<input type="checkbox" data-pick="${esc(r.slack_id)}" aria-label="Select ${esc(r.name ?? r.slack_id)}">` : '<i></i>'}<span><a href="#/person/${encodeURIComponent(r.slack_id)}">${named(r.name, r.slack_id)}</a>${r.banned ? ' <span class="badge banned">Banned</span>' : ''}${r.name == null ? '<div class="sub">Never signed in</div>' : ''}</span></div></td>
		<td>${badge(r.level)}</td>
		<td>${r.level === 0 ? '<span class="muted">Set in <code>ADMINS</code></span>' : `<span title="${esc(exact(r.added_at))}">${esc(ago(r.added_at))}</span><div class="sub">by ${named(r.added_by_name, r.added_by)}</div>`}</td>
		<td>${r.note ? esc(r.note) : ''}</td>
		<td>${removable(r) ? `<button class="btn small danger" type="button" data-remove="${esc(r.slack_id)}" data-name="${esc(r.name ?? r.slack_id)}">Remove</button>` : ''}</td>
	</tr>`).join('') || `<tr><td colspan="5" class="muted">No matches</td></tr>`
	$('crew-count').textContent = list.length < crew.length ? `${num(list.length)} of ${num(crew.length)}` : plural(crew.length, 'person', 'people')
	labelCells(view)
	pickedCrew()
}

// pickedCrew shows the bar to remove the people ticked, and keeps "select all" in step.
function pickedCrew() {
	const boxes = [...view.querySelectorAll('[data-pick]')]
	const on = boxes.filter((b) => b.checked)
	const all = $('crew-all')
	all.hidden = !boxes.length
	all.checked = boxes.length > 0 && on.length === boxes.length
	all.indeterminate = on.length > 0 && on.length < boxes.length
	$('crew-bulk').hidden = !on.length
	$('crew-bulk-go').textContent = `Remove ${num(on.length)}`
}

// removeCrew takes review access from each Slack ID in turn, then draws the
// page again. Whoever the server refused is named with its reason.
async function removeCrew(ids) {
	const failed = [], one = crew.find((r) => r.slack_id === ids[0])?.name ?? ids[0]
	for (const id of ids) {
		try {
			await send('DELETE', '/team/' + encodeURIComponent(id))
		} catch (e) {
			failed.push(`${id}: ${e.message}`)
		}
	}
	await route()
	if (failed.length) say(view.querySelector('[data-area="crew"] .msg') ?? view.querySelector('[data-area] .msg'), failed.join(' · '))
	else toast(`Removed ${ids.length === 1 ? one : plural(ids.length, 'person', 'people')}`)
}

// addCrew gives review access to each Slack ID typed, in turn, then draws the
// page again. Whoever the server refused stays in the box, named with its reason.
async function addCrew(form, fields) {
	const ids = [...new Set(fields.slack_id.split(/[\s,]+/).filter(Boolean).map(asSlackID))]
	const failed = [], added = []
	for (const id of ids) {
		try {
			added.push(await send('POST', '/team', { ...fields, slack_id: id }))
		} catch (e) {
			failed.push([id, e.message])
		}
	}
	await route()
	const box = view.querySelector('[data-form="add"]') ?? form
	if (failed.length) {
		box.elements.slack_id.value = failed.map(([id]) => id).join(', ')
		say(box.closest('[data-area]').querySelector('.msg'), failed.map(([id, why]) => (ids.length > 1 ? `${id}: ${why}` : why)).join(' · '))
	}
	if (added.length) toast(`Added ${added.length === 1 ? added[0].name ?? added[0].slack_id : plural(added.length, 'person', 'people')}`)
}

async function team() {
	const t = await api('/team')
	if (!everyone.length) everyone = (await api('/people').catch(() => ({ people: [] }))).people
	crew = [...t.superadmins.map((s) => ({ ...s, level: 0 })), ...t.reviewers]
	afterDraw = drawCrew
	const levels = ADDABLE()
	const count = (level) => crew.filter((r) => level === '' || r.level === level).length
	const ACTIONS = { add: 'added', change: 'changed', remove: 'removed', ban: 'banned', unban: 'unbanned', permanent: 'removed the ban end date for', approve: 'approved a submission by', adjust: 'adjusted a submission by', reject: 'rejected a submission by', accept: 'accepted time for' }
	return head('Reviewers', '<span class="status" id="crew-count"></span>') + `<div class="panel" data-area="add">
		<h2>Add people</h2>
		<form class="rv-form fieldrow" data-form="add">
			<label class="grow">Slack IDs<input name="slack_id" list="crew-people" autocomplete="off" spellcheck="false" placeholder="U012ABCDEF, U034GHIJKL" required></label>
			${levels.length > 1
				? `<label>Role<select name="level">${levels.map((l) => `<option value="${l}">${LEVELS[l]}</option>`).join('')}</select></label>`
				: `<input type="hidden" name="level" value="${levels[0]}">`}
			<label class="grow">Note<input name="note" maxlength="200" autocomplete="off" placeholder="Optional"></label>
			<button class="btn primary">Add</button>
		</form>
		<datalist id="crew-people">${everyone.filter((p) => p.slack_id && !crew.some((r) => r.slack_id === p.slack_id)).map((p) => `<option value="${esc(p.slack_id)}">${esc(personName(p))}</option>`).join('')}</datalist>
		<p class="grant" id="crew-can"><span class="badge l${levels[0]}">${LEVELS[levels[0]]}</span>${esc(canLine(levels[0]))}</p>
		<p class="msg" role="alert" hidden></p>
	</div>
	<div class="panel" data-area="crew">
		<div class="ptools fieldrow compact">
			<label class="pfind">${SEARCH}<input id="crew-find" type="search" autocomplete="off" spellcheck="false" placeholder="Search by name, Slack ID, or note" aria-label="Search the team" value="${esc(crewView.q)}"><kbd>/</kbd></label>
			<div class="seg" role="group" aria-label="Role">${[['', 'All'], ['0', 'Superadmins'], ['1', 'Neoadmins'], ['2', 'Reviewers']]
				.map(([v, name]) => `<button type="button" data-role="${v}" aria-pressed="${crewView.role === v}">${name} <small>${count(v === '' ? '' : Number(v))}</small></button>`).join('')}</div>
			<label class="psort">Sort by<select id="crew-sort">${Object.entries(CREW_ORDERS).map(([by, [name]]) => `<option value="${by}"${by === crewView.by ? ' selected' : ''}>${name}</option>`).join('')}</select></label>
		</div>
		<div class="crew-bulk" id="crew-bulk" hidden><button class="btn small danger" type="button" id="crew-bulk-go"></button><button class="btn small" type="button" data-unpick>Clear selection</button></div>
		<div class="table-scroll"><table class="data left stack crew">
			<thead><tr><th><div class="crew-name"><input type="checkbox" id="crew-all" aria-label="Select all listed"><span>Name</span></div></th><th>Role</th><th>Added</th><th>Note</th><th></th></tr></thead>
			<tbody id="crew-rows"></tbody>
		</table></div>
		<p class="msg" role="alert" hidden></p>
	</div>
	<div class="panel">
		<h2>Changes</h2>
		${t.log.length ? `<div class="table-scroll"><table class="data left stack">
			<tr><th>By</th><th>Action</th><th>Time</th></tr>
			${t.log.map((l) => `<tr><td>${named(l.by_name, l.by_slack_id)}</td><td>${ACTIONS[l.action] ?? esc(l.action)} ${named(l.name, l.slack_id)}${l.detail ? ` <span class="muted">${esc(l.detail)}</span>` : ''}</td><td title="${esc(exact(l.at))}">${esc(ago(l.at))}</td></tr>`).join('')}
		</table></div>` : '<p class="muted">No changes</p>'}
	</div>`
}

// ---- Bans

async function banList() {
	const { bans } = await api('/bans')
	const now = bans.filter((b) => b.active)
	const past = bans.filter((b) => !b.active)
	return head('Bans', lookup()) + `<div class="panel">
		<p class="muted">Bans block syncs, uploads, cloud events and review access until lifted. People see the ban, not the reason. You can only ban people below your level.</p>
	</div>
	<div class="panel">
		<h2>Active bans</h2>
		<div class="list">${now.slice(0, 5).map((b) => banRow(b, true)).join('') || '<div class="item"><div class="grow muted">No active bans</div></div>'}</div>
		${now.length > 5 ? `<details class="more"><summary>${plural(now.length - 5, 'more active ban')}</summary><div class="list">${now.slice(5).map((b) => banRow(b, true)).join('')}</div></details>` : ''}
		${past.length ? `<details class="more"><summary>Past bans (${num(past.length)})</summary><div class="list">${past.map((b) => banRow(b, true)).join('')}</div></details>` : ''}
	</div>`
}

// ---- ConnectionKit platforms

// Outside review platforms and the scopes their keys may use. A neoadmin grants
// what the owner asked for, or less; granting fewer takes them from keys at once.
const CK_STATUS = { active: 'Active', waiting: 'Waiting', no_access: 'No access', archived: 'Archived' }
let platformQuery = ''
async function platforms() {
	const { platforms: all, scopes } = await api('/platforms')
	const waiting = all.filter((p) => p.status === 'waiting')
	const row = (p) => `<div class="item" data-area data-platform-row="${esc(`${p.name} ${p.client_id} ${p.url} ${p.owner.name ?? ''} ${p.owner.slack_id}`.toLowerCase())}">
		<div class="grow"><b>${esc(p.name)}</b> <span class="badge">${CK_STATUS[p.status]}</span>
			<div class="sub"><code>${esc(p.client_id)}</code> · ${named(p.owner.name, p.owner.slack_id)}${p.url ? ` · <a href="${esc(p.url)}" target="_blank" rel="noopener">${esc(p.url.replace(/^https?:\/\//, ''))}</a>` : ''} · ${plural(p.keys.length, 'key')}${p.granted_by ? ` · Granted by ${named(p.granted_by.name, p.granted_by.slack_id)}, ${esc(ago(p.granted_at))}` : ''}</div>
			<form class="grant" data-form="grant" data-id="${esc(p.client_id)}">
				${scopes.map((s) => `<label><input type="checkbox" name="scopes" value="${s.name}"${p.granted.includes(s.name) ? ' checked' : ''}> <code>${s.name}</code>${p.requested.includes(s.name) && !p.granted.includes(s.name) ? ' <span class="badge">Requested</span>' : ''} <span class="muted">${esc(s.text)}</span></label>`).join('')}
				<button class="btn small primary">Save access</button>
			</form>
			<p class="msg" role="alert" hidden></p>
		</div>
	</div>`
	return head('Platforms') + `<div class="panel">
		<p class="muted">Outside platforms that read submitted hours through ConnectionKit</p>
		<input type="search" id="platform-q" placeholder="Search name, client ID, or owner" aria-label="Search platforms" value="${esc(platformQuery)}">
	</div>
	<div class="panel"><h2>Waiting <small>${waiting.length}</small></h2><div class="list">${waiting.map(row).join('') || '<div class="item"><div class="grow muted">None</div></div>'}</div></div>
	<div class="panel"><h2>All <small>${all.length - waiting.length}</small></h2><div class="list">${all.filter((p) => p.status !== 'waiting').map(row).join('') || '<div class="item"><div class="grow muted">None</div></div>'}</div></div>`
}
function filterPlatforms() {
	const words = platformQuery.toLowerCase().split(/\s+/).filter(Boolean)
	for (const el of view.querySelectorAll('[data-platform-row]')) el.hidden = !words.every((w) => el.dataset.platformRow.includes(w))
}
view.addEventListener('input', (e) => {
	if (e.target.id !== 'platform-q') return
	platformQuery = e.target.value
	filterPlatforms()
})

// ---- API keys

async function keyList() {
	const { keys } = await api('/keys')
	const all = [
		['GET /api/review/stats?slack=U012ABCDEF&start=…&end=…', `Witnessed and unwitnessed time overall, by project and by day, plus ban status.${me.level === 2 ? ' Project names only.' : ''} Optional: start, end, project, flags=true.`],
		['GET /api/review/person?slack=U012ABCDEF', me.level === 2 ? 'Project totals and work block timelines' : 'Computers, projects, bans and one log page. Optional: id, log filters.']]
	if (me.level < 2) all.push(
		['GET /api/review/people', 'All accounts'],
		...(me.level === 0 ? [['GET /api/review/overview', 'Site-wide hours, users, sessions, and % active by block length']] : []),
		['GET /api/review/log?slack=…', 'Full or filtered account log'],
		['GET /api/review/entries?id=…', 'Up to 200 entries per page. Filters: show (flagged or refused), computer (comma-separated IDs), from and to (Unix ms), order (newest or oldest). For before or after, use the previous page’s “more” value.'],
		['GET /api/review/report?entry=… or ?computer=…', 'Full report as signed'],
		['POST /api/review/entries/12/dismiss', 'Dismiss a flagged entry'],
		['GET /api/review/team', 'Reviewers and team changes'],
		['POST /api/review/team', 'Add a reviewer: {"slack_id", "level", "note"}.'],
		['DELETE /api/review/team/U012ABCDEF', 'Remove reviewer'],
		['GET /api/review/bans', 'All bans'],
		['POST /api/review/bans', 'Ban until lifted: {"slack_id", "reason"}. Omit days or the request fails.'],
		['DELETE /api/review/bans/12', 'Lift ban'],
	)
	return head('API keys') + `<div class="panel" data-area>
		<h2>New API key</h2>
		<p class="muted">This key acts as you. As a ${LEVELS[me.level].toLowerCase()}, it can ${CAN[me.level]}. It stops working if you lose access or get banned.</p>
		<form class="rv-form fieldrow" data-form="key">
			<label class="grow">Name<input name="name" maxlength="60" autocomplete="off" placeholder="review bot" required></label>
			<button class="btn primary">Create key</button>
		</form>
		<p class="msg" role="alert" hidden></p>
		<div class="list">${keys.map((k) => `<div class="item">
			<div class="grow"><b>${esc(k.name)}</b> <code>${esc(k.hint)}…</code>
				<div class="sub">Created ${esc(ago(k.created_at))} · ${k.last_used_at ? `Last used ${esc(ago(k.last_used_at))}` : 'Never used'}</div></div>
			<button class="btn small danger" type="button" data-revoke="${k.id}" data-name="${esc(k.name)}">Revoke</button>
		</div>`).join('') || '<div class="item"><div class="grow muted">No keys.</div></div>'}</div>
	</div>
	<div class="panel">
		<h2>Usage</h2>
		<p class="muted">Bearer token · JSON responses · Plain text errors</p>
		<div class="cmdbox"><div class="cmd"><code>curl -H "Authorization: Bearer $KEY" "${esc(location.origin)}/api/review/stats?slack=U012ABCDEF&amp;start=2026-01-01&amp;end=2026-03-31"</code><button class="copy" type="button">Copy</button></div></div>
		<div class="table-scroll"><table class="data left api">
			<tr><th>Call</th><th>Description</th></tr>
			${all.map(([call, what]) => `<tr><td>${esc(call)}</td><td>${esc(what)}</td></tr>`).join('')}
		</table></div>
		<p class="muted fine">API keys can't create or revoke keys</p>
	</div>`
}

// ---- Getting around

const ROUTES = { home, people, stats, person, submission, team, bans: banList, platforms, keys: keyList }
let turn = 0
// What a page draws once it is on screen, such as a project's chart.
let afterDraw = null

// route draws the page the address names, such as #/person/U012ABCDEF. An
// address that names no page, or one this visitor has none of, leads Home.
async function route() {
	const mine = ++turn
	const [name = '', ...rest] = location.hash.replace(/^#\/?/, '').split('/')
	const arg = decodeURIComponent(rest.join('/'))
	const page = !(name in ROUTES) || ((name === 'people' || name === 'platforms') && me.level === 2) || (name === 'stats' && me.level > 0) || ((name === 'person' || name === 'submission') && !arg) ? 'home' : name
	// A person and a submission are under People for those who have the list, and under Home for a reviewer.
	const marked = page !== 'person' && page !== 'submission' ? page : me.level === 2 ? 'home' : 'people'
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
	if (page === 'platforms') filterPlatforms()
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
	if (kind === 'add') addCrew(form, fields)
	if (kind === 'ban') act(form, () => send('POST', '/bans', fields))
	if (kind === 'grant') act(form, () => send('POST', `/platforms/${encodeURIComponent(form.dataset.id)}/grant`, { scopes: new FormData(form).getAll('scopes') }))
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
	if ('remove' in d && confirm(`Remove ${d.name ?? d.remove} and delete their review API keys?`)) removeCrew([d.remove])
	if (btn.id === 'crew-bulk-go') {
		const ids = [...view.querySelectorAll('[data-pick]:checked')].map((b) => b.dataset.pick)
		if (confirm(`Remove ${plural(ids.length, 'person', 'people')} and delete their review API keys?`)) removeCrew(ids)
	}
	if ('unpick' in d) {
		for (const b of view.querySelectorAll('[data-pick]')) b.checked = false
		pickedCrew()
	}
	if ('role' in d) {
		crewView.role = d.role
		for (const b of btn.parentElement.children) b.setAttribute('aria-pressed', String(b === btn))
		drawCrew()
	}
	if ('lift' in d && confirm('Lift this ban?')) act(btn, () => send('DELETE', '/bans/' + d.lift))
	if ('dismiss' in d && confirm('Dismiss this flag? Reviewers will see the entry as not flagged.')) act(btn, () => send('POST', `/entries/${d.dismiss}/dismiss`))
	if ('revoke' in d && confirm(`Revoke "${d.name}" immediately?`)) act(btn, () => send('DELETE', '/keys/' + d.revoke))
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
	// The team: whom to remove, its order, and what a new person may do.
	if ('pick' in e.target.dataset) pickedCrew()
	if (e.target.id === 'crew-all') {
		for (const b of view.querySelectorAll('[data-pick]')) b.checked = e.target.checked
		pickedCrew()
	}
	if (e.target.id === 'crew-sort') {
		crewView.by = e.target.value
		drawCrew()
	}
	if (e.target.name === 'level' && $('crew-can')) {
		const l = Number(e.target.value)
		$('crew-can').innerHTML = `${badge(l)}${esc(canLine(l))}`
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
	if (e.target.id === 'crew-find') {
		crewView.q = e.target.value
		drawCrew()
	}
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
		view.innerHTML = notice('Couldn’t open Review', e.message)
		return
	}
	$('me').innerHTML = `${named(me.name, me.slack_id)}${badge(me.level)}`
	for (const el of document.querySelectorAll('.rv-nav [data-min]')) el.hidden = me.level > Number(el.dataset.min)
	for (const el of document.querySelectorAll('[data-keys]')) el.textContent = KEYS
	// A new address is a new page, so it opens at its top.
	addEventListener('hashchange', () => route().then(() => (keepScroll ? (keepScroll = false) : scrollTo(0, 0))))
	route()
}
start()
