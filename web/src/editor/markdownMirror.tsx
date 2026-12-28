import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ClipboardEvent,
  type CompositionEvent,
  type KeyboardEvent,
  type MouseEvent as ReactMouseEvent,
  type ReactNode,
} from "react";
import {
  CaretSpring,
  caretShape,
  prefersReducedMotion,
  type CaretRect,
} from "./caretSpring";
import {
  lineIndexAtOffset,
  parseMarkdownLines,
  tokenizeInline,
  type InlineToken,
  type ParsedLine,
} from "./markdownEngine";
import type { CaretMotionMode } from "./types";

export interface CaretAnchor {
  x: number;
  y: number;
  h: number;
  visible: boolean;
}

export interface MarkdownMirrorHandle {
  focus: () => void;
  getTextarea: () => HTMLTextAreaElement | null;
  setSelection: (start: number, end: number) => void;
  getSelection: () => { start: number; end: number };
  isComposing: () => boolean;
  measureCaret: () => CaretAnchor | null;
  snapCaret: () => void;
}

export interface MarkdownMirrorProps {
  value: string;
  placeholder?: string;
  readOnly?: boolean;
  caretMotion: CaretMotionMode;
  ariaLabel?: string;
  onChange: (
    nextValue: string,
    selectionStart: number,
    selectionEnd: number,
    meta: { isComposing: boolean; fromTyping: boolean },
  ) => void;
  onSelectionChange: (
    start: number,
    end: number,
    anchor: CaretAnchor | null,
    meta: { dragging: boolean; composing: boolean; focused: boolean },
  ) => void;
  onCheckboxClick: (lineIndex: number) => void;
  onKeyDown?: (e: KeyboardEvent<HTMLTextAreaElement>) => void;
  onPaste?: (e: ClipboardEvent<HTMLTextAreaElement>) => void;
  onStageResize?: (width: number, height: number) => void;
  children?: ReactNode;
}

interface CheckboxHit {
  lineIndex: number;
  checked: boolean;
  top: number;
  left: number;
}

function renderInlineTokens(tokens: InlineToken[], keyPrefix: string): ReactNode[] {
  return tokens.map((tok, i) => {
    const key = `${keyPrefix}-${i}`;
    switch (tok.kind) {
      case "marker":
        return (
          <span key={key} className="calx-sheet__md-marker">
            {tok.text}
          </span>
        );
      case "bold":
        return (
          <span key={key} className="calx-sheet__md-bold">
            {tok.text}
          </span>
        );
      case "italic":
        return (
          <span key={key} className="calx-sheet__md-italic">
            {tok.text}
          </span>
        );
      case "strike":
        return (
          <span key={key} className="calx-sheet__md-strike">
            {tok.text}
          </span>
        );
      case "code":
        return (
          <span key={key} className="calx-sheet__md-code-inline">
            {tok.text}
          </span>
        );
      case "link":
        return (
          <span key={key} className="calx-sheet__md-link">
            {tok.text}
          </span>
        );
      default:
        return <span key={key}>{tok.text}</span>;
    }
  });
}

