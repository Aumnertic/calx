import { deferTodo } from "../actions";
import { DAY_MS, addDays, dayLabel, instant, localParts, weekdayIndex, weekdayLabel } from "../time";
import type { Todo } from "../types";
import { Clock, Reopen } from "./Icons";
import type { MenuItem } from "./Menu";
import "./deferMenu.css";

function safePresetMs(date: string, time: string, tz: string): number | null {
  try {
    return instant(date, time, tz, true);
  } catch {
    return null;
  }
}

function relativeToFlow(dateKey: string, flowDate: string): string {
  const diff = Math.round(
    (Date.parse(`${dateKey}T00:00:00Z`) - Date.parse(`${flowDate}T00:00:00Z`)) / DAY_MS,
  );
  if (diff === 0) return "今天";
  if (diff === 1) return "明天";
  if (diff === -1) return "昨天";
  if (diff > 1 && diff < 7) return weekdayLabel(dateKey);
  return dayLabel(dateKey);
}

export interface DeadlineCutoff {
  /** Exact epoch ms cutoff: any defer target strictly greater than cutoffMs is past the deadline. */
  cutoffMs: number;
  /** Quiet human-readable deadline label relative to flowDate (e.g. "今天", "1 月 20 日", "今天 18:00"). */
  label: string;
}

/**
 * Resolve a todo's hard deadline cutoff in the flow's local timezone.
 * - `due_at_ms != null` → cutoff is `due_at_ms` (`targetMs > due_at_ms` is late).
 * - `due_date != null` → cutoff is the end of `due_date` (`nextMidnight - 1`, so `targetMs >= nextMidnight` is late,
 *   while deferring to 14:00 on `due_date` is NOT late).
 */
export function getDeadlineCutoff(
  todo: Pick<Todo, "due_date" | "due_at_ms">,
  flowDate: string,
  tz: string,
): DeadlineCutoff | null {
  if (todo.due_at_ms != null && Number.isFinite(todo.due_at_ms)) {
    const p = localParts(todo.due_at_ms, tz);
    return {
      cutoffMs: todo.due_at_ms,
      label: `${relativeToFlow(p.date, flowDate)} ${p.time}`,
    };
  }
  const dueDate = todo.due_date?.trim();
  if (dueDate) {
    const nextMidnight = safePresetMs(addDays(dueDate, 1), "00:00", tz);
    if (nextMidnight != null) {
      return {
        cutoffMs: nextMidnight - 1,
        label: relativeToFlow(dueDate, flowDate),
      };
    }
  }
  return null;
}

/** Return true if deferring to `targetMs` would fall strictly after the todo's deadline. */
export function isDeferPastDeadline(
  targetMs: number,
  todo: Pick<Todo, "due_date" | "due_at_ms">,
  tz: string,
): boolean {
  if (!Number.isFinite(targetMs)) return false;
  if (todo.due_at_ms != null && Number.isFinite(todo.due_at_ms)) {
    return targetMs > todo.due_at_ms;
  }
  const dueDate = todo.due_date?.trim();
  if (dueDate) {
    const nextMidnight = safePresetMs(addDays(dueDate, 1), "00:00", tz);
    if (nextMidnight != null) {
      return targetMs >= nextMidnight;
    }
  }
  return false;
}

