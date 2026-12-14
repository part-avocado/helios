// The page's last few script errors, for "Report a problem" (site.js), kept
// from here because this runs first: each one's message, file, and line, and
// nothing about what was on the page.
const heliosErrors = []
{
	const keep = (message, file, line) => {
		heliosErrors.push({ t: new Date().toISOString(), message: String(message).slice(0, 300), file: String(file || '').replace(/^.*\//, '').slice(0, 80), line: line || 0 })
		if (heliosErrors.length > 10) heliosErrors.shift()
	}
	addEventListener('error', (e) => e.message && keep(e.message, e.filename, e.lineno))
	addEventListener('unhandledrejection', (e) => keep(e.reason?.message ?? e.reason, '', 0))
}

// The site is dark unless the visitor chose light with the switch. Each page
// loads this in <head>, so the theme is in place before the page is first drawn.
{
	const root = document.documentElement
	const KEY = 'helios-theme'
	let chosen = null
	try {
		chosen = localStorage.getItem(KEY)
	} catch {
		// Storage is blocked, so a choice lasts for this page only.
	}
	const apply = () => {
		if (chosen === 'light') root.dataset.theme = 'light'
		else delete root.dataset.theme
	}
	apply()
	document.addEventListener('click', (e) => {
		if (!e.target.closest?.('[data-theme-toggle]')) return
		chosen = root.dataset.theme === 'light' ? 'dark' : 'light'
		apply()
		try {
			localStorage.setItem(KEY, chosen)
		} catch {}
	})
}

// Theme experiments: other looks for the whole site, picked in Settings
// (site.js draws the choice) and kept per account. The server marks each page
// with the one picked, as <html data-look="sato">: the site from the signed-in
// account (server/app/models/pages.rb), `helios dashboard` from this
// computer's choice (cmd/helios/dashboard.go). A page with none, such as one
// for someone who has not picked or is signed out, gets sato, the default.
// data-look="current" is the site's own look ("b2b saas" in the picker), for
// which nothing here loads.
//
// A look is a folder in themes/ with <look>.css and <look>.js, loaded after
// the page's own CSS and themes/shared.css, the layout both looks share. Its
// script runs before the page's scripts (i18n.js runs it first), or once the
// page is parsed on a page without i18n.js, such as /review/. It changes a
// page through the hooks below, and must not touch a page's state at load.
//
// Hooks:
//   helios:render   document event; detail { page, data }. Pages fire it after
//                   each time they draw: 'dashboard', 'projects', and 'profile'
//                   with the API answer drawn, 'settings' with { section },
//                   'review' with { route }. See heliosRendered.
//   heliosSwap(fn)  runs fn, which changes what the page shows in place, as a
//                   view transition when a look is on and motion is allowed.
//                   Moving between pages uses @view-transition (shared.css).
const HELIOS_LOOKS = ['sato', 'product']
const heliosLook = (({ look = 'sato' }) => (HELIOS_LOOKS.includes(look) ? look : ''))(document.documentElement.dataset)
{
	if (heliosLook) {
		document.documentElement.dataset.look = heliosLook
		const base = new URL('themes/', document.currentScript.src).href
		// Written while the head is parsed, so they hold the first paint as the page's own stylesheets do.
		document.write(`<link rel="stylesheet" href="${base}shared.css"><link rel="stylesheet" href="${base}${heliosLook}/${heliosLook}.css">`)
		window.heliosLookScript = `${base}${heliosLook}/${heliosLook}.js`
		document.addEventListener('DOMContentLoaded', () => {
			if (document.querySelector('script[data-scripts]')) return // i18n.js runs it
			const s = document.createElement('script')
			s.src = window.heliosLookScript
			document.head.append(s)
		}, { once: true })
	} else delete document.documentElement.dataset.look
}

// heliosRendered tells the look that page has drawn: detail is { data } or what the page names.
function heliosRendered(page, detail) {
	if (heliosLook) document.dispatchEvent(new CustomEvent('helios:render', { detail: { page, data: null, ...detail } }))
}

const heliosStill = matchMedia('(prefers-reduced-motion: reduce)')
function heliosSwap(fn) {
	if (heliosLook && document.startViewTransition && !heliosStill.matches && document.visibilityState === 'visible') document.startViewTransition(fn)
	else fn()
}
