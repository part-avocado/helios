// Runs the Rails site in ../../server as these tests' server, in place of
// wrangler's test harness, with the same shape: createTestHarness starts one
// with the settings given, fetch asks it, and getWorker().getEnv() gives the
// tests its database, each account's hub, and its stored files, as the
// Worker's bindings did. Each harness has a database and folder of its own.
import { type ChildProcess, spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync } from 'node:fs'
import { request as httpRequest } from 'node:http'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { fileURLToPath } from 'node:url'

const SERVER = fileURLToPath(new URL('../../server/', import.meta.url))
/** The address the tests use for the internet; a path alone reaches the site as localhost. */
const SITE = 'http://helios.example'

/** What wrangler.jsonc set, which each harness starts from. */
const DEFAULTS: Record<string, string> = {
	HCA_URL: 'https://auth.hackclub.com',
	GITHUB_API: 'https://api.github.com',
	AVATAR_LOOKUP: 'https://cachet.dunkirk.sh',
	MIN_VERSION: '',
	UPLOAD_BURST: '1000',
	RECENT_RECORDS_PER_DAY: '30000',
	OLD_RECORDS_PER_DAY: '100000',
	REPORT_BYTES_PER_DAY: '',
	LINEAR_TEAM: '',
	LINEAR_LABELS: '',
	DEV_LOGIN: '',
}

const freePort = () =>
	new Promise<number>((done) => {
		const s = createServer()
		s.listen(0, '127.0.0.1', () => {
			const port = (s.address() as { port: number }).port
			s.close(() => done(port))
		})
	})

/** plain gives a row the prototype D1's rows have, so deepEqual compares it as D1's. */
const plain = (row: unknown) => (row ? { ...(row as object) } : row)

/** A D1 database, as the tests use one, on the site's SQLite file. */
function d1(path: string) {
	const db = new DatabaseSync(path, { timeout: 5000 })
	const statement = (sql: string, values: unknown[] = []) => {
		const s = () => db.prepare(sql)
		const v = values as never[]
		return {
			bind: (...more: unknown[]) => statement(sql, more),
			run: async () => ({ meta: { changes: Number(s().run(...v).changes) } }),
			first: async <T>(): Promise<T | null> => (plain(s().get(...v)) as T) ?? null,
			all: async <T>() => ({ results: s().all(...v).map(plain) as T[] }),
		}
	}
	return { prepare: (sql: string) => statement(sql), close: () => db.close() }
}

/** walk lists the files under dir, as keys relative to root. */
function walk(root: string, dir = root): string[] {
	if (!existsSync(dir)) return []
	return readdirSync(dir).flatMap((name) => {
		const full = join(dir, name)
		if (name.startsWith('.')) return []
		return statSync(full).isDirectory() ? walk(root, full) : [full.slice(root.length + 1)]
	})
}

export function createTestHarness({ workers: [worker] }: { workers: { configPath?: URL; vars?: Record<string, string>; secrets?: Record<string, string> }[] }) {
	const dir = mkdtempSync(join(tmpdir(), 'helios-rails-'))
	// BRIDGE_SECRET and D1_BRIDGE_URL may be given, to run the site on a Worker's D1 and R2 (bridge.test.ts).
	const bridge = worker!.secrets?.BRIDGE_SECRET ?? randomBytes(16).toString('hex')
	const env: Record<string, string> = {
		...(process.env as Record<string, string>),
		...DEFAULTS,
		...worker!.vars,
		...worker!.secrets,
		RAILS_ENV: 'production',
		RAILS_LOG_LEVEL: 'warn',
		DATABASE_PATH: join(dir, 'db.sqlite3'),
		STORAGE_PATH: join(dir, 'objects'),
		BRIDGE_SECRET: bridge,
		D1_BRIDGE_URL: worker!.vars?.D1_BRIDGE_URL ?? '',
	}
	let child: ChildProcess | null = null
	let port = 0
	let db: ReturnType<typeof d1> | null = null
	const origin = () => `http://127.0.0.1:${port}`

	/** to turns a test's address into one on this server, with the headers that say which site it was for. */
	const to = (url: string, headers: Headers) => {
		if (url.startsWith(SITE)) {
			headers.set('X-Forwarded-Host', new URL(SITE).host)
			headers.set('X-Forwarded-Proto', 'http')
			return origin() + url.slice(SITE.length)
		}
		return origin() + url
	}

	const fetchSite = async (url: string, init: RequestInit = {}): Promise<Response> => {
		const headers = new Headers(init.headers)
		const target = to(url, headers)
		// A request that names its address comes through the Worker, as on Cloudflare, which Rails trusts for it.
		if (headers.has('CF-Connecting-IP')) headers.set('X-Helios-Bridge', bridge)
		if (headers.get('Upgrade')?.toLowerCase() === 'websocket') return openSocket(target, headers)
		return fetch(target, { ...init, headers })
	}

	const internal = async (path: string) => {
		const res = await fetch(origin() + path, { method: 'POST', headers: { 'X-Helios-Bridge': bridge } })
		if (!res.ok) throw new Error(`${path}: ${res.status} ${await res.text()}`)
		return res.json()
	}

	return {
		async listen() {
			port = await freePort()
			child = spawn('bin/rails', ['server', '-p', String(port), '-b', '127.0.0.1'], { cwd: SERVER, env: { ...env, PIDFILE: join(dir, 'puma.pid') }, stdio: ['ignore', 'pipe', 'pipe'] })
			let log = ''
			// HELIOS_TEST_LOG=1 shows the server's own log, which says why an answer was a 500.
			const echo = (d: Buffer) => {
				log += d
				if (process.env.HELIOS_TEST_LOG) process.stderr.write(d)
			}
			child.stdout!.on('data', echo)
			child.stderr!.on('data', echo)
			for (let i = 0; ; i++) {
				try {
					if ((await fetch(origin() + '/speculation-rules.json')).ok) break
				} catch {}
				if (i > 300 || child.exitCode !== null) throw new Error(`the Rails server did not start:\n${log}`)
				await new Promise((r) => setTimeout(r, 100))
			}
			db = d1(env.DATABASE_PATH!)
		},
		async close() {
			db?.close()
			child?.kill('SIGTERM')
			await new Promise((r) => (child && child.exitCode === null ? child.once('exit', r) : r(null)))
			rmSync(dir, { recursive: true, force: true })
		},
		fetch: fetchSite,
		/** pid is the Rails server's process, whose CPU time scripts/usage.ts reads. */
		pid: () => child?.pid,
		getWorker<T = unknown>() {
			return {
				getEnv: async () =>
					({
						DB: db!,
						HUB: {
							idFromName: (name: string) => name,
							get: (id: string) => ({ flush: () => internal(`/internal/flush?user=${encodeURIComponent(id)}`) }),
						},
						REPORTS: {
							get: async (key: string) => {
								const file = join(env.STORAGE_PATH!, key)
								return existsSync(file) ? { body: new Blob([readFileSync(file)]).stream() } : null
							},
							list: async ({ prefix }: { prefix: string }) => ({
								objects: walk(env.STORAGE_PATH!).filter((k) => k.startsWith(prefix)).sort().map((key) => ({ key })),
								truncated: false,
							}),
						},
					}) as T,
			}
		},
		/** checkGit runs the hourly commit check now, with these settings, as the Worker's checkGit did. */
		// It runs apart from this process, which may be the GitHub it asks, so this waits without blocking.
		async checkGit(settings: { GITHUB_TOKEN?: string; GITHUB_API?: string }): Promise<number> {
			const run = spawn('bin/rails', ['runner', 'print Git.check'], { cwd: SERVER, env: { ...env, GITHUB_TOKEN: '', ...settings }, stdio: ['ignore', 'pipe', 'pipe'] })
			let out = '', err = ''
			run.stdout!.on('data', (d) => (out += d))
			run.stderr!.on('data', (d) => (err += d))
			const status = await new Promise<number | null>((r) => run.once('exit', r))
			if (status !== 0) throw new Error(err)
			return Number(out.trim().split('\n').pop())
		},
	}
}

