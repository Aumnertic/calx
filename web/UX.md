# Calx 3.0 Web — UX Rationale

Owner: ux-lead. This file is the yardstick for every UI decision on branch `3.0`.
Backend contract: `DESIGN_3.0.md` (unchanged by this redesign).

## 1. Who and when

One person. Glances at the page many times a day — on a phone between things, or
in a pinned desktop tab. Tasks and events mostly arrive from agents via MCP, so the
page is **read-mostly**: look → (maybe) tap once → leave. Tolerance for friction,
guilt and noise is low; the page competes with the work itself for attention.

The real job: *"tell me what I should be doing now, let me start it with no
friction, and never nag me."*

## 2. Principles (the yardstick)

1. **One glance, one answer.** In ≤3 s a first-time user can say what's running,
   for how long, and what the next tap is. Each state has exactly **one** dominant
   element; everything else is visibly secondary (size, weight, contrast).
2. **The clock never stops — so there is no Stop button.** Every control is a
   *switch to another state*: start X, rest, back to X, free. Copy uses verbs of
   moving on, not of halting.
3. **Thumb first, whole-row targets.** On a 390 px phone, state switches live in
   the bottom third; every tap target ≥ 48 px; a task row *is* its own button
   (no tiny play icons, no hover-only affordances).
4. **Present, don't manage.** No forms, chips or badges on the main screen. Task
   attributes appear only when they change the decision, translated into plain
   Chinese ("今晚 23:00 截止", "已过期 1 天", "大块", "费脑"). Internal terms
   (profile weights, scores, `free`, gap_mins) never surface verbatim.
5. **Calm by construction.** No red, no badges counting what's undone, no alarms.
   Rest overtime warms the colour gradually; done/skipped items recede quietly.
6. **Time is a shape.** Today renders as proportional blocks on an axis — what
   was focus, rest, fixed walls, and where "now" sits — never as a log of rows.
   Micro-sessions merge; the eye reads density, not entries.
7. **Typography is the hierarchy.** Few containers, one accent, tabular numerals,
   generous whitespace. If something needs a box to be noticed, it is probably
   not important enough to be on this screen.
8. **Honest sharing.** `/s/:token` is the owner's view minus every control — same
   layout, same truth, zero write affordances.

References used as thinking tools (not copied): iOS Clock/Timer (one giant
number, two clear actions), Things 3 (rows as targets, calm metadata),
Structured (day as a vertical shape), Linear (restraint, typographic hierarchy),
Dieter Rams' "as little design as possible".

## 3. What deserves to exist

| Surface | Decision | Why |
| --- | --- | --- |
| Now (running state + clock) | **Main screen, dominant** | The whole product question. |
| Next 3 suggestions | **Main screen** | "What to tap next"; ranked by backend. |
| Rest of the queue | Collapsed under "其余 N 件" | Rarely needed; still one tap away. |
| Today's time shape | **Main screen, secondary** | Feedback + where the next wall is. |
| Agent proposals | Quiet one-line banner, expands | Only when present; needs human ok. |
| Done / skipped habits | One muted line at list end | Anti-guilt: visible, not loud. |
| Markdown sheet | On demand (row ⋯ / `N` / `E`) | Occasional manual edits. |
| Settings (time windows, appearance, share link) | One sheet behind ⋯ | Set once, rarely touched. |
| Calendar month/week grid, Goals, Tracking panels | **Removed from the web UI** | Not part of "what now"; agents manage them over MCP, backend untouched. Fixed events still appear in today's shape. |

## 4. Directions explored

Mockups: `/home/wx/.gemini/antigravity/scratch/calx-ux/mockups/{a-stack,b-spine,c-focus}.html`
(+ `-desktop.png` / `-mobile.png`).

- **A · Now + Next (stack).** Big state block (label → task → giant count-up →
  one meta line), then three full-width suggestion rows, then a horizontal day
  ribbon. Mobile: fixed bottom dock with the state's two switches. Desktop: two
  columns, today on the right.
