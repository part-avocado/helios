// Shared behavior: OS tabs that pick the visitor's OS, and copy buttons.
function initTabs(root = document) {
	for (const box of root.querySelectorAll('[data-tabs]')) {
		const buttons = [...box.querySelectorAll('.tabs button')]
		const select = (name) => {
			for (const b of buttons) b.setAttribute('aria-selected', String(b.dataset.tab === name))
			for (const p of box.querySelectorAll('.tab-panel')) p.hidden = p.dataset.tab !== name
		}
		for (const b of buttons) b.addEventListener('click', () => select(b.dataset.tab))
		const platform = (navigator.userAgentData?.platform || navigator.platform || navigator.userAgent).toLowerCase()
		select(box.dataset.default || (platform.includes('win') ? 'windows' : platform.includes('mac') ? 'mac' : 'linux'))
	}
}
initTabs()

// ready takes the loading screen off the page, once its first numbers have
// arrived or failed to.
function ready() {
	const el = document.getElementById('loader')
	if (!el || 'done' in el.dataset) return
	el.dataset.done = ''
	setTimeout(() => el.remove(), 300)
}

// Copy buttons copy the command next to them, including ones added to the page later.
document.addEventListener('click', async (e) => {
	const btn = e.target.closest?.('.copy')
	if (!btn) return
	const text = btn.parentElement.querySelector('pre, code').textContent
	try {
		await navigator.clipboard.writeText(text)
		btn.textContent = t('common.copied')
	} catch {
		btn.textContent = t('common.selectAndCopy')
	}
	setTimeout(() => (btn.textContent = t('common.copy')), 1500)
})

// Docs: highlight the sidebar link of the section in view.
const links = [...document.querySelectorAll('.docs aside a[href^="#"]')]
if (links.length) {
	const byId = new Map(links.map((a) => [a.getAttribute('href').slice(1), a]))
	const observer = new IntersectionObserver(
		(entries) => {
			for (const e of entries) {
				if (!e.isIntersecting) continue
				for (const a of links) a.classList.remove('active')
				byId.get(e.target.id)?.classList.add('active')
			}
		},
		{ rootMargin: '-80px 0px -70% 0px' },
	)
	for (const id of byId.keys()) {
		const el = document.getElementById(id)
		if (el) observer.observe(el)
	}
}

// Docs on a phone: the contents start folded and fold again once a link in
// them is chosen, and a button back to the top shows once they have scrolled
// out of view. On a wide screen they stay open beside the page.
const contents = document.querySelector('.doc-toc')
if (contents) {
	const phone = matchMedia('(max-width: 700px)') // the width the contents move above the page at, in style.css
	const fold = () => (contents.open = !phone.matches)
	fold()
	phone.addEventListener('change', fold)
	contents.addEventListener('click', (e) => {
		if (phone.matches && e.target.closest('a')) contents.open = false
	})
	const toTop = document.querySelector('.to-top')
	new IntersectionObserver(([e]) => (toTop.hidden = e.isIntersecting)).observe(contents.closest('aside'))
}

