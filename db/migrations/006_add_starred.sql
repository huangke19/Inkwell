-- 006: 星标（不够熟练词表）
ALTER TABLE words ADD COLUMN starred INTEGER NOT NULL DEFAULT 0;

ALTER TABLE collections ADD COLUMN kind TEXT NOT NULL DEFAULT 'normal';

CREATE INDEX IF NOT EXISTS idx_words_starred ON words(starred);
