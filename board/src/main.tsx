import { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  CalendarDays,
  Check,
  ChevronLeft,
  ChevronRight,
  CircleCheckBig,
  CircleUserRound,
  Clock3,
  GalleryVerticalEnd,
  Grid2x2,
  Lightbulb,
  Menu,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  Pin,
  Plus,
  Route,
  Search,
  Settings2,
  Target,
  type LucideIcon,
} from 'lucide-react'
import { attention, byId, emptyBoard, period, shift, units, ymd } from './model'
import type { Board, Kind, Unit } from './model'
import { restoreBoard } from './io'
import { sample } from './sample'
import { Context, pages, spaces, useDesk } from './state'
import type { Overlay, Page, Space } from './state'
import { Dot, IconButton, Modal, toneOf } from './ui'
import { Overview, Timeline, Library, Attention, Calendar, Journal } from './views'
import { GraphPage } from './graph'
import { Panel } from './panels'
import './style.css'

const nav: [Page, LucideIcon][][] = [
  [
    ['overview', Grid2x2],
    ['activity', Clock3],
    ['calendar', CalendarDays],
    ['graph', Network],
  ],
  [
    ['track', Route],
    ['goal', Target],
    ['idea', Lightbulb],
    ['todo', CircleCheckBig],
    ['journal', GalleryVerticalEnd],
  ],
]

