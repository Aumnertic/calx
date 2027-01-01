import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type FormEvent,
  type Ref,
} from "react";
import { createPortal } from "react-dom";
import type { FlowSnapshot } from "../types";
import { editFocusSession, editSleepSession } from "../actions";
import { api, apiPublic } from "../api";
import { useCal } from "../store";
import { addDays, dayOfMonth, getZone, instant, localParts, monthOf, weekdayLabel } from "../time";
import { eventSpan, fmtSpan, hhmm } from "../copy";
import { useServerNow } from "./Menu";
import {
  HOUR_MS,
  MIN_MS,
  blockDisplayName,
  blockTitle,
  clampRatio,
  hourTickText,
  shapeDay,
  wallTitle,
  type ActualBlock,
  type DayShapeData,
} from "./dayScale";
import "../dayshape.css";

const MAX_PAST_DAYS = 14;
const SCROLL_TRIGGER_TOP_PX = 80;

export interface DayShapeProps {
  flow: FlowSnapshot;
}

interface ScrollAnchor {
  prevScrollHeight: number;
  prevScrollTop: number;
}

interface EditTarget {
  block: ActualBlock;
  dayDate: string;
  x: number;
  y: number;
}

interface RenderedActual {
  b: ActualBlock;
  visStart: number;
  visEnd: number;
  joinedTop: boolean;
  joinedBottom: boolean;
  sameKindTop: boolean;
}

function buildRenderedActuals(d: DayShapeData): RenderedActual[] {
  const clipped = d.actuals
    .map((b) => {
      const visStart = Math.max(b.start, d.from);
      const visEnd = Math.min(b.end, d.to);
      return { b, visStart, visEnd };
    })
    .filter(({ b, visStart, visEnd }) => visEnd > visStart || b.current);

  return clipped.map((item, idx) => {
    const prev = clipped[idx - 1];
    const next = clipped[idx + 1];
    const joinedTop = prev != null && Math.abs(item.visStart - prev.visEnd) <= 2_000;
    const joinedBottom = next != null && Math.abs(next.visStart - item.visEnd) <= 2_000;
    const sameKindTop = joinedTop && prev != null && prev.b.kind === item.b.kind;
    return { ...item, joinedTop, joinedBottom, sameKindTop };
  });
}

function formatDayHeading(date: string, todayDate: string): string {
  const diff = Math.round(
    (Date.parse(`${date}T00:00:00Z`) - Date.parse(`${todayDate}T00:00:00Z`)) / 86_400_000,
  );
  const datePart = `${monthOf(date)}月${dayOfMonth(date)}日 ${weekdayLabel(date)}`;
  if (diff === 0) return `今天 · ${datePart}`;
  if (diff === -1) return `昨天 · ${datePart}`;
  if (diff === -2) return `前天 · ${datePart}`;
  return datePart;
}

function formatTodaySummary(d: DayShapeData): string {
  return [
    d.focus >= MIN_MS ? `专注 ${fmtSpan(d.focus / MIN_MS)}` : "还没开始专注",
    d.rest >= MIN_MS ? `休息 ${fmtSpan(d.rest / MIN_MS)}` : null,
  ]
    .filter(Boolean)
    .join(" · ");
}

function formatPastDaySummary(d: DayShapeData): string {
  if (d.focus >= MIN_MS) return `专注 ${fmtSpan(d.focus / MIN_MS)}`;
  if (d.rest >= MIN_MS) return `休息 ${fmtSpan(d.rest / MIN_MS)}`;
  if (d.sleepMs >= MIN_MS) return `睡眠 ${fmtSpan(d.sleepMs / MIN_MS)}`;
  if (d.walls.length > 0) return `${d.walls.length} 个日程`;
  return "无记录";
}

interface DayRibbonProps {
  data: DayShapeData;
  summary: string;
  ariaLabel: string;
}

