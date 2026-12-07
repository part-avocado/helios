// npm run seed: fills a local `npm run dev` site with made-up people and
// records, so the dashboard, projects, profiles, and review app have
// something to show. Run it while the site runs; run it again to add more.
//
//   npm run seed                       # 8 people, 21 days each
//   npm run seed -- --people 20 --days 30
//   npm run seed -- --site http://localhost:8787
//
// You (the DEV_LOGIN person) get honest work across several projects and
// tools. The others are honest too, but for a few whose records are the
// scripts the review flags look for (scripts/simulate.ts). The records are
// sent as helios sends them, with sync keys written straight into the local
// D1, and then saved at once, as the hourly flush would.
//
// Records arrive now, long after their own times, so the site counts them as
// unwitnessed, as it would any record held back.
import { execFileSync } from 'node:child_process'
import { createHash, randomBytes } from 'node:crypto'
import { parseArgs } from 'node:util'
import { honest, rng, SCRIPTS, type Record } from './simulate.ts'

const { values: opt } = parseArgs({
	options: {
		site: { type: 'string', default: 'http://localhost:8787' },
		people: { type: 'string', default: '8' },
		days: { type: 'string', default: '21' },
	},
})
const SITE = opt.site.replace(/\/$/, '')
const PEOPLE = Math.max(1, Number(opt.people))
const DAYS = Math.max(1, Number(opt.days))
const DAY = 86400_000
const START = Date.parse('2026-11-02T00:00:00Z') // where simulate.ts starts its streams

const NAMES = ['Ada Okafor', 'Ben Ito', 'Chloe Martin', 'Dev Patel', 'Ema Novak', 'Felix Wu', 'Gia Rossi', 'Hugo Lind', 'Iris Chen', 'Jonas Berg', 'Kira Sato', 'Leo Diaz']
const PROJECTS = ['github.com/{u}/orbit', 'github.com/{u}/notes-app', 'github.com/hackclub/{u}-site', 'github.com/{u}/game-jam', 'github.com/{u}/dotfiles']
const TOOLS = ['claude-code', 'codex', 'amp', 'cursor', 'opencode']
const SCRIPT_KINDS = Object.keys(SCRIPTS) as (keyof typeof SCRIPTS)[]

const now = Date.now()
const today = Date.parse(new Date(now).toISOString().slice(0, 10))

function d1(sql: string) {
	execFileSync('npx', ['wrangler', 'd1', 'execute', 'DB', '--local', '--command', sql], { cwd: new URL('..', import.meta.url), stdio: ['ignore', 'ignore', 'inherit'] })
}
const q = (s: string) => `'${s.replace(/'/g, "''")}'`

async function site(path: string, init: RequestInit = {}) {
	let res: Response
	try {
		res = await fetch(SITE + path, init)
	} catch {
		console.error(`Can't reach ${SITE}. Start the site first, with npm run dev, in another terminal.`)
		process.exit(1)
	}
	if (!res.ok) throw new Error(`${init.method ?? 'GET'} ${path}: ${res.status} ${(await res.text()).trim()}`)
	return res
}

/**
 * stream is one person's records: simulate.ts's honest days, or one of its
 * scripts on a few days, moved to end today, spread over projects and tools.
 */
function stream(seed: number, script: keyof typeof SCRIPTS | null, handle: string): Record[] {
	const r = rng(seed * 7919)
	const projects = PROJECTS.map((p) => p.replace('{u}', handle)).slice(0, 2 + Math.floor(r.next() * 3))
	const tools = TOOLS.slice(0, 1 + Math.floor(r.next() * 3))
	const first = today - (DAYS - 1) * DAY
	let recs = honest(seed, DAYS).map((x) => ({ ...x, t: x.t - START + first }))
	if (script) for (const back of [1, 4]) recs.push(...SCRIPTS[script](seed + back).map((x) => ({ ...x, t: x.t - START + today - back * DAY })))
	// Each session keeps one project and one tool.
	const pick = new Map<string, { project: string; tool: string }>()
	recs = recs.map((x) => {
		if (!pick.has(x.session)) pick.set(x.session, { project: projects[Math.floor(r.next() * projects.length)]!, tool: tools[Math.floor(r.next() * tools.length)]! })
		return { ...x, ...pick.get(x.session)!, session: `${handle}-${x.session}` }
	})
	return recs.filter((x) => x.t < now - 60_000).sort((a, b) => a.t - b.t)
}

