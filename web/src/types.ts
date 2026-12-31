import type { ActionItemDraft, InferredField, TaskDifficulty, TaskSize } from "./editor";

export type { ActionItemDraft, InferredField, TaskDifficulty, TaskSize };

export type Category = "general" | "meeting" | "class" | "deadline" | "contest" | "personal" | "infra";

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

export type Occurrence = CalEvent;

export interface WorkdayItem {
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
  deferred_until_ms?: number | null;
  inferred_fields?: InferredField[];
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

export interface FlowSettings {
  auto_urgent_enabled: boolean;
  auto_urgent_short_mins: number;
  auto_urgent_medium_mins: number;
  auto_urgent_long_mins: number;
  auto_sleep_enabled: boolean;
  expected_bedtime_min: number;
  lie_in_bed_mins: number;
  min_sleep_screen_off_mins: number;
  alarm_snooze_filter_mins: number;
  updated_at_ms?: number;
}

export type FlowSettingsInput = Omit<FlowSettings, "updated_at_ms">;

export interface SleepSession {
  id: string;
  screen_off_at_ms: number;
  sleep_start_ms: number;
  wake_at_ms: number;
  lie_in_bed_mins: number;
  dismissed_alarm_count: number;
  source: string;
  external_id?: string | null;
  created_at_ms?: number;
  updated_at_ms?: number;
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
  deferred?: Todo[];
  today_events: CalEvent[];
  today_sessions: FocusSessionView[];
  today_sleep?: SleepSession[];
  settings?: FlowSettings;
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

export interface Local {
  date: string;
  time: string;
  minute: number;
}

export type Connection = "offline" | "retry" | "online";
