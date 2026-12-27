import { useState } from 'react'
import {
  ArrowRight,
  BellDot,
  BookOpen,
  Bot,
  Check,
  ChevronRight,
  Compass,
  ListFilter,
  NotebookPen,
  PencilLine,
  Plus,
  Search,
} from 'lucide-react'
import { MiniGraph } from './graph'
import {
  addDays,
  attention,
  byId,
  dateLabel,
  dayOf,
  inside,
  kinds,
  local,
  matches,
  monday,
  neighbors,
  newest,
  pad,
  period,
  progressIndex,
  relative,
  saveEntry,
  units,
  weekDayLabel,
} from './model'
import type { Entry, Kind, Unit } from './model'
import { useDesk } from './state'
import { Empty, IconButton, Mark, Tag } from './ui'

function Outlook() {
  const { range: p, board, show, today } = useDesk()
  const journal = board.periods[p.key]
  const unit = units[p.unit]
  const prefix = inside(today, p) ? '本' : '所选'
  const review = unit === '年' ? '年终回顾' : unit + '报'
  const edit = () => show({ type: 'period', part: 'outlook' })
  return (
    <section className="outlook">
      <div className="outlook-paper">
        <button className="outlook-label" onClick={edit}>
          <Compass size={20} />
          {prefix}
          {unit}展望
          <PencilLine className="edit-icon" size={15} />
        </button>
        <button className={'outlook-text' + (!journal?.outlook ? ' muted' : '')} onClick={edit}>
          {journal?.outlook || '这' + (unit === '月' ? '个' : '') + unit + '，你想把时间留给什么？'}
        </button>
        <button className="review-link" onClick={() => show({ type: 'period', part: 'reflection' })}>
          <NotebookPen size={15} />
          {journal?.reflection ? '查看' : '写'}
          {review}
          <ArrowRight size={14} />
        </button>
      </div>
    </section>
  )
}
export function Overview() {
  const { board, today } = useDesk()
  return (
    <>
      <Outlook />
      <div className="dashboard">
        <Timeline compact />
        <div className="aside">
          <Attention compact items={attention(board, today)} />
          <MiniGraph />
        </div>
      </div>
    </>
  )
}

function CardRow({ item, reason }: { item: Entry; reason: string }) {
  const { detail } = useDesk()
  return (
    <button className="list-row" onClick={() => detail(item.id)}>
      <Mark item={item} />
      <span className="row-text">
        <strong>{item.title}</strong>
        <small>{reason}</small>
      </span>
      <ChevronRight className="arrow" size={16} />
    </button>
  )
}
export function Attention({
  items,
  compact = false,
}: {
  items: ReturnType<typeof attention>
  compact?: boolean
}) {
  const { go, board, detail } = useDesk()
  const proposals = board.links.filter((l) => l.proposed)
  return (
    <section className={compact ? 'card attention' : 'wide-list'}>
      {compact ? (
        <div className="section-head">
          <h2>
            <BellDot size={18} />
            需要关注<span className="number">{items.length}</span>
          </h2>
          <button className="more" onClick={() => go('attention')}>
            全部
            <ChevronRight size={14} />
          </button>
        </div>
      ) : (
        <p className="quiet">今天该回看的记录，以及三天内到期和已经过期的事项。</p>
      )}
      {items.slice(0, compact ? 3 : undefined).map(({ item, reason }) => (
        <CardRow key={item.id} item={item} reason={reason} />
      ))}
      {items.length === 0 && <Empty>目前没有需要回看的事项</Empty>}
      {!compact && proposals.length > 0 && (
        <>
          <h2 className="sub-title">待确认的关联</h2>
          {proposals.map((l) => (
            <button className="list-row" key={l.from + l.to} onClick={() => detail(l.from)}>
              <Bot size={17} />
              {byId(board, l.from)?.title} · {byId(board, l.to)?.title}
              <ChevronRight size={16} />
            </button>
          ))}
        </>
      )}
    </section>
  )
}

