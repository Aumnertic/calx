import { useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import type { CalEvent, FlowSnapshot, FocusSessionView } from "../types";
import { addDays, getZone, instant } from "../time";
import { eventSpan, fmtSpan, hhmm } from "../copy";
import { useServerNow } from "./Menu";
import "../dayshape.css";

const HOUR = 3_600_000;
const MIN = 60_000;
const MIN_HOUR_PX = 52;
const TICK_COLLISION_PX = 13;

export interface DayShapeProps {
  flow: FlowSnapshot;
}

interface ActualBlock {
  id: string;
  kind: "working" | "resting" | "free";
  start: number;
  end: number;
  label: string;
  mergeKey: string;
  eventId: string | null;
  todoId: string | null;
  current: boolean;
}

interface LinkedSlice {
  start: number;
  end: number;
  current: boolean;
}

interface PlanWall {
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

function resolveDayBounds(date: string, timezone: string, now: number): { dayStart: number; dayEnd: number } {
  const tz = timezone || getZone();
  try {
    const dayStart = instant(date, "00:00", tz, true);
    const dayEnd = instant(addDays(date, 1), "00:00", tz, true);
    if (dayEnd > dayStart) return { dayStart, dayEnd };
  } catch {
    // Fall through to safe UTC-aligned 24h fallback
  }
  const dayStart = now - (((now % (24 * HOUR)) + 24 * HOUR) % (24 * HOUR));
  return { dayStart, dayEnd: dayStart + 24 * HOUR };
}

function shape(flow: FlowSnapshot, rawNow: number) {
  const { dayStart, dayEnd } = resolveDayBounds(flow.date, flow.timezone, rawNow);
  const now = Math.min(Math.max(rawNow, dayStart), dayEnd);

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

  // Reconcile optimistic current_session updates if today_sessions has not refreshed yet.
  const sourceSessions: FocusSessionView[] = [...flow.today_sessions];
  const curSession = flow.current_session;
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
      const current = s.ended_at_ms == null;
      const start = Math.max(s.started_at_ms, dayStart);
      const end = current
        ? Math.min(Math.max(now, start), dayEnd)
        : Math.min(s.ended_at_ms as number, dayEnd);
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
  const actuals: ActualBlock[] = [];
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

    const prev = actuals[actuals.length - 1];
    // Bridge any residual gap between consecutive sessions with quiet `free` time
    // so the Reality stream never displays white holes even on legacy databases.
    if (prev && s.start > prev.end + 1_000) {
      if (prev.kind === "free") {
        prev.end = s.start;
      } else {
        actuals.push({
          id: `gap-${prev.end}-${s.start}`,
          kind: "free",
          start: prev.end,
          end: s.start,
          label: "自由时间",
          mergeKey: "free:自由时间",
          eventId: null,
          todoId: null,
          current: false,
        });
      }
    }

    const tail = actuals[actuals.length - 1];
    if (
      tail &&
      tail.kind === kind &&
      tail.mergeKey === mergeKey &&
      s.start - tail.end <= 1_000
    ) {
      tail.end = Math.max(tail.end, s.end);
      tail.current = tail.current || s.current;
      if (!tail.label && cleanLabel) tail.label = s.resolvedLabel;
      continue;
    }

    // Snap sub-second boundary drift so stacked segments meet cleanly with zero micro-gap.
    const start = tail && s.start > tail.end && s.start - tail.end <= 1_000 ? tail.end : s.start;

    actuals.push({
      id: s.id,
      kind,
      start,
      end: Math.max(start, s.end),
      label: s.resolvedLabel,
      mergeKey,
      eventId: s.event_id ?? null,
      todoId: s.todo_id ?? null,
      current: s.current,
    });
  }

  // If historical sessions exist for today without an open tail row, bridge to `now` as `free`.
  const lastActual = actuals[actuals.length - 1];
  if (lastActual && !lastActual.current && lastActual.end < now - 1_000) {
    if (lastActual.kind === "free") {
      lastActual.end = now;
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
      });
    }
  }

  // Render ALL three states continuously (zero dropped short rests, zero invisible `free` holes).
  const visibleActuals = actuals;

  // Plan walls: strictly confirmed non-all-day span events (matching backend src/flow.rs).
  const rawWalls: CalEvent[] = flow.today_events.filter(
    (e) =>
      !e.all_day
      && e.event_kind === "span"
      && e.end_at_ms > e.start_at_ms
      && e.status !== "cancelled"
      && e.status !== "dismissed",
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
        const isCur = b.current && w.isLive;
        w.linkedSlices.push({ start: ovStart, end: ovEnd, current: isCur });
        w.linkedWorkedMs += ovEnd - ovStart;
        if (isCur) w.hasLinkedCurrent = true;
      } else if (b.current && w.isLive && b.start >= w.start && b.start <= w.end) {
        w.hasLinkedCurrent = true;
      }
    }
  }

  for (const w of walls) {
    w.linkedSlices = mergeIntervals(w.linkedSlices);
  }

  const firstData = Math.min(
    visibleActuals[0]?.start ?? now,
    walls[0]?.start ?? now,
    now - 2 * HOUR,
  );
  const lastData = Math.max(
    visibleActuals[visibleActuals.length - 1]?.end ?? now,
    walls[walls.length - 1]?.end ?? now,
    now + 2 * HOUR,
  );

  let from = Math.max(dayStart, Math.floor((firstData - dayStart) / HOUR) * HOUR + dayStart);
  let to = Math.min(dayEnd, Math.ceil((lastData - dayStart) / HOUR) * HOUR + dayStart);
  if (to - from < 8 * HOUR) {
    to = Math.min(dayEnd, from + 8 * HOUR);
    from = Math.max(dayStart, to - 8 * HOUR);
  }

  // Advance gapStart past any active or chained overlapping scheduled walls.
  let gapStart = now;
  for (const w of walls) {
    if (w.start <= gapStart && w.end > gapStart) {
      gapStart = Math.max(gapStart, w.end);
    }
  }
  const nextWall = walls.find((w) => w.start > gapStart) ?? null;
  const gapEnd = nextWall ? nextWall.start : to;

  return {
    now,
    from,
    to,
    actuals: visibleActuals,
    walls,
    focus,
    rest,
    gapStart,
    gapEnd,
    nextWall,
    dayStart,
    dayEnd,
  };
}

