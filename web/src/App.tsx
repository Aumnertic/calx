import { useEffect } from "react";
import { getState, useCal } from "./store";
import {
  bootstrap, closeSheet, deleteFromSheet, findTodo, openCreateSheet, openEditSheet, saveSheetDraft, startFocus,
  startFocusFromSheet, startRest, switchToFree, todoToDraft, toggleSheetCheckbox,
} from "./actions";
import { buildModel } from "./model";
import { initTheme } from "./theme";
import { MarkdownSheet, type ActionItemDraft } from "./editor";
import { Header } from "./components/Header";
import { NowPanel } from "./components/NowPanel";
import { Queue } from "./components/Queue";
import { DayShape } from "./components/DayShape";
import { SettingsSheet } from "./components/SettingsSheet";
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
      onStartFocus={sheet?.mode === "edit" ? startFocusFromSheet : undefined}
      onDelete={sheet?.mode === "edit" && sheet.todo ? deleteFromSheet : undefined}
    />
  );
}

function useShortcuts() {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || e.isComposing) return;
      const s = getState();
      if (s.readOnly || !s.authenticated || s.sheet || s.settingsOpen || !s.flow) return;
      const target = e.target as Element;
      if (target.closest?.("input, textarea, select, [contenteditable], [role=dialog], [role=menu]")) return;
      const vm = buildModel(s.flow, s.hidden);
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
      } else if (key === "1" || key === "2" || key === "3") {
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
          <SheetHost />
          <SettingsSheet />
          <Toast />
          <AccessGate />
        </>
      )}
    </div>
  );
}
