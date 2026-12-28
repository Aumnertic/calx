import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import type { Occurrence, Todo, WorkdayItem } from "../types";
import {
  DAY_MS,
  WEEKDAYS,
  addDays,
  dayOfMonth,
  daysFrom,
  localParts,
  monthOf,
  weekdayIndex,
  weekdayLabel,
} from "../time";
import { Chevron, Close } from "./Icons";
import { useServerNow } from "./Menu";
import "../upcoming.css";

export type { Occurrence, WorkdayItem };

export interface UpcomingViewProps {
  open: boolean;
  onClose: () => void;
  events: Occurrence[];          // upcoming confirmed occurrences (from GET /v1/events)
  workdays: WorkdayItem[];       // holiday/make-up markers (from GET /v1/workdays)
  todos: Todo[];                 // active todos with due_date / due_at_ms
  todayDate: string;             // YYYY-MM-DD
  timezone: string;
  nowMs?: number;
  loading?: boolean;
  readOnly?: boolean;
  onSelectTodo?: (todo: Todo) => void;
}

const HORIZON_DAYS = 14;
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;

interface DayEventItem {
  key: string;
  event: Occurrence;
  isAllDay: boolean;
  sortMs: number;
  timeLabel: string;
  spanHint: string | null;
}

interface DayTodoItem {
  todo: Todo;
  dueDate: string;
  dueTime: string | null;
}

interface DayBucket {
  date: string;
  dayNum: number;
  monthNum: number;
  weekdayChar: string;
  weekdayText: string;
  isToday: boolean;
  isTomorrow: boolean;
  isWeekend: boolean;
  isOffDay: boolean;
  workday: WorkdayItem | null;
  events: DayEventItem[];
  todos: DayTodoItem[];
}

function diffDays(from: string, to: string): number {
  return Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / DAY_MS);
}

function shortDate(date: string): string {
  return `${monthOf(date)} 月 ${dayOfMonth(date)} 日`;
}

