// The dashboard shows a person's time. On the hosted site it is the
// signed-in visitor's synced stats; from `helios dashboard`, this
// computer's. The server adds up every number (/api/dashboard, through
// reports.js), and this page lays them out. The page shows at once, and the
// numbers fill in as they arrive, with a small note while they are fetched.
const DAY = 86400000
const hosted = 'hosted' in document.documentElement.dataset
const params = new URLSearchParams(location.search)
// Set when a neoadmin or superadmin opens someone else's stats from the review app.
const viewing = hosted ? params.get('user') : null
let data = null // the server's latest answer
// The range, the project, and the day or week picked come from the address
// (?days=7&project=…&day=…), and are kept in it, so a view can be linked,
// reloaded, and bookmarked.
let days = rangeFrom(params)
let live = false // whether `helios dashboard` has answered

// What the visitor has picked. Clicking a day on the heatmap or a bar picks
// that day (a week, on the yearly chart) and shows its work blocks below.
// Clicking a project picks it, and then every number and chart follows it.
// Clicking either again clears it.
let heatScrolled = false
let pick = null // { date: 'YYYY-MM-DD', span: 1 or 7, label }
let only = params.get('project') || null // a project key

const fmtDay = new Intl.DateTimeFormat(LANG, { weekday: 'short', month: 'short', day: 'numeric' })
const fmtShort = new Intl.DateTimeFormat(LANG, { month: 'short', day: 'numeric' })
const hm = new Intl.DateTimeFormat(LANG, { hour: '2-digit', minute: '2-digit' })
const hourName = (h) => new Date(2000, 0, 1, h % 24).toLocaleTimeString(LANG, { hour: 'numeric' })

// A day or week picked is kept in the address too, as ?day= or ?week=.
const pickLabel = (date, span) => (span === 7 ? t('dash.weekOf', { date: fmtShort.format(localDay(date)) }) : fmtDate.format(localDay(date)))
for (const [name, span] of [['day', 1], ['week', 7]]) {
	const date = params.get(name)
	if (/^\d{4}-\d{2}-\d{2}$/.test(date || '')) pick = { date, span, label: pickLabel(date, span) }
}

const X = '<svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>'

