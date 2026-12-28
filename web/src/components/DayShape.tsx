import { useLayoutEffect, useRef, useState } from "react";
import type { CalEvent, FlowSnapshot } from "../types";
import { getZone, instant } from "../time";
import { eventSpan, fmtSpan, hhmm } from "../copy";
import { useServerNow } from "./Menu";
import "../dayshape.css";

const HOUR = 3_600_000;
const MIN = 60_000;
const MIN_SPINE_REST = 15 * MIN;

export interface DayShapeProps {
  flow: FlowSnapshot;
}

interface RawBlock {
  kind: "working" | "resting";
  start: number;
  end: number;
  label: string;
  linked: string | null;
  eventId: string | null;
  current: boolean;
}

interface WallFocusSlice {
  start: number;
  end: number;
  current: boolean;
}

interface ShapedWall {
  event: CalEvent;
  start: number;
  end: number;
  col: number;
  cols: number;
  workedMs: number;
  hasCurrentFocus: boolean;
  focusSlices: WallFocusSlice[];
  extraLabels: string[];
}

interface ExposedBlock {
  kind: "working" | "resting";
  start: number;
  end: number;
  label: string;
  current: boolean;
}

function mergeIntervals(slices: WallFocusSlice[]): WallFocusSlice[] {
  if (slices.length <= 1) return slices;
  const sorted = [...slices].sort((a, b) => a.start - b.start);
  const out: WallFocusSlice[] = [{ ...sorted[0] }];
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

function subtractWalls(start: number, end: number, walls: ShapedWall[]): [number, number][] {
  let pieces: [number, number][] = [[start, end]];
  for (const w of walls) {
    if (w.end <= start || w.start >= end) continue;
    const next: [number, number][] = [];
    for (const [a, b] of pieces) {
      if (w.end <= a || w.start >= b) {
        next.push([a, b]);
      } else {
        if (w.start > a) next.push([a, w.start]);
        if (w.end < b) next.push([w.end, b]);
      }
    }
    pieces = next;
    if (!pieces.length) break;
  }
  return pieces;
}

function layoutWalls(rawWalls: CalEvent[], dayStart: number, dayEnd: number): ShapedWall[] {
  const clamped = rawWalls
    .map((event) => ({
      event,
      start: Math.max(event.start_at_ms, dayStart),
      end: Math.min(event.end_at_ms, dayEnd),
    }))
    .filter((w) => w.end > w.start)
    .sort((a, b) => a.start - b.start || (b.end - b.start) - (a.end - a.start));

  const shaped: ShapedWall[] = [];
  let cluster: ShapedWall[] = [];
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
    const w: ShapedWall = {
      event: item.event,
      start: item.start,
      end: item.end,
      col,
      cols: 1,
      workedMs: 0,
      hasCurrentFocus: false,
      focusSlices: [],
      extraLabels: [],
    };
    cluster.push(w);
    shaped.push(w);
  }
  if (cluster.length) flush();
  return shaped;
}

