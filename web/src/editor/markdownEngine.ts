/**
 * Single-source-of-truth raw Markdown parsing, formatting commands, and undo/redo history.
 * Ported faithfully from Calx 2.0 `writing_commands.go`, `writing_edit.go`, and `writing_style.go`.
 */

export interface TextEditResult {
  text: string;
  start: number;
  end: number;
}

export interface ListMarkerMatch {
  next: string;
  width: number;
  kind: "> " | "- [ ] " | "- " | "1. " | "";
}

export interface InlineToken {
  kind: "text" | "marker" | "bold" | "italic" | "strike" | "code" | "link";
  text: string;
  start: number;
  end: number;
}

export interface ParsedLine {
  index: number;
  start: number;
  end: number;
  text: string;
  headingLevel: number;
  headingPrefixLen: number;
  inCodeBlock: boolean;
  codeFence: boolean;
  codeBlockStart: boolean;
  codeBlockEnd: boolean;
  isQuote: boolean;
  quotePrefixLen: number;
  isTask: boolean;
  taskChecked: boolean;
  taskIndentLen: number;
  /** Offset in full document of the single char inside `[ ]` / `[x]`. */
  taskCharOffset: number;
  taskPrefixLen: number;
  isBullet: boolean;
  isOrdered: boolean;
  listIndentLen: number;
  listPrefixLen: number;
  isHr: boolean;
  isTable: boolean;
}

export interface HistorySnapshot {
  text: string;
  start: number;
  end: number;
  timestamp: number;
}

export class MarkdownHistory {
  private undoStack: HistorySnapshot[] = [];
  private redoStack: HistorySnapshot[] = [];
  private current: HistorySnapshot;
  private maxEntries = 250;

  constructor(initialText: string) {
    this.current = {
      text: initialText,
      start: initialText.length,
      end: initialText.length,
      timestamp: 0,
    };
  }

  reset(text: string): void {
    this.undoStack = [];
    this.redoStack = [];
    this.current = {
      text,
      start: text.length,
      end: text.length,
      timestamp: 0,
    };
  }

  recordSelection(start: number, end: number): void {
    this.current.start = start;
    this.current.end = end;
  }

  /**
   * Records a user typing or programmatic edit.
   * When `coalesce` is true (normal typing), adjacent single-char edits within
   * 500ms merge into one undo step unless crossing a newline/space boundary.
   */
  push(
    nextText: string,
    nextStart: number,
    nextEnd: number,
    options?: {
      coalesce?: boolean;
      beforeStart?: number;
      beforeEnd?: number;
      now?: number;
    },
  ): void {
    if (nextText === this.current.text) {
      this.current.start = nextStart;
      this.current.end = nextEnd;
      return;
    }

    const now = options?.now ?? Date.now();
    const prevStart = options?.beforeStart ?? this.current.start;
    const prevEnd = options?.beforeEnd ?? this.current.end;
    const deltaLen = Math.abs(nextText.length - this.current.text.length);
    const insertedBreak =
      nextText.length > this.current.text.length &&
      nextStart > 0 &&
      (nextText[nextStart - 1] === "\n" || nextText[nextStart - 1] === " ");

    const canCoalesce =
      Boolean(options?.coalesce) &&
      this.undoStack.length > 0 &&
      now - this.current.timestamp < 550 &&
      deltaLen <= 2 &&
      !insertedBreak;

    if (!canCoalesce) {
      this.undoStack.push({
        text: this.current.text,
        start: prevStart,
        end: prevEnd,
        timestamp: this.current.timestamp,
      });
      if (this.undoStack.length > this.maxEntries) {
        this.undoStack.shift();
      }
    }

    this.redoStack = [];
    this.current = {
      text: nextText,
      start: nextStart,
      end: nextEnd,
      timestamp: now,
    };
  }

  undo(): HistorySnapshot | null {
    const prev = this.undoStack.pop();
    if (!prev) return null;
    this.redoStack.push({ ...this.current });
    this.current = { ...prev, timestamp: 0 };
    return { ...this.current };
  }

