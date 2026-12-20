// Runs the site, the Rails app in ../../server, with a database of its own
// (rails.ts), and stands in for Hack Club Auth and GitHub with a local HTTP server.
import assert from 'node:assert/strict'
import { createHash, createHmac, createPrivateKey, createPublicKey, generateKeyPairSync, type KeyObject, sign } from 'node:crypto'
import { readdirSync, readFileSync } from 'node:fs'
import { createServer } from 'node:http'
import { DatabaseSync } from 'node:sqlite'
import type { AddressInfo } from 'node:net'
import { after, before, test } from 'node:test'
import { createTestHarness } from './rails.ts'

// The Worker sees requests to this address as coming from the internet. A
// path alone reaches it as localhost.
const SITE = 'http://helios.example'
const DAY = 86400_000

// A sign-in code "code-ada" belongs to the person "ada", whose Slack ID is "UADA".
/** The author date GitHub gives each commit it has, by SHA. */
const githubDates: Record<string, string> = {}
/** The issues reported to the fake Linear, and how often the site looked up its team and labels. */
const linearIssues: { teamId: string; title: string; description: string; labelIds: string[] }[] = []
let linearLookups = 0
/** The files put in the fake Linear's storage, with the headers they came with. */
const linearFiles: { name: string; type: string; headers: Record<string, unknown>; bytes: Buffer }[] = []
const fake = createServer(async (req, res) => {
	const chunks: Buffer[] = []
	for await (const chunk of req) chunks.push(chunk)
	const body = Buffer.concat(chunks).toString()
	const reply = (value: unknown) => res.setHeader('Content-Type', 'application/json').end(JSON.stringify(value))
	if (req.url === '/oauth/token') {
		const form = new URLSearchParams(body)
		const ok = form.get('client_secret') === 'hca-secret' && form.get('redirect_uri') === `${SITE}/auth/callback`
		return reply(ok ? { access_token: form.get('code')!.replace('code-', 'token-') } : { error: 'invalid_grant' })
	}
	if (req.url === '/oauth/userinfo') {
		const sub = req.headers.authorization!.replace('Bearer token-', '')
		return reply({ sub, slack_id: 'U' + sub.toUpperCase(), name: `<b>${sub}</b>` })
	}
	// A stand-in for Slack: everyone has a Slack username unlike the name Hack Club Auth gives, and
	// a display name that is never shown.
	if (req.url?.startsWith('/users.info?user=U') && req.headers.authorization === 'Bearer xoxb-test') {
		const id = req.url.slice('/users.info?user=U'.length).toLowerCase()
		return reply({ ok: true, user: { name: `<i>${id}</i>`, profile: { display_name: `Display ${id}` } } })
	}
	// A stand-in for the picture lookup: Ada and Evil have Slack pictures, one of them on a host pictures
	// may not come from. Its names are display names, which are never shown.
	if (req.url === '/users/UADA') return reply({ displayName: 'Display ada', imageUrl: 'https://avatars.slack-edge.com/2026/ada_192.png' })
	if (req.url === '/users/UEVIL') return reply({ displayName: 'Display evil', imageUrl: 'https://evil.example/ada.png' })
	if (req.url?.startsWith('/users/U')) return reply({ displayName: 'Display' })
	// A stand-in for GitHub's API: kid/site is public and has the commits in githubDates, kid/secret is private.
	if (req.url === '/repos/kid/site') return reply({ private: false })
	const sha = req.url?.split('/repos/kid/site/commits/')[1] ?? ''
	if (githubDates[sha]) return reply({ sha, commit: { author: { date: githubDates[sha] } }, author: sha[0] === 'a' ? { login: 'kid' } : null })
	if (req.url?.startsWith('/repos/kid/site/commits/')) return res.writeHead(422).end()
	// A stand-in for Linear: team HEL, the labels Bug (for every team) and Site (HEL's, and another team's of the same name), and each issue made.
	if (req.url === '/graphql') {
		if (req.headers.authorization !== 'lin_api_test') return res.writeHead(401).end()
		const { query, variables } = JSON.parse(body)
		if (query.includes('fileUpload')) {
			const url = `/storage/${variables.name}`
			return reply({ data: { fileUpload: { uploadFile: { uploadUrl: `http://${req.headers.host}${url}?type=${encodeURIComponent(variables.type)}`, assetUrl: `https://uploads.linear.example${url}`, headers: [{ key: 'x-goog-meta-test', value: 'yes' }] } } } })
		}
		if (query.includes('issueCreate')) {
			if (variables.input.title === 'linear is down') return res.writeHead(500).end()
			linearIssues.push(variables.input)
			return reply({ data: { issueCreate: { success: true, issue: { identifier: `HEL-${linearIssues.length}` } } } })
		}
		linearLookups++
		const labels = [{ id: 'l-bug', name: 'Bug', team: null }, { id: 'l-site', name: 'Site', team: { id: 't-hel' } }, { id: 'l-other', name: 'Site', team: { id: 't-other' } }]
		return reply({ data: { teams: { nodes: variables.team === 'hel' ? [{ id: 't-hel' }] : [] }, issueLabels: { nodes: labels.filter((l) => variables.labels.includes(l.name)) } } })
	}
	if (req.method === 'PUT' && req.url?.startsWith('/storage/')) {
		const url = new URL(req.url, 'http://x')
		linearFiles.push({ name: url.pathname.slice(9), type: url.searchParams.get('type')!, headers: req.headers, bytes: Buffer.concat(chunks) })
		return res.end()
	}
	res.writeHead(404).end()
})

let server: ReturnType<typeof createTestHarness>
let db: { prepare(sql: string): { bind(...v: unknown[]): { run(): Promise<unknown> }; run(): Promise<unknown> } }

before(async () => {
	await new Promise<void>((done) => fake.listen(0, '127.0.0.1', done))
	const fakeURL = `http://127.0.0.1:${(fake.address() as AddressInfo).port}`
	server = createTestHarness({
		workers: [
			{
				configPath: new URL('../wrangler.jsonc', import.meta.url),
				vars: { HCA_URL: fakeURL, AVATAR_LOOKUP: fakeURL, SLACK_API: fakeURL, DEV_LOGIN: 'UDEV', LINEAR_API: `${fakeURL}/graphql`, LINEAR_TEAM: 'hel', LINEAR_LABELS: 'Bug, Site, Missing' },
				secrets: { SESSION_SECRET: 'test-session-secret', HCA_CLIENT_ID: 'hca-id', HCA_CLIENT_SECRET: 'hca-secret', ADMINS: 'UADMIN, UOTHER', LINEAR_API_KEY: 'lin_api_test', SLACK_TOKEN: 'xoxb-test' },
			},
		],
	})
	await server.listen()
	const env = await server.getWorker<{ DB: typeof db }>().getEnv()
	db = env.DB
})

after(async () => {
	await server.close()
	fake.close()
})

type Init = { method?: string; body?: string; cookie?: string; key?: string; origin?: string }

function call(path: string, init: Init = {}) {
	const headers: Record<string, string> = {}
	if (init.cookie) headers.Cookie = init.cookie
	if (init.key) headers.Authorization = `Bearer ${init.key}`
	if (init.origin) headers.Origin = init.origin
	return server.fetch(SITE + path, { method: init.method, body: init.body, headers, redirect: 'manual' })
}

const cookies = (res: { headers: Headers }) => res.headers.getSetCookie().map((c) => c.split(';')[0]).join('; ')

/** signIn signs a person in through the fake Hack Club Auth and returns their session cookie. */
async function signIn(person: string): Promise<string> {
	const start = await call('/auth/hca')
	const state = new URL(start.headers.get('Location')!).searchParams.get('state')
	const done = await call(`/auth/callback?code=code-${person}&state=${state}`, { cookie: cookies(start) })
	assert.equal(done.headers.get('Location'), '/dashboard')
	return cookies(done)
}

async function me(cookie: string) {
	return (await (await call('/api/me', { cookie })).json()) as { name: string; slack_id: string; handle: string; profile_public: boolean; admin: boolean; level: number | null; ban: { until: null } | null; computers: { id: string; cloud: boolean }[] }
}

/** newSyncKey makes the signed-in person a sync key, as Settings does, and returns it. */
async function newSyncKey(cookie: string, name = 'test'): Promise<string> {
	const res = await call('/api/sync-keys', { method: 'POST', cookie, origin: SITE, body: JSON.stringify({ name }) })
	assert.equal(res.status, 200)
	return ((await res.json()) as { key: string }).key
}

/** revokeSyncKey revokes the signed-in person's sync key, found by how it starts. */
async function revokeSyncKey(cookie: string, key: string) {
	const { keys } = (await (await call('/api/sync-keys', { cookie })).json()) as { keys: { id: number; hint: string }[] }
	const id = keys.find((k) => key.startsWith(k.hint))!.id
	assert.equal((await call(`/api/sync-keys/${id}`, { method: 'DELETE', cookie, origin: SITE })).status, 200)
}

/** devSyncKey gives the DEV_LOGIN person of a separate harness a sync key, straight in its database. */
async function devSyncKey(site: { fetch(path: string): Promise<unknown> }, DB: unknown): Promise<string> {
	await site.fetch('/api/me') // signs them in, which makes the account
	const key = 'tdk_' + createHash('sha256').update(String(Math.random())).digest('base64url').slice(0, 32)
	const hash = createHash('sha256').update(key).digest('hex')
	await (DB as typeof db).prepare(`INSERT INTO sync_keys (user_id, name, hash, hint, created_at) SELECT id, 'test', ?, ?, ? FROM users WHERE hca_id LIKE 'dev:%'`).bind(hash, key.slice(0, 9), Date.now()).run()
	return key
}

async function reports(cookie: string, query = '') {
	const res = await call('/api/report' + query, { cookie })
	assert.equal(res.status, 200)
	return ((await res.json()) as { computers: { id: string; report: { report: unknown } }[] }).computers
}

/** computer is a helios install: a signing key, and reports signed the way the CLI signs them. */
function computer({ publicKey, privateKey }: { publicKey: KeyObject; privateKey: KeyObject } = generateKeyPairSync('ed25519')) {
	const account = publicKey.export({ format: 'jwk' }).x!
	return (report: object, generatedAt = Date.now(), version = 'v0.0.1', field = 'helios_version') => {
		const payload = JSON.stringify({
			account,
			generated_at: new Date(generatedAt).toISOString(),
			expires_at: new Date(generatedAt + 7 * DAY).toISOString(),
			since: '365d',
			[field]: version,
			report,
		})
		return JSON.stringify({ v: 1, payload, key: sign(null, Buffer.from(payload), privateKey).toString('base64url') })
	}
}

/** oldCloudKeys are the keys a person's cloud threads once signed with, which the site handed to every sync key. */
function oldCloudKeys(userId: number) {
	const seed = createHmac('sha256', 'test-session-secret').update(`cloud computer ${userId}`).digest()
	const privateKey = createPrivateKey({ key: Buffer.concat([Buffer.from('302e020100300506032b657004220420', 'hex'), seed]), format: 'der', type: 'pkcs8' })
	const publicKey = createPublicKey(privateKey)
	const id = 'td-' + createHash('sha256').update(Buffer.from(publicKey.export({ format: 'jwk' }).x!, 'base64url')).digest('hex').slice(0, 12)
	return { publicKey, privateKey, id }
}

const block = (end: number, name = 'site') => ({
	project: { key: name, name },
	start: new Date(end - 600_000).toISOString(),
	end: new Date(end).toISOString(),
	engaged_seconds: 600,
})

test('every answer says it may not be framed or have its type guessed', async () => {
	const cookie = await signIn('framed')
	for (const [path, as] of [['/', ''], ['/login', ''], ['/dashboard', cookie], ['/api/me', cookie], ['/api/me', ''], ['/nowhere', cookie]] as const) {
		const res = await call(path, { cookie: as })
		assert.deepEqual([res.headers.get('X-Frame-Options'), res.headers.get('X-Content-Type-Options')], ['DENY', 'nosniff'], `${path} ${res.status}`)
	}
})

test('pages and data need an account', async () => {
	for (const page of ['/dashboard', '/projects', '/projects.html?days=7', '/settings.html', '/review/']) {
		const res = await call(page)
		assert.equal(res.status, 302, page)
		assert.equal(res.headers.get('Location'), `/login?next=${encodeURIComponent(page)}`)
	}
	assert.equal((await call('/api/me')).status, 401)
	assert.equal((await call('/api/report')).status, 401)
	assert.equal((await call('/login')).status, 200)
})

test('a server without its secrets says so', async () => {
	const bare = createTestHarness({
		// The rest are given as empty, so a .dev.vars file on this computer doesn't supply them.
		workers: [{ configPath: new URL('../wrangler.jsonc', import.meta.url), vars: { DEV_LOGIN: '' }, secrets: { SESSION_SECRET: 'x', HCA_CLIENT_ID: '', HCA_CLIENT_SECRET: '', ADMINS: '' } }],
	})
	try {
		await bare.listen()
		const res = await bare.fetch(SITE + '/login')
		assert.equal(res.status, 503)
		assert.match(await res.text(), /HCA_CLIENT_ID, HCA_CLIENT_SECRET, ADMINS/)
	} finally {
		await bare.close()
	}
})

test('MIN_VERSION sends older and unversioned clients to helios update', async () => {
	const site = createTestHarness({
		workers: [{ configPath: new URL('../wrangler.jsonc', import.meta.url), vars: { DEV_LOGIN: 'UDEV', MIN_VERSION: 'v0.6.0' }, secrets: { SESSION_SECRET: 'x', HCA_CLIENT_ID: 'a', HCA_CLIENT_SECRET: 'b', ADMINS: '' } }],
	})
	try {
		await site.listen()
		const env = await site.getWorker<{ DB: { prepare(sql: string): { run(): Promise<unknown> } } }>().getEnv()
		const key = await devSyncKey(site, env.DB)
		const whoami = (version?: string) =>
			site.fetch('/api/v1/whoami', { headers: { Authorization: `Bearer ${key}`, ...(version ? { 'X-Helios-Version': version } : {}) } })
		// v0.10.0 is newer than v0.6.0, though it sorts before it as text.
		for (const version of ['v0.6.0', 'v0.10.0', 'v1.0.0', 'dev']) assert.equal((await whoami(version)).status, 200, version)
		for (const version of ['v0.5.9', 'v0.0.1', undefined, 'v0.6']) {
			const res = await whoami(version)
			assert.equal(res.status, 426, String(version))
			assert.match(await res.text(), /helios v0\.6\.0 or newer\. Run `helios update`/)
		}
		// The key is checked first, so a stranger learns nothing about the version.
		assert.equal((await site.fetch('/api/v1/whoami', { headers: { Authorization: 'Bearer tdk_nope' } })).status, 401)
	} finally {
		await site.close()
	}
})

test('an account past its upload limits is told to wait, and its records are kept for later', async () => {
	const site = createTestHarness({
		workers: [
			{
				configPath: new URL('../wrangler.jsonc', import.meta.url),
				vars: { DEV_LOGIN: 'UDEV', UPLOAD_BURST: '5', RECENT_RECORDS_PER_DAY: '5', OLD_RECORDS_PER_DAY: '4', REPORT_BYTES_PER_DAY: '3000' },
				secrets: { SESSION_SECRET: 'x', HCA_CLIENT_ID: 'a', HCA_CLIENT_SECRET: 'b', ADMINS: '' },
			},
		],
	})
	try {
		await site.listen()
		const env = await site.getWorker<{
			DB: { prepare(sql: string): { run(): Promise<unknown>; bind(...v: unknown[]): { first<T>(): Promise<T | null> } } }
			HUB: { idFromName(name: string): unknown; get(id: unknown): unknown }
			REPORTS: { get(key: string): Promise<{ body: ReadableStream } | null>; list(o: { prefix: string }): Promise<{ objects: { key: string }[] }> }
		}>().getEnv()
		const key = await devSyncKey(site, env.DB)
		const now = Date.now()
		const line = (t: number, i: number, extra: object = {}) => JSON.stringify({ t: new Date(t).toISOString(), tool: 'cursor', event: 'turn_end', session: `s${i}`, project: 'github.com/kid/site', ...extra })
		const post = (lines: string[]) => site.fetch('/api/v1/events', { method: 'POST', headers: { Authorization: `Bearer ${key}` }, body: lines.join('\n') })
		const refused = async (res: Awaited<ReturnType<typeof post>>, text: RegExp, most: number) => {
			assert.equal(res.status, 429)
			assert.match(await res.text(), text)
			const wait = Number(res.headers.get('Retry-After'))
			assert.ok(wait >= 1 && wait <= most, `Retry-After ${wait}`)
		}

		// Recent records: five a day. One claims more tokens and lines than a record can, and is cut down.
		const recent = [0, 1, 2, 3, 4].map((i) => line(now - 60_000 + i, i, i === 0 ? { in: 5e8, added: 2e6 } : {}))
		assert.deepEqual(await (await post(recent)).json(), { stored: 0, records: 5 })
		await refused(await post([line(now - 1000, 9)]), /Daily limit of 5 recent records reached/, 86400)
		// Older records have their own count: four of these five are kept before it is reached.
		const day = 86400_000
		await refused(await post([0, 1, 2, 3, 4].map((i) => line(now - 3 * day + i, 10 + i))), /limit of 4 older records/, 86400)
		// Uploads: five at once, then one a second, so of six sent at once one is
		// refused, however long the batches above took.
		const burst = await Promise.all([0, 1, 2, 3, 4, 5].map(() => post([])))
		assert.deepEqual(burst.filter((r) => r.status !== 200 && r.status !== 429).map((r) => r.status), [])
		const over = burst.find((r) => r.status === 429)
		assert.ok(over, 'one of six uploads at once is refused')
		await refused(over, /Too many uploads at once/, 2)

		const id = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind('UDEV').first<{ id: number }>())!.id
		let text = ''
		// An account's first records are written at once, so read every day kept, not only the ones this flush wrote.
		await (env.HUB.get(env.HUB.idFromName(String(id))) as unknown as { flush(): Promise<string[]> }).flush()
		for (const { key: day } of (await env.REPORTS.list({ prefix: `${id}/prompts/` })).objects) {
			const obj = await env.REPORTS.get(day)
			text += await new Response(obj!.body.pipeThrough(new DecompressionStream('gzip'))).text()
		}
		assert.equal(text.trim().split('\n').length, 9, 'the records sent before a limit are kept')
		assert.match(text, /"in":200000000,.*"added":1000000,.*"clamped":true/)

		// Reports: 3,000 bytes of them a day. Each of these is a little over 1,000, so the third is refused, and not kept.
		const signed = computer()
		const report = (i: number) => site.fetch('/api/v1/reports', { method: 'POST', headers: { Authorization: `Bearer ${key}` }, body: signed({ engaged_seconds: 600, blocks: [block(now - 9000)], pad: 'x'.repeat(1000) }, now - 3000 + i) })
		assert.deepEqual([(await report(0)).status, (await report(1)).status], [200, 200])
		await refused(await report(2), /Daily report limit reached/, 3600)
		const kept = await env.DB.prepare(`SELECT COUNT(*) AS n FROM account_log WHERE user_id = ? AND report_key IS NOT NULL`).bind(id).first<{ n: number }>()
		assert.equal(kept!.n, 2)
	} finally {
		await site.close()
	}
})

test('batches sent at once share the day\'s record limit', async () => {
	const site = createTestHarness({
		workers: [
			{
				configPath: new URL('../wrangler.jsonc', import.meta.url),
				vars: { DEV_LOGIN: 'UDEV', OLD_RECORDS_PER_DAY: '4' },
				secrets: { SESSION_SECRET: 'x', HCA_CLIENT_ID: 'a', HCA_CLIENT_SECRET: 'b', ADMINS: '' },
			},
		],
	})
	try {
		await site.listen()
		const env = await site.getWorker<{ DB: { prepare(sql: string): { run(): Promise<unknown> } } }>().getEnv()
		const key = await devSyncKey(site, env.DB)
		const day = 86400_000, now = Date.now()
		// Six batches of old records, each on sealed days of its own, so each waits on R2 between records.
		const batch = (b: number) => [0, 1].map((i) => JSON.stringify({ t: new Date(now - (10 + b * 2 + i) * day).toISOString(), tool: 'cursor', event: 'turn_end', session: `b${b}-${i}`, project: 'github.com/kid/old' }))
		const answers = await Promise.all([0, 1, 2, 3, 4, 5].map((b) => site.fetch('/api/v1/events', { method: 'POST', headers: { Authorization: `Bearer ${key}` }, body: batch(b).join('\n') })))
		let kept = 0
		for (const res of answers) if (res.status === 200) kept += ((await res.json()) as { records: number }).records
		assert.ok(kept <= 4, `${kept} old records kept at once, past the limit of 4`)
	} finally {
		await site.close()
	}
})

test('DEV_LOGIN signs visitors in on localhost only', async () => {
	const local = (await (await server.fetch('/api/me')).json()) as { slack_id: string }
	assert.equal(local.slack_id, 'UDEV')
	assert.equal((await call('/api/me')).status, 401)
	// The seed script's flush, too, is for localhost only: elsewhere a signed-in person has no such call.
	assert.equal((await call('/api/dev/flush', { method: 'POST', cookie: await signIn('admin'), origin: SITE })).status, 404)
})

test('signing in creates one account per person, with no key of its own', async () => {
	const first = await me(await signIn('ada'))
	assert.deepEqual([first.slack_id, first.admin], ['UADA', false])
	assert.ok(!('api_key' in first), 'every sync key is listed under Settings, Setup')
	assert.equal((await me(await signIn('ada'))).handle, first.handle)
	assert.equal((await call('/api/key', { method: 'POST', cookie: await signIn('ada'), origin: SITE })).status, 404, 'there is no account key to replace')

	const cookie = await signIn('ada')
	assert.equal((await call('/logout', { method: 'POST', cookie })).status, 403, 'another site cannot sign someone out')
	const out = await call('/logout', { method: 'POST', cookie, origin: SITE })
	assert.deepEqual([out.headers.get('Location'), cookies(out)], ['/', 'helios_session='])

	const page = await call('/dashboard', { cookie })
	const html = await page.text()
	assert.match(html, /<html[^>]* data-hosted/)
	assert.ok(html.includes(`id="account-name">@${first.handle}<`), 'the menu names them by their @handle')
	assert.doesNotMatch(html, /<b>ada<\/b>|&lt;b&gt;ada/, 'the name from Hack Club Auth is not shown')
	assert.doesNotMatch(html, /data-admin/)
	assert.match(html, /id="account-initial"[^>]*>u</, 'the avatar shows the handle\'s first letter')
})

