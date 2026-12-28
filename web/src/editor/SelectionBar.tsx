import { isFormatActive } from "./markdownEngine";

export type SelectionFormatCommand =
  | "bold"
  | "italic"
  | "strike"
  | "code"
  | "task"
  | "heading2"
  | "quote";

export interface SelectionBarProps {
  visible: boolean;
  source: string;
  selectionStart: number;
  selectionEnd: number;
  /** Caret/selection anchor coordinates relative to editor stage container. */
  anchor: { x: number; y: number; h: number };
  containerWidth: number;
  containerHeight: number;
  onFormat: (cmd: SelectionFormatCommand) => void;
}

interface BarButton {
  cmd: SelectionFormatCommand;
  label: string;
  caption: string;
  title: string;
  className?: string;
}

const BUTTONS: readonly BarButton[] = [
  { cmd: "bold", label: "粗体", caption: "B", title: "粗体 (⌘B)", className: "is-bold" },
  { cmd: "italic", label: "斜体", caption: "I", title: "斜体 (⌘I)", className: "is-italic" },
  {
    cmd: "strike",
    label: "删除线",
    caption: "S",
    title: "删除线 (⇧⌘X)",
    className: "is-strike",
  },
  { cmd: "code", label: "行内代码", caption: "</>", title: "行内代码 (⌘`)", className: "is-mono" },
  { cmd: "task", label: "待办", caption: "☑", title: "待办列表 (⇧⌘9)" },
  { cmd: "heading2", label: "小标题", caption: "H2", title: "小标题 (⌥⌘2)" },
  { cmd: "quote", label: "引用", caption: "❝", title: "引用" },
];

const BAR_WIDTH = 266;
const BAR_HEIGHT = 38;

export function SelectionBar({
  visible,
  source,
  selectionStart,
  selectionEnd,
  anchor,
  containerWidth,
  containerHeight,
  onFormat,
}: SelectionBarProps) {
  if (!visible) return null;

  const width = Math.min(BAR_WIDTH, Math.max(200, containerWidth - 16));
  const rawLeft = anchor.x - width / 2;
  const left = Math.max(8, Math.min(rawLeft, containerWidth - width - 8));

  const aboveY = anchor.y - BAR_HEIGHT - 8;
  const belowY = anchor.y + anchor.h + 8;
  const top =
    aboveY >= 8
      ? aboveY
      : Math.max(8, Math.min(belowY, Math.max(8, containerHeight - BAR_HEIGHT - 8)));

  return (
    <div
      role="toolbar"
      aria-label="选区格式工具栏"
      className="calx-sheet__selection-bar"
      style={{ left: `${left}px`, top: `${top}px`, width: `${width}px` }}
      onMouseDown={(e) => {
        // Never blur textarea or collapse the active text selection
        e.preventDefault();
      }}
    >
      {BUTTONS.map((btn) => {
        const active = isFormatActive(source, selectionStart, selectionEnd, btn.cmd);
        return (
          <button
            key={btn.cmd}
            type="button"
            title={btn.title}
            aria-label={btn.label}
            aria-pressed={active}
            className={
              "calx-sheet__selection-btn" +
              (btn.className ? ` ${btn.className}` : "") +
              (active ? " calx-sheet__selection-btn--active" : "")
            }
            onMouseDown={(e) => {
              e.preventDefault();
              onFormat(btn.cmd);
            }}
          >
            {btn.caption}
          </button>
        );
      })}
    </div>
  );
}
