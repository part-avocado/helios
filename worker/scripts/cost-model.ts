// The hosting cost model: what the site costs a month on Cloudflare, as it
// runs now (wrangler.jsonc): the Rails app in one basic container, behind
// the Worker and its Site Durable Object, keeping its data in D1 and R2.
//
//   node scripts/usage.ts               # measure, which writes scripts/usage.json
//   node scripts/cost-model.ts          # the bill at years one and three
//   node scripts/cost-model.ts --json   # every input and result, each input marked by where it came from
//
// Every input is one of: given (the load to plan for), measured (read from
// scripts/usage.json, made by scripts/usage.ts on a local site), price
// (Cloudflare's, dated PRICES.date), or estimate (a judgment no run here can
// measure, each with its reason). The results are estimates built from them.
import { readFileSync } from 'node:fs'

export type Basis = 'given' | 'measured' | 'price' | 'estimate'
export type Pace = 'typical' | 'heavy'

/** The load to plan for (HEL-11). */
export const GIVEN = {
	people: 15_488,
	hoursPerMonth: 109_759,
	budget: 500, // dollars a month
	months: [12, 36], // years one and three
}

/** Cloudflare's prices, read from developers.cloudflare.com on the date below. */
export const PRICES = {
	date: '2026-12-23',
	sources: [
		'https://developers.cloudflare.com/containers/pricing/',
		'https://developers.cloudflare.com/workers/platform/pricing/',
		'https://developers.cloudflare.com/durable-objects/platform/pricing/',
		'https://developers.cloudflare.com/d1/platform/pricing/',
		'https://developers.cloudflare.com/d1/platform/limits/',
		'https://developers.cloudflare.com/r2/pricing/',
		'https://developers.cloudflare.com/observability/pricing/',
	],
	workersPaid: 5,
	workerRequestsIncluded: 10e6, workerPerMillionRequests: 0.3,
	workerCpuMsIncluded: 30e6, workerPerMillionCpuMs: 0.02,
	// The basic instance: a quarter of a vCPU, 1 GiB, 4 GB of disk. Memory and disk are billed while it runs, CPU only while it works.
	containerVcpu: 0.25, containerMemoryGiB: 1, containerDiskGB: 4,
	containerMemoryGiBSecondsIncluded: 25 * 3600, containerPerGiBSecond: 0.0000025,
	containerVcpuSecondsIncluded: 375 * 60, containerPerVcpuSecond: 0.00002,
	containerDiskGBSecondsIncluded: 200 * 3600, containerPerDiskGBSecond: 0.00000007,
	doRequestsIncluded: 1e6, doPerMillionRequests: 0.15,
	doGBSecondsIncluded: 400_000, doPerMillionGBSeconds: 12.5, doMemoryGB: 0.128,
	d1RowsReadIncluded: 25e9, d1PerMillionRowsRead: 0.001,
	d1RowsWrittenIncluded: 50e6, d1PerMillionRowsWritten: 1,
	d1StorageIncludedGB: 5, d1PerGBMonth: 0.75, d1LimitGB: 10,
	r2ClassAIncluded: 1e6, r2PerMillionClassA: 4.5,
	r2ClassBIncluded: 10e6, r2PerMillionClassB: 0.36,
	// $0.015 for this account until 2027-03-15, then this: years one and three are both after it.
	r2StorageIncludedGB: 10, r2PerGBMonth: 0.0185,
	logsIngestIncludedGB: 50, logsPerGBIngested: 0.25, logsStorageIncludedGBMonths: 10, logsPerGBMonth: 0.1, logsRetentionDays: 7,
}

