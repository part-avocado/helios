// The bridge (src/bridge.ts) served as a Worker that counts what the app
// asks of D1 and R2, for scripts/usage.ts: each D1 batch, statement, and
// row read and written as D1 reports them, and each R2 call by its billing
// class, with the bytes it moved. GET /usage returns the counts, and
// POST /usage/reset zeroes them.
import { bridge, bridgeSecret } from '../src/bridge.ts'

const zero = () => ({ d1Batches: 0, d1Statements: 0, d1RowsRead: 0, d1RowsWritten: 0, r2ClassA: 0, r2ClassB: 0, r2Deletes: 0, r2BytesPut: 0, r2BytesGot: 0 })
let usage = zero()

export type Usage = ReturnType<typeof zero>

/** metered wraps env's D1 and R2 so each call the bridge makes is counted. */
function metered(env: Env): Env {
	const db = env.DB, bucket = env.REPORTS
	const DB = {
		prepare: (sql: string) => db.prepare(sql),
		batch: async (statements: D1PreparedStatement[]) => {
			const results = await db.batch(statements)
			usage.d1Batches++
			usage.d1Statements += statements.length
			for (const r of results) {
				usage.d1RowsRead += r.meta?.rows_read ?? 0
				usage.d1RowsWritten += r.meta?.rows_written ?? 0
			}
			return results
		},
	}
	const REPORTS = {
		get: async (key: string) => {
			usage.r2ClassB++
			const obj = await bucket.get(key)
			if (!obj) return null
			const bytes = await obj.arrayBuffer()
			usage.r2BytesGot += bytes.byteLength
			return { body: new Blob([bytes]).stream() }
		},
		put: async (key: string, value: ArrayBuffer) => {
			usage.r2ClassA++
			usage.r2BytesPut += value.byteLength
			return bucket.put(key, value)
		},
		delete: async (key: string) => {
			usage.r2Deletes++
			return bucket.delete(key)
		},
		// Each page of a listing is one ListObjects call, a class A operation.
		list: async (options: R2ListOptions) => {
			usage.r2ClassA++
			return bucket.list(options)
		},
	}
	return { ...env, DB, REPORTS } as unknown as Env
}

export default {
	async fetch(request, env) {
		const path = new URL(request.url).pathname
		if (path.startsWith('/usage')) {
			if (request.headers.get('X-Helios-Bridge') !== bridgeSecret(env)) return new Response('Not found\n', { status: 404 })
			if (path === '/usage/reset') usage = zero()
			return Response.json(usage)
		}
		return bridge(request, metered(env))
	},
} satisfies ExportedHandler<Env>
