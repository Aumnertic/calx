# Calx 3.0 — Frozen Engineering Design Contract

**Status**: Frozen Architecture Contract for Branch `3.0`  
**Repository**: `Aumnertic/calx` (branch `3.0`, branched from `main`)  
**Scope**: Backend (Rust / Axum / SQLite / MCP), Frontend Execution Surface (React 19 / TypeScript / Vite), and Calx 2.0–ported Markdown Sheet Editor (`web/src/editor/*`).

> **Core Product Thesis**  
> Calx 3.0 turns Calx from a calendar-first CRUD tool into a calm, zero-guilt, read-mostly **24/7 execution flow system**. Fixed calendar events act as hard timeline walls that carve out free gaps; one-off tasks and repeating habits share one unified `ActionItem` model described by 4 objective attributes; a continuous `FocusSession` stream tracks real time without countdown stress on work; and `TimeProfile` windows softly weight recommendations by energy and time-of-day without ever interrupting deep focus.

---

## Table of Contents

- [A. Core Domain Model (4 Entities)](#a-core-domain-model-4-entities)
- [B. Exact SQLite DDL (`migrations/0006_flow_and_ranking.sql`)](#b-exact-sqlite-ddl-migrations0006_flow_and_rankingsql)
- [C. Recommendation Scoring Algorithm & Deterministic Tie-Breaker](#c-recommendation-scoring-algorithm--deterministic-tie-breaker)
- [D. REST API, SSE, Read-Only Public Share, & MCP Contracts](#d-rest-api-sse-read-only-public-share--mcp-contracts)
- [E. Frontend Architecture & Strict Module Ownership Split](#e-frontend-architecture--strict-module-ownership-split)
- [F. Verification & Backward-Compatibility Checklist](#f-verification--backward-compatibility-checklist)

---

## A. Core Domain Model (4 Entities)

All timestamps are UTC epoch milliseconds (`i64`, `*_ms`). Local civil dates are `YYYY-MM-DD` strings interpreted in `config.timezone` (default `Asia/Shanghai`). All IDs are UUIDv7 strings (`db::new_id()`) unless noted as deterministic seed IDs.

### A.1 `FixedEvent` (Reuses `calendar_events`)

- **Role**: Locked timeline walls (classes, meetings, flights, hard appointments, and point deadlines/reminders).
- **Invariants**:
  1. Reuses `calendar_events`, `calendar_event_revisions`, `visible_calendar_events`, RRULE expansion (`events::range`), ICS import/export, and Google Calendar sync untouched.
  2. **Excluded from free-time priority ranking**: `FixedEvent` rows never appear in `top3` or `rest`.
  3. **Gap-cutting walls**: Confirmed, non-all-day span events (`status = 'confirmed'`, `all_day = 0`, `event_kind = 'span'`, `end_at_ms > start_at_ms`) cut intraday free gaps for the ranking engine (reusing `events::range` and the gap-scanning model of `views::free_slots`).
     - All-day events (`all_day = 1`, e.g., holidays/travel banners) remain visible in `today_events` and keep their existing behavior in `GET /v1/free-slots`, but do **not** collapse intraday `gap_mins` to `0` in `GET /v1/flow`.
     - Zero-duration point events (`event_kind IN ('deadline', 'reminder')`) do not split continuous time gaps, matching `views::free_slots`.
  4. **Hard reminders**: Continue to trigger via existing `GET /v1/reminders/due`.
  5. **Tentative proposals**: Events with `status = 'tentative'` appear in `pending_proposals.events` for 1-tap human confirm/dismiss and do not cut gaps until confirmed.

### A.2 `ActionItem` (Evolves `todos`)

Unifies one-off tasks and repeating habits in the existing `todos` table while remaining 100% backward-compatible with existing tests, Google Tasks sync, `goals`, and `tracked_items`.

- **Preserved Fields**:
  `id`, `list_slug` (default `'inbox'`), `parent_id`, `source`, `external_id`, `source_ref`, `title`, `notes` (raw Markdown body), `due_date` (`YYYY-MM-DD`), `due_at_ms`, `scheduled_event_id`, `goal_id`, `tracked_item_id`, `status` (`'tentative'|'todo'|'done'|'cancelled'|'dismissed'`), `priority` (`0..=3`, default `2`), `completed_at_ms`, `version`, `created_at_ms`, `updated_at_ms`.

- **4 Objective Attribute Fields (NEW)**:
  | Column | Rust / TS Type | Default | Constraint | Semantics |
  | --- | --- | --- | --- | --- |
  | `important` | `bool` (`INTEGER 0/1`) | `false` (`0`) | `IN (0, 1)` | High long-term leverage / impact |
  | `urgent` | `bool` (`INTEGER 0/1`) | `false` (`0`) | `IN (0, 1)` | Stored explicit urgency flag |
  | `size` | `'short' \| 'medium' \| 'long'` | `'short'` | `IN ('short','medium','long')` | **Magnitude ONLY — NEVER a countdown timer**. Used solely for TimeProfile & gap fit. |
  | `difficulty` | `'easy' \| 'hard'` | `'easy'` | `IN ('easy','hard')` | Cognitive friction / startup resistance |

- **Automatic Due-Date Urgency Escalation (Rank-Time Only)**:
  - Computed dynamically during ranking; **never mutates** the persisted `urgent` column.
  - Given `now_ms`, `zone = time::zone(&config.timezone)`, and `today_date = time::day_of(now_ms, &zone).to_string()`:
    - `is_overdue`:
      - `due_at_ms.is_some_and(|ts| ts < now_ms)`, OR
      - `due_date.as_deref().is_some_and(|d| d < today_date.as_str())`
    - `due_within_24h`:
      - `due_at_ms.is_some_and(|ts| ts >= now_ms && ts <= now_ms + 86_400_000)`, OR
      - `due_date.as_deref().is_some_and(|d| d == today_date.as_str())` (equivalent to `midnight(due_date + 1 day, zone) <= now_ms + 86_400_000`, so a date-only task escalates throughout its due day and whenever overdue, without midnight-boundary jitter)
    - `due_escalated = is_overdue || due_within_24h`
    - `effective_urgent = todo.urgent || due_escalated`

- **Repeating Habit Fields (NEW)**:
  | Column | Rust / TS Type | Default | Semantics |
  | --- | --- | --- | --- |
  | `repeat_rule` | `Option<String>` (`TEXT`) | `NULL` | `NULL` = one-off task. Non-null = repeating habit. |
  | `daily_done_date` | `Option<String>` (`TEXT`) | `NULL` | `YYYY-MM-DD`. Anti-guilt "done today" stamp. Leaves `status = 'todo'` and keeps the item clickable for further count-up `FocusSession` tracking. |
  | `daily_skipped_date` | `Option<String>` (`TEXT`) | `NULL` | `YYYY-MM-DD`. Cleanly skips today's occurrence without guilt or streak penalty. |

  - **Valid `repeat_rule` grammar** (validated and canonicalized in `src/todos.rs`):
    - `"daily"`: active every calendar day.
    - `"weekdays"`: active Monday–Friday (ISO weekday `1..=5`).
    - `"weekends"`: active Saturday–Sunday (ISO weekday `6..=7`).
    - `"workdays"`: active when `workdays::is_off_day(conn, date) == false` (respects State Council holiday/make-up workday notices).
    - `"offdays"`: active when `workdays::is_off_day(conn, date) == true`.
    - Custom weekday JSON array string: e.g. `"[1,3,5]"` (ISO `1` = Monday … `7` = Sunday). Must parse as a non-empty JSON array of unique integers in `1..=7`; normalized on write to sorted deduplicated compact JSON (e.g. `"[1,3,5]"`).
  - **Lifecycle separation**:
    - One-off task (`repeat_rule IS NULL`): completed via `POST /v1/todos/{id}/complete` (`status = 'done'`). Rejects `daily-done` / `daily-skip` with `409 Conflict`.
    - Repeating habit (`repeat_rule IS NOT NULL`): daily completion uses `POST /v1/todos/{id}/daily-done` (sets `daily_done_date = date`, clears `daily_skipped_date` if matching `date`); daily skip uses `POST /v1/todos/{id}/daily-skip` (sets `daily_skipped_date = date`, clears `daily_done_date` if matching `date`). Calling `complete` on a habit permanently retires it (`status = 'done'`).
    - `daily_done_date` and `daily_skipped_date` are validated as `YYYY-MM-DD` whenever non-null.

- **Markdown Body (`notes`)**:
  - Stored verbatim as raw UTF-8 Markdown. Never round-tripped through a rich-text serializer.
  - Supports clickable `- [ ] ` / `- [x] ` checkboxes (toggling updates only that line in `notes` and patches via `PATCH /v1/todos/{id}`).

- **Google Tasks Sync Compatibility (`src/sync/google_tasks.rs`)**:
  - When pulling remote Google Tasks updates in `google_tasks.rs`, preserve local `important`, `urgent`, `size`, `difficulty`, `repeat_rule`, `daily_done_date`, and `daily_skipped_date` from `old.map(|t| &t.fields)` (with defaults if creating a brand-new todo from Google Tasks).

### A.3 `FocusSession` (NEW Table: `focus_sessions`)

A continuous 24/7 ledger of time states.

- **Invariants**:
  1. **Single open row**: At most one row in `focus_sessions` has `ended_at_ms IS NULL`, enforced at the database layer via `CREATE UNIQUE INDEX idx_focus_sessions_open ON focus_sessions((1)) WHERE ended_at_ms IS NULL`.
  2. **Kinds**:
     - `'working'`: **Pure count-up** (`rest_target_secs` MUST be `NULL`). Optional `todo_id` OR `event_id` (mutually exclusive: at most one may be non-null; both may be null for ad-hoc focus with `label`). Zero countdown timer, zero alarm.
     - `'resting'`: Default `rest_target_secs = 300` (5 minutes; allowed `60..=7200`). `todo_id` and `event_id` MUST be `NULL`. Frontend counts down from `rest_target_secs` to `0`, then smoothly shifts color to **overtime count-up** (`+MM:SS`) with zero audible alarm or forced stop.
     - `'free'`: Unstructured / unallocated time (`rest_target_secs`, `todo_id`, `event_id` all `NULL`). Pure count-up.
  3. **Atomic Switch**:
     - `POST /v1/flow/start`, `POST /v1/flow/rest`, and `POST /v1/flow/free` run inside a single `db.write()` `IMMEDIATE` transaction:
       1. Read `now = db::change_time(tx)?` (guarantees monotonic cursor & SSE wakeup).
       2. If an open row exists (`ended_at_ms IS NULL`), close it with `ended_at_ms = max(started_at_ms, now)`, `updated_at_ms = now`.
       3. Insert the new open row with `started_at_ms = now`, `ended_at_ms = NULL`, `created_at_ms = now`, `updated_at_ms = now`.
     - Because `db::change_time(tx)` advances `change_clock`, `Db::write` automatically publishes on the `watch` channel, emitting an SSE `event: change` on both `/v1/sync/stream` and `/v1/public/{token}/stream`.
  4. **Todo Completion Interaction**:
     - Completing or cancelling a todo (`todos::action` with `"complete"` or `"cancel"`) while an open `working` session references `todo_id = id` automatically closes that session at `now` and opens a `'free'` session inside the same transaction, preventing orphaned active sessions.
     - Marking a repeating habit `daily-done` does **NOT** close an active `working` session (supports continuing count-up tracking after hitting today's goal).
  5. **Cold Start (No Open Session)**:
     - `GET /v1/flow` is strictly read-only and never writes to SQLite. When `focus_sessions` has no open row, `current_session` is `null` (interpreted by UI as idle `free` state until the user triggers `start`, `rest`, or `free`).

### A.4 `TimeProfile` (NEW Table: `time_profiles`)

Configurable daily time-window weight sets integrated with `src/workdays.rs`.

- **Workdays Integration (`src/workdays.rs`)**:
  Add read helper `pub fn day_status(conn: &Connection, date: &str) -> Result<DayStatus>`:
  ```rust
  #[derive(Clone, Debug, PartialEq, Eq, Serialize)]
  pub struct DayStatus {
      pub date: String,
      pub is_off_day: bool,
      /// "official_notice" when date is present in workdays table, otherwise "weekday_default".
      pub source: &'static str,
      pub holiday_name: Option<String>,
  }
  ```
  - Query `SELECT off_day, name FROM workdays WHERE date = ?1`.
  - If present: `is_off_day = (off_day != 0)`, `source = "official_notice"`, `holiday_name = Some(name)`.
  - If absent: parse `jiff::civil::Date`; `is_off_day = matches!(d.weekday(), Weekday::Saturday | Weekday::Sunday)`, `source = "weekday_default"`, `holiday_name = None`.
  - `active_day_type = if day_status.is_off_day { "off_day" } else { "workday" }`.

- **Window Matching & Fallback**:
  - Let `local_min = local_dt.hour() as i32 * 60 + local_dt.minute() as i32` (`0..=1439`).
  - Match the unique row in `time_profiles` where `day_type = active_day_type AND start_min <= local_min AND local_min < end_min`.
  - Non-overlap invariant: within any `day_type`, windows are strictly disjoint (`w[i].end_min <= w[i+1].start_min`), with `0 <= start_min < end_min <= 1440`.
  - **Built-in Fallback ("自由时间")**: Any minute not covered by a configured row resolves to the synthetic fallback profile:
    - `id = "fallback-free"`, `name = "自由时间"`, `is_fallback = true`, `start_min = gap_start` (or `0`), `end_min = gap_end` (or `1440`), weights:
      `w_important = 1.0`, `w_urgent = 1.4`, `w_size_short = 0.4`, `w_size_medium = 0.1`, `w_size_long = -0.2`, `w_diff_easy = 0.4`, `w_diff_hard = -0.3`.

- **Soft Boundaries Only (Zero Interruption)**:
  - Crossing into a new `TimeProfile` window **never** fires alarms, **never** creates reminders, and **never** stops or pauses an active `FocusSession`.
  - Instead, `GET /v1/flow` computes `soft_nudge`:
    - If `current_session` is `Some(s)` with `s.kind == "working"`:
      - Resolve the TimeProfile active at `s.started_at_ms` (using that timestamp's local date/day_type/minute).
      - If `previous_profile.id != active_profile.id`:
        - `window_changed_since_session_start = true`
        - `previous_profile_name = Some(previous_profile.name)`
        - `message = Some(format!("已进入「{}」时段，当前专注不会被中断，完成后可顺势切换", active_profile.name))`
      - Else `window_changed_since_session_start = false`, `message = None`.
    - Also includes `next_window: Option<NextTimeWindow>` = earliest configured window for `active_day_type` today with `start_min > local_min`, reporting `{ id, name, start_min, end_min, starts_in_mins }`.

---

## B. Exact SQLite DDL (`migrations/0006_flow_and_ranking.sql`)

In `src/db.rs`:
- Bump supported `user_version` upper bound from `5` to `6`.
- Add:
  ```rust
  if version < 6 {
      tx.execute_batch(include_str!("../migrations/0006_flow_and_ranking.sql"))?;
      tx.pragma_update(None, "user_version", 6)?;
  }
  ```

Exact contents of `migrations/0006_flow_and_ranking.sql`:

```sql
-- Calx 3.0: ActionItem attributes & repeating habits, 24/7 FocusSession stream, and TimeProfile windows.

-- 1. Evolve todos into unified ActionItems (backward-compatible defaults for all existing rows)
ALTER TABLE todos ADD COLUMN important INTEGER NOT NULL DEFAULT 0 CHECK (important IN (0, 1));
ALTER TABLE todos ADD COLUMN urgent INTEGER NOT NULL DEFAULT 0 CHECK (urgent IN (0, 1));
ALTER TABLE todos ADD COLUMN size TEXT NOT NULL DEFAULT 'short'
  CHECK (size IN ('short', 'medium', 'long'));
ALTER TABLE todos ADD COLUMN difficulty TEXT NOT NULL DEFAULT 'easy'
  CHECK (difficulty IN ('easy', 'hard'));
ALTER TABLE todos ADD COLUMN repeat_rule TEXT;
ALTER TABLE todos ADD COLUMN daily_done_date TEXT;
ALTER TABLE todos ADD COLUMN daily_skipped_date TEXT;

CREATE INDEX idx_todos_flow_active
  ON todos(status, repeat_rule, important, urgent, size, difficulty)
  WHERE status = 'todo';

-- 2. 24/7 continuous FocusSession stream (at most one open row where ended_at_ms IS NULL)
CREATE TABLE focus_sessions (
  id                TEXT PRIMARY KEY,                -- UUIDv7
  kind              TEXT NOT NULL CHECK (kind IN ('working', 'resting', 'free')),
  todo_id           TEXT REFERENCES todos(id) ON DELETE SET NULL,
  event_id          TEXT REFERENCES calendar_events(id) ON DELETE SET NULL,
  label             TEXT NOT NULL DEFAULT '',
  rest_target_secs  INTEGER CHECK (
                      (kind = 'resting' AND rest_target_secs BETWEEN 60 AND 7200)
                      OR (kind <> 'resting' AND rest_target_secs IS NULL)
                    ),
  started_at_ms     INTEGER NOT NULL,
  ended_at_ms       INTEGER CHECK (ended_at_ms IS NULL OR ended_at_ms >= started_at_ms),
  created_at_ms     INTEGER NOT NULL,
  updated_at_ms     INTEGER NOT NULL,
  CHECK (todo_id IS NULL OR event_id IS NULL),
  CHECK (kind = 'working' OR (todo_id IS NULL AND event_id IS NULL))
);

CREATE UNIQUE INDEX idx_focus_sessions_open
  ON focus_sessions((1))
  WHERE ended_at_ms IS NULL;

CREATE INDEX idx_focus_sessions_window
  ON focus_sessions(started_at_ms, ended_at_ms);

CREATE INDEX idx_focus_sessions_todo
  ON focus_sessions(todo_id, started_at_ms)
  WHERE todo_id IS NOT NULL;

CREATE INDEX idx_focus_sessions_updated
  ON focus_sessions(updated_at_ms);

-- 3. Configurable daily TimeProfile windows (separate sets for workday vs off_day)
CREATE TABLE time_profiles (
  id             TEXT PRIMARY KEY,
  day_type       TEXT NOT NULL CHECK (day_type IN ('workday', 'off_day')),
  name           TEXT NOT NULL,
  start_min      INTEGER NOT NULL CHECK (start_min BETWEEN 0 AND 1439),
  end_min        INTEGER NOT NULL CHECK (end_min BETWEEN 1 AND 1440 AND end_min > start_min),
  w_important    REAL NOT NULL DEFAULT 1.0,
  w_urgent       REAL NOT NULL DEFAULT 1.0,
  w_size_short   REAL NOT NULL DEFAULT 0.0,
  w_size_medium  REAL NOT NULL DEFAULT 0.0,
  w_size_long    REAL NOT NULL DEFAULT 0.0,
  w_diff_easy    REAL NOT NULL DEFAULT 0.0,
  w_diff_hard    REAL NOT NULL DEFAULT 0.0,
  sort_order     INTEGER NOT NULL DEFAULT 0,
  updated_at_ms  INTEGER NOT NULL
);

CREATE INDEX idx_time_profiles_lookup
  ON time_profiles(day_type, start_min, end_min);

CREATE INDEX idx_time_profiles_updated
  ON time_profiles(updated_at_ms);

-- 4. Seed default workday and off-day TimeProfiles (idempotent)
INSERT OR IGNORE INTO time_profiles (
  id, day_type, name, start_min, end_min,
  w_important, w_urgent, w_size_short, w_size_medium, w_size_long, w_diff_easy, w_diff_hard,
  sort_order, updated_at_ms
) VALUES
  -- Workday defaults
  ('wd-deep-focus',  'workday', '深度专注', 540,  720,  2.2, 1.6, -0.3, 0.5,  1.4, -0.2,  1.3, 1, 0),
  ('wd-core-exec',   'workday', '核心推进', 840,  1080, 1.8, 2.0,  0.1, 1.0,  0.6,  0.2,  0.6, 2, 0),
  ('wd-light-sweep', 'workday', '低耗清扫', 1140, 1260, 0.9, 2.0,  1.5, 0.2, -1.2,  1.4, -1.2, 3, 0),
  -- Off-day defaults
  ('off-morning',    'off_day', '晨间整块', 600,  750,  1.9, 1.5,  0.0, 0.7,  1.0,  0.1,  0.8, 1, 0),
  ('off-easy-flow',  'off_day', '轻松推进', 900,  1080, 1.4, 1.7,  0.8, 0.9, -0.3,  0.9, -0.4, 2, 0);
```

---

## C. Recommendation Scoring Algorithm & Deterministic Tie-Breaker

Implemented in `src/flow.rs` as pure, deterministic functions (taking explicit `now_ms: i64` and `timezone: &str` so unit tests can assert exact scores and ordering across every edge case).

### C.1 Eligible Candidate Partitioning

Query all rows from `todos` where `status = 'todo'`. Partition into four buckets for local civil date `today_date`:

1. **Not scheduled today**: `repeat_rule` is `Some(rule)` and `!repeat_matches_date(rule, today_date, day_status.is_off_day)` -> omitted from today's flow lists.
2. **`completed_today`**: `repeat_rule.is_some()` AND scheduled today AND `daily_done_date.as_deref() == Some(today_date)`. Excluded from ranking; returned in `completed_today` (sorted by `updated_at_ms DESC, id ASC`) and **remains clickable** to start a count-up `working` session.
3. **`skipped_today`**: `repeat_rule.is_some()` AND scheduled today AND `daily_done_date.as_deref() != Some(today_date)` AND `daily_skipped_date.as_deref() == Some(today_date)`. Excluded from ranking; returned in `skipped_today` (sorted by `updated_at_ms DESC, id ASC`).
4. **`eligible`**: all remaining rows (`repeat_rule IS NULL`, OR scheduled today and neither done nor skipped today).

### C.2 Next FixedEvent & Gap Calculation

1. Compute `[day_start_ms, day_end_ms)` for `today_date` in `config.timezone`.
2. Expand confirmed calendar events in `[day_start_ms, day_end_ms)` using `events::range(db, &EventQuery::default(), day_start_ms, day_end_ms)`.
3. Return all expanded occurrences in `today_events`.
4. Filter to intraday walls: `e.fields.all_day == false && e.fields.event_kind == "span" && e.fields.end() > e.fields.start()`.
5. Let:
   - `active_event`: first wall with `start <= now_ms && end > now_ms` (earliest `start`, then `occurrence_id`).
   - `next_fixed_event`: first wall with `start > now_ms` (earliest `start`, then `occurrence_id`).
6. Compute `gap_mins: Option<i64>`:
   - If `active_event.is_some()` -> `Some(0)`
   - Else if `let Some(next) = &next_fixed_event` -> `Some(((next.event.fields.start() - now_ms) / 60_000).max(0))`
   - Else -> `None` (unconstrained runway for the rest of the day).

### C.3 Exact Score Formula

Let `p` be `active_profile` (matching `TimeProfile` window or `fallback-free`). For each `t` in `eligible`:

1. **Effective Urgency & Due Escalation**:
   - `is_overdue = t.due_at_ms.is_some_and(|ts| ts < now_ms) || t.due_date.as_deref().is_some_and(|d| d < today_date)`
   - `due_within_24h = t.due_at_ms.is_some_and(|ts| ts >= now_ms && ts <= now_ms + 86_400_000) || t.due_date.as_deref().is_some_and(|d| d == today_date)`
   - `due_escalated = is_overdue || due_within_24h`
   - `effective_urgent = t.urgent || due_escalated`
   - `due_bonus` (light overdue tie-lift only, so `TimeProfile` weights genuinely govern priority across windows while due proximity escalates `effective_urgent`):
     - `is_overdue` -> `+0.3`
     - otherwise -> `0.0`

2. **TimeProfile Attribute Score (`attr_score`)**:
   ```
   attr_score =
       (1.0 if t.important        else 0.0) * p.w_important
     + (1.0 if effective_urgent   else 0.0) * p.w_urgent
     + match t.size {
         "short"  => p.w_size_short,
         "medium" => p.w_size_medium,
         "long"   => p.w_size_long,
       }
     + match t.difficulty {
         "easy" => p.w_diff_easy,
         "hard" => p.w_diff_hard,
       }
   ```

3. **Next-FixedEvent Gap Awareness (`gap_adj`)**:
   | `gap_mins` | `size = 'short'` | `size = 'medium'` | `size = 'long'` | Rationale |
   | --- | ---: | ---: | ---: | --- |
   | `Some(g)` where `g < 30` | `+1.2` | `-1.2` | `-4.0` | Strongly suppress `long` in `<30m` gaps; lift `short` |
   | `Some(g)` where `30 <= g < 75` | `+0.3` | `+0.4` | `-1.5` | Penalize `long` in `<75m` gaps; favor `medium`/`short` |
   | `None` or `g >= 75` | `0.0` | `0.0` | `0.0` | Open runway |

4. **Unstarted Today's Habit Lift (`habit_bonus`)**:
   - Let `worked_today_todo_ids: HashSet<String>` be the set of `todo_id` values present in `today_sessions` where `kind = 'working'`.
   - `is_unstarted_today_habit = t.repeat_rule.is_some() && !worked_today_todo_ids.contains(&t.id)`
   - `habit_bonus = if is_unstarted_today_habit { 0.4 } else { 0.0 }`

5. **Total Deterministic Score**:
   ```
   raw_score   = attr_score + due_bonus + gap_adj + habit_bonus
   score_milli = (raw_score * 1000.0).round() as i64
   score       = (score_milli as f64) / 1000.0
   ```

### C.4 Deterministic Tie-Breaker Order

Sort `eligible` using a total order on tuple `(key_a)` vs `(key_b)`:

1. `score_milli` **DESC** (higher score first)
2. **Imminent / overdue due** (`due_tier` **ASC**, then `effective_due_ms` **ASC**):
   - `due_tier = 0` if `is_overdue`
   - `due_tier = 1` if `due_within_24h`
   - `due_tier = 2` if `due_at_ms.is_some() || due_date.is_some()` (future due)
   - `due_tier = 3` otherwise (no due)
   - `effective_due_ms = due_at_ms.unwrap_or_else(|| due_date_end_ms.unwrap_or(i64::MAX))` where `due_date_end_ms = midnight(due_date + 1 day, zone)`.
3. **Unstarted today's habit**: `is_unstarted_today_habit` **DESC** (`true` before `false`).
4. **Oldest creation time**: `created_at_ms` **ASC**.
5. **Final lexical tie-breaker**: `id` **ASC**.

### C.5 Concise Chinese Reason Labels (`reasons`, max 2 chips)

Evaluate the following ordered rules and collect up to **2** distinct non-empty labels:

1. `is_overdue` -> `"已逾期"`
2. `!is_overdue && due_within_24h` -> `"24h内截止"`
3. `t.important && effective_urgent` -> `"重要紧急"`
4. `gap_mins.is_some_and(|g| g < 30) && t.size == "short"` -> `"空档正好"`
5. `t.size == "long" && p.w_size_long >= 1.0 && gap_mins.is_none_or(|g| g >= 75)` -> `"适合整块专注"`
6. `t.difficulty == "hard" && p.w_diff_hard >= 0.8` -> `"高能窗口匹配"`
7. `(t.size == "short" || t.difficulty == "easy") && (p.w_size_short >= 1.0 || p.w_diff_easy >= 1.0)` -> `"轻快易起手"`
8. `t.repeat_rule.is_some()` -> `"今日习惯"`
9. `t.important` -> `"重要事项"`
10. `effective_urgent` -> `"紧急推进"`
11. Fallback (if still empty) -> `"随时可开始"`

Return both `reasons: Vec<String>` (len 1..=2) and `reason: String` (`reasons.join(" · ")`).

### C.6 Output Split

- `top3`: first `min(3, ranked.len())` items.
- `rest`: remaining `ranked[3..]` items in exact sorted order.

---

## D. REST API, SSE, Read-Only Public Share, & MCP Contracts

### D.1 Authentication & Read-Only Share Token (`src/auth.rs`, `src/config.rs`)

- Extend `auth::Tokens`:
  ```rust
  pub struct Tokens {
      pub human: Option<String>,
      pub agent: Option<String>,
      pub ics: Option<String>,
      pub share: Option<String>, // env: AUMN_CAL_SHARE_TOKEN
  }
  ```
- **Validation**:
  - Same valid Bearer character check & uniqueness across all 4 tokens (`human`, `agent`, `ics`, `share`).
  - `share` must NOT contain `'/'` (fits in one URL path segment, identical to `ics`).
  - `initialize_profile` in `src/config.rs` generates `AUMN_CAL_SHARE_TOKEN=<64-hex>` in `secrets.env`.
- **Enforcement**:
  - `Tokens::authenticate` rejects `share` if sent as `Authorization: Bearer <share>` with `403 Forbidden` (same as `ics`).
  - `Tokens::share(&self, token: &str) -> Result<()>` uses constant-time `matches_hash` and returns `Error::NotFound("share")` (`404`) when unset or invalid (does not leak whether sharing is enabled).

### D.2 Updated Todo Endpoints (Backward-Compatible)

- `TodoFields` adds:
  ```rust
  #[serde(default)]
  pub important: bool,
  #[serde(default)]
  pub urgent: bool,
  #[serde(default = "default_size")] // "short"
  pub size: String,
  #[serde(default = "default_difficulty")] // "easy"
  pub difficulty: String,
  #[serde(default)]
  pub repeat_rule: Option<String>,
  #[serde(default)]
  pub daily_done_date: Option<String>,
  #[serde(default)]
  pub daily_skipped_date: Option<String>,
  ```
- All existing endpoints (`GET/POST /v1/todos`, `POST /v1/todos/proposals`, `GET/PATCH /v1/todos/{id}`, `POST /v1/todos/{id}/{action}`) keep exact paths, status codes, and defaults.
- **New Todo Habit Endpoints** (mounted under `authenticate_api`; must be registered **before** or handled inside `/v1/todos/{id}/{action}` — note Axum matches literal segments `/v1/todos/{id}/daily-done` and `/v1/todos/{id}/daily-skip` over wildcard `{action}`, and we can register them directly as dedicated routes):
  - `POST /v1/todos/{id}/daily-done`
    - Body (all fields optional, accepts `{}`):
      ```json
      { "version": 3, "done": true, "date": "2026-12-28" }
      ```
    - Defaults: `done = true`, `date = today in config.timezone`. If `version` is provided, enforce optimistic lock (`409 Conflict` with `current_version` on mismatch).
    - Requires `todo.status == "todo"` and `todo.fields.repeat_rule.is_some()` (otherwise `409 Conflict`).
    - When `done == true`: sets `daily_done_date = Some(date)`, and if `daily_skipped_date.as_deref() == Some(date)` clears `daily_skipped_date = None`.
    - When `done == false`: clears `daily_done_date = None`.
    - Calls `db::change_time(tx)` -> emits SSE `change`. Returns `200 OK` with updated `Todo`.
  - `POST /v1/todos/{id}/daily-skip`
    - Body (all fields optional, accepts `{}`):
      ```json
      { "version": 3, "skip": true, "date": "2026-12-28" }
      ```
    - Defaults: `skip = true`, `date = today in config.timezone`. Optional `version` check.
    - Requires `todo.status == "todo"` and `todo.fields.repeat_rule.is_some()` (otherwise `409 Conflict`).
    - When `skip == true`: sets `daily_skipped_date = Some(date)`, and if `daily_done_date.as_deref() == Some(date)` clears `daily_done_date = None`.
    - When `skip == false`: clears `daily_skipped_date = None`.
    - Calls `db::change_time(tx)` -> emits SSE `change`. Returns `200 OK` with updated `Todo`.

### D.3 New Flow, FocusSession, TimeProfile & Share Endpoints

All authenticated routes live inside the `api` router (`authenticate_api` middleware: Bearer human/agent OR OIDC session + `X-Cal-Request: 1` CSRF guard).

#### 1. `GET /v1/flow`
Query: `?date=YYYY-MM-DD` (optional; defaults to today in `config.timezone`).  
Response (`200 OK`):
```json
{
  "now_ms": 1798423200000,
  "date": "2026-12-28",
  "timezone": "Asia/Shanghai",
  "day_status": {
    "date": "2026-12-28",
    "is_off_day": false,
    "source": "weekday_default",
    "holiday_name": null
  },
  "current_session": {
    "id": "019...",
    "kind": "working",
    "todo_id": "019...",
    "event_id": null,
    "label": "实现 Calx 3.0 推荐打分引擎",
    "rest_target_secs": null,
    "started_at_ms": 1798421400000,
    "ended_at_ms": null,
    "elapsed_secs": 1800,
    "remaining_secs": null,
    "overtime_secs": null
  },
  "active_profile": {
    "id": "wd-deep-focus",
    "day_type": "workday",
    "name": "深度专注",
    "start_min": 540,
    "end_min": 720,
    "w_important": 2.2,
    "w_urgent": 1.6,
    "w_size_short": -0.3,
    "w_size_medium": 0.5,
    "w_size_long": 1.4,
    "w_diff_easy": -0.2,
    "w_diff_hard": 1.3,
    "is_fallback": false
  },
  "soft_nudge": {
    "window_changed_since_session_start": false,
    "previous_profile_name": null,
    "current_profile_name": "深度专注",
    "message": null,
    "next_window": {
      "id": "wd-core-exec",
      "name": "核心推进",
      "start_min": 840,
      "end_min": 1080,
      "starts_in_mins": 240
    }
  },
  "active_event": null,
  "next_fixed_event": {
    "occurrence": { "occurrence_id": "...", "id": "...", "title": "组会", "...": "..." },
    "starts_in_mins": 95
  },
  "gap_mins": 95,
  "top3": [
    {
      "todo": { "id": "...", "title": "...", "important": true, "urgent": false, "size": "long", "difficulty": "hard", "repeat_rule": null, "daily_done_date": null, "daily_skipped_date": null, "...": "..." },
      "score": 4.9,
      "effective_urgent": false,
      "due_escalated": false,
      "is_overdue": false,
      "due_within_24h": false,
      "is_unstarted_today_habit": false,
      "reasons": ["适合整块专注", "高能窗口匹配"],
      "reason": "适合整块专注 · 高能窗口匹配"
    }
  ],
  "rest": [],
  "completed_today": [],
  "skipped_today": [],
  "today_events": [],
  "today_sessions": [],
  "pending_proposals": {
    "events": [],
    "todos": []
  },
  "share_enabled": true
}
```
Notes on `FocusSessionView` computed fields (using `now_ms`):
- `elapsed_secs = ((ended_at_ms.unwrap_or(now_ms) - started_at_ms) / 1000).max(0)`
- If `kind == "resting"`, let `target = rest_target_secs.unwrap_or(300)`:
  - `remaining_secs = Some((target - elapsed_secs).max(0))`
  - `overtime_secs = Some((elapsed_secs - target).max(0))`
- Else `remaining_secs = None`, `overtime_secs = None`.

#### 2. `POST /v1/flow/start`
Request body (`#[serde(default, deny_unknown_fields)]`):
```json
{ "todo_id": "019...", "event_id": null, "label": null }
```
- Rejects `400 Bad Request` if both `todo_id` and `event_id` are non-null.
- If `todo_id` set: verifies `Todo::get` exists and `status == "todo"` (else `404`/`409`). Repeating habits with `daily_done_date == today` have `status == "todo"`, so they are allowed.
- If `event_id` set: verifies `Event::get` exists and `status == "confirmed"` (else `404`/`409`).
- Resolves `label`: trimmed explicit `label` if non-empty, else linked todo title, else linked event title, else `"专注"`.
- Atomically closes previous open session, inserts new `kind = 'working'` session, advances `change_clock` (emits SSE).
- Response (`200 OK`): `{ "session": FocusSessionView, "closed_session": Option<FocusSessionView> }`.

#### 3. `POST /v1/flow/rest`
Request body (`#[serde(default, deny_unknown_fields)]`):
```json
{ "duration_secs": 300, "label": "休息" }
```
- `duration_secs` defaults to `300`; must be in `60..=7200` (else `400 Bad Request`).
- `label` defaults to `"休息"`.
- Atomically closes previous open session, inserts new `kind = 'resting'` session, advances `change_clock` (emits SSE).
- Response (`200 OK`): `{ "session": FocusSessionView, "closed_session": Option<FocusSessionView> }`.

#### 4. `POST /v1/flow/free`
Request body (`#[serde(default, deny_unknown_fields)]`):
```json
{ "label": "自由时间" }
```
- `label` defaults to `"自由时间"`.
- Atomically closes previous open session, inserts new `kind = 'free'` session, advances `change_clock` (emits SSE).
- Response (`200 OK`): `{ "session": FocusSessionView, "closed_session": Option<FocusSessionView> }`.

#### 5. `GET /v1/time-profiles` & `PUT /v1/time-profiles`
- `GET /v1/time-profiles` (`200 OK`):
  ```json
  {
    "workday": [ /* TimeProfile sorted by start_min ASC */ ],
    "off_day": [ /* TimeProfile sorted by start_min ASC */ ],
    "fallback": { /* synthetic fallback-free ActiveTimeProfile */ }
  }
  ```
- `PUT /v1/time-profiles`:
  Request body (`#[serde(deny_unknown_fields)]`):
  ```json
  {
    "day_type": "workday",
    "profiles": [
      {
        "id": "wd-deep-focus",
        "name": "深度专注",
        "start_min": 540,
        "end_min": 720,
        "w_important": 2.2,
        "w_urgent": 1.6,
        "w_size_short": -0.3,
        "w_size_medium": 0.5,
        "w_size_long": 1.4,
        "w_diff_easy": -0.2,
        "w_diff_hard": 1.3
      }
    ]
  }
  ```
  - `id` is optional per item (auto-generated UUIDv7 if omitted/blank).
  - Validates: `day_type IN ('workday', 'off_day')`, at most 24 windows, every `name` trimmed non-empty (`<= 64` chars), `0 <= start_min < end_min <= 1440`, all weights finite in `-10.0..=10.0`, and **no overlapping windows** (`prev.end_min <= curr.start_min` after sorting by `start_min`).
  - Atomically deletes existing rows for `day_type`, inserts validated rows with `sort_order = index + 1`, advances `change_clock` (emits SSE).
  - Response (`200 OK`): full `GET /v1/time-profiles` payload.

#### 6. `GET /v1/share-link` (Human Only)
- Calls `actor.human()?` (`403 Forbidden` for Agent).
- Response (`200 OK`):
  ```json
  { "enabled": true, "path": "/s/<AUMN_CAL_SHARE_TOKEN>" }
  ```
  (When `AUMN_CAL_SHARE_TOKEN` is unset: `{ "enabled": false, "path": null }`.)

#### 7. Read-Only Public Share Routes (Mounted OUTSIDE `authenticate_api`, Strictly `GET`-Only)
- `GET /s/{token}`:
  - Validates `app.config.tokens.share(&token)?` (`404 Not Found` on failure).
  - Returns `web::page()` (same embedded SPA HTML, `Cache-Control: no-store`, `Referrer-Policy: no-referrer`, no OIDC redirect).
- `GET /v1/public/{token}/flow`:
  - Validates `app.config.tokens.share(&token)?` (`404 Not Found` on failure).
  - Optional `?date=YYYY-MM-DD`.
  - Returns `PublicFlowSnapshot` (`200 OK`): identical shape to `FlowSnapshot` with **privacy & write-safety sanitization**:
    - `read_only: true`
    - `pending_proposals` is always `{ "events": [], "todos": [] }` (never leaks unconfirmed agent proposals).
    - Every todo in `top3`, `rest`, `completed_today`, `skipped_today` has `notes: ""`, `source_ref: null`, `external_id: null` (protects private Markdown bodies while keeping titles, attributes, due metadata, and ranking reasons).
    - Every event in `today_events`, `active_event`, `next_fixed_event` has `description: ""`, `source_ref: null`, `external_id: null`.
    - `share_enabled` omitted.
- `GET /v1/public/{token}/stream`:
  - Validates `app.config.tokens.share(&token)?` (`404 Not Found` on failure).
  - Streams `event: change` with `{"cursor_ms": cursor}` using the same `app.db.subscribe()` watch channel as `/v1/sync/stream` (strictly read-only, no sensitive data in frames).
- **Write-Blocking Guarantee**:
  - Only `GET` handlers are registered under `/s/{token}` and `/v1/public/{token}/*`. Any `POST`/`PUT`/`PATCH`/`DELETE` request is rejected by Axum (`405 Method Not Allowed` / `404 Not Found`).
  - Presenting the share token to `/v1/*` or `/mcp` fails authentication (`401`/`403`).

#### 8. SSE & Incremental Sync (`GET /v1/sync`, `GET /v1/sync/stream`)
- `views::Changes` adds `focus_sessions: Vec<FocusSession>` and `time_profiles: Vec<TimeProfile>` (filtered by `updated_at_ms > since`), preserving all existing keys.
- Every flow/habit/profile write calls `db::change_time(tx)` inside `db.write()`, automatically waking all SSE clients on `/v1/sync/stream` and `/v1/public/{token}/stream`.

### D.4 Updated MCP Tool Contracts (`POST /mcp`)

All existing tools remain backward-compatible. Additions and updates:

| Tool | Kind | Input Schema Changes / Additions | Output |
| --- | --- | --- | --- |
| `add_todo`, `propose_todo` | Updated | Add optional: `important` (boolean), `urgent` (boolean), `size` (`enum: ["short","medium","long"]`), `difficulty` (`enum: ["easy","hard"]`), `repeat_rule` (string) | Updated `Todo` |
| `todo_action` | Updated | Add `"daily_done"`, `"daily_skip"` to `action` enum; add optional `done` (boolean), `skip` (boolean), `date` (`YYYY-MM-DD`). Note: for `daily_done`/`daily_skip`, `version` remains supported and checked. `edit` patch supports all 4 attributes & `repeat_rule`. | Updated `Todo` |
| `todos` | Updated | Same query inputs; returned `Todo` items include the 7 new fields | `{ "todos": [...] }` |
| `flow` | **NEW** | Optional: `date` (`YYYY-MM-DD`) | `FlowSnapshot` |
| `flow_switch` | **NEW** | Required: `mode` (`enum: ["working","resting","free"]`). Optional: `todo_id`, `event_id`, `label`, `duration_secs` (integer `60..=7200`, only for `"resting"`) | `{ "session": ..., "closed_session": ... }` |
| `time_profiles` | **NEW** | `{}` (no required args) | `{ "workday": [...], "off_day": [...], "fallback": ... }` |
| `set_time_profiles` | **NEW** | Required: `day_type` (`enum: ["workday","off_day"]`), `profiles` (array of `{ id?, name, start_min, end_min, w_important, w_urgent, w_size_short, w_size_medium, w_size_long, w_diff_easy, w_diff_hard }`) | `{ "workday": [...], "off_day": [...], "fallback": ... }` |

---

## E. Frontend Architecture & Strict Module Ownership Split

### E.1 Build & Binary Embedding Invariants

- Framework: React 19 + TypeScript + Vite 8 in `web/` (using already-installed packages in `web/package.json`; no mandatory new npm dependencies).
- Single-bundle output (`web/vite.config.ts`): `web/dist/index.html`, `web/dist/cal.js`, `web/dist/cal.css`, `web/dist/cal-mark.svg`, `web/dist/cal-backdrop.jpg`, embedded into the Rust binary by `src/web.rs`.
- `vite.config.ts` dev proxy: add `/s` proxy entry alongside `/v1`, `/auth`, `/healthz` if helpful, or keep SPA fallback.
- Visual system: preserves Calx's calm dark Liquid Glass design tokens (`--accent: #88c9bc`, `--warn: #dcc08e`, `--danger: #e2988a`, `--ink`, `--ink-2`, `--muted`, `--faint`, `--line`, `--sans`, `--mono`, `--r-panel`..`--r-pill`).

### E.2 Strict Parallel Ownership Split (Zero File Collisions)

| Worker | Owned Paths (Exclusive) | Forbidden Paths |
| --- | --- | --- |
| `backend` | `migrations/0006_flow_and_ranking.sql`, `src/**`, `tests/**` | `web/**` |
| `editor` | `web/src/editor/**` ONLY | All files outside `web/src/editor/` (including `web/src/styles.css`, `web/src/App.tsx`, `web/src/types.ts`) |
| `frontend` | `web/index.html`, `web/src/*` and `web/src/components/*` (everything in `web/` **except** `web/src/editor/**`) | `web/src/editor/**`, `src/**`, `migrations/**` |

> **CSS Isolation Rule**: `web/src/editor/MarkdownSheet.tsx` imports `./editor.css` directly. Vite merges all imported CSS into `web/dist/cal.css`. Every class in `editor.css` MUST be prefixed with `.calx-sheet` (or nested inside `.calx-sheet`) and consume existing CSS variables with sensible fallbacks (e.g. `var(--accent, #88c9bc)`). Thus `editor` never touches `web/src/styles.css`.

### E.3 Exact Frozen TypeScript Interface (`web/src/editor/types.ts` & `index.ts`)

Both `editor` (implementer) and `frontend` (consumer) MUST code strictly against this exact interface. `web/src/editor/index.ts` MUST export `MarkdownSheet` and all types below.

```ts
export type TaskSize = "short" | "medium" | "long";
export type TaskDifficulty = "easy" | "hard";
export type CaretMotionMode = "smooth" | "fast" | "gentle" | "instant";

export interface ActionItemDraft {
  /** Undefined when creating a new ActionItem. */
  id?: string;
  /** Optimistic concurrency version when editing an existing ActionItem. */
  version?: number;
  title: string;
  /** Raw Markdown body (never round-tripped through rich-text serialization). */
  notes: string;
  important: boolean;
  urgent: boolean;
  size: TaskSize;
  difficulty: TaskDifficulty;
  /**
   * null = one-off task;
   * otherwise 'daily' | 'weekdays' | 'weekends' | 'workdays' | 'offdays' | '[1,3,5]'
   */
  repeat_rule: string | null;
  /** YYYY-MM-DD or null (mutually exclusive with due_at_ms). */
  due_date: string | null;
  /** UTC epoch ms or null (mutually exclusive with due_date). */
  due_at_ms: number | null;
  list_slug?: string;
  goal_id?: string | null;
  tracked_item_id?: string | null;
}

export interface MarkdownSheetProps {
  /** Whether the slide-over / modal sheet is open. */
  open: boolean;
  mode: "create" | "edit";
  /** Initial draft snapshot loaded whenever `open` transitions to true or `initial.id` changes. */
  initial: ActionItemDraft;
  /** True while parent is persisting to backend (disables duplicate submits). */
  saving?: boolean;
  /** Optional server error message displayed inline inside the sheet without losing draft state. */
  error?: string | null;
  /** Strictly read-only preview mode (never mutates or shows save controls). */
  readOnly?: boolean;
  /** Caret glide feel ported from Calx 2.0; defaults to "smooth" (105ms). */
  caretMotion?: CaretMotionMode;
  /**
   * Invoked on Cmd/Ctrl+S or Save button click after validating non-empty title
   * and confirming IME is not actively composing.
   */
  onSave: (draft: ActionItemDraft) => Promise<void> | void;
  /**
   * Invoked when the user closes the sheet (Esc after inner popups close, backdrop click,
   * or close button). If the draft is dirty, MarkdownSheet shows an inline discard/save
   * confirmation before invoking `onClose`.
   */
  onClose: () => void;
  /**
   * Optional fast-path when toggling a `- [ ]` / `- [x]` checkbox in edit mode.
   * Receives the updated raw Markdown string and full updated draft.
   */
  onCheckboxToggle?: (nextNotes: string, draft: ActionItemDraft) => Promise<void> | void;
  /**
   * Optional quick action in edit mode to start a count-up FocusSession on this item.
   * If draft has unsaved changes, MarkdownSheet saves first if possible, then calls onStartFocus.
   */
  onStartFocus?: (draft: ActionItemDraft) => Promise<void> | void;
  /** Optional cancel/archive action in edit mode. */
  onDelete?: () => Promise<void> | void;
}
```

### E.4 `web/src/editor/*` Specification (`editor` Worker)

Faithful Web/TypeScript port of Calx 2.0's Markdown writing surface (`origin/2.0:field/desk/{writing.md,caret.go,motion.go,writing.go,writing_input.go,writing_style.go,writing_commands.go,writing_popup.go}`):

1. **Single Source of Truth**:
   - Raw Markdown string in React state + explicit undo/redo history (or synchronized native `<textarea>` history). Never convert to HTML and serialize back to Markdown.
2. **Inline Live Typography + Browser IME Safety**:
   - Use a pixel-aligned `<textarea>` + mirrored live-styled Markdown rendering layer (identical font family, font size, line-height, word-wrap, padding, and scroll offset) so the browser's native text engine owns 100% of Chinese Pinyin IME composition, candidate popup geometry, selection highlights, and drag-selection.
   - Styled lines render headings (`#`–`######` scaled `1.53 / 1.31 / 1.17 / 1.08 / 1.04 / 1.0`, semibold), blockquotes (left accent bar), fenced code blocks (inset rounded surface + monospace), inline `**bold**`, `*italic*`, `~~strike~~`, `` `code` ``, completed task strikethrough (`- [x] `), and dimmed syntax markers on inactive lines while preserving horizontal cursor alignment.
   - Clickable `- [ ] ` / `- [x] ` checkboxes: hit-target positioned over the task prefix toggles `[ ]` <-> `[x]` directly in the raw Markdown source without touching surrounding content, and fires `onCheckboxToggle` if provided.
3. **Critically-Damped Gliding Caret (`caretSpring.ts`)**:
   - Exact analytical spring from Calx 2.0 `motion.go`:
     ```ts
     // period: smooth = 105ms, fast = 45ms, gentle = 160ms, instant = 0
     const omega = (2 * Math.PI) / periodSec;
     const decay = Math.exp(-dtSec * omega);
     const delta = x - goal;
     const b = v + omega * delta;
     const nextX = goal + (delta + b * dtSec) * decay;
     const nextV = (v - b * omega * dtSec) * decay;
     // settle threshold: |x - goal| <= 0.25 && |v| <= 8
     ```
   - `450ms` solid hold after any typing/selection/IME activity, followed by a `1200ms` smooth cosine breathing cycle (`alpha = 0.5 + 0.5 * cos(2π * phase / 1200)`).
   - **Chinese Pinyin IME tracking**: listens to `compositionstart`, `compositionupdate`, `compositionend`; keeps caret solid (`alpha = 1`) during composition; tracks composition cursor end in mirror; implements `retargetIME`:
     - Soft-wrap jump guard: if `|target.y - prevTarget.y| > target.h / 2 && |target.x - prevTarget.x| > 2 * target.h`, snap directly to the new line (never sweep across unrelated prose).
     - Otherwise clamp `velocity.x` within `[min(0, limit), max(0, limit)]` where `limit = (2π / periodSec) * (target.x - rect.x)` so committing a single character after a long Pinyin syllable never overshoots.
   - **Accessibility & Battery**: snaps with solid caret when `prefers-reduced-motion: reduce`, `caretMotion === "instant"`, or active mouse drag-selection; pauses `requestAnimationFrame` when blurred, `document.hidden`, or scrolled out of viewport.
4. **Title <-> Body Seamless Navigation**:
   - Title supports auto-wrapping up to 3 lines; pasting multi-line text into title collapses newlines to single spaces.
   - In title (when not IME-composing): `Enter` moves to body start `(0, 0)`; `Tab` moves to body restoring last body cursor position; `ArrowDown` at end of title moves to body start.
   - At body start `(0, 0)` (when not IME-composing): `ArrowUp`, `ArrowLeft`, or `Backspace` moves focus seamlessly to the end of title.
5. **Empty-Line `/` Bilingual Slash Menu (`SlashMenu.tsx`)**:
   - Triggers on an empty/whitespace-only line starting with `/` (outside fenced code blocks), anchored to the live caret coordinates.
   - Arrow Up/Down cycles, `Enter`/`Tab` applies, `Esc` dismisses leaving literal text.
   - Supports bilingual filtering (`name` + `alias`) for both Markdown blocks and Calx 3.0 metadata shortcuts:
     - Blocks: `/h1` 大标题, `/h2` 小标题, `/h3` 三级标题, `/待办` `/todo`, `/列表` `/list`, `/编号列表` `/ol`, `/引用` `/quote`, `/代码块` `/code`, `/分隔线` `/hr`, `/表格` `/table`.
     - Metadata toggles (removes `/cmd` from body and toggles pill in `MetaBar`): `/重要` `/important`, `/紧急` `/urgent`, `/短` `/short`, `/中` `/medium`, `/长` `/long`, `/轻` `/easy`, `/难` `/hard`, `/每日` `/daily`, `/工作日` `/weekdays`, `/周末` `/weekends`.
6. **Selection Floating Bar (`SelectionBar.tsx`)**:
   - Appears after a brief pause (`~180ms`) when a non-empty selection exists in body (or toggled immediately with `Cmd/Ctrl + /`).
   - Allows consecutive clicks on Bold (`**`), Italic (`*`), Strike (`~~`), Inline Code (`` ` ``), and Task (`- [ ] `) while keeping selection intact.
   - `Esc` hides the floating bar while preserving the selection (layered `Esc`: SlashMenu -> SelectionBar -> dirty-confirm -> close sheet).
7. **Minimalist Inline MetaBar (`MetaBar.tsx`)**:
   - Compact single-row pill strip directly beneath the title (no heavy `<form>` labels):
     - `重要` toggle pill, `紧急` toggle pill
     - `短 / 中 / 长` segmented pill
     - `轻 / 难` segmented pill
     - Repeat cycle/popover pill (`一次性` / `每日` / `工作日` / `周末` / `法定工作日` / `自定义周几`)
     - Optional due date/time chip (1-tap clearable)
8. **Keyboard Shortcuts inside Body**:
   - `Enter` continues list / task / quote prefix, or exits cleanly on an empty prefix item; `Shift+Enter` inserts plain newline.
   - `Tab` / `Shift+Tab` indents/outdents list/code/multi-line selection; `Tab` jumps past closing inline marker (`**`, `*`, `` ` ``, `~~`).
   - `Cmd/Ctrl+B` bold, `Cmd/Ctrl+I` italic, `Cmd/Ctrl+Shift+X` strikethrough, `` Cmd/Ctrl+` `` inline code, `Cmd/Ctrl+Shift+Enter` toggle current task line, `Cmd/Ctrl+S` save.

### E.5 `web/src/*` Execution Surface Specification (`frontend` Worker)

- **Default Surface**: `"flow"` (**此刻 / Flow**) — zero-form, read-mostly execution panel; retains secondary navigation pills for Calendar (`"calendar"`), Goals (`"goals"`), and Tracking (`"tracking"`).
- **Primary Flow Layout**:
  1. **Now / Focus Hero (`FlowNowHero.tsx`)**:
     - Shows active `FocusSession`:
       - `working`: large tabular-nums **pure count-up** (`MM:SS` / `HH:MM:SS`, never a countdown), current task/event title, 1-tap buttons: `休息 5m`, `切回自由`, and (if linked to a todo) `完成任务` (one-off) or `今日已完成` (repeating habit, keeping timer option calm).
       - `resting`: large tabular-nums countdown from `rest_target_secs` (default `05:00`) down to `00:00`, then seamlessly transitions to **overtime count-up** (`+MM:SS`) with a calm color shift (`--accent` -> `--warn` -> `--danger`), zero audio alarm; 1-tap `结束休息`.
       - `free` (or `null`): calm "自由时间" status with 1-tap `小憩 5m` or click any Top 3 card to start.
  2. **Soft TimeProfile Nudge Bar (`SoftNudgeBar.tsx`)**:
     - Displays active window (`深度专注 09:00–12:00` + `工作日`/`休息日` chip + next window hint + 1-tap gear button opening `TimeProfileSheet.tsx`).
     - When `soft_nudge.window_changed_since_session_start` is true, renders a quiet translucent nudge pill with `soft_nudge.message` (dismissible locally, never modal or blocking).
  3. **Top 3 Recommendations + Expandable Rest (`RecommendationsPanel.tsx`)**:
     - Top 3 cards: title, concise Chinese reason chips (`reasons`), subtle 4-attribute micro-badges (`重要`, `紧急`/`临期`, `短/中/长`, `轻/难`, `习惯`), 1-tap `开始专注` button (calls `POST /v1/flow/start`), 1-tap done/skip button, and edit button (opens `MarkdownSheet`).
     - Expandable "其余待办 (N)" sorted list below Top 3.
     - Calm collapsible "今日已完成习惯" section where every habit card **remains 1-tap clickable** to start a count-up `FocusSession` (plus undo daily-done toggle).
     - Calm collapsible "今日已跳过" section with 1-tap undo.
  4. **Pending Agent Proposals (`ProposalStrip.tsx`)**:
     - Shown only when `pending_proposals.events.length + pending_proposals.todos.length > 0` (and hidden in read-only mode).
     - Each tentative event/todo card offers 1-tap `确认` (`POST .../confirm`) and `忽略` (`POST .../dismiss`).
  5. **24/7 Continuous Timeline + Hard Event Walls (`FlowTimeline.tsx`)**:
     - Visualizes today's `today_sessions` (`working` in mist-sage, `resting` in warm sand, `free` in faint slate) alongside locked `today_events` walls (distinct solid-edge wall blocks + "距下一硬日程 X 分钟" pill).
  6. **Editor Mounting & Keyboard Shortcuts**:
     - Mounts `<MarkdownSheet />` imported from `./editor`.
     - Shortcuts (disabled when `readOnly`, unauthenticated, `MarkdownSheet` open, or focus in input/textarea):
       - `N`: open `MarkdownSheet` in `mode="create"` with clean defaults (`size: "short"`, `difficulty: "easy"`, `important: false`, `urgent: false`, `repeat_rule: null`).
       - `E`: open `MarkdownSheet` in `mode="edit"` for selected ActionItem (or active working todo, or Top 1 card).
       - `R`: start 5-minute rest (`POST /v1/flow/rest`).
       - `F`: switch to free (`POST /v1/flow/free`).
       - `1` / `2` / `3`: start focusing on `top3[0..2]`.
  7. **100% Read-Only Public Share Mode (`/s/:token`)**:
     - Detected on boot via `const shareMatch = window.location.pathname.match(/^\/s\/([^/]+)\/?$/);`.
     - When matched:
       - Sets `readOnly = true`, `shareToken = decodeURIComponent(shareMatch[1])`.
       - Skips `/auth/session`, `/v1/flow`, `/v1/sync/stream`, and all authenticated endpoints.
       - Loads `GET /v1/public/${encodeURIComponent(token)}/flow` and subscribes to `GET /v1/public/${encodeURIComponent(token)}/stream` SSE for live refresh.
       - Never renders any write control (no New/Edit/Start/Rest/Free/Complete/Skip/Proposal/TimeProfile-edit buttons; never mounts `MarkdownSheet` in write mode; disables all write keyboard shortcuts).
       - Shows a clean "只读共享视图" indicator in the header; renders a clear invalid-link notice on `404`.
  8. **SSE Live Refresh**:
     - Subscribes to `/v1/sync/stream` (or `/v1/public/:token/stream` in share mode) and re-fetches flow state on every `event: change`, keeping the 1-second local clock tick (`useNow`) smoothly advancing elapsed/remaining/overtime timers without polling the server.

---

## F. Verification & Backward-Compatibility Checklist

1. **Backend (`cargo test`)**:
   - All existing test suites (`tests/local.rs`, `tests/goals_and_tracking.rs`, `tests/google_sync.rs`, `tests/workdays.rs`, `tests/workday_cli.rs`, `tests/access_oidc.rs`) pass with zero regressions.
   - New integration test suite `tests/flow_and_ranking.rs` verifies:
     - Migration `0006` upgrades existing v5 databases cleanly with default values and seeded TimeProfiles.
     - 4-attribute validation & `repeat_rule` canonicalization (`daily`, `weekdays`, `weekends`, `workdays`, `offdays`, `[3,1,5]` -> `[1,3,5]`).
     - Due-date urgency escalation (`overdue` & `<= 24h`) computed at rank time without mutating stored `urgent`.
     - Scoring & gap suppression (`long` suppressed in `<30m` gap, penalized in `<75m` gap; `FixedEvent` excluded from ranking).
     - Exact tie-breaker order: overdue/imminent due > unstarted today's habit > oldest `created_at_ms`.
     - Repeating habit `daily-done` (anti-guilt, stays `status='todo'`, still startable for `FocusSession`) and `daily-skip`.
     - `FocusSession` single-open-row invariant, atomic `start`/`rest`/`free` transitions, SSE cursor advancement, and auto-free on one-off todo `complete`.
     - `TimeProfile` workday vs off-day switching via `workdays` table, fallback profile, non-overlap validation on `PUT /v1/time-profiles`, and non-interrupting `soft_nudge` across window transitions.
     - Read-only public share endpoints (`GET /s/{token}`, `GET /v1/public/{token}/flow`, `GET /v1/public/{token}/stream`): valid token succeeds with sanitized payload, invalid token returns `404`, share token rejected as Bearer (`403`), and `POST`/`PATCH`/`PUT`/`DELETE` on public routes strictly rejected.
     - MCP tools: `add_todo`/`propose_todo` with 4 attributes & `repeat_rule`, `todo_action` `daily_done`/`daily_skip`, `flow`, `flow_switch`, `time_profiles`, `set_time_profiles`.
2. **Frontend & Editor (`cd web && npm run build`)**:
   - `tsc --noEmit && vite build` succeeds cleanly with zero TypeScript errors and emits `web/dist/{index.html,cal.js,cal.css,cal-mark.svg,cal-backdrop.jpg}`.
   - `cargo build` embeds the newly built `web/dist/*` cleanly into the Rust binary.
