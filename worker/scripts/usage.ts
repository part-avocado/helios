// The usage measurement: the Rails site runs on this computer against a
// local D1 database and R2 bucket, through a bridge that counts every call
// (scripts/usage-bridge.ts), and made-up accounts log hours at a typical
// and a heavy pace. It writes what one logged hour, one dashboard visit, and
// one reviewed submission cost in D1 rows, R2 operations, bytes kept, and
// the app's CPU time to scripts/usage.json, which scripts/cost-model.ts
// reads. Its workload is made up (WORKLOAD below); what the site does with
// it is measured.
//
//   node scripts/usage.ts                       # 12 accounts, 2 hours each, per pace
//   node scripts/usage.ts --accounts 30 --hours 3
//
// It needs Ruby and the server's gems, as npm run test does, and talks only to
// the site and bridge it starts. Run it with HELIOS_SERVER and HELIOS_KEY unset.
import { createHash, createHmac, randomBytes } from 'node:crypto'
import { readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { cpus } from 'node:os'
import { DatabaseSync } from 'node:sqlite'
import { parseArgs } from 'node:util'
import { createTestHarness as workerHarness, unstable_splitSqlQuery } from 'wrangler'
import { createTestHarness as railsHarness } from '../test/rails.ts'
import type { Usage } from './usage-bridge.ts'

/**
 * The made-up workload. Per turn, helios's hooks send the prompt and the
 * turn end as each happens, and the sync at the turn end sends both again
 * with the turn's tokens and lines (docs/sync.md); every tenth turn has a
 * commit. Each account's records are written out every 10 minutes of its
 * work, as the minute's tick does once they are FLUSH old (server/app/models/hub.rb).
 */
export const WORKLOAD = {
	paces: { typical: 20, heavy: 60 }, // prompts per logged hour
	uploadsPerTurn: 3,
	commitEvery: 10, // turns
	flushEveryMinutes: 10,
	warmupHours: 1, // logged and flushed first, so a computer's first sync isn't counted
}

const { values: opt } = parseArgs({ options: { accounts: { type: 'string', default: '12' }, hours: { type: 'string', default: '2' }, out: { type: 'string', default: new URL('usage.json', import.meta.url).pathname } } })
const ACCOUNTS = Number(opt.accounts), HOURS = Number(opt.hours)
const SITE = 'http://helios.example'
const SESSION_SECRET = randomBytes(16).toString('hex')
const secret = randomBytes(16).toString('hex')
const REVIEWER = 'UREVIEWER'

const config = new URL('../.usage.wrangler.json', import.meta.url)
writeFileSync(config, JSON.stringify({
	name: 'usage',
	main: 'scripts/usage-bridge.ts',
	compatibility_date: '2026-11-21',
	d1_databases: [{ binding: 'DB', database_name: 'usage', database_id: 'usage' }],
	r2_buckets: [{ binding: 'REPORTS', bucket_name: 'usage' }],
}))
const cf = workerHarness({ workers: [{ configPath: config, secrets: { BRIDGE_SECRET: secret } }] })
let site!: ReturnType<typeof railsHarness>

type Statement = { bind(...v: unknown[]): Statement; run(): Promise<unknown>; first<T>(): Promise<T | null>; all<T>(): Promise<{ results: T[] }> }
type Env = {
	DB: { prepare(sql: string): Statement }
	REPORTS: { list(o: { prefix?: string; cursor?: string }): Promise<{ objects: { key: string; size: number }[]; truncated: boolean; cursor?: string }> }
}

const migrations = new URL('../../server/db/migrations/', import.meta.url)
const migrationSQL = readdirSync(migrations).sort().map((f) => readFileSync(new URL(f, migrations), 'utf8'))

/** cpuSeconds is the CPU time the Rails process has used, user and system, from /proc. */
function cpuSeconds(pid: number): number {
	const fields = readFileSync(`/proc/${pid}/stat`, 'utf8').split(') ')[1]!.split(' ')
	return (Number(fields[11]) + Number(fields[12])) / 100 // utime and stime, in clock ticks of 1/100 s
}
const rssMB = (pid: number) => Number(/VmHWM:\s+(\d+)/.exec(readFileSync(`/proc/${pid}/status`, 'utf8'))![1]) / 1024

const zeroCounts = (): Usage & { requests: number; cpuSeconds: number } => ({ d1Batches: 0, d1Statements: 0, d1RowsRead: 0, d1RowsWritten: 0, r2ClassA: 0, r2ClassB: 0, r2Deletes: 0, r2BytesPut: 0, r2BytesGot: 0, requests: 0, cpuSeconds: 0 })
type Counts = ReturnType<typeof zeroCounts>

let bridgeURL = ''
let requests = 0
const send = (path: string, init: RequestInit = {}) => {
	requests++
	return site.fetch(path, init)
}

/** measure runs work and returns what it cost: the bridge's counts, the requests it sent, and the app's CPU time. */
async function measure(work: () => Promise<void>): Promise<Counts> {
	await fetch(new URL('/usage/reset', bridgeURL), { method: 'POST', headers: { 'X-Helios-Bridge': secret } })
	const pid = site.pid()!
	const cpu = cpuSeconds(pid)
	requests = 0
	await work()
	const used = (await (await fetch(new URL('/usage', bridgeURL), { headers: { 'X-Helios-Bridge': secret } })).json()) as Usage
	return { ...used, requests, cpuSeconds: cpuSeconds(pid) - cpu }
}

const per = (c: Counts, n: number) => Object.fromEntries(Object.entries(c).map(([k, v]) => [k, Number((v / n).toPrecision(4))])) as Counts

const cookieFor = (id: number) => {
	const value = `${id}.${Math.floor(Date.now() / 1000) + 86_400}`
	return `helios_session=${value}.${createHmac('sha256', SESSION_SECRET).update(value).digest('base64url')}`
}

type Account = { id: number; key: string; computer: string; slack: string; project: string }

async function makeAccount(env: Env, n: number): Promise<Account> {
	const slack = `UUSAGE${n}`
	await env.DB.prepare('INSERT INTO users (hca_id, slack_id, name, api_key, created_at) VALUES (?, ?, ?, ?, ?)').bind(`usage-${n}`, slack, `Usage ${n}`, randomBytes(16).toString('hex'), Date.now()).run()
	const id = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind(slack).first<{ id: number }>())!.id
	const key = 'tdk_' + createHash('sha256').update(`usage-${n}`).digest('hex').slice(0, 32)
	await env.DB.prepare('INSERT INTO sync_keys (user_id, name, hash, hint, created_at) VALUES (?, ?, ?, ?, ?)').bind(id, 'usage', createHash('sha256').update(key).digest('hex'), key.slice(0, 9), Date.now()).run()
	return { id, key, computer: 'td-' + (0x5a0000000000 + n).toString(16), slack, project: `github.com/usage/p${n}` }
}

