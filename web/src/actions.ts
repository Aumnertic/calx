import { api, apiPublic, ApiError, listen, requestKey } from "./api";
import { deferTargetLabel } from "./copy";
import { getState, setState } from "./store";
import type {
  ActionItemDraft,
  CalEvent,
  FlowSettings,
  FlowSettingsInput,
  FlowSnapshot,
  FlowSwitchResponse,
  FocusSessionView,
  Occurrence,
  ShareLinkResponse,
  SleepSession,
  TaskDifficulty,
  TaskSize,
  TimeProfileDayType,
  TimeProfileInput,
  TimeProfilesResponse,
  Todo,
  WorkdayItem,
} from "./types";
import { addDays, clock, getZone, instant, setZone, today } from "./time";

/* ── Refresh plumbing ────────────────────────────────────── */

let session: AbortController | null = null;
let inflightFlow: AbortController | null = null;
let inflightUpcoming: AbortController | null = null;
let refreshTimer: ReturnType<typeof setTimeout> | undefined;
let boundaryTimer: ReturnType<typeof setTimeout> | undefined;
let sessionEpoch = 0;
let lastSnapshotAt = 0;
let staleWhileHidden = false;

const FALLBACK_REFRESH_MS = 5 * 60_000;
const BOUNDARY_BUFFER_MS = 1_000;
const MIN_BOUNDARY_DELAY_MS = 1_500;
const FOCUS_REFRESH_COOLDOWN_MS = 5_000;

function isSessionActive(): boolean {
  const { authenticated, readOnly, shareToken, shareInvalid } = getState();
  return readOnly ? Boolean(shareToken && !shareInvalid) : authenticated;
}

function clearBoundaryRefresh() {
  clearTimeout(boundaryTimer);
  boundaryTimer = undefined;
}

function safeInstant(date: string, time: string, tz: string): number | null {
  try {
    return instant(date, time, tz, true);
  } catch {
    return null;
  }
}

function nextBoundaryMs(flow: FlowSnapshot, nowMs: number): number {
  const candidates: number[] = [nowMs + FALLBACK_REFRESH_MS];
  const pushFuture = (ms: number | null | undefined) => {
    if (ms != null && Number.isFinite(ms) && ms > nowMs) candidates.push(ms);
  };

  // 1. Local midnight rollover
  pushFuture(safeInstant(addDays(flow.date, 1), "00:00", flow.timezone));

  // 2. Confirmed non-all-day event start & end boundaries
  for (const ev of flow.today_events) {
    if (ev.all_day || ev.status === "cancelled" || ev.status === "dismissed" || ev.status === "tentative") continue;
    pushFuture(ev.start_at_ms);
    if (ev.end_at_ms > ev.start_at_ms) pushFuture(ev.end_at_ms);
  }
  if (flow.active_event) pushFuture(flow.active_event.end_at_ms);
  if (flow.next_fixed_event?.occurrence) {
    pushFuture(flow.next_fixed_event.occurrence.start_at_ms);
    pushFuture(flow.next_fixed_event.occurrence.end_at_ms);
  }

  // 3. TimeProfile window transitions (active end + next window start/end)
  if (!flow.active_profile.is_fallback && flow.active_profile.end_min > 0 && flow.active_profile.end_min < 1440) {
    pushFuture(safeInstant(flow.date, clock(flow.active_profile.end_min), flow.timezone));
  }
  const nextWindow = flow.soft_nudge?.next_window;
  if (nextWindow) {
    if (nextWindow.start_min >= 0 && nextWindow.start_min < 1440) {
      pushFuture(safeInstant(flow.date, clock(nextWindow.start_min), flow.timezone));
    }
    if (nextWindow.end_min > 0 && nextWindow.end_min < 1440) {
      pushFuture(safeInstant(flow.date, clock(nextWindow.end_min), flow.timezone));
    }
  }

  // 4. Same-day due_at_ms todo boundaries & deferred wakeup timestamps
  for (const r of [...flow.top3, ...flow.rest]) {
    if (r.todo.due_at_ms != null) pushFuture(r.todo.due_at_ms);
  }
  for (const t of flow.deferred ?? []) {
    if (t.deferred_until_ms != null) pushFuture(t.deferred_until_ms);
  }

  return Math.min(...candidates);
}

