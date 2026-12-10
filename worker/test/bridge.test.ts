// The site as Cloudflare runs it: the Rails app keeps its data in the
// Worker's D1 and R2, through the bridge (src/bridge.ts), and a first sync
// shows on the dashboard at once there too.
import assert from 'node:assert/strict'
import { createHash, createHmac, randomBytes } from 'node:crypto'
import { readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { test } from 'node:test'
import { createTestHarness as workerHarness, unstable_splitSqlQuery } from 'wrangler'
import { createTestHarness as railsHarness } from './rails.ts'

test('the site keeps its data in D1 and R2 through the bridge', async () => {
	const secret = randomBytes(16).toString('hex')
	const config = new URL('../.bridgetest.wrangler.json', import.meta.url)
	writeFileSync(config, JSON.stringify({
		name: 'bridge-test',
		main: 'test/bridge-entry.ts',
		compatibility_date: '2026-11-21',
		d1_databases: [{ binding: 'DB', database_name: 'bridge-test', database_id: 'bridge-test' }],
		r2_buckets: [{ binding: 'REPORTS', bucket_name: 'bridge-test' }],
	}))
	const cf = workerHarness({ workers: [{ configPath: config, secrets: { BRIDGE_SECRET: secret } }] })
	let site: ReturnType<typeof railsHarness> | null = null
	try {
		const { url } = await cf.listen()
		const env = (await cf.getWorker().getEnv()) as {
			DB: { prepare(sql: string): { run(): Promise<unknown>; bind(...v: unknown[]): { run(): Promise<unknown>; first<T>(): Promise<T | null> } } }
			REPORTS: { list(o: { prefix: string }): Promise<{ objects: unknown[] }> }
		}
		// npm run deploy applies the app's migrations to D1 before the app runs.
		const migrations = new URL('../../server/db/migrations/', import.meta.url)
		for (const file of readdirSync(migrations).sort()) {
			for (const statement of unstable_splitSqlQuery(readFileSync(new URL(file, migrations), 'utf8'))) await env.DB.prepare(statement).run()
		}
		// A stranger gets nothing from the bridge.
		assert.equal((await fetch(new URL('/internal/d1', url), { method: 'POST', body: '{"statements":[]}' })).status, 404)

		site = railsHarness({ workers: [{ vars: { DEV_LOGIN: 'UDEV', D1_BRIDGE_URL: url.href }, secrets: { SESSION_SECRET: 'x', HCA_CLIENT_ID: 'a', HCA_CLIENT_SECRET: 'b', ADMINS: '', BRIDGE_SECRET: secret } }] })
		await site.listen()
		const me = await site.fetch('/api/me')
		assert.equal(me.status, 200)
		const id = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind('UDEV').first<{ id: number }>())!.id
		const key = 'tdk_' + 'b'.repeat(32)
		await env.DB.prepare('INSERT INTO sync_keys (user_id, name, hash, hint, created_at) VALUES (?, ?, ?, ?, ?)').bind(id, 'test', createHash('sha256').update(key).digest('hex'), key.slice(0, 9), Date.now()).run()

		const now = Date.now()
		const pc = 'td-0000b21d9e00'
		const line = (t: number, event: string, extra: object = {}) => JSON.stringify({ t: new Date(t).toISOString(), tool: 'claude-code', event, session: 'b1', git: 'github.com/kid/bridge', ...extra })
		const sent = await site.fetch('/api/v1/events', { method: 'POST', body: [line(now - 290_000, 'UserPromptSubmit', { human: true }), line(now - 170_000, 'Stop')].join('\n'), headers: { Authorization: `Bearer ${key}`, 'X-Helios-Computer': pc, 'X-Helios-UTC-Offset': '0' } })
		assert.equal(sent.status, 200)
		// The first sync is in D1 and R2 at once, and the dashboard reads it back.
		const report = (await (await site.fetch('/api/report')).json()) as { computers: { id: string }[] }
		assert.deepEqual(report.computers.map((c) => c.id), [pc])
		const day = (await env.DB.prepare(`SELECT witnessed_seconds AS w FROM prompt_days WHERE user_id = ? AND computer_id = ''`).bind(id).first<{ w: number }>())!
		assert.equal(day.w, 120)
		const kept = await env.REPORTS.list({ prefix: `${id}/prompts/` })
		assert.equal(kept.objects.length, 1)

		// The site keeps who a key belongs to for a minute here, but a key
		// revoked in Settings stops at once. DEV_LOGIN only signs in on
		// localhost, so this signs in with a session at the site's address.
		const SITE = 'http://helios.example'
		const value = `${id}.${Math.floor(Date.now() / 1000) + 3600}`
		const cookie = `helios_session=${value}.${createHmac('sha256', 'x').update(value).digest('base64url')}`
		const whoami = async () => (await site!.fetch(`${SITE}/api/v1/whoami`, { headers: { Authorization: `Bearer ${key}` } })).status
		assert.equal(await whoami(), 200)
		const { keys } = (await (await site.fetch(`${SITE}/api/sync-keys`, { headers: { Cookie: cookie } })).json()) as { keys: { id: number }[] }
		assert.equal(await whoami(), 200)
		assert.equal((await site.fetch(`${SITE}/api/sync-keys/${keys[0]!.id}`, { method: 'DELETE', headers: { Cookie: cookie, Origin: SITE } })).status, 200)
		assert.equal(await whoami(), 401)
	} finally {
		await site?.close()
		await cf.close()
		rmSync(config, { force: true })
	}
})

test('Cloudflare serves the home page and docs to visitors who are not signed in, as the app does', async () => {
	const config = new URL('../.pagestest.wrangler.json', import.meta.url)
	writeFileSync(config, JSON.stringify({
		name: 'pages-test',
		main: 'src/index.ts',
		compatibility_date: '2026-11-21',
		assets: { directory: '../site', binding: 'ASSETS', run_worker_first: ['/', '/docs'] },
		durable_objects: { bindings: [{ name: 'SITE', class_name: 'Site' }] },
		migrations: [{ tag: 'v1', new_sqlite_classes: ['Site'] }],
		d1_databases: [{ binding: 'DB', database_name: 'pages-test', database_id: 'pages-test' }],
	}))
	// No container runs here, so a page that reaches the app fails: these must not.
	const cf = workerHarness({ workers: [{ configPath: config, secrets: { SESSION_SECRET: 'x' } }] })
	const site = railsHarness({ workers: [{ secrets: { SESSION_SECRET: 'x', HCA_CLIENT_ID: 'a', HCA_CLIENT_SECRET: 'b', ADMINS: '' } }] })
	try {
		const { url } = await cf.listen()
		await site.listen()
		const kept = ['content-type', 'cache-control', 'x-frame-options', 'content-security-policy', 'x-content-type-options', 'referrer-policy', 'speculation-rules']
		for (const path of ['/', '/docs']) {
			const [worker, app] = [await fetch(new URL(path, url)), await site.fetch(path)]
			assert.equal(worker.status, 200, path)
			assert.deepEqual(kept.map((h) => worker.headers.get(h)), kept.map((h) => app.headers.get(h)), path)
			assert.equal(await worker.text(), await app.text(), path)
			assert.equal(await (await fetch(new URL(path, url), { method: 'HEAD' })).text(), '', path)
		}
		// A signed-in visitor's page shows their account, so it goes to the app.
		assert.notEqual((await fetch(new URL('/', url), { headers: { Cookie: 'helios_session=abc' } })).status, 200)
	} finally {
		await site.close()
		await cf.close()
		rmSync(config, { force: true })
	}
})