/** upload sends records as one batch, as a hook or a sync does. */
async function upload(a: Account, lines: object[], sync: boolean) {
	const headers: Record<string, string> = { Authorization: `Bearer ${a.key}`, 'X-Helios-Computer': a.computer, 'X-Helios-UTC-Offset': '0', 'X-Helios-Version': 'v0.9.0' }
	if (sync) headers['X-Helios-Device'] = 'os=macOS&os_version=15.2&arch=arm64&cpu=Apple+M3&cores=8&memory_gb=16'
	const res = await send('/api/v1/events', { method: 'POST', headers, body: lines.map((l) => JSON.stringify(l)).join('\n') + '\n' })
	if (!res.ok) throw new Error(`upload: ${res.status} ${await res.text()}`)
}

/** work logs hours of turns at pace prompts an hour, from start, and writes the account's records out every flushEveryMinutes. */
async function work(a: Account, start: number, hours: number, pace: number) {
	const gap = 3_600_000 / pace
	const slice = WORKLOAD.flushEveryMinutes * 60_000
	const hub = (await (site.getWorker<{ HUB: { get(id: string): { flush(): Promise<unknown> } } }>().getEnv())).HUB
	let nextFlush = start + slice
	for (let i = 0; i < hours * pace; i++) {
		const t = start + i * gap
		while (t >= nextFlush) {
			await hub.get(String(a.id)).flush()
			nextFlush += slice
		}
		const session = `${a.id}-${Math.floor(i / 25)}`
		const base = { tool: 'claude-code', session, project: a.project }
		const prompt = { ...base, t: new Date(t).toISOString(), event: 'UserPromptSubmit', human: true, judged: 14, real: 12 }
		const stop = { ...base, t: new Date(t + gap * 0.45).toISOString(), event: 'Stop' }
		const usage = { ...base, t: new Date(t + gap * 0.45).toISOString(), event: 'usage', in: 48_000, out: 1_100, cached: 41_000, added: 18, removed: 4 }
		await upload(a, [prompt], false)
		await upload(a, [stop], false)
		const commit = (i + 1) % WORKLOAD.commitEvery === 0 ? [{ ...base, t: new Date(t + gap * 0.5).toISOString(), event: 'commit', sha: createHash('sha1').update(`${a.id}-${i}`).digest('hex'), added: 120, removed: 30 }] : []
		await upload(a, [prompt, stop, usage, ...commit], true)
	}
	await hub.get(String(a.id)).flush()
}

