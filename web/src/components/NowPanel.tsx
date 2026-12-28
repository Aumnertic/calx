import type { ReactNode } from "react";
import { useCal } from "../store";
import {
  completeTodo, markHabitDone, openCreateSheet, openEditSheet, startFocus, startRest,
} from "../actions";
import { buildModel, restClock, type ViewModel } from "../model";
import { eventSpan, fmtSpan, hhmm, wallLine } from "../copy";
import type { FlowSnapshot } from "../types";
import { Back, Calendar, Check, Cup, Pencil, Play, Plus } from "./Icons";
import { MenuButton, useServerNow, type MenuItem } from "./Menu";
import "../now.css";

interface Action { label: string; kicker?: string; icon?: ReactNode; onClick: () => void; primary?: boolean; className?: string }

/** MM:SS / H:MM:SS tabular timer formatting. */
function fmtTimer(totalSecs: number): string {
  const s = Math.max(0, Math.floor(totalSecs));
  const h = Math.floor(s / 3600);
  const m = String(Math.floor((s % 3600) / 60)).padStart(2, "0");
  const sec = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${m}:${sec}` : `${m}:${sec}`;
}

export function NowPanel({ flow }: { flow: FlowSnapshot }) {
  const hidden = useCal((s) => s.hidden);
  const readOnly = useCal((s) => s.readOnly);
  const busy = useCal((s) => s.flowBusy);
  const now = useServerNow(1000);
  const vm: ViewModel = buildModel(flow, hidden, now);
  const { mode, session, currentTodo, interruptEvent } = vm;
  const wall = wallLine(flow, now);
  const showInterrupt = mode !== "event" && interruptEvent !== null;

  let stateLabel = "此刻";
  let since: string | null = null;
  let title = "";
  let clock: string | null = null;
  let clockAction: (() => void) | null = null;
  let clockIntent: "rest" | "resume" = "rest";
  let clockHintIcon: ReactNode = <Cup />;
  let clockHintText = "轻点计时休息 5 分钟";
  let clockAriaLabel = "轻点计时器，开始休息 5 分钟";
  let clockTitle = "轻点计时器开始休息 5 分钟 (R)";
  let meta: ReactNode = null;
  let note: string | null = null;
  let progress: number | null = null;
  let over = false;
  let inlineDone: ReactNode = null;
  let showEmptyAdd = false;
  const actions: Action[] = [];
  const menu: MenuItem[] = [];

  if (mode === "working" && session) {
    stateLabel = "专注中";
    since = `${hhmm(session.started_at_ms)} 开始`;
    title = currentTodo?.title ?? session.label ?? "专注";
    clock = fmtTimer((now - session.started_at_ms) / 1000);
    clockAction = () => void startRest(300);
    meta = showInterrupt ? null : wall;
    if (flow.soft_nudge.window_changed_since_session_start) {
      note = `已进入「${flow.soft_nudge.current_profile_name}」时段，不打断你，做完再换`;
    }
    if (!readOnly && currentTodo) {
      if (!currentTodo.repeat_rule) {
        inlineDone = (
          <button
            type="button"
            className="now-inline-done"
            disabled={busy}
            title={`完成「${currentTodo.title}」`}
            onClick={() => void completeTodo(currentTodo)}
          >
            <Check />
            <span>完成</span>
          </button>
        );
      } else if (currentTodo.daily_done_date !== flow.date) {
        inlineDone = (
          <button
            type="button"
            className="now-inline-done"
            disabled={busy}
            title={`标记「${currentTodo.title}」今天做过了`}
            onClick={() => void markHabitDone(currentTodo)}
          >
            <Check />
            <span>今天做过了</span>
          </button>
        );
      } else {
        inlineDone = (
          <span className="now-inline-done-badge">
            <Check />
            <span>今天已做</span>
          </span>
        );
      }
      menu.push({ label: "编辑这件事", icon: <Pencil />, onSelect: () => openEditSheet(currentTodo) });
    }
  } else if (mode === "resting" && session) {
    const rc = restClock(session, now);
    over = rc.overtime > 0;
    stateLabel = over ? "多休息了一会儿" : "休息";
    since = `${hhmm(session.started_at_ms)} 开始`;
    clock = over ? `+${fmtTimer(rc.overtime)}` : fmtTimer(rc.remaining);
    progress = Math.min(1, rc.elapsed / rc.target);
    meta = over ? "没关系，准备好了再回来" : `休息 ${fmtSpan(rc.target / 60)}`;
    note = showInterrupt ? null : wall;
    if (vm.resume) {
      const resume = vm.resume;
      const resumeAction = resume.todo
        ? () => void startFocus({ todo_id: resume.todo!.id })
        : resume.event
          ? () => void startFocus({ event_id: resume.event!.id })
          : null;
      if (resumeAction) {
        clockAction = resumeAction;
        clockIntent = "resume";
        clockHintIcon = <Back />;
        clockHintText = `轻点回到「${resume.label}」`;
        clockAriaLabel = `轻点计时器，回到：${resume.label}`;
        clockTitle = `轻点计时器回到：${resume.label}`;
        actions.push({
          label: resume.label,
          kicker: "回到",
          icon: <Back />,
          onClick: resumeAction,
          primary: true,
          className: "act-resume",
        });
      }
    }
  } else if (mode === "event" && flow.active_event) {
    const ev = flow.active_event;
    stateLabel = "日程进行中";
    since = eventSpan(ev);
    title = ev.title;
    meta = `还有 ${fmtSpan((ev.end_at_ms - now) / 60_000)}结束`;
    actions.push({
      label: "记为专注",
      icon: <Play />,
      onClick: () => void startFocus({ event_id: ev.id }),
      primary: true,
      className: "act-start",
    });
  } else {
    stateLabel = "此刻";
    title = "自由时间";
    if (session) {
      since = `${hhmm(session.started_at_ms)} 开始`;
      clock = fmtTimer((now - session.started_at_ms) / 1000);
    } else {
      clock = "00:00";
    }
    clockAction = () => void startRest(300);
    const hasLaterEvent = flow.today_events.some((e) => !e.all_day && e.end_at_ms > now);
    meta = showInterrupt ? null : (wall ?? (hasLaterEvent ? null : "今天没有别的固定安排了"));
    if (!readOnly && vm.queue.length === 0) {
      note = "清单空了，可以随时添加一件事，或继续留白。";
      showEmptyAdd = true;
    }
  }

  return (
    <section
      className="now now-stream"
      data-mode={mode}
      data-over={over || undefined}
      data-live={mode === "free" && session ? true : undefined}
      data-cold={mode === "free" && !session ? true : undefined}
    >
      <div className="now-head">
        <span className="now-state"><i aria-hidden="true" />{stateLabel}</span>
        {since && <span className="now-since">{since}</span>}
        {!readOnly && menu.length > 0 && <MenuButton label="更多操作" items={menu} className="now-more" />}
      </div>
      {title && (
        <div className="now-title-row">
          <h1 className="now-title">{title}</h1>
          {inlineDone}
        </div>
      )}
      {clock && (
        clockAction && !readOnly ? (
          <button
            type="button"
            className="now-clock-btn"
            data-intent={clockIntent}
            disabled={busy}
            onClick={clockAction}
            aria-label={clockAriaLabel}
            title={clockTitle}
          >
            <span className="now-clock" role="timer">{clock}</span>
            <span className="now-clock-hint" aria-hidden="true">
              {clockHintIcon}
              <span>{clockHintText}</span>
            </span>
          </button>
        ) : (
          <div className="now-clock" role="timer">{clock}</div>
        )
      )}
      {progress !== null && (
        <div className="now-bar" aria-hidden="true"><span style={{ transform: `scaleX(${progress})` }} /></div>
      )}
      {meta && <p className="now-meta">{meta}</p>}
      {note && <p className="now-note">{note}</p>}
      {showEmptyAdd && (
        <button
          type="button"
          className="now-empty-action"
          disabled={busy}
          onClick={() => openCreateSheet()}
        >
          <Plus />
          <span>添加一件事</span>
        </button>
      )}
      {showInterrupt && interruptEvent && (
        <div className="now-interrupt" data-kind={interruptEvent.kind} role="status" aria-live="polite">
          <div className="now-interrupt-info">
            <Calendar className="now-interrupt-icon" />
            <span className="now-interrupt-copy">
              {interruptEvent.kind === "active" ? (
                <>
                  {`「${interruptEvent.event.title}」已开始 `}
                  <span className="now-interrupt-span">· {eventSpan(interruptEvent.event)}</span>
                </>
              ) : (
                `「${interruptEvent.event.title}」将在 ${interruptEvent.mins} 分钟后开始`
              )}
            </span>
          </div>
          {!readOnly && (
            <button
              type="button"
              className="now-interrupt-btn"
              data-kind={interruptEvent.kind}
              disabled={busy}
              onClick={() => void startFocus({ event_id: interruptEvent.event.id })}
            >
              {interruptEvent.kind === "active" ? "切换过去" : "提前切过去"}
            </button>
          )}
        </div>
      )}
      {!readOnly && actions.length > 0 && (
        <div className="dock" data-count={actions.length}>
          {actions.map((a) => (
            <button
              key={a.label}
              aria-label={a.kicker ? `${a.kicker}：${a.label}` : undefined}
              type="button"
              className={`dock-btn ${a.primary ? "primary" : ""} ${a.className ?? ""}`}
              disabled={busy}
              onClick={a.onClick}
            >
              {a.icon}
              {a.kicker ? (
                <span className="dock-txt"><small>{a.kicker}</small><span>{a.label}</span></span>
              ) : (
                <span>{a.label}</span>
              )}
            </button>
          ))}
        </div>
      )}
    </section>
  );
}
