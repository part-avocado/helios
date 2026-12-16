// ConnectionKit: the review platforms a person owns or collaborates on. The
// list is the page; #ck_… opens one platform, with its keys and collaborators.
// English only, like the review app whose data it opens.
const STATUS = { active: 'Active', waiting: 'Waiting for review', no_access: 'No access', archived: 'Archived' }
const view = { q: '', role: 'all', status: 'live' }
let data = null

const say = (el, text, ok) => {
	el.textContent = text
	el.className = 'msg ' + (ok ? 'ok' : 'bad')
	el.hidden = false
}
const send = (path, method, body) => api('/api/connectionkit/platforms' + path, { method, body: body === undefined ? undefined : JSON.stringify(body) })

// ask puts a question in a popup and answers whether the visitor agreed.
function ask(title, text, action, danger = true) {
	const dialog = $('confirm-dialog')
	$('confirm-title').textContent = title
	$('confirm-text').textContent = text
	$('confirm-go').textContent = action
	$('confirm-go').className = 'btn small ' + (danger ? 'danger fill' : 'primary')
	dialog.returnValue = 'no'
	dialog.showModal()
	return new Promise((done) => dialog.addEventListener('close', () => done(dialog.returnValue === 'yes'), { once: true }))
}

const scopeBoxes = (name, picked, only) => data.scopes.filter((s) => !only || only.includes(s.name)).map((s) =>
	`<label class="check"><input type="checkbox" name="${name}" value="${s.name}"${picked.includes(s.name) ? ' checked' : ''}> <span><code>${s.name}</code> ${esc(s.text)}</span></label>`).join('<br>')
const picked = (form, name) => [...form.querySelectorAll(`input[name="${name}"]:checked`)].map((i) => i.value)
const statusBadge = (p) => `<span class="ck-status ${p.status}">${STATUS[p.status]}</span>`
const person = (who) => (who.name ? `${esc(who.name)} <code>${esc(who.slack_id)}</code>` : `<code>${esc(who.slack_id || 'deleted')}</code>`)

// ---- The list

function shown() {
	const words = view.q.toLowerCase().split(/\s+/).filter(Boolean)
	return data.platforms.filter((p) =>
		(view.role === 'all' || p.role === view.role) &&
		(view.status === 'all' ? true : view.status === 'live' ? p.status !== 'archived' : p.status === view.status) &&
		words.every((w) => `${p.name} ${p.client_id} ${p.url} ${p.owner.name ?? ''}`.toLowerCase().includes(w)))
}

function drawRows() {
	const rows = shown()
	$('ck-rows').innerHTML = rows.map((p) => `<a class="item" href="#${esc(p.client_id)}">
		<div class="grow"><b>${esc(p.name)}</b> ${statusBadge(p)}
			<div class="sub"><code>${esc(p.client_id)}</code> · ${p.role === 'owner' ? 'Owner' : `Collaborator · ${person(p.owner)}`} · ${p.keys.length === 1 ? '1 key' : `${p.keys.length} keys`}${p.last_used_at ? ` · Used ${esc(ago(p.last_used_at))}` : ''}</div></div>
	</a>`).join('') || `<div class="item"><div class="grow muted">${data.platforms.length ? 'Nothing matches' : 'No platforms yet'}</div></div>`
}

function listPage() {
	const owned = data.platforms.filter((p) => p.role === 'owner').length
	const shared = data.platforms.length - owned
	return `<div class="dash-head"><h1>ConnectionKit</h1></div>
	<p class="muted">Let a review platform read submitted hours, never logged time. <a href="docs.html#connectionkit">Docs</a></p>
	<details class="ck-new"${data.platforms.length ? '' : ' open'}><summary class="btn small primary">New platform</summary>
		<form class="ck-form" data-form="create" data-area>
			<label class="field"><span>Name</span><input name="name" maxlength="60" autocomplete="off" required placeholder="Ship Review"></label>
			<label class="field"><span>Website</span><input name="url" type="url" maxlength="200" autocomplete="off" placeholder="https://"></label>
			<fieldset class="ck-scopes"><legend>Access to request</legend>${scopeBoxes('requested', ['submissions:link'])}</fieldset>
			<button class="btn small primary">Create</button>
			<p class="msg" role="alert" hidden></p>
		</form>
	</details>
	<div class="filters ck-filters">
		<input type="search" id="ck-q" placeholder="Search name, client ID, or owner" aria-label="Search platforms" value="${esc(view.q)}">
		<select id="ck-role" aria-label="Role">${[['all', 'All roles'], ['owner', 'Owned'], ['collaborator', 'Shared with me']].map(([v, l]) => `<option value="${v}"${view.role === v ? ' selected' : ''}>${l}</option>`).join('')}</select>
		<select id="ck-status" aria-label="Status">${[['live', 'Not archived'], ['active', 'Active'], ['waiting', 'Waiting for review'], ['no_access', 'No access'], ['archived', 'Archived'], ['all', 'All']].map(([v, l]) => `<option value="${v}"${view.status === v ? ' selected' : ''}>${l}</option>`).join('')}</select>
		<span class="muted fine">${owned}/${data.limits.owned} owned · ${shared}/${data.limits.shared} shared</span>
	</div>
	<div class="list ck-list" id="ck-rows"></div>`
}

