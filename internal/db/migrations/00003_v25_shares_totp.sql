-- +goose Up
ALTER TABLE users ADD COLUMN totp_secret TEXT;
ALTER TABLE users ADD COLUMN totp_enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN totp_recovery_hashes TEXT;

CREATE TABLE shares (
    id            TEXT PRIMARY KEY,
    token         TEXT NOT NULL UNIQUE,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    file_id       TEXT REFERENCES files(id) ON DELETE CASCADE,
    folder_id     TEXT REFERENCES folders(id) ON DELETE CASCADE,
    password_hash TEXT,
    expires_at    INTEGER,
    max_downloads INTEGER,
    downloads     INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL,
    CHECK ((file_id IS NOT NULL AND folder_id IS NULL) OR (file_id IS NULL AND folder_id IS NOT NULL))
);

CREATE INDEX idx_shares_user ON shares(user_id);
CREATE INDEX idx_shares_file ON shares(file_id) WHERE file_id IS NOT NULL;
CREATE INDEX idx_shares_folder ON shares(folder_id) WHERE folder_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_shares_folder;
DROP INDEX IF EXISTS idx_shares_file;
DROP INDEX IF EXISTS idx_shares_user;
DROP TABLE IF EXISTS shares;