function scheduleBoundaryRefresh(flow: FlowSnapshot | null) {
  clearBoundaryRefresh();
  if (!flow || !isSessionActive()) return;
  const nowMs = Date.now() + getState().clockOffsetMs;
  const targetMs = nextBoundaryMs(flow, nowMs);
  const delay = Math.max(
    MIN_BOUNDARY_DELAY_MS,
    Math.min(FALLBACK_REFRESH_MS, targetMs - nowMs + BOUNDARY_BUFFER_MS),
  );
  const epoch = sessionEpoch;
  boundaryTimer = setTimeout(() => {
    boundaryTimer = undefined;
    if (epoch !== sessionEpoch || !isSessionActive()) return;
    if (typeof document !== "undefined" && document.visibilityState === "hidden") {
      staleWhileHidden = true;
      return;
    }
    queueRefresh(0);
  }, delay);
}

/** Project live todo/event titles onto session labels so Left (NowPanel) and Right (DayShape) never diverge. */
function normalizeSnapshotLabels(snapshot: FlowSnapshot): FlowSnapshot {
  const todoTitles = new Map<string, string>();
  for (const r of snapshot.top3) todoTitles.set(r.todo.id, r.todo.title);
  for (const r of snapshot.rest) todoTitles.set(r.todo.id, r.todo.title);
  for (const t of snapshot.completed_today) todoTitles.set(t.id, t.title);
  for (const t of snapshot.skipped_today) todoTitles.set(t.id, t.title);
  for (const t of snapshot.deferred ?? []) todoTitles.set(t.id, t.title);

  const eventTitles = new Map<string, string>();
  for (const ev of snapshot.today_events) {
    eventTitles.set(ev.id, ev.title);
    if (ev.occurrence_id) eventTitles.set(ev.occurrence_id, ev.title);
  }

  const syncSession = (s: FocusSessionView): FocusSessionView => {
    if (s.kind !== "working") return s;
    const liveTitle =
      (s.todo_id ? todoTitles.get(s.todo_id) : undefined) ??
      (s.event_id ? eventTitles.get(s.event_id) : undefined);
    if (liveTitle && liveTitle !== s.label) return { ...s, label: liveTitle };
    return s;
  };

  let changed = false;
  const current = snapshot.current_session ? syncSession(snapshot.current_session) : null;
  if (current !== snapshot.current_session) changed = true;

  const sessions = snapshot.today_sessions.map((s) => {
    const next = syncSession(s);
    if (next !== s) changed = true;
    return next;
  });

  return changed ? { ...snapshot, current_session: current, today_sessions: sessions } : snapshot;
}

function mergeSwitchedSessions(
  existing: FocusSessionView[],
  newSession: FocusSessionView,
  closedSession: FocusSessionView | null,
): FocusSessionView[] {
  const closedById = closedSession?.id ?? null;
  const closeAt = closedSession?.ended_at_ms ?? newSession.started_at_ms;
  let updatedClosed = false;
  let updatedNew = false;

  const next = existing.map((s) => {
    if (s.id === newSession.id) {
      updatedNew = true;
      return newSession;
    }
    if (closedById && s.id === closedById) {
      updatedClosed = true;
      return closedSession!;
    }
    if (s.ended_at_ms == null) {
      return {
        ...s,
        ended_at_ms: Math.max(s.started_at_ms, closeAt),
      };
    }
    return s;
  });

  if (closedSession && !updatedClosed && closedSession.id !== newSession.id) {
    next.push(closedSession);
  }
  if (!updatedNew) {
    next.push(newSession);
  }
  return next.sort((a, b) => a.started_at_ms - b.started_at_ms);
}

function patchTodoInFlow(flow: FlowSnapshot, saved: Todo): FlowSnapshot {
  const replace = (t: Todo) => (t.id === saved.id ? saved : t);
  return normalizeSnapshotLabels({
    ...flow,
    top3: flow.top3.map((r) => (r.todo.id === saved.id ? { ...r, todo: saved } : r)),
    rest: flow.rest.map((r) => (r.todo.id === saved.id ? { ...r, todo: saved } : r)),
    completed_today: flow.completed_today.map(replace),
    skipped_today: flow.skipped_today.map(replace),
    deferred: (flow.deferred ?? []).map(replace),
  });
}

export function queueRefresh(delay = 60) {
  clearTimeout(refreshTimer);
  const { authenticated, readOnly, shareToken, shareInvalid } = getState();
  if (readOnly) {
    if (shareToken && !shareInvalid) refreshTimer = setTimeout(() => void refreshPublicFlow(), delay);
    return;
  }
  if (authenticated) {
    refreshTimer = setTimeout(() => {
      void refreshFlow();
      if (getState().upcomingOpen) void refreshUpcoming(true);
    }, delay);
  }
}

