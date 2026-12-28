import type { ActionItemDraft, TaskDifficulty, TaskSize } from "./editor";

export type { ActionItemDraft, TaskDifficulty, TaskSize };

export type Category = "general" | "meeting" | "class" | "deadline" | "contest" | "personal" | "infra";
export type Horizon = "short" | "quarter" | "semester" | "year" | "long_term";

export interface CalEvent {
  id: string;
  occurrence_id?: string | null;
  title: string;
  description: string;
  location: string | null;
  category: Category;
  event_kind: "span" | "point" | "deadline" | "reminder" | string;
  all_day: boolean;
  start_at_ms: number;
  end_at_ms: number;
  start_date: string | null;
  end_date: string | null;
  timezone: string;
  rrule: string | null;
  status: "confirmed" | "tentative" | "cancelled" | "dismissed" | string;
  version: number;
  created_at_ms: number;
  source?: string;
}

export const READONLY_SOURCE = "google_readonly";

/** Official exception to the Mon–Fri rule: a public holiday (off) or a make-up workday. */
export interface Workday {
  date: string;
  off_day: boolean;
  name: string;
}

export interface Todo {
  id: string;
  title: string;
  notes: string;
  list_slug: string;
  parent_id: string | null;
  due_date: string | null;
  due_at_ms: number | null;
  scheduled_event_id?: string | null;
  goal_id?: string | null;
  tracked_item_id?: string | null;
  priority: number;
  source?: string;
  source_ref?: string | null;
  status: "todo" | "done" | "tentative" | "cancelled" | "dismissed" | string;
  version: number;
  created_at_ms: number;
  updated_at_ms?: number;
  completed_at_ms: number | null;
  /* Calx 3.0 ActionItem attributes & repeating habit fields */
  important?: boolean;
  urgent?: boolean;
  size?: TaskSize;
  difficulty?: TaskDifficulty;
  repeat_rule?: string | null;
  daily_done_date?: string | null;
  daily_skipped_date?: string | null;
}

/* ── Calx 3.0 Flow Execution Types ───────────────────────── */

export type FocusSessionKind = "working" | "resting" | "free";
export type TimeProfileDayType = "workday" | "off_day";

export interface DayStatus {
  date: string;
  is_off_day: boolean;
  source: "official_notice" | "weekday_default" | string;
  holiday_name: string | null;
}

export interface FocusSessionView {
  id: string;
  kind: FocusSessionKind;
  todo_id: string | null;
  event_id: string | null;
  label: string;
  rest_target_secs: number | null;
  started_at_ms: number;
  ended_at_ms: number | null;
  elapsed_secs: number;
  remaining_secs: number | null;
  overtime_secs: number | null;
}

export interface TimeProfile {
  id: string;
  day_type: TimeProfileDayType;
  name: string;
  start_min: number;
  end_min: number;
  w_important: number;
  w_urgent: number;
  w_size_short: number;
  w_size_medium: number;
  w_size_long: number;
  w_diff_easy: number;
  w_diff_hard: number;
  sort_order?: number;
  updated_at_ms?: number;
}

export interface ActiveTimeProfile extends TimeProfile {
  is_fallback: boolean;
}

export interface NextTimeWindow {
  id: string;
  name: string;
  start_min: number;
  end_min: number;
  starts_in_mins: number;
}

export interface SoftNudge {
  window_changed_since_session_start: boolean;
  previous_profile_name: string | null;
  current_profile_name: string;
  message: string | null;
  next_window: NextTimeWindow | null;
}

export interface NextFixedEvent {
  occurrence: CalEvent;
  starts_in_mins: number;
}

export interface RankedTodo {
  todo: Todo;
  score: number;
  effective_urgent: boolean;
  due_escalated: boolean;
  is_overdue: boolean;
  due_within_24h: boolean;
  is_unstarted_today_habit: boolean;
  reasons: string[];
  reason: string;
}

export interface PendingProposals {
  events: CalEvent[];
  todos: Todo[];
}

