import { useEffect, useState, useSyncExternalStore } from "react";
import { AnimatePresence, motion } from "motion/react";
import { useCal } from "../store";
import { closeTimeProfileSheet, saveTimeProfiles, toast } from "../actions";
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
import type { TimeProfile, TimeProfileDayType, TimeProfileInput } from "../types";
import {
  ArrowUpRight,
  Check,
  Close,
  Copy,
  Moon,
  Palette,
  Plus,
  Reopen,
  Sliders,
  Sun,
  Trash,
} from "./Icons";

type SheetTab = "profiles" | "appearance";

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
          <h3>纸面明暗</h3>
          <p className="tp-hint">暗色砚墨与亮色暖纸各自独立保存自定义 CSS，实时作用于主视图与写作纸面。</p>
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
          支持 Calx 2.0 变量（--paper、--page、--inset、--hover、--ink、--title、--body、--muted、--dim、--edge、--border、--accent、--strong、--today、--mint、--orange、--rose 等）、--cal-* 别名、字体与圆角变量。仅本地生效，不影响只读共享链接。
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

function TimeProfileSheetBody() {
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

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        closeTimeProfileSheet();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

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
      <header className="editor-head">
        <div className="tp-head-tabs" role="tablist" aria-label="设置分类">
          <button
            type="button"
            role="tab"
            id="tp-sheet-title"
            aria-selected={activeTab === "profiles"}
            className="tp-head-tab"
            onClick={() => setActiveTab("profiles")}
          >
            <Sliders />时段与共享
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === "appearance"}
            className="tp-head-tab"
            onClick={() => setActiveTab("appearance")}
          >
            <Palette />外观 / 自定义 CSS
          </button>
        </div>
        <button type="button" className="icon-btn" aria-label="关闭" onClick={closeTimeProfileSheet}>
          <Close />
        </button>
      </header>

      <div className="tp-sheet-body">
        {activeTab === "appearance" ? (
          <AppearanceSection />
        ) : (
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
                自动联动国务院节假日与调休配置。未被时段覆盖的时间将柔和回落至「自由时间」默认权重，跨时段从不打断专注。
              </p>

              {!timeProfiles ? (
                <p className="tp-loading">正在加载时段配置…</p>
              ) : rows.length === 0 ? (
                <p className="tp-empty">当前日期类型暂无自定义时段，全天使用「自由时间」默认权重。</p>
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
                            {isExpanded ? "收起权重" : "调权重"}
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
                              <span>快捷预设：</span>
                              <button type="button" onClick={() => updateRow(row.key, PRESETS.deep)}>深度专注</button>
                              <button type="button" onClick={() => updateRow(row.key, PRESETS.balanced)}>核心推进</button>
                              <button type="button" onClick={() => updateRow(row.key, PRESETS.light)}>低耗清扫</button>
                            </div>
                            <div className="tp-weight-grid">
                              {(
                                [
                                  ["w_important", "重要"],
                                  ["w_urgent", "紧急"],
                                  ["w_size_short", "短任务"],
                                  ["w_size_medium", "中任务"],
                                  ["w_size_long", "长任务"],
                                  ["w_diff_easy", "轻阻力"],
                                  ["w_diff_hard", "高难度"],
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

            {/* Public Read-Only Share Link section */}
            <section className="tp-section share-section">
              <h3>100% 只读共享视图</h3>
              <p className="tp-hint">
                访客可通过此链接实时查看你的此刻状态与今日时间轴，所有写入操作在服务端与界面双层禁止，私人 Markdown 备注与未确认提案会自动脱敏隐藏。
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
                      <ArrowUpRight />新标签预览
                    </a>
                  </div>
                </div>
              ) : (
                <p className="tp-empty">
                  尚未配置 AUMN_CAL_SHARE_TOKEN 环境变量，配置后即可自动生成只读共享链接。
                </p>
              )}
            </section>
          </>
        )}
      </div>
    </div>
  );
}

export function TimeProfileSheet() {
  const open = useCal((s) => s.timeProfileSheetOpen);
  const readOnly = useCal((s) => s.readOnly);

  if (readOnly) return null;

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          className="overlay"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: 0.16 }}
          onPointerDown={(e) => {
            if (e.target === e.currentTarget) closeTimeProfileSheet();
          }}
        >
          <motion.div
            className="modal tp-modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="tp-sheet-title"
            initial={{ opacity: 0, scale: 0.96, y: 10 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.98, y: 6, transition: { duration: 0.12 } }}
            transition={{ type: "spring", stiffness: 480, damping: 34 }}
          >
            <TimeProfileSheetBody />
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
