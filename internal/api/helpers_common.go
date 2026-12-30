package api

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"cloud/internal/db"
)

// nullable distingue un champ JSON absent (Set=false), explicitement null (Set=true, Value=nil),
// ou défini (Set=true, Value!=nil).
type nullable[T any] struct {
	Set   bool
	Value *T
}

func (n *nullable[T]) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	n.Value = &v
	return nil
}

type nullableInt64 = nullable[int64]

// streamZipArchive écrit les en-têtes HTTP et diffuse en streaming une archive ZIP
// construite à partir des entrées fournies.
func (s *Server) streamZipArchive(w http.ResponseWriter, r *http.Request, zipFilename string, entries []db.ArchiveEntry, sanitize bool) {
	cd := mime.FormatMediaType("attachment", map[string]string{"filename": zipFilename})
	if cd == "" {
		cd = `attachment; filename="archive.zip"`
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", cd)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	zw := zip.NewWriter(w)
	defer func() {
		if err := zw.Close(); err != nil {
			s.log.Warn("fermeture archive zip incomplète", "file", zipFilename, "error", err)
		}
	}()

	for _, entry := range entries {
		entryPath := entry.RelPath
		if sanitize {
			entryPath = sanitizeZipPath(entry.RelPath)
			if entryPath == "" {
				continue
			}
		}
		if entry.IsDir {
			dirPath := entryPath
			if !strings.HasSuffix(dirPath, "/") {
				dirPath += "/"
			}
			if _, err := zw.CreateHeader(&zip.FileHeader{
				Name:     dirPath,
				Method:   zip.Store,
				Modified: time.Unix(entry.CreatedAt, 0),
			}); err != nil {
				s.log.Warn("écriture dossier zip interrompue", "error", err)
				return
			}
			continue
		}

		rc, info, err := s.store.Get(r.Context(), entry.StorageKey)
		if err != nil {
			s.log.Warn("lecture fichier pour zip échouée", "key", entry.StorageKey, "error", err)
			continue
		}
		method := zip.Store
		if shouldDeflate(entry.MimeType) {
			method = zip.Deflate
		}
		fw, err := zw.CreateHeader(&zip.FileHeader{
			Name:     entryPath,
			Method:   method,
			Modified: info.ModTime,
		})
		if err != nil {
			_ = rc.Close()
			s.log.Warn("création entrée zip interrompue", "error", err)
			return
		}
		_, copyErr := io.Copy(fw, rc)
		_ = rc.Close()
		if copyErr != nil {
			s.log.Warn("streaming zip interrompu", "error", copyErr)
			return
		}
	}
}

// isAppSettingEnabled lit un booléen stocké dans app_settings ("1" / "true").
func (s *Server) isAppSettingEnabled(ctx context.Context, key string) bool {
	settings, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return false
	}
	v := strings.TrimSpace(settings[key])
	return v == "1" || strings.EqualFold(v, "true")
}

// canUserAccessMount vérifie les droits d'accès d'un utilisateur sur un montage externe (S3, SFTP, WebDAV).
func canUserAccessMount(u db.User, ownerID, visibility string, targetUserID *string) bool {
	if u.Role == "admin" && ownerID == u.ID {
		return true
	}
	switch visibility {
	case "all":
		return true
	case "user":
		return targetUserID != nil && *targetUserID == u.ID
	case "private":
		return ownerID == u.ID
	default:
		return false
	}
}
