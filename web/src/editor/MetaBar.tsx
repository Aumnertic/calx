import { useEffect, useId, useRef, useState } from "react";
import { addDays, getZone, instant, localParts, weekdayIndex } from "../time";
import type { ActionItemDraft, InferredField, TaskDifficulty, TaskSize } from "./types";

const INFERRED_PILL_TIP = "助手推测 · 点击确认或修改";

export interface MetaBarProps {
  draft: ActionItemDraft;
  readOnly?: boolean;
  /** Controlled open popover state so Esc layered dismissal can close it cleanly. */
  activePopover: "repeat" | "due" | "defer" | null;
  onActivePopoverChange: (next: "repeat" | "due" | "defer" | null) => void;
  onChange: (patch: Partial<ActionItemDraft>) => void;
}

const SIZE_OPTIONS: readonly { value: TaskSize; label: string }[] = [
  { value: "short", label: "分钟级" },
  { value: "medium", label: "小时级" },
  { value: "long", label: "天级" },
];

const DIFFICULTY_OPTIONS: readonly { value: TaskDifficulty; label: string }[] = [
  { value: "easy", label: "简单" },
  { value: "hard", label: "困难" },
];

const REPEAT_PRESETS: readonly { value: string | null; label: string }[] = [
  { value: null, label: "不重复" },
  { value: "daily", label: "每天" },
  { value: "weekdays", label: "周一到周五" },
  { value: "weekends", label: "周末" },
  { value: "workdays", label: "工作日（按调休）" },
  { value: "offdays", label: "休息日（按调休）" },
];

const WEEKDAYS: readonly { iso: number; short: string; name: string }[] = [
  { iso: 1, short: "一", name: "周一" },
  { iso: 2, short: "二", name: "周二" },
  { iso: 3, short: "三", name: "周三" },
  { iso: 4, short: "四", name: "周四" },
  { iso: 5, short: "五", name: "周五" },
  { iso: 6, short: "六", name: "周六" },
  { iso: 7, short: "日", name: "周日" },
];

function parseCustomWeekdays(rule: string | null): number[] | null {
  if (!rule || !rule.startsWith("[")) return null;
  try {
    const parsed: unknown = JSON.parse(rule);
    if (!Array.isArray(parsed)) return null;
    const nums = Array.from(
      new Set(
        parsed.filter(
          (v): v is number => typeof v === "number" && Number.isInteger(v) && v >= 1 && v <= 7,
        ),
      ),
    ).sort((a, b) => a - b);
    return nums.length > 0 ? nums : null;
  } catch {
    return null;
  }
}

export function formatRepeatRuleLabel(rule: string | null): string {
  if (!rule) return "不重复";
  const preset = REPEAT_PRESETS.find((p) => p.value === rule);
  if (preset) return preset.label;
  const days = parseCustomWeekdays(rule);
  if (days) {
    return `周${days.map((d) => WEEKDAYS[d - 1]?.short ?? d).join("")}`;
  }
  return rule;
}

function formatDueChip(dueDate: string | null, dueAtMs: number | null, tz: string): string | null {
  if (dueAtMs !== null && Number.isFinite(dueAtMs)) {
    const p = localParts(dueAtMs, tz);
    const [, month, day] = p.date.split("-");
    return `${month}/${day} ${p.time}`;
  }
  if (dueDate) {
    return dueDate;
  }
  return null;
}

function toDatetimeLocalValue(ms: number, tz: string): string {
  const p = localParts(ms, tz);
  return `${p.date}T${p.time}`;
}

function parseDatetimeLocalValue(value: string, tz: string): number | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  const [date, rawTime] = trimmed.split("T");
  const time = rawTime?.slice(0, 5);
  if (date && time && /^\d{4}-\d{2}-\d{2}$/.test(date) && /^\d{2}:\d{2}$/.test(time)) {
    try {
      return instant(date, time, tz, true);
    } catch {
      return null;
    }
  }
  const ts = new Date(trimmed).getTime();
  return Number.isFinite(ts) ? ts : null;
}