function applySnapshot(snapshot: FlowSnapshot, extra: Partial<ReturnType<typeof getState>> = {}) {
  const normalized = normalizeSnapshotLabels(snapshot);
  lastSnapshotAt = Date.now();
  staleWhileHidden = false;
  setZone(normalized.timezone);
  setState({
    ready: true,
    notice: "",
    flow: normalized,
    pending: null,
    clockOffsetMs: normalized.now_ms - lastSnapshotAt,
    ...(normalized.settings && !getState().settingsOpen ? { flowSettings: normalized.settings } : {}),
    ...extra,
  });
  scheduleBoundaryRefresh(normalized);
}

async function refreshPublicFlow() {
  const { readOnly, shareToken } = getState();
  if (!readOnly || !shareToken) return;
  const epoch = sessionEpoch;
  inflightFlow?.abort();
  const controller = new AbortController();
  inflightFlow = controller;
  try {
    const snapshot = await apiPublic<FlowSnapshot>(`/v1/public/${encodeURIComponent(shareToken)}/flow`, controller.signal);
    if (controller.signal.aborted || epoch !== sessionEpoch) return;
    applySnapshot({ ...snapshot, read_only: true }, { shareInvalid: false });
  } catch (error) {
    if (controller.signal.aborted || epoch !== sessionEpoch) return;
    if (error instanceof ApiError && [400, 403, 404].includes(error.status)) {
      session?.abort();
      clearBoundaryRefresh();
      setState({ ready: true, shareInvalid: true, connection: "offline", flow: null });
    } else {
      setState({ notice: "暂时连不上，恢复后会自动更新。" });
      scheduleBoundaryRefresh(getState().flow);
    }
  }
}

async function refreshFlow() {
  const { authenticated, readOnly } = getState();
  if (!authenticated || readOnly) return;
  const epoch = sessionEpoch;
  inflightFlow?.abort();
  const controller = new AbortController();
  inflightFlow = controller;
  try {
    const snapshot = await api<FlowSnapshot>("/v1/flow", { signal: controller.signal });
    if (controller.signal.aborted || epoch !== sessionEpoch || !getState().authenticated) return;
    applySnapshot(snapshot);
  } catch (error) {
    if (controller.signal.aborted || epoch !== sessionEpoch || !getState().authenticated) return;
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录已过期，请重新登录。");
    } else {
      setState({ notice: "暂时连不上，恢复后会自动更新。" });
      scheduleBoundaryRefresh(getState().flow);
    }
  }
}

if (typeof document !== "undefined") {
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState !== "visible" || !isSessionActive()) return;
    if (staleWhileHidden || Date.now() - lastSnapshotAt >= FOCUS_REFRESH_COOLDOWN_MS) {
      staleWhileHidden = false;
      queueRefresh(0);
    } else {
      scheduleBoundaryRefresh(getState().flow);
    }
  });
}

if (typeof window !== "undefined") {
  window.addEventListener("focus", () => {
    if (!isSessionActive()) return;
    if (staleWhileHidden || Date.now() - lastSnapshotAt >= FOCUS_REFRESH_COOLDOWN_MS) {
      staleWhileHidden = false;
      queueRefresh(0);
    }
  });
  window.addEventListener("online", () => {
    if (!isSessionActive()) return;
    staleWhileHidden = false;
    queueRefresh(0);
  });
}

/* ── Boot ────────────────────────────────────────────────── */