test('a sign-in that this browser did not start is refused', async () => {
	const start = await call('/auth/hca')
	const forged = await call('/auth/callback?code=code-ada&state=someone-elses', { cookie: cookies(start) })
	assert.equal(forged.headers.get('Location'), '/login?error=expired')
	assert.doesNotMatch(cookies(forged), /helios_session=[^;]/)
	const noCookie = await call(`/auth/callback?code=code-ada&state=${new URL(start.headers.get('Location')!).searchParams.get('state')}`)
	assert.equal(noCookie.headers.get('Location'), '/login?error=expired')
})

test('a synced report is stored exactly and replaced only by a newer one', async () => {
	const cookie = await signIn('sync')
	const key = await newSyncKey(cookie)
	const signed = computer()
	const now = Date.now()

	// Larger than one stored piece, with characters that take two UTF-16 units.
	const big = { engaged_seconds: 1200, blocks: Array.from({ length: 9000 }, (_, i) => block(now - i * 1000, `🙂 ${'é'.repeat(40)} ${i}`)) }
	const body = signed(big, now - 2000)
	assert.ok(JSON.parse(body).payload.length > 1_300_000)
	const res = await call('/api/v1/reports', { method: 'POST', body, key })
	assert.equal(res.status, 200, await res.clone().text())
	const { account, url } = (await res.json()) as { account: string; url: string }
	assert.match(account, /^td-[0-9a-f]{12}$/)
	assert.equal(url, `${SITE}/dashboard`)
	let stored = await reports(cookie)
	assert.deepEqual(stored.map((c) => c.id), [account])
	assert.deepEqual(stored[0]!.report, JSON.parse(JSON.parse(body).payload))

	const older = await call('/api/v1/reports', { method: 'POST', body: signed({ engaged_seconds: 1, blocks: [] }, now - 5000), key })
	assert.equal(older.status, 409)
	const newer = await call('/api/v1/reports', { method: 'POST', body: signed({ engaged_seconds: 600, blocks: [block(now - 1000)] }, now), key })
	assert.equal(newer.status, 200)
	stored = await reports(cookie)
	assert.equal(stored.length, 1)
	assert.deepEqual(stored[0]!.report.report, { engaged_seconds: 600, blocks: [block(now - 1000)] })
	assert.equal((await me(cookie)).computers.length, 1)
})

test('reports that fail helios\'s checks are refused', async () => {
	const cookie = await signIn('strict')
	const key = await newSyncKey(cookie)
	const signed = computer()
	const now = Date.now()
	const post = (body: string, k = key) => call('/api/v1/reports', { method: 'POST', body, key: k })

	const good = signed({ engaged_seconds: 600, blocks: [block(now - 1000)] })
	assert.equal((await post(good, '')).status, 401)
	assert.equal((await post(good, 'tdk_notarealkey')).status, 401)
	const edited = JSON.parse(good)
	edited.payload = edited.payload.replace('"engaged_seconds":600', '"engaged_seconds":999')
	assert.equal((await post(JSON.stringify(edited))).status, 400)
	assert.equal((await post(signed({ blocks: [] }, now - 8 * DAY))).status, 400, 'expired')
	assert.equal((await post(signed({ blocks: [] }, now + DAY))).status, 400, 'made in the future')
	assert.equal((await post(signed({ blocks: [block(now + 3600_000)] }))).status, 400, 'activity after it was made')
	assert.equal((await post('{"v":1}')).status, 400)
	assert.deepEqual(await reports(cookie), [])

	// A computer's hours count for one person.
	assert.equal((await post(good)).status, 200)
	const otherCookie = await signIn('other')
	const other = await me(otherCookie)
	const again = await post(signed({ engaged_seconds: 600, blocks: [] }, now + 1000), await newSyncKey(otherCookie))
	assert.equal(again.status, 409)
	assert.deepEqual(other.computers, [])
})

test('settings: revoking a key, and removing a computer', async () => {
	const cookie = await signIn('settings')
	const signed = computer()
	const body = signed({ engaged_seconds: 600, blocks: [block(Date.now() - 1000)] })

	// The site takes no stats file: a computer reaches it only by syncing.
	assert.equal((await call('/api/reports', { method: 'POST', body, cookie, origin: SITE })).status, 404)
	const oldKey = await newSyncKey(cookie)
	const newKey = await newSyncKey(cookie, 'replacement')
	const up = await call('/api/v1/reports', { method: 'POST', body, key: oldKey })
	assert.equal(up.status, 200)
	const { account: id } = (await up.json()) as { account: string }

	await revokeSyncKey(cookie, oldKey)
	const fresh = signed({ engaged_seconds: 700, blocks: [] }, Date.now() + 1000)
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: fresh, key: oldKey })).status, 401)
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: fresh, key: newKey })).status, 200)

	const stranger = await signIn('stranger')
	assert.equal((await call(`/api/computers/${id}`, { method: 'DELETE', cookie: stranger, origin: SITE })).status, 404)
	assert.equal((await reports(cookie)).length, 1)
	assert.equal((await call(`/api/computers/${id}`, { method: 'DELETE', cookie, origin: SITE })).status, 200)
	assert.deepEqual(await reports(cookie), [])
	assert.deepEqual((await me(cookie)).computers, [])
})

test('the site adds up the dashboard: day totals for all projects, blocks for one', async () => {
	const cookie = await signIn('totals')
	const end = Date.now() - 60_000
	const day = new Date(end - 600_000).toISOString().slice(0, 10)
	const blocks = [{ ...block(end, 'a'), prompts: 2, tools: ['amp'] }, { ...block(end, 'b'), engaged_seconds: 300, prompts: 1, tools: [] }]
	// The day's total counts the two projects at once only once.
	const body = computer()({ engaged_seconds: 600, blocks, days: [{ date: day, engaged_seconds: 600 }] })
	assert.equal((await call('/api/v1/reports', { method: 'POST', body, key: await newSyncKey(cookie) })).status, 200)
	const ask = async (q: string) => {
		const res = await call('/api/dashboard?tz=UTC&days=7' + q, { cookie })
		assert.equal(res.status, 200)
		return (await res.json()) as { engaged_seconds: number; prompts: number; project: { key: string } | null; projects: { key: string; engaged_seconds: number }[]; tools: { tool: string }[]; computers: unknown[] }
	}
	const all = await ask('')
	assert.deepEqual([all.engaged_seconds, all.prompts, all.computers.length], [600, 3, 1])
	assert.deepEqual(all.projects.map((p) => [p.key, p.engaged_seconds]), [['a', 600], ['b', 300]])
	assert.deepEqual(all.tools.map((x) => x.tool), ['amp', 'unknown'])
	const b = await ask('&project=b')
	assert.deepEqual([b.engaged_seconds, b.prompts, b.project?.key], [300, 1, 'b'])
	assert.equal((await call('/api/dashboard')).status, 401)
	assert.equal((await call('/api/dashboard?user=1', { cookie })).status, 403)
})

test('only reviewers see other people, in the review app', async () => {
	const member = await signIn('member')
	const admin = await signIn('admin')
	assert.deepEqual([(await me(admin)).admin, (await me(admin)).level, (await me(member)).level], [true, 0, null])
	await call('/api/v1/reports', { method: 'POST', body: computer()({ engaged_seconds: 600, blocks: [] }), key: await newSyncKey(member) })

	assert.equal((await call('/review/', { cookie: member })).headers.get('Location'), '/dashboard')
	assert.equal((await call('/api/review/people', { cookie: member })).status, 403)
	assert.equal((await call('/api/report?user=1', { cookie: member })).status, 403)

	assert.match(await (await call('/review/', { cookie: admin })).text(), /<html[^>]* data-staff[\s\S]*<title>helios review</)
	// Only a reviewer's pages are marked to show the Review links.
	for (const page of ['/', '/dashboard', '/projects', '/settings']) {
		assert.match(await (await call(page, { cookie: admin })).text(), /<html[^>]* data-staff[\s\S]*class="staff-only"[^>]*>Review</, page)
		assert.doesNotMatch(await (await call(page, { cookie: member })).text(), /<html[^>]* data-staff/, page)
	}
	// The addresses the review pages had, and ones someone would guess, lead to the app.
	for (const guess of ['/review', '/admin', '/reviewer.html', '/people', '/people.html']) assert.equal((await call(guess, { cookie: admin })).headers.get('Location'), '/review/', guess)
	assert.equal((await call('/person?slack=UMEMBER', { cookie: admin })).headers.get('Location'), '/review/#/person/UMEMBER')
	assert.equal((await call('/person.html?id=7', { cookie: admin })).headers.get('Location'), '/review/#/person/id%3A7')
	const { people } = (await (await call('/api/review/people', { cookie: admin })).json()) as { people: { id: number; slack_id: string; engaged_seconds: number; computers: number }[] }
	const row = people.find((p) => p.slack_id === 'UMEMBER')!
	assert.deepEqual([row.engaged_seconds, row.computers], [600, 1])
	assert.equal((await reports(admin, `?user=${row.id}`)).length, 1)
	for (const id of ['999999', 'x', '1e3']) assert.equal((await call(`/api/report?user=${id}`, { cookie: admin })).status, 404, id)
})

type LogRow = { event: string; computer_id: string; refusal: string; flagged: number; engaged_seconds: number; past_added_seconds: number | null; findings: string[]; remarks: string[] }
type Review = {
	person: { id: number; name: string | null; slack_id: string; deleted_at: number | null }
	computers: { id: string }[]
	accounts: { id: number; deleted_at: number | null }[]
	counts: { entries: number; flagged: number; refused: number }
	unchecked_seconds: number
	impossible_days: string[]
	log: LogRow[]
	more: number | null
}

const day = (ms: number) => new Date(ms).toISOString().slice(0, 10)

test('reviewers look a person up by Slack ID and read their log', async () => {
	const admin = await signIn('admin')
	const cookie = await signIn('logged')
	const key = await newSyncKey(cookie)
	const review = async (query = 'slack=ulogged') => {
		const res = await call(`/api/review/person?${query}`, { cookie: admin })
		assert.equal(res.status, 200, await res.clone().text())
		return (await res.json()) as Review
	}
	const signed = computer()
	const now = Date.now()
	const days = (totals: Record<number, number>) => Object.entries(totals).map(([ago, engaged_seconds]) => ({ date: day(now - Number(ago) * DAY), engaged_seconds }))
	const sync = async (report: object, generatedAt: number) => {
		const res = await call('/api/v1/reports', { method: 'POST', body: signed(report, generatedAt), key })
		assert.equal(res.status, 200, await res.clone().text())
		return (await review()).log[0]!
	}
	assert.equal((await review()).person.name, '<i>logged</i>', 'reviewers see the Slack name, not the Hack Club Auth one')

	// Only admins, and only for people who exist. A Slack ID no one has signed in with has only its access and bans.
	assert.equal((await call('/api/review/person?slack=ULOGGED', { cookie })).status, 403)
	assert.equal((await call('/review/', { cookie })).headers.get('Location'), '/dashboard')
	assert.equal((await call('/review/', { cookie: admin })).status, 200)
	for (const query of ['id=999999', 'id=1e3', '']) assert.equal((await call(`/api/review/person?${query}`, { cookie: admin })).status, 404, query)
	assert.equal(((await (await call('/api/review/person?slack=UNOBODY', { cookie: admin })).json()) as { signed_in: boolean }).signed_in, false)
	assert.deepEqual([(await review()).person.slack_id, (await review()).log], ['ULOGGED', []])

	// A first report has nothing to be compared with: noted, not flagged.
	let row = await sync({ engaged_seconds: 4200, blocks: [], days: days({ 10: 3600, 4: 600 }) }, now - 3 * DAY)
	assert.deepEqual([row.event, row.flagged, row.findings.length, row.engaged_seconds], ['sync', 0, 0, 4200])
	assert.equal(row.remarks[0], 'First sync: 1h 10m prior history (unchecked).')
	assert.equal((await review()).unchecked_seconds, 4200)

	// Three days later: today's work, and half an hour that moved to the day
	// before (a change of time zone). Nothing wrong.
	row = await sync({ engaged_seconds: 6000, blocks: [], days: days({ 11: 1800, 10: 1800, 4: 600, 0: 1800 }) }, now - 3000)
	assert.deepEqual([row.flagged, row.past_added_seconds, row.findings], [0, 0, []])

	// An hour appears on a day that was long over.
	row = await sync({ engaged_seconds: 9600, blocks: [], days: days({ 11: 1800, 10: 5400, 4: 600, 0: 1800 }) }, now - 2000)
	assert.deepEqual([row.flagged, row.past_added_seconds], [1, 3600])
	assert.match(row.findings.join(' '), /1h 00m to days that had already ended/)
	assert.match(row.findings.join(' '), /only 0m elapsed/)

	// More time today than has passed since the last report.
	row = await sync({ engaged_seconds: 9600 + 7200, blocks: [], days: days({ 11: 1800, 10: 5400, 4: 600, 0: 9000 }) }, now - 1000)
	assert.deepEqual([row.flagged, row.past_added_seconds, row.findings.length], [1, 0, 1])
	assert.match(row.findings[0]!, /Added 2h 00m active time, but only 0m elapsed/)

	// Refused reports are in the log too. An edited one is flagged; a late one is not.
	const edited = JSON.parse(signed({ engaged_seconds: 600, blocks: [] }, now))
	edited.payload = edited.payload.replace('"engaged_seconds":600', '"engaged_seconds":99999')
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: JSON.stringify(edited), key })).status, 400)
	row = (await review()).log[0]!
	assert.deepEqual([row.event, row.flagged, row.engaged_seconds], ['sync', 1, 99999])
	assert.match(row.refusal, /contents modified/)
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: signed({ blocks: [] }, now - 5000), key })).status, 409)
	row = (await review()).log[0]!
	assert.deepEqual([row.flagged, row.refusal], [0, 'A newer report already exists for this computer.'])

	// Removing a computer is logged, and doesn't give it a clean start.
	const id = (await review()).computers[0]!.id
	assert.equal((await call(`/api/computers/${id}`, { method: 'DELETE', cookie, origin: SITE })).status, 200)
	row = (await review()).log[0]!
	assert.deepEqual([row.event, row.computer_id, row.engaged_seconds], ['remove', id, 16800])
	row = await sync({ engaged_seconds: 16800 + 36000, blocks: [], days: days({ 5: 36000 + 16800 }) }, now)
	assert.equal(row.flagged, 1)
	assert.match(row.findings.join(' '), /Added 10h 00m active time/)
	assert.match(row.remarks.join(' '), /removed and re-added/)

	// The counts, and the log narrowed to what was flagged or refused.
	const all = await review()
	assert.deepEqual(all.counts, { entries: 8, flagged: 4, refused: 2 })
	assert.equal(all.unchecked_seconds, 4200)
	assert.equal((await review('slack=ULOGGED&show=flagged')).log.length, 4)
	assert.deepEqual((await review('slack=ULOGGED&show=refused')).log.map((r) => r.flagged), [0, 1])
	assert.deepEqual((await review(`id=${all.person.id}`)).counts, all.counts)
	const { people } = (await (await call('/api/review/people', { cookie: admin })).json()) as { people: { slack_id: string; flagged: number }[] }
	assert.equal(people.find((p) => p.slack_id === 'ULOGGED')!.flagged, 4)

	// Two computers that together claim more than a day holds.
	const second = computer()
	const busy = { engaged_seconds: 14 * 3600, blocks: [], days: days({ 5: 14 * 3600 }) }
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: second(busy, now), key })).status, 200)
	const both = await review()
	assert.equal(both.log[0]!.flagged, 0)
	assert.equal(both.impossible_days.length, 1)
	assert.match(both.impossible_days[0]!, new RegExp(`^${day(now - 5 * DAY)}: 28h 40m across computers \\(over 24h\\)`))

	// A day that left the report's window doesn't hide time added to a later
	// one, and a new version of helios is pointed out.
	const third = computer()
	const old = { engaged_seconds: 4200, blocks: [], days: days({ 20: 3600, 9: 600 }) }
	// helios v1.3.0 and older name their version teardrop_version.
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: third(old, now - 4 * DAY, 'v0.0.1', 'teardrop_version'), key })).status, 200)
	const slid = { engaged_seconds: 4200, blocks: [], days: days({ 9: 4200 }) }
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: third(slid, now, 'v0-next'), key })).status, 200)
	row = (await review()).log[0]!
	assert.deepEqual([row.flagged, row.past_added_seconds], [1, 3600])
	assert.match(row.remarks.join(' '), /helios version changed \(v0\.0\.1 → v0-next\).*Unreleased build: helios v0-next\./)

	// Deleting the account signs the person out and keeps what it sent for reviewers.
	const before = await review()
	assert.equal(before.computers.length, 3)
	assert.equal((await call('/api/account', { method: 'DELETE', cookie, origin: SITE })).status, 200)
	assert.equal((await call('/api/me', { cookie })).status, 401)
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: signed({ blocks: [] }, now + 500), key })).status, 401)
	const left = await review()
	assert.ok(left.person.deleted_at! >= now)
	assert.deepEqual([left.person.id, left.person.slack_id, left.computers], [before.person.id, 'ULOGGED', before.computers])
	assert.deepEqual(left.log.slice(0, 2).map((r) => r.event), ['delete', 'sync'])
	assert.deepEqual(left.counts, { ...before.counts, entries: before.counts.entries + 1 })
	const listed = ((await (await call('/api/review/people', { cookie: admin })).json()) as { people: { slack_id: string; flagged: number; computers: number; deleted_at: number | null }[] }).people.find((p) => p.slack_id === 'ULOGGED')!
	assert.deepEqual([listed.flagged, listed.computers, Boolean(listed.deleted_at)], [before.counts.flagged, 3, true])

	// Signing in again makes a new, empty account, which the Slack ID now finds.
	// A computer the deleted account held syncs to it from scratch.
	const backCookie = await signIn('logged')
	const back = await me(backCookie)
	const backKey = await newSyncKey(backCookie)
	assert.deepEqual(back.computers, [])
	const fresh = await review()
	assert.notEqual(fresh.person.id, before.person.id)
	assert.deepEqual([fresh.person.deleted_at, fresh.log, fresh.accounts.map((a) => a.id)], [null, [], [before.person.id]])
	const more = { engaged_seconds: 16800 + 36000 + 7200, blocks: [], days: days({ 5: 16800 + 36000 + 7200 }) }
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: signed(more, now + 1000), key: backKey })).status, 200)
	const synced = await review()
	assert.deepEqual([synced.log.length, synced.computers.length], [1, 1])
	assert.ok(!before.computers.some((c) => c.id === synced.computers[0]!.id), 'stored under its alias')
	assert.deepEqual((await review(`id=${before.person.id}`)).computers, before.computers)
})

type Change = [string, number, number]
type Detail = { bytes: number; blocks: number; first_block: number | null; last_block: number | null; active_days: number; project_count: number; prompts: number; skipped_prompts: number; tokens_in: number; tokens_out: number; lines_added: number; lines_removed: number; lines_kept: number; tools: string[]; full?: boolean; days?: Change[]; projects?: Change[] }

test('a log entry says what the report held and what changed, and a computer has a history', async () => {
	const admin = await signIn('admin')
	const cookie = await signIn('detailed')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const review = async (query = '') => {
		const res = await call(`/api/review/person?slack=UDETAILED${query}`, { cookie: admin })
		assert.equal(res.status, 200, await res.clone().text())
		return (await res.json()) as { counts: { entries: number }; log: (LogRow & { detail: Detail | null })[] }
	}
	const project = (name: string, engaged_seconds: number, more = {}) => ({ project: { key: `/home/x/${name}`, name }, engaged_seconds, ...more })
	const days = (totals: Record<number, number>) => Object.entries(totals).map(([ago, engaged_seconds]) => ({ date: day(now - Number(ago) * DAY), engaged_seconds }))
	const laptop = computer()
	const send = async (signed: string) => {
		const res = await call('/api/v1/reports', { method: 'POST', body: signed, key })
		assert.equal(res.status, 200, await res.clone().text())
		return ((await res.json()) as { account: string }).account
	}

	// A first report: what it held, and every day and project in it.
	const work = { prompts: 5, tokens_in: 1000, tokens_out: 200, lines_added: 30, lines_removed: 4, lines_kept: 20 }
	const blocks = [
		{ ...block(now - 4 * DAY, 'notes'), ...work, tools: ['codex', 'claude-code'] },
		{ ...block(now - 10 * DAY, 'site'), prompts: 3, tokens_in: 500, tools: ['codex'] },
	]
	const first = laptop({ engaged_seconds: 4200, blocks, projects: [project('site', 3600, { noise_prompts: 2, repeat_prompts: 1 }), project('notes', 600)], days: days({ 10: 3600, 4: 600 }) }, now - 5000)
	const id = await send(first)
	let detail = (await review()).log[0]!.detail!
	const { days: listed, projects: named, ...held } = detail
	assert.deepEqual(held, {
		bytes: Buffer.byteLength(JSON.parse(first).payload),
		blocks: 2,
		first_block: now - 10 * DAY - 600_000,
		last_block: now - 4 * DAY,
		active_days: 2,
		project_count: 2,
		prompts: 8,
		skipped_prompts: 3,
		tokens_in: 1500,
		tokens_out: 200,
		lines_added: 30,
		lines_removed: 4,
		lines_kept: 20,
		tools: ['claude-code', 'codex'],
		full: true,
	})
	assert.deepEqual(listed, [[day(now - 4 * DAY), 0, 600], [day(now - 10 * DAY), 0, 3600]])
	assert.deepEqual(named, [['site', 0, 3600], ['notes', 0, 600]])

	// The next one: only what changed, the largest change first.
	await send(laptop({ engaged_seconds: 6300, blocks: [], projects: [project('site', 3600), project('notes', 2400), project('cli', 300)], days: days({ 10: 3600, 4: 600, 0: 2100 }) }, now - 4000))
	detail = (await review()).log[0]!.detail!
	assert.deepEqual([detail.full, detail.days, detail.projects], [false, [[day(now), 0, 2100]], [['notes', 600, 2400], ['cli', 0, 300]]])

	// A day that left the report's window is not a change. Its project's time going is.
	await send(laptop({ engaged_seconds: 2700, blocks: [], projects: [project('notes', 2400), project('cli', 300)], days: days({ 4: 600, 0: 2100 }) }, now - 3000))
	detail = (await review()).log[0]!.detail!
	assert.deepEqual([detail.days, detail.projects], [[], [['site', 3600, 0]]])

	// A refused report still says what it claimed to hold.
	const edited = JSON.parse(laptop({ engaged_seconds: 600, blocks: [block(now - DAY)] }, now - 2000))
	edited.payload = edited.payload.replace('"engaged_seconds":600', '"engaged_seconds":99999')
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: JSON.stringify(edited), key })).status, 400)
	const refused = (await review()).log[0]!
	assert.deepEqual([refused.flagged, refused.detail!.blocks, refused.detail!.days], [1, 1, undefined])

	// One computer's history, apart from another's.
	const desktop = computer()
	const latest = desktop({ engaged_seconds: 600, blocks: [block(now - DAY, 'game')], days: days({ 1: 600 }) }, now - 1000)
	const other = await send(latest)
	assert.deepEqual((await review()).log.map((r) => r.computer_id), [other, id, id, id, id])
	assert.deepEqual((await review(`&computer=${id}`)).log.map((r) => r.computer_id), [id, id, id, id])
	assert.deepEqual((await review(`&computer=${other}&show=flagged`)).log, [])
	assert.deepEqual((await review('&computer=td-000000000000')).log, [])
	// Without totals per project, a report's work blocks say which projects it had.
	assert.deepEqual((await review(`&computer=${other}`)).log[0]!.detail!.projects, [['game', 0, 600]])

	// The latest report of a computer in full, and the whole log, for admins only.
	const full = await call(`/api/review/report?computer=${other}`, { cookie: admin })
	assert.equal(full.status, 200)
	const stored = (await full.json()) as { id: string; signature: string; report: unknown }
	assert.deepEqual([stored.id, stored.signature, stored.report], [other, JSON.parse(latest).key, JSON.parse(JSON.parse(latest).payload)])
	assert.equal((await call('/api/review/report?computer=td-000000000000', { cookie: admin })).status, 404)
	const download = await call('/api/review/log?slack=UDETAILED', { cookie: admin })
	assert.match(download.headers.get('Content-Disposition')!, /attachment; filename="helios-log-\d+\.json"/)
	const whole = (await download.json()) as { log: (LogRow & { detail: Detail | null })[] }
	assert.deepEqual([whole.log.length, whole.log.at(-1)!.detail!.projects], [5, [['site', 0, 3600], ['notes', 0, 600]]])
	for (const path of [`/api/review/report?computer=${other}`, '/api/review/log?slack=UDETAILED']) assert.equal((await call(path, { cookie })).status, 403, path)

	// Deleting the account leaves its log whole, project names too.
	assert.equal((await call('/api/account', { method: 'DELETE', cookie, origin: SITE })).status, 200)
	const kept = (await review('&order=newest')).log.filter((r) => r.event === 'sync')
	assert.equal(kept.length, 5)
	assert.deepEqual([kept.at(-1)!.detail!.days, kept.at(-1)!.detail!.blocks, kept.at(-1)!.detail!.projects], [listed, 2, [['site', 0, 3600], ['notes', 0, 600]]])
})

