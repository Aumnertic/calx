import type { CalEvent, FlowSnapshot, FocusSessionView } from "../types";
import { addDays, getZone, instant } from "../time";
import { eventSpan, fmtSpan, hhmm } from "../copy";

export const HOUR_MS = 3_600_000;
export const MIN_MS = 60_000;

const TICK_MIN_GAP_PX = 22;
const TICK_NOW_CLEARANCE_PX = 15;

export interface SleepSessionLike {
  id: string;
  screen_off_at_ms: number;
  sleep_start_ms: number;
  wake_at_ms: number;
  lie_in_bed_mins: number;
  dismissed_alarm_count: number;
  source: string;
}

export type ActualBlockKind = "working" | "resting" | "free" | "sleeping";

export interface ActualBlock {
  id: string;
  kind: ActualBlockKind;
  start: number;
  end: number;
  label: string;
  mergeKey: string;
  eventId: string | null;
  todoId: string | null;
  current: boolean;
  sleep?: SleepSessionLike;
  /** First real FocusSession DB id backing this block (null for synthetic gaps or sleep). */
  firstSessionId: string | null;
  /** Last real FocusSession DB id backing this block (equals firstSessionId unless merged). */
  lastSessionId: string | null;
  /** Unclamped DB start timestamp (before clipping to [dayStart, dayEnd]). */
  origStartMs: number;
  /** Unclamped DB end timestamp (null when the backing session is still open). */
  origEndMs: number | null;
  /** True when backed by a real FocusSession or SleepSession that can be edited via API. */
  editable: boolean;
}

export interface LinkedSlice {
  start: number;
  end: number;
  current: boolean;
}

export interface PlanWall {
  event: CalEvent;
  start: number;
  end: number;
  col: number;
  cols: number;
  isPast: boolean;
  isLive: boolean;
  linkedWorkedMs: number;
  hasLinkedCurrent: boolean;
  linkedSlices: LinkedSlice[];
}

export type ScaleIntervalKind = "active" | "sleep" | "free" | "future";

export interface ScaleSegment {
  t0: number;
  t1: number;
  y0: number;
  y1: number;
  kind: ScaleIntervalKind;
}

export interface TimeScale {
  from: number;
  to: number;
  totalPx: number;
  segments: ScaleSegment[];
  y: (t: number) => number;
  spanPx: (start: number, end: number) => number;
}

export interface HourTick {
  time: number;
  y: number;
  label: string;
  showLabel: boolean;
  showLine: boolean;
}

export interface DayShapeData {
  date: string;
  isPastDay: boolean;
  now: number;
  from: number;
  to: number;
  dayStart: number;
  dayEnd: number;
  actuals: ActualBlock[];
  walls: PlanWall[];
  focus: number;
  rest: number;
  sleepMs: number;
  hasSleep: boolean;
  isEmpty: boolean;
  gapStart: number;
  gapEnd: number;
  nextWall: PlanWall | null;
  scale: TimeScale;
  hourTicks: HourTick[];
  ribbonHours: number[];
}

export function clampRatio(v: number, from: number, to: number): number {
  return to <= from ? 0 : (Math.min(Math.max(v, from), to) - from) / (to - from);
}

export function hourTickText(t: number, dayEnd: number): string {
  return t >= dayEnd ? "24:00" : hhmm(t);
}

export function blockDisplayName(b: ActualBlock): string {
  if (b.kind === "sleeping") return b.label.trim() || "睡眠";
  return b.label.trim() || (b.kind === "resting" ? "休息" : b.kind === "free" ? "自由时间" : "专注");
}

