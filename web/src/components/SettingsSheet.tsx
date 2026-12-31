import { useEffect, useState, useSyncExternalStore } from "react";
import { useCal } from "../store";
import { closeSettings, saveFlowSettings, saveTimeProfiles, toast } from "../actions";
import { Sheet } from "./Sheet";
import { clock } from "../time";
import {
  applyTheme,
  getSavedCustomCSS,
  getSavedThemeMode,
  renderPaletteCSS,
  resetCustomThemeCSS,
  saveCustomThemeCSS,
  setThemeMode,
  subscribeTheme,
  THEME_PRESETS,
  type ThemeMode,
} from "../theme";
import type { FlowSettings, TimeProfile, TimeProfileDayType, TimeProfileInput } from "../types";
import {
  ArrowUpRight,
  Check,
  Clock,
  Link,
  Copy,
  Moon,
  Palette,
  Plus,
  Reopen,
  Sliders,
  Sun,
  Trash,
} from "./Icons";

type SheetTab = "profiles" | "automation" | "appearance" | "share";

interface DraftRow {
  key: string;
  id?: string;
  name: string;
  start: string;
  end: string;
  w_important: number;
  w_urgent: number;
  w_size_short: number;
  w_size_medium: number;
  w_size_long: number;
  w_diff_easy: number;
  w_diff_hard: number;
}

const PRESETS: Record<
  string,
  Pick<
    DraftRow,
    "w_important" | "w_urgent" | "w_size_short" | "w_size_medium" | "w_size_long" | "w_diff_easy" | "w_diff_hard"
  >
> = {
  deep: { w_important: 2.2, w_urgent: 1.6, w_size_short: -0.3, w_size_medium: 0.5, w_size_long: 1.4, w_diff_easy: -0.2, w_diff_hard: 1.3 },
  balanced: { w_important: 1.8, w_urgent: 2.0, w_size_short: 0.1, w_size_medium: 1.0, w_size_long: 0.6, w_diff_easy: 0.2, w_diff_hard: 0.6 },
  light: { w_important: 0.9, w_urgent: 2.0, w_size_short: 1.5, w_size_medium: 0.2, w_size_long: -1.2, w_diff_easy: 1.4, w_diff_hard: -1.2 },
};

function toMin(hhmm: string): number | null {
  const m = hhmm.trim().match(/^(\d{1,2}):(\d{2})$/);
  if (!m) return null;
  const h = Number(m[1]);
  const min = Number(m[2]);
  if (h === 24 && min === 0) return 1440;
  if (h < 0 || h > 23 || min < 0 || min > 59) return null;
  return h * 60 + min;
}

function fromMin(min: number): string {
  if (min >= 1440) return "24:00";
  return clock(Math.max(0, min));
}

function toBedtimeMin(hhmm: string): number | null {
  const m = hhmm.trim().match(/^(\d{1,2}):(\d{2})$/);
  if (!m) return null;
  const h = Number(m[1]);
  const min = Number(m[2]);
  if (h < 0 || h > 23 || min < 0 || min > 59) return null;
  return h * 60 + min;
}

function minsToHoursInput(mins: number): string {
  const hours = mins / 60;
  return Number.isInteger(hours) ? String(hours) : String(Number(hours.toFixed(2)));
}

function formatHoursHint(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return "需在 1 – 720 小时之间";
  const hours = Number(trimmed);
  if (!Number.isFinite(hours) || hours < 1 || hours > 720) return "需在 1 – 720 小时之间";
  const rounded = Number(hours.toFixed(1));
  if (rounded >= 24) {
    const days = rounded / 24;
    const dayStr = Number.isInteger(days) ? String(days) : String(Number(days.toFixed(1)));
    return `${rounded} 小时（${dayStr} 天）`;
  }
  return `${rounded} 小时`;
}

function parseHoursToMins(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  const hours = Number(trimmed);
  if (!Number.isFinite(hours)) return null;
  const mins = Math.round(hours * 60);
  if (mins < 60 || mins > 43200) return null;
  return mins;
}

function parseBoundedInt(raw: string, min: number, max: number): number | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  const n = Number(trimmed);
  if (!Number.isFinite(n) || !Number.isInteger(n) || n < min || n > max) return null;
  return n;
}