test('every report is kept in full, refused ones too, after the account is deleted', async () => {
	const admin = await signIn('admin')
	const cookie = await signIn('keeper')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const post = (body: string) => call('/api/v1/reports', { method: 'POST', body, key })
	const review = async () => {
		const res = await call('/api/review/person?slack=UKEEPER', { cookie: admin })
		return (await res.json()) as { person: { id: number }; log: (LogRow & { id: number; has_report: boolean })[] }
	}
	const kept = async (entry: number) => {
		const res = await call(`/api/review/report?entry=${entry}`, { cookie: admin })
		return res.status === 200 ? ((await res.json()) as { entry: number; id: string; refusal: string; signature: string; report: unknown }) : res.status
	}
	const bucket = (await server.getWorker<{ REPORTS: { list(options: { prefix: string }): Promise<{ objects: { key: string }[] }> } }>().getEnv()).REPORTS
	const files = async (prefix: string) => (await bucket.list({ prefix })).objects.map((o) => o.key)

	// Someone else's reports, which nothing below may touch.

	const signed = computer()
	const first = signed({ engaged_seconds: 600, blocks: [block(now - 9000, '🙂 café')] }, now - 3000)
	const second = signed({ engaged_seconds: 1200, blocks: [block(now - 9000, '🙂 café'), block(now - 4000, 'site')] }, now - 2000)
	// A report changed after it was signed is refused, and kept as it arrived.
	const forged = JSON.parse(signed({ engaged_seconds: 1800, blocks: [block(now - 1500, 'forged')] }, now - 1000))
	forged.payload = forged.payload.replace('"engaged_seconds":1800', '"engaged_seconds":180000')
	assert.deepEqual([(await post(first)).status, (await post(second)).status, (await post(JSON.stringify(forged))).status], [200, 200, 400])
	// A file that is not a helios report is refused and not kept.
	assert.equal((await post('{"private":"notes"}')).status, 400)

	const { person, log } = await review()
	assert.deepEqual(log.map((r) => r.has_report), [false, true, true, true])
	const [stray, refused, newer, older] = log.map((r) => r.id) as [number, number, number, number]
	const id = log[1]!.computer_id
	// Each entry opens its own report, not the computer's latest.
	for (const [entry, sent, refusal] of [[older, first, ''], [newer, second, ''], [refused, JSON.stringify(forged), log[1]!.refusal]] as const) {
		const got = await kept(entry)
		assert.notEqual(typeof got, 'number', `entry ${entry}`)
		if (typeof got === 'number') continue
		assert.deepEqual([got.entry, got.id, got.refusal, got.signature, got.report], [entry, id, refusal, JSON.parse(sent).key, JSON.parse(JSON.parse(sent).payload)])
	}
	assert.match(log[1]!.refusal, /contents modified/)
	assert.deepEqual([await kept(stray), await kept(999999), (await call('/api/review/report?entry=1e3', { cookie: admin })).status], [404, 404, 404])
	assert.equal((await call(`/api/review/report?entry=${older}`, { cookie })).status, 403, 'not even their own')
	assert.equal((await files(`${person.id}/${id}/`)).length, 3)

	// Removing the computer leaves its reports with reviewers.
	assert.equal((await call(`/api/computers/${id}`, { method: 'DELETE', cookie, origin: SITE })).status, 200)
	assert.equal(typeof (await kept(older)), 'object')

	// Deleting the account keeps them too.
	assert.equal((await call('/api/account', { method: 'DELETE', cookie, origin: SITE })).status, 200)
	for (const entry of [older, newer, refused]) assert.equal(typeof (await kept(entry)), 'object', `entry ${entry}`)
	assert.equal((await files(`${person.id}/${id}/`)).length, 3)
})

test('events from Amp\'s cloud are kept, no sync key reads them back, and the old cloud key signs nothing', async () => {
	const cookie = await signIn('cloudy')
	const key = await newSyncKey(cookie)
	const otherKey = await newSyncKey(await signIn('stranger'))
	const now = Date.now()
	// sim is larger than a JavaScript number holds exactly, and must be kept as sent.
	const line = (ago: number, event: string, more = '') => `{"t":"${new Date(now - ago).toISOString()}","tool":"amp","event":"${event}","session":"T-1"${more}}`
	const prompt = line(60_000, 'agent.start', ',"human":true,"git":"github.com/kid/site","judged":6,"real":6,"sim":18446744073709551615')
	const done = line(30_000, 'agent.end')
	const send = async (body: string, as = key) => {
		const res = await call('/api/v1/events', { method: 'POST', body, key: as })
		return res.status === 200 ? ((await res.json()) as { stored: number }).stored : res.status
	}
	type DB = { prepare(sql: string): { bind(...v: unknown[]): { all<T>(): Promise<{ results: T[] }>; first<T>(): Promise<T | null> }; run(): Promise<unknown> } }
	const env = await server.getWorker<{ DB: DB }>().getEnv()
	const id = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind('UCLOUDY').first<{ id: number }>())!.id
	const kept = async () => (await env.DB.prepare('SELECT line FROM relayed_events WHERE user_id = ? ORDER BY id').bind(id).all<{ line: string }>()).results.map((r) => r.line)

	assert.equal(await send(prompt, ''), 401, 'no sync key')
	const junk = ['not json', '{"tool":"claude-code","session":"T-1","t":"2026-01-01T00:00:00Z","event":"Stop"}', line(-3600_000, 'agent.end'), line(40 * DAY, 'agent.end'), ''].join('\n')
	assert.deepEqual([await send([prompt, junk, done].join('\n')), await send(prompt + '\n')], [2, 0], 'only Amp events from a sensible time, each once')
	assert.equal(await send(line(1000, 'agent.end', `,"cwd":"${'x'.repeat(600_000)}"`)), 413)
	assert.deepEqual(await kept(), [prompt, done])

	// No sync key reads events or a signing key back.
	for (const as of [key, otherKey]) assert.equal((await call('/api/v1/cloud?after=0', { key: as })).status, 404)

	// The key cloud threads once signed with was handed out, so what it signs is refused and flagged. Other computers sync as before.
	const old = oldCloudKeys(id)
	const refused = await call('/api/v1/reports', { method: 'POST', key, body: computer(old)({ engaged_seconds: 600, blocks: [block(now - 1000)] }) })
	assert.equal(refused.status, 400)
	assert.match(await refused.text(), /Retired cloud key/)
	const laptop = await call('/api/v1/reports', { method: 'POST', key, body: computer()({ engaged_seconds: 600, blocks: [block(now - 1000)] }) })
	assert.equal(laptop.status, 200, await laptop.clone().text())
	const admin = await signIn('admin')
	const { slack_id } = await me(cookie)
	const log = ((await (await call(`/api/review/person?slack=${slack_id}`, { cookie: admin })).json()) as Review).log
	assert.deepEqual(log.map((r) => [r.computer_id === old.id, r.flagged]), [[false, 0], [true, 1]])
	assert.ok(!(await me(cookie)).computers.some((c) => c.id === old.id), 'the refused report made no computer')

	// helios v0.5.2 on a computer still asks to take the events, and is told there are none for it.
	assert.equal((await call('/api/v1/events?computer=td-aaaaaaaaaaaa&after=0', { key })).status, 404)

	// Events from before the year a report covers go when more arrive.
	await env.DB.prepare(`UPDATE relayed_events SET received_at = ${now - 367 * DAY} WHERE event = 'agent.end' AND session = 'T-1'`).run()
	const newest = line(500, 'agent.end')
	assert.equal(await send(newest), 1)
	assert.deepEqual(await kept(), [prompt, newest])
})

test('reviewers have levels, which decide what they read, whom they add and ban, and what their keys do', async () => {
	const superadmin = await signIn('admin')
	const [neo, rev, member] = [await signIn('neo'), await signIn('rev'), await signIn('plain')]
	const memberKey = await newSyncKey(member)
	const review = (path: string, cookie: string, method = 'GET', body?: object) =>
		call(`/api/review${path}`, { method, cookie, origin: method === 'GET' ? undefined : SITE, body: body && JSON.stringify(body) })
	const status = async (...args: Parameters<typeof review>) => (await review(...args)).status
	const withKey = (path: string, key: string, method = 'GET', body?: object) => call(`/api/review${path}`, { method, key, body: body && JSON.stringify(body) })

	// Only those in ADMINS start with a place.
	assert.deepEqual([(await me(superadmin)).level, (await me(neo)).level, (await me(rev)).level], [0, null, null])
	for (const who of [neo, rev, member]) assert.equal(await status('/me', who), 403)
	assert.equal(await status('/me', ''), 401)

	// A superadmin adds people by Slack ID, as pasted from Slack, even before they sign in.
	assert.equal(await status('/team', superadmin, 'POST', { slack_id: ' <@uneo> ', level: 1, note: 'runs reviews' }), 200)
	assert.equal(await status('/team', superadmin, 'POST', { slack_id: 'UNOTYET', level: 2 }), 200)
	assert.equal(await status('/team', superadmin, 'POST', { slack_id: 'not an id', level: 2 }), 400)
	assert.equal(await status('/team', superadmin, 'POST', { slack_id: 'UREV', level: 3 }), 400)
	assert.equal(await status('/team', superadmin, 'POST', { slack_id: 'UADMIN', level: 2 }), 409, 'a superadmin is set in ADMINS')
	assert.equal((await call('/api/review/team', { method: 'POST', cookie: superadmin, body: '{"slack_id":"UREV","level":2}' })).status, 403, 'not from this site')
	assert.equal((await me(neo)).level, 1)

	// A neoadmin adds and removes reviewers, and no one at their own level or above.
	assert.equal(await status('/team', neo, 'POST', { slack_id: 'UREV', level: 2 }), 200)
	assert.equal(await status('/team', neo, 'POST', { slack_id: 'UOTHERNEO', level: 1 }), 403)
	assert.equal(await status('/team', superadmin, 'POST', { slack_id: 'UOTHERNEO', level: 1 }), 200)
	assert.equal(await status('/team', neo, 'POST', { slack_id: 'UOTHERNEO', level: 2 }), 403, 'demoting another neoadmin')
	for (const above of ['UOTHERNEO', 'UNEO', 'UADMIN']) assert.equal(await status(`/team/${above}`, neo, 'DELETE'), 403, above)
	assert.deepEqual([await status('/team/UNOTYET', neo, 'DELETE'), await status('/team/UNOTYET', neo, 'DELETE')], [200, 404])
	// A reviewer adds no one, and a member has no place at all.
	for (const who of [rev, member]) assert.equal(await status('/team', who, 'POST', { slack_id: 'UPLAIN', level: 2 }), 403)
	type Team = { superadmins: { slack_id: string }[]; reviewers: { slack_id: string; level: number; name: string | null; banned: number }[]; log: { action: string; slack_id: string; by_slack_id: string }[] }
	let team = (await (await review('/team', neo)).json()) as Team
	assert.deepEqual(team.superadmins.map((s) => s.slack_id), ['UADMIN', 'UOTHER'])
	assert.deepEqual(team.reviewers.map((r) => `${r.slack_id} ${r.level}`).sort(), ['UNEO 1', 'UOTHERNEO 1', 'UREV 2'])

	// A reviewer reads the hours a person submitted and nothing else. A neoadmin reads everything.
	const laptop = computer()
	const report = (engaged_seconds: number) => ({
		engaged_seconds,
		blocks: [{ ...block(Date.now() - 1000), project: { key: '/home/kid/site', name: 'site' }, prompts: 3, lines_added: 40, lines_removed: 5 }],
		projects: [{ project: { key: '/home/kid/site', name: 'site' }, engaged_seconds: engaged_seconds - 1800 }, { project: { key: 'game', name: 'game' }, engaged_seconds: 1800 }],
	})
	const sync = async (engaged: number) => (await call('/api/v1/reports', { method: 'POST', body: laptop(report(engaged)), key: memberKey })).status
	assert.equal(await sync(5400), 200)
	const seen = (await (await review('/person?slack=uplain', rev)).json()) as { limited: boolean; submissions: object[]; ban: { reason: string } | null }
	assert.deepEqual(Object.keys(seen).sort(), ['ban', 'deleted_accounts', 'flagged_reports', 'limited', 'person', 'submissions'])
	assert.deepEqual([seen.limited, seen.submissions], [true, []])
	assert.doesNotMatch(JSON.stringify(seen), /home\/kid|td-[0-9a-f]|"id"|site|game/)
	const full = (await (await review('/person?slack=UPLAIN', neo)).json()) as Review & { projects: { key: string }[]; bans: object[]; activity: { name: string; blocks: number[][] }[] }
	assert.deepEqual([full.log.length, full.computers.length, full.projects[0]!.key, full.bans], [1, 1, '/home/kid/site', []])
	// The graphs get each work block as numbers: its times, engaged seconds, prompts, tokens, and lines, and which computer sent it.
	const [drawn] = full.activity
	assert.deepEqual([full.activity.length, drawn!.name, drawn!.blocks.map((b) => [b[1]! - b[0]!, ...b.slice(2)])], [1, 'site', [[600_000, 600, 3, 0, 0, 40, 5, 0, 0]]])
	// Account numbers count up, so a reviewer can't go through people by them.
	assert.deepEqual([await status(`/person?id=${full.person.id}`, rev), await status(`/person?id=${full.person.id}`, neo)], [404, 200])
	for (const path of ['/people', '/team', '/bans', '/log?slack=UPLAIN', `/report?computer=${full.computers[0]!.id}`]) {
		assert.deepEqual([await status(path, rev), await status(path, neo)], [403, 200], path)
	}
	assert.deepEqual([(await call(`/api/report?user=${full.person.id}`, { cookie: rev })).status, (await call(`/api/report?user=${full.person.id}`, { cookie: neo })).status], [403, 200])
	// The app's page and script are for reviewers of any level.
	assert.match(await (await call('/dashboard', { cookie: rev })).text(), /<html[^>]* data-staff[\s\S]*class="staff-only"[^>]*>Review</)
	assert.match(await (await call('/review/review.js', { cookie: rev })).text(), /api\/review/)
	assert.equal((await call('/review/review.js', { cookie: member })).headers.get('Location'), '/dashboard')

	// A reviewer makes keys, which act as they do. The key is shown once and not kept.
	assert.equal(await status('/keys', rev, 'POST', { name: ' ' }), 400)
	assert.equal(await status('/keys', member, 'POST', { name: 'bot' }), 403)
	const made = (await (await review('/keys', rev, 'POST', { name: 'bot' })).json()) as { id: number; key: string }
	assert.match(made.key, /^tdr_[A-Za-z0-9_-]{32}$/)
	const listed = (await (await review('/keys', rev)).json()) as { keys: { name: string; hint: string; key?: string; hash?: string }[] }
	assert.deepEqual(listed.keys.map((k) => [k.name, k.hint, k.key, k.hash]), [['bot', made.key.slice(0, 9), undefined, undefined]])
	assert.deepEqual(await (await withKey('/me', made.key)).json(), { name: '<i>rev</i>', slack_id: 'UREV', level: 2, by_key: true })
	assert.equal(((await (await withKey('/person?slack=UPLAIN', made.key)).json()) as { limited: boolean }).limited, true)
	assert.equal((await withKey('/people', made.key)).status, 403, 'a reviewer\'s key reads no more than they do')
	assert.equal((await withKey('/keys', made.key, 'POST', { name: 'more' })).status, 403, 'a key makes no keys')
	assert.deepEqual([(await withKey('/me', 'tdr_not-a-key')).status, (await withKey('/me', memberKey)).status], [401, 401], 'a sync key is not a review key')
	assert.equal(await status(`/keys/${made.id}`, neo, 'DELETE'), 404, 'someone else\'s key')
	const neoKey = ((await (await review('/keys', neo, 'POST', { name: 'ci' })).json()) as { key: string }).key
	assert.equal((await withKey('/people', neoKey)).status, 200)
	// A key follows its maker's level.
	assert.equal(await status('/team', superadmin, 'POST', { slack_id: 'UREV', level: 1 }), 200)
	assert.equal((await withKey('/people', made.key)).status, 200)
	assert.equal(await status('/team', superadmin, 'POST', { slack_id: 'UREV', level: 2 }), 200)
	assert.equal((await withKey('/people', made.key)).status, 403)

	// Bans last until lifted, and are only on people below the one who bans.
	const ban = (cookie: string, body: object) => review('/bans', cookie, 'POST', body)
	assert.equal((await ban(rev, { slack_id: 'UPLAIN', reason: 'no' })).status, 403, 'a reviewer bans no one')
	assert.equal((await ban(neo, { slack_id: 'UPLAIN', reason: ' ' })).status, 400, 'a ban needs a reason')
	// A request for a length is refused, so a script can't believe it issued a short ban.
	for (const days of [1, 7, '', null]) {
		const asked = await ban(neo, { slack_id: 'UPLAIN', reason: 'x', days })
		assert.deepEqual([asked.status, /don’t expire/.test(await asked.text())], [400, true], String(days))
	}
	assert.equal((await me(member)).ban, null)
	for (const above of ['UOTHERNEO', 'UNEO', 'UADMIN']) assert.equal((await ban(neo, { slack_id: above, reason: 'x' })).status, 403, above)
	assert.equal((await ban(superadmin, { slack_id: 'UOTHER', reason: 'x' })).status, 403, 'another superadmin')
	const temp = (await (await ban(neo, { slack_id: 'UPLAIN', reason: 'Edited reports' })).json()) as { id: number }
	// Nothing new is taken from them. They are told they are banned until it is lifted, but not why.
	const refused = await call('/api/v1/reports', { method: 'POST', body: laptop(report(6000)), key: memberKey })
	assert.equal(refused.status, 403)
	const said = await refused.text()
	assert.match(said, /This account is banned/)
	assert.doesNotMatch(said, /Edited reports/)
	assert.equal((await call('/api/v1/events', { method: 'POST', body: '', key: memberKey })).status, 403)
	// They can still sign in and see what they had.
	const banned = await me(member)
	assert.deepEqual(banned.ban, { until: null })
	const theirs = (await (await call('/api/report', { cookie: member })).json()) as { ban: object; computers: object[] }
	assert.deepEqual([theirs.ban, theirs.computers.length], [{ until: null }, 1])
	assert.equal(((await (await review('/person?slack=UPLAIN', rev)).json()) as typeof seen).ban?.reason, 'Edited reports')
	// Each account view says what the visitor may change of that person: the levels they may give, and whether they may remove, ban, or lift.
	type Access = { level: number | null; levels: number[]; remove: boolean; ban: boolean; lift: boolean }
	const access = async (who: string, cookie: string) => ((await (await review(`/person?slack=${who}`, cookie)).json()) as { access: Access }).access
	assert.deepEqual(await access('UPLAIN', neo), { level: null, levels: [2], remove: false, ban: true, lift: true })
	assert.deepEqual(await access('UPLAIN', superadmin), { level: null, levels: [1, 2], remove: false, ban: true, lift: true })
	assert.deepEqual(await access('UREV', neo), { level: 2, levels: [], remove: true, ban: true, lift: false })
	assert.deepEqual(await access('UREV', superadmin), { level: 2, levels: [1], remove: true, ban: true, lift: false })
	assert.deepEqual(await access('UOTHERNEO', neo), { level: 1, levels: [], remove: false, ban: false, lift: false }, 'a neoadmin, at their own level')
	assert.deepEqual(await access('UADMIN', superadmin), { level: 0, levels: [], remove: false, ban: false, lift: false })
	// A Slack ID that has never signed in opens the same view with its access and bans, so they can be added or banned first.
	const unseen = (await (await review('/person?slack=u0new', neo)).json()) as { signed_in: boolean; person: object; access: Access; bans: object[] }
	assert.deepEqual(unseen, { signed_in: false, person: { slack_id: 'U0NEW' }, access: { level: null, levels: [2], remove: false, ban: true, lift: false }, bans: [] })
	assert.equal(await status('/person?slack=U0NEW', rev), 404, 'a reviewer reads only people who have signed in')
	assert.equal(await status('/person?slack=not-an-id', neo), 400)

	// Lifting it. It holds until then, however long that is.
	const env = await server.getWorker<{ DB: { prepare(sql: string): { run(): Promise<unknown> } } }>().getEnv()
	await env.DB.prepare(`UPDATE bans SET at = ${Date.now() - 400 * DAY} WHERE id = ${temp.id}`).run()
	assert.notEqual((await me(member)).ban, null)
	assert.deepEqual([await status(`/bans/${temp.id}`, rev, 'DELETE'), await status(`/bans/${temp.id}`, neo, 'DELETE'), await status(`/bans/${temp.id}`, neo, 'DELETE')], [403, 200, 404])
	assert.deepEqual([(await me(member)).ban, await sync(6000)], [null, 200])

	// A banned reviewer can't review, and neither can their key. A neoadmin can't undo a superadmin's ban.
	const forever = (await (await ban(superadmin, { slack_id: 'UREV', reason: 'Left the team' })).json()) as { id: number }
	assert.deepEqual(await access('UREV', neo), { level: 2, levels: [], remove: true, ban: false, lift: false }, 'a superadmin\'s ban')
	assert.deepEqual([await status('/me', rev), (await withKey('/me', made.key)).status, (await call('/review/', { cookie: rev })).headers.get('Location')], [403, 403, '/dashboard'])
	assert.deepEqual([await status(`/bans/${forever.id}`, neo, 'DELETE'), (await ban(neo, { slack_id: 'UREV', reason: 'replaced' })).status], [403, 403])
	team = (await (await review('/team', neo)).json()) as Team
	assert.equal(team.reviewers.find((r) => r.slack_id === 'UREV')!.banned, 1)
	assert.equal(await status(`/bans/${forever.id}`, superadmin, 'DELETE'), 200)
	assert.equal(await status('/me', rev), 200)

	// Removing a reviewer ends their keys too. Every change is on record.
	assert.equal(await status('/team/UREV', neo, 'DELETE'), 200)
	assert.deepEqual([await status('/me', rev), (await withKey('/me', made.key)).status], [403, 401])
	team = (await (await review('/team', superadmin)).json()) as Team
	for (const [action, slack, by] of [['add', 'UNEO', 'UADMIN'], ['change', 'UREV', 'UADMIN'], ['ban', 'UPLAIN', 'UNEO'], ['unban', 'UREV', 'UADMIN'], ['remove', 'UREV', 'UNEO']]) {
		assert.ok(team.log.some((l) => l.action === action && l.slack_id === slack && l.by_slack_id === by), `${action} ${slack} by ${by}`)
	}
})

