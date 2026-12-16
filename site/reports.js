// Asking for the numbers the dashboard and projects pages show. The server
// adds them up (/api/dashboard): on the hosted site from the visitor's synced
// reports, from `helios dashboard` from this computer's logs. The pages only
// lay them out. Needs t from i18n.js, and $ and api from account.js.

const count = (n) => (n >= 1e6 ? (n / 1e6).toFixed(1) + 'M' : n >= 1e3 ? (n / 1e3).toFixed(1) + 'k' : String(n))

// Tools by the names people know them by, in the order their lanes go.
const TOOL_NAMES = { 'claude-code': 'Claude Code', cursor: 'Cursor', codex: 'Codex', amp: 'Amp', copilot: 'GitHub Copilot', opencode: 'OpenCode', antigravity: 'Antigravity', fx: 'fx', 'pi-durable': 'Pi Durable', vibe: 'Mistral Vibe', gemini: 'Gemini CLI', qwen: 'Qwen Code', windsurf: 'Windsurf', cline: 'Cline', zed: 'Zed', trae: 'Trae', kiro: 'Kiro', junie: 'Junie', kilo: 'Kilo Code', augment: 'Augment', droid: 'Factory Droid', qoder: 'Qoder', crush: 'Crush', devin: 'Devin' }
const toolName = (tool) => TOOL_NAMES[tool] || (tool === 'unknown' ? t('dash.unknownTool') : tool)
// A tool's color, from base.css; a tool without one is grey.
const toolColor = (tool) => `var(--t-${tool === 'claude-code' ? 'claude' : tool.replace(/[^a-z0-9-]/gi, '')}, var(--faint))`

// The ranges a page can show, in days, and the one it starts on.
const RANGES = [7, 30, 365]
const rangeFrom = (params) => (RANGES.includes(Number(params.get('days'))) ? Number(params.get('days')) : 30)

// The visitor's time zone, which decides where their days and hours begin.
const ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

// isoDate is a local day as the server names it, YYYY-MM-DD; localDay reads one back.
const isoDate = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
const localDay = (s) => new Date(...s.split('-').map((n, i) => Number(n) - (i === 1 ? 1 : 0)))

// summary asks the server for the numbers of what is picked: range (days),
// project, pick ({ date, span }), and user, a reviewer's view of someone
// else. Only the latest call's answer counts: an older one, overtaken by a
// newer pick, resolves to null. While any is out, #fetching says so.
let asked = 0, out = 0
async function summary({ days, project, pick, user }) {
	const q = new URLSearchParams({ days: String(days), tz: ZONE })
	if (project) q.set('project', project)
	if (pick) q.set('pick', pick.date), q.set('span', String(pick.span))
	if (user) q.set('user', user)
	const mine = ++asked
	out++
	$('fetching').hidden = false
	try {
		const body = await api('/api/dashboard?' + q)
		return mine === asked ? body : null
	} catch (e) {
		if (mine === asked) throw e
		return null
	} finally {
		if (--out === 0) $('fetching').hidden = true
	}
}
