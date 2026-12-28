/* Derived view model: what the screen should say, computed from one FlowSnapshot. */
import type { CalEvent, FlowSnapshot, FocusSessionView, Occurrence, RankedTodo, Todo } from "./types";

export type Mode = "free" | "working" | "resting" | "event";

export interface ResumeTarget { todo?: Todo; event?: CalEvent; label: string }

export interface InterruptEvent {
  kind: "active" | "soon";
  event: Occurrence;
  mins: number;
}

export interface LiveEvents {
  walls: Occurrence[];
  activeEvents: Occurrence[];
  activeEvent: Occurrence | null;
  nextFixedEvent: Occurrence | null;
}

export interface ViewModel {
  mode: Mode;
  session: FocusSessionView | null;
  /** todo linked to the running working session, when still open */
  currentTodo: Todo | null;
  /** live event linked to the running working session, when present in today's events */
  currentEvent: Occurrence | null;
  /** live active fixed span event at effectiveNow (derived from today_events, expires immediately at end_at_ms) */
  activeEvent: Occurrence | null;
  /** live next upcoming fixed span event at effectiveNow */
  nextFixedEvent: Occurrence | null;
  /** the top suggestions that aren't what's already running */
  queue: RankedTodo[];
  /** for resting: the task to go back to */
  resume: ResumeTarget | null;
  allTodos: Todo[];
  /** active or imminent (<= 10m) fixed event not already linked to the working session */
  interruptEvent: InterruptEvent | null;
}

const IMMINENT_EVENT_MS = 10 * 60_000;
const RECURRING_EARLY_GRACE_MS = 60 * 60_000;

/** Confirmed non-all-day span event with positive duration (matches backend wall definition). */
export function isFixedSpanEvent(e: CalEvent): boolean {
  return (
    !e.all_day &&
    e.event_kind === "span" &&
    e.status !== "cancelled" &&
    e.status !== "dismissed" &&
    e.status !== "tentative" &&
    e.end_at_ms > e.start_at_ms
  );
}

function eventOccKey(e: CalEvent): string {
  return e.occurrence_id || `${e.id}@${e.start_at_ms}`;
}

/** Derive live active and next fixed span events against `nowMs` so ended events expire immediately. */
export function resolveLiveEvents(flow: FlowSnapshot, nowMs: number): LiveEvents {
  const byKey = new Map<string, Occurrence>();
  const add = (ev: Occurrence | null | undefined) => {
    if (!ev || !isFixedSpanEvent(ev)) return;
    const key = eventOccKey(ev);
    if (!byKey.has(key)) byKey.set(key, ev);
  };

  for (const ev of flow.today_events) add(ev);
  add(flow.active_event);
  add(flow.next_fixed_event?.occurrence);

  const walls = [...byKey.values()].sort((a, b) => {
    if (a.start_at_ms !== b.start_at_ms) return a.start_at_ms - b.start_at_ms;
    if (a.end_at_ms !== b.end_at_ms) return a.end_at_ms - b.end_at_ms;
    return eventOccKey(a).localeCompare(eventOccKey(b));
  });

  const activeEvents = walls.filter((e) => e.start_at_ms <= nowMs && e.end_at_ms > nowMs);
  const activeEvent = activeEvents[0] ?? null;
  const nextFixedEvent = walls.find((e) => e.start_at_ms > nowMs) ?? null;

  return { walls, activeEvents, activeEvent, nextFixedEvent };
}

function isSessionLinkedToEvent(session: FocusSessionView | null, ev: Occurrence): boolean {
  if (!session || session.kind !== "working" || !session.event_id) return false;
  if (ev.occurrence_id != null && session.event_id === ev.occurrence_id) return true;
  if (session.event_id !== ev.id) return false;
  if (ev.rrule) {
    return (
      session.started_at_ms >= ev.start_at_ms - RECURRING_EARLY_GRACE_MS &&
      session.started_at_ms < ev.end_at_ms
    );
  }
  return true;
}

function findCurrentEvent(flow: FlowSnapshot, session: FocusSessionView | null, activeEvents: Occurrence[]): Occurrence | null {
  if (!session || session.kind !== "working" || !session.event_id) return null;
  const activeMatch = activeEvents.find((ev) => isSessionLinkedToEvent(session, ev));
  if (activeMatch) return activeMatch;
  const matches = flow.today_events.filter(
    (ev) =>
      ev.status !== "cancelled" &&
      ev.status !== "dismissed" &&
      (ev.occurrence_id === session.event_id || ev.id === session.event_id),
  );
  if (matches.length === 0) return null;
  matches.sort(
    (a, b) => Math.abs(a.start_at_ms - session.started_at_ms) - Math.abs(b.start_at_ms - session.started_at_ms),
  );
  return matches[0];
}

