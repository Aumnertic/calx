import { AnimatePresence, motion } from "motion/react";
import { useCal } from "../store";
import { actOnProposal } from "../actions";
import { eventTime, toEv } from "../time";
import { Check, Close, Inbox } from "./Icons";

export function ProposalStrip() {
  const flow = useCal((s) => s.flow);
  const readOnly = useCal((s) => s.readOnly);

  if (readOnly || !flow) return null;

  const events = flow.pending_proposals?.events ?? [];
  const todos = flow.pending_proposals?.todos ?? [];
  const total = events.length + todos.length;
  if (total === 0) return null;

  return (
    <section className="proposal-strip" aria-label="待确认提案">
      <div className="proposal-strip-head">
        <Inbox />
        <span>待确认提案</span>
        <em>{total}</em>
      </div>
      <div className="proposal-strip-items">
        <AnimatePresence initial={false}>
          {events.map((ev) => {
            const resolved = toEv(ev);
            return (
              <motion.div
                key={`ev-${ev.id}`}
                layout
                initial={{ opacity: 0, y: -4 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, scale: 0.96 }}
                className="proposal-card"
                data-category={ev.category}
              >
                <div className="proposal-card-body">
                  <span className="proposal-kind">日程提案</span>
                  <strong>{ev.title}</strong>
                  <small>{eventTime(resolved, true)}</small>
                </div>
                <div className="proposal-card-actions">
                  <button
                    type="button"
                    className="btn primary sm"
                    onClick={() => void actOnProposal("event", ev, "confirm")}
                  >
                    <Check />确认
                  </button>
                  <button
                    type="button"
                    className="btn ghost sm"
                    onClick={() => void actOnProposal("event", ev, "dismiss")}
                  >
                    <Close />忽略
                  </button>
                </div>
              </motion.div>
            );
          })}
          {todos.map((todo) => (
            <motion.div
              key={`todo-${todo.id}`}
              layout
              initial={{ opacity: 0, y: -4 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, scale: 0.96 }}
              className="proposal-card todo"
            >
              <div className="proposal-card-body">
                <span className="proposal-kind">待办提案</span>
                <strong>{todo.title}</strong>
                {todo.repeat_rule && <small>习惯 · {todo.repeat_rule}</small>}
              </div>
              <div className="proposal-card-actions">
                <button
                  type="button"
                  className="btn primary sm"
                  onClick={() => void actOnProposal("todo", todo, "confirm")}
                >
                  <Check />确认
                </button>
                <button
                  type="button"
                  className="btn ghost sm"
                  onClick={() => void actOnProposal("todo", todo, "dismiss")}
                >
                  <Close />忽略
                </button>
              </div>
            </motion.div>
          ))}
        </AnimatePresence>
      </div>
    </section>
  );
}