// Docs: search. Each heading starts a section, and typing lists the sections
// that hold every word typed, the ones that name it in their heading first.
// ⌘K or Ctrl K opens it.
const search = document.getElementById('doc-search')
if (search) {
	const results = document.getElementById('doc-results')
	const toc = document.querySelector('.doc-toc')
	const mac = /mac|iphone|ipad/i.test(navigator.userAgentData?.platform || navigator.platform || '')
	search.nextElementSibling.textContent = mac ? '⌘K' : 'Ctrl K'
	const sections = []
	let anchor = ''
	let chapter = ''
	for (const el of document.querySelectorAll('.docs article > *')) {
		if (/^H[1-3]$/.test(el.tagName)) {
			if (el.id) anchor = el.id
			const title = el.textContent.trim()
			sections.push({ title, id: anchor, chapter: el.tagName === 'H3' ? chapter : '', text: '' })
			if (el.tagName === 'H2') chapter = title
		} else if (sections.length) {
			sections.at(-1).text += ' ' + el.textContent.replace(/\s+/g, ' ')
		}
	}
	const esc = (t) => t.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`)
	const mark = (t, words) => esc(t).replace(new RegExp(`(${words.map((w) => esc(w).replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})`, 'gi'), '<mark>$1</mark>')
	// snippet is the text around a word typed, cut at whole words.
	const snippet = (text, words) => {
		text = text.trim()
		const lower = text.toLowerCase()
		// The first word typed that the text holds, since people type the word they care about first.
		const hit = words.map((w) => lower.indexOf(w)).find((i) => i >= 0) ?? -1
		if (hit < 50) return text.slice(0, 140).replace(/\s+\S*$/, '') + (text.length > 140 ? '…' : '')
		const from = text.lastIndexOf(' ', hit - 30) + 1
		const cut = text.slice(from, from + 140)
		return '…' + (from + 140 < text.length ? cut.replace(/\s+\S*$/, '') + '…' : cut)
	}
	let picked = 0
	const pick = (i) => {
		const all = [...results.querySelectorAll('a')]
		picked = Math.max(0, Math.min(i, all.length - 1))
		all.forEach((a, j) => a.setAttribute('aria-selected', String(j === picked)))
		all[picked]?.scrollIntoView({ block: 'nearest' })
	}
	const show = () => {
		const words = search.value.toLowerCase().split(/\s+/).filter(Boolean)
		results.hidden = !words.length
		toc.hidden = !!words.length
		if (!words.length) return
		const found = sections
			.map((s) => ({ ...s, score: words.every((w) => (s.title + s.text).toLowerCase().includes(w)) ? words.filter((w) => s.title.toLowerCase().includes(w)).length + 1 : 0 }))
			.filter((s) => s.score)
			.sort((a, b) => b.score - a.score)
			.slice(0, 12)
		results.innerHTML = found.length
			? `<p class="count">${tn('docs.section', found.length)}</p>` +
				found.map((s) => `<a href="#${esc(s.id)}" role="option">${s.chapter ? `<span>${esc(s.chapter)}</span>` : ''}<b>${mark(s.title, words)}</b><small>${mark(snippet(s.text, words), words)}</small></a>`).join('')
			: `<p class="none">${t('docs.none')}</p>`
		pick(0)
	}
	search.addEventListener('input', show)
	search.addEventListener('keydown', (e) => {
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault()
			pick(picked + (e.key === 'ArrowDown' ? 1 : -1))
		} else if (e.key === 'Enter') {
			results.querySelectorAll('a')[picked]?.click()
		} else if (e.key === 'Escape') {
			search.value = ''
			show()
		}
	})
	// Opening a result keeps the search, so the next one is a click away.
	results.addEventListener('click', (e) => e.target.closest('a') && search.blur())
	document.addEventListener('keydown', (e) => {
		if (e.key.toLowerCase() === 'k' && (e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey) {
			e.preventDefault()
			search.focus()
			search.select()
		}
	})
}

// Theme experiments: the choice of look (theme.js), in Settings and on
// `helios dashboard`, which has no settings. The site keeps it per account
// (POST /api/profile), `helios dashboard` per computer (POST /api/look).
// The page loads again to draw the look picked.
for (const box of document.querySelectorAll('[data-look-picker]')) {
	const names = ['current', ...HELIOS_LOOKS]
	const shown = heliosLook || 'current'
	box.innerHTML = `<div class="setup-choices look-choices" role="radiogroup" aria-label="${t('look.h2')}">${names.map((look) =>
		`<label class="setup-choice look-choice"><input type="radio" name="look" value="${look}"${look === shown ? ' checked' : ''}><b>${t('look.' + look)}</b></label>`).join('')}</div>
		<p class="msg" role="status" hidden></p>`
	box.addEventListener('change', async (e) => {
		const look = e.target.value
		const inputs = [...box.querySelectorAll('input')]
		const msg = box.querySelector('.msg')
		for (const i of inputs) i.disabled = true
		try {
			const body = JSON.stringify({ look })
			if ('hosted' in document.documentElement.dataset) await api('/api/profile', { method: 'POST', body })
			else {
				const res = await fetch('/api/look', { method: 'POST', headers: { 'content-type': 'application/json' }, body })
				if (!res.ok) throw new Error((await res.text()).trim() || t('api.serverAnswered', { status: res.status }))
			}
			location.reload()
		} catch (err) {
			Object.assign(msg, { textContent: err.message, className: 'msg bad', hidden: false })
			for (const i of inputs) (i.disabled = false), (i.checked = i.value === shown)
		}
	})
}

// Report a problem: a link to GitHub issues, in the account menu, the
// sidebar, and the footer. On a site that files reports (the server marks
// the page data-problems, for someone signed in) it opens a popup instead.
// What the person writes goes with a trace of this page, with no prompt
// text, keys, or numbers from it: its address without the query, its look,
// the browser, its recent requests with how long each took (their
// Server-Timing), and its recent script errors (heliosErrors, theme.js).
// POST /api/problems files it, and the popup says it was sent. Images can
// go with it, picked, pasted, or dropped on the popup: each is redrawn, which
// drops its metadata (such as where a photo was taken), as a PNG, or a JPEG
// for a photo or one too large as a PNG, at most PROBLEM_IMAGE_SIDE pixels on
// its longer side.
document.addEventListener('click', (e) => {
	const link = e.target.closest?.('[data-report-problem]')
	if (!link || !('problems' in document.documentElement.dataset)) return
	e.preventDefault()
	link.closest('details')?.removeAttribute('open')
	reportProblem()
})

const PROBLEM_IMAGES = 4
const PROBLEM_IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/webp', 'image/gif']
const PROBLEM_IMAGE_IN = 20 << 20 // what a picked file may be
const PROBLEM_IMAGE_OUT = 5 << 20 // what the server takes (Problems::MAX_IMAGE)
const PROBLEM_IMAGE_SIDE = 2560

// problemImage redraws a picked image, and returns { type, data } (base64).
async function problemImage(file) {
	const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
	const scale = Math.min(1, PROBLEM_IMAGE_SIDE / Math.max(bitmap.width, bitmap.height))
	const canvas = document.createElement('canvas')
	canvas.width = Math.max(1, Math.round(bitmap.width * scale))
	canvas.height = Math.max(1, Math.round(bitmap.height * scale))
	const draw = (fill) => {
		const g = canvas.getContext('2d')
		g.clearRect(0, 0, canvas.width, canvas.height)
		if (fill) (g.fillStyle = '#fff'), g.fillRect(0, 0, canvas.width, canvas.height)
		g.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
	}
	const encode = (type, quality) => new Promise((done) => canvas.toBlob(done, type, quality))
	// Screenshots stay sharp as PNG; photos are JPEG.
	if (file.type !== 'image/jpeg') {
		draw(false)
		const png = await encode('image/png')
		if (png && png.size <= PROBLEM_IMAGE_OUT) return { type: 'image/png', data: await problemBase64(png) }
	}
	draw(true)
	for (const quality of [0.9, 0.8, 0.65, 0.5]) {
		const jpeg = await encode('image/jpeg', quality)
		if (jpeg && jpeg.size <= PROBLEM_IMAGE_OUT) return { type: 'image/jpeg', data: await problemBase64(jpeg) }
	}
	throw new Error(t('problem.imageTooLarge', { name: file.name, mb: PROBLEM_IMAGE_OUT >> 20 }))
}

const problemBase64 = (blob) => new Promise((done, fail) => {
	const r = new FileReader()
	r.onload = () => done(r.result.slice(r.result.indexOf(',') + 1))
	r.onerror = () => fail(r.error)
	r.readAsDataURL(blob)
})

function problemTrace() {
	const path = (u) => { try { return new URL(u, location.href).pathname } catch { return '' } }
	const timing = (list) => (list || []).map((s) => `${s.name}${s.description ? `;desc="${s.description}"` : ''};dur=${Math.round(s.duration)}`).join(', ')
	const requests = performance.getEntriesByType('navigation').concat(performance.getEntriesByType('resource').filter((r) => new URL(r.name).origin === location.origin && ['fetch', 'xmlhttprequest'].includes(r.initiatorType)))
		.slice(-15)
		.map((r) => ({ path: path(r.name), status: r.responseStatus || undefined, ms: Math.round(r.duration), at_ms: Math.round(r.startTime), timing: timing(r.serverTiming) || undefined }))
	return {
		page: location.pathname,
		look: heliosLook || 'current',
		theme: document.documentElement.dataset.theme || 'dark',
		language: LANG,
		window: `${innerWidth}x${innerHeight}`,
		browser: navigator.userAgent.slice(0, 200),
		requests,
		errors: heliosErrors.slice(),
	}
}

function reportProblem() {
	let dialog = document.getElementById('problem-dialog')
	if (!dialog) {
		document.body.insertAdjacentHTML('beforeend', `<dialog class="modal problem" id="problem-dialog" aria-labelledby="problem-title">
			<h2 id="problem-title">${t('problem.title')}</h2>
			<p>${t('problem.lead')}</p>
			<form class="problem-form">
				<textarea id="problem-text" aria-label="${t('problem.label')}" rows="5" maxlength="4000" required placeholder="${t('problem.placeholder')}"></textarea>
				<div class="shots">
					<ul class="thumbs" aria-label="${t('problem.images')}" hidden></ul>
					<label class="btn small add"><input type="file" accept="${PROBLEM_IMAGE_TYPES.join(',')}" multiple><svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><rect x="2" y="3" width="12" height="10" rx="1.5"/><circle cx="6" cy="6.5" r="1.2"/><path d="m2.5 12 3.5-3.5 2.5 2.5 2-2 3 3"/></svg>${t('problem.addImage')}</label>
					<span class="hint">${t('problem.imageHint')}</span>
				</div>
				<p class="msg bad" role="alert" hidden></p>
				<div class="actions"><button class="btn small" type="button" value="cancel">${t('common.cancel')}</button><button class="btn small primary" type="submit">${t('problem.send')}</button></div>
			</form>
		</dialog>`)
		dialog = document.getElementById('problem-dialog')
		const form = dialog.querySelector('form')
		const text = dialog.querySelector('textarea')
		const msg = dialog.querySelector('.msg')
		const send = form.querySelector('[type=submit]')
		const thumbs = dialog.querySelector('.thumbs')
		const picker = dialog.querySelector('input[type=file]')
		const add = dialog.querySelector('.add')
		// Each is { type, data } (base64), shown as a data: address, which the
		// page's Content-Security-Policy allows; pending counts those still being redrawn.
		let images = []
		let pending = 0
		const show = () => {
			thumbs.replaceChildren(...images.map((image, i) => {
				const li = document.createElement('li')
				li.innerHTML = `<img alt=""><button type="button" class="remove" aria-label="${t('problem.removeImage', { n: i + 1 })}"><svg width="10" height="10" viewBox="0 0 10 10" aria-hidden="true"><path d="m2 2 6 6M8 2 2 8"/></svg></button>`
				li.querySelector('img').src = `data:${image.type};base64,${image.data}`
				li.querySelector('button').addEventListener('click', () => {
					images = images.filter((x) => x !== image)
					say('')
					show()
					;(thumbs.querySelector('.remove') || picker).focus()
				})
				return li
			}))
			thumbs.hidden = !images.length
			add.classList.toggle('full', images.length + pending >= PROBLEM_IMAGES)
			picker.disabled = images.length + pending >= PROBLEM_IMAGES
			send.disabled = pending > 0
		}
		const say = (text) => Object.assign(msg, { textContent: text, className: 'msg bad', hidden: !text })
		const take = async (files) => {
			files = [...files]
			if (!files.length) return
			say('')
			const room = PROBLEM_IMAGES - images.length - pending
			if (files.length > room) say(t('problem.tooManyImages', { n: PROBLEM_IMAGES }))
			files = files.slice(0, Math.max(0, room))
			pending += files.length
			show()
			for (const file of files) {
				try {
					if (!PROBLEM_IMAGE_TYPES.includes(file.type)) throw new Error(t('problem.badImage', { name: file.name }))
					if (file.size > PROBLEM_IMAGE_IN) throw new Error(t('problem.imageTooLarge', { name: file.name, mb: PROBLEM_IMAGE_IN >> 20 }))
					const image = await problemImage(file).catch((err) => { throw err.message.includes(file.name) ? err : new Error(t('problem.badImage', { name: file.name })) })
					images.push(image)
				} catch (err) {
					say(err.message)
				} finally {
					pending--
					show()
				}
			}
		}
		picker.addEventListener('change', () => take(picker.files).finally(() => (picker.value = '')))
		// A pasted image goes in as one more; pasted text goes in the box as usual.
		dialog.addEventListener('paste', (e) => {
			const files = [...(e.clipboardData?.files || [])].filter((f) => f.type.startsWith('image/'))
			if (!files.length) return
			e.preventDefault()
			take(files)
		})
		dialog.addEventListener('dragover', (e) => {
			if (![...(e.dataTransfer?.types || [])].includes('Files')) return
			e.preventDefault()
			form.classList.add('dropping')
		})
		dialog.addEventListener('dragleave', (e) => !dialog.contains(e.relatedTarget) && form.classList.remove('dropping'))
		dialog.addEventListener('drop', (e) => {
			form.classList.remove('dropping')
			if (!e.dataTransfer?.files.length) return
			e.preventDefault()
			take(e.dataTransfer.files)
		})
		form.querySelector('[value=cancel]').addEventListener('click', () => dialog.close())
		form.addEventListener('submit', async (e) => {
			e.preventDefault()
			send.disabled = true
			send.setAttribute('aria-busy', 'true')
			try {
				const res = await fetch('/api/problems', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ description: text.value.trim(), trace: dialog.trace, images }) })
				if (!res.ok) throw new Error((await res.text()).trim() || t('api.serverAnswered', { status: res.status }))
				text.value = ''
				images = []
				show()
				Object.assign(msg, { textContent: t('problem.sent'), className: 'msg ok', hidden: false })
				form.querySelector('[value=cancel]').textContent = t('problem.close')
			} catch (err) {
				Object.assign(msg, { textContent: err.message, className: 'msg bad', hidden: false })
			} finally {
				send.disabled = pending > 0
				send.removeAttribute('aria-busy')
			}
		})
	}
	// A new trace each time it opens, so it holds what happened up to now.
	dialog.trace = problemTrace()
	dialog.querySelector('.msg').hidden = true
	dialog.querySelector('[value=cancel]').textContent = t('common.cancel')
	dialog.showModal()
	dialog.querySelector('textarea').focus()
}

// The account menu closes when the visitor clicks elsewhere or presses Escape.
for (const menu of document.querySelectorAll('details.account')) {
	document.addEventListener('click', (e) => menu.open && !menu.contains(e.target) && (menu.open = false))
	menu.addEventListener('keydown', (e) => e.key === 'Escape' && ((menu.open = false), menu.querySelector('summary').focus()))
}

// Docs: each code block gets a Copy button, which the handler above serves.
// This runs after the search has read the page, so no section holds the word "Copy".
for (const pre of document.querySelectorAll('.docs article pre')) {
	const box = document.createElement('div')
	box.className = 'code'
	pre.replaceWith(box)
	box.append(pre)
	box.insertAdjacentHTML('beforeend', `<button class="copy" type="button">${t('common.copy')}</button>`)
}

// A profile picture that won't load is taken away, which uncovers the initial beneath it.
for (const img of document.querySelectorAll('.avatar img')) {
	const drop = () => img.remove()
	if (img.complete && !img.naturalWidth) drop()
	else img.addEventListener('error', drop, { once: true })
}

// The open page is marked in every list of pages: the bar, the sidebar, and
// the account menu, whichever address it was reached by (/dashboard or
// dashboard.html, /@handle).
{
	const here = (path) => path.replace(/\.html$/, '').replace(/\/index$/, '/').replace(/\/+$/, '') || '/'
	const now = here(location.pathname)
	for (const a of document.querySelectorAll('.nav .links a, .appnav a, .account .menu a')) {
		const url = new URL(a.getAttribute('href'), location.href)
		if (url.origin !== location.origin || url.hash) continue
		const on = here(url.pathname) === now
		a.classList.toggle('active', on)
		if (on) a.setAttribute('aria-current', 'page')
		else a.removeAttribute('aria-current')
	}
}
