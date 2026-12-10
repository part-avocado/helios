// The helios website on Cloudflare. The site itself is the Rails app in
// ../server, built from ../Dockerfile and run here as a Cloudflare container
// (Site). This Worker is what is left around it: Cloudflare serves the files
// in ../site that need no account; every other request goes to the
// container; the container keeps its data in this Worker's D1 database and R2
// bucket, through the bridge (bridge.ts), and is the only one that reads it;
// and the cron asks the app for its minute's and hour's work, since the app
// has no clock of its own when it is asleep.
import { Container } from '@cloudflare/containers'
import { bridge, BRIDGE_HOST, bridgeSecret } from './bridge.ts'

export { ContainerProxy } from '@cloudflare/containers'

/** One container runs the site: each account's records are kept in order under a lock in it. */
export class Site extends Container<Env> {
	defaultPort = 8080
	// Starting costs a visitor seconds, and running costs little (wrangler.jsonc), so it sleeps only after a day without requests.
	sleepAfter = '24h'
	// Sign-in, the commit check, and profile pictures ask other sites.
	enableInternet = true

	constructor(ctx: DurableObjectState<{}>, env: Env) {
		super(ctx, env)
		// The app reads its settings from its environment: every variable and secret of this Worker.
		const settings = Object.fromEntries(Object.entries(env).filter(([, v]) => typeof v === 'string')) as Record<string, string>
		this.envVars = { ...settings, D1_BRIDGE_URL: `http://${BRIDGE_HOST}`, BRIDGE_SECRET: bridgeSecret(env) }
	}

	// A deploy stops the container before it starts the new one. A request
	// that finds no container meanwhile waits for the new one, up to
	// RESTART_WAIT, instead of failing; the app drops repeats of an upload.
	// /up says what is true now, so it doesn't wait.
	override async fetch(request: Request): Promise<Response> {
		const body = request.body ? await request.arrayBuffer() : null
		const until = Date.now() + RESTART_WAIT
		for (;;) {
			const res = await super.fetch(new Request(request, { body }))
			if (!(await restarting(res)) || Date.now() > until || new URL(request.url).pathname === '/up') return withColo(res)
			await scheduler.wait(1000)
		}
	}

	/**
	 * tick asks the app for its scheduled work, which it decides itself. It
	 * doesn't count as activity, so the minute's tick never keeps the
	 * container awake, and it doesn't wake a container that is asleep, except
	 * for the hour's: a container sleeps sleepAfter after its last request,
	 * longer than the app holds a record (Hub::FLUSH), so one that is asleep
	 * has nothing due unless a flush failed or a deploy cut it short, which
	 * the hour's tick catches up on.
	 */
	async tick(git: boolean): Promise<void> {
		const url = `http://site.helios/internal/tick${git ? '?git=1' : ''}`
		const init = { method: 'POST', headers: { 'X-Helios-Bridge': bridgeSecret(this.env) } }
		const container = this.ctx.container
		let res: Response
		// Straight to the running container's port: containerFetch would put off its sleep.
		if (container?.running) res = await container.getTcpPort(this.defaultPort).fetch(url, new Request(url, init))
		else if (git) res = await this.containerFetch(new Request(url, init))
		else return
		if (!res.ok) throw new Error(`tick: ${res.status} ${await res.text()}`)
	}
}

const RESTART_WAIT = 40_000

/** colo is the Cloudflare data center this object runs in, looked up once per instance. */
let colo: Promise<string> | undefined
const whereAmI = () =>
	(colo ??= fetch('https://www.cloudflare.com/cdn-cgi/trace', { signal: AbortSignal.timeout(3000) })
		.then((r) => r.text())
		.then((t) => /^colo=(\w+)$/m.exec(t)?.[1] ?? '')
		.catch(() => ''))

/** withColo marks a reply with where the site ran, for the Worker's timing log. A WebSocket's is passed on as it is. */
async function withColo(res: Response): Promise<Response> {
	if (res.status === 101 || !res.headers.get('server-timing')) return res
	const where = await whereAmI()
	if (!where) return res
	const out = new Response(res.body, res)
	out.headers.set('x-helios-colo', where)
	return out
}

/** restarting says whether a response is the container library's, for a container that isn't running, rather than the app's. */
async function restarting(res: Response): Promise<boolean> {
	if (res.status !== 500 && res.status !== 503) return false
	return /^(Error proxying request to container|Container suddenly disconnected|Failed to start container|There is no Container instance)/.test(await res.clone().text())
}

// The container's calls to the bridge go to bridge.ts, not the internet. This
// must be an assignment: Container keeps these handlers through a static
// setter, and a `static outboundByHost = ...` field would skip it, so every
// call would go to the internet and fail.
Site.outboundByHost = { [BRIDGE_HOST]: (req: Request, env: Env) => bridge(req, env) }

