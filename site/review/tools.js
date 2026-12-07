// Tools for reviewing one person quickly: a filter and order for their
// projects, a tally that adds up time across projects with trims and cuts,
// a command palette (⌘K), and one-key shortcuts. The tally is kept in this
// tab only (sessionStorage), so it is gone when the tab closes, and nothing
// here is sent to the server. Loaded after review.js, whose helpers it uses.

// ---- The person the tools work on

// ctx is the person last opened: who (as the API takes it), base (their
// address), name, slack, and projects, each with i, its place in the
// address, and id, which names it in the tally. at is the project open, if
// any, and crop that page's crop.
let ctx = null
// How a person's projects are filtered and ordered. The order is kept for the next visit.
const PSORT = 'helios-review-psort'
const pview = { who: '', q: '', by: 'engaged' }
try {
	pview.by = localStorage.getItem(PSORT) || 'engaged'
} catch {}

function setContext(body, who, base, at, crop) {
	const list = body.activity ?? []
	const seen = new Map()
	for (const p of list) seen.set(p.name, (seen.get(p.name) ?? 0) + 1)
	ctx = {
		who, base, at, crop,
		name: personName(body.person),
		slack: body.person.slack_id ?? '',
		// A reviewer sees no keys, so two projects of the same name are told apart by place.
		projects: list.map((p, i) => ({ ...p, i, id: p.key || (seen.get(p.name) > 1 ? `${p.name}#${i}` : p.name) })),
	}
	if (pview.who !== who) Object.assign(pview, { who, q: '' })
	if (!body.limited && !body.signed_in) return
	remember({ href: base, name: ctx.name, slack: ctx.slack })
}

// ---- Recently opened people, for Home and the palette

const RECENT = 'helios-review-recent'
function recent() {
	try {
		const list = JSON.parse(localStorage.getItem(RECENT) ?? '[]')
		return Array.isArray(list) ? list : []
	} catch {
		return []
	}
}
function remember(p) {
	try {
		localStorage.setItem(RECENT, JSON.stringify([p, ...recent().filter((x) => x.href !== p.href)].slice(0, 8)))
	} catch {}
}
const recentChips = () => {
	const list = recent()
	return list.length ? `<nav class="rv-recent" aria-label="Recently opened"><span>Recent</span>${list.map((p) => `<a href="${esc(p.href)}">${esc(p.name)}${p.slack ? ` <code>${esc(p.slack)}</code>` : ''}</a>`).join('')}</nav>` : ''
}

// ---- A person's projects: filter and order

const PSORTS = {
	engaged: ['Most time', (a, b) => b.f.engaged - a.f.engaged],
	flags: ['Most to check', (a, b) => b.f.flags - a.f.flags || b.f.engaged - a.f.engaged],
	recent: ['Latest work', (a, b) => b.f.last - a.f.last],
	lines: ['Most lines added', (a, b) => b.f.lines - a.f.lines],
	commits: ['Most commits', (a, b) => b.f.commits - a.f.commits],
	name: ['Name', (a, b) => a.p.name.localeCompare(b.p.name)],
}
if (!PSORTS[pview.by]) pview.by = 'engaged'
// facts are what a project is ordered by, over the crop if there is one.
function facts(p, c) {
	const q = c?.cropped ? cropBlocks(p, c) : p
	return {
		engaged: c?.cropped ? q.blocks.reduce((s, b) => s + b[B.engaged], 0) : p.engaged_seconds,
		last: q.blocks.at(-1)?.[B.end] ?? 0,
		lines: q.blocks.reduce((s, b) => s + b[B.added], 0),
		commits: q.commits?.length ?? 0,
		flags: checks(q.blocks).filter(([kind]) => kind !== 'ok').length,
		empty: Boolean(c?.cropped) && !q.blocks.length && !q.commits?.length,
	}
}
const matches = (p, words) => words.every((w) => `${p.name} ${p.key ?? ''}`.toLowerCase().includes(w))
// projectOrder is the person's projects with work in the crop, in the order
// chosen, and with filtered those the filter box matches.
function projectOrder(c, filtered = true) {
	if (!ctx) return []
	const words = pview.q.toLowerCase().split(/\s+/).filter(Boolean)
	const rows = ctx.projects.map((p) => ({ p, f: facts(p, c) })).filter(({ p, f }) => !f.empty && (!filtered || matches(p, words)))
	return rows.sort(PSORTS[pview.by][1]).map((r) => r.p)
}

// projectTools is the bar over a person's project cards.
const projectTools = (n) => `<div class="ptools">
	<label class="pfind">${SEARCH}<input id="pfind" type="search" autocomplete="off" spellcheck="false" placeholder="Filter ${plural(n, 'project')}" aria-label="Filter projects" value="${esc(pview.q)}"><kbd>/</kbd></label>
	<label class="psort">Order<select id="psort">${Object.entries(PSORTS).map(([by, [name]]) => `<option value="${by}"${by === pview.by ? ' selected' : ''}>${name}</option>`).join('')}</select></label>
	<span class="pcount" id="pcount" aria-live="polite"></span>
	<span class="ptools-end">
		<button class="btn small" type="button" data-tl="addshown" title="Add every project listed to the tally">Tally these</button>
		<button class="btn small" type="button" data-tl="open" title="Open the tally (T)">Tally <kbd>T</kbd></button>
	</span>
</div>`

// arrangeCards shows the cards the filter matches, in the order chosen.
function arrangeCards() {
	const box = view.querySelector('.pcards')
	if (!box || !ctx) return
	const order = projectOrder(open.crop)
	const cards = new Map([...box.children].map((el) => [el.dataset.i, el]))
	for (const el of cards.values()) el.hidden = true
	for (const p of order) {
		const el = cards.get(String(p.i))
		if (!el) continue
		el.hidden = false
		box.append(el)
	}
	const all = cards.size
	$('pcount').textContent = order.length < all ? `${num(order.length)} of ${num(all)}` : plural(all, 'project')
	let none = $('pnone')
	if (!order.length && !none) box.insertAdjacentHTML('afterend', '<p class="muted" id="pnone">No project matches. Press Escape to clear the filter.</p>')
	if (order.length) none?.remove()
}

