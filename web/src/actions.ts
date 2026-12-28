import { api, apiPublic, ApiError, listen, requestKey } from "./api";
import { getState, setState } from "./store";
import type {
  ActionItemDraft,
  CalEvent,
  EditorState,
  Ev,
  EventDraft,
  FlowSnapshot,
  FlowSwitchResponse,
  Goal,
  Mode,
  ShareLinkResponse,
  SidebarTab,
  Surface,
  TaskDifficulty,
  TaskSize,
  TimeProfileDayType,
  TimeProfileInput,
  TimeProfilesResponse,
  Todo,
  TodoDraft,
  TrackedItem,
  TrackedItemDetail,
  TrackedUpdate,
  Workday,
} from "./types";
import {
  addDays, addMonths, daysFrom, instant, monday, monthStart, setZone, today, toEv, getZone,
} from "./time";

/* ── Data window ─────────────────────────────────────────── */

export const windowKey = (day: string) => monthStart(day);
export const gridDays = (day: string) => daysFrom(monday(monthStart(day)), 42);

export function visibleDays(day: string, mode: Mode) {
  if (mode === "month") return gridDays(day);
  if (mode === "week") return daysFrom(monday(day), 7);
  return [day];
}

let session: AbortController | null = null;
let inflightFlow: AbortController | null = null;
let inflight: AbortController | null = null;
let detailInflight: AbortController | null = null;
let detailInflightKey = "";
let refreshTimer: ReturnType<typeof setTimeout> | undefined;
let publicRefreshTimer: ReturnType<typeof setTimeout> | undefined;
let highlightTimer: ReturnType<typeof setTimeout> | undefined;
let sessionEpoch = 0;

export function queueRefresh(delay = 60) {
  clearTimeout(refreshTimer);
  const { authenticated, readOnly } = getState();
  if (readOnly) {
    queuePublicFlowRefresh(delay);
    return;
  }
  if (authenticated) {
    refreshTimer = setTimeout(() => {
      void refreshFlow();
      void refreshSecondary();
    }, delay);
  }
}

export function queuePublicFlowRefresh(delay = 60) {
  clearTimeout(publicRefreshTimer);
  const { readOnly, shareToken, shareInvalid } = getState();
  if (!readOnly || !shareToken || shareInvalid) return;
  publicRefreshTimer = setTimeout(() => void refreshPublicFlow(), delay);
}

async function refreshPublicFlow() {
  const { readOnly, shareToken } = getState();
  if (!readOnly || !shareToken) return;
  const epoch = sessionEpoch;
  inflightFlow?.abort();
  const controller = new AbortController();
  inflightFlow = controller;
  try {
    const snapshot = await apiPublic<FlowSnapshot>(
      `/v1/public/${encodeURIComponent(shareToken)}/flow`,
      controller.signal,
    );
    if (controller.signal.aborted || epoch !== sessionEpoch) return;
    setZone(snapshot.timezone);
    setState({
      ready: true,
      shareInvalid: false,
      notice: "",
      flow: { ...snapshot, read_only: true },
      clockOffsetMs: snapshot.now_ms - Date.now(),
      day: snapshot.date,
      mini: monthStart(snapshot.date),
    });
  } catch (error) {
    if (controller.signal.aborted || epoch !== sessionEpoch) return;
    if (error instanceof ApiError && (error.status === 404 || error.status === 403 || error.status === 400)) {
      session?.abort();
      setState({
        ready: true,
        shareInvalid: true,
        connection: "offline",
        flow: null,
        notice: "此共享链接无效或已失效。",
      });
    } else {
      setState({ notice: "暂时无法读取共享视图，连接恢复后会自动更新。" });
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
    setZone(snapshot.timezone);
    setState({
      ready: true,
      notice: "",
      flow: snapshot,
      clockOffsetMs: snapshot.now_ms - Date.now(),
    });
  } catch (error) {
    if (controller.signal.aborted || epoch !== sessionEpoch || !getState().authenticated) return;
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录会话已到期，请重新登录。");
    } else {
      setState({ notice: "暂时无法刷新此刻视图，连接恢复后会自动更新。" });
    }
  }
}