interface AutomationDraft {
  auto_urgent_enabled: boolean;
  short_hours: string;
  medium_hours: string;
  long_hours: string;
  auto_sleep_enabled: boolean;
  expected_bedtime: string;
  lie_in_bed_mins: string;
  min_sleep_screen_off_mins: string;
  alarm_snooze_filter_mins: string;
}

function toAutomationDraft(settings: FlowSettings): AutomationDraft {
  return {
    auto_urgent_enabled: settings.auto_urgent_enabled,
    short_hours: minsToHoursInput(settings.auto_urgent_short_mins),
    medium_hours: minsToHoursInput(settings.auto_urgent_medium_mins),
    long_hours: minsToHoursInput(settings.auto_urgent_long_mins),
    auto_sleep_enabled: settings.auto_sleep_enabled,
    expected_bedtime: clock(Math.max(0, Math.min(1439, settings.expected_bedtime_min))),
    lie_in_bed_mins: String(settings.lie_in_bed_mins),
    min_sleep_screen_off_mins: String(settings.min_sleep_screen_off_mins),
    alarm_snooze_filter_mins: String(settings.alarm_snooze_filter_mins),
  };
}

function ToggleSwitch({
  id,
  checked,
  label,
  onChange,
}: {
  id: string;
  checked: boolean;
  label: string;
  onChange: (next: boolean) => void;
}) {
  return (
    <button
      id={id}
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      className="switch"
      onClick={() => onChange(!checked)}
    >
      <span className="switch-thumb" aria-hidden="true" />
    </button>
  );
}