/** tableBytes copies the D1 database's tables into a SQLite database of the same schema and returns each table's rows and the bytes they fill, its indexes included. */
async function tableBytes(env: Env): Promise<Record<string, { rows: number; bytes: number }>> {
	const copy = new DatabaseSync(':memory:')
	copy.exec('PRAGMA foreign_keys = OFF')
	for (const sql of migrationSQL) copy.exec(sql)
	const tables = copy.prepare("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'").all().map((r) => String(r.name))
	const out: Record<string, { rows: number; bytes: number }> = {}
	for (const t of tables) {
		const { results } = await env.DB.prepare(`SELECT * FROM "${t}"`).all<Record<string, unknown>>()
		for (const row of results) {
			const cols = Object.keys(row)
			copy.prepare(`INSERT INTO "${t}" (${cols.map((c) => `"${c}"`).join(', ')}) VALUES (${cols.map(() => '?').join(', ')})`).run(...(Object.values(row) as never[]))
		}
		out[t] = { rows: results.length, bytes: 0 }
	}
	copy.exec('VACUUM')
	for (const r of copy.prepare("SELECT m.tbl_name AS t, SUM(s.pgsize - s.unused) AS bytes FROM dbstat s JOIN sqlite_master m ON m.name = s.name GROUP BY m.tbl_name").all()) {
		if (out[String(r.t)]) out[String(r.t)]!.bytes = Number(r.bytes)
	}
	copy.close()
	return out
}

async function r2Bytes(env: Env, prefix: string) {
	let bytes = 0, objects = 0, cursor: string | undefined
	do {
		const page = await env.REPORTS.list({ prefix, cursor })
		for (const o of page.objects) (bytes += o.size), objects++
		cursor = page.truncated ? page.cursor : undefined
	} while (cursor)
	return { bytes, objects }
}

/** pool runs jobs, a few at a time, as accounts working at once would. */
async function pool<T>(items: T[], each: (item: T) => Promise<void>, size = Math.min(8, cpus().length)) {
	const queue = [...items]
	await Promise.all(Array.from({ length: size }, async () => {
		for (let item; (item = queue.shift()) !== undefined; ) await each(item)
	}))
}

