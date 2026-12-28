import { useSyncExternalStore } from "react";
import { getState, useCal } from "../store";
import { logout, openCreateSheet, openSettings } from "../actions";
import { dayLabel, weekdayLabel } from "../time";
import { getSavedThemeMode, subscribeTheme, toggleThemeMode } from "../theme";
import { Exit, Eye, Moon, Plus, Sliders, Sun } from "./Icons";
import { MenuButton } from "./Menu";
import { ProposalPill } from "./Proposals";

export function Header() {
  const flow = useCal((s) => s.flow);
  const readOnly = useCal((s) => s.readOnly);
  const ready = useCal((s) => s.ready);
  const connection = useCal((s) => s.connection);
  const authenticated = useCal((s) => s.authenticated);
  const theme = useSyncExternalStore(subscribeTheme, getSavedThemeMode);

  const date = flow?.date;
  const day = flow?.day_status;
  const dayNote = day?.holiday_name ?? (day?.is_off_day ? "休息日" : null);

  return (
    <header className="top">
      <div className="top-date">
        {date ? (
          <>
            <strong>{dayLabel(date).replace(/ /g, "")} {weekdayLabel(date)}</strong>
            {dayNote && <span className="top-sub">{dayNote}</span>}
          </>
        ) : (
          <strong>calx</strong>
        )}
      </div>
      <div className="top-right">
        {ready && connection !== "online" && (
          <span className="pill warn conn" role="status">{connection === "retry" ? "正在重连…" : "离线 · 可能不是最新"}</span>
        )}
        {readOnly ? (
          <span className="pill readonly-pill"><Eye />只读</span>
        ) : (
          <>
            <ProposalPill />
            <button type="button" className="icon-btn" aria-label="添加一件事 (N)" title="添加一件事 (N)" disabled={!authenticated} onClick={() => openCreateSheet()}>
              <Plus />
            </button>
            <MenuButton
              label="菜单"
              className="top-menu"
              items={[
                { label: "设置", icon: <Sliders />, onSelect: () => void openSettings() },
                {
                  label: theme === "light" ? "切换到暗色" : "切换到亮色",
                  icon: theme === "light" ? <Moon /> : <Sun />,
                  onSelect: toggleThemeMode,
                },
                {
                  label: "退出登录",
                  icon: <Exit />,
                  onSelect: () => { if (getState().authenticated && confirm("退出当前登录？")) void logout(); },
                },
              ]}
            />
          </>
        )}
      </div>
    </header>
  );
}