export function blockTitle(b: ActualBlock): string {
  if (b.kind === "sleeping" && b.sleep) {
    const s = b.sleep;
    const totalSleepMins = Math.max(0, (s.wake_at_ms - s.sleep_start_ms) / MIN_MS);
    const parts = [
      `睡眠 · ${hhmm(s.sleep_start_ms)}–${hhmm(s.wake_at_ms)}（${fmtSpan(totalSleepMins)}）`,
    ];
    if (s.screen_off_at_ms > 0 && s.screen_off_at_ms < s.sleep_start_ms) {
      const lieIn = s.lie_in_bed_mins > 0 ? `（躺床 ${s.lie_in_bed_mins} 分钟）` : "";
      parts.push(`息屏入床 ${hhmm(s.screen_off_at_ms)}${lieIn}`);
    }
    if (s.dismissed_alarm_count > 0) {
      parts.push(`关掉闹钟 ${s.dismissed_alarm_count} 次`);
    }
    return parts.join(" · ");
  }
  const name = blockDisplayName(b);
  const mins = (b.end - b.start) / MIN_MS;
  if (b.current) {
    return `${name} · ${hhmm(b.start)} 开始（已进行 ${fmtSpan(mins)}）`;
  }
  return `${name} · ${hhmm(b.start)}–${hhmm(b.end)}（${fmtSpan(mins)}）`;
}

export function wallTitle(w: PlanWall): string {
  const parts = [w.event.title, eventSpan(w.event)];
  if (w.event.location) parts.push(w.event.location);
  if (w.hasLinkedCurrent) {
    parts.push(
      w.linkedWorkedMs >= MIN_MS
        ? `已切入专注中（${fmtSpan(w.linkedWorkedMs / MIN_MS)}）`
        : "已切入专注中",
    );
  } else if (w.linkedWorkedMs >= MIN_MS) {
    parts.push(`已切入专注 ${fmtSpan(w.linkedWorkedMs / MIN_MS)}`);
  } else if (w.isLive) {
    parts.push("未切入专注");
  }
  return parts.join(" · ");
}

function isLinkedToEvent(eventId: string | null | undefined, ev: CalEvent): boolean {
  if (!eventId) return false;
  return eventId === ev.id || (ev.occurrence_id != null && eventId === ev.occurrence_id);
}

function mergeIntervals(slices: LinkedSlice[]): LinkedSlice[] {
  if (slices.length <= 1) return slices;
  const sorted = [...slices].sort((a, b) => a.start - b.start);
  const out: LinkedSlice[] = [{ ...sorted[0] }];
  for (let i = 1; i < sorted.length; i++) {
    const s = sorted[i];
    const prev = out[out.length - 1];
    if (s.start <= prev.end + 30_000) {
      prev.end = Math.max(prev.end, s.end);
      prev.current = prev.current || s.current;
    } else {
      out.push({ ...s });
    }
  }
  return out;
}

function layoutWalls(rawWalls: CalEvent[], dayStart: number, dayEnd: number, now: number): PlanWall[] {
  const clamped = rawWalls
    .map((event) => ({
      event,
      start: Math.max(event.start_at_ms, dayStart),
      end: Math.min(event.end_at_ms, dayEnd),
    }))
    .filter((w) => w.end > w.start)
    .sort((a, b) => a.start - b.start || (b.end - b.start) - (a.end - a.start));

  const shaped: PlanWall[] = [];
  let cluster: PlanWall[] = [];
  let clusterEnd = -Infinity;
  let colEnds: number[] = [];

  const flush = () => {
    const cols = Math.max(1, colEnds.length);
    for (const item of cluster) item.cols = cols;
    cluster = [];
    colEnds = [];
    clusterEnd = -Infinity;
  };

  for (const item of clamped) {
    if (cluster.length && item.start >= clusterEnd) flush();
    let col = colEnds.findIndex((end) => end <= item.start);
    if (col === -1) {
      col = colEnds.length;
      colEnds.push(item.end);
    } else {
      colEnds[col] = item.end;
    }
    clusterEnd = Math.max(clusterEnd, item.end);
    const w: PlanWall = {
      event: item.event,
      start: item.start,
      end: item.end,
      col,
      cols: 1,
      isPast: item.end <= now,
      isLive: item.start <= now && item.end > now,
      linkedWorkedMs: 0,
      hasLinkedCurrent: false,
      linkedSlices: [],
    };
    cluster.push(w);
    shaped.push(w);
  }
  if (cluster.length) flush();
  return shaped;
}

