/* ── Calx 2.0 Editorial Theme Engine & Safe Custom CSS ───── */

export type ThemeMode = "dark" | "light";

export interface ThemePreset {
  id: string;
  name: string;
  description: string;
  swatches: [string, string, string];
  css: Record<ThemeMode, string>;
}

const STORAGE_MODE = "calx.theme.mode";
const STORAGE_CSS_DARK = "calx.theme.css.dark";
const STORAGE_CSS_LIGHT = "calx.theme.css.light";
const MAX_CSS_BYTES = 64 * 1024;

export const CALX_2_PALETTE: Record<ThemeMode, Record<string, string>> = {
  dark: {
    paper: "#171716",
    page: "#1b1b19",
    hover: "#252423",
    inset: "#21201f",
    ink: "#d9d7cd",
    title: "#e5e2d7",
    body: "#c1bfb3",
    muted: "#92918b",
    dim: "#73726e",
    border: "#343330",
    edge: "#2c2c2a",
    accent: "#a19ec2",
    strong: "#b2aed1",
    today: "#ddb685",
    iris: "#a19ec2",
    blue: "#a9abb9",
    orange: "#bd9976",
    mint: "#90a89b",
    rose: "#bf97a4",
    sky: "#a19ec2",
    gray: "#92918b",
    purple: "#aba4bf",
  },
  light: {
    paper: "#f7f6f1",
    page: "#f1f0e9",
    hover: "#e5e3d9",
    inset: "#ebe9df",
    ink: "#292923",
    title: "#23241f",
    body: "#484a41",
    muted: "#696b60",
    dim: "#6e7064",
    border: "#d5d3c7",
    edge: "#e2e0d6",
    accent: "#696289",
    strong: "#574e80",
    today: "#975419",
    iris: "#655e86",
    blue: "#52647e",
    orange: "#955223",
    mint: "#366e60",
    rose: "#914d60",
    sky: "#37668b",
    gray: "#696b60",
    purple: "#685285",
  },
};

export const THEME_PRESETS: ThemePreset[] = [
  {
    id: "default",
    name: "砚墨 · 暖纸",
    description: "Calx 2.0 原生暗纸 / 暖白与暮紫强调",
    swatches: ["#171716", "#a19ec2", "#ddb685"],
    css: { dark: "", light: "" },
  },
  {
    id: "pine",
    name: "松烟微绿",
    description: "Calx 2.0 主题文档经典苔绿配色",
    swatches: ["#171716", "#99b9a6", "#ddb685"],
    css: {
      dark: `:root {\n  --accent: #99b9a6;\n  --strong: #bfdbc6;\n  --today: #ddb685;\n  --iris: var(--accent);\n  --mint: var(--strong);\n}\n`,
      light: `:root {\n  --accent: #35634c;\n  --strong: #244a37;\n  --today: #8a4b16;\n  --iris: var(--accent);\n  --mint: var(--accent);\n}\n`,
    },
  },
  {
    id: "amber",
    name: "琥珀书房",
    description: "偏暖的古书褐纸与柔和赭石",
    swatches: ["#181614", "#cfa676", "#90a89b"],
    css: {
      dark: `:root {\n  --paper: #181614;\n  --page: #1e1b18;\n  --inset: #25211d;\n  --hover: #2b2722;\n  --edge: #302b26;\n  --border: #3d3730;\n  --accent: #cfa676;\n  --strong: #e2bd91;\n  --today: #e0a96d;\n}\n`,
      light: `:root {\n  --paper: #faf6ee;\n  --page: #f3ede0;\n  --inset: #ebe3d3;\n  --hover: #e5dcc9;\n  --edge: #e2d9c6;\n  --border: #d1c6b0;\n  --accent: #8c5a2b;\n  --strong: #6e441d;\n  --today: #a3541d;\n}\n`,
    },
  },
  {
    id: "slate",
    name: "石青静夜",
    description: "沉静灰蓝纸面与清冷青石强调",
    swatches: ["#15171a", "#8aa8c7", "#d6b482"],
    css: {
      dark: `:root {\n  --paper: #15171a;\n  --page: #1a1d21;\n  --inset: #20242a;\n  --hover: #272c33;\n  --edge: #2b3038;\n  --border: #363d47;\n  --accent: #8aa8c7;\n  --strong: #a4c0dc;\n  --today: #d6b482;\n}\n`,
      light: `:root {\n  --paper: #f4f6f8;\n  --page: #eceff3;\n  --inset: #e3e7ed;\n  --hover: #dce1e8;\n  --edge: #d8dee6;\n  --border: #c5cdd8;\n  --accent: #3e6082;\n  --strong: #2d4b69;\n  --today: #96571f;\n}\n`,
    },
  },
];