test('migration 0012 makes timed bans in force permanent and leaves ones that ran out over', () => {
	const db = new DatabaseSync(':memory:')
	const migrations = new URL('../../server/db/migrations/', import.meta.url)
	for (const file of readdirSync(migrations).sort().filter((f) => f < '0012')) db.exec(readFileSync(new URL(file, migrations), 'utf8'))
	const now = Date.now()
	const add = db.prepare('INSERT INTO bans (slack_id, reason, by_slack_id, by_level, at, until, lifted_at, lifted_by) VALUES (?, ?, ?, 1, ?, ?, ?, ?)')
	add.run('URANOUT', 'ran out', 'UNEO', now - 9 * DAY, now - 2 * DAY, null, null)
	add.run('UTIMED', 'timed', 'UNEO', now - DAY, now + 6 * DAY, null, null)
	add.run('ULIFTED', 'lifted', 'UNEO', now - 3 * DAY, now + 4 * DAY, now - DAY, 'UNEO')
	add.run('UFOREVER', 'forever', 'UNEO', now - DAY, null, null, null)
	db.exec(readFileSync(new URL('0012_permanent_bans.sql', migrations), 'utf8'))
	const rows = Object.fromEntries((db.prepare('SELECT slack_id, until, was_until, lifted_at, lifted_by FROM bans').all() as { slack_id: string }[]).map(({ slack_id, ...b }) => [slack_id, b]))
	assert.deepEqual(rows, {
		URANOUT: { until: now - 2 * DAY, was_until: now - 2 * DAY, lifted_at: now - 2 * DAY, lifted_by: null },
		UTIMED: { until: null, was_until: now + 6 * DAY, lifted_at: null, lifted_by: null },
		ULIFTED: { until: now + 4 * DAY, was_until: now + 4 * DAY, lifted_at: now - DAY, lifted_by: 'UNEO' },
		UFOREVER: { until: null, was_until: null, lifted_at: null, lifted_by: null },
	})
	const noted = db.prepare('SELECT by_slack_id, action, slack_id, detail FROM staff_log').all() as { slack_id: string; action: string; detail: string }[]
	assert.deepEqual(noted.map((l) => [l.slack_id, l.action]), [['UTIMED', 'permanent']])
	assert.equal(noted[0]!.detail, `was to end ${new Date(now + 6 * DAY).toISOString().slice(0, 16).replace('T', ' ')} UTC`)
})

test('anyone reads their own stats through the public API with a read key, unless banned', async () => {
	const cookie = await signIn('reader')
	const { slack_id } = await me(cookie)
	const syncKey = await newSyncKey(cookie)
	const keys = (method: string, path = '', body?: object) => call(`/api/keys${path}`, { method, cookie, origin: method === 'GET' ? undefined : SITE, body: body && JSON.stringify(body) })
	const read = (path: string, key: string) => call(`/api/public/v1${path}`, { key })

	// A read key is made while signed in, shown once, and listed by its start only.
	assert.equal((await call('/api/keys', { method: 'POST', cookie, body: '{"name":"x"}' })).status, 403, 'no Origin')
	assert.equal((await keys('POST', '', { name: ' ' })).status, 400)
	const made = (await (await keys('POST', '', { name: 'portfolio' })).json()) as { id: number; key: string }
	assert.match(made.key, /^tdp_/)
	const listed = (await (await keys('GET')).json()) as { keys: { name: string; hint: string }[] }
	assert.deepEqual(listed.keys.map((k) => [k.name, made.key.startsWith(k.hint)]), [['portfolio', true]])
	assert.doesNotMatch(JSON.stringify(listed), new RegExp(made.key))

	// Projects come with their repository. A folder on the computer, or a repository on a machine at home, stays private.
	const now = Date.now()
	const laptop = computer()
	const body = laptop({
		engaged_seconds: 5400,
		blocks: [{ ...block(now - 60_000, 'site'), project: { key: 'github.com/kid/site', name: 'site' } }, { ...block(now - 5000, 'game'), project: { key: '/home/kid/game', name: 'game' } }],
		projects: [{ project: { key: 'github.com/kid/site', name: 'site' }, engaged_seconds: 3600 }, { project: { key: '/home/kid/game', name: 'game' }, engaged_seconds: 1800 }, { project: { key: 'nas.local/volume1/homes/kid/app', name: 'app' }, engaged_seconds: 60 }],
		days: [{ date: '2026-01-02', engaged_seconds: 5400 }],
	})
	assert.equal((await call('/api/v1/reports', { method: 'POST', body, key: syncKey })).status, 200)
	const projects = (await (await read('/projects', made.key)).json()) as { projects: { name: string; repo: string | null; engaged_seconds: number; last_active: number }[] }
	assert.deepEqual(projects.projects.map((p) => [p.name, p.repo, p.engaged_seconds]), [['site', 'github.com/kid/site', 3600], ['game', null, 1800], ['app', null, 60]])
	assert.equal(projects.projects[0]!.last_active, now - 60_000)
	assert.doesNotMatch(JSON.stringify(projects), /home\/kid|homes|nas\.local|td-[0-9a-f]/)
	const mine = (await (await read('/me', made.key)).json()) as { slack_id: string; engaged_seconds: number }
	assert.deepEqual([mine.slack_id, mine.engaged_seconds], [slack_id, 5400])
	assert.deepEqual(await (await read('/days?since=2026-01-02', made.key)).json(), { days: [{ date: '2026-01-02', engaged_seconds: 5400 }] })
	assert.deepEqual(await (await read('/days?since=2026-01-03', made.key)).json(), { days: [] })

	// Another site may call it from the browser. Only a read key reads: not the sync key, not a session.
	const preflight = await call('/api/public/v1/projects', { method: 'OPTIONS', origin: 'https://portfolio.example' })
	assert.deepEqual([preflight.status, preflight.headers.get('Access-Control-Allow-Origin'), preflight.headers.get('Access-Control-Allow-Headers')], [204, '*', 'Authorization, Content-Type'])
	const refused = await read('/me', syncKey)
	assert.deepEqual([refused.status, refused.headers.get('Access-Control-Allow-Origin')], [401, '*'])
	assert.equal((await call('/api/public/v1/me', { cookie })).status, 401)
	assert.equal((await call('/api/v1/reports', { method: 'POST', body, key: made.key })).status, 401, 'a read key uploads nothing')

	// A banned person's keys read nothing, and work again once the ban is lifted.
	const admin = await signIn('admin')
	const banned = (await (await call('/api/review/bans', { method: 'POST', cookie: admin, origin: SITE, body: JSON.stringify({ slack_id, reason: 'Faked hours' }) })).json()) as { id: number }
	const denied = await read('/projects', made.key)
	assert.equal(denied.status, 403)
	assert.doesNotMatch(await denied.text(), /Faked hours/)
	assert.equal((await call(`/api/review/bans/${banned.id}`, { method: 'DELETE', cookie: admin, origin: SITE })).status, 200)
	assert.equal((await read('/me', made.key)).status, 200)

	// Revoking is at once, and only by the owner.
	assert.equal((await call(`/api/keys/${made.id}`, { method: 'DELETE', cookie: admin, origin: SITE })).status, 404)
	assert.equal((await keys('DELETE', `/${made.id}`)).status, 200)
	assert.equal((await read('/me', made.key)).status, 401)
})

test('every profile is public by default, and shows no name, Slack ID, or folder', async () => {
	const cookie = await signIn('kid')
	const { handle, profile_public } = await me(cookie)
	const key = await newSyncKey(cookie)
	assert.match(handle, /^u-[0-9a-f]{12}$/, 'a neutral handle, not one made from the name')
	assert.equal(profile_public, true)
	const settings = (body: object) => call('/api/profile', { method: 'POST', cookie, origin: SITE, body: JSON.stringify(body) })
	const profile = (h: string) => call(`/api/public/v1/users/${h}`)
	const badge = async (h: string, project?: string) => {
		const res = await call(`/api/public/v1/users/${h}/badge.svg${project ? `?project=${encodeURIComponent(project)}` : ''}`)
		return res.status === 200 ? { type: res.headers.get('Content-Type'), cache: res.headers.get('Cache-Control'), svg: await res.text() } : res.status
	}
	const named = async (h: string) => {
		const p = (await (await profile(h)).json()) as { projects: { name: string; repo: string | null }[]; other_projects: { count: number; engaged_seconds: number } }
		return { names: p.projects.map((x) => [x.name, x.repo]), other: p.other_projects }
	}

	const now = Date.now()
	const site = { key: 'github.com/kid/site', name: 'site' }, game = { key: '/home/kid/game', name: 'game' }
	const body = computer()({
		engaged_seconds: 5000,
		blocks: [{ ...block(now - 60_000), project: site }, { ...block(now - 5000), project: game }],
		projects: [{ project: site, engaged_seconds: 3600 }, { project: game, engaged_seconds: 1800 }],
		days: [{ date: '2026-01-02', engaged_seconds: 5000 }],
	})
	assert.equal((await call('/api/v1/reports', { method: 'POST', body, key })).status, 200)

	// Anyone reads it with no credentials. The repository is named; the folder is only counted.
	const res = await profile(handle)
	assert.deepEqual([res.status, res.headers.get('Access-Control-Allow-Origin'), res.headers.get('Cache-Control')], [200, '*', 'public, max-age=60'])
	const text = await res.text()
	const p = JSON.parse(text) as { handle: string; engaged_seconds: number; days: unknown[]; projects: unknown[]; other_projects: unknown }
	assert.deepEqual([p.handle, p.engaged_seconds, p.days], [handle, 5000, [{ date: '2026-01-02', engaged_seconds: 5000 }]])
	assert.deepEqual(p.projects, [{ name: 'site', repo: 'github.com/kid/site', repos: ['github.com/kid/site'], engaged_seconds: 3600 }])
	assert.deepEqual(p.other_projects, { count: 1, engaged_seconds: 1800 })
	assert.doesNotMatch(text, /kid<|&lt;b|UKID|home\/kid|game|td-[0-9a-f]|tdk_/)
	const page = await call(`/@${handle}`)
	assert.equal(page.status, 200)
	assert.match(await page.text(), /profile\.js/)
	assert.equal((await call('/@u-000000000000')).status, 404)
	assert.equal((await profile('u-000000000000')).status, 404)
	// A handle that isn't even valid percent-encoding is no one too.
	assert.equal((await call('/api/public/v1/users/%E0/badge.svg')).status, 404)
	assert.equal((await call('/api/public/v1/users/%E0/live')).status, 404)
	// Its badge shows the same hours, in all or in a project it names, and nothing it doesn't.
	const all = await badge(handle)
	assert.ok(typeof all === 'object')
	assert.deepEqual([all.type, all.cache], ['image/svg+xml; charset=utf-8', 'public, max-age=300'])
	assert.match(all.svg, /<text[^>]*>helios<\/text><text[^>]*>1h 23m<\/text>/, "the same 1h 23m as the profile, for 5000 seconds")
	const one = await badge(handle, 'github.com/kid/site')
	assert.match(typeof one === 'object' ? one.svg : '', /helios: site<\/text><text[^>]*>1h 00m</)
	assert.equal(await badge(handle, 'game'), 404, 'a folder the profile only counts')
	assert.equal(await badge(handle, '/home/kid/game'), 404)
	assert.equal(await badge('u-000000000000'), 404)

	// The owner names or hides each project, but only their own.
	assert.equal((await settings({ projects: { '/home/kid/game': true, 'github.com/kid/site': false } })).status, 200)
	assert.deepEqual(await named(handle), { names: [['game', null]], other: { count: 1, engaged_seconds: 3600 } })
	assert.match(String(((await badge(handle, 'game')) as { svg: string }).svg), /helios: game<\/text><text[^>]*>30m</)
	assert.equal(await badge(handle, 'github.com/kid/site'), 404, 'a project the owner hid')
	// A project's name is the computer's to send, so it is escaped.
	const marked = { key: 'github.com/kid/x', name: '<b>&x"</b>' }
	assert.equal((await call('/api/v1/reports', { method: 'POST', key, body: computer()({ engaged_seconds: 60, blocks: [{ ...block(now - 1000), project: marked }], projects: [{ project: marked, engaged_seconds: 60 }], days: [] }) })).status, 200)
	const escaped = String(((await badge(handle, 'github.com/kid/x')) as { svg: string }).svg)
	assert.match(escaped, /helios: &lt;b&gt;&amp;x&quot;&lt;\/b&gt;/)
	assert.doesNotMatch(escaped, /<b>/)
	assert.equal((await settings({ projects: { '/home/other/thing': true } })).status, 404)
	assert.equal((await settings({ projects: { 'github.com/kid/site': 'yes' } })).status, 400)

	// On a project's page the owner makes it public, and links, changes, or removes its GitHub repositories.
	const project = (body: object) => call('/api/projects', { method: 'POST', cookie, origin: SITE, body: JSON.stringify(body) })
	type Owned = { projects: { key: string; repos: string[]; shown: boolean }[] }
	const owned = async () => ((await (await call('/api/projects', { cookie })).json()) as Owned).projects
	assert.deepEqual((await owned()).find((x) => x.key === 'github.com/kid/site'), { key: 'github.com/kid/site', name: 'site', repo: 'github.com/kid/site', repos: ['github.com/kid/site'], engaged_seconds: 3600, shown: false, goal: null, card: null })
	assert.equal((await project({ key: '/home/kid/game', repos: ['https://github.com/Kid/game.git', 'kid/game-assets', 'github.com/kid/game-assets'] })).status, 200)
	assert.equal((await project({ key: 'github.com/kid/site', public: true, repos: [] })).status, 200)
	const both = await owned()
	assert.deepEqual(both.find((x) => x.key === '/home/kid/game')!.repos, ['github.com/Kid/game', 'github.com/kid/game-assets'])
	assert.deepEqual(both.find((x) => x.key === 'github.com/kid/site')!.repos, [])
	const shown = (await (await profile(handle)).json()) as { projects: { name: string; repo: string | null; repos: string[] }[] }
	assert.deepEqual(shown.projects.map((x) => [x.name, x.repo, x.repos]), [['site', null, []], ['game', 'github.com/Kid/game', ['github.com/Kid/game', 'github.com/kid/game-assets']], ['<b>&x"</b>', 'github.com/kid/x', ['github.com/kid/x']]])
	assert.match(String(((await badge(handle, 'github.com/kid/game-assets')) as { svg: string }).svg), /helios: game</)
	assert.equal((await project({ key: '/home/kid/game', repos: ['gitlab.com/kid/game'] })).status, 400)
	assert.equal((await project({ key: '/home/kid/game', public: 'yes' })).status, 400)
	assert.equal((await project({ key: '/home/other/thing', public: true })).status, 404)
	assert.equal((await project({ key: '/home/kid/game', repos: Array.from({ length: 11 }, (_, i) => `kid/r${i}`) })).status, 400)
	assert.equal((await call('/api/projects', { method: 'POST', cookie, body: '{"key":"/home/kid/game","public":false}' })).status, 403, 'no Origin')
	// Its previous choice to show the project stays when only its repositories change.
	assert.equal((await owned()).find((x) => x.key === '/home/kid/game')!.shown, true)

	// A new handle moves the profile. Handles are lowercase, and two people can't share one.
	assert.equal((await settings({ handle: 'a' })).status, 400)
	assert.equal((await settings({ handle: '-kid' })).status, 400)
	assert.equal((await call('/api/profile', { method: 'POST', cookie, body: '{"handle":"kid-codes"}' })).status, 403, 'no Origin')
	const moved = (await (await settings({ handle: 'Kid-Codes' })).json()) as { handle: string }
	assert.equal(moved.handle, 'kid-codes')
	assert.equal((await profile(handle)).status, 404)
	assert.equal((await profile('KID-CODES')).status, 200)
	const other = await signIn('kid2')
	assert.equal((await call('/api/profile', { method: 'POST', cookie: other, origin: SITE, body: '{"handle":"kid-codes"}' })).status, 409)

	// A private profile, a ban, and a deleted account each look like no profile at all.
	assert.equal((await settings({ public: false })).status, 200)
	assert.deepEqual([(await profile('kid-codes')).status, (await call('/@kid-codes')).status, await badge('kid-codes')], [404, 404, 404])
	assert.equal((await settings({ public: true })).status, 200)
	const admin = await signIn('admin')
	const ban = (await (await call('/api/review/bans', { method: 'POST', cookie: admin, origin: SITE, body: JSON.stringify({ slack_id: 'UKID', reason: 'Faked hours' }) })).json()) as { id: number }
	assert.equal((await profile('kid-codes')).status, 404)
	assert.equal((await call(`/api/review/bans/${ban.id}`, { method: 'DELETE', cookie: admin, origin: SITE })).status, 200)
	assert.equal((await profile('kid-codes')).status, 200)
	assert.equal((await call('/api/account', { method: 'DELETE', cookie, origin: SITE })).status, 200)
	assert.equal((await profile('kid-codes')).status, 404)
	// The handle is free again, and signing in again reopens the account with a new neutral one.
	assert.equal((await call('/api/profile', { method: 'POST', cookie: other, origin: SITE, body: '{"handle":"kid-codes"}' })).status, 200)
	assert.match((await me(await signIn('kid'))).handle, /^u-[0-9a-f]{12}$/)
})