export function resolveDayBounds(
  date: string,
  timezone: string,
  fallbackNow: number,
): { dayStart: number; dayEnd: number } {
  const tz = timezone || getZone();
  try {
    const dayStart = instant(date, "00:00", tz, true);
    const dayEnd = instant(addDays(date, 1), "00:00", tz, true);
    if (dayEnd > dayStart) return { dayStart, dayEnd };
  } catch {
    // Fall through to safe UTC-aligned 24h fallback
  }
  const dayStart = fallbackNow - (((fallbackNow % (24 * HOUR_MS)) + 24 * HOUR_MS) % (24 * HOUR_MS));
  return { dayStart, dayEnd: dayStart + 24 * HOUR_MS };
}

interface Range {
  start: number;
  end: number;
}

/** Subtract `cuts` from `[start, end]`, returning non-empty sorted pieces. */
function subtractRanges(start: number, end: number, cuts: Range[]): Range[] {
  if (end <= start) return [];
  let pieces: Range[] = [{ start, end }];
  for (const cut of cuts) {
    if (cut.end <= start || cut.start >= end) continue;
    const next: Range[] = [];
    for (const p of pieces) {
      if (cut.end <= p.start || cut.start >= p.end) {
        next.push(p);
      } else {
        if (cut.start > p.start) next.push({ start: p.start, end: cut.start });
        if (cut.end < p.end) next.push({ start: cut.end, end: p.end });
      }
    }
    pieces = next;
    if (pieces.length === 0) break;
  }
  return pieces;
}

/**
 * Overlay `today_sleep` onto Reality blocks:
 * - Never overwrites explicit `working` or `resting` sessions.
 * - Replaces / splits `free` time and fills unrecorded overnight gaps up to `capEnd`.
 * - Bridges interior gaps between blocks with `free` so the Reality stream stays continuous.
 */