view.addEventListener('input', (e) => {
	if (e.target.id !== 'pfind') return
	pview.q = e.target.value
	arrangeCards()
})
view.addEventListener('change', (e) => {
	if (e.target.id !== 'psort') return
	pview.by = e.target.value
	try {
		localStorage.setItem(PSORT, pview.by)
	} catch {}
	arrangeCards()
})
view.addEventListener('keydown', (e) => {
	if (e.target.id !== 'pfind') return
	const first = view.querySelector('.pcard-wrap:not([hidden]) a.pcard')
	if (e.key === 'Enter' && first) {
		e.preventDefault()
		first.click()
	}
	if (e.key === 'ArrowDown' && first) {
		e.preventDefault()
		first.focus()
	}
	if (e.key === 'Escape') {
		e.target.value = pview.q = ''
		arrangeCards()
	}
})

// projectNav is the way between projects on a project's page: the name opens
// the palette on their projects, and the arrows go to the one before and
// after in the order and filter of the person's page.
function projectNav(c) {
	const order = projectOrder(c)
	const list = order.some((p) => p.i === ctx.at) ? order : projectOrder(c, false)
	const k = list.findIndex((p) => p.i === ctx.at)
	const go = (p, label, key, dir) => p
		? `<a class="rv-icon" href="${ctx.base}/p/${p.i}${c.query}" title="${label}: ${esc(p.name)} (${key})" aria-label="${label}" data-nav="${dir}">${dir < 0 ? '‹' : '›'}</a>`
		: `<span class="rv-icon off" aria-hidden="true">${dir < 0 ? '‹' : '›'}</span>`
	return `<span class="pnav">${go(list[k - 1], 'Previous project', '[', -1)}<small>${k + 1} of ${list.length}</small>${go(list[k + 1], 'Next project', ']', 1)}</span>`
}

// ---- The tally: a total over projects, trimmed and cut, for this tab only

const TALLY = 'helios-review-tally'
let tallies = {}
try {
	tallies = JSON.parse(sessionStorage.getItem(TALLY) ?? '{}') ?? {}
} catch {}
// A tally: a window and cuts for every project, and its items, each a
// project with a window and cuts of its own. Times are ms; null is open.
const tally = () => (tallies[ctx.who] ??= { from: null, to: null, cuts: [], once: true, items: [] })
const saveTally = () => {
	try {
		sessionStorage.setItem(TALLY, JSON.stringify(tallies))
	} catch {}
}
const inTally = (id) => Boolean(ctx && tally().items.some((x) => x.id === id))

const pad = (n) => String(n).padStart(2, '0')
const toInput = (ms) => (ms == null ? '' : `${localDay(ms)}T${pad(new Date(ms).getHours())}:${pad(new Date(ms).getMinutes())}`)
const fromInput = (s) => (s ? new Date(s).getTime() : null)
const toMinute = (ms) => Math.round(ms / 60_000) * 60_000
const hours = (sec) => (sec / 3600).toFixed(2)
const RANGE = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' })
const rangeText = (a, b) => (a != null && b != null ? RANGE.formatRange(a, b) : a != null ? `from ${when(a)}` : b != null ? `until ${when(b)}` : '')
const whole = (c) => c[0] != null && c[1] != null && c[0] < c[1]

// kept is the stretches of time an item counts: its window within the
// tally's, less every cut of either. without leaves one cut out.
function kept(t, item, without) {
	const lo = Math.max(t.from ?? -Infinity, item.from ?? -Infinity), hi = Math.min(t.to ?? Infinity, item.to ?? Infinity)
	let out = lo < hi ? [[lo, hi]] : []
	for (const c of [...t.cuts, ...item.cuts]) {
		if (c === without || !whole(c)) continue
		const [a, b] = c
		out = out.flatMap(([x, y]) => (b <= x || a >= y ? [[x, y]] : [...(a > x ? [[x, a]] : []), ...(b < y ? [[b, y]] : [])]))
	}
	return out
}

// compute adds up a tally. A block is counted for the part of it kept, its
// engaged time spread evenly over its length. raw adds every project's time;
// once counts time on two projects (or computers) at once only once, as the
// most engaged of them at each moment.
function compute(t, without = null) {
	const rows = [], segs = []
	let raw = 0, points = 0
	for (const item of t.items) {
		const p = ctx.projects.find((x) => x.id === item.id)
		const window = kept(t, item, without)
		let engaged = 0, blocks = 0
		for (const b of p?.blocks ?? []) {
			const s = b[B.start], e = b[B.end], g = b[B.engaged]
			if (e <= s) {
				if (window.some(([x, y]) => s >= x && s < y)) (engaged += g), (points += g), blocks++
				continue
			}
			let touched = false
			for (const [x, y] of window) {
				const a = Math.max(s, x), z = Math.min(e, y)
				if (a >= z) continue
				touched = true
				engaged += (g * (z - a)) / (e - s)
				segs.push([a, z, g / (e - s)])
			}
			if (touched) blocks++
		}
		raw += engaged
		rows.push({ item, p, window, engaged, blocks })
	}
	const once = points + sweep(segs)
	return { rows, raw, once, total: t.once ? once : raw }
}

// sweep is the time under the most engaged of the stretches at each moment.
function sweep(segs) {
	const edges = segs.flatMap(([a, z], k) => [[a, k], [z, k]]).sort((x, y) => x[0] - y[0])
	const on = new Set()
	let total = 0, last = 0
	for (const [at, k] of edges) {
		if (on.size) {
			let most = 0
			for (const j of on) most = Math.max(most, segs[j][2])
			total += most * (at - last)
		}
		last = at
		if (on.has(k)) on.delete(k)
		else on.add(k)
	}
	return total
}

// toggleTally adds a project to the tally, or takes it out. Added from a
// cropped page, it counts the days of the crop.
function toggleTally(i, c = null) {
	const p = ctx?.projects[i]
	if (!p) return
	const t = tally()
	const at = t.items.findIndex((x) => x.id === p.id)
	if (at >= 0) {
		t.items.splice(at, 1)
		toast(`Took ${p.name} out of the tally`)
	} else {
		const days = c?.cropped
		t.items.push({ id: p.id, from: days && Number.isFinite(c.lo) ? c.lo : null, to: days && Number.isFinite(c.hi) ? c.hi : null, cuts: [] })
		toast(`Added ${p.name}${days ? ', on these days,' : ''} to the tally: ${dur(compute(t).total)} in all`)
	}
	saveTally()
	drawTally()
}