  redo(): HistorySnapshot | null {
    const next = this.redoStack.pop();
    if (!next) return null;
    this.undoStack.push({ ...this.current });
    this.current = { ...next, timestamp: 0 };
    return { ...this.current };
  }
}

export function trimLeftWhitespace(s: string): { indent: string; rest: string } {
  let i = 0;
  while (i < s.length && (s[i] === " " || s[i] === "\t")) {
    i++;
  }
  return { indent: s.slice(0, i), rest: s.slice(i) };
}

export function listMarker(trimmed: string): ListMarkerMatch {
  if (trimmed.length >= 2 && trimmed[1] === " ") {
    const ch = trimmed[0];
    if (ch === ">") {
      return { next: "> ", width: 2, kind: "> " };
    }
    if (ch === "-" || ch === "*" || ch === "+") {
      if (
        trimmed.length >= 6 &&
        trimmed[2] === "[" &&
        (trimmed[3] === " " || trimmed[3] === "x" || trimmed[3] === "X") &&
        trimmed.slice(4, 6) === "] "
      ) {
        return { next: `${trimmed.slice(0, 2)}[ ] `, width: 6, kind: "- [ ] " };
      }
      return { next: trimmed.slice(0, 2), width: 2, kind: "- " };
    }
  }
  let digits = 0;
  while (
    digits < trimmed.length &&
    digits < 9 &&
    trimmed[digits] >= "0" &&
    trimmed[digits] <= "9"
  ) {
    digits++;
  }
  if (
    digits > 0 &&
    digits + 2 <= trimmed.length &&
    (trimmed[digits] === "." || trimmed[digits] === ")") &&
    trimmed[digits + 1] === " "
  ) {
    const num = Number.parseInt(trimmed.slice(0, digits), 10);
    return {
      next: `${num + 1}${trimmed.slice(digits, digits + 2)}`,
      width: digits + 2,
      kind: "1. ",
    };
  }
  return { next: "", width: 0, kind: "" };
}

export function headingMark(trimmed: string): number {
  let n = 0;
  while (n < trimmed.length && trimmed[n] === "#") {
    n++;
  }
  if (n > 0 && n <= 6 && trimmed.length > n && trimmed[n] === " ") {
    return n + 1;
  }
  return 0;
}

export function selectedLineRange(src: string, a: number, b: number): [number, number] {
  let i = Math.max(0, Math.min(a, b, src.length));
  let j = Math.max(0, Math.min(Math.max(a, b), src.length));
  if (j > i && src[j - 1] === "\n") {
    j--;
  } else {
    while (j < src.length && src[j] !== "\n") {
      j++;
    }
  }
  while (i > 0 && src[i - 1] !== "\n") {
    i--;
  }
  if (j > i && src[j - 1] === "\r" && j < src.length && src[j] === "\n") {
    j--;
  }
  return [i, j];
}

