import { useState } from 'react'
import {
  ArrowUpRight,
  CalendarClock,
  Check,
  ChevronRight,
  Download,
  LockKeyhole,
  Network,
  Pencil,
  Pin,
  Plus,
  Search,
  Trash2,
  Upload,
  X,
} from 'lucide-react'
import {
  addDays,
  byId,
  canLink,
  dateLabel,
  inside,
  kinds,
  matches,
  monday,
  neighbors,
  newest,
  progressIndex,
  relations,
  removeEntry,
  saveEntry,
  stamp,
  tones,
  units,
} from './model'
import type { Board, Entry, Kind, Link, Relation, Tone } from './model'
import { readSnapshot, restoreBoard } from './io'
import { spaces, useDesk } from './state'
import type { Overlay, Space } from './state'
import { Dot, Empty, IconButton, Mark, Modal, toneOf } from './ui'

function SearchPanel({ pins = false }: { pins?: boolean }) {
  const { close, board, save, detail } = useDesk()
  const [q, set] = useState('')
  const results = board.entries.filter((e) => matches(e, q)).sort(newest)
  const choose = (id: string) => {
    if (!pins) return detail(id)
    save({
      ...board,
      pins: board.pins.includes(id) ? board.pins.filter((i) => i !== id) : [...board.pins, id],
    })
  }
  return (
    <Modal title={pins ? '管理置顶' : '搜索全部记录'} close={close} variant="search-modal">
      <div className="searchbox">
        <Search size={17} />
        <input
          data-initial
          type="search"
          value={q}
          placeholder="搜索主线、想法、活动…"
          onChange={(e) => set(e.target.value)}
          onKeyDown={(e) => {
            if (!e.nativeEvent.isComposing && e.key === 'Enter' && results.length) {
              e.preventDefault()
              choose(results[0].id)
            }
          }}
        />
      </div>
      <div className="results">
        {results.map((e) => (
          <button className="list-row" key={e.id} onClick={() => choose(e.id)}>
            <Mark item={e} />
            <span className="row-text">{e.title}</span>
            <small>{kinds[e.kind]}</small>
            {pins ? (
              board.pins.includes(e.id) ? (
                <Check size={17} />
              ) : (
                <Plus size={16} />
              )
            ) : (
              <ChevronRight size={15} />
            )}
          </button>
        ))}
        {!results.length && <Empty>找不到匹配的记录</Empty>}
      </div>
    </Modal>
  )
}