/** Judgments no local run can measure, each with its reason, by pace where they differ. */
export const ESTIMATES = {
	hoursPerActiveDay: { typical: 2.5, heavy: 4, why: 'logged hours a person logs on a day they log any; sets how many day rows and day files a month makes' },
	dashboardVisitsPerHour: { typical: 1, heavy: 3, why: 'dashboard visits per logged hour' },
	hoursPerSubmission: { typical: 10, heavy: 5, why: 'logged hours per submission; each submission is reviewed once' },
	reviewerListsPerMonth: { typical: 300, heavy: 3000, why: "reviewers' list of everyone, opened per month; its rows read grow with the site" },
	accountLogRowsPerPersonMonth: { typical: 2, heavy: 10, why: 'forced syncs and report syncs each add a row; D1 keeps at most LOG_KEPT + ARCHIVE (400) per person' },
	accountLogRowBytes: { typical: 600, heavy: 600, why: 'one account_log row with its indexes' },
	workingCopyDays: { typical: 3, heavy: 3, why: 'days of records the hub keeps in D1 before they are sealed (SEAL plus the day itself)' },
	workerCpuMsPerRequest: { typical: 3, heavy: 3, why: 'the Worker only passes requests on; Workers CPU is not measurable locally' },
	bridgeCallsBilled: { typical: 1, heavy: 1, why: "1 counts each of the app's calls to D1 and R2 through the bridge as a Worker request and a Durable Object request, the most they could cost" },
	logBytesPerInvocation: { typical: 1500, heavy: 1500, why: 'invocation log, timing line, and trace spans per Worker invocation (observability with head_sampling_rate 1)' },
	cpuPerLocalCpu: { typical: 1, heavy: 1.5, why: "a vCPU-second of the container per CPU-second measured on this computer; Cloudflare's vCPU may be slower" },
	peakToAverage: { typical: 4, heavy: 6, why: 'busiest hour against the average hour, for whether one basic instance keeps up' },
	containerAwakeShare: { typical: 1, heavy: 1, why: 'share of the month the container runs; it sleeps only after 24 hours without a request' },
} satisfies { [k: string]: { typical: number; heavy: number; why: string } }

type Counts = { d1Batches: number; d1Statements: number; d1RowsRead: number; d1RowsWritten: number; r2ClassA: number; r2ClassB: number; r2Deletes: number; r2BytesPut: number; r2BytesGot: number; requests: number; cpuSeconds: number }

/** Measured is scripts/usage.json, as scripts/usage.ts writes it. */
export type Measured = {
	measuredAt: string
	command: string
	scenarios: { [P in Pace]: { promptsPerHour: number; perLoggedHour: Counts; perDashboardVisit: Counts; perSubmission: Counts; perReviewedSubmission: Counts; r2DayFileBytesPerLoggedHour: number; workingCopyBytesPerLoggedHour: number } }
	reviewPeopleList: Counts & { rowsReadPerScannedRow: number }
	storage: { tables: { [t: string]: { rows: number; bytes: number } }; promptDaysBytesPerPersonDay: number; accounts: number; r2SubmissionBytesEach: number }
	container: { peakRssMB: number }
}

export const readMeasured = (path = new URL('usage.json', import.meta.url)) => JSON.parse(readFileSync(path, 'utf8')) as Measured

const SECONDS_A_MONTH = 30 * 86_400
const over = (used: number, included: number) => Math.max(0, used - included)
const GB = 1e9

