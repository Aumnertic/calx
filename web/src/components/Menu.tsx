import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { getState, useCal } from "../store";
import { instant, localParts } from "../time";
import { Chevron, More } from "./Icons";
import "./deferMenu.css";

export interface MenuCustomDateTime {
  initialMs: number;
  minMs?: number;
  /** Optional hard deadline cutoff ms; picked timestamps strictly greater than deadlineMs show a warm notice. */
  deadlineMs?: number;
  /** Human-readable deadline label (e.g. "今天", "1 月 20 日") shown in the warm notice. */
  deadlineLabel?: string;
  /** Optional IANA timezone for formatting/parsing datetime-local values consistently with deadlineMs. */
  tz?: string;
  onConfirm: (ms: number) => void;
}

export interface MenuItem {
  label: string;
  hint?: string;
  /** Optional calm warm caution tag (e.g. "晚于截止"); non-blocking. */
  warn?: string;
  icon?: ReactNode;
  tone?: "danger";
  onSelect?: () => void;
  children?: MenuItem[];
  submenuTitle?: string;
  /** Optional quiet note rendered at the top of the opened submenu (e.g. "截止：今天"). */
  submenuNote?: string;
  customDateTime?: MenuCustomDateTime;
}

type MenuPanel =
  | { kind: "list"; title?: string; note?: string; items: MenuItem[] }
  | { kind: "datetime"; title: string; note?: string; config: MenuCustomDateTime };

function pad2(n: number) {
  return String(n).padStart(2, "0");
}

function toDatetimeLocalValue(ms: number, tz?: string): string {
  if (tz) {
    const p = localParts(ms, tz);
    return `${p.date}T${p.time}`;
  }
  const d = new Date(ms);
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}T${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

function parseDatetimeLocalValue(value: string, tz?: string): number | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  if (tz) {
    const [date, rawTime] = trimmed.split("T");
    const time = rawTime?.slice(0, 5);
    if (date && time && /^\d{4}-\d{2}-\d{2}$/.test(date) && /^\d{2}:\d{2}$/.test(time)) {
      try {
        return instant(date, time, tz, true);
      } catch {
        return null;
      }
    }
  }
  const ts = new Date(trimmed).getTime();
  return Number.isFinite(ts) ? ts : null;
}

