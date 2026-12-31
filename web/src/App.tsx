import { useEffect, useMemo } from "react";
import { getState, useCal } from "./store";
import {
  bootstrap, closeSheet, closeUpcoming, deleteFromSheet, findTodo, openCreateSheet, openEditSheet, saveSheetDraft,
  startFocus, startFocusFromSheet, startRest, switchToFree, todoToDraft, toggleHelp, toggleSheetCheckbox,
} from "./actions";
import { pageTitle } from "./copy";
import { buildModel } from "./model";
import { initTheme } from "./theme";
import { MarkdownSheet, type ActionItemDraft } from "./editor";
import { Header } from "./components/Header";
import { NowPanel } from "./components/NowPanel";
import { Queue } from "./components/Queue";
import { DayShape } from "./components/DayShape";
import { SettingsSheet } from "./components/SettingsSheet";
import { HelpSheet } from "./components/HelpSheet";
import { UpcomingView } from "./components/UpcomingView";
import { AccessGate, Toast } from "./components/Overlays";

const EMPTY_DRAFT: ActionItemDraft = todoToDraft(null);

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
      onSave={async (draft) => { await saveSheetDraft(draft); }}
      onClose={closeSheet}
      onCheckboxToggle={sheet?.mode === "edit" ? toggleSheetCheckbox : undefined}
      onStartFocus={sheet?.mode === "edit" && sheet.todo?.status !== "done" ? startFocusFromSheet : undefined}
      onDelete={sheet?.mode === "edit" && sheet.todo ? deleteFromSheet : undefined}
    />
  );
}

function UpcomingHost() {
  const readOnly = useCal((s) => s.readOnly);
  const open = useCal((s) => s.upcomingOpen);
  const loading = useCal((s) => s.upcomingLoading);
  const events = useCal((s) => s.upcomingEvents);
  const workdays = useCal((s) => s.upcomingWorkdays);
  const flow = useCal((s) => s.flow);
  const hidden = useCal((s) => s.hidden);

  const todos = useMemo(() => {
    if (!flow) return [];
    const hide = new Set(hidden);
    return [...flow.top3.map((r) => r.todo), ...flow.rest.map((r) => r.todo), ...(flow.deferred ?? [])]
      .filter((t) => !hide.has(t.id) && (t.due_date != null || t.due_at_ms != null));
  }, [flow, hidden]);

  if (readOnly || !flow) return null;
  return (
    <UpcomingView
      open={open}
      onClose={closeUpcoming}
      events={events}
      workdays={workdays}
      todos={todos}
      todayDate={flow.date}
      timezone={flow.timezone}
      loading={loading}
      readOnly={readOnly}
      onSelectTodo={readOnly ? undefined : (todo) => { closeUpcoming(); openEditSheet(todo); }}
    />
  );
}

function useDocumentTitle() {
  const flow = useCal((s) => s.flow);
  const hidden = useCal((s) => s.hidden);
  const readOnly = useCal((s) => s.readOnly);
  const shareInvalid = useCal((s) => s.shareInvalid);
  const clockOffsetMs = useCal((s) => s.clockOffsetMs);

  useEffect(() => {
    if (!flow || (readOnly && shareInvalid)) {
      document.title = "calx";
      return;
    }
    const update = () => {
      const vm = buildModel(flow, hidden, Date.now() + clockOffsetMs);
      document.title = pageTitle(vm, readOnly);
    };
    update();
    const timer = window.setInterval(update, 30_000);
    return () => window.clearInterval(timer);
  }, [flow, hidden, readOnly, shareInvalid, clockOffsetMs]);
}

function useShortcuts() {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || e.isComposing) return;
      const s = getState();
      const target = e.target as Element;
      if (target.closest?.("input, textarea, select, [contenteditable], [role=dialog], [role=menu]")) return;
      if (!s.readOnly && e.key === "?" && !s.sheet && !s.settingsOpen && !s.upcomingOpen) {
        e.preventDefault();
        toggleHelp();
        return;
      }
      if (s.readOnly || !s.authenticated || s.sheet || s.settingsOpen || s.helpOpen || s.upcomingOpen || !s.flow) return;
      const vm = buildModel(s.flow, s.hidden, Date.now() + s.clockOffsetMs);
      const key = e.key.toLowerCase();
      if (key === "n") {
        e.preventDefault();
        openCreateSheet();
      } else if (key === "e") {
        const todo = vm.currentTodo ?? findTodo(vm.queue[0]?.todo.id);
        if (todo) {
          e.preventDefault();
          openEditSheet(todo);
        }
      } else if (key === "r") {
        e.preventDefault();
        void startRest(300);
      } else if (key === "f") {
        e.preventDefault();
        void switchToFree();
      } else if (key === "1" || key === "2" || key === "3" || key === "4") {
        const pick = vm.queue[Number(key) - 1];
        if (pick) {
          e.preventDefault();
          void startFocus({ todo_id: pick.todo.id });
        }
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
}

function InvalidShare() {
  return (
    <div className="invalid" role="alert">
      <h1>这个共享链接打不开了</h1>
      <p>它可能已经失效或被更换，请向分享的人要一个新链接。</p>
    </div>
  );
}

function Skeleton() {
  return (
    <div className="layout" aria-hidden="true">
      <main className="main">
        <div className="skeleton sk-line short" />
        <div className="skeleton sk-line" />
        <div className="skeleton sk-clock" />
      </main>
    </div>
  );
}

export function App() {
  useDocumentTitle();
  useShortcuts();
  useEffect(() => {
    initTheme(getState().readOnly);
    void bootstrap();
  }, []);

  const readOnly = useCal((s) => s.readOnly);
  const shareInvalid = useCal((s) => s.shareInvalid);
  const flow = useCal((s) => s.flow);
  const notice = useCal((s) => s.notice);
  const authenticated = useCal((s) => s.authenticated);

  return (
    <div className="app" data-readonly={readOnly || undefined}>
      <Header />
      {notice && (authenticated || readOnly) && <p className="notice" role="status">{notice}</p>}
      {readOnly && shareInvalid ? (
        <InvalidShare />
      ) : !flow ? (
        <Skeleton />
      ) : (
        <div className="layout">
          <main className="main">
            <NowPanel flow={flow} />
            {!readOnly && <Queue flow={flow} />}
          </main>
          <aside className="aside">
            <DayShape flow={flow} />
          </aside>
        </div>
      )}
      {!readOnly && (
        <>
          <UpcomingHost />
          <SheetHost />
          <SettingsSheet />
          <HelpSheet />
          <Toast />
          <AccessGate />
        </>
      )}
    </div>
  );
}
