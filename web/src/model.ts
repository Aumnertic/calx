/* Derived view model: what the screen should say, computed from one FlowSnapshot. */
import type { CalEvent, FlowSnapshot, FocusSessionView, Occurrence, RankedTodo, Todo } from "./types";

export type Mode = "free" | "working" | "resting" | "event";

export interface ResumeTarget { todo?: Todo; event?: CalEvent; label: string }

export interface InterruptEvent {
  kind: "active" | "soon";
  event: Occurrence;
  mins: number;
}

export interface ViewModel {
  mode: Mode;
  session: FocusSessionView | null;
  /** todo linked to the running working session, when still open */
  currentTodo: Todo | null;
  /** the top suggestions that aren't what's already running */
  queue: RankedTodo[];
  /** for resting: the task to go back to */
  resume: ResumeTarget | null;
  allTodos: Todo[];
  /** active or imminent (<= 10m) fixed event not already linked to the working session */
  interruptEvent: InterruptEvent | null;
}

const IMMINENT_EVENT_MS = 10 * 60_000;

function isSessionLinkedToEvent(session: FocusSessionView | null, ev: Occurrence): boolean {
  if (!session || session.kind !== "working" || !session.event_id) return false;
  return session.event_id === ev.id || (ev.occurrence_id != null && session.event_id === ev.occurrence_id);
}

export function buildModel(flow: FlowSnapshot, hidden: string[], nowMs?: number): ViewModel {
  const effectiveNow = nowMs ?? flow.now_ms;
  const session = flow.current_session;
  const hide = new Set(hidden);
  const ranked = [...flow.top3, ...flow.rest].filter((r) => !hide.has(r.todo.id));
  const allTodos = [...ranked.map((r) => r.todo), ...flow.completed_today, ...flow.skipped_today].filter((t) => !hide.has(t.id));
  const byId = new Map(allTodos.map((t) => [t.id, t]));

  let mode: Mode = "free";
  if (session?.kind === "working") mode = "working";
  else if (session?.kind === "resting") mode = "resting";
  else if (flow.active_event) mode = "event";

  const currentTodo = session?.kind === "working" && session.todo_id ? byId.get(session.todo_id) ?? null : null;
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
      resume = { todo, label: todo.title };
    } else if (before?.event_id) {
      const ev =
        (flow.active_event && flow.active_event.id === before.event_id ? flow.active_event : null)
        ?? flow.today_events.find((e) => e.id === before.event_id && e.end_at_ms > effectiveNow)
        ?? null;
      if (ev) resume = { event: ev, label: ev.title };
    }
  }

  let interruptEvent: InterruptEvent | null = null;
  if (flow.active_event && flow.active_event.end_at_ms > effectiveNow) {
    if (!isSessionLinkedToEvent(session, flow.active_event)) {
      const remainingMins = Math.max(1, Math.ceil((flow.active_event.end_at_ms - effectiveNow) / 60_000));
      interruptEvent = { kind: "active", event: flow.active_event, mins: remainingMins };
    }
  } else if (flow.next_fixed_event) {
    const ev = flow.next_fixed_event.occurrence;
    const deltaMs = ev.start_at_ms - effectiveNow;
    if (!isSessionLinkedToEvent(session, ev)) {
      if (deltaMs <= 0 && ev.end_at_ms > effectiveNow) {
        const remainingMins = Math.max(1, Math.ceil((ev.end_at_ms - effectiveNow) / 60_000));
        interruptEvent = { kind: "active", event: ev, mins: remainingMins };
      } else if (deltaMs > 0 && deltaMs <= IMMINENT_EVENT_MS) {
        const mins = Math.max(1, Math.ceil(deltaMs / 60_000));
        interruptEvent = { kind: "soon", event: ev, mins };
      }
    }
  }

  const queueFinal = resume?.todo ? queue.filter((r) => r.todo.id !== resume!.todo!.id) : queue;
  return { mode, session, currentTodo, queue: queueFinal, resume, allTodos, interruptEvent };
}

/** Rest countdown/overtime from a local clock (server values only seed it). */
export function restClock(session: FocusSessionView, nowMs: number) {
  const target = session.rest_target_secs ?? 300;
  const elapsed = Math.max(0, Math.floor((nowMs - session.started_at_ms) / 1000));
  return { target, elapsed, remaining: Math.max(0, target - elapsed), overtime: Math.max(0, elapsed - target) };
}