function todayDateString(tz: string): string {
  return localParts(Date.now(), tz).date;
}

function isDeferPastDeadline(
  deferMs: number | null | undefined,
  dueDate: string | null,
  dueAtMs: number | null,
  tz: string,
): boolean {
  if (deferMs == null || !Number.isFinite(deferMs)) return false;
  if (dueAtMs !== null && Number.isFinite(dueAtMs)) {
    return deferMs > dueAtMs;
  }
  const trimmedDue = dueDate?.trim();
  if (trimmedDue) {
    try {
      const nextMidnight = instant(addDays(trimmedDue, 1), "00:00", tz, true);
      return deferMs >= nextMidnight;
    } catch {
      return false;
    }
  }
  return false;
}

export function MetaBar({
  draft,
  readOnly = false,
  activePopover,
  onActivePopoverChange,
  onChange,
}: MetaBarProps) {
  const barRef = useRef<HTMLDivElement | null>(null);
  const repeatMenuId = useId();
  const dueMenuId = useId();
  const deferMenuId = useId();

  const customDays = parseCustomWeekdays(draft.repeat_rule);
  const [customExpanded, setCustomExpanded] = useState(Boolean(customDays));
  const [dueMode, setDueMode] = useState<"date" | "datetime">(
    draft.due_at_ms !== null ? "datetime" : "date",
  );
  const [popoverAlign, setPopoverAlign] = useState<"start" | "end">("start");

  const togglePopover = (kind: "repeat" | "due" | "defer", triggerEl: HTMLElement) => {
    if (activePopover === kind) {
      onActivePopoverChange(null);
      return;
    }
    const bar = barRef.current;
    if (bar) {
      const barRect = bar.getBoundingClientRect();
      const btnRect = triggerEl.getBoundingClientRect();
      const spaceRight = barRect.right - btnRect.left;
      const spaceLeft = btnRect.right - barRect.left;
      setPopoverAlign(spaceRight < 256 && spaceLeft > spaceRight ? "end" : "start");
    } else {
      setPopoverAlign("start");
    }
    onActivePopoverChange(kind);
  };

  useEffect(() => {
    if (customDays) {
      setCustomExpanded(true);
    }
  }, [draft.repeat_rule]);

  useEffect(() => {
    if (draft.due_at_ms !== null) {
      setDueMode("datetime");
    } else if (draft.due_date !== null) {
      setDueMode("date");
    }
  }, [draft.due_at_ms, draft.due_date]);

  useEffect(() => {
    if (!activePopover) return;
    const onPointerDown = (e: MouseEvent) => {
      if (barRef.current && !barRef.current.contains(e.target as Node)) {
        onActivePopoverChange(null);
      }
    };
    document.addEventListener("mousedown", onPointerDown);
    return () => document.removeEventListener("mousedown", onPointerDown);
  }, [activePopover, onActivePopoverChange]);

  const tz = getZone();
  const dueLabel = formatDueChip(draft.due_date, draft.due_at_ms, tz);
  const repeatLabel = formatRepeatRuleLabel(draft.repeat_rule);
  const inferredSet = new Set<InferredField>(draft.inferred_fields ?? []);
  const isInferred = (field: InferredField) => !readOnly && inferredSet.has(field);
  const patchField = (field: InferredField, patch: Partial<ActionItemDraft>) => {
    if (inferredSet.has(field)) {
      onChange({
        ...patch,
        inferred_fields: (draft.inferred_fields ?? []).filter((f) => f !== field),
      });
    } else {
      onChange(patch);
    }
  };

  const toggleCustomDay = (iso: number) => {
    const base = customDays ?? [1, 3, 5];
    const has = base.includes(iso);
    if (has && base.length === 1) {
      // Keep at least one weekday selected in custom mode
      return;
    }
    const next = has
      ? base.filter((d) => d !== iso)
      : [...base, iso].sort((a, b) => a - b);
    patchField("repeat_rule", { repeat_rule: JSON.stringify(next) });
  };

  const importantInferred = isInferred("important");
  const urgentInferred = isInferred("urgent");
  const sizeInferred = isInferred("size");
  const difficultyInferred = isInferred("difficulty");
  const repeatInferred = isInferred("repeat_rule");

  return (
    <div ref={barRef} className="calx-sheet__metabar" aria-label="行动属性">
      {/* Important toggle pill */}
      <button
        type="button"
        disabled={readOnly}
        aria-pressed={draft.important}
        data-inferred={importantInferred || undefined}
        title={importantInferred ? INFERRED_PILL_TIP : undefined}
        className={
          "calx-sheet__pill" +
          (draft.important ? " calx-sheet__pill--accent" : "") +
          (importantInferred ? " calx-sheet__pill--inferred" : "")
        }
        onClick={() => patchField("important", { important: !draft.important })}
      >
        {importantInferred && <span className="calx-sheet__inferred-dot" aria-hidden="true" />}
        <span>重要</span>
      </button>

      {/* Urgent toggle pill */}
      <button
        type="button"
        disabled={readOnly}
        aria-pressed={draft.urgent}
        data-inferred={urgentInferred || undefined}
        title={urgentInferred ? INFERRED_PILL_TIP : undefined}
        className={
          "calx-sheet__pill" +
          (draft.urgent ? " calx-sheet__pill--accent" : "") +
          (urgentInferred ? " calx-sheet__pill--inferred" : "")
        }
        onClick={() => patchField("urgent", { urgent: !draft.urgent })}
      >
        {urgentInferred && <span className="calx-sheet__inferred-dot" aria-hidden="true" />}
        <span>紧急</span>
      </button>

      {/* Size segmented pill */}
      <div
        className={
          "calx-sheet__segment" +
          (sizeInferred ? " calx-sheet__segment--inferred" : "")
        }
        data-inferred={sizeInferred || undefined}
        title={sizeInferred ? INFERRED_PILL_TIP : undefined}
        role="radiogroup"
        aria-label="耗时量级"
      >
        {SIZE_OPTIONS.map((opt) => {
          const checked = draft.size === opt.value;
          return (
            <button
              key={opt.value}
              type="button"
              role="radio"
              aria-checked={checked}
              disabled={readOnly}
              className={
                "calx-sheet__segment-btn" +
                (checked ? " calx-sheet__segment-btn--active" : "")
              }
              onClick={() => patchField("size", { size: opt.value })}
            >
              {checked && sizeInferred && (
                <span className="calx-sheet__inferred-dot" aria-hidden="true" />
              )}
              <span>{opt.label}</span>
            </button>
          );
        })}
      </div>

      {/* Difficulty segmented pill */}
      <div
        className={
          "calx-sheet__segment" +
          (difficultyInferred ? " calx-sheet__segment--inferred" : "")
        }
        data-inferred={difficultyInferred || undefined}
        title={difficultyInferred ? INFERRED_PILL_TIP : undefined}
        role="radiogroup"
        aria-label="难度"
      >
        {DIFFICULTY_OPTIONS.map((opt) => {
          const checked = draft.difficulty === opt.value;
          return (
            <button
              key={opt.value}
              type="button"
              role="radio"
              aria-checked={checked}
              disabled={readOnly}
              className={
                "calx-sheet__segment-btn" +
                (checked ? " calx-sheet__segment-btn--active" : "")
              }
              onClick={() => patchField("difficulty", { difficulty: opt.value })}
            >
              {checked && difficultyInferred && (
                <span className="calx-sheet__inferred-dot" aria-hidden="true" />
              )}
              <span>{opt.label}</span>
            </button>
          );
        })}
      </div>

      {/* Repeat selector pill + popover */}
      <div className="calx-sheet__popover-anchor">
        <button
          type="button"
          disabled={readOnly}
          aria-expanded={activePopover === "repeat"}
          aria-controls={repeatMenuId}
          data-inferred={repeatInferred || undefined}
          title={repeatInferred ? INFERRED_PILL_TIP : undefined}
          className={
            "calx-sheet__pill" +
            (draft.repeat_rule ? " calx-sheet__pill--accent" : "") +
            (repeatInferred ? " calx-sheet__pill--inferred" : "")
          }
          onClick={(e) => togglePopover("repeat", e.currentTarget)}
        >
          {repeatInferred && <span className="calx-sheet__inferred-dot" aria-hidden="true" />}
          <span className="calx-sheet__pill-icon" aria-hidden="true">
            ↻
          </span>
          <span>{repeatLabel}</span>
        </button>

        {!readOnly && activePopover === "repeat" && (
          <div
            id={repeatMenuId}
            role="dialog"
            aria-label="重复周期"
            data-align={popoverAlign}
            className="calx-sheet__popover"
          >
            <div className="calx-sheet__popover-list">
              {REPEAT_PRESETS.map((preset) => {
                const selected = draft.repeat_rule === preset.value && !customExpanded;
                const isExact = draft.repeat_rule === preset.value;
                return (
                  <button
                    key={preset.value ?? "once"}
                    type="button"
                    className={
                      "calx-sheet__popover-option" +
                      (isExact && !customDays
                        ? " calx-sheet__popover-option--active"
                        : "") +
                      (selected ? " is-selected" : "")
                    }
                    onClick={() => {
                      setCustomExpanded(false);
                      patchField("repeat_rule", { repeat_rule: preset.value });
                      onActivePopoverChange(null);
                    }}
                  >
                    <span>{preset.label}</span>
                    {isExact && !customDays && <span aria-hidden="true">✓</span>}
                  </button>
                );
              })}

              <button
                type="button"
                className={
                  "calx-sheet__popover-option" +
                  (customDays || customExpanded
                    ? " calx-sheet__popover-option--active"
                    : "")
                }
                onClick={() => {
                  setCustomExpanded(true);
                  if (!customDays) {
                    patchField("repeat_rule", { repeat_rule: "[1,3,5]" });
                  }
                }}
              >
                <span>自定义周几</span>
                {customDays && <span aria-hidden="true">✓</span>}
              </button>
            </div>

            {(customExpanded || customDays) && (
              <div className="calx-sheet__weekday-row" role="group" aria-label="选择周几">
                {WEEKDAYS.map((day) => {
                  const active = (customDays ?? []).includes(day.iso);
                  return (
                    <button
                      key={day.iso}
                      type="button"
                      aria-label={day.name}
                      aria-pressed={active}
                      className={
                        "calx-sheet__weekday-btn" +
                        (active ? " calx-sheet__weekday-btn--active" : "")
                      }
                      onClick={() => toggleCustomDay(day.iso)}
                    >
                      {day.short}
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        )}
      </div>

      {/* Optional clearable due date / time chip */}
      {(!readOnly || dueLabel) && (
        <div className="calx-sheet__popover-anchor">
          <div
            className={
              "calx-sheet__due-chip" +
              (dueLabel ? " calx-sheet__due-chip--set" : "")
            }
          >
            <button
              type="button"
              disabled={readOnly}
              aria-expanded={activePopover === "due"}
              aria-controls={dueMenuId}
              className="calx-sheet__due-trigger"
              onClick={(e) => togglePopover("due", e.currentTarget)}
            >
              <span aria-hidden="true">◷</span>
              <span>{dueLabel ?? "截止"}</span>
            </button>
            {!readOnly && dueLabel && (
              <button
                type="button"
                className="calx-sheet__due-clear"
                aria-label="清除截止时间"
                onClick={(e) => {
                  e.stopPropagation();
                  onChange({ due_date: null, due_at_ms: null });
                  if (activePopover === "due") {
                    onActivePopoverChange(null);
                  }
                }}
              >
                ×
              </button>
            )}
          </div>

          {!readOnly && activePopover === "due" && (
            <div
              id={dueMenuId}
              role="dialog"
              aria-label="设置截止时间"
              data-align={popoverAlign}
              className="calx-sheet__popover calx-sheet__popover--due"
            >
              <div className="calx-sheet__due-modes" role="tablist" aria-label="截止类型">
                <button
                  type="button"
                  role="tab"
                  aria-selected={dueMode === "date"}
                  className={
                    "calx-sheet__due-mode-btn" +
                    (dueMode === "date" ? " calx-sheet__due-mode-btn--active" : "")
                  }
                  onClick={() => {
                    setDueMode("date");
                    if (draft.due_at_ms !== null) {
                      onChange({
                        due_date: localParts(draft.due_at_ms, tz).date,
                        due_at_ms: null,
                      });
                    }
                  }}
                >
                  仅日期
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={dueMode === "datetime"}
                  className={
                    "calx-sheet__due-mode-btn" +
                    (dueMode === "datetime" ? " calx-sheet__due-mode-btn--active" : "")
                  }
                  onClick={() => {
                    setDueMode("datetime");
                    if (draft.due_at_ms === null) {
                      const baseDate = draft.due_date ?? todayDateString(tz);
                      try {
                        onChange({ due_date: null, due_at_ms: instant(baseDate, "18:00", tz, true) });
                      } catch {
                        const ts = new Date(`${baseDate}T18:00:00`).getTime();
                        if (Number.isFinite(ts)) {
                          onChange({ due_date: null, due_at_ms: ts });
                        }
                      }
                    }
                  }}
                >
                  精确时刻
                </button>
              </div>

              {dueMode === "date" ? (
                <input
                  type="date"
                  className="calx-sheet__due-input"
                  aria-label="截止日期"
                  value={draft.due_date ?? ""}
                  onChange={(e) => {
                    const val = e.target.value.trim();
                    onChange({
                      due_date: val || null,
                      due_at_ms: null,
                    });
                  }}
                />
              ) : (
                <input
                  type="datetime-local"
                  className="calx-sheet__due-input"
                  aria-label="截止日期与时间"
                  value={
                    draft.due_at_ms !== null
                      ? toDatetimeLocalValue(draft.due_at_ms, tz)
                      : ""
                  }
                  onChange={(e) => {
                    const val = e.target.value.trim();
                    if (!val) {
                      onChange({ due_date: null, due_at_ms: null });
                      return;
                    }
                    const ts = parseDatetimeLocalValue(val, tz);
                    if (ts !== null) {
                      onChange({ due_date: null, due_at_ms: ts });
                    }
                  }}
                />
              )}

              <div className="calx-sheet__due-quick">
                <button
                  type="button"
                  className="calx-sheet__due-quick-btn"
                  onClick={() => {
                    onChange({ due_date: todayDateString(tz), due_at_ms: null });
                    onActivePopoverChange(null);
                  }}
                >
                  今天
                </button>
                <button
                  type="button"
                  className="calx-sheet__due-quick-btn"
                  onClick={() => {
                    onChange({
                      due_date: addDays(todayDateString(tz), 1),
                      due_at_ms: null,
                    });
                    onActivePopoverChange(null);
                  }}
                >
                  明天
                </button>
                <button
                  type="button"
                  className="calx-sheet__due-quick-btn"
                  onClick={() => {
                    onChange({ due_date: null, due_at_ms: null });
                    onActivePopoverChange(null);
                  }}
                >
                  清除
                </button>
              </div>
            </div>
          )}
        </div>
      )}

      {/* Optional clearable defer / expected-start chip + popover (orthogonal to hard deadline) */}
      {(!readOnly || draft.deferred_until_ms != null) && (() => {
        const deferMs = draft.deferred_until_ms ?? null;
        const hasDefer = deferMs !== null && Number.isFinite(deferMs);
        const deferPast = hasDefer && deferMs <= Date.now();
        const deferPastDeadline = isDeferPastDeadline(deferMs, draft.due_date, draft.due_at_ms, tz);
        const deferWarnMessage =
          deferPastDeadline && dueLabel
            ? `晚于截止时间（${dueLabel}），推迟不会修改截止日期`
            : null;
        const deferChipText = hasDefer
          ? `${deferPast ? "原定" : "推迟至"} ${formatDueChip(null, deferMs, tz)}`
          : "推迟";
        const setDeferDateAt9 = (daysFromToday: number) => {
          const targetDate = addDays(todayDateString(tz), daysFromToday);
          try {
            onChange({ deferred_until_ms: instant(targetDate, "09:00", tz, true) });
          } catch {
            const dt = new Date();
            dt.setDate(dt.getDate() + daysFromToday);
            dt.setHours(9, 0, 0, 0);
            onChange({ deferred_until_ms: dt.getTime() });
          }
          onActivePopoverChange(null);
        };
        const nextMondayDays = () => 7 - weekdayIndex(todayDateString(tz));

        return (
          <div className="calx-sheet__popover-anchor">
            <div
              data-warn={deferPastDeadline ? "true" : undefined}
              className={
                "calx-sheet__due-chip" +
                (hasDefer ? " calx-sheet__due-chip--set" : "")
              }
            >
              <button
                type="button"
                disabled={readOnly}
                aria-expanded={activePopover === "defer"}
                aria-controls={deferMenuId}
                className="calx-sheet__due-trigger"
                title={deferWarnMessage ?? "设定期望开始/推迟时间（不改截止日期，临近不加急）"}
                onClick={(e) => togglePopover("defer", e.currentTarget)}
              >
                {deferPastDeadline && (
                  <span className="calx-sheet__defer-warn-dot" aria-hidden="true" />
                )}
                <span aria-hidden="true">⇢</span>
                <span>{deferChipText}</span>
              </button>
              {!readOnly && hasDefer && (
                <button
                  type="button"
                  className="calx-sheet__due-clear"
                  aria-label="清除推迟时间"
                  title="清除推迟时间"
                  onClick={(e) => {
                    e.stopPropagation();
                    onChange({ deferred_until_ms: null });
                    if (activePopover === "defer") {
                      onActivePopoverChange(null);
                    }
                  }}
                >
                  ×
                </button>
              )}
            </div>

            {!readOnly && activePopover === "defer" && (
              <div
                id={deferMenuId}
                role="dialog"
                aria-label="设置推迟时间"
                data-align={popoverAlign}
                className="calx-sheet__popover calx-sheet__popover--due"
              >
                <input
                  type="datetime-local"
                  className="calx-sheet__due-input"
                  aria-label="推迟至日期与时间"
                  value={hasDefer ? toDatetimeLocalValue(deferMs, tz) : ""}
                  onChange={(e) => {
                    const val = e.target.value.trim();
                    if (!val) {
                      onChange({ deferred_until_ms: null });
                      return;
                    }
                    const ts = parseDatetimeLocalValue(val, tz);
                    if (ts !== null) {
                      onChange({ deferred_until_ms: ts });
                    }
                  }}
                />
                {deferWarnMessage && (
                  <p className="calx-sheet__defer-warn" role="status">
                    {deferWarnMessage}
                  </p>
                )}
                <div className="calx-sheet__due-quick">
                  <button
                    type="button"
                    className="calx-sheet__due-quick-btn"
                    onClick={() => setDeferDateAt9(1)}
                  >
                    明天
                  </button>
                  <button
                    type="button"
                    className="calx-sheet__due-quick-btn"
                    onClick={() => setDeferDateAt9(nextMondayDays())}
                  >
                    下周一
                  </button>
                  <button
                    type="button"
                    className="calx-sheet__due-quick-btn"
                    onClick={() => {
                      onChange({ deferred_until_ms: null });
                      onActivePopoverChange(null);
                    }}
                  >
                    清除
                  </button>
                </div>
              </div>
            )}
          </div>
        );
      })()}
    </div>
  );
}