const PRESETS = [
	['7 days', () => [dayAt(localDay(Date.now()), -6), null]],
	['30 days', () => [dayAt(localDay(Date.now()), -29), null]],
	['This month', () => [new Date(new Date().getFullYear(), new Date().getMonth(), 1).getTime(), null]],
	['Last month', () => [new Date(new Date().getFullYear(), new Date().getMonth() - 1, 1).getTime(), new Date(new Date().getFullYear(), new Date().getMonth(), 1).getTime()]],
	['All time', () => [null, null]],
]
// pageCrop is the crop of the page open, which the window can take.
const pageCrop = () => (ctx?.at != null ? ctx.crop : open.crop)?.cropped ? (ctx?.at != null ? ctx.crop : open.crop) : null

const rangeFields = (k, o) => `<div class="tl-range">
	<label>From<input type="datetime-local" data-f="from" data-k="${k}" value="${toInput(o.from)}"></label>
	<label>To<input type="datetime-local" data-f="to" data-k="${k}" value="${toInput(o.to)}"></label>
</div>`
const cutList = (k, cuts) => `<ul class="tl-cuts">${cuts.map((c, j) => `<li>
	<input type="datetime-local" aria-label="Cut from" data-cut="${j}" data-end="0" data-k="${k}" value="${toInput(c[0])}">
	<input type="datetime-local" aria-label="Cut to" data-cut="${j}" data-end="1" data-k="${k}" value="${toInput(c[1])}">
	<button class="rv-icon" type="button" data-tl="delcut" data-k="${k}" data-j="${j}" aria-label="Remove this cut" title="Remove this cut">${X}</button>
	<small data-out="cut" data-k="${k}" data-j="${j}"></small>
</li>`).join('')}</ul>
<button class="btn small" type="button" data-tl="addcut" data-k="${k}">+ Cut a stretch</button>`