function FeedRow({ e }: { e: Entry }) {
  const { board, detail } = useDesk()
  const tracks = neighbors(board, e.id)
    .map((n) => n.other)
    .filter((t) => t.kind === 'track')
  return (
    <article className="feed-row">
      <button className="feed-hit" aria-label={e.title} onClick={() => detail(e.id)} />
      <Mark item={e} size={18} />
      <div className="feed-copy">
        <strong>{e.title}</strong>
        <div className="meta">
          {e.kind === 'idea' && <Tag item={e} />}
          {tracks.slice(0, 3).map((t) => (
            <Tag item={t} onClick={() => detail(t.id)} key={t.id} />
          ))}
          {!tracks.length && e.kind !== 'idea' && <Tag item={e} />}
          {e.source && (
            <span className="source">
              <Bot size={14} />
              {e.source}
            </span>
          )}
        </div>
      </div>
      <time>{e.at.slice(11, 16)}</time>
    </article>
  )
}
export function Timeline({ compact = false }: { compact?: boolean }) {
  const { board, today, range: p, go, create } = useDesk()
  const [filter, setFilter] = useState('all')
  const [track, pick] = useState('')
  const [filtering, toggle] = useState(false)
  const ids = new Set(neighbors(board, track).map((n) => n.other.id))
  const entries = board.entries
    .filter(
      (e) =>
        (e.kind === 'idea' || e.kind === 'activity') &&
        !e.status &&
        inside(e.at, p) &&
        (filter === 'all' || e.kind === filter) &&
        (!track || ids.has(e.id)),
    )
    .sort(newest)
  const visible = compact ? entries.slice(0, 7) : entries
  const days = Array.from(new Set(visible.map((e) => dayOf(e.at))))
  return (
    <section className="timeline">
      <div className="section-head">
        <h2>
          {compact ? '近期动态' : '活动与想法'}
          {!compact && <span className="number">{entries.length}</span>}
        </h2>
        <div className="row">
          <IconButton
            label="筛选动态"
            active={filtering || !!track || filter !== 'all'}
            onClick={() => toggle(!filtering)}
          >
            <ListFilter size={17} />
          </IconButton>
          {compact && (
            <button className="more" onClick={() => go('activity')}>
              查看全部
              <ChevronRight size={14} />
            </button>
          )}
        </div>
      </div>
      {(filtering || !compact) && (
        <div className="filters">
          <div className="segmented">
            {['all', 'activity', 'idea'].map((k) => (
              <button key={k} aria-pressed={filter === k} onClick={() => setFilter(k)}>
                {k === 'all' ? '全部' : kinds[k as Kind]}
              </button>
            ))}
          </div>
          <select aria-label="筛选主线" value={track} onChange={(ev) => pick(ev.target.value)}>
            <option value="">所有主线</option>
            {board.entries
              .filter((e) => e.kind === 'track')
              .map((e) => (
                <option key={e.id} value={e.id}>
                  {e.title}
                </option>
              ))}
          </select>
        </div>
      )}
      {days.map((day) => (
        <div key={day} className="day-group">
          <h3 className="day-label">
            <span>{relative(day, today)}</span>
            {relative(day, today) !== dateLabel(day) && <span>{dateLabel(day)}</span>}
            <span>{weekDayLabel(day)}</span>
          </h3>
          {visible
            .filter((e) => dayOf(e.at) === day)
            .map((e) => (
              <FeedRow key={e.id} e={e} />
            ))}
        </div>
      ))}
      {!days.length && (
        <Empty>
          这个周期还没有匹配的动态
          <button className="link" onClick={() => create('activity')}>
            记录活动
          </button>
        </Empty>
      )}
      {entries.length > visible.length && (
        <button className="more footer-link" onClick={() => go('activity')}>
          查看其余 {entries.length - visible.length} 条记录
          <ArrowRight size={15} />
        </button>
      )}
    </section>
  )
}

