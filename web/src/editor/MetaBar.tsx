import { useEffect, useId, useRef, useState } from "react";
import type { ActionItemDraft, InferredField, TaskDifficulty, TaskSize } from "./types";

const INFERRED_PILL_TIP = "助手推测 · 点击确认或修改";

export interface MetaBarProps {
  draft: ActionItemDraft;
  readOnly?: boolean;
  /** Controlled open popover state so Esc layered dismissal can close it cleanly. */
  activePopover: "repeat" | "due" | null;
  onActivePopoverChange: (next: "repeat" | "due" | null) => void;
  onChange: (patch: Partial<ActionItemDraft>) => void;
}

const SIZE_OPTIONS: readonly { value: TaskSize; label: string }[] = [
  { value: "short", label: "小事" },
  { value: "medium", label: "中等" },
  { value: "long", label: "大块" },
];

const DIFFICULTY_OPTIONS: readonly { value: TaskDifficulty; label: string }[] = [
  { value: "easy", label: "轻松" },
  { value: "hard", label: "费脑" },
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

function pad2(n: number): string {
  return String(n).padStart(2, "0");
}

function formatDueChip(dueDate: string | null, dueAtMs: number | null): string | null {
  if (dueAtMs !== null && Number.isFinite(dueAtMs)) {
    const dt = new Date(dueAtMs);
    const month = pad2(dt.getMonth() + 1);
    const day = pad2(dt.getDate());
    const hour = pad2(dt.getHours());
    const min = pad2(dt.getMinutes());
    return `${month}/${day} ${hour}:${min}`;
  }
  if (dueDate) {
    return dueDate;
  }
  return null;
}

function toDatetimeLocalValue(ms: number): string {
  const dt = new Date(ms);
  return `${dt.getFullYear()}-${pad2(dt.getMonth() + 1)}-${pad2(dt.getDate())}T${pad2(dt.getHours())}:${pad2(dt.getMinutes())}`;
}

function todayDateString(): string {
  const dt = new Date();
  return `${dt.getFullYear()}-${pad2(dt.getMonth() + 1)}-${pad2(dt.getDate())}`;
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

  const customDays = parseCustomWeekdays(draft.repeat_rule);
  const [customExpanded, setCustomExpanded] = useState(Boolean(customDays));
  const [dueMode, setDueMode] = useState<"date" | "datetime">(
    draft.due_at_ms !== null ? "datetime" : "date",
  );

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

  const dueLabel = formatDueChip(draft.due_date, draft.due_at_ms);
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
        aria-label="任务体量"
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
        aria-label="启动阻力"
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
          onClick={() =>
            onActivePopoverChange(activePopover === "repeat" ? null : "repeat")
          }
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
              onClick={() =>
                onActivePopoverChange(activePopover === "due" ? null : "due")
              }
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
                      const d = new Date(draft.due_at_ms);
                      onChange({
                        due_date: `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`,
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
                      const baseDate = draft.due_date ?? todayDateString();
                      const ts = new Date(`${baseDate}T18:00:00`).getTime();
                      if (Number.isFinite(ts)) {
                        onChange({ due_date: null, due_at_ms: ts });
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
                      ? toDatetimeLocalValue(draft.due_at_ms)
                      : ""
                  }
                  onChange={(e) => {
                    const val = e.target.value.trim();
                    if (!val) {
                      onChange({ due_date: null, due_at_ms: null });
                      return;
                    }
                    const ts = new Date(val).getTime();
                    if (Number.isFinite(ts)) {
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
                    onChange({ due_date: todayDateString(), due_at_ms: null });
                    onActivePopoverChange(null);
                  }}
                >
                  今天
                </button>
                <button
                  type="button"
                  className="calx-sheet__due-quick-btn"
                  onClick={() => {
                    const tmr = new Date();
                    tmr.setDate(tmr.getDate() + 1);
                    onChange({
                      due_date: `${tmr.getFullYear()}-${pad2(tmr.getMonth() + 1)}-${pad2(tmr.getDate())}`,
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
    </div>
  );
}