function Sidebar({ collapse, mobile = false }: { collapse?: () => void; mobile?: boolean }) {
  const { show, page, space, go, board, detail } = useDesk()
  const todoCount = board.entries.filter((e) => e.kind === 'todo' && !e.status).length
  return (
    <aside className="sidebar">
      {!mobile && (
        <div className="brand-wrap">
          <button className="brand" onClick={() => go('overview')}>
            <img src="/aumn.svg" alt="" width="34" />
            calx
          </button>
          {collapse && (
            <IconButton label="收起侧栏" onClick={collapse}>
              <PanelLeftClose size={17} />
            </IconButton>
          )}
        </div>
      )}
      <button className="search" onClick={() => show({ type: 'search' })}>
        <Search size={16} />
        搜索<kbd>⌘ K</kbd>
      </button>
      <div className="side-scroll">
        {nav.map((items, i) => (
          <nav key={i} aria-label={i ? '我的空间' : '浏览'}>
            {i === 1 && <h3 className="side-label">我的空间</h3>}
            {items.map(([key, Icon]) => (
              <button
                key={key}
                aria-label={pages[key]}
                aria-current={page === key ? 'page' : undefined}
                onClick={() => go(key)}
              >
                <Icon size={18} />
                {pages[key]}
                {key === 'todo' && todoCount > 0 && <span className="count">{todoCount}</span>}
              </button>
            ))}
          </nav>
        ))}
        <nav aria-label="置顶">
          <h3 className="side-label">
            置顶
            <IconButton label="管理置顶" onClick={() => show({ type: 'pins' })}>
              <Plus size={15} />
            </IconButton>
          </h3>
          {board.pins.map((id) => {
            const item = byId(board, id)
            return (
              item && (
                <button className="pin" key={id} onClick={() => detail(id)}>
                  <Dot tone={toneOf(item)} />
                  <span className="truncate">{item.title}</span>
                </button>
              )
            )
          })}
          {!board.pins.length && (
            <button onClick={() => show({ type: 'pins' })}>
              <Pin size={16} />
              添加置顶
            </button>
          )}
        </nav>
      </div>
      <button className="profile" onClick={() => show({ type: 'settings' })} title="空间与数据">
        <CircleUserRound size={35} strokeWidth={1.5} aria-hidden="true" />
        <span>
          <b>本地用户</b>
          <small>{spaces[space]}</small>
        </span>
        <Settings2 size={17} />
      </button>
    </aside>
  )
}
function Header({ expand }: { expand?: () => void }) {
  const { page, today, range: p, anchor, show, view, create, space } = useDesk()
  const inTime = ['overview', 'activity', 'calendar', 'journal'].includes(page)
  const calendar = page === 'calendar'
  const current = period(today, p.unit).key === p.key
  const title = page === 'overview' ? (current ? '本' : '') + units[p.unit] + '概览' : pages[page]
  const kind: Kind = calendar
    ? 'event'
    : ['track', 'todo', 'goal', 'activity'].includes(page)
      ? (page as Kind)
      : 'idea'
  const action = {
    event: '新建日程',
    todo: '新建待办',
    track: '新建主线',
    activity: '记录活动',
    goal: '新建目标',
    idea: '记下想法',
  }[kind]
  return (
    <header className="page-head">
      <div className="title-row">
        <button className="mobile-menu icon-btn" aria-label="菜单" onClick={() => show({ type: 'nav' })}>
          <Menu size={23} />
        </button>
        {expand && (
          <button className="expand-menu icon-btn" aria-label="展开侧栏" onClick={expand}>
            <PanelLeftOpen size={19} />
          </button>
        )}
        <h1>{title}</h1>
        {space === 'demo' && (
          <button className="mobile-demo" onClick={() => show({ type: 'settings' })}>
            示例
          </button>
        )}
        {inTime && p.unit === 'week' && <span className="week-id">{p.week}</span>}
      </div>
      {inTime && (
        <div className="range">
          <IconButton label={'上一' + units[p.unit]} onClick={() => view(p.unit, shift(p.start, p.unit, -1))}>
            <ChevronLeft size={16} />
          </IconButton>
          <button className="range-label" title="回到当前周期" onClick={() => view(p.unit, today)}>
            <span className="long-date">{p.label}</span>
            <span className="short-date">
              {p.unit === 'week'
                ? p.start.slice(5).replace('-', '.') + ' – ' + p.end.slice(5).replace('-', '.')
                : p.label}
            </span>
          </button>
          <IconButton label={'下一' + units[p.unit]} onClick={() => view(p.unit, shift(p.start, p.unit, 1))}>
            <ChevronRight size={16} />
          </IconButton>
          {!current && (
            <button className="return" onClick={() => view(p.unit, today)}>
              本{units[p.unit]}
            </button>
          )}
        </div>
      )}
      <div className="actions">
        {inTime && (
          <div className="segmented">
            {(Object.keys(units) as Unit[]).map((u) => (
              <button key={u} aria-pressed={p.unit === u} onClick={() => view(u, anchor)}>
                {units[u]}
              </button>
            ))}
          </div>
        )}
        <button
          className="primary add-btn"
          onClick={() => (calendar ? show({ type: 'edit', kind, date: anchor }) : create(kind))}
          aria-label={action}
        >
          <Plus size={17} />
          <span>{action}</span>
        </button>
      </div>
    </header>
  )
}

