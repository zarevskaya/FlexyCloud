package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type SyncJob struct {
	ID                 string  `json:"id"`
	UserID             string  `json:"userId"`
	Name               string  `json:"name"`
	LocalFolderID      *string `json:"localFolderId"`
	TargetType         string  `json:"targetType"` // "s3" | "sftp" | "webdav"
	TargetMountID      string  `json:"targetMountId"`
	TargetPath         string  `json:"targetPath"`
	Direction          string  `json:"direction"`      // "push" | "pull" | "bi"
	DeleteMirror       bool    `json:"deleteMirror"`
	ConflictPolicy     string  `json:"conflictPolicy"` // "keep_both" | "newest" | "local" | "remote"
	EncryptMode        string  `json:"encryptMode"`    // "none" | "content" | "full"
	EncryptKeyEnc      string  `json:"-"`
	EncryptSalt        string  `json:"-"`
	HasEncryptKey      bool    `json:"hasEncryptKey"`
	ScheduleMinutes    int     `json:"scheduleMinutes"`
	ScheduleTime       string  `json:"scheduleTime"` // "HH:MM" optionnel pour quotidien
	AutoOnChange       bool    `json:"autoOnChange"`
	ExcludePatterns    string  `json:"excludePatterns"`
	BandwidthLimitKbps int     `json:"bandwidthLimitKbps"` // 0 = illimité
	Concurrency        int     `json:"concurrency"`        // 1..4 workers
	MaxDeletePct       int     `json:"maxDeletePct"`       // 0 = désactivé, défaut 30
	ContinueOnError    bool    `json:"continueOnError"`
	Enabled            bool    `json:"enabled"`
	LastRunAt          *int64  `json:"lastRunAt"`
	LastStatus         string  `json:"lastStatus"`
	LastError          string  `json:"lastError"`
	LastSummary        string  `json:"lastSummary"`
	CreatedAt          int64   `json:"createdAt"`
	UpdatedAt          int64   `json:"updatedAt"`
}

type SyncStateEntry struct {
	JobID       string
	RelPath     string
	RemotePath  string
	LocalFileID string
	LocalSHA256 string
	LocalSize   int64
	LocalMtime  int64
	RemoteETag  string
	RemoteSize  int64
	RemoteMtime int64
	SyncedAt    int64
}

type SyncRun struct {
	ID               string `json:"id"`
	JobID            string `json:"jobId"`
	Trigger          string `json:"trigger"`
	Status           string `json:"status"`
	Uploaded         int    `json:"uploaded"`
	Downloaded       int    `json:"downloaded"`
	Deleted          int    `json:"deleted"`
	Conflicts        int    `json:"conflicts"`
	Skipped          int    `json:"skipped"`
	Failed           int    `json:"failed"`
	BytesTransferred int64  `json:"bytesTransferred"`
	ErrorMsg         string `json:"errorMsg"`
	DetailsJSON      string `json:"detailsJson,omitempty"`
	StartedAt        int64  `json:"startedAt"`
	FinishedAt       *int64 `json:"finishedAt"`
}

func scanSyncJob(s interface{ Scan(dest ...any) error }) (SyncJob, error) {
	var j SyncJob
	var localFolder sql.NullString
	var lastRun sql.NullInt64
	var delMirror, autoChange, contOnErr, enabled int
	err := s.Scan(
		&j.ID, &j.UserID, &j.Name, &localFolder, &j.TargetType, &j.TargetMountID, &j.TargetPath,
		&j.Direction, &delMirror, &j.ConflictPolicy, &j.EncryptMode, &j.EncryptKeyEnc, &j.EncryptSalt,
		&j.ScheduleMinutes, &j.ScheduleTime, &autoChange, &j.ExcludePatterns,
		&j.BandwidthLimitKbps, &j.Concurrency, &j.MaxDeletePct, &contOnErr,
		&enabled, &lastRun, &j.LastStatus, &j.LastError, &j.LastSummary,
		&j.CreatedAt, &j.UpdatedAt,
	)
	if err != nil {
		return SyncJob{}, err
	}
	if localFolder.Valid {
		v := localFolder.String
		j.LocalFolderID = &v
	}
	if lastRun.Valid {
		v := lastRun.Int64
		j.LastRunAt = &v
	}
	j.DeleteMirror = delMirror != 0
	j.AutoOnChange = autoChange != 0
	j.ContinueOnError = contOnErr != 0
	j.Enabled = enabled != 0
	j.HasEncryptKey = j.EncryptKeyEnc != ""
	if j.Concurrency < 1 {
		j.Concurrency = 3
	}
	return j, nil
}