function AutomationSection() {
  const flowSettings = useCal((s) => s.flowSettings);
  const [draft, setDraft] = useState<AutomationDraft | null>(() =>
    flowSettings ? toAutomationDraft(flowSettings) : null,
  );
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!flowSettings) return;
    setDraft(toAutomationDraft(flowSettings));
    setError(null);
  }, [flowSettings]);

  const patch = (next: Partial<AutomationDraft>) => {
    setDraft((prev) => (prev ? { ...prev, ...next } : prev));
    setError(null);
  };

  const handleSave = async () => {
    if (!draft) return;
    setError(null);

    const shortMins = parseHoursToMins(draft.short_hours);
    if (shortMins === null) {
      setError("「分钟级」提前加急时长需在 1 到 720 小时（30 天）之间。");
      return;
    }
    const mediumMins = parseHoursToMins(draft.medium_hours);
    if (mediumMins === null) {
      setError("「小时级」提前加急时长需在 1 到 720 小时（30 天）之间。");
      return;
    }
    const longMins = parseHoursToMins(draft.long_hours);
    if (longMins === null) {
      setError("「天级」提前加急时长需在 1 到 720 小时（30 天）之间。");
      return;
    }
    const bedtimeMin = toBedtimeMin(draft.expected_bedtime);
    if (bedtimeMin === null) {
      setError("期望睡觉时间格式请使用 HH:MM（00:00 – 23:59）。");
      return;
    }
    const lieInBedMins = parseBoundedInt(draft.lie_in_bed_mins, 0, 120);
    if (lieInBedMins === null) {
      setError("躺床入睡时长需为 0 到 120 之间的整数分钟。");
      return;
    }
    const minScreenOffMins = parseBoundedInt(draft.min_sleep_screen_off_mins, 15, 720);
    if (minScreenOffMins === null) {
      setError("最短息屏判定需为 15 到 720 之间的整数分钟。");
      return;
    }
    if (lieInBedMins >= minScreenOffMins) {
      setError("躺床入睡时长需小于最短息屏判定时长。");
      return;
    }
    const alarmSnoozeMins = parseBoundedInt(draft.alarm_snooze_filter_mins, 0, 120);
    if (alarmSnoozeMins === null) {
      setError("闹钟回笼觉过滤窗口需为 0 到 120 之间的整数分钟。");
      return;
    }

    setSaving(true);
    const err = await saveFlowSettings({
      auto_urgent_enabled: draft.auto_urgent_enabled,
      auto_urgent_short_mins: shortMins,
      auto_urgent_medium_mins: mediumMins,
      auto_urgent_long_mins: longMins,
      auto_sleep_enabled: draft.auto_sleep_enabled,
      expected_bedtime_min: bedtimeMin,
      lie_in_bed_mins: lieInBedMins,
      min_sleep_screen_off_mins: minScreenOffMins,
      alarm_snooze_filter_mins: alarmSnoozeMins,
    });
    setSaving(false);
    if (err) setError(err);
  };

  if (!draft) {
    return (
      <section className="tp-section">
        <p className="tp-loading">正在读取…</p>
      </section>
    );
  }

  return (
    <section className="tp-section auto-section">
      <div className="auto-card">
        <div className="auto-card-head">
          <div className="auto-card-title-wrap">
            <label htmlFor="toggle-auto-urgent" className="auto-card-title">
              临近截止自动加急
            </label>
            <p className="auto-card-desc">
              仅在排序时动态生效，不会修改任务本身保存的手动紧急标记；关闭后只按手动勾选的紧急状态排序。
            </p>
          </div>
          <ToggleSwitch
            id="toggle-auto-urgent"
            checked={draft.auto_urgent_enabled}
            label="临近截止自动加急"
            onChange={(next) => patch({ auto_urgent_enabled: next })}
          />
        </div>

        <div className="auto-urgent-grid" data-disabled={!draft.auto_urgent_enabled || undefined}>
          {(
            [
              ["short_hours", "分钟级", "auto-urgent-short", "24"],
              ["medium_hours", "小时级", "auto-urgent-medium", "24"],
              ["long_hours", "天级", "auto-urgent-long", "48"],
            ] as const
          ).map(([field, label, inputId, placeholder]) => (
            <div key={field} className="auto-field">
              <div className="auto-field-meta">
                <label htmlFor={inputId} className="auto-field-label">
                  {label}
                </label>
                <span className="auto-field-hint">{formatHoursHint(draft[field])}</span>
              </div>
              <div className="auto-input-unit">
                <input
                  id={inputId}
                  type="number"
                  step="1"
                  min="1"
                  max="720"
                  inputMode="decimal"
                  disabled={!draft.auto_urgent_enabled}
                  value={draft[field]}
                  placeholder={placeholder}
                  onChange={(e) => patch({ [field]: e.target.value })}
                />
                <span>小时</span>
              </div>
            </div>
          ))}
        </div>
      </div>

      <div className="auto-card">
        <div className="auto-card-head">
          <div className="auto-card-title-wrap">
            <label htmlFor="toggle-auto-sleep" className="auto-card-title">
              手机端自动记录睡眠
            </label>
            <p className="auto-card-desc">
              睡眠时长 = 总息屏时长 − 躺床时间，自动过滤期望睡觉前后的正常息屏及闹钟回笼觉。
            </p>
          </div>
          <ToggleSwitch
            id="toggle-auto-sleep"
            checked={draft.auto_sleep_enabled}
            label="手机端自动记录睡眠"
            onChange={(next) => patch({ auto_sleep_enabled: next })}
          />
        </div>

        <div className="auto-sleep-grid" data-disabled={!draft.auto_sleep_enabled || undefined}>
          <div className="auto-field">
            <label htmlFor="auto-bedtime" className="auto-field-label">
              期望睡觉时间
            </label>
            <div className="auto-input-unit">
              <input
                id="auto-bedtime"
                type="text"
                inputMode="numeric"
                maxLength={5}
                disabled={!draft.auto_sleep_enabled}
                value={draft.expected_bedtime}
                placeholder="23:00"
                onChange={(e) => patch({ expected_bedtime: e.target.value })}
              />
            </div>
            <span className="auto-field-hint">24 小时制 HH:MM，默认 23:00</span>
          </div>

          <div className="auto-field">
            <label htmlFor="auto-lie-in-bed" className="auto-field-label">
              躺床入睡时长
            </label>
            <div className="auto-input-unit">
              <input
                id="auto-lie-in-bed"
                type="number"
                step="1"
                min="0"
                max="120"
                inputMode="numeric"
                disabled={!draft.auto_sleep_enabled}
                value={draft.lie_in_bed_mins}
                placeholder="15"
                onChange={(e) => patch({ lie_in_bed_mins: e.target.value })}
              />
              <span>分钟</span>
            </div>
            <span className="auto-field-hint">从息屏中扣除，默认 15 分钟</span>
          </div>

          <div className="auto-field">
            <label htmlFor="auto-min-screen-off" className="auto-field-label">
              最短息屏判定
            </label>
            <div className="auto-input-unit">
              <input
                id="auto-min-screen-off"
                type="number"
                step="5"
                min="15"
                max="720"
                inputMode="numeric"
                disabled={!draft.auto_sleep_enabled}
                value={draft.min_sleep_screen_off_mins}
                placeholder="60"
                onChange={(e) => patch({ min_sleep_screen_off_mins: e.target.value })}
              />
              <span>分钟</span>
            </div>
            <span className="auto-field-hint">低于此时长不计入睡眠</span>
          </div>

          <div className="auto-field">
            <label htmlFor="auto-snooze-filter" className="auto-field-label">
              闹钟回笼觉过滤窗口
            </label>
            <div className="auto-input-unit">
              <input
                id="auto-snooze-filter"
                type="number"
                step="5"
                min="0"
                max="120"
                inputMode="numeric"
                disabled={!draft.auto_sleep_enabled}
                value={draft.alarm_snooze_filter_mins}
                placeholder="20"
                onChange={(e) => patch({ alarm_snooze_filter_mins: e.target.value })}
              />
              <span>分钟</span>
            </div>
            <span className="auto-field-hint">闹钟后短时亮屏再睡自动合并</span>
          </div>
        </div>
      </div>

      {error && <p className="form-error" role="alert">{error}</p>}

      <div className="tp-save-row">
        <button
          type="button"
          className="btn primary"
          disabled={saving}
          onClick={() => void handleSave()}
        >
          {saving ? "保存中…" : "保存自动化设置"}
        </button>
      </div>
    </section>
  );
}

