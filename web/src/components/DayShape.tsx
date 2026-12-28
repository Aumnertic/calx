import { useLayoutEffect, useRef, useState } from "react";
import type { CalEvent, FlowSnapshot } from "../types";
import { getZone, instant } from "../time";
import { eventSpan, fmtSpan, hhmm } from "../copy";
import { useServerNow } from "./Menu";

const HOUR = 3_600_000;
const MIN = 60_000;

interface Block { kind: "working" | "resting"; start: number; end: number; label: string; linked: string | null; current: boolean }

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
  const blocks: Block[] = [];
  for (const s of sessions) {
    if (s.kind === "free") continue;
    const kind = s.kind as Block["kind"];
    if (kind === "working") focus += s.end - s.start;
    else rest += s.end - s.start;
    const linked = s.event_id ? `ev:${s.event_id}` : s.todo_id ?? null;
    const current = s.ended_at_ms == null;
    const prev = blocks[blocks.length - 1];
    if (prev && prev.kind === kind && prev.linked === linked && s.start - prev.end < 3 * MIN) {
      prev.end = Math.max(prev.end, s.end);
      prev.current = prev.current || current;
      continue;
    }
    blocks.push({ kind, start: s.start, end: s.end, label: s.label, linked, current });
  }

  const walls: CalEvent[] = flow.today_events
    .filter((e) => !e.all_day && e.end_at_ms > e.start_at_ms && e.status !== "cancelled")
    .sort((a, b) => a.start_at_ms - b.start_at_ms);

  const firstData = Math.min(blocks[0]?.start ?? now, walls[0]?.start_at_ms ?? now, now - 2 * HOUR);
  const lastData = Math.max(walls[walls.length - 1]?.end_at_ms ?? now, now + 2 * HOUR);
  let from = Math.max(dayStart, Math.floor((firstData - dayStart) / HOUR) * HOUR + dayStart);
  let to = Math.min(dayEnd, Math.ceil((lastData - dayStart) / HOUR) * HOUR + dayStart);
  if (to - from < 8 * HOUR) {
    to = Math.min(dayEnd, from + 8 * HOUR);
    from = Math.max(dayStart, to - 8 * HOUR);
  }

  const nextWall = walls.find((w) => w.start_at_ms > now) ?? null;
  const inWall = walls.some((w) => w.start_at_ms <= now && w.end_at_ms > now);
  return { from, to, blocks, walls, focus, rest, nextWall, inWall, dayStart };
}

const pct = (v: number, from: number, to: number) => `${((Math.min(Math.max(v, from), to) - from) / (to - from)) * 100}%`;

export function DayShape({ flow }: { flow: FlowSnapshot }) {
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
  const gapEnd = d.nextWall ? d.nextWall.start_at_ms : d.to;
  const gapMins = (gapEnd - now) / MIN;
  const summary = [
    d.focus >= MIN ? `专注 ${fmtSpan(d.focus / MIN)}` : "还没开始专注",
    d.rest >= MIN ? `休息 ${fmtSpan(d.rest / MIN)}` : null,
  ].filter(Boolean).join(" · ");

  return (
    <section className="day" aria-label="今天">
      <header className="sec-head">
        <h2>今天</h2>
        <span className="sec-aside">{summary}</span>
      </header>

      {/* Mobile: one horizontal ribbon */}
      <div className="ribbon" role="img" aria-label={`今天的时间分布：${summary}`}>
        <span className="ribbon-past" style={{ width: pct(now, d.from, d.to) }} />
        {d.blocks.map((b, i) => (
          <span key={i} className="rb" data-kind={b.kind} data-current={b.current || undefined} style={{ left: pct(b.start, d.from, d.to), width: `max(2px, ${((b.end - b.start) / span) * 100}%)` }} />
        ))}
        {d.walls.map((w) => (
          <span key={w.occurrence_id ?? w.id} className="rb-wall" style={{ left: pct(w.start_at_ms, d.from, d.to), width: `${((Math.min(w.end_at_ms, d.to) - Math.max(w.start_at_ms, d.from)) / span) * 100}%` }} />
        ))}
        <span className="rb-now" style={{ left: pct(now, d.from, d.to) }} />
      </div>
      <div className="ribbon-ticks" aria-hidden="true">
        {hours.filter((_, i) => i % 3 === 0).map((t) => (
          <span key={t} style={{ left: pct(t, d.from, d.to) }}>{hhmm(t).slice(0, 2)}</span>
        ))}
      </div>

      {/* Desktop: vertical spine */}
      <div className="spine" ref={spineRef} aria-hidden="true">
        {hours.map((t) => (
          <div key={t} className="sp-hour" style={{ top: pct(t, d.from, d.to) }}>
            {Math.abs(t - now) * pxPerMs >= 14 && <span>{hhmm(t)}</span>}
          </div>
        ))}
        {d.blocks.map((b, i) => {
          const h = (b.end - b.start) * pxPerMs;
          const underWall = d.walls.some((w) => w.start_at_ms < b.end && w.end_at_ms > b.start);
          const showLabel = b.kind === "working" && h >= 16 && (b.end - b.start >= 30 * MIN || b.current) && !underWall;
          return (
            <div key={i} className="sp-blk" data-kind={b.kind} data-current={b.current || undefined} data-under={underWall || undefined}
              title={`${b.label} ${hhmm(b.start)}–${hhmm(b.end)}`}
              style={{ top: pct(b.start, d.from, d.to), height: `max(${b.current ? 4 : 2}px, ${((b.end - b.start) / span) * 100}%)` }}>
              {showLabel && <span className="sp-lbl">{b.label}</span>}
            </div>
          );
        })}
        {d.walls.map((w) => {
          const h = (Math.min(w.end_at_ms, d.to) - Math.max(w.start_at_ms, d.from)) * pxPerMs;
          return (
            <div key={w.occurrence_id ?? w.id} className="sp-wall" data-past={w.end_at_ms <= now || undefined} data-tall={h >= 34 || undefined}
              style={{ top: pct(w.start_at_ms, d.from, d.to), height: `${((Math.min(w.end_at_ms, d.to) - Math.max(w.start_at_ms, d.from)) / span) * 100}%` }}>
              <span className="sp-lbl">{w.title}</span>
              {h >= 34 && <span className="sp-tm">{eventSpan(w)}</span>}
            </div>
          );
        })}
        {!d.inWall && gapMins >= 10 && (gapEnd - now) * pxPerMs >= 22 && (
          <div className="sp-gap" style={{ top: pct(now, d.from, d.to), height: `calc(${((gapEnd - now) / span) * 100}% - 10px)` }}>
            <span>{d.nextWall ? `空档 ${fmtSpan(gapMins)}` : "之后都空着"}</span>
          </div>
        )}
        <div className="sp-now" style={{ top: pct(now, d.from, d.to) }}><span>{hhmm(now)}</span></div>
      </div>
    </section>
  );
}
