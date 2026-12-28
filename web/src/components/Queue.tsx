import { useState } from "react";
import { useCal } from "../store";
import {
  completeTodo, deleteTodo, markHabitDone, markHabitSkip, openEditSheet, startFocus,
} from "../actions";
import { buildModel } from "../model";
import { taskMeta } from "../copy";
import type { ActiveTimeProfile, FlowSnapshot, RankedTodo, Todo } from "../types";
import { Check, Chevron, Pencil, Reopen, Skip, Trash } from "./Icons";
import { MenuButton, useServerNow, type MenuItem } from "./Menu";

/** Why the order looks the way it does, in one phrase. */
function windowHint(p: ActiveTimeProfile) {
  if (p.w_size_long >= 1 || p.w_diff_hard >= 0.8) return "适合啃难的";
  if (p.w_size_short >= 1 || p.w_diff_easy >= 1) return "先清轻松的";
  return "按轻重缓急";
}

function rowMenu(todo: Todo, date: string): MenuItem[] {
  const items: MenuItem[] = [{ label: "编辑", icon: <Pencil />, onSelect: () => openEditSheet(todo) }];
  if (todo.repeat_rule) {
    if (todo.daily_done_date === date) items.push({ label: "撤销今天做过", icon: <Reopen />, onSelect: () => void markHabitDone(todo, false) });
    else items.push({ label: "今天做过了", icon: <Check />, onSelect: () => void markHabitDone(todo) });
    if (todo.daily_skipped_date === date) items.push({ label: "放回今天", icon: <Reopen />, onSelect: () => void markHabitSkip(todo, false) });
    else if (todo.daily_done_date !== date) items.push({ label: "今天跳过", icon: <Skip />, onSelect: () => void markHabitSkip(todo) });
  } else {
    items.push({ label: "完成", icon: <Check />, onSelect: () => void completeTodo(todo) });
  }
  items.push({ label: "删除", icon: <Trash />, tone: "danger", onSelect: () => deleteTodo(todo) });
  return items;
}

function Row({ todo, ranked, flow, now, quiet, note, action = "开始" }: {
  todo: Todo; ranked: RankedTodo | null; flow: FlowSnapshot; now: number; quiet?: boolean; note?: string; action?: string;
}) {
  const busy = useCal((s) => s.flowBusy);
  const pending = useCal((s) => s.pending);
  const meta: { text: string; tone?: "warm" }[] = quiet ? (note ? [{ text: note }] : []) : taskMeta(todo, ranked, flow.date, now);
  const starting = busy && pending?.todoId === todo.id;
  return (
    <li className="row" data-quiet={quiet || undefined} data-starting={starting || undefined}>
      <button type="button" className="row-main" disabled={busy} onClick={() => void startFocus({ todo_id: todo.id })}
        aria-label={`${action}：${todo.title}`}>
        <span className="row-text">
          <span className="row-title">{todo.title}</span>
          {meta.length > 0 && (
            <span className="row-meta">{meta.map((p, i) => <span key={i} data-tone={p.tone}>{p.text}</span>)}</span>
          )}
        </span>
        <span className="row-action" aria-hidden="true">{action}</span>
      </button>
      <MenuButton label={`「${todo.title}」的更多操作`} items={rowMenu(todo, flow.date)} className="row-more" />
    </li>
  );
}

export function Queue({ flow }: { flow: FlowSnapshot }) {
  const hidden = useCal((s) => s.hidden);
  const now = useServerNow(30_000);
  const [expanded, setExpanded] = useState(false);
  const vm = buildModel(flow, hidden);
  const { mode, queue } = vm;

  // In free mode the #1 suggestion is already the hero.
  const offset = mode === "free" && queue.length > 0 ? 1 : 0;
  const shown = mode === "free" ? 2 : 1;
  const head = queue.slice(offset, offset + shown);
  const tail = queue.slice(offset + shown);
  const hide = new Set(hidden);
  const doneToday = flow.completed_today.filter((t) => !hide.has(t.id));
  const skippedToday = flow.skipped_today.filter((t) => !hide.has(t.id));
  const parked = doneToday.length + skippedToday.length;

  if (head.length === 0 && parked === 0) return null;

  const title = mode === "free" ? "也可以" : "下一件";
  const switching = mode === "working" || mode === "resting";

  return (
    <section className="queue" aria-label="接下来">
      <header className="sec-head">
        <h2>{title}</h2>
        <span className="sec-aside">{flow.active_profile.is_fallback ? "按轻重缓急" : `${flow.active_profile.name} · ${windowHint(flow.active_profile)}`}</span>
      </header>
      <ul className="rows">
        {head.map((r) => <Row key={r.todo.id} todo={r.todo} ranked={r} flow={flow} now={now} action={switching ? "切换" : undefined} />)}
        {expanded && tail.map((r) => <Row key={r.todo.id} todo={r.todo} ranked={r} flow={flow} now={now} action={switching ? "切换" : undefined} />)}
      </ul>
      {expanded && parked > 0 && (
        <>
          <h3 className="sub-head">今天已做 {doneToday.length} · 跳过 {skippedToday.length}</h3>
          <ul className="rows">
            {doneToday.map((t) => <Row key={t.id} todo={t} ranked={null} flow={flow} now={now} quiet note="今天做过了" />)}
            {skippedToday.map((t) => <Row key={t.id} todo={t} ranked={null} flow={flow} now={now} quiet note="今天已跳过" />)}
          </ul>
        </>
      )}
      {(tail.length > 0 || parked > 0) && (
        <button type="button" className="more-link" aria-expanded={expanded} onClick={() => setExpanded((v) => !v)}>
          {expanded ? "收起" : tail.length > 0 ? `其余 ${tail.length} 件${parked ? ` · 今天已做 ${doneToday.length}` : ""}` : `今天已做 ${doneToday.length} · 跳过 ${skippedToday.length}`}
          <Chevron data-open={expanded || undefined} />
        </button>
      )}
    </section>
  );
}
