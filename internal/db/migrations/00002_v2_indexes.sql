-- +goose Up
CREATE INDEX idx_folders_trash ON folders(user_id, deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX idx_files_trash ON files(user_id, deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX idx_folders_search ON folders(user_id, name COLLATE NOCASE) WHERE deleted_at IS NULL;
CREATE INDEX idx_files_search ON files(user_id, name COLLATE NOCASE) WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_files_search;
DROP INDEX IF EXISTS idx_folders_search;
DROP INDEX IF EXISTS idx_files_trash;
DROP INDEX IF EXISTS idx_folders_trash;