function JournalForm({ part }: { part: 'outlook' | 'reflection' }) {
  const { board, range: p, close, save } = useDesk()
  const journal = board.periods[p.key] || { outlook: '', reflection: '' }
  const [text, write] = useState(journal[part])
  const outlook = part === 'outlook'
  const material = board.entries
    .filter((e) => ['activity', 'idea'].includes(e.kind) && inside(e.at, p))
    .sort(newest)
  const title = outlook
    ? '编辑' + units[p.unit] + '展望'
    : p.unit === 'year'
      ? '年度回顾'
      : units[p.unit] + '报'
  function commit() {
    const periods = { ...board.periods, [p.key]: { ...journal, [part]: text.trim() } }
    if (!periods[p.key].outlook && !periods[p.key].reflection) delete periods[p.key]
    if (save({ ...board, periods }, '已保存到当前空间')) close()
  }
  return (
    <Modal
      title={title}
      close={() => {
        if (text === journal[part] || window.confirm('放弃尚未保存的文字？')) close()
      }}
    >
      <p className="quiet">{p.label}</p>
      {!outlook && journal.outlook && <div className="callout">{journal.outlook}</div>}
      <textarea
        aria-label={title}
        data-initial
        value={text}
        rows={7}
        onChange={(e) => write(e.target.value)}
        onKeyDown={(e) => {
          if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') commit()
        }}
        placeholder={
          outlook ? '想做些什么？哪些事值得你多留意？' : '实际发生了什么？哪些发现改变了你的想法？'
        }
      />
      {!outlook && material.length > 0 && (
        <details>
          <summary>从 {material.length} 条动态里选择回顾素材</summary>
          <div className="results">
            {material.map((e) => (
              <button
                key={e.id}
                className="list-row"
                onClick={() => write((text ? text + '\n' : '') + '- ' + e.title)}
              >
                <Plus size={14} />
                {e.title}
              </button>
            ))}
          </div>
        </details>
      )}
      <Actions onSave={commit} />
    </Modal>
  )
}
function Actions({
  onSave,
  label = '保存',
  disabled = false,
}: {
  onSave?: () => void
  label?: string
  disabled?: boolean
}) {
  const { close } = useDesk()
  return (
    <div className="form-actions">
      <button type="button" className="secondary" onClick={close}>
        取消
      </button>
      <button className="primary" type={onSave ? 'button' : 'submit'} disabled={disabled} onClick={onSave}>
        {label}
      </button>
    </div>
  )
}
function Editor({ opts }: { opts: Extract<Overlay, { type: 'edit' }> }) {
  const { board, close, save } = useDesk()
  const original = byId(board, opts.id || '')
  const [e, set] = useState<Entry>(
    () =>
      original || {
        id: crypto.randomUUID(),
        kind: opts.kind,
        at: opts.date ? opts.date + 'T14:00' : stamp(),
        note: '',
        title: '',
      },
  )
  const [tracked, select] = useState<string[]>(opts.related ? [opts.related] : [])
  const tracks = board.entries.filter((t) => t.kind === 'track' && !t.status)
  const title = original ? '编辑' + kinds[e.kind] : '新建' + kinds[e.kind]
  const patch = (p: Partial<Entry>) => set({ ...e, ...p })
  const setTone = (tone: Tone) => patch({ tone })
  const dated = ['event', 'activity', 'idea'].includes(e.kind)
  const sorted = tracks
    .slice()
    .sort((a, b) => Number(board.pins.includes(b.id)) - Number(board.pins.includes(a.id)))
  function commit() {
    if (!e.title.trim()) return
    const edges: Link[] = tracked.map((to) => ({
      from: e.id,
      to,
      rel: e.kind === 'activity' ? 'progress' : 'related',
    }))
    if (
      save(
        saveEntry(board, { ...e, title: e.title.trim(), note: e.note.trim() }, edges),
        original ? '修改已保存' : '已添加' + kinds[e.kind],
      )
    )
      close()
  }
  return (
    <Modal
      title={title}
      close={() => {
        if (
          (e.note === (original?.note || '') && e.title === (original?.title || '')) ||
          window.confirm('放弃尚未保存的文字？')
        )
          close()
      }}
    >
      <form
        onSubmit={(ev) => {
          ev.preventDefault()
          commit()
        }}
      >
        {!original && (
          <div className="kind-pick">
            {(Object.keys(kinds) as Kind[]).map((kind) => (
              <button
                type="button"
                key={kind}
                aria-pressed={e.kind === kind}
                onClick={() => {
                  select([])
                  patch({ kind, tone: undefined, due: '', review: '', next: '' })
                }}
              >
                {kinds[kind]}
              </button>
            ))}
          </div>
        )}
        <label>
          标题
          <input
            data-initial
            required
            maxLength={180}
            placeholder={e.kind === 'idea' ? '刚才想到了什么？' : kinds[e.kind] + '名称'}
            value={e.title}
            onChange={(ev) => patch({ title: ev.target.value })}
          />
        </label>
        <label>
          {e.kind === 'track' ? '当前进展' : '内容'}
          <textarea
            rows={4}
            value={e.note}
            placeholder="补充一点上下文…"
            onChange={(ev) => patch({ note: ev.target.value })}
            onKeyDown={(ev) => {
              if ((ev.ctrlKey || ev.metaKey) && ev.key === 'Enter') ev.currentTarget.form?.requestSubmit()
            }}
          />
        </label>
        {e.kind === 'track' && (
          <label>
            下次从哪里继续
            <input value={e.next || ''} onChange={(ev) => patch({ next: ev.target.value })} />
          </label>
        )}
        <div className="form-row">
          {dated && (
            <label>
              {e.kind === 'event' ? '开始时间' : '记录时间'}
              <input
                type="datetime-local"
                step="60"
                required
                value={e.at.length === 10 ? e.at + 'T00:00' : e.at}
                onChange={(ev) => patch({ at: ev.target.value })}
              />
            </label>
          )}
          {['todo', 'goal'].includes(e.kind) && (
            <label>
              截止日期
              <input type="date" value={e.due || ''} onChange={(ev) => patch({ due: ev.target.value })} />
            </label>
          )}
          {e.kind !== 'event' && (
            <label>
              下次回看
              <input
                type="date"
                value={e.review || ''}
                onChange={(ev) => patch({ review: ev.target.value })}
              />
            </label>
          )}
        </div>
        {e.kind === 'track' && (
          <label>
            没有新进展时提醒我
            <select
              value={e.reviewEvery || 0}
              onChange={(ev) => patch({ reviewEvery: Number(ev.target.value) || undefined })}
            >
              <option value="0">只按回看日期提醒</option>
              {[7, 14, 30, 60, 90].map((n) => (
                <option key={n} value={n}>
                  {n} 天没有新进展时
                </option>
              ))}
            </select>
          </label>
        )}
        {e.kind === 'track' && (
          <div className="colors">
            颜色
            {tones.map((t) => (
              <button
                type="button"
                key={t}
                aria-label={t}
                onClick={() => setTone(t)}
                aria-pressed={toneOf(e) === t}
              >
                <Dot tone={t} />
              </button>
            ))}
          </div>
        )}
        {!original && tracks.length > 0 && e.kind !== 'track' && (
          <div className="track-options">
            <span>关联主线</span>
            <div>
              {sorted.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  aria-pressed={tracked.includes(t.id)}
                  onClick={() =>
                    select(tracked.includes(t.id) ? tracked.filter((id) => id !== t.id) : [...tracked, t.id])
                  }
                >
                  <Dot tone={toneOf(t)} />
                  {t.title}
                </button>
              ))}
            </div>
          </div>
        )}
        <Actions disabled={!e.title.trim()} />
      </form>
    </Modal>
  )
}
function LinkForm({ item }: { item: Entry }) {
  const { board, close, save } = useDesk()
  const [q, set] = useState('')
  const [rel, select] = useState<Relation>('related')
  const [to, choose] = useState('')
  const link = { from: item.id, to, rel, by: '我' }
  const valid = canLink(board.links, link)
  const results = board.entries.filter((e) => e.id !== item.id && matches(e, q))
  return (
    <Modal title="添加关联" close={close}>
      <p className="lineage">
        {item.title}
        <select aria-label="关系" value={rel} onChange={(ev) => select(ev.target.value as Relation)}>
          {Object.entries(relations).map(([v, label]) => (
            <option key={v} value={v}>
              {label[0]}
            </option>
          ))}
        </select>
        {byId(board, to)?.title || '…'}
      </p>
      <label className="searchbox">
        <Search size={16} />
        <input
          type="search"
          data-initial
          placeholder="查找要连接的记录"
          value={q}
          onChange={(ev) => set(ev.target.value)}
        />
      </label>
      <div className="results">
        {results.map((e) => (
          <button className="list-row" key={e.id} aria-pressed={to === e.id} onClick={() => choose(e.id)}>
            <Mark item={e} />
            <span className="row-text">{e.title}</span>
            <small>{kinds[e.kind]}</small>
            {to === e.id && <Check size={17} />}
          </button>
        ))}
        {!results.length && <Empty>找不到可关联的记录</Empty>}
      </div>
      {!valid && <p className="warning">已有关联，或这次连接会形成循环依赖。</p>}
      <Actions
        label="建立关联"
        disabled={!to || !valid}
        onSave={() => {
          if (save({ ...board, links: [...board.links, link] }, '已建立关联')) close()
        }}
      />
    </Modal>
  )
}