function render() {
	const s = data
	if (!s) return
	$('s-total').textContent = dur(s.engaged_seconds)
	$('s-total-hint').textContent = t('dash.activeSummary', { days: tn('common.activeDay', s.active_days), avg: dur(s.active_days ? s.engaged_seconds / s.active_days : 0) })
	// With a past day or week picked, these two are about its last day.
	const last = pick && s.pick ? addDays(localDay(s.pick.date), s.pick.span - 1) : null
	const past = last && last < localDay(s.today) ? fmtDay.format(last) : ''
	$('s-today-label').textContent = past || t('dash.stat.today')
	$('s-today').textContent = dur(s.today_seconds)
	$('s-today-hint').textContent = past ? (s.today_seconds ? '' : t('dash.nothingThatDay')) : s.today_seconds ? t('dash.keepGoing') : t('dash.nothingToday')
	$('s-streak').textContent = tn('common.day', s.streak)
	$('s-streak-hint').textContent = past ? t('dash.streakTo', { date: past }) : t('common.streakHint')
	$('s-top').textContent = s.top?.name || '-'
	$('s-top').title = s.top?.name || '' // in full, where the card cuts a long name short
	$('s-top-hint').textContent = s.top ? dur(s.top.engaged_seconds) : ''
	$('s-prompts').textContent = count(s.prompts)
	$('s-tokens').textContent = count(s.tokens_in + s.tokens_out)
	$('s-tokens-hint').textContent = t('dash.tokenHint', { read: count(s.tokens_in), written: count(s.tokens_out), cached: count(s.tokens_cached) })

	renderFilters()
	renderGoals()
	renderRecap()
	renderDay()
	renderHeatmap()
	renderBars()

	const maxHour = Math.max(...s.hours.map((h) => h.engaged_seconds))
	$('hours-peak').textContent = maxHour > 0 ? t('dash.busiest', { hour: hourName(s.hours.findIndex((h) => h.engaged_seconds === maxHour)) }) : ''
	$('hours').innerHTML = s.hours.map((h, i) =>
		`<div class="col"${tipAttrs(t('dash.hourRange', { from: hourName(i), to: hourName(i + 1) }), h.engaged_seconds ? t('dash.hourTip', { time: dur(h.engaged_seconds), pct: h.share + '%' }) : t('common.noActivity'))}><i style="height:${maxHour ? (h.engaged_seconds / maxHour) * 100 : 0}%"></i></div>`).join('')

	const maxTool = Math.max(1, ...s.tools.map((x) => x.engaged_seconds))
	$('tools').innerHTML = s.tools.map((x) => {
		const name = toolName(x.tool)
		return `<div class="row"${tipAttrs(name, t('dash.toolTip', { time: dur(x.engaged_seconds), pct: x.share + '%' }))}><div class="top"><span>${esc(name)}</span><span class="muted">${dur(x.engaged_seconds)}</span></div><div class="track"><div class="fill" style="width:${(x.engaged_seconds / maxTool) * 100}%"></div></div></div>`
	}).join('') ||
		`<p class="muted">${t('common.noActivityRange')}</p>`

	$('projects').innerHTML = `<tr><th>${t('common.project')}</th><th>${t('common.engaged')}</th><th>${t('dash.col.prompts')}</th><th>${t('dash.col.tokens')}</th><th>${t('dash.col.cached')}</th></tr>` +
		(s.projects.map((p) => `<tr class="pick${only === p.key ? ' sel' : ''}" data-project="${esc(p.key)}"><td><button type="button" class="link" aria-pressed="${only === p.key}" title="${t(only === p.key ? 'dash.showAllProjects' : 'dash.showOnlyProject')}">${esc(p.name)}</button></td><td>${dur(p.engaged_seconds)}</td><td>${p.prompts}</td><td>${count(p.tokens_in)}/${count(p.tokens_out)}</td><td>${count(p.tokens_cached)}</td></tr>`).join('') ||
			`<tr><td colspan="5" class="muted">${t('common.noActivityRange')}</td></tr>`)

	$('skills').innerHTML = `<tr><th>${t('dash.col.skill')}</th><th>${t('dash.col.from')}</th><th>${t('dash.col.uses')}</th></tr>` +
		(s.skills.map((k) => `<tr><td>${esc(k.name)}</td><td><span class="tag">${t('dash.skillSource.' + k.source)}</span></td><td>${count(k.uses)}</td></tr>`).join('') ||
			`<tr><td colspan="3" class="muted">${t('dash.noSkills')}</td></tr>`)

	// With a day picked, the server lists that day's blocks, even if it is outside the range above.
	$('blocks-title').textContent = s.pick && pick ? t('dash.panel.blocksFor', { label: pick.label }) : t('dash.panel.recentBlocks')
	$('blocks').innerHTML = `<tr><th>${t('dash.col.when')}</th><th>${t('common.project')}</th><th>${t('common.engaged')}</th><th>${t('dash.col.span')}</th><th>${t('dash.col.prompts')}</th><th>${t('dash.col.tokens')}</th><th>${t('dash.col.cached')}</th><th>${t('dash.col.tools')}</th></tr>` +
		(s.blocks.map((b) =>
			`<tr><td>${fmtDay.format(b.start)}, ${hm.format(b.start)}–${hm.format(b.end)}</td><td>${esc(b.project.name)}</td><td>${dur(b.engaged_seconds)}</td><td>${dur((b.end - b.start) / 1000)}</td><td>${b.prompts}</td><td>${count(b.tokens_in)}/${count(b.tokens_out)}</td><td>${count(b.tokens_cached)}</td><td>${(b.tools || []).map((tool) => `<span class="tag">${esc(toolName(tool))}</span>`).join('')}</td></tr>`).join('') ||
			`<tr><td colspan="8" class="muted">${s.pick ? t('dash.noBlocks') : t('common.noActivityRange')}</td></tr>`)
	labelCells()
	// A year with nothing in it says so, and what to do, instead of leaving a page of zeros to explain itself.
	showNoData()
	syncURL(only && (s.project?.name || only))
	showProjectSettings()
	heliosRendered('dashboard', { data: s })
}

// The first prompt to reach a dashboard with nothing on it takes the empty
// message's place for the rest of the visit, so a new setup is seen working.
let tracking = ''
function showNoData() {
	const bar = $('no-data')
	bar.hidden = !tracking && data.has_data
	bar.classList.toggle('done', !!tracking)
	if (tracking) bar.innerHTML = `<span class="tick" aria-hidden="true">✓</span><span>${tracking}</span>`
	else if (!data.has_data) bar.innerHTML = !hosted ? t('dash.noDataLocal') : viewing ? t('dash.noDataHosted') : `<span class="dot live"></span><span>${t('dash.firstPrompt')}</span>`
}

