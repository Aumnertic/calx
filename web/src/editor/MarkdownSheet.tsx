import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ClipboardEvent,
  type CompositionEvent,
  type KeyboardEvent,
} from "react";
import { CaretSpring, caretShape, prefersReducedMotion } from "./caretSpring";
import {
  MarkdownHistory,
  applyMarkdownFormat,
  detectSlashQuery,
  handleBackspacePrefix,
  handleEnterKey,
  handleTabKey,
  toggleTaskAtCursor,
  toggleTaskAtLine,
  type TextEditResult,
} from "./markdownEngine";
import {
  MarkdownMirrorEditor,
  MarkdownPreview,
  type CaretAnchor,
  type MarkdownMirrorHandle,
} from "./markdownMirror";
import { MetaBar } from "./MetaBar";
import {
  SelectionBar,
  type SelectionFormatCommand,
} from "./SelectionBar";
import {
  SlashMenu,
  filterSlashCommands,
  type SlashCommand,
} from "./SlashMenu";
import type { ActionItemDraft, MarkdownSheetProps } from "./types";
import "./editor.css";

interface SlashState {
  from: number;
  to: number;
  query: string;
  selectedIndex: number;
}

function cloneDraft(d: ActionItemDraft): ActionItemDraft {
  return {
    id: d.id,
    version: d.version,
    title: d.title,
    notes: d.notes,
    important: d.important,
    urgent: d.urgent,
    size: d.size,
    difficulty: d.difficulty,
    repeat_rule: d.repeat_rule,
    due_date: d.due_date,
    due_at_ms: d.due_at_ms,
    deferred_until_ms: d.deferred_until_ms ?? null,
    list_slug: d.list_slug,
    goal_id: d.goal_id,
    tracked_item_id: d.tracked_item_id,
    inferred_fields: d.inferred_fields ? [...d.inferred_fields] : [],
  };
}

function sameInferred(a?: readonly string[], b?: readonly string[]): boolean {
  const left = a ?? [];
  const right = b ?? [];
  if (left.length !== right.length) return false;
  return left.every((val, idx) => val === right[idx]);
}

function isDraftDirty(a: ActionItemDraft, b: ActionItemDraft): boolean {
  return (
    a.title !== b.title ||
    a.notes !== b.notes ||
    a.important !== b.important ||
    a.urgent !== b.urgent ||
    a.size !== b.size ||
    a.difficulty !== b.difficulty ||
    a.repeat_rule !== b.repeat_rule ||
    a.due_date !== b.due_date ||
    a.due_at_ms !== b.due_at_ms ||
    (a.deferred_until_ms ?? null) !== (b.deferred_until_ms ?? null) ||
    !sameInferred(a.inferred_fields, b.inferred_fields)
  );
}

const SELECTION_BAR_DELAY_MS = 180;