const syncJobColumns = `id, user_id, name, local_folder_id, target_type, target_mount_id, target_path,
	direction, delete_mirror, conflict_policy, encrypt_mode, encrypt_key_enc, encrypt_salt,
	schedule_minutes, schedule_time, auto_on_change, exclude_patterns,
	bandwidth_limit_kbps, concurrency, max_delete_pct, continue_on_error,
	enabled, last_run_at, last_status, last_error, last_summary,
	created_at, updated_at`

func (r *SQLiteRepo) CreateSyncJob(ctx context.Context, j SyncJob) error {
	now := time.Now().Unix()
	if j.CreatedAt == 0 {
		j.CreatedAt = now
	}
	if j.UpdatedAt == 0 {
		j.UpdatedAt = now
	}
	if j.Concurrency < 1 {
		j.Concurrency = 3
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO sync_jobs (`+syncJobColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.UserID, j.Name, j.LocalFolderID, j.TargetType, j.TargetMountID, j.TargetPath,
		j.Direction, boolToInt(j.DeleteMirror), j.ConflictPolicy, j.EncryptMode, j.EncryptKeyEnc, j.EncryptSalt,
		j.ScheduleMinutes, j.ScheduleTime, boolToInt(j.AutoOnChange), j.ExcludePatterns,
		j.BandwidthLimitKbps, j.Concurrency, j.MaxDeletePct, boolToInt(j.ContinueOnError),
		boolToInt(j.Enabled), j.LastRunAt, j.LastStatus, j.LastError, j.LastSummary, j.CreatedAt, j.UpdatedAt,
	)
	return err
}

func (r *SQLiteRepo) GetSyncJob(ctx context.Context, id string) (SyncJob, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+syncJobColumns+` FROM sync_jobs WHERE id = ?`, id)
	j, err := scanSyncJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncJob{}, ErrNotFound
	}
	return j, err
}

func (r *SQLiteRepo) ListSyncJobsByUser(ctx context.Context, userID string) ([]SyncJob, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+syncJobColumns+` FROM sync_jobs WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SyncJob{}
	for rows.Next() {
		j, err := scanSyncJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) ListEnabledSyncJobs(ctx context.Context) ([]SyncJob, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+syncJobColumns+` FROM sync_jobs WHERE enabled = 1 ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SyncJob{}
	for rows.Next() {
		j, err := scanSyncJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) UpdateSyncJob(ctx context.Context, j SyncJob) error {
	j.UpdatedAt = time.Now().Unix()
	if j.Concurrency < 1 {
		j.Concurrency = 3
	}
	res, err := r.db.ExecContext(ctx, `UPDATE sync_jobs SET
		name = ?, local_folder_id = ?, target_type = ?, target_mount_id = ?, target_path = ?,
		direction = ?, delete_mirror = ?, conflict_policy = ?, encrypt_mode = ?,
		encrypt_key_enc = ?, encrypt_salt = ?, schedule_minutes = ?, schedule_time = ?, auto_on_change = ?,
		exclude_patterns = ?, bandwidth_limit_kbps = ?, concurrency = ?, max_delete_pct = ?, continue_on_error = ?,
		enabled = ?, updated_at = ?
		WHERE id = ? AND user_id = ?`,
		j.Name, j.LocalFolderID, j.TargetType, j.TargetMountID, j.TargetPath,
		j.Direction, boolToInt(j.DeleteMirror), j.ConflictPolicy, j.EncryptMode,
		j.EncryptKeyEnc, j.EncryptSalt, j.ScheduleMinutes, j.ScheduleTime, boolToInt(j.AutoOnChange),
		j.ExcludePatterns, j.BandwidthLimitKbps, j.Concurrency, j.MaxDeletePct, boolToInt(j.ContinueOnError),
		boolToInt(j.Enabled), j.UpdatedAt, j.ID, j.UserID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) UpdateSyncJobStatus(ctx context.Context, id, status, errMsg, summary string, runAt *int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE sync_jobs SET
		last_status = ?, last_error = ?, last_summary = ?, last_run_at = COALESCE(?, last_run_at), updated_at = ?
		WHERE id = ?`,
		status, errMsg, summary, runAt, time.Now().Unix(), id,
	)
	return err
}

func (r *SQLiteRepo) DeleteSyncJob(ctx context.Context, userID, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM sync_jobs WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SQLiteRepo) ListSyncState(ctx context.Context, jobID string) ([]SyncStateEntry, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT job_id, rel_path, remote_path, local_file_id, local_sha256, local_size, local_mtime,
		remote_etag, remote_size, remote_mtime, synced_at FROM sync_state WHERE job_id = ?`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SyncStateEntry{}
	for rows.Next() {
		var e SyncStateEntry
		if err := rows.Scan(&e.JobID, &e.RelPath, &e.RemotePath, &e.LocalFileID, &e.LocalSHA256, &e.LocalSize, &e.LocalMtime,
			&e.RemoteETag, &e.RemoteSize, &e.RemoteMtime, &e.SyncedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) UpsertSyncState(ctx context.Context, e SyncStateEntry) error {
	if e.SyncedAt == 0 {
		e.SyncedAt = time.Now().Unix()
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO sync_state (
		job_id, rel_path, remote_path, local_file_id, local_sha256, local_size, local_mtime,
		remote_etag, remote_size, remote_mtime, synced_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(job_id, rel_path) DO UPDATE SET
		remote_path = excluded.remote_path,
		local_file_id = excluded.local_file_id,
		local_sha256 = excluded.local_sha256,
		local_size = excluded.local_size,
		local_mtime = excluded.local_mtime,
		remote_etag = excluded.remote_etag,
		remote_size = excluded.remote_size,
		remote_mtime = excluded.remote_mtime,
		synced_at = excluded.synced_at`,
		e.JobID, e.RelPath, e.RemotePath, e.LocalFileID, e.LocalSHA256, e.LocalSize, e.LocalMtime,
		e.RemoteETag, e.RemoteSize, e.RemoteMtime, e.SyncedAt,
	)
	return err
}

func (r *SQLiteRepo) DeleteSyncState(ctx context.Context, jobID, relPath string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sync_state WHERE job_id = ? AND rel_path = ?`, jobID, relPath)
	return err
}

func (r *SQLiteRepo) ResetSyncState(ctx context.Context, jobID string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sync_state WHERE job_id = ?`, jobID)
	return err
}