/** Build context-aware postpone options in the flow's local timezone. */
export function buildDeferSubmenu(todo: Todo, flowDate: string, nowMs: number, tz: string): MenuItem[] {
  const local = localParts(nowMs, tz);
  const deadline = getDeadlineCutoff(todo, flowDate, tz);
  const warnIfLate = (targetMs: number): string | undefined =>
    deadline && targetMs > deadline.cutoffMs ? "晚于截止" : undefined;
  const items: MenuItem[] = [];

  // 1. +1 hour (rounded to minute)
  const in1h = Math.ceil((nowMs + 3_600_000) / 60_000) * 60_000;
  items.push({
    label: "1 小时后",
    hint: localParts(in1h, tz).time,
    warn: warnIfLate(in1h),
    onSelect: () => void deferTodo(todo, in1h),
  });

  // 2. Tonight 19:00 (only before 18:00)
  if (local.minute < 18 * 60) {
    const tonight = safePresetMs(flowDate, "19:00", tz);
    if (tonight && tonight > nowMs + 15 * 60_000) {
      items.push({
        label: "今晚",
        hint: "19:00",
        warn: warnIfLate(tonight),
        onSelect: () => void deferTodo(todo, tonight),
      });
    }
  }

  // 3. Tomorrow 09:00
  const tomorrowDate = addDays(flowDate, 1);
  const tomorrowMs = safePresetMs(tomorrowDate, "09:00", tz);
  if (tomorrowMs && tomorrowMs > nowMs) {
    items.push({
      label: "明天",
      hint: `${weekdayLabel(tomorrowDate)} 09:00`,
      warn: warnIfLate(tomorrowMs),
      onSelect: () => void deferTodo(todo, tomorrowMs),
    });
  }

  // 4. Weekend (Sat 09:00) if Mon-Thu, else Next Monday 09:00
  const wd = weekdayIndex(flowDate); // 0=Mon .. 6=Sun
  if (wd <= 3) {
    const satDate = addDays(flowDate, 5 - wd);
    const satMs = safePresetMs(satDate, "09:00", tz);
    if (satMs && satMs > nowMs) {
      items.push({
        label: "本周末",
        hint: `${satDate.slice(5).replace("-", "/")} 09:00`,
        warn: warnIfLate(satMs),
        onSelect: () => void deferTodo(todo, satMs),
      });
    }
  } else {
    const nextMonDate = addDays(flowDate, 7 - wd);
    const nextMonMs = safePresetMs(nextMonDate, "09:00", tz);
    if (nextMonMs && nextMonMs > nowMs) {
      items.push({
        label: "下周一",
        hint: `${nextMonDate.slice(5).replace("-", "/")} 09:00`,
        warn: warnIfLate(nextMonMs),
        onSelect: () => void deferTodo(todo, nextMonMs),
      });
    }
  }

  // 5. In 3 days 09:00
  const plus3Date = addDays(flowDate, 3);
  const plus3Ms = safePresetMs(plus3Date, "09:00", tz);
  if (plus3Ms && plus3Ms > nowMs) {
    items.push({
      label: "3 天后",
      hint: `${weekdayLabel(plus3Date)} 09:00`,
      warn: warnIfLate(plus3Ms),
      onSelect: () => void deferTodo(todo, plus3Ms),
    });
  }

  // 6. Custom date/time picker inside the same popover
  const defaultCustomMs =
    todo.deferred_until_ms && todo.deferred_until_ms > nowMs
      ? todo.deferred_until_ms
      : tomorrowMs ?? in1h;
  items.push({
    label: "自选时间…",
    submenuTitle: "自选推迟时间",
    customDateTime: {
      initialMs: defaultCustomMs,
      minMs: nowMs + 60_000,
      deadlineMs: deadline?.cutoffMs,
      deadlineLabel: deadline?.label,
      tz,
      onConfirm: (ms) => void deferTodo(todo, ms),
    },
  });

  return items;
}

/** Return top-level menu item(s) for deferring, rescheduling, or clearing postpone state. */
export function deferMenuEntries(todo: Todo, flowDate: string, nowMs: number, tz: string): MenuItem[] {
  const isDeferredFuture = todo.deferred_until_ms != null && todo.deferred_until_ms > nowMs;
  const hasPassedDefer = todo.deferred_until_ms != null && todo.deferred_until_ms <= nowMs;
  const deadline = getDeadlineCutoff(todo, flowDate, tz);
  const submenuNote = deadline ? `截止：${deadline.label}` : undefined;
  const sub = buildDeferSubmenu(todo, flowDate, nowMs, tz);
  if (isDeferredFuture) {
    return [
      { label: "放回现在", icon: <Reopen />, onSelect: () => void deferTodo(todo, null) },
      { label: "改期推迟", icon: <Clock />, submenuTitle: "推迟到", submenuNote, children: sub },
    ];
  }
  if (hasPassedDefer) {
    return [
      {
        label: "重新推迟",
        icon: <Clock />,
        submenuTitle: "推迟到",
        submenuNote,
        children: [
          ...sub,
          { label: "清除原定时间", icon: <Reopen />, onSelect: () => void deferTodo(todo, null) },
        ],
      },
    ];
  }
  return [
    { label: "推迟", icon: <Clock />, submenuTitle: "推迟到", submenuNote, children: sub },
  ];
}