function toDraftRows(profiles: TimeProfile[]): DraftRow[] {
  return [...profiles]
    .sort((a, b) => a.start_min - b.start_min)
    .map((p, i) => ({
      key: p.id || `row-${i}-${p.start_min}`,
      id: p.id,
      name: p.name,
      start: fromMin(p.start_min),
      end: fromMin(p.end_min),
      w_important: p.w_important,
      w_urgent: p.w_urgent,
      w_size_short: p.w_size_short,
      w_size_medium: p.w_size_medium,
      w_size_long: p.w_size_long,
      w_diff_easy: p.w_diff_easy,
      w_diff_hard: p.w_diff_hard,
    }));
}

function AppearanceSection() {
  const activeMode = useSyncExternalStore(subscribeTheme, getSavedThemeMode);
  const [cssDraft, setCssDraft] = useState<string>(() => getSavedCustomCSS(activeMode));
  const [cssError, setCssError] = useState<string | null>(null);
  const [cssWarning, setCssWarning] = useState<string | null>(null);

  useEffect(() => {
    setCssDraft(getSavedCustomCSS(activeMode));
    setCssError(null);
    setCssWarning(null);
  }, [activeMode]);

  const handleModeSwitch = (mode: ThemeMode) => {
    setThemeMode(mode);
  };

  const handleLiveChange = (nextCss: string) => {
    setCssDraft(nextCss);
    const result = applyTheme(activeMode, nextCss, false);
    setCssError(result.error);
    setCssWarning(result.warning);
  };

  const handleApplyAndSave = () => {
    const result = saveCustomThemeCSS(activeMode, cssDraft);
    setCssError(result.error);
    setCssWarning(result.warning);
    if (!result.error) {
      toast(activeMode === "light" ? "亮色主题样式已保存" : "暗色主题样式已保存");
    }
  };

  const handlePreset = (presetCss: string) => {
    setCssDraft(presetCss);
    const result = saveCustomThemeCSS(activeMode, presetCss);
    setCssError(result.error);
    setCssWarning(result.warning);
    if (!result.error) toast("已应用主题预设");
  };

  const handleReset = () => {
    setCssDraft("");
    setCssError(null);
    setCssWarning(null);
    resetCustomThemeCSS(activeMode);
    toast("已恢复 Calx 2.0 默认配色");
  };

  const handleFillFullPalette = () => {
    const full = renderPaletteCSS(activeMode);
    handleLiveChange(full);
  };

  return (
    <section className="tp-section appearance-section">
      <div className="tp-section-head">
        <div>
          <h3>明暗</h3>
          <p className="tp-hint">暗色和亮色各自保存一套配色。</p>
        </div>
        <div className="tp-tabs" role="tablist" aria-label="明暗模式">
          <button
            type="button"
            role="tab"
            aria-selected={activeMode === "dark"}
            className="tp-tab"
            onClick={() => handleModeSwitch("dark")}
          >
            <Moon />暗色
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={activeMode === "light"}
            className="tp-tab"
            onClick={() => handleModeSwitch("light")}
          >
            <Sun />亮色
          </button>
        </div>
      </div>

      <div className="theme-preset-grid" aria-label="主题预设">
        {THEME_PRESETS.map((preset) => {
          const isCurrent = cssDraft.trim() === preset.css[activeMode].trim();
          return (
            <button
              key={preset.id}
              type="button"
              className="theme-preset-card"
              data-active={isCurrent || undefined}
              onClick={() => handlePreset(preset.css[activeMode])}
            >
              <span className="theme-swatches" aria-hidden="true">
                {preset.swatches.map((hex, i) => (
                  <i key={i} style={{ background: hex }} />
                ))}
              </span>
              <strong>{preset.name}</strong>
              <small>{preset.description}</small>
            </button>
          );
        })}
      </div>

      <div className="custom-css-block">
        <div className="custom-css-head">
          <label htmlFor="calx-theme-css-input">自定义 CSS 变量（{activeMode === "light" ? "亮色模式" : "暗色模式"}）</label>
          <div className="custom-css-tools">
            <button type="button" className="btn ghost sm" onClick={handleFillFullPalette}>
              展开全部变量
            </button>
            <button type="button" className="btn ghost sm" onClick={handleReset}>
              <Reopen />重置默认
            </button>
          </div>
        </div>
        <textarea
          id="calx-theme-css-input"
          className="custom-css-editor"
          rows={8}
          spellCheck={false}
          value={cssDraft}
          onChange={(e) => handleLiveChange(e.target.value)}
          placeholder={`:root {\n  /* 兼容 Calx 2.0 变量与 --cal-* 别名 */\n  --accent: #99b9a6;\n  --strong: #bfdbc6;\n  --today: #ddb685;\n}`}
        />
        <p className="tp-hint">
          可覆盖 --paper、--ink、--accent、--mint、--today 等 Calx 2.0 变量，只在这台设备上生效。
        </p>
        {cssError && <p className="form-error" role="alert">{cssError}</p>}
        {!cssError && cssWarning && <p className="theme-warn" role="status">{cssWarning}</p>}
        <div className="tp-save-row">
          <button
            type="button"
            className="btn primary"
            disabled={Boolean(cssError)}
            onClick={handleApplyAndSave}
          >
            保存当前主题
          </button>
        </div>
      </div>
    </section>
  );
}