// syncURL puts the range, the project, and the day or week picked in the
// address, leaving the rest of it (such as a reviewer's ?user=) as it is,
// and names the project in the tab's title.
function syncURL(name) {
	const url = new URL(location.href)
	if (only) url.searchParams.set('project', only)
	else url.searchParams.delete('project')
	if (days !== 30) url.searchParams.set('days', String(days))
	else url.searchParams.delete('days')
	url.searchParams.delete('day')
	url.searchParams.delete('week')
	if (pick) url.searchParams.set(pick.span === 7 ? 'week' : 'day', pick.date)
	if (url.href !== location.href) history.replaceState(history.state, '', url)
	document.title = name ? t('dash.projectTitle', { name }) : t('dash.title')
}

// projectsURL is the projects page, for the same person and range.
function projectsURL() {
	const q = new URLSearchParams()
	if (viewing) q.set('user', viewing)
	if (days !== 30) q.set('days', String(days))
	return 'projects.html' + (q.size ? '?' + q : '')
}

// renderFilters shows what is picked in the filter bar at the top, each with
// a way to clear it, and marks the page as filtered while anything is.
function renderFilters() {
	const opts = (data?.projects || []).map((p) => [p.key, p.name])
	if (only && !opts.some(([k]) => k === only)) opts.unshift([only, data?.project?.name || only])
	const html = `<option value="">${t('dash.showAllProjects')}</option>` + opts.map(([k, n]) => `<option value="${esc(k)}">${esc(n)}</option>`).join('')
	// Rebuilt only when the list changes, so a refresh doesn't close it under the pointer.
	if ($('f-project').innerHTML !== html) $('f-project').innerHTML = html
	$('f-project').value = only || ''
	$('f-day').value = pick?.span === 1 ? pick.date : ''
	if (data) $('f-day').max = data.today
	$('f-clear').hidden = !(only || pick)
	document.body.classList.toggle('filtered', !!(only || pick))
	if (!data) return
	const chips = []
	if (only) {
		chips.push(`<button type="button" class="chip" data-clear="project" title="${t('dash.showAllProjects')}">${esc(data.project?.name || only)}${X}</button>`)
		chips.push(`<a class="link" href="${esc(projectsURL())}">${t('dash.allProjects')}</a>`)
	}
	if (pick) {
		const secs = data.pick?.engaged_seconds
		chips.push(`<button type="button" class="chip" data-clear="pick" title="${t('dash.backToRange')}">${esc(pick.label)}${secs == null ? '' : ` · ${dur(secs)}`}${X}</button>`)
		chips.push(`<a class="link" href="#blocks-panel">${t('dash.seeBlocks')}</a>`)
	}
	$('chips').innerHTML = chips.length ? `<span class="muted">${t('dash.showing')}</span>` + chips.join('') : ''
}

// renderGoals draws each weekly goal as its week, Monday to Sunday: a dot per
// day, lit when the project had any time that day, however short, and a count
// of days lit out of the goal. A day without time stays plain, never marked missed.
const fmtWeekday = new Intl.DateTimeFormat(LANG, { weekday: 'short', month: 'short', day: 'numeric' })
const fmtLetter = new Intl.DateTimeFormat(LANG, { weekday: 'narrow' })
function renderGoals() {
	const box = $('goals')
	const goals = (data.goals || []).filter((g) => !only || g.key === only)
	box.hidden = !goals.length
	if (!goals.length) return
	const monday = localDay(data.week)
	const now = Math.round((localDay(data.today) - monday) / DAY)
	box.innerHTML = goals.map((g) => {
		const lit = g.days.filter((s) => s > 0).length
		const done = lit >= g.goal
		const dots = g.days.map((s, i) => {
			const d = addDays(monday, i)
			const cls = [s > 0 ? 'on' : '', i === now ? 'now' : '', i > now ? 'later' : ''].filter(Boolean).join(' ')
			return `<i class="${cls}"${tipAttrs(fmtWeekday.format(d), s > 0 ? dur(s) : t('common.noActivity'))}><span>${esc(fmtLetter.format(d))}</span></i>`
		}).join('')
		const today = g.days[now] || 0
		return `<div class="goal${done ? ' done' : ''}" style="--p:${Math.min(1, lit / g.goal)}">
			<button type="button" class="link g-name" data-project="${esc(g.key)}" title="${esc(t('dash.showOnlyProject'))}">${esc(g.name)}</button>
			<span class="g-days">${dots}</span>
			<span class="g-count" aria-label="${esc(t('goals.count', { n: lit, goal: g.goal }))}">${done ? '<svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path d="M3 8.5l3.2 3L13 4.5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>' : ''}<b>${lit}</b>/${g.goal}</span>
			<span class="g-today">${today > 0 ? esc(t('goals.today', { time: dur(today) })) : ''}</span>
		</div>`
	}).join('')
}

