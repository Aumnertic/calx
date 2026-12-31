export type TaskSize = "short" | "medium" | "long";
export type TaskDifficulty = "easy" | "hard";
export type InferredField = "important" | "urgent" | "size" | "difficulty" | "repeat_rule";
export type CaretMotionMode = "smooth" | "fast" | "gentle" | "instant";

export interface ActionItemDraft {
  /** Undefined when creating a new ActionItem. */
  id?: string;
  /** Optimistic concurrency version when editing an existing ActionItem. */
  version?: number;
  title: string;
  /** Raw Markdown body (never round-tripped through rich-text serialization). */
  notes: string;
  important: boolean;
  urgent: boolean;
  size: TaskSize;
  difficulty: TaskDifficulty;
  /**
   * null = one-off task;
   * otherwise 'daily' | 'weekdays' | 'weekends' | 'workdays' | 'offdays' | '[1,3,5]'
   */
  repeat_rule: string | null;
  /** YYYY-MM-DD or null (mutually exclusive with due_at_ms). */
  due_date: string | null;
  /** UTC epoch ms or null (mutually exclusive with due_date). */
  due_at_ms: number | null;
  /** Optional UTC epoch ms to postpone this item without altering due_date/due_at_ms. */
  deferred_until_ms?: number | null;
  list_slug?: string;
  goal_id?: string | null;
  tracked_item_id?: string | null;
  /** Model-inferred attributes awaiting optional human confirmation or override. */
  inferred_fields?: InferredField[];
}

export interface MarkdownSheetProps {
  /** Whether the slide-over / modal sheet is open. */
  open: boolean;
  mode: "create" | "edit";
  /** Initial draft snapshot loaded whenever `open` transitions to true or `initial.id` changes. */
  initial: ActionItemDraft;
  /** True while parent is persisting to backend (disables duplicate submits). */
  saving?: boolean;
  /** Optional server error message displayed inline inside the sheet without losing draft state. */
  error?: string | null;
  /** Strictly read-only preview mode (never mutates or shows save controls). */
  readOnly?: boolean;
  /** Caret glide feel ported from Calx 2.0; defaults to "smooth" (105ms). */
  caretMotion?: CaretMotionMode;
  /**
   * Invoked on Cmd/Ctrl+S or Save button click after validating non-empty title
   * and confirming IME is not actively composing.
   */
  onSave: (draft: ActionItemDraft) => Promise<void> | void;
  /**
   * Invoked when the user closes the sheet (Esc after inner popups close, backdrop click,
   * or close button). If the draft is dirty, MarkdownSheet shows an inline discard/save
   * confirmation before invoking `onClose`.
   */
  onClose: () => void;
  /**
   * Optional fast-path when toggling a `- [ ]` / `- [x]` checkbox in edit mode.
   * Receives the updated raw Markdown string and full updated draft.
   */
  onCheckboxToggle?: (nextNotes: string, draft: ActionItemDraft) => Promise<void> | void;
  /**
   * Optional quick action in edit mode to start a count-up FocusSession on this item.
   * If draft has unsaved changes, MarkdownSheet saves first if possible, then calls onStartFocus.
   */
  onStartFocus?: (draft: ActionItemDraft) => Promise<void> | void;
  /** Optional cancel/archive action in edit mode. */
  onDelete?: () => Promise<void> | void;
}