const clampRatio = (v: number, from: number, to: number) =>
  to <= from ? 0 : (Math.min(Math.max(v, from), to) - from) / (to - from);

const pct = (v: number, from: number, to: number) => `${clampRatio(v, from, to) * 100}%`;

const hourTickText = (t: number, dayEnd: number) => (t >= dayEnd ? "24:00" : hhmm(t));

const blockDisplayName = (b: ActualBlock) =>
  b.label.trim() || (b.kind === "resting" ? "休息" : b.kind === "free" ? "自由时间" : "专注");

const blockTitle = (b: ActualBlock) => {
  const name = blockDisplayName(b);
  const mins = (b.end - b.start) / MIN;
  if (b.current) {
    return `${name} · ${hhmm(b.start)} 开始（已进行 ${fmtSpan(mins)}）`;
  }
  return `${name} · ${hhmm(b.start)}–${hhmm(b.end)}（${fmtSpan(mins)}）`;
};

const wallTitle = (w: PlanWall) => {
  const parts = [w.event.title, eventSpan(w.event)];
  if (w.event.location) parts.push(w.event.location);
  if (w.hasLinkedCurrent) {
    parts.push(
      w.linkedWorkedMs >= MIN
        ? `已切入专注中（${fmtSpan(w.linkedWorkedMs / MIN)}）`
        : "已切入专注中",
    );
  } else if (w.linkedWorkedMs >= MIN) {
    parts.push(`已切入专注 ${fmtSpan(w.linkedWorkedMs / MIN)}`);
  } else if (w.isLive) {
    parts.push("未切入专注");
  }
  return parts.join(" · ");
};

