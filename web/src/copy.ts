/* Plain-language copy: everything the user reads about time and tasks goes through here. */
import type { CalEvent, FlowSnapshot, FocusSessionView, RankedTodo, Todo } from "./types";
import { addDays, localParts, weekdayLabel, monthOf, dayOfMonth } from "./time";
import { resolveLiveEvents } from "./model";

/** 42:17 · 1:42:17 — the running clock. */
export function fmtClock(totalSecs: number) {
  const s = Math.max(0, Math.floor(totalSecs));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${sec}` : `${m}:${sec}`;
}

/** 35 分钟 · 1 小时 10 分 · 6 小时 — a span, never formatted like a time of day. */
export function fmtSpan(totalMins: number) {
  const mins = Math.max(0, Math.round(totalMins));
  if (mins < 1) return "不到 1 分钟";
  if (mins < 60) return `${mins} 分钟`;
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  return m ? `${h} 小时 ${m} 分钟` : `${h} 小时`;
}

export const hhmm = (ms: number) => localParts(ms).time;

export const SIZE_WORD = { short: "小事", medium: "中等", long: "大块" } as const;

const REASON_WORD: Record<string, string | null> = {
  "已逾期": null, // the due label already says it
  "24h内截止": null,
  "重要紧急": "重要且紧急",
  "空档正好": "空档刚好够",
  "适合整块专注": "适合整块时间",
  "高能窗口匹配": "正是精力好的时候",
  "轻快易起手": "容易上手",
  "今日习惯": null, // the repeat label already says it
  "重要事项": null, // importance is expressed by the order itself
  "紧急推进": null,
  "随时可开始": null,
};

export function repeatWord(rule: string | null | undefined) {
  if (!rule) return null;
  switch (rule) {
    case "daily": return "每天";
    case "weekdays": return "周一至周五";
    case "weekends": return "周末";
    case "workdays": return "工作日";
    case "offdays": return "休息日";
  }
  try {
    const days = JSON.parse(rule) as number[];
    return "每周" + days.map((d) => "一二三四五六日"[d - 1]).join("");
  } catch {
    return "重复";
  }
}

export interface DueInfo { text: string; tone: "warm" | "plain" }

export function dueInfo(todo: Todo, today: string, nowMs: number): DueInfo | null {
  if (todo.due_at_ms != null) {
    const local = localParts(todo.due_at_ms);
    if (todo.due_at_ms < nowMs) {
      if (local.date === today) return { text: `${local.time} 已到期`, tone: "warm" };
      return { text: overdueDays(local.date, today), tone: "warm" };
    }
    if (local.date === today) {
      const evening = local.minute >= 18 * 60;
      return { text: `${evening ? "今晚" : "今天"} ${local.time} 截止`, tone: "warm" };
    }
    if (local.date === addDays(today, 1)) return { text: `明天 ${local.time} 截止`, tone: todo.due_at_ms - nowMs <= 86_400_000 ? "warm" : "plain" };
    return { text: `${dateWord(local.date, today)}截止`, tone: "plain" };
  }
  if (todo.due_date) {
    if (todo.due_date < today) return { text: overdueDays(todo.due_date, today), tone: "warm" };
    if (todo.due_date === today) return { text: "今天截止", tone: "warm" };
    if (todo.due_date === addDays(today, 1)) return { text: "明天截止", tone: "plain" };
    return { text: `${dateWord(todo.due_date, today)}截止`, tone: "plain" };
  }
  return null;
}

function overdueDays(date: string, today: string) {
  const days = Math.round((Date.parse(today) - Date.parse(date)) / 86_400_000);
  return days <= 1 ? "过期 1 天" : `过期 ${days} 天`;
}

function dateWord(date: string, today: string) {
  const days = Math.round((Date.parse(date) - Date.parse(today)) / 86_400_000);
  if (days > 1 && days < 7) return weekdayLabel(date);
  return `${monthOf(date)} 月 ${dayOfMonth(date)} 日`;
}

export interface TaskMetaPart {
  text: string;
  tone?: "warm";
  inferred?: boolean;
}

function isReasonInferred(
  reason: string,
  todo: Todo,
  ranked: RankedTodo | null,
  inferred: ReadonlySet<string>,
): boolean {
  switch (reason) {
    case "重要紧急":
      return inferred.has("important") || (!ranked?.due_escalated && inferred.has("urgent"));
    case "空档正好":
    case "适合整块专注":
      return inferred.has("size");
    case "高能窗口匹配":
      return inferred.has("difficulty");
    case "轻快易起手":
      return (todo.size === "short" && inferred.has("size")) || (todo.difficulty === "easy" && inferred.has("difficulty"));
    case "重要事项":
      return inferred.has("important");
    case "紧急推进":
      return !ranked?.due_escalated && inferred.has("urgent");
    default:
      return false;
  }
}

/** One quiet line under a task title: two facts at most — why now, and how big/hard. */
export function taskMeta(todo: Todo, ranked: RankedTodo | null, today: string, nowMs: number): TaskMetaPart[] {
  const inferred = new Set<string>(todo.inferred_fields ?? []);
  const parts: TaskMetaPart[] = [];
  const due = dueInfo(todo, today, nowMs);
  if (due) parts.push({ text: due.text, tone: due.tone === "warm" ? "warm" : undefined });
  else {
    const repeat = repeatWord(todo.repeat_rule);
    if (repeat) parts.push({ text: repeat, inferred: inferred.has("repeat_rule") || undefined });
    else {
      for (const reason of ranked?.reasons ?? []) {
        const word = reason in REASON_WORD ? REASON_WORD[reason] : reason;
        if (word) {
          parts.push({
            text: word,
            inferred: isReasonInferred(reason, todo, ranked, inferred) || undefined,
          });
          break;
        }
      }
      if (parts.length === 0 && todo.important && inferred.has("important")) {
        parts.push({ text: "重要", inferred: true });
      }
    }
  }
  const isHard = todo.difficulty === "hard";
  const size = SIZE_WORD[(todo.size ?? "short") as keyof typeof SIZE_WORD];
  parts.push({
    text: isHard ? "费脑" : size,
    inferred: (isHard ? inferred.has("difficulty") : inferred.has("size")) || undefined,
  });
  return parts.slice(0, 2);
}

/** "距「组会」还有 35 分钟" / "「组会」进行中，到 11:30" / null */
export function wallLine(flow: FlowSnapshot, nowMs: number) {
  const { activeEvent, nextFixedEvent } = resolveLiveEvents(flow, nowMs);
  if (activeEvent) {
    return `「${activeEvent.title}」进行中，到 ${hhmm(activeEvent.end_at_ms)}`;
  }
  if (nextFixedEvent) {
    return `距「${nextFixedEvent.title}」还有 ${fmtSpan((nextFixedEvent.start_at_ms - nowMs) / 60_000)}`;
  }
  return null;
}

export function sessionTitle(s: FocusSessionView | null | undefined) {
  if (!s) return "";
  return s.label || (s.kind === "resting" ? "休息" : s.kind === "free" ? "空闲" : "专注");
}

export function eventSpan(e: CalEvent) {
  return `${hhmm(e.start_at_ms)}–${hhmm(e.end_at_ms)}`;
}
