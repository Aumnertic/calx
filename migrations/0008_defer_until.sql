-- Calx 3.0: Orthogonal postpone/defer timestamp (separate from hard due_date/due_at_ms deadlines).
ALTER TABLE todos ADD COLUMN deferred_until_ms INTEGER;

CREATE INDEX idx_todos_deferred_until
  ON todos(deferred_until_ms)
  WHERE status = 'todo' AND deferred_until_ms IS NOT NULL;
