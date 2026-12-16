// Product: what the look draws that CSS alone can't. theme.js loads this
// before the page's own scripts when <html data-look="product">, so it only
// registers listeners. Each page fires helios:render with what it just drew
// (dashboard, projects, profile, review, settings), and this dresses that up:
// numbers roll to their new value, bars and meters grow in turn when their
// shape changes, the dashboard's day becomes overlapping work blocks in lanes
// with a faint striped band where two run at once, and a public profile gets
// its week as lanes. Everything here reads the page's answer and changes
// nothing it sends. With reduced motion the same things are drawn, still.
;(() => {
	'use strict'
	const root = document.documentElement
	if (root.dataset.look !== 'product') return
	const reduce = matchMedia('(prefers-reduced-motion: reduce)')
	const $ = (id) => document.getElementById(id)
	const lang = () => (typeof LANG === 'string' ? LANG : 'en')
	const escape = (s) => String(s).replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`)
	const time = (secs) => {
		if (typeof dur === 'function') return dur(secs)
		const m = Math.round(secs / 60)
		return m < 60 ? `${m}m` : `${Math.floor(m / 60)}h ${String(m % 60).padStart(2, '0')}m`
	}
	const tip = (title, body, hint = '') => ` data-tip="${escape(title)}" data-body="${escape(body)}" data-hint="${escape(hint)}"`

	// The look's own words, in the languages the site has.
	const WORDS = {
		en: {
			activeToday: 'Active today', activeOn: 'Active · {date}', blocks_one: '1 work block', blocks_other: '{n} work blocks',
			parallel: '{t} in parallel, counted once', solid: 'Solid part = active time', twoAtOnce: 'Overlapping blocks, counted once',
			alongside: 'alongside {tools}', onlyProject: 'Only this project', showAll: 'Show all', on: '{tool} on {project}',
			toolsMore: 'Overlapping time counts once in the total.', thisWeek: 'This week', today: 'Today', yesterday: 'Yesterday',
			hover: 'Hover a block', running: 'running now', noWeek: 'Nothing in the last 7 days.', clickProject: 'Only this project', unknown: 'Unknown tool',
		},
		ja: {
			activeToday: '今日のアクティブ', activeOn: 'アクティブ · {date}', blocks_one: '作業ブロック 1 件', blocks_other: '作業ブロック {n} 件',
			parallel: '並行 {t}（一度だけ数えます）', solid: '塗りつぶし部分 = アクティブ時間', twoAtOnce: '重なったブロック（一度だけ数えます）',
			alongside: '{tools} と同時', onlyProject: 'このプロジェクトだけ', showAll: 'すべて表示', on: '{project} で {tool}',
			toolsMore: '重なった時間は合計で一度だけ数えます。', thisWeek: '今週', today: '今日', yesterday: '昨日',
			hover: 'ブロックにカーソルを合わせる', running: '実行中', noWeek: '過去 7 日間の記録はありません。', clickProject: 'このプロジェクトだけ', unknown: '不明なツール',
		},
	}
	const w = (key, params = {}) => {
		const text = WORDS[lang()]?.[key] ?? WORDS.en[key]
		return text.replace(/\{(\w+)\}/g, (all, k) => (k in params ? params[k] : all))
	}
	const wn = (key, n) => w(n === 1 ? key + '_one' : key + '_other', { n })

	const TOOLS = { 'claude-code': 'Claude Code', cursor: 'Cursor', codex: 'Codex', amp: 'Amp', copilot: 'GitHub Copilot', opencode: 'OpenCode', antigravity: 'Antigravity', fx: 'fx', 'pi-durable': 'Pi Durable', vibe: 'Mistral Vibe', gemini: 'Gemini CLI', qwen: 'Qwen Code', windsurf: 'Windsurf', cline: 'Cline', zed: 'Zed', trae: 'Trae', kiro: 'Kiro', junie: 'Junie', kilo: 'Kilo Code', augment: 'Augment', droid: 'Factory Droid', qoder: 'Qoder', crush: 'Crush', devin: 'Devin' }
	const toolName = (t) => TOOLS[t] || (t === 'unknown' || !t ? w('unknown') : t)
	const toolColor = (t) => `var(--t-${t === 'claude-code' ? 'claude' : String(t || '').replace(/[^a-z0-9-]/gi, '')}, var(--faint))`
	const clock = (ms) => new Date(ms).toLocaleTimeString(lang(), { hour: '2-digit', minute: '2-digit' })

	// ---------- Rolling numbers ----------
	// Each digit is a column of 0 to 9 that slides to its new place; the rest
	// of the text stays put. The page wrote the new text; we roll to it from
	// the last text we showed, when the two have the same shape.
	const DIGITS = Array.from({ length: 10 }, (_, i) => `<span>${i}</span>`).join('')
	const shown = new WeakMap()
	function roll(el) {
		// Still our own columns (the page drew nothing new into it): read the text they stand for.
		const text = el.querySelector(':scope > .pd-roll') ? el.firstElementChild.textContent : el.textContent
		const before = shown.get(el)
		shown.set(el, text)
		if (!/\d/.test(text) || before === text) return
		const from = before && before.replace(/\d/g, '0') === text.replace(/\d/g, '0') ? before.replace(/\D/g, '') : ''
		const to = text.replace(/\D/g, '')
		let k = 0
		el.innerHTML = `<span class="pd-sr">${escape(text)}</span><span class="pd-roll" aria-hidden="true">` +
			[...text].map((c) => (/\d/.test(c) ? `<span class="d"><span style="--n:${from ? from[k++] : 0}">${DIGITS}</span></span>` : `<span class="s">${escape(c)}</span>`)).join('') + '</span>'
		if (reduce.matches) return el.querySelectorAll('.d > span').forEach((c, i) => c.style.setProperty('--n', to[i]))
		requestAnimationFrame(() => requestAnimationFrame(() => el.querySelectorAll('.d > span').forEach((c, i) => c.style.setProperty('--n', to[i]))))
	}

	// ---------- Growing bars and meters ----------
	// They grow, in turn, only when what they show changes shape (another
	// range, project, or day), not on each quiet refresh.
	const shapes = new WeakMap()
	function grow(box, shape, step = 12) {
		if (!box || shapes.get(box) === shape) return
		shapes.set(box, shape)
		if (reduce.matches) return
		box.classList.remove('pd-grow')
		;[...box.children].forEach((c, i) => c.style.setProperty('--d', `${Math.min(i * step, 360)}ms`))
		void box.offsetWidth
		box.classList.add('pd-grow')
	}

	// ---------- Lanes ----------
	// Blocks that run at the same time go in separate lanes: each takes the
	// first lane free at its start.
	function lanes(list) {
		const ends = []
		const lane = list.map((b) => {
			let l = ends.findIndex((e) => e <= b.from)
			if (l < 0) l = ends.length
			ends[l] = b.to
			return l
		})
		return { lane, n: Math.max(1, ends.length) }
	}
	// The stretches where two or more blocks run at once, merged.
	function overlaps(list) {
		const spans = []
		list.forEach((a, i) => list.slice(i + 1).forEach((b) => {
			const f = Math.max(a.from, b.from), t = Math.min(a.to, b.to)
			if (t > f) spans.push([f, t])
		}))
		return merge(spans)
	}
	function merge(spans) {
		const out = []
		for (const [a, b] of spans.sort((x, y) => x[0] - y[0])) {
			if (out.length && a <= out.at(-1)[1]) out.at(-1)[1] = Math.max(out.at(-1)[1], b)
			else out.push([a, b])
		}
		return out
	}
	const total = (spans) => spans.reduce((s, [a, b]) => s + b - a, 0)
	const partners = (b, list) => list.filter((o) => o !== b && o.from < b.to && o.to > b.from)
	const label = (b) => b.tools.map(toolName).join(' + ')

	// ---------- The dashboard ----------
	let dashSeen = false
	function dashboard(data) {
		document.body.classList.toggle('pd-in', !dashSeen)
		dashSeen = true
		for (const id of ['s-total', 's-today', 's-streak', 's-prompts', 's-tokens']) $(id) && roll($(id))
		drawDay(data)

		const bars = $('bars')
		grow(bars, `${data.bars?.step}:${data.bars?.bars?.map((b) => b.date + b.engaged_seconds).join()}:${data.project?.key || ''}`)
		// The busiest hour keeps the accent; the rest are quiet.
		const hours = $('hours')
		if (hours) {
			const max = Math.max(0, ...data.hours.map((h) => h.engaged_seconds))
			;[...hours.children].forEach((c, i) => c.classList.toggle('pk', max > 0 && data.hours[i]?.engaged_seconds === max))
			grow(hours, data.hours.map((h) => h.engaged_seconds).join() + (data.project?.key || ''), 10)
		}
		// Each tool's meter in its own color, and a word when they ran side by side.
		const tools = $('tools')
		if (tools) {
			;[...tools.querySelectorAll('.row')].forEach((r, i) => data.tools[i] && r.style.setProperty('--c', toolColor(data.tools[i].tool)))
			grow(tools, data.tools.map((x) => x.tool + x.engaged_seconds).join() + (data.project?.key || ''), 50)
			let note = tools.nextElementSibling
			const more = data.tools.reduce((s, x) => s + x.engaged_seconds, 0) > data.engaged_seconds + 60
			if (more && !note?.classList.contains('pd-note')) tools.insertAdjacentHTML('afterend', `<p class="pd-note"></p>`), (note = tools.nextElementSibling)
			if (note?.classList.contains('pd-note')) note.hidden = !more, (note.textContent = w('toolsMore'))
		}
		// The project rows say what a click does, on hover and keyboard focus.
		for (const tr of document.querySelectorAll('#projects tr.pick')) {
			const td = tr.firstElementChild
			if (!td || td.querySelector('.pd-act')) continue
			td.insertAdjacentHTML('beforeend', `<span class="pd-act" aria-hidden="true">${escape(tr.classList.contains('sel') ? w('showAll') : w('onlyProject'))}</span>`)
		}
	}

	// drawDay redraws the day as lanes of work blocks on one 24-hour track:
	// blocks that overlap sit in their own rows, a faint striped band marks
	// the time two ran at once, and the day's total counts it once.
	function drawDay(data) {
		const box = $('day'), view = data.day
		if (!box || !view) return
		const from = localDayStart(view.date), length = 864e5
		const blocks = view.blocks.map((b) => ({ ...b, from: Math.max(b.start, from), to: Math.min(Math.max(b.end, b.start + 60000), from + length), tools: b.tools?.length ? b.tools : ['unknown'] }))
			.sort((a, b) => a.from - b.from)
		const { lane, n } = lanes(blocks)
		const both = overlaps(blocks)
		const pc = (ms) => `${(((ms - from) / length) * 100).toFixed(3)}%`
		const today = view.date === data.today
		const live = today ? Date.now() : 0
		const order = Object.keys(TOOLS)
		const used = [...new Set(blocks.flatMap((b) => b.tools))].sort((a, b) => (order.indexOf(a) + 1 || 99) - (order.indexOf(b) + 1 || 99))
		const date = new Date(from).toLocaleDateString(lang(), { weekday: 'short', month: 'short', day: 'numeric' })
		const bands = both.map(([a, b]) => `<i class="pd-ovl" style="left:${pc(a)};width:${pc(from + b - a)}"></i>`).join('')
		const pills = blocks.map((b, i) => {
			const share = b.end > b.start ? Math.min(1, b.engaged_seconds / ((b.end - b.start) / 1000)) : 1
			const with_ = partners(b, blocks)
			const running = live && live - b.end < 5 * 60000
			const title = b.project?.name ? w('on', { tool: label(b), project: b.project.name }) : label(b)
			const body = `${clock(b.start)}–${clock(b.end)} · ${time(b.engaged_seconds)}${with_.length ? ' · ' + w('alongside', { tools: [...new Set(with_.flatMap((o) => o.tools))].map(toolName).join(', ') }) : ''}`
			return `<button type="button" class="pd-blk${running ? ' live' : ''}" style="--c:${toolColor(b.tools[0])};--l:${lane[i]};--e:${(share * 100).toFixed(1)}%;--d:${i * 30}ms;left:${pc(b.from)};width:${pc(from + b.to - b.from)}"${b.project?.key ? ` data-project="${escape(b.project.key)}"` : ''}${tip(title, body, b.project?.key ? w('clickProject') : '')}><span class="pd-sr">${escape(title)}, ${escape(body)}</span></button>`
		}).join('')
		const list = blocks.slice().reverse().map((b) => {
			const with_ = partners(b, blocks)
			return `<li style="--c:${toolColor(b.tools[0])}"><i></i><span>${escape(b.project?.name || '')}<small> · ${escape(label(b))}${with_.length ? ' · ' + escape(w('alongside', { tools: [...new Set(with_.flatMap((o) => o.tools))].map(toolName).join(', ') })) : ''}</small></span><span class="when">${clock(b.start)}–${clock(b.end)}</span><b>${time(b.engaged_seconds)}</b></li>`
		}).join('')
		const hint = [wn('blocks', blocks.length), both.length ? w('parallel', { t: time(total(both) / 1000) }) : ''].filter(Boolean).join(' · ')
		const key = used.map((t) => `<span><i style="background:${toolColor(t)}"></i>${escape(toolName(t))}</span>`).join('') +
			(both.length ? `<span><i class="pd-hatch"></i>${escape(w('twoAtOnce'))}</span>` : '')
		const prev = box.querySelector('.pd-day-total')
		const prevText = prev ? shown.get(prev) : undefined
		box.innerHTML = `<div class="pd-day">
			<div class="pd-day-num"><div class="pd-lab">${escape(today ? w('activeToday') : w('activeOn', { date }))}</div><div class="pd-day-total">${time(view.engaged_seconds)}</div><div class="pd-hint">${escape(hint)}</div></div>
			<div class="pd-track-wrap"><div class="pd-track${shapes.get(box) === view.date + blocks.length ? '' : ' pd-grow'}" style="--n:${n}">${bands}${pills}${live && live > from && live < from + length ? `<i class="pd-now" style="left:${pc(live)}"></i>` : ''}</div>
			<div class="pd-ticks"><span>0:00</span><span>6:00</span><span>12:00</span><span>18:00</span><span>24:00</span></div>
			<div class="pd-key">${key}<span class="pd-solid">${escape(w('solid'))}</span></div></div>
		</div><ul class="sessions">${list}</ul>`
		shapes.set(box, view.date + blocks.length)
		if (reduce.matches) box.querySelector('.pd-track')?.classList.remove('pd-grow')
		const num = box.querySelector('.pd-day-total')
		if (prevText !== undefined) shown.set(num, prevText)
		roll(num)
	}
	const localDayStart = (iso) => new Date(...iso.split('-').map((x, i) => Number(x) - (i === 1 ? 1 : 0))).getTime()

	// ---------- A public profile: its week, as lanes ----------
	function profile(data) {
		for (const id of ['s-total', 's-week', 's-streak', 's-days']) $(id) && roll($(id))
		if (!Array.isArray(data.week)) return
		let panel = $('pd-week')
		if (!panel) {
			const heat = $('heatmap')?.closest('.panel')
			if (!heat) return
			heat.insertAdjacentHTML('afterend', `<section class="panel wide" id="pd-week" aria-labelledby="pd-week-h"><h2><span id="pd-week-h"></span><small class="pd-read" aria-live="polite"></small></h2><div class="pd-week"></div><div class="pd-key"></div></section>`)
			panel = $('pd-week')
			const read = panel.querySelector('.pd-read')
			const say = (e) => {
				const el = e.target.closest?.('.pd-wb')
				read.textContent = el ? el.dataset.read : w('hover')
			}
			panel.addEventListener('pointerover', say)
			panel.addEventListener('focusin', say)
			panel.addEventListener('pointerleave', () => (read.textContent = w('hover')))
		}
		panel.querySelector('#pd-week-h').textContent = w('thisWeek')
		panel.querySelector('.pd-read').textContent = w('hover')
		const now = new Date()
		const day0 = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
		const blocks = data.week.map((b) => ({ ...b, tools: b.tools?.length ? b.tools : ['unknown'] }))
		let anyOverlap = false
		const rows = Array.from({ length: 7 }, (_, k) => {
			const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() - k)
			const from = d.getTime(), to = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1).getTime()
			const list = blocks.filter((b) => b.start < to && b.end > from).map((b) => ({ ...b, from: Math.max(b.start, from), to: Math.min(Math.max(b.end, b.start + 60000), to) }))
			const { lane, n } = lanes(list)
			if (overlaps(list).length) anyOverlap = true
			// Active time counted once: the union of each block's active part, within the day.
			const active = merge(list.map((b) => {
				const share = b.end > b.start ? Math.min(1, b.engaged_seconds / ((b.end - b.start) / 1000)) : 1
				return [b.from, b.from + (b.to - b.from) * share]
			}))
			const name = k === 0 ? w('today') : k === 1 ? w('yesterday') : d.toLocaleDateString(lang(), { day: 'numeric', weekday: 'short' })
			const pc = (ms) => `${(((ms - from) / (to - from)) * 100).toFixed(3)}%`
			const pills = list.map((b, j) => {
				const share = b.end > b.start ? Math.min(1, b.engaged_seconds / ((b.end - b.start) / 1000)) : 1
				const with_ = partners(b, list)
				const read = [b.project ? w('on', { tool: label(b), project: b.project }) : label(b), `${clock(b.start)}–${clock(b.end)}`, with_.length ? w('alongside', { tools: [...new Set(with_.flatMap((o) => o.tools))].map(toolName).join(', ') }) : ''].filter(Boolean).join(' · ')
				return `<span class="pd-wb" tabindex="0" role="img" aria-label="${escape(read)}" data-read="${escape(read)}" style="--c:${toolColor(b.tools[0])};--l:${lane[j]};--e:${(share * 100).toFixed(1)}%;--d:${k * 40 + j * 20}ms;left:${pc(b.from)};width:${pc(from + b.to - b.from)}"${tip(read, time(b.engaged_seconds))}></span>`
			}).join('')
			const bands = overlaps(list).map(([a, b]) => `<i class="pd-ovl" style="left:${pc(a)};width:${pc(from + b - a)}"></i>`).join('')
			return `<div class="pd-wrow"><span class="pd-wday">${escape(name)}</span><div class="pd-wt" style="--n:${n}">${bands}${pills}</div><b>${list.length ? time(total(active) / 1000) : '–'}</b></div>`
		})
		const box = panel.querySelector('.pd-week')
		box.innerHTML = blocks.some((b) => b.end > day0 - 6 * 864e5) ? rows.join('') + `<div class="pd-ticks pd-wticks"><span>0:00</span><span>6:00</span><span>12:00</span><span>18:00</span><span>24:00</span></div>` : `<p class="muted">${escape(w('noWeek'))}</p>`
		panel.querySelector('.pd-key').innerHTML = `<span><i class="pd-solid-key"></i>${escape(w('solid'))}</span>` + (anyOverlap ? `<span><i class="pd-hatch"></i>${escape(w('twoAtOnce'))}</span>` : '')
		grow(box, data.week.map((b) => b.start).join(), 0)
	}

	// ---------- Projects: the cards come in, in turn ----------
	function projects() {
		const cards = $('cards')
		if (!cards) return
		;[...cards.children].forEach((c, i) => c.style.setProperty('--i', Math.min(i, 16)))
	}

	// ---------- The range control's sliding thumb ----------
	function thumbs() {
		for (const seg of document.querySelectorAll('.seg')) {
			if (seg.querySelector('.pd-thumb')) continue
			seg.classList.add('pd-seg')
			seg.insertAdjacentHTML('afterbegin', '<span class="pd-thumb" aria-hidden="true"></span>')
			const thumb = seg.firstElementChild
			const place = () => {
				const on = seg.querySelector('button[aria-pressed="true"]')
				// Set only on a change: the observer below sees every write to hidden, even of the same value.
				const hide = !on || !on.offsetWidth
				if (thumb.hidden !== hide) thumb.hidden = hide
				if (hide) return
				thumb.style.width = `${on.offsetWidth}px`
				thumb.style.transform = `translateX(${on.offsetLeft}px)`
			}
			// No slide on the first placing, only when the choice changes.
			thumb.style.transition = 'none'
			place()
			requestAnimationFrame(() => (thumb.style.transition = ''))
			new MutationObserver(place).observe(seg, { subtree: true, attributes: true, attributeFilter: ['aria-pressed', 'hidden'] })
			new ResizeObserver(place).observe(seg)
		}
	}

	document.addEventListener('helios:render', (e) => {
		const { page, data } = e.detail || {}
		try {
			if (page === 'dashboard' && data) dashboard(data)
			else if (page === 'profile' && data) profile(data)
			else if (page === 'projects') projects()
			thumbs()
		} catch (err) {
			// A look must never break the page under it.
			console.error('product look:', err)
		}
	})
	// On a phone the bar's pages scroll sideways (product.css); mark them while more lie past the right edge, which fades it.
	const navMore = () => {
		const links = document.querySelector('.nav .links')
		if (!links) return
		const mark = () => links.classList.toggle('pd-more', links.scrollLeft + links.clientWidth < links.scrollWidth - 1)
		links.addEventListener('scroll', mark, { passive: true })
		const resized = new ResizeObserver(mark)
		resized.observe(links)
		for (const a of links.children) resized.observe(a)
	}
	const ready = () => {
		thumbs()
		navMore()
	}
	if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', ready)
	else ready()
})()
