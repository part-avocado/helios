// The homepage's pictures: a sample day as the dashboard shows it, the
// landscapes behind the hero and the closing band, and a small activity grid.
// All of it is sample data, drawn here so the page stays light and works with
// no network.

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
// was engaged, its tool, and its project. The notes beside the card are about
// the first session and the last two.
const DAY = [
	{ from: 0.4, to: 1.3, engaged: 0.55, tool: 'claude', project: 'notes' },
	{ from: 9.0, to: 10.6, engaged: 0.8, tool: 'claude', project: 'cs2-web' },
	{ from: 11.2, to: 12.1, engaged: 0.5, tool: 'cursor', project: 'cs2-web' },
	{ from: 13.1, to: 13.9, engaged: 0.7, tool: 'codex', project: 'notes' },
	{ from: 16.4, to: 18.3, engaged: 0.75, tool: 'amp', project: 'helios' },
	{ from: 20.6, to: 22.8, engaged: 0.6, tool: 'copilot', project: 'helios' },
]
const TOOLS = [
	['claude', 'Claude Code'],
	['cursor', 'Cursor'],
	['codex', 'Codex'],
	['amp', 'Amp'],
	['copilot', 'Copilot'],
]

const minutes = (h) => Math.round(h * 60)
const duration = (h) => t('common.hoursShort', { h: Math.floor(minutes(h) / 60), m: String(minutes(h) % 60).padStart(2, '0') })
const clock = (h) => `${String(Math.floor(minutes(h) / 60)).padStart(2, '0')}:${String(minutes(h) % 60).padStart(2, '0')}`
const pct = (h) => `${((h / 24) * 100).toFixed(2)}%`
const engaged = (s) => (s.to - s.from) * s.engaged

function drawDay(box) {
	const total = DAY.reduce((sum, s) => sum + engaged(s), 0)
	const date = new Date().toLocaleDateString(LANG, { weekday: 'short', month: 'short', day: 'numeric' })
	const lanes = TOOLS.map(([tool, name]) => {
		const pills = DAY.filter((s) => s.tool === tool)
			.map((s) => `<span style="--c:var(--t-${tool});left:${pct(s.from)};width:${pct(s.to - s.from)}"><i style="width:${s.engaged * 100}%"></i></span>`)
			.join('')
		return `<div class="lane"><span>${name}</span><div class="track">${pills}</div></div>`
	}).join('')
	const recent = DAY.slice(-3)
		.reverse()
		.map((s) => `<li style="--c:var(--t-${s.tool})"><i></i><span>${s.project}</span><span class="when">${clock(s.from)}–${clock(s.to)}</span><b>${duration(engaged(s))}</b></li>`)
		.join('')
	box.innerHTML = `<div class="day-head"><div>${t('home.card.today')} · ${date}<div class="day-total">${duration(total)}</div></div><span>${tn('home.card.sessions', DAY.length)}</span></div>
		<div class="lanes"><div class="axis"><span>00</span><span>06</span><span>12</span><span>18</span><span>24</span></div>${lanes}</div>
		<ul class="sessions">${recent}</ul>`
}

// The landscapes: painted with gradients and hills, then ordered-dithered to a
// few levels per channel, so they read like the halftone of a printed photo.
function ridge(w, base, amp, seed) {
	const rand = random(seed)
	const waves = Array.from({ length: 4 }, (_, i) => ({ f: (i + 1) * (0.6 + rand()), p: rand() * 6.28, a: amp / (i + 1.3) }))
	const points = []
	for (let x = 0; x <= w; x += 2) {
		let y = base
		for (const v of waves) y -= Math.sin((x / w) * 6.28 * v.f + v.p) * v.a
		points.push([x, y + (rand() - 0.5) * amp * 0.06])
	}
	return points
}
function fill(ctx, points, h, style, from = 0, to = ctx.canvas.width) {
	ctx.beginPath()
	ctx.moveTo(from, h)
	for (const [x, y] of points) ctx.lineTo(x, y)
	ctx.lineTo(to, h)
	ctx.closePath()
	ctx.fillStyle = style
	ctx.fill()
}
function gradient(ctx, y0, y1, stops) {
	const g = ctx.createLinearGradient(0, y0, 0, y1)
	for (const [at, color] of stops) g.addColorStop(at, color)
	return g
}
function glow(ctx, x, y, r, color) {
	const g = ctx.createRadialGradient(x, y, 0, x, y, r)
	g.addColorStop(0, color)
	g.addColorStop(1, 'rgb(255 255 255 / 0)')
	ctx.fillStyle = g
	ctx.fillRect(0, 0, ctx.canvas.width, ctx.canvas.height)
}