async function refreshSecondary() {
  const { authenticated, readOnly, day, selectedGoalId, selectedTrackingId } = getState();
  if (!authenticated || readOnly) return;
  const epoch = sessionEpoch;
  inflight?.abort();
  const controller = new AbortController();
  inflight = controller;
  const key = windowKey(day);
  const days = gridDays(day);
  const options = { signal: controller.signal };
  try {
    const from = instant(addDays(days[0], -1), "00:00", getZone(), true);
    const to = instant(addDays(days[41], 2), "00:00", getZone(), true);
    const now = Date.now();
    const [agenda, upcoming, todos, eventProposals, todoProposals, goalsResp, trackingResp, workdayResp] = await Promise.all([
      api<{ events: CalEvent[] }>(`/v1/agenda?from_ms=${from}&to_ms=${to}&include_todos=0`, options),
      api<{ events: CalEvent[] }>(`/v1/agenda?from_ms=${now - 43_200_000}&to_ms=${now + 172_800_000}&include_todos=0`, options),
      api<{ todos: Todo[] }>("/v1/todos", options),
      api<{ events: CalEvent[] }>("/v1/events?status=tentative", options),
      api<{ todos: Todo[] }>("/v1/todos?status=tentative", options),
      api<{ goals: Goal[] }>("/v1/goals?status=all", options),
      api<{ items: TrackedItem[] }>("/v1/tracking?status=all", options),
      api<{ days: Workday[] }>("/v1/workdays", options),
    ]);
    if (controller.signal.aborted || epoch !== sessionEpoch || !getState().authenticated) return;

    const goals = goalsResp.goals;
    const trackedItems = trackingResp.items.filter((t) => t.status !== "cancelled");
    const nextGoalId =
      selectedGoalId && goals.some((g) => g.id === selectedGoalId)
        ? selectedGoalId
        : (goals.find((g) => g.status === "active") ?? goals[0] ?? null)?.id ?? null;
    const nextTrackingId =
      selectedTrackingId && trackedItems.some((t) => t.id === selectedTrackingId)
        ? selectedTrackingId
        : (trackedItems.find((t) => t.status === "active") ?? trackedItems[0] ?? null)?.id ?? null;

    const prevDetail = getState().trackingDetail;
    const nextTrackingItem = nextTrackingId
      ? trackedItems.find((t) => t.id === nextTrackingId) ?? null
      : null;
    const detailUpToDate = Boolean(
      prevDetail &&
        nextTrackingItem &&
        prevDetail.id === nextTrackingItem.id &&
        prevDetail.version === nextTrackingItem.version &&
        prevDetail.update_count === nextTrackingItem.update_count &&
        prevDetail.updated_at_ms === nextTrackingItem.updated_at_ms,
    );

    setState({
      ready: true,
      loadedKey: key,
      notice: "",
      events: agenda.events.map(toEv),
      upcoming: upcoming.events.map(toEv),
      todos: todos.todos.filter((todo) => (todo.status === "todo" || todo.status === "done") && !pendingDeletes.has(todo.id)),
      goals,
      trackedItems,
      selectedGoalId: nextGoalId,
      selectedTrackingId: nextTrackingId,
      trackingDetail: nextTrackingId ? prevDetail : null,
      eventProposals: eventProposals.events.map(toEv),
      todoProposals: todoProposals.todos,
      workdays: Object.fromEntries(workdayResp.days.map((d) => [d.date, d])),
    });

    if (nextTrackingId && !detailUpToDate) {
      void loadTrackingDetail(nextTrackingId);
    }
  } catch (error) {
    if (controller.signal.aborted || epoch !== sessionEpoch || !getState().authenticated) return;
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录会话已到期，请重新登录。");
    } else if (getState().surface !== "flow") {
      setState({ notice: "暂时无法读取日历，连接恢复后会重新加载。" });
    }
  }
}

/* ── Session & Boot ──────────────────────────────────────── */

export async function bootstrap() {
  const epoch = ++sessionEpoch;
  const { readOnly, shareToken } = getState();

  /* 100% Read-Only Public Share Mode: skip ALL authenticated routes */
  if (readOnly && shareToken) {
    session?.abort();
    session = new AbortController();
    setState({
      surface: "flow",
      authenticated: false,
      authChecked: true,
      connection: "retry",
      shareInvalid: false,
      notice: "",
    });
    try {
      const snapshot = await apiPublic<FlowSnapshot>(
        `/v1/public/${encodeURIComponent(shareToken)}/flow`,
        session.signal,
      );
      if (epoch !== sessionEpoch) return;
      setZone(snapshot.timezone);
      setState({
        ready: true,
        shareInvalid: false,
        flow: { ...snapshot, read_only: true },
        clockOffsetMs: snapshot.now_ms - Date.now(),
        day: snapshot.date,
        mini: monthStart(snapshot.date),
        notice: "",
      });
      void listen(session.signal, {
        path: `/v1/public/${encodeURIComponent(shareToken)}/stream`,
        credentials: "omit",
        onStatus: (connection) => setState({ connection }),
        onChange: () => queuePublicFlowRefresh(),
        onNotFound: () => {
          session?.abort();
          setState({ shareInvalid: true, connection: "offline", flow: null });
        },
        onUnauthorized: () => {
          session?.abort();
          setState({ shareInvalid: true, connection: "offline", flow: null });
        },
      });
    } catch (error) {
      if (epoch !== sessionEpoch) return;
      if (error instanceof ApiError && (error.status === 404 || error.status === 403 || error.status === 400)) {
        setState({
          ready: true,
          shareInvalid: true,
          connection: "offline",
          flow: null,
          notice: "此共享链接无效或已失效。",
        });
      } else {
        setState({
          ready: true,
          connection: "offline",
          notice: "暂时无法连接共享视图，请刷新重试。",
        });
      }
    }
    return;
  }

  /* Authenticated Owner Mode */
  try {
    const snapshot = await api<FlowSnapshot>("/v1/flow");
    if (epoch !== sessionEpoch) return;
    setZone(snapshot.timezone);
    session?.abort();
    session = new AbortController();
    setState({
      authenticated: true,
      authChecked: true,
      ready: true,
      reloginUrl: "/auth/login",
      connection: "retry",
      flow: snapshot,
      clockOffsetMs: snapshot.now_ms - Date.now(),
      day: snapshot.date || today(),
      mini: monthStart(snapshot.date || today()),
      notice: "",
    });
    void refreshSecondary();
    void listen(session.signal, {
      path: "/v1/sync/stream",
      credentials: "same-origin",
      onStatus: (connection) => setState({ connection }),
      onChange: () => queueRefresh(),
      onUnauthorized: () => expireSession("登录会话已到期，请重新登录。"),
    });
  } catch (error) {
    if (epoch !== sessionEpoch) return;
    const unauthorized = error instanceof ApiError && (error.status === 401 || error.status === 403);
    expireSession(
      unauthorized ? "请使用授权邮箱通过 Cloudflare Access 登录。" : "暂时无法连接 calx，请刷新重试。",
      "/auth/login",
    );
  }
}

