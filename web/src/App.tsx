import { useEffect, useMemo, useSyncExternalStore } from "react";
import { useCal, getState, setState } from "./store";
import {
  bootstrap,
  closeSheet,
  deleteFromSheet,
  findFlowTodo,
  goToday,
  logout,
  openCreateSheet,
  openEditSheet,
  openEventEditor,
  openTodoEditor,
  saveSheetDraft,
  selectFlowTodo,
  setMode,
  setSurface,
  startFocus,
  startFocusFromSheet,
  startRest,
  step,
  switchToFree,
  todoToDraft,
  toggleSheetCheckbox,
  visibleDays,
} from "./actions";
import { dayLabel, weekdayLabel } from "./time";
import {
  getSavedThemeMode,
  initTheme,
  subscribeTheme,
  toggleThemeMode,
} from "./theme";
import { MarkdownSheet, type ActionItemDraft } from "./editor";
import { Toolbar } from "./components/Toolbar";
import { NowCard } from "./components/NowCard";
import { TodoPanel, TodosBoard } from "./components/TodoPanel";
import { MiniMonth } from "./components/MiniMonth";
import { TimeGrid } from "./components/TimeGrid";
import { MonthView } from "./components/MonthView";
import { TrackingPanel } from "./components/TrackingPanel";
import { GoalPanel } from "./components/GoalPanel";
import { EventCard } from "./components/EventCard";
import { Editor } from "./components/Editor";
import { AccessGate, Toast } from "./components/Overlays";
import { FlowNowHero } from "./components/FlowNowHero";
import { SoftNudgeBar } from "./components/SoftNudgeBar";
import { RecommendationsPanel } from "./components/RecommendationsPanel";
import { ProposalStrip } from "./components/ProposalStrip";
import { FlowTimeline } from "./components/FlowTimeline";
import { TimeProfileSheet } from "./components/TimeProfileSheet";
import {
  CalendarIcon,
  Eye,
  Moon,
  Plus,
  Spark,
  Sun,
  Target,
  Timeline,
} from "./components/Icons";

const CONNECTION_LABEL = { online: "实时同步", retry: "正在重连", offline: "未连接" } as const;
const EMPTY_DRAFT: ActionItemDraft = todoToDraft(null);

function useThemeMode() {
  return useSyncExternalStore(subscribeTheme, getSavedThemeMode);
}

function Brand() {
  const connection = useCal((s) => s.connection);
  const readOnly = useCal((s) => s.readOnly);
  const themeMode = useThemeMode();
  return (
    <div className="brand">
      {readOnly ? (
        <span className="brand-sun static" aria-hidden="true">
          <Sun />
        </span>
      ) : (
        <button
          type="button"
          className="brand-sun"
          onClick={toggleThemeMode}
          title={themeMode === "light" ? "切换暗色纸面" : "切换亮色暖纸"}
          aria-label={themeMode === "light" ? "切换暗色主题" : "切换亮色主题"}
        >
          {themeMode === "light" ? <Moon /> : <Sun />}
        </button>
      )}
      <span className="brand-name">calx</span>
      {readOnly ? (
        <span className="conn readonly" data-state={connection}>
          <i />{CONNECTION_LABEL[connection]}
        </span>
      ) : (
        <button
          type="button"
          className="conn"
          data-state={connection}
          title={connection === "online" ? "点击退出登录" : CONNECTION_LABEL[connection]}
          onClick={() => { if (getState().authenticated && confirm("退出当前 calx 登录会话？")) void logout(); }}
        >
          <i />{CONNECTION_LABEL[connection]}
        </button>
      )}
    </div>
  );
}