test('another site gets a read key when a person signs in there with helios', async () => {
	const back = 'https://portfolio.example/done?from=td'
	const ask = (extra = '') => `/authorize?redirect_uri=${encodeURIComponent(back)}&state=s%7C1&name=${encodeURIComponent('<b>Folio</b>')}${extra}`
	const allow = (cookie: string, decision: string, fields: Record<string, string> = {}, origin = SITE) =>
		server.fetch(SITE + '/authorize', {
			method: 'POST',
			redirect: 'manual',
			headers: { Cookie: cookie, Origin: origin, 'Content-Type': 'application/x-www-form-urlencoded' },
			body: new URLSearchParams({ redirect_uri: back, state: 's|1', name: 'Folio', decision, ...fields }).toString(),
		})
	const trade = (fields: Record<string, string>) => call('/api/public/v1/token', { method: 'POST', body: JSON.stringify(fields), origin: 'https://portfolio.example' })

	// Signed out, they sign in first and come back to the same request.
	const out = await call(ask())
	assert.equal(out.status, 302)
	assert.equal(new URL(out.headers.get('Location')!, SITE).searchParams.get('next'), `/authorize?redirect_uri=${encodeURIComponent(back).replace(/%20/g, '+')}&state=s%7C1&name=%3Cb%3EFolio%3C%2Fb%3E`)

	// Only addresses on https, or on this computer, are sent back to.
	const cookie = await signIn('folio')
	for (const bad of ['http://portfolio.example/x', 'javascript:alert(1)', 'https://u:p@portfolio.example/', 'https://portfolio.example/#x', '']) {
		const res = await call(`/authorize?redirect_uri=${encodeURIComponent(bad)}`, { cookie })
		assert.equal(res.status, 400, bad)
		assert.equal(res.headers.get('Location'), null)
	}
	assert.equal((await call(`/authorize?redirect_uri=${encodeURIComponent('http://localhost:3000/cb')}`, { cookie })).status, 200)

	// The page names the site by its address as well as the name it gives, escaped.
	const page = await (await call(ask(), { cookie })).text()
	assert.match(page, /https:\/\/portfolio\.example/)
	assert.match(page, /&#60;b&#62;Folio/)
	assert.doesNotMatch(page, /<b>Folio/)

	// Allowing takes a request from this site. Cancelling sends them back with nothing.
	assert.equal((await allow(cookie, 'allow', {}, 'https://portfolio.example')).status, 403)
	const denied = new URL((await allow(cookie, 'deny')).headers.get('Location')!)
	assert.deepEqual([denied.origin + denied.pathname, denied.searchParams.get('error'), denied.searchParams.get('state'), denied.searchParams.get('code')], ['https://portfolio.example/done', 'access_denied', 's|1', null])
	const allowed = new URL((await allow(cookie, 'allow')).headers.get('Location')!)
	assert.deepEqual([allowed.searchParams.get('from'), allowed.searchParams.get('state')], ['td', 's|1'])
	const code = allowed.searchParams.get('code')!

	// The code becomes a read key once, for the address it was made for.
	assert.equal((await trade({ code, redirect_uri: 'https://portfolio.example/other' })).status, 400)
	const traded = await trade({ code, redirect_uri: back })
	assert.equal(traded.headers.get('Access-Control-Allow-Origin'), '*')
	const got = (await traded.json()) as { key: string; slack_id: string }
	assert.deepEqual([got.key.startsWith('tdp_'), got.slack_id], [true, 'UFOLIO'])
	assert.equal((await call('/api/public/v1/me', { key: got.key })).status, 200)
	const listed = (await (await call('/api/keys', { cookie })).json()) as { keys: { name: string; site: string }[] }
	assert.deepEqual(listed.keys.map((k) => [k.name, k.site]), [['Folio', 'https://portfolio.example']])
	// Used again, the code fails and the key it became stops working, since someone else may have it.
	assert.equal((await trade({ code, redirect_uri: back })).status, 400)
	assert.equal((await call('/api/public/v1/me', { key: got.key })).status, 401)

	// With PKCE, only the verifier behind the challenge trades the code.
	const verifier = 'a-verifier-that-is-long-enough-to-count-0123456789'
	const challenge = createHash('sha256').update(verifier).digest('base64url')
	assert.equal((await call(ask('&code_challenge=short'), { cookie })).status, 400)
	const pkce = new URL((await allow(cookie, 'allow', { code_challenge: challenge })).headers.get('Location')!).searchParams.get('code')!
	assert.equal((await trade({ code: pkce, redirect_uri: back })).status, 400)
	assert.equal((await trade({ code: pkce, redirect_uri: back, code_verifier: 'wrong' })).status, 400)
	assert.equal((await trade({ code: pkce, redirect_uri: back, code_verifier: verifier })).status, 200)
	assert.equal((await trade({ code: 'tdc_nope', redirect_uri: back })).status, 400)

	// A banned person can't allow a site, and isn't told why.
	const admin = await signIn('admin')
	const ban = await call('/api/review/bans', { method: 'POST', cookie: admin, origin: SITE, body: JSON.stringify({ slack_id: 'UFOLIO', reason: 'Faked hours' }) })
	assert.equal(ban.status, 200)
	const bannedPage = await call(ask(), { cookie })
	assert.equal(bannedPage.status, 403)
	assert.doesNotMatch(await bannedPage.text(), /Faked hours/)
	assert.equal((await allow(cookie, 'allow')).status, 403)
})

test('programs read the hours a person submitted through the review API, with a review key', async () => {
	const cookie = await signIn('learner')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const line = (t: number, event: string, extra: object = {}) => JSON.stringify({ t: new Date(t).toISOString(), tool: 'claude-code', event, session: 'p1', project: 'github.com/kid/game', ...extra })
	const post = (lines: string[]) => call('/api/v1/events', { method: 'POST', key, body: lines.join('\n') })
	// Witnessed, sent within 5 minutes: 2 minutes watching, 2 writing. Backdated by 3 hours: 2 and 2, unwitnessed. And 2 minutes on another project.
	await post([line(now - 290_000, 'UserPromptSubmit', { human: true, judged: 6, real: 6 }), line(now - 170_000, 'Stop'), line(now - 50_000, 'UserPromptSubmit', { human: true, judged: 5, real: 5 })])
	const old = now - 3 * 3600_000
	await post([line(old, 'UserPromptSubmit', { human: true, session: 'p0' }), line(old + 120_000, 'Stop', { session: 'p0' }), line(old + 240_000, 'UserPromptSubmit', { human: true, session: 'p0' })])
	await post([line(now - 200_000, 'UserPromptSubmit', { human: true, session: 'q1', project: 'github.com/kid/site' }), line(now - 80_000, 'Stop', { session: 'q1', project: 'github.com/kid/site' })])

	// A reviewer makes a key in the review app; the key acts as they do, with no cookie.
	const admin = await signIn('admin')
	assert.equal((await call('/api/review/team', { method: 'POST', cookie: admin, origin: SITE, body: JSON.stringify({ slack_id: 'UPROGRAM', level: 2 }) })).status, 200)
	const program = await signIn('program')
	const made = (await (await call('/api/review/keys', { method: 'POST', cookie: program, origin: SITE, body: JSON.stringify({ name: 'YSWS payouts' }) })).json()) as { key: string }
	type Submission = { id: string; link: string; project: string; project_key?: string; witnessed_seconds: number; unwitnessed_seconds: number; prompts: number; days: { date: string; witnessed_seconds: number }[] }
	type Submitted = { person: { slack_id: string }; ban: { reason: string } | null; submissions: Submission[] }
	const submitted = async (as = made.key) => (await (await call('/api/review/submissions?slack=ULEARNER', { key: as })).json()) as Submitted
	// Until the person submits, a reviewer's key sees nothing of their time.
	assert.deepEqual((await submitted()).submissions, [])
	assert.equal((await call('/api/review/stats?slack=ULEARNER', { key: made.key })).status, 403)

	// The person submits game. Its time on two projects at once is shared: the minute both ran is split, 30 seconds each way.
	const sent = await call('/api/submissions', { method: 'POST', cookie, origin: SITE, body: JSON.stringify({ project: 'github.com/kid/game' }) })
	assert.equal(sent.status, 200, await sent.clone().text())
	const mine = (await sent.json()) as Submission
	assert.deepEqual([mine.witnessed_seconds, mine.unwitnessed_seconds, mine.prompts], [180, 240, 4])
	// A reviewer's key sees the project's name, never its key, which can name a folder on their computer.
	const list = await submitted()
	assert.deepEqual(list.submissions.map((x) => [x.id, x.project, x.project_key, x.witnessed_seconds, x.unwitnessed_seconds]), [[mine.id, 'game', undefined, 180, 240]])
	assert.doesNotMatch(JSON.stringify(list), /kid\/site|"site"/)
	// The link the person hands in opens the same hours, per day.
	const one = (await (await call(`/api/review/submissions/${mine.id}`, { key: made.key })).json()) as { person: { slack_id: string }; submission: Submission }
	assert.deepEqual([one.person.slack_id, one.submission.witnessed_seconds, one.submission.days.reduce((n, d) => n + d.witnessed_seconds, 0)], ['ULEARNER', 180, 180])
	assert.equal(mine.link, `/review/#/submission/${mine.id}`)
	assert.equal((await call('/api/submissions', { method: 'POST', cookie, origin: SITE, body: JSON.stringify({ project: 'github.com/kid/game' }) })).status, 409, 'nothing new to submit')

	// A neoadmin still reads all logged time, keys included, and filters by them. Flags read the records behind it.
	const neoKey = ((await (await call('/api/review/keys', { method: 'POST', cookie: admin, origin: SITE, body: JSON.stringify({ name: 'fraud squad' }) })).json()) as { key: string }).key
	type Stats = { witnessed_seconds: number; unwitnessed_seconds: number; prompts: number; projects: { name: string; key?: string; witnessed_seconds: number; unwitnessed_seconds: number }[]; days: { date: string }[]; flags?: unknown[] }
	const stats = async (query: string) => {
		const res = await call(`/api/review/stats?${query}`, { key: neoKey })
		assert.equal(res.status, 200, await res.clone().text())
		return (await res.json()) as Stats
	}
	const all = await stats('slack=ULEARNER')
	assert.deepEqual([all.witnessed_seconds, all.unwitnessed_seconds, all.prompts], [240, 240, 5])
	assert.deepEqual(all.projects.map((p) => [p.name, p.key, p.witnessed_seconds, p.unwitnessed_seconds]), [['game', 'github.com/kid/game', 180, 240], ['site', 'github.com/kid/site', 60, 0]])
	const game = await stats('slack=ULEARNER&project=game')
	assert.deepEqual([game.witnessed_seconds, game.unwitnessed_seconds, game.projects.length], [180, 240, 1])
	const tomorrow = new Date(now + 2 * DAY).toISOString().slice(0, 10)
	assert.deepEqual((await stats(`slack=ULEARNER&start=${tomorrow}`)).days, [])
	assert.deepEqual((await stats('slack=ULEARNER&project=github.com/kid/site&flags=true')).flags, [])
	// Bad dates, someone unknown, and no key are refused; a person's own sync key is no key here.
	assert.equal((await call('/api/review/stats?slack=ULEARNER&start=jan', { key: neoKey })).status, 400)
	assert.equal((await call('/api/review/stats?slack=UNOBODY', { key: neoKey })).status, 404)
	assert.equal((await call('/api/review/submissions?slack=ULEARNER')).status, 401)
	assert.equal((await call('/api/review/submissions?slack=ULEARNER', { key })).status, 401)
	// A ban shows beside the submitted hours, with its reason, so a program can hold payment.
	assert.equal((await call('/api/review/bans', { method: 'POST', cookie: admin, origin: SITE, body: JSON.stringify({ slack_id: 'ULEARNER', reason: 'test' }) })).status, 200)
	assert.equal((await submitted()).ban?.reason, 'test')
	// An old `helios submit` is told to submit on the site.
	const oldSubmit = await call('/api/v1/submissions', { method: 'POST', key, body: JSON.stringify({ project: 'github.com/kid/game' }) })
	assert.equal(oldSubmit.status, 410)
})

test('a computer whose clock is off can\'t pick its own correction, not even under a new computer ID', async () => {
	const cookie = await signIn('offclock')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const min = 60_000
	const iso = (t: number) => new Date(t).toISOString()
	// Each computer's clock reads its own time; `behind` is how far it says it runs behind the site's.
	const send = (computer: string, project: string, behind: number, ago: number[], session = project) =>
		server.fetch(SITE + '/api/v1/events', {
			method: 'POST',
			headers: { Authorization: `Bearer ${key}`, 'X-Helios-Computer': computer, 'X-Helios-Sent-At': iso(now - behind) },
			body: ago.map((a, i) => JSON.stringify({ t: iso(now - behind - a * 1000), tool: 'claude-code', event: i % 2 ? 'Stop' : 'UserPromptSubmit', session, project, human: i % 2 === 0, judged: 6, real: 6 })).join('\n'),
		})
	const admin = await signIn('admin')
	const submit = async (project: string) => (await (await call(`/api/review/stats?slack=UOFFCLOCK&project=${project}`, { cookie: admin })).json()) as { witnessed_seconds: number; unwitnessed_seconds: number }

	// A new computer ID that says it runs an hour behind, with records an hour old: they stay late, unwitnessed.
	assert.equal((await send('td-aaaaaaaaaaa1', 'github.com/kid/backdated', 60 * min, [240, 120, 10])).status, 200)
	const backdated = await submit('github.com/kid/backdated')
	assert.deepEqual([backdated.witnessed_seconds, backdated.unwitnessed_seconds], [0, 230])
	// A new computer ID that says it runs 10 minutes fast can't send records dated 10 minutes ahead.
	const ahead = await send('td-aaaaaaaaaaa2', 'github.com/kid/ahead', -10 * min, [240, 120, 10])
	assert.deepEqual(await ahead.json(), { stored: 0, records: 0, dropped_future: 3 })
	// An honest clock is witnessed as before.
	assert.equal((await send('td-aaaaaaaaaaa3', 'github.com/kid/honest', 0, [240, 120, 10])).status, 200)
	const honest = await submit('github.com/kid/honest')
	assert.deepEqual([honest.witnessed_seconds, honest.unwitnessed_seconds], [230, 0])
})

test('the site keeps every prompt record in R2 and credits only time it saw arrive', async () => {
	const cookie = await signIn('recorder')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const at = (ms: number) => new Date(ms).toISOString()
	const line = (t: number, event: string, extra: object = {}) => JSON.stringify({ t: at(t), tool: 'cursor', event, session: 's1', project: 'github.com/kid/site', ...extra })
	const post = (lines: string[]) => call('/api/v1/events', { method: 'POST', key, body: lines.join('\n') })
	// Live: a prompt, the agent's reply 160 seconds later, and the next prompt two minutes after that.
	const live = [line(now - 280_000, 'prompt', { human: true, sim: '18446744073709551615', judged: 6, real: 6 }), line(now - 120_000, 'turn_end', { in: 900, out: 40, cached: 50_000 }), line(now - 1000, 'prompt', { human: true, judged: 4, real: 4 })]
	let res = await post(live)
	assert.deepEqual([res.status, await res.json()], [200, { stored: 0, records: 3 }])
	assert.deepEqual(await (await post(live)).json(), { stored: 0, records: 0 }, 'a record sent twice is kept once')
	// Backdated: a session from three hours ago, sent now, is kept but not witnessed.
	const old = now - 3 * 3600_000
	await post([line(old, 'prompt', { human: true, session: 's2' }), line(old + 120_000, 'turn_end', { session: 's2' }), line(old + 240_000, 'prompt', { human: true, session: 's2' })])
	// From a clock 10 minutes fast: refused, and the reply says so, so the CLI can warn.
	res = await post([line(now + 600_000, 'prompt', { human: true, session: 'fast' }), line(now + 60_000, 'turn_end', { session: 'fast' })])
	assert.deepEqual([res.status, await res.json()], [200, { stored: 0, records: 1, dropped_future: 1 }])
	assert.equal((await call('/api/v1/events', { method: 'POST', body: live[0] })).status, 401)
	// whoami names the key's owner and gives the site's clock.
	const who = (await (await call('/api/v1/whoami', { key })).json()) as { name: string; handle: string; time: string }
	assert.equal(who.name, '<i>recorder</i>')
	assert.ok(Math.abs(Date.parse(who.time) - Date.now()) < 60_000, `whoami time ${who.time}`)
	assert.equal((await call('/api/v1/whoami')).status, 401)

	const worker = server.getWorker<{
		HUB: { idFromName(name: string): unknown; get(id: unknown): unknown }
		DB: { prepare(sql: string): { bind(...v: unknown[]): { first<T>(): Promise<T | null>; all(): Promise<{ results: unknown[] }> } } }
		REPORTS: { get(key: string): Promise<{ body: ReadableStream } | null> }
	}>()
	const env = await worker.getEnv()
	const id = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind('URECORDER').first<{ id: number }>())!.id
	const hub = env.HUB.get(env.HUB.idFromName(String(id))) as unknown as { flush(): Promise<string[]> }
	const days = await hub.flush()
	assert.ok(days.length >= 1)
	const rows = (await env.DB.prepare(`SELECT day, witnessed_seconds, unwitnessed_seconds, prompts, tokens_in, tokens_cached FROM prompt_days WHERE user_id = ? AND computer_id = '' ORDER BY day`).bind(id).all()).results as { witnessed_seconds: number; unwitnessed_seconds: number; prompts: number; tokens_in: number; tokens_cached: number }[]
	const sum = (k: 'witnessed_seconds' | 'unwitnessed_seconds' | 'prompts' | 'tokens_in' | 'tokens_cached') => rows.reduce((n, r) => n + r[k], 0)
	// Live: 160s watching the agent, then 119s writing the next prompt. Backdated: 120s + 120s.
	assert.deepEqual([sum('witnessed_seconds'), sum('unwitnessed_seconds'), sum('prompts'), sum('tokens_in'), sum('tokens_cached')], [279, 240, 4, 900, 50_000])
	// The computer's work blocks keep the cached tokens last, after the tools.
	const stored = (await env.DB.prepare(`SELECT blocks FROM prompt_days WHERE user_id = ? AND computer_id != ''`).bind(id).all()).results as { blocks: string }[]
	assert.equal(stored.flatMap((r) => JSON.parse(r.blocks) as unknown[][]).reduce((n, b) => n + Number(b[10] ?? 0), 0), 50_000)
	// The backdated records can fall on the day before the live ones, so read every day's file.
	let text = ''
	for (const day of days) {
		const obj = await env.REPORTS.get(`${id}/prompts/${day.slice(0, 4)}/${day.slice(5)}.ndjson.gz`)
		text += await new Response(obj!.body.pipeThrough(new DecompressionStream('gzip'))).text()
	}
	assert.match(text, /"sim":"18446744073709551615"/, 'the fingerprint is never rounded')
	assert.doesNotMatch(text, /prompt text/)
})

test('home and docs work for anyone, and show the account menu once signed in', async () => {
	for (const page of ['/', '/docs']) {
		const plain = await call(page)
		assert.equal(plain.status, 200, page)
		const plainText = await plain.text()
		assert.doesNotMatch(plainText, /<html[^>]* data-hosted/)
		// Marked as the website, so the nav offers to sign in, not this computer's dashboard.
		assert.match(plainText, /<html[^>]* data-web/, page)
		const cookie = await signIn('menu')
		const signedIn = await (await call(page, { cookie })).text()
		assert.match(signedIn, /<html[^>]* data-hosted/, page)
		assert.match(signedIn, /<html[^>]* data-web/, page)
		// The menu names them by their @handle, not their name.
		const { handle } = await me(cookie)
		assert.ok(signedIn.includes(`id="account-name-full">@${handle}<`), page)
		assert.doesNotMatch(signedIn, /&lt;b&gt;menu/, page)
	}
	// Home stays up before the secrets exist.
	const bare = createTestHarness({ workers: [{ configPath: new URL('../wrangler.jsonc', import.meta.url), vars: { DEV_LOGIN: '' }, secrets: { SESSION_SECRET: '' } }] })
	try {
		await bare.listen()
		assert.equal((await bare.fetch(SITE + '/')).status, 200)
		assert.equal((await bare.fetch(SITE + '/', { headers: { Cookie: 'helios_session=junk.junk' } })).status, 200)
	} finally {
		await bare.close()
	}
})

test('pages answer HEAD as they answer GET, without a body', async () => {
	for (const page of ['/', '/docs', '/base.css']) {
		const res = await call(page, { method: 'HEAD' })
		assert.equal(res.status, 200, page)
		assert.equal(await res.text(), '', page)
	}
	const cookie = await signIn('head')
	assert.equal((await call('/dashboard', { method: 'HEAD', cookie })).status, 200)
	assert.equal((await call('/dashboard', { method: 'HEAD' })).headers.get('location'), '/login?next=%2Fdashboard')
})

test('/up says the site is up to anyone, and is never cached', async () => {
	const res = await call('/up')
	assert.equal(res.status, 200)
	assert.equal(res.headers.get('cache-control'), 'no-store')
	assert.deepEqual(await res.json(), { up: true })
	assert.equal((await call('/up', { method: 'HEAD' })).status, 200)
})

test('exporting and deleting your own data', async () => {
	const cookie = await signIn('leaver')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: computer()({ engaged_seconds: 600, blocks: [block(now - 1000)] }), key })).status, 200)

	const out = await call('/api/export', { cookie })
	assert.match(out.headers.get('Content-Disposition')!, /attachment/)
	const data = (await out.json()) as { profile: { name: string; slack_id: string }; computers: unknown[] }
	assert.deepEqual([data.profile.slack_id, data.computers.length], ['ULEAVER', 1])
	assert.doesNotMatch(JSON.stringify(data), /tdk_/, 'the sync key stays out of the export')
	assert.equal((await call('/api/export')).status, 401)

	assert.equal((await call('/api/account', { method: 'DELETE', cookie })).status, 403, 'no Origin')
	const gone = await call('/api/account', { method: 'DELETE', cookie, origin: SITE })
	assert.equal(gone.status, 200)
	assert.equal(cookies(gone), 'helios_session=')
	// The old session and sync key are dead, and the computer is free to join someone else.
	assert.equal((await call('/api/me', { cookie })).status, 401)
	assert.equal((await call('/api/v1/reports', { method: 'POST', body: '{}', key })).status, 401)
	const env = await server.getWorker<{ DB: { prepare(sql: string): { first(): Promise<{ n: number }> } } }>().getEnv()
	assert.equal((await env.DB.prepare("SELECT COUNT(*) AS n FROM computers WHERE user_id NOT IN (SELECT id FROM users)").first()).n, 0)
	assert.equal((await env.DB.prepare('SELECT COUNT(*) AS n FROM report_chunks WHERE computer_id NOT IN (SELECT id FROM computers)').first()).n, 0)
})

test('a dashboard hears of each record at once, and a profile never learns the project', async () => {
	const cookie = await signIn('livewire')
	const { handle } = await me(cookie)
	const key = await newSyncKey(cookie)
	const other = await signIn('bystander')
	const line = (t: number, event: string, extra: object = {}) => JSON.stringify({ t: new Date(t).toISOString(), tool: 'codex', event, session: 'l1', project: 'github.com/kid/secret', ...extra })
	const open = async (path: string, as = '') => {
		const res = await server.fetch(SITE + path, { headers: { Upgrade: 'websocket', Origin: SITE, Cookie: as } })
		assert.equal(res.status, 101, path)
		const ws = (res as unknown as { webSocket: WebSocket & { accept(): void } }).webSocket
		ws.accept()
		const got: { working: { tool: string; project?: string; since: number } | null; today: { prompts: number } }[] = []
		ws.addEventListener('message', (e) => got.push(JSON.parse(String(e.data))))
		return { ws, got }
	}
	const mine = await open('/api/live/ws', cookie)
	const theirs = await open('/api/live/ws', other)
	const visitor = await open(`/api/public/v1/users/${handle}/live`)
	await new Promise((r) => setTimeout(r, 200))
	const before = [mine.got.length, theirs.got.length, visitor.got.length]
	assert.equal((await call('/api/v1/events', { method: 'POST', key, body: line(Date.now() - 1000, 'prompt', { human: true, judged: 5, real: 5 }) })).status, 200)
	await new Promise((r) => setTimeout(r, 300))
	assert.equal(mine.got.length, before[0]! + 1, 'the owner heard of the prompt')
	assert.equal(theirs.got.length, before[1], "another person's socket heard nothing")
	assert.deepEqual([mine.got.at(-1)!.working, mine.got.at(-1)!.today.prompts], [{ tool: 'codex', project: 'github.com/kid/secret', since: mine.got.at(-1)!.working!.since, kind: 'prompt' }, 1])
	assert.equal(visitor.got.at(-1)!.working!.tool, 'codex')
	assert.doesNotMatch(JSON.stringify(visitor.got), /secret/, 'a profile socket never carries the project')
	// Without a socket, the same state once, for the first paint and the 30-second fallback.
	const state = (await (await call('/api/live', { cookie })).json()) as { working: { project: string } }
	assert.equal(state.working.project, 'github.com/kid/secret')
	assert.equal((await call('/api/live/ws', { cookie, origin: SITE })).status, 426)
	assert.equal((await server.fetch(SITE + '/api/live/ws', { headers: { Upgrade: 'websocket', Origin: 'https://evil.example', Cookie: cookie } })).status, 403)
	for (const s of [mine, theirs, visitor]) s.ws.close()
})

