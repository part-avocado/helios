// The homepage's pictures: a sample day on a 24-hour dial of pixels, the
// pixel hills where the hero meets the page, a small activity grid, and the
// sun in the closing band. All of it is sample data, drawn here so the page
// stays light and works with no network.
const SVG = 'http://www.w3.org/2000/svg'
const calm = matchMedia('(prefers-reduced-motion: reduce)').matches

// random returns a function that gives the same numbers in [0, 1) every time for a seed.
function random(seed) {
	return () => {
		seed = (seed + 0x6d2b79f5) | 0
		let x = Math.imul(seed ^ (seed >>> 15), 1 | seed)
		x = (x + Math.imul(x ^ (x >>> 7), 61 | x)) ^ x
		return ((x ^ (x >>> 14)) >>> 0) / 4294967296
	}
}

// The sample day: sessions in hours since midnight, the share of each that
// was engaged, and its tool.
const DAY = [
	{ from: 0.4, to: 1.3, engaged: 0.55, tool: 'claude' },
	{ from: 9.0, to: 10.6, engaged: 0.8, tool: 'claude' },
	{ from: 11.2, to: 12.1, engaged: 0.5, tool: 'cursor' },
	{ from: 13.1, to: 13.9, engaged: 0.7, tool: 'codex' },
	{ from: 16.4, to: 18.3, engaged: 0.75, tool: 'amp' },
	{ from: 20.6, to: 22.8, engaged: 0.6, tool: 'copilot' },
]

function drawDial(box) {
	const N = 31 // cells across
	const C = 14 // a cell's size
	const size = N * C
	const mid = N / 2
	const svg = document.createElementNS(SVG, 'svg')
	svg.setAttribute('viewBox', `0 0 ${size} ${size}`)
	svg.setAttribute('aria-hidden', 'true')
	const el = (name, attrs, parent = svg) => {
		const e = document.createElementNS(SVG, name)
		for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v)
		parent.append(e)
		return e
	}
	const rand = random(7)
	const now = new Date()
	const nowHour = now.getHours() + now.getMinutes() / 60
	const cells = []
	for (let y = 0; y < N; y++) {
		for (let x = 0; x < N; x++) {
			const dx = x + 0.5 - mid, dy = y + 0.5 - mid
			const d = Math.hypot(dx, dy)
			if (d > mid - 0.2) continue
			// The face, square by square, so its edge is a staircase.
			el('rect', { class: 'face', x: x * C, y: y * C, width: C + 0.5, height: C + 0.5 })
			if (d < 9.6 || d > 14.6) continue
			// The hour this square stands for: midnight at the top, clockwise.
			const hour = (((Math.atan2(dx, -dy) / (2 * Math.PI)) * 24) + 24) % 24
			cells.push({ x, y, d, hour, r: rand() })
		}
	}
	// Labels for 00, 06, 12, and 18, inside the ring.
	for (const h of [0, 6, 12, 18]) {
		const a = (h / 24) * 2 * Math.PI
		el('text', { class: 'hour', x: mid * C + Math.sin(a) * 8.2 * C, y: mid * C - Math.cos(a) * 8.2 * C }).textContent = String(h).padStart(2, '0')
	}
	let engagedHours = 0
	for (const s of DAY) engagedHours += (s.to - s.from) * s.engaged
	for (const c of cells) {
		const s = DAY.find((s) => c.hour >= s.from && c.hour < s.to)
		const delay = calm ? 0 : Math.round((c.hour / 24) * 1400 + c.d * 12)
		const style = `animation-delay:${delay}ms;transform-origin:${(c.x + 0.5) * C}px ${(c.y + 0.5) * C}px;--c:var(--t-${s?.tool ?? 'codex'})`
		if (Math.abs(c.hour - nowHour) < 0.22 && c.d > 13.4) {
			el('rect', { class: 'now', x: c.x * C + 2, y: c.y * C + 2, width: C - 4, height: C - 4 })
		} else if (!s) {
			el('rect', { class: 'dot', x: c.x * C + 5.5, y: c.y * C + 5.5, width: 3, height: 3 })
		} else if (c.r < s.engaged) {
			el('rect', { class: 'cell', x: c.x * C + 1.5, y: c.y * C + 1.5, width: C - 3, height: C - 3, style: style + ';fill:var(--c)' })
		} else {
			el('rect', { class: 'cell line-cell', x: c.x * C + 2.5, y: c.y * C + 2.5, width: C - 5, height: C - 5, style })
		}
	}
	// The middle: the time now, and how much of the sample day was engaged.
	const clock = el('text', { class: 'clock', x: mid * C, y: mid * C - 12 })
	const tick = () => (clock.textContent = new Date().toLocaleTimeString(LANG, { hour: '2-digit', minute: '2-digit', hour12: false }))
	tick()
	setInterval(tick, 10000)
	const sub = el('text', { class: 'sub', x: mid * C, y: mid * C + 34 })
	const total = Math.round(engagedHours * 60)
	const show = (m) => (sub.textContent = t('home.dial.today', { time: t('common.hoursShort', { h: Math.floor(m / 60), m: String(m % 60).padStart(2, '0') }) }))
	if (calm) show(total)
	else {
		// It counts up as the day fills in.
		const start = performance.now()
		const step = (ts) => {
			const k = Math.min(1, (ts - start) / 1600)
			show(Math.round(total * (1 - (1 - k) ** 3)))
			if (k < 1) requestAnimationFrame(step)
		}
		requestAnimationFrame(step)
	}
	el('rect', { class: 'tag', x: mid * C - 34, y: mid * C + 56, width: 68, height: 22 })
	el('text', { class: 'tag-text', x: mid * C, y: mid * C + 67 }).textContent = `${DAY.length} ${t('home.dial.sessions')}`
	box.replaceChildren(svg)
}

