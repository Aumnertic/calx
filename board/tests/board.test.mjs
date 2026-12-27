import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  addDays,
  attention,
  canLink,
  neighbors,
  period,
  progressIndex,
  removeEntry,
  saveEntry,
  shift,
} from '../src/model.ts'
import { restoreBoard, readSnapshot } from '../src/io.ts'
import { sample } from '../src/sample.ts'

const today = '2026-12-26'
test('periods follow calendar days and ISO week across years', () => {
  assert.equal(period(today, 'week').week, 'W52')
  assert.equal(period('2027-01-01', 'week').week, 'W53')
  assert.equal(period('2027-01-01', 'week').key, 'week/2026-12-28')
  assert.equal(period('2027-01-04', 'week').week, 'W01')
  assert.equal(period('2028-02-20', 'month').end, '2028-02-29')
  assert.equal(shift('2026-12-31', 'month', 1), '2027-01-01')
  assert.equal(addDays('2028-02-28', 2), '2028-03-01')
})
test('review changes attention without posting any activity or moving a deadline', () => {
  const b = sample(today)
  const order = (d) => attention(b, d).map((x) => x.item.id)
  const os = b.entries.find((e) => e.id === 'os')
  assert.ok(order(today).includes('os'))
  os.reviewedAt = today
  assert.ok(!order(today).includes('os'))
  assert.ok(order(addDays(today, 7)).includes('os'))
  assert.equal(progressIndex(b).get('os').id, 'resume')
  os.review = '2027-01-31'
  assert.ok(!order(addDays(today, 10)).includes('os'))
  os.due = today
  assert.equal(order(today)[0], 'os')
  os.status = 'paused'
  assert.ok(!order(today).includes('os'))
})
test('a single activity advances multiple tracks, a proposal cannot advance one', () => {
  const b = sample(today)
  const entry = { id: 'shared', kind: 'activity', title: 'demo', note: '', at: today + 'T20:00' }
  const n = saveEntry(
    b,
    entry,
    ['mini', 'rust', 'os'].map((to) => ({ from: 'shared', to, rel: 'progress', proposed: to === 'os' })),
  )
  assert.equal(n.entries.length, b.entries.length + 1)
  assert.equal(neighbors(n, 'shared').length, 2)
  assert.equal(neighbors(n, 'shared', true).length, 3)
  const index = progressIndex(n)
  assert.equal(index.get('mini').id, index.get('rust').id)
  assert.notEqual(index.get('os').id, 'shared')
  assert.deepEqual(removeEntry(n, 'shared'), b)
})
test('dependencies and hierarchy are acyclic but ideas can inspire each other', () => {
  for (const rel of ['part', 'requires', 'inspired']) {
    const links = [
      { from: 'a', to: 'b', rel },
      { from: 'b', to: 'c', rel },
    ]
    assert.equal(canLink(links, { from: 'c', to: 'a', rel }), rel === 'inspired')
    assert.equal(canLink(links, links[0]), false)
  }
  assert.equal(
    canLink([{ from: 'a', to: 'b', rel: 'related' }], { from: 'b', to: 'a', rel: 'related' }),
    false,
  )
})
test('restore valid board data, reject malformed records and missing targets', () => {
  const b = sample(today)
  assert.deepEqual(restoreBoard(JSON.parse(JSON.stringify(b))), b)
  assert.throws(() => restoreBoard({ ...b, entries: [] }))
  assert.throws(() => restoreBoard({ ...b, entries: [{ ...b.entries[0], kind: 'toString' }] }))
  assert.throws(() => readSnapshot({}))
})
test('calx snapshot keeps confirmed records separate from proposals and skips cancelled items', () => {
  const row = { created_at_ms: 1, title: 'sample', id: 's' }
  const out = readSnapshot({
    todos: [{ ...row, status: 'tentative' }],
    goals: [],
    tracked_items: [row],
    tracked_updates: [{ ...row, item_id: 's', effective_at_ms: 12 }],
    events: [
      { ...row, status: 'confirmed', all_day: true, start_date: '2026-12-01' },
      { ...row, id: 'c', status: 'cancelled' },
    ],
  })
  assert.equal(restoreBoard(out).entries.length, 3)
  assert.equal(out.entries.at(-1).at, '2026-12-01')
  assert.equal(out.links[0].to, 'track/s')
})
