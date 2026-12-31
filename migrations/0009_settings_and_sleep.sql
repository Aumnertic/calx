-- Calx 3.0: Automation settings (auto-urgency & auto-sleep) and recorded sleep sessions.

CREATE TABLE flow_settings (
  id                         INTEGER PRIMARY KEY CHECK (id = 1),
  auto_urgent_enabled        INTEGER NOT NULL DEFAULT 1 CHECK (auto_urgent_enabled IN (0, 1)),
  auto_urgent_short_mins     INTEGER NOT NULL DEFAULT 1440 CHECK (auto_urgent_short_mins BETWEEN 60 AND 43200),
  auto_urgent_medium_mins    INTEGER NOT NULL DEFAULT 1440 CHECK (auto_urgent_medium_mins BETWEEN 60 AND 43200),
  auto_urgent_long_mins      INTEGER NOT NULL DEFAULT 2880 CHECK (auto_urgent_long_mins BETWEEN 60 AND 43200),
  auto_sleep_enabled         INTEGER NOT NULL DEFAULT 1 CHECK (auto_sleep_enabled IN (0, 1)),
  expected_bedtime_min       INTEGER NOT NULL DEFAULT 1380 CHECK (expected_bedtime_min BETWEEN 0 AND 1439),
  lie_in_bed_mins            INTEGER NOT NULL DEFAULT 15 CHECK (lie_in_bed_mins BETWEEN 0 AND 120),
  min_sleep_screen_off_mins  INTEGER NOT NULL DEFAULT 60 CHECK (min_sleep_screen_off_mins BETWEEN 15 AND 720),
  alarm_snooze_filter_mins   INTEGER NOT NULL DEFAULT 20 CHECK (alarm_snooze_filter_mins BETWEEN 0 AND 120),
  updated_at_ms              INTEGER NOT NULL DEFAULT 0
);

INSERT OR IGNORE INTO flow_settings (id) VALUES (1);

CREATE TABLE sleep_sessions (
  id                    TEXT PRIMARY KEY,
  screen_off_at_ms      INTEGER NOT NULL,
  sleep_start_ms        INTEGER NOT NULL,
  wake_at_ms            INTEGER NOT NULL CHECK (wake_at_ms > sleep_start_ms),
  lie_in_bed_mins       INTEGER NOT NULL DEFAULT 15 CHECK (lie_in_bed_mins BETWEEN 0 AND 120),
  dismissed_alarm_count INTEGER NOT NULL DEFAULT 0 CHECK (dismissed_alarm_count >= 0),
  source                TEXT NOT NULL DEFAULT 'android_auto',
  external_id           TEXT UNIQUE,
  created_at_ms         INTEGER NOT NULL,
  updated_at_ms         INTEGER NOT NULL
);

CREATE INDEX idx_sleep_sessions_window
  ON sleep_sessions(sleep_start_ms, wake_at_ms);

CREATE INDEX idx_sleep_sessions_updated
  ON sleep_sessions(updated_at_ms);
