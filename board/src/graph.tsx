import { useState } from 'react'
import { ArrowUpRight, ChevronLeft, ChevronRight, Expand, Network, Plus } from 'lucide-react'
import { byId, neighbors } from './model'
import type { Entry } from './model'
import { useDesk } from './state'
import { Empty, IconButton, Mark, toneOf } from './ui'

function useCenter() {
  const { board, focus } = useDesk()
  const degree = new Map<string, number>()
  for (const l of board.links)
    if (!l.proposed) for (const id of [l.from, l.to]) degree.set(id, (degree.get(id) || 0) + 1)
  return (
    byId(board, focus) ||
    board.entries
      .filter((e) => !e.status)
      .sort(
        (a, b) =>
          (degree.get(b.id) || 0) +
          (b.kind === 'idea' ? 2 : 0) -
          ((degree.get(a.id) || 0) + (a.kind === 'idea' ? 2 : 0)),
      )[0] ||
    board.entries[0]
  )
}

// Neighbourhoods use fixed slots so labels stay still when the user hovers or follows a relationship.
const positions = [
  [22, 23],
  [77, 17],
  [86, 61],
  [59, 77],
  [22, 71],
  [12, 43],
]
function Neighborhood({
  center,
  mini = false,
  onSelect,
}: {
  center: Entry
  mini?: boolean
  onSelect: (id: string) => void
}) {
  const { board } = useDesk()
  const [hover, highlight] = useState('')
  const [offset, turn] = useState(0)
  const connected = neighbors(board, center.id)
  const unique = [...new Map(connected.map((n) => [n.other.id, n.other])).values()]
  const size = mini ? 5 : 6
  const start = offset >= unique.length ? 0 : offset
  const items = [center, ...unique.slice(start, start + size)]
  const points = items.map((item, i) => {
    const [x, y] = i === 0 ? [50, 43] : positions[i - 1]
    return { item, x, y }
  })
  const find = (id: string) => points.find((n) => n.item.id === id)
  return (
    <div className={'graph' + (mini ? ' small' : '')}>
      <svg width="100%" height="100%" aria-hidden="true">
        {board.links.map((l) => {
          const a = find(l.from),
            b = find(l.to)
          if (!a || !b || l.proposed) return null
          return (
            <line
              key={l.from + l.to + l.rel}
              x1={a.x + '%'}
              y1={a.y + '%'}
              x2={b.x + '%'}
              y2={b.y + '%'}
              className={hover === a.item.id || hover === b.item.id ? 'lit' : ''}
            />
          )
        })}
      </svg>
      {!mini &&
        points.slice(1).map(({ item, x, y }) => {
          const edge = connected.find((n) => n.other.id === item.id)!
          return (
            <span
              key={item.id}
              className="edge-name"
              style={{ left: 50 + (x - 50) * 0.54 + '%', top: 43 + (y - 43) * 0.54 + '%' }}
            >
              {edge.label}
            </span>
          )
        })}
      {points.map(({ item, x, y }, i) => (
        <button
          key={item.id}
          className={'node ' + toneOf(item) + (i === 0 ? ' center' : '')}
          style={{ left: x + '%', top: y + '%' }}
          title={item.title}
          onClick={() => onSelect(item.id)}
          onMouseEnter={() => highlight(item.id)}
          onMouseLeave={() => highlight('')}
          onFocus={() => highlight(item.id)}
          onBlur={() => highlight('')}
        >
          <i />
          <span>{item.title}</span>
        </button>
      ))}
      {!mini && unique.length > size && (
        <div className="graph-pager row">
          <IconButton
            label="上一组"
            onClick={() => turn(start === 0 ? Math.floor((unique.length - 1) / size) * size : start - size)}
          >
            <ChevronLeft size={16} />
          </IconButton>
          {start + 1}–{Math.min(start + size, unique.length)} / {unique.length}
          <IconButton label="下一组" onClick={() => turn(start + size >= unique.length ? 0 : start + size)}>
            <ChevronRight size={16} />
          </IconButton>
        </div>
      )}
    </div>
  )
}

export function MiniGraph() {
  const center = useCenter()
  const { go } = useDesk()
  return (
    <section className="card mini-graph">
      <div className="section-head">
        <h2>
          <Network size={18} />
          关系图谱
        </h2>
        <IconButton label="展开图谱" onClick={() => go('graph', center?.id)}>
          <Expand size={15} />
        </IconButton>
      </div>
      {center ? (
        <Neighborhood mini center={center} onSelect={(id) => go('graph', id)} />
      ) : (
        <Empty>关联两条记录，看看它们的来路</Empty>
      )}
    </section>
  )
}

export function GraphPage() {
  const initial = useCenter()
  const { board, show, detail, create } = useDesk()
  const [trail, navigate] = useState<string[]>([])
  const center = byId(board, trail.at(-1) || '') || initial
  if (!center)
    return (
      <Empty>
        还没有记录
        <button className="link" onClick={() => create('idea')}>
          记下想法
        </button>
      </Empty>
    )
  const edges = neighbors(board, center.id, true)
  const focus = (id: string) => (id === center.id ? detail(id) : navigate([...trail, id]))
  return (
    <>
      <div className="graph-controls filters">
        {trail.length > 0 && (
          <button className="secondary" onClick={() => navigate(trail.slice(0, -1))}>
            <ChevronLeft size={15} />
            返回
          </button>
        )}
        <label>
          中心
          <select aria-label="图谱中心" value={center.id} onChange={(e) => focus(e.target.value)}>
            {board.entries.map((e) => (
              <option key={e.id} value={e.id}>
                {e.title}
              </option>
            ))}
          </select>
        </label>
        <button className="secondary" onClick={() => show({ type: 'links', id: center.id })}>
          <Plus size={15} />
          添加关联
        </button>
      </div>
      <div className="graph-page">
        <Neighborhood key={center.id} center={center} onSelect={focus} />
        <section className="graph-info">
          <button className="entry-title" onClick={() => detail(center.id)}>
            <Mark item={center} />
            <strong>{center.title}</strong>
            <ArrowUpRight size={16} />
          </button>
          <p>{center.note}</p>
          <h3 className="side-label">直接关联 · {edges.length}</h3>
          {edges.map(({ other, link, label }) => (
            <button
              key={link.from + link.rel + link.to}
              className="list-row"
              onClick={() => (link.proposed ? detail(center.id) : focus(other.id))}
            >
              <small>{link.proposed ? '待确认' : label}</small>
              <span className="row-text">{other.title}</span>
              <ChevronRight size={15} />
            </button>
          ))}
          {!edges.length && <p>这个节点暂时没有关联，可以独立保留。</p>}
        </section>
      </div>
    </>
  )
}