/** bill is the month's bill, after month months at the given load, at one pace. */
export function bill(measured: Measured, pace: Pace, month: number, given = GIVEN, prices = PRICES) {
	const p = prices
	const e = Object.fromEntries(Object.entries(ESTIMATES).map(([k, v]) => [k, v[pace]])) as { [K in keyof typeof ESTIMATES]: number }
	const s = measured.scenarios[pace]
	const hours = given.hoursPerMonth
	const visits = hours * e.dashboardVisitsPerHour
	const submissions = hours / e.hoursPerSubmission
	const personDays = hours / e.hoursPerActiveDay

	// What a month asks of the site, from what each unit of work was measured to cost.
	const units: [Counts, number][] = [[s.perLoggedHour, hours], [s.perDashboardVisit, visits], [s.perSubmission, submissions], [s.perReviewedSubmission, submissions]]
	const sum = (k: keyof Counts) => units.reduce((n, [c, times]) => n + c[k] * times, 0)

	// The reviewers' list reads the scanned tables whole: people, computers, and day rows so far.
	const fixed = (t: string) => (measured.storage.tables[t]?.bytes ?? 0) / measured.storage.accounts
	const dayRowsSoFar = personDays * month * 2 // a row for the person and one for the computer
	const listRows = (given.people * 2 + dayRowsSoFar) * measured.reviewPeopleList.rowsReadPerScannedRow
	const d1RowsRead = sum('d1RowsRead') + e.reviewerListsPerMonth * listRows
	const d1RowsWritten = sum('d1RowsWritten') + given.people * e.accountLogRowsPerPersonMonth

	// D1 keeps each person's account and computers, two rows per active day, its log, and the records of the days not yet sealed.
	const accountBytes = given.people * ['users', 'computers', 'sync_keys', 'hub_meta', 'project_git'].reduce((n, t) => n + fixed(t), 0)
	const dayBytes = personDays * month * measured.storage.promptDaysBytesPerPersonDay
	const logBytes = given.people * Math.min(400, e.accountLogRowsPerPersonMonth * month) * e.accountLogRowBytes
	const heldHours = (hours / 30) * e.workingCopyDays
	const workingBytes = heldHours * s.workingCopyBytesPerLoggedHour
	const submittedBytes = submissions * month * ((measured.storage.tables.submitted_hours?.bytes ?? 0) / Math.max(1, measured.storage.tables.submitted_hours?.rows ?? 1))
	const d1GB = (accountBytes + dayBytes + logBytes + workingBytes + submittedBytes) / GB
	const d1 = (over(d1RowsRead, p.d1RowsReadIncluded) / 1e6) * p.d1PerMillionRowsRead + (over(d1RowsWritten, p.d1RowsWrittenIncluded) / 1e6) * p.d1PerMillionRowsWritten + over(d1GB, p.d1StorageIncludedGB) * p.d1PerGBMonth

	// R2 keeps every day's records, and a copy of each submission's.
	const r2GB = (hours * month * s.r2DayFileBytesPerLoggedHour + submissions * month * measured.storage.r2SubmissionBytesEach) / GB
	const r2ClassA = sum('r2ClassA'), r2ClassB = sum('r2ClassB')
	const r2 = (over(r2ClassA, p.r2ClassAIncluded) / 1e6) * p.r2PerMillionClassA + (over(r2ClassB, p.r2ClassBIncluded) / 1e6) * p.r2PerMillionClassB + over(r2GB, p.r2StorageIncludedGB) * p.r2PerGBMonth

	// Every request reaches the Worker and the Site Durable Object; the cron ticks each minute and hour.
	const ticks = SECONDS_A_MONTH / 60 + SECONDS_A_MONTH / 3600
	const bridgeCalls = (sum('d1Batches') + r2ClassA + r2ClassB + sum('r2Deletes')) * e.bridgeCallsBilled
	const workerRequests = sum('requests') + e.reviewerListsPerMonth + ticks + bridgeCalls
	const workers = p.workersPaid + (over(workerRequests, p.workerRequestsIncluded) / 1e6) * p.workerPerMillionRequests + (over(workerRequests * e.workerCpuMsPerRequest, p.workerCpuMsIncluded) / 1e6) * p.workerPerMillionCpuMs
	const doRequests = workerRequests
	const awake = SECONDS_A_MONTH * e.containerAwakeShare
	const doGBSeconds = awake * p.doMemoryGB
	const dos = (over(doRequests, p.doRequestsIncluded) / 1e6) * p.doPerMillionRequests + (over(doGBSeconds, p.doGBSecondsIncluded) / 1e6) * p.doPerMillionGBSeconds

	// The container: memory and disk while it runs, CPU while it works.
	const vcpuSeconds = (sum('cpuSeconds') + e.reviewerListsPerMonth * measured.reviewPeopleList.cpuSeconds) * e.cpuPerLocalCpu
	const container = over(awake * p.containerMemoryGiB, p.containerMemoryGiBSecondsIncluded) * p.containerPerGiBSecond
		+ over(awake * p.containerDiskGB, p.containerDiskGBSecondsIncluded) * p.containerPerDiskGBSecond
		+ over(vcpuSeconds, p.containerVcpuSecondsIncluded) * p.containerPerVcpuSecond
	// One instance (max_instances 1) of a quarter vCPU: the share of it the average and the busiest hour need.
	const capacity = p.containerVcpu * awake
	const cpuShare = vcpuSeconds / capacity
	const peakCpuShare = cpuShare * e.peakToAverage

	const logsGB = (workerRequests * e.logBytesPerInvocation) / GB
	const logs = over(logsGB, p.logsIngestIncludedGB) * p.logsPerGBIngested + over((logsGB * p.logsRetentionDays) / 30, p.logsStorageIncludedGBMonths) * p.logsPerGBMonth

	const total = workers + dos + container + d1 + r2 + logs
	return {
		pace, month,
		dollars: { workers, durableObjects: dos, container, d1, r2, logs, total },
		headroom: given.budget - total,
		usage: { workerRequests, doRequests, vcpuSeconds, cpuShare, peakCpuShare, d1RowsRead, d1RowsWritten, d1GB, r2ClassA, r2ClassB, r2GB, logsGB },
	}
}

/** d1Full is the first month D1 holds more than share of its size limit, at one pace. */
export function d1Full(measured: Measured, pace: Pace, share = 1, prices = PRICES): number | null {
	for (let m = 1; m <= 240; m++) if (bill(measured, pace, m).usage.d1GB > prices.d1LimitGB * share) return m
	return null
}

/**
 * atLimits is what one account costs a month if it uploads as often as the
 * limits in wrangler.jsonc allow, every second of the month after its burst,
 * each upload costing what a heavy hour's uploads were measured to cost.
 */
