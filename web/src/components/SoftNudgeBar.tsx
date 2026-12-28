import { useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { useCal } from "../store";
import { openTimeProfileSheet } from "../actions";
import { clock, durationLabel } from "../time";
import { Close, Sliders, Spark } from "./Icons";

export function SoftNudgeBar() {
  const flow = useCal((s) => s.flow);
  const readOnly = useCal((s) => s.readOnly);
  const [dismissedKey, setDismissedKey] = useState<string>("");

  if (!flow) return null;

  const { active_profile: profile, day_status: dayStatus, soft_nudge: nudge, current_session: session } = flow;
  const dayChip = dayStatus.is_off_day
    ? dayStatus.holiday_name
      ? `休息日 · ${dayStatus.holiday_name}`
      : "休息日"
    : dayStatus.holiday_name
    ? `工作日 · ${dayStatus.holiday_name}`
    : "工作日";

  const timeRange =
    profile.is_fallback && profile.start_min === 0 && profile.end_min === 1440
      ? "全天兜底"
      : `${clock(profile.start_min)}–${profile.end_min === 1440 ? "24:00" : clock(profile.end_min)}`;

  const nudgeKey = `${session?.id ?? "none"}:${profile.id}`;
  const showNudge = Boolean(
    nudge.window_changed_since_session_start && nudge.message && dismissedKey !== nudgeKey,
  );

  return (
    <div className="soft-nudge-wrap">
      <div className="profile-bar" aria-label="当前能量时段">
        <div className="profile-bar-main">
          <span className="profile-badge" data-fallback={profile.is_fallback || undefined}>
            <Spark />
            <strong>{profile.name}</strong>
            <span className="profile-range">{timeRange}</span>
          </span>
          <span className="day-type-chip" data-off={dayStatus.is_off_day || undefined}>
            {dayChip}
          </span>
          {nudge.next_window && (
            <span className="next-window-hint">
              下一时段 · {nudge.next_window.name} {clock(nudge.next_window.start_min)}
              {nudge.next_window.starts_in_mins > 0 && `（${durationLabel(nudge.next_window.starts_in_mins)}后）`}
            </span>
          )}
        </div>
        {!readOnly && (
          <button
            type="button"
            className="profile-settings-btn"
            onClick={() => void openTimeProfileSheet()}
            title="时段权重、外观主题与只读共享链接"
            aria-label="时段与外观设置"
          >
            <Sliders />
            <span>时段与外观</span>
          </button>
        )}
      </div>

      <AnimatePresence initial={false}>
        {showNudge && (
          <motion.div
            key={nudgeKey}
            className="soft-nudge-pill"
            role="status"
            initial={{ opacity: 0, y: -6, height: 0 }}
            animate={{ opacity: 1, y: 0, height: "auto" }}
            exit={{ opacity: 0, y: -4, height: 0 }}
            transition={{ duration: 0.2 }}
          >
            <div className="soft-nudge-inner">
              <span className="soft-nudge-dot" aria-hidden="true" />
              <p>{nudge.message}</p>
              <button
                type="button"
                className="icon-btn sm"
                aria-label="忽略时段提醒"
                onClick={() => setDismissedKey(nudgeKey)}
              >
                <Close />
              </button>
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}