function renderMirrorLine(
  line: ParsedLine,
  isActive: boolean,
  editingTaskPrefix: boolean,
): ReactNode {
  const classes: string[] = ["calx-sheet__md-line"];
  if (isActive) classes.push("calx-sheet__md-line--active");
  if (line.inCodeBlock) {
    classes.push("calx-sheet__md-line--code");
    if (line.codeBlockStart) classes.push("calx-sheet__md-line--code-start");
    if (line.codeBlockEnd) classes.push("calx-sheet__md-line--code-end");
    if (line.codeFence) classes.push("calx-sheet__md-line--code-fence");
  } else if (line.headingLevel > 0) {
    classes.push(`calx-sheet__md-line--h${line.headingLevel}`);
  } else if (line.isQuote) {
    classes.push("calx-sheet__md-line--quote");
  } else if (line.isTask) {
    classes.push("calx-sheet__md-line--task");
    if (line.taskChecked) classes.push("calx-sheet__md-line--done");
  } else if (line.isHr) {
    classes.push("calx-sheet__md-line--hr");
  } else if (line.isTable) {
    classes.push("calx-sheet__md-line--table");
  }

  const lineClass = classes.join(" ");

  // Empty line still needs a trailing newline / break so height matches textarea
  if (line.text.length === 0) {
    return (
      <div key={line.index} className={lineClass}>
        {"\n"}
      </div>
    );
  }

  if (line.inCodeBlock) {
    return (
      <div key={line.index} className={lineClass}>
        {line.text}
        {"\n"}
      </div>
    );
  }

  if (line.headingLevel > 0) {
    const prefix = line.text.slice(0, line.headingPrefixLen);
    const body = line.text.slice(line.headingPrefixLen);
    return (
      <div
        key={line.index}
        className={lineClass}
        data-heading-level={`H${line.headingLevel}`}
      >
        <span className="calx-sheet__md-marker">{prefix}</span>
        <span className="calx-sheet__md-heading-text">
          {renderInlineTokens(tokenizeInline(body), `h-${line.index}`)}
        </span>
        {"\n"}
      </div>
    );
  }

  if (line.isQuote) {
    const prefix = line.text.slice(0, line.quotePrefixLen);
    const body = line.text.slice(line.quotePrefixLen);
    return (
      <div key={line.index} className={lineClass}>
        <span className="calx-sheet__md-marker">{prefix}</span>
        {renderInlineTokens(tokenizeInline(body), `q-${line.index}`)}
        {"\n"}
      </div>
    );
  }

  if (line.isTask) {
    const indent = line.text.slice(0, line.taskIndentLen);
    const prefix = line.text.slice(
      line.taskIndentLen,
      line.taskIndentLen + line.taskPrefixLen,
    );
    const body = line.text.slice(line.taskIndentLen + line.taskPrefixLen);
    return (
      <div key={line.index} className={lineClass}>
        {indent}
        <span
          data-task-box={line.index}
          className={
            "calx-sheet__md-task-prefix" +
            (line.taskChecked ? " calx-sheet__md-task-prefix--checked" : "") +
            (editingTaskPrefix ? " calx-sheet__md-task-prefix--raw" : "")
          }
        >
          {prefix}
        </span>
        <span className={line.taskChecked ? "calx-sheet__md-task-done" : undefined}>
          {renderInlineTokens(tokenizeInline(body), `t-${line.index}`)}
        </span>
        {"\n"}
      </div>
    );
  }

  if (line.isBullet || line.isOrdered) {
    const indent = line.text.slice(0, line.listIndentLen);
    const prefix = line.text.slice(
      line.listIndentLen,
      line.listIndentLen + line.listPrefixLen,
    );
    const body = line.text.slice(line.listIndentLen + line.listPrefixLen);
    return (
      <div key={line.index} className={lineClass}>
        {indent}
        <span className="calx-sheet__md-list-marker">{prefix}</span>
        {renderInlineTokens(tokenizeInline(body), `l-${line.index}`)}
        {"\n"}
      </div>
    );
  }

  if (line.isHr) {
    return (
      <div key={line.index} className={lineClass}>
        <span className="calx-sheet__md-marker">{line.text}</span>
        {"\n"}
      </div>
    );
  }

  return (
    <div key={line.index} className={lineClass}>
      {renderInlineTokens(tokenizeInline(line.text), `p-${line.index}`)}
      {"\n"}
    </div>
  );
}

/**
 * Pixel-aligned `<textarea>` + live Markdown mirror + Calx 2.0 critically-damped gliding caret.
 */