export function parseMarkdownLines(src: string): ParsedLine[] {
  const rawLines = src.split("\n");
  const lines: ParsedLine[] = [];
  let offset = 0;
  let fenceChar: "`" | "~" | null = null;
  let fenceLen = 0;

  for (let idx = 0; idx < rawLines.length; idx++) {
    const text = rawLines[idx];
    const start = offset;
    const end = offset + text.length;
    offset = end + 1;

    const { indent, rest } = trimLeftWhitespace(text);
    const cleanRest = rest.endsWith("\r") ? rest.slice(0, -1) : rest;

    let codeFence = false;
    let inCodeBlock = fenceChar !== null;

    const fenceMatch = cleanRest.match(/^(`{3,}|~{3,})/);
    if (fenceMatch) {
      const ch = fenceMatch[1][0] as "`" | "~";
      const len = fenceMatch[1].length;
      if (fenceChar === null) {
        const trailing = cleanRest.slice(len);
        if (ch === "~" || !trailing.includes("`")) {
          fenceChar = ch;
          fenceLen = len;
          codeFence = true;
          inCodeBlock = true;
        }
      } else if (
        ch === fenceChar &&
        len >= fenceLen &&
        cleanRest.slice(len).trim() === ""
      ) {
        codeFence = true;
        inCodeBlock = true;
        fenceChar = null;
        fenceLen = 0;
      }
    }

    let headingLevel = 0;
    let headingPrefixLen = 0;
    let isQuote = false;
    let quotePrefixLen = 0;
    let isTask = false;
    let taskChecked = false;
    let taskIndentLen = 0;
    let taskCharOffset = -1;
    let taskPrefixLen = 0;
    let isBullet = false;
    let isOrdered = false;
    let listIndentLen = 0;
    let listPrefixLen = 0;
    let isHr = false;
    let isTable = false;

    if (!inCodeBlock) {
      const hLen = headingMark(cleanRest);
      if (hLen > 0) {
        headingLevel = hLen - 1;
        headingPrefixLen = indent.length + hLen;
      } else if (
        /^(-{3,}|\*{3,}|_{3,})\s*$/.test(cleanRest) &&
        cleanRest.length >= 3
      ) {
        isHr = true;
      } else {
        const m = listMarker(cleanRest);
        if (m.kind === "> ") {
          isQuote = true;
          quotePrefixLen = indent.length + m.width;
        } else if (m.kind === "- [ ] ") {
          isTask = true;
          taskChecked = cleanRest[3] === "x" || cleanRest[3] === "X";
          taskIndentLen = indent.length;
          taskCharOffset = start + indent.length + 3;
          taskPrefixLen = m.width;
        } else if (m.kind === "- ") {
          isBullet = true;
          listIndentLen = indent.length;
          listPrefixLen = m.width;
        } else if (m.kind === "1. ") {
          isOrdered = true;
          listIndentLen = indent.length;
          listPrefixLen = m.width;
        } else if (
          cleanRest.startsWith("|") &&
          cleanRest.includes("|", 1)
        ) {
          isTable = true;
        }
      }
    }

    lines.push({
      index: idx,
      start,
      end,
      text,
      headingLevel,
      headingPrefixLen,
      inCodeBlock,
      codeFence,
      codeBlockStart: false,
      codeBlockEnd: false,
      isQuote,
      quotePrefixLen,
      isTask,
      taskChecked,
      taskIndentLen,
      taskCharOffset,
      taskPrefixLen,
      isBullet,
      isOrdered,
      listIndentLen,
      listPrefixLen,
      isHr,
      isTable,
    });
  }

  for (let i = 0; i < lines.length; i++) {
    if (lines[i].inCodeBlock) {
      lines[i].codeBlockStart = i === 0 || !lines[i - 1].inCodeBlock;
      lines[i].codeBlockEnd = i === lines.length - 1 || !lines[i + 1].inCodeBlock;
    }
  }

  return lines;
}

export function lineIndexAtOffset(lines: ParsedLine[], offset: number): number {
  let lo = 0;
  let hi = lines.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    const line = lines[mid];
    if (offset < line.start) {
      hi = mid - 1;
    } else if (offset > line.end) {
      lo = mid + 1;
    } else {
      return mid;
    }
  }
  return Math.max(0, Math.min(lines.length - 1, hi));
}

export function isOffsetInCodeBlock(src: string, offset: number): boolean {
  const lines = parseMarkdownLines(src);
  if (lines.length === 0) return false;
  const idx = lineIndexAtOffset(lines, offset);
  return lines[idx]?.inCodeBlock ?? false;
}

/**
 * Character-preserving inline tokenizer so every character in the source line
 * appears in the exact same position in the styled mirror.
 */
