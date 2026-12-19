-- +goose Up
CREATE TABLE webdav_mounts (
    id              TEXT PRIMARY KEY,
    owner_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    endpoint        TEXT NOT NULL,
    base_path       TEXT NOT NULL DEFAULT '',
    username        TEXT NOT NULL DEFAULT '',
    password_enc    TEXT NOT NULL DEFAULT '',
    skip_tls_verify INTEGER NOT NULL DEFAULT 0,
    read_only       INTEGER NOT NULL DEFAULT 0,
    enabled         INTEGER NOT NULL DEFAULT 1,
    visibility      TEXT NOT NULL DEFAULT 'private',
    target_user_id  TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at      INTEGER NOT NULL
);

CREATE INDEX idx_webdav_mounts_visibility ON webdav_mounts(visibility, target_user_id);

-- +goose Down
DROP INDEX IF EXISTS idx_webdav_mounts_visibility;
DROP TABLE IF EXISTS webdav_mounts;
