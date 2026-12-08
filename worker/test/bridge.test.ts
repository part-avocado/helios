// The site as Cloudflare runs it: the Rails app keeps its data in the
// Worker's D1 and R2, through the bridge (src/bridge.ts), and a first sync
// shows on the dashboard at once there too.
import assert from 'node:assert/strict'
import { createHash, randomBytes } from 'node:crypto'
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
	} finally {
		await site?.close()
		await cf.close()
		rmSync(config, { force: true })
	}
})
