// The site's crediting rules, which live in the Rails app
// (server/app/models/timeline.rb), for the scripts and tests here. Each call
// runs one rule in Ruby through scripts/timeline.rb, so they check the rules
// the site runs.
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const RUNNER = fileURLToPath(new URL('./timeline.rb', import.meta.url))

function rule<T>(fn: string, ...args: unknown[]): T {
	const run = spawnSync('ruby', [RUNNER], { input: JSON.stringify({ fn, args }), encoding: 'utf8' })
	if (run.status !== 0) throw new Error(`timeline.rb ${fn}: ${run.stderr || run.error}`)
	return JSON.parse(run.stdout) as T
}

/** A prompt record, as the hub keeps it. */
export interface Rec {
	t: number
	arrived: number
	tool: string
	session: string
	project: string
	human: boolean
	judged?: number
	real?: number
	sim?: string
	low?: boolean
	in?: number
	out?: number
	cached?: number
	added?: number
	removed?: number
	sha?: string
	event?: string
	clamped?: boolean
	skew?: number
}

export interface Stretch {
	start: number
	end: number
	witnessed: boolean
}

export interface Totals {
	witnessed: number
	unwitnessed: number
	prompts: number
	tokens_in: number
	tokens_out: number
	tokens_cached: number
	lines_added: number
	lines_removed: number
	projects: Record<string, { witnessed: number; unwitnessed: number; prompts: number }>
	uncapped?: number
}

export interface Clock {
	pin: number
	cand?: number
	since?: number
}

export interface OffsetPin {
	pin: number
	seen?: number
	cand?: number
	since?: number
}

export interface Flag {
	kind: string
	text: string
}

export const { RULES, DAY_CAP } = rule<{ RULES: number; DAY_CAP: number }>('constants')

export const credit = (recs: Rec[]) => rule<Stretch[]>('credit', recs)
export const union = (stretches: Stretch[]) => rule<{ witnessed: number; unwitnessed: number }>('union', stretches)
export const flags = (all: Rec[], dayTotals: { day: string; witnessed_seconds: number; uncapped_seconds?: number | null }[]) => rule<Flag[]>('flags', all, dayTotals)
export const totals = (recs: Rec[], from: number, to: number) => rule<Totals>('totals', recs, from, to)
export const blocks = (recs: Rec[], from: number, to: number) => rule<{ project: string; start: number; end: number; engaged: number }[]>('blocks', recs, from, to)
export const nextClock = (clock: Clock | null, reading: number | null, now: number) => rule<Clock | null>('next_clock', clock, reading, now)
export const nextOffset = (was: OffsetPin | null, offset: number, now: number) => rule<OffsetPin>('next_offset', was, offset, now)
export const splitProjects = (byProject: Map<string, Stretch[]>) =>
	new Map(Object.entries(rule<Record<string, { witnessed: number; unwitnessed: number }>>('split_projects', Object.fromEntries(byProject))))

/** capDay holds a day to DAY_CAP, changing t as the site's does, and returns it. */
export function capDay(t: Totals, span: number): Totals {
	const capped = rule<Totals>('cap_day', t, span)
	for (const [name, p] of Object.entries(capped.projects)) Object.assign(t.projects[name]!, p)
	return Object.assign(t, { ...capped, projects: t.projects })
}
