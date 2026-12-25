-- +goose Up
ALTER TABLE sync_jobs ADD COLUMN exclude_patterns TEXT NOT NULL DEFAULT '';

-- +goose Down
-- SQLite ne supporte pas DROP COLUMN sur toutes les versions ; colonne laissée vide.
SELECT 1;