- **B · Day spine.** The screen *is* today's vertical timeline; the running state
  is an inline card at "now", and suggestions sit in the next free gap before the
  next fixed wall.
- **C · Single focus.** Full-bleed state field with a centred giant clock and two
  round actions; one "下一件" suggestion and the day bar live in a pull-up drawer.

## 5. Decision: A, with B's spine on desktop and C's typography

ux-critic stress-tested all three against §2 (board #39). **A wins**: it is the
only one that keeps one dominant element *and* thumb-zone switches at both sizes,
and it still works in the free state.

- **B rejected as the main UI** — past blocks fill the top half, the "now" card
  moves with scroll, and a now-card inside a proportional axis collides with a
  wall that is 35 min away (visible in the mockup). Its strength — the day as a
  vertical shape with the next gap labelled — moves to A's empty desktop column.
- **C rejected** — beautiful while working, but in the free state the answer *is*
  a choice among tasks, so C degenerates into A behind a drawer. Stolen: huge thin
  tabular numerals with air, and "one next thing" instead of three while working.

Stolen critic points adopted: layout changes per state (below); no wall clock and
no "free for 25 min" counter (reads as nagging) — free shows time *until the next
wall* instead; durations written as "6 小时 12 分" (never "6:12", which reads as a
time of day); a quiet "先放下" (→ free) for interruptions; connection status only
when broken; logout moved into ⋯; proposals as a header pill that never pushes the
hero down.

**§2.8 revised — share view is a status page.** Observers can't act on
suggestions, and every queued title would leak to whoever holds the link. `/s/`
shows: what's running + how long, today's shape, next fixed event. No queue.

## 6. Layout per state

```
MOBILE 390                         DESKTOP ≥ 900
┌──────────────────────────┐       ┌───────────────────────────────┬──────────────┐
│12月28日 周一 · 低耗清扫  + ⋯│       │ header                        │              │
│                          │       │                               │  今天  6h12m │
│● 专注中 · 19:52 开始      │       │ ● 专注中 · 19:52 开始          │  08 ▇▇       │
│写完论文第三章的实验部分     │       │ 写完论文第三章的实验部分        │  10 ▧▧ 组会   │
│42:17        ← dominant   │       │ 42:17                         │  …           │
│距「和小林对齐需求」35 分钟  │       │ 距「和小林对齐需求」35 分钟      │  20 ▇ ─now─  │
│                          │       │ [休息 5 分钟] [完成]  ⋯         │  21 ▧ 对齐   │
│下一件                     │       │                               │  空档 2.5 h  │
│◯ 回复导师关于开题的邮件  ⋯ │       │ 下一件 / 其余 8 件 ›            │              │
│其余 8 件 ›                │       └───────────────────────────────┴──────────────┘
│今天 ▇▇ ▧ ▇▇▇ ▧ ▇ ▇│▧  6h12m│
│┌────────┐┌─────────────┐ │  ← fixed dock, thumb zone
││  完成   ││ 休息 5 分钟  │ │
│└────────┘└─────────────┘ │
└──────────────────────────┘
```

| State | Dominant | Meta line | Dock (primary right) | List |
| --- | --- | --- | --- | --- |
| **空闲** (free / no session) | Top suggestion title, "现在适合做" | why (plain words) · time until next wall | 休息 5 分钟 · **开始** | "也可以" rows 2–3, 其余 N 件 |
| **专注中** (working) | Count-up `m:ss` / `h:mm:ss` | started at · until next wall · soft window note | 完成 (or 今天做过了) · **休息 5 分钟** | "下一件" ×1 + 其余 N 件 |
| **休息** (resting) | Countdown `m:ss` + thin 5-min bar | — | 空闲 · **回到：上一件** | "下一件" ×1 + 其余 N 件 |
| **多休息了** (overtime) | `+m:ss` in warm tone, bar full | gentle, no alarm | same as resting | same |
| **日程中** (free during a fixed event) | Event title + "记为专注" | until event ends | 休息 · **记为专注** | as free |

Rows are whole-row buttons (tap = start / switch) with one verb on the right
(开始, or 切换 while something is running). No left ring — in Things/Reminders a
ring means "complete", so it would invite the wrong tap. A trailing ⋯ (44 px)
holds 编辑 · 完成/今天做过了 · 今天跳过 · 删除. The free-state hero title is also a
start target (on phones it sits far from the dock). 回到 only offers the task you
stepped away from (ended ≤ 2 min before the rest began), and that task is not
repeated as "下一件". Habits done or skipped today collapse
into one muted line at the end of the queue and stay startable.

Each row's meta line carries **two facts at most**, one separator: *why now*
(due → repeat → one plain reason) and *how big* (小事/中等/大块, or 费脑 when hard).

Plain-language attribute mapping (only shown when it matters):
size → 小事 / 中等 / 大块; hard → 费脑; due → 已过期 N 天 / 今天截止 / 今晚 23:00 截止 / 明天截止;
backend reasons → 重要且紧急, 空档刚好, 适合整块时间, 正是精力好的时候, 容易上手, 今天的习惯 …
Important/urgent alone are *not* labelled — the ranking already expresses them.
The queue header explains the order in one phrase from the active time window
("低耗清扫 · 先清轻松的", "深度专注 · 适合啃难的"), so a ranking that looks odd at
first glance has its reason right above it.

## 7. Visual system

- **Palette**: Calx 2.0 tokens unchanged (`--paper`, `--ink`, `--title`, `--muted`,
  …). State tones are *derived* from them so custom themes carry through:
  `--work: var(--mint)`, `--rest: var(--today)`, `--over: var(--rose)`,
  `--wall: var(--blue)`, `--due: var(--orange)`. State colour appears only on the
  small state dot/label, the rest bar, overtime digits and the day shape.
- **One primary language**: the primary action is always a light-on-dark (or
  dark-on-light) solid pill using `--title`; secondary is an inset outline. No
  accent-coloured buttons competing with state colour. The editor's 保存 and
  selected segments use the same language.
- **Type**: clock = thin (250) tabular numerals, 64–100 px phone / 128 px desktop,
  `m:ss` → `h:mm:ss` (fits 390 px). Task title 24–34 px semibold. Everything else
  13–16 px. Hierarchy comes from size and weight, not boxes: the main screen has
  no cards at all — just rows and hairlines.
- **Day shape**: phone = one 38 px ribbon (focus fill, rest sliver, hatched walls,
  now line, shaded past); desktop = vertical spine cropped to the data, labelled
  blocks, hatched walls, dashed "空档 N 分钟" from now to the next wall. The share
  view shows the spine on phones too, since there is no queue competing for space.
- **Motion**: only the running-state dot breathes; rest overtime warms over 1.2 s;
  everything honours `prefers-reduced-motion`.

## 8. Editor chrome (mechanics untouched)

Header: 编辑 / 添加一件事 · 预览 · 开始做 · **保存** · ✕. 删除 moved out of the header
into the footer (a quiet text link) so it never sits next to 保存. Segments read
小事 / 中等 / 大块 and 轻松 / 费脑 (critic: "轻" is not the opposite of "难");
repeat options say 每天 / 周一到周五 / 工作日（按调休）. Selected segments are solid.
Spring caret, IME handling, slash menu (old aliases 短/中/长/轻/难 still work) and
the Markdown source model are unchanged.

## 9. Not done / proposals

- **Next wall tomorrow** (critic #39.8): late at night the shape could show
  "明早 09:00 站会". `GET /v1/flow` only returns today's events, so this needs a
  backend field (e.g. `next_fixed_event` looking past midnight). Not required for
  the redesign; left as a proposal.
- Undo for "完成" exists (toast, 6 s). Undo for habit "今天做过了" is in the row ⋯.

## 10. Verify

```
cd web && npm run build            # tsc + vite
cargo build                        # embeds web/dist
FONTCONFIG_FILE=/home/wx/.gemini/antigravity/scratch/calx-ux/fonts/fonts.conf \
  node /home/wx/.gemini/antigravity/scratch/calx-e2e/verify.mjs   # 6a–6g UI steps incl. 390 px thumb-zone check
```
