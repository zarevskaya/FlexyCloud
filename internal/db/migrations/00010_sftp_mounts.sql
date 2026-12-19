-- +goose Up
CREATE TABLE sftp_mounts (
    id               TEXT PRIMARY KEY,
    owner_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    host             TEXT NOT NULL,
    port             INTEGER NOT NULL DEFAULT 22,
    username         TEXT NOT NULL,
    base_path        TEXT NOT NULL DEFAULT '/',
    auth_type        TEXT NOT NULL DEFAULT 'key',
    secret_enc       TEXT NOT NULL,
    passphrase_enc   TEXT NOT NULL DEFAULT '',
    host_fingerprint TEXT NOT NULL,
    read_only        INTEGER NOT NULL DEFAULT 0,
    enabled          INTEGER NOT NULL DEFAULT 1,
    visibility       TEXT NOT NULL DEFAULT 'private',
    target_user_id   TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at       INTEGER NOT NULL
);

CREATE INDEX idx_sftp_mounts_visibility ON sftp_mounts(visibility, target_user_id);

-- +goose Down
DROP INDEX IF EXISTS idx_sftp_mounts_visibility;
DROP TABLE IF EXISTS sftp_mounts;
