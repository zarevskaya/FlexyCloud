-- +goose Up
CREATE TABLE drop_links (
    id              TEXT PRIMARY KEY,
    token           TEXT NOT NULL UNIQUE,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder_id       TEXT REFERENCES folders(id) ON DELETE CASCADE,
    title           TEXT NOT NULL,
    password_hash   TEXT,
    expires_at      INTEGER,
    max_files       INTEGER,
    max_total_bytes INTEGER,
    max_file_bytes  INTEGER,
    uploaded_count  INTEGER NOT NULL DEFAULT 0,
    uploaded_bytes  INTEGER NOT NULL DEFAULT 0,
    created_at      INTEGER NOT NULL
);

CREATE INDEX idx_drop_links_user ON drop_links(user_id, created_at DESC);
CREATE INDEX idx_drop_links_token ON drop_links(token);

-- +goose Down
DROP TABLE IF EXISTS drop_links;
