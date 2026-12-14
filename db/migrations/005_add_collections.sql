-- 005: 词库（collections）分层
CREATE TABLE IF NOT EXISTS schema_migrations (
  version    INTEGER PRIMARY KEY,
  applied_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS collections (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  name       TEXT NOT NULL,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

ALTER TABLE words ADD COLUMN collection_id INTEGER NOT NULL DEFAULT 1;

CREATE INDEX IF NOT EXISTS idx_words_collection ON words(collection_id);
