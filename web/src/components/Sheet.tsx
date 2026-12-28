import { useEffect, type ReactNode } from "react";
import { AnimatePresence, motion } from "motion/react";
import { Close } from "./Icons";

/** Bottom sheet on phones, centred panel on desktop. */
export function Sheet({ open, title, onClose, children, className = "", labelId }: {
  open: boolean; title: ReactNode; onClose: () => void; children: ReactNode; className?: string; labelId: string;
}) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !e.defaultPrevented) {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          className="sheet-backdrop"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: 0.16 }}
          onPointerDown={(e) => { if (e.target === e.currentTarget) onClose(); }}
        >
          <motion.div
            className={`sheet ${className}`}
            role="dialog"
            aria-modal="true"
            aria-labelledby={labelId}
            initial={{ opacity: 0, y: 24 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: 16, transition: { duration: 0.12 } }}
            transition={{ type: "spring", stiffness: 460, damping: 36 }}
          >
            <header className="sheet-head">
              <h2 id={labelId}>{title}</h2>
              <button type="button" className="icon-btn" aria-label="关闭" onClick={onClose}><Close /></button>
            </header>
            <div className="sheet-body">{children}</div>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