test('commits travel as records, earn no time, and are checked against GitHub', async () => {
	const cookie = await signIn('committer')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const rec = (project: string, sha: string, t: number) => JSON.stringify({ t: new Date(t).toISOString(), tool: 'git', event: 'commit', session: sha, git: project, sha, added: 12, removed: 3 })
	// git keeps author times to the second.
	const at = (ago: number) => Math.floor((now - ago) / 1000) * 1000
	const body = [rec('github.com/kid/site', 'a'.repeat(40), at(60_000)), rec('github.com/kid/site', 'b'.repeat(40), at(30_000)), rec('github.com/kid/site', 'd'.repeat(40), at(10_000)), rec('github.com/kid/secret', 'c'.repeat(40), at(20_000)), rec('github.com/kid/site', 'not-a-sha', now)]
	// GitHub has a, dated as claimed, and d, whose claimed time was moved a day later.
	githubDates['a'.repeat(40)] = new Date(at(60_000)).toISOString().replace('.000Z', 'Z')
	githubDates['d'.repeat(40)] = new Date(at(10_000) - 86400_000).toISOString().replace('.000Z', 'Z')
	assert.deepEqual(await (await call('/api/v1/events', { method: 'POST', key, body: body.join('\n') })).json(), { stored: 0, records: 4 })
	const env = await server.getWorker<{
		HUB: { idFromName(name: string): unknown; get(id: unknown): unknown }
		DB: { prepare(sql: string): { bind(...v: unknown[]): { first<T>(): Promise<T | null>; all(): Promise<{ results: unknown[] }>; run(): Promise<unknown> } } }
	}>().getEnv()
	const id = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind('UCOMMITTER').first<{ id: number }>())!.id
	await (env.HUB.get(env.HUB.idFromName(String(id))) as unknown as { flush(): Promise<string[]> }).flush()
	const day = await env.DB.prepare(`SELECT witnessed_seconds + unwitnessed_seconds AS s, prompts FROM prompt_days WHERE user_id = ? AND computer_id = ''`).bind(id).first<{ s: number; prompts: number }>()
	assert.deepEqual(day, { s: 0, prompts: 0 }, 'commits earn no time')

	const checkGit = async (s: { GITHUB_TOKEN?: string; GITHUB_API?: string }) => server.checkGit({ GITHUB_TOKEN: s.GITHUB_TOKEN ?? '', GITHUB_API: s.GITHUB_API ?? '' })
	const github = `http://127.0.0.1:${(fake.address() as AddressInfo).port}`
	assert.equal(await checkGit({ DB: env.DB, GITHUB_API: github } as never), 0, 'without a token the check is off')
	assert.ok((await checkGit({ DB: env.DB, GITHUB_TOKEN: 't', GITHUB_API: github } as never)) >= 2)
	const rows = (await env.DB.prepare('SELECT project_key, claimed, found, recent FROM project_git WHERE user_id = ? ORDER BY project_key').bind(id).all()).results as { project_key: string; claimed: number; found: number; recent: string }[]
	const found = (r: { recent: string }) => (JSON.parse(r.recent) as { sha: string; found?: boolean }[]).map((c) => [c.sha[0], c.found ?? null])
	assert.deepEqual(rows.map((r) => [r.project_key, r.claimed, r.found, found(r)]), [
		['github.com/kid/secret', 1, 0, [['c', null]]], // private: not checked, never "not found"
		['github.com/kid/site', 3, 2, [['d', true], ['b', false], ['a', true]]],
	])
	// A neoadmin's view of the project: each commit's GitHub date and account, and a moved one marked. A reviewer gets no account.
	type Seen = { t: number; found: boolean | null; author_t: number | null; moved: boolean; login?: string | null }
	const view = async (path: string) => {
		const b = (await (await call(path, { cookie: await signIn('admin') })).json()) as { activity: { name: string; commit_checks: boolean; commits: Seen[] }[] }
		return b.activity.find((p) => p.name === 'site')!
	}
	// The review page draws a project from its work blocks, so a computer reports one.
	const report = computer()({ engaged_seconds: 600, blocks: [{ ...block(now - 60_000), project: { key: 'github.com/kid/site', name: 'site' } }], projects: [{ project: { key: 'github.com/kid/site', name: 'site' }, engaged_seconds: 600 }] })
	assert.equal((await call('/api/v1/reports', { method: 'POST', key, body: report })).status, 200)
	const site = await view(`/api/review/person?id=${id}`)
	assert.equal(site.commit_checks, false, 'the test Worker has no GITHUB_TOKEN, and the page is told so')
	assert.deepEqual(site.commits.map((c) => [c.found, c.moved, c.author_t && c.author_t - c.t, c.login]), [[true, true, -86400_000, null], [false, false, null, null], [true, false, 0, 'kid']])
	// Commits found before dates were kept are asked about once more.
	await env.DB.prepare(`UPDATE project_git SET checked_at = NULL, recent = (SELECT json_group_array(json_remove(value, '$.author_t', '$.login')) FROM json_each(recent)) WHERE user_id = ?`).bind(id).run()
	await checkGit({ DB: env.DB, GITHUB_TOKEN: 't', GITHUB_API: github } as never)
	assert.deepEqual((await view(`/api/review/person?id=${id}`)).commits.map((c) => c.moved), [true, false, false])
})

test('a computer that sends only records shows on the dashboard, and usage earns no time', async () => {
	const cookie = await signIn('recordsonly')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const pc = 'td-00aa11bb22cc'
	const line = (t: number, event: string, extra: object = {}) => JSON.stringify({ t: new Date(t).toISOString(), tool: 'claude-code', event, session: 'r1', git: 'github.com/kid/rec', ...extra })
	const post = (lines: string[]) => server.fetch(SITE + '/api/v1/events', { method: 'POST', body: lines.join('\n'), headers: { Authorization: `Bearer ${key}`, 'X-Helios-Computer': pc, 'X-Helios-UTC-Offset': '0' } })
	await post([line(now - 290_000, 'UserPromptSubmit', { human: true, judged: 6, real: 6 }), line(now - 170_000, 'Stop'), line(now - 290_000, 'usage', { in: 500, out: 20 })])
	// The usage of a growing turn is sent again; the latest replaces it.
	await post([line(now - 290_000, 'usage', { in: 900, out: 40 })])
	const env = await server.getWorker<{ HUB: { idFromName(name: string): unknown; get(id: unknown): unknown }; DB: { prepare(sql: string): { bind(...v: unknown[]): { first<T>(): Promise<T | null>; run(): Promise<unknown> } } } }>().getEnv()
	const id = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind('URECORDSONLY').first<{ id: number }>())!.id
	await (env.HUB.get(env.HUB.idFromName(String(id))) as unknown as { flush(): Promise<string[]> }).flush()
	const day = await env.DB.prepare(`SELECT witnessed_seconds AS w, prompts, tokens_in FROM prompt_days WHERE user_id = ? AND computer_id = ''`).bind(id).first()
	assert.deepEqual(day, { w: 120, prompts: 1, tokens_in: 900 })
	const [c] = (await reports(cookie)) as unknown as { id: string; report: { since: string; report: { engaged_seconds: number; blocks: { project: { key: string }; prompts: number; tokens_in: number; tools: string[] }[] } } }[]
	assert.equal(c!.id, pc)
	assert.equal(c!.report.since, 'records')
	assert.equal(c!.report.report.engaged_seconds, 120)
	assert.deepEqual(c!.report.report.blocks.map((b) => [b.project.key, b.prompts, b.tokens_in, b.tools]), [['github.com/kid/rec', 1, 900, ['claude-code']]])
	assert.deepEqual((await me(cookie)).computers.map((x) => x.id), [pc])
	// Another account can't take the computer over by naming it.
	const other = await newSyncKey(await signIn('squatter'))
	await server.fetch(SITE + '/api/v1/events', { method: 'POST', body: line(now - 60_000, 'UserPromptSubmit', { human: true }), headers: { Authorization: `Bearer ${other}`, 'X-Helios-Computer': pc } })
	const otherID = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind('USQUATTER').first<{ id: number }>())!.id
	await (env.HUB.get(env.HUB.idFromName(String(otherID))) as unknown as { flush(): Promise<string[]> }).flush()
	assert.equal((await env.DB.prepare('SELECT user_id FROM computers WHERE id = ?').bind(pc).first<{ user_id: number }>())!.user_id, id)
	// Their own records are kept all the same, under a stand-in for the ID they named.
	const theirs = (await me(await signIn('squatter'))).computers.map((x) => x.id)
	assert.equal(theirs.length, 1)
	assert.match(theirs[0]!, /^td-[0-9a-f]{12}$/)
	assert.notEqual(theirs[0], pc)
})

test("reviewers see each computer's helios version and the details its sync sent, and nothing else it sent", async () => {
	const admin = await signIn('admin')
	const key = await newSyncKey(await signIn('detailed2'))
	const now = Date.now()
	const [mac, old] = ['td-0de71ce00001', 'td-0de71ce00002']
	const line = (t: number) => JSON.stringify({ t: new Date(t).toISOString(), tool: 'claude-code', event: 'UserPromptSubmit', human: true, session: 'd1', git: 'github.com/kid/dev' })
	const post = (computer: string, t: number, headers: Record<string, string>) =>
		server.fetch(SITE + '/api/v1/events', { method: 'POST', body: line(t), headers: { Authorization: `Bearer ${key}`, 'X-Helios-Computer': computer, 'X-Helios-UTC-Offset': '0', ...headers } })
	const shown = async () => {
		const res = await call('/api/review/person?slack=UDETAILED2', { cookie: admin })
		assert.equal(res.status, 200, await res.clone().text())
		return Object.fromEntries(((await res.json()) as { computers: { id: string; helios_version: string; device: object | null }[] }).computers.map((c) => [c.id, [c.helios_version, c.device]]))
	}
	// A sync sends its details; a field the site doesn't know, such as a hostname, is dropped.
	await post(mac, now - 300_000, { 'X-Helios-Version': 'v1.5.0', 'X-Helios-Device': 'os=darwin&os_version=14.5&arch=arm64&cpu=Apple+M2&cores=8&memory_gb=16&hostname=adas-mbp' })
	// A hook's batch names only its version, and keeps the details.
	await post(mac, now - 200_000, { 'X-Helios-Version': 'v1.5.1' })
	// A helios too old to name itself shows no version, not the word records.
	await post(old, now - 100_000, {})
	const mbp = { os: 'darwin', os_version: '14.5', arch: 'arm64', cpu: 'Apple M2', cores: 8, memory_gb: 16 }
	assert.deepEqual(await shown(), { [mac]: ['v1.5.1', mbp], [old]: ['', null] })
	// New details replace the old ones whole, so none outlive a reinstall.
	await post(mac, now - 100_000, { 'X-Helios-Version': 'v1.5.1', 'X-Helios-Device': 'os=linux&cores=0' })
	assert.deepEqual((await shown())[mac], ['v1.5.1', { os: 'linux' }])
})

test('a first sync shows on the dashboard at once, with no reload or flush', async () => {
	const cookie = await signIn('firstsync')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const pc = 'td-00f1257c0000'
	const line = (t: number, event: string, extra: object = {}) => JSON.stringify({ t: new Date(t).toISOString(), tool: 'claude-code', event, session: 'f1', git: 'github.com/kid/first', ...extra })
	const sent = await server.fetch(SITE + '/api/v1/events', { method: 'POST', body: [line(now - 290_000, 'UserPromptSubmit', { human: true }), line(now - 170_000, 'Stop')].join('\n'), headers: { Authorization: `Bearer ${key}`, 'X-Helios-Computer': pc, 'X-Helios-UTC-Offset': '0' } })
	assert.equal(sent.status, 200)
	// What the dashboard asks for next, as its poll does, already has the computer and its time.
	assert.deepEqual((await me(cookie)).computers.map((x) => x.id), [pc])
	const [c] = (await reports(cookie)) as unknown as { id: string; report: { report: { engaged_seconds: number } } }[]
	assert.deepEqual([c?.id, c?.report.report.engaged_seconds], [pc, 120])
})

test('old log rows move to R2, and reviewers still read every one', async () => {
	const cookie = await signIn('longlog')
	const key = await newSyncKey(cookie)
	const env = await server.getWorker<{ DB: { prepare(sql: string): { bind(...v: unknown[]): { first<T>(): Promise<T | null>; run(): Promise<unknown> } } } }>().getEnv()
	const id = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind('ULONGLOG').first<{ id: number }>())!.id
	// 450 old rows, the oldest flagged, then one sync that archives the oldest 200.
	for (let i = 0; i < 450; i++) {
		await env.DB.prepare(`INSERT INTO account_log (user_id, at, event, computer_id, flagged, engaged_seconds) VALUES (?, ?, 'sync', ?, ?, ?)`).bind(id, i, `td-old${i % 3}`, Number(i === 0), i).run()
	}
	const sync = computer()
	assert.equal((await call('/api/v1/reports', { method: 'POST', key, body: sync({ blocks: [], projects: [], engaged_seconds: 0 }) })).status, 200)
	const inD1 = await env.DB.prepare('SELECT COUNT(*) AS n FROM account_log WHERE user_id = ?').bind(id).first<{ n: number }>()
	assert.equal(inD1!.n, 251)
	const admin = await signIn('admin')
	const page = async (q = '') => (await (await call(`/api/review/person?id=${id}${q}`, { cookie: admin })).json()) as { counts: { entries: number; flagged: number }; log: { id: number; at: number }[]; more: number | null }
	const first = await page()
	assert.deepEqual([first.counts.entries, first.counts.flagged], [451, 1])
	// Page on until the oldest row, which is archived.
	let p = first, seen = first.log.length
	while (p.more) {
		p = await page(`&before=${p.more}`)
		seen += p.log.length
	}
	assert.equal(seen, 451)
	assert.equal(p.log.at(-1)!.at, 0)
	const flagged = await page('&show=flagged')
	assert.deepEqual(flagged.log.map((r) => r.at), [0])
	const all = (await (await call(`/api/review/log?id=${id}`, { cookie: admin })).json()) as { log: unknown[] }
	assert.equal(all.log.length, 451)

	// The computers the log names that the person no longer has, archived ones too, are there to pick.
	const picked = (await (await call(`/api/review/person?id=${id}`, { cookie: admin })).json()) as { computers: { id: string }[]; removed_computers: string[] }
	assert.deepEqual(picked.removed_computers, ['td-old0', 'td-old1', 'td-old2'])
	assert.equal(picked.computers.length, 1)
	// Until the reviewer searches, the page shows the latest 5.
	const latest = await page()
	assert.equal(latest.log.length, 5)
	assert.ok(latest.more)
	type Rows = { log: { id: number; at: number; computer_id: string }[]; more: number | null }
	const entries = async (q: string) => {
		const res = await call(`/api/review/entries?id=${id}&${q}`, { cookie: admin })
		assert.equal(res.status, 200, await res.clone().text())
		return (await res.json()) as Rows
	}
	// A span that crosses from the archive into the database, oldest first, for two of the three computers.
	const span = await entries('from=190&to=215&order=oldest&computer=td-old0,td-old2')
	const want = Array.from({ length: 26 }, (_, k) => 190 + k).filter((i) => i % 3 !== 1)
	assert.deepEqual(span.log.map((r) => r.at), want)
	assert.equal(span.more, null)
	// Oldest first pages through the whole log, the archive before the database.
	let up = await entries('order=oldest'), ats = up.log.map((r) => r.at)
	while (up.more) {
		up = await entries(`order=oldest&after=${up.more}`)
		ats = ats.concat(up.log.map((r) => r.at))
	}
	assert.equal(ats.length, 451)
	assert.deepEqual(ats.slice(0, 450), Array.from({ length: 450 }, (_, i) => i))
	// Newest first, the same span and computer, in pages that skip archives outside it.
	const down = await entries('from=10&to=400&order=newest&computer=td-old1')
	assert.deepEqual(down.log.map((r) => r.at), Array.from({ length: 391 }, (_, k) => 400 - k).filter((i) => i % 3 === 1))
	// The download keeps to the filters.
	const some = (await (await call(`/api/review/log?id=${id}&from=300&to=349&show=flagged`, { cookie: admin })).json()) as { log: unknown[] }
	assert.equal(some.log.length, 0)
	const span2 = (await (await call(`/api/review/log?id=${id}&from=300&to=349`, { cookie: admin })).json()) as { log: { at: number }[] }
	assert.deepEqual(span2.log.map((r) => r.at), Array.from({ length: 50 }, (_, k) => 349 - k))
})

test('logins and wrong codes are limited, so codes can\'t be guessed or logins piled up', async () => {
	const cookie = await signIn('guesser')
	const start = () => server.fetch(SITE + '/api/v1/login', { method: 'POST', body: JSON.stringify({ computer: 'td-abcdef012345' }), headers: { 'CF-Connecting-IP': '203.0.113.7' } })
	const starts = []
	for (let i = 0; i < 11; i++) starts.push((await start()).status)
	assert.deepEqual([starts.slice(0, 10).every((s) => s === 200), starts[10]], [true, 429])
	// Another address still starts one.
	assert.equal((await server.fetch(SITE + '/api/v1/login', { method: 'POST', body: JSON.stringify({ computer: 'td-abcdef012345' }), headers: { 'CF-Connecting-IP': '203.0.113.8' } })).status, 200)
	// Ten wrong codes a minute, then the page asks to wait.
	const guess = (code: string) => server.fetch(SITE + '/connect', { method: 'POST', body: new URLSearchParams({ user_code: code }).toString(), headers: { Cookie: cookie, Origin: SITE, 'Content-Type': 'application/x-www-form-urlencoded' }, redirect: 'manual' })
	const guesses = []
	for (let i = 0; i < 11; i++) guesses.push((await guess('BBBB-BBB' + 'BCDFGHJKLMN'[i])).status)
	assert.deepEqual([guesses.slice(0, 10).every((s) => s === 400), guesses[10]], [true, 429])
})

test('a person has several sync keys at once, and revoking one leaves the rest', async () => {
	const cookie = await signIn('manykeys')
	const keys = async () => ((await (await call('/api/sync-keys', { cookie })).json()) as { keys: { id: number; name: string; hint: string; last_used_at: number | null }[] }).keys
	const make = (name: string) => call('/api/sync-keys', { method: 'POST', cookie, origin: SITE, body: JSON.stringify({ name }) })
	const works = async (key: string) => (await call('/api/v1/whoami', { key })).status === 200

	assert.equal((await make('')).status, 400, 'a key is named')
	assert.equal((await call('/api/sync-keys', { method: 'POST', cookie, origin: 'https://evil.example', body: '{"name":"x"}' })).status, 403)
	const laptop = (await (await make('laptop')).json()) as { id: number; key: string; hint: string }
	const build = (await (await make('build server')).json()) as { id: number; key: string }
	assert.ok(laptop.key.startsWith('tdk_') && laptop.key.startsWith(laptop.hint))
	assert.deepEqual([await works(laptop.key), await works(build.key)], [true, true])
	// Records sent with any of them are the person's.
	const t = new Date().toISOString()
	const sent = await call('/api/v1/events', { method: 'POST', key: build.key, body: JSON.stringify({ t, tool: 'cursor', event: 'turn_end', session: 's', project: 'p' }) })
	assert.deepEqual(await sent.json(), { stored: 0, records: 1 })
	const listed = await keys()
	assert.deepEqual(listed.map((k) => k.name), ['build server', 'laptop'])
	assert.ok(listed[0]!.last_used_at, 'when each was last used is shown')
	assert.ok(!JSON.stringify(listed).includes(laptop.key), 'a key is shown only once')
	// A ping marks its key used at once, though it was used moments ago, and names it.
	const usedAt = listed[0]!.last_used_at!
	await new Promise((done) => setTimeout(done, 5))
	const pinged = await call('/api/v1/ping', { method: 'POST', key: build.key })
	assert.equal(pinged.status, 200)
	assert.equal(((await pinged.json()) as { key: string }).key, 'build server')
	assert.ok((await keys())[0]!.last_used_at! > usedAt, 'a ping is the key\'s latest use')
	assert.equal((await call('/api/v1/ping', { method: 'POST', key: 'tdk_nope' })).status, 401)

	// Revoking one stops it alone.
	assert.equal((await call(`/api/sync-keys/${laptop.id}`, { method: 'DELETE', cookie, origin: SITE })).status, 200)
	assert.deepEqual([await works(laptop.key), await works(build.key)], [false, true])
	// Making a key again by name, as for Amp cloud threads, replaces the last one of that name.
	const amp = async () => ((await (await call('/api/sync-keys', { method: 'POST', cookie, origin: SITE, body: '{"name":"Amp cloud","replace":true}' })).json()) as { key: string }).key
	const amp1 = await amp(), amp2 = await amp()
	assert.deepEqual([await works(amp1), await works(amp2), (await keys()).filter((k) => k.name === 'Amp cloud').length], [false, true, 1])
	await revokeSyncKey(cookie, amp2)
	// An account's own key from before there were sync keys keeps working, and joins the list, where it can be revoked.
	const old = 'tdk_' + 'o'.repeat(32)
	await db.prepare(`UPDATE users SET api_key = ? WHERE slack_id = 'UMANYKEYS'`).bind(old).run()
	assert.ok(await works(old))
	const adopted = (await keys()).find((k) => k.name === 'Legacy account key')
	assert.ok(adopted && old.startsWith(adopted.hint) && adopted.last_used_at)
	assert.ok(await works(old), 'it works the same from the list')
	await revokeSyncKey(cookie, old)
	assert.equal(await works(old), false)
	// One never used joins the list when the list is read.
	const unused = 'tdk_' + 'u'.repeat(32)
	await db.prepare(`UPDATE users SET api_key = ? WHERE slack_id = 'UMANYKEYS'`).bind(unused).run()
	assert.ok((await keys()).some((k) => k.name === 'Legacy account key' && unused.startsWith(k.hint)))
	await revokeSyncKey(cookie, unused)
	// No one revokes another person's key.
	const other = await signIn('notmine')
	assert.equal((await call(`/api/sync-keys/${build.id}`, { method: 'DELETE', cookie: other, origin: SITE })).status, 404)
	assert.ok(await works(build.key))
	// Fifty keys, and no more.
	for (let i = 0; i < 49; i++) assert.equal((await make(`key ${i}`)).status, 200)
	assert.equal((await make('one too many')).status, 409)
	// A login past the limit says so, and isn't used up: once a key is revoked, polling again connects it.
	const login = (await (await server.fetch(SITE + '/api/v1/login', { method: 'POST', body: JSON.stringify({ computer: 'td-0123456789ab' }), headers: { 'CF-Connecting-IP': '203.0.113.50' } })).json()) as { code: string; user_code: string }
	await server.fetch(SITE + '/connect', { method: 'POST', body: new URLSearchParams({ user_code: login.user_code, decision: 'allow' }).toString(), headers: { Cookie: cookie, Origin: SITE, 'Content-Type': 'application/x-www-form-urlencoded' } })
	const full = await call(`/api/v1/login/${login.code}`)
	assert.equal(full.status, 409)
	assert.match(await full.text(), /50 sync keys/)
	assert.equal((await call(`/api/sync-keys/${(await keys())[0]!.id}`, { method: 'DELETE', cookie, origin: SITE })).status, 200)
	const done = (await (await call(`/api/v1/login/${login.code}`)).json()) as { status: string; key: string }
	assert.deepEqual([done.status, await works(done.key)], ['done', true])
	// Logging the same computer in again, at the limit, replaces its key: the old one stops, and the count stays.
	const before = (await keys()).length
	const again = (await (await server.fetch(SITE + '/api/v1/login', { method: 'POST', body: JSON.stringify({ computer: 'td-0123456789ab' }), headers: { 'CF-Connecting-IP': '203.0.113.51' } })).json()) as { code: string; user_code: string }
	await server.fetch(SITE + '/connect', { method: 'POST', body: new URLSearchParams({ user_code: again.user_code, decision: 'allow' }).toString(), headers: { Cookie: cookie, Origin: SITE, 'Content-Type': 'application/x-www-form-urlencoded' } })
	const replaced = (await (await call(`/api/v1/login/${again.code}`)).json()) as { status: string; key: string }
	assert.deepEqual([replaced.status, await works(replaced.key), await works(done.key), (await keys()).length], ['done', true, false, before])
	// Deleting the account stops every one.
	assert.equal((await call('/api/account', { method: 'DELETE', cookie, origin: SITE })).status, 200)
	assert.equal(await works(build.key), false)
})