export function atLimits(measured: Measured, prices = PRICES) {
	const h = measured.scenarios.heavy.perLoggedHour
	const uploads = SECONDS_A_MONTH // UPLOAD_BURST refills one a second
	const each = (k: keyof Counts) => (h[k] / h.requests) * uploads
	const bridgeCalls = (each('d1Batches') + each('r2ClassA') + each('r2ClassB')) * ESTIMATES.bridgeCallsBilled.heavy
	const requests = uploads + bridgeCalls
	const dollars = (each('d1RowsWritten') / 1e6) * prices.d1PerMillionRowsWritten
		+ (each('d1RowsRead') / 1e6) * prices.d1PerMillionRowsRead
		+ (requests / 1e6) * (prices.workerPerMillionRequests + prices.doPerMillionRequests + ESTIMATES.workerCpuMsPerRequest.heavy * prices.workerPerMillionCpuMs)
		+ (each('r2ClassA') / 1e6) * prices.r2PerMillionClassA + (each('r2ClassB') / 1e6) * prices.r2PerMillionClassB
		+ each('cpuSeconds') * ESTIMATES.cpuPerLocalCpu.heavy * prices.containerPerVcpuSecond
	return { uploads, d1RowsWritten: each('d1RowsWritten'), vcpuSeconds: each('cpuSeconds') * ESTIMATES.cpuPerLocalCpu.heavy, dollars }
}

/** report is every input, marked by where it came from, and the bill at each pace and month. */
export function report(measured: Measured) {
	const paces: Pace[] = ['typical', 'heavy']
	return {
		inputs: {
			given: { basis: 'given' as Basis, ...GIVEN },
			prices: { basis: 'price' as Basis, ...PRICES },
			measured: { basis: 'measured' as Basis, ...measured },
			estimates: Object.fromEntries(Object.entries(ESTIMATES).map(([k, v]) => [k, { basis: 'estimate' as Basis, ...v }])),
		},
		bills: paces.flatMap((pace) => GIVEN.months.map((m) => bill(measured, pace, m))),
		oneAccountAtLimits: atLimits(measured),
		d1: Object.fromEntries(paces.map((pace) => [pace, { limitGB: PRICES.d1LimitGB, archiveByMonth: d1Full(measured, pace, 0.8), fullAtMonth: d1Full(measured, pace) }])),
	}
}

if (import.meta.main) {
	const r = report(readMeasured())
	if (process.argv.includes('--json')) {
		console.log(JSON.stringify(r, null, 2))
	} else {
		const $ = (n: number) => `$${n.toFixed(2)}`
		console.log(`Prices checked ${PRICES.date}. Local sample: ${r.inputs.measured.measuredAt} (${r.inputs.measured.command}). Monthly budget: $${GIVEN.budget} for ${GIVEN.people.toLocaleString('en-US')} people logging ${GIVEN.hoursPerMonth.toLocaleString('en-US')} hours.\n`)
		console.log('Pace     After  Workers  DOs     Container D1       R2      Logs    Total    Headroom  CPU peak  D1 size   R2 size')
		for (const b of r.bills) {
			const d = b.dollars
			console.log([b.pace.padEnd(8), `${b.month / 12}y`.padEnd(6), $(d.workers).padEnd(8), $(d.durableObjects).padEnd(7), $(d.container).padEnd(9), $(d.d1).padEnd(8), $(d.r2).padEnd(7), $(d.logs).padEnd(7), $(d.total).padEnd(8), $(b.headroom).padEnd(9), `${(b.usage.peakCpuShare * 100).toFixed(0)}%`.padEnd(9), `${b.usage.d1GB.toFixed(2)} GB`.padEnd(9), `${b.usage.r2GB.toFixed(1)} GB`].join(' '))
		}
		const when = (m: number | null) => (m === null ? 'not within 20 years' : `in month ${m}`)
		for (const [pace, d] of Object.entries(r.d1)) console.log(`${pace}: D1 reaches 80% of ${d.limitGB} GB ${when(d.archiveByMonth)}, and ${d.limitGB} GB ${when(d.fullAtMonth)}.`)
		const a = r.oneAccountAtLimits
		console.log(`One account uploading at its limit all month: ${(a.uploads / 1e6).toFixed(1)}M uploads, ${(a.d1RowsWritten / 1e6).toFixed(1)}M D1 rows written, ${(a.vcpuSeconds / 3600).toFixed(0)} vCPU-hours, about ${$(a.dollars)}.`)
		console.log('Peak CPU above 100% exceeds one basic container. Estimates exclude resizing. Run node scripts/cost-model.ts --json for measurements, prices and assumptions.')
	}
}