// drawTally draws the tally's panel from scratch. Changes to its times only
// refresh its numbers (refreshTally), so a field being typed in keeps its place.
function drawTally() {
	const box = $('tally')
	markTallied()
	if (!ctx) {
		box.innerHTML = `<div class="tl-head"><h2>Time tally</h2><button class="rv-icon" type="button" data-tl="close" aria-label="Close" title="Close (T)">${X}</button></div><p class="muted tl-pad">Open a person to add up their time.</p>`
		return refreshPill()
	}
	const t = tally()
	const left = ctx.projects.filter((p) => !inTally(p.id))
	const crop = pageCrop()
	box.innerHTML = `<div class="tl-head">
		<div><h2>Time tally</h2><p>${esc(ctx.name)}${ctx.slack ? ` <code>${esc(ctx.slack)}</code>` : ''}</p></div>
		<button class="rv-icon" type="button" data-tl="close" aria-label="Close" title="Close (T)">${X}</button>
	</div>
	<div class="tl-body">
		<div class="tl-total">
			<b data-out="total"></b><small data-out="sub"></small>
			<div class="tl-btns">
				<button class="btn small primary" type="button" data-tl="copy" title="Copy the total and each project's time">Copy summary</button>
				<button class="btn small" type="button" data-tl="hours" title="Copy the total in hours, such as 12.50">Copy hours</button>
				${t.items.length || t.cuts.length || t.from != null || t.to != null ? '<button class="btn small" type="button" data-tl="clear">Clear</button>' : ''}
			</div>
			<label class="check"><input type="checkbox" data-tl="once"${t.once ? ' checked' : ''}><span>Count overlapping time once <small data-out="overlap"></small></span></label>
		</div>
		<section>
			<h3>Projects <small data-out="count"></small></h3>
			<ol class="tl-items">${t.items.map((item, k) => itemHTML(item, k)).join('') || '<li class="muted tl-none">Add projects here, with the + on a project, or press A on a project\'s page.</li>'}</ol>
			${left.length ? `<div class="tl-add"><select data-tl="add" aria-label="Add a project"><option value="">Add a project…</option>${left.map((p) => `<option value="${p.i}">${esc(p.name)} · ${dur(p.engaged_seconds)}</option>`).join('')}</select>
				<button class="btn small" type="button" data-tl="addall">Add all</button></div>` : ''}
		</section>
		<section>
			<h3>Window <small>for every project</small></h3>
			${rangeFields('', t)}
			<div class="tl-chips">${PRESETS.map(([name], j) => `<button type="button" data-tl="preset" data-j="${j}">${name}</button>`).join('')}${crop ? `<button type="button" data-tl="crop" title="${esc(rangeText(crop.lo, crop.hi))}">Page's days</button>` : ''}</div>
		</section>
		<section>
			<h3>Cuts <small>taken out of every project</small></h3>
			${cutList('', t.cuts)}
		</section>
		<p class="fine muted">Kept on this tab only, never saved. Time comes from work blocks: a block cut partway counts the part kept, in proportion. Drag across a project's strip, or its chart in cut mode (C), to cut that stretch; Shift-drag to keep only it.</p>
	</div>`
	refreshTally()
}

const itemHTML = (item, k) => {
	const p = ctx.projects.find((x) => x.id === item.id)
	const own = item.from != null || item.to != null || item.cuts.length
	return `<li class="tl-item">
		<div class="tl-row">
			${p ? `<a href="${ctx.base}/p/${p.i}">${esc(p.name)}</a>` : `<span>${esc(item.id)}</span>`}
			<b data-out="item" data-k="${k}"></b>
			<button class="rv-icon" type="button" data-tl="remove" data-k="${k}" aria-label="Take ${esc(p?.name ?? item.id)} out" title="Take out of the tally">${X}</button>
		</div>
		<div data-out="strip" data-k="${k}"></div>
		<details data-k="${k}"${item.open ? ' open' : ''}><summary data-out="itemsub" data-k="${k}">${own ? 'Trimmed' : 'Trim or cut'}</summary>
			${rangeFields(k, item)}
			${cutList(k, item.cuts)}
		</details>
	</li>`
}

// strip draws an item's blocks across the time it can count, the parts it
// counts lit. Dragging across it cuts or keeps a stretch.
function strip(row, t, k) {
	const blocks = row.p?.blocks ?? []
	if (!blocks.length) return '<p class="tl-note">No work blocks.</p>'
	const first = blocks[0][B.start], last = Math.max(...blocks.map((b) => b[B.end]))
	const lo = Math.max(first, t.from ?? -Infinity), hi = Math.min(last, t.to ?? Infinity)
	if (!(lo < hi)) return '<p class="tl-note">No work in the window.</p>'
	const W = 1000, x = (ms) => (((ms - lo) / (hi - lo)) * W).toFixed(1)
	const keep = row.window.map(([a, b]) => [Math.max(a, lo), Math.min(b, hi)]).filter(([a, b]) => a < b)
	const lit = (s, e) => keep.some(([a, b]) => s < b && e > a) || keep.some(([a, b]) => s === e && s >= a && s < b)
	const bars = blocks.filter((b) => b[B.end] > lo && b[B.start] < hi).map((b) => {
		const s = Math.max(b[B.start], lo), e = Math.min(b[B.end], hi)
		return `<rect class="${lit(b[B.start], b[B.end]) ? 'on' : ''}" x="${x(s)}" y="7" width="${Math.max(2, x(e) - x(s))}" height="14"><title>${esc(rangeText(b[B.start], b[B.end]))}: ${dur(b[B.engaged])} engaged</title></rect>`
	}).join('')
	return `<svg class="tl-strip" viewBox="0 0 ${W} 28" preserveAspectRatio="none" data-k="${k}" data-lo="${lo}" data-hi="${hi}" role="img" aria-label="Work blocks; drag to cut">
		${keep.map(([a, b]) => `<rect class="keep" x="${x(a)}" y="0" width="${x(b) - x(a)}" height="28"/>`).join('')}${bars}<rect class="sel" y="0" height="28" width="0" x="0"/>
	</svg><div class="tl-ends"><span>${esc(when(lo))}</span><span>${esc(when(hi))}</span></div>`
}

// refreshTally writes the tally's numbers and strips, leaving its fields be.
function refreshTally() {
	refreshPill()
	shadeChart()
	const box = $('tally')
	if (!ctx || !box.querySelector('[data-out="total"]')) return
	const t = tally(), r = compute(t)
	const out = (name, k = null, j = null) => box.querySelector(`[data-out="${name}"]${k == null ? '' : `[data-k="${k}"]`}${j == null ? '' : `[data-j="${j}"]`}`)
	out('total').textContent = dur(r.total)
	out('sub').textContent = t.items.length ? `${hours(r.total)} hours · ${plural(t.items.length, 'project')} · ${plural(r.rows.reduce((n, x) => n + x.blocks, 0), 'block')}` : 'Nothing added yet'
	out('count').textContent = t.items.length ? num(t.items.length) : ''
	out('overlap').textContent = r.raw - r.once >= 60 ? `(${dur(r.raw - r.once)} overlaps)` : ''
	r.rows.forEach((row, k) => {
		out('item', k).textContent = row.p ? dur(row.engaged) : 'not found'
		out('strip', k).innerHTML = strip(row, t, k)
		const notes = [rangeText(row.item.from, row.item.to), row.item.cuts.filter(whole).length && plural(row.item.cuts.filter(whole).length, 'cut')].filter(Boolean)
		out('itemsub', k).textContent = `${plural(row.blocks, 'block')}${notes.length ? ` · ${notes.join(' · ')}` : ' · Trim or cut'}`
	})
	const effect = (k, list) => list.forEach((c, j) => {
		const el = out('cut', k, j)
		if (el) el.textContent = whole(c) ? `takes out ${dur(compute(t, c).total - r.total)}` : 'Set both ends'
	})
	effect('', t.cuts)
	t.items.forEach((item, k) => effect(k, item.cuts))
}

// summary is the tally as text to paste, such as into Slack.
function tallyText() {
	const t = tally(), r = compute(t)
	const lines = [`${ctx.name}${ctx.slack ? ` (${ctx.slack})` : ''}: ${dur(r.total)} (${hours(r.total)} hours)`]
	for (const row of r.rows) {
		const cuts = row.item.cuts.filter(whole)
		const notes = [rangeText(row.item.from, row.item.to), ...cuts.map((c) => `less ${rangeText(...c)}`)].filter(Boolean)
		lines.push(`- ${row.p?.name ?? row.item.id}: ${dur(row.engaged)}${notes.length ? ` (${notes.join('; ')})` : ''}`)
	}
	if (t.from != null || t.to != null) lines.push(`Window: ${rangeText(t.from, t.to)}`)
	const cuts = t.cuts.filter(whole)
	if (cuts.length) lines.push(`Cut from every project: ${cuts.map((c) => rangeText(...c)).join('; ')}`)
	if (t.once && r.raw - r.once >= 60) lines.push(`Time on two projects or computers at once counted once (${dur(r.raw - r.once)} less).`)
	return lines.join('\n')
}

function refreshPill() {
	const pill = $('tally-pill')
	const t = ctx && tallies[ctx.who]
	const n = t?.items.length ?? 0
	pill.hidden = !n || root.dataset.tally === 'open'
	if (n) pill.innerHTML = `<span>Tally</span><b>${dur(compute(t).total)}</b><small>${plural(n, 'project')}</small>`
}

// markTallied marks the buttons that add a project as in the tally or not.
function markTallied() {
	for (const btn of document.querySelectorAll('[data-tally-toggle]')) {
		const p = ctx?.projects[Number(btn.dataset.tallyToggle)]
		const on = Boolean(p && inTally(p.id))
		btn.setAttribute('aria-pressed', String(on))
		if (btn.classList.contains('pcard-add')) {
			btn.textContent = on ? '✓' : '+'
			btn.title = on ? 'In the tally. Click to take it out.' : 'Add to the tally'
		} else btn.innerHTML = `${on ? 'In the tally ✓' : ctx?.crop?.cropped ? 'Add these days to tally' : 'Add to tally'} <kbd>A</kbd>`
	}
}

function showTally(on = root.dataset.tally !== 'open') {
	delete root.dataset.menu
	if (on) {
		root.dataset.tally = 'open'
		drawTally()
		$('tally').hidden = false
	} else {
		delete root.dataset.tally
		$('tally').hidden = true
	}
	refreshPill()
}

// target is what a field of the tally changes: the tally (k empty) or one item.
const target = (k) => (k === '' || k == null ? tally() : tally().items[Number(k)])

document.addEventListener('click', (e) => {
	const toggle = e.target.closest('[data-tally-toggle]')
	if (toggle) {
		e.preventDefault()
		const c = ctx?.at != null ? ctx.crop : open.crop
		return toggleTally(Number(toggle.dataset.tallyToggle), c)
	}
	const btn = e.target.closest('[data-tl]')
	if (!btn || btn.tagName === 'SELECT' || btn.type === 'checkbox') return
	const { tl, k, j } = btn.dataset
	if (tl === 'open') return showTally(true)
	if (tl === 'close') return showTally(false)
	if (!ctx) return
	const t = tally()
	if (tl === 'copy') return copyText(tallyText(), 'Copied the summary')
	if (tl === 'hours') return copyText(hours(compute(t).total), 'Copied the hours')
	if (tl === 'clear') {
		if (!confirm('Clear the tally for this person?')) return
		tallies[ctx.who] = undefined
	}
	if (tl === 'addshown' || tl === 'addall') {
		const list = tl === 'addall' ? ctx.projects : projectOrder(open.crop)
		for (const p of list) if (!inTally(p.id)) t.items.push({ id: p.id, from: null, to: null, cuts: [] })
		toast(`${plural(t.items.length, 'project')} in the tally: ${dur(compute(t).total)}`)
		if (tl === 'addshown') showTally(true)
	}
	if (tl === 'remove') t.items.splice(Number(k), 1)
	if (tl === 'addcut') {
		target(k).cuts.push([null, null])
		if (k !== '') target(k).open = true
	}
	if (tl === 'delcut') target(k).cuts.splice(Number(j), 1)
	if (tl === 'preset') [t.from, t.to] = PRESETS[Number(j)][1]()
	if (tl === 'crop') {
		const c = pageCrop()
		;[t.from, t.to] = [Number.isFinite(c.lo) ? c.lo : null, Number.isFinite(c.hi) ? c.hi : null]
	}
	saveTally()
	drawTally()
	if (tl === 'addcut') $('tally').querySelector(`input[data-cut="${target(k).cuts.length - 1}"][data-k="${k}"]`)?.focus()
})

document.addEventListener('change', (e) => {
	const el = e.target
	if (!ctx || !el.closest?.('#tally')) return
	const t = tally(), d = el.dataset
	if (d.tl === 'once') t.once = el.checked
	if (d.tl === 'add' && el.value) {
		toggleTally(Number(el.value))
		return
	}
	if (d.f) target(d.k)[d.f] = fromInput(el.value)
	if (d.cut) target(d.k).cuts[Number(d.cut)][Number(d.end)] = fromInput(el.value)
	saveTally()
	refreshTally()
})
// Whether an item's trims are open, so drawing it again keeps them so.
document.addEventListener('toggle', (e) => {
	const d = e.target.closest?.('#tally details[data-k]')
	if (!d || !ctx) return
	const item = tally().items[Number(d.dataset.k)]
	if (item) item.open = d.open
}, true)

// Dragging across a project's strip cuts that stretch out of it, or with
// Shift, keeps only it.
document.addEventListener('pointerdown', (e) => {
	const svg = e.target.closest?.('svg.tl-strip')
	if (!svg || e.button !== 0) return
	e.preventDefault()
	svg.setPointerCapture(e.pointerId)
	const r = svg.getBoundingClientRect(), lo = Number(svg.dataset.lo), hi = Number(svg.dataset.hi)
	const frac = (cx) => Math.min(1, Math.max(0, (cx - r.left) / r.width))
	const sel = svg.querySelector('.sel'), x0 = frac(e.clientX)
	svg.classList.toggle('keeping', e.shiftKey)
	const move = (ev) => {
		const a = Math.min(x0, frac(ev.clientX)), b = Math.max(x0, frac(ev.clientX))
		sel.setAttribute('x', String(a * 1000))
		sel.setAttribute('width', String((b - a) * 1000))
		svg.classList.toggle('keeping', ev.shiftKey)
	}
	svg.addEventListener('pointermove', move)
	svg.addEventListener('pointerup', (ev) => {
		svg.removeEventListener('pointermove', move)
		const a = Math.min(x0, frac(ev.clientX)), b = Math.max(x0, frac(ev.clientX))
		if ((b - a) * r.width < 4) return sel.setAttribute('width', '0')
		const span = [toMinute(lo + a * (hi - lo)), toMinute(lo + b * (hi - lo))]
		const item = tally().items[Number(svg.dataset.k)]
		if (ev.shiftKey) [item.from, item.to] = span
		else item.cuts.push(span)
		item.open = true
		saveTally()
		drawTally()
		toast(`${ev.shiftKey ? 'Kept only' : 'Cut'} ${rangeText(...span)}`)
	}, { once: true })
})

// ---- Small things: copying, and a note that something happened

function copyText(text, done) {
	navigator.clipboard.writeText(text).then(() => toast(done), () => toast('Couldn’t copy. Your browser blocked it.'))
}
let toastTimer = 0
function toast(text) {
	const el = $('toast')
	el.textContent = text
	el.classList.add('on')
	clearTimeout(toastTimer)
	toastTimer = setTimeout(() => el.classList.remove('on'), 2600)
}
// Anything marked data-copy copies its value when clicked, such as a Slack ID.
document.addEventListener('click', (e) => {
	const el = e.target.closest('[data-copy]')
	if (el) copyText(el.dataset.copy, `Copied ${el.dataset.copy}`)
})

// ---- The command palette

const palette = $('palette')
let entries = [], picked = 0

async function openPalette(q = '') {
	if (palette.open) return
	palette.querySelector('input').value = q
	palette.showModal()
	drawPalette()
	// Those who have the list of people search it too; it loads once.
	if (me.level < 2 && !everyone.length) {
		try {
			everyone = (await api('/people')).people
			drawPalette()
		} catch {}
	}
}

// commands are what the palette can do besides opening a person or project.
function commands() {
	const go = (label, href, min = 2) => (me.level <= min ? [{ group: 'Go to', label, href }] : [])
	const list = [...go('Home', '#/'), ...go('People', '#/people', 1), ...go('Reviewers', '#/team', 1), ...go('Bans', '#/bans', 1), ...go('API keys', '#/keys')]
	if (ctx?.at != null) list.unshift({ group: 'Actions', label: `Back to ${ctx.name}`, key: 'U', href: ctx.base + (ctx.crop?.query ?? '') }, { group: 'Actions', label: `${inTally(ctx.projects[ctx.at]?.id) ? 'Take this project out of' : 'Add this project to'} the tally`, key: 'A', run: () => toggleTally(ctx.at, ctx.crop) })
	if (ctx) {
		const n = tally().items.length
		list.push({ group: 'Actions', label: root.dataset.tally === 'open' ? 'Close the tally' : 'Open the tally', key: 'T', run: () => showTally() })
		list.push({ group: 'Actions', label: `Add all ${ctx.name}'s projects to the tally`, run: () => { for (const p of ctx.projects) if (!inTally(p.id)) tally().items.push({ id: p.id, from: null, to: null, cuts: [] }); saveTally(); showTally(true) } })
		if (n) list.push({ group: 'Actions', label: 'Copy the tally summary', run: () => copyText(tallyText(), 'Copied the summary') })
		if (ctx.slack) list.push({ group: 'Actions', label: `Copy Slack ID ${ctx.slack}`, run: () => copyText(ctx.slack, `Copied ${ctx.slack}`) })
	}
	list.push({ group: 'Actions', label: 'Switch between light and dark', run: () => document.querySelector('[data-theme-toggle]').click() })
	list.push({ group: 'Actions', label: 'Keyboard shortcuts', key: '?', run: () => $('keys-help').showModal() })
	return list
}

