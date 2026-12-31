-- +goose Up
-- Partages internes entre utilisateurs FlexyCloud (lecture seule ou lecture/écriture).
CREATE TABLE IF NOT EXISTS user_shares (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    recipient_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder_id TEXT REFERENCES folders(id) ON DELETE CASCADE,
    file_id TEXT REFERENCES files(id) ON DELETE CASCADE,
    permission TEXT NOT NULL CHECK (permission IN ('read', 'write')),
    created_at INTEGER NOT NULL,
    CHECK (
        (folder_id IS NOT NULL AND file_id IS NULL)
        OR (folder_id IS NULL AND file_id IS NOT NULL)
    ),
    CHECK (owner_id <> recipient_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_user_shares_unique_folder
    ON user_shares (owner_id, recipient_id, folder_id)
    WHERE folder_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_user_shares_unique_file
    ON user_shares (owner_id, recipient_id, file_id)
    WHERE file_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_user_shares_recipient
    ON user_shares (recipient_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_user_shares_owner
    ON user_shares (owner_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS user_shares;