const storageKey = (space: Space) => 'aumn.board.v1.' + space
function loadSpace(s: Space) {
  const raw = localStorage.getItem(storageKey(s))
  if (raw) return restoreBoard(JSON.parse(raw))
  return s === 'demo' ? sample(ymd()) : emptyBoard()
}
function start() {
  try {
    const s = localStorage.getItem('aumn.space')
    const space: Space = s === 'personal' || s === 'snapshot' ? s : 'demo'
    const board = loadSpace(space)
    localStorage.setItem(storageKey(space), JSON.stringify(board))
    return { space, board, error: '' }
  } catch {
    return {
      space: 'demo' as Space,
      board: sample(ymd()),
      error: '无法读取本地空间。当前展示临时示例，原记录不会被覆盖。',
    }
  }
}
function App() {
  const [data, setData] = useState(start)
  const { space, board } = data
  const [today, setToday] = useState(ymd)
  const [page, setPage] = useState<Page>('overview')
  const [focus, setFocus] = useState('')
  const [anchor, setAnchor] = useState(today)
  const [unit, setUnit] = useState<Unit>('week')
  const [collapsed, collapse] = useState(false)
  const [stack, setStack] = useState<Overlay[]>([])
  const [notice, notify] = useState('')
  const range = period(anchor, unit)
  const modal = stack.at(-1)
  const show = (o: Overlay) =>
    setStack((prev) => [...prev.filter((p) => p.type !== 'nav' && p.type !== 'search'), o])
  const detail = (id: string) => show({ type: 'detail', id })
  const create = (kind: Kind) => show({ type: 'edit', kind })
  const close = () => setStack((prev) => prev.slice(0, -1))
  function go(p: Page, id = '') {
    setStack([])
    setPage(p)
    setFocus(id)
    window.scrollTo(0, 0)
  }
  function save(b: Board, message?: string) {
    try {
      if (data.error) throw Error()
      if (localStorage.getItem(storageKey(space)) !== JSON.stringify(board)) {
        window.alert('另一个标签页已修改此空间。请保留当前输入，刷新后再编辑。')
        return false
      }
      localStorage.setItem(storageKey(space), JSON.stringify(b))
      setData({ ...data, board: b })
      if (message) notify(message)
      return true
    } catch {
      window.alert('本地保存失败，请检查浏览器的存储权限或剩余空间。')
      return false
    }
  }
  function switchSpace(s: Space, replacement?: Board) {
    try {
      const next = replacement || loadSpace(s)
      localStorage.setItem(storageKey(s), JSON.stringify(next))
      localStorage.setItem('aumn.space', s)
      setData({ board: next, space: s, error: '' })
      setAnchor(today)
      setUnit('week')
      go('overview')
      notify('已打开' + spaces[s])
    } catch {
      window.alert('无法打开空间，请检查备份文件或浏览器存储权限。')
    }
  }
  useEffect(() => {
    const timer = setInterval(() => setToday(ymd()), 30000)
    return () => clearInterval(timer)
  }, [])
  useEffect(() => {
    if (!notice) return
    const id = setTimeout(() => notify(''), 2600)
    return () => clearTimeout(id)
  }, [notice])
  useEffect(() => {
    document.title = pages[page] + ' · calx'
    function onKey(e: KeyboardEvent) {
      if (modal || e.isComposing || ['INPUT', 'SELECT', 'TEXTAREA'].includes((e.target as Element)?.tagName))
        return
      if (((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') || e.key === '/') {
        e.preventDefault()
        show({ type: 'search' })
      } else if (e.key === 'n' && !e.altKey && !e.ctrlKey && !e.metaKey) {
        e.preventDefault()
        create('idea')
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [page, modal])
  return (
    <Context.Provider
      value={{
        space,
        board,
        switchSpace,
        save,
        show,
        close,
        detail,
        create,
        go,
        focus,
        today,
        page,
        anchor,
        range,
        view: (u, d) => {
          setUnit(u)
          setAnchor(d)
        },
      }}
    >
      <div className={'app' + (collapsed ? ' collapsed' : '')}>
        {!collapsed && <Sidebar collapse={() => collapse(true)} />}
        <main>
          <div className="container">
            <Header expand={collapsed ? () => collapse(false) : undefined} />
            {data.error && <p className="warning">{data.error}</p>}
            {page === 'overview' ? (
              <Overview />
            ) : page === 'activity' ? (
              <Timeline />
            ) : page === 'graph' ? (
              <GraphPage key={focus} />
            ) : page === 'calendar' ? (
              <Calendar />
            ) : page === 'attention' ? (
              <Attention items={attention(board, today)} />
            ) : page === 'journal' ? (
              <Journal />
            ) : (
              <Library kind={page} key={page} />
            )}
          </div>
        </main>
      </div>
      {modal?.type === 'nav' ? (
        <Modal title="calx" variant="nav-modal" close={close}>
          <Sidebar mobile />
        </Modal>
      ) : (
        modal && <Panel key={stack.length} overlay={modal} />
      )}
      {notice && !modal && (
        <div role="status" className="toast">
          <Check size={17} />
          {notice}
        </div>
      )}
      {notice && modal && (
        <span role="status" className="sr-only">
          {notice}
        </span>
      )}
    </Context.Provider>
  )
}
createRoot(document.getElementById('root')!).render(<App />)