test('helios login connects a computer once, only by a typed code, and never for a banned account', async () => {
	const cookie = await signIn('connector')
	const start = async () => {
		const res = await call('/api/v1/login', { method: 'POST', body: JSON.stringify({ computer: 'td-abcdef012345' }) })
		assert.equal(res.status, 200)
		return (await res.json()) as { code: string; user_code: string; url: string }
	}
	const pollKey = async (code: string) => (await (await call(`/api/v1/login/${code}`)).json()) as { status?: string; key?: string; error?: string }
	const form = (fields: Record<string, string>, as = cookie, origin: string | undefined = SITE) =>
		server.fetch(SITE + '/connect', { method: 'POST', body: new URLSearchParams(fields).toString(), headers: { Cookie: as, ...(origin ? { Origin: origin } : {}), 'Content-Type': 'application/x-www-form-urlencoded' }, redirect: 'manual' })

	assert.equal((await call('/api/v1/login', { method: 'POST', body: '{"computer":"laptop"}' })).status, 400, 'a login names its computer')
	const login = await start()
	assert.match(login.user_code, /^[B-DF-HJ-NP-TV-XZ2-9]{4}-[B-DF-HJ-NP-TV-XZ2-9]{4}$/)
	assert.equal(login.url, `${SITE}/connect`)
	assert.equal((await pollKey(login.code)).status, 'pending')

	// Allowing takes a session, this site's own form, and the typed code; the code alone in a link does nothing.
	assert.equal((await call('/connect')).headers.get('Location'), '/login?next=%2Fconnect')
	assert.equal((await call(`/connect?user_code=${login.user_code}`, { cookie })).status, 200)
	assert.equal((await pollKey(login.code)).status, 'pending')
	assert.equal((await form({ user_code: login.user_code, decision: 'allow' }, cookie, 'https://evil.example')).status, 403)
	assert.equal((await form({ user_code: 'BBBB-BBBB', decision: 'allow' })).status, 400)
	assert.equal((await pollKey(login.code)).status, 'pending')
	// Typed loosely, the code shows the computer to check before connecting.
	const check = await form({ user_code: login.user_code.replace('-', ' ').toLowerCase() })
	const checkPage = await check.text()
	assert.deepEqual([check.status, /td-abcdef012345/.test(checkPage)], [200, true])
	assert.match(checkPage, /requested access just now/, 'the page says when the login was asked for')
	assert.equal((await pollKey(login.code)).status, 'pending')
	assert.equal((await form({ user_code: login.user_code, decision: 'allow' })).status, 200)
	// The computer gets a sync key of its own, not the account's.
	const got = await pollKey(login.code)
	assert.deepEqual({ ...got, key: undefined }, { status: 'done', key: undefined, name: '<i>connector</i>', handle: (await me(cookie)).handle })
	assert.ok(got.key?.startsWith('tdk_'), 'a key of its own')
	assert.equal((await call('/api/v1/whoami', { key: got.key })).status, 200)
	assert.equal((await call(`/api/v1/login/${login.code}`)).status, 410, 'the key is given once')
	assert.equal((await form({ user_code: login.user_code, decision: 'allow' })).status, 400, 'a code is allowed once')

	// Cancelled, or left too long, a login gives nothing.
	const denied = await start()
	await form({ user_code: denied.user_code, decision: 'deny' })
	assert.equal((await pollKey(denied.code)).status, 'denied')
	const late = await start()
	const env = await server.getWorker<{ DB: { prepare(sql: string): { bind(...v: unknown[]): { run(): Promise<unknown> } } } }>().getEnv()
	await env.DB.prepare('UPDATE cli_logins SET expires_at = ? WHERE computer_id = ? AND allowed_at IS NULL AND denied_at IS NULL').bind(Date.now() - 1, 'td-abcdef012345').run()
	assert.equal((await form({ user_code: late.user_code, decision: 'allow' })).status, 400)
	assert.equal((await call(`/api/v1/login/${late.code}`)).status, 410)

	// A banned account connects nothing, and a login allowed before the ban gives no key after it.
	const before = await start()
	assert.equal((await form({ user_code: before.user_code, decision: 'allow' })).status, 200)
	const neo = await signIn('admin')
	const banned = await call('/api/review/bans', { method: 'POST', cookie: neo, origin: SITE, body: JSON.stringify({ slack_id: 'UCONNECTOR', reason: 'test' }) })
	assert.equal(banned.status, 200, await banned.text())
	assert.equal((await call(`/api/v1/login/${before.code}`)).status, 403)
	assert.equal((await call('/connect', { cookie })).status, 403)
})

/** recordKit is what the tests of records share: lines, a way to send them as a computer, and each person's hub and number. */
function recordKit() {
	const iso = (t: number) => new Date(t).toISOString()
	const line = (t: number, event: string, extra: object = {}) => JSON.stringify({ t: iso(t), tool: 'claude-code', event, session: 's1', project: 'github.com/kid/kit', ...extra })
	/** One turn: a prompt and the agent's reply two minutes later, which earns 120 seconds. */
	const turn = (start: number, session = 's1', extra: object = {}) => [line(start, 'UserPromptSubmit', { human: true, judged: 6, real: 6, session, ...extra }), line(start + 120_000, 'Stop', { session, ...extra })]
	const send = (key: string, lines: string[], headers: Record<string, string> = {}) => server.fetch(SITE + '/api/v1/events', { method: 'POST', body: lines.join('\n'), headers: { Authorization: `Bearer ${key}`, ...headers } })
	const as = (computer: string) => ({ 'X-Helios-Computer': computer, 'X-Helios-UTC-Offset': '0' })
	type DB = { prepare(sql: string): { bind(...v: unknown[]): { first<T>(): Promise<T | null>; all<T>(): Promise<{ results: T[] }>; run(): Promise<unknown> } } }
	const person = async (slack: string) => {
		const env = await server.getWorker<{ HUB: { idFromName(name: string): unknown; get(id: unknown): unknown }; DB: DB; REPORTS: { get(key: string): Promise<{ body: ReadableStream } | null>; list(o: { prefix: string }): Promise<{ objects: { key: string }[] }> } }>().getEnv()
		const id = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind(slack).first<{ id: number }>())!.id
		const flush = () => (env.HUB.get(env.HUB.idFromName(String(id))) as unknown as { flush(): Promise<string[]> }).flush()
		const rollup = async () => (await env.DB.prepare(`SELECT COALESCE(SUM(witnessed_seconds + unwitnessed_seconds), 0) AS s FROM prompt_days WHERE user_id = ? AND computer_id = ''`).bind(id).first<{ s: number }>())!.s
		return { env, id, flush, rollup }
	}
	return { iso, line, turn, send, as, person }
}

