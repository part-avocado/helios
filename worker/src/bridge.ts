// The bridge: how the Rails app in its container reaches this Worker's D1
// database and R2 bucket. The app sends its SQL and its storage calls to
// http://bridge.helios (D1_BRIDGE_URL), with the secret they share; the
// container's outbound requests to that host come here (Site.outboundByHost
// in index.ts), so they never leave Cloudflare. The Ruby side is
// server/app/models/bridge.rb, db.rb (D1), and store.rb (R2).

export const BRIDGE_HOST = 'bridge.helios'

/** bridgeSecret is the secret the Worker and the app share: BRIDGE_SECRET, or else SESSION_SECRET, which the app already holds. */
export const bridgeSecret = (env: Env) => (env as { BRIDGE_SECRET?: string }).BRIDGE_SECRET || env.SESSION_SECRET || ''

type Statement = { sql: string; params: (string | number | null)[] }

/** bridge answers the app's calls: /internal/d1 and /internal/r2/{get,put,delete,list}. */
export async function bridge(request: Request, env: Env): Promise<Response> {
	const secret = bridgeSecret(env)
	if (!secret || request.headers.get('X-Helios-Bridge') !== secret) return new Response('Not found\n', { status: 404 })
	const url = new URL(request.url)
	const key = url.searchParams.get('key') ?? ''
	switch (url.pathname) {
		case '/internal/d1': {
			// A batch runs as one, all of it or none, as DB.batch does in Ruby.
			const { statements } = (await request.json()) as { statements: Statement[] }
			// How long D1 itself took, so the app can tell it from the trip here and back.
			const started = Date.now()
			const results = await env.DB.batch(statements.map((s) => env.DB.prepare(s.sql).bind(...s.params)))
			const headers = { 'x-helios-d1-ms': String(Date.now() - started) }
			return Response.json(results.map((r) => ({ rows: r.results ?? [], changes: r.meta?.changes ?? 0 })), { headers })
		}
		case '/internal/r2/get': {
			const obj = await env.REPORTS.get(key)
			return obj ? new Response(obj.body) : new Response(null, { status: 404 })
		}
		case '/internal/r2/put':
			await env.REPORTS.put(key, await request.arrayBuffer())
			return Response.json({})
		case '/internal/r2/delete':
			await env.REPORTS.delete(key)
			return Response.json({})
		case '/internal/r2/list': {
			const prefix = url.searchParams.get('prefix') ?? ''
			const keys: string[] = []
			let cursor: string | undefined
			do {
				const page = await env.REPORTS.list({ prefix, cursor })
				keys.push(...page.objects.map((o) => o.key))
				cursor = page.truncated ? page.cursor : undefined
			} while (cursor)
			return Response.json({ keys })
		}
	}
	return new Response('Not found\n', { status: 404 })
}