export function tokenizeInline(text: string): InlineToken[] {
  const tokens: InlineToken[] = [];
  let i = 0;
  let plainStart = 0;

  const flushPlain = (end: number): void => {
    if (end > plainStart) {
      tokens.push({
        kind: "text",
        text: text.slice(plainStart, end),
        start: plainStart,
        end,
      });
    }
  };

  while (i < text.length) {
    const ch = text[i];

    // Inline code: `code`
    if (ch === "`") {
      const close = text.indexOf("`", i + 1);
      if (close > i + 1) {
        flushPlain(i);
        tokens.push({ kind: "marker", text: "`", start: i, end: i + 1 });
        tokens.push({
          kind: "code",
          text: text.slice(i + 1, close),
          start: i + 1,
          end: close,
        });
        tokens.push({ kind: "marker", text: "`", start: close, end: close + 1 });
        i = close + 1;
        plainStart = i;
        continue;
      }
    }

    // Bold: **text**
    if (ch === "*" && text[i + 1] === "*" && text[i + 2] !== " ") {
      const close = text.indexOf("**", i + 2);
      if (close > i + 2 && text[close - 1] !== " ") {
        flushPlain(i);
        tokens.push({ kind: "marker", text: "**", start: i, end: i + 2 });
        tokens.push({
          kind: "bold",
          text: text.slice(i + 2, close),
          start: i + 2,
          end: close,
        });
        tokens.push({ kind: "marker", text: "**", start: close, end: close + 2 });
        i = close + 2;
        plainStart = i;
        continue;
      }
    }

    // Strikethrough: ~~text~~
    if (ch === "~" && text[i + 1] === "~" && text[i + 2] !== " ") {
      const close = text.indexOf("~~", i + 2);
      if (close > i + 2 && text[close - 1] !== " ") {
        flushPlain(i);
        tokens.push({ kind: "marker", text: "~~", start: i, end: i + 2 });
        tokens.push({
          kind: "strike",
          text: text.slice(i + 2, close),
          start: i + 2,
          end: close,
        });
        tokens.push({ kind: "marker", text: "~~", start: close, end: close + 2 });
        i = close + 2;
        plainStart = i;
        continue;
      }
    }

    // Italic: *text* (not **)
    if (ch === "*" && text[i + 1] !== "*" && text[i + 1] !== " ") {
      let close = i + 1;
      while (close < text.length) {
        if (text[close] === "*" && text[close - 1] !== " " && text[close + 1] !== "*") {
          break;
        }
        close++;
      }
      if (close > i + 1 && close < text.length && text[close] === "*") {
        flushPlain(i);
        tokens.push({ kind: "marker", text: "*", start: i, end: i + 1 });
        tokens.push({
          kind: "italic",
          text: text.slice(i + 1, close),
          start: i + 1,
          end: close,
        });
        tokens.push({ kind: "marker", text: "*", start: close, end: close + 1 });
        i = close + 1;
        plainStart = i;
        continue;
      }
    }

    // Markdown link: [label](url)
    if (ch === "[") {
      const closeBracket = text.indexOf("]", i + 1);
      if (closeBracket > i + 1 && text[closeBracket + 1] === "(") {
        const closeParen = text.indexOf(")", closeBracket + 2);
        if (closeParen > closeBracket + 2) {
          flushPlain(i);
          tokens.push({ kind: "marker", text: "[", start: i, end: i + 1 });
          tokens.push({
            kind: "link",
            text: text.slice(i + 1, closeBracket),
            start: i + 1,
            end: closeBracket,
          });
          tokens.push({
            kind: "marker",
            text: text.slice(closeBracket, closeParen + 1),
            start: closeBracket,
            end: closeParen + 1,
          });
          i = closeParen + 1;
          plainStart = i;
          continue;
        }
      }
    }

    i++;
  }

  flushPlain(text.length);
  return tokens;
}