/**
 * openSocket opens a WebSocket with the headers given, as a browser does, and
 * answers like workerd's fetch: the status, and on 101 the socket.
 */
function openSocket(url: string, headers: Headers): Promise<Response> {
	const u = new URL(url)
	const key = randomBytes(16).toString('base64')
	const sent: Record<string, string> = { Connection: 'Upgrade', Upgrade: 'websocket', 'Sec-WebSocket-Key': key, 'Sec-WebSocket-Version': '13' }
	headers.forEach((v, k) => k.toLowerCase() !== 'upgrade' && (sent[k] = v))
	return new Promise((done, fail) => {
		const req = httpRequest({ host: u.hostname, port: u.port, path: u.pathname + u.search, headers: sent })
		req.on('response', (res) => {
			res.resume()
			done(new Response(null, { status: res.statusCode! }))
		})
		req.on('upgrade', (_res, socket, head) => {
			const listeners: Record<string, ((e: { data?: string; code?: number }) => void)[]> = {}
			const emit = (type: string, e: { data?: string; code?: number }) => (listeners[type] ?? []).forEach((f) => f(e))
			let open = true
			let buffer = Buffer.alloc(0)
			const frame = (op: number, payload: Buffer) => {
				const mask = randomBytes(4)
				const len = payload.length
				const head = len < 126 ? Buffer.from([0x80 | op, 0x80 | len]) : Buffer.from([0x80 | op, 0x80 | 126, len >> 8, len & 255])
				const body = Buffer.from(payload.map((b, i) => b ^ mask[i % 4]!))
				return Buffer.concat([head, mask, body])
			}
			const finish = (code: number) => {
				if (!open) return
				open = false
				emit('close', { code })
				socket.end()
			}
			const read = (chunk: Buffer) => {
				buffer = Buffer.concat([buffer, chunk])
				while (buffer.length >= 2) {
					const op = buffer[0]! & 15
					let len = buffer[1]! & 127
					let at = 2
					if (len === 126) (len = buffer.readUInt16BE(2)), (at = 4)
					else if (len === 127) (len = Number(buffer.readBigUInt64BE(2))), (at = 10)
					if (buffer.length < at + len) break
					const payload = buffer.subarray(at, at + len)
					buffer = buffer.subarray(at + len)
					if (op === 1) emit('message', { data: payload.toString('utf8') })
					else if (op === 8) finish(payload.length >= 2 ? payload.readUInt16BE(0) : 1005)
				}
			}
			// Frames that came with the answer are read once the test listens, as workerd's accept() does.
			setImmediate(() => head.length && read(head))
			socket.on('data', read)
			socket.on('close', () => finish(1006))
			socket.on('error', () => finish(1006))
			const ws = {
				accept() {},
				addEventListener(type: string, f: (e: { data?: string; code?: number }) => void) {
					;(listeners[type] ??= []).push(f)
				},
				send(text: string) {
					if (open) socket.write(frame(1, Buffer.from(text)))
				},
				close() {
					if (open) socket.write(frame(8, Buffer.from([0x03, 0xe8])))
					finish(1000)
				},
			}
			const res = new Response(null, { status: 200 })
			Object.defineProperty(res, 'status', { value: 101 })
			Object.defineProperty(res, 'webSocket', { value: ws })
			done(res)
		})
		req.on('error', fail)
		req.end()
	})
}