export async function bootstrap() {
  const epoch = ++sessionEpoch;
  const { readOnly, shareToken } = getState();

  if (readOnly && shareToken) {
    session?.abort();
    session = new AbortController();
    setState({ authenticated: false, authChecked: true, connection: "retry", shareInvalid: false, notice: "" });
    try {
      const path = `/v1/public/${encodeURIComponent(shareToken)}`;
      const snapshot = await apiPublic<FlowSnapshot>(`${path}/flow`, session.signal);
      if (epoch !== sessionEpoch) return;
      applySnapshot({ ...snapshot, read_only: true }, { shareInvalid: false });
      const invalid = () => {
        session?.abort();
        clearBoundaryRefresh();
        setState({ shareInvalid: true, connection: "offline", flow: null });
      };
      void listen(session.signal, {
        path: `${path}/stream`,
        credentials: "omit",
        onStatus: (connection) => setState({ connection }),
        onChange: () => queueRefresh(),
        onNotFound: invalid,
        onUnauthorized: invalid,
      });
    } catch (error) {
      if (epoch !== sessionEpoch) return;
      if (error instanceof ApiError && [400, 403, 404].includes(error.status)) {
        setState({ ready: true, shareInvalid: true, connection: "offline", flow: null });
      } else {
        setState({ ready: true, connection: "offline", notice: "暂时连不上，请稍后刷新。" });
      }
    }
    return;
  }

  try {
    const snapshot = await api<FlowSnapshot>("/v1/flow");
    if (epoch !== sessionEpoch) return;
    session?.abort();
    session = new AbortController();
    applySnapshot(snapshot, { authenticated: true, authChecked: true, reloginUrl: "/auth/login", connection: "retry" });
    void listen(session.signal, {
      path: "/v1/sync/stream",
      credentials: "same-origin",
      onStatus: (connection) => setState({ connection }),
      onChange: () => queueRefresh(),
      onUnauthorized: () => expireSession("登录已过期，请重新登录。"),
    });
  } catch (error) {
    if (epoch !== sessionEpoch) return;
    const unauthorized = error instanceof ApiError && (error.status === 401 || error.status === 403);
    expireSession(unauthorized ? "请使用授权邮箱通过 Cloudflare Access 登录。" : "暂时连不上 calx，请稍后刷新。");
  }
}

export function expireSession(notice = "", reloginUrl = "/auth/login") {
  sessionEpoch++;
  session?.abort();
  inflightFlow?.abort();
  inflightUpcoming?.abort();
  clearTimeout(refreshTimer);
  clearBoundaryRefresh();
  staleWhileHidden = false;
  setState({
    authenticated: false, authChecked: true, reloginUrl, connection: "offline", ready: false, notice,
    flow: null, flowBusy: false, pending: null, sheet: null, settingsOpen: false, helpOpen: false,
    upcomingOpen: false, upcomingLoading: false, upcomingEvents: [], upcomingWorkdays: [],
    timeProfiles: null, flowSettings: null, shareLink: null, toast: null,
  });
}

export async function logout() {
  if (getState().readOnly) return;
  await flushPendingDeletes();
  let reloginUrl = "/auth/login?prompt=login";
  try {
    const reply = await api<{ ok: boolean; relogin_url?: string | null }>("/auth/logout", { method: "POST" });
    if (reply.relogin_url) reloginUrl = reply.relogin_url;
  } catch {
    // Clear local state even if the network or session already dropped.
  }
  expireSession("已退出登录。", reloginUrl);
}

/* ── State switches (the clock never stops; it only moves on) ── */

const canWrite = () => {
  const { authenticated, readOnly } = getState();
  return authenticated && !readOnly;
};

async function flowSwitch(path: string, body: Record<string, unknown>, pending: NonNullable<ReturnType<typeof getState>["pending"]>) {
  if (!canWrite() || getState().flowBusy) return;
  setState({ flowBusy: true, pending });
  try {
    const res = await api<FlowSwitchResponse>(path, { method: "POST", body, key: requestKey() });
    setState((s) => {
      if (!s.flow) return {};
      const nextFlow = normalizeSnapshotLabels({
        ...s.flow,
        current_session: res.session,
        today_sessions: mergeSwitchedSessions(s.flow.today_sessions, res.session, res.closed_session),
      });
      return { flow: nextFlow };
    });
    queueRefresh(0);
  } catch (error) {
    report(error);
  } finally {
    setState({ flowBusy: false, pending: null });
  }
}

export function startFocus(opts: { todo_id?: string | null; event_id?: string | null; label?: string | null }) {
  const body: Record<string, unknown> = {};
  if (opts.todo_id) body.todo_id = opts.todo_id;
  if (opts.event_id) body.event_id = opts.event_id;
  if (opts.label && opts.label.trim()) body.label = opts.label.trim();
  return flowSwitch("/v1/flow/start", body, { kind: "working", todoId: opts.todo_id ?? null, eventId: opts.event_id ?? null });
}

export function startRest(durationSecs = 300) {
  return flowSwitch("/v1/flow/rest", { duration_secs: durationSecs, label: "休息" }, { kind: "resting" });
}

export function switchToFree() {
  return flowSwitch("/v1/flow/free", { label: "自由时间" }, { kind: "free" });
}

export async function editFocusSession(
  sessionId: string,
  body: { started_at_ms?: number; ended_at_ms?: number },
): Promise<string | null> {
  if (!canWrite()) return "当前为只读模式";
  try {
    await api<FocusSessionView>(`/v1/flow/sessions/${encodeURIComponent(sessionId)}`, {
      method: "PATCH",
      body,
      key: requestKey(),
    });
    toast("时间已更新");
    queueRefresh(0);
    return null;
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录已过期，请重新登录。");
      return "登录已过期，请重新登录。";
    }
    return error instanceof Error ? error.message : "保存失败";
  }
}