function isSurrounded(src: string, i: number, j: number, left: string, right: string): boolean {
  const n = left.length;
  const m = right.length;
  if (
    i < n ||
    j + m > src.length ||
    src.slice(i - n, i) !== left ||
    src.slice(j, j + m) !== right
  ) {
    return false;
  }
  if (left === "*") {
    let x = i;
    let y = j;
    while (x > 0 && src[x - 1] === "*") x--;
    while (y < src.length && src[y] === "*") y++;
    return Math.min(i - x, y - j) % 2 === 1;
  }
  return true;
}

function matchesPrefix(trimmed: string, marker: string): boolean {
  if (marker.startsWith("#")) {
    return trimmed.startsWith(marker);
  }
  return listMarker(trimmed).kind === marker;
}

/**
 * Toggle inline wrapping (`**`, `*`, `~~`, `` ` ``) or line prefix (`- [ ] `, `## `, `> `, `- `, `1. `).
 * Preserves selection cleanly so consecutive toggles work seamlessly (Calx 2.0 `formatText`).
 */
export function applyMarkdownFormat(
  src: string,
  selStart: number,
  selEnd: number,
  left: string,
  right: string,
): TextEditResult {
  const i = Math.max(0, Math.min(selStart, selEnd, src.length));
  const j = Math.max(0, Math.min(Math.max(selStart, selEnd), src.length));

  if (right === "") {
    return applyLinePrefix(src, i, j, left);
  }

  const n = left.length;
  const m = right.length;
  let start = i;
  let end = j;
  let replacement = src.slice(i, j);
  let nextI = i;
  let nextJ = j;

  if (isSurrounded(src, i, j, left, right)) {
    start = i - n;
    end = j + m;
    nextI = i - n;
    nextJ = j - n;
  } else if (
    j - i >= n + m &&
    src.slice(i, i + n) === left &&
    src.slice(j - m, j) === right
  ) {
    replacement = src.slice(i + n, j - m);
    nextJ = j - n - m;
  } else {
    replacement = left + replacement + right;
    nextI = i + n;
    nextJ = j + n;
  }

  return {
    text: src.slice(0, start) + replacement + src.slice(end),
    start: nextI,
    end: nextJ,
  };
}

export function applyLinePrefix(
  src: string,
  i: number,
  j: number,
  marker: string,
): TextEditResult {
  const [start, end] = selectedLineRange(src, i, j);
  const lines = src.slice(start, end).split("\n");
  const shouldRemove =
    marker !== "" &&
    lines.every((line) => matchesPrefix(trimLeftWhitespace(line).rest, marker));

  const nextLines = lines.map((line, idx) => {
    const { indent, rest } = trimLeftWhitespace(line);
    let body = rest;
    if (marker === "> ") {
      if (shouldRemove) {
        body = body.startsWith("> ") ? body.slice(2) : body;
      } else if (!body.startsWith("> ")) {
        body = `> ${body}`;
      }
    } else {
      const hLen = headingMark(body);
      if (hLen > 0) {
        body = body.slice(hLen);
      } else {
        const lm = listMarker(body);
        if (lm.width > 0 && !body.startsWith("> ")) {
          body = body.slice(lm.width);
        }
      }
      if (!shouldRemove && marker !== "") {
        body = marker === "1. " ? `${idx + 1}. ${body}` : marker + body;
      }
    }
    return indent + body;
  });

  const out = nextLines.join("\n");
  const nextText = src.slice(0, start) + out + src.slice(end);
  if (i === j) {
    const caret = Math.max(start, Math.min(start + out.length, i + out.length - (end - start)));
    return { text: nextText, start: caret, end: caret };
  }
  return { text: nextText, start, end: start + out.length };
}

/**
 * Checks whether the current selection has a given format active (for SelectionBar active pills).
 */
