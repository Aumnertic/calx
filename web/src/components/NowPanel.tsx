import type { ReactNode } from "react";
import { useCal } from "../store";
import {
  completeTodo, markHabitDone, openCreateSheet, openEditSheet, startFocus, startRest, switchToFree,
} from "../actions";
import { buildModel, restClock, type ViewModel } from "../model";
import { fmtClock, fmtSpan, hhmm, taskMeta, wallLine } from "../copy";
import type { FlowSnapshot } from "../types";
import { Back, Check, Cup, Pause, Pencil, Play, Plus } from "./Icons";
import { MenuButton, useServerNow, type MenuItem } from "./Menu";

interface Action { label: string; kicker?: string; icon?: ReactNode; onClick: () => void; primary?: boolean; className?: string }

export function NowPanel({ flow }: { flow: FlowSnapshot }) {
  const hidden = useCal((s) => s.hidden);
  const readOnly = useCal((s) => s.readOnly);
  const busy = useCal((s) => s.flowBusy);
  const now = useServerNow(1000);
  const vm: ViewModel = buildModel(flow, hidden);
  const { mode, session, currentTodo } = vm;
  const wall = wallLine(flow, now);

  let stateLabel = "空闲";
  let since: string | null = null;
  let kicker: string | null = null;
  let title = "";
  let clock: string | null = null;
  let clockAction: (() => void) | null = null;
  let meta: ReactNode = null;
  let note: string | null = null;
  let progress: number | null = null;
  let titleAction: (() => void) | null = null;
  let over = false;
  const actions: Action[] = [];
  const menu: MenuItem[] = [];

  if (mode === "working" && session) {
    stateLabel = "专注中";
    since = `${hhmm(session.started_at_ms)} 开始`;
    title = currentTodo?.title ?? session.label ?? "专注";
    clock = fmtClock((now - session.started_at_ms) / 1000);
    clockAction = () => void startRest(300);
    meta = wall;
    if (flow.soft_nudge.window_changed_since_session_start) {
      note = `已进入「${flow.soft_nudge.current_profile_name}」时段，不打断你，做完再换`;
    }
    if (currentTodo && !currentTodo.repeat_rule) {
      actions.push({ label: "完成", icon: <Check />, onClick: () => void completeTodo(currentTodo), primary: true, className: "act-done" });
    } else if (currentTodo && currentTodo.daily_done_date !== flow.date) {
      actions.push({ label: "今天做过了", icon: <Check />, onClick: () => void markHabitDone(currentTodo), primary: true, className: "act-done" });
    } else {
      actions.push({ label: "先放下", icon: <Pause />, onClick: () => void switchToFree(), primary: true });
    }
    if (currentTodo) menu.push({ label: "编辑这件事", icon: <Pencil />, onSelect: () => openEditSheet(currentTodo) });
    if (actions[0].label !== "先放下") menu.push({ label: "先放下，转为空闲", icon: <Pause />, onSelect: () => void switchToFree() });
  } else if (mode === "resting" && session) {
    const rc = restClock(session, now);
    over = rc.overtime > 0;
    stateLabel = over ? "多休息了一会儿" : "休息";
    since = `${hhmm(session.started_at_ms)} 开始`;
    clock = over ? `+${fmtClock(rc.overtime)}` : fmtClock(rc.remaining);
    progress = Math.min(1, rc.elapsed / rc.target);
    meta = over ? "没关系，准备好了再回来" : `休息 ${fmtSpan(rc.target / 60)}`;
    note = wall;
    actions.push({ label: "结束休息", icon: <Pause />, onClick: () => void switchToFree() });
    const next = vm.queue[0]?.todo;
    if (vm.resume?.todo) {
      const todo = vm.resume.todo;
      actions.push({ label: todo.title, kicker: "回到", icon: <Back />, onClick: () => void startFocus({ todo_id: todo.id }), primary: true, className: "act-resume" });
    } else if (vm.resume?.event) {
      const ev = vm.resume.event;
      actions.push({ label: ev.title, kicker: "回到", icon: <Back />, onClick: () => void startFocus({ event_id: ev.id }), primary: true, className: "act-resume" });
    } else if (next) {
      actions.push({ label: next.title, kicker: "开始下一件", icon: <Play />, onClick: () => void startFocus({ todo_id: next.id }), primary: true, className: "act-start" });
    }
  } else if (mode === "event" && flow.active_event) {
    const ev = flow.active_event;
    stateLabel = "日程进行中";
    since = `${hhmm(ev.start_at_ms)}–${hhmm(ev.end_at_ms)}`;
    title = ev.title;
    meta = `还有 ${fmtSpan((ev.end_at_ms - now) / 60_000)}结束`;
    actions.push({ label: "记为专注", icon: <Play />, onClick: () => void startFocus({ event_id: ev.id }), primary: true, className: "act-start" });
  } else {
    stateLabel = "空闲";
    since = wall ?? (flow.today_events.some((e) => !e.all_day && e.end_at_ms > now) ? null : "今天没有别的固定安排了");
    const top = vm.queue[0];
    if (readOnly) {
      stateLabel = "此刻";
      title = "空闲";
    } else if (top) {
      kicker = "现在适合做";
      title = top.todo.title;
      titleAction = () => void startFocus({ todo_id: top.todo.id });
      meta = taskMeta(top.todo, top, flow.date, now).map((p, i) => (
        <span key={i} data-tone={p.tone}>{p.text}</span>
      ));
      actions.push({ label: "开始", icon: <Play />, onClick: () => void startFocus({ todo_id: top.todo.id }), primary: true, className: "act-start" });
      menu.push({ label: "编辑这件事", icon: <Pencil />, onSelect: () => openEditSheet(top.todo) });
    } else {
      title = "清单空了";
      meta = "助手添加的新事项会出现在这里。";
      actions.push({ label: "添加一件事", icon: <Plus />, onClick: () => openCreateSheet(), primary: true, className: "act-new" });
    }
  }

  return (
    <section className="now" data-mode={mode} data-over={over || undefined}>
      <div className="now-head">
        <span className="now-state"><i aria-hidden="true" />{stateLabel}</span>
        {since && <span className="now-since">{since}</span>}
        {!readOnly && menu.length > 0 && <MenuButton label="更多操作" items={menu} className="now-more" />}
      </div>
      {kicker && <p className="now-kicker">{kicker}</p>}
      {title && (
        <h1 className="now-title">
          {titleAction && !readOnly ? (
            <button type="button" className="now-title-btn" disabled={busy} onClick={titleAction}>{title}</button>
          ) : title}
        </h1>
      )}
      {clock && (
        clockAction && !readOnly ? (
          <button
            type="button"
            className="now-clock-btn"
            disabled={busy}
            onClick={clockAction}
            aria-label="轻点计时器，开始休息 5 分钟"
            title="轻点计时器开始休息 5 分钟 (R)"
          >
            <span className="now-clock" role="timer">{clock}</span>
            <span className="now-clock-hint" aria-hidden="true">
              <Cup />
              <span>轻点计时休息 5 分钟</span>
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
