-- +goose Up
CREATE TABLE users (
    id               TEXT PRIMARY KEY,
    username         TEXT NOT NULL UNIQUE COLLATE NOCASE,
    password_hash    TEXT NOT NULL,
    auth_provider    TEXT NOT NULL DEFAULT 'local',
    external_subject TEXT,
    role             TEXT NOT NULL DEFAULT 'user',
    quota_bytes      INTEGER,
    created_at       INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_users_external
    ON users(auth_provider, external_subject)
    WHERE external_subject IS NOT NULL;

CREATE TABLE sessions (
    token_hash   TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    ip           TEXT NOT NULL DEFAULT '',
    user_agent   TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL
);

CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_expires ON sessions(expires_at);

CREATE TABLE folders (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    parent_id  TEXT REFERENCES folders(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE UNIQUE INDEX idx_folders_root_unique
    ON folders(user_id, name)
    WHERE parent_id IS NULL AND deleted_at IS NULL;

CREATE UNIQUE INDEX idx_folders_child_unique
    ON folders(user_id, parent_id, name)
    WHERE parent_id IS NOT NULL AND deleted_at IS NULL;

CREATE INDEX idx_folders_user_parent ON folders(user_id, parent_id) WHERE deleted_at IS NULL;

CREATE TABLE files (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder_id   TEXT REFERENCES folders(id) ON DELETE CASCADE,
    storage_key TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    size        INTEGER NOT NULL,
    mime_type   TEXT NOT NULL,
    sha256      TEXT NOT NULL,
    created_at  INTEGER NOT NULL,
    deleted_at  INTEGER
);

CREATE UNIQUE INDEX idx_files_root_unique
    ON files(user_id, name)
    WHERE folder_id IS NULL AND deleted_at IS NULL;

CREATE UNIQUE INDEX idx_files_folder_unique
    ON files(user_id, folder_id, name)
    WHERE folder_id IS NOT NULL AND deleted_at IS NULL;

CREATE INDEX idx_files_user_folder ON files(user_id, folder_id) WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS files;
DROP TABLE IF EXISTS folders;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