function useDesktopLayout(): boolean {
  const [desktop, setDesktop] = useState(() =>
    typeof window !== "undefined" ? window.matchMedia("(min-width: 768px)").matches : true,
  );
  useEffect(() => {
    if (typeof window === "undefined") return;
    const mq = window.matchMedia("(min-width: 768px)");
    const onChange = () => setDesktop(mq.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);
  return desktop;
}

function MapPinIcon() {
  return (
    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M8 14s4.5-3.9 4.5-7.4A4.5 4.5 0 1 0 3.5 6.6C3.5 10.1 8 14 8 14Z" />
      <circle cx="8" cy="6.6" r="1.4" />
    </svg>
  );
}

function isConfirmedEvent(e: Occurrence): boolean {
  return e.status !== "cancelled" && e.status !== "dismissed" && e.status !== "tentative";
}

function isActiveTodo(t: Todo): boolean {
  return !t.status || t.status === "todo";
}

function overdueDateLabel(date: string, baseDate: string): string {
  const days = diffDays(date, baseDate);
  if (days <= 0) return "今天";
  if (days === 1) return "昨天";
  if (days === 2) return "前天";
  if (days <= 6) return `${days} 天前`;
  return `${monthOf(date)}/${dayOfMonth(date)}`;
}

function todoPriorityTag(todo: Todo): { text: string; warm: boolean } | null {
  if (todo.important && todo.urgent) return { text: "重要且紧急", warm: true };
  if (todo.urgent) return { text: "紧急", warm: true };
  if (todo.important) return { text: "重要", warm: false };
  return null;
}

export function UpcomingView({
  open,
  onClose,
  events,
  workdays,
  todos,
  todayDate,
  timezone,
  nowMs,
  loading = false,
  readOnly = false,
  onSelectTodo,
}: UpcomingViewProps) {
  const tz = timezone || "Asia/Shanghai";
  const serverNow = useServerNow(30_000);
  const effectiveNow = nowMs ?? serverNow;
  const baseDate = useMemo(
    () => (DATE_RE.test(todayDate) ? todayDate : localParts(effectiveNow, tz).date),
    [todayDate, tz, effectiveNow],
  );

  const isDesktop = useDesktopLayout();
  const [selectedDate, setSelectedDate] = useState(baseDate);
  const feedRef = useRef<HTMLDivElement | null>(null);
  const drawerRef = useRef<HTMLElement | null>(null);
  const dayRefs = useRef<Map<string, HTMLElement>>(new Map());
  const scrollLockUntilRef = useRef(0);

  const setDayRef = useCallback((date: string, el: HTMLElement | null) => {
    if (el) dayRefs.current.set(date, el);
    else dayRefs.current.delete(date);
  }, []);

  // Build 14-day model: workdays, confirmed events, and dated active todos
  const { buckets, overdueTodos, laterTodoCount, totalScheduledItems, endDate } = useMemo(() => {
    const days = daysFrom(baseDate, HORIZON_DAYS);
    const end = days[days.length - 1];
    const daySet = new Set(days);
    const tomorrow = addDays(baseDate, 1);

    const wdMap = new Map<string, WorkdayItem>();
    for (const w of workdays) {
      if (w?.date) wdMap.set(w.date, w);
    }

    const eventsByDay = new Map<string, DayEventItem[]>();
    const todosByDay = new Map<string, DayTodoItem[]>();
    for (const d of days) {
      eventsByDay.set(d, []);
      todosByDay.set(d, []);
    }

    for (const ev of events) {
      if (!isConfirmedEvent(ev)) continue;
      const occKey = ev.occurrence_id || `${ev.id}:${ev.start_at_ms}`;

      if (ev.all_day) {
        const startDate = ev.start_date && DATE_RE.test(ev.start_date)
          ? ev.start_date
          : localParts(ev.start_at_ms, tz).date;
        const rawEnd = ev.end_date && DATE_RE.test(ev.end_date)
          ? ev.end_date
          : addDays(startDate, 1);
        const endDateExcl = rawEnd > startDate ? rawEnd : addDays(startDate, 1);
        const totalSpan = Math.max(1, diffDays(startDate, endDateExcl));

        for (const d of days) {
          if (d >= startDate && d < endDateExcl) {
            const step = diffDays(startDate, d) + 1;
            eventsByDay.get(d)!.push({
              key: `${occKey}:${d}`,
              event: ev,
              isAllDay: true,
              sortMs: -1,
              timeLabel: "全天",
              spanHint: totalSpan > 1 ? `第 ${step}/${totalSpan} 天` : null,
            });
          }
        }
        continue;
      }

      const startLoc = localParts(ev.start_at_ms, tz);
      const isPointLike =
        ev.event_kind === "deadline" ||
        ev.event_kind === "reminder" ||
        ev.event_kind === "point" ||
        ev.end_at_ms <= ev.start_at_ms;
      const endLoc = isPointLike ? startLoc : localParts(ev.end_at_ms, tz);

      if (daySet.has(startLoc.date)) {
        let timeLabel: string;
        let spanHint: string | null = null;
        if (isPointLike) {
          timeLabel = startLoc.time;
        } else if (endLoc.date === startLoc.date) {
          timeLabel = `${startLoc.time}–${endLoc.time}`;
        } else if (endLoc.date === addDays(startLoc.date, 1) && endLoc.time === "00:00") {
          timeLabel = `${startLoc.time}–24:00`;
        } else {
          timeLabel = `${startLoc.time}–${endLoc.time}`;
          spanHint =
            endLoc.date === addDays(startLoc.date, 1)
              ? "次日结束"
              : `至 ${monthOf(endLoc.date)}/${dayOfMonth(endLoc.date)}`;
        }
        eventsByDay.get(startLoc.date)!.push({
          key: `${occKey}:${startLoc.date}`,
          event: ev,
          isAllDay: false,
          sortMs: ev.start_at_ms,
          timeLabel,
          spanHint,
        });
      } else if (
        !isPointLike &&
        startLoc.date < baseDate &&
        (endLoc.date > baseDate || (endLoc.date === baseDate && endLoc.minute > 0))
      ) {
        eventsByDay.get(baseDate)!.push({
          key: `${occKey}:${baseDate}:cont`,
          event: ev,
          isAllDay: false,
          sortMs: -0.5,
          timeLabel: endLoc.date === baseDate ? `延续至 ${endLoc.time}` : "进行中",
          spanHint:
            endLoc.date > baseDate
              ? `至 ${monthOf(endLoc.date)}/${dayOfMonth(endLoc.date)} ${endLoc.time}`
              : null,
        });
      }
    }

    const overdue: DayTodoItem[] = [];
    let laterCount = 0;

    for (const todo of todos) {
      if (!isActiveTodo(todo)) continue;
      let dueDate: string | null = null;
      let dueTime: string | null = null;

      if (todo.due_at_ms != null) {
        const loc = localParts(todo.due_at_ms, tz);
        dueDate = loc.date;
        dueTime = loc.time;
      } else if (todo.due_date && DATE_RE.test(todo.due_date)) {
        dueDate = todo.due_date;
      }

      if (!dueDate) continue;

      const isOverdue =
        todo.due_at_ms != null
          ? todo.due_at_ms < effectiveNow
          : dueDate < baseDate;

      if (isOverdue) {
        overdue.push({ todo, dueDate, dueTime });
      } else if (daySet.has(dueDate)) {
        todosByDay.get(dueDate)!.push({ todo, dueDate, dueTime });
      } else if (dueDate > end) {
        laterCount += 1;
      }
    }

    overdue.sort((a, b) => {
      if (a.dueDate !== b.dueDate) return a.dueDate.localeCompare(b.dueDate);
      return (a.todo.due_at_ms ?? Number.MAX_SAFE_INTEGER) - (b.todo.due_at_ms ?? Number.MAX_SAFE_INTEGER);
    });

    let totalItems = 0;
    const list: DayBucket[] = days.map((date) => {
      const wdIdx = weekdayIndex(date);
      const isWeekend = wdIdx >= 5;
      const workday = wdMap.get(date) ?? null;
      const isOffDay = workday ? workday.off_day : isWeekend;

      const dayEvents = eventsByDay.get(date)!;
      dayEvents.sort((a, b) => {
        if (a.sortMs !== b.sortMs) return a.sortMs - b.sortMs;
        if (a.event.end_at_ms !== b.event.end_at_ms) return a.event.end_at_ms - b.event.end_at_ms;
        return a.event.title.localeCompare(b.event.title);
      });

      const dayTodos = todosByDay.get(date)!;
      dayTodos.sort((a, b) => {
        const aMs = a.todo.due_at_ms ?? Number.MAX_SAFE_INTEGER;
        const bMs = b.todo.due_at_ms ?? Number.MAX_SAFE_INTEGER;
        if (aMs !== bMs) return aMs - bMs;
        const aRank = (a.todo.urgent ? 2 : 0) + (a.todo.important ? 1 : 0);
        const bRank = (b.todo.urgent ? 2 : 0) + (b.todo.important ? 1 : 0);
        if (aRank !== bRank) return bRank - aRank;
        return a.todo.created_at_ms - b.todo.created_at_ms;
      });

      totalItems += dayEvents.length + dayTodos.length;

      return {
        date,
        dayNum: dayOfMonth(date),
        monthNum: monthOf(date),
        weekdayChar: WEEKDAYS[wdIdx],
        weekdayText: weekdayLabel(date),
        isToday: date === baseDate,
        isTomorrow: date === tomorrow,
        isWeekend,
        isOffDay,
        workday,
        events: dayEvents,
        todos: dayTodos,
      };
    });

    return {
      buckets: list,
      overdueTodos: overdue,
      laterTodoCount: laterCount,
      totalScheduledItems: totalItems,
      endDate: end,
    };
  }, [baseDate, effectiveNow, events, todos, tz, workdays]);

  // Reset to today & scroll top when opening
  useEffect(() => {
    if (!open) return;
    setSelectedDate(baseDate);
    if (feedRef.current) feedRef.current.scrollTop = 0;
  }, [open, baseDate]);

  // Esc key closes cleanly, lock body scroll, and move/restore keyboard focus
  useEffect(() => {
    if (!open) return;
    const prevFocused = document.activeElement as HTMLElement | null;
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    drawerRef.current?.focus({ preventScroll: true });
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !e.defaultPrevented) {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = prevOverflow;
      window.removeEventListener("keydown", onKey);
      const active = document.activeElement;
      if (!active || active === document.body || drawerRef.current?.contains(active)) {
        prevFocused?.focus?.({ preventScroll: true });
      }
    };
  }, [open, onClose]);

  const jumpToDate = useCallback((date: string) => {
    setSelectedDate(date);
    const feed = feedRef.current;
    const target = dayRefs.current.get(date);
    if (!feed || !target) return;
    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    const feedRect = feed.getBoundingClientRect();
    const targetRect = target.getBoundingClientRect();
    const nextTop = Math.max(0, feed.scrollTop + (targetRect.top - feedRect.top) - 8);
    scrollLockUntilRef.current = Date.now() + (reduced ? 80 : 480);
    feed.scrollTo({ top: nextTop, behavior: reduced ? "auto" : "smooth" });
  }, []);

  const onFeedScroll = useCallback(() => {
    if (Date.now() < scrollLockUntilRef.current) return;
    const feed = feedRef.current;
    if (!feed) return;
    const topThreshold = feed.getBoundingClientRect().top + 28;
    let current = baseDate;
    for (const b of buckets) {
      const el = dayRefs.current.get(b.date);
      if (!el) continue;
      if (el.getBoundingClientRect().top <= topThreshold) {
        current = b.date;
      } else {
        break;
      }
    }
    setSelectedDate((prev) => (prev === current ? prev : current));
  }, [baseDate, buckets]);

  const canSelectTodo = !readOnly && Boolean(onSelectTodo);
  const showInitialSkeleton = loading && totalScheduledItems === 0 && overdueTodos.length === 0;
  const isAllEmpty = !loading && totalScheduledItems === 0 && overdueTodos.length === 0;

  const selectedBucket = useMemo(
    () => buckets.find((b) => b.date === selectedDate) ?? buckets[0],
    [buckets, selectedDate],
  );

  const rangeText = `${shortDate(baseDate)} — ${shortDate(endDate)}`;

  const renderTodoRow = (item: DayTodoItem, mode: "overdue" | "upcoming", isNearDue: boolean) => {
    const { todo, dueDate, dueTime } = item;
    const timeText =
      mode === "overdue"
        ? overdueDateLabel(dueDate, baseDate)
        : dueTime
          ? `${dueTime} 截止`
          : "当日截止";
    const pri = todoPriorityTag(todo);

    const inner = (
      <>
        <span className={`up-time ${isNearDue || mode === "overdue" ? "is-due" : "is-due-plain"}`}>
          {timeText}
        </span>
        <span className="up-marker" aria-hidden="true">
          <span className="up-due-ring" data-plain={!isNearDue && mode !== "overdue" ? "" : undefined} />
        </span>
        <span className="up-body">
          <span className="up-title">{todo.title}</span>
          {(pri || (mode === "overdue" && dueTime)) && (
            <span className="up-meta">
              {mode === "overdue" && dueTime && (
                <span className="up-tag" data-tone="warm">
                  {dueDate === baseDate ? `${dueTime} 已到期` : `${dueTime} 截止`}
                </span>
              )}
              {pri && <span className="up-tag" data-tone={pri.warm ? "warm" : undefined}>{pri.text}</span>}
            </span>
          )}
        </span>
        {canSelectTodo && <Chevron className="up-chevron" />}
      </>
    );

    if (canSelectTodo) {
      return (
        <li key={todo.id}>
          <button
            type="button"
            className="up-row is-clickable"
            onClick={() => onSelectTodo?.(todo)}
          >
            {inner}
          </button>
        </li>
      );
    }

    return (
      <li key={todo.id}>
        <div className="up-row">{inner}</div>
      </li>
    );
  };

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          className="up-backdrop"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: 0.16 }}
          onPointerDown={(e) => {
            if (e.target === e.currentTarget) onClose();
          }}
        >
          <motion.aside
            ref={drawerRef}
            tabIndex={-1}
            className="up-drawer"
            role="dialog"
            aria-modal="true"
            aria-labelledby="upcoming-view-title"
            initial={isDesktop ? { opacity: 0, x: 32 } : { opacity: 0, y: 28 }}
            animate={isDesktop ? { opacity: 1, x: 0 } : { opacity: 1, y: 0 }}
            exit={
              isDesktop
                ? { opacity: 0, x: 24, transition: { duration: 0.14 } }
                : { opacity: 0, y: 20, transition: { duration: 0.14 } }
            }
            transition={{ type: "spring", stiffness: 440, damping: 38 }}
          >
            <div className="up-grabber" aria-hidden="true" />

            <header className="up-head">
              <div className="up-head-text">
                <h2 id="upcoming-view-title">近期日程</h2>
                <span className="up-range">
                  {rangeText}
                  {loading && !showInitialSkeleton ? " · 更新中…" : ""}
                </span>
              </div>
              <div className="up-head-actions">
                {selectedDate !== baseDate && (
                  <button
                    type="button"
                    className="up-today-btn"
                    onClick={() => jumpToDate(baseDate)}
                  >
                    今天
                  </button>
                )}
                <button
                  type="button"
                  className="icon-btn"
                  aria-label="关闭"
                  onClick={onClose}
                >
                  <Close />
                </button>
              </div>
            </header>

            <div className="up-strip-wrap">
              <div className="up-strip" role="group" aria-label="未来 14 天日期导航">
                {buckets.map((b, idx) => {
                  const showMonth = idx > 0 && b.dayNum === 1;
                  const evCount = b.events.length;
                  const dueCount = b.todos.length;
                  const isSelected = selectedDate === b.date;
                  const labelParts = [
                    b.isToday ? "今天" : shortDate(b.date),
                    b.weekdayText,
                    b.workday ? `${b.workday.name}${b.workday.off_day ? " 休" : " 班"}` : null,
                    evCount > 0 ? `${evCount} 项日程` : null,
                    dueCount > 0 ? `${dueCount} 项截止` : null,
                  ].filter(Boolean);

                  return (
                    <button
                      key={b.date}
                      type="button"
                      className="up-cell"
                      data-today={b.isToday || undefined}
                      data-selected={isSelected || undefined}
                      data-off={b.isOffDay || undefined}
                      aria-pressed={isSelected}
                      aria-label={labelParts.join("，")}
                      onClick={() => jumpToDate(b.date)}
                    >
                      <span className="up-cell-top">
                        {showMonth ? (
                          <span className="up-cell-month">{b.monthNum}月</span>
                        ) : (
                          b.weekdayChar
                        )}
                        {b.workday && (
                          <span
                            className="up-cell-badge"
                            data-kind={b.workday.off_day ? "off" : "work"}
                            aria-hidden="true"
                          >
                            {b.workday.off_day ? "休" : "班"}
                          </span>
                        )}
                      </span>
                      <span className="up-cell-num">{b.dayNum}</span>
                      <span className="up-dots" aria-hidden="true">
                        {evCount > 0 && (
                          <i className="up-dot up-dot-ev" data-many={evCount >= 3 || undefined} />
                        )}
                        {dueCount > 0 && (
                          <i className="up-dot up-dot-due" data-many={dueCount >= 3 || undefined} />
                        )}
                      </span>
                    </button>
                  );
                })}
              </div>

              <div className="up-legend" aria-hidden="true">
                <span className="up-legend-keys">
                  <span className="up-legend-item">
                    <i data-kind="ev" />
                    日程
                  </span>
                  <span className="up-legend-item">
                    <i data-kind="due" />
                    截止
                  </span>
                </span>
                <span>
                  {totalScheduledItems > 0 ? `共 ${totalScheduledItems} 项` : "未来 14 天"}
                </span>
              </div>
            </div>

            <div className="up-feed" ref={feedRef} onScroll={onFeedScroll}>
              {showInitialSkeleton ? (
                <div className="up-skeleton" aria-busy="true" aria-label="正在加载近期日程">
                  <div className="up-sk-group">
                    <div className="skeleton up-sk-head" />
                    <div className="skeleton up-sk-row" />
                    <div className="skeleton up-sk-row" />
                  </div>
                  <div className="up-sk-group">
                    <div className="skeleton up-sk-head" />
                    <div className="skeleton up-sk-row" />
                  </div>
                </div>
              ) : isAllEmpty ? (
                <div className="up-empty-state">
                  <p>
                    {selectedBucket && !selectedBucket.isToday
                      ? `${shortDate(selectedBucket.date)} ${selectedBucket.weekdayText} 暂无安排`
                      : "未来 14 天暂无日程与截止"}
                  </p>
                  <small>有确定时间的日程与带截止日期的待办，会按时间顺序出现在这里。</small>
                  {laterTodoCount > 0 && (
                    <p className="up-foot-note">14 天之后还有 {laterTodoCount} 项带截止日期的待办</p>
                  )}
                </div>
              ) : (
                <>
                  {overdueTodos.length > 0 && (
                    <section className="up-overdue" aria-label="已逾期的截止事项">
                      <div className="up-overdue-head">
                        <span>已逾期</span>
                        <span>{overdueTodos.length} 项</span>
                      </div>
                      <ul className="up-list">
                        {overdueTodos.map((item) => renderTodoRow(item, "overdue", true))}
                      </ul>
                    </section>
                  )}

                  {buckets.map((b) => {
                    const isEmpty = b.events.length === 0 && b.todos.length === 0;
                    const isSelected = selectedDate === b.date;
                    const isQuietEmpty = isEmpty && !b.isToday && !b.workday;

                    if (isQuietEmpty) {
                      return (
                        <section
                          key={b.date}
                          ref={(el) => setDayRef(b.date, el)}
                          className="up-day up-day-quiet"
                          data-date={b.date}
                          data-selected={isSelected || undefined}
                        >
                          <div className="up-quiet-row">
                            <span className="up-quiet-date">
                              {b.isTomorrow ? `明天 · ${shortDate(b.date)}` : shortDate(b.date)}{" "}
                              {b.weekdayText}
                            </span>
                            <span className="up-quiet-dash" aria-hidden="true" />
                            <span className="up-quiet-note">无安排</span>
                          </div>
                        </section>
                      );
                    }

                    const primaryHeading = b.isToday
                      ? "今天"
                      : b.isTomorrow
                        ? "明天"
                        : shortDate(b.date);
                    const subHeading =
                      b.isToday || b.isTomorrow
                        ? `${shortDate(b.date)} ${b.weekdayText}`
                        : b.weekdayText;
                    const holidayText = b.workday
                      ? b.workday.name
                        ? `${b.workday.name} · ${b.workday.off_day ? "休" : "班"}`
                        : b.workday.off_day
                          ? "休"
                          : "班"
                      : null;
                    const isNearDue = b.isToday || b.isTomorrow;

                    return (
                      <section
                        key={b.date}
                        ref={(el) => setDayRef(b.date, el)}
                        className="up-day"
                        data-date={b.date}
                        data-today={b.isToday || undefined}
                        data-selected={isSelected || undefined}
                      >
                        <header className="up-day-head">
                          <div className="up-day-title-group">
                            <span className="up-day-primary">{primaryHeading}</span>
                            <span className="up-day-sub">{subHeading}</span>
                            {b.workday && holidayText && (
                              <span
                                className="up-holiday-pill"
                                data-kind={b.workday.off_day ? "off" : "work"}
                              >
                                {holidayText}
                              </span>
                            )}
                          </div>
                        </header>

                        {isEmpty ? (
                          <p className="up-day-empty">
                            {b.isToday ? "今天暂无日程与截止" : "暂无安排"}
                          </p>
                        ) : (
                          <ul className="up-list">
                            {b.events.map((item) => {
                              const { event, isAllDay, timeLabel, spanHint } = item;
                              const isDeadlineEvent = event.event_kind === "deadline";
                              const hasMeta = Boolean(event.location || spanHint || isDeadlineEvent);
                              return (
                                <li key={item.key}>
                                  <div className="up-row">
                                    <span
                                      className={`up-time ${
                                        isAllDay
                                          ? "is-allday"
                                          : isDeadlineEvent
                                            ? "is-due"
                                            : ""
                                      }`}
                                    >
                                      {timeLabel}
                                    </span>
                                    <span className="up-marker" aria-hidden="true">
                                      <span
                                        className="up-rail"
                                        data-kind={isDeadlineEvent ? "deadline" : "event"}
                                      />
                                    </span>
                                    <span className="up-body">
                                      <span className="up-title">{event.title}</span>
                                      {hasMeta && (
                                        <span className="up-meta">
                                          {event.location && (
                                            <span className="up-loc" title={event.location}>
                                              <MapPinIcon />
                                              {event.location}
                                            </span>
                                          )}
                                          {spanHint && <span className="up-tag">{spanHint}</span>}
                                          {isDeadlineEvent && (
                                            <span className="up-tag" data-tone="warm">
                                              日程截止
                                            </span>
                                          )}
                                        </span>
                                      )}
                                    </span>
                                  </div>
                                </li>
                              );
                            })}
                            {b.todos.map((item) => renderTodoRow(item, "upcoming", isNearDue))}
                          </ul>
                        )}
                      </section>
                    );
                  })}

                  {laterTodoCount > 0 && (
                    <p className="up-foot-note">14 天之后还有 {laterTodoCount} 项带截止日期的待办</p>
                  )}
                </>
              )}
            </div>
          </motion.aside>
        </motion.div>
      )}
    </AnimatePresence>
  );
}

export default UpcomingView;