/** A ⋯ button with a small popover supporting in-place drill-down submenus; opens upward when needed. */
export function MenuButton({ items, label, className = "" }: { items: MenuItem[]; label: string; className?: string }) {
  const [open, setOpen] = useState(false);
  const [stack, setStack] = useState<MenuPanel[]>([]);
  const [dtValue, setDtValue] = useState("");
  const [dtError, setDtError] = useState<string | null>(null);
  const btn = useRef<HTMLButtonElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<{ top?: number; bottom?: number; right: number } | null>(null);

  const currentPanel: MenuPanel =
    stack.length > 0 ? stack[stack.length - 1] : { kind: "list", items };

  const pickedDtMs =
    currentPanel.kind === "datetime"
      ? parseDatetimeLocalValue(dtValue, currentPanel.config.tz)
      : null;
  const isDtPastDeadline =
    currentPanel.kind === "datetime" &&
    currentPanel.config.deadlineMs != null &&
    pickedDtMs != null &&
    pickedDtMs > currentPanel.config.deadlineMs;

  useLayoutEffect(() => {
    if (!open || !btn.current) return;
    const r = btn.current.getBoundingClientRect();
    const up = r.top > window.innerHeight * 0.55;
    const right = Math.max(8, window.innerWidth - r.right);
    setPos(up ? { bottom: window.innerHeight - r.top + 6, right } : { top: r.bottom + 6, right });
  }, [open, stack.length]);

  useEffect(() => {
    if (!open) {
      setStack([]);
      setDtError(null);
      return;
    }
    const onDown = (e: PointerEvent) => {
      if (pop.current?.contains(e.target as Node) || btn.current?.contains(e.target as Node)) return;
      setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        if (stack.length > 0) {
          setStack((prev) => prev.slice(0, -1));
          setDtError(null);
        } else {
          setOpen(false);
          btn.current?.focus();
        }
      }
    };
    // Ignore the small scroll a tap can cause; close only on a deliberate scroll.
    const openedAt = performance.now();
    const startY = window.scrollY;
    const onScroll = () => {
      if (performance.now() - openedAt < 200 || Math.abs(window.scrollY - startY) < 48) return;
      setOpen(false);
    };
    window.addEventListener("pointerdown", onDown, true);
    window.addEventListener("keydown", onKey, true);
    window.addEventListener("scroll", onScroll, true);
    return () => {
      window.removeEventListener("pointerdown", onDown, true);
      window.removeEventListener("keydown", onKey, true);
      window.removeEventListener("scroll", onScroll, true);
    };
  }, [open, stack.length]);

  useEffect(() => {
    if (!open) return;
    if (currentPanel.kind === "datetime") {
      pop.current?.querySelector<HTMLInputElement>("input")?.focus();
    } else {
      pop.current?.querySelector<HTMLButtonElement>("button.menu-item")?.focus();
    }
  }, [open, pos, stack.length, currentPanel.kind]);

  const onMenuKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
    if (currentPanel.kind !== "list") return;
    if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key)) return;
    const focusable = Array.from(
      pop.current?.querySelectorAll<HTMLButtonElement>("button.menu-item") ?? [],
    );
    if (focusable.length === 0) return;
    const idx = focusable.indexOf(document.activeElement as HTMLButtonElement);
    e.preventDefault();
    const next =
      e.key === "Home"
        ? 0
        : e.key === "End"
          ? focusable.length - 1
          : idx < 0
            ? 0
            : (idx + (e.key === "ArrowUp" ? -1 : 1) + focusable.length) % focusable.length;
    focusable[next]?.focus();
  };

  const handleConfirmDateTime = (config: MenuCustomDateTime) => {
    const ts = parseDatetimeLocalValue(dtValue, config.tz);
    if (ts == null) {
      setDtError("请选择有效日期和时间");
      return;
    }
    if (config.minMs != null && ts < config.minMs) {
      setDtError("请选择未来的时间");
      return;
    }
    setOpen(false);
    config.onConfirm(ts);
  };

  return (
    <>
      <button
        ref={btn}
        type="button"
        className={`icon-btn ${className}`}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={(e) => { e.stopPropagation(); setOpen((v) => !v); }}
      >
        <More />
      </button>
      {open && pos && createPortal(
        <div
          ref={pop}
          className="menu"
          role="menu"
          style={pos}
          onKeyDown={onMenuKeyDown}
          onClick={(e) => e.stopPropagation()}
        >
          {stack.length > 0 && (
            <div className="menu-subhead">
              <button
                type="button"
                className="menu-back"
                aria-label="返回上一级菜单"
                onClick={() => {
                  setStack((prev) => prev.slice(0, -1));
                  setDtError(null);
                }}
              >
                <Chevron className="menu-back-chevron" />
                <span>{currentPanel.title ?? "返回"}</span>
              </button>
            </div>
          )}

          {currentPanel.note && (
            <div className="menu-subnote">{currentPanel.note}</div>
          )}

          {currentPanel.kind === "list" ? (
            currentPanel.items.map((item) => (
              <button
                key={item.label}
                type="button"
                role="menuitem"
                className="menu-item"
                data-tone={item.tone}
                data-warn={item.warn ? "true" : undefined}
                aria-haspopup={item.children || item.customDateTime ? "menu" : undefined}
                onClick={(e) => {
                  e.stopPropagation();
                  if (item.children) {
                    setStack((prev) => [
                      ...prev,
                      {
                        kind: "list",
                        title: item.submenuTitle ?? item.label,
                        note: item.submenuNote,
                        items: item.children!,
                      },
                    ]);
                  } else if (item.customDateTime) {
                    setDtValue(toDatetimeLocalValue(item.customDateTime.initialMs, item.customDateTime.tz));
                    setDtError(null);
                    setStack((prev) => [
                      ...prev,
                      {
                        kind: "datetime",
                        title: item.submenuTitle ?? item.label,
                        note: item.submenuNote,
                        config: item.customDateTime!,
                      },
                    ]);
                  } else {
                    setOpen(false);
                    item.onSelect?.();
                  }
                }}
              >
                {item.icon}
                <span className="menu-item-label">{item.label}</span>
                {item.warn && <span className="menu-item-warn">{item.warn}</span>}
                {item.hint && <span className="menu-item-hint">{item.hint}</span>}
                {(item.children || item.customDateTime) && <Chevron className="menu-item-arrow" />}
              </button>
            ))
          ) : (
            <form
              className="menu-dt"
              onSubmit={(e) => {
                e.preventDefault();
                handleConfirmDateTime(currentPanel.config);
              }}
            >
              <input
                type="datetime-local"
                className="menu-dt-input"
                aria-label="选择推迟到的日期和时间"
                value={dtValue}
                onChange={(e) => {
                  setDtValue(e.target.value);
                  setDtError(null);
                }}
              />
              {isDtPastDeadline && (
                <p className="menu-dt-warn" role="status">
                  {currentPanel.config.deadlineLabel
                    ? `所选时间晚于截止（${currentPanel.config.deadlineLabel}），推迟不会更改截止日期`
                    : "所选时间晚于截止时间，推迟不会更改截止日期"}
                </p>
              )}
              {dtError && <p className="menu-dt-error" role="alert">{dtError}</p>}
              <div className="menu-dt-actions">
                <button
                  type="submit"
                  className="btn primary sm menu-dt-submit"
                  data-warn={isDtPastDeadline ? "true" : undefined}
                >
                  {isDtPastDeadline ? "仍然推迟" : "确定推迟"}
                </button>
              </div>
            </form>
          )}
        </div>,
        document.body,
      )}
    </>
  );
}

/** 1-second clock aligned with the server (offset captured at each snapshot). */
export function useServerNow(interval = 1000) {
  const offset = useCal((s) => s.clockOffsetMs);
  const [now, setNow] = useState(() => Date.now() + getState().clockOffsetMs);
  useEffect(() => {
    const tick = () => setNow(Date.now() + getState().clockOffsetMs);
    tick();
    const timer = setInterval(tick, interval);
    return () => clearInterval(timer);
  }, [interval, offset]);
  return now;
}
