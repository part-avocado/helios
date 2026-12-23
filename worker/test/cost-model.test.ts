// The hosting cost model (scripts/cost-model.ts), on made-up measurements whose bill is worked out by hand here.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { bill, d1Full, ESTIMATES, GIVEN, type Measured, readMeasured, report } from '../scripts/cost-model.ts'

const none = { d1Batches: 0, d1Statements: 0, d1RowsRead: 0, d1RowsWritten: 0, r2ClassA: 0, r2ClassB: 0, r2Deletes: 0, r2BytesPut: 0, r2BytesGot: 0, requests: 0, cpuSeconds: 0 }
const scenario = { promptsPerHour: 20, perLoggedHour: none, perDashboardVisit: none, perSubmission: none, perReviewedSubmission: none, r2DayFileBytesPerLoggedHour: 0, workingCopyBytesPerLoggedHour: 0 }

/** measured is a run that cost nothing, but for what each test sets. */
function measured(change: (m: Measured) => void = () => {}): Measured {
	const m: Measured = {
		measuredAt: '2026-12-23',
		command: 'test',
		scenarios: { typical: structuredClone(scenario), heavy: structuredClone(scenario) },
		reviewPeopleList: { ...none, rowsReadPerScannedRow: 0 },
		storage: { tables: {}, promptDaysBytesPerPersonDay: 0, accounts: 1, r2SubmissionBytesEach: 0 },
		container: { peakRssMB: 100 },
	}
	change(m)
	return m
}

test('the container is billed for memory and disk all month, and CPU only as it works', () => {
	// A 30-day month is 2,592,000 seconds. 1 GiB less 25 GiB-hours, at $0.0000025;
	// 4 GB less 200 GB-hours, at $0.00000007.
	const idle = 2_502_000 * 0.0000025 + 9_648_000 * 0.00000007
	assert.ok(Math.abs(bill(measured(), 'typical', 12).dollars.container - idle) < 1e-6)
	// 1 CPU-second an hour is 109,759 vCPU-seconds, less 375 vCPU-minutes, at $0.00002.
	const busy = bill(measured((m) => (m.scenarios.typical.perLoggedHour = { ...none, cpuSeconds: 1 })), 'typical', 12)
	assert.ok(Math.abs(busy.dollars.container - idle - 87_259 * 0.00002) < 1e-6)
	// A quarter vCPU all month is 648,000 vCPU-seconds; the busiest hour is peakToAverage times the average.
	assert.ok(Math.abs(busy.usage.cpuShare - 109_759 / 648_000) < 1e-9)
	assert.ok(Math.abs(busy.usage.peakCpuShare - (109_759 / 648_000) * ESTIMATES.peakToAverage.typical) < 1e-9)
})

test('D1 rows written past 50 million cost $1 a million, and headroom is what is left of the budget', () => {
	const b = bill(measured((m) => (m.scenarios.heavy.perLoggedHour = { ...none, d1RowsWritten: 1000 })), 'heavy', 36)
	// 1,000 rows an hour, and the account log's rows for each person.
	const rows = 109_759_000 + GIVEN.people * ESTIMATES.accountLogRowsPerPersonMonth.heavy
	assert.equal(b.usage.d1RowsWritten, rows)
	assert.ok(Math.abs(b.dollars.d1 - (rows - 50e6) / 1e6) < 1e-9)
	assert.ok(Math.abs(b.headroom - (GIVEN.budget - b.dollars.total)) < 1e-9)
	const short = bill(measured((m) => (m.scenarios.heavy.perLoggedHour = { ...none, d1RowsWritten: 10_000 })), 'heavy', 36)
	assert.ok(short.headroom < 0, `about $1,000 of writes is past the budget: ${short.headroom}`)
})

test('storage builds up month by month, and D1 is full in the first month past its limit', () => {
	// 10 KB a day row: day rows grow by about 0.44 GB a month at the typical pace.
	const m = measured((x) => (x.storage.promptDaysBytesPerPersonDay = 10_000))
	assert.ok(bill(m, 'typical', 36).usage.d1GB > bill(m, 'typical', 12).usage.d1GB * 2.5)
	const full = d1Full(m, 'typical')!
	const soon = d1Full(m, 'typical', 0.8)!
	assert.ok(soon < full)
	assert.ok(bill(m, 'typical', full).usage.d1GB > 10 && bill(m, 'typical', full - 1).usage.d1GB <= 10)
	assert.ok(bill(m, 'typical', soon).usage.d1GB > 8 && bill(m, 'typical', soon - 1).usage.d1GB <= 8)
	assert.equal(d1Full(measured(), 'typical'), null)
})

test('the measured usage in scripts/usage.json gives a bill at both paces, years one and three, with every input marked', () => {
	const r = report(readMeasured())
	assert.deepEqual(r.bills.map((b) => [b.pace, b.month]), [['typical', 12], ['typical', 36], ['heavy', 12], ['heavy', 36]])
	for (const b of r.bills) for (const [k, v] of Object.entries(b.dollars)) assert.ok(Number.isFinite(v) && v >= 0, `${b.pace} ${b.month} ${k}: ${v}`)
	assert.deepEqual([r.inputs.given.basis, r.inputs.prices.basis, r.inputs.measured.basis], ['given', 'price', 'measured'])
	assert.ok(Object.values(r.inputs.estimates).every((e) => e.basis === 'estimate' && e.why))
	// Heavy use costs at least as much as typical use.
	assert.ok(r.bills[2]!.dollars.total >= r.bills[0]!.dollars.total)
})