try {
	const { url } = await cf.listen()
	bridgeURL = url.href
	const env = (await cf.getWorker().getEnv()) as Env
	for (const sql of migrationSQL) for (const statement of unstable_splitSqlQuery(sql)) await env.DB.prepare(statement).run()
	// The site reaches D1 and R2 through the counting bridge.
	site = railsHarness({ workers: [{ vars: { D1_BRIDGE_URL: url.href }, secrets: { SESSION_SECRET, HCA_CLIENT_ID: 'a', HCA_CLIENT_SECRET: 'b', ADMINS: REVIEWER, BRIDGE_SECRET: secret } }] })
	await site.listen()
	await env.DB.prepare('INSERT INTO users (hca_id, slack_id, name, api_key, created_at) VALUES (?, ?, ?, ?, ?)').bind('reviewer', REVIEWER, 'Reviewer', randomBytes(16).toString('hex'), Date.now()).run()
	const reviewer = (await env.DB.prepare('SELECT id FROM users WHERE slack_id = ?').bind(REVIEWER).first<{ id: number }>())!.id

	const result: Record<string, unknown> = {}
	let n = 0
	// Every account's hours end five minutes ago, so none is dated ahead of
	// the site's clock, and within one UTC day, so a day's file is written as
	// often as on a day of work, not twice for two days.
	let end = Date.now() - 5 * 60_000
	const span = (HOURS + WORKLOAD.warmupHours) * 3_600_000
	if (Math.floor((end - span) / 86_400_000) !== Math.floor(end / 86_400_000)) end = Math.floor(end / 86_400_000) * 86_400_000 - 60_000
	const start = end - span
	const scenarios: Record<string, unknown> = {}
	const WORKING = ['hub_recs', 'hub_loaded', 'hub_dirty']
	const working = async () => Object.entries(await tableBytes(env)).reduce((n, [t, v]) => n + (WORKING.includes(t) ? v.bytes : 0), 0)
	for (const [name, pace] of Object.entries(WORKLOAD.paces)) {
		const heldBefore = await working()
		const accounts: Account[] = []
		for (let i = 0; i < ACCOUNTS; i++) accounts.push(await makeAccount(env, n++))
		await pool(accounts, (a) => work(a, start, WORKLOAD.warmupHours, pace))
		const hour = await measure(() => pool(accounts, (a) => work(a, start + WORKLOAD.warmupHours * 3_600_000, HOURS, pace)))
		// A person looking at their dashboard: the page's own calls.
		const visit = await measure(() => pool(accounts, async (a) => {
			const headers = { Cookie: cookieFor(a.id) }
			for (const path of ['/api/me', '/api/dashboard', '/api/report']) {
				const res = await send(SITE + path, { headers })
				if (!res.ok) throw new Error(`${path}: ${res.status} ${await res.text()}`)
			}
		}))
		// Each account submits its project's hours, and a reviewer reads the submission, its records, and the person.
		const ids: string[] = []
		const submit = await measure(() => pool(accounts, async (a) => {
			const res = await send(SITE + '/api/submissions', { method: 'POST', headers: { Cookie: cookieFor(a.id), Origin: SITE, 'Content-Type': 'application/json' }, body: JSON.stringify({ project: a.project }) })
			if (!res.ok) throw new Error(`submit: ${res.status} ${await res.text()}`)
			ids.push(((await res.json()) as { id: string }).id)
		}))
		const review = await measure(() => pool(ids.map((id, i) => [id, accounts[i]!] as const), async ([id, a]) => {
			const headers = { Cookie: cookieFor(reviewer) }
			for (const path of [`/api/review/submissions/${id}`, `/api/review/submissions/${id}/records`, `/api/review/person?slack=${a.slack}`]) {
				const res = await send(SITE + path, { headers })
				if (!res.ok) throw new Error(`${path}: ${res.status} ${await res.text()}`)
			}
		}))
		const accountHours = ACCOUNTS * HOURS
		let dayFiles = { bytes: 0, objects: 0 }
		for (const a of accounts) {
			const r = await r2Bytes(env, `${a.id}/prompts/`)
			dayFiles = { bytes: dayFiles.bytes + r.bytes, objects: dayFiles.objects + r.objects }
		}
		const loggedHours = ACCOUNTS * (HOURS + WORKLOAD.warmupHours)
		scenarios[name] = {
			promptsPerHour: pace,
			perLoggedHour: per(hour, accountHours),
			perDashboardVisit: per(visit, ACCOUNTS),
			perSubmission: per(submit, ACCOUNTS),
			perReviewedSubmission: per(review, ACCOUNTS),
			// Every hour each account logged, warm-up included, is in its day files.
			r2DayFileBytesPerLoggedHour: Math.round(dayFiles.bytes / loggedHours),
			// The hub's copy in D1 of the records of days not yet sealed.
			workingCopyBytesPerLoggedHour: Math.round(((await working()) - heldBefore) / loggedHours),
		}
	}
	// The reviewers' list of everyone reads the whole of several tables, so its rows grow with the site.
	const tables = await tableBytes(env)
	const people = await measure(async () => {
		const res = await send(SITE + '/api/review/people', { headers: { Cookie: cookieFor(reviewer) } })
		if (!res.ok) throw new Error(`people: ${res.status}`)
	})
	const personDays = (await env.DB.prepare("SELECT COUNT(*) AS n FROM prompt_days WHERE computer_id = ''").first<{ n: number }>())!.n
	const scanned = ['users', 'computers', 'prompt_days', 'account_log', 'log_archives', 'bans'].reduce((s, t) => s + (tables[t]?.rows ?? 0), 0)
	const submissions = await r2Bytes(env, 'submissions/')
	result.measuredAt = new Date().toISOString().slice(0, 10)
	result.command = `node scripts/usage.ts --accounts ${ACCOUNTS} --hours ${HOURS}`
	result.machine = { cpu: cpus()[0]?.model ?? '', cores: cpus().length, node: process.version }
	result.workload = { ...WORKLOAD, accountsPerPace: ACCOUNTS, measuredHoursPerAccount: HOURS }
	result.scenarios = scenarios
	result.reviewPeopleList = { ...people, rowsInScannedTables: scanned, rowsReadPerScannedRow: Number((people.d1RowsRead / scanned).toPrecision(3)) }
	result.storage = {
		// D1 bytes of each table, indexes included, after both paces.
		tables,
		personDays,
		promptDaysBytesPerPersonDay: Math.round(tables.prompt_days!.bytes / personDays),
		accounts: n,
		r2SubmissionBytesEach: Math.round(submissions.bytes / Math.max(1, submissions.objects)),
	}
	result.container = { peakRssMB: Math.round(rssMB(site.pid()!)) }
	writeFileSync(opt.out!, JSON.stringify(result, null, '\t') + '\n')
	console.log(JSON.stringify(result, null, 2))
} finally {
	await site?.close().catch(() => {})
	await cf.close()
	rmSync(config, { force: true })
}