export function MarkdownSheet({
  open,
  mode,
  initial,
  saving = false,
  error = null,
  readOnly = false,
  caretMotion = "smooth",
  onSave,
  onClose,
  onCheckboxToggle,
  onStartFocus,
  onDelete,
}: MarkdownSheetProps) {
  const sheetTitleId = useId();
  const [draft, setDraft] = useState<ActionItemDraft>(() => cloneDraft(initial));
  const baselineRef = useRef<ActionItemDraft>(cloneDraft(initial));
  const historyRef = useRef<MarkdownHistory>(new MarkdownHistory(initial.notes));
  const draftRef = useRef<ActionItemDraft>(draft);
  draftRef.current = draft;

  const prevOpenRef = useRef(false);
  const loadedIdRef = useRef<string | undefined>(initial.id);
  const returnFocusRef = useRef<HTMLElement | null>(null);

  const sheetRef = useRef<HTMLDivElement | null>(null);
  const titleRef = useRef<HTMLTextAreaElement | null>(null);
  const titleProbeRef = useRef<HTMLDivElement | null>(null);
  const titleCaretElRef = useRef<HTMLDivElement | null>(null);
  const titleSpringRef = useRef<CaretSpring>(new CaretSpring());
  const titleRafRef = useRef<number | null>(null);
  const titleHoldTimerRef = useRef<number | null>(null);
  const titleBreathTickRef = useRef(0);
  const titleComposingRef = useRef(false);
  const titleFocusedRef = useRef(false);
  const titleVersionRef = useRef(0);

  const mirrorRef = useRef<MarkdownMirrorHandle | null>(null);
  const lastBodyCursorRef = useRef<{ start: number; end: number }>({ start: 0, end: 0 });
  const bodySelectionRef = useRef<{ start: number; end: number }>({ start: 0, end: 0 });
  const selectionTimerRef = useRef<number | null>(null);
  const dismissedSelectionKeyRef = useRef<string | null>(null);

  const [titleFocused, setTitleFocused] = useState(false);
  const [titleSingleLine, setTitleSingleLine] = useState(true);
  const [previewMode, setPreviewMode] = useState(false);
  const [localError, setLocalError] = useState<string | null>(null);
  const [confirmDiscard, setConfirmDiscard] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [busyAction, setBusyAction] = useState<"focus" | "delete" | null>(null);
  const [metaPopover, setMetaPopover] = useState<"repeat" | "due" | "defer" | null>(null);

  const [stageSize, setStageSize] = useState<{ w: number; h: number }>({ w: 560, h: 360 });
  const [caretAnchor, setCaretAnchor] = useState<CaretAnchor>({
    x: 12,
    y: 12,
    h: 24,
    visible: true,
  });
  const [slashState, setSlashState] = useState<SlashState | null>(null);
  const [selectionBarOpen, setSelectionBarOpen] = useState(false);
  const selectionBarOpenRef = useRef(false);
  selectionBarOpenRef.current = selectionBarOpen;
  const [selectionSnapshot, setSelectionSnapshot] = useState<{ start: number; end: number }>({
    start: 0,
    end: 0,
  });

  const handleStageResize = useCallback((w: number, h: number) => {
    setStageSize((prev) => (prev.w === w && prev.h === h ? prev : { w, h }));
  }, []);

  const slashCommands = useMemo(
    () => (slashState ? filterSlashCommands(slashState.query) : []),
    [slashState],
  );

  const dirty = useMemo(
    () => !readOnly && isDraftDirty(draft, baselineRef.current),
    [draft, readOnly],
  );

  // Sync draft snapshot when opening or switching item id
  useEffect(() => {
    const justOpened = open && !prevOpenRef.current;
    const idChangedWhileOpen = open && initial.id !== loadedIdRef.current;

    if (justOpened) {
      returnFocusRef.current =
        document.activeElement instanceof HTMLElement ? document.activeElement : null;
    }

    if (justOpened || idChangedWhileOpen) {
      const next = cloneDraft(initial);
      baselineRef.current = cloneDraft(next);
      historyRef.current.reset(next.notes);
      setDraft(next);
      setLocalError(null);
      setConfirmDiscard(false);
      setConfirmDelete(false);
      setMetaPopover(null);
      setSlashState(null);
      setSelectionBarOpen(false);
      setPreviewMode(false);
      lastBodyCursorRef.current = { start: 0, end: 0 };
      bodySelectionRef.current = { start: 0, end: 0 };
      loadedIdRef.current = initial.id;

      // Focus title on create, or body on edit (unless readOnly)
      if (!readOnly) {
        window.requestAnimationFrame(() => {
          if (mode === "create" || !next.title.trim()) {
            const titleEl = titleRef.current;
            if (titleEl) {
              titleEl.focus();
              const len = titleEl.value.length;
              titleEl.setSelectionRange(len, len);
            }
          } else {
            mirrorRef.current?.focus();
            mirrorRef.current?.setSelection(0, 0);
          }
        });
      }
    } else if (
      open &&
      initial.id === loadedIdRef.current &&
      initial.version !== undefined &&
      initial.version !== draftRef.current.version
    ) {
      // Keep optimistic lock version fresh after fast-path saves (e.g. checkbox toggles)
      baselineRef.current = { ...baselineRef.current, version: initial.version };
      setDraft((prev) =>
        prev.version === initial.version ? prev : { ...prev, version: initial.version },
      );
    }

    if (!open && prevOpenRef.current) {
      setSlashState(null);
      setSelectionBarOpen(false);
      setConfirmDiscard(false);
      setConfirmDelete(false);
      setMetaPopover(null);
      const prevEl = returnFocusRef.current;
      returnFocusRef.current = null;
      if (prevEl && prevEl.isConnected) {
        window.requestAnimationFrame(() => prevEl.focus());
      }
    }

    prevOpenRef.current = open;
  }, [open, initial, mode, readOnly]);

  // Auto-size title textarea up to 3 lines and detect single-line state for custom title caret
  const syncTitleLayout = useCallback(() => {
    const el = titleRef.current;
    if (!el) return;
    el.style.height = "0px";
    const style = window.getComputedStyle(el);
    const lineHeight = Number.parseFloat(style.lineHeight) || 32;
    const padTop = Number.parseFloat(style.paddingTop) || 0;
    const padBottom = Number.parseFloat(style.paddingBottom) || 0;
    const maxHeight = Math.ceil(lineHeight * 3 + padTop + padBottom);
    const nextHeight = Math.min(maxHeight, Math.max(Math.ceil(lineHeight + padTop + padBottom), el.scrollHeight));
    el.style.height = `${nextHeight}px`;

    const isSingle = el.scrollHeight <= lineHeight * 1.45 + padTop + padBottom;
    setTitleSingleLine(isSingle);
  }, []);

  useLayoutEffect(() => {
    if (open) {
      syncTitleLayout();
    }
  }, [open, draft.title, syncTitleLayout]);

  // Title custom gliding caret (active when single-line, matching Calx 2.0 `caret_title.go`)
  const stopTitleCaretLoop = useCallback(() => {
    if (titleRafRef.current !== null) {
      window.cancelAnimationFrame(titleRafRef.current);
      titleRafRef.current = null;
    }
    if (titleHoldTimerRef.current !== null) {
      window.clearTimeout(titleHoldTimerRef.current);
      titleHoldTimerRef.current = null;
    }
  }, []);

  const hideTitleCaret = useCallback(() => {
    if (titleCaretElRef.current) {
      titleCaretElRef.current.style.opacity = "0";
    }
  }, []);

  const paintTitleCaret = useCallback(() => {
    titleRafRef.current = null;
    const el = titleRef.current;
    const probe = titleProbeRef.current;
    const caretEl = titleCaretElRef.current;
    if (
      !el ||
      !probe ||
      !caretEl ||
      readOnly ||
      !titleFocusedRef.current ||
      !titleSingleLine ||
      document.hidden
    ) {
      titleSpringRef.current.reset();
      hideTitleCaret();
      return;
    }

    const start = el.selectionStart ?? 0;
    const end = el.selectionEnd ?? 0;
    if (start !== end) {
      hideTitleCaret();
      return;
    }

    probe.style.width = `${el.clientWidth}px`;
    const before = el.value.slice(0, end);
    const after = el.value.slice(end);
    probe.textContent = "";
    if (before.length > 0) probe.appendChild(document.createTextNode(before));
    const marker = document.createElement("span");
    marker.className = "calx-sheet__probe-marker";
    marker.textContent = "\u200b";
    probe.appendChild(marker);
    probe.appendChild(document.createTextNode(after.length > 0 ? after : "\u200b"));

    const style = window.getComputedStyle(el);
    const fontSize = Number.parseFloat(style.fontSize) || 24;
    const lineHeight = Number.parseFloat(style.lineHeight) || fontSize * 1.3;

    const rawX = marker.offsetLeft - el.scrollLeft;
    const rawY = marker.offsetTop - el.scrollTop;
    const rawH = marker.offsetHeight > 0 ? marker.offsetHeight : lineHeight;

    const goal = caretShape({ x: rawX, y: rawY, w: 2, h: rawH }, fontSize);
    const still = prefersReducedMotion() || caretMotion === "instant";
    const res = titleSpringRef.current.step(
      performance.now(),
      goal,
      start,
      end,
      titleVersionRef.current,
      still,
      caretMotion,
    );

    caretEl.style.transform = `translate3d(${res.rect.x.toFixed(2)}px, ${res.rect.y.toFixed(2)}px, 0)`;
    caretEl.style.height = `${res.rect.h.toFixed(2)}px`;
    caretEl.style.opacity = res.alpha.toFixed(3);

    if (res.moving) {
      titleRafRef.current = window.requestAnimationFrame(paintTitleCaret);
    } else if (res.holdRemainingMs !== null) {
      titleHoldTimerRef.current = window.setTimeout(() => {
        titleHoldTimerRef.current = null;
        if (titleFocusedRef.current && !document.hidden) {
          titleRafRef.current = window.requestAnimationFrame(paintTitleCaret);
        }
      }, Math.max(16, res.holdRemainingMs));
    } else if (res.breathing) {
      const tick = (ts: number) => {
        if (ts - titleBreathTickRef.current >= 32) {
          titleBreathTickRef.current = ts;
          paintTitleCaret();
        } else if (titleFocusedRef.current && !document.hidden) {
          titleRafRef.current = window.requestAnimationFrame(tick);
        }
      };
      titleRafRef.current = window.requestAnimationFrame(tick);
    }
  }, [caretMotion, hideTitleCaret, readOnly, titleSingleLine]);

  const requestTitleCaretPaint = useCallback(() => {
    stopTitleCaretLoop();
    if (!readOnly && titleFocusedRef.current && titleSingleLine && !document.hidden) {
      titleRafRef.current = window.requestAnimationFrame(paintTitleCaret);
    } else {
      hideTitleCaret();
    }
  }, [hideTitleCaret, paintTitleCaret, readOnly, stopTitleCaretLoop, titleSingleLine]);

  useEffect(() => {
    return () => {
      stopTitleCaretLoop();
      if (selectionTimerRef.current !== null) {
        window.clearTimeout(selectionTimerRef.current);
      }
    };
  }, [stopTitleCaretLoop]);

  // Clear selection bar timer helper
  const clearSelectionTimer = useCallback(() => {
    if (selectionTimerRef.current !== null) {
      window.clearTimeout(selectionTimerRef.current);
      selectionTimerRef.current = null;
    }
  }, []);

  const updateDraftPatch = useCallback((patch: Partial<ActionItemDraft>) => {
    setLocalError(null);
    setConfirmDiscard(false);
    setDraft((prev) => ({ ...prev, ...patch }));
  }, []);

  const commitBodyEdit = useCallback(
    (
      edit: TextEditResult,
      options?: { coalesce?: boolean; keepSelectionBar?: boolean },
    ) => {
      const prevSel = bodySelectionRef.current;
      historyRef.current.push(edit.text, edit.start, edit.end, {
        coalesce: options?.coalesce ?? false,
        beforeStart: prevSel.start,
        beforeEnd: prevSel.end,
      });

      setLocalError(null);
      setConfirmDiscard(false);
      setDraft((prev) =>
        prev.notes === edit.text ? prev : { ...prev, notes: edit.text },
      );

      bodySelectionRef.current = { start: edit.start, end: edit.end };
      lastBodyCursorRef.current = { start: edit.start, end: edit.end };
      setSelectionSnapshot({ start: edit.start, end: edit.end });

      if (!options?.keepSelectionBar && edit.start === edit.end) {
        setSelectionBarOpen(false);
      }

      const expectedText = edit.text;
      window.requestAnimationFrame(() => {
        if (draftRef.current.notes !== expectedText) return;
        mirrorRef.current?.focus();
        mirrorRef.current?.setSelection(edit.start, edit.end);
      });
    },
    [],
  );

  // Body onChange from native textarea typing / paste / IME commit
  const handleBodyChange = useCallback(
    (
      nextValue: string,
      selStart: number,
      selEnd: number,
      meta: { isComposing: boolean; fromTyping: boolean },
    ) => {
      const prevSel = bodySelectionRef.current;
      if (!meta.isComposing) {
        historyRef.current.push(nextValue, selStart, selEnd, {
          coalesce: meta.fromTyping,
          beforeStart: prevSel.start,
          beforeEnd: prevSel.end,
        });
      }

      setLocalError(null);
      setConfirmDiscard(false);
      setDraft((prev) => ({ ...prev, notes: nextValue }));
      bodySelectionRef.current = { start: selStart, end: selEnd };
      lastBodyCursorRef.current = { start: selStart, end: selEnd };
      setSelectionSnapshot({ start: selStart, end: selEnd });

      if (!meta.isComposing && meta.fromTyping) {
        const slash = detectSlashQuery(nextValue, selStart, selEnd);
        if (slash) {
          const matches = filterSlashCommands(slash.query);
          if (matches.length > 0) {
            setSlashState((prev) => ({
              ...slash,
              selectedIndex:
                prev && prev.from === slash.from
                  ? Math.min(prev.selectedIndex, matches.length - 1)
                  : 0,
            }));
            setSelectionBarOpen(false);
            clearSelectionTimer();
          } else {
            setSlashState(null);
          }
        } else {
          setSlashState(null);
        }
      } else {
        setSlashState(null);
      }
    },
    [clearSelectionTimer],
  );

  // Body selection & floating SelectionBar timing (~180ms pause on non-empty selection)
  const handleBodySelectionChange = useCallback(
    (
      start: number,
      end: number,
      anchor: CaretAnchor | null,
      meta: { dragging: boolean; composing: boolean; focused: boolean },
    ) => {
      bodySelectionRef.current = { start, end };
      lastBodyCursorRef.current = { start, end };
      historyRef.current.recordSelection(start, end);
      setSelectionSnapshot((prev) =>
        prev.start === start && prev.end === end ? prev : { start, end },
      );

      if (anchor) {
        setCaretAnchor((prev) =>
          prev.x === anchor.x &&
          prev.y === anchor.y &&
          prev.h === anchor.h &&
          prev.visible === anchor.visible
            ? prev
            : anchor,
        );
      }

      // Close SlashMenu if cursor moved outside slash token or range selected
      setSlashState((prev) => {
        if (!prev) return null;
        if (!meta.focused || meta.composing || start !== end) return null;
        const slash = detectSlashQuery(draftRef.current.notes, start, end);
        if (!slash || slash.from !== prev.from) return null;
        const matches = filterSlashCommands(slash.query);
        if (matches.length === 0) return null;
        return {
          ...slash,
          selectedIndex: Math.min(prev.selectedIndex, matches.length - 1),
        };
      });

      clearSelectionTimer();

      if (readOnly || !meta.focused || meta.composing || meta.dragging || start === end) {
        setSelectionBarOpen(false);
        if (start === end) {
          dismissedSelectionKeyRef.current = null;
        }
        return;
      }

      const selKey = `${start}:${end}:${draftRef.current.notes.length}`;
      if (dismissedSelectionKeyRef.current === selKey) {
        return;
      }

      // If bar is already open, keep it open without flicker while toggling formats
      if (!selectionBarOpenRef.current) {
        selectionTimerRef.current = window.setTimeout(() => {
          selectionTimerRef.current = null;
          const cur = mirrorRef.current?.getSelection();
          if (
            cur &&
            cur.start !== cur.end &&
            !mirrorRef.current?.isComposing()
          ) {
            const latestAnchor = mirrorRef.current?.measureCaret();
            if (latestAnchor) {
              setCaretAnchor((prev) =>
                prev.x === latestAnchor.x &&
                prev.y === latestAnchor.y &&
                prev.h === latestAnchor.h &&
                prev.visible === latestAnchor.visible
                  ? prev
                  : latestAnchor,
              );
            }
            setSelectionBarOpen(true);
          }
        }, SELECTION_BAR_DELAY_MS);
      }
    },
    [clearSelectionTimer, readOnly],
  );

  // Apply slash command (Markdown block OR Calx 3.0 metadata shortcut)
  const applySlashCommand = useCallback(
    (cmd: SlashCommand) => {
      const state = slashState;
      if (!state || mirrorRef.current?.isComposing()) return;
      const src = draftRef.current.notes;
      setSlashState(null);

      if (cmd.kind === "block") {
        const replacement = cmd.before + cmd.after;
        const nextText = src.slice(0, state.from) + replacement + src.slice(state.to);
        const caret = state.from + cmd.before.length;
        commitBodyEdit({ text: nextText, start: caret, end: caret });
        return;
      }

      // Metadata command: remove `/cmd` token from body and apply draft patch
      const nextText = src.slice(0, state.from) + src.slice(state.to);
      const patch = cmd.apply(draftRef.current);
      historyRef.current.push(nextText, state.from, state.from, {
        coalesce: false,
        beforeStart: state.to,
        beforeEnd: state.to,
      });
      setLocalError(null);
      setConfirmDiscard(false);
      setDraft((prev) => ({ ...prev, ...patch, notes: nextText }));
      bodySelectionRef.current = { start: state.from, end: state.from };
      lastBodyCursorRef.current = { start: state.from, end: state.from };
      const expectedText = nextText;
      window.requestAnimationFrame(() => {
        if (draftRef.current.notes !== expectedText) return;
        mirrorRef.current?.focus();
        mirrorRef.current?.setSelection(state.from, state.from);
      });
    },
    [commitBodyEdit, slashState],
  );

  // Format command from SelectionBar or keyboard shortcuts
  const runFormatCommand = useCallback(
    (cmd: SelectionFormatCommand, keepSelectionBar = false) => {
      if (readOnly || mirrorRef.current?.isComposing()) return;
      const src = draftRef.current.notes;
      const { start, end } = mirrorRef.current?.getSelection() ?? bodySelectionRef.current;

      const mapping: Record<SelectionFormatCommand, [string, string]> = {
        bold: ["**", "**"],
        italic: ["*", "*"],
        strike: ["~~", "~~"],
        code: ["`", "`"],
        task: ["- [ ] ", ""],
        heading2: ["## ", ""],
        quote: ["> ", ""],
      };
      const [left, right] = mapping[cmd];
      const edit = applyMarkdownFormat(src, start, end, left, right);
      commitBodyEdit(edit, { keepSelectionBar });
    },
    [commitBodyEdit, readOnly],
  );

  // Clickable checkbox toggle (fast-path callback + direct raw Markdown mutation)
  const handleCheckboxClick = useCallback(
    (lineIndex: number) => {
      if (readOnly || mirrorRef.current?.isComposing()) return;
      const curDraft = draftRef.current;
      const prevNotes = curDraft.notes;
      const { start, end } = bodySelectionRef.current;
      const edit = toggleTaskAtLine(prevNotes, lineIndex, start, end, true);
      if (!edit) return;

      const nextDraft: ActionItemDraft = { ...curDraft, notes: edit.text };
      commitBodyEdit(edit);

      if (mode === "edit" && onCheckboxToggle) {
        Promise.resolve(onCheckboxToggle(edit.text, nextDraft))
          .then(() => {
            if (baselineRef.current.notes === prevNotes) {
              baselineRef.current = { ...baselineRef.current, notes: edit.text };
            }
          })
          .catch(() => {
            // Keep dirty state intact so user can retry saving
          });
      }
    },
    [commitBodyEdit, mode, onCheckboxToggle, readOnly],
  );

  // Save flow (validates non-empty title + non-composing IME)
  const handleSave = useCallback(async (): Promise<boolean> => {
    if (readOnly || saving) return false;
    if (titleComposingRef.current || mirrorRef.current?.isComposing()) {
      return false;
    }
    const cur = draftRef.current;
    const trimmedTitle = cur.title.trim();
    if (!trimmedTitle) {
      setLocalError("请输入标题后再保存");
      titleRef.current?.focus();
      return false;
    }
    setLocalError(null);
    const payload: ActionItemDraft = { ...cur, title: trimmedTitle };
    try {
      await onSave(payload);
      baselineRef.current = cloneDraft(payload);
      setDraft(payload);
      setConfirmDiscard(false);
      return true;
    } catch {
      return false;
    }
  }, [onSave, readOnly, saving]);

  const requestClose = useCallback(() => {
    if (readOnly || !isDraftDirty(draftRef.current, baselineRef.current)) {
      onClose();
      return;
    }
    setConfirmDiscard(true);
  }, [onClose, readOnly]);

  const handleStartFocusClick = useCallback(async () => {
    if (!onStartFocus || readOnly || saving || busyAction) return;
    setBusyAction("focus");
    try {
      if (isDraftDirty(draftRef.current, baselineRef.current)) {
        const ok = await handleSave();
        if (!ok) return;
      }
      await onStartFocus({
        ...draftRef.current,
        title: draftRef.current.title.trim(),
      });
    } finally {
      setBusyAction(null);
    }
  }, [busyAction, handleSave, onStartFocus, readOnly, saving]);

  const handleDeleteConfirm = useCallback(async () => {
    if (!onDelete || readOnly || saving || busyAction) return;
    setBusyAction("delete");
    try {
      await onDelete();
      setConfirmDelete(false);
    } finally {
      setBusyAction(null);
    }
  }, [busyAction, onDelete, readOnly, saving]);

  // Layered Escape handler (MetaBar popover -> SlashMenu -> SelectionBar -> confirm -> dirty confirm -> onClose)
  const handleLayeredEscape = useCallback((): boolean => {
    if (metaPopover !== null) {
      setMetaPopover(null);
      return true;
    }
    if (slashState !== null) {
      setSlashState(null);
      return true;
    }
    if (selectionBarOpen) {
      const sel = bodySelectionRef.current;
      dismissedSelectionKeyRef.current = `${sel.start}:${sel.end}:${draftRef.current.notes.length}`;
      setSelectionBarOpen(false);
      return true;
    }
    if (confirmDelete) {
      setConfirmDelete(false);
      return true;
    }
    if (confirmDiscard) {
      setConfirmDiscard(false);
      return true;
    }
    requestClose();
    return true;
  }, [confirmDelete, confirmDiscard, metaPopover, requestClose, selectionBarOpen, slashState]);

  // Sheet-level keyboard shortcuts (Cmd/Ctrl+S and Escape)
  useEffect(() => {
    if (!open) return;
    const onWindowKeyDown = (e: globalThis.KeyboardEvent) => {
      if (e.isComposing || titleComposingRef.current || mirrorRef.current?.isComposing()) {
        return;
      }
      const mod = e.metaKey || e.ctrlKey;
      if (mod && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "s") {
        e.preventDefault();
        e.stopPropagation();
        void handleSave();
        return;
      }
      if (e.key === "Escape" && !mod && !e.altKey && !e.shiftKey) {
        e.preventDefault();
        e.stopPropagation();
        handleLayeredEscape();
      }
    };
    window.addEventListener("keydown", onWindowKeyDown);
    return () => window.removeEventListener("keydown", onWindowKeyDown);
  }, [handleLayeredEscape, handleSave, open]);

  // Title keyboard navigation & multi-line paste flattening
  const handleTitleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.nativeEvent.isComposing || titleComposingRef.current) return;
    if (e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return;

    if (e.key === "Enter") {
      e.preventDefault();
      if (previewMode) setPreviewMode(false);
      window.requestAnimationFrame(() => {
        mirrorRef.current?.focus();
        mirrorRef.current?.setSelection(0, 0);
      });
      return;
    }

    if (e.key === "Tab") {
      e.preventDefault();
      if (previewMode) setPreviewMode(false);
      const saved = lastBodyCursorRef.current;
      const maxLen = draftRef.current.notes.length;
      const start = Math.min(saved.start, maxLen);
      const end = Math.min(saved.end, maxLen);
      window.requestAnimationFrame(() => {
        mirrorRef.current?.focus();
        mirrorRef.current?.setSelection(start, end);
      });
      return;
    }

    if (e.key === "ArrowDown") {
      const ta = e.currentTarget;
      const selEnd = ta.selectionEnd ?? 0;
      if (selEnd >= ta.value.length) {
        e.preventDefault();
        if (previewMode) setPreviewMode(false);
        window.requestAnimationFrame(() => {
          mirrorRef.current?.focus();
          mirrorRef.current?.setSelection(0, 0);
        });
      }
    }
  };

  const handleTitlePaste = (e: ClipboardEvent<HTMLTextAreaElement>) => {
    const pasted = e.clipboardData.getData("text/plain");
    if (!/[\r\n]/.test(pasted)) return;
    e.preventDefault();
    const flattened = pasted
      .split(/[\r\n]+/)
      .map((part) => part.trim())
      .filter(Boolean)
      .join(" ");
    const ta = e.currentTarget;
    const start = ta.selectionStart ?? 0;
    const end = ta.selectionEnd ?? 0;
    const nextTitle = ta.value.slice(0, start) + flattened + ta.value.slice(end);
    const nextCaret = start + flattened.length;
    titleVersionRef.current += 1;
    updateDraftPatch({ title: nextTitle });
    window.requestAnimationFrame(() => {
      ta.setSelectionRange(nextCaret, nextCaret);
      syncTitleLayout();
      requestTitleCaretPaint();
    });
  };

  // Body keyboard handler: SlashMenu, SelectionBar, Title return, Markdown shortcuts, Undo/Redo
  const handleBodyKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.nativeEvent.isComposing || mirrorRef.current?.isComposing()) return;

    const mod = e.metaKey || e.ctrlKey;
    const keyLower = e.key.toLowerCase();

    // Toggle floating SelectionBar immediately via Cmd/Ctrl+/
    if (mod && !e.altKey && !e.shiftKey && e.key === "/") {
      e.preventDefault();
      setSlashState(null);
      dismissedSelectionKeyRef.current = null;
      const anchor = mirrorRef.current?.measureCaret();
      if (anchor) setCaretAnchor(anchor);
      setSelectionBarOpen((prev) => !prev);
      return;
    }

    // Active SlashMenu navigation
    if (slashState && slashCommands.length > 0 && !mod && !e.altKey) {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        const step = e.key === "ArrowDown" ? 1 : -1;
        setSlashState((prev) =>
          prev
            ? {
                ...prev,
                selectedIndex:
                  (prev.selectedIndex + step + slashCommands.length) %
                  slashCommands.length,
              }
            : null,
        );
        return;
      }
      if (e.key === "Enter" || e.key === "Tab") {
        e.preventDefault();
        const chosen = slashCommands[slashState.selectedIndex];
        if (chosen) applySlashCommand(chosen);
        return;
      }
    }

    if (readOnly) return;

    const ta = e.currentTarget;
    const selStart = ta.selectionStart ?? 0;
    const selEnd = ta.selectionEnd ?? 0;
    const src = draftRef.current.notes;

    // Explicit Undo / Redo preserving selection across typing & Markdown commands
    if (mod && !e.altKey && keyLower === "z") {
      e.preventDefault();
      const snap = e.shiftKey
        ? historyRef.current.redo()
        : historyRef.current.undo();
      if (snap) {
        setSlashState(null);
        setSelectionBarOpen(false);
        setDraft((prev) => ({ ...prev, notes: snap.text }));
        bodySelectionRef.current = { start: snap.start, end: snap.end };
        lastBodyCursorRef.current = { start: snap.start, end: snap.end };
        window.requestAnimationFrame(() => {
          mirrorRef.current?.focus();
          mirrorRef.current?.setSelection(snap.start, snap.end);
        });
      }
      return;
    }
    if (e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey && keyLower === "y") {
      e.preventDefault();
      const snap = historyRef.current.redo();
      if (snap) {
        setSlashState(null);
        setSelectionBarOpen(false);
        setDraft((prev) => ({ ...prev, notes: snap.text }));
        bodySelectionRef.current = { start: snap.start, end: snap.end };
        lastBodyCursorRef.current = { start: snap.start, end: snap.end };
        window.requestAnimationFrame(() => {
          mirrorRef.current?.focus();
          mirrorRef.current?.setSelection(snap.start, snap.end);
        });
      }
      return;
    }

    // Tab / Shift+Tab: indent/outdent list/code/multi-line, closing marker jump, or Shift+Tab to title
    if (e.key === "Tab" && !mod && !e.altKey) {
      const edit = handleTabKey(src, selStart, selEnd, e.shiftKey);
      if (edit) {
        e.preventDefault();
        if (edit.text === src) {
          mirrorRef.current?.setSelection(edit.start, edit.end);
        } else {
          commitBodyEdit(edit);
        }
        return;
      }
      if (e.shiftKey) {
        e.preventDefault();
        const titleEl = titleRef.current;
        if (titleEl) {
          const len = titleEl.value.length;
          titleEl.focus();
          titleEl.setSelectionRange(len, len);
        }
        return;
      }
    }

    // Body start (0,0) -> seamless navigation back to title end
    if (!mod && !e.altKey && !e.shiftKey) {
      if (
        (e.key === "ArrowUp" || e.key === "ArrowLeft" || e.key === "Backspace") &&
        selStart === 0 &&
        selEnd === 0
      ) {
        e.preventDefault();
        const titleEl = titleRef.current;
        if (titleEl) {
          const len = titleEl.value.length;
          titleEl.focus();
          titleEl.setSelectionRange(len, len);
        }
        return;
      }

      if (e.key === "Backspace") {
        const edit = handleBackspacePrefix(src, selStart, selEnd);
        if (edit) {
          e.preventDefault();
          commitBodyEdit(edit);
          return;
        }
      }

      if (e.key === "Enter") {
        const edit = handleEnterKey(src, selStart, selEnd);
        if (edit) {
          e.preventDefault();
          commitBodyEdit(edit);
          return;
        }
      }
    }

    // Shift+Enter always inserts a plain newline without list continuation
    if (e.key === "Enter" && e.shiftKey && !mod && !e.altKey) {
      e.preventDefault();
      const i = Math.min(selStart, selEnd);
      const j = Math.max(selStart, selEnd);
      const nextText = src.slice(0, i) + "\n" + src.slice(j);
      commitBodyEdit({ text: nextText, start: i + 1, end: i + 1 });
      return;
    }

    // Inline & block formatting shortcuts
    if (mod && !e.altKey && !e.shiftKey) {
      if (keyLower === "b") {
        e.preventDefault();
        runFormatCommand("bold");
        return;
      }
      if (keyLower === "i") {
        e.preventDefault();
        runFormatCommand("italic");
        return;
      }
      if (e.key === "`" || e.code === "Backquote") {
        e.preventDefault();
        runFormatCommand("code");
        return;
      }
    }

    if (mod && e.shiftKey && !e.altKey) {
      if (keyLower === "x") {
        e.preventDefault();
        runFormatCommand("strike");
        return;
      }
      if (e.key === "Enter") {
        const edit = toggleTaskAtCursor(src, selStart, selEnd);
        if (edit) {
          e.preventDefault();
          commitBodyEdit(edit);
          return;
        }
      }
      if (e.key === "7" || e.code === "Digit7") {
        e.preventDefault();
        commitBodyEdit(applyMarkdownFormat(src, selStart, selEnd, "1. ", ""));
        return;
      }
      if (e.key === "8" || e.code === "Digit8") {
        e.preventDefault();
        commitBodyEdit(applyMarkdownFormat(src, selStart, selEnd, "- ", ""));
        return;
      }
      if (e.key === "9" || e.code === "Digit9") {
        e.preventDefault();
        runFormatCommand("task");
        return;
      }
    }

    if (mod && e.altKey && !e.shiftKey && e.key >= "0" && e.key <= "6") {
      e.preventDefault();
      const level = Number.parseInt(e.key, 10);
      const marker = level === 0 ? "" : `${"#".repeat(level)} `;
      commitBodyEdit(applyMarkdownFormat(src, selStart, selEnd, marker, ""));
    }
  };

  if (!open) return null;

  const displayError = error || localError;
  const effectivePreview = readOnly || previewMode;
  const useCustomTitleCaret = titleFocused && titleSingleLine && !readOnly;

  return (
    <div
      className="calx-sheet-backdrop"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) {
          requestClose();
        }
      }}
    >
      <div
        ref={sheetRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={sheetTitleId}
        className="calx-sheet"
      >
        {/* Top bar */}
        <header className="calx-sheet__header">
          <div className="calx-sheet__header-left">
            <span id={sheetTitleId} className="calx-sheet__badge">
              {readOnly ? "只读预览" : mode === "create" ? "添加一件事" : "编辑"}
            </span>
            {dirty && !saving && (
              <span className="calx-sheet__dirty-dot" title="存在未保存修改">
                未保存
              </span>
            )}
          </div>

          <div className="calx-sheet__header-actions">
            {!readOnly && (
              <button
                type="button"
                className={
                  "calx-sheet__ghost-btn" +
                  (previewMode ? " calx-sheet__ghost-btn--active" : "")
                }
                aria-pressed={previewMode}
                onClick={() => {
                  setSlashState(null);
                  setSelectionBarOpen(false);
                  setPreviewMode((p) => !p);
                }}
              >
                {previewMode ? "返回编辑" : "预览"}
              </button>
            )}

            {!readOnly && mode === "edit" && onStartFocus && (
              <button
                type="button"
                className="calx-sheet__focus-btn"
                disabled={saving || busyAction !== null}
                onClick={() => void handleStartFocusClick()}
              >
                {busyAction === "focus" ? "切换中…" : "开始做"}
              </button>
            )}

            {!readOnly && (
              <button
                type="button"
                className="calx-sheet__save-btn"
                disabled={saving || busyAction !== null || !draft.title.trim()}
                onClick={() => void handleSave()}
              >
                {saving ? "保存中…" : mode === "create" ? "添加" : "保存"}
              </button>
            )}

            <button
              type="button"
              className="calx-sheet__close-btn"
              aria-label="关闭"
              onClick={requestClose}
            >
              ×
            </button>
          </div>
        </header>

        {/* Inline error banner (preserves full draft state) */}
        {displayError && (
          <div role="alert" className="calx-sheet__banner calx-sheet__banner--error">
            <span>{displayError}</span>
          </div>
        )}

        {/* Inline dirty discard confirmation */}
        {confirmDiscard && (
          <div role="alertdialog" aria-label="确认放弃修改" className="calx-sheet__banner calx-sheet__banner--confirm">
            <span>存在尚未保存的修改，是否保存后再关闭？</span>
            <div className="calx-sheet__banner-actions">
              <button
                type="button"
                className="calx-sheet__ghost-btn"
                onClick={() => setConfirmDiscard(false)}
              >
                继续编辑
              </button>
              <button
                type="button"
                className="calx-sheet__danger-btn"
                onClick={() => {
                  setConfirmDiscard(false);
                  onClose();
                }}
              >
                放弃修改
              </button>
              <button
                type="button"
                className="calx-sheet__save-btn"
                disabled={saving}
                onClick={async () => {
                  const ok = await handleSave();
                  if (ok) onClose();
                }}
              >
                保存并关闭
              </button>
            </div>
          </div>
        )}

        {/* Inline archive/delete confirmation */}
        {confirmDelete && (
          <div role="alertdialog" aria-label="确认删除" className="calx-sheet__banner calx-sheet__banner--confirm">
            <span>删除这件事？删除后清单里不再出现。</span>
            <div className="calx-sheet__banner-actions">
              <button
                type="button"
                className="calx-sheet__ghost-btn"
                onClick={() => setConfirmDelete(false)}
              >
                取消
              </button>
              <button
                type="button"
                className="calx-sheet__danger-btn calx-sheet__danger-btn--solid"
                disabled={busyAction !== null}
                onClick={() => void handleDeleteConfirm()}
              >
                {busyAction === "delete" ? "处理中…" : "删除"}
              </button>
            </div>
          </div>
        )}

        {/* Writing canvas */}
        <div className="calx-sheet__canvas">
          {/* Auto-wrapping Title (1-3 lines) */}
          <div className="calx-sheet__title-wrap">
            {readOnly ? (
              <h1 className="calx-sheet__title-readonly">
                {draft.title || "未命名行动"}
              </h1>
            ) : (
              <>
                <div
                  ref={titleProbeRef}
                  aria-hidden="true"
                  className="calx-sheet__title-probe"
                />
                <textarea
                  ref={titleRef}
                  rows={1}
                  className={
                    "calx-sheet__title-input" +
                    (useCustomTitleCaret ? " calx-sheet__input--custom-caret" : "")
                  }
                  placeholder="标题"
                  aria-label="行动标题"
                  value={draft.title}
                  onChange={(e) => {
                    titleVersionRef.current += 1;
                    updateDraftPatch({ title: e.target.value });
                    requestTitleCaretPaint();
                  }}
                  onKeyDown={handleTitleKeyDown}
                  onPaste={handleTitlePaste}
                  onSelect={requestTitleCaretPaint}
                  onKeyUp={requestTitleCaretPaint}
                  onFocus={() => {
                    titleFocusedRef.current = true;
                    setTitleFocused(true);
                    titleSpringRef.current.direct = true;
                    requestTitleCaretPaint();
                  }}
                  onBlur={() => {
                    titleFocusedRef.current = false;
                    titleComposingRef.current = false;
                    setTitleFocused(false);
                    titleSpringRef.current.reset();
                    stopTitleCaretLoop();
                    hideTitleCaret();
                  }}
                  onCompositionStart={(_e: CompositionEvent<HTMLTextAreaElement>) => {
                    titleComposingRef.current = true;
                    titleSpringRef.current.markIME(true);
                    requestTitleCaretPaint();
                  }}
                  onCompositionUpdate={(_e: CompositionEvent<HTMLTextAreaElement>) => {
                    titleComposingRef.current = true;
                    titleSpringRef.current.markIME(true);
                    titleVersionRef.current += 1;
                    requestTitleCaretPaint();
                  }}
                  onCompositionEnd={(e: CompositionEvent<HTMLTextAreaElement>) => {
                    titleComposingRef.current = false;
                    titleSpringRef.current.markIME(false);
                    titleVersionRef.current += 1;
                    updateDraftPatch({ title: e.currentTarget.value });
                    requestTitleCaretPaint();
                  }}
                />
                <div
                  ref={titleCaretElRef}
                  aria-hidden="true"
                  className="calx-sheet__gliding-caret calx-sheet__gliding-caret--title"
                />
              </>
            )}
          </div>

          {/* Minimalist single-row MetaBar directly under title */}
          <MetaBar
            draft={draft}
            readOnly={readOnly}
            activePopover={metaPopover}
            onActivePopoverChange={setMetaPopover}
            onChange={updateDraftPatch}
          />

          <div className="calx-sheet__divider" aria-hidden="true" />

          {/* Markdown Body Surface */}
          {effectivePreview ? (
            <div className="calx-sheet__preview-scroll">
              <MarkdownPreview
                source={draft.notes}
                readOnly={readOnly}
                onCheckboxClick={readOnly ? undefined : handleCheckboxClick}
              />
            </div>
          ) : (
            <MarkdownMirrorEditor
              ref={mirrorRef}
              value={draft.notes}
              caretMotion={caretMotion}
              readOnly={readOnly}
              onChange={handleBodyChange}
              onSelectionChange={handleBodySelectionChange}
              onCheckboxClick={handleCheckboxClick}
              onKeyDown={handleBodyKeyDown}
              onStageResize={handleStageResize}
            >
              {slashState && slashCommands.length > 0 && (
                <SlashMenu
                  commands={slashCommands}
                  selectedIndex={slashState.selectedIndex}
                  draft={draft}
                  anchor={caretAnchor}
                  containerWidth={stageSize.w}
                  containerHeight={stageSize.h}
                  onSelectIndex={(idx) =>
                    setSlashState((prev) =>
                      prev ? { ...prev, selectedIndex: idx } : null,
                    )
                  }
                  onApply={applySlashCommand}
                />
              )}

              <SelectionBar
                visible={selectionBarOpen && !slashState}
                source={draft.notes}
                selectionStart={selectionSnapshot.start}
                selectionEnd={selectionSnapshot.end}
                anchor={caretAnchor}
                containerWidth={stageSize.w}
                containerHeight={stageSize.h}
                onFormat={(cmd) => runFormatCommand(cmd, true)}
              />
            </MarkdownMirrorEditor>
          )}
        </div>

        {/* Quiet keyboard hint footer */}
        {!readOnly && (
          <footer className="calx-sheet__footer">
            {mode === "edit" && onDelete ? (
              <button
                type="button"
                className="calx-sheet__danger-btn calx-sheet__delete-link"
                disabled={saving || busyAction !== null}
                onClick={() => setConfirmDelete(true)}
              >
                删除这件事
              </button>
            ) : (
              <span aria-hidden="true">空行输入 / 可插入列表、待办、属性</span>
            )}
            <span aria-hidden="true">⌘S 保存 · Esc 关闭</span>
          </footer>
        )}
      </div>
    </div>
  );
}
