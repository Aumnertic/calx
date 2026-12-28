import { useState } from "react";
import { useCal } from "../store";
import { actOnProposal } from "../actions";
import { eventSpan, SIZE_WORD } from "../copy";
import { Sheet } from "./Sheet";

/** Header pill — only exists when an agent proposed something. Never pushes the hero down. */
export function ProposalPill() {
  const proposals = useCal((s) => s.flow?.pending_proposals);
  const readOnly = useCal((s) => s.readOnly);
  const [open, setOpen] = useState(false);
  const count = (proposals?.events.length ?? 0) + (proposals?.todos.length ?? 0);
  if (readOnly || !proposals) return null;
  if (count === 0 && !open) return null;

  return (
    <>
      {count > 0 && (
        <button type="button" className="proposal-pill" onClick={() => setOpen(true)}>
          <span className="pill"><i aria-hidden="true" />{count} 条新提议</span>
        </button>
      )}
      <Sheet open={open && count > 0} title="助手的提议" labelId="proposal-title" onClose={() => setOpen(false)} className="proposal-sheet">
        <p className="sheet-hint">收下后才会进入清单或日程。</p>
        <ul className="proposal-list">
          {proposals.todos.map((t) => (
            <li key={t.id} className="proposal">
              <div className="proposal-text">
                <span className="proposal-title">{t.title}</span>
                <span className="proposal-meta">待办 · {SIZE_WORD[(t.size ?? "short") as keyof typeof SIZE_WORD]}</span>
              </div>
              <button type="button" className="btn ghost sm" onClick={() => void actOnProposal("todo", t, "dismiss")}>忽略</button>
              <button type="button" className="btn primary sm" onClick={() => void actOnProposal("todo", t, "confirm")}>收下</button>
            </li>
          ))}
          {proposals.events.map((e) => (
            <li key={e.id} className="proposal">
              <div className="proposal-text">
                <span className="proposal-title">{e.title}</span>
                <span className="proposal-meta">日程 · {e.all_day ? "全天" : eventSpan(e)}</span>
              </div>
              <button type="button" className="btn ghost sm" onClick={() => void actOnProposal("event", e, "dismiss")}>忽略</button>
              <button type="button" className="btn primary sm" onClick={() => void actOnProposal("event", e, "confirm")}>收下</button>
            </li>
          ))}
        </ul>
      </Sheet>
    </>
  );
}
