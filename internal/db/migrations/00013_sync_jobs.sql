-- +goose Up
CREATE TABLE IF NOT EXISTS sync_jobs (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    local_folder_id  TEXT REFERENCES folders(id) ON DELETE SET NULL,
    target_type      TEXT NOT NULL CHECK (target_type IN ('s3', 'sftp', 'webdav')),
    target_mount_id  TEXT NOT NULL,
    target_path      TEXT NOT NULL DEFAULT '',
    direction        TEXT NOT NULL CHECK (direction IN ('push', 'pull', 'bi')),
    delete_mirror    INTEGER NOT NULL DEFAULT 0,
    conflict_policy  TEXT NOT NULL DEFAULT 'keep_both' CHECK (conflict_policy IN ('keep_both', 'newest', 'local', 'remote')),
    encrypt_mode     TEXT NOT NULL DEFAULT 'none' CHECK (encrypt_mode IN ('none', 'content', 'full')),
    encrypt_key_enc  TEXT NOT NULL DEFAULT '',
    encrypt_salt     TEXT NOT NULL DEFAULT '',
    schedule_minutes INTEGER NOT NULL DEFAULT 0,
    auto_on_change   INTEGER NOT NULL DEFAULT 0,
    enabled          INTEGER NOT NULL DEFAULT 1,
    last_run_at      INTEGER,
    last_status      TEXT NOT NULL DEFAULT '',
    last_error       TEXT NOT NULL DEFAULT '',
    last_summary     TEXT NOT NULL DEFAULT '',
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sync_jobs_user ON sync_jobs(user_id);

CREATE TABLE IF NOT EXISTS sync_state (
    job_id        TEXT NOT NULL REFERENCES sync_jobs(id) ON DELETE CASCADE,
    rel_path      TEXT NOT NULL,
    remote_path   TEXT NOT NULL,
    local_file_id TEXT NOT NULL DEFAULT '',
    local_sha256  TEXT NOT NULL DEFAULT '',
    local_size    INTEGER NOT NULL DEFAULT 0,
    local_mtime   INTEGER NOT NULL DEFAULT 0,
    remote_etag   TEXT NOT NULL DEFAULT '',
    remote_size   INTEGER NOT NULL DEFAULT 0,
    remote_mtime  INTEGER NOT NULL DEFAULT 0,
    synced_at     INTEGER NOT NULL,
    PRIMARY KEY (job_id, rel_path)
);

CREATE TABLE IF NOT EXISTS sync_runs (
    id                TEXT PRIMARY KEY,
    job_id            TEXT NOT NULL REFERENCES sync_jobs(id) ON DELETE CASCADE,
    trigger           TEXT NOT NULL,
    status            TEXT NOT NULL,
    uploaded          INTEGER NOT NULL DEFAULT 0,
    downloaded        INTEGER NOT NULL DEFAULT 0,
    deleted           INTEGER NOT NULL DEFAULT 0,
    conflicts         INTEGER NOT NULL DEFAULT 0,
    skipped           INTEGER NOT NULL DEFAULT 0,
    bytes_transferred INTEGER NOT NULL DEFAULT 0,
    error_msg         TEXT NOT NULL DEFAULT '',
    started_at        INTEGER NOT NULL,
    finished_at       INTEGER
);

CREATE INDEX IF NOT EXISTS idx_sync_runs_job_started ON sync_runs(job_id, started_at DESC);

-- +goose Down
DROP TABLE IF EXISTS sync_runs;
DROP TABLE IF EXISTS sync_state;
DROP TABLE IF EXISTS sync_jobs;
