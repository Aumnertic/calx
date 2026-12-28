import type { CaretMotionMode } from "./types";

export interface CaretRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface CaretStepResult {
  rect: CaretRect;
  alpha: number;
  /** True while spring is still in flight. */
  moving: boolean;
  /** True while breathing cycle should schedule animation frames. */
  breathing: boolean;
  /** Milliseconds until breathing starts when holding solid, or null if not waiting. */
  holdRemainingMs: number | null;
}

export const CARET_HOLD_MS = 450;
export const CARET_CYCLE_MS = 1200;

export const CARET_PERIOD_MS: Record<CaretMotionMode, number> = {
  smooth: 105,
  fast: 45,
  gentle: 160,
  instant: 0,
};

const ZERO_RECT: CaretRect = { x: 0, y: 0, w: 0, h: 0 };

function rectsEqual(a: CaretRect, b: CaretRect): boolean {
  return a.x === b.x && a.y === b.y && a.w === b.w && a.h === b.h;
}

function isZeroVelocity(v: CaretRect): boolean {
  return v.x === 0 && v.y === 0 && v.w === 0 && v.h === 0;
}

/**
 * Port of Calx 2.0 `caretShape(row, size)` from `field/desk/caret.go`.
 */
export function caretShape(row: CaretRect, fontSize: number): CaretRect {
  const height = Math.min(row.h, Math.max(fontSize * 1.25, row.h * 0.735));
  const halfGap = (row.h - height) / 2;
  return {
    x: row.x,
    y: row.y + halfGap + Math.min(1, Math.max(0, halfGap)),
    w: 2,
    h: Math.max(2, height),
  };
}

export function caretPeriodMs(mode: CaretMotionMode | undefined): number {
  if (!mode) return CARET_PERIOD_MS.smooth;
  return CARET_PERIOD_MS[mode] ?? CARET_PERIOD_MS.smooth;
}

/**
 * Exact analytical critically-damped spring advance from Calx 2.0 `motion.go`.
 */
export function advanceSpringAxis(
  x: number,
  v: number,
  goal: number,
  dtSec: number,
  omega: number,
  decay: number,
): [number, number] {
  if (x === goal && v === 0) {
    return [goal, 0];
  }
  const delta = x - goal;
  const b = v + omega * delta;
  const nextX = goal + (delta + b * dtSec) * decay;
  const nextV = (v - b * omega * dtSec) * decay;
  if (Math.abs(nextX - goal) < 0.035 && Math.abs(nextV) < 0.65) {
    return [goal, 0];
  }
  return [nextX, nextV];
}

/**
 * Critically-damped gliding caret state machine ported directly from
 * Calx 2.0 `field/desk/caret.go` and `field/desk/motion.go`.
 */
export class CaretSpring {
  rect: CaretRect = { ...ZERO_RECT };
  velocity: CaretRect = { ...ZERO_RECT };
  target: CaretRect = { ...ZERO_RECT };

  private lastMs = 0;
  private activeMs = 0;
  private anchorAt = 0;
  private headAt = 0;
  private version = 0;
  private periodMs = CARET_PERIOD_MS.smooth;

  shown = false;
  direct = false;
  marked = false;
  imeEdit = false;
  alpha = 1;

  reset(): void {
    this.shown = false;
    this.direct = false;
    this.marked = false;
    this.imeEdit = false;
    this.velocity = { ...ZERO_RECT };
    this.alpha = 1;
  }

  /**
   * Mirrors Calx 2.0 `writingCaret.mark(active bool)`.
   * Keeps `imeEdit` true across a compositionend commit frame so velocity
   * clamping runs on the committed glyph width change.
   */
  markIME(active: boolean): void {
    this.imeEdit = this.imeEdit || this.marked || active;
    this.marked = active;
  }

  /**
   * Mirrors Calx 2.0 `writingCaret.retargetIME(target, period)`.
   * Soft-wrap jump guard snaps across line breaks; otherwise clamps horizontal
   * velocity so committing a short CJK character after a long Pinyin syllable
   * never overshoots.
   */
  private retargetIME(target: CaretRect, periodMs: number): void {
    if (
      Math.abs(target.y - this.target.y) > target.h / 2 &&
      Math.abs(target.x - this.target.x) > 2 * target.h
    ) {
      this.rect = { ...target };
      this.velocity = { ...ZERO_RECT };
      return;
    }
    const periodSec = periodMs / 1000;
    if (periodSec <= 0) return;
    const dx = target.x - this.rect.x;
    const limit = ((2 * Math.PI) / periodSec) * dx;
    const lo = Math.min(0, limit);
    const hi = Math.max(0, limit);
    this.velocity.x = Math.min(Math.max(this.velocity.x, lo), hi);
  }