export async function editSleepSession(
  sleepId: string,
  body: { sleep_start_ms?: number; wake_at_ms?: number },
): Promise<string | null> {
  if (!canWrite()) return "当前为只读模式";
  try {
    await api<SleepSession>(`/v1/sleep/${encodeURIComponent(sleepId)}`, {
      method: "PATCH",
      body,
      key: requestKey(),
    });
    toast("时间已更新");
    queueRefresh(0);
    return null;
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录已过期，请重新登录。");
      return "登录已过期，请重新登录。";
    }
    return error instanceof Error ? error.message : "保存失败";
  }
}

/* ── Task outcomes ───────────────────────────────────────── */

export async function completeTodo(todo: Todo) {
  if (!canWrite()) return;
  try {
    const updated = await api<Todo>(`/v1/todos/${encodeURIComponent(todo.id)}/complete`, {
      method: "POST", body: { version: todo.version }, key: requestKey(),
    });
    toast(`「${todo.title}」完成了`, async () => {
      try {
        await api(`/v1/todos/${encodeURIComponent(todo.id)}/reopen`, {
          method: "POST", body: { version: updated.version }, key: requestKey(),
        });
      } catch (err) {
        report(err);
      } finally {
        queueRefresh(0);
      }
    });
    queueRefresh(0);
  } catch (error) {
    report(error);
  }
}

export async function reopenTodo(todo: Todo) {
  if (!canWrite()) return;
  try {
    await api<Todo>(`/v1/todos/${encodeURIComponent(todo.id)}/reopen`, {
      method: "POST", body: { version: todo.version }, key: requestKey(),
    });
    toast(`「${todo.title}」已放回清单`);
    queueRefresh(0);
  } catch (error) {
    report(error);
  }
}

export async function markHabitDone(todo: Todo, done = true) {
  if (!canWrite()) return;
  try {
    await api<Todo>(`/v1/todos/${encodeURIComponent(todo.id)}/daily-done`, {
      method: "POST", body: { version: todo.version, done, date: getState().flow?.date }, key: requestKey(),
    });
    toast(done ? `「${todo.title}」今天做过了` : `「${todo.title}」放回今天的清单`);
    queueRefresh(0);
  } catch (error) {
    report(error);
  }
}

export async function markHabitSkip(todo: Todo, skip = true) {
  if (!canWrite()) return;
  try {
    await api<Todo>(`/v1/todos/${encodeURIComponent(todo.id)}/daily-skip`, {
      method: "POST", body: { version: todo.version, skip, date: getState().flow?.date }, key: requestKey(),
    });
    toast(skip ? `今天先不做「${todo.title}」` : `「${todo.title}」放回今天的清单`);
    queueRefresh(0);
  } catch (error) {
    report(error);
  }
}

export async function deferTodo(todo: Todo, untilMs: number | null) {
  if (!canWrite()) return;
  const previousUntil = todo.deferred_until_ms ?? null;
  try {
    const updated = await api<Todo>(`/v1/todos/${encodeURIComponent(todo.id)}/defer`, {
      method: "POST",
      body: { version: todo.version, until_ms: untilMs },
      key: requestKey(),
    });
    const baseDate = getState().flow?.date ?? today();
    if (untilMs != null) {
      toast(`已推迟「${todo.title}」到${deferTargetLabel(untilMs, baseDate)}`, async () => {
        try {
          await api(`/v1/todos/${encodeURIComponent(todo.id)}/defer`, {
            method: "POST",
            body: { version: updated.version, until_ms: previousUntil },
            key: requestKey(),
          });
        } catch (err) {
          report(err);
        } finally {
          queueRefresh(0);
        }
      });
    } else {
      toast(`「${todo.title}」已放回现在`);
    }
    queueRefresh(0);
  } catch (error) {
    report(error);
  }
}

/* Deferred delete (cancel is terminal on the server, so undo must happen before commit). */
const UNDO_MS = 6000;
const pendingDeletes = new Map<string, { todo: Todo; timer: ReturnType<typeof setTimeout> }>();