// renderRecap sets this week so far beside last week through the same
// weekday: plain numbers side by side, never a percentage change, which
// from a week with nothing in it would say nothing true. Each number opens
// what it adds up: the time its week, an active day that day, the longest
// block its day, and a goal its project. A first week has no last week.
function renderRecap() {
	const r = data.recap
	$('recap').hidden = !r || !data.has_data
	if ($('recap').hidden) return
	const n = r.this.days.length
	const monday = localDay(r.week)
	const weeks = [[monday, r.this]]
	if (r.earlier) weeks.push([addDays(monday, -7), r.last])
	const through = (m) => fmtDay.format(addDays(m, n - 1))
	const pickDay = (d, tip) => {
		const date = isoDate(d)
		return ` data-date="${date}" data-span="1" data-label="${esc(pickLabel(date, 1))}"${tip}`
	}
	const time = ([m, p]) => {
		const label = pickLabel(isoDate(m), 7)
		return p.engaged_seconds ? `<button type="button" class="link" data-date="${isoDate(m)}" data-span="7" data-label="${esc(label)}"${tipAttrs(label, dur(p.engaged_seconds), t('dash.clickWeek'))}>${dur(p.engaged_seconds)}</button>` : dur(0)
	}
	const days = ([m, p]) => `<span class="r-days">${p.days.map((s, i) => {
		const d = addDays(m, i), letter = esc(fmtLetter.format(d))
		return s > 0 ? `<button type="button" class="on"${pickDay(d, tipAttrs(fmtWeekday.format(d), dur(s), t('dash.clickDay')))}>${letter}</button>` : `<i${tipAttrs(fmtWeekday.format(d), t('common.noActivity'))}>${letter}</i>`
	}).join('')}</span><b>${p.active_days}</b>`
	const longest = ([, p]) => {
		const b = p.longest
		if (!b) return '-'
		return `<button type="button" class="link"${pickDay(new Date(b.start), tipAttrs(b.project.name, `${fmtDay.format(b.start)}, ${hm.format(b.start)}–${hm.format(b.end)}`, t('dash.clickDay')))}>${dur(b.engaged_seconds)}</button> <span class="muted">${esc(fmtDay.format(b.start))}${only ? '' : ` · ${esc(b.project.name)}`}</span>`
	}
	// A goal's days lit so far each week, out of its goal.
	const lit = (list) => (list || []).slice(0, n).filter((s) => s > 0).length
	const goals = (data.goals || []).filter((g) => !only || g.key === only).map((g) =>
		`<tr><td>${esc(t('goals.label'))} · <button type="button" class="link" data-project="${esc(g.key)}" title="${esc(t('dash.showOnlyProject'))}">${esc(g.name)}</button></td>` +
		[g.days, g.last_days].slice(0, weeks.length).map((list, i) => `<td${i ? '' : ` aria-label="${esc(t('goals.count', { n: lit(list), goal: g.goal }))}"`}><b>${lit(list)}</b>/${g.goal}</td>`).join('') + '</tr>')
	const row = (label, cell) => `<tr><td>${esc(label)}</td>${weeks.map((w) => `<td>${cell(w)}</td>`).join('')}</tr>`
	$('recap-note').textContent = r.this.engaged_seconds ? '' : t('recap.empty')
	$('recap-table').innerHTML = `<tr><th></th>${weeks.map(([m], i) => `<th>${esc(t(i ? 'recap.previous' : 'recap.today', { day: through(m) }))}</th>`).join('')}</tr>` +
		row(t(only ? 'recap.time' : 'recap.all'), time) + row(t('recap.days'), days) + row(t('recap.longest'), longest) + goals.join('')
}