// ---- One platform

function platformPage(p) {
	const owner = p.role === 'owner'
	const keyRow = (k) => `<div class="item">
		<div class="grow"><b>${esc(k.name)}</b> <code>${esc(k.hint)}…</code>${k.expires_at ? ` <span class="ck-status waiting">Expires ${esc(ago(k.expires_at))}</span>` : ''}
			<div class="sub">${k.scopes.map((s) => `<code class="${p.granted.includes(s) ? '' : 'ck-off'}"${p.granted.includes(s) ? '' : ' title="No longer granted"'}>${esc(s)}</code>`).join(' ')}</div>
			<div class="sub">By ${person(k.created_by)}, ${esc(ago(k.created_at))} · ${k.last_used_at ? `Used ${esc(ago(k.last_used_at))}` : 'Never used'}</div></div>
		${k.expires_at || p.archived_at ? '' : `<button class="btn small" type="button" data-rotate="${k.id}" data-name="${esc(k.name)}">Rotate</button>`}
		<button class="btn small danger" type="button" data-revoke="${k.id}" data-name="${esc(k.name)}">Revoke</button>
	</div>`
	return `<p><a href="#">← ConnectionKit</a></p>
	<div class="dash-head"><h1>${esc(p.name)}</h1>${statusBadge(p)}</div>
	<div class="cmdbox"><div class="cmd plain"><code>CK_CLIENT_ID=${esc(p.client_id)}</code><button class="copy" type="button">Copy</button></div></div>
	<p class="muted">${owner ? 'You own this' : `Owned by ${person(p.owner)}`}${p.url ? ` · <a href="${esc(p.url)}" rel="noopener" target="_blank">${esc(p.url.replace(/^https?:\/\//, ''))}</a>` : ''}</p>

	<h2>Access</h2>
	${p.status === 'waiting' ? '<p class="msg ok">Waiting for a neoadmin</p>' : ''}
	<p>${p.granted.length ? `Granted: ${p.granted.map((s) => `<code>${esc(s)}</code>`).join(' ')}${p.granted_by ? ` <span class="muted">by ${person(p.granted_by)}, ${esc(ago(p.granted_at))}</span>` : ''}` : '<span class="muted">Nothing granted yet</span>'}</p>
	${owner ? `<details><summary>Change requested access</summary><form class="ck-form" data-form="request" data-area>
		<fieldset class="ck-scopes">${scopeBoxes('requested', p.requested)}</fieldset>
		<p class="muted fine">Removing a scope is immediate. Adding one needs a neoadmin.</p>
		<button class="btn small">Save</button><p class="msg" role="alert" hidden></p>
	</form></details>` : ''}

	<h2>Keys <small class="muted">${p.keys.length}/${data.limits.keys}</small></h2>
	${p.archived_at ? '<p class="muted">Unarchive to make keys</p>' : p.granted.length ? `<form class="ck-form" data-form="key" data-area>
		<label class="field"><span>Key name</span><input name="name" maxlength="60" autocomplete="off" required placeholder="production"></label>
		<fieldset class="ck-scopes"><legend>Scopes</legend>${scopeBoxes('scopes', p.granted, p.granted)}</fieldset>
		<button class="btn small primary">New key</button><p class="msg" role="alert" hidden></p>
	</form>` : ''}
	<div class="list">${p.keys.map(keyRow).join('') || '<div class="item"><div class="grow muted">No keys</div></div>'}</div>

	<h2>Collaborators <small class="muted">${p.collaborators.length}/${data.limits.collaborators}</small></h2>
	${owner ? `<form class="key-form fieldrow" data-form="collaborator" data-area>
		<label class="field"><span>Slack ID</span><input name="slack_id" autocomplete="off" spellcheck="false" required placeholder="U012ABCDEF"></label>
		<button class="btn small">Add</button>
	</form><p class="msg" role="alert" hidden></p>` : ''}
	<div class="list">${p.collaborators.map((c) => `<div class="item"><div class="grow">${person(c)}<div class="sub">Added ${esc(ago(c.added_at))}</div></div>
		${owner ? `<button class="btn small danger" type="button" data-unshare="${esc(c.slack_id)}">Remove</button>` : ''}</div>`).join('') || '<div class="item"><div class="grow muted">None</div></div>'}</div>

	<h2>Manage</h2>
	<div class="ck-manage" data-area>
		${owner ? `<button class="btn small" type="button" data-archive="${p.archived_at ? 'false' : 'true'}">${p.archived_at ? 'Unarchive' : 'Archive'}</button>
		<button class="btn small danger" type="button" data-delete>Delete platform</button>` : '<button class="btn small danger" type="button" data-leave>Leave platform</button>'}
		<p class="msg" role="alert" hidden></p>
	</div>`
}

// ---- Drawing and actions

async function draw() {
	const id = location.hash.slice(1)
	try {
		data = await api('/api/connectionkit/platforms')
	} catch (e) {
		$('ck').innerHTML = `<p class="msg bad">${esc(e.message)}</p>`
		return
	}
	const p = id && data.platforms.find((x) => x.client_id === id)
	$('ck').innerHTML = p ? platformPage(p) : listPage()
	if (!p) drawRows()
	ready()
	heliosRendered('connectionkit', { platform: Boolean(p) })
}

// act runs a change, then draws the page again; a refusal shows in its area.
async function act(el, work) {
	try {
		await work()
		await draw()
	} catch (e) {
		const msg = el.closest('[data-area]')?.querySelector('.msg') ?? el.closest('form')?.nextElementSibling
		if (msg?.classList.contains('msg')) say(msg, e.message)
		else alert(e.message)
	}
}

function showKey(made) {
	$('key-env').textContent = `CK_CLIENT_ID=${made.client_id}\nCK_CLIENT_KEY=${made.key}`
	$('key-note').hidden = !made.old_expires_at
	$('key-note').textContent = made.old_expires_at ? `The old key works until ${new Date(made.old_expires_at).toLocaleString()}` : ''
	$('key-dialog').showModal()
}

const current = () => location.hash.slice(1)

$('ck').addEventListener('submit', (e) => {
	const form = e.target.closest('[data-form]')
	if (!form) return
	e.preventDefault()
	const f = Object.fromEntries(new FormData(form))
	const kind = form.dataset.form
	if (kind === 'create') act(form, async () => {
		const p = await send('', 'POST', { name: f.name, url: f.url, requested: picked(form, 'requested') })
		location.hash = p.client_id
	})
	if (kind === 'request') act(form, () => send('/' + current(), 'PATCH', { requested: picked(form, 'requested') }))
	if (kind === 'key') act(form, async () => showKey(await send(`/${current()}/keys`, 'POST', { name: f.name, scopes: picked(form, 'scopes') })))
	if (kind === 'collaborator') act(form, () => send(`/${current()}/collaborators`, 'POST', { slack_id: f.slack_id }))
})

$('ck').addEventListener('input', (e) => {
	if (e.target.id === 'ck-q') view.q = e.target.value
	else if (e.target.id === 'ck-role') view.role = e.target.value
	else if (e.target.id === 'ck-status') view.status = e.target.value
	else return
	drawRows()
})

$('ck').addEventListener('click', async (e) => {
	const btn = e.target.closest('button')
	if (!btn) return
	const d = btn.dataset, id = current()
	const p = data?.platforms.find((x) => x.client_id === id)
	if ('rotate' in d && await ask(`Rotate “${d.name}”?`, 'New key, same scopes. The old one works 24 more hours.', 'Rotate', false))
		act(btn, async () => showKey(await send(`/${id}/keys/${d.rotate}/rotate`, 'POST')))
	if ('revoke' in d && await ask(`Revoke “${d.name}”?`, 'Stops working at once.', 'Revoke')) act(btn, () => send(`/${id}/keys/${d.revoke}`, 'DELETE'))
	if ('unshare' in d && await ask(`Remove ${d.unshare}?`, 'Keys they made keep working.', 'Remove')) act(btn, () => send(`/${id}/collaborators/${encodeURIComponent(d.unshare)}`, 'DELETE'))
	if ('archive' in d) {
		const on = d.archive === 'true'
		if (!on || await ask(`Archive ${p.name}?`, 'Keys stop working until you unarchive it.', 'Archive')) act(btn, () => send('/' + id, 'PATCH', { archived: on }))
	}
	if ('delete' in d && await ask(`Delete ${p.name}?`, 'Its client ID and keys stop working for good.', 'Delete')) act(btn, async () => {
		await send('/' + id, 'DELETE')
		location.hash = ''
	})
	if ('leave' in d && await ask(`Leave ${p.name}?`, 'You can no longer manage its keys.', 'Leave')) act(btn, async () => {
		const me = await api('/api/me')
		await send(`/${id}/collaborators/${encodeURIComponent(me.slack_id)}`, 'DELETE')
		location.hash = ''
	})
})

addEventListener('hashchange', () => heliosSwap(draw))
api('/api/me').then((me) => showBan(me.ban)).catch(() => {})
draw()
