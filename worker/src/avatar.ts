// Profile pictures. Hack Club Auth gives no picture, so a person's Slack one
// is looked up by their Slack ID when they sign in: from Slack itself when a
// SLACK_TOKEN is set, and otherwise from AVATAR_LOOKUP, which Hack Club
// Auth's docs point to. Only its address is kept. The picture is served from
// this site, at /api/avatar/{handle}, so pages load nothing from another
// site, and no visitor's browser asks Slack for anything.
import { sessionUser, type User, userByHandle } from './auth.ts'
import { Refusal } from './http.ts'

/** Where a picture may be fetched from: Slack's picture hosts, and Gravatar, which Slack falls back to. */
const PICTURE_HOSTS = /^(?:[a-z0-9-]+\.)*(?:slack-edge\.com|slack\.com|gravatar\.com)$/

/** The largest picture passed on. Slack's are far smaller. */
const MAX_BYTES = 1 << 20

/** pictureURL returns url if it is an https address on a host pictures may come from, and otherwise null. */
export function pictureURL(url: unknown): string | null {
	if (typeof url !== 'string' || url.length > 1000) return null
	try {
		const u = new URL(url)
		return u.protocol === 'https:' && !u.username && !u.password && PICTURE_HOSTS.test(u.hostname) ? u.href : null
	} catch {
		return null
	}
}

/**
 * findAvatar returns the address of the Slack picture of slackID, or null for
 * none. It never throws: a sign-in goes on without a picture.
 */
export async function findAvatar(env: Env, slackID: string): Promise<string | null> {
	if (!/^[UW][A-Z0-9]{2,30}$/.test(slackID)) return null
	const timeout = AbortSignal.timeout(3000)
	try {
		if (env.SLACK_TOKEN) {
			const res = await fetch(`https://slack.com/api/users.info?user=${slackID}`, { headers: { Authorization: `Bearer ${env.SLACK_TOKEN}` }, signal: timeout })
			const body = (await res.json().catch(() => ({}))) as { ok?: boolean; user?: { profile?: Record<string, string> } }
			const p = body.ok ? body.user?.profile : undefined
			const found = pictureURL(p?.image_192 ?? p?.image_512 ?? p?.image_72)
			if (found) return found
		}
		if (!env.AVATAR_LOOKUP) return null
		const res = await fetch(`${env.AVATAR_LOOKUP.replace(/\/+$/, '')}/users/${slackID}`, { signal: timeout })
		if (!res.ok) return null
		const body = (await res.json().catch(() => ({}))) as { image?: unknown }
		return pictureURL(body.image)
	} catch (e) {
		console.error(JSON.stringify({ message: 'profile picture lookup failed', error: String(e) }))
		return null
	}
}

/** avatarPath is where a person's picture is served, or null when they have none. The version changes with the picture, so a new one is never hidden by a cached old one. */
export async function avatarPath(user: Pick<User, 'handle' | 'avatar_url'>): Promise<string | null> {
	if (!user.avatar_url || !user.handle) return null
	const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(user.avatar_url)))
	const v = [...digest.slice(0, 4)].map((b) => b.toString(16).padStart(2, '0')).join('')
	return `/api/avatar/${user.handle}?v=${v}`
}

/**
 * serveAvatar answers GET /api/avatar/{handle}: the person's picture, to
 * anyone when their profile is public and they haven't hidden it, and always
 * to themselves.
 * Otherwise it is "not found", the same as for someone with no picture.
 */
export async function serveAvatar(request: Request, env: Env, handle: string): Promise<Response> {
	const none = new Refusal(404, 'No picture.')
	const owner = /^[a-z0-9-]{3,30}$/.test(handle) ? await userByHandle(env, handle) : null
	if (!owner?.avatar_url) throw none
	const open = owner.profile_public && owner.avatar_public && !owner.ban
	if (!open && (await sessionUser(request, env).catch(() => null))?.id !== owner.id) throw none
	const url = pictureURL(owner.avatar_url)
	if (!url) throw none
	let res: Response
	try {
		// Cloudflare keeps a copy a day, so Slack is asked rarely.
		res = await fetch(url, { cf: { cacheTtl: 86400, cacheEverything: true }, signal: AbortSignal.timeout(5000) })
	} catch {
		throw none
	}
	const type = res.headers.get('Content-Type') ?? ''
	if (!res.ok || !/^image\/(png|jpeg|gif|webp)$/.test(type.split(';')[0]!.trim())) throw none
	if (Number(res.headers.get('Content-Length') ?? 0) > MAX_BYTES) throw none
	const body = await res.arrayBuffer()
	if (body.byteLength > MAX_BYTES) throw none
	return new Response(body, {
		headers: {
			'Content-Type': type,
			// The address carries the picture's version. A public copy is kept an hour, so one turned off stops showing soon; a private one only by its owner's browser.
			'Cache-Control': open ? 'public, max-age=3600' : 'private, max-age=86400',
		},
	})
}