function shape(flow: FlowSnapshot, now: number) {
  let dayStart: number;
  try {
    dayStart = instant(flow.date, "00:00", getZone(), true);
  } catch {
    dayStart = now - (now % (24 * HOUR));
  }
  const dayEnd = dayStart + 24 * HOUR;

  const sessions = [...flow.today_sessions]
    .map((s) => ({ ...s, end: Math.min(s.ended_at_ms ?? now, now), start: Math.max(s.started_at_ms, dayStart) }))
    .filter((s) => s.end > s.start)
    .sort((a, b) => a.start - b.start);

  let focus = 0;
  let rest = 0;
  const rawBlocks: RawBlock[] = [];
  for (const s of sessions) {
    if (s.kind === "free") continue;
    const kind = s.kind as RawBlock["kind"];
    if (kind === "working") focus += s.end - s.start;
    else rest += s.end - s.start;
    const linked = s.event_id ? `ev:${s.event_id}` : s.todo_id ?? null;
    const current = s.ended_at_ms == null;
    const prev = rawBlocks[rawBlocks.length - 1];
    if (prev && prev.kind === kind && prev.linked === linked && s.start - prev.end < 3 * MIN) {
      prev.end = Math.max(prev.end, s.end);
      prev.current = prev.current || current;
      if (!prev.label && s.label) prev.label = s.label;
      continue;
    }
    rawBlocks.push({
      kind,
      start: s.start,
      end: s.end,
      label: s.label,
      linked,
      eventId: s.event_id ?? null,
      current,
    });
  }

  const rawWalls: CalEvent[] = flow.today_events
    .filter((e) => !e.all_day && e.end_at_ms > e.start_at_ms && e.status !== "cancelled");

  const walls = layoutWalls(rawWalls, dayStart, dayEnd);

  // Absorb wall-overlapping focus sessions into the wall itself so zero nested boxes appear.
  const blocks: ExposedBlock[] = [];
  for (const b of rawBlocks) {
    if (b.kind === "working") {
      for (const w of walls) {
        const ovStart = Math.max(b.start, w.start);
        const ovEnd = Math.min(b.end, w.end);
        if (ovEnd > ovStart) {
          const isCur = b.current && ovEnd === b.end;
          w.focusSlices.push({ start: ovStart, end: ovEnd, current: isCur });
          w.workedMs += ovEnd - ovStart;
          w.hasCurrentFocus = w.hasCurrentFocus || isCur;
          const cleanLabel = b.label.trim();
          if (cleanLabel && cleanLabel !== w.event.title.trim() && !w.extraLabels.includes(cleanLabel)) {
            w.extraLabels.push(cleanLabel);
          }
        }
      }
    }

    const pieces = subtractWalls(b.start, b.end, walls);
    for (const [pStart, pEnd] of pieces) {
      const isCur = b.current && pEnd === b.end;
      if (pEnd - pStart < MIN && !isCur) continue;
      blocks.push({
        kind: b.kind,
        start: pStart,
        end: pEnd,
        label: b.label,
        current: isCur,
      });
    }
  }

  for (const w of walls) {
    w.focusSlices = mergeIntervals(w.focusSlices);
  }

  const firstData = Math.min(rawBlocks[0]?.start ?? now, walls[0]?.start ?? now, now - 2 * HOUR);
  const lastData = Math.max(walls[walls.length - 1]?.end ?? now, now + 2 * HOUR);
  let from = Math.max(dayStart, Math.floor((firstData - dayStart) / HOUR) * HOUR + dayStart);
  let to = Math.min(dayEnd, Math.ceil((lastData - dayStart) / HOUR) * HOUR + dayStart);
  if (to - from < 8 * HOUR) {
    to = Math.min(dayEnd, from + 8 * HOUR);
    from = Math.max(dayStart, to - 8 * HOUR);
  }

  const nextWall = walls.find((w) => w.start > now) ?? null;
  const inWall = walls.some((w) => w.start <= now && w.end > now);
  return { from, to, blocks, walls, focus, rest, nextWall, inWall, dayStart, dayEnd };
}

const clampRatio = (v: number, from: number, to: number) =>
  (Math.min(Math.max(v, from), to) - from) / (to - from);

const pct = (v: number, from: number, to: number) => `${clampRatio(v, from, to) * 100}%`;

const hourTickText = (t: number, dayEnd: number) => (t >= dayEnd ? "24:00" : hhmm(t));

const blockTitle = (b: ExposedBlock) => {
  const name = b.label.trim() || (b.kind === "resting" ? "休息" : "专注");
  const mins = (b.end - b.start) / MIN;
  return `${name} · ${hhmm(b.start)}–${hhmm(b.end)}（${fmtSpan(mins)}）`;
};

const wallTitle = (w: ShapedWall) => {
  const parts = [w.event.title, eventSpan(w.event)];
  if (w.event.location) parts.push(w.event.location);
  if (w.workedMs >= MIN) {
    const focusNote = w.extraLabels.length
      ? `已专注 ${fmtSpan(w.workedMs / MIN)}（${w.extraLabels.join("、")}）`
      : `已专注 ${fmtSpan(w.workedMs / MIN)}`;
    parts.push(focusNote);
  }
  return parts.join(" · ");
};