// renderDay draws one day as a lane per tool, as the homepage shows it: each
// work block runs from its start to its end, solid for the share of it that
// was engaged, and the day's blocks are listed under the lanes. The server
// picks the day: the one picked, or today, or, with nothing yet today, the
// latest day with work.
function renderDay() {
	const box = $('day')
	const view = data.day
	box.hidden = !view
	if (!view) return
	const from = localDay(view.date), length = addDays(from, 1) - from
	const day = view.blocks
	const order = Object.keys(TOOL_NAMES)
	const tools = [...new Set(day.flatMap((b) => b.tools))].sort((a, b) => ((order.indexOf(a) + 1 || 99) - (order.indexOf(b) + 1 || 99)) || a.localeCompare(b))
	const pc = (ms) => `${((ms / length) * 100).toFixed(3)}%`
	const lanes = tools.map((tool) => {
		const pills = day.filter((b) => b.tools.includes(tool)).map((b) => {
			const span = (b.end - b.start) / 1000, share = span > 0 ? Math.min(1, b.engaged_seconds / span) : 1
			return `<span style="--c:${toolColor(tool)};left:${pc(b.start - from)};width:${pc(b.end - b.start)}"${tipAttrs(`${b.project.name} · ${toolName(tool)}`, t('dash.day.tip', { from: hm.format(b.start), to: hm.format(b.end), time: dur(b.engaged_seconds) }))}><i style="width:${(share * 100).toFixed(1)}%"></i></span>`
		}).join('')
		return `<div class="lane"><span>${esc(toolName(tool))}</span><div class="track">${pills}</div></div>`
	}).join('')
	const list = day.slice().reverse().map((b) =>
		`<li style="--c:${toolColor(b.tools[0])}"><i></i><span>${esc(b.project.name)}</span><span class="when">${hm.format(b.start)}–${hm.format(b.end)}</span><b>${dur(b.engaged_seconds)}</b></li>`).join('')
	box.innerHTML = `<div class="day-head"><div>${t(view.date === data.today ? 'dash.day.today' : 'dash.day.engaged')} · ${fmtDay.format(from)}<div class="day-total">${dur(view.engaged_seconds)}</div></div><span>${tn('dash.day.blocks', day.length)}</span></div>
		<div class="lanes"><div class="axis"><span>00</span><span>06</span><span>12</span><span>18</span><span>24</span></div>${lanes}</div>
		<ul class="sessions">${list}</ul>`
}

// picked says whether the days from d for span days overlap the picked ones.
function picked(d, span) {
	if (!pick) return false
	const from = localDay(pick.date)
	return from < addDays(d, span) && addDays(from, pick.span) > d
}

// A year of days, one column per week, like a contribution graph.
function renderHeatmap() {
	const perDay = new Map((data?.heatmap || []).map((d) => [dayKey(localDay(d.date)), d.engaged_seconds]))
	$('heatmap').innerHTML = heatmapHTML(perDay, data ? localDay(data.today) : new Date(), { clickable: true, selected: (d) => picked(d, 1) })
	// The first time, start on the latest weeks, which is what the eye wants on a narrow screen.
	if (!heatScrolled) $('heatmap').scrollLeft = $('heatmap').scrollWidth, (heatScrolled = true)
}

// One bar per day, or per week when a year of days wouldn't fit. The server
// counts weeks back from today, so no bar stands for less than a whole week.
function renderBars() {
	const { step, bars } = data.bars
	const max = Math.max(0, ...bars.map((b) => b.engaged_seconds))
	$('bars-title').textContent = step === 7 ? t('dash.panel.perWeek') : t('dash.panel.perDay')
	$('bars-peak').textContent = max > 0 ? t('dash.peak', { time: dur(max) }) : ''
	$('bars').classList.toggle('dense', bars.length > 40)
	$('bars').innerHTML = bars.map((b) => {
		const d = localDay(b.date), v = b.engaged_seconds
		const label = step === 7 ? t('dash.weekOf', { date: fmtShort.format(d) }) : fmtDate.format(d)
		const click = v > 0 ? ` data-date="${b.date}" data-span="${step}" data-label="${esc(label)}"` : ''
		return `<button type="button" class="col${picked(d, step) ? ' sel' : ''}"${click}${v > 0 ? '' : ' tabindex="-1"'}${tipAttrs(label, v ? dur(v) : t('common.noActivity'), v ? t(step === 7 ? 'dash.clickWeek' : 'dash.clickDay') : '')}><i style="height:${max ? Math.max((v / max) * 100, v ? 1.5 : 0) : 0}%"></i></button>`
	}).join('')
	$('bar-labels').innerHTML = bars.length ? `<span>${fmtShort.format(localDay(bars[0].date))}</span><span>${fmtShort.format(localDay(data.today))}</span>` : ''
}

// The page shows one of three things: stats, the setup steps, or a notice.
// It starts on the stats, which fill in when the first answer arrives.
function reveal(id) {
	for (const part of ['content', 'setup', 'notice']) $(part).hidden = part !== id
	$('range').hidden = id !== 'content'
	if (id !== 'content') document.body.classList.remove('filtered')
}

// notice says why there are no stats to show. With retry it offers to ask
// again now, for a failure that may have passed.
function notice(title, html, retry = false) {
	reveal('notice')
	$('status').textContent = ''
	$('notice-title').textContent = title
	$('notice-text').innerHTML = html
	$('notice-actions').hidden = !retry
}
$('notice-retry').addEventListener('click', () => load())

let setupReady = false
let noteAsked = false // whether profileNote has been asked for, once there are stats

// showSetup nudges a signed-in visitor with nothing synced to connect a computer.
function showSetup() {
	if (!setupReady) {
		renderSetup($('setup-steps'))
		setupReady = true
	}
	reveal('setup')
	$('status').textContent = ''
}