// The site runs next to its D1 database, which is in eastern North America:
// every page makes D1 calls one after another, and each crossed a region
// before. A hint only places an object when it is first made, so the site
// moved to a new name; the old 'site' object and its container go to sleep.
const SITE_NAME = 'site-enam'
const site = (env: Env) => env.SITE.get(env.SITE.idFromName(SITE_NAME), { locationHint: 'enam' })

/** toSite passes a request on to the app, with what only Cloudflare knows about it, which the app trusts because of the secret. */
function toSite(request: Request, env: Env): Promise<Response> {
	const url = new URL(request.url)
	const headers = new Headers(request.headers)
	const cf = request.cf as { city?: string; country?: string } | undefined
	headers.set('X-Helios-Bridge', bridgeSecret(env))
	headers.set('X-Forwarded-Host', url.host)
	headers.set('X-Forwarded-Proto', url.protocol.replace(':', ''))
	headers.set('CF-Connecting-IP', request.headers.get('CF-Connecting-IP') ?? '')
	headers.set('X-Helios-City', (cf?.city ?? '').slice(0, 100))
	headers.set('X-Helios-Country', (cf?.country ?? '').slice(0, 100))
	return site(env).fetch(new Request(request, { headers }))
}

// The pages anyone can read. The app marks them for a signed-in visitor, to
// show their account menu; for anyone else they are the same file every
// time, so Cloudflare serves them here without waking the container.
const PUBLIC_PAGES = new Set(['/', '/docs'])

const signedIn = (request: Request) => /(?:^|;\s*)helios_session=/.test(request.headers.get('Cookie') ?? '')

// The headers the app gives every page (Guard in server/lib/middleware/guard.rb).
// worker.test.ts checks that these pages match the app's.
const PAGE_HEADERS = {
	'cache-control': 'public, max-age=0, must-revalidate',
	'x-frame-options': 'DENY',
	'content-security-policy': [
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
		"font-src 'self' https://fonts.gstatic.com",
		"img-src 'self' data:",
		"connect-src 'self'",
		"object-src 'none'",
		"base-uri 'self'",
		"frame-ancestors 'none'",
	].join('; '),
	'x-content-type-options': 'nosniff',
	'referrer-policy': 'strict-origin-when-cross-origin',
	'speculation-rules': '"/speculation-rules.json"',
}

/** publicPage serves a page anyone can read as the app serves it to a visitor who isn't signed in (Pages.serve), or null if the file isn't there. */
async function publicPage(request: Request, env: Env): Promise<Response | null> {
	const file = await env.ASSETS.fetch(new Request(request.url))
	if (!file.ok || !file.headers.get('content-type')?.includes('text/html')) return null
	const html = (await file.text()).replace(/<html\b(?![^>]*\sdata-web\b)([^>]*)>/, '<html$1 data-web>')
	return new Response(request.method === 'HEAD' ? null : html, { headers: { 'content-type': 'text/html; charset=utf-8', ...PAGE_HEADERS } })
}

const GIT_CRON = '17 * * * *'

export default {
	async fetch(request, env): Promise<Response> {
		// The app's own calls are for the Worker alone.
		const path = new URL(request.url).pathname
		if (path.startsWith('/internal/')) return new Response('Not found\n', { status: 404 })
		// Whether the site is up, for uptime monitors: the app answers it, and anything else, such as a container that isn't running, is down.
		if (path === '/up') {
			const res = bridgeSecret(env) ? await toSite(request, env).catch(() => null) : null
			return res?.ok ? res : Response.json({ up: false }, { status: 503, headers: { 'cache-control': 'no-store' } })
		}
		if (PUBLIC_PAGES.has(path) && (request.method === 'GET' || request.method === 'HEAD') && !signedIn(request) && !env.DEV_LOGIN) {
			const page = await publicPage(request, env)
			if (page) return page
		}
		if (!bridgeSecret(env)) {
			return new Response("This server isn’t set up yet. Set SESSION_SECRET under the Worker's Settings, then Variables and Secrets.\n", { status: 503 })
		}
		// The app's Server-Timing, beside the whole time here, shows whether a slow
		// reply was the app's work or waiting for the container.
		const started = Date.now()
		const res = await toSite(request, env)
		const timing = res.headers.get('server-timing')
		if (timing) console.log(JSON.stringify({ message: 'timing', method: request.method, path, status: res.status, ms: Date.now() - started, timing, colo: res.headers.get('x-helios-colo') }))
		return res
	},
	// Each minute, let the app write out records that are due. Each hour, it
	// asks GitHub about claimed commits as well. See Site.tick.
	async scheduled(event, env, ctx) {
		if (!bridgeSecret(env)) return
		ctx.waitUntil(site(env).tick(event.cron === GIT_CRON))
	},
} satisfies ExportedHandler<Env>