function overlaySleep(
  actuals: ActualBlock[],
  rawSleep: readonly SleepSessionLike[],
  dayStart: number,
  capEnd: number,
): { blocks: ActualBlock[]; sleepMs: number } {
  if (!rawSleep.length) return { blocks: actuals, sleepMs: 0 };

  const activeRanges: Range[] = actuals
    .filter((b) => b.kind === "working" || b.kind === "resting")
    .map((b) => ({ start: b.start, end: b.end }));

  // Build non-overlapping sleep blocks clamped to [dayStart, capEnd] minus active work/rest.
  const sortedSleep = [...rawSleep]
    .filter((s) => Number.isFinite(s.sleep_start_ms) && Number.isFinite(s.wake_at_ms) && s.wake_at_ms > s.sleep_start_ms)
    .sort((a, b) => a.sleep_start_ms - b.sleep_start_ms);

  const sleepBlocks: ActualBlock[] = [];
  const occupiedSleepRanges: Range[] = [];

  for (const s of sortedSleep) {
    const clampedStart = Math.max(s.sleep_start_ms, dayStart);
    const clampedEnd = Math.min(s.wake_at_ms, capEnd);
    if (clampedEnd <= clampedStart) continue;

    const pieces = subtractRanges(clampedStart, clampedEnd, [...activeRanges, ...occupiedSleepRanges]);
    pieces.forEach((p, idx) => {
      if (p.end - p.start < 1_000) return;
      occupiedSleepRanges.push(p);
      sleepBlocks.push({
        id: `sleep-${s.id}${idx > 0 ? `-${idx}` : ""}`,
        kind: "sleeping",
        start: p.start,
        end: p.end,
        label: "睡眠",
        mergeKey: `sleep:${s.id}`,
        eventId: null,
        todoId: null,
        current: false,
        sleep: s,
        firstSessionId: null,
        lastSessionId: null,
        origStartMs: s.sleep_start_ms,
        origEndMs: s.wake_at_ms,
        editable: true,
      });
    });
  }

  if (!sleepBlocks.length) return { blocks: actuals, sleepMs: 0 };

  // Split / trim `free` blocks around the inserted sleep blocks.
  const remaining: ActualBlock[] = [];
  for (const b of actuals) {
    if (b.kind !== "free") {
      remaining.push(b);
      continue;
    }
    const pieces = subtractRanges(b.start, b.end, occupiedSleepRanges);
    if (pieces.length === 0) {
      // Preserve a zero-width live `free` cursor if it sits at the exact tail.
      if (b.current) {
        remaining.push({ ...b, start: Math.max(b.start, b.end) });
      }
      continue;
    }
    pieces.forEach((p, idx) => {
      const isLastPiece = idx === pieces.length - 1;
      remaining.push({
        ...b,
        id: pieces.length === 1 ? b.id : `${b.id}-p${idx}`,
        start: p.start,
        end: p.end,
        current: b.current && isLastPiece,
      });
    });
  }

  const combined = [...remaining, ...sleepBlocks].sort(
    (a, b) => a.start - b.start || (a.current ? 1 : 0) - (b.current ? 1 : 0),
  );

  // Bridge any interior gaps (> 1s) with quiet `free` time and snap <= 1s drift.
  const continuous: ActualBlock[] = [];
  for (const item of combined) {
    const prev = continuous[continuous.length - 1];
    if (prev && item.start > prev.end + 1_000) {
      if (prev.kind === "free" && !prev.editable) {
        prev.end = item.start;
        prev.origEndMs = item.start;
      } else {
        continuous.push({
          id: `sleep-gap-${prev.end}-${item.start}`,
          kind: "free",
          start: prev.end,
          end: item.start,
          label: "自由时间",
          mergeKey: "free:自由时间",
          eventId: null,
          todoId: null,
          current: false,
          firstSessionId: null,
          lastSessionId: null,
          origStartMs: prev.end,
          origEndMs: item.start,
          editable: false,
        });
      }
    }
    const tail = continuous[continuous.length - 1];
    const snappedStart =
      tail && item.start > tail.end && item.start - tail.end <= 1_000 ? tail.end : item.start;
    if (
      tail &&
      tail.kind === "free" &&
      item.kind === "free" &&
      tail.editable === item.editable &&
      tail.mergeKey === item.mergeKey &&
      snappedStart <= tail.end + 1_000
    ) {
      tail.end = Math.max(tail.end, item.end);
      tail.current = tail.current || item.current;
      if (item.lastSessionId) tail.lastSessionId = item.lastSessionId;
      tail.origEndMs = item.origEndMs;
      continue;
    }
    continuous.push({
      ...item,
      start: snappedStart,
      end: Math.max(snappedStart, item.end),
    });
  }

  const sleepMs = sleepBlocks.reduce((acc, b) => acc + Math.max(0, b.end - b.start), 0);
  return { blocks: continuous, sleepMs };
}

/**
 * Unified strictly monotonic concave height curve for one elementary interval `[t0, t1]`
 * of duration `dtMins` (shared 1:1 with Android).
 *
 * All real elapsed intervals (`active`, `sleep`, `free`) share ONE curve with NO
 * kind-specific cap so longer intervals NEVER render shorter than shorter ones:
 *   `16 * min(1, dt / 2) + 5.2 * dt^0.55`
 *   - 5 min    -> ~28.6 px (legible single-line title)
 *   - 10 min   -> ~34.4 px (legible single-line title, never vanishes)
 *   - 30 min   -> ~49.8 px (title + time span)
 *   - 1 hour   -> ~65.4 px
 *   - 1h 38m   -> ~80.7 px
 *   - 3 hours  -> ~106.4 px (visibly taller than 1h)
 *   - 8 hours  -> ~171.1 px (visibly taller than 3h)
 *   - 14h 47m  -> ~233.3 px (nearly 3x taller than 1h 38m, never inverted)
 *
 * Unelapsed future runway (`future`) uses a compact placeholder curve capped at 76 px.
 */
