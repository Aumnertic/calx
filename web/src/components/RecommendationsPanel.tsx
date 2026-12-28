import { useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { useCal } from "../store";
import {
  completeFlowTodo,
  markHabitDailyDone,
  markHabitDailySkip,
  openCreateSheet,
  openEditSheet,
  selectFlowTodo,
  startFocus,
} from "../actions";
import { dueLabel, durationLabel } from "../time";
import type { RankedTodo, TaskDifficulty, TaskSize, Todo } from "../types";
import {
  Check,
  ChevronDown,
  Edit,
  Play,
  Plus,
  Reopen,
  Repeat,
  SkipForward,
} from "./Icons";

const SIZE_LABEL: Record<TaskSize, string> = { short: "短", medium: "中", long: "长" };
const DIFF_LABEL: Record<TaskDifficulty, string> = { easy: "轻", hard: "难" };
const WEEKDAY_NAMES = ["", "一", "二", "三", "四", "五", "六", "日"];

function repeatLabel(rule: string | null | undefined): string {
  if (!rule) return "";
  switch (rule) {
    case "daily": return "每日";
    case "weekdays": return "周一至五";
    case "weekends": return "周末";
    case "workdays": return "工作日";
    case "offdays": return "休息日";
    default:
      try {
        const arr = JSON.parse(rule);
        if (Array.isArray(arr)) {
          return `周${arr.map((n) => WEEKDAY_NAMES[Number(n)] ?? n).join("·")}`;
        }
      } catch {
        // fallback to raw rule
      }
      return rule;
  }
}

function AttributeBadges({
  todo,
  effectiveUrgent,
  dueEscalated,
  isOverdue,
}: {
  todo: Todo;
  effectiveUrgent?: boolean;
  dueEscalated?: boolean;
  isOverdue?: boolean;
}) {
  const size = (todo.size ?? "short") as TaskSize;
  const diff = (todo.difficulty ?? "easy") as TaskDifficulty;
  const isHabit = Boolean(todo.repeat_rule);
  const due = dueLabel(todo);

  return (
    <div className="attr-badges">
      {todo.important && <span className="attr-chip important">重要</span>}
      {isOverdue ? (
        <span className="attr-chip overdue">已逾期</span>
      ) : dueEscalated && !todo.urgent ? (
        <span className="attr-chip due-soon">临期</span>
      ) : (todo.urgent || effectiveUrgent) ? (
        <span className="attr-chip urgent">紧急</span>
      ) : null}
      <span className="attr-chip neutral" title={`体量：${SIZE_LABEL[size]}`}>{SIZE_LABEL[size]}</span>
      <span className="attr-chip neutral" data-hard={diff === "hard" || undefined} title={`阻力：${DIFF_LABEL[diff]}`}>
        {DIFF_LABEL[diff]}
      </span>
      {isHabit && (
        <span className="attr-chip habit" title={`重复习惯：${repeatLabel(todo.repeat_rule)}`}>
          <Repeat />习惯
        </span>
      )}
      {due && <span className="attr-due" data-overdue={isOverdue || undefined}>{due}</span>}
    </div>
  );
}

function TopPickCard({
  item,
  index,
  isActive,
  isSelected,
  readOnly,
  flowBusy,
}: {
  item: RankedTodo;
  index: number;
  isActive: boolean;
  isSelected: boolean;
  readOnly: boolean;
  flowBusy: boolean;
}) {
  const { todo, reasons, effective_urgent, due_escalated, is_overdue } = item;
  const isHabit = Boolean(todo.repeat_rule);

  return (
    <motion.article
      layout="position"
      className="rec-card"
      data-active={isActive || undefined}
      data-selected={isSelected || undefined}
      onClick={() => {
        if (!readOnly) selectFlowTodo(todo.id);
      }}
    >
      <span className="rec-sheen" aria-hidden="true" />
      <div className="rec-card-head">
        <span className="rec-rank" aria-label={`推荐第 ${index + 1} 项`}>{index + 1}</span>
        <div className="rec-reasons">
          {reasons.map((r) => (
            <span key={r} className="reason-chip">{r}</span>
          ))}
        </div>
        {!readOnly && (
          <button
            type="button"
            className="icon-btn sm rec-edit-btn"
            title="编辑事项 (E)"
            aria-label={`编辑 ${todo.title}`}
            onClick={(e) => {
              e.stopPropagation();
              openEditSheet(todo);
            }}
          >
            <Edit />
          </button>
        )}
      </div>

      <h3 className="rec-title">{todo.title}</h3>

      <AttributeBadges
        todo={todo}
        effectiveUrgent={effective_urgent}
        dueEscalated={due_escalated}
        isOverdue={is_overdue}
      />

      {!readOnly && (
        <div className="rec-actions">
          {isActive ? (
            <span className="rec-running-pill">
              <i className="live-dot" />专注计时中
            </span>
          ) : (
            <button
              type="button"
              className="btn primary sm"
              disabled={flowBusy}
              onClick={(e) => {
                e.stopPropagation();
                void startFocus({ todo_id: todo.id });
              }}
              title={`开始专注 (${index + 1})`}
            >
              <Play />开始
            </button>
          )}

          {isHabit ? (
            <>
              <button
                type="button"
                className="btn ghost sm"
                onClick={(e) => {
                  e.stopPropagation();
                  void markHabitDailyDone(todo, true);
                }}
                title="标记今日已完成"
              >
                <Check />今日完成
              </button>
              <button
                type="button"
                className="icon-btn sm"
                onClick={(e) => {
                  e.stopPropagation();
                  void markHabitDailySkip(todo, true);
                }}
                title="今日跳过（无负担）"
                aria-label={`今日跳过 ${todo.title}`}
              >
                <SkipForward />
              </button>
            </>
          ) : (
            <button
              type="button"
              className="btn ghost sm"
              onClick={(e) => {
                e.stopPropagation();
                void completeFlowTodo(todo);
              }}
              title="完成任务"
            >
              <Check />完成
            </button>
          )}
        </div>
      )}
    </motion.article>
  );
}

function RestTodoRow({
  item,
  isActive,
  isSelected,
  readOnly,
  flowBusy,
}: {
  item: RankedTodo;
  isActive: boolean;
  isSelected: boolean;
  readOnly: boolean;
  flowBusy: boolean;
}) {
  const { todo, reasons, effective_urgent, due_escalated, is_overdue } = item;
  const isHabit = Boolean(todo.repeat_rule);

  return (
    <li
      className="rec-list-row"
      data-active={isActive || undefined}
      data-selected={isSelected || undefined}
      onClick={() => {
        if (!readOnly) selectFlowTodo(todo.id);
      }}
    >
      <div className="rec-row-body">
        <div className="rec-row-top">
          <span className="rec-row-title">{todo.title}</span>
          {reasons[0] && <span className="reason-chip subtle">{reasons[0]}</span>}
        </div>
        <AttributeBadges
          todo={todo}
          effectiveUrgent={effective_urgent}
          dueEscalated={due_escalated}
          isOverdue={is_overdue}
        />
      </div>
      {!readOnly && (
        <div className="rec-row-actions">
          {isActive ? (
            <span className="rec-running-pill compact"><i className="live-dot" />计时中</span>
          ) : (
            <button
              type="button"
              className="mini-action ok"
              disabled={flowBusy}
              title="开始专注"
              aria-label={`开始专注 ${todo.title}`}
              onClick={(e) => {
                e.stopPropagation();
                void startFocus({ todo_id: todo.id });
              }}
            >
              <Play />
            </button>
          )}
          {isHabit ? (
            <>
              <button
                type="button"
                className="mini-action"
                title="今日已完成"
                aria-label={`今日已完成 ${todo.title}`}
                onClick={(e) => {
                  e.stopPropagation();
                  void markHabitDailyDone(todo, true);
                }}
              >
                <Check />
              </button>
              <button
                type="button"
                className="mini-action"
                title="今日跳过"
                aria-label={`今日跳过 ${todo.title}`}
                onClick={(e) => {
                  e.stopPropagation();
                  void markHabitDailySkip(todo, true);
                }}
              >
                <SkipForward />
              </button>
            </>
          ) : (
            <button
              type="button"
              className="mini-action"
              title="完成任务"
              aria-label={`完成 ${todo.title}`}
              onClick={(e) => {
                e.stopPropagation();
                void completeFlowTodo(todo);
              }}
            >
              <Check />
            </button>
          )}
          <button
            type="button"
            className="mini-action"
            title="编辑"
            aria-label={`编辑 ${todo.title}`}
            onClick={(e) => {
              e.stopPropagation();
              openEditSheet(todo);
            }}
          >
            <Edit />
          </button>
        </div>
      )}
    </li>
  );
}

export function RecommendationsPanel() {
  const flow = useCal((s) => s.flow);
  const readOnly = useCal((s) => s.readOnly);
  const flowBusy = useCal((s) => s.flowBusy);
  const selectedId = useCal((s) => s.selectedFlowTodoId);

  const [restOpen, setRestOpen] = useState(false);
  const [doneHabitsOpen, setDoneHabitsOpen] = useState(false);
  const [skippedOpen, setSkippedOpen] = useState(false);

  if (!flow) return null;

  const activeWorkingTodoId =
    flow.current_session?.kind === "working" ? flow.current_session.todo_id : null;

  const gapText =
    flow.active_event
      ? "硬日程进行中"
      : flow.gap_mins != null
      ? `距下一硬日程空档 ${durationLabel(flow.gap_mins)}`
      : "今日后续空档充足";

  return (
    <section className="rec-panel" aria-label="此刻推荐">
      <div className="rec-panel-head">
        <div className="rec-panel-title">
          <h2>此刻推荐</h2>
          <span className="rec-gap-pill" data-tight={flow.gap_mins != null && flow.gap_mins < 30 || undefined}>
            {gapText}
          </span>
        </div>
        {!readOnly && (
          <span className="rec-kbd-hint">1–3 开始 · N 新建 · E 编辑</span>
        )}
      </div>

      {flow.top3.length > 0 ? (
        <div className="rec-top3-grid">
          {flow.top3.map((item, idx) => (
            <TopPickCard
              key={item.todo.id}
              item={item}
              index={idx}
              isActive={activeWorkingTodoId === item.todo.id}
              isSelected={selectedId === item.todo.id}
              readOnly={readOnly}
              flowBusy={flowBusy}
            />
          ))}
        </div>
      ) : (
        <div className="rec-empty">
          <p>此刻没有待推进事项</p>
          {!readOnly && (
            <button type="button" className="btn ghost sm" onClick={() => openCreateSheet()}>
              <Plus />新建事项
            </button>
          )}
        </div>
      )}

      {/* Expandable Rest (其余待办) */}
      {flow.rest.length > 0 && (
        <div className="rec-drawer">
          <button
            type="button"
            className="rec-drawer-toggle"
            aria-expanded={restOpen}
            onClick={() => setRestOpen((v) => !v)}
          >
            <ChevronDown className={restOpen ? "rot" : undefined} />
            <span>其余待办</span>
            <em>{flow.rest.length}</em>
          </button>
          <AnimatePresence initial={false}>
            {restOpen && (
              <motion.ul
                className="rec-list"
                initial={{ opacity: 0, height: 0 }}
                animate={{ opacity: 1, height: "auto" }}
                exit={{ opacity: 0, height: 0 }}
                transition={{ duration: 0.2 }}
              >
                {flow.rest.map((item) => (
                  <RestTodoRow
                    key={item.todo.id}
                    item={item}
                    isActive={activeWorkingTodoId === item.todo.id}
                    isSelected={selectedId === item.todo.id}
                    readOnly={readOnly}
                    flowBusy={flowBusy}
                  />
                ))}
              </motion.ul>
            )}
          </AnimatePresence>
        </div>
      )}

      {/* Collapsible Completed Habits Today (remains 1-tap clickable to start FocusSession!) */}
      {flow.completed_today.length > 0 && (
        <div className="rec-drawer calm">
          <button
            type="button"
            className="rec-drawer-toggle"
            aria-expanded={doneHabitsOpen}
            onClick={() => setDoneHabitsOpen((v) => !v)}
          >
            <ChevronDown className={doneHabitsOpen ? "rot" : undefined} />
            <span>今日已完成习惯</span>
            <em>{flow.completed_today.length}</em>
            {!readOnly && <small>仍可点击继续计时</small>}
          </button>
          <AnimatePresence initial={false}>
            {doneHabitsOpen && (
              <motion.ul
                className="rec-list"
                initial={{ opacity: 0, height: 0 }}
                animate={{ opacity: 1, height: "auto" }}
                exit={{ opacity: 0, height: 0 }}
                transition={{ duration: 0.2 }}
              >
                {flow.completed_today.map((todo) => {
                  const isActive = activeWorkingTodoId === todo.id;
                  return (
                    <li
                      key={todo.id}
                      className="rec-list-row habit-done"
                      data-active={isActive || undefined}
                      onClick={() => {
                        if (!readOnly && !isActive && !flowBusy) {
                          void startFocus({ todo_id: todo.id });
                        }
                      }}
                      title={readOnly ? undefined : isActive ? "正在计时" : "点击继续正计时专注"}
                    >
                      <div className="rec-row-body">
                        <div className="rec-row-top">
                          <span className="habit-done-check" aria-hidden="true"><Check /></span>
                          <span className="rec-row-title">{todo.title}</span>
                          {todo.repeat_rule && (
                            <span className="attr-chip habit">{repeatLabel(todo.repeat_rule)}</span>
                          )}
                        </div>
                      </div>
                      {!readOnly && (
                        <div className="rec-row-actions">
                          {isActive ? (
                            <span className="rec-running-pill compact"><i className="live-dot" />计时中</span>
                          ) : (
                            <button
                              type="button"
                              className="btn ghost sm"
                              disabled={flowBusy}
                              onClick={(e) => {
                                e.stopPropagation();
                                void startFocus({ todo_id: todo.id });
                              }}
                              title="继续专注正计时"
                            >
                              <Play />继续计时
                            </button>
                          )}
                          <button
                            type="button"
                            className="mini-action"
                            title="撤回今日完成"
                            aria-label={`撤回今日完成 ${todo.title}`}
                            onClick={(e) => {
                              e.stopPropagation();
                              void markHabitDailyDone(todo, false);
                            }}
                          >
                            <Reopen />
                          </button>
                          <button
                            type="button"
                            className="mini-action"
                            title="编辑"
                            aria-label={`编辑 ${todo.title}`}
                            onClick={(e) => {
                              e.stopPropagation();
                              openEditSheet(todo);
                            }}
                          >
                            <Edit />
                          </button>
                        </div>
                      )}
                    </li>
                  );
                })}
              </motion.ul>
            )}
          </AnimatePresence>
        </div>
      )}

      {/* Collapsible Skipped Habits Today */}
      {flow.skipped_today.length > 0 && (
        <div className="rec-drawer calm">
          <button
            type="button"
            className="rec-drawer-toggle"
            aria-expanded={skippedOpen}
            onClick={() => setSkippedOpen((v) => !v)}
          >
            <ChevronDown className={skippedOpen ? "rot" : undefined} />
            <span>今日已跳过</span>
            <em>{flow.skipped_today.length}</em>
          </button>
          <AnimatePresence initial={false}>
            {skippedOpen && (
              <motion.ul
                className="rec-list"
                initial={{ opacity: 0, height: 0 }}
                animate={{ opacity: 1, height: "auto" }}
                exit={{ opacity: 0, height: 0 }}
                transition={{ duration: 0.2 }}
              >
                {flow.skipped_today.map((todo) => (
                  <li key={todo.id} className="rec-list-row habit-skipped">
                    <div className="rec-row-body">
                      <div className="rec-row-top">
                        <span className="rec-row-title">{todo.title}</span>
                        {todo.repeat_rule && (
                          <span className="attr-chip neutral">{repeatLabel(todo.repeat_rule)}</span>
                        )}
                      </div>
                    </div>
                    {!readOnly && (
                      <div className="rec-row-actions">
                        <button
                          type="button"
                          className="btn ghost sm"
                          onClick={() => void markHabitDailySkip(todo, false)}
                          title="撤回今日跳过"
                        >
                          <Reopen />恢复今日
                        </button>
                        <button
                          type="button"
                          className="mini-action"
                          title="编辑"
                          aria-label={`编辑 ${todo.title}`}
                          onClick={() => openEditSheet(todo)}
                        >
                          <Edit />
                        </button>
                      </div>
                    )}
                  </li>
                ))}
              </motion.ul>
            )}
          </AnimatePresence>
        </div>
      )}
    </section>
  );
}
