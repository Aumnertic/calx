import { useMemo } from "react";
import { useCal } from "../store";
import { addDays, durationLabel, getZone, instant, localParts } from "../time";
import { useNow } from "../useNow";
import type { CalEvent, FocusSessionView } from "../types";
import { Lock, Pin } from "./Icons";

type TimelineEntry =
  | {
      key: string;
      type: "session";
      startMs: number;
      endMs: number;
      isOpen: boolean;
      session: FocusSessionView;
    }
  | {
      key: string;
      type: "event";
      startMs: number;
      endMs: number;
      event: CalEvent;
    };

const KIND_LABEL = {
  working: "专注",
  resting: "休息",
  free: "自由",
} as const;

function clampPct(value: number) {
  return Math.max(0, Math.min(100, value));
}

export function FlowTimeline() {
  const flow = useCal((s) => s.flow);
  const clockOffsetMs = useCal((s) => s.clockOffsetMs);
  const nowClient = useNow(15_000);

  const nowMs = nowClient + clockOffsetMs;
  const tz = flow?.timezone || getZone();

  const { dayStartMs, dayEndMs, allDayEvents, timedEvents, entries, workingMins, restingMins } =
    useMemo(() => {
      if (!flow) {
        return {
          dayStartMs: 0,
          dayEndMs: 1,
          allDayEvents: [] as CalEvent[],
          timedEvents: [] as CalEvent[],
          entries: [] as TimelineEntry[],
          workingMins: 0,
          restingMins: 0,
        };
      }
      const dStart = instant(flow.date, "00:00", tz, true);
      const dEnd = instant(addDays(flow.date, 1), "00:00", tz, true);
      const allDay: CalEvent[] = [];
      const timed: CalEvent[] = [];

      for (const ev of flow.today_events) {
        if (ev.all_day) allDay.push(ev);
        else timed.push(ev);
      }

      const list: TimelineEntry[] = [];
      let workSec = 0;
      let restSec = 0;

      for (const s of flow.today_sessions) {
        const sStart = Math.max(dStart, s.started_at_ms);
        const sEnd = Math.min(dEnd, s.ended_at_ms ?? nowMs);
        const spanSec = Math.max(0, Math.floor((sEnd - sStart) / 1000));
        if (s.kind === "working") workSec += spanSec;
        else if (s.kind === "resting") restSec += spanSec;
        list.push({
          key: `s-${s.id}`,
          type: "session",
          startMs: s.started_at_ms,
          endMs: s.ended_at_ms ?? nowMs,
          isOpen: s.ended_at_ms === null,
          session: s,
        });
      }

      for (const ev of timed) {
        list.push({
          key: `e-${ev.occurrence_id ?? ev.id}`,
          type: "event",
          startMs: ev.start_at_ms,
          endMs: ev.end_at_ms,
          event: ev,
        });
      }

      list.sort((a, b) => a.startMs - b.startMs || (a.type === "event" ? -1 : 1));

      return {
        dayStartMs: dStart,
        dayEndMs: dEnd,
        allDayEvents: allDay,
        timedEvents: timed,
        entries: list,
        workingMins: Math.round(workSec / 60),
        restingMins: Math.round(restSec / 60),
      };
    }, [flow, nowMs, tz]);

  if (!flow) return null;

  const daySpan = Math.max(1, dayEndMs - dayStartMs);
  const nowPct = clampPct(((nowMs - dayStartMs) / daySpan) * 100);

  const nextEventMins = flow.next_fixed_event
    ? Math.max(0, Math.round((flow.next_fixed_event.occurrence.start_at_ms - nowMs) / 60_000))
    : null;

  return (
    <aside className="flow-timeline" aria-label="今日 24 小时时间轴">
      <div className="flow-tl-head">
        <h2>今日时间轴</h2>
        {flow.active_event ? (
          <span className="flow-wall-pill active">
            <Lock />
            硬日程进行中 · {flow.active_event.title}
          </span>
        ) : flow.next_fixed_event && nextEventMins != null ? (
          <span className="flow-wall-pill" data-soon={nextEventMins < 30 || undefined}>
            <Lock />
            距下一硬日程 {durationLabel(nextEventMins)}
          </span>
        ) : (
          <span className="flow-wall-pill quiet">今日后续无硬日程</span>
        )}
      </div>

      {/* Compact 24h continuous ribbon */}
      <div className="flow-ribbon-wrap">
        <div className="flow-ribbon" aria-hidden="true">
          {flow.today_sessions.map((s) => {
            const left = clampPct(((Math.max(dayStartMs, s.started_at_ms) - dayStartMs) / daySpan) * 100);
            const right = clampPct(((Math.min(dayEndMs, s.ended_at_ms ?? nowMs) - dayStartMs) / daySpan) * 100);
            const width = Math.max(0.6, right - left);
            return (
              <span
                key={`rb-s-${s.id}`}
                className="flow-ribbon-seg"
                data-kind={s.kind}
                style={{ left: `${left}%`, width: `${width}%` }}
                title={`${KIND_LABEL[s.kind]}：${s.label || KIND_LABEL[s.kind]}`}
              />
            );
          })}
          {timedEvents.map((ev) => {
            const left = clampPct(((Math.max(dayStartMs, ev.start_at_ms) - dayStartMs) / daySpan) * 100);
            const right = clampPct(((Math.min(dayEndMs, Math.max(ev.end_at_ms, ev.start_at_ms + 900_000)) - dayStartMs) / daySpan) * 100);
            const width = Math.max(0.8, right - left);
            return (
              <span
                key={`rb-e-${ev.occurrence_id ?? ev.id}`}
                className="flow-ribbon-wall"
                data-category={ev.category}
                style={{ left: `${left}%`, width: `${width}%` }}
                title={`硬日程：${ev.title}`}
              />
            );
          })}
          <i className="flow-ribbon-now" style={{ left: `${nowPct}%` }} />
        </div>
        <div className="flow-ribbon-ticks" aria-hidden="true">
          <span>00:00</span>
          <span>06:00</span>
          <span>12:00</span>
          <span>18:00</span>
          <span>24:00</span>
        </div>
      </div>

      {/* Summary metrics */}
      <div className="flow-tl-stats">
        <span className="tl-stat" data-kind="working">
          <i />专注 <b>{durationLabel(workingMins)}</b>
        </span>
        <span className="tl-stat" data-kind="resting">
          <i />休息 <b>{durationLabel(restingMins)}</b>
        </span>
        <span className="tl-stat" data-kind="wall">
          <i />硬日程 <b>{flow.today_events.length} 场</b>
        </span>
      </div>

      {/* All-day banners */}
      {allDayEvents.length > 0 && (
        <div className="flow-allday-strip">
          {allDayEvents.map((ev) => (
            <div key={`ad-${ev.occurrence_id ?? ev.id}`} className="flow-allday-pill" data-category={ev.category}>
              <span>全天</span>
              <strong>{ev.title}</strong>
            </div>
          ))}
        </div>
      )}

      {/* Chronological stream of sessions + hard walls */}
      <div className="flow-tl-scroll">
        {entries.length === 0 ? (
          <p className="flow-tl-empty">今日暂无记录与硬日程</p>
        ) : (
          <ol className="flow-tl-list">
            {entries.map((entry) => {
              if (entry.type === "event") {
                const ev = entry.event;
                const sTime = localParts(ev.start_at_ms, tz).time;
                const eTime = localParts(ev.end_at_ms, tz).time;
                const isPoint = ev.end_at_ms <= ev.start_at_ms;
                const isNow = ev.start_at_ms <= nowMs && nowMs < ev.end_at_ms;
                return (
                  <li
                    key={entry.key}
                    className="flow-tl-item wall"
                    data-category={ev.category}
                    data-now={isNow || undefined}
                  >
                    <span className="flow-tl-time">
                      {isPoint ? sTime : `${sTime}–${eTime}`}
                    </span>
                    <div className="flow-tl-card wall">
                      <div className="flow-tl-card-head">
                        <span className="flow-wall-tag"><Lock />硬日程</span>
                        <strong>{ev.title}</strong>
                      </div>
                      {ev.location && (
                        <span className="flow-tl-meta"><Pin />{ev.location}</span>
                      )}
                    </div>
                  </li>
                );
              }

              const s = entry.session;
              const sTime = localParts(s.started_at_ms, tz).time;
              const eTime = entry.isOpen ? "此刻" : localParts(entry.endMs, tz).time;
              const durMins = Math.max(1, Math.round(Math.max(0, entry.endMs - s.started_at_ms) / 60_000));

              return (
                <li
                  key={entry.key}
                  className="flow-tl-item session"
                  data-kind={s.kind}
                  data-open={entry.isOpen || undefined}
                >
                  <span className="flow-tl-time">{sTime}–{eTime}</span>
                  <div className="flow-tl-card session" data-kind={s.kind}>
                    <div className="flow-tl-card-head">
                      <span className="flow-session-tag" data-kind={s.kind}>
                        {KIND_LABEL[s.kind]}
                      </span>
                      <strong>{s.label || KIND_LABEL[s.kind]}</strong>
                      <span className="flow-tl-dur">{durationLabel(durMins)}</span>
                    </div>
                  </div>
                </li>
              );
            })}
          </ol>
        )}
      </div>
    </aside>
  );
}