export function intervalHeightPx(dtMins: number, kind: ScaleIntervalKind): number {
  if (dtMins <= 0) return 0;
  if (kind === "future") {
    const ramp = Math.min(1, dtMins / 5);
    return Math.max(0.5, Math.min(76, 16 * ramp + 18 * Math.pow(dtMins / 30, 0.45)));
  }
  const ramp = Math.min(1, dtMins / 2);
  return Math.max(0.5, 16 * ramp + 5.2 * Math.pow(dtMins, 0.55));
}

export function buildTimeScale(params: {
  from: number;
  to: number;
  now: number;
  isPastDay: boolean;
  actuals: readonly ActualBlock[];
  walls: readonly PlanWall[];
}): TimeScale {
  const { from, to, now, isPastDay, actuals, walls } = params;
  if (to <= from) {
    return {
      from,
      to,
      totalPx: 0,
      segments: [],
      y: () => 0,
      spanPx: () => 0,
    };
  }

  const clampT = (t: number) => Math.min(Math.max(t, from), to);
  const pointSet = new Set<number>([from, to]);
  if (!isPastDay && now > from && now < to) pointSet.add(now);
  for (const b of actuals) {
    const s = clampT(b.start);
    const e = clampT(b.end);
    if (e > s) {
      pointSet.add(s);
      pointSet.add(e);
    }
  }
  for (const w of walls) {
    const s = clampT(w.start);
    const e = clampT(w.end);
    if (e > s) {
      pointSet.add(s);
      pointSet.add(e);
    }
  }

  const points = Array.from(pointSet).sort((a, b) => a - b);
  const segments: ScaleSegment[] = [];
  let cursorY = 0;

  for (let i = 0; i < points.length - 1; i++) {
    const t0 = points[i];
    const t1 = points[i + 1];
    if (t1 <= t0) continue;

    const mid = (t0 + t1) / 2;
    const hasWall = walls.some((w) => w.start <= mid && w.end >= mid);
    const block = actuals.find((b) => b.start <= mid && b.end >= mid);

    let kind: ScaleIntervalKind;
    if (hasWall || block?.kind === "working" || block?.kind === "resting") {
      kind = "active";
    } else if (block?.kind === "sleeping") {
      kind = "sleep";
    } else if (!isPastDay && t0 >= now) {
      kind = "future";
    } else {
      kind = "free";
    }

    const dtMins = (t1 - t0) / MIN_MS;
    const h = intervalHeightPx(dtMins, kind);
    const y0 = cursorY;
    const y1 = cursorY + h;
    segments.push({ t0, t1, y0, y1, kind });
    cursorY = y1;
  }

  const totalPx = cursorY;

  const y = (t: number): number => {
    if (t <= from || segments.length === 0) return 0;
    if (t >= to) return totalPx;
    let lo = 0;
    let hi = segments.length - 1;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      const seg = segments[mid];
      if (t < seg.t0) hi = mid - 1;
      else if (t > seg.t1) lo = mid + 1;
      else {
        const dt = seg.t1 - seg.t0;
        if (dt <= 0) return seg.y0;
        return seg.y0 + ((t - seg.t0) / dt) * (seg.y1 - seg.y0);
      }
    }
    return totalPx;
  };

  const spanPx = (start: number, end: number): number => Math.max(0, y(end) - y(start));

  return { from, to, totalPx, segments, y, spanPx };
}

function buildHourTicks(
  from: number,
  to: number,
  dayEnd: number,
  now: number,
  isPastDay: boolean,
  scale: TimeScale,
): HourTick[] {
  const hours: number[] = [];
  for (let t = from; t <= to; t += HOUR_MS) hours.push(t);
  if (hours[hours.length - 1] < to) hours.push(to);

  const nowY = isPastDay ? -Infinity : scale.y(now);
  const ticks: HourTick[] = [];
  let lastLabelY = -Infinity;
  let lastLineY = -Infinity;

  for (const t of hours) {
    const pos = scale.y(t);
    const nearNow = !isPastDay && Math.abs(pos - nowY) < TICK_NOW_CLEARANCE_PX;
    const tooCloseLabel = pos - lastLabelY < TICK_MIN_GAP_PX;
    const showLabel = !nearNow && !tooCloseLabel;
    const showLine = showLabel || (nearNow && pos - lastLineY >= TICK_MIN_GAP_PX);

    if (!showLabel && !showLine) continue;

    ticks.push({
      time: t,
      y: pos,
      label: hourTickText(t, dayEnd),
      showLabel,
      showLine,
    });
    if (showLabel) lastLabelY = pos;
    if (showLine) lastLineY = pos;
  }

  return ticks;
}