let timer = 0
const again = (ms) => {
	clearTimeout(timer)
	timer = setTimeout(load, ms)
}

// load asks for the numbers of what is picked now, and shows them. On the
// hosted site it asks again every five minutes; from `helios dashboard`,
// every 30 seconds, as the logs grow.
async function load() {
	clearTimeout(timer)
	let body
	try {
		body = await summary({ days, project: only, pick, user: viewing })
		if (!body) return // overtaken by a newer pick, whose answer is on its way
	} catch (e) {
		if (hosted) {
			if (data) $('status').textContent = t('dash.status.unreachable')
			else notice(viewing ? t('dash.notice.cannotLoadThese') : t('dash.notice.cannotLoadYour'), esc(e.message), true)
			return again(15000)
		}
		// A copy of the site with nothing behind it to ask.
		if (!live) return notice(t('dash.notice.liveOnComputer'), t('dash.notice.liveHowTo'))
		// helios dashboard was stopped or the computer slept: keep the last stats and keep asking.
		$('status').textContent = t('dash.status.lostContact')
		return again(5000)
	}
	if (hosted) {
		if (viewing) {
			$('title').textContent = body.person.name ? t('dash.statsFor', { name: body.person.name }) : t('dash.theirStats')
			document.querySelector('.nav .links .active')?.classList.remove('active')
		} else showBan(body.ban)
		if (!body.computers.length) {
			if (viewing) notice(t('dash.notice.nothingSynced'), t('dash.notice.noComputers'))
			else if (body.ban) notice(t('dash.notice.nothingSyncedBanned'), t('dash.notice.bannedBefore'))
			else showSetup()
			return again(10000) // so the stats appear as soon as the first sync lands
		}
		if (!viewing && !noteAsked) {
			noteAsked = true
			profileNote().catch(() => {})
		}
		const last = Math.max(...body.computers.map((c) => c.synced_at))
		const stale = Date.now() - last > 3 * DAY
		const from = tn('common.computer', body.computers.length)
		$('status').innerHTML = `<span class="dot${stale ? ' old' : ''}"></span>${t('dash.status.synced', { ago: esc(ago(last)), from })}` +
			(viewing ? ` · <a href="/review/#/person/id:${encodeURIComponent(viewing)}">${t('dash.status.review')}</a> · <a href="/review/#/people">${t('dash.status.allPeople')}</a>` : body.ban ? ` · <b>${t('dash.status.paused')}</b>` : stale ? ` · ${t('dash.status.runSync')}` : '')
	} else {
		live = true
		$('status').innerHTML = `<span class="dot live"></span>${t('dash.status.live', { time: new Date().toLocaleTimeString(LANG) })}`
	}
	// A project that is no longer there, such as one from an old link, shows everything.
	if (only && !body.project) only = null
	data = body
	reveal('content')
	render()
	again(hosted ? 5 * 60000 : 30000)
}

for (const b of document.querySelectorAll('#range button')) {
	b.setAttribute('aria-pressed', String(Number(b.dataset.days) === days))
	b.addEventListener('click', () => {
		days = Number(b.dataset.days)
		for (const o of document.querySelectorAll('#range button')) o.setAttribute('aria-pressed', String(o === b))
		syncURL(only && (data?.project?.name || only))
		load()
	})
}
// refilter shows a change of filters at once, and the numbers follow when
// the server answers.
function refilter() {
	renderFilters()
	syncURL(only && (data?.project?.name || only))
	if (data) {
		renderHeatmap()
		renderBars()
		for (const r of document.querySelectorAll('#projects [data-project]')) r.classList.toggle('sel', r.dataset.project === only)
	}
	load()
}
// Clicking a day or week, or a project, narrows the whole page to it, as
// the filter bar does; clicking it again, or its chip, widens it back.
// Filters combine: a project and a day show that project's work that day.
$('content').addEventListener('click', (e) => {
	const clear = e.target.closest('[data-clear]')?.dataset.clear
	if (clear === 'project') only = null
	else if (clear === 'pick') pick = null
	else if (clear === 'all') only = null, (pick = null)
	else {
		const day = e.target.closest('[data-date], [data-ts]')
		const row = e.target.closest('[data-project]')
		if (day) {
			const date = day.dataset.date || isoDate(new Date(Number(day.dataset.ts))), span = Number(day.dataset.span)
			pick = pick?.date === date && pick.span === span ? null : { date, span, label: day.dataset.label || fmtDate.format(localDay(date)) }
		} else if (row) {
			only = only === row.dataset.project ? null : row.dataset.project
		} else return
	}
	refilter()
})
$('f-project').addEventListener('change', (e) => {
	only = e.target.value || null
	refilter()
})
$('f-day').addEventListener('change', (e) => {
	const date = e.target.value
	pick = date ? { date, span: 1, label: pickLabel(date, 1) } : null
	refilter()
})