async function commitDelete(id: string) {
  const pending = pendingDeletes.get(id);
  if (!pending) return;
  pendingDeletes.delete(id);
  try {
    await api(`/v1/todos/${encodeURIComponent(id)}/cancel`, { method: "POST", body: { version: pending.todo.version }, key: requestKey() });
  } catch (error) {
    report(error);
  } finally {
    setState((s) => ({ hidden: s.hidden.filter((h) => h !== id) }));
    queueRefresh(0);
  }
}

export function flushPendingDeletes() {
  return Promise.all([...pendingDeletes.keys()].map((id) => {
    clearTimeout(pendingDeletes.get(id)!.timer);
    return commitDelete(id);
  }));
}

export function deleteTodo(todo: Todo) {
  if (!canWrite()) return;
  const timer = setTimeout(() => void commitDelete(todo.id), UNDO_MS);
  pendingDeletes.set(todo.id, { todo, timer });
  setState((s) => ({ hidden: [...s.hidden, todo.id] }));
  toast(`已删除「${todo.title}」`, () => {
    const pending = pendingDeletes.get(todo.id);
    if (!pending) return;
    clearTimeout(pending.timer);
    pendingDeletes.delete(todo.id);
    setState((s) => ({ hidden: s.hidden.filter((h) => h !== todo.id) }));
  });
}

addEventListener("pagehide", () => {
  if (!canWrite()) return;
  for (const [id, { todo, timer }] of pendingDeletes) {
    clearTimeout(timer);
    void fetch(`/v1/todos/${encodeURIComponent(id)}/cancel`, {
      method: "POST", keepalive: true, credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Cal-Request": "1" },
      body: JSON.stringify({ version: todo.version }),
    });
  }
  pendingDeletes.clear();
});

export function findTodo(todoId: string | null | undefined): Todo | null {
  const { flow } = getState();
  if (!flow || !todoId) return null;
  return (
    flow.top3.find((r) => r.todo.id === todoId)?.todo ??
    flow.rest.find((r) => r.todo.id === todoId)?.todo ??
    flow.completed_today.find((t) => t.id === todoId) ??
    flow.skipped_today.find((t) => t.id === todoId) ??
    (flow.deferred ?? []).find((t) => t.id === todoId) ??
    null
  );
}

/* ── Markdown sheet ──────────────────────────────────────── */

export function todoToDraft(todo?: Todo | null, overrides?: Partial<ActionItemDraft>): ActionItemDraft {
  if (!todo) {
    return {
      title: "", notes: "", important: false, urgent: false, size: "short", difficulty: "easy",
      repeat_rule: null, due_date: null, due_at_ms: null, deferred_until_ms: null,
      list_slug: "inbox", goal_id: null, tracked_item_id: null,
      inferred_fields: [],
      ...overrides,
    };
  }
  return {
    id: todo.id,
    version: todo.version,
    title: todo.title,
    notes: todo.notes ?? "",
    important: Boolean(todo.important),
    urgent: Boolean(todo.urgent),
    size: (todo.size ?? "short") as TaskSize,
    difficulty: (todo.difficulty ?? "easy") as TaskDifficulty,
    repeat_rule: todo.repeat_rule ?? null,
    due_date: todo.due_date ?? null,
    due_at_ms: todo.due_at_ms ?? null,
    deferred_until_ms: todo.deferred_until_ms ?? null,
    list_slug: todo.list_slug || "inbox",
    goal_id: todo.goal_id ?? null,
    tracked_item_id: todo.tracked_item_id ?? null,
    inferred_fields: [...(todo.inferred_fields ?? [])],
    ...overrides,
  };
}

export function openCreateSheet(overrides?: Partial<ActionItemDraft>) {
  if (!canWrite()) return;
  setState({ sheet: { mode: "create", initial: todoToDraft(null, overrides), todo: null, saving: false, error: null } });
}

export function openEditSheet(todo: Todo) {
  if (!canWrite()) return;
  setState({ sheet: { mode: "edit", initial: todoToDraft(todo), todo, saving: false, error: null } });
}

export function closeSheet() {
  setState({ sheet: null });
}

function draftToTodoPayload(draft: ActionItemDraft, isEdit: boolean): Record<string, unknown> {
  const body: Record<string, unknown> = {
    title: draft.title.trim(),
    notes: draft.notes,
    important: draft.important,
    urgent: draft.urgent,
    size: draft.size,
    difficulty: draft.difficulty,
    repeat_rule: draft.repeat_rule,
    due_date: draft.due_at_ms != null ? null : draft.due_date,
    due_at_ms: draft.due_at_ms,
    deferred_until_ms: draft.deferred_until_ms ?? null,
    list_slug: draft.list_slug?.trim() || "inbox",
    goal_id: draft.goal_id ?? null,
    tracked_item_id: draft.tracked_item_id ?? null,
    inferred_fields: draft.inferred_fields ?? [],
  };
  if (isEdit && draft.version != null) body.version = draft.version;
  return body;
}

