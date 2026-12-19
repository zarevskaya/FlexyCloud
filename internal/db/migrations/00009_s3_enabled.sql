-- +goose Up
ALTER TABLE s3_mounts ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1;

-- Préserve le fonctionnement des montages déjà existants lors d'une mise à jour,
-- tout en laissant les stockages S3 désactivés par défaut sur une nouvelle installation.
INSERT OR IGNORE INTO app_settings (key, value)
SELECT 's3_enabled', '1' WHERE EXISTS (SELECT 1 FROM s3_mounts);

-- +goose Down
-- SQLite conserve la colonne lors d'un rollback simple