export const MarkdownMirrorEditor = forwardRef<MarkdownMirrorHandle, MarkdownMirrorProps>(
  function MarkdownMirrorEditor(
    {
      value,
      placeholder = "写下你的想法，或输入 / 选择段落格式…",
      readOnly = false,
      caretMotion,
      ariaLabel = "正文内容",
      onChange,
      onSelectionChange,
      onCheckboxClick,
      onKeyDown,
      onPaste,
      onStageResize,
      children,
    },
    ref,
  ) {
    const stageRef = useRef<HTMLDivElement | null>(null);
    const textareaRef = useRef<HTMLTextAreaElement | null>(null);
    const mirrorRef = useRef<HTMLDivElement | null>(null);
    const probeRef = useRef<HTMLDivElement | null>(null);
    const caretElRef = useRef<HTMLDivElement | null>(null);

    const springRef = useRef<CaretSpring>(new CaretSpring());
    const rafRef = useRef<number | null>(null);
    const holdTimerRef = useRef<number | null>(null);
    const lastBreathTickRef = useRef<number>(0);

    const focusedRef = useRef(false);
    const composingRef = useRef(false);
    const draggingRef = useRef(false);
    const docVersionRef = useRef(0);
    const prevValueRef = useRef(value);
    const reducedMotionRef = useRef(false);
    const onStageResizeRef = useRef(onStageResize);
    onStageResizeRef.current = onStageResize;

    const [focused, setFocused] = useState(false);
    const [dragging, setDragging] = useState(false);
    const [selState, setSelState] = useState<{ start: number; end: number }>({
      start: 0,
      end: 0,
    });
    const [checkboxHits, setCheckboxHits] = useState<CheckboxHit[]>([]);

    const lines = useMemo(() => parseMarkdownLines(value), [value]);

    const activeLineIndex = useMemo(() => {
      if (!focused) return -1;
      return lineIndexAtOffset(lines, selState.end);
    }, [focused, lines, selState.end]);

    const editingTaskPrefix = useMemo(() => {
      if (activeLineIndex < 0) return false;
      const line = lines[activeLineIndex];
      if (!line || !line.isTask) return false;
      const col = selState.end - line.start;
      return col <= line.taskIndentLen + line.taskPrefixLen;
    }, [activeLineIndex, lines, selState.end]);

    // Sync reduced motion preference dynamically
    useEffect(() => {
      reducedMotionRef.current = prefersReducedMotion();
      if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
        return;
      }
      const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
      const update = () => {
        reducedMotionRef.current = mq.matches;
      };
      mq.addEventListener("change", update);
      return () => mq.removeEventListener("change", update);
    }, []);

    // Measure caret geometry using hidden pixel-matched probe mirror
    const measureCaret = useCallback((): CaretAnchor | null => {
      const ta = textareaRef.current;
      const probe = probeRef.current;
      if (!ta || !probe) return null;

      const text = ta.value;
      const head =
        ta.selectionDirection === "backward"
          ? ta.selectionStart ?? 0
          : ta.selectionEnd ?? 0;

      probe.style.width = `${ta.clientWidth}px`;

      const before = text.slice(0, head);
      const after = text.slice(head);

      probe.textContent = "";
      if (before.length > 0) {
        probe.appendChild(document.createTextNode(before));
      }
      const marker = document.createElement("span");
      marker.className = "calx-sheet__probe-marker";
      marker.textContent = "\u200b";
      probe.appendChild(marker);
      if (after.length > 0) {
        probe.appendChild(document.createTextNode(after));
      } else {
        probe.appendChild(document.createTextNode("\u200b"));
      }

      const style = window.getComputedStyle(ta);
      const fontSize = Number.parseFloat(style.fontSize) || 15;
      const fallbackHeight = Number.parseFloat(style.lineHeight) || fontSize * 1.72;

      const rawX = marker.offsetLeft - ta.scrollLeft;
      const rawY = marker.offsetTop - ta.scrollTop;
      const rawH = marker.offsetHeight > 0 ? marker.offsetHeight : fallbackHeight;

      const visible =
        rawY + rawH >= -4 &&
        rawY <= ta.clientHeight + 4 &&
        rawX >= -4 &&
        rawX <= ta.clientWidth + 4;

      return { x: rawX, y: rawY, h: rawH, visible };
    }, []);

    const stopCaretLoop = useCallback(() => {
      if (rafRef.current !== null) {
        window.cancelAnimationFrame(rafRef.current);
        rafRef.current = null;
      }
      if (holdTimerRef.current !== null) {
        window.clearTimeout(holdTimerRef.current);
        holdTimerRef.current = null;
      }
    }, []);

    const hideCaretElement = useCallback(() => {
      const el = caretElRef.current;
      if (el) {
        el.style.opacity = "0";
      }
    }, []);

    const runCaretFrame = useCallback(() => {
      rafRef.current = null;
      const ta = textareaRef.current;
      const caretEl = caretElRef.current;
      if (
        !ta ||
        !caretEl ||
        readOnly ||
        !focusedRef.current ||
        document.hidden
      ) {
        springRef.current.reset();
        hideCaretElement();
        return;
      }

      const anchor = ta.selectionStart ?? 0;
      const head = ta.selectionEnd ?? 0;
      const isDragSelect = draggingRef.current && anchor !== head;

      // While dragging a range selection, native caret/selection handles visuals
      if (isDragSelect) {
        springRef.current.direct = true;
        hideCaretElement();
        return;
      }

      const measured = measureCaret();
      if (!measured || !measured.visible || measured.h <= 0) {
        springRef.current.reset();
        hideCaretElement();
        return;
      }

      const style = window.getComputedStyle(ta);
      const fontSize = Number.parseFloat(style.fontSize) || 15;
      const goal: CaretRect = caretShape(
        { x: measured.x, y: measured.y, w: 2, h: measured.h },
        fontSize,
      );

      const still =
        reducedMotionRef.current ||
        caretMotion === "instant" ||
        (draggingRef.current && anchor !== head);

      const nowMs = performance.now();
      const res = springRef.current.step(
        nowMs,
        goal,
        anchor,
        head,
        docVersionRef.current,
        still,
        caretMotion,
      );

      if (anchor !== head) {
        // When a non-empty selection exists, let browser selection highlight own the stage
        caretEl.style.opacity = "0";
        return;
      }

      caretEl.style.transform = `translate3d(${res.rect.x.toFixed(2)}px, ${res.rect.y.toFixed(2)}px, 0)`;
      caretEl.style.height = `${res.rect.h.toFixed(2)}px`;
      caretEl.style.opacity = res.alpha.toFixed(3);

      if (res.moving) {
        rafRef.current = window.requestAnimationFrame(runCaretFrame);
      } else if (res.holdRemainingMs !== null) {
        if (holdTimerRef.current !== null) {
          window.clearTimeout(holdTimerRef.current);
        }
        holdTimerRef.current = window.setTimeout(() => {
          holdTimerRef.current = null;
          if (focusedRef.current && !document.hidden) {
            rafRef.current = window.requestAnimationFrame(runCaretFrame);
          }
        }, Math.max(16, res.holdRemainingMs));
      } else if (res.breathing) {
        // Throttle breathing redraws to ~30fps like Calx 2.0
        const scheduleBreath = (ts: number) => {
          if (ts - lastBreathTickRef.current >= 32) {
            lastBreathTickRef.current = ts;
            runCaretFrame();
          } else if (focusedRef.current && !document.hidden) {
            rafRef.current = window.requestAnimationFrame(scheduleBreath);
          }
        };
        rafRef.current = window.requestAnimationFrame(scheduleBreath);
      }
    }, [caretMotion, hideCaretElement, measureCaret, readOnly]);

    const requestCaretPaint = useCallback(() => {
      stopCaretLoop();
      if (readOnly || !focusedRef.current || document.hidden) {
        hideCaretElement();
        return;
      }
      rafRef.current = window.requestAnimationFrame(runCaretFrame);
    }, [hideCaretElement, readOnly, runCaretFrame, stopCaretLoop]);

    // Sync mirror scroll & width with textarea
    const syncMirrorGeometry = useCallback(() => {
      const ta = textareaRef.current;
      const mirror = mirrorRef.current;
      if (!ta || !mirror) return;
      mirror.style.width = `${ta.clientWidth}px`;
      mirror.scrollTop = ta.scrollTop;
      mirror.scrollLeft = ta.scrollLeft;
    }, []);

    // Compute clickable checkbox overlay hit positions from rendered mirror spans
    const recomputeCheckboxHits = useCallback(() => {
      const ta = textareaRef.current;
      const mirror = mirrorRef.current;
      const stage = stageRef.current;
      if (!ta || !mirror || !stage || readOnly) {
        setCheckboxHits((prev) => (prev.length === 0 ? prev : []));
        return;
      }

      const spans = mirror.querySelectorAll<HTMLElement>("[data-task-box]");
      if (spans.length === 0) {
        setCheckboxHits((prev) => (prev.length === 0 ? prev : []));
        return;
      }

      const stageRect = stage.getBoundingClientRect();
      const hits: CheckboxHit[] = [];

      spans.forEach((span) => {
        const idxAttr = span.getAttribute("data-task-box");
        if (idxAttr === null) return;
        const lineIndex = Number.parseInt(idxAttr, 10);
        const line = lines[lineIndex];
        if (!line || !line.isTask) return;

        // While user is actively editing the `- [ ] ` prefix itself, let clicks reach textarea
        if (lineIndex === activeLineIndex && editingTaskPrefix) return;

        const rect = span.getBoundingClientRect();
        const top = rect.top - stageRect.top;
        const left = rect.left - stageRect.left;

        if (top + rect.height >= 0 && top <= ta.clientHeight) {
          hits.push({
            lineIndex,
            checked: line.taskChecked,
            top: Math.round((top + (rect.height - 18) / 2) * 2) / 2,
            left: Math.round(Math.max(2, left) * 2) / 2,
          });
        }
      });

      setCheckboxHits((prev) => {
        if (prev.length === hits.length) {
          let same = true;
          for (let i = 0; i < prev.length; i++) {
            const a = prev[i];
            const b = hits[i];
            if (
              a.lineIndex !== b.lineIndex ||
              a.checked !== b.checked ||
              a.top !== b.top ||
              a.left !== b.left
            ) {
              same = false;
              break;
            }
          }
          if (same) return prev;
        }
        return hits;
      });
    }, [activeLineIndex, editingTaskPrefix, lines, readOnly]);

    const recomputeCheckboxHitsRef = useRef(recomputeCheckboxHits);
    recomputeCheckboxHitsRef.current = recomputeCheckboxHits;
    const requestCaretPaintRef = useRef(requestCaretPaint);
    requestCaretPaintRef.current = requestCaretPaint;

    useLayoutEffect(() => {
      if (prevValueRef.current !== value) {
        prevValueRef.current = value;
        docVersionRef.current += 1;
      }
      syncMirrorGeometry();
      recomputeCheckboxHits();
      if (focusedRef.current) {
        requestCaretPaint();
      }
    }, [value, lines, activeLineIndex, editingTaskPrefix, syncMirrorGeometry, recomputeCheckboxHits, requestCaretPaint]);

    // ResizeObserver keeps mirror & probe exact width match + notifies parent for popup clamping
    useEffect(() => {
      const ta = textareaRef.current;
      const stage = stageRef.current;
      if (!ta || !stage || typeof ResizeObserver === "undefined") return;

      const observer = new ResizeObserver(() => {
        syncMirrorGeometry();
        recomputeCheckboxHitsRef.current();
        onStageResizeRef.current?.(stage.clientWidth, stage.clientHeight);
        if (focusedRef.current) {
          requestCaretPaintRef.current();
        }
      });
      observer.observe(ta);
      observer.observe(stage);
      onStageResizeRef.current?.(stage.clientWidth, stage.clientHeight);
      return () => observer.disconnect();
    }, [syncMirrorGeometry]);

    // Pause animation loop when tab is hidden
    useEffect(() => {
      const onVisibility = () => {
        if (document.hidden) {
          stopCaretLoop();
          springRef.current.reset();
          hideCaretElement();
        } else if (focusedRef.current) {
          springRef.current.direct = true;
          requestCaretPaint();
        }
      };
      document.addEventListener("visibilitychange", onVisibility);
      return () => {
        document.removeEventListener("visibilitychange", onVisibility);
        stopCaretLoop();
      };
    }, [hideCaretElement, requestCaretPaint, stopCaretLoop]);

    const emitSelection = useCallback(() => {
      const ta = textareaRef.current;
      if (!ta) return;
      const start = ta.selectionStart ?? 0;
      const end = ta.selectionEnd ?? 0;
      setSelState((prev) =>
        prev.start === start && prev.end === end ? prev : { start, end },
      );
      const anchor = measureCaret();
      onSelectionChange(start, end, anchor, {
        dragging: draggingRef.current,
        composing: composingRef.current,
        focused: focusedRef.current,
      });
      requestCaretPaint();
    }, [measureCaret, onSelectionChange, requestCaretPaint]);

    // Expose imperative handle for MarkdownSheet keyboard/command orchestration
    useImperativeHandle(
      ref,
      () => ({
        focus: () => {
          textareaRef.current?.focus();
        },
        getTextarea: () => textareaRef.current,
        setSelection: (start: number, end: number) => {
          const ta = textareaRef.current;
          if (!ta || composingRef.current) return;
          ta.setSelectionRange(start, end);
          setSelState({ start, end });
          const anchor = measureCaret();
          onSelectionChange(start, end, anchor, {
            dragging: draggingRef.current,
            composing: false,
            focused: focusedRef.current,
          });
          requestCaretPaint();
        },
        getSelection: () => {
          const ta = textareaRef.current;
          if (!ta) return { start: 0, end: 0 };
          return {
            start: ta.selectionStart ?? 0,
            end: ta.selectionEnd ?? 0,
          };
        },
        isComposing: () => composingRef.current,
        measureCaret,
        snapCaret: () => {
          springRef.current.direct = true;
          requestCaretPaint();
        },
      }),
      [measureCaret, onSelectionChange, requestCaretPaint],
    );

    const handleCompositionStart = (_e: CompositionEvent<HTMLTextAreaElement>) => {
      composingRef.current = true;
      springRef.current.markIME(true);
      requestCaretPaint();
    };

    const handleCompositionUpdate = (_e: CompositionEvent<HTMLTextAreaElement>) => {
      composingRef.current = true;
      springRef.current.markIME(true);
      docVersionRef.current += 1;
      requestCaretPaint();
    };

    const handleCompositionEnd = (e: CompositionEvent<HTMLTextAreaElement>) => {
      composingRef.current = false;
      springRef.current.markIME(false);
      docVersionRef.current += 1;
      const ta = e.currentTarget;
      onChange(ta.value, ta.selectionStart ?? 0, ta.selectionEnd ?? 0, {
        isComposing: false,
        fromTyping: true,
      });
      requestCaretPaint();
    };

    const handleMouseDown = (e: ReactMouseEvent<HTMLTextAreaElement>) => {
      if (e.button === 0 && composingRef.current) {
        composingRef.current = false;
        springRef.current.markIME(false);
      }
      if (e.button !== 0 || e.detail > 1) {
        springRef.current.direct = true;
      }
      draggingRef.current = true;
      setDragging(true);
    };

    const handleMouseUp = () => {
      if (!draggingRef.current) return;
      draggingRef.current = false;
      setDragging(false);
      window.requestAnimationFrame(() => {
        emitSelection();
      });
    };

    useEffect(() => {
      const onWindowMouseUp = () => {
        if (draggingRef.current) {
          draggingRef.current = false;
          setDragging(false);
          emitSelection();
        }
      };
      window.addEventListener("mouseup", onWindowMouseUp);
      return () => window.removeEventListener("mouseup", onWindowMouseUp);
    }, [emitSelection]);

    const useCustomCaret = focused && !readOnly && !dragging;

    return (
      <div ref={stageRef} className="calx-sheet__body-stage">
        {/* Live inline-styled Markdown mirror */}
        <div
          ref={mirrorRef}
          aria-hidden="true"
          className="calx-sheet__mirror"
        >
          {value.length === 0 ? (
            <div className="calx-sheet__placeholder">{placeholder}</div>
          ) : (
            lines.map((line) =>
              renderMirrorLine(
                line,
                line.index === activeLineIndex,
                line.index === activeLineIndex && editingTaskPrefix,
              ),
            )
          )}
        </div>

        {/* Hidden measurement mirror for exact caret & popup coordinates */}
        <div ref={probeRef} aria-hidden="true" className="calx-sheet__probe" />

        {/* Native textarea: owns 100% of IME, selection, clipboard, and accessibility */}
        <textarea
          ref={textareaRef}
          className={
            "calx-sheet__textarea" +
            (useCustomCaret ? " calx-sheet__input--custom-caret" : "")
          }
          value={value}
          readOnly={readOnly}
          spellCheck={false}
          aria-label={ariaLabel}
          onChange={(e) => {
            docVersionRef.current += 1;
            const ta = e.currentTarget;
            onChange(ta.value, ta.selectionStart ?? 0, ta.selectionEnd ?? 0, {
              isComposing: composingRef.current,
              fromTyping: true,
            });
            setSelState({
              start: ta.selectionStart ?? 0,
              end: ta.selectionEnd ?? 0,
            });
            requestCaretPaint();
          }}
          onSelect={emitSelection}
          onKeyUp={emitSelection}
          onKeyDown={onKeyDown}
          onPaste={onPaste}
          onMouseDown={handleMouseDown}
          onMouseUp={handleMouseUp}
          onScroll={() => {
            syncMirrorGeometry();
            recomputeCheckboxHits();
            emitSelection();
          }}
          onFocus={() => {
            focusedRef.current = true;
            setFocused(true);
            springRef.current.direct = true;
            emitSelection();
          }}
          onBlur={() => {
            focusedRef.current = false;
            composingRef.current = false;
            draggingRef.current = false;
            setFocused(false);
            setDragging(false);
            springRef.current.reset();
            stopCaretLoop();
            hideCaretElement();
            onSelectionChange(selState.start, selState.end, null, {
              dragging: false,
              composing: false,
              focused: false,
            });
          }}
          onCompositionStart={handleCompositionStart}
          onCompositionUpdate={handleCompositionUpdate}
          onCompositionEnd={handleCompositionEnd}
        />

        {/* Custom gliding caret ink */}
        <div
          ref={caretElRef}
          aria-hidden="true"
          className="calx-sheet__gliding-caret"
        />

        {/* Clickable task checkbox overlay hits */}
        {!readOnly && checkboxHits.length > 0 && (
          <div className="calx-sheet__checkbox-layer">
            {checkboxHits.map((hit) => (
              <button
                key={hit.lineIndex}
                type="button"
                role="checkbox"
                aria-checked={hit.checked}
                aria-label={hit.checked ? "取消完成此项" : "标记此项已完成"}
                tabIndex={-1}
                className={
                  "calx-sheet__checkbox-hit" +
                  (hit.checked ? " calx-sheet__checkbox-hit--checked" : "")
                }
                style={{ top: `${hit.top}px`, left: `${hit.left}px` }}
                onMouseDown={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                }}
                onClick={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  onCheckboxClick(hit.lineIndex);
                }}
              >
                <span className="calx-sheet__checkbox-box" aria-hidden="true">
                  {hit.checked ? "✓" : ""}
                </span>
              </button>
            ))}
          </div>
        )}

        {/* Anchored overlays (SlashMenu, SelectionBar) */}
        {children}
      </div>
    );
  },
);

