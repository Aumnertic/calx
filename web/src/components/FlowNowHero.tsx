import { useMemo } from "react";
import { AnimatePresence, motion } from "motion/react";
import { useCal } from "../store";
import {
  completeFlowTodo,
  findFlowTodo,
  markHabitDailyDone,
  openEditSheet,
  startFocus,
  startRest,
  switchToFree,
} from "../actions";
import { durationLabel, getZone, localParts } from "../time";
import { useNow } from "../useNow";
import { Check, Coffee, Edit, Play, Repeat, Wind } from "./Icons";

const clockFormatters = new Map<string, Intl.DateTimeFormat>();

function wallClockHMS(ms: number, tz: string) {
  let fmt = clockFormatters.get(tz);
  if (!fmt) {
    fmt = new Intl.DateTimeFormat("en-GB", {
      timeZone: tz,
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hourCycle: "h23",
    });
    clockFormatters.set(tz, fmt);
  }
  const p = Object.fromEntries(fmt.formatToParts(ms).map(({ type, value }) => [type, value]));
  return { hm: `${p.hour}:${p.minute}`, s: p.second ?? "00" };
}

function splitDuration(totalSecs: number) {
  const safe = Math.max(0, Math.floor(totalSecs));
  const h = Math.floor(safe / 3600);
  const m = Math.floor((safe % 3600) / 60);
  const s = safe % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  if (h > 0) {
    return { main: `${pad(h)}:${pad(m)}`, sec: pad(s), text: `${pad(h)}:${pad(m)}:${pad(s)}` };
  }
  return { main: pad(m), sec: pad(s), text: `${pad(m)}:${pad(s)}` };
}

