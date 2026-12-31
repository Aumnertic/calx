import { useId, useState } from "react";
import { useCal } from "../store";
import {
  completeTodo, deleteTodo, markHabitDone, markHabitSkip, openEditSheet, reopenTodo, startFocus, switchToFree,
} from "../actions";
import { buildModel } from "../model";
import { deferNote, taskMeta, type TaskMetaPart } from "../copy";
import type { ActiveTimeProfile, FlowSnapshot, RankedTodo, Todo } from "../types";
import { Check, Chevron, Pencil, Reopen, Skip, Trash } from "./Icons";
import { MenuButton, useServerNow, type MenuItem } from "./Menu";
import { deferMenuEntries } from "./deferMenu";
import "../queue.css";

/** Why the order looks the way it does, in one phrase. */
function windowHint(p: ActiveTimeProfile) {
  if (p.w_size_long >= 1 || p.w_diff_hard >= 0.8) return "适合攻克困难的";
  if (p.w_size_short >= 1 || p.w_diff_easy >= 1) return "先清简单的";
  return "按轻重缓急";
}

function moreLabel(tailCount: number, doneCount: number, skippedCount: number, deferredCount: number): string {
  const parkedParts: string[] = [];
  if (deferredCount > 0) parkedParts.push(`已推迟 ${deferredCount}`);
  if (doneCount > 0) parkedParts.push(`今天已做 ${doneCount}`);
  if (skippedCount > 0) parkedParts.push(`跳过 ${skippedCount}`);
  if (tailCount > 0) {
    return parkedParts.length > 0
      ? `其余 ${tailCount} 件 · ${parkedParts.join(" · ")}`
      : `其余 ${tailCount} 件`;
  }
  return parkedParts.join(" · ");
}

function parkedHeading(doneCount: number, skippedCount: number, deferredCount: number): string {
  const parts: string[] = [];
  if (deferredCount > 0) parts.push(`已推迟 ${deferredCount}`);
  if (doneCount > 0) parts.push(`今天已做 ${doneCount}`);
  if (skippedCount > 0) parts.push(`跳过 ${skippedCount}`);
  return parts.join(" · ");
}

function rowMenu(todo: Todo, flow: FlowSnapshot, now: number): MenuItem[] {
  const items: MenuItem[] = [{ label: "编辑", icon: <Pencil />, onSelect: () => openEditSheet(todo) }];
  if (todo.status === "todo") {
    items.push(...deferMenuEntries(todo, flow.date, now, flow.timezone));
  }
  if (todo.repeat_rule) {
    if (todo.daily_done_date === flow.date) items.push({ label: "撤销今天做过", icon: <Reopen />, onSelect: () => void markHabitDone(todo, false) });
    else items.push({ label: "今天做过了", icon: <Check />, onSelect: () => void markHabitDone(todo) });
    if (todo.daily_skipped_date === flow.date) items.push({ label: "放回今天", icon: <Reopen />, onSelect: () => void markHabitSkip(todo, false) });
    else if (todo.daily_done_date !== flow.date) items.push({ label: "今天跳过", icon: <Skip />, onSelect: () => void markHabitSkip(todo) });
  } else if (todo.status === "done") {
    items.push({ label: "重新打开", icon: <Reopen />, onSelect: () => void reopenTodo(todo) });
  } else {
    items.push({ label: "完成", icon: <Check />, onSelect: () => void completeTodo(todo) });
  }
  items.push({ label: "删除", icon: <Trash />, tone: "danger", onSelect: () => deleteTodo(todo) });
  return items;
}

function Row({ todo, ranked, flow, now, quiet, note, action, rank }: {
  todo: Todo; ranked: RankedTodo | null; flow: FlowSnapshot; now: number; quiet?: boolean; note?: string; action: string; rank?: number;
}) {
  const busy = useCal((s) => s.flowBusy);
  const pending = useCal((s) => s.pending);
  const meta: TaskMetaPart[] = quiet ? (note ? [{ text: note }] : []) : taskMeta(todo, ranked, flow.date, now);
  const completedOneOff = !todo.repeat_rule && todo.status === "done";
  const starting = !completedOneOff && busy && pending?.todoId === todo.id;

  const content = (
    <>
      {rank !== undefined && (
        <span className="row-rank" data-rank={rank}>
          {rank}
        </span>
      )}
      <span className="row-text">
        <span className="row-title">{todo.title}</span>
        {meta.length > 0 && (
          <span className="row-meta">
            {meta.map((p, i) => (
              <span key={i} data-tone={p.tone}>
                {p.inferred ? (
                  <span
                    className="row-meta-inferred"
                    data-inferred="true"
                    title="助手根据描述推测，编辑时可确认或修改"
                  >
                    {p.text}
                  </span>
                ) : (
                  p.text
                )}
              </span>
            ))}
          </span>
        )}
      </span>
    </>
  );

  return (
    <li className="row" data-quiet={quiet || undefined} data-done={completedOneOff || undefined} data-starting={starting || undefined}>
      {completedOneOff ? (
        <div
          className="row-main"
          aria-label={`${todo.title}，${note ?? "今天已完成"}`}
          style={{ cursor: "default", background: "transparent", transform: "none" }}
        >
          {content}
        </div>
      ) : (
        <button
          type="button"
          className="row-main"
          disabled={busy}
          onClick={() => void startFocus({ todo_id: todo.id })}
          aria-label={`${action}：${todo.title}`}
        >
          {content}
        </button>
      )}
      <MenuButton label={`「${todo.title}」的更多操作`} items={rowMenu(todo, flow, now)} className="row-more" />
    </li>
  );
}