/**
 * Full-scale Markdown preview renderer (exact Calx 2.0 heading scale 1.53..1.0,
 * monospace fenced code blocks, blockquotes, checkboxes, and safe links).
 * Used in `readOnly` mode and optional live Preview toggle.
 */
export function MarkdownPreview({
  source,
  readOnly = true,
  onCheckboxClick,
}: {
  source: string;
  readOnly?: boolean;
  onCheckboxClick?: (lineIndex: number) => void;
}) {
  const lines = useMemo(() => parseMarkdownLines(source), [source]);

  if (source.trim().length === 0) {
    return <div className="calx-sheet__preview-empty">暂无正文内容</div>;
  }

  const blocks: ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];

    // Group contiguous fenced code block lines
    if (line.inCodeBlock) {
      const codeLines: string[] = [];
      const startIdx = i;
      while (i < lines.length && lines[i].inCodeBlock) {
        if (!lines[i].codeFence) {
          codeLines.push(lines[i].text);
        }
        i++;
      }
      blocks.push(
        <pre key={`code-${startIdx}`} className="calx-sheet__pv-code">
          <code>{codeLines.join("\n")}</code>
        </pre>,
      );
      continue;
    }

    if (line.text.trim() === "") {
      blocks.push(<div key={`gap-${i}`} className="calx-sheet__pv-gap" />);
      i++;
      continue;
    }

    if (line.headingLevel > 0) {
      const content = line.text.slice(line.headingPrefixLen);
      blocks.push(
        <div
          key={`h-${i}`}
          role="heading"
          aria-level={line.headingLevel}
          className={`calx-sheet__pv-h calx-sheet__pv-h${line.headingLevel}`}
        >
          {renderPreviewInlines(tokenizeInline(content), `pvh-${i}`)}
        </div>,
      );
      i++;
      continue;
    }

    if (line.isHr) {
      blocks.push(<hr key={`hr-${i}`} className="calx-sheet__pv-hr" />);
      i++;
      continue;
    }

    if (line.isQuote) {
      const content = line.text.slice(line.quotePrefixLen);
      blocks.push(
        <blockquote key={`q-${i}`} className="calx-sheet__pv-quote">
          {renderPreviewInlines(tokenizeInline(content), `pvq-${i}`)}
        </blockquote>,
      );
      i++;
      continue;
    }

    if (line.isTask) {
      const content = line.text.slice(line.taskIndentLen + line.taskPrefixLen);
      const lineIndex = line.index;
      blocks.push(
        <div
          key={`task-${i}`}
          className={
            "calx-sheet__pv-task" +
            (line.taskChecked ? " calx-sheet__pv-task--done" : "")
          }
          style={{ paddingLeft: `${Math.min(4, Math.floor(line.taskIndentLen / 2)) * 16}px` }}
        >
          <button
            type="button"
            role="checkbox"
            aria-checked={line.taskChecked}
            disabled={readOnly || !onCheckboxClick}
            className={
              "calx-sheet__pv-checkbox" +
              (line.taskChecked ? " calx-sheet__pv-checkbox--checked" : "")
            }
            onClick={() => onCheckboxClick?.(lineIndex)}
          >
            {line.taskChecked ? "✓" : ""}
          </button>
          <span className="calx-sheet__pv-task-text">
            {renderPreviewInlines(tokenizeInline(content), `pvt-${i}`)}
          </span>
        </div>,
      );
      i++;
      continue;
    }

    if (line.isBullet || line.isOrdered) {
      const marker = line.text.slice(
        line.listIndentLen,
        line.listIndentLen + line.listPrefixLen,
      );
      const content = line.text.slice(line.listIndentLen + line.listPrefixLen);
      blocks.push(
        <div
          key={`list-${i}`}
          className="calx-sheet__pv-list"
          style={{ paddingLeft: `${Math.min(4, Math.floor(line.listIndentLen / 2)) * 16}px` }}
        >
          <span className="calx-sheet__pv-list-marker">
            {line.isBullet ? "•" : marker.trim()}
          </span>
          <span>{renderPreviewInlines(tokenizeInline(content), `pvl-${i}`)}</span>
        </div>,
      );
      i++;
      continue;
    }

    if (line.isTable) {
      blocks.push(
        <div key={`tbl-${i}`} className="calx-sheet__pv-table-row">
          {line.text}
        </div>,
      );
      i++;
      continue;
    }

    blocks.push(
      <p key={`p-${i}`} className="calx-sheet__pv-p">
        {renderPreviewInlines(tokenizeInline(line.text), `pvp-${i}`)}
      </p>,
    );
    i++;
  }

  return <div className="calx-sheet__preview">{blocks}</div>;
}