initTips($('content'))

// A project's page shows its owner that project's settings: whether their
// public profile shows it, and the GitHub repositories linked to it.
let owned = null // the visitor's projects from /api/projects, once asked for
let profile = null // their handle and whether their profile is public
async function showProjectSettings() {
	const panel = $('project-settings')
	if (!hosted || viewing || !only) return void (panel.hidden = true)
	if (!owned) {
		owned = []
		try {
			const [mine, me] = await Promise.all([api('/api/projects'), api('/api/me')])
			owned = mine.projects
			profile = { handle: me.handle, public: me.profile_public }
		} catch {
			owned = null
			return void (panel.hidden = true)
		}
	}
	const p = owned.find((x) => x.key === only)
	panel.hidden = !p
	if (!p) return
	$('ps-public').checked = p.shown
	const goalHTML = [null, 1, 2, 3, 4, 5, 6, 7].map((n) => `<button type="button" data-goal="${n ?? ''}" aria-pressed="${(p.goal ?? null) === n}"${n ? ` aria-label="${esc(tn('project.goal.days', n))}"` : ''}>${n ?? esc(t('project.goal.off'))}</button>`).join('')
	// Rebuilt only when it changes, so the product look's sliding thumb (product.js) stays in place.
	if ($('ps-goal').dataset.html !== goalHTML) {
		$('ps-goal').dataset.html = goalHTML
		$('ps-goal').querySelectorAll('button').forEach((b) => b.remove())
		$('ps-goal').insertAdjacentHTML('beforeend', goalHTML)
	}
	const url = `${location.origin}/@${profile.handle}`
	const link = `<a href="${esc(url)}">${esc(url.replace(/^https?:\/\//, ''))}</a>`
	$('ps-public-hint').innerHTML = !p.shown ? t('project.public.off') : profile.public ? t('project.public.on', { link }) : t('project.public.profilePrivate', { link })
	$('ps-repos').innerHTML = p.repos.map((r) => `<div class="item">
			<div class="grow"><a href="https://${esc(r)}" rel="nofollow noopener">${esc(r)}</a></div>
			<button class="btn small danger" type="button" data-remove="${esc(r)}">${t('project.repos.remove')}</button>
		</div>`).join('') || `<div class="item"><div class="grow muted">${t('project.repos.none')}</div></div>`
	showCard(p.card)
}

// The project's card (ProjectCard on the server): a button to make it, or
// its image, caption, link, and the Markdown for a README.
let cardDrawn = 0 // bumped on each change, so the image shows the card as saved, not as cached
function showCard(card) {
	const box = $('ps-card')
	if (!card) {
		delete box.dataset.id
		return void (box.innerHTML = `<button class="btn small primary" type="button" data-card-make>${t('card.make')}</button>`)
	}
	if (box.dataset.id === card.id && box.dataset.drawn === String(cardDrawn)) return
	box.dataset.id = card.id
	box.dataset.drawn = String(cardDrawn)
	const page = `${location.origin}/c/${card.id}`
	const image = `${location.origin}/api/public/v1/cards/${card.id}.svg`
	box.innerHTML = `<a href="${esc(page)}"><img class="share-card" src="${esc(image)}?v=${cardDrawn}" alt="${esc(t('card.alt'))}" width="457" height="200"></a>
		<form class="key-form fieldrow" data-card-caption>
			<input name="caption" maxlength="40" autocomplete="off" value="${esc(card.caption)}" placeholder="${esc(t('card.captionExample'))}" aria-label="${esc(t('card.caption'))}">
			<button class="btn small">${t('card.saveCaption')}</button>
		</form>
		<div class="cmdbox"><div class="cmd plain"><code>${esc(page)}</code><button class="copy" type="button">${t('common.copy')}</button></div></div>
		<div class="cmdbox"><div class="cmd plain"><code>${esc(`[![${t('card.alt')}](${image})](${page})`)}</code><button class="copy" type="button">${t('common.copy')}</button></div></div>
		<button class="btn small danger" type="button" data-card-remove="${esc(card.id)}">${t('card.remove')}</button>`
}

