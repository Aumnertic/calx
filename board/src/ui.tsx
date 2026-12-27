import { useEffect, useRef } from 'react'
import type { ReactNode } from 'react'
import {
  BookOpen,
  CalendarDays,
  Check,
  CheckSquare,
  Code2,
  Compass,
  Database,
  Feather,
  GitPullRequest,
  Languages,
  Layers3,
  Lightbulb,
  Orbit,
  Route,
  Target,
  TriangleAlert,
  Trophy,
  Waypoints,
  X,
  Activity,
  type LucideIcon,
} from 'lucide-react'
import { colors, kinds } from './model'
import type { Entry, Kind, Tone } from './model'
export const icons: Record<Kind, LucideIcon> = {
  idea: Lightbulb,
  track: Route,
  goal: Target,
  todo: CheckSquare,
  event: CalendarDays,
  activity: Activity,
}
const marks: Record<string, LucideIcon> = {
  layers: Layers3,
  git: GitPullRequest,
  light: Lightbulb,
  language: Languages,
  pen: Feather,
  code: Code2,
  compass: Compass,
  book: BookOpen,
  db: Database,
  orbit: Orbit,
  trophy: Trophy,
  calendar: CalendarDays,
}
export const toneOf = (e: Entry) => e.tone || colors[e.kind]
export function Mark({ item, size = 18 }: { item: Entry; size?: number }) {
  const Icon =
    item.status === 'done'
      ? Check
      : item.icon && Object.hasOwn(marks, item.icon)
        ? marks[item.icon]
        : icons[item.kind]
  return (
    <span className={'mark ' + toneOf(item)}>
      <Icon size={size} />
    </span>
  )
}
export function Dot({ tone }: { tone: Tone }) {
  return <i className={'dot ' + tone} />
}
export function Tag({ item, onClick }: { item: Entry; onClick?: () => void }) {
  const className = 'tag ' + toneOf(item)
  const name = item.kind === 'track' ? item.title : kinds[item.kind]
  return onClick ? (
    <button className={className} onClick={onClick}>
      {name}
    </button>
  ) : (
    <span className={className}>{name}</span>
  )
}
export function IconButton({
  label,
  children,
  onClick,
  active = false,
}: {
  label: string
  children: ReactNode
  onClick: () => void
  active?: boolean
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className={'icon-btn' + (active ? ' active' : '')}
      onClick={onClick}
    >
      {children}
    </button>
  )
}
export function Empty({ children, warning }: { children: ReactNode; warning?: boolean }) {
  const Icon = warning ? TriangleAlert : Waypoints
  return (
    <div className="empty">
      <Icon size={24} />
      {children}
    </div>
  )
}
export function Modal({
  title,
  children,
  close,
  variant = '',
}: {
  title: string
  children: ReactNode
  close: () => void
  variant?: string
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current!
    d.showModal()
    d.querySelector<HTMLElement>('[data-initial]')?.focus()
    return () => d.close()
  }, [])
  return (
    <dialog
      aria-label={title}
      ref={ref}
      className={'modal ' + variant}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
      onClick={(e) => {
        if (e.target === ref.current) close()
      }}
    >
      <div className="modal-inner">
        <div className="modal-heading">
          <h2>{title}</h2>
          <IconButton label="关闭" onClick={close}>
            <X size={19} />
          </IconButton>
        </div>
        {children}
      </div>
    </dialog>
  )
}