  private move(dtMs: number, periodMs: number, dest: CaretRect): void {
    if (rectsEqual(this.rect, dest) && isZeroVelocity(this.velocity)) {
      return;
    }
    const dtSec = Math.max(0, Math.min(dtMs, 100)) / 1000;
    const periodSec = periodMs / 1000;
    if (periodSec <= 0) {
      this.rect = { ...dest };
      this.velocity = { ...ZERO_RECT };
      return;
    }
    const omega = (2 * Math.PI) / periodSec;
    const decay = Math.exp(-dtSec * omega);

    [this.rect.x, this.velocity.x] = advanceSpringAxis(
      this.rect.x,
      this.velocity.x,
      dest.x,
      dtSec,
      omega,
      decay,
    );
    [this.rect.y, this.velocity.y] = advanceSpringAxis(
      this.rect.y,
      this.velocity.y,
      dest.y,
      dtSec,
      omega,
      decay,
    );
    [this.rect.w, this.velocity.w] = advanceSpringAxis(
      this.rect.w,
      this.velocity.w,
      dest.w,
      dtSec,
      omega,
      decay,
    );
    [this.rect.h, this.velocity.h] = advanceSpringAxis(
      this.rect.h,
      this.velocity.h,
      dest.h,
      dtSec,
      omega,
      decay,
    );
  }

  /**
   * Mirrors Calx 2.0 `writingCaret.settle()` (|x - goal| <= 0.25 && |v| <= 8).
   */
  private settle(): void {
    const settleAxis = (key: keyof CaretRect): void => {
      if (
        Math.abs(this.rect[key] - this.target[key]) <= 0.25 &&
        Math.abs(this.velocity[key]) <= 8
      ) {
        this.rect[key] = this.target[key];
        this.velocity[key] = 0;
      }
    };
    settleAxis("x");
    settleAxis("y");
    settleAxis("w");
    settleAxis("h");
  }

  /**
   * Advances spring & breathing alpha for the current frame.
   */
  step(
    nowMs: number,
    target: CaretRect,
    anchor: number,
    head: number,
    version: number,
    still: boolean,
    mode: CaretMotionMode,
  ): CaretStepResult {
    const periodMs = caretPeriodMs(mode);
    const snap = this.direct || still;
    this.direct = false;

    const ime = this.imeEdit;
    this.imeEdit = false;

    const changed =
      ime ||
      anchor !== this.anchorAt ||
      head !== this.headAt ||
      version !== this.version;

    if (!this.shown || snap || changed || this.periodMs !== periodMs) {
      this.activeMs = nowMs;
    }

    if (!this.shown || snap || periodMs <= 0) {
      this.rect = { ...target };
      this.velocity = { ...ZERO_RECT };
    } else {
      if (!rectsEqual(this.rect, this.target) || !isZeroVelocity(this.velocity)) {
        this.move(nowMs - this.lastMs, this.periodMs, this.target);
      }
      if (ime && !rectsEqual(target, this.target)) {
        this.retargetIME(target, periodMs);
      } else if (!changed && !rectsEqual(target, this.target)) {
        // Scroll and container reflow move the whole reference frame together.
        this.rect.x += target.x - this.target.x;
        this.rect.y += target.y - this.target.y;
        if (target.h !== this.target.h) {
          this.rect = { ...target };
          this.velocity = { ...ZERO_RECT };
        }
      }
    }

    this.lastMs = nowMs;
    this.periodMs = periodMs;
    this.shown = true;
    this.target = { ...target };
    this.anchorAt = anchor;
    this.headAt = head;
    this.version = version;
    this.settle();

    const moving =
      !rectsEqual(this.rect, target) || !isZeroVelocity(this.velocity);
    let alpha = 1;
    let breathing = false;
    let holdRemainingMs: number | null = null;

    if (still || moving || this.marked || anchor !== head) {
      alpha = 1;
    } else {
      const idleMs = Math.max(0, nowMs - this.activeMs);
      if (idleMs < CARET_HOLD_MS) {
        alpha = 1;
        holdRemainingMs = CARET_HOLD_MS - idleMs;
      } else {
        const phase = (idleMs - CARET_HOLD_MS) % CARET_CYCLE_MS;
        alpha = 0.5 + 0.5 * Math.cos((2 * Math.PI * phase) / CARET_CYCLE_MS);
        breathing = true;
      }
    }

    this.alpha = alpha;

    return {
      rect: { ...this.rect },
      alpha,
      moving,
      breathing,
      holdRemainingMs,
    };
  }
}

export function prefersReducedMotion(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return false;
  }
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}