function drawPalette() {
	const q = palette.querySelector('input').value
	const words = q.toLowerCase().split(/\s+/).filter(Boolean)
	const has = (text) => words.every((w) => text.toLowerCase().includes(w))
	const c = ctx?.at != null ? ctx.crop : open.crop
	const projects = ctx ? projectOrder(c?.cropped ? c : null, false).map((p) => ({
		group: `${ctx.name}'s projects`, label: p.name, sub: p.key && p.key !== p.name ? p.key : '', hint: dur(p.engaged_seconds),
		tallied: inTally(p.id), href: `${ctx.base}/p/${p.i}${c?.query ?? ''}`, alt: () => toggleTally(p.i, c),
	})) : []
	const people = words.length && me.level < 2
		? everyone.filter((p) => has(`${p.name} ${p.slack_id}`)).slice(0, 8).map((p) => ({ group: 'People', label: personName(p), sub: p.slack_id, hint: dur(p.engaged_seconds), href: `#/person/id:${p.id}` }))
		: recent().filter((p) => p.href !== ctx?.base).map((p) => ({ group: 'Recent people', label: p.name, sub: p.slack, href: p.href }))
	const id = asSlackID(q)
	const lookup = SLACK_ID.test(id) ? [{ group: 'Look up', label: `Look up Slack ID ${id}`, href: '#/person/' + encodeURIComponent(id) }] : []
	entries = [...lookup, ...projects, ...people, ...commands()].filter((x) => x.group === 'People' || x.group === 'Look up' || has(`${x.label} ${x.sub ?? ''}`))
	picked = 0
	const list = palette.querySelector('.pal-list')
	let group = ''
	list.innerHTML = entries.map((x, k) => {
		const top = x.group !== group ? `<li class="pal-group" role="presentation">${esc((group = x.group))}</li>` : ''
		return `${top}<li role="option" id="pal-${k}" data-k="${k}" aria-selected="${k === picked}">
			<span class="pal-label">${x.tallied ? '<i class="pal-dot" title="In the tally"></i>' : ''}${esc(x.label)}${x.sub ? ` <code>${esc(x.sub)}</code>` : ''}</span>
			${x.hint ? `<small>${esc(x.hint)}</small>` : ''}${x.key ? `<kbd>${x.key}</kbd>` : ''}
		</li>`
	}).join('') || `<li class="pal-none">Nothing matches${me.level === 2 ? '. To look someone up, type their Slack ID.' : '.'}</li>`
	palette.querySelector('.pal-foot').innerHTML = `<span><kbd>↑</kbd><kbd>↓</kbd> move</span><span><kbd>↵</kbd> open</span>${projects.length ? '<span><kbd>⇧</kbd><kbd>↵</kbd> add or take out of the tally</span>' : ''}<span><kbd>esc</kbd> close</span>`
}