function renderPreviewInlines(tokens: InlineToken[], prefix: string): ReactNode[] {
  const out: ReactNode[] = [];
  for (let i = 0; i < tokens.length; i++) {
    const tok = tokens[i];
    if (tok.kind === "marker") continue;
    const key = `${prefix}-${i}`;
    switch (tok.kind) {
      case "bold":
        out.push(<strong key={key}>{tok.text}</strong>);
        break;
      case "italic":
        out.push(<em key={key}>{tok.text}</em>);
        break;
      case "strike":
        out.push(<del key={key}>{tok.text}</del>);
        break;
      case "code":
        out.push(
          <code key={key} className="calx-sheet__pv-inline-code">
            {tok.text}
          </code>,
        );
        break;
      case "link": {
        const nextTok = tokens[i + 1];
        const rawHref =
          nextTok?.kind === "marker" && nextTok.text.startsWith("](")
            ? nextTok.text.slice(2, -1).trim()
            : "";
        const safeHref = /^(https?:\/\/|mailto:)/i.test(rawHref) ? rawHref : null;
        if (safeHref) {
          out.push(
            <a
              key={key}
              href={safeHref}
              target="_blank"
              rel="noopener noreferrer"
              className="calx-sheet__pv-link"
            >
              {tok.text}
            </a>,
          );
        } else {
          out.push(
            <span key={key} className="calx-sheet__pv-link">
              {tok.text}
            </span>,
          );
        }
        break;
      }
      default:
        out.push(<span key={key}>{tok.text}</span>);
    }
  }
  return out;
}