export async function saveSheetDraft(draft: ActionItemDraft): Promise<Todo | null> {
  const { sheet } = getState();
  if (!canWrite() || !sheet) return null;
  const isEdit = sheet.mode === "edit" && Boolean(draft.id);
  setState((s) => (s.sheet ? { sheet: { ...s.sheet, saving: true, error: null } } : {}));
  try {
    const path = isEdit ? `/v1/todos/${encodeURIComponent(draft.id!)}` : "/v1/todos";
    const saved = await api<Todo>(path, { method: isEdit ? "PATCH" : "POST", body: draftToTodoPayload(draft, isEdit), key: requestKey() });
    setState((s) => ({
      sheet: null,
      flow: isEdit && s.flow ? patchTodoInFlow(s.flow, saved) : s.flow,
    }));
    toast(isEdit ? "已保存" : "已添加");
    queueRefresh(0);
    return saved;
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录已过期，请重新登录。");
      return null;
    }
    if (error instanceof ApiError && error.status === 409) queueRefresh(0);
    const message = error instanceof Error ? error.message : "保存失败";
    setState((s) => (s.sheet ? { sheet: { ...s.sheet, saving: false, error: message } } : {}));
    return null;
  }
}

export async function toggleSheetCheckbox(nextNotes: string, draft: ActionItemDraft) {
  const { sheet } = getState();
  if (!canWrite() || !sheet || sheet.mode !== "edit" || !draft.id) return;
  try {
    const updated = await api<Todo>(`/v1/todos/${encodeURIComponent(draft.id)}`, {
      method: "PATCH", body: { version: draft.version ?? sheet.initial.version, notes: nextNotes }, key: requestKey(),
    });
    setState((s) => {
      if (!s.sheet || s.sheet.initial.id !== updated.id) return {};
      return { sheet: { ...s.sheet, todo: updated, initial: { ...s.sheet.initial, version: updated.version, notes: updated.notes } } };
    });
    queueRefresh(0);
  } catch (error) {
    report(error);
  }
}

export async function startFocusFromSheet(draft: ActionItemDraft) {
  const { sheet } = getState();
  if (!canWrite() || !sheet) return;
  let todoId = draft.id;
  if (!todoId) {
    const saved = await saveSheetDraft(draft);
    if (!saved) return;
    todoId = saved.id;
  } else {
    closeSheet();
  }
  await startFocus({ todo_id: todoId });
}

export async function deleteFromSheet() {
  const { sheet } = getState();
  if (!canWrite() || !sheet?.todo) return;
  const todo = sheet.todo;
  closeSheet();
  deleteTodo(todo);
}

/* ── Settings (time windows · automation · appearance · share) */

export async function openSettings() {
  if (!canWrite()) return;
  setState({ settingsOpen: true });
  try {
    const [profiles, shareLink, flowSettings] = await Promise.all([
      api<TimeProfilesResponse>("/v1/time-profiles"),
      api<ShareLinkResponse>("/v1/share-link").catch(() => ({ enabled: false, path: null })),
      api<FlowSettings>("/v1/settings"),
    ]);
    setState({ timeProfiles: profiles, shareLink, flowSettings });
  } catch (error) {
    report(error);
  }
}

export function closeSettings() {
  setState({ settingsOpen: false });
}

/* ── Help / Guide sheet ──────────────────────────────────── */

export function openHelp() {
  setState({ helpOpen: true });
}

export function closeHelp() {
  setState({ helpOpen: false });
}

export function toggleHelp() {
  setState((s) => ({ helpOpen: !s.helpOpen }));
}

/* ── Upcoming 14-day overview ────────────────────────────── */

