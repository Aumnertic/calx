import { createContext, useContext } from 'react'
import type { Board, Kind, Period, Unit } from './model'

export const pages = {
  overview: '概览',
  activity: '时间线',
  calendar: '日历',
  graph: '关系图谱',
  track: '主线',
  goal: '目标',
  idea: '想法',
  todo: '待办',
  journal: '回顾与展望',
  attention: '需要关注',
}
export type Page = keyof typeof pages
export const spaces = { demo: '示例空间', personal: '个人空间', snapshot: 'calx 快照' }
export type Space = keyof typeof spaces
export type Overlay =
  | { type: 'detail'; id: string }
  | { type: 'edit'; kind: Kind; id?: string; date?: string; related?: string }
  | { type: 'period'; part: 'outlook' | 'reflection' }
  | { type: 'links'; id: string }
  | { type: 'settings' | 'search' | 'pins' | 'nav' }
export interface Desk {
  board: Board
  today: string
  space: Space
  switchSpace: (s: Space, replacement?: Board) => void
  page: Page
  go: (p: Page, id?: string) => void
  focus: string
  anchor: string
  range: Period
  view: (unit: Unit, at: string) => void
  save: (b: Board, message?: string) => boolean
  show: (o: Overlay) => void
  close: () => void
  detail: (id: string) => void
  create: (kind: Kind) => void
}
export const Context = createContext<Desk | null>(null)
export function useDesk() {
  return useContext(Context)!
}