function FlowHeader() {
  const connection = useCal((s) => s.connection);
  const readOnly = useCal((s) => s.readOnly);
  const authenticated = useCal((s) => s.authenticated);
  const flow = useCal((s) => s.flow);
  const day = useCal((s) => s.day);
  const themeMode = useThemeMode();

  const displayDate = flow?.date || day;

  return (
    <header className="flow-header">
      <div className="flow-header-left">
        {readOnly ? (
          <span className="brand-sun static" aria-hidden="true">
            <Sun />
          </span>
        ) : (
          <button
            type="button"
            className="brand-sun"
            onClick={toggleThemeMode}
            title={themeMode === "light" ? "切换暗色纸面" : "切换亮色暖纸"}
            aria-label={themeMode === "light" ? "切换暗色主题" : "切换亮色主题"}
          >
            {themeMode === "light" ? <Moon /> : <Sun />}
          </button>
        )}
        <span className="brand-name">calx</span>
        <span className="flow-header-sep" aria-hidden="true" />
        <span className="flow-date-pill">
          {dayLabel(displayDate)} {weekdayLabel(displayDate)}
        </span>
        {readOnly ? (
          <span className="conn readonly" data-state={connection}>
            <i />{CONNECTION_LABEL[connection]}
          </span>
        ) : (
          <button
            type="button"
            className="conn"
            data-state={connection}
            title={connection === "online" ? "点击退出登录" : CONNECTION_LABEL[connection]}
            onClick={() => { if (getState().authenticated && confirm("退出当前 calx 登录会话？")) void logout(); }}
          >
            <i />{CONNECTION_LABEL[connection]}
          </button>
        )}
      </div>

      <div className="flow-header-right">
        {readOnly ? (
          <span className="readonly-pill" aria-label="只读共享视图">
            <Eye />只读共享视图
          </span>
        ) : (
          <>
            <nav className="flow-nav-pills" aria-label="视图切换">
              <button
                type="button"
                className="flow-nav-pill"
                aria-current="page"
                onClick={() => setSurface("flow")}
              >
                <Spark />此刻
              </button>
              <button
                type="button"
                className="flow-nav-pill"
                onClick={() => setSurface("calendar")}
                title="日历视图"
              >
                <CalendarIcon />日历
              </button>
              <button
                type="button"
                className="flow-nav-pill"
                onClick={() => setSurface("goals")}
                title="目标面板 (G)"
              >
                <Target />目标
              </button>
              <button
                type="button"
                className="flow-nav-pill"
                onClick={() => setSurface("tracking")}
                title="跟踪面板 (K)"
              >
                <Timeline />跟踪
              </button>
            </nav>
            <button
              type="button"
              className="btn primary sm"
              disabled={!authenticated}
              onClick={() => openCreateSheet()}
              title="新建事项 (N)"
            >
              <Plus />新建
            </button>
          </>
        )}
      </div>
    </header>
  );
}

function InvalidShareView() {
  return (
    <div className="flow-invalid-wrap">
      <div className="flow-invalid-card" role="alert">
        <span className="brand-sun static lg" aria-hidden="true">
          <Sun />
        </span>
        <h1>共享链接无效或已失效</h1>
        <p>未能找到对应的只读共享视图（404）。请向链接分享者确认最新地址。</p>
      </div>
    </div>
  );
}