function SettingsBody() {
  const timeProfiles = useCal((s) => s.timeProfiles);
  const shareLink = useCal((s) => s.shareLink);

  const [activeTab, setActiveTab] = useState<SheetTab>("profiles");
  const [dayType, setDayType] = useState<TimeProfileDayType>("workday");
  const [rows, setRows] = useState<DraftRow[]>([]);
  const [expandedKey, setExpandedKey] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!timeProfiles) return;
    setRows(toDraftRows(dayType === "workday" ? timeProfiles.workday : timeProfiles.off_day));
    setError(null);
  }, [timeProfiles, dayType]);


  const updateRow = (key: string, patch: Partial<DraftRow>) => {
    setRows((prev) => prev.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  };

  const addRow = () => {
    const lastEnd = rows.reduce((max, r) => Math.max(max, toMin(r.end) ?? 0), 540);
    const startMin = Math.min(1380, Math.max(0, lastEnd));
    const endMin = Math.min(1440, startMin + 120);
    const key = `new-${Date.now()}`;
    setRows((prev) => [
      ...prev,
      {
        key,
        name: "新时段",
        start: fromMin(startMin),
        end: fromMin(endMin),
        ...PRESETS.balanced,
      },
    ]);
    setExpandedKey(key);
  };

  const removeRow = (key: string) => {
    setRows((prev) => prev.filter((r) => r.key !== key));
  };

  const handleSave = async () => {
    setError(null);
    const parsed: TimeProfileInput[] = [];
    for (const r of rows) {
      const name = r.name.trim();
      if (!name) {
        setError("每个时段都需要填写名称。");
        return;
      }
      const startMin = toMin(r.start);
      const endMin = toMin(r.end);
      if (startMin === null || endMin === null) {
        setError(`「${name}」时间格式请使用 HH:MM（结束可填 24:00）。`);
        return;
      }
      if (startMin < 0 || startMin > 1439 || endMin <= startMin || endMin > 1440) {
        setError(`「${name}」结束时间必须晚于开始时间。`);
        return;
      }
      const weights = [
        r.w_important, r.w_urgent,
        r.w_size_short, r.w_size_medium, r.w_size_long,
        r.w_diff_easy, r.w_diff_hard,
      ];
      if (weights.some((w) => !Number.isFinite(w) || w < -10 || w > 10)) {
        setError(`「${name}」权重需在 -10.0 到 10.0 之间。`);
        return;
      }
      parsed.push({
        id: r.id,
        name,
        start_min: startMin,
        end_min: endMin,
        w_important: r.w_important,
        w_urgent: r.w_urgent,
        w_size_short: r.w_size_short,
        w_size_medium: r.w_size_medium,
        w_size_long: r.w_size_long,
        w_diff_easy: r.w_diff_easy,
        w_diff_hard: r.w_diff_hard,
      });
    }
    parsed.sort((a, b) => a.start_min - b.start_min);
    for (let i = 1; i < parsed.length; i++) {
      if (parsed[i - 1].end_min > parsed[i].start_min) {
        setError(`「${parsed[i - 1].name}」与「${parsed[i].name}」时间段存在重叠。`);
        return;
      }
    }

    setSaving(true);
    const err = await saveTimeProfiles(dayType, parsed);
    setSaving(false);
    if (err) setError(err);
  };

  const fullShareUrl =
    shareLink?.enabled && shareLink.path && typeof window !== "undefined"
      ? `${window.location.origin}${shareLink.path}`
      : null;

  const copyShareUrl = async () => {
    if (!fullShareUrl) return;
    try {
      await navigator.clipboard.writeText(fullShareUrl);
      setCopied(true);
      toast("已复制只读共享链接");
      setTimeout(() => setCopied(false), 2000);
    } catch {
      toast("复制失败，请手动选中链接复制");
    }
  };

  return (
    <div className="tp-sheet">
      <div className="seg tp-head-tabs" role="tablist" aria-label="设置分类">
        {(
          [
            ["profiles", "时段", <Sliders key="i" />],
            ["automation", "自动化", <Clock key="i" />],
            ["appearance", "外观", <Palette key="i" />],
            ["share", "共享", <Link key="i" />],
          ] as const
        ).map(([key, label, icon]) => (
          <button key={key} type="button" role="tab" aria-selected={activeTab === key} className="seg-btn" onClick={() => setActiveTab(key)}>
            {icon}{label}
          </button>
        ))}
      </div>

      <div className="tp-sheet-body">
        {activeTab === "automation" ? (
          <AutomationSection />
        ) : activeTab === "appearance" ? (
          <AppearanceSection />
        ) : activeTab === "profiles" ? (
          <>
            {/* TimeProfiles section */}
            <section className="tp-section">
              <div className="tp-section-head">
                <div className="tp-tabs" role="tablist" aria-label="日期类型">
                  <button
                    type="button"
                    role="tab"
                    aria-selected={dayType === "workday"}
                    className="tp-tab"
                    onClick={() => setDayType("workday")}
                  >
                    工作日
                  </button>
                  <button
                    type="button"
                    role="tab"
                    aria-selected={dayType === "off_day"}
                    className="tp-tab"
                    onClick={() => setDayType("off_day")}
                  >
                    休息日
                  </button>
                </div>
                <button type="button" className="btn ghost sm" onClick={addRow}>
                  <Plus />添加时段
                </button>
              </div>

              <p className="tp-hint">
                节假日和调休会自动识别。时段只影响「接下来」的排序，进入新时段不会打断正在做的事；没被覆盖的时间按轻重缓急排序。
              </p>

              {!timeProfiles ? (
                <p className="tp-loading">正在读取…</p>
              ) : rows.length === 0 ? (
                <p className="tp-empty">还没有时段，全天按轻重缓急排序。</p>
              ) : (
                <div className="tp-list">
                  {rows.map((row) => {
                    const isExpanded = expandedKey === row.key;
                    return (
                      <div key={row.key} className="tp-card">
                        <div className="tp-card-row">
                          <input
                            className="tp-name-input"
                            value={row.name}
                            maxLength={64}
                            aria-label="时段名称"
                            placeholder="时段名称"
                            onChange={(e) => updateRow(row.key, { name: e.target.value })}
                          />
                          <div className="tp-time-pair">
                            <input
                              className="tp-time-input"
                              value={row.start}
                              aria-label="开始时间"
                              placeholder="09:00"
                              onChange={(e) => updateRow(row.key, { start: e.target.value })}
                            />
                            <span>–</span>
                            <input
                              className="tp-time-input"
                              value={row.end}
                              aria-label="结束时间"
                              placeholder="12:00"
                              onChange={(e) => updateRow(row.key, { end: e.target.value })}
                            />
                          </div>
                          <button
                            type="button"
                            className="btn ghost sm"
                            onClick={() => setExpandedKey(isExpanded ? null : row.key)}
                          >
                            {isExpanded ? "收起" : "排序偏好"}
                          </button>
                          <button
                            type="button"
                            className="icon-btn sm"
                            aria-label={`删除 ${row.name}`}
                            onClick={() => removeRow(row.key)}
                          >
                            <Trash />
                          </button>
                        </div>

                        {isExpanded && (
                          <div className="tp-weights">
                            <div className="tp-presets">
                              <span>套用：</span>
                              <button type="button" onClick={() => updateRow(row.key, PRESETS.deep)}>深度专注</button>
                              <button type="button" onClick={() => updateRow(row.key, PRESETS.balanced)}>核心推进</button>
                              <button type="button" onClick={() => updateRow(row.key, PRESETS.light)}>低耗清扫</button>
                            </div>
                            <p className="tp-hint">数值越大越往前排（-10 到 10）。</p>
                            <div className="tp-weight-grid">
                              {(
                                [
                                  ["w_important", "重要的"],
                                  ["w_urgent", "急的"],
                                  ["w_size_short", "分钟级"],
                                  ["w_size_medium", "小时级"],
                                  ["w_size_long", "天级"],
                                  ["w_diff_easy", "简单的"],
                                  ["w_diff_hard", "困难的"],
                                ] as const
                              ).map(([field, label]) => (
                                <label key={field} className="tp-weight-field">
                                  <span>{label}</span>
                                  <input
                                    type="number"
                                    step="0.1"
                                    min="-10"
                                    max="10"
                                    value={row[field]}
                                    onChange={(e) => updateRow(row.key, { [field]: Number(e.target.value) })}
                                  />
                                </label>
                              ))}
                            </div>
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              )}

              {error && <p className="form-error" role="alert">{error}</p>}

              <div className="tp-save-row">
                <button
                  type="button"
                  className="btn primary"
                  disabled={saving || !timeProfiles}
                  onClick={() => void handleSave()}
                >
                  {saving ? "保存中…" : dayType === "workday" ? "保存工作日时段" : "保存休息日时段"}
                </button>
              </div>
            </section>

          </>
        ) : (
          <>
            {/* Public Read-Only Share Link section */}
            <section className="tp-section share-section">
              <h3>只读共享链接</h3>
              <p className="tp-hint">
                拿到链接的人能实时看到你此刻在做什么、今天的时间分布和下一个日程；看不到待办清单、备注和提议，也不能做任何修改。
              </p>
              {fullShareUrl ? (
                <div className="share-link-box">
                  <code className="share-link-url">{fullShareUrl}</code>
                  <div className="share-link-actions">
                    <button type="button" className="btn ghost sm" onClick={() => void copyShareUrl()}>
                      {copied ? <><Check />已复制</> : <><Copy />复制链接</>}
                    </button>
                    <a
                      href={fullShareUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="btn ghost sm"
                    >
                      <ArrowUpRight />打开看看
                    </a>
                  </div>
                </div>
              ) : (
                <p className="tp-empty">
                  服务器还没开启共享（需要配置 AUMN_CAL_SHARE_TOKEN）。
                </p>
              )}
            </section>
          </>
        )}
      </div>
    </div>
  );
}

export function SettingsSheet() {
  const open = useCal((s) => s.settingsOpen);
  const readOnly = useCal((s) => s.readOnly);
  if (readOnly) return null;
  return (
    <Sheet open={open} title="设置" labelId="settings-title" onClose={closeSettings} className="settings-sheet">
      <SettingsBody />
    </Sheet>
  );
}