// saveCard sends a change to the project's card, then shows what is saved.
async function saveCard(path, init, done) {
	try {
		owned = (await api(path, init)).projects
		cardDrawn++
		if (done) psSay(done, true)
		else $('ps-msg').hidden = true
	} catch (e) {
		psSay(e.message, false)
	} finally {
		showProjectSettings()
	}
}
const zone = () => Intl.DateTimeFormat().resolvedOptions().timeZone
$('ps-card').addEventListener('click', (e) => {
	if (e.target.closest('[data-card-make]')) {
		e.target.disabled = true
		saveCard('/api/cards', { method: 'POST', body: JSON.stringify({ key: only, zone: zone() }) })
	}
	const id = e.target.closest('[data-card-remove]')?.dataset.cardRemove
	if (id) saveCard(`/api/cards/${encodeURIComponent(id)}`, { method: 'DELETE' }, t('card.removed'))
})
$('ps-card').addEventListener('submit', (e) => {
	e.preventDefault()
	const caption = e.target.elements.caption.value
	saveCard('/api/cards', { method: 'POST', body: JSON.stringify({ key: only, caption, zone: zone() }) }, t('card.captionSaved'))
})

function psSay(text, ok) {
	$('ps-msg').textContent = text
	$('ps-msg').className = 'msg ' + (ok ? 'ok' : 'bad')
	$('ps-msg').hidden = false
}

// saveProject sends changes to the project on this page, then shows what is saved.
async function saveProject(changes, done) {
	const key = only
	try {
		owned = (await api('/api/projects', { method: 'POST', body: JSON.stringify({ key, ...changes }) })).projects
		if (done) psSay(done, true)
		else $('ps-msg').hidden = true
		return true
	} catch (e) {
		psSay(e.message, false)
		return false
	} finally {
		showProjectSettings()
	}
}

$('ps-public').addEventListener('change', (e) => saveProject({ public: e.target.checked }, e.target.checked ? t('project.public.nowOn') : t('project.public.nowOff')))
// A new goal shows on the dashboard at once, from the next answer.
$('ps-goal').addEventListener('click', async (e) => {
	const b = e.target.closest('[data-goal]')
	if (!b || b.getAttribute('aria-pressed') === 'true') return
	if (await saveProject({ goal: b.dataset.goal ? Number(b.dataset.goal) : null })) load()
})
$('ps-add').addEventListener('submit', async (e) => {
	e.preventDefault()
	const p = owned?.find((x) => x.key === only)
	if (!p) return
	const button = e.target.querySelector('button')
	button.disabled = true
	if (await saveProject({ repos: [...p.repos, $('ps-repo').value] }, t('project.repos.added'))) $('ps-repo').value = ''
	button.disabled = false
})
$('ps-repos').addEventListener('click', (e) => {
	const r = e.target.closest('[data-remove]')?.dataset.remove
	const p = owned?.find((x) => x.key === only)
	if (r && p) saveProject({ repos: p.repos.filter((x) => x !== r) }, t('project.repos.removed', { repo: r }))
})

// Profiles are public by default, so each person is told once, with the
// address of theirs and where to change it: once there is something on it,
// so a new account's first sight is its setup. Not when a reviewer is viewing.
async function profileNote() {
	if (localStorage.getItem('helios-profile-note')) return
	const me = await api('/api/me')
	if (!me.profile_public || !me.handle) return
	const url = `${location.origin}/@${me.handle}`
	$('profile-note-link').href = url
	$('profile-note-link').textContent = url.replace(/^https?:\/\//, '')
	$('profile-note').hidden = false
}
$('profile-note-ok').addEventListener('click', () => {
	localStorage.setItem('helios-profile-note', '1')
	$('profile-note').hidden = true
})

// Live: each prompt and turn end shows within seconds. When a turn ends, its
// sync follows shortly, so the stats are read again then.
let wasWorking = false
function onLive(s) {
	const text = liveText(s, true)
	$('live-now').hidden = !text
	$('live-now').innerHTML = text
	if (s.working && !tracking && !data?.has_data) {
		const project = s.working.project?.split('/').pop(), tool = esc(toolName(s.working.tool))
		tracking = project ? t('dash.tracking', { project: esc(project), tool }) : t('dash.trackingTool', { tool })
		// Before the first sync, the setup steps' waiting line says it instead.
		const wait = document.querySelector('#setup .waiting')
		wait.classList.add('done')
		wait.innerHTML = `<span class="tick" aria-hidden="true">✓</span><span>${tracking}</span>`
		if (data) showNoData()
	}
	if (wasWorking && s.working?.kind === 'agent') again(20000)
	wasWorking = !!s.working
}

renderHeatmap() // the year's grid, empty until the numbers arrive
// On the site the first answer is quick, so the page waits for it. From
// helios dashboard on a computer with years of logs, the first count can
// take seconds, so the page shows at once and says it is fetching.
if (!hosted) ready()
load().finally(ready)
if (hosted && !viewing) liveFeed('/api/live', '/api/live/ws', onLive)