export function DayShape({ flow }: DayShapeProps) {
  const rawNow = useServerNow(1_000);
  const d = shape(flow, rawNow);
  const scrollRef = useRef<HTMLDivElement>(null);
  const spineRef = useRef<HTMLDivElement>(null);
  const scrolledDateRef = useRef<string | null>(null);
  const [spinePx, setSpinePx] = useState(0);
  const [scrollFade, setScrollFade] = useState<{ top: boolean; bottom: boolean }>({
    top: false,
    bottom: false,
  });

  const syncScrollFade = () => {
    const scroller = scrollRef.current;
    if (!scroller) return;
    const maxScroll = scroller.scrollHeight - scroller.clientHeight;
    const nextTop = maxScroll > 4 && scroller.scrollTop > 4;
    const nextBottom = maxScroll > 4 && scroller.scrollTop < maxScroll - 4;
    setScrollFade((prev) =>
      prev.top === nextTop && prev.bottom === nextBottom
        ? prev
        : { top: nextTop, bottom: nextBottom },
    );
  };

  useLayoutEffect(() => {
    const el = spineRef.current;
    const scroller = scrollRef.current;
    if (!el) return;
    const ro = new ResizeObserver(() => {
      setSpinePx(el.clientHeight);
      syncScrollFade();
    });
    ro.observe(el);
    if (scroller) ro.observe(scroller);
    setSpinePx(el.clientHeight);
    syncScrollFade();
    return () => ro.disconnect();
  }, []);

  // Auto-scroll once per day mount so `now` sits comfortably around 68% down the viewport.
  useLayoutEffect(() => {
    const scroller = scrollRef.current;
    if (!scroller || spinePx <= 0 || scroller.clientHeight <= 0) return;
    if (scrolledDateRef.current === flow.date) {
      syncScrollFade();
      return;
    }
    const nowY = 10 + clampRatio(d.now, d.from, d.to) * spinePx;
    const maxScroll = Math.max(0, scroller.scrollHeight - scroller.clientHeight);
    scroller.scrollTop = Math.max(0, Math.min(maxScroll, nowY - scroller.clientHeight * 0.68));
    scrolledDateRef.current = flow.date;
    syncScrollFade();
  }, [flow.date, spinePx, d.now, d.from, d.to]);

  const span = Math.max(HOUR, d.to - d.from);
  const totalHours = span / HOUR;
  const pxPerMs = spinePx / span;
  const hasWalls = d.walls.length > 0;
  const layoutMode = hasWalls ? "dual" : "solo";

  const hours: number[] = [];
  for (let t = d.from; t <= d.to; t += HOUR) hours.push(t);
  if (hours[hours.length - 1] < d.to) hours.push(d.to);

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

  // Detect whether a live Reality block needs the floating Live Anchor Pill below `now` (< 17px tall).
  const liveBlock = d.actuals.find((b) => b.current) ?? null;
  let liveCalloutBlock: ActualBlock | null = null;
  if (liveBlock && spinePx > 0) {
    const visStart = Math.max(liveBlock.start, d.from);
    const visEnd = Math.min(liveBlock.end, d.to);
    const boxH = Math.max(0, (visEnd - visStart) * pxPerMs - 1);
    if (boxH < 17) liveCalloutBlock = liveBlock;
  }

  const gapMins = (d.gapEnd - d.gapStart) / MIN;
  const gapPx = (d.gapEnd - d.gapStart) * pxPerMs;
  const soloCalloutOffset = !hasWalls && liveCalloutBlock ? 32 : 0;
  const usableGapPx = gapPx - soloCalloutOffset;
  const showGap = gapMins >= 10 && usableGapPx >= 18;
  const compactGap = usableGapPx < 30;

  const summary = [
    d.focus >= MIN ? `专注 ${fmtSpan(d.focus / MIN)}` : "还没开始专注",
    d.rest >= MIN ? `休息 ${fmtSpan(d.rest / MIN)}` : null,
  ].filter(Boolean).join(" · ");

  const nowRatio = clampRatio(d.now, d.from, d.to);
  const nowPctStr = `${nowRatio * 100}%`;

  // Precompute visible clamped segments & contiguous seam flags so Desktop spine and Mobile ribbon
  // render ONE unified continuous column with crisp 1px interior seams and zero holes.
  const clippedActuals = d.actuals
    .map((b) => {
      const visStart = Math.max(b.start, d.from);
      const visEnd = Math.min(b.end, d.to);
      return { b, visStart, visEnd };
    })
    .filter(({ b, visStart, visEnd }) => visEnd > visStart || b.current);

  const renderedActuals = clippedActuals.map((item, idx) => {
    const prev = clippedActuals[idx - 1];
    const next = clippedActuals[idx + 1];
    const joinedTop = prev != null && Math.abs(item.visStart - prev.visEnd) <= 2_000;
    const joinedBottom = next != null && Math.abs(next.visStart - item.visEnd) <= 2_000;
    const sameKindTop = joinedTop && prev != null && prev.b.kind === item.b.kind;
    return { ...item, joinedTop, joinedBottom, sameKindTop };
  });

  const spineStyle = {
    "--ds-hours": totalHours,
    "--ds-min-hour-px": `${MIN_HOUR_PX}px`,
  } as CSSProperties;

  return (
    <section className="day day-timeline" data-layout={layoutMode} aria-label="今天">
      <header className="sec-head">
        <h2>今天</h2>
        <span className="sec-aside">{summary}</span>
      </header>

      {/* Compact editorial legend (mobile inline / desktop lane-aligned column header) */}
      <div className="ds-legend" aria-hidden="true">
        <div className="ds-legend-lane ds-legend-lane--actual">
          {hasWalls && <span className="ds-lane-title">实际</span>}
          <span className="ds-legend-item" data-kind="working"><i />专注</span>
          <span className="ds-legend-item" data-kind="resting"><i />休息</span>
          <span className="ds-legend-item" data-kind="free"><i />自由</span>
        </div>
        {hasWalls && (
          <div className="ds-legend-lane ds-legend-lane--plan">
            <span className="ds-legend-item" data-kind="wall"><i />日程</span>
          </div>
        )}
      </div>

      {/* Mobile (< 960px): Dual-track horizontal ribbon (auto-collapses to solo track when event-free) */}
      <div className="ribbon-wrap">
        <div className="ribbon-now-track" aria-hidden="true">
          <span
            className="ribbon-now-pill"
            style={{ left: `clamp(18px, ${nowPctStr}, calc(100% - 18px))` }}
          >
            {hhmm(d.now)}
          </span>
        </div>

        <div className="ribbon" role="img" aria-label={`今天的时间分布：${summary}`}>
          {/* Top track: Reality (Continuous 24/7 stream: Focus, Rest & Free) */}
          <div className="rb-row" data-lane="actual">
            {hasWalls && <span className="rb-lane-lbl" aria-hidden="true">实际</span>}
            <div className="rb-track">
              <span className="ribbon-past" style={{ width: nowPctStr }} />
              {renderedActuals.map(({ b, visStart, visEnd, joinedTop, joinedBottom, sameKindTop }) => {
                const startPct = clampRatio(visStart, d.from, d.to) * 100;
                const endPct = clampRatio(visEnd, d.from, d.to) * 100;
                const widthPct = Math.max(0, endPct - startPct);
                const rbStyle: CSSProperties =
                  b.current && widthPct < 0.8
                    ? {
                        left: `max(0%, calc(${endPct}% - 4.25px))`,
                        width: "3.5px",
                      }
                    : {
                        left: `${startPct}%`,
                        width: `${widthPct}%`,
                      };
                return (
                  <span
                    key={b.id}
                    className="rb"
                    data-kind={b.kind}
                    data-current={b.current || undefined}
                    data-edge-top={!joinedTop || undefined}
                    data-edge-bottom={!joinedBottom || undefined}
                    data-same-kind-top={(sameKindTop && widthPct >= 1.3) || undefined}
                    title={blockTitle(b)}
                    style={rbStyle}
                  />
                );
              })}
              <span className="rb-now" style={{ left: nowPctStr }} />
            </div>
          </div>

          {/* Bottom track: Plan (Fixed Calendar Events), rendered only when events exist */}
          {hasWalls && (
            <div className="rb-row" data-lane="plan">
              <span className="rb-lane-lbl" aria-hidden="true">日程</span>
              <div className="rb-track">
                <span className="ribbon-past ribbon-past--plan" style={{ width: nowPctStr }} />
                <span className="rb-now rb-now--plan" style={{ left: nowPctStr }} />
                {d.walls.map((w) => {
                  const visStart = Math.max(w.start, d.from);
                  const visEnd = Math.min(w.end, d.to);
                  if (visEnd <= visStart) return null;
                  const visSpan = visEnd - visStart;
                  const rowStyle: CSSProperties =
                    w.cols > 1
                      ? {
                          top: `calc(2px + (100% - 4px) * ${w.col} / ${w.cols})`,
                          height: `calc((100% - 4px) / ${w.cols} - 1px)`,
                          bottom: "auto",
                        }
                      : {};
                  return (
                    <span
                      key={w.event.occurrence_id ?? w.event.id}
                      className="rb-wall"
                      data-past={w.isPast || undefined}
                      data-live={w.isLive || undefined}
                      data-linked={w.hasLinkedCurrent || w.linkedWorkedMs >= MIN || undefined}
                      title={wallTitle(w)}
                      style={{
                        left: pct(visStart, d.from, d.to),
                        width: `max(3px, ${(visSpan / span) * 100}%)`,
                        ...rowStyle,
                      }}
                    >
                      {w.linkedSlices.map((s, idx) => {
                        const sStart = Math.max(s.start, visStart);
                        const sEnd = Math.min(s.end, visEnd);
                        if (sEnd <= sStart) return null;
                        return (
                          <span
                            key={idx}
                            className="rb-wall-focus"
                            data-current={s.current || undefined}
                            style={{
                              left: `${((sStart - visStart) / visSpan) * 100}%`,
                              width: `${((sEnd - sStart) / visSpan) * 100}%`,
                            }}
                          />
                        );
                      })}
                    </span>
                  );
                })}
              </div>
            </div>
          )}
        </div>

        <div className="ribbon-ticks" aria-hidden="true">
          {ribbonHours.map((t) => {
            const ratio = clampRatio(t, d.from, d.to);
            const align = ratio <= 0.04 ? "start" : ratio >= 0.94 ? "end" : undefined;
            return (
              <span key={t} data-align={align} style={{ left: `${ratio * 100}%` }}>
                {hourTickText(t, d.dayEnd).slice(0, 2)}
              </span>
            );
          })}
        </div>
      </div>

      {/* Desktop (>= 960px) & Read-only mobile share: scrollable Dual-Lane vertical spine */}
      <div
        className="spine-scroll"
        ref={scrollRef}
        onScroll={syncScrollFade}
        data-fade-top={scrollFade.top || undefined}
        data-fade-bottom={scrollFade.bottom || undefined}
      >
        <div
          className="spine"
          ref={spineRef}
          style={spineStyle}
          role="region"
          aria-label={`今日时间轴：${summary}`}
        >
          {/* Vertical time axis spine */}
          <div className="sp-axis" aria-hidden="true" />

          {/* Whisper-quiet vertical lane divider between 实际 (58%) and 日程 (42%) */}
          {hasWalls && <div className="sp-lane-divider" aria-hidden="true" />}

          {/* Horizontal hour gridlines & labels */}
          {hours.map((t) => {
            const showTick = spinePx === 0 || Math.abs(t - d.now) * pxPerMs >= TICK_COLLISION_PX;
            return (
              <div key={t} className="sp-hour" style={{ top: pct(t, d.from, d.to) }} aria-hidden="true">
                {showTick && <span>{hourTickText(t, d.dayEnd)}</span>}
              </div>
            );
          })}

          {/* Layer 1: Quiet dashed `now` continuation across Plan lane — strictly BEHIND Plan cards */}
          {hasWalls && (
            <div className="sp-now-plan-track" style={{ top: nowPctStr }} aria-hidden="true" />
          )}

          {/* Layer 2: Continuous Reality column (Left 56% lane, or 100% in solo mode) */}
          {renderedActuals.map(({ b, visStart, visEnd, joinedTop, joinedBottom }) => {
            const visSpan = Math.max(0, visEnd - visStart);
            const rawH = visSpan * pxPerMs;
            const boxH = Math.max(0, rawH - (joinedTop ? 1 : 0));
            const heightPct = (visSpan / span) * 100;
            const topPct = clampRatio(visStart, d.from, d.to) * 100;
            const endPct = clampRatio(visEnd, d.from, d.to) * 100;

            const isLiveCallout = liveCalloutBlock?.id === b.id;
            const size =
              boxH >= 38 ? "tall" : boxH >= 20 ? "normal" : boxH >= 15 ? "compact" : "micro";

            const showLabel =
              !isLiveCallout &&
              (b.kind === "free"
                ? b.current
                  ? boxH >= 17
                  : boxH >= 24
                : size !== "micro");
            const showTime = showLabel && (b.kind === "free" ? boxH >= 42 : size === "tall");
            const displayLabel = blockDisplayName(b);

            const posStyle: CSSProperties =
              b.current && spinePx > 0 && rawH < 5
                ? {
                    top: `calc(${endPct}% - 5px)`,
                    height: "5px",
                  }
                : {
                    top: `${topPct}%`,
                    height: `max(2px, ${heightPct}%)`,
                  };

            return (
              <div
                key={b.id}
                className="sp-blk"
                data-kind={b.kind}
                data-size={isLiveCallout || !showLabel ? "micro" : size}
                data-multiline={showTime || undefined}
                data-current={b.current || undefined}
                data-edge-top={!joinedTop || undefined}
                data-edge-bottom={!joinedBottom || undefined}
                data-joined-top={joinedTop || undefined}
                title={blockTitle(b)}
                style={posStyle}
              >
                {showLabel && (
                  <div className="sp-blk-body">
                    {b.current ? (
                      <span className="sp-lbl-row">
                        <i className="sp-live-dot" aria-hidden="true" />
                        <span className="sp-lbl">{displayLabel}</span>
                      </span>
                    ) : (
                      <span className="sp-lbl">{displayLabel}</span>
                    )}
                    {showTime && (
                      <span className="sp-tm">
                        {b.current ? `${hhmm(b.start)} 开始` : `${hhmm(b.start)}–${hhmm(b.end)}`}
                      </span>
                    )}
                  </div>
                )}
              </div>
            );
          })}

          {/* Layer 2: Plan walls (Right 44% lane, with soft elapsed top wash strictly behind text) */}
          {d.walls.map((w) => {
            const visStart = Math.max(w.start, d.from);
            const visEnd = Math.min(w.end, d.to);
            if (visEnd <= visStart) return null;
            const visSpan = visEnd - visStart;
            const rawH = visSpan * pxPerMs;
            const boxH = Math.max(0, rawH - 2);
            const size =
              boxH >= 38
                ? "tall"
                : boxH >= 30
                  ? "mid"
                  : boxH >= 20
                    ? "normal"
                    : boxH >= 15
                      ? "compact"
                      : "micro";
            const topPct = clampRatio(visStart, d.from, d.to) * 100;
            const heightPct = (visSpan / span) * 100;
            const hasLinkedFocus = w.hasLinkedCurrent || w.linkedWorkedMs >= MIN;
            const elapsedPct = w.isLive ? clampRatio(d.now, visStart, visEnd) * 100 : 0;
            const isMulti = w.cols > 1;
            const wallTimeText = isMulti ? hhmm(w.start) : eventSpan(w.event);

            const colStyle: CSSProperties | undefined = isMulti
              ? {
                  left: `calc(14px + (100% - 14px) * 0.56 + (100% - 14px) * 0.44 * ${w.col} / ${w.cols})`,
                  width: `calc((100% - 14px) * 0.44 / ${w.cols} - ${w.col < w.cols - 1 ? 3 : 0}px)`,
                  right: "auto",
                }
              : undefined;

            return (
              <div
                key={w.event.occurrence_id ?? w.event.id}
                className="sp-wall"
                data-past={w.isPast || undefined}
                data-live={w.isLive || undefined}
                data-size={size}
                data-multi={isMulti || undefined}
                data-linked={hasLinkedFocus || undefined}
                data-current={w.hasLinkedCurrent || undefined}
                title={wallTitle(w)}
                style={{
                  top: `calc(${topPct}% + 1px)`,
                  height: `max(5px, calc(${heightPct}% - 2px))`,
                  ...colStyle,
                }}
              >
                {/* Soft internal elapsed top wash + rail-only `now` notch (zero horizontal line across text) */}
                {w.isLive && elapsedPct > 0 && (
                  <>
                    <span
                      className="sp-wall-elapsed"
                      style={{ height: `${elapsedPct}%` }}
                      aria-hidden="true"
                    />
                    <span
                      className="sp-wall-now-notch"
                      style={{ top: `${elapsedPct}%` }}
                      aria-hidden="true"
                    />
                  </>
                )}

                {/* Quiet inner-left emerald connector bar ONLY for explicitly event_id-linked sessions */}
                {w.linkedSlices.map((s, idx) => {
                  const sStart = Math.max(s.start, visStart);
                  const sEnd = Math.min(s.end, visEnd);
                  if (sEnd <= sStart) return null;
                  return (
                    <span
                      key={idx}
                      className="sp-wall-link-slice"
                      data-current={s.current || undefined}
                      aria-hidden="true"
                      style={{
                        top: `${((sStart - visStart) / visSpan) * 100}%`,
                        height: `max(3px, ${((sEnd - sStart) / visSpan) * 100}%)`,
                      }}
                    />
                  );
                })}

                {size !== "micro" && (
                  <div className="sp-wall-body">
                    {size === "tall" || size === "mid" ? (
                      <>
                        <span className="sp-lbl">{w.event.title}</span>
                        <span className="sp-wall-meta">
                          <span className="sp-tm">{wallTimeText}</span>
                          {hasLinkedFocus && (
                            <span
                              className="sp-wall-focus-tag"
                              data-current={w.hasLinkedCurrent || undefined}
                            >
                              <i
                                className="sp-wall-dot"
                                data-current={w.hasLinkedCurrent || undefined}
                                aria-hidden="true"
                              />
                              {w.hasLinkedCurrent ? "专注中" : "已切入"}
                            </span>
                          )}
                        </span>
                      </>
                    ) : (
                      <span className="sp-lbl-row sp-wall-inline-row">
                        <span className="sp-lbl">{w.event.title}</span>
                        {hasLinkedFocus && (
                          size === "normal" && !isMulti ? (
                            <span
                              className="sp-wall-focus-tag sp-wall-focus-tag--inline"
                              data-current={w.hasLinkedCurrent || undefined}
                            >
                              <i
                                className="sp-wall-dot"
                                data-current={w.hasLinkedCurrent || undefined}
                                aria-hidden="true"
                              />
                              {w.hasLinkedCurrent ? "专注中" : "已切入"}
                            </span>
                          ) : (
                            <i
                              className="sp-wall-dot"
                              data-current={w.hasLinkedCurrent || undefined}
                              aria-hidden="true"
                            />
                          )
                        )}
                      </span>
                    )}
                  </div>
                )}
              </div>
            );
          })}

          {/* Upcoming open gap — placed in Plan lane (dual) or full lane (solo, below any callout) */}
          {showGap && (
            <div
              className="sp-gap"
              data-compact={compactGap || undefined}
              style={{
                top: `calc(${clampRatio(d.gapStart, d.from, d.to) * 100}% + ${(compactGap ? 3 : 5) + soloCalloutOffset}px)`,
                height: `calc(${((d.gapEnd - d.gapStart) / span) * 100}% - ${(compactGap ? 6 : 10) + soloCalloutOffset}px)`,
              }}
            >
              <span>{d.nextWall ? `空档 ${fmtSpan(gapMins)}` : "之后都空着"}</span>
            </div>
          )}

          {/* Layer 5: Floating single-line Live Anchor Pill for short live Reality sessions (< 17px) */}
          {liveCalloutBlock && (
            <div
              className="sp-live-callout"
              data-kind={liveCalloutBlock.kind}
              title={blockTitle(liveCalloutBlock)}
              style={{ top: `calc(${nowPctStr} + 6px)` }}
            >
              <i className="sp-live-dot" aria-hidden="true" />
              <span className="sp-lbl">{blockDisplayName(liveCalloutBlock)}</span>
              <span className="sp-tm">{`· ${hhmm(liveCalloutBlock.start)}`}</span>
            </div>
          )}

          {/* Layer 6: `now` inverted pill + clear gap + axis dot + Reality-only solid frontier */}
          <div className="sp-now" style={{ top: nowPctStr }} aria-hidden="true">
            <span className="sp-now-pill">{hhmm(d.now)}</span>
            <i className="sp-now-dot" />
            <div className="sp-now-frontier" />
          </div>
        </div>
      </div>
    </section>
  );
}