function FlowWorkspace() {
  const readOnly = useCal((s) => s.readOnly);
  const shareInvalid = useCal((s) => s.shareInvalid);
  const notice = useCal((s) => s.notice);
  const ready = useCal((s) => s.ready);
  const flow = useCal((s) => s.flow);

  if (readOnly && shareInvalid) {
    return (
      <div className="flow-shell">
        <FlowHeader />
        <InvalidShareView />
      </div>
    );
  }

  return (
    <div className="flow-shell" data-readonly={readOnly || undefined}>
      <FlowHeader />
      <div className="flow-scroll">
        {notice && (ready || readOnly) && <p className="notice flow-notice">{notice}</p>}
        {!flow && !ready ? (
          <div className="flow-loading-grid" aria-hidden="true">
            <div className="flow-hero skeleton" />
            <div className="flow-timeline skeleton" />
          </div>
        ) : (
          <div className="flow-stage">
            {!readOnly && <ProposalStrip />}
            <SoftNudgeBar />
            <div className="flow-grid">
              <div className="flow-primary-col">
                <FlowNowHero />
                <RecommendationsPanel />
              </div>
              <FlowTimeline />
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

function MainSurface() {
  const day = useCal((s) => s.day);
  const mode = useCal((s) => s.mode);
  const surface = useCal((s) => s.surface);
  const notice = useCal((s) => s.notice);
  const authenticated = useCal((s) => s.authenticated);
  const days = useMemo(() => visibleDays(day, mode), [day, mode]);

  if (surface === "todos") return <TodosBoard />;
  if (surface === "tracking") return <TrackingPanel />;
  if (surface === "goals") return <GoalPanel />;

  return (
    <section className="calendar" aria-label="日历">
      {notice && authenticated && <p className="notice">{notice}</p>}
      {mode === "month" ? <MonthView /> : <TimeGrid days={days} />}
    </section>
  );
}

function SheetHost() {
  const readOnly = useCal((s) => s.readOnly);
  const sheet = useCal((s) => s.sheet);

  if (readOnly) return null;

  return (
    <MarkdownSheet
      open={Boolean(sheet)}
      mode={sheet?.mode ?? "create"}
      initial={sheet?.initial ?? EMPTY_DRAFT}
      saving={sheet?.saving ?? false}
      error={sheet?.error ?? null}
      readOnly={false}
      onSave={async (draft) => {
        await saveSheetDraft(draft);
      }}
      onClose={closeSheet}
      onCheckboxToggle={sheet?.mode === "edit" ? toggleSheetCheckbox : undefined}
      onStartFocus={sheet?.mode === "edit" ? startFocusFromSheet : undefined}
      onDelete={sheet?.mode === "edit" && sheet.todo ? deleteFromSheet : undefined}
    />
  );
}

function useShortcuts() {
  useEffect(() => {
    const calendarKeys: Record<string, () => void> = {
      t: goToday,
      arrowleft: () => step(-1),
      arrowright: () => step(1),
      d: () => setMode("day"),
      w: () => setMode("week"),
      m: () => setMode("month"),
      k: () => setSurface("tracking"),
      g: () => setSurface("goals"),
      c: () => openTodoEditor(null),
      escape: () => setState({ card: null, inboxOpen: false, selectedTodoId: null }),
    };

    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || e.isComposing) return;
      const state = getState();
      if (state.readOnly || !state.authenticated || state.editor || state.sheet || state.timeProfileSheetOpen) return;
      if ((e.target as Element).closest?.("input, textarea, select, [contenteditable]")) return;

      const key = e.key.toLowerCase();

      if (state.surface === "flow") {
        if (key === "n") {
          e.preventDefault();
          openCreateSheet();
          return;
        }
        if (key === "e") {
          const targetId =
            state.selectedFlowTodoId ??
            (state.flow?.current_session?.kind === "working" ? state.flow.current_session.todo_id : null) ??
            state.flow?.top3[0]?.todo.id ??
            null;
          const target = targetId ? findFlowTodo(targetId) : null;
          if (target) {
            e.preventDefault();
            openEditSheet(target);
          }
          return;
        }
        if (key === "r") {
          e.preventDefault();
          void startRest(300);
          return;
        }
        if (key === "f") {
          e.preventDefault();
          void switchToFree();
          return;
        }
        if (key === "1" || key === "2" || key === "3") {
          const idx = Number(key) - 1;
          const pick = state.flow?.top3[idx];
          if (pick) {
            e.preventDefault();
            void startFocus({ todo_id: pick.todo.id });
          }
          return;
        }
        if (key === "k") {
          e.preventDefault();
          setSurface("tracking");
          return;
        }
        if (key === "g") {
          e.preventDefault();
          setSurface("goals");
          return;
        }
        if (key === "escape") {
          selectFlowTodo(null);
          return;
        }
        return;
      }

      if (key === "n") {
        if (state.surface === "calendar") {
          e.preventDefault();
          void openEventEditor(null);
        } else if (state.surface === "todos") {
          e.preventDefault();
          openCreateSheet();
        }
        return;
      }
      const action = calendarKeys[key];
      if (!action) return;
      e.preventDefault();
      action();
    };

    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
}

export function App() {
  useShortcuts();
  useEffect(() => {
    initTheme(getState().readOnly);
    void bootstrap();
  }, []);

  const readOnly = useCal((s) => s.readOnly);
  const authenticated = useCal((s) => s.authenticated);
  const authChecked = useCal((s) => s.authChecked);
  const surface = useCal((s) => s.surface);

  const showFlow = readOnly || surface === "flow";
  const locked = !readOnly && authChecked && !authenticated;

  return (
    <div
      className={showFlow ? "app app-flow" : "app"}
      data-locked={locked}
    >
      {showFlow ? (
        <FlowWorkspace />
      ) : (
        <>
          <aside className="sidebar">
            <Brand />
            <NowCard />
            <TodoPanel />
            <MiniMonth />
          </aside>
          <main className="main">
            <Toolbar />
            <MainSurface />
          </main>
          <EventCard />
          <Editor />
        </>
      )}
      {!readOnly && (
        <>
          <SheetHost />
          <TimeProfileSheet />
          <Toast />
          <AccessGate />
        </>
      )}
    </div>
  );
}
