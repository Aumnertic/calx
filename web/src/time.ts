import type { Local, Todo } from "./types";

export const DAY_MS = 86_400_000;
export const WEEKDAYS = ["一", "二", "三", "四", "五", "六", "日"];

let zone = "Asia/Shanghai";
export const setZone = (value: string) => { zone = value; };
export const getZone = () => zone;

const formatters = new Map<string, Intl.DateTimeFormat>();

export function localParts(ms: number, tz = zone): Local {
  let format = formatters.get(tz);
  if (!format) {
    format = new Intl.DateTimeFormat("en-GB", {
      timeZone: tz, year: "numeric", month: "2-digit", day: "2-digit",
      hour: "2-digit", minute: "2-digit", hourCycle: "h23",
    });
    formatters.set(tz, format);
  }
  const parts = Object.fromEntries(format.formatToParts(ms).map(({ type, value }) => [type, value]));
  return {
    date: `${parts.year}-${parts.month}-${parts.day}`,
    time: `${parts.hour}:${parts.minute}`,
    minute: Number(parts.hour) * 60 + Number(parts.minute),
  };
}

/** Wall-clock date + time in `tz` → epoch ms. Rejects DST gaps/overlaps unless `boundary`. */
export function instant(date: string, time: string, tz = zone, boundary = false): number {
  if (!date || !time) throw new Error("请填写完整日期和时间。");
  const target = Date.parse(`${date}T${time}:00Z`);
  if (!Number.isFinite(target)) throw new Error("日期或时间无效。");
  const wall = (ms: number) => {
    const local = localParts(ms, tz);
    return Date.parse(`${local.date}T${local.time}:00Z`);
  };
  const offsets = new Set([-DAY_MS, 0, DAY_MS].map((offset) => wall(target + offset) - (target + offset)));
  const candidates = [...offsets].map((offset) => target - offset).sort((a, b) => a - b);
  const valid = candidates.filter((ms) => wall(ms) === target);
  if (valid.length === 1 || (boundary && valid.length > 0)) return valid[0];
  if (boundary) return candidates.find((ms) => wall(ms) > target)!;
  throw new Error("这个时间因时钟切换而不存在或重复，请换一个时间。");
}

const civil = (key: string) => new Date(`${key}T00:00:00Z`);
const keyOf = (date: Date) => date.toISOString().slice(0, 10);

export const addDays = (key: string, amount: number) => keyOf(new Date(civil(key).getTime() + amount * DAY_MS));

export function addMonths(key: string, amount: number) {
  const date = civil(key);
  const day = date.getUTCDate();
  date.setUTCDate(1);
  date.setUTCMonth(date.getUTCMonth() + amount);
  const limit = civil(keyOf(date));
  limit.setUTCMonth(limit.getUTCMonth() + 1, 0);
  date.setUTCDate(Math.min(day, limit.getUTCDate()));
  return keyOf(date);
}

export const weekdayIndex = (key: string) => (civil(key).getUTCDay() + 6) % 7;
export const monday = (key: string) => addDays(key, -weekdayIndex(key));
export const monthStart = (key: string) => `${key.slice(0, 7)}-01`;
export const daysFrom = (first: string, count: number) => Array.from({ length: count }, (_, i) => addDays(first, i));
export const dayOfMonth = (key: string) => civil(key).getUTCDate();
export const monthOf = (key: string) => civil(key).getUTCMonth() + 1;
export const yearOf = (key: string) => civil(key).getUTCFullYear();
export const today = () => localParts(Date.now()).date;
export const nowMinute = () => localParts(Date.now()).minute;

export const dayLabel = (key: string) => `${monthOf(key)} 月 ${dayOfMonth(key)} 日`;
export const weekdayLabel = (key: string) => `周${WEEKDAYS[weekdayIndex(key)]}`;
export const clock = (minute: number) =>
  `${String(Math.floor(minute / 60)).padStart(2, "0")}:${String(minute % 60).padStart(2, "0")}`;

/** Difference in ISO (Monday–Sunday) calendar weeks: 0 = same week, 1 = next week, -1 = last week. */
export function isoWeekDiff(date: string, base: string): number {
  return Math.round((civil(monday(date)).getTime() - civil(monday(base)).getTime()) / (7 * DAY_MS));
}

/** ISO-week-aware Chinese weekday relative to `base`: 周X (this week), 下周X (next week), 上周X (last week). */
export function relativeWeekday(date: string, base: string): string {
  const weekDiff = isoWeekDiff(date, base);
  if (weekDiff === 0) return weekdayLabel(date);
  if (weekDiff === 1) return `下${weekdayLabel(date)}`;
  if (weekDiff === -1) return `上${weekdayLabel(date)}`;
  return dayLabel(date);
}

export function relativeDay(key: string, base = today()) {
  const diff = Math.round((civil(key).getTime() - civil(base).getTime()) / DAY_MS);
  if (diff === 0) return "今天";
  if (diff === 1) return "明天";
  if (diff === -1) return "昨天";
  if (diff > 1) {
    const weekDiff = isoWeekDiff(key, base);
    if (weekDiff === 0) return weekdayLabel(key);
    if (weekDiff === 1) return `下${weekdayLabel(key)}`;
    return dayLabel(key);
  }
  if (diff === -2) return "前天";
  const weekDiff = isoWeekDiff(key, base);
  if (weekDiff === 0) return weekdayLabel(key);
  if (weekDiff === -1) return `上${weekdayLabel(key)}`;
  return dayLabel(key);
}

export const dueDay = (todo: Todo) => todo.due_date ?? (todo.due_at_ms === null ? null : localParts(todo.due_at_ms).date);

export function dueLabel(todo: Todo) {
  if (todo.due_at_ms !== null) {
    const local = localParts(todo.due_at_ms);
    return `${relativeDay(local.date)} ${local.time}`;
  }
  return todo.due_date ? relativeDay(todo.due_date) : "";
}

export function durationLabel(minutes: number) {
  if (minutes < 60) return `${minutes} 分钟`;
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return rest ? `${hours} 小时 ${rest} 分` : `${hours} 小时`;
}