export function Library({ kind }: { kind: Kind }) {
  const { board, today, save, detail, create } = useDesk()
  const [q, search] = useState('')
  const [status, setStatus] = useState('')
  const [order, sort] = useState('recent')
  const lastProgress = progressIndex(board)
  const dateOf = (e: Entry) => lastProgress.get(e.id)?.at || e.at
  const all = board.entries
    .filter((e) => e.kind === kind)
    .sort((a, b) =>
      kind !== 'track' || order === 'created'
        ? newest(a, b)
        : dateOf(b).localeCompare(dateOf(a)) * (order === 'recent' ? 1 : -1),
    )
  const counts = new Map<string, number>()
  for (const l of board.links)
    if (!l.proposed) for (const id of [l.from, l.to]) counts.set(id, (counts.get(id) || 0) + 1)
  const items = all.filter((e) => (e.status || '') === status && matches(e, q))
  return (
    <section className="library">
      <div className="filters bar">
        <div className="segmented">
          {['', ...(kind === 'track' ? ['paused'] : []), 'done'].map((s) => (
            <button key={s} onClick={() => setStatus(s)} aria-pressed={s === status}>
              {s === 'paused'
                ? '已暂停'
                : s
                  ? kind === 'idea'
                    ? '已归档'
                    : '已完成'
                  : kind === 'idea'
                    ? '想法'
                    : kind === 'todo'
                      ? '待办'
                      : '进行中'}
              <span>{all.filter((e) => (e.status || '') === s).length}</span>
            </button>
          ))}
        </div>
        <div className="search-sort">
          {kind === 'track' && (
            <select aria-label="主线排序" value={order} onChange={(ev) => sort(ev.target.value)}>
              <option value="recent">最近推进</option>
              <option value="oldest">最久未推进</option>
              <option value="created">最近创建</option>
            </select>
          )}
          <label className="searchbox">
            <Search size={16} />
            <input
              type="search"
              placeholder={'搜索' + kinds[kind]}
              value={q}
              onChange={(ev) => search(ev.target.value)}
            />
          </label>
        </div>
      </div>
      <div className={'library-items ' + kind}>
        {items.map((e) => {
          const last = lastProgress.get(e.id)
          return (
            <article className="entry-card" key={e.id}>
              {kind === 'todo' && (
                <button
                  className={'check' + (e.status ? ' checked' : '')}
                  aria-label={e.status ? '重新打开' : '标记完成'}
                  onClick={() =>
                    save(
                      saveEntry(board, { ...e, status: e.status ? undefined : 'done' }),
                      e.status ? '已重新打开' : '已完成',
                    )
                  }
                >
                  {e.status && <Check size={15} />}
                </button>
              )}
              <button className="entry-body" onClick={() => detail(e.id)}>
                <span className="entry-title">
                  {kind !== 'todo' && <Mark item={e} />}
                  <strong>{e.title}</strong>
                </span>
                {e.note && <span className="excerpt">{e.note}</span>}
                {e.next && (
                  <span className="next">
                    <ArrowRight size={14} />
                    {e.next}
                  </span>
                )}
                <span className="entry-foot">
                  {last
                    ? '最近进展 ' + relative(last.at, today)
                    : (e.kind === 'track' ? '创建于 ' : '') + dateLabel(e.at)}
                  {e.due && <span>截止 {dateLabel(e.due)}</span>}
                  {e.review && <span>{relative(e.review, today)}回看</span>}
                  <span>{counts.get(e.id) || 0} 个关联</span>
                </span>
              </button>
            </article>
          )
        })}
      </div>
      {!items.length && (
        <Empty>
          这里还没有{kinds[kind]}
          <button className="link" onClick={() => create(kind)}>
            新建{kinds[kind]}
          </button>
        </Empty>
      )}
    </section>
  )
}
export function Calendar() {
  const { board, today, range: p, anchor, view, show, detail } = useDesk()
  const [selection, select] = useState('')
  const active = selection && inside(selection, p) ? selection : anchor
  const items = board.entries.filter((e) => !e.status && (e.kind === 'event' || e.due))
  const on = (d: string) =>
    items
      .filter((e) => (e.kind === 'event' ? dayOf(e.at) : e.due) === d)
      .sort((a, b) => a.at.localeCompare(b.at))
  const dates = Array.from({ length: p.unit === 'week' ? 7 : 42 }, (_, i) => addDays(monday(p.start), i))
  const selected = on(active)
  if (p.unit === 'year')
    return (
      <div className="months">
        {Array.from({ length: 12 }, (_, m) => {
          const s = p.start.slice(0, 5) + pad(m + 1) + '-01'
          const count = items.filter((e) =>
            inside(e.kind === 'event' ? e.at : e.due!, period(s, 'month')),
          ).length
          return (
            <button className="card" key={m} onClick={() => view('month', s)}>
              <h2>{m + 1} 月</h2>
              <p>{count} 项安排</p>
            </button>
          )
        })}
      </div>
    )
  return (
    <>
      <div className={'calendar ' + p.unit}>
        {dates.slice(0, 7).map((d) => (
          <strong key={d}>{weekDayLabel(d)}</strong>
        ))}
        {dates.map((d) => {
          const ev = on(d)
          return (
            <button
              key={d}
              className={(inside(d, p) ? '' : 'outside ') + (d === today ? 'today' : '')}
              aria-pressed={active === d}
              aria-label={dateLabel(d)}
              onClick={() => {
                select(d)
                view(p.unit, d)
              }}
            >
              <span>{local(d).getDate()}</span>
              {ev.slice(0, 2).map((e) => (
                <small key={e.id}>{e.title}</small>
              ))}
              {ev.length > 2 && <small>+{ev.length - 2}</small>}
            </button>
          )
        })}
      </div>
      <div className="section-head">
        <h2>
          {dateLabel(active)} · {weekDayLabel(active)}
        </h2>
        <button className="secondary" onClick={() => show({ type: 'edit', kind: 'event', date: active })}>
          <Plus size={16} />
          添加日程
        </button>
      </div>
      {selected.map((item) => (
        <div key={item.id} className="calendar-line">
          <strong>{item.kind === 'event' ? item.at.slice(11) || '全天' : '截止'}</strong>
          <button className="list-row" onClick={() => detail(item.id)}>
            <Mark item={item} />
            {item.title}
            <ChevronRight size={15} />
          </button>
        </div>
      ))}
      {!selected.length && <Empty>当天没有固定安排</Empty>}
    </>
  )
}
export function Journal() {
  const { board, range: p, show, view, detail } = useDesk()
  const log = board.periods[p.key]
  const material = board.entries
    .filter((e) => ['activity', 'idea'].includes(e.kind) && inside(e.at, p))
    .sort(newest)
  const ids = new Set(material.filter((e) => e.kind === 'activity').map((e) => e.id))
  const progressed = new Set(
    board.links.filter((l) => ids.has(l.from) && l.rel === 'progress' && !l.proposed).map((l) => l.to),
  )
  const quietTracks = board.entries.filter(
    (e) => e.kind === 'track' && !e.status && !progressed.has(e.id) && dayOf(e.at) <= p.end,
  )
  return (
    <>
      <div className="journal">
        {(['outlook', 'reflection'] as const).map((k) => (
          <button key={k} className="card" onClick={() => show({ type: 'period', part: k })}>
            <span className="section-head">
              <strong>
                <BookOpen size={18} />
                {k === 'outlook' ? '展望' : '回顾'}
              </strong>
              <PencilLine size={16} />
            </span>
            <p>{log?.[k] || (k === 'outlook' ? '想把时间留给什么？' : '哪些事值得记住？')}</p>
          </button>
        ))}
      </div>
      <div className="dashboard">
        <section>
          <h2>回顾素材</h2>
          {material.map((e) => (
            <button className="list-row" key={e.id} onClick={() => detail(e.id)}>
              <Mark item={e} />
              <span className="row-text">{e.title}</span>
              <small>{dateLabel(e.at)}</small>
            </button>
          ))}
          {!material.length && <Empty>这个周期还没有记录</Empty>}
        </section>
        <div className="aside">
          {quietTracks.length > 0 && (
            <section className="card history">
              <h2>还没记录进展的主线</h2>
              <div className="quiet-tags">
                {quietTracks.map((e) => (
                  <Tag item={e} key={e.id} onClick={() => detail(e.id)} />
                ))}
              </div>
            </section>
          )}
          <section className="card history">
            <h2>其他周期</h2>
            {Object.keys(board.periods)
              .sort((a, b) => b.split('/')[1].localeCompare(a.split('/')[1]))
              .filter((k) => k !== p.key)
              .map((k) => {
                const [u, start] = k.split('/')
                return (
                  <button className="list-row" key={k} onClick={() => view(u as Unit, start)}>
                    {period(start, u as Unit).label}
                    <ChevronRight size={16} />
                  </button>
                )
              })}
            {Object.keys(board.periods).every((k) => k === p.key) && (
              <p className="quiet">其他周、月和年的手记会出现在这里。</p>
            )}
          </section>
        </div>
      </div>
    </>
  )
}