function Detail({ item: e }: { item: Entry }) {
  const { board, today, detail, save, go, show, close } = useDesk()
  const [deleting, confirm] = useState(false)
  const pinned = board.pins.includes(e.id)
  const recent = e.kind === 'track' ? progressIndex(board).get(e.id) : null
  const update = (p: Partial<Entry>) => save(saveEntry(board, { ...e, ...p }))
  const edges = neighbors(board, e.id, true).sort(
    (a, b) => Number(!!b.link.proposed) - Number(!!a.link.proposed) || newest(a.other, b.other),
  )
  function change(l: Link, accept = false) {
    const links = board.links.filter((t) => t !== l)
    if (accept) {
      if (!canLink(links, l)) {
        window.alert('这条关联重复或会形成循环依赖。')
        return
      }
      links.push({ ...l, proposed: false })
    }
    save({ ...board, links })
  }
  const actions = e.kind !== 'activity' && e.kind !== 'event'
  return (
    <Modal title={kinds[e.kind] + '详情'} close={close} variant="drawer">
      <div className="detail-header">
        <Mark item={e} size={23} />
        <div className="row">
          <IconButton
            label={pinned ? '取消置顶' : '置顶'}
            active={pinned}
            onClick={() =>
              save({
                ...board,
                pins: pinned ? board.pins.filter((id) => id !== e.id) : [...board.pins, e.id],
              })
            }
          >
            <Pin size={17} />
          </IconButton>
          <IconButton label="编辑" onClick={() => show({ type: 'edit', kind: e.kind, id: e.id })}>
            <Pencil size={16} />
          </IconButton>
          <IconButton label="删除" onClick={() => confirm(!deleting)}>
            <Trash2 size={16} />
          </IconButton>
        </div>
      </div>
      {deleting && (
        <div className="danger">
          删除这条记录和它的关联？
          <div className="row">
            <button onClick={() => confirm(false)}>取消</button>
            <button
              onClick={() => {
                if (save(removeEntry(board, e.id), '本地记录已删除')) close()
              }}
            >
              确认删除
            </button>
          </div>
        </div>
      )}
      <h2 className="detail-title">{e.title}</h2>
      <p className="quiet">
        {e.kind === 'track'
          ? recent
            ? '上次进展 · ' + dateLabel(recent.at, true)
            : '创建于 ' + dateLabel(e.at, true)
          : dateLabel(e.at, true) + ' ' + e.at.slice(11)}{' '}
        · {e.source || '手动记录'}
        {e.status === 'paused' ? ' · 已暂停' : e.status === 'done' ? ' · 已归档' : ''}
      </p>
      {e.ref && <p className="quiet">来源 · {e.ref}</p>}
      <p className="body-text">{e.note}</p>
      {e.next && <div className="callout">{e.next}</div>}
      {e.due && <p>截止日期　{dateLabel(e.due, true)}</p>}
      {actions && (
        <div className="button-bar">
          {e.kind === 'track' && (
            <button
              className="primary"
              onClick={() => show({ type: 'edit', kind: 'activity', related: e.id })}
            >
              <Plus size={15} />
              记录进展
            </button>
          )}
          {e.kind === 'track' && e.status !== 'done' && (
            <button className="secondary" onClick={() => update({ status: e.status ? undefined : 'paused' })}>
              {e.status ? '恢复' : '暂停'}
            </button>
          )}
          <button
            className="secondary"
            onClick={() => update({ status: e.status === 'done' ? undefined : 'done' })}
          >
            {e.status === 'done' ? '重新打开' : e.kind === 'idea' ? '归档' : '标记完成'}
          </button>
        </div>
      )}
      {e.kind !== 'event' && !e.status && (
        <div className="review-box">
          <h3>
            <CalendarClock size={16} />
            下次回看
          </h3>
          <div className="button-bar">
            <button className="secondary" onClick={() => update({ review: addDays(today, 1) })}>
              明天
            </button>
            <button className="secondary" onClick={() => update({ review: addDays(monday(today), 7) })}>
              下周一
            </button>
            <input
              aria-label="回看日期"
              type="date"
              value={e.review || ''}
              onChange={(ev) => update({ review: ev.target.value })}
            />
            {(e.review || e.reviewEvery) && (
              <button className="link" onClick={() => update({ review: '', reviewedAt: today })}>
                已回看
              </button>
            )}
          </div>
          {e.reviewEvery && (
            <small className="review-hint">
              {e.reviewedAt === today ? '今天已回看。' : ''}连续 {e.reviewEvery}{' '}
              天没有进展记录时提醒。指定日期优先。
            </small>
          )}
        </div>
      )}
      <div className="section-head">
        <h3>关联记录 · {edges.length}</h3>
        <div className="row">
          <IconButton label="在图谱中查看" onClick={() => go('graph', e.id)}>
            <Network size={17} />
          </IconButton>
          <IconButton label="添加关联" onClick={() => show({ type: 'links', id: e.id })}>
            <Plus size={17} />
          </IconButton>
        </div>
      </div>
      {edges.map(({ other, link, label }) => (
        <div className="connection" key={link.from + link.rel + link.to}>
          <div className="row">
            <button className="list-row" onClick={() => detail(other.id)}>
              <Mark item={other} />
              <span className="row-text">
                <strong>{other.title}</strong>
                <small>
                  {label} · {dateLabel(other.at)} · {link.proposed ? '待确认 · ' : ''}
                  {link.by || other.source || kinds[other.kind]}
                </small>
              </span>
              <ChevronRight size={15} />
            </button>
            {!link.proposed && (
              <IconButton
                label="移除关联"
                onClick={() => {
                  if (window.confirm('移除与「' + other.title + '」的关联？')) change(link)
                }}
              >
                <X size={14} />
              </IconButton>
            )}
          </div>
          {link.proposed && (
            <div className="button-bar">
              <button className="secondary" onClick={() => change(link, true)}>
                确认关联
              </button>
              <button onClick={() => change(link)}>忽略</button>
            </div>
          )}
        </div>
      ))}
      {!edges.length && (
        <Empty>
          还没有关联
          <button className="link" onClick={() => show({ type: 'links', id: e.id })}>
            添加关联
          </button>
        </Empty>
      )}
    </Modal>
  )
}
function Settings() {
  const { board, space, close, switchSpace, today } = useDesk()
  const [problem, setProblem] = useState('')
  const [pending, preview] = useState<{ space: Space; board: Board }>()
  function download() {
    const link = document.createElement('a')
    link.href = URL.createObjectURL(new Blob([JSON.stringify(board, null, 2)], { type: 'application/json' }))
    link.download = 'calx-' + space + '-' + today + '.json'
    link.click()
    setTimeout(() => URL.revokeObjectURL(link.href), 1000)
  }
  async function load(file: File) {
    try {
      setProblem('')
      preview(undefined)
      const raw = JSON.parse(await file.text())
      const cal = Array.isArray(raw?.tracked_items)
      const data = restoreBoard(cal ? readSnapshot(raw) : raw)
      preview({ space: cal ? 'snapshot' : space, board: data })
    } catch {
      setProblem('无法读取。请选择本看板导出的 JSON 或 calx 全量同步快照。')
    }
  }
  return (
    <Modal title="空间与数据" close={close}>
      <div className="privacy">
        <LockKeyhole size={16} />
        数据仅在当前浏览器保存，不上传或回写服务端。
      </div>
      {(Object.keys(spaces) as Space[]).map((s) => (
        <button key={s} className="list-row" onClick={() => switchSpace(s)}>
          <span className="row-text">
            <strong>{spaces[s]}</strong>
            <small>
              {s === 'demo'
                ? '虚构的示例记录，可自由试用'
                : s === 'personal'
                  ? '从空白开始，保存自己的记录'
                  : '单独存放导入的 calx 数据副本'}
            </small>
          </span>
          {s === space ? <Check size={18} /> : <ArrowUpRight size={16} />}
        </button>
      ))}
      <h3 className="sub-title">备份与导入</h3>
      <p className="quiet">
        可导入看板备份或 calx 的 /v1/sync 完整 JSON。快照仅显示已确认的日程原始日期，不展开重复日程。
      </p>
      <div className="button-bar">
        <button className="secondary" onClick={download}>
          <Download size={15} />
          导出当前空间
        </button>
        <label className="secondary file-btn">
          <Upload size={15} />
          导入 JSON
          <input
            type="file"
            accept=".json,application/json"
            onChange={(ev) => {
              const f = ev.target.files?.[0]
              if (f) void load(f)
              ev.target.value = ''
            }}
          />
        </label>
      </div>
      {problem && <p className="warning">{problem}</p>}
      {pending && (
        <div className="danger">
          将用 {pending.board.entries.length} 条记录替换「{spaces[pending.space]}」的内容。请先备份原有记录。
          <div className="row">
            <button onClick={() => preview(undefined)}>取消</button>
            <button onClick={() => switchSpace(pending.space, pending.board)}>确认替换</button>
          </div>
        </div>
      )}
    </Modal>
  )
}
export function Panel({ overlay: o }: { overlay: Overlay }) {
  const { board, close } = useDesk()
  if (o.type === 'settings') return <Settings />
  if (o.type === 'search' || o.type === 'pins') return <SearchPanel pins={o.type === 'pins'} />
  if (o.type === 'edit') return <Editor opts={o} />
  if (o.type === 'period') return <JournalForm part={o.part} />
  if (o.type === 'links' || o.type === 'detail') {
    const item = byId(board, o.id)
    if (!item)
      return (
        <Modal title="已删除" close={close}>
          这条记录已删除。
        </Modal>
      )
    return o.type === 'links' ? <LinkForm item={item} /> : <Detail item={item} />
  }
  return null
}