export function isFormatActive(
  src: string,
  selStart: number,
  selEnd: number,
  cmd: "bold" | "italic" | "strike" | "code" | "task" | "heading2" | "quote",
): boolean {
  const i = Math.min(selStart, selEnd);
  const j = Math.max(selStart, selEnd);

  if (cmd === "task" || cmd === "heading2" || cmd === "quote") {
    const [lineStart, lineEnd] = selectedLineRange(src, i, j);
    const { rest } = trimLeftWhitespace(src.slice(lineStart, lineEnd).split("\n")[0] ?? "");
    if (cmd === "quote") return rest.startsWith("> ");
    if (cmd === "heading2") return rest.startsWith("## ");
    return listMarker(rest).kind === "- [ ] ";
  }

  const markerMap = {
    bold: "**",
    italic: "*",
    strike: "~~",
    code: "`",
  } as const;
  const mark = markerMap[cmd];
  const n = mark.length;
  if (isSurrounded(src, i, j, mark, mark)) {
    return true;
  }
  if (j - i >= 2 * n && src.slice(i, i + n) === mark && src.slice(j - n, j) === mark) {
    if (cmd === "italic" && src.slice(i, i + 2) === "**" && src.slice(j - 2, j) === "**") {
      return j - i >= 6 && src.slice(i, i + 3) === "***" && src.slice(j - 3, j) === "***";
    }
    return true;
  }
  return false;
}

/**
 * Handles Enter inside body: auto-closes new code fences, continues list/task/quote,
 * or exits cleanly on an empty prefix item.
 */
export function handleEnterKey(src: string, selStart: number, selEnd: number): TextEditResult | null {
  if (selStart !== selEnd) return null;
  const pos = selStart;
  const [lineStart, lineEnd] = selectedLineRange(src, pos, pos);
  const line = src.slice(lineStart, lineEnd);

  // Auto-pair new opening code fence on Enter
  if (
    pos === lineEnd &&
    (line.startsWith("```") || line.startsWith("~~~")) &&
    !line.slice(3).includes(line[0])
  ) {
    const fence = line.slice(0, 3);
    const prevInCode = lineStart > 0 && isOffsetInCodeBlock(src, lineStart - 1);
    const hasCloserAhead = src.slice(lineEnd).includes(`\n${fence}`);
    if (!prevInCode && !hasCloserAhead) {
      const nextText = src.slice(0, pos) + `\n\n${fence}` + src.slice(pos);
      return { text: nextText, start: pos + 1, end: pos + 1 };
    }
  }

  if (isOffsetInCodeBlock(src, pos)) {
    return null;
  }

  const { indent, rest } = trimLeftWhitespace(line);
  const match = listMarker(rest);
  if (match.width === 0 || pos < lineStart + indent.length + match.width) {
    return null;
  }

  // Empty prefix item -> exit list/quote cleanly
  if (rest.slice(match.width).trim() === "") {
    const nextText = src.slice(0, lineStart) + src.slice(lineEnd);
    return { text: nextText, start: lineStart, end: lineStart };
  }

  // Split and continue list item
  const insertion = `\n${indent}${match.next}`;
  const nextText = src.slice(0, pos) + insertion + src.slice(pos);
  const caret = pos + insertion.length;
  return { text: nextText, start: caret, end: caret };
}

/**
 * Backspace immediately after an empty list/heading/quote prefix clears the prefix in one press.
 */
export function handleBackspacePrefix(
  src: string,
  selStart: number,
  selEnd: number,
): TextEditResult | null {
  if (selStart !== selEnd || selStart === 0) return null;
  if (isOffsetInCodeBlock(src, selStart)) return null;

  const [lineStart] = selectedLineRange(src, selStart, selStart);
  const before = src.slice(lineStart, selStart);
  const { rest } = trimLeftWhitespace(before);
  let width = listMarker(rest).width;
  if (width === 0) {
    width = headingMark(rest);
  }
  if (width === 0 || rest.length !== width) {
    return null;
  }

  const from = selStart - width;
  return {
    text: src.slice(0, from) + src.slice(selStart),
    start: from,
    end: from,
  };
}

/**
 * Tab / Shift+Tab indents or outdents list items, code blocks, and multi-line selections.
 * Tab on a collapsed caret right before a closing inline delimiter jumps over it.
 */