// The hills: columns of pixels in four layers, each nearer the page's color.
function drawHorizon(svg) {
	const W = 1440, H = 160, P = 8
	const rand = random(42)
	const phase = Array.from({ length: 4 }, () => rand() * 10)
	const height = (x, layer) => {
		const t = x / W
		const wave = Math.sin(t * 7 + phase[layer]) * 0.5 + Math.sin(t * 17 + phase[layer] * 2) * 0.3 + Math.sin(t * 41 + phase[layer]) * 0.2
		return [0.82, 0.6, 0.4, 0.22][layer] * H + wave * [26, 22, 16, 10][layer]
	}
	const parts = []
	for (let layer = 0; layer < 4; layer++) {
		let d = ''
		for (let x = 0; x < W; x += P) {
			const h = Math.round(height(x, layer) / P) * P
			d += `M${x} ${H - h}h${P}v${h}h-${P}z`
			// A few loose pixels above the edge, for a dithered fade.
			if (rand() < 0.35) d += `M${x} ${H - h - P * (1 + Math.floor(rand() * 2))}h${P}v${P}h-${P}z`
		}
		parts.push(`<path class="l${layer + 1}" d="${d}"/>`)
	}
	svg.innerHTML = parts.join('')
}

// Activity, 26 weeks by 7 days, as on a profile.
function drawHeat(box) {
	const rand = random(3)
	let html = ''
	for (let row = 0; row < 7; row++) {
		for (let col = 0; col < 26; col++) {
			const busy = rand() * (0.4 + col / 40) * (row === 0 || row === 6 ? 0.6 : 1)
			html += `<i class="l${busy < 0.18 ? 0 : busy < 0.35 ? 1 : busy < 0.55 ? 2 : busy < 0.75 ? 3 : 4}"></i>`
		}
	}
	box.innerHTML = html
}

// The sun rising behind the closing band: a disc of pixels, with rays.
function drawSun(box) {
	const N = 34, P = 10, mid = N / 2
	let core = '', ray = ''
	for (let y = 0; y < N; y++) {
		for (let x = 0; x < N; x++) {
			const dx = x + 0.5 - mid, dy = y + 0.5 - mid
			const d = Math.hypot(dx, dy)
			const a = Math.atan2(dy, dx)
			if (d < 9) core += `M${x * P} ${y * P}h${P}v${P}h-${P}z`
			else if (d < 16.5 && d > 11 && Math.abs(Math.sin(a * 6)) > 0.8) ray += `M${x * P} ${y * P}h${P}v${P}h-${P}z`
		}
	}
	box.innerHTML = `<svg viewBox="0 0 ${N * P} ${N * P}"><path class="ray" d="${ray}"/><path class="core" d="${core}"/></svg>`
}

const dial = document.getElementById('dial')
if (dial) drawDial(dial)
const horizon = document.getElementById('horizon')
if (horizon) drawHorizon(horizon)
const heat = document.getElementById('mini-heat')
if (heat) drawHeat(heat)
const sun = document.querySelector('.close-sun')
if (sun) drawSun(sun)