const line = (x: Record) =>
	JSON.stringify({ t: new Date(x.t).toISOString(), tool: x.tool, event: x.event, session: x.session, project: x.project, ...(x.human ? { human: true, judged: x.judged, real: x.real } : {}), ...(x.in ? { in: x.in, out: x.out } : {}) })

async function send(key: string, computer: string, recs: Record[]) {
	for (let i = 0; i < recs.length; i += 2000) {
		const res = await site('/api/v1/events', {
			method: 'POST',
			body: recs.slice(i, i + 2000).map(line).join('\n'),
			headers: { Authorization: `Bearer ${key}`, 'X-Helios-Computer': computer, 'X-Helios-UTC-Offset': '0' },
		})
		await res.json()
	}
}

// Signing in once makes the DEV_LOGIN person's account.
const me = (await (await site('/api/me')).json()) as { name: string; handle: string }

const people: { name: string; slack: string; handle: string; key: string; script: keyof typeof SCRIPTS | null; hca: string }[] = []
const run = randomBytes(3).toString('hex')
for (let i = 0; i < PEOPLE; i++) {
	const name = NAMES[i % NAMES.length]! + (i >= NAMES.length ? ` ${Math.floor(i / NAMES.length) + 1}` : '')
	people.push({
		name,
		slack: `USEED${run.toUpperCase()}${i}`,
		handle: name.toLowerCase().replace(/[^a-z0-9]+/g, '-') + '-' + run,
		key: 'tdk_' + randomBytes(24).toString('base64url'),
		// Every third person is one of the scripts the flags look for.
		script: i % 3 === 2 ? SCRIPT_KINDS[((i / 3) | 0) % SCRIPT_KINDS.length]! : null,
		hca: `seed:${run}:${i}`,
	})
}
const devKey = 'tdk_' + randomBytes(24).toString('base64url')
const hash = (k: string) => createHash('sha256').update(k).digest('hex')

console.log(`Adding ${PEOPLE} people and their sync keys to the local database…`)
d1(
	[
		...people.map(
			(p) => `INSERT INTO users (hca_id, slack_id, name, api_key, created_at, handle) VALUES (${q(p.hca)}, ${q(p.slack)}, ${q(p.name)}, ${q('seed-' + randomBytes(16).toString('hex'))}, ${now - (DAYS + 3) * DAY}, ${q(p.handle)});`,
		),
		...people.map((p) => `INSERT INTO sync_keys (user_id, name, hash, hint, created_at) SELECT id, 'seed', ${q(hash(p.key))}, ${q(p.key.slice(0, 9))}, ${now} FROM users WHERE hca_id = ${q(p.hca)};`),
		`INSERT INTO sync_keys (user_id, name, hash, hint, created_at) SELECT id, ${q('seed ' + run)}, ${q(hash(devKey))}, ${q(devKey.slice(0, 9))}, ${now} FROM users WHERE hca_id LIKE 'dev:%';`,
	].join('\n'),
)

console.log(`Sending ${DAYS} days of records for ${me.name || me.handle} (you)…`)
await send(devKey, `td-${hash(devKey).slice(0, 12)}`, stream(1, null, 'you'))
for (const [i, p] of people.entries()) {
	console.log(`Sending ${DAYS} days of records for ${p.name}${p.script ? ` (${p.script}, which the review flags should catch)` : ''}…`)
	await send(p.key, `td-${hash(p.key).slice(0, 12)}`, stream(i + 2, p.script, p.handle))
}

// The hub saves a person's records to D1 ten minutes after they arrive; this saves them now.
await site('/api/dev/flush', { method: 'POST', headers: { Origin: SITE } })
console.log(`\nDone. Open ${SITE}/dashboard, or ${SITE}/review/ for everyone.`)