function pick(k) {
	picked = (k + entries.length) % entries.length
	for (const el of palette.querySelectorAll('[role="option"]')) el.setAttribute('aria-selected', String(Number(el.dataset.k) === picked))
	palette.querySelector(`#pal-${picked}`)?.scrollIntoView({ block: 'nearest' })
}

function runEntry(x, alt) {
	if (!x) return
	if (alt && x.alt) {
		x.alt()
		return drawPalette()
	}
	palette.close()
	if (x.run) x.run()
	else location.hash = x.href
}

palette.addEventListener('input', drawPalette)
palette.addEventListener('keydown', (e) => {
	if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
		e.preventDefault()
		if (entries.length) pick(picked + (e.key === 'ArrowDown' ? 1 : -1))
	}
	if (e.key === 'Enter') {
		e.preventDefault()
		runEntry(entries[picked], e.shiftKey)
	}
})
palette.addEventListener('click', (e) => {
	const li = e.target.closest('[role="option"]')
	if (li) return runEntry(entries[Number(li.dataset.k)], e.shiftKey)
	if (e.target === palette) palette.close()
})
palette.addEventListener('pointermove', (e) => {
	const li = e.target.closest('[role="option"]')
	if (li && Number(li.dataset.k) !== picked) pick(Number(li.dataset.k))
})
$('keys-help').addEventListener('click', (e) => e.target === e.currentTarget && e.currentTarget.close())
document.addEventListener('click', (e) => e.target.closest('[data-keys-help]') && $('keys-help').showModal())

