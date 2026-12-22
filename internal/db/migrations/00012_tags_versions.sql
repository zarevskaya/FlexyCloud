-- +goose Up
CREATE TABLE file_tags (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    color      TEXT NOT NULL DEFAULT 'sky',
    created_at INTEGER NOT NULL,
    UNIQUE(user_id, name COLLATE NOCASE)
);

CREATE TABLE file_tag_links (
    file_id TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    tag_id  TEXT NOT NULL REFERENCES file_tags(id) ON DELETE CASCADE,
    PRIMARY KEY (file_id, tag_id)
);

CREATE INDEX idx_file_tags_user ON file_tags(user_id);
CREATE INDEX idx_file_tag_links_tag ON file_tag_links(tag_id);

CREATE TABLE file_versions (
    id          TEXT PRIMARY KEY,
    file_id     TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    storage_key TEXT NOT NULL,
    size        INTEGER NOT NULL,
    mime_type   TEXT NOT NULL,
    sha256      TEXT NOT NULL,
    created_at  INTEGER NOT NULL
);

CREATE INDEX idx_file_versions_file ON file_versions(file_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_file_versions_file;
DROP TABLE IF EXISTS file_versions;
DROP INDEX IF EXISTS idx_file_tag_links_tag;
DROP INDEX IF EXISTS idx_file_tags_user;
DROP TABLE IF EXISTS file_tag_links;
DROP TABLE IF EXISTS file_tags;