const ALLOWED_NON_COLOR_VARS = new Set([
  "sans",
  "serif",
  "mono",
  "r-panel",
  "r-card",
  "r-sub",
  "r-row",
  "r-control",
  "r-cell",
  "r-pill",
  "radius",
]);

const COLOR_KEYS = new Set(Object.keys(CALX_2_PALETTE.dark));

const CAL_ALIAS_MAP: Record<string, string> = {
  "cal-paper": "paper",
  "cal-page": "page",
  "cal-surface": "page",
  "cal-hover": "hover",
  "cal-inset": "inset",
  "cal-ink": "ink",
  "cal-title": "title",
  "cal-body": "body",
  "cal-muted": "muted",
  "cal-dim": "dim",
  "cal-border": "border",
  "cal-edge": "edge",
  "cal-accent": "accent",
  "cal-strong": "strong",
  "cal-today": "today",
  "cal-iris": "iris",
  "cal-blue": "blue",
  "cal-orange": "orange",
  "cal-mint": "mint",
  "cal-rose": "rose",
  "cal-sky": "sky",
  "cal-gray": "gray",
  "cal-purple": "purple",
  "cal-ok": "mint",
  "cal-warn": "orange",
  "cal-danger": "rose",
  "cal-sans": "sans",
  "cal-serif": "serif",
  "cal-mono": "mono",
  "cal-radius": "r-card",
};

export interface ParsedCustomCSS {
  vars: Record<string, string>;
  error: string | null;
  warning: string | null;
}

function parseHexRGB(value: string): [number, number, number] | null {
  const m = value.trim().match(/^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/);
  if (!m) return null;
  const raw = m[1];
  if (raw.length === 3) {
    return [
      parseInt(raw[0] + raw[0], 16),
      parseInt(raw[1] + raw[1], 16),
      parseInt(raw[2] + raw[2], 16),
    ];
  }
  return [
    parseInt(raw.slice(0, 2), 16),
    parseInt(raw.slice(2, 4), 16),
    parseInt(raw.slice(4, 6), 16),
  ];
}