func (r *SQLiteRepo) CreateSyncRun(ctx context.Context, run SyncRun) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO sync_runs (
		id, job_id, trigger, status, uploaded, downloaded, deleted, conflicts, skipped, failed,
		bytes_transferred, error_msg, details_json, started_at, finished_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.JobID, run.Trigger, run.Status, run.Uploaded, run.Downloaded, run.Deleted,
		run.Conflicts, run.Skipped, run.Failed, run.BytesTransferred, run.ErrorMsg, run.DetailsJSON, run.StartedAt, run.FinishedAt,
	)
	return err
}

func (r *SQLiteRepo) FinishSyncRun(ctx context.Context, run SyncRun) error {
	now := time.Now().Unix()
	if run.FinishedAt == nil {
		run.FinishedAt = &now
	}
	_, err := r.db.ExecContext(ctx, `UPDATE sync_runs SET
		status = ?, uploaded = ?, downloaded = ?, deleted = ?, conflicts = ?, skipped = ?, failed = ?,
		bytes_transferred = ?, error_msg = ?, details_json = ?, finished_at = ?
		WHERE id = ?`,
		run.Status, run.Uploaded, run.Downloaded, run.Deleted, run.Conflicts, run.Skipped, run.Failed,
		run.BytesTransferred, run.ErrorMsg, run.DetailsJSON, run.FinishedAt, run.ID,
	)
	if err != nil {
		return err
	}
	// Garde uniquement les 30 dernières exécutions par tâche
	_, _ = r.db.ExecContext(ctx, `DELETE FROM sync_runs WHERE job_id = ? AND id NOT IN (
		SELECT id FROM sync_runs WHERE job_id = ? ORDER BY started_at DESC LIMIT 30
	)`, run.JobID, run.JobID)
	return nil
}

func (r *SQLiteRepo) ListSyncRuns(ctx context.Context, jobID string, limit int) ([]SyncRun, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, job_id, trigger, status, uploaded, downloaded, deleted,
		conflicts, skipped, failed, bytes_transferred, error_msg, details_json, started_at, finished_at
		FROM sync_runs WHERE job_id = ? ORDER BY started_at DESC LIMIT ?`, jobID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SyncRun{}
	for rows.Next() {
		var run SyncRun
		var fin sql.NullInt64
		if err := rows.Scan(&run.ID, &run.JobID, &run.Trigger, &run.Status, &run.Uploaded, &run.Downloaded,
			&run.Deleted, &run.Conflicts, &run.Skipped, &run.Failed, &run.BytesTransferred, &run.ErrorMsg, &run.DetailsJSON, &run.StartedAt, &fin); err != nil {
			return nil, err
		}
		if fin.Valid {
			v := fin.Int64
			run.FinishedAt = &v
		}
		out = append(out, run)
	}
	return out, rows.Err()
}