export function expireSession(notice = "", reloginUrl = "/auth/login") {
  sessionEpoch++;
  session?.abort();
  inflightFlow?.abort();
  inflight?.abort();
  detailInflight?.abort();
  detailInflightKey = "";
  clearTimeout(refreshTimer);
  clearTimeout(publicRefreshTimer);
  clearTimeout(highlightTimer);
  setState({
    authenticated: false, authChecked: true, reloginUrl,
    connection: "offline", ready: false, loadedKey: "", notice,
    flow: null, flowBusy: false, selectedFlowTodoId: null,
    sheet: null, timeProfileSheetOpen: false, timeProfiles: null, shareLink: null,
    events: [], upcoming: [], todos: [], goals: [], trackedItems: [],
    selectedGoalId: null, selectedTrackingId: null, selectedTodoId: null, trackingDetail: null, trackingLoading: false,
    eventProposals: [], todoProposals: [],
    editor: null, card: null, inboxOpen: false, toast: null,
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
  expireSession("已退出登录，重新进入需再次验证。", reloginUrl);
}

/* ── Flow Execution Actions ──────────────────────────────── */

export function findFlowTodo(todoId: string): Todo | null {
  const { flow, todos } = getState();
  if (flow) {
    const fromTop = flow.top3.find((r) => r.todo.id === todoId)?.todo;
    if (fromTop) return fromTop;
    const fromRest = flow.rest.find((r) => r.todo.id === todoId)?.todo;
    if (fromRest) return fromRest;
    const fromDone = flow.completed_today.find((t) => t.id === todoId);
    if (fromDone) return fromDone;
    const fromSkipped = flow.skipped_today.find((t) => t.id === todoId);
    if (fromSkipped) return fromSkipped;
  }
  return todos.find((t) => t.id === todoId) ?? null;
}

export function selectFlowTodo(todoId: string | null) {
  setState({ selectedFlowTodoId: todoId });
}

export async function startFocus(opts: { todo_id?: string | null; event_id?: string | null; label?: string | null }) {
  const { authenticated, readOnly, flowBusy } = getState();
  if (!authenticated || readOnly || flowBusy) return;
  setState({ flowBusy: true });
  try {
    const body: Record<string, unknown> = {};
    if (opts.todo_id) body.todo_id = opts.todo_id;
    if (opts.event_id) body.event_id = opts.event_id;
    if (opts.label && opts.label.trim()) body.label = opts.label.trim();
    const res = await api<FlowSwitchResponse>("/v1/flow/start", {
      method: "POST",
      body,
      key: requestKey(),
    });
    setState((s) => ({
      flowBusy: false,
      selectedFlowTodoId: opts.todo_id ?? s.selectedFlowTodoId,
      flow: s.flow ? { ...s.flow, current_session: res.session } : s.flow,
    }));
    queueRefresh(0);
  } catch (error) {
    setState({ flowBusy: false });
    report(error);
  }
}

export async function startRest(durationSecs = 300, label = "休息") {
  const { authenticated, readOnly, flowBusy } = getState();
  if (!authenticated || readOnly || flowBusy) return;
  setState({ flowBusy: true });
  try {
    const res = await api<FlowSwitchResponse>("/v1/flow/rest", {
      method: "POST",
      body: { duration_secs: durationSecs, label },
      key: requestKey(),
    });
    setState((s) => ({
      flowBusy: false,
      flow: s.flow ? { ...s.flow, current_session: res.session } : s.flow,
    }));
    queueRefresh(0);
  } catch (error) {
    setState({ flowBusy: false });
    report(error);
  }
}

export async function switchToFree(label = "自由时间") {
  const { authenticated, readOnly, flowBusy } = getState();
  if (!authenticated || readOnly || flowBusy) return;
  setState({ flowBusy: true });
  try {
    const res = await api<FlowSwitchResponse>("/v1/flow/free", {
      method: "POST",
      body: { label },
      key: requestKey(),
    });
    setState((s) => ({
      flowBusy: false,
      flow: s.flow ? { ...s.flow, current_session: res.session } : s.flow,
    }));
    queueRefresh(0);
  } catch (error) {
    setState({ flowBusy: false });
    report(error);
  }
}

export async function completeFlowTodo(todo: Todo) {
  const { authenticated, readOnly } = getState();
  if (!authenticated || readOnly) return;
  try {
    const updated = await api<Todo>(`/v1/todos/${encodeURIComponent(todo.id)}/complete`, {
      method: "POST",
      body: { version: todo.version },
      key: requestKey(),
    });
    toast(`已完成「${todo.title}」`, async () => {
      try {
        await api(`/v1/todos/${encodeURIComponent(todo.id)}/reopen`, {
          method: "POST",
          body: { version: updated.version },
          key: requestKey(),
        });
        toast("已撤回完成");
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

export async function markHabitDailyDone(todo: Todo, done = true) {
  const { authenticated, readOnly, flow } = getState();
  if (!authenticated || readOnly) return;
  try {
    await api<Todo>(`/v1/todos/${encodeURIComponent(todo.id)}/daily-done`, {
      method: "POST",
      body: { version: todo.version, done, date: flow?.date },
      key: requestKey(),
    });
    toast(done ? `「${todo.title}」今日已完成` : `已撤回「${todo.title}」今日完成`);
    queueRefresh(0);
  } catch (error) {
    report(error);
  }
}

export async function markHabitDailySkip(todo: Todo, skip = true) {
  const { authenticated, readOnly, flow } = getState();
  if (!authenticated || readOnly) return;
  try {
    await api<Todo>(`/v1/todos/${encodeURIComponent(todo.id)}/daily-skip`, {
      method: "POST",
      body: { version: todo.version, skip, date: flow?.date },
      key: requestKey(),
    });
    toast(skip ? `已跳过今日「${todo.title}」` : `已恢复今日「${todo.title}」`);
    queueRefresh(0);
  } catch (error) {
    report(error);
  }
}

/* ── MarkdownSheet Actions ───────────────────────────────── */

export function todoToDraft(todo?: Todo | null, overrides?: Partial<ActionItemDraft>): ActionItemDraft {
  if (!todo) {
    return {
      title: "",
      notes: "",
      important: false,
      urgent: false,
      size: "short",
      difficulty: "easy",
      repeat_rule: null,
      due_date: null,
      due_at_ms: null,
      list_slug: "inbox",
      goal_id: null,
      tracked_item_id: null,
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
    list_slug: todo.list_slug || "inbox",
    goal_id: todo.goal_id ?? null,
    tracked_item_id: todo.tracked_item_id ?? null,
    ...overrides,
  };
}

export function openCreateSheet(overrides?: Partial<ActionItemDraft>) {
  const { authenticated, readOnly } = getState();
  if (!authenticated || readOnly) return;
  setState({
    sheet: {
      mode: "create",
      initial: todoToDraft(null, overrides),
      todo: null,
      saving: false,
      error: null,
    },
    card: null,
    inboxOpen: false,
  });
}

export function openEditSheet(todo: Todo) {
  const { authenticated, readOnly } = getState();
  if (!authenticated || readOnly) return;
  setState({
    selectedFlowTodoId: todo.id,
    sheet: {
      mode: "edit",
      initial: todoToDraft(todo),
      todo,
      saving: false,
      error: null,
    },
    card: null,
    inboxOpen: false,
  });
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
    list_slug: draft.list_slug?.trim() || "inbox",
    goal_id: draft.goal_id ?? null,
    tracked_item_id: draft.tracked_item_id ?? null,
  };
  if (isEdit && draft.version != null) {
    body.version = draft.version;
  }
  return body;
}

export async function saveSheetDraft(draft: ActionItemDraft): Promise<Todo | null> {
  const { authenticated, readOnly, sheet } = getState();
  if (!authenticated || readOnly || !sheet) return null;
  const isEdit = sheet.mode === "edit" && Boolean(draft.id);
  setState((s) => (s.sheet ? { sheet: { ...s.sheet, saving: true, error: null } } : {}));
  try {
    const path = isEdit ? `/v1/todos/${encodeURIComponent(draft.id!)}` : "/v1/todos";
    const saved = await api<Todo>(path, {
      method: isEdit ? "PATCH" : "POST",
      body: draftToTodoPayload(draft, isEdit),
      key: requestKey(),
    });
    setState({ sheet: null, selectedFlowTodoId: saved.id });
    toast(isEdit ? "事项已保存" : "事项已创建");
    queueRefresh(0);
    return saved;
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录会话已到期，请重新登录。");
      return null;
    }
    if (error instanceof ApiError && error.status === 409) queueRefresh(0);
    const message = error instanceof Error ? error.message : "保存失败";
    setState((s) => (s.sheet ? { sheet: { ...s.sheet, saving: false, error: message } } : {}));
    return null;
  }
}

export async function toggleSheetCheckbox(nextNotes: string, draft: ActionItemDraft) {
  const { authenticated, readOnly, sheet } = getState();
  if (!authenticated || readOnly || !sheet || sheet.mode !== "edit" || !draft.id) return;
  try {
    const updated = await api<Todo>(`/v1/todos/${encodeURIComponent(draft.id)}`, {
      method: "PATCH",
      body: {
        version: draft.version ?? sheet.initial.version,
        notes: nextNotes,
      },
      key: requestKey(),
    });
    setState((s) => {
      if (!s.sheet || s.sheet.initial.id !== updated.id) return {};
      return {
        sheet: {
          ...s.sheet,
          todo: updated,
          initial: {
            ...s.sheet.initial,
            version: updated.version,
            notes: updated.notes,
          },
        },
      };
    });
    queueRefresh(0);
  } catch (error) {
    report(error);
  }
}

export async function startFocusFromSheet(draft: ActionItemDraft) {
  const { authenticated, readOnly, sheet } = getState();
  if (!authenticated || readOnly || !sheet) return;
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
  const { authenticated, readOnly, sheet } = getState();
  if (!authenticated || readOnly || !sheet?.todo) return;
  const todo = sheet.todo;
  closeSheet();
  deleteTodo(todo);
}

/* ── TimeProfile & Share Link Sheet ──────────────────────── */

export async function openTimeProfileSheet() {
  const { authenticated, readOnly } = getState();
  if (!authenticated || readOnly) return;
  setState({ timeProfileSheetOpen: true });
  try {
    const [profiles, shareLink] = await Promise.all([
      api<TimeProfilesResponse>("/v1/time-profiles"),
      api<ShareLinkResponse>("/v1/share-link").catch(() => ({ enabled: false, path: null })),
    ]);
    setState({ timeProfiles: profiles, shareLink });
  } catch (error) {
    report(error);
  }
}

export function closeTimeProfileSheet() {
  setState({ timeProfileSheetOpen: false });
}

export async function saveTimeProfiles(
  dayType: TimeProfileDayType,
  profiles: TimeProfileInput[],
): Promise<string | null> {
  const { authenticated, readOnly } = getState();
  if (!authenticated || readOnly) return "当前为只读模式";
  try {
    const updated = await api<TimeProfilesResponse>("/v1/time-profiles", {
      method: "PUT",
      body: { day_type: dayType, profiles },
      key: requestKey(),
    });
    setState({ timeProfiles: updated });
    toast(dayType === "workday" ? "工作日时段已保存" : "休息日时段已保存");
    queueRefresh(0);
    return null;
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录会话已到期，请重新登录。");
      return null;
    }
    return error instanceof Error ? error.message : "保存时段失败";
  }
}

/* ── Navigation & Workspace Surfaces ─────────────────────── */

export function selectDay(day: string, direction = 0) {
  if (getState().readOnly) return;
  const current = getState();
  if (!direction && day !== current.day) direction = day > current.day ? 1 : -1;
  setState({ day, mini: monthStart(day), direction, surface: "calendar", card: null });
  if (windowKey(day) !== current.loadedKey) queueRefresh(0);
}

export function step(delta: number) {
  if (getState().readOnly) return;
  const { day, mode, surface } = getState();
  if (surface !== "calendar") setState({ surface: "calendar" });
  const next = mode === "month" ? addMonths(day, delta) : addDays(day, delta * (mode === "week" ? 7 : 1));
  selectDay(next, delta);
}

export const goToday = () => selectDay(today());
export const setMode = (mode: Mode) => {
  if (getState().readOnly) return;
  setState({ mode, surface: "calendar", direction: 0, card: null });
};
export const setSurface = (surface: Surface) => {
  if (getState().readOnly && surface !== "flow") return;
  setState((s) => ({
    surface,
    card: null,
    sidebarTab:
      surface === "goals"
        ? "goals"
        : surface === "tracking"
        ? "tracking"
        : surface === "todos"
        ? "todos"
        : s.sidebarTab,
  }));
};
export const setSidebarTab = (sidebarTab: SidebarTab) => setState({ sidebarTab });

export function inspectGoal(goalId: string, openFullPanel = true) {
  if (getState().readOnly) return;
  setState((s) => ({
    selectedGoalId: goalId,
    sidebarTab: "goals",
    surface: openFullPanel ? "goals" : s.surface,
    card: null,
  }));
}

export function inspectTracking(itemId: string, openFullPanel = true) {
  if (getState().readOnly) return;
  setState((s) => ({
    selectedTrackingId: itemId,
    sidebarTab: "tracking",
    surface: openFullPanel ? "tracking" : s.surface,
    card: null,
  }));
  void loadTrackingDetail(itemId);
}

export function inspectTodo(todoId: string) {
  if (getState().readOnly) return;
  clearTimeout(highlightTimer);
  const mobile = typeof window !== "undefined" && window.matchMedia("(max-width: 860px)").matches;
  setState((s) => ({
    selectedTodoId: todoId,
    sidebarTab: "todos",
    surface: mobile ? "todos" : s.surface,
    card: null,
  }));
  highlightTimer = setTimeout(() => {
    if (getState().selectedTodoId === todoId) {
      setState({ selectedTodoId: null });
    }
  }, 2600);
}

export function inspectEvent(event: Ev) {
  if (getState().readOnly) return;
  selectDay(event.start.date);
  const reveal = () => {
    const node =
      document.querySelector<HTMLElement>(`[data-key="${CSS.escape(event.key)}"]`) ??
      document.querySelector<HTMLElement>(`[data-key^="${CSS.escape(event.id)}"]`);
    if (node) {
      node.scrollIntoView({ block: "center", behavior: "smooth" });
      return true;
    }
    return false;
  };
  setTimeout(() => {
    if (!reveal()) setTimeout(reveal, 280);
  }, 120);
}

export async function inspectEventById(eventId: string) {
  if (getState().readOnly) return;
  const { events, eventProposals } = getState();
  const baseId = eventId.includes(":") ? eventId.split(":")[0] : eventId;
  const occMs = eventId.includes(":") ? Number(eventId.split(":")[1]) : NaN;
  const existing =
    events.find((e) => e.key === eventId || e.id === eventId) ??
    eventProposals.find((e) => e.key === eventId || e.id === eventId) ??
    (baseId !== eventId ? events.find((e) => e.id === baseId) : undefined);
  if (existing) {
    inspectEvent(existing);
    return;
  }
  try {
    const remote = await api<CalEvent>(`/v1/events/${encodeURIComponent(baseId)}`);
    if (remote.status === "cancelled" || remote.status === "dismissed") {
      toast("关联的日程已取消或删除");
      return;
    }
    if (Number.isFinite(occMs) && !remote.all_day) {
      const duration = Math.max(0, remote.end_at_ms - remote.start_at_ms);
      inspectEvent(
        toEv({
          ...remote,
          occurrence_id: eventId,
          start_at_ms: occMs,
          end_at_ms: occMs + duration,
        }),
      );
      return;
    }
    inspectEvent(toEv(remote));
  } catch {
    toast("未找到关联的日程");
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
  }, undo ? 8000 : 3200);
}

const report = (error: unknown) => {
  if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
    expireSession("登录会话已到期，请重新登录。");
    return;
  }
  toast(error instanceof Error ? error.message : "操作失败");
  if (error instanceof ApiError && error.status === 409) queueRefresh(0);
};

/* ── Editing ─────────────────────────────────────────────── */

export function openEditor(editor: EditorState) {
  if (!getState().authenticated || getState().readOnly) return;
  setState({ editor, card: null, inboxOpen: false });
}

export async function openEventEditor(event: CalEvent | null, draft?: EventDraft, confirm = false) {
  if (!getState().authenticated || getState().readOnly) return;
  let item = event;
  if (item?.rrule) {
    try {
      item = await api<CalEvent>(`/v1/events/${encodeURIComponent(item.id)}`);
    } catch (error) {
      report(error);
      return;
    }
  }
  openEditor({ kind: "event", item, draft, confirm });
}

export function openTodoEditor(item: Todo | null, draft?: TodoDraft) {
  if (!getState().authenticated || getState().readOnly) return;
  if (item) {
    openEditSheet(item);
  } else {
    openCreateSheet({
      due_date: draft?.due_date ?? null,
      list_slug: draft?.list_slug ?? "inbox",
      goal_id: draft?.goal_id ?? null,
      tracked_item_id: draft?.tracked_item_id ?? null,
    });
  }
}

export function closeEditor() {
  (document.activeElement as HTMLElement | null)?.blur();
  setState({ editor: null });
}

const resource = (kind: "event" | "todo" | "tracking", id?: string) => {
  const seg = kind === "event" ? "events" : kind === "todo" ? "todos" : "tracking";
  return `/v1/${seg}${id ? `/${encodeURIComponent(id)}` : ""}`;
};

export async function submitEditor(body: Record<string, unknown>, key: string): Promise<string | null> {
  const { editor, authenticated, readOnly } = getState();
  if (!editor || !authenticated || readOnly) return null;
  try {
    const { kind, item } = editor;
    if (kind === "event" && editor.confirm && item) {
      const { version, ...patch } = body;
      await api(resource("event", item.id) + "/confirm", { method: "POST", key, body: { version, patch } });
      toast("提案已确认");
    } else {
      await api(resource(kind, item?.id), { method: item ? "PATCH" : "POST", key, body });
      toast(kind === "event" ? "日程已保存" : "待办已保存");
    }
    closeEditor();
    queueRefresh(0);
    return null;
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      expireSession("登录会话已到期，请重新登录。");
      return null;
    }
    if (error instanceof ApiError && error.status === 409) queueRefresh(0);
    return error instanceof Error ? error.message : "保存失败";
  }
}

export async function cancelEvent(event: CalEvent) {
  if (!getState().authenticated || getState().readOnly) return;
  const path = resource("event", event.id);
  try {
    const result = await api<CalEvent>(path + "/cancel", { method: "POST", key: requestKey(), body: { version: event.version } });
    setState((s) => ({ editor: null, card: null, events: s.events.filter((e) => e.id !== event.id) }));
    toast("日程已删除", async () => {
      try {
        await api(path + "/restore", {
          method: "POST", body: { version: result.version },
          key: `cal-web:restore:${result.id}:${result.version}`,
        });
        toast("日程已恢复");
      } catch (error) {
        report(error);
      } finally {
        queueRefresh(0);
      }
    });
    queueRefresh(0);
  } catch (error) {
    report(error);
  }
}

export async function resizeEvent(event: Ev, dStart: number, dEnd: number) {
  if (!getState().authenticated || getState().readOnly || (!dStart && !dEnd)) return;
  const shift = (list: Ev[]) => list.map((e) => (e.id === event.id
    ? toEv({ ...e, start_at_ms: e.start_at_ms + dStart, end_at_ms: e.end_at_ms + dEnd })
    : e));
  setState((s) => ({ card: null, events: shift(s.events), upcoming: shift(s.upcoming) }));
  try {
    const base = event.rrule ? await api<CalEvent>(resource("event", event.id)) : event;
    await api(resource("event", event.id), {
      method: "PATCH", key: requestKey(),
      body: { version: base.version, start_at_ms: base.start_at_ms + dStart, end_at_ms: base.end_at_ms + dEnd, start_date: null, end_date: null },
    });
    toast(event.rrule ? "整个重复系列的时间已调整" : "时间已调整");
  } catch (error) {
    report(error);
  } finally {
    queueRefresh(0);
  }
}

/* ── Todos ───────────────────────────────────────────────── */

export async function toggleTodo(todo: Todo) {
  if (!getState().authenticated || getState().readOnly) return;
  const done = todo.status === "done";
  setState((s) => ({
    todos: s.todos.map((t) => t.id === todo.id
      ? { ...t, status: done ? "todo" : "done", completed_at_ms: done ? null : Date.now() } : t),
  }));
  try {
    await api(resource("todo", todo.id) + (done ? "/reopen" : "/complete"), { method: "POST", body: { version: todo.version } });
  } catch (error) {
    report(error);
  } finally {
    queueRefresh(0);
  }
}

export async function quickAddTodo(
  title: string,
  extra?: {
    due_date?: string | null;
    due_at_ms?: number | null;
    list_slug?: string;
    parent_id?: string | null;
    goal_id?: string | null;
    tracked_item_id?: string | null;
    priority?: number;
  },
) {
  if (!getState().authenticated || getState().readOnly || !title.trim()) return false;
  try {
    await api(resource("todo"), { method: "POST", key: requestKey(), body: { title: title.trim(), ...extra } });
    queueRefresh(0);
    return true;
  } catch (error) {
    report(error);
    return false;
  }
}

export async function scheduleTodo(todo: Todo, due: { due_date: string | null; due_at_ms: number | null }) {
  if (!getState().authenticated || getState().readOnly) return;
  setState((s) => ({ todos: s.todos.map((t) => (t.id === todo.id ? { ...t, ...due } : t)), draggingTodo: null }));
  try {
    await api(resource("todo", todo.id), { method: "PATCH", body: { version: todo.version, ...due } });
    toast(`「${todo.title}」已排期`);
  } catch (error) {
    report(error);
  } finally {
    queueRefresh(0);
  }
}

/* ── Deleting todos (undoable) ───────────────────────────── */

const UNDO_MS = 8000;
const pendingDeletes = new Map<string, { todo: Todo; timer: ReturnType<typeof setTimeout> }>();

async function commitDelete(id: string) {
  const pending = pendingDeletes.get(id);
  if (!pending || !getState().authenticated || getState().readOnly) return;
  pendingDeletes.delete(id);
  try {
    await api(resource("todo", id) + "/cancel", { method: "POST", body: { version: pending.todo.version } });
  } catch (error) {
    report(error);
  } finally {
    queueRefresh(0);
  }
}

async function flushPendingDeletes() {
  if (!getState().authenticated || getState().readOnly || pendingDeletes.size === 0) return;
  const items = Array.from(pendingDeletes.entries());
  pendingDeletes.clear();
  await Promise.allSettled(items.map(([id, { todo, timer }]) => {
    clearTimeout(timer);
    return api(resource("todo", id) + "/cancel", { method: "POST", body: { version: todo.version } });
  }));
}

export function deleteTodo(todo: Todo) {
  if (!getState().authenticated || getState().readOnly) return;
  const timer = setTimeout(() => void commitDelete(todo.id), UNDO_MS);
  pendingDeletes.set(todo.id, { todo, timer });
  setState((s) => ({ todos: s.todos.filter((t) => t.id !== todo.id), editor: s.editor?.item?.id === todo.id ? null : s.editor }));
  toast(`已删除「${todo.title}」`, () => {
    const pending = pendingDeletes.get(todo.id);
    if (!pending) return;
    clearTimeout(pending.timer);
    pendingDeletes.delete(todo.id);
    setState((s) => ({ todos: s.todos.some((t) => t.id === todo.id) ? s.todos : [...s.todos, todo] }));
    queueRefresh(0);
  });
}

addEventListener("pagehide", () => {
  if (!getState().authenticated || getState().readOnly) return;
  for (const [id, { todo, timer }] of pendingDeletes) {
    clearTimeout(timer);
    void fetch(resource("todo", id) + "/cancel", {
      method: "POST", keepalive: true, credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Cal-Request": "1" },
      body: JSON.stringify({ version: todo.version }),
    });
  }
  pendingDeletes.clear();
});

/* ── Tracking (Read-Only Detail Loader) ──────────────────── */

export async function loadTrackingDetail(itemId: string, appendCursor?: string) {
  if (!getState().authenticated || getState().readOnly) return;
  const reqKey = `${itemId}:${appendCursor ?? ""}`;
  if (detailInflight && detailInflightKey === reqKey) return;
  detailInflight?.abort();
  const controller = new AbortController();
  detailInflight = controller;
  detailInflightKey = reqKey;
  setState({ trackingLoading: true });
  try {
    const qs = appendCursor ? `?limit=50&cursor=${encodeURIComponent(appendCursor)}` : "?limit=50";
    const detail = await api<TrackedItemDetail>(`${resource("tracking", itemId)}${qs}`, {
      signal: controller.signal,
    });
    if (controller.signal.aborted || detailInflight !== controller || !getState().authenticated) return;
    detailInflight = null;
    detailInflightKey = "";
    setState((s) => {
      if (s.selectedTrackingId && s.selectedTrackingId !== itemId) {
        return { trackingLoading: false };
      }
      if (appendCursor) {
        if (s.trackingDetail?.id !== itemId) return { trackingLoading: false };
        const seen = new Set(s.trackingDetail.updates.map((u) => u.id));
        const merged: TrackedUpdate[] = [
          ...s.trackingDetail.updates,
          ...detail.updates.filter((u) => !seen.has(u.id)),
        ];
        return {
          trackingLoading: false,
          trackingDetail: { ...detail, updates: merged },
        };
      }
      if (s.trackingDetail?.id === itemId && s.trackingDetail.updates.length > detail.updates.length) {
        const oldIds = new Set(s.trackingDetail.updates.map((u) => u.id));
        const overlaps = detail.updates.some((u) => oldIds.has(u.id));
        if (overlaps) {
          const freshIds = new Set(detail.updates.map((u) => u.id));
          const merged: TrackedUpdate[] = [
            ...detail.updates,
            ...s.trackingDetail.updates.filter((u) => !freshIds.has(u.id)),
          ];
          return {
            trackingLoading: false,
            trackingDetail: {
              ...detail,
              updates: merged,
              has_more: s.trackingDetail.has_more,
              next_cursor: s.trackingDetail.next_cursor,
            },
          };
        }
      }
      return { trackingLoading: false, trackingDetail: detail };
    });
  } catch (error) {
    if (controller.signal.aborted || detailInflight !== controller || !getState().authenticated) return;
    detailInflight = null;
    detailInflightKey = "";
    setState({ trackingLoading: false });
    if (error instanceof ApiError && error.status === 404) {
      setState((s) => (s.trackingDetail?.id === itemId ? { trackingDetail: null } : {}));
    } else {
      report(error);
    }
  }
}

/* ── Proposals ───────────────────────────────────────────── */

export async function actOnProposal(kind: "event" | "todo", item: CalEvent | Ev | Todo, action: "confirm" | "dismiss") {
  if (!getState().authenticated || getState().readOnly) return;
  if (kind === "event") {
    setState((s) => ({
      card: null,
      eventProposals: action === "dismiss"
        ? s.eventProposals.filter((e) => e.id !== item.id)
        : s.eventProposals.map((e) => (e.id === item.id ? { ...e, tentative: false, status: "confirmed" } : e)),
      flow: s.flow
        ? {
            ...s.flow,
            pending_proposals: {
              ...s.flow.pending_proposals,
              events: s.flow.pending_proposals.events.filter((e) => e.id !== item.id),
            },
          }
        : s.flow,
    }));
  } else {
    setState((s) => ({
      todoProposals: s.todoProposals.filter((t) => t.id !== item.id),
      flow: s.flow
        ? {
            ...s.flow,
            pending_proposals: {
              ...s.flow.pending_proposals,
              todos: s.flow.pending_proposals.todos.filter((t) => t.id !== item.id),
            },
          }
        : s.flow,
    }));
  }
  try {
    await api(resource(kind, item.id) + "/" + action, {
      method: "POST", body: { version: item.version },
      key: `cal-web:${action}:${kind}:${item.id}:${item.version}`,
    });
    toast(action === "confirm" ? "提案已确认" : "提案已忽略");
  } catch (error) {
    report(error);
  } finally {
    queueRefresh(0);
  }
}

export function displayEvents(events: Ev[], proposals: Ev[]) {
  const seen = new Set(events.map((e) => e.id));
  return [...events, ...proposals.filter((p) => !seen.has(p.id))];
}
