-- +goose Up
CREATE TABLE s3_mounts (
    id              TEXT PRIMARY KEY,
    owner_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    endpoint        TEXT NOT NULL,
    bucket          TEXT NOT NULL,
    region          TEXT NOT NULL DEFAULT 'us-east-1',
    prefix          TEXT NOT NULL DEFAULT '',
    access_key      TEXT NOT NULL,
    secret_key_enc  TEXT NOT NULL,
    path_style      INTEGER NOT NULL DEFAULT 1,
    skip_tls_verify INTEGER NOT NULL DEFAULT 0,
    read_only       INTEGER NOT NULL DEFAULT 0,
    visibility      TEXT NOT NULL DEFAULT 'private',
    target_user_id  TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at      INTEGER NOT NULL
);

CREATE INDEX idx_s3_mounts_visibility ON s3_mounts(visibility, target_user_id);

-- +goose Down
DROP INDEX IF EXISTS idx_s3_mounts_visibility;
DROP TABLE IF EXISTS s3_mounts;
