import { colors, dayOf, emptyBoard, kinds, relations, stamp, tones } from './model.ts'
import type { Board, Entry, Link, Kind } from './model.ts'

// The board uses one-way file exchange. Imported calx snapshots are isolated from personal edits.
type Row = Record<string, unknown>
const isRow = (v: unknown): v is Row => typeof v === 'object' && v !== null && !Array.isArray(v)
const str = (v: unknown) => (typeof v === 'string' ? v : '')
function date(v: unknown) {
  if (typeof v !== 'number' || !Number.isFinite(+new Date(v))) throw new Error('记录缺少时间')
  return stamp(new Date(v))
}
export function readSnapshot(data: unknown) {
  if (!isRow(data)) throw new Error('需要 calx 的同步快照')
  const snapshot = data
  const board = emptyBoard()
  const edges: Link[] = []
  const seen = new Set<string>()
  function rows(field: string): Row[] {
    const rows = snapshot[field]
    if (!Array.isArray(rows) || !rows.every(isRow)) throw new Error('快照缺少 ' + field)
    return rows
  }
  function add(kind: Kind, r: Row, note: string, extra: Partial<Entry> = {}) {
    const id = kind + '/' + str(r.id)
    if (!str(r.id) || !str(r.title) || seen.has(id)) throw new Error('快照有缺失或重复的记录')
    seen.add(id)
    const status =
      r.status === 'paused' ? 'paused' : ['completed', 'done'].includes(str(r.status)) ? 'done' : undefined
    board.entries.push({
      id,
      kind,
      title: str(r.title),
      note,
      at: date(r.created_at_ms),
      status,
      source: str(r.source_kind) || str(r.source) || 'Cal',
      ref: str(r.source_ref),
      tone: colors[kind],
      ...extra,
    })
    const connect = (rel: Link['rel'], target: Kind, to: unknown) => {
      if (str(to)) edges.push({ rel, from: id, to: target + '/' + str(to), by: 'calx' })
    }
    connect('progress', 'track', r.item_id)
    connect('part', 'track', r.tracked_item_id)
    connect('progress', 'goal', r.goal_id)
    connect('related', 'todo', r.todo_id)
    connect('related', 'event', r.event_id || r.scheduled_event_id)
  }
  for (const r of rows('tracked_items'))
    if (r.status !== 'cancelled') add('track', r, [r.background, r.current_state].filter(Boolean).join('\n'))
  for (const r of rows('tracked_updates'))
    add('activity', r, str(r.description) || str(r.current_state), { at: date(r.effective_at_ms) })
  for (const r of rows('goals'))
    if (r.status !== 'archived') add('goal', r, str(r.summary), { due: str(r.target_date) })
  for (const r of rows('todos'))
    if (r.status === 'todo' || r.status === 'done')
      add('todo', r, str(r.notes), {
        due: str(r.due_date) || (r.due_at_ms ? dayOf(date(r.due_at_ms)) : ''),
      })
  for (const r of rows('events'))
    if (r.status === 'confirmed')
      add('event', r, [r.location, r.description].filter(Boolean).join('\n'), {
        at: r.all_day ? str(r.start_date) || dayOf(date(r.start_at_ms)) : date(r.start_at_ms),
        next: r.rrule ? '重复日程，仅展示快照中的原始日期' : '',
      })
  board.links = edges.filter((l) => seen.has(l.to))
  return board
}

export function restoreBoard(raw: unknown): Board {
  if (
    !isRow(raw) ||
    !Array.isArray(raw.entries) ||
    !Array.isArray(raw.links) ||
    !Array.isArray(raw.pins) ||
    !isRow(raw.periods)
  )
    throw new Error('这不是看板备份')
  const ids = new Set<string>()
  const validDate = (s: unknown) =>
    typeof s === 'string' && /^\d{4}-\d{2}-\d{2}(T\d{2}:\d{2})?$/.test(s) && Number.isFinite(Date.parse(s))
  for (const e of raw.entries) {
    if (
      !isRow(e) ||
      !str(e.id) ||
      ids.has(str(e.id)) ||
      !str(e.title) ||
      !Object.hasOwn(kinds, str(e.kind)) ||
      !validDate(e.at) ||
      typeof e.note !== 'string' ||
      (e.tone && !tones.includes(e.tone as (typeof tones)[number])) ||
      (e.reviewedAt && !validDate(e.reviewedAt)) ||
      (e.reviewEvery != null &&
        (!Number.isInteger(e.reviewEvery) || Number(e.reviewEvery) < 1 || Number(e.reviewEvery) > 365)) ||
      (e.due && !validDate(e.due)) ||
      (e.review && !validDate(e.review)) ||
      ['source', 'ref', 'icon', 'next', 'status'].some((k) => e[k] !== undefined && typeof e[k] !== 'string')
    )
      throw new Error('记录格式不正确')
    ids.add(str(e.id))
  }
  for (const l of raw.links) {
    if (
      !isRow(l) ||
      !ids.has(str(l.from)) ||
      !ids.has(str(l.to)) ||
      !Object.hasOwn(relations, str(l.rel)) ||
      (l.by != null && typeof l.by !== 'string')
    )
      throw new Error('关联格式不正确')
  }
  for (const [key, j] of Object.entries(raw.periods))
    if (
      !/^(week|month|year)\/\d{4}-\d{2}-\d{2}$/.test(key) ||
      !isRow(j) ||
      typeof j.outlook !== 'string' ||
      typeof j.reflection !== 'string'
    )
      throw new Error('周期记录格式不正确')
  if (!raw.pins.every((v) => ids.has(v))) throw new Error('置顶记录缺失')
  return raw as unknown as Board
}
