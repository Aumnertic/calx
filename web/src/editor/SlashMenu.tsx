import { useEffect, useId, useRef } from "react";
import type { ActionItemDraft } from "./types";

export interface SlashBlockCommand {
  kind: "block";
  id: string;
  name: string;
  aliases: string[];
  shortcutLabel: string;
  preview: string;
  before: string;
  after: string;
}

export interface SlashMetaCommand {
  kind: "meta";
  id: string;
  name: string;
  aliases: string[];
  shortcutLabel: string;
  preview: string;
  apply: (draft: ActionItemDraft) => Partial<ActionItemDraft>;
  isActive: (draft: ActionItemDraft) => boolean;
}

export type SlashCommand = SlashBlockCommand | SlashMetaCommand;

export const SLASH_COMMANDS: readonly SlashCommand[] = [
  // Markdown block commands (ported from Calx 2.0)
  {
    kind: "block",
    id: "h1",
    name: "大标题",
    aliases: ["h1", "heading", "大标题", "一级标题"],
    shortcutLabel: "/h1",
    preview: "H1",
    before: "# ",
    after: "",
  },
  {
    kind: "block",
    id: "h2",
    name: "小标题",
    aliases: ["h2", "heading", "小标题", "二级标题"],
    shortcutLabel: "/h2",
    preview: "H2",
    before: "## ",
    after: "",
  },
  {
    kind: "block",
    id: "h3",
    name: "三级标题",
    aliases: ["h3", "heading", "三级标题"],
    shortcutLabel: "/h3",
    preview: "H3",
    before: "### ",
    after: "",
  },
  {
    kind: "block",
    id: "todo",
    name: "待办",
    aliases: ["todo", "task", "check", "待办", "任务"],
    shortcutLabel: "/待办",
    preview: "[ ]",
    before: "- [ ] ",
    after: "",
  },
  {
    kind: "block",
    id: "list",
    name: "列表",
    aliases: ["list", "bullet", "列表", "无序列表"],
    shortcutLabel: "/列表",
    preview: "•",
    before: "- ",
    after: "",
  },
  {
    kind: "block",
    id: "ol",
    name: "编号列表",
    aliases: ["ol", "number", "编号列表", "有序列表"],
    shortcutLabel: "/ol",
    preview: "1.",
    before: "1. ",
    after: "",
  },
  {
    kind: "block",
    id: "quote",
    name: "引用",
    aliases: ["quote", "引用"],
    shortcutLabel: "/引用",
    preview: "›",
    before: "> ",
    after: "",
  },
  {
    kind: "block",
    id: "code",
    name: "代码块",
    aliases: ["code", "fence", "代码块"],
    shortcutLabel: "/code",
    preview: "` `",
    before: "```\n",
    after: "\n```",
  },
  {
    kind: "block",
    id: "hr",
    name: "分隔线",
    aliases: ["hr", "rule", "divider", "分隔线"],
    shortcutLabel: "/hr",
    preview: "—",
    before: "---\n",
    after: "",
  },
  {
    kind: "block",
    id: "table",
    name: "表格",
    aliases: ["table", "表格"],
    shortcutLabel: "/table",
    preview: "▤",
    before: "| ",
    after: " |  |\n| --- | --- |\n|  |  |",
  },

  // Calx 3.0 ActionItem metadata shortcuts
  {
    kind: "meta",
    id: "important",
    name: "切换重要",
    aliases: ["important", "重要"],
    shortcutLabel: "/重要",
    preview: "★",
    apply: (d) => ({ important: !d.important }),
    isActive: (d) => d.important,
  },
  {
    kind: "meta",
    id: "urgent",
    name: "切换紧急",
    aliases: ["urgent", "紧急"],
    shortcutLabel: "/紧急",
    preview: "!",
    apply: (d) => ({ urgent: !d.urgent }),
    isActive: (d) => d.urgent,
  },
  {
    kind: "meta",
    id: "short",
    name: "体量：小事",
    aliases: ["short", "短", "小事", "小"],
    shortcutLabel: "/小事",
    preview: "小事",
    apply: () => ({ size: "short" }),
    isActive: (d) => d.size === "short",
  },
  {
    kind: "meta",
    id: "medium",
    name: "体量：中等",
    aliases: ["medium", "中", "中等"],
    shortcutLabel: "/中等",
    preview: "中等",
    apply: () => ({ size: "medium" }),
    isActive: (d) => d.size === "medium",
  },
  {
    kind: "meta",
    id: "long",
    name: "体量：大块",
    aliases: ["long", "长", "大块", "大"],
    shortcutLabel: "/大块",
    preview: "大块",
    apply: () => ({ size: "long" }),
    isActive: (d) => d.size === "long",
  },
  {
    kind: "meta",
    id: "easy",
    name: "难度：轻松",
    aliases: ["easy", "轻", "轻松", "易"],
    shortcutLabel: "/轻松",
    preview: "轻松",
    apply: () => ({ difficulty: "easy" }),
    isActive: (d) => d.difficulty === "easy",
  },
  {
    kind: "meta",
    id: "hard",
    name: "难度：费脑",
    aliases: ["hard", "难", "费脑"],
    shortcutLabel: "/费脑",
    preview: "费脑",
    apply: () => ({ difficulty: "hard" }),
    isActive: (d) => d.difficulty === "hard",
  },
  {
    kind: "meta",
    id: "daily",
    name: "重复：每日",
    aliases: ["daily", "每日", "每天"],
    shortcutLabel: "/每日",
    preview: "↻",
    apply: () => ({ repeat_rule: "daily" }),
    isActive: (d) => d.repeat_rule === "daily",
  },
  {
    kind: "meta",
    id: "weekdays",
    name: "重复：工作日",
    aliases: ["weekdays", "工作日"],
    shortcutLabel: "/工作日",
    preview: "↻",
    apply: () => ({ repeat_rule: "weekdays" }),
    isActive: (d) => d.repeat_rule === "weekdays",
  },
  {
    kind: "meta",
    id: "weekends",
    name: "重复：周末",
    aliases: ["weekends", "周末"],
    shortcutLabel: "/周末",
    preview: "↻",
    apply: () => ({ repeat_rule: "weekends" }),
    isActive: (d) => d.repeat_rule === "weekends",
  },
];

