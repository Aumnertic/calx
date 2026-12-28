-- Calx 3.0: Track model/assistant-inferred ActionItem attributes with zero breaking changes.
ALTER TABLE todos ADD COLUMN inferred_fields_json TEXT NOT NULL DEFAULT '[]';