const SCENES = {
	// Light: a cove between two headlands that slope down into the sea, under a white sky.
	cove(ctx, w, h) {
		ctx.fillStyle = '#fff'
		ctx.fillRect(0, 0, w, h)
		glow(ctx, w * 0.5, h * 0.5, w * 0.45, 'rgb(255 214 160 / 0.5)')
		const sea = h * 0.56
		ctx.fillStyle = gradient(ctx, sea, h, [[0, '#8fd6cf'], [0.5, '#2c9aa0'], [1, '#d9cfa8']])
		ctx.fillRect(0, sea, w, h)
		const side = Math.max(w * 0.22, (w - 760) / 2)
		const headland = (seed, flip) => {
			const rand = random(seed), points = []
			for (let x = 0; x <= side; x += 2) {
				const k = x / side // 0 at the page's edge, 1 at the tip in the water
				const y = h * 0.42 + k ** 1.6 * (sea - h * 0.42 + 6) + Math.sin(k * 23 + seed) * h * 0.012 + (rand() - 0.5) * h * 0.012
				points.push([flip ? w - x : x, y])
			}
			return points
		}
		// Under the water, each headland's rock slopes back toward the shore along a ragged edge.
		const shelf = (seed, flip) => {
			const rand = random(seed + 1), points = []
			for (let y = sea; y <= h; y += 3) {
				const k = (y - sea) / (h - sea)
				const x = side * (1 - 0.55 * k ** 0.8) + (rand() - 0.5) * side * 0.06 + Math.sin(k * 19 + seed) * side * 0.03
				points.push([flip ? w - x : x, y])
			}
			return points
		}
		const rock = gradient(ctx, h * 0.4, h, [[0, '#6f8f4e'], [0.18, '#a9b38d'], [0.45, '#d2ccb6'], [1, '#8d8a77']])
		for (const [seed, flip] of [[3, false], [9, true]]) {
			const edge = flip ? w : 0
			ctx.beginPath()
			ctx.moveTo(edge, h)
			for (const [x, y] of headland(seed, flip)) ctx.lineTo(x, y)
			for (const [x, y] of shelf(seed, flip)) ctx.lineTo(x, y)
			ctx.closePath()
			ctx.fillStyle = rock
			ctx.fill()
		}
		// The sea washes over what is below its surface.
		ctx.fillStyle = gradient(ctx, sea, h, [[0, 'rgb(60 170 172 / 0.15)'], [0.35, 'rgb(44 154 160 / 0.55)'], [1, 'rgb(217 207 168 / 0.4)']])
		ctx.fillRect(0, sea, w, h - sea)
		fill(ctx, ridge(w, h * 0.95, h * 0.04, 5), h, '#ece3c7')
	},
	// Light, for the closing band: a canyon in warm haze.
	canyon(ctx, w, h) {
		ctx.fillStyle = '#fff'
		ctx.fillRect(0, 0, w, h)
		glow(ctx, w * 0.5, h * 0.3, w * 0.55, 'rgb(255 205 130 / 0.7)')
		fill(ctx, ridge(w, h * 0.5, h * 0.12, 4), h, gradient(ctx, h * 0.4, h, [[0, '#f2c9a0'], [1, '#e0a47a']]))
		fill(ctx, ridge(w, h * 0.68, h * 0.14, 8), h, gradient(ctx, h * 0.5, h, [[0, '#d9875a'], [1, '#a8522e']]))
		fill(ctx, ridge(w, h * 0.88, h * 0.09, 15), h, gradient(ctx, h * 0.7, h, [[0, '#8c3f22'], [1, '#5a2614']]))
	},
	// Dark: dusk over the hills, with the first stars.
	dusk(ctx, w, h) {
		ctx.fillStyle = gradient(ctx, 0, h, [[0, '#0b0d1a'], [0.55, '#2a2350'], [0.74, '#a8566a'], [0.84, '#f3a66b']])
		ctx.fillRect(0, 0, w, h)
		const rand = random(77)
		ctx.fillStyle = '#fff'
		for (let i = 0; i < w * 0.35; i++) {
			const y = rand() * h * 0.55
			ctx.globalAlpha = 0.25 + rand() * 0.75 * (1 - y / (h * 0.55))
			ctx.fillRect(rand() * w, y, 1, 1)
		}
		ctx.globalAlpha = 1
		fill(ctx, ridge(w, h * 0.82, h * 0.07, 12), h, '#3b2c52')
		fill(ctx, ridge(w, h * 0.89, h * 0.06, 14), h, '#1d1830')
		fill(ctx, ridge(w, h * 0.96, h * 0.04, 16), h, '#0b0d1a')
	},
}
const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5].map((v) => (v + 0.5) / 16)
function dither(ctx, w, h, levels) {
	const img = ctx.getImageData(0, 0, w, h)
	const d = img.data, top = levels - 1
	for (let y = 0; y < h; y++) {
		for (let x = 0; x < w; x++) {
			const limit = BAYER[(y & 3) * 4 + (x & 3)], i = (y * w + x) * 4
			for (let c = 0; c < 3; c++) {
				const v = (d[i + c] / 255) * top, low = Math.floor(v)
				d[i + c] = (Math.min(top, low + (v - low > limit ? 1 : 0)) / top) * 255
			}
		}
	}
	ctx.putImageData(img, 0, 0)
}
// Which scene each canvas shows, by theme.
const PICK = { hero: ['cove', 'dusk'], close: ['canyon', 'dusk'] }
function paint(canvas) {
	const Q = new URLSearchParams(location.search), DOT = +(Q.get('dot') || 1), LV = +(Q.get('lv') || 5) // SCRATCH
	const w = Math.round(canvas.clientWidth / DOT), h = Math.round(canvas.clientHeight / DOT)
	if (!w || !h) return
	const dark = document.documentElement.dataset.theme !== 'light'
	const scene = PICK[canvas.dataset.scene][dark ? 1 : 0]
	if (canvas.width === w && canvas.height === h && canvas.dataset.drawn === scene) return
	canvas.width = w
	canvas.height = h
	canvas.dataset.drawn = scene
	const ctx = canvas.getContext('2d', { willReadFrequently: Q.get('gpu') !== '1' })
	SCENES[scene](ctx, w, h)
	dither(ctx, w, h, LV)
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

const day = document.getElementById('day')
if (day) drawDay(day)
const heat = document.getElementById('mini-heat')
if (heat) drawHeat(heat)
{ // SCRATCH: switches for finding the scroll flicker
	const Q = new URLSearchParams(location.search), css = []
	if (Q.get('glass') === '0') css.push('* { backdrop-filter: none !important; -webkit-backdrop-filter: none !important; }')
	if (Q.get('mask') === '0') css.push('.scene { mask-image: none !important; -webkit-mask-image: none !important; }')
	if (Q.get('pix') === '0') css.push('.scene { image-rendering: auto !important; }')
	if (Q.get('scene') === '0') css.push('.scene { display: none !important; }')
	if (css.length) document.head.append(Object.assign(document.createElement('style'), { textContent: css.join('\n') }))
}
const scenes = document.querySelectorAll('canvas.scene')
const paintAll = () => scenes.forEach(paint)
paintAll()
// Repaint when the canvas changes size, and when the visitor switches theme.
let pending = 0
new ResizeObserver(() => {
	cancelAnimationFrame(pending)
	pending = requestAnimationFrame(paintAll)
}).observe(document.body)
new MutationObserver(paintAll).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