function buildRibbonHours(from: number, to: number): number[] {
  const hours: number[] = [];
  for (let t = from; t <= to; t += HOUR_MS) hours.push(t);
  if (hours[hours.length - 1] < to) hours.push(to);

  const span = Math.max(HOUR_MS, to - from);
  const ribbonHours: number[] = [];
  for (let i = 0; i < hours.length; i++) {
    if (i === 0 || i === hours.length - 1 || i % 3 === 0) {
      ribbonHours.push(hours[i]);
    }
  }
  if (ribbonHours.length >= 3) {
    const last = ribbonHours[ribbonHours.length - 1];
    const prev = ribbonHours[ribbonHours.length - 2];
    if ((last - prev) / span < 0.1) {
      ribbonHours.splice(ribbonHours.length - 2, 1);
    }
  }
  return ribbonHours;
}

export function shapeDay(
  flow: FlowSnapshot,
  rawNow: number,
  options: { isPastDay?: boolean } = {},
): DayShapeData {
  const isPastDay = Boolean(options.isPastDay);
  const { dayStart, dayEnd } = resolveDayBounds(flow.date, flow.timezone, rawNow);
  const now = isPastDay ? dayEnd : Math.min(Math.max(rawNow, dayStart), dayEnd);

  // Live title lookup so active session titles stay in sync with NowPanel after edits.
  const todoTitles = new Map<string, string>();
  for (const r of flow.top3) todoTitles.set(r.todo.id, r.todo.title);
  for (const r of flow.rest) todoTitles.set(r.todo.id, r.todo.title);
  for (const t of flow.completed_today) todoTitles.set(t.id, t.title);
  for (const t of flow.skipped_today) todoTitles.set(t.id, t.title);

  const eventTitles = new Map<string, string>();
  for (const ev of flow.today_events) {
    eventTitles.set(ev.id, ev.title);
    if (ev.occurrence_id) eventTitles.set(ev.occurrence_id, ev.title);
  }

  // Reconcile optimistic current_session updates for today only (never bleed into past days).
  const sourceSessions: FocusSessionView[] = [...flow.today_sessions];
  const curSession = isPastDay ? null : flow.current_session;
  if (curSession && !sourceSessions.some((s) => s.id === curSession.id)) {
    for (let i = 0; i < sourceSessions.length; i++) {
      if (sourceSessions[i].ended_at_ms == null) {
        sourceSessions[i] = {
          ...sourceSessions[i],
          ended_at_ms: Math.max(sourceSessions[i].started_at_ms, curSession.started_at_ms),
        };
      }
    }
    sourceSessions.push(curSession);
  }

  const sessions = sourceSessions
    .map((s) => {
      const current = !isPastDay && s.ended_at_ms == null;
      const start = Math.max(s.started_at_ms, dayStart);
      const end =
        s.ended_at_ms == null
          ? isPastDay
            ? dayEnd
            : Math.min(Math.max(now, start), dayEnd)
          : Math.min(s.ended_at_ms, dayEnd);
      const liveLabel =
        current && s.kind === "working"
          ? (s.todo_id ? todoTitles.get(s.todo_id) : null)
            ?? (s.event_id ? eventTitles.get(s.event_id) : null)
            ?? s.label
          : s.label;
      return { ...s, start, end, current, resolvedLabel: liveLabel };
    })
    .filter((s) => (s.current ? s.start < dayEnd : s.end > s.start))
    .sort((a, b) => a.start - b.start || (a.current ? 1 : 0) - (b.current ? 1 : 0));

  let focus = 0;
  let rest = 0;
  const baseActuals: ActualBlock[] = [];
  for (const s of sessions) {
    const kind: ActualBlock["kind"] =
      s.kind === "working" || s.kind === "resting" ? s.kind : "free";
    const dur = Math.max(0, s.end - s.start);
    if (kind === "working") focus += dur;
    else if (kind === "resting") rest += dur;

    const cleanLabel = s.resolvedLabel.trim();
    const mergeKey =
      kind === "free"
        ? `free:${cleanLabel || "自由时间"}`
        : s.event_id
          ? `ev:${s.event_id}`
          : s.todo_id
            ? `todo:${s.todo_id}`
            : `lbl:${cleanLabel}`;

    const prev = baseActuals[baseActuals.length - 1];
    if (prev && s.start > prev.end + 1_000) {
      if (prev.kind === "free" && !prev.editable) {
        prev.end = s.start;
        prev.origEndMs = s.start;
      } else {
        baseActuals.push({
          id: `gap-${prev.end}-${s.start}`,
          kind: "free",
          start: prev.end,
          end: s.start,
          label: "自由时间",
          mergeKey: "free:自由时间",
          eventId: null,
          todoId: null,
          current: false,
          firstSessionId: null,
          lastSessionId: null,
          origStartMs: prev.end,
          origEndMs: s.start,
          editable: false,
        });
      }
    }

    const tail = baseActuals[baseActuals.length - 1];
    if (
      tail &&
      tail.editable &&
      tail.kind === kind &&
      tail.mergeKey === mergeKey &&
      s.start - tail.end <= 1_000
    ) {
      tail.end = Math.max(tail.end, s.end);
      tail.current = tail.current || s.current;
      tail.lastSessionId = s.id;
      tail.origEndMs = s.ended_at_ms;
      if (!tail.label && cleanLabel) tail.label = s.resolvedLabel;
      continue;
    }

    const start = tail && s.start > tail.end && s.start - tail.end <= 1_000 ? tail.end : s.start;

    baseActuals.push({
      id: s.id,
      kind,
      start,
      end: Math.max(start, s.end),
      label: s.resolvedLabel,
      mergeKey,
      eventId: s.event_id ?? null,
      todoId: s.todo_id ?? null,
      current: s.current,
      firstSessionId: s.id,
      lastSessionId: s.id,
      origStartMs: s.started_at_ms,
      origEndMs: s.ended_at_ms,
      editable: true,
    });
  }

  // Defensive optional access to `today_sleep` so compilation never depends on `types.ts` order.
  const rawSleep =
    ((flow as FlowSnapshot & { today_sleep?: SleepSessionLike[] }).today_sleep) ?? [];
  const { blocks: actuals, sleepMs } = overlaySleep(baseActuals, rawSleep, dayStart, now);

  // If historical sessions/sleep exist for today without an open tail row, bridge to `now` as `free`.
  if (!isPastDay) {
    const lastActual = actuals[actuals.length - 1];
    if (lastActual && !lastActual.current && lastActual.end < now - 1_000) {
      if (lastActual.kind === "free" && !lastActual.editable) {
        lastActual.end = now;
        lastActual.origEndMs = now;
      } else {
        actuals.push({
          id: `tail-free-${lastActual.end}`,
          kind: "free",
          start: lastActual.end,
          end: now,
          label: "自由时间",
          mergeKey: "free:自由时间",
          eventId: null,
          todoId: null,
          current: false,
          firstSessionId: null,
          lastSessionId: null,
          origStartMs: lastActual.end,
          origEndMs: now,
          editable: false,
        });
      }
    }
  }

  // Plan walls: strictly confirmed non-all-day span events (matching backend src/flow.rs).
  const rawWalls: CalEvent[] = flow.today_events.filter(
    (e) =>
      !e.all_day &&
      e.event_kind === "span" &&
      e.end_at_ms > e.start_at_ms &&
      e.status !== "cancelled" &&
      e.status !== "dismissed",
  );

  const walls = layoutWalls(rawWalls, dayStart, dayEnd, now);

  // Explicit event_id-only linkage: NEVER attribute focus to a wall by accidental clock overlap.
  for (const b of actuals) {
    if (b.kind !== "working" || !b.eventId) continue;
    for (const w of walls) {
      if (!isLinkedToEvent(b.eventId, w.event)) continue;
      const ovStart = Math.max(b.start, w.start);
      const ovEnd = Math.min(b.end, w.end);
      if (ovEnd > ovStart) {
        const isCur = !isPastDay && b.current && w.isLive;
        w.linkedSlices.push({ start: ovStart, end: ovEnd, current: isCur });
        w.linkedWorkedMs += ovEnd - ovStart;
        if (isCur) w.hasLinkedCurrent = true;
      } else if (!isPastDay && b.current && w.isLive && b.start >= w.start && b.start <= w.end) {
        w.hasLinkedCurrent = true;
      }
    }
  }

  for (const w of walls) {
    w.linkedSlices = mergeIntervals(w.linkedSlices);
  }

  const hasSleep = actuals.some((b) => b.kind === "sleeping");
  const isEmpty = actuals.length === 0 && walls.length === 0;

  let from: number;
  let to: number;
  if (isPastDay) {
    if (isEmpty) {
      from = dayStart + 8 * HOUR_MS;
      to = dayStart + 20 * HOUR_MS;
    } else {
      const firstData = Math.min(
        actuals[0]?.start ?? dayEnd,
        walls[0]?.start ?? dayEnd,
      );
      const lastData = Math.max(
        actuals[actuals.length - 1]?.end ?? dayStart,
        walls[walls.length - 1]?.end ?? dayStart,
      );
      from = Math.max(dayStart, Math.floor((firstData - dayStart) / HOUR_MS) * HOUR_MS + dayStart);
      to = Math.min(dayEnd, Math.ceil((lastData - dayStart) / HOUR_MS) * HOUR_MS + dayStart);
      if (to <= from) to = Math.min(dayEnd, from + HOUR_MS);
    }
  } else {
    const firstData = Math.min(
      actuals[0]?.start ?? now,
      walls[0]?.start ?? now,
      now - 2 * HOUR_MS,
    );
    const lastData = Math.max(
      actuals[actuals.length - 1]?.end ?? now,
      walls[walls.length - 1]?.end ?? now,
      now + 2 * HOUR_MS,
    );
    from = Math.max(dayStart, Math.floor((firstData - dayStart) / HOUR_MS) * HOUR_MS + dayStart);
    to = Math.min(dayEnd, Math.ceil((lastData - dayStart) / HOUR_MS) * HOUR_MS + dayStart);
    if (to - from < 8 * HOUR_MS) {
      to = Math.min(dayEnd, from + 8 * HOUR_MS);
      from = Math.max(dayStart, to - 8 * HOUR_MS);
    }
  }

  // Advance gapStart past any active or chained overlapping scheduled walls (today only).
  let gapStart = now;
  let nextWall: PlanWall | null = null;
  let gapEnd = now;
  if (!isPastDay) {
    for (const w of walls) {
      if (w.start <= gapStart && w.end > gapStart) {
        gapStart = Math.max(gapStart, w.end);
      }
    }
    nextWall = walls.find((w) => w.start > gapStart) ?? null;
    gapEnd = nextWall ? nextWall.start : to;
  }

  const scale = buildTimeScale({
    from,
    to,
    now,
    isPastDay,
    actuals,
    walls,
  });

  const hourTicks = buildHourTicks(from, to, dayEnd, now, isPastDay, scale);
  const ribbonHours = buildRibbonHours(from, to);

  return {
    date: flow.date,
    isPastDay,
    now,
    from,
    to,
    dayStart,
    dayEnd,
    actuals,
    walls,
    focus,
    rest,
    sleepMs,
    hasSleep,
    isEmpty,
    gapStart,
    gapEnd,
    nextWall,
    scale,
    hourTicks,
    ribbonHours,
  };
}
