'use strict'
// Sato: the theme experiment after Koichi Sato's posters (sato.css has the
// rest). theme.js runs this before a page's own scripts, so it only listens:
// each time a page draws (helios:render), it redraws the parts this look lays
// out its own way, from the same data the page drew.
//   dashboard  the day: its total, one band of light for when you worked,
//              the work blocks in rows (blocks at the same time on separate
//              rows, a block two tools shared in both their colors, split
//              as helios credits them), and what the picked block was
//   projects   a ranked list, each project with a band of its days, that
//              opens in place: its tools, repositories, and Public switch
//   profile    the year as one band of weeks, its busiest week named
// The band is each screen's one gradient: brighter in dark, and deeper in
// light, means more active time. Everything else stays the page's own, so
// filters, live updates, and every link work as they do without a look.
{
	const RAMP = {
		dark: [[13, 12, 18], [58, 44, 130], [170, 70, 150], [255, 150, 105], [255, 236, 214]],
		light: [[247, 245, 241], [214, 204, 242], [232, 135, 175], [226, 104, 56], [140, 44, 26]],
	}
	const mode = () => (document.documentElement.dataset.theme === 'light' ? 'light' : 'dark')
	// ramp is the color t of the way along the ramp, 0 to 1.
	const ramp = (t) => {
		const s = RAMP[mode()], x = Math.max(0, Math.min(1, t)) * (s.length - 1), i = Math.min(s.length - 2, Math.floor(x)), f = x - i
		return `rgb(${s[i].map((c, k) => Math.round(c + (s[i + 1][k] - c) * f)).join(',')})`
	}
	// band is a gradient across values from 0 to 1, each at the middle of its step.
	const band = (values) => `linear-gradient(90deg,${values.map((v, i) => `${ramp(v)} ${(((i + 0.5) / values.length) * 100).toFixed(2)}%`).join(',')})`
	// iso names a local day as the API does, YYYY-MM-DD.
	const iso = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
	const list = (items) => new Intl.ListFormat(LANG, { type: 'conjunction' }).format(items)
	const $$ = (id) => document.getElementById(id)

	// The last time each page drew, to draw again when dark or light is switched.
	const last = {}
	const draw = {}
	document.addEventListener('helios:render', (e) => {
		const fn = draw[e.detail.page]
		if (!fn) return
		last[e.detail.page] = e.detail
		fn(e.detail)
	})
	// theme.js switches first (its listener came first), so the ramp reads the new mode.
	document.addEventListener('click', (e) => {
		if (!e.target.closest?.('[data-theme-toggle]')) return
		for (const page in last) draw[page](last[page])
	})

	// rows gives each block a row, so blocks that run at the same time sit on separate rows.
	const rows = (blocks) => {
		const ends = [], out = []
		blocks.map((_, i) => i).sort((a, b) => blocks[a].start - blocks[b].start).forEach((i) => {
			let row = ends.findIndex((end) => end <= blocks[i].start)
			if (row < 0) (row = ends.length), ends.push(0)
			ends[row] = blocks[i].end
			out[i] = row
		})
		return out
	}

	// ---- The dashboard ----

	let picked = null // the block picked: { date, start, key }, kept across refreshes
	let dayState = null // what the day panel shows now: { data, blocks, from, length }

	// split is each tool's share of a block as helios credited it (tool_seconds), in the block's order of tools.
	const split = (b) => {
		const secs = b.tool_seconds || {}
		const known = b.tools.reduce((a, tool) => a + (secs[tool] || 0), 0)
		return b.tools.map((tool) => ({ tool, secs: known ? secs[tool] || 0 : b.engaged_seconds / b.tools.length }))
	}
	const swatches = (b) => `<span class="s-sws">${b.tools.map((tool) => `<span class="s-sw" style="--c:${toolColor(tool)}"></span>`).join('')}</span>`
	const toolsOf = (b) => list(b.tools.map(toolName))

	// readout says what block i is: where, with what, when, how long, what ran beside it, and how it was split.
	function readout(i) {
		const { blocks } = dayState
		const b = blocks[i]
		if (!b) return `<span class="s-mut">${t('sato.none')}</span>`
		const along = blocks.filter((x) => x !== b && x.start < b.end && b.start < x.end)
		const span = (b.end - b.start) / 1000
		let html = `${swatches(b)}<span><button type="button" class="link" data-project="${esc(b.project.key)}" title="${esc(t('dash.showOnlyProject'))}">${esc(b.project.name)}</button> ${esc(t('sato.in', { tools: toolsOf(b) }))}</span>
			<span class="s-mut s-num">${hm.format(b.start)}–${hm.format(b.end)}</span> <b class="s-num">${dur(b.engaged_seconds)}</b> <span class="s-mut">${esc(t('sato.of', { span: dur(span) }))}</span>`
		if (along.length) {
			html += `<span class="s-par">${t('sato.along')} ${along.map((x, k) => `<span>${swatches(x)} <b>${esc(x.project.name)}</b> ${esc(t('sato.in', { tools: toolsOf(x) }))} <span class="s-mut s-num">${hm.format(Math.max(x.start, b.start))}–${hm.format(Math.min(x.end, b.end))}</span>${k < along.length - 1 ? ',' : ''}</span>`).join(' ')}</span>`
		}
		if (b.tools.length > 1) {
			const parts = split(b)
			html += `<span class="s-par">${t('sato.split')} ${parts.map((p, k) => `<span><span class="s-sw" style="--c:${toolColor(p.tool)}"></span> ${esc(toolName(p.tool))} <b class="s-num">${dur(p.secs)}</b>${k < parts.length - 1 ? ',' : ''}</span>`).join(' ')} <span class="s-mut">· ${t('sato.splitNote')}</span></span>`
		}
		return html
	}

	function pick(i, focus = false) {
		const box = $$('day')
		const b = dayState.blocks[i]
		if (!b) return
		picked = { date: dayState.data.day.date, start: b.start, key: b.project.key }
		for (const el of box.querySelectorAll('.s-blk')) el.classList.toggle('on', Number(el.dataset.i) === i)
		box.querySelector('.s-read').innerHTML = readout(i)
		if (focus) box.querySelector(`.s-blk[data-i="${i}"]`)?.focus()
	}

	// bandValues lights each 10 minutes of the day by the busiest block in it,
	// as the share of that block's time that was active, softened over its neighbors.
	function bandValues(blocks, from, length) {
		const N = 144
		const v = new Array(N).fill(0)
		for (const b of blocks) {
			const span = (b.end - b.start) / 1000
			const density = span > 0 ? Math.min(1, b.engaged_seconds / span) : 1
			const a = Math.max(0, Math.floor(((b.start - from) / length) * N)), z = Math.min(N, Math.ceil(((b.end - from) / length) * N))
			for (let i = a; i < Math.max(z, a + 1) && i < N; i++) v[i] = Math.max(v[i], density)
		}
		return v.map((_, i) => {
			let sum = 0, n = 0
			for (let k = -2; k <= 2; k++) if (i + k >= 0 && i + k < N) (sum += v[i + k]), n++
			return Math.min(1, sum / n / 0.95)
		})
	}

	draw.dashboard = ({ data }) => {
		// The tools list names each tool in its own color.
		const rowsEls = $$('tools')?.querySelectorAll('.row') || []
		data.tools.forEach((x, i) => rowsEls[i]?.style.setProperty('--c', toolColor(x.tool)))

		const box = $$('day')
		const view = data.day
		if (!view) return
		const from = localDay(view.date).getTime(), length = addDays(localDay(view.date), 1).getTime() - from
		const blocks = view.blocks
		dayState = { data, blocks, from, length }
		const pc = (ms) => `${((ms / length) * 100).toFixed(3)}%`
		const lanes = rows(blocks)
		const isToday = view.date === data.today
		const total = view.engaged_seconds
		const parallel = blocks.reduce((a, b) => a + b.engaged_seconds, 0) - total
		const sub = [tn('dash.day.blocks', blocks.length)]
		// days is the range the page shows (dashboard.js); a day or week picked has its own numbers.
		if (isToday && !data.pick && data.active_days) {
			const time = dur(data.engaged_seconds / data.active_days)
			sub.push(days === 365 ? t('sato.day.avgYear', { time }) : t('sato.day.avg', { time, days }))
		}
		if (parallel >= 60) sub.push(t('sato.day.parallel', { time: dur(parallel) }))
		const date = fmtDay.format(localDay(view.date))
		const nowAt = Date.now() - from
		const blks = blocks.map((b, i) => {
			let bg = ''
			if (b.tools.length > 1) {
				const parts = split(b), sum = parts.reduce((a, p) => a + p.secs, 0) || 1
				let x = 0
				bg = `;background:linear-gradient(90deg,${parts.map((p) => {
					const a = x
					x += (p.secs / sum) * 100
					return `${toolColor(p.tool)} ${a.toFixed(1)}% ${x.toFixed(1)}%`
				}).join(',')})`
			}
			const label = t('sato.block', { project: b.project.name, tools: toolsOf(b), from: hm.format(b.start), to: hm.format(b.end) })
			return `<button type="button" class="s-blk" data-i="${i}" style="--c:${toolColor(b.tools[0])};left:${pc(b.start - from)};width:${pc(b.end - b.start)};top:${lanes[i] * 14}px${bg}" aria-label="${esc(label)}"></button>`
		}).join('')
		box.innerHTML = `<div class="s-day">
			<div class="s-head"><div>
				<div class="s-lab">${isToday ? esc(t('sato.day.today', { date })) : esc(date)}</div>
				<div class="s-total">${dur(total)}</div>
				<div class="s-sub">${sub.map(esc).join(' · ')}</div>
			</div></div>
			<div class="s-bandwrap"><div class="s-band" style="background:${band(bandValues(blocks, from, length))}"></div>${isToday && nowAt >= 0 && nowAt <= length ? `<div class="s-now" style="left:${pc(nowAt)}"><span>${t('sato.now')}</span></div>` : ''}</div>
			<div class="s-blks" role="group" aria-label="${esc(t('sato.blocksHint'))}" style="height:${blocks.length ? (Math.max(...lanes) + 1) * 14 - 4 : 0}px">${blks}</div>
			<div class="s-axis" aria-hidden="true"><span>00</span><span>03</span><span>06</span><span>09</span><span>12</span><span>15</span><span>18</span><span>21</span><span>24</span></div>
			<p class="s-read" aria-live="polite"></p>
		</div>`
		// The block picked before, if this day still has it; else the latest.
		let i = picked && picked.date === view.date ? blocks.findIndex((b) => b.start === picked.start && b.project.key === picked.key) : -1
		if (i < 0) i = blocks.length - 1
		if (i >= 0) pick(i)
		else box.querySelector('.s-read').innerHTML = readout(-1)

		if (box.dataset.sato) return
		box.dataset.sato = ''
		const at = (e) => e.target.closest?.('.s-blk')
		box.addEventListener('pointerover', (e) => at(e) && pick(Number(at(e).dataset.i)))
		box.addEventListener('focusin', (e) => at(e) && pick(Number(at(e).dataset.i)))
		box.addEventListener('click', (e) => at(e) && pick(Number(at(e).dataset.i)))
		box.addEventListener('keydown', (e) => {
			if (!at(e) || (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight')) return
			e.preventDefault()
			const n = dayState.blocks.length
			// Left and right go through the blocks in the order they started.
			const order = dayState.blocks.map((_, k) => k).sort((a, b) => dayState.blocks[a].start - dayState.blocks[b].start)
			const here = order.indexOf(Number(at(e).dataset.i))
			pick(order[(here + (e.key === 'ArrowRight' ? 1 : -1) + n) % n], true)
		})
		// The "now" line keeps time between refreshes.
		setInterval(() => {
			const line = box.querySelector('.s-now')
			if (!line || !dayState) return
			const now = Date.now() - dayState.from
			if (now <= dayState.length) line.style.left = `${((now / dayState.length) * 100).toFixed(3)}%`
		}, 60000)
	}

	// ---- Projects ----

	let open = null // the project opened in place, by key
	let saying = { key: null, text: '', bad: false } // what the last change to it said

	function projectDetail(p, step, details) {
		const { owned, linked } = details
		const mine = owned.get(p.key)
		const active = p.bars.filter((s) => s > 0).length
		const tools = Object.entries(p.tool_seconds || {}).sort((a, b) => b[1] - a[1])
		const top = tools[0]?.[1] || 1
		const repos = mine ? mine.repos : linked.get(p.key) ?? (repoOf(p.key) ? [repoOf(p.key)] : [])
		let html = `<div class="s-det" data-for="${esc(p.key)}"><div>
			<div class="s-facts">
				<div>${t(step === 7 ? 'sato.p.activeWeeks' : 'sato.p.activeDays')}<b>${active}</b></div>
				<div>${t('dash.col.prompts')}<b>${count(p.prompts)}</b></div>
				<div>${t('projects.lastActive')}<b title="${esc(new Date(p.last_active).toLocaleString(LANG))}">${esc(ago(p.last_active))}</b></div>
			</div>
			<h3>${t('sato.p.tools')}</h3>
			${tools.map(([tool, s]) => `<div class="s-tool" style="--c:${toolColor(tool)}"><span><span class="s-sw"></span> ${esc(toolName(tool))}</span><span class="s-mut s-num">${dur(s)}</span><div class="s-t"><div class="s-f" style="width:${((s / top) * 100).toFixed(1)}%"></div></div></div>`).join('')}
		</div><div>
			<h3>${t('sato.p.repos')}</h3>
			<ul class="s-repos">${repos.map((r) => `<li><a href="https://${esc(r)}" rel="nofollow noopener">${esc(r)}</a>${mine ? `<button type="button" class="s-x" data-remove="${esc(r)}">${t('project.repos.remove')}</button>` : ''}</li>`).join('') || `<li class="s-none">${t('sato.p.reposNone')}</li>`}</ul>`
		if (mine) {
			html += `<form class="s-add fieldrow"><input name="repo" autocomplete="off" spellcheck="false" placeholder="github.com/owner/name" aria-label="${esc(t('project.repos.label'))}" required><button class="btn small">${t('project.repos.add')}</button></form>
				<p class="s-msg${saying.bad ? ' bad' : ''}" role="status"${saying.key === p.key && saying.text ? '' : ' hidden'}>${esc(saying.key === p.key ? saying.text : '')}</p>
				<div class="s-switch"><button type="button" class="s-tg" role="switch" aria-checked="${mine.shown}" aria-labelledby="s-pub-label" data-public></button><div><span id="s-pub-label">${t('project.public')}</span><p>${t(mine.shown ? 'sato.p.on' : 'sato.p.off')}</p></div></div>`
		}
		html += `</div><div class="s-acts"><a class="btn small primary" href="${esc(dashURL(p.key))}">${t('sato.p.open')}</a>${mine ? `<button type="button" class="btn small" data-submit="${esc(p.key)}">${t('submit.button')}</button>` : ''}</div></div>`
		return html
	}

	draw.projects = (details) => {
		const { data, shown, owned } = details
		const box = $$('cards')
		box.classList.add('s-plist')
		if (!shown.length) return void (box.innerHTML = '')
		const step = data.bars.step
		const max = Math.max(1, ...shown.flatMap((p) => p.bars || []))
		const total = data.projects.reduce((a, p) => a + p.engaged_seconds, 0)
		const scale = (s) => (s > 0 ? 0.12 + (0.88 * s) / max : 0)
		const focused = document.activeElement?.closest?.('.s-prow')?.dataset.key
		box.innerHTML = `<div class="s-cols s-colh"><span>${t('common.project')}</span><span>${step === 7 ? t('sato.p.year') : t('sato.p.days', { n: data.bars.bars.length })}</span><span>${t('common.engaged')}</span><span>${owned.size ? t('sato.p.visibility') : ''}</span></div>` +
			shown.map((p) => {
				const repos = details.linked.get(p.key) ?? (repoOf(p.key) ? [repoOf(p.key)] : [])
				const mine = owned.get(p.key)
				const on = open === p.key
				return `<button type="button" class="s-prow s-cols" data-key="${esc(p.key)}" aria-expanded="${on}">
					<span class="s-nm"><b>${esc(p.name)}</b><small>${repos[0] ? esc(repos[0]) + (repos.length > 1 ? ` +${repos.length - 1}` : '') : esc(p.key === p.name ? t('sato.p.noRepo') : p.key)}</small></span>
					<span class="s-pb" style="background:${band((p.bars || []).map(scale))}"></span>
					<span class="s-tm">${dur(p.engaged_seconds)}<small>${t('projects.share', { pct: (total ? Math.round((p.engaged_seconds / total) * 100) : 0) + '%' })}</small></span>
					<span class="s-vis${mine?.shown ? ' pub' : ''}">${mine ? `<i></i>${t(mine.shown ? 'project.public' : 'sato.p.private')}` : ''}</span>
				</button>${on ? projectDetail(p, step, details) : ''}`
			}).join('') +
			`<div class="s-leg"><span>${t('common.less')} ${[0, 0.25, 0.5, 0.75, 1].map((v) => `<i style="background:${v ? ramp(0.12 + 0.88 * v) : 'var(--soft)'}"></i>`).join('')} ${t('common.more')}</span></div>`
		if (focused) box.querySelector(`.s-prow[data-key="${CSS.escape(focused)}"]`)?.focus()

		if (box.dataset.sato) return
		box.dataset.sato = ''
		const redraw = () => last.projects && draw.projects(last.projects)
		// save sends a change to the open project, then shows what the site kept.
		const save = async (key, changes, done) => {
			try {
				const { projects } = await api('/api/projects', { method: 'POST', body: JSON.stringify({ key, ...changes }) })
				const { owned, linked } = last.projects
				for (const p of projects) owned.set(p.key, p), linked.set(p.key, p.repos)
				saying = { key, text: done, bad: false }
				return true
			} catch (err) {
				saying = { key, text: err.message, bad: true }
				return false
			} finally {
				redraw()
			}
		}
		box.addEventListener('click', (e) => {
			const row = e.target.closest('.s-prow')
			if (row) {
				open = open === row.dataset.key ? null : row.dataset.key
				saying = { key: null, text: '', bad: false }
				return redraw()
			}
			const key = e.target.closest('.s-det')?.dataset.for
			const mine = key && last.projects.owned.get(key)
			if (!mine) return
			const sw = e.target.closest('[data-public]')
			if (sw) {
				sw.disabled = true
				return save(key, { public: !mine.shown }, t(mine.shown ? 'project.public.nowOff' : 'project.public.nowOn')).then(() => box.querySelector('[data-public]')?.focus())
			}
			const rm = e.target.closest('[data-remove]')?.dataset.remove
			if (rm) save(key, { repos: mine.repos.filter((r) => r !== rm) }, t('project.repos.removed', { repo: rm }))
		})
		box.addEventListener('submit', async (e) => {
			e.preventDefault()
			const key = e.target.closest('.s-det')?.dataset.for
			const mine = key && last.projects.owned.get(key)
			if (!mine) return
			const input = e.target.querySelector('input')
			e.target.querySelector('button').disabled = true
			const ok = await save(key, { repos: [...mine.repos, input.value] }, t('project.repos.added'))
			const again = box.querySelector('.s-add input')
			if (again && !ok) again.value = input.value
			again?.focus()
		})
	}

	// ---- Profiles ----

	draw.profile = ({ data: p }) => {
		const panel = $$('heatmap').closest('.panel')
		let box = panel.querySelector('.s-year')
		if (!box) {
			box = document.createElement('div')
			box.className = 's-year'
			panel.querySelector('h2').after(box)
		}
		const perDay = new Map(p.days.map((d) => [d.date, d.engaged_seconds]))
		// Weeks from Sunday, the latest holding today, as the year of days does.
		const end = startOfDay(new Date())
		const first = addDays(end, -364 - end.getDay())
		const weeks = []
		for (let d = first; d <= end; d = addDays(d, 7)) {
			let s = 0
			for (let k = 0; k < 7; k++) s += perDay.get(iso(addDays(d, k))) || 0
			weeks.push({ d, s })
		}
		const max = Math.max(0, ...weeks.map((w) => w.s))
		const busiest = weeks.reduce((a, w, i) => (w.s > weeks[a].s ? i : a), 0)
		const label = (i) => t('dash.weekOf', { date: fmtDate.format(weeks[i].d) })
		const months = [0, 13, 26, 39, weeks.length - 1].map((i) => `<span>${weeks[i].d.toLocaleDateString(LANG, { month: 'short' })}</span>`).join('')
		box.innerHTML = `<div class="s-bandwrap"><div class="s-band" tabindex="0" role="slider" aria-label="${esc(t('sato.y.label'))}" aria-valuemin="0" aria-valuemax="${weeks.length - 1}" style="background:${band(weeks.map((w) => (w.s > 0 && max ? 0.15 + (0.85 * w.s) / max : 0)))}"></div><div class="s-mark" hidden></div></div>
			<div class="s-axis" aria-hidden="true">${months}</div>
			<p class="s-read" aria-live="polite"></p>`
		const bandEl = box.querySelector('.s-band'), mark = box.querySelector('.s-mark'), read = box.querySelector('.s-read')
		let at = busiest
		const show = (i, moved) => {
			at = Math.max(0, Math.min(weeks.length - 1, i))
			bandEl.setAttribute('aria-valuenow', String(at))
			bandEl.setAttribute('aria-valuetext', `${label(at)}, ${dur(weeks[at].s)}`)
			mark.hidden = !moved && !max
			mark.style.left = `${(((at + 0.5) / weeks.length) * 100).toFixed(2)}%`
			read.innerHTML = !max ? `<span class="s-mut">${t('sato.y.none')}</span>` : moved ? esc(t('sato.y.week', { week: label(at), time: dur(weeks[at].s) })) : esc(t('sato.y.busiest', { week: label(at), time: dur(weeks[at].s) }))
		}
		show(busiest, false)
		const fromPointer = (e) => {
			const r = bandEl.getBoundingClientRect()
			return Math.floor(((e.clientX - r.left) / r.width) * weeks.length)
		}
		bandEl.addEventListener('pointermove', (e) => show(fromPointer(e), true))
		bandEl.addEventListener('pointerleave', () => show(busiest, false))
		bandEl.addEventListener('keydown', (e) => {
			const step = { ArrowLeft: -1, ArrowRight: 1, Home: -at, End: weeks.length }[e.key]
			if (step == null) return
			e.preventDefault()
			show(at + step, true)
		})
	}
}
