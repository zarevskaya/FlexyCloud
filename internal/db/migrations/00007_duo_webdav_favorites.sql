-- +goose Up
CREATE TABLE app_passwords (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    prefix       TEXT NOT NULL,
    secret_hash  TEXT NOT NULL,
    scope        TEXT NOT NULL DEFAULT 'webdav',
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER
);

CREATE INDEX idx_app_passwords_user ON app_passwords(user_id);

ALTER TABLE folders ADD COLUMN is_starred INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files   ADD COLUMN is_starred INTEGER NOT NULL DEFAULT 0;

CREATE INDEX idx_folders_starred ON folders(user_id, is_starred) WHERE deleted_at IS NULL AND is_starred = 1;
CREATE INDEX idx_files_starred   ON files(user_id, is_starred)   WHERE deleted_at IS NULL AND is_starred = 1;

-- +goose Down
DROP INDEX IF EXISTS idx_files_starred;
DROP INDEX IF EXISTS idx_folders_starred;
DROP TABLE IF EXISTS app_passwords;
