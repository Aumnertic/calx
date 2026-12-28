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