export interface FlowSnapshot {
  now_ms: number;
  date: string;
  timezone: string;
  day_status: DayStatus;
  current_session: FocusSessionView | null;
  active_profile: ActiveTimeProfile;
  soft_nudge: SoftNudge;
  active_event: CalEvent | null;
  next_fixed_event: NextFixedEvent | null;
  gap_mins: number | null;
  top3: RankedTodo[];
  rest: RankedTodo[];
  completed_today: Todo[];
  skipped_today: Todo[];
  today_events: CalEvent[];
  today_sessions: FocusSessionView[];
  pending_proposals: PendingProposals;
  share_enabled?: boolean;
  read_only?: boolean;
}

export interface TimeProfileInput {
  id?: string;
  name: string;
  start_min: number;
  end_min: number;
  w_important: number;
  w_urgent: number;
  w_size_short: number;
  w_size_medium: number;
  w_size_long: number;
  w_diff_easy: number;
  w_diff_hard: number;
}

export interface TimeProfilesResponse {
  workday: TimeProfile[];
  off_day: TimeProfile[];
  fallback: ActiveTimeProfile;
}

export interface ShareLinkResponse {
  enabled: boolean;
  path: string | null;
}

export interface FlowSwitchResponse {
  session: FocusSessionView;
  closed_session: FocusSessionView | null;
}

export interface SheetState {
  mode: "create" | "edit";
  initial: ActionItemDraft;
  todo?: Todo | null;
  saving: boolean;
  error: string | null;
}

/* ── Existing Goals & Tracking Types ─────────────────────── */

export interface Milestone {
  id: string;
  title: string;
  done: boolean;
  target_date?: string | null;
}

export interface GoalStats {
  milestones_done: number;
  milestones_total: number;
  todos_done: number;
  todos_total: number;
  tracking_completed: number;
  tracking_total: number;
  computed_progress_pct: number;
}

export interface Goal {
  id: string;
  source: string;
  source_ref: string | null;
  external_id: string | null;
  title: string;
  summary: string;
  category: Category;
  horizon: Horizon;
  target_date: string | null;
  milestones: Milestone[];
  progress_pct: number | null;
  priority: number;
  status: "active" | "paused" | "completed" | "archived" | string;
  status_reason: string | null;
  completed_at_ms: number | null;
  version: number;
  created_at_ms: number;
  updated_at_ms: number;
  stats: GoalStats;
}

export interface TrackedItem {
  id: string;
  source: string;
  source_ref: string | null;
  external_id: string | null;
  title: string;
  background: string;
  goal_id: string | null;
  event_id: string | null;
  todo_id: string | null;
  refs: string[];
  priority: number;
  current_state: string;
  status: "active" | "paused" | "completed" | "cancelled" | string;
  status_reason: string | null;
  completed_at_ms: number | null;
  update_count: number;
  last_effective_at_ms: number | null;
  version: number;
  created_at_ms: number;
  updated_at_ms: number;
}

export interface TrackedUpdate {
  id: string;
  item_id: string;
  seq: number;
  title: string;
  current_state: string;
  description: string;
  effective_at_ms: number;
  created_at_ms: number;
  updated_at_ms: number;
  source_kind: string | null;
  source_event_id: string | null;
  source_ref: string | null;
  notified: boolean;
}

export interface TrackedItemDetail extends TrackedItem {
  updates: TrackedUpdate[];
  has_more: boolean;
  next_cursor: string | null;
  todos: Todo[];
}

export interface Local {
  date: string;
  time: string;
  minute: number;
}

/** An event with its wall-clock position resolved in the display timezone. */
export interface Ev extends CalEvent {
  key: string;
  tentative: boolean;
  start: Local;
  end: Local;
}

export type Mode = "day" | "week" | "month";
export type Surface = "flow" | "calendar" | "todos" | "tracking" | "goals";
export type SidebarTab = "todos" | "tracking" | "goals";
export type Connection = "offline" | "retry" | "online";

export interface EventDraft {
  date: string;
  endDate?: string;
  start?: string;
  end?: string;
  allDay?: boolean;
}

export interface TodoDraft {
  due_date?: string | null;
  list_slug?: string;
  parent_id?: string | null;
  goal_id?: string | null;
  tracked_item_id?: string | null;
  priority?: number;
}

export type EditorState =
  | { kind: "event"; item: CalEvent | null; draft?: EventDraft; confirm?: boolean }
  | { kind: "todo"; item: Todo | null; draft?: TodoDraft };
