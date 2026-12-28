import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { getState, useCal } from "../store";
import { More } from "./Icons";

export interface MenuItem {
  label: string;
  icon?: ReactNode;
  tone?: "danger";
  onSelect: () => void;
}

/** A ⋯ button with a small popover; opens upward when the trigger sits in the lower half. */
export function MenuButton({ items, label, className = "" }: { items: MenuItem[]; label: string; className?: string }) {
  const [open, setOpen] = useState(false);
  const btn = useRef<HTMLButtonElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<{ top?: number; bottom?: number; right: number } | null>(null);

  useLayoutEffect(() => {
    if (!open || !btn.current) return;
    const r = btn.current.getBoundingClientRect();
    const up = r.top > window.innerHeight * 0.55;
    const right = Math.max(8, window.innerWidth - r.right);
    setPos(up ? { bottom: window.innerHeight - r.top + 6, right } : { top: r.bottom + 6, right });
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      if (pop.current?.contains(e.target as Node) || btn.current?.contains(e.target as Node)) return;
      setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        setOpen(false);
        btn.current?.focus();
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
  }, [open]);

  useEffect(() => {
    if (open) pop.current?.querySelector<HTMLButtonElement>("button")?.focus();
  }, [open, pos]);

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
        <div ref={pop} className="menu" role="menu" style={pos}>
          {items.map((item) => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              className="menu-item"
              data-tone={item.tone}
              onClick={(e) => { e.stopPropagation(); setOpen(false); item.onSelect(); }}
            >
              {item.icon}<span>{item.label}</span>
            </button>
          ))}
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