function luminance([r, g, b]: [number, number, number]): number {
  const lin = (c: number) => {
    const z = c / 255;
    return z <= 0.04045 ? z / 12.92 : Math.pow((z + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

function contrastRatio(a: [number, number, number], b: [number, number, number]): number {
  const la = luminance(a);
  const lb = luminance(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

function contrastingInkForHex(hex: string): string | null {
  const rgb = parseHexRGB(hex);
  if (!rgb) return null;
  const dark: [number, number, number] = [22, 22, 20];
  const light: [number, number, number] = [255, 254, 250];
  return contrastRatio(rgb, dark) >= contrastRatio(rgb, light) ? "#161614" : "#fffefa";
}

function stripCssComments(src: string): { text: string; error: string | null } {
  let out = "";
  let i = 0;
  while (i < src.length) {
    if (src[i] === "/" && src[i + 1] === "*") {
      const end = src.indexOf("*/", i + 2);
      if (end === -1) return { text: "", error: "注释缺少结尾 */" };
      out += " ";
      i = end + 2;
    } else {
      out += src[i];
      i++;
    }
  }
  return { text: out, error: null };
}

/**
 * Calx 2.0-inspired safe :root custom CSS parser.
 * Rejects @rules, external URLs, scripts/HTML, and applies validated --* / --cal-* tokens
 * cleanly via CSSOM without triggering strict CSP `default-src 'self'` inline-style errors.
 */
export function parseCustomThemeCSS(source: string, mode: ThemeMode): ParsedCustomCSS {
  if (!source || !source.trim()) {
    return { vars: {}, error: null, warning: null };
  }
  if (new Blob([source]).size > MAX_CSS_BYTES) {
    return { vars: {}, error: "主题 CSS 超过 64 KiB，请精简后再试。", warning: null };
  }
  if (source.includes("\0")) {
    return { vars: {}, error: "主题 CSS 包含非法空字符。", warning: null };
  }
  const stripped = stripCssComments(source);
  if (stripped.error) {
    return { vars: {}, error: stripped.error, warning: null };
  }

  const cleaned = stripped.text.trim();
  if (!cleaned) return { vars: {}, error: null, warning: null };

  if (/@/i.test(cleaned)) {
    return { vars: {}, error: "不支持 @ 规则（如 @import），请仅在 :root 区块内定义变量。", warning: null };
  }
  if (/\b(?:url|image|image-set|expression|javascript)\s*\(/i.test(cleaned) || /<\/?style|<script/i.test(cleaned)) {
    return { vars: {}, error: "不支持外部资源 URL、脚本或 HTML 标签。", warning: null };
  }

  let body = cleaned;
  const rootMatch = cleaned.match(/^:root\s*\{([\s\S]*)\}$/);
  if (rootMatch) {
    body = rootMatch[1];
    if (body.includes("{") || body.includes("}")) {
      return { vars: {}, error: "仅支持单个 :root { ... } 区块。", warning: null };
    }
  } else if (cleaned.includes("{") || cleaned.includes("}")) {
    return { vars: {}, error: "自定义主题须以 :root { ... } 编写，或直接逐行写 --变量: 值;。", warning: null };
  }

  const vars: Record<string, string> = {};
  const statements = body.split(";");
  for (const rawStmt of statements) {
    const stmt = rawStmt.trim();
    if (!stmt) continue;
    const colon = stmt.indexOf(":");
    if (colon === -1) {
      return { vars: {}, error: `无法解析声明「${stmt.slice(0, 36)}」，缺少冒号 :。`, warning: null };
    }
    const rawName = stmt.slice(0, colon).trim();
    const rawVal = stmt.slice(colon + 1).trim();
    if (!rawName.startsWith("--") || !/^--[a-zA-Z0-9_-]+$/.test(rawName)) {
      return { vars: {}, error: `仅支持以 -- 开头的 CSS 变量（发现 ${rawName}）。`, warning: null };
    }
    if (!rawVal) {
      return { vars: {}, error: `${rawName} 缺少变量值。`, warning: null };
    }

    const key = rawName.slice(2);
    const canonical = CAL_ALIAS_MAP[key] ?? key;

    if (COLOR_KEYS.has(canonical)) {
      const validColor =
        /^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/.test(rawVal) ||
        /^(?:rgb|hsl)\(\s*[0-9.%\s,/degturnradgrad-]+\)$/i.test(rawVal) ||
        /^var\(\s*--[a-zA-Z0-9_-]+\s*\)$/.test(rawVal) ||
        /^color-mix\([^;{}<>]+\)$/i.test(rawVal);
      if (!validColor) {
        return {
          vars: {},
          error: `--${key} 的颜色值无效（支持 #RGB、#RRGGBB、rgb()、hsl()、var()）。`,
          warning: null,
        };
      }
      vars[`--${canonical}`] = rawVal;
      if (key !== canonical) vars[`--${key}`] = rawVal;
    } else if (ALLOWED_NON_COLOR_VARS.has(canonical) || key.startsWith("cal-")) {
      vars[`--${canonical}`] = rawVal;
      if (key !== canonical) vars[`--${key}`] = rawVal;
    } else {
      return {
        vars: {},
        error: `未知主题变量 --${key}（支持 Calx 2.0 颜色变量、--cal-* 别名、字体与圆角变量）。`,
        warning: null,
      };
    }
  }

  // Soft contrast check echoing Calx 2.0 theme_base.go checkPalette
  const base = CALX_2_PALETTE[mode];
  const paperHex = vars["--paper"] ?? base.paper;
  const inkHex = vars["--ink"] ?? base.ink;
  const pRgb = parseHexRGB(paperHex);
  const iRgb = parseHexRGB(inkHex);
  let warning: string | null = null;
  if (pRgb && iRgb) {
    const ratio = contrastRatio(iRgb, pRgb);
    if (ratio < 2.8) {
      warning = `当前 --ink 与 --paper 对比度偏低（${ratio.toFixed(1)}:1），建议调大明暗反差。`;
    }
  }

  return { vars, error: null, warning };
}

export function renderPaletteCSS(mode: ThemeMode): string {
  const palette = CALX_2_PALETTE[mode];
  const lines = Object.entries(palette).map(([k, v]) => `  --${k}: ${v};`);
  return `:root {\n${lines.join("\n")}\n}\n`;
}

let appliedCustomProps: string[] = [];
const themeListeners = new Set<() => void>();

export function subscribeTheme(listener: () => void) {
  themeListeners.add(listener);
  return () => themeListeners.delete(listener);
}

function notifyTheme() {
  themeListeners.forEach((fn) => fn());
}

export function getSavedThemeMode(): ThemeMode {
  if (typeof window === "undefined") return "dark";
  try {
    const raw = window.localStorage.getItem(STORAGE_MODE);
    return raw === "light" ? "light" : "dark";
  } catch {
    return "dark";
  }
}

export function getSavedCustomCSS(mode: ThemeMode): string {
  if (typeof window === "undefined") return "";
  try {
    return window.localStorage.getItem(mode === "light" ? STORAGE_CSS_LIGHT : STORAGE_CSS_DARK) ?? "";
  } catch {
    return "";
  }
}

function clearCustomProperties() {
  if (typeof document === "undefined") return;
  const style = document.documentElement.style;
  for (const prop of appliedCustomProps) {
    style.removeProperty(prop);
  }
  appliedCustomProps = [];
}

/** Apply theme mode and (in owner mode only) custom CSS variables safely via CSSOM. */
export function applyTheme(mode: ThemeMode, customCSS: string, readOnly = false): ParsedCustomCSS {
  if (typeof document !== "undefined") {
    document.documentElement.dataset.theme = mode;
    document.documentElement.style.colorScheme = mode;
  }

  clearCustomProperties();

  if (readOnly) {
    notifyTheme();
    return { vars: {}, error: null, warning: null };
  }

  const parsed = parseCustomThemeCSS(customCSS, mode);
  if (!parsed.error && typeof document !== "undefined") {
    const style = document.documentElement.style;
    const nextProps: string[] = [];
    for (const [prop, val] of Object.entries(parsed.vars)) {
      style.setProperty(prop, val);
      nextProps.push(prop);
    }
    if (parsed.vars["--accent"]) {
      const autoInk = contrastingInkForHex(parsed.vars["--accent"]);
      if (autoInk) {
        style.setProperty("--accent-ink", autoInk);
        nextProps.push("--accent-ink");
      }
    }
    appliedCustomProps = nextProps;
  }

  notifyTheme();
  return parsed;
}

export function initTheme(readOnly: boolean) {
  if (readOnly) {
    applyTheme("dark", "", true);
    return;
  }
  const mode = getSavedThemeMode();
  const css = getSavedCustomCSS(mode);
  applyTheme(mode, css, false);
}

export function setThemeMode(mode: ThemeMode) {
  try {
    window.localStorage.setItem(STORAGE_MODE, mode);
  } catch {
    // ignore storage quota errors
  }
  const css = getSavedCustomCSS(mode);
  applyTheme(mode, css, false);
}

export function toggleThemeMode() {
  const next: ThemeMode = getSavedThemeMode() === "light" ? "dark" : "light";
  setThemeMode(next);
}

export function saveCustomThemeCSS(mode: ThemeMode, css: string): ParsedCustomCSS {
  const parsed = parseCustomThemeCSS(css, mode);
  if (parsed.error) return parsed;
  try {
    window.localStorage.setItem(mode === "light" ? STORAGE_CSS_LIGHT : STORAGE_CSS_DARK, css);
  } catch {
    // ignore storage quota errors
  }
  if (getSavedThemeMode() === mode) {
    applyTheme(mode, css, false);
  }
  return parsed;
}

export function resetCustomThemeCSS(mode: ThemeMode) {
  try {
    window.localStorage.removeItem(mode === "light" ? STORAGE_CSS_LIGHT : STORAGE_CSS_DARK);
  } catch {
    // ignore
  }
  if (getSavedThemeMode() === mode) {
    applyTheme(mode, "", false);
  }
}