export function DayShape({ flow }: DayShapeProps) {
  const now = useServerNow(30_000);
  const d = shape(flow, now);
  const spineRef = useRef<HTMLDivElement>(null);
  const [spinePx, setSpinePx] = useState(0);

  useLayoutEffect(() => {
    const el = spineRef.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setSpinePx(el.clientHeight));
    ro.observe(el);
    setSpinePx(el.clientHeight);
    return () => ro.disconnect();
  }, []);

  const span = d.to - d.from;
  const pxPerMs = spinePx / span;
  const hours: number[] = [];
  for (let t = d.from; t <= d.to; t += HOUR) hours.push(t);

  const ribbonHours = hours.filter((_, i) => i % 3 === 0);
  const gapEnd = d.nextWall ? d.nextWall.start : d.to;
  const gapMins = (gapEnd - now) / MIN;
  const gapPx = (gapEnd - now) * pxPerMs;
  const showGap = !d.inWall && gapMins >= 10 && gapPx >= 18;
  const compactGap = gapPx < 30;

  const summary = [
    d.focus >= MIN ? `专注 ${fmtSpan(d.focus / MIN)}` : "还没开始专注",
    d.rest >= MIN ? `休息 ${fmtSpan(d.rest / MIN)}` : null,
  ].filter(Boolean).join(" · ");

  // Omit short rest intervals (< 15 min) from the timeline bars while preserving them in the header total.
  const visibleBlocks = d.blocks.filter(
    (b) => b.kind !== "resting" || b.end - b.start >= MIN_SPINE_REST,
  );

  return (
    <section className="day day-timeline" aria-label="今天">
      <header className="sec-head">
        <h2>今天</h2>
        <span className="sec-aside">{summary}</span>
      </header>
      <div className="ds-legend" aria-hidden="true">
        <span className="ds-legend-item" data-kind="working"><i />专注</span>
        <span className="ds-legend-item" data-kind="wall"><i />日程</span>
        <span className="ds-legend-item" data-kind="resting"><i />休息</span>
      </div>

      {/* Mobile: one horizontal ribbon */}
      <div className="ribbon" role="img" aria-label={`今天的时间分布：${summary}`}>
        <span className="ribbon-past" style={{ width: pct(now, d.from, d.to) }} />
        {visibleBlocks.map((b, i) => (
          <span
            key={i}
            className="rb"
            data-kind={b.kind}
            data-current={b.current || undefined}
            title={blockTitle(b)}
            style={{
              left: pct(b.start, d.from, d.to),
              width: `max(2px, ${((b.end - b.start) / span) * 100}%)`,
            }}
          />
        ))}
        {d.walls.map((w) => {
          const visStart = Math.max(w.start, d.from);
          const visEnd = Math.min(w.end, d.to);
          if (visEnd <= visStart) return null;
          const visSpan = visEnd - visStart;
          const isLive = w.start <= now && w.end > now;
          return (
            <span
              key={w.event.occurrence_id ?? w.event.id}
              className="rb-wall"
              data-past={w.end <= now || undefined}
              data-live={isLive || undefined}
              title={wallTitle(w)}
              style={{
                left: pct(visStart, d.from, d.to),
                width: `${(visSpan / span) * 100}%`,
              }}
            >
              {w.focusSlices.map((s, idx) => {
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
        <span className="rb-now" style={{ left: pct(now, d.from, d.to) }} />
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

      {/* Desktop: vertical spine */}
      <div className="spine" ref={spineRef} aria-hidden="true">
        {hours.map((t) => {
          const showTick = Math.abs(t - now) * pxPerMs >= 16;
          return (
            <div key={t} className="sp-hour" style={{ top: pct(t, d.from, d.to) }}>
              {showTick && <span>{hourTickText(t, d.dayEnd)}</span>}
            </div>
          );
        })}

        {visibleBlocks.map((b, i) => {
          const visStart = Math.max(b.start, d.from);
          const visEnd = Math.min(b.end, d.to);
          if (visEnd <= visStart) return null;
          const rawH = (visEnd - visStart) * pxPerMs;
          const boxH = Math.max(0, rawH - 2);
          const heightPct = ((visEnd - visStart) / span) * 100;
          const topPct = clampRatio(visStart, d.from, d.to) * 100;

          const size =
            b.kind === "working"
              ? boxH >= 36 ? "tall" : boxH >= 20 ? "normal" : boxH >= 12 ? "compact" : "micro"
              : boxH >= 36 ? "tall" : boxH >= 20 ? "normal" : boxH >= 11 ? "compact" : "micro";

          const showLabel = size !== "micro";
          const showTime = size === "tall";
          const displayLabel = b.label.trim() || (b.kind === "resting" ? "休息" : "专注");
          const minPx = b.current ? 4 : 3;

          return (
            <div
              key={i}
              className="sp-blk"
              data-kind={b.kind}
              data-size={size}
              data-current={b.current || undefined}
              title={blockTitle(b)}
              style={{
                top: `calc(${topPct}% + 1px)`,
                height: `max(${minPx}px, calc(${heightPct}% - 2px))`,
              }}
            >
              {showLabel && (
                b.current ? (
                  <span className="sp-lbl-row">
                    <i className="sp-live-dot" />
                    <span className="sp-lbl">{displayLabel}</span>
                  </span>
                ) : (
                  <span className="sp-lbl">{displayLabel}</span>
                )
              )}
              {showTime && <span className="sp-tm">{`${hhmm(b.start)}–${hhmm(b.end)}`}</span>}
            </div>
          );
        })}

        {d.walls.map((w) => {
          const visStart = Math.max(w.start, d.from);
          const visEnd = Math.min(w.end, d.to);
          if (visEnd <= visStart) return null;
          const visSpan = visEnd - visStart;
          const rawH = visSpan * pxPerMs;
          const boxH = Math.max(0, rawH - 2);
          const size = boxH >= 36 ? "tall" : boxH >= 18 ? "normal" : "compact";
          const topPct = clampRatio(visStart, d.from, d.to) * 100;
          const heightPct = (visSpan / span) * 100;
          const hasFocus = w.workedMs >= MIN;
          const isLive = w.start <= now && w.end > now;

          const colStyle =
            w.cols > 1
              ? {
                  left: `calc(8px + (100% - 8px) * ${w.col} / ${w.cols})`,
                  width: `calc((100% - 8px) / ${w.cols} - ${w.col < w.cols - 1 ? 4 : 0}px)`,
                  right: "auto",
                }
              : undefined;

          return (
            <div
              key={w.event.occurrence_id ?? w.event.id}
              className="sp-wall"
              data-past={w.end <= now || undefined}
              data-live={isLive || undefined}
              data-size={size}
              data-focused={hasFocus || undefined}
              data-current={w.hasCurrentFocus || undefined}
              title={wallTitle(w)}
              style={{
                top: `calc(${topPct}% + 1px)`,
                height: `max(6px, calc(${heightPct}% - 2px))`,
                ...colStyle,
              }}
            >
              {size === "compact" && hasFocus ? (
                <span className="sp-lbl-row">
                  <span className="sp-lbl">{w.event.title}</span>
                  <i className="sp-wall-dot" data-current={w.hasCurrentFocus || undefined} />
                </span>
              ) : (
                <span className="sp-lbl">{w.event.title}</span>
              )}
              {size !== "compact" && (
                <span className="sp-wall-meta">
                  <span className="sp-tm">{eventSpan(w.event)}</span>
                  {hasFocus && (
                    <span className="sp-wall-focus-tag" data-current={w.hasCurrentFocus || undefined}>
                      <i className="sp-wall-dot" data-current={w.hasCurrentFocus || undefined} />
                      {size === "tall" && (w.hasCurrentFocus ? "专注中" : "已专注")}
                    </span>
                  )}
                </span>
              )}
            </div>
          );
        })}

        {showGap && (
          <div
            className="sp-gap"
            data-compact={compactGap || undefined}
            style={{
              top: `calc(${clampRatio(now, d.from, d.to) * 100}% + ${compactGap ? 3 : 5}px)`,
              height: `calc(${((gapEnd - now) / span) * 100}% - ${compactGap ? 6 : 10}px)`,
            }}
          >
            <span>{d.nextWall ? `空档 ${fmtSpan(gapMins)}` : "之后都空着"}</span>
          </div>
        )}

        <div className="sp-now" style={{ top: pct(now, d.from, d.to) }}>
          <span>{hhmm(now)}</span>
        </div>
      </div>
    </section>
  );
}
