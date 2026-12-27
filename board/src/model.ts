// Dates in the board use local calendar days. A day or review date is never a UTC timestamp.
export const kinds = {
  idea: '想法',
  activity: '活动',
  todo: '待办',
  event: '日程',
  track: '主线',
  goal: '目标',
}
export type Kind = keyof typeof kinds
export const units = { week: '周', month: '月', year: '年' }
export type Unit = keyof typeof units
export const tones = ['iris', 'blue', 'mint', 'orange', 'rose', 'purple', 'sky', 'gray'] as const
export type Tone = (typeof tones)[number]
export const colors: Record<Kind, Tone> = {
  idea: 'orange',
  activity: 'blue',
  todo: 'sky',
  event: 'purple',
  track: 'iris',
  goal: 'mint',
}
export const relations = {
  related: ['关联', '关联'],
  progress: ['推进', '相关进展'],
  inspired: ['灵感来自', '启发了'],
  part: ['属于', '包含'],
  requires: ['依赖', '被依赖于'],
  supports: ['支持', '依据'],
} as const
export type Relation = keyof typeof relations

export interface Entry {
  id: string
  title: string
  kind: Kind
  note: string
  at: string // local ISO date and time, or just a date for all-day events
  status?: 'paused' | 'done'
  next?: string
  review?: string
  reviewEvery?: number
  reviewedAt?: string
  due?: string
  tone?: Tone
  icon?: string
  source?: string
  ref?: string
}
export interface Link {
  from: string
  to: string
  rel: Relation
  by?: string
  proposed?: boolean
}
export interface Journal {
  outlook: string
  reflection: string
}
export interface Board {
  entries: Entry[]
  links: Link[]
  periods: Record<string, Journal>
  pins: string[]
}
export const emptyBoard = (): Board => ({ entries: [], links: [], periods: {}, pins: [] })
export const pad = (n: number) => String(n).padStart(2, '0')
export const dayOf = (s: string) => s.slice(0, 10)
export function ymd(d = new Date()) {
  return [d.getFullYear(), pad(d.getMonth() + 1), pad(d.getDate())].join('-')
}
export const local = (s: string) => new Date(dayOf(s) + 'T12:00:00')
export const stamp = (d = new Date()) => ymd(d) + 'T' + pad(d.getHours()) + ':' + pad(d.getMinutes())
export function addDays(s: string, count: number) {
  const d = local(s)
  d.setDate(d.getDate() + count)
  return ymd(d)
}
export const weekday = (s: string) => (local(s).getDay() + 6) % 7
export const weekDayLabel = (s: string) => '周' + '一二三四五六日'[weekday(s)]
export const monday = (s: string) => addDays(s, -weekday(s))
export const dayDiff = (d: string, a: string) => Math.round((+local(d) - +local(a)) / 86400000)
export function dateLabel(s: string, year = false) {
  const d = local(s)
  return (year ? d.getFullYear() + '年' : '') + (d.getMonth() + 1) + '月' + d.getDate() + '日'
}
export function relative(s: string, today: string) {
  const n = dayDiff(s, today)
  return n === 0
    ? '今天'
    : n === -1
      ? '昨天'
      : n === 1
        ? '明天'
        : dateLabel(s, s.slice(0, 4) !== today.slice(0, 4))
}
export function shift(s: string, unit: Unit, n: number) {
  if (unit === 'week') return addDays(s, n * 7)
  const d = local(s)
  d.setDate(1)
  if (unit === 'month') d.setMonth(d.getMonth() + n)
  else d.setFullYear(d.getFullYear() + n)
  return ymd(d)
}
export function period(s: string, unit: Unit) {
  const start =
    unit === 'week' ? monday(s) : unit === 'month' ? s.slice(0, 7) + '-01' : s.slice(0, 4) + '-01-01'
  const end = addDays(shift(start, unit, 1), -1)
  const thursday = addDays(start, 3)
  const w = Math.floor(dayDiff(start, monday(thursday.slice(0, 4) + '-01-04')) / 7) + 1
  const label =
    unit === 'week'
      ? dateLabel(start, true) + ' – ' + dateLabel(end, start.slice(0, 4) !== end.slice(0, 4))
      : start.slice(0, 4) + '年' + (unit === 'month' ? Number(start.slice(5, 7)) + '月' : '')
  return { key: unit + '/' + start, start, end, label, unit, week: 'W' + pad(w) }
}
export type Period = ReturnType<typeof period>
export const inside = (at: string, p: Period) => dayOf(at) >= p.start && dayOf(at) <= p.end
export const newest = (a: Entry, b: Entry) => b.at.localeCompare(a.at)
export const byId = (b: Board, id: string) => b.entries.find((e) => e.id === id)
export function neighbors(b: Board, id: string, includeProposals = false) {
  const items = new Map(b.entries.map((e) => [e.id, e]))
  return b.links.flatMap((link) => {
    if (link.proposed && !includeProposals) return []
    const outgoing = link.from === id
    if (!outgoing && link.to !== id) return []
    const other = items.get(outgoing ? link.to : link.from)
    return other ? [{ link, other, label: relations[link.rel][outgoing ? 0 : 1] }] : []
  })
}
export function canLink(links: Link[], edge: Link) {
  const { from, to, rel } = edge
  if (
    from === to ||
    links.some(
      (l) =>
        l.rel === rel &&
        ((l.from === from && l.to === to) || (rel === 'related' && l.from === to && l.to === from)),
    )
  )
    return false
  if (rel !== 'part' && rel !== 'requires') return true
  const todo = [to]
  const seen = new Set<string>()
  while (todo.length) {
    const id = todo.pop()!
    if (id === from) return false
    if (seen.has(id)) continue
    seen.add(id)
    for (const l of links) if (l.from === id && l.rel === rel && !l.proposed) todo.push(l.to)
  }
  return true
}
export function progressIndex(b: Board) {
  const items = new Map(b.entries.map((e) => [e.id, e]))
  const latest = new Map<string, Entry>()
  for (const link of b.links) {
    if (link.proposed || link.rel !== 'progress') continue
    const entry = items.get(link.from)
    if (entry?.kind === 'activity' && (latest.get(link.to)?.at || '') < entry.at) latest.set(link.to, entry)
  }
  return latest
}
export function attention(b: Board, today: string) {
  const last = progressIndex(b)
  return b.entries
    .flatMap((item) => {
      if (item.status) return []
      const due = item.due && item.due <= addDays(today, 3)
      const progress = dayOf(last.get(item.id)?.at || item.at)
      const since = item.reviewedAt && item.reviewedAt > progress ? item.reviewedAt : progress
      const check = item.review || (item.reviewEvery ? addDays(since, item.reviewEvery) : '')
      if (!due && (!check || check > today)) return []
      const reason = due
        ? relative(item.due!, today) + '截止'
        : item.review
          ? item.next || '到了回看这条记录的时间'
          : dayDiff(today, progress) + ' 天没有新进展记录'
      return [{ item, reason, order: due ? '0' + item.due : '1' + check }]
    })
    .sort((a, b) => a.order.localeCompare(b.order))
}
export function saveEntry(b: Board, item: Entry, added: Link[] = []): Board {
  const entries = byId(b, item.id)
    ? b.entries.map((e) => (e.id === item.id ? item : e))
    : [item, ...b.entries]
  return { ...b, entries, links: [...b.links, ...added] }
}
export function removeEntry(b: Board, id: string): Board {
  return {
    ...b,
    entries: b.entries.filter((e) => e.id !== id),
    links: b.links.filter((l) => l.from !== id && l.to !== id),
    pins: b.pins.filter((p) => p !== id),
  }
}
export function matches(e: Entry, query: string) {
  return [e.title, e.note, e.next, e.source, kinds[e.kind]]
    .join(' ')
    .toLowerCase()
    .includes(query.trim().toLowerCase())
}