// ---- One-key shortcuts, anywhere but in a field

document.addEventListener('keydown', (e) => {
	if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return
	if (e.target.closest?.('input, textarea, select, [contenteditable]') || document.querySelector('dialog[open]')) return
	const page = document.body.dataset.page
	const onProject = page === 'person' && ctx?.at != null
	const key = e.key
	if (key === 'Escape' && cutting) return setCutting(false)
	if (key === 'Escape' && root.dataset.tally === 'open') return showTally(false)
	if (key === '?') $('keys-help').showModal()
	else if (key === '/') {
		if ($('pfind')) $('pfind').focus()
		else if ($('find')) $('find').focus()
		else openPalette()
	} else if (key === 't' || key === 'T') showTally()
	else if ((key === 'c' || key === 'C') && onProject) setCutting(!cutting)
	else if ((key === 'a' || key === 'A') && onProject) toggleTally(ctx.at, ctx.crop)
	else if ((key === 'u' || key === 'U') && onProject) location.hash = ctx.base + (ctx.crop?.query ?? '')
	else if ((key === '[' || key === ']') && onProject) view.querySelector(`[data-nav="${key === '[' ? -1 : 1}"]`)?.click()
	else return
	e.preventDefault()
})

$('tally-pill').addEventListener('click', () => showTally(true))

// ---- Cutting on a project's chart
//
// In cut mode, dragging across the project's chart cuts that stretch out of
// the project's place in the tally (adding it if need be), so the cut is made
// while looking at the series it is about. Shift-drag keeps only the stretch.
// The chart shades what the tally leaves out of the project: its cuts, hatched,
// each with what it takes out and a button to undo it, and time outside its
// window, dimmed. Out of cut mode the chart pans as before.

let cutting = false
const SCISSORS = '<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><circle cx="4" cy="4.5" r="2"/><circle cx="4" cy="11.5" r="2"/><path d="M5.7 5.6 14 12M5.7 10.4 14 4"/></svg>'
const cutButton = () => ctx?.at != null ? `<button class="btn small pcut-btn" type="button" data-chart-cut aria-pressed="${cutting}" title="${cutting ? 'Stop cutting (C or Esc)' : 'Drag across the chart to cut that stretch from the tally (C)'}">${SCISSORS}<span>${cutting ? 'Cutting: drag the chart' : 'Cut on chart'}</span><kbd>C</kbd></button>` : ''

// The chart's clock is the reviewer's local time as UTC, its points one step
// apart. A moment's place is its step, less half, since a bar sits on its step.
// The chart maps only whole steps to and from the screen, so a moment between
// two is placed on the line through steps 0 and 1.
const msToLogical = (ms) => (localSec(ms) - drawn.s.times[0]) / drawn.s.step - 0.5
function scale() {
	const ts = drawn.chart.timeScale(), a = ts.logicalToCoordinate(0), b = ts.logicalToCoordinate(1)
	return { at: (l) => a + l * (b - a), of: (x) => (x - a) / (b - a) }
}
const msToX = (ms) => scale().at(msToLogical(ms))
function xToMs(x) {
	const sec = drawn.s.times[0] + (scale().of(x) + 0.5) * drawn.s.step
	return (sec + new Date(sec * 1000).getTimezoneOffset() * 60) * 1000
}

// chartCuts readies a newly drawn chart: the layer for the shading, and the mode.
function chartCuts() {
	const el = $('pchart')
	if (!el || !drawn || ctx?.at == null) return
	el.querySelector('.pcut-layer')?.remove()
	el.insertAdjacentHTML('beforeend', '<div class="pcut-layer"></div>')
	const later = () => requestAnimationFrame(() => requestAnimationFrame(shadeChart))
	drawn.chart.timeScale().subscribeVisibleLogicalRangeChange(later)
	drawn.chart.timeScale().subscribeSizeChange(later)
	applyCutMode()
	later()
}

function applyCutMode() {
	$('pchart')?.classList.toggle('cutting', cutting)
	drawn?.chart.applyOptions({ handleScroll: { pressedMouseMove: !cutting, horzTouchDrag: !cutting, vertTouchDrag: !cutting } })
}

function setCutting(on) {
	cutting = on
	const btn = view.querySelector('[data-chart-cut]')
	if (btn) btn.outerHTML = cutButton()
	applyCutMode()
	shadeChart()
	if (on) toast('Drag across the chart to cut a stretch. Shift-drag keeps only it. Esc stops.')
}

