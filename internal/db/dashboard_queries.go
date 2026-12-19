package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"time"
)

type FileCategoryStat struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Count int    `json:"count"`
	Bytes int64  `json:"bytes"`
}

type UserDashboardStats struct {
	ActiveFiles     int
	ActiveBytes     int64
	TrashFiles      int
	TrashFolders    int
	TrashBytes      int64
	ActiveFolders   int
	Favorites       int
	Shares          int
	ShareDownloads  int
	RecentUploads7d int
	AppPasswords    int
	ActiveSessions  int
	Categories      []FileCategoryStat
}

type AdminGlobalStats struct {
	TotalUsers        int   `json:"totalUsers"`
	TotalFiles        int   `json:"totalFiles"`
	TotalFolders      int   `json:"totalFolders"`
	TotalStorageBytes int64 `json:"totalStorageBytes"`
	TotalShares       int   `json:"totalShares"`
}

func classifyFileCategory(mimeType, name string) string {
	mt := strings.ToLower(strings.TrimSpace(mimeType))
	ext := strings.ToLower(filepath.Ext(name))

	if strings.HasPrefix(mt, "image/") {
		return "images"
	}
	if strings.HasPrefix(mt, "video/") {
		return "videos"
	}
	if strings.HasPrefix(mt, "audio/") {
		return "audio"
	}
	switch ext {
	case ".zip", ".tar", ".gz", ".tgz", ".bz2", ".xz", ".7z", ".rar", ".zst":
		return "archives"
	}
	if strings.Contains(mt, "zip") || strings.Contains(mt, "tar") || strings.Contains(mt, "gzip") || strings.Contains(mt, "7z") || strings.Contains(mt, "rar") {
		return "archives"
	}
	switch ext {
	case ".pdf", ".doc", ".docx", ".odt", ".xls", ".xlsx", ".ods", ".ppt", ".pptx", ".odp", ".rtf", ".epub":
		return "documents"
	}
	if mt == "application/pdf" || strings.Contains(mt, "document") || strings.Contains(mt, "spreadsheet") || strings.Contains(mt, "presentation") {
		return "documents"
	}
	switch ext {
	case ".md", ".markdown", ".txt", ".json", ".yaml", ".yml", ".toml", ".ini", ".conf", ".cfg",
		".env", ".log", ".csv", ".sh", ".bash", ".py", ".go", ".rs", ".js", ".ts", ".tsx", ".jsx",
		".css", ".html", ".htm", ".xml", ".sql", ".c", ".cpp", ".h", ".java", ".php":
		return "code"
	}
	if strings.HasPrefix(mt, "text/") || strings.Contains(mt, "json") || strings.Contains(mt, "javascript") || strings.Contains(mt, "xml") {
		return "code"
	}
	return "other"
}

func (r *SQLiteRepo) GetUserDashboardStats(ctx context.Context, userID string, now int64) (UserDashboardStats, error) {
	var st UserDashboardStats
	cutoff7d := now - int64((7 * 24 * time.Hour).Seconds())

	// Agrégat fichiers actifs / corbeille / 7 derniers jours
	if err := r.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN deleted_at IS NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN deleted_at IS NULL THEN size ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN deleted_at IS NOT NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN deleted_at IS NOT NULL THEN size ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN deleted_at IS NULL AND created_at >= ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN deleted_at IS NULL AND is_starred = 1 THEN 1 ELSE 0 END), 0)
		FROM files
		WHERE user_id = ?`, cutoff7d, userID,
	).Scan(
		&st.ActiveFiles, &st.ActiveBytes,
		&st.TrashFiles, &st.TrashBytes,
		&st.RecentUploads7d, &st.Favorites,
	); err != nil {
		return st, err
	}

	var favFolders int
	if err := r.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN deleted_at IS NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN deleted_at IS NOT NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN deleted_at IS NULL AND is_starred = 1 THEN 1 ELSE 0 END), 0)
		FROM folders
		WHERE user_id = ?`, userID,
	).Scan(&st.ActiveFolders, &st.TrashFolders, &favFolders); err != nil {
		return st, err
	}
	st.Favorites += favFolders

	if err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(downloads), 0)
		FROM shares
		WHERE user_id = ? AND (expires_at IS NULL OR expires_at > ?)`, userID, now,
	).Scan(&st.Shares, &st.ShareDownloads); err != nil {
		return st, err
	}

	_ = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_passwords WHERE user_id = ?`, userID).Scan(&st.AppPasswords)
	_ = r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id = ? AND expires_at > ?`, userID, now).Scan(&st.ActiveSessions)

	// Répartition par catégorie sur les fichiers actifs
	catOrder := []struct {
		id    string
		label string
	}{
		{"images", "Images"},
		{"videos", "Vidéos"},
		{"audio", "Audio"},
		{"documents", "Documents & PDF"},
		{"code", "Texte & Code"},
		{"archives", "Archives"},
		{"other", "Autres"},
	}
	catMap := make(map[string]*FileCategoryStat, len(catOrder))
	st.Categories = make([]FileCategoryStat, len(catOrder))
	for i, c := range catOrder {
		st.Categories[i] = FileCategoryStat{ID: c.id, Label: c.label}
		catMap[c.id] = &st.Categories[i]
	}

	rows, err := r.db.QueryContext(ctx, `SELECT mime_type, name, size FROM files WHERE user_id = ? AND deleted_at IS NULL`, userID)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var mt, name string
		var sz int64
		if err := rows.Scan(&mt, &name, &sz); err != nil {
			return st, err
		}
		cat := catMap[classifyFileCategory(mt, name)]
		cat.Count++
		cat.Bytes += sz
	}
	if err := rows.Err(); err != nil {
		return st, err
	}

	return st, nil
}

func (r *SQLiteRepo) ListRecentFiles(ctx context.Context, userID string, limit int) ([]FileRecord, error) {
	if limit <= 0 || limit > 25 {
		limit = 6
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, folder_id, storage_key, name, size, mime_type, sha256, is_starred, created_at
		FROM files
		WHERE user_id = ? AND deleted_at IS NULL
		ORDER BY created_at DESC
		LIMIT ?`, userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []FileRecord{}
	for rows.Next() {
		var f FileRecord
		var folderID sql.NullString
		var starred int
		if err := rows.Scan(
			&f.ID, &f.UserID, &folderID, &f.StorageKey, &f.Name, &f.Size,
			&f.MimeType, &f.SHA256, &starred, &f.CreatedAt,
		); err != nil {
			return nil, err
		}
		if folderID.Valid && folderID.String != "" {
			v := folderID.String
			f.FolderID = &v
		}
		f.Starred = starred == 1
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *SQLiteRepo) GetAdminGlobalStats(ctx context.Context, now int64) (AdminGlobalStats, error) {
	var st AdminGlobalStats
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&st.TotalUsers); err != nil {
		return st, err
	}
	if err := r.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN deleted_at IS NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(size), 0)
		FROM files`,
	).Scan(&st.TotalFiles, &st.TotalStorageBytes); err != nil {
		return st, err
	}
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM folders WHERE deleted_at IS NULL`).Scan(&st.TotalFolders); err != nil {
		return st, err
	}
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM shares WHERE expires_at IS NULL OR expires_at > ?`, now).Scan(&st.TotalShares); err != nil {
		return st, err
	}
	return st, nil
}
