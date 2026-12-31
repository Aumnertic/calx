import { useSyncExternalStore } from "react";
import { getState, useCal } from "../store";
import { logout, openCreateSheet, openSettings, toggleHelp, toggleUpcoming } from "../actions";
import { dayLabel, weekdayLabel } from "../time";
import { getSavedThemeMode, subscribeTheme, toggleThemeMode } from "../theme";
import { Calendar, Exit, Eye, Help, Moon, Plus, Sliders, Sun } from "./Icons";
import { MenuButton } from "./Menu";
import { ProposalPill } from "./Proposals";

export function Header() {
  const flow = useCal((s) => s.flow);
  const readOnly = useCal((s) => s.readOnly);
  const ready = useCal((s) => s.ready);
  const connection = useCal((s) => s.connection);
  const authenticated = useCal((s) => s.authenticated);
  const upcomingOpen = useCal((s) => s.upcomingOpen);
  const helpOpen = useCal((s) => s.helpOpen);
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
            <button
              type="button"
              className="top-upcoming"
              aria-label="近期日程与截止"
              aria-expanded={upcomingOpen}
              data-active={upcomingOpen || undefined}
              title="近期日程与截止"
              disabled={!authenticated}
              onClick={toggleUpcoming}
            >
              <Calendar />
              <span>近期</span>
            </button>
            <button
              type="button"
              className="icon-btn top-theme"
              aria-label={theme === "light" ? "切换到暗色模式" : "切换到亮色模式"}
              title={theme === "light" ? "切换到暗色模式" : "切换到亮色模式"}
              onClick={toggleThemeMode}
            >
              {theme === "light" ? <Moon /> : <Sun />}
            </button>
            <button
              type="button"
              className="icon-btn top-help"
              aria-label="使用说明 (?)"
              aria-expanded={helpOpen}
              data-active={helpOpen || undefined}
              title="使用说明 (?)"
              onClick={toggleHelp}
            >
              <Help />
            </button>
            <button type="button" className="icon-btn" aria-label="添加一件事 (N)" title="添加一件事 (N)" disabled={!authenticated} onClick={() => openCreateSheet()}>
              <Plus />
            </button>
            <MenuButton
              label="菜单"
              className="top-menu"
              items={[
                { label: "设置", icon: <Sliders />, onSelect: () => void openSettings() },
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