// shadeChart draws over the chart what the tally leaves out of this project.
function shadeChart() {
	const layer = $('pchart')?.querySelector('.pcut-layer')
	if (!layer || !drawn?.s.times.length || ctx?.at == null) return
	const ts = drawn.chart.timeScale(), W = ts.width()
	layer.style.width = `${W}px`
	layer.style.bottom = `${ts.height()}px`
	const p = ctx.projects[ctx.at]
	const t = tally(), k = t.items.findIndex((x) => x.id === p?.id)
	if (k < 0) {
		layer.innerHTML = cutting ? '<p class="pcut-hint">Drag across the chart to cut a stretch. The project joins the tally.</p>' : ''
		return
	}
	const item = t.items[k]
	const raw = msToX
	const x = (ms) => Math.min(W, Math.max(0, raw(ms)))
	// An end on screen gets a handle to drag it by; one off screen keeps where it is.
	const shown = (ms) => ms != null && Number.isFinite(ms) && raw(ms) >= 0 && raw(ms) <= W
	const edge = (side, data) => `<i class="pcut-edge ${side}" ${data} title="Drag to move this end"></i>`
	const band = (a, b, cls, inner = '', ends = ['', '']) => {
		const l = a == null || a === -Infinity ? 0 : x(a), r = b == null || b === Infinity ? W : x(b)
		return r - l >= 1 ? `<div class="${cls}" style="left:${l}px;width:${r - l}px">${inner}${shown(a) && ends[0] ? edge('l', ends[0]) : ''}${shown(b) && ends[1] ? edge('r', ends[1]) : ''}</div>` : ''
	}
	// Which window an edge of the dimmed time moves: the narrower of the tally's and the project's.
	const owner = (f) => ((f === 'from' ? (item.from ?? -Infinity) >= (t.from ?? -Infinity) : (item.to ?? Infinity) <= (t.to ?? Infinity)) && item[f] != null ? k : '')
	const lo = Math.max(t.from ?? -Infinity, item.from ?? -Infinity), hi = Math.min(t.to ?? Infinity, item.to ?? Infinity)
	const base = compute(t).rows[k].engaged
	const ends = (kk, j) => [0, 1].map((end) => `data-k="${kk}" data-j="${j}" data-end="${end}"`)
	const cut = (c, kk, j) => whole(c) ? band(c[0], c[1], 'pcut-band', `<span>−${dur(base === undefined ? 0 : Math.max(0, compute(t, c).rows[k].engaged - base))}${kk === '' ? ' · every project' : ''}</span><button type="button" data-tl="delcut" data-k="${kk}" data-j="${j}" title="Undo this cut: ${esc(rangeText(...c))}" aria-label="Undo this cut">${X}</button>`, ends(kk, j)) : ''
	layer.innerHTML = (lo > -Infinity ? band(-Infinity, lo, 'pcut-out', '', ['', `data-k="${owner('from')}" data-f="from"`]) : '') +
		(hi < Infinity ? band(hi, Infinity, 'pcut-out', '', [`data-k="${owner('to')}" data-f="to"`, '']) : '') +
		t.cuts.map((c, j) => cut(c, '', j)).join('') + item.cuts.map((c, j) => cut(c, k, j)).join('') +
		(cutting ? `<p class="pcut-hint">In the tally: ${dur(base)}. Drag to cut, Shift-drag to keep only.</p>` : '')
}

document.addEventListener('click', (e) => {
	if (e.target.closest('[data-chart-cut]')) setCutting(!cutting)
})

document.addEventListener('pointerdown', (e) => {
	const el = e.target.closest?.('#pchart')
	if (!cutting || !el || !drawn?.s.times.length || e.button !== 0 || e.target.closest('button, select, label, .pcut-edge')) return
	const r = el.getBoundingClientRect(), W = drawn.chart.timeScale().width(), H = r.height - drawn.chart.timeScale().height()
	const x0 = e.clientX - r.left
	if (x0 > W || e.clientY - r.top > H) return
	e.preventDefault()
	const layer = el.querySelector('.pcut-layer')
	layer.insertAdjacentHTML('beforeend', '<div class="pcut-sel"><span></span></div>')
	const sel = layer.lastElementChild
	const at = (cx) => Math.min(W, Math.max(0, cx - r.left))
	const span = (x) => [toMinute(xToMs(Math.min(x0, x))), toMinute(xToMs(Math.max(x0, x)))]
	const move = (ev) => {
		const x1 = at(ev.clientX), [a, b] = span(x1)
		sel.style.left = `${Math.min(x0, x1)}px`
		sel.style.width = `${Math.abs(x1 - x0)}px`
		sel.classList.toggle('keeping', ev.shiftKey)
		sel.firstChild.textContent = `${ev.shiftKey ? 'Keep only' : 'Cut'} ${rangeText(a, b)}`
	}
	const up = (ev) => {
		removeEventListener('pointermove', move)
		removeEventListener('pointerup', up)
		sel.remove()
		const x1 = at(ev.clientX)
		if (!cutting || Math.abs(x1 - x0) < 4) return
		const [a, b] = span(x1)
		const p = ctx.projects[ctx.at], t = tally()
		let item = t.items.find((x) => x.id === p.id)
		if (!item) t.items.push((item = { id: p.id, from: null, to: null, cuts: [] }))
		if (ev.shiftKey) [item.from, item.to] = [a, b]
		else item.cuts.push([a, b])
		item.open = true
		saveTally()
		drawTally()
		toast(`${ev.shiftKey ? 'Kept only' : 'Cut'} ${rangeText(a, b)}. Tally: ${dur(compute(t).total)}`)
	}
	addEventListener('pointermove', move)
	addEventListener('pointerup', up)
})

// Dragging a cut's edge, or the edge of the dimmed time outside the window,
// moves that end. A cut dragged past its other end turns around.
document.addEventListener('pointerdown', (e) => {
	const handle = e.target.closest?.('.pcut-edge')
	if (!handle || e.button !== 0 || !drawn || !ctx) return
	e.preventDefault()
	const el = $('pchart'), layer = el.querySelector('.pcut-layer'), band = handle.parentElement
	const r = el.getBoundingClientRect(), W = drawn.chart.timeScale().width()
	const d = handle.dataset, obj = target(d.k)
	const left = handle.classList.contains('l')
	const L = band.offsetLeft, R = L + band.offsetWidth
	const at = (cx) => Math.min(W, Math.max(0, cx - r.left))
	band.classList.add('moving')
	layer.insertAdjacentHTML('beforeend', '<div class="pcut-tip"></div>')
	const tip = layer.lastElementChild
	const move = (ev) => {
		const x = at(ev.clientX), [a, b] = left ? [Math.min(x, R), Math.max(x, R)] : [Math.min(L, x), Math.max(L, x)]
		band.style.left = `${a}px`
		band.style.width = `${b - a}px`
		tip.style.left = `${x}px`
		tip.textContent = when(toMinute(xToMs(x)))
	}
	const up = (ev) => {
		removeEventListener('pointermove', move)
		removeEventListener('pointerup', up)
		const ms = toMinute(xToMs(at(ev.clientX)))
		if (d.j != null) {
			const c = obj.cuts[Number(d.j)]
			c[Number(d.end)] = ms
			if (c[0] > c[1]) c.reverse()
		} else obj[d.f] = ms
		saveTally()
		drawTally()
		toast(d.j != null ? `Cut now ${rangeText(...obj.cuts[Number(d.j)])}. Tally: ${dur(compute(tally()).total)}` : `Window ${d.f === 'from' ? 'starts' : 'ends'} ${when(ms)}. Tally: ${dur(compute(tally()).total)}`)
	}
	move(e)
	addEventListener('pointermove', move)
	addEventListener('pointerup', up)
})