/** Task-first ordering: the things you set on a task come before document headings. */
const ORDER = ["todo", "important", "urgent", "short", "medium", "long", "easy", "hard", "daily", "weekdays", "weekends", "list", "ol", "quote", "h1", "h2", "h3", "code", "table", "hr"];
const ORDERED: readonly SlashCommand[] = [...SLASH_COMMANDS].sort((a, b) => {
  const ia = ORDER.indexOf(a.id);
  const ib = ORDER.indexOf(b.id);
  return (ia < 0 ? ORDER.length : ia) - (ib < 0 ? ORDER.length : ib);
});

export function filterSlashCommands(query: string): SlashCommand[] {
  const q = query.trim().toLowerCase();
  if (q === "") {
    return [...ORDERED];
  }
  return ORDERED.filter((cmd) => {
    if (cmd.name.toLowerCase().includes(q)) return true;
    return cmd.aliases.some((alias) => alias.toLowerCase().includes(q));
  });
}

export interface SlashMenuProps {
  commands: SlashCommand[];
  selectedIndex: number;
  draft: ActionItemDraft;
  /** Caret coordinates relative to the editor stage container. */
  anchor: { x: number; y: number; h: number };
  containerWidth: number;
  containerHeight: number;
  onSelectIndex: (index: number) => void;
  onApply: (cmd: SlashCommand) => void;
}

const MENU_WIDTH = 248;
const ROW_HEIGHT = 34;
const MAX_VISIBLE_ROWS = 6;

export function SlashMenu({
  commands,
  selectedIndex,
  draft,
  anchor,
  containerWidth,
  containerHeight,
  onSelectIndex,
  onApply,
}: SlashMenuProps) {
  const listboxId = useId();
  const listRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const container = listRef.current;
    if (!container) return;
    const active = container.querySelector<HTMLElement>(
      `[data-slash-index="${selectedIndex}"]`,
    );
    if (active && typeof active.scrollIntoView === "function") {
      active.scrollIntoView({ block: "nearest" });
    }
  }, [selectedIndex]);

  if (commands.length === 0) return null;

  const width = Math.min(MENU_WIDTH, Math.max(180, containerWidth - 16));
  const estHeight = Math.min(commands.length, MAX_VISIBLE_ROWS) * ROW_HEIGHT + 12;

  const left = Math.max(8, Math.min(anchor.x, containerWidth - width - 8));
  const belowY = anchor.y + anchor.h + 6;
  const aboveY = anchor.y - estHeight - 6;
  const top =
    belowY + estHeight > containerHeight - 8 && aboveY >= 8
      ? aboveY
      : Math.max(8, Math.min(belowY, Math.max(8, containerHeight - estHeight - 8)));

  return (
    <div
      id={listboxId}
      ref={listRef}
      role="listbox"
      aria-label="插入段落或快捷属性"
      className="calx-sheet__slash-menu"
      style={{ left: `${left}px`, top: `${top}px`, width: `${width}px` }}
      onMouseDown={(e) => {
        // Keep textarea focus intact while interacting with the slash menu
        e.preventDefault();
      }}
    >
      {commands.map((cmd, idx) => {
        const isSelected = idx === selectedIndex;
        const metaActive = cmd.kind === "meta" && cmd.isActive(draft);
        return (
          <button
            key={cmd.id}
            type="button"
            role="option"
            aria-selected={isSelected}
            data-slash-index={idx}
            className={
              "calx-sheet__slash-item" +
              (isSelected ? " calx-sheet__slash-item--selected" : "") +
              (cmd.kind === "meta" ? " calx-sheet__slash-item--meta" : "")
            }
            onMouseEnter={() => onSelectIndex(idx)}
            onMouseDown={(e) => {
              e.preventDefault();
              onApply(cmd);
            }}
          >
            <span className="calx-sheet__slash-preview" aria-hidden="true">
              {cmd.preview}
            </span>
            <span className="calx-sheet__slash-name">{cmd.name}</span>
            {metaActive && <span className="calx-sheet__slash-state">已启用</span>}
            <span className="calx-sheet__slash-alias">{cmd.shortcutLabel}</span>
          </button>
        );
      })}
    </div>
  );
}
