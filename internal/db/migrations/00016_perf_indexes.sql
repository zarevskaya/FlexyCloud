-- +goose Up
-- Index non-partiel pour UserUsedBytes / ListUsersAdmin (évite un full table scan de files).
CREATE INDEX IF NOT EXISTS idx_files_user_size ON files(user_id, size);

-- Index pour les listes chronologiques actives (Photos, Dashboard, Recherche utilisateur).
CREATE INDEX IF NOT EXISTS idx_files_user_active_created ON files(user_id, created_at DESC) WHERE deleted_at IS NULL;

-- Index pour la comptabilisation et purge des versions de fichiers par utilisateur.
CREATE INDEX IF NOT EXISTS idx_file_versions_user_size ON file_versions(user_id, size);

-- Index pour l'élagage des sessions inactives.
CREATE INDEX IF NOT EXISTS idx_sessions_last_seen ON sessions(last_seen_at);

-- Suppression des index inutilisables par SQLite sur les recherches LIKE '%...%'.
DROP INDEX IF EXISTS idx_folders_search;
DROP INDEX IF EXISTS idx_files_search;

-- +goose Down
DROP INDEX IF EXISTS idx_sessions_last_seen;
DROP INDEX IF EXISTS idx_file_versions_user_size;
DROP INDEX IF EXISTS idx_files_user_active_created;
DROP INDEX IF EXISTS idx_files_user_size;
CREATE INDEX IF NOT EXISTS idx_folders_search ON folders(user_id, name COLLATE NOCASE) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_files_search ON files(user_id, name COLLATE NOCASE) WHERE deleted_at IS NULL;
