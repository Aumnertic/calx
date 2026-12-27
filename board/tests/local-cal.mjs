// Optional contract check against an isolated calx binary. Never opens the user's default profile.
import { execFileSync, spawn } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { createServer } from 'node:net'
import { once } from 'node:events'
import { setTimeout as wait } from 'node:timers/promises'
import assert from 'node:assert/strict'
import { readSnapshot, restoreBoard } from '../src/io.ts'
import { neighbors } from '../src/model.ts'

const bin = process.env.CAL_TEST_BIN || '../target/debug/calx'
const temp = mkdtempSync('/tmp/board-cal-')
const env = { PATH: process.env.PATH, HOME: temp, AUMN_CAL_LOCAL_DEV: '1' }
const flags = ['--profile', 'test', '--profiles-dir', temp]
const run = (...args) => execFileSync(bin, [...flags, ...args], { env, encoding: 'utf8' })
let child
try {
  const probe = createServer().listen(0, '127.0.0.1')
  await once(probe, 'listening')
  const address = '127.0.0.1:' + probe.address().port
  await new Promise((r) => probe.close(r))
  run('init', '--listen', address)
  child = spawn(bin, [...flags, 'serve'], { env, stdio: 'ignore' })
  for (let i = 0; i < 80; i++) {
    if (child.exitCode !== null) throw Error('Temporary calx server exited')
    if (
      await fetch('http://' + address + '/healthz')
        .then((r) => r.ok)
        .catch(() => false)
    )
      break
    await wait(50)
  }
  const goal = JSON.parse(run('add-goal', '--title', 'Local test goal', '--json'))
  const track = JSON.parse(
    run('add-tracking', '--title', 'Local test track', '--goal-id', goal.id, '--state', 'one', '--json'),
  )
  run('track-update', track.id, '--state', 'two', '--json')
  run('add-todo', '--title', 'Local task', '--tracked-item-id', track.id, '--json')
  run(
    'add-event',
    '--title',
    'Local event',
    '--start',
    '2026-12-26 13:30',
    '--end',
    '2026-12-26 14:30',
    '--json',
  )
  const resp = await fetch('http://' + address + '/v1/sync?updated_since_ms=0')
  assert.equal(resp.status, 200)
  const board = restoreBoard(readSnapshot(await resp.json()))
  const kinds = [...new Set(board.entries.map((e) => e.kind))].sort()
  assert.deepEqual(kinds, ['activity', 'event', 'goal', 'todo', 'track'])
  const linked = neighbors(board, 'track/' + track.id).map((n) => n.other.kind)
  assert.ok(['activity', 'todo', 'goal'].every((k) => linked.includes(k)))
  console.log('Temporary calx → /v1/sync → Board OK', kinds, board.links.length, 'links')
} finally {
  if (child && child.exitCode === null) {
    const done = once(child, 'exit')
    child.kill('SIGTERM')
    await done
  }
  rmSync(temp, { recursive: true, force: true })
}