export function buildModel(flow: FlowSnapshot, hidden: string[], nowMs?: number): ViewModel {
  const effectiveNow = nowMs ?? flow.now_ms;
  const session = flow.current_session;
  const hide = new Set(hidden);
  const ranked = [...flow.top3, ...flow.rest].filter((r) => !hide.has(r.todo.id));
  const allTodos = [...ranked.map((r) => r.todo), ...flow.completed_today, ...flow.skipped_today].filter((t) => !hide.has(t.id));
  const byId = new Map(allTodos.map((t) => [t.id, t]));

  const { activeEvents, activeEvent, nextFixedEvent } = resolveLiveEvents(flow, effectiveNow);

  // Plan never hijacks an explicit `free` session; only use `event` mode on cold start (session == null).
  let mode: Mode = "free";
  if (session?.kind === "working") mode = "working";
  else if (session?.kind === "resting") mode = "resting";
  else if (session == null && activeEvent) mode = "event";

  const currentTodo = session?.kind === "working" && session.todo_id ? byId.get(session.todo_id) ?? null : null;
  const currentEvent = findCurrentEvent(flow, session, activeEvents);
  const queue = ranked.filter((r) => r.todo.id !== currentTodo?.id);

  let resume: ResumeTarget | null = null;
  if (session?.kind === "resting") {
    const before = [...flow.today_sessions]
      .filter((s) => s.kind === "working" && s.id !== session.id && s.started_at_ms < session.started_at_ms)
      .sort((a, b) => b.started_at_ms - a.started_at_ms)
      // only the task we just stepped away from, not something from hours ago
      .filter((s) => s.ended_at_ms != null && session.started_at_ms - s.ended_at_ms <= 120_000)[0];
    if (before?.todo_id && byId.has(before.todo_id)) {
      const todo = byId.get(before.todo_id)!;
      if (todo.status !== "done") {
        resume = { todo, label: todo.title };
      }
    } else if (before?.event_id) {
      const ev =
        activeEvents.find((e) => e.id === before.event_id || e.occurrence_id === before.event_id)
        ?? flow.today_events.find(
          (e) =>
            e.status !== "cancelled" &&
            e.status !== "dismissed" &&
            (e.id === before.event_id || e.occurrence_id === before.event_id) &&
            e.end_at_ms > effectiveNow,
        )
        ?? null;
      if (ev) resume = { event: ev, label: ev.title };
    }
  }

  let interruptEvent: InterruptEvent | null = null;
  const unlinkedActive = activeEvents.find((ev) => !isSessionLinkedToEvent(session, ev)) ?? null;
  if (unlinkedActive) {
    const remainingMins = Math.max(1, Math.ceil((unlinkedActive.end_at_ms - effectiveNow) / 60_000));
    interruptEvent = { kind: "active", event: unlinkedActive, mins: remainingMins };
  } else if (nextFixedEvent && !isSessionLinkedToEvent(session, nextFixedEvent)) {
    const deltaMs = nextFixedEvent.start_at_ms - effectiveNow;
    if (deltaMs > 0 && deltaMs <= IMMINENT_EVENT_MS) {
      const mins = Math.max(1, Math.ceil(deltaMs / 60_000));
      interruptEvent = { kind: "soon", event: nextFixedEvent, mins };
    }
  }

  const queueFinal = resume?.todo ? queue.filter((r) => r.todo.id !== resume!.todo!.id) : queue;
  return {
    mode,
    session,
    currentTodo,
    currentEvent,
    activeEvent,
    nextFixedEvent,
    queue: queueFinal,
    resume,
    allTodos,
    interruptEvent,
  };
}

/** Rest countdown/overtime from a local clock (server values only seed it). */
export function restClock(session: FocusSessionView, nowMs: number) {
  const target = session.rest_target_secs ?? 300;
  const elapsed = Math.max(0, Math.floor((nowMs - session.started_at_ms) / 1000));
  return { target, elapsed, remaining: Math.max(0, target - elapsed), overtime: Math.max(0, elapsed - target) };
}
