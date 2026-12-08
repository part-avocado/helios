// helios: records Pi Durable activity in helios's local time-tracking journal.
// Pi Durable is a library, so the program that hosts it installs this
// extension itself: `registry.install(Helios)`. It runs `helios hook pi-durable`
// at each prompt, each turn end, and each file edit, with the turn's token
// counts and without the prompt text. Set HELIOS_PATH when helios isn't on the
// host's PATH. See docs/pi-durable.md.
import { spawn } from 'node:child_process'
import { AgentDoc, defineExtension, GenerationTask, hook, ProviderDoc, ToolTask } from '@earendil-works/pi-durable'

const helios = process.env.HELIOS_PATH || 'helios'

// Hand the event to helios, which scores the prompt and keeps only the
// counts. Failures are ignored so the agent is never blocked.
const record = (payload: object) =>
	new Promise<void>((resolve) => {
		try {
			const child = spawn(helios, ['hook', 'pi-durable'], { stdio: ['pipe', 'ignore', 'ignore'], windowsHide: true })
			const timer = setTimeout(resolve, 2000)
			const done = () => (clearTimeout(timer), resolve())
			child.on('error', done) // helios isn't installed, or was moved
			child.on('close', done)
			child.stdin.on('error', () => {})
			child.stdin.end(JSON.stringify(payload))
		} catch {
			resolve()
		}
	})

type Reader = { readonly conversationId: number; snapshot: (...args: any[]) => Promise<any> }

// The conversation's provider session ID is a UUID that stays the same across
// restarts and is new in each fork, where the numeric conversation ID is only
// unique within one storage. The folder is the agent's working directory.
const where = async (api: Reader, context: unknown) => {
	const [provider, agent] = await Promise.all([
		api.snapshot(ProviderDoc, api.conversationId, context).catch(() => undefined),
		api.snapshot(AgentDoc, api.conversationId, context).catch(() => undefined),
	])
	return { session_id: provider?.sessionId ?? `conversation-${api.conversationId}`, cwd: agent?.cwd ?? process.cwd() }
}

// A run's replies, added up until the one that ends the turn.
const usage = new Map<number, { tokens_in: number; tokens_out: number; tokens_cached: number }>()
// Prompts already sent, by conversation and message time, as a request is
// retried. A hook rerun after a crash starts a new process and may send one again.
const prompted = new Set<string>()

const text = (content: unknown) =>
	typeof content === 'string'
		? content
		: Array.isArray(content)
			? content.map((c) => (c?.type === 'text' ? String(c.text ?? '') : '')).join('\n')
			: ''

// Lines a unified patch adds and removes, without its file headers.
const patchLines = (patch: string) => {
	let lines_added = 0
	let lines_removed = 0
	for (const l of patch.split('\n')) {
		if (l.startsWith('+++') || l.startsWith('---') || l.slice(1).trim() === '') continue
		if (l.startsWith('+')) lines_added++
		else if (l.startsWith('-')) lines_removed++
	}
	return { lines_added, lines_removed }
}

export const Helios = defineExtension({
	name: 'helios',
	hooks: [
		hook(GenerationTask, {
			// A run's first request ends with the person's message; later ones end
			// with tool results.
			async beforeRequest(request, api, context) {
				const last = request.messages.at(-1)
				const key = `${api.conversationId}:${last?.timestamp}`
				if (last?.role !== 'user' || prompted.has(key)) return undefined
				prompted.add(key)
				await record({ ...(await where(api, context)), hook_event_name: 'prompt', prompt: text(last.content) })
				return undefined
			},
			// Every reply reports its usage. One that calls no tools ends the turn,
			// whether it answered, failed, or was stopped. pi-ai's input excludes
			// the cache; cache reads and writes count as cached, as for other tools.
			async afterResponse(message, api, context) {
				const sum = usage.get(api.conversationId) ?? { tokens_in: 0, tokens_out: 0, tokens_cached: 0 }
				const u = message.usage
				sum.tokens_in += u?.input ?? 0
				sum.tokens_out += u?.output ?? 0
				sum.tokens_cached += (u?.cacheRead ?? 0) + (u?.cacheWrite ?? 0)
				usage.set(api.conversationId, sum)
				if (message.stopReason === 'toolUse') return
				usage.delete(api.conversationId)
				await record({ ...(await where(api, context)), hook_event_name: 'turn_end', ...sum })
			},
		}),
		hook(ToolTask, {
			// Lines the agent changed, from the built-in edit and write tools.
			async afterTool(call, result, api, context) {
				if (result.isError) return undefined
				const details = result.details as { patch?: unknown } | undefined
				let lines = { lines_added: 0, lines_removed: 0 }
				if (call.name === 'edit' && typeof details?.patch === 'string') lines = patchLines(details.patch)
				else if (call.name === 'write' && typeof call.arguments?.content === 'string')
					lines.lines_added = call.arguments.content.split('\n').filter((l: string) => l.trim() !== '').length
				if (lines.lines_added + lines.lines_removed > 0) await record({ ...(await where(api, context)), hook_event_name: 'edit', ...lines })
				return undefined
			},
		}),
	],
})