function DayRibbon({ data: d, summary, ariaLabel }: DayRibbonProps) {
  const span = Math.max(HOUR_MS, d.to - d.from);
  const hasWalls = d.walls.length > 0;
  const renderedActuals = useMemo(() => buildRenderedActuals(d), [d]);
  const nowRatio = d.isPastDay ? 1 : clampRatio(d.now, d.from, d.to);
  const nowPctStr = `${nowRatio * 100}%`;

  const pct = (v: number) => `${clampRatio(v, d.from, d.to) * 100}%`;

  return (
    <div
      className="ribbon-wrap"
      data-layout={hasWalls ? "dual" : "solo"}
      data-past={d.isPastDay || undefined}
    >
      {!d.isPastDay && (
        <div className="ribbon-now-track" aria-hidden="true">
          <span
            className="ribbon-now-pill"
            style={{ left: `clamp(18px, ${nowPctStr}, calc(100% - 18px))` }}
          >
            {hhmm(d.now)}
          </span>
        </div>
      )}

      <div className="ribbon" role="img" aria-label={`${ariaLabel}：${summary}`}>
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
            {!d.isPastDay && <span className="rb-now" style={{ left: nowPctStr }} />}
          </div>
        </div>

        {hasWalls && (
          <div className="rb-row" data-lane="plan">
            <span className="rb-lane-lbl" aria-hidden="true">日程</span>
            <div className="rb-track">
              <span className="ribbon-past ribbon-past--plan" style={{ width: nowPctStr }} />
              {!d.isPastDay && <span className="rb-now rb-now--plan" style={{ left: nowPctStr }} />}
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
                    data-linked={w.hasLinkedCurrent || w.linkedWorkedMs >= MIN_MS || undefined}
                    title={wallTitle(w)}
                    style={{
                      left: pct(visStart),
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
        {d.ribbonHours.map((t) => {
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
  );
}

interface DaySpineProps {
  data: DayShapeData;
  layoutMode: "dual" | "solo";
  heading?: { label: string; summary: string };
  containerRef?: Ref<HTMLDivElement>;
  editingBlockKey?: string | null;
  onEditBlock?: (block: ActualBlock, dayDate: string, x: number, y: number) => void;
}

function DaySpine({
  data: d,
  layoutMode,
  heading,
  containerRef,
  editingBlockKey,
  onEditBlock,
}: DaySpineProps) {
  const renderedActuals = useMemo(() => buildRenderedActuals(d), [d]);
  const hasWallsLayout = layoutMode === "dual";
  const nowY = d.scale.y(d.now);
  const spineHeightPx = Math.max(120, Math.round(d.scale.totalPx));

  // Detect whether today's live Reality block needs the floating Live Anchor Pill (< 17px tall).
  let liveCalloutBlock: ActualBlock | null = null;
  if (!d.isPastDay) {
    const liveItem = renderedActuals.find((item) => item.b.current);
    if (liveItem) {
      const rawH = d.scale.spanPx(liveItem.visStart, liveItem.visEnd);
      const boxH = Math.max(0, rawH - (liveItem.joinedTop ? 1 : 0));
      if (boxH < 17) liveCalloutBlock = liveItem.b;
    }
  }

  const gapTopY = d.scale.y(d.gapStart);
  const gapEndY = d.scale.y(d.gapEnd);
  const gapPx = Math.max(0, gapEndY - gapTopY);
  const gapMins = (d.gapEnd - d.gapStart) / MIN_MS;
  const soloCalloutOffset = !hasWallsLayout && liveCalloutBlock ? 32 : 0;
  const usableGapPx = gapPx - soloCalloutOffset;
  const showGap = !d.isPastDay && gapMins >= 10 && usableGapPx >= 18;
  const compactGap = usableGapPx < 30;

  return (
    <div
      className="ds-day"
      ref={containerRef}
      data-date={d.date}
      data-past={d.isPastDay || undefined}
    >
      {heading && (
        <div className="ds-day-divider" role="heading" aria-level={3}>
          <span className="ds-day-divider-title">{heading.label}</span>
          <span className="ds-day-divider-summary">{heading.summary}</span>
        </div>
      )}

      {d.isPastDay && d.isEmpty ? (
        <div className="ds-day-empty">这一天没有专注或日程记录</div>
      ) : (
        <div
          className="spine"
          style={{ height: `${spineHeightPx}px` }}
          role="region"
          aria-label={heading ? `${heading.label}：${heading.summary}` : "今日时间轴"}
        >
          {/* Layer 1: Structural guides */}
          <div className="sp-axis" aria-hidden="true" />
          {hasWallsLayout && <div className="sp-lane-divider" aria-hidden="true" />}

          {/* Nonlinear hour ticks mapped through the exact same `scale.y(t)` */}
          {d.hourTicks.map((tick) => (
            <div
              key={tick.time}
              className="sp-hour"
              style={{ top: `${tick.y}px` }}
              aria-hidden="true"
            >
              {tick.showLabel && <span>{tick.label}</span>}
            </div>
          ))}

          {/* Quiet dashed `now` continuation across Plan lane — strictly behind Plan cards */}
          {!d.isPastDay && hasWallsLayout && (
            <div className="sp-now-plan-track" style={{ top: `${nowY}px` }} aria-hidden="true" />
          )}

          {/* Layer 2: Continuous Reality column (Left 56% lane, or 100% in solo mode) */}
          {renderedActuals.map(({ b, visStart, visEnd, joinedTop, joinedBottom }) => {
            const topY = d.scale.y(visStart);
            const endY = d.scale.y(visEnd);
            const rawH = Math.max(0, endY - topY);
            const boxH = Math.max(0, rawH - (joinedTop ? 1 : 0));

            const isLiveCallout = liveCalloutBlock?.id === b.id;
            const size =
              boxH >= 46
                ? "tall"
                : boxH >= 24
                  ? "normal"
                  : boxH >= 16
                    ? "compact"
                    : "micro";

            const showLabel =
              !isLiveCallout &&
              (b.kind === "free"
                ? b.current
                  ? boxH >= 17
                  : boxH >= 22
                : size !== "micro");
            const showTime = showLabel && boxH >= 46;
            const displayLabel = blockDisplayName(b);

            const posStyle: CSSProperties =
              b.current && rawH < 5
                ? {
                    top: `${Math.max(0, endY - 5)}px`,
                    height: "5px",
                  }
                : {
                    top: `${topY}px`,
                    height: `${Math.max(2, rawH)}px`,
                  };

            const canEdit = Boolean(onEditBlock && b.editable);
            const isEditing = canEdit && editingBlockKey === `${d.date}:${b.id}`;

            return (
              <div
                key={b.id}
                className="sp-blk"
                data-kind={b.kind}
                data-size={isLiveCallout || !showLabel ? "micro" : size}
                data-multiline={showTime || undefined}
                data-current={b.current || undefined}
                data-editable={canEdit || undefined}
                data-editing={isEditing || undefined}
                data-edge-top={!joinedTop || undefined}
                data-edge-bottom={!joinedBottom || undefined}
                data-joined-top={joinedTop || undefined}
                onContextMenu={
                  canEdit
                    ? (e) => {
                        e.preventDefault();
                        e.stopPropagation();
                        onEditBlock!(b, d.date, e.clientX, e.clientY);
                      }
                    : undefined
                }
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

          {/* Layer 2: Plan walls (Right 44% lane, aligned on exact same `scale.y(t)`) */}
          {d.walls.map((w) => {
            const visStart = Math.max(w.start, d.from);
            const visEnd = Math.min(w.end, d.to);
            if (visEnd <= visStart) return null;
            const topY = d.scale.y(visStart);
            const endY = d.scale.y(visEnd);
            const rawH = Math.max(0, endY - topY);
            const wallTop = topY + 1;
            const wallH = Math.max(5, rawH - 2);
            const boxH = Math.max(0, rawH - 2);
            const size =
              boxH >= 46
                ? "tall"
                : boxH >= 38
                  ? "mid"
                  : boxH >= 22
                    ? "normal"
                    : boxH >= 16
                      ? "compact"
                      : "micro";
            const hasLinkedFocus = w.hasLinkedCurrent || w.linkedWorkedMs >= MIN_MS;
            const elapsedPx = w.isLive ? Math.max(0, Math.min(wallH, nowY - wallTop)) : 0;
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
                  top: `${wallTop}px`,
                  height: `${wallH}px`,
                  ...colStyle,
                }}
              >
                {w.isLive && elapsedPx > 0 && (
                  <>
                    <span
                      className="sp-wall-elapsed"
                      style={{ height: `${elapsedPx}px` }}
                      aria-hidden="true"
                    />
                    <span
                      className="sp-wall-now-notch"
                      style={{ top: `${elapsedPx}px` }}
                      aria-hidden="true"
                    />
                  </>
                )}

                {w.linkedSlices.map((s, idx) => {
                  const sStart = Math.max(s.start, visStart);
                  const sEnd = Math.min(s.end, visEnd);
                  if (sEnd <= sStart) return null;
                  const sTop = Math.max(0, d.scale.y(sStart) - wallTop);
                  const sBottom = Math.min(wallH, d.scale.y(sEnd) - wallTop);
                  const sH = Math.max(3, sBottom - sTop);
                  return (
                    <span
                      key={idx}
                      className="sp-wall-link-slice"
                      data-current={s.current || undefined}
                      aria-hidden="true"
                      style={{
                        top: `${sTop}px`,
                        height: `${sH}px`,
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
                        {hasLinkedFocus &&
                          (size === "normal" && !isMulti ? (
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
                          ))}
                      </span>
                    )}
                  </div>
                )}
              </div>
            );
          })}

          {/* Upcoming open gap (today only) */}
          {showGap && (
            <div
              className="sp-gap"
              data-compact={compactGap || undefined}
              style={{
                top: `${gapTopY + (compactGap ? 3 : 5) + soloCalloutOffset}px`,
                height: `${Math.max(14, gapPx - (compactGap ? 6 : 10) - soloCalloutOffset)}px`,
              }}
            >
              <span>{d.nextWall ? `空档 ${fmtSpan(gapMins)}` : "之后都空着"}</span>
            </div>
          )}

          {/* Layer 5: Floating Live Anchor Pill for short live Reality sessions (< 17px) */}
          {liveCalloutBlock && (
            <div
              className="sp-live-callout"
              data-kind={liveCalloutBlock.kind}
              title={blockTitle(liveCalloutBlock)}
              style={{ top: `${nowY + 6}px` }}
            >
              <i className="sp-live-dot" aria-hidden="true" />
              <span className="sp-lbl">{blockDisplayName(liveCalloutBlock)}</span>
              <span className="sp-tm">{`· ${hhmm(liveCalloutBlock.start)}`}</span>
            </div>
          )}

          {/* Layer 6: `now` frontier (today only) */}
          {!d.isPastDay && (
            <div className="sp-now" style={{ top: `${nowY}px` }} aria-hidden="true">
              <span className="sp-now-pill">{hhmm(d.now)}</span>
              <i className="sp-now-dot" />
              <div className="sp-now-frontier" />
            </div>
          )}
        </div>
      )}
    </div>
  );
}

interface BlockTimePopoverProps {
  target: EditTarget;
  timezone: string;
  nowMs: number;
  onClose: () => void;
  onSaved: (editedDates: string[]) => void;
}

function BlockTimePopover({
  target,
  timezone,
  nowMs,
  onClose,
  onSaved,
}: BlockTimePopoverProps) {
  const { block, dayDate, x, y } = target;
  const tz = timezone || getZone();
  const isSleep = block.kind === "sleeping" && block.sleep != null;
  const isOpenSession = !isSleep && block.origEndMs == null;

  const startLocal = localParts(block.origStartMs, tz);
  const endRefMs = block.origEndMs ?? nowMs;
  const endLocal = localParts(endRefMs, tz);
  const isCrossMidnight = startLocal.date !== endLocal.date;

  const initialStart = isCrossMidnight
    ? `${startLocal.date}T${startLocal.time}`
    : startLocal.time;
  const initialEnd = isOpenSession
    ? ""
    : isCrossMidnight
      ? `${endLocal.date}T${endLocal.time}`
      : endLocal.time;

  const [startVal, setStartVal] = useState(initialStart);
  const [endVal, setEndVal] = useState(initialEnd);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pos, setPos] = useState<{ left: number; top: number }>({ left: x, top: y });

  const popRef = useRef<HTMLDivElement>(null);
  const startInputRef = useRef<HTMLInputElement>(null);

  const parseField = useCallback(
    (raw: string, fallbackDate: string): number | null => {
      const trimmed = raw.trim();
      if (!trimmed) return null;
      if (isCrossMidnight) {
        const [date, rawTime] = trimmed.split("T");
        const time = rawTime?.slice(0, 5);
        if (!date || !time || !/^\d{4}-\d{2}-\d{2}$/.test(date) || !/^\d{2}:\d{2}$/.test(time)) {
          return null;
        }
        try {
          return instant(date, time, tz, true);
        } catch {
          return null;
        }
      }
      const time = trimmed.slice(0, 5);
      if (!/^\d{2}:\d{2}$/.test(time)) return null;
      try {
        return instant(fallbackDate, time, tz, true);
      } catch {
        return null;
      }
    },
    [isCrossMidnight, tz],
  );

  const previewStartMs = parseField(startVal, startLocal.date);
  const previewEndMs = isOpenSession ? nowMs : parseField(endVal, endLocal.date);
  const previewMins =
    previewStartMs != null && previewEndMs != null && previewEndMs > previewStartMs
      ? (previewEndMs - previewStartMs) / MIN_MS
      : null;

  useLayoutEffect(() => {
    const el = popRef.current;
    const w = el?.offsetWidth || 268;
    const h = el?.offsetHeight || 236;
    const pad = 12;
    const maxLeft = Math.max(pad, window.innerWidth - w - pad);
    const maxTop = Math.max(pad, window.innerHeight - h - pad);
    const preferLeft = x + w + pad > window.innerWidth ? x - w : x;
    const preferTop = y + h + pad > window.innerHeight ? y - h : y;
    setPos({
      left: Math.max(pad, Math.min(maxLeft, preferLeft)),
      top: Math.max(pad, Math.min(maxTop, preferTop)),
    });
  }, [x, y, error]);

  useEffect(() => {
    startInputRef.current?.focus();
  }, []);

  useEffect(() => {
    const onDown = (e: PointerEvent) => {
      if (popRef.current?.contains(e.target as Node)) return;
      onClose();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener("pointerdown", onDown, true);
    window.addEventListener("keydown", onKey, true);
    return () => {
      window.removeEventListener("pointerdown", onDown, true);
      window.removeEventListener("keydown", onKey, true);
    };
  }, [onClose]);

  const dateBadge = isCrossMidnight
    ? `${monthOf(startLocal.date)}月${dayOfMonth(startLocal.date)}日–${monthOf(endLocal.date)}月${dayOfMonth(endLocal.date)}日`
    : `${monthOf(dayDate)}月${dayOfMonth(dayDate)}日`;

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (saving) return;

    const startChanged = startVal !== initialStart;
    const endChanged = !isOpenSession && endVal !== initialEnd;
    if (!startChanged && !endChanged) {
      onClose();
      return;
    }

    const nextStartMs = parseField(startVal, startLocal.date);
    if (nextStartMs == null) {
      setError("请填写有效的开始时间");
      return;
    }

    const nextEndMs = isOpenSession ? null : parseField(endVal, endLocal.date);
    if (!isOpenSession && nextEndMs == null) {
      setError("请填写有效的结束时间");
      return;
    }

    if (!isOpenSession && nextEndMs! <= nextStartMs) {
      setError("开始时间必须早于结束时间");
      return;
    }

    if (!isSleep) {
      if (startChanged && nextStartMs > nowMs) {
        setError("开始时间不能晚于当前时间");
        return;
      }
      if (!isOpenSession && endChanged && nextEndMs! > nowMs) {
        setError("结束时间不能晚于当前时间");
        return;
      }
    }

    setSaving(true);
    setError(null);

    let err: string | null = null;
    if (isSleep && block.sleep) {
      const body: { sleep_start_ms?: number; wake_at_ms?: number } = {};
      if (startChanged) body.sleep_start_ms = nextStartMs;
      if (endChanged && nextEndMs != null) body.wake_at_ms = nextEndMs;
      err = await editSleepSession(block.sleep.id, body);
    } else if (block.firstSessionId) {
      const lastId = block.lastSessionId ?? block.firstSessionId;
      if (startChanged && endChanged && nextEndMs != null && lastId !== block.firstSessionId) {
        err = await editFocusSession(block.firstSessionId, { started_at_ms: nextStartMs });
        if (!err) {
          err = await editFocusSession(lastId, { ended_at_ms: nextEndMs });
        }
      } else if (startChanged && endChanged && nextEndMs != null) {
        err = await editFocusSession(block.firstSessionId, {
          started_at_ms: nextStartMs,
          ended_at_ms: nextEndMs,
        });
      } else if (startChanged) {
        err = await editFocusSession(block.firstSessionId, { started_at_ms: nextStartMs });
      } else if (endChanged && nextEndMs != null) {
        err = await editFocusSession(lastId, { ended_at_ms: nextEndMs });
      }
    }

    if (err) {
      setError(err);
      setSaving(false);
      return;
    }

    const touchedDates = Array.from(
      new Set([
        dayDate,
        startLocal.date,
        endLocal.date,
        localParts(nextStartMs, tz).date,
        ...(nextEndMs != null ? [localParts(nextEndMs, tz).date] : []),
      ]),
    );
    onSaved(touchedDates);
    onClose();
  };

  return createPortal(
    <div
      ref={popRef}
      className="ds-edit-pop"
      role="dialog"
      aria-label={`编辑${blockDisplayName(block)}时间`}
      style={{ left: `${pos.left}px`, top: `${pos.top}px` }}
      onClick={(e) => e.stopPropagation()}
      onContextMenu={(e) => e.preventDefault()}
    >
      <div className="ds-edit-head">
        <span className="ds-edit-title" data-kind={block.kind}>
          <i aria-hidden="true" />
          <span>{blockDisplayName(block)}</span>
        </span>
        <span className="ds-edit-date">{dateBadge}</span>
      </div>

      <form className="ds-edit-form" onSubmit={(e) => void handleSubmit(e)}>
        <label className="ds-edit-field">
          <span>开始时间</span>
          <input
            ref={startInputRef}
            type={isCrossMidnight ? "datetime-local" : "time"}
            className="ds-edit-input"
            value={startVal}
            disabled={saving}
            onChange={(e) => {
              setStartVal(e.target.value);
              setError(null);
            }}
          />
        </label>

        <label className="ds-edit-field">
          <span>结束时间</span>
          {isOpenSession ? (
            <span className="ds-edit-readonly">进行中（实时）</span>
          ) : (
            <input
              type={isCrossMidnight ? "datetime-local" : "time"}
              className="ds-edit-input"
              value={endVal}
              disabled={saving}
              onChange={(e) => {
                setEndVal(e.target.value);
                setError(null);
              }}
            />
          )}
        </label>

        <div className="ds-edit-dur" data-invalid={previewMins == null || undefined}>
          {previewMins != null ? `共 ${fmtSpan(previewMins)}` : "时间范围无效"}
        </div>

        {error && (
          <p className="ds-edit-err" role="alert">
            {error}
          </p>
        )}

        <div className="ds-edit-actions">
          <button
            type="button"
            className="btn ghost sm"
            disabled={saving}
            onClick={onClose}
          >
            取消
          </button>
          <button
            type="submit"
            className="btn primary sm"
            disabled={saving || previewMins == null}
          >
            {saving ? "保存中…" : "保存"}
          </button>
        </div>
      </form>
    </div>,
    document.body,
  );
}

export function DayShape({ flow }: DayShapeProps) {
  const rawNow = useServerNow(1_000);
  const readOnly = useCal((s) => s.readOnly);
  const shareToken = useCal((s) => s.shareToken);

  const [pastDays, setPastDays] = useState<FlowSnapshot[]>([]);
  const [loadingPast, setLoadingPast] = useState(false);
  const [pastError, setPastError] = useState<string | null>(null);
  const [mobileYesterdayOpen, setMobileYesterdayOpen] = useState(false);
  const [editTarget, setEditTarget] = useState<EditTarget | null>(null);

  const scrollRef = useRef<HTMLDivElement>(null);
  const todaySectionRef = useRef<HTMLDivElement>(null);
  const scrolledDateRef = useRef<string | null>(null);
  const autoScrollSettledRef = useRef(false);
  const suppressScrollLoadUntilRef = useRef(0);
  const lastScrollTopRef = useRef(0);
  const scrollAnchorRef = useRef<ScrollAnchor | null>(null);
  const loadingPastRef = useRef(false);
  const abortRef = useRef<AbortController | null>(null);
  const pastDaysRef = useRef<FlowSnapshot[]>(pastDays);
  pastDaysRef.current = pastDays;

  const [scrollFade, setScrollFade] = useState<{ top: boolean; bottom: boolean }>({
    top: false,
    bottom: false,
  });

  const todayShape = useMemo(() => shapeDay(flow, rawNow, { isPastDay: false }), [flow, rawNow]);
  const pastDayShapes = useMemo(
    () => pastDays.map((snap) => shapeDay(snap, snap.now_ms, { isPastDay: true })),
    [pastDays],
  );

  const todaySummary = formatTodaySummary(todayShape);
  const hasAnyWalls =
    todayShape.walls.length > 0 || pastDayShapes.some((pd) => pd.walls.length > 0);
  const hasAnySleep =
    todayShape.hasSleep || pastDayShapes.some((pd) => pd.hasSleep);
  const desktopLayoutMode: "dual" | "solo" = hasAnyWalls ? "dual" : "solo";

  const yesterdayDate = addDays(flow.date, -1);
  const yesterdayShape = useMemo(
    () => pastDayShapes.find((pd) => pd.date === yesterdayDate) ?? null,
    [pastDayShapes, yesterdayDate],
  );

  // Reset history & scroll state on day rollover (midnight change).
  useEffect(() => {
    abortRef.current?.abort();
    abortRef.current = null;
    loadingPastRef.current = false;
    setPastDays((prev) => prev.filter((p) => p.date < flow.date));
    setLoadingPast(false);
    setPastError(null);
    scrolledDateRef.current = null;
    autoScrollSettledRef.current = false;
  }, [flow.date]);

  useEffect(() => {
    return () => {
      abortRef.current?.abort();
    };
  }, []);

  const syncScrollFade = useCallback(() => {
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
  }, []);

  const loadPrevDay = useCallback(async () => {
    if (loadingPastRef.current) return;
    const currentPast = pastDaysRef.current;
    if (currentPast.length >= MAX_PAST_DAYS) return;

    const earliestDate = currentPast.length > 0 ? currentPast[0].date : flow.date;
    const targetDate = addDays(earliestDate, -1);
    if (currentPast.some((p) => p.date === targetDate)) return;

    loadingPastRef.current = true;
    setLoadingPast(true);
    setPastError(null);

    const controller = new AbortController();
    abortRef.current?.abort();
    abortRef.current = controller;

    try {
      const path =
        readOnly && shareToken
          ? `/v1/public/${encodeURIComponent(shareToken)}/flow?date=${encodeURIComponent(targetDate)}`
          : `/v1/flow?date=${encodeURIComponent(targetDate)}`;
      const snapshot = readOnly
        ? await apiPublic<FlowSnapshot>(path, controller.signal)
        : await api<FlowSnapshot>(path, { signal: controller.signal });

      if (controller.signal.aborted) return;

      // Capture exact scroll metrics immediately before prepending so `useLayoutEffect`
      // restores the exact viewport anchor with zero jump.
      const scroller = scrollRef.current;
      if (scroller && scroller.clientHeight > 0) {
        scrollAnchorRef.current = {
          prevScrollHeight: scroller.scrollHeight,
          prevScrollTop: scroller.scrollTop,
        };
      }

      setPastDays((prev) => {
        if (prev.some((p) => p.date === snapshot.date)) return prev;
        return [snapshot, ...prev];
      });
    } catch (err) {
      if (controller.signal.aborted) return;
      const msg = err instanceof Error && err.message ? err.message : "加载历史失败";
      setPastError(msg);
    } finally {
      if (abortRef.current === controller) {
        abortRef.current = null;
      }
      loadingPastRef.current = false;
      setLoadingPast(false);
    }
  }, [flow.date, readOnly, shareToken]);

  // Restore scroll anchor BEFORE paint whenever a past day is prepended.
  useLayoutEffect(() => {
    const anchor = scrollAnchorRef.current;
    const scroller = scrollRef.current;
    if (!anchor || !scroller) return;
    scrollAnchorRef.current = null;
    const delta = scroller.scrollHeight - anchor.prevScrollHeight;
    if (delta > 0) {
      suppressScrollLoadUntilRef.current = performance.now() + 260;
      scroller.scrollTop = anchor.prevScrollTop + delta;
      lastScrollTopRef.current = scroller.scrollTop;
    }
    syncScrollFade();
  }, [pastDays, syncScrollFade]);

  const todayNowYRef = useRef(0);
  todayNowYRef.current = todayShape.scale.y(todayShape.now);

  const applyInitialAutoScroll = useCallback(() => {
    const scroller = scrollRef.current;
    if (!scroller || scroller.clientHeight <= 0) return;
    if (scrolledDateRef.current === flow.date) {
      syncScrollFade();
      return;
    }
    const todayTop = todaySectionRef.current?.offsetTop ?? 0;
    const nowY = todayTop + todayNowYRef.current;
    const maxScroll = Math.max(0, scroller.scrollHeight - scroller.clientHeight);
    suppressScrollLoadUntilRef.current = performance.now() + 280;
    scroller.scrollTop = Math.max(0, Math.min(maxScroll, nowY - scroller.clientHeight * 0.68));
    lastScrollTopRef.current = scroller.scrollTop;
    scrolledDateRef.current = flow.date;
    syncScrollFade();
    requestAnimationFrame(() => {
      autoScrollSettledRef.current = true;
    });
  }, [flow.date, syncScrollFade]);

  // Initial auto-scroll once per day mount so `now` sits comfortably around 68% down viewport.
  useLayoutEffect(() => {
    applyInitialAutoScroll();
  }, [applyInitialAutoScroll]);

  // Re-check auto-scroll and fade masks when container resizes (e.g., mobile -> desktop).
  useLayoutEffect(() => {
    const scroller = scrollRef.current;
    if (!scroller) return;
    const ro = new ResizeObserver(() => {
      if (scrolledDateRef.current !== flow.date && scroller.clientHeight > 0) {
        applyInitialAutoScroll();
      } else {
        syncScrollFade();
      }
    });
    ro.observe(scroller);
    return () => ro.disconnect();
  }, [flow.date, applyInitialAutoScroll, syncScrollFade]);

  const handleScroll = useCallback(() => {
    const scroller = scrollRef.current;
    if (!scroller) return;
    syncScrollFade();

    const curTop = scroller.scrollTop;
    const prevTop = lastScrollTopRef.current;
    lastScrollTopRef.current = curTop;

    if (!autoScrollSettledRef.current) return;
    if (performance.now() < suppressScrollLoadUntilRef.current) return;
    if (loadingPastRef.current) return;
    if (pastDaysRef.current.length >= MAX_PAST_DAYS) return;

    if (curTop < SCROLL_TRIGGER_TOP_PX && curTop <= prevTop) {
      void loadPrevDay();
    }
  }, [loadPrevDay, syncScrollFade]);

  const handleToggleMobileYesterday = useCallback(() => {
    setMobileYesterdayOpen((prev) => {
      const next = !prev;
      if (next && !pastDaysRef.current.some((p) => p.date === yesterdayDate)) {
        void loadPrevDay();
      }
      return next;
    });
  }, [loadPrevDay, yesterdayDate]);

  const handleOpenEditBlock = useCallback(
    (block: ActualBlock, dayDate: string, x: number, y: number) => {
      if (readOnly || !block.editable) return;
      setEditTarget({ block, dayDate, x, y });
    },
    [readOnly],
  );

  const handleCloseEdit = useCallback(() => {
    setEditTarget(null);
  }, []);

  const handleSavedEdit = useCallback(
    (editedDates: string[]) => {
      if (readOnly) return;
      const loadedSet = new Set(pastDaysRef.current.map((p) => p.date));
      const targets = editedDates.filter((dt) => loadedSet.has(dt));
      if (targets.length === 0) return;
      void Promise.all(
        targets.map((dt) =>
          api<FlowSnapshot>(`/v1/flow?date=${encodeURIComponent(dt)}`).catch(() => null),
        ),
      ).then((updated) => {
        const byDate = new Map<string, FlowSnapshot>();
        for (const snap of updated) {
          if (snap) byDate.set(snap.date, snap);
        }
        if (byDate.size === 0) return;
        setPastDays((prev) => prev.map((p) => byDate.get(p.date) ?? p));
      });
    },
    [readOnly],
  );

  const editingBlockKey = editTarget ? `${editTarget.dayDate}:${editTarget.block.id}` : null;

  const canLoadMore = pastDays.length < MAX_PAST_DAYS;

  return (
    <section className="day day-timeline" data-layout={desktopLayoutMode} aria-label="今天">
      <header className="sec-head">
        <div className="ds-head-title">
          <h2>今天</h2>
          {!readOnly && (
            <button
              type="button"
              className="ds-mobile-hist-btn"
              data-active={mobileYesterdayOpen || undefined}
              aria-expanded={mobileYesterdayOpen}
              onClick={handleToggleMobileYesterday}
            >
              昨天
            </button>
          )}
        </div>
        <span className="sec-aside">{todaySummary}</span>
      </header>

      {/* Compact editorial legend (mobile inline / desktop lane-aligned column header) */}
      <div className="ds-legend" aria-hidden="true">
        <div className="ds-legend-lane ds-legend-lane--actual">
          {hasAnyWalls && <span className="ds-lane-title">实际</span>}
          <span className="ds-legend-item" data-kind="working"><i />专注</span>
          <span className="ds-legend-item" data-kind="resting"><i />休息</span>
          {hasAnySleep && <span className="ds-legend-item" data-kind="sleeping"><i />睡眠</span>}
          <span className="ds-legend-item" data-kind="free"><i />自由</span>
        </div>
        {hasAnyWalls && (
          <div className="ds-legend-lane ds-legend-lane--plan">
            <span className="ds-legend-item" data-kind="wall"><i />日程</span>
          </div>
        )}
      </div>

      {/* Mobile (< 960px): Collapsible yesterday ribbon + summary */}
      {mobileYesterdayOpen && !readOnly && (
        <div className="ds-mobile-past" aria-label="昨天的时间分布">
          <div className="ds-mobile-past-head">
            <span className="ds-mobile-past-title">{formatDayHeading(yesterdayDate, flow.date)}</span>
            <span className="ds-mobile-past-summary">
              {yesterdayShape
                ? formatPastDaySummary(yesterdayShape)
                : loadingPast
                  ? "正在加载…"
                  : pastError
                    ? "加载失败"
                    : ""}
            </span>
          </div>
          {loadingPast && !yesterdayShape ? (
            <div className="ds-mobile-past-empty">正在读取昨天的记录…</div>
          ) : pastError && !yesterdayShape ? (
            <button
              type="button"
              className="ds-history-btn ds-history-btn--err"
              onClick={() => void loadPrevDay()}
            >
              {pastError} · 点击重试
            </button>
          ) : yesterdayShape && yesterdayShape.isEmpty ? (
            <div className="ds-mobile-past-empty">昨天没有专注或日程记录</div>
          ) : yesterdayShape ? (
            <DayRibbon
              data={yesterdayShape}
              summary={formatPastDaySummary(yesterdayShape)}
              ariaLabel="昨天的时间分布"
            />
          ) : null}
        </div>
      )}

      {/* Mobile (< 960px): Today's horizontal ribbon */}
      <DayRibbon
        data={todayShape}
        summary={todaySummary}
        ariaLabel="今天的时间分布"
      />

      {/* Desktop (>= 960px) & Read-only mobile share: Scrollable nonlinear multi-day vertical spine */}
      <div
        className="spine-scroll"
        ref={scrollRef}
        onScroll={handleScroll}
        data-fade-top={scrollFade.top || undefined}
        data-fade-bottom={scrollFade.bottom || undefined}
      >
        <div className="ds-history-bar">
          {!canLoadMore ? (
            <span className="ds-history-status">已展示最近 {MAX_PAST_DAYS} 天记录</span>
          ) : loadingPast ? (
            <span className="ds-history-status" role="status">
              正在加载{pastDays.length === 0 ? "昨天" : "更早一天"}…
            </span>
          ) : pastError ? (
            <button
              type="button"
              className="ds-history-btn ds-history-btn--err"
              onClick={() => void loadPrevDay()}
            >
              {pastError} · 点击重试
            </button>
          ) : (
            <button
              type="button"
              className="ds-history-btn"
              onClick={() => void loadPrevDay()}
            >
              {pastDays.length === 0 ? "继续上滑或点击查看昨天" : "继续上滑或点击查看更早一天"}
            </button>
          )}
        </div>

        {pastDayShapes.map((pd) => (
          <DaySpine
            key={pd.date}
            data={pd}
            layoutMode={desktopLayoutMode}
            heading={{
              label: formatDayHeading(pd.date, flow.date),
              summary: formatPastDaySummary(pd),
            }}
            editingBlockKey={editingBlockKey}
            onEditBlock={readOnly ? undefined : handleOpenEditBlock}
          />
        ))}

        <DaySpine
          data={todayShape}
          layoutMode={desktopLayoutMode}
          heading={
            pastDays.length > 0
              ? {
                  label: formatDayHeading(flow.date, flow.date),
                  summary: todaySummary,
                }
              : undefined
          }
          containerRef={todaySectionRef}
          editingBlockKey={editingBlockKey}
          onEditBlock={readOnly ? undefined : handleOpenEditBlock}
        />
      </div>

      {!readOnly && editTarget && (
        <BlockTimePopover
          key={`${editTarget.dayDate}:${editTarget.block.id}:${editTarget.x}:${editTarget.y}`}
          target={editTarget}
          timezone={flow.timezone}
          nowMs={rawNow}
          onClose={handleCloseEdit}
          onSaved={handleSavedEdit}
        />
      )}
    </section>
  );
}