function FreeSwitchRow({ solo }: { solo: boolean }) {
  const busy = useCal((s) => s.flowBusy);
  const pending = useCal((s) => s.pending);
  const starting = busy && pending?.kind === "free";
  return (
    <div className="q-free" data-solo={solo || undefined} data-starting={starting || undefined}>
      <button
        type="button"
        className="q-free-btn"
        disabled={busy}
        onClick={() => void switchToFree()}
        aria-label="切换：自由时间 · 切到自由计时"
      >
        <span className="q-free-lead" aria-hidden="true">
          <span className="q-free-dot" />
        </span>
        <span className="row-text q-free-text">
          <span className="q-free-title">自由时间</span>
          <span className="q-free-meta">切到自由计时</span>
        </span>
      </button>
    </div>
  );
}

export function Queue({ flow }: { flow: FlowSnapshot }) {
  const hidden = useCal((s) => s.hidden);
  const now = useServerNow(30_000);
  const [expanded, setExpanded] = useState(false);
  const extraId = useId();
  const vm = buildModel(flow, hidden, now);
  const { mode, queue } = vm;

  // Always show the Top 4 ranked candidates from queue[0] so the user chooses based on real energy/mood.
  const offset = 0;
  const shown = 4;
  const head = queue.slice(offset, offset + shown);
  const tail = queue.slice(offset + shown);
  const hide = new Set(hidden);
  const doneToday = flow.completed_today.filter((t) => !hide.has(t.id));
  const skippedToday = flow.skipped_today.filter((t) => !hide.has(t.id));
  const deferredItems = (flow.deferred ?? []).filter((t) => !hide.has(t.id));
  const parked = doneToday.length + skippedToday.length + deferredItems.length;
  const hasMore = tail.length > 0 || parked > 0;

  const switching = mode === "working" || mode === "resting";
  const showFreeRow = switching;

  if (head.length === 0 && parked === 0 && !showFreeRow) return null;

  const title = switching ? "切换到" : "选一件开始";
  const action = switching ? "切换" : "开始";
  const profileLabel = flow.active_profile.is_fallback
    ? "按轻重缓急"
    : `${flow.active_profile.name} · ${windowHint(flow.active_profile)}`;
  const hiddenCount = tail.length + parked;

  return (
    <section className="queue switch-queue" aria-label={title}>
      <header className="sec-head">
        <h2>
          {hasMore ? (
            <button
              type="button"
              className="sec-toggle"
              aria-expanded={expanded}
              aria-controls={extraId}
              title={expanded ? "收起至前 4 件" : `展开全部（还有 ${hiddenCount} 项）`}
              onClick={() => setExpanded((v) => !v)}
            >
              <Chevron className="sec-chevron" data-open={expanded || undefined} />
              <span>{title}</span>
              <span className="sec-count">
                {expanded ? "全部" : head.length > 0 ? `前 ${head.length} 件` : `已收纳 ${parked}`}
              </span>
            </button>
          ) : (
            title
          )}
        </h2>
        <span className="sec-aside">{profileLabel}</span>
      </header>

      <div id={extraId}>
        {head.length > 0 && (
          <ul className="rows" data-has-free={showFreeRow || undefined}>
            {head.map((r, i) => (
              <Row key={r.todo.id} todo={r.todo} ranked={r} flow={flow} now={now} action={action} rank={i + 1} />
            ))}
            {expanded && tail.map((r, i) => (
              <Row key={r.todo.id} todo={r.todo} ranked={r} flow={flow} now={now} action={action} rank={head.length + i + 1} />
            ))}
          </ul>
        )}
        {showFreeRow && <FreeSwitchRow solo={head.length === 0} />}
        {expanded && parked > 0 && (
          <>
            <h3 className="sub-head">{parkedHeading(doneToday.length, skippedToday.length, deferredItems.length)}</h3>
            <ul className="rows">
              {deferredItems.map((t) => (
                <Row
                  key={t.id}
                  todo={t}
                  ranked={null}
                  flow={flow}
                  now={now}
                  quiet
                  note={t.deferred_until_ms != null ? deferNote(t.deferred_until_ms, flow.date) : "已推迟"}
                  action={action}
                />
              ))}
              {doneToday.map((t) => (
                <Row
                  key={t.id}
                  todo={t}
                  ranked={null}
                  flow={flow}
                  now={now}
                  quiet
                  note={t.repeat_rule ? "今天做过了" : "今天已完成"}
                  action={action}
                />
              ))}
              {skippedToday.map((t) => (
                <Row
                  key={t.id}
                  todo={t}
                  ranked={null}
                  flow={flow}
                  now={now}
                  quiet
                  note="今天已跳过"
                  action={action}
                />
              ))}
            </ul>
          </>
        )}
        {hasMore && (
          <button
            type="button"
            className="more-link"
            aria-expanded={expanded}
            onClick={() => setExpanded((v) => !v)}
          >
            {expanded ? "收起至前 4 件" : moreLabel(tail.length, doneToday.length, skippedToday.length, deferredItems.length)}
            <Chevron data-open={expanded || undefined} />
          </button>
        )}
      </div>
    </section>
  );
}