export function handleTabKey(
  src: string,
  selStart: number,
  selEnd: number,
  shiftKey: boolean,
): TextEditResult | null {
  const i = Math.min(selStart, selEnd);
  const j = Math.max(selStart, selEnd);
  const [lineStart, lineEnd] = selectedLineRange(src, i, j);
  const lines = src.slice(lineStart, lineEnd).split("\n");

  const inCode = isOffsetInCodeBlock(src, i);
  const canIndentSingle =
    lines.length === 1 &&
    (listMarker(trimLeftWhitespace(lines[0]).rest).width > 0 || inCode);

  if (lines.length > 1 || canIndentSingle) {
    const updated = lines.map((line) => {
      if (shiftKey) {
        if (line.startsWith("  ")) return line.slice(2);
        if (line.startsWith(" ") || line.startsWith("\t")) return line.slice(1);
        return line;
      }
      return `  ${line}`;
    });
    const out = updated.join("\n");
    const nextText = src.slice(0, lineStart) + out + src.slice(lineEnd);
    if (i === j) {
      const caret = Math.max(
        lineStart,
        Math.min(lineStart + out.length, i + out.length - (lineEnd - lineStart)),
      );
      return { text: nextText, start: caret, end: caret };
    }
    return { text: nextText, start: lineStart, end: lineStart + out.length };
  }

  // Closing inline marker jump on Tab
  if (!shiftKey && i === j) {
    for (const mark of ["**", "~~", "`", "*"]) {
      if (src.slice(i, i + mark.length) === mark) {
        return { text: src, start: i + mark.length, end: i + mark.length };
      }
    }
  }

  return null;
}

/**
 * Toggles `- [ ] ` <-> `- [x] ` on the current line (keyboard Cmd/Ctrl+Shift+Enter)
 * or on a specific line index (checkbox click).
 */
export function toggleTaskAtLine(
  src: string,
  lineIndex: number,
  selStart: number,
  selEnd: number,
  fromClick: boolean,
): TextEditResult | null {
  const lines = parseMarkdownLines(src);
  const line = lines[lineIndex];
  if (!line || !line.isTask || line.inCodeBlock || line.taskCharOffset < 0) {
    return null;
  }

  const nextChar = line.taskChecked ? " " : "x";
  const nextText =
    src.slice(0, line.taskCharOffset) + nextChar + src.slice(line.taskCharOffset + 1);

  if (fromClick) {
    const afterBox = line.taskCharOffset + 3;
    return { text: nextText, start: afterBox, end: afterBox };
  }
  return { text: nextText, start: selStart, end: selEnd };
}

export function toggleTaskAtCursor(
  src: string,
  selStart: number,
  selEnd: number,
): TextEditResult | null {
  if (selStart !== selEnd) return null;
  const lines = parseMarkdownLines(src);
  const idx = lineIndexAtOffset(lines, selStart);
  return toggleTaskAtLine(src, idx, selStart, selEnd, false);
}

/**
 * Detects an active empty-line `/` slash query at the current caret offset.
 * Never activates inside a fenced code block or mid-paragraph.
 */
export function detectSlashQuery(
  src: string,
  selStart: number,
  selEnd: number,
): { from: number; to: number; query: string } | null {
  if (selStart !== selEnd || selStart === 0) return null;
  if (isOffsetInCodeBlock(src, selStart)) return null;

  const [lineStart, lineEnd] = selectedLineRange(src, selStart, selStart);
  if (selStart !== lineEnd || selStart - lineStart > 32) return null;

  const line = src.slice(lineStart, selStart);
  const { indent, rest } = trimLeftWhitespace(line);
  if (!rest.startsWith("/")) return null;

  const query = rest.slice(1);
  if (/[\s/\n\r]/.test(query)) return null;

  return {
    from: lineStart + indent.length,
    to: selStart,
    query: query.toLowerCase(),
  };
}