test('pages may load scripts from this site only', async () => {
	const cookie = await signIn('policy')
	for (const [path, as] of [['/', ''], ['/login', ''], ['/dashboard', cookie], ['/settings', cookie], ['/review/', await signIn('admin')], ['/api/me', cookie], ['/nowhere', '']] as const) {
		const policy = (await call(path, { cookie: as })).headers.get('Content-Security-Policy') ?? ''
		const rules = Object.fromEntries(policy.split('; ').map((r) => [r.split(' ')[0], r.split(' ').slice(1).join(' ')]))
		assert.deepEqual([rules['default-src'], rules['script-src'], rules['object-src'], rules['frame-ancestors'], rules['connect-src']], ["'self'", "'self'", "'none'", "'none'", "'self'"], path)
	}
	// And nothing the pages themselves hold breaks it: no script or handler written in a page.
	const site = new URL('../../site/', import.meta.url)
	for (const file of ['index.html', 'login.html', 'dashboard.html', 'projects.html', 'settings.html', 'profile.html', 'docs.html', 'review/index.html']) {
		const html = readFileSync(new URL(file, site), 'utf8')
		assert.doesNotMatch(html, /<script(?![^>]*\ssrc=)[^>]*>|\son[a-z]+\s*=\s*["']|javascript:/i, file)
		for (const [, src] of html.matchAll(/<script[^>]*\ssrc="([^"]+)"/g)) assert.doesNotMatch(src!, /^(https?:)?\/\//, `${file} loads ${src}`)
	}
})

test('a cloud batch before any computer counts its days in UTC, and a line that is no record is skipped', async () => {
	const { line, turn, send, person, iso } = recordKit()
	const key = await newSyncKey(await signIn('cloudfirst'))
	const now = Date.now()
	// An offset that puts these records on another day than UTC does: the cloud's word, which must not be taken.
	const offset = new Date(now).getUTCHours() >= 12 ? 840 : -720
	const res = await send(key, ['null', '7', '[]', '"prompt"', 'true', ...turn(now - 290_000), line(now, 'not json').slice(1)], { 'X-Helios-UTC-Offset': String(offset) })
	assert.deepEqual([res.status, await res.json()], [200, { stored: 0, records: 2 }])
	const { env, id, flush } = await person('UCLOUDFIRST')
	await flush()
	const { results } = await env.DB.prepare(`SELECT day FROM prompt_days WHERE user_id = ? AND computer_id = ''`).bind(id).all<{ day: string }>()
	const utc = new Set([iso(now - 290_000).slice(0, 10), iso(now - 170_000).slice(0, 10)])
	assert.ok(results.length >= 1 && results.every((r) => utc.has(r.day)), `days ${results.map((r) => r.day)} are UTC days`)
})

test('a report from a computer that sends records is refused, and its time counts once', async () => {
	const { turn, send, as, person } = recordKit()
	const admin = await signIn('admin')
	const cookie = await signIn('both')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const keys = generateKeyPairSync('ed25519')
	const signed = computer(keys)
	const pc = 'td-' + createHash('sha256').update(Buffer.from(keys.publicKey.export({ format: 'jwk' }).x!, 'base64url')).digest('hex').slice(0, 12)
	const report = (generated: number) => call('/api/v1/reports', { method: 'POST', key, body: signed({ engaged_seconds: 600, blocks: [block(generated - 60_000)] }, generated) })
	const engaged = async () => {
		const { people } = (await (await call('/api/review/people', { cookie: admin })).json()) as { people: { slack_id: string; engaged_seconds: number }[] }
		const { handle } = await me(cookie)
		const profile = (await (await call(`/api/public/v1/users/${handle}`)).json()) as { engaged_seconds: number; days: { engaged_seconds: number }[] }
		return [people.find((p) => p.slack_id === 'UBOTH')!.engaged_seconds, profile.engaged_seconds, profile.days.reduce((n, d) => n + d.engaged_seconds, 0)]
	}
	// An old helios synced a report; then the computer starts to send records.
	assert.equal((await report(now - 20 * 60_000)).status, 200)
	assert.deepEqual(await engaged(), [600, 600, 600])
	assert.equal((await send(key, turn(now - 290_000), as(pc))).status, 200)
	const { env, flush } = await person('UBOTH')
	await flush()
	assert.deepEqual(await engaged(), [120, 120, 120], 'the records replace the report')
	// A newer report can't put the report's time back on top of the records'.
	const again = await report(now - 1000)
	assert.equal(again.status, 409)
	assert.match(await again.text(), /already syncs live/)
	assert.deepEqual(await engaged(), [120, 120, 120])
	// Nor does a row left that way by an older site count twice.
	await env.DB.prepare(`UPDATE computers SET since = '365d', engaged_seconds = 600, days = ? WHERE id = ?`).bind(JSON.stringify({ [new Date(now).toISOString().slice(0, 10)]: 600 }), pc).run()
	assert.deepEqual(await engaged(), [120, 120, 120])
})

test('the dashboard counts time on two computers once, shows cloud sessions as a computer, and a removed computer stays gone', async () => {
	const { turn, send, as, person } = recordKit()
	const cookie = await signIn('twopcs')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const [pc1, pc2] = ['td-0000000000a1', 'td-0000000000a2']
	type Shown = { days: { date: string; engaged_seconds: number }[]; computers: { id: string; report: { since: string; report: { engaged_seconds: number; blocks: unknown[] } } }[] }
	const dashboard = async () => (await (await call('/api/report', { cookie })).json()) as Shown
	const total = (d: Shown) => d.days.reduce((n, x) => n + x.engaged_seconds, 0)
	// Both computers at once for two minutes, and the second alone for two more, earlier.
	await send(key, turn(now - 290_000, 'one'), as(pc1))
	await send(key, [...turn(now - 290_000, 'two'), ...turn(now - 900_000, 'three')], as(pc2))
	const { env, id, flush, rollup } = await person('UTWOPCS')
	await flush()
	let shown = await dashboard()
	assert.deepEqual(shown.computers.map((c) => [c.id, c.report.report.engaged_seconds]), [[pc1, 120], [pc2, 240]])
	assert.equal(total(shown), 240, 'the two minutes on both computers count once')
	assert.equal(await rollup(), 240)

	// Removing the second takes its records with it: its time goes, and the next flush doesn't bring it back.
	assert.equal((await call(`/api/computers/${pc2}`, { method: 'DELETE', cookie, origin: SITE })).status, 200)
	assert.deepEqual((await me(cookie)).computers.map((c) => c.id), [pc1])
	assert.equal(total(await dashboard()), 120)
	await send(key, turn(now - 100_000, 'four').slice(0, 1), as(pc1))
	const days = await flush()
	shown = await dashboard()
	assert.deepEqual([shown.computers.map((c) => c.id), total(shown)], [[pc1], 120])
	for (const day of days) {
		const obj = await env.REPORTS.get(`${id}/prompts/${day.slice(0, 4)}/${day.slice(5)}.ndjson.gz`)
		assert.doesNotMatch(await new Response(obj!.body.pipeThrough(new DecompressionStream('gzip'))).text(), new RegExp(pc2))
	}
	assert.equal((await call(`/api/computers/${pc2}`, { method: 'DELETE', cookie, origin: SITE })).status, 404)

	// Cloud sessions have no computer of their own: they show as one named "cloud", which can be removed too.
	await send(key, turn(now - 1500_000, 'cloudy'))
	await flush()
	shown = await dashboard()
	assert.deepEqual(shown.computers.map((c) => [c.id, c.report.since, c.report.report.engaged_seconds]), [[pc1, 'records', 120], ['cloud', 'records', 120]])
	assert.equal(shown.computers[1]!.report.report.blocks.length, 1)
	assert.equal(total(shown), 240)
	assert.deepEqual((await me(cookie)).computers.map((c) => [c.id, c.cloud]).sort(), [['cloud', true], [pc1, false]])
	assert.equal((await call('/api/computers/cloud', { method: 'DELETE', cookie, origin: SITE })).status, 200)
	assert.deepEqual([(await me(cookie)).computers.map((c) => c.id), total(await dashboard()), await rollup()], [[pc1], 120, 120])
})

test('a day past 16 hours is cut to them, and reviewers still see what its records held', async () => {
	const { line, send, as, person } = recordKit()
	const admin = await signIn('admin')
	const key = await newSyncKey(await signIn('marathon'))
	// 240 turns, five minutes apart, from one in the morning three days ago: 18 hours of credit in one UTC day,
	// with a commit every hour, so progress proves all of it.
	const start = Math.floor(Date.now() / DAY) * DAY - 3 * DAY + 3600_000
	const lines = Array.from({ length: 240 }, (_, i) => [line(start + i * 300_000, 'UserPromptSubmit', { human: true, judged: 6, real: 6 }), line(start + i * 300_000 + 240_000, 'Stop')]).flat()
	lines.push(...Array.from({ length: 20 }, (_, h) => line(start + (h + 1) * 3600_000, 'commit', { session: 'git', sha: (h + 10).toString(16).repeat(40).slice(0, 40), added: 5, removed: 1 })))
	assert.deepEqual(await (await send(key, lines, as('td-0000000000b1'))).json(), { stored: 0, records: 500 })
	const { env, id, flush } = await person('UMARATHON')
	await flush()
	const day = new Date(start).toISOString().slice(0, 10)
	const { results } = await env.DB.prepare(`SELECT computer_id, witnessed_seconds + unwitnessed_seconds AS s, uncapped_seconds, rules FROM prompt_days WHERE user_id = ? AND day = ? ORDER BY computer_id`).bind(id, day).all<{ computer_id: string; s: number; uncapped_seconds: number; rules: number }>()
	// Each turn earns 3 minutes 30 of watching and, but for the first, a minute of writing the next prompt.
	const held = 240 * 210 + 239 * 60
	assert.deepEqual(results, [{ computer_id: '', s: 16 * 3600, uncapped_seconds: held, rules: 5 }, { computer_id: 'td-0000000000b1', s: 16 * 3600, uncapped_seconds: held, rules: 5 }])
	const stats = (await (await call('/api/review/stats?slack=UMARATHON&flags=true', { cookie: admin })).json()) as { days: { date: string; witnessed_seconds: number; unwitnessed_seconds: number; uncapped_seconds?: number }[]; flags: { kind: string; text: string }[] }
	assert.deepEqual(stats.days.map((d) => [d.date, d.witnessed_seconds + d.unwitnessed_seconds, d.uncapped_seconds]), [[day, 16 * 3600, held]])
	const long = stats.flags.find((f) => f.kind === 'long-day')
	assert.match(long?.text ?? '', new RegExp(`${day} \\(18 hours recorded\\)`))
	const seen = (await (await call('/api/review/person?slack=UMARATHON', { cookie: admin })).json()) as { impossible_days: string[] }
	assert.deepEqual(seen.impossible_days, [`${day}: 17h 59m recorded (capped at 16h).`])
})

test('a profile takes only so many live sockets, and closes them when it stops being public', async () => {
	const admin = await signIn('admin')
	const cookie = await signIn('watched')
	const { handle } = await me(cookie)
	let closed = 0
	const open = async (path = `/api/public/v1/users/${handle}/live`, as = '') => {
		const res = await server.fetch(SITE + path, { headers: { Upgrade: 'websocket', Origin: SITE, Cookie: as } })
		if (res.status !== 101) return res.status
		const ws = (res as unknown as { webSocket: WebSocket & { accept(): void } }).webSocket
		ws.accept()
		ws.addEventListener('close', () => closed++)
		return ws
	}
	const settle = () => new Promise((r) => setTimeout(r, 300))
	// As many as a profile takes, which is all of them when the ones before were closed.
	const fill = async () => {
		const sockets = []
		for (let i = 0; i < 50; i++) sockets.push(await open())
		return sockets
	}
	const sockets = await fill()
	assert.ok(sockets.every((s) => typeof s !== 'number'), 'fifty visitors may watch')
	assert.equal(await open(), 429, 'and no more')
	// The owner's own dashboard is not one of them.
	const mine = await open('/api/live/ws', cookie)
	assert.notEqual(typeof mine, 'number')
	// A visitor who asks over and over is cut off.
	const noisy = sockets[0] as WebSocket
	for (let i = 0; i < 40; i++) noisy.send('state')
	await settle()
	assert.equal(closed, 1)
	// Made private, the profile closes every visitor's socket, and opens no new one.
	const settings = (body: string) => call('/api/profile', { method: 'POST', cookie, origin: SITE, body })
	assert.equal((await settings('{"public":false}')).status, 200)
	assert.equal(await open(), 404)
	// Public again, it has room for fifty new ones: the old ones are gone, not merely unanswered.
	await settle()
	assert.equal((await settings('{"public":true}')).status, 200)
	assert.ok((await fill()).every((s) => typeof s !== 'number'), 'the sockets open before the profile went private were closed')
	assert.equal(await open(), 429)
	// A ban closes them too.
	const ban = (await (await call('/api/review/bans', { method: 'POST', cookie: admin, origin: SITE, body: JSON.stringify({ slack_id: 'UWATCHED', reason: 'test' }) })).json()) as { id: number }
	assert.equal(await open(), 404)
	await settle()
	assert.equal((await call(`/api/review/bans/${ban.id}`, { method: 'DELETE', cookie: admin, origin: SITE })).status, 200)
	assert.ok((await fill()).every((s) => typeof s !== 'number'), 'the sockets open before the ban were closed')
	;(mine as WebSocket).close()
})

test('reports whose key does not match are kept only so many at a time', async () => {
	const admin = await signIn('admin')
	const key = await newSyncKey(await signIn('forger'))
	const now = Date.now()
	const signed = computer()
	for (let i = 0; i < 23; i++) {
		const forged = JSON.parse(signed({ engaged_seconds: 1800, blocks: [block(now - 5000)] }, now - 4000 + i))
		forged.payload = forged.payload.replace('"engaged_seconds":1800', '"engaged_seconds":180000')
		assert.equal((await call('/api/v1/reports', { method: 'POST', key, body: JSON.stringify(forged) })).status, 400)
	}
	const { person, log } = (await (await call('/api/review/person?slack=UFORGER&order=newest', { cookie: admin })).json()) as { person: { id: number }; log: (LogRow & { has_report: boolean })[] }
	// Every one is logged and flagged; the newest twenty are kept in full.
	assert.equal(log.filter((r) => /contents modified/.test(r.refusal) && r.flagged).length, 23)
	assert.deepEqual(log.map((r) => r.has_report), [...Array(20).fill(true), false, false, false])
	const bucket = (await server.getWorker<{ REPORTS: { list(options: { prefix: string }): Promise<{ objects: { key: string }[] }> } }>().getEnv()).REPORTS
	assert.equal((await bucket.list({ prefix: `${person.id}/` })).objects.length, 20)
})

test('cloud-only work has work blocks, its usage counts once, and the old Amp-cloud computer hides behind "cloud" and goes with it', async () => {
	const { iso, send, person } = recordKit()
	const cookie = await signIn('ampcloud')
	const key = await newSyncKey(cookie)
	const now = Date.now()
	const repo = 'github.com/kid/cloudy'
	const line = (t: number, tool: string, event: string, session: string, extra: object = {}) => JSON.stringify({ t: iso(t), tool, event, session, git: repo, ...extra })
	// An Amp cloud thread, sent with no computer named: kept as records, and the old way as events.
	const amp = [line(now - 900_000, 'amp', 'agent.start', 'T-9', { human: true, judged: 6, real: 6 }), line(now - 780_000, 'amp', 'agent.end', 'T-9', { in: 5, out: 2 })]
	// A Claude Code cloud session whose turn stops twice: each Stop sends the turn's usage again, at its prompt's time.
	const start = now - 400_000
	const usage = line(start, 'claude-code', 'usage', 'c1', { in: 7, out: 3 })
	const claude = [line(start, 'claude-code', 'UserPromptSubmit', 'c1', { human: true, judged: 6, real: 6 }), line(start + 60_000, 'claude-code', 'Stop', 'c1'), usage, line(start + 90_000, 'claude-code', 'Stop', 'c1'), usage]
	assert.equal((await send(key, [...amp, ...claude])).status, 200)
	const { env, id, flush } = await person('UAMPCLOUD')
	await flush()
	const tokens = await env.DB.prepare(`SELECT SUM(tokens_in) AS tin, SUM(tokens_out) AS tout FROM prompt_days WHERE user_id = ? AND computer_id = 'cloud'`).bind(id).first<{ tin: number; tout: number }>()
	assert.deepEqual(tokens, { tin: 12, tout: 5 }, 'the second Stop replaced the turn\'s usage and added nothing')

	// Before the site counted cloud threads, each one synced its own count as the person's Amp-cloud computer, and that report stays.
	const old = oldCloudKeys(id)
	const counted = JSON.parse(computer(old)({ engaged_seconds: 120, blocks: [{ ...block(now - 780_000), project: { key: repo, name: 'cloudy' }, engaged_seconds: 120 }], projects: [{ project: { key: repo, name: 'cloudy' }, engaged_seconds: 120 }] }, now - 700_000)) as { payload: string; key: string }
	await env.DB.prepare('INSERT INTO computers (id, user_id, public_key, signature, generated_at, synced_at, since) VALUES (?, ?, ?, ?, ?, ?, ?)').bind(old.id, id, JSON.parse(counted.payload).account, counted.key, now - 700_000, now - 700_000, '365d').run()
	await env.DB.prepare('INSERT INTO report_chunks (computer_id, seq, data) VALUES (?, 0, ?)').bind(old.id, counted.payload).run()

	// Both are the same sessions, so the person, and reviewers, see one computer: "cloud".
	assert.deepEqual((await me(cookie)).computers.map((c) => [c.id, c.cloud]), [['cloud', true]])
	const admin = await signIn('admin')
	const { slack_id } = await me(cookie)
	type Seen = { computers: { id: string }[]; activity: { key: string; engaged_seconds: number; first_active: number; last_active: number; blocks: number[][] }[] }
	const seen = (await (await call(`/api/review/person?slack=${slack_id}`, { cookie: admin })).json()) as Seen
	assert.deepEqual(seen.computers.map((c) => c.id), ['cloud'])
	// The records' work blocks, which no computers row holds, and not the report's copy of the first of them:
	// one block, or one each side of midnight (UTC) when the run falls just after it, with none of its time lost.
	const days = new Set([now - 900_000, start + 90_000].map((t) => Math.floor(t / 86_400_000))).size
	assert.deepEqual(seen.activity.map((p) => [p.key, p.engaged_seconds, p.blocks.length, p.first_active]), [[repo, 210, days, now - 900_000]])
	assert.equal(new Set(seen.activity[0]!.blocks.map((b) => b[9])).size, 1, 'one computer sent them')

	// The public API dates the project from them too.
	const made = (await (await call('/api/keys', { method: 'POST', cookie, origin: SITE, body: JSON.stringify({ name: 'portfolio' }) })).json()) as { key: string }
	const { projects } = (await (await call('/api/public/v1/projects', { key: made.key })).json()) as { projects: { repo: string; first_active: number | null; last_active: number | null }[] }
	assert.deepEqual(projects.map((p) => [p.repo, p.first_active, p.last_active]), [[repo, now - 900_000, start + 90_000]])

	// Removing "cloud" removes the Amp-cloud report and the events it was counted from, so no thread's next count brings it back.
	assert.equal((await call('/api/computers/cloud', { method: 'DELETE', cookie, origin: SITE })).status, 200)
	assert.deepEqual((await me(cookie)).computers, [])
	assert.equal((await env.DB.prepare('SELECT COUNT(*) AS n FROM computers WHERE user_id = ?').bind(id).first<{ n: number }>())!.n, 0)
	assert.equal((await env.DB.prepare('SELECT COUNT(*) AS n FROM relayed_events WHERE user_id = ?').bind(id).first<{ n: number }>())!.n, 0)
	assert.deepEqual(((await (await call(`/api/review/person?slack=${slack_id}`, { cookie: admin })).json()) as Seen).activity, [])
})

test('naming another account\'s computer does not lock its owner out', async () => {
	const { turn, send, as, person } = recordKit()
	const now = Date.now()
	const keys = generateKeyPairSync('ed25519')
	const pc = 'td-' + createHash('sha256').update(Buffer.from(keys.publicKey.export({ format: 'jwk' }).x!, 'base64url')).digest('hex').slice(0, 12)
	// Someone sends records under an ID that is not theirs before its owner ever syncs.
	const first = await newSyncKey(await signIn('namer'))
	await send(first, turn(now - 290_000), as(pc))
	const namer = await person('UNAMER')
	await namer.flush()
	assert.equal((await namer.env.DB.prepare('SELECT user_id FROM computers WHERE id = ?').bind(pc).first<{ user_id: number }>())!.user_id, namer.id)
	// The owner's report is signed with the ID's key, so the computer is theirs.
	const cookie = await signIn('rightful')
	const key = await newSyncKey(cookie)
	const res = await call('/api/v1/reports', { method: 'POST', key, body: computer(keys)({ engaged_seconds: 600, blocks: [block(now - 9000)] }, now - 3000) })
	assert.deepEqual([res.status, ((await res.json()) as { account: string }).account], [200, pc])
	assert.deepEqual((await me(cookie)).computers.map((c) => c.id), [pc])
	// And an owner who sends records instead has them kept, and shown, under a stand-in.
	const other = await signIn('recorder2')
	const otherKey = await newSyncKey(other)
	await send(otherKey, turn(now - 290_000), as(pc))
	const theirs = await person('URECORDER2')
	await theirs.flush()
	assert.equal(await theirs.rollup(), 120)
	const listed = (await me(other)).computers.map((c) => c.id)
	assert.equal(listed.length, 1)
	assert.notEqual(listed[0], pc)
})

test('deleting an account removes its keys, sign-in codes, and logins, and keeps its data', async () => {
	const { person } = recordKit()
	const cookie = await signIn('tidy')
	const { env, id } = await person('UTIDY')
	const now = Date.now()
	await env.DB.prepare(`INSERT INTO project_git (user_id, project_key) VALUES (?, 'github.com/kid/site')`).bind(id).run()
	await env.DB.prepare(`INSERT INTO sign_in_codes (hash, user_id, site, name, redirect_uri, created_at, expires_at) VALUES ('tidy-code', ?, 'https://a.example', 'a', 'https://a.example/cb', ?, ?)`).bind(id, now, now + 60_000).run()
	await env.DB.prepare(`INSERT INTO cli_logins (hash, user_code_hash, computer_id, created_at, expires_at, user_id, allowed_at) VALUES ('tidy-login', 'tidy-user-code', 'td-0000000000c1', ?, ?, ?, ?)`).bind(now, now + 60_000, id, now).run()
	assert.equal((await call('/api/account', { method: 'DELETE', cookie, origin: SITE })).status, 200)
	for (const [table, n] of [['sign_in_codes', 0], ['cli_logins', 0], ['sync_keys', 0], ['project_git', 1]] as const) {
		assert.equal((await env.DB.prepare(`SELECT COUNT(*) AS n FROM ${table} WHERE user_id = ?`).bind(id).first<{ n: number }>())!.n, n, table)
	}
})

test('a chat app connects with OAuth and adds a chat\'s time, witnessed as it arrives', async () => {
	const back = 'https://claude.ai/api/mcp/auth_callback'
	// The connector finds where to sign in from the 401 and the two documents it points to.
	const first = await call('/mcp', { method: 'POST', body: '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}' })
	assert.equal(first.status, 401)
	assert.match(first.headers.get('WWW-Authenticate')!, /resource_metadata="http:\/\/helios\.example\/\.well-known\/oauth-protected-resource"/)
	const resource = (await (await call('/.well-known/oauth-protected-resource')).json()) as { authorization_servers: string[] }
	assert.deepEqual(resource.authorization_servers, [SITE])
	const meta = (await (await call('/.well-known/oauth-authorization-server')).json()) as { registration_endpoint: string; code_challenge_methods_supported: string[] }
	assert.deepEqual([meta.registration_endpoint, meta.code_challenge_methods_supported], [`${SITE}/oauth/register`, ['S256']])

	// It registers, and its client_id carries what it registered, signed.
	const reg = await call('/oauth/register', { method: 'POST', body: JSON.stringify({ client_name: 'Claude', redirect_uris: [back] }) })
	assert.equal(reg.status, 201)
	const { client_id } = (await reg.json()) as { client_id: string }
	assert.equal((await call('/oauth/register', { method: 'POST', body: JSON.stringify({ client_name: 'x', redirect_uris: ['http://evil.example/cb'] }) })).status, 400, 'not https')
	const forged = client_id.replace(/\.[^.]+$/, '.AAAA')

	const verifier = 'v'.repeat(50)
	const challenge = createHash('sha256').update(verifier).digest('base64url')
	const q = (id = client_id, redirect = back) => new URLSearchParams({ client_id: id, redirect_uri: redirect, state: 'st', code_challenge: challenge, code_challenge_method: 'S256', response_type: 'code' }).toString()
	const cookie = await signIn('chatter')
	// Signed out, the person signs in first and comes back; a forged client or another redirect is refused.
	assert.match(new URL((await call(`/oauth/authorize?${q()}`)).headers.get('Location')!, SITE).searchParams.get('next')!, /^\/oauth\/authorize\?/)
	assert.equal((await call(`/oauth/authorize?${q(forged)}`, { cookie })).status, 400)
	assert.equal((await call(`/oauth/authorize?${q(client_id, 'https://claude.ai/other')}`, { cookie })).status, 400)
	const askPage = await call(`/oauth/authorize?${q()}`, { cookie })
	assert.equal(askPage.status, 200)
	assert.match(await askPage.text(), /add time to your helios hours[\s\S]*claude-ai/)
	// Allow, from this site only.
	assert.equal((await call('/oauth/authorize', { method: 'POST', cookie, origin: 'https://evil.example', body: q() + '&decision=allow' })).status, 403)
	const allowed = await call('/oauth/authorize', { method: 'POST', cookie, origin: SITE, body: q() + '&decision=allow' })
	const to = new URL(allowed.headers.get('Location')!)
	assert.deepEqual([to.origin + to.pathname, to.searchParams.get('state')], [back, 'st'])
	const code = to.searchParams.get('code')!

	const trade = (more: Record<string, string> = {}) =>
		call('/oauth/token', { method: 'POST', body: new URLSearchParams({ grant_type: 'authorization_code', code, redirect_uri: back, client_id, code_verifier: verifier, ...more }).toString() })
	assert.equal((await trade({ code_verifier: 'w'.repeat(50) })).status, 400, 'wrong verifier')
	const traded = await trade()
	assert.equal(traded.status, 200)
	const { access_token: key, token_type } = (await traded.json()) as { access_token: string; token_type: string }
	assert.deepEqual([key.startsWith('tdk_'), token_type], [true, 'Bearer'])

	const rpc = async (method: string, params: object = {}, session = '') => {
		const headers: Record<string, string> = { Authorization: `Bearer ${key}`, 'Content-Type': 'application/json' }
		if (session) headers['Mcp-Session-Id'] = session
		const res = await server.fetch(SITE + '/mcp', { method: 'POST', headers, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method, params }) })
		assert.equal(res.status, 200, await res.clone().text())
		return { res, body: (await res.json()) as { result: any; error?: { message: string } } }
	}
	const init = await rpc('initialize', { protocolVersion: '2025-06-18' })
	assert.equal(init.body.result.protocolVersion, '2025-06-18')
	assert.match(init.body.result.instructions, /helios_log/)
	const session = init.res.headers.get('Mcp-Session-Id')!
	assert.ok(session)
	assert.deepEqual((await rpc('tools/list', {}, session)).body.result.tools.map((t: { name: string }) => t.name), ['helios_log', 'helios_stats'])

	// A reply's start and end are records of the app, timed by the site's own clock, so they are witnessed.
	const log = (phase: string, more = {}) => rpc('tools/call', { name: 'helios_log', arguments: { phase, conversation: 'refactor-auth', ...more } }, session)
	assert.match((await log('start', { prompt_words: 12, project: 'https://github.com/kid/site.git' })).body.result.content[0].text, /Logged reply start/)
	assert.match((await log('end', { project: 'https://github.com/kid/site.git' })).body.result.content[0].text, /Logged reply end/)
	assert.equal((await log('middle')).body.result.isError, true)
	// The site credits the gap the way it does for any harness, and the app's chats read as their own project.
	const stats = (await rpc('tools/call', { name: 'helios_stats', arguments: { days: 1 } }, session)).body.result.structuredContent as { engaged_hours: number; days: { prompts: number }[]; projects: { name: string }[] }
	assert.equal(stats.days.reduce((n, d) => n + d.prompts, 0), 1)
	assert.equal(typeof stats.engaged_hours, 'number')

	// The key is the app's own sync key, listed under Settings; a code traded twice revokes it.
	const listed = (await (await call('/api/sync-keys', { cookie })).json()) as { keys: { name: string }[] }
	assert.deepEqual(listed.keys.map((k) => k.name), ['Claude connector'])
	assert.equal((await trade()).status, 400)
	assert.equal((await call('/mcp', { method: 'POST', key, body: '{"jsonrpc":"2.0","id":1,"method":"ping"}' })).status, 401, 'the key was revoked')
})


test('a Slack picture is found at sign-in and shown on the profile until its owner hides it', async () => {
	const ada = await signIn('ada')
	const mine = (await (await call('/api/me', { cookie: ada })).json()) as { handle: string; avatar: string | null }
	assert.match(mine.avatar ?? '', new RegExp(`^/api/avatar/${mine.handle}\\?v=[0-9a-f]{8}$`))
	// The page carries it in the account menu, over the initial.
	assert.match(await (await call('/dashboard', { cookie: ada })).text(), new RegExp(`<img src="/api/avatar/${mine.handle}`))
	const profile = async () => ((await (await call(`/api/public/v1/users/${mine.handle}`)).json()) as { avatar: string | null }).avatar
	// Shown by default.
	assert.equal(await profile(), mine.avatar)
	// Hidden, a stranger gets neither its path nor the picture.
	const off = await call('/api/profile', { method: 'POST', cookie: ada, origin: SITE, body: JSON.stringify({ avatar_public: false }) })
	assert.equal(((await off.json()) as { avatar_public: boolean }).avatar_public, false)
	assert.equal(await profile(), null)
	assert.equal((await call(`/api/avatar/${mine.handle}`)).status, 404)
	await call('/api/profile', { method: 'POST', cookie: ada, origin: SITE, body: JSON.stringify({ avatar_public: true }) })
	assert.equal(await profile(), mine.avatar)
	// A private profile hides it again.
	await call('/api/profile', { method: 'POST', cookie: ada, origin: SITE, body: JSON.stringify({ public: false }) })
	assert.equal((await call(`/api/avatar/${mine.handle}`)).status, 404)
	// The review app shows it next to Ada's name all the same, to staff and no one else.
	const forStaff = (init: Init = {}) => call('/api/review/avatar/UADA', init)
	assert.equal((await forStaff()).status, 401)
	assert.equal((await forStaff({ cookie: await signIn('stranger') })).status, 403)
	assert.ok(![401, 403].includes((await forStaff({ cookie: await signIn('admin') })).status), 'staff may ask for it')
	// A picture from any other host is never kept.
	const evil = await signIn('evil')
	assert.equal(((await (await call('/api/me', { cookie: evil })).json()) as { avatar: string | null }).avatar, null)
	assert.equal((await call('/api/profile', { method: 'POST', cookie: evil, origin: SITE, body: JSON.stringify({ refresh_avatar: true }) })).status, 404)
})

test('a reported problem becomes a Linear issue with its trace, without keys, and one account can send only so many', async () => {
	const cookie = await signIn('reporter')
	const id = (await (db as unknown as { prepare(sql: string): { bind(...v: unknown[]): { first<T>(): Promise<T | null> } } }).prepare('SELECT id FROM users WHERE slack_id = ?').bind('UREPORTER').first<{ id: number }>())!.id
	assert.match(await (await call('/dashboard', { cookie })).text(), /<html[^>]*\sdata-problems/, 'pages say reports are on')
	const send = (body: unknown, init: Init = { cookie, origin: SITE }) => call('/api/problems', { method: 'POST', body: JSON.stringify(body), ...init })
	const before = linearIssues.length

	assert.equal((await send({ description: '  ', trace: {} })).status, 400, 'a report says what went wrong')
	assert.equal((await send({ description: 'x' }, { cookie, origin: 'https://evil.example' })).status, 403, 'only from this site')
	const res = await send({ description: 'Charts are blank\nsince today. My key is tdk_abcdefghijklmnopqrstuvwx', trace: { page: '/dashboard', requests: [{ path: '/api/dashboard', status: 500, timing: 'app;dur=12' }] } })
	assert.equal(res.status, 200)
	const issue = linearIssues.at(-1)!
	assert.equal((await res.json() as { id: string }).id, `HEL-${linearIssues.length}`)
	assert.deepEqual([issue.teamId, issue.title, issue.labelIds.sort()], ['t-hel', 'Charts are blank', ['l-bug', 'l-site']])
	assert.ok(issue.description.includes(`${SITE}/review/#/person/id:${id}`), 'it links to the person')
	assert.ok(issue.description.includes('app;dur=12') && issue.description.includes('"/api/dashboard"'), 'it carries the trace')
	assert.ok(!issue.description.includes('tdk_abc') && issue.description.includes('[removed]'), 'a key is taken out')

	// Pictures go to Linear's storage, with the headers it asked for, and show in the issue. One that isn't what it says is refused, and not counted.
	const png = Buffer.concat([Buffer.from('89504e470d0a1a0a', 'hex'), Buffer.from('rest of a picture')])
	const jpeg = Buffer.concat([Buffer.from('ffd8ffe0', 'hex'), Buffer.from('a photo')])
	assert.equal((await send({ description: 'odd', images: [{ type: 'image/jpeg', data: png.toString('base64') }] })).status, 415)
	assert.equal((await send({ description: 'many', images: Array(5).fill({ type: 'image/png', data: png.toString('base64') }) })).status, 413)
	assert.equal((await send({ description: 'Navbar overlaps', images: [{ type: 'image/png', data: png.toString('base64') }, { type: 'image/jpeg', data: jpeg.toString('base64') }] })).status, 200)
	assert.deepEqual(linearFiles.map((f) => [f.name, f.type, f.headers['content-type'], f.headers['x-goog-meta-test']]), [['image-1.png', 'image/png', 'image/png', 'yes'], ['image-2.jpg', 'image/jpeg', 'image/jpeg', 'yes']])
	assert.ok(linearFiles[0]!.bytes.equals(png) && linearFiles[1]!.bytes.equals(jpeg), 'each picture arrives as sent')
	const shown = linearIssues.at(-1)!.description
	assert.ok(shown.includes('![Image 1](https://uploads.linear.example/storage/image-1.png)') && shown.includes('![Image 2](https://uploads.linear.example/storage/image-2.jpg)'))

	// From the CLI, with a sync key.
	const key = await newSyncKey(cookie)
	const cli = await call('/api/v1/problems', { method: 'POST', key, body: JSON.stringify({ description: 'sync fails', trace: { version: 'v1.0.0' } }) })
	assert.equal(cli.status, 200)
	assert.match(linearIssues.at(-1)!.description, /^CLI report by/)

	// A report Linear fails to take is not counted against the account.
	const down = await send({ description: 'linear is down' })
	assert.equal(down.status, 502)
	assert.equal((await down.text()).trim(), 'Failed to send report. Try again shortly.')

	// Five a day for an account; the next is refused, and Linear never hears of it. Others still report.
	for (let i = 0; i < 2; i++) assert.equal((await send({ description: `again ${i}` })).status, 200)
	const sixth = await send({ description: 'one too many' })
	assert.equal(sixth.status, 429)
	assert.equal(linearIssues.length - before, 5)
	assert.equal((await send({ description: 'mine' }, { cookie: await signIn('reporter2'), origin: SITE })).status, 200)
	assert.equal(linearLookups, 1, 'the team and labels are looked up once')
})