export async function refreshUpcoming(silent = false) {
  const { authenticated, readOnly, flow } = getState();
  if (readOnly || !authenticated) return;
  const epoch = sessionEpoch;
  inflightUpcoming?.abort();
  const controller = new AbortController();
  inflightUpcoming = controller;

  const tz = flow?.timezone || getZone();
  const fromDate = flow?.date || today();
  const toDateExclusive = addDays(fromDate, 14);
  const fromMs = instant(fromDate, "00:00", tz, true);
  const toMs = instant(toDateExclusive, "00:00", tz, true);

  if (!silent) setState({ upcomingLoading: true });
  try {
    const [eventsRes, workdaysRes] = await Promise.all([
      api<{ events: Occurrence[] }>(
        `/v1/events?from_ms=${fromMs}&to_ms=${toMs}&status=confirmed`,
        { signal: controller.signal },
      ),
      api<{ days: WorkdayItem[] }>(
        `/v1/workdays?from=${encodeURIComponent(fromDate)}&to=${encodeURIComponent(toDateExclusive)}`,
        { signal: controller.signal },
      ).catch(() => ({ days: [] as WorkdayItem[] })),
    ]);
    if (controller.signal.aborted || epoch !== sessionEpoch || !getState().authenticated) return;
    setState({
      upcomingLoading: false,
      upcomingEvents: eventsRes.events ?? [],
      upcomingWorkdays: workdaysRes.days ?? [],
    });
  } catch (error) {
    if (controller.signal.aborted || epoch !== sessionEpoch || !getState().authenticated) return;
    setState({ upcomingLoading: false });
    if (!silent) report(error);
  }
}

export function openUpcoming() {
  if (!canWrite()) return;
  setState({ upcomingOpen: true });
  void refreshUpcoming(false);
}

export function closeUpcoming() {
  inflightUpcoming?.abort();
  setState({ upcomingOpen: false, upcomingLoading: false });
}

export function toggleUpcoming() {
  if (getState().upcomingOpen) closeUpcoming();
  else openUpcoming();
}

export async function saveTimeProfiles(dayType: TimeProfileDayType, profiles: TimeProfileInput[]): Promise<string | null> {
  if (!canWrite()) return "当前为只读模式";
  try {
    const updated = await api<TimeProfilesResponse>("/v1/time-profiles", {
      method: "PUT", body: { day_type: dayType, profiles }, key: requestKey(),
    });
    setState({ timeProfiles: updated });
    toast(dayType === "workday" ? "工作日时段已保存" : "休息日时段已保存");
    queueRefresh(0);
    return null;
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录已过期，请重新登录。");
      return null;
    }
    return error instanceof Error ? error.message : "保存失败";
  }
}

export async function saveFlowSettings(input: FlowSettingsInput): Promise<string | null> {
  if (!canWrite()) return "当前为只读模式";
  try {
    const updated = await api<FlowSettings>("/v1/settings", {
      method: "PUT",
      body: input,
      key: requestKey(),
    });
    setState((s) => ({
      flowSettings: updated,
      flow: s.flow ? { ...s.flow, settings: updated } : s.flow,
    }));
    toast("自动化设置已保存");
    queueRefresh(0);
    return null;
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录已过期，请重新登录。");
      return null;
    }
    return error instanceof Error ? error.message : "保存失败";
  }
}

/* ── Agent proposals ─────────────────────────────────────── */

export async function actOnProposal(kind: "event" | "todo", item: CalEvent | Todo, action: "confirm" | "dismiss") {
  if (!canWrite()) return;
  setState((s) => ({
    flow: s.flow
      ? {
          ...s.flow,
          pending_proposals: {
            events: kind === "event" ? s.flow.pending_proposals.events.filter((e) => e.id !== item.id) : s.flow.pending_proposals.events,
            todos: kind === "todo" ? s.flow.pending_proposals.todos.filter((t) => t.id !== item.id) : s.flow.pending_proposals.todos,
          },
        }
      : s.flow,
  }));
  try {
    await api(`/v1/${kind === "event" ? "events" : "todos"}/${encodeURIComponent(item.id)}/${action}`, {
      method: "POST", body: { version: item.version }, key: `cal-web:${action}:${kind}:${item.id}:${item.version}`,
    });
    toast(action === "confirm" ? `已收下「${item.title}」` : `已忽略「${item.title}」`);
  } catch (error) {
    report(error);
  } finally {
    queueRefresh(0);
  }
}

/* ── Feedback ────────────────────────────────────────────── */

let toastTimer: ReturnType<typeof setTimeout> | undefined;
export function toast(message: string, undo?: () => void) {
  clearTimeout(toastTimer);
  const id = Date.now();
  setState({ toast: { id, message, undo } });
  toastTimer = setTimeout(() => {
    if (getState().toast?.id === id) setState({ toast: null });
  }, undo ? UNDO_MS : 3000);
}

function report(error: unknown) {
  if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
    expireSession("登录已过期，请重新登录。");
    return;
  }
  toast(error instanceof Error ? error.message : "操作没有成功");
  if (error instanceof ApiError && error.status === 409) queueRefresh(0);
}