export function FlowNowHero() {
  const flow = useCal((s) => s.flow);
  const todos = useCal((s) => s.todos);
  const clockOffsetMs = useCal((s) => s.clockOffsetMs);
  const readOnly = useCal((s) => s.readOnly);
  const flowBusy = useCal((s) => s.flowBusy);
  const nowClient = useNow(1_000);

  const nowMs = nowClient + clockOffsetMs;
  const session = flow?.current_session ?? null;
  const kind = session?.kind ?? "free";

  const linkedTodo = useMemo(() => {
    if (!session?.todo_id) return null;
    return findFlowTodo(session.todo_id);
  }, [session?.todo_id, flow, todos]);

  if (!flow) {
    return <section className="flow-hero skeleton" aria-hidden="true" />;
  }

  const elapsedSecs = session
    ? Math.max(0, Math.floor((nowMs - session.started_at_ms) / 1000))
    : 0;

  /* ── Working Mode: Pure Count-Up (never countdown) ─────── */
  if (kind === "working" && session) {
    const timer = splitDuration(elapsedSecs);
    const startedAt = localParts(session.started_at_ms, flow.timezone || getZone()).time;
    const isHabit = Boolean(linkedTodo?.repeat_rule);
    const habitDoneToday = Boolean(isHabit && linkedTodo?.daily_done_date === flow.date);

    return (
      <section
        className="flow-hero"
        data-kind="working"
        aria-label="当前专注"
      >
        <span className="flow-hero-sheen" aria-hidden="true" />
        <div className="flow-hero-top">
          <span className="flow-state-badge" data-kind="working">
            <i className="live-dot" />
            专注中
            <em>正计时</em>
          </span>
          <span className="flow-since-chip">始于 {startedAt}</span>
        </div>

        <div
          className={readOnly ? "flow-timer-stage" : "flow-timer-stage interactive"}
          role={readOnly ? undefined : "button"}
          tabIndex={readOnly ? undefined : 0}
          aria-label={readOnly ? `已专注 ${timer.text}` : `已专注 ${timer.text}，点击切入 5 分钟休息`}
          title={readOnly ? undefined : "轻触计时区切入 5 分钟休息 (R)"}
          onClick={() => {
            if (!readOnly && !flowBusy) void startRest(300);
          }}
          onKeyDown={(e) => {
            if (!readOnly && !flowBusy && (e.key === "Enter" || e.key === " ")) {
              e.preventDefault();
              void startRest(300);
            }
          }}
        >
          <div className="flow-digits" aria-live="off">
            <span className="flow-digits-main">{timer.main}</span>
            <span className="flow-digits-sep">:</span>
            <span className="flow-digits-sec">{timer.sec}</span>
          </div>
          {!readOnly && (
            <span className="flow-timer-cue">点击计时可顺手切入 5 分钟休息</span>
          )}
        </div>

        <div className="flow-hero-subject">
          <div className="flow-hero-title-row">
            <h2>{session.label || linkedTodo?.title || "专注"}</h2>
            {!readOnly && linkedTodo && (
              <button
                type="button"
                className="icon-btn sm"
                title="编辑事项 (E)"
                aria-label={`编辑 ${linkedTodo.title}`}
                onClick={() => openEditSheet(linkedTodo)}
              >
                <Edit />
              </button>
            )}
          </div>
          {isHabit && (
            <div className="flow-hero-meta">
              <span className="flow-micro-tag habit"><Repeat />习惯</span>
              {habitDoneToday && (
                <span className="flow-micro-tag done">今日已完成 · 继续计时中</span>
              )}
            </div>
          )}
        </div>

        {!readOnly && (
          <div className="flow-hero-actions">
            <button
              type="button"
              className="btn primary"
              disabled={flowBusy}
              onClick={() => void startRest(300)}
              title="休息 5 分钟 (R)"
            >
              <Coffee />休息 5m
            </button>
            <button
              type="button"
              className="btn ghost"
              disabled={flowBusy}
              onClick={() => void switchToFree()}
              title="切回自由时间 (F)"
            >
              <Wind />切回自由
            </button>
            {linkedTodo && !isHabit && (
              <button
                type="button"
                className="btn ghost accent-tint"
                disabled={flowBusy}
                onClick={() => void completeFlowTodo(linkedTodo)}
              >
                <Check />完成任务
              </button>
            )}
            {linkedTodo && isHabit && !habitDoneToday && (
              <button
                type="button"
                className="btn ghost accent-tint"
                disabled={flowBusy}
                onClick={() => void markHabitDailyDone(linkedTodo, true)}
                title="标记今日已完成（不中断当前计时）"
              >
                <Check />今日已完成
              </button>
            )}
          </div>
        )}
      </section>
    );
  }

  /* ── Resting Mode: Countdown -> Calm Overtime Count-Up ─── */
  if (kind === "resting" && session) {
    const targetSecs = session.rest_target_secs ?? 300;
    const isOvertime = elapsedSecs > targetSecs;
    const remainingSecs = Math.max(0, targetSecs - elapsedSecs);
    const overtimeSecs = Math.max(0, elapsedSecs - targetSecs);
    const display = splitDuration(isOvertime ? overtimeSecs : remainingSecs);

    const restPhase = isOvertime
      ? overtimeSecs > 120
        ? "overtime-high"
        : "overtime-warn"
      : remainingSecs <= Math.min(60, Math.floor(targetSecs * 0.25))
      ? "soon"
      : "calm";

    const progressPct = Math.min(100, Math.round((elapsedSecs / Math.max(1, targetSecs)) * 100));
    const targetMins = Math.max(1, Math.round(targetSecs / 60));

    return (
      <section
        className="flow-hero"
        data-kind="resting"
        data-rest-phase={restPhase}
        aria-label="当前休息"
      >
        <span className="flow-hero-sheen" aria-hidden="true" />
        <div className="flow-hero-top">
          <span className="flow-state-badge" data-kind="resting" data-rest-phase={restPhase}>
            <i className="live-dot" />
            {isOvertime ? "休息已满 · 超时正计时" : "休息中"}
          </span>
          <span className="flow-since-chip">目标 {targetMins} 分钟</span>
        </div>

        <div className="flow-timer-stage">
          <div className="flow-digits" data-rest-phase={restPhase} aria-live="off">
            {isOvertime && <span className="flow-digits-sign">+</span>}
            <span className="flow-digits-main">{display.main}</span>
            <span className="flow-digits-sep">:</span>
            <span className="flow-digits-sec">{display.sec}</span>
          </div>
          <div className="flow-rest-bar" aria-hidden="true">
            <span className="flow-rest-fill" style={{ width: `${progressPct}%` }} />
          </div>
        </div>

        <div className="flow-hero-subject">
          <p className="flow-hero-caption">
            {isOvertime
              ? "已超出预设休息时长，无提示音打断；随时点击下方推荐开始下一项。"
              : "让眼睛和思绪稍作停靠，准备好后可直接轻触下方推荐项进入下一轮专注。"}
          </p>
        </div>

        {!readOnly && (
          <div className="flow-hero-actions">
            <button
              type="button"
              className="btn primary"
              disabled={flowBusy}
              onClick={() => void switchToFree()}
              title="结束休息，切回自由时间 (F)"
            >
              <Wind />结束休息
            </button>
          </div>
        )}
      </section>
    );
  }

  /* ── Free / Idle Mode ──────────────────────────────────── */
  const wall = wallClockHMS(nowMs, flow.timezone || getZone());
  const freeMins = session?.kind === "free" ? Math.floor(elapsedSecs / 60) : 0;

  return (
    <section className="flow-hero" data-kind="free" aria-label="自由时间">
      <span className="flow-hero-sheen" aria-hidden="true" />
      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key="free"
          className="flow-hero-free-wrap"
          initial={{ opacity: 0, y: 4 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -4 }}
          transition={{ duration: 0.18 }}
        >
          <div className="flow-hero-top">
            <span className="flow-state-badge" data-kind="free">
              <i className="live-dot" />
              自由时间
            </span>
            {freeMins > 0 && (
              <span className="flow-since-chip">已自由 {durationLabel(freeMins)}</span>
            )}
          </div>

          <div className="flow-timer-stage">
            <div className="flow-digits calm" aria-label={`当前时间 ${wall.hm}:${wall.s}`}>
              <span className="flow-digits-main">{wall.hm}</span>
              <span className="flow-digits-sep">:</span>
              <span className="flow-digits-sec">{wall.s}</span>
            </div>
          </div>

          <div className="flow-hero-subject">
            <p className="flow-hero-caption">
              {readOnly
                ? "此刻处于自由留白状态。"
                : "此刻无进行中任务，点击下方任意推荐项即可开始正计时专注。"}
            </p>
          </div>

          {!readOnly && (
            <div className="flow-hero-actions">
              <button
                type="button"
                className="btn ghost"
                disabled={flowBusy}
                onClick={() => void startRest(300)}
                title="小憩 5 分钟 (R)"
              >
                <Coffee />小憩 5m
              </button>
              <button
                type="button"
                className="btn ghost"
                disabled={flowBusy}
                onClick={() => void startFocus({ label: "自由专注" })}
                title="不选任务，直接开启正计时专注"
              >
                <Play />随手专注
              </button>
            </div>
          )}
        </motion.div>
      </AnimatePresence>
    </section>
  );
}
