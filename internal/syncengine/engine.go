package syncengine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/storage"
)

type RunSummary struct {
	Uploaded         int   `json:"uploaded"`
	Downloaded       int   `json:"downloaded"`
	Deleted          int   `json:"deleted"`
	Conflicts        int   `json:"conflicts"`
	Skipped          int   `json:"skipped"`
	BytesTransferred int64 `json:"bytesTransferred"`
}

// ProgressSnapshot décrit l'avancement temps réel d'une synchronisation en cours.
type ProgressSnapshot struct {
	Phase       string `json:"phase"`       // "scanning" | "syncing"
	Action      string `json:"action"`      // "upload" | "download" | "delete" | ""
	CurrentFile string `json:"currentFile"` // chemin relatif en cours
	FilesDone   int    `json:"filesDone"`
	FilesTotal  int    `json:"filesTotal"`
	BytesDone   int64  `json:"bytesDone"`
	BytesTotal  int64  `json:"bytesTotal"`
	BytesPerSec int64  `json:"bytesPerSec"`
	Uploaded    int    `json:"uploaded"`
	Downloaded  int    `json:"downloaded"`
	Deleted     int    `json:"deleted"`
	Skipped     int    `json:"skipped"`
	StartedAt   int64  `json:"startedAt"`
}

type progressReader struct {
	r      io.Reader
	onRead func(n int64)
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.r.Read(p)
	if n > 0 && pr.onRead != nil {
		pr.onRead(int64(n))
	}
	return n, err
}

type localItem struct {
	RelPath string
	File    db.FileRecord
}

type remoteItem struct {
	PlainRelPath  string
	RemoteRelPath string
	Entry         RemoteEntry
}

// Run exécute une tâche de synchronisation (push, pull ou bi) avec chiffrement optionnel.
func Run(ctx context.Context, repo db.Repository, store storage.StorageBackend, job db.SyncJob, target RemoteTarget, encKey []byte, maxFileBytes int64) (RunSummary, error) {
	return RunWithProgress(ctx, repo, store, job, target, encKey, maxFileBytes, nil)
}

// RunWithProgress exécute une tâche de synchronisation et notifie l'avancement via onProgress.
func RunWithProgress(ctx context.Context, repo db.Repository, store storage.StorageBackend, job db.SyncJob, target RemoteTarget, encKey []byte, maxFileBytes int64, onProgress func(ProgressSnapshot)) (RunSummary, error) {
	var summary RunSummary

	if job.EncryptMode != "" && job.EncryptMode != "none" && len(encKey) != 32 {
		return summary, fmt.Errorf("clé de chiffrement manquante pour le mode %s", job.EncryptMode)
	}
	if maxFileBytes <= 0 {
		maxFileBytes = 5 << 30 // 5 Go par défaut
	}

	startedAt := time.Now()
	var (
		filesTotal   int
		filesDone    int
		bytesTotal   int64
		bytesDone    int64
		lastEmit     time.Time
		lastSpeedAt  = startedAt
		lastSpeedB   int64
		smoothSpeed  float64
		currentAct   string
		currentFile  string
	)
	emit := func(phase string, force bool) {
		if onProgress == nil {
			return
		}
		now := time.Now()
		if !force && now.Sub(lastEmit) < 150*time.Millisecond {
			return
		}
		lastEmit = now
		if dt := now.Sub(lastSpeedAt).Seconds(); dt >= 0.4 {
			inst := float64(bytesDone-lastSpeedB) / dt
			if smoothSpeed <= 0 {
				smoothSpeed = inst
			} else {
				smoothSpeed = smoothSpeed*0.55 + inst*0.45
			}
			lastSpeedAt = now
			lastSpeedB = bytesDone
		} else if smoothSpeed <= 0 && bytesDone > 0 {
			if totalDt := now.Sub(startedAt).Seconds(); totalDt > 0.05 {
				smoothSpeed = float64(bytesDone) / totalDt
			}
		}
		bps := int64(smoothSpeed)
		if bps < 0 {
			bps = 0
		}
		onProgress(ProgressSnapshot{
			Phase:       phase,
			Action:      currentAct,
			CurrentFile: currentFile,
			FilesDone:   filesDone,
			FilesTotal:  filesTotal,
			BytesDone:   bytesDone,
			BytesTotal:  bytesTotal,
			BytesPerSec: bps,
			Uploaded:    summary.Uploaded,
			Downloaded:  summary.Downloaded,
			Deleted:     summary.Deleted,
			Skipped:     summary.Skipped,
			StartedAt:   startedAt.Unix(),
		})
	}
	emit("scanning", true)

	excludePatterns := parseExcludePatterns(job.ExcludePatterns)

	// 1. Scan local récursif sous job.LocalFolderID
	localMap, err := scanLocalTree(ctx, repo, job.UserID, job.LocalFolderID)
	if err != nil {
		return summary, fmt.Errorf("scan dossier local : %w", err)
	}
	if len(excludePatterns) > 0 {
		for k := range localMap {
			if isExcluded(k, excludePatterns) {
				delete(localMap, k)
			}
		}
	}

	// 2. Scan distant récursif sous job.TargetPath
	rawRemote, err := target.ListRecursive(ctx, job.TargetPath)
	if err != nil {
		return summary, fmt.Errorf("scan cible distante : %w", err)
	}
	remoteMap := make(map[string]remoteItem, len(rawRemote))
	for _, re := range rawRemote {
		plainRel, ok, err := DecodeRemotePath(job.EncryptMode, encKey, re.RelPath)
		if err != nil || !ok {
			continue
		}
		if len(excludePatterns) > 0 && isExcluded(plainRel, excludePatterns) {
			continue
		}
		remoteMap[plainRel] = remoteItem{
			PlainRelPath:  plainRel,
			RemoteRelPath: re.RelPath,
			Entry:         re,
		}
	}

	// 3. Chargement de l'état de la dernière synchronisation
	prevList, err := repo.ListSyncState(ctx, job.ID)
	if err != nil {
		return summary, fmt.Errorf("lecture état sync : %w", err)
	}
	stateMap := make(map[string]db.SyncStateEntry, len(prevList))
	for _, st := range prevList {
		stateMap[st.RelPath] = st
	}

	// Union triée de tous les chemins
	allKeysMap := make(map[string]struct{}, len(localMap)+len(remoteMap)+len(stateMap))
	for k := range localMap {
		allKeysMap[k] = struct{}{}
	}
	for k := range remoteMap {
		allKeysMap[k] = struct{}{}
	}
	for k := range stateMap {
		allKeysMap[k] = struct{}{}
	}
	allKeys := make([]string, 0, len(allKeysMap))
	for k := range allKeysMap {
		allKeys = append(allKeys, k)
	}
	sort.Strings(allKeys)

	uploadFile := func(relPath string, li localItem) error {
		remoteRel, err := EncodeRemotePath(job.EncryptMode, encKey, relPath)
		if err != nil {
			return err
		}
		rc, _, err := store.Get(ctx, li.File.StorageKey)
		if err != nil {
			return fmt.Errorf("ouverture local %s : %w", relPath, err)
		}
		defer rc.Close()

		var reader io.Reader = rc
		uploadSize := li.File.Size
		if job.EncryptMode == "content" || job.EncryptMode == "full" {
			er, err := NewEncryptReader(rc, encKey)
			if err != nil {
				return err
			}
			reader = er
			uploadSize = EncryptedSize(li.File.Size)
		}

		currentAct = "upload"
		currentFile = relPath
		fileStartBytes := bytesDone
		emit("syncing", true)
		var streamed int64
		trackedReader := &progressReader{
			r: reader,
			onRead: func(n int64) {
				streamed += n
				bytesDone = fileStartBytes + streamed
				emit("syncing", false)
			},
		}

		if err := target.Put(ctx, job.TargetPath, remoteRel, trackedReader, uploadSize); err != nil {
			return fmt.Errorf("envoi %s : %w", relPath, err)
		}
		bytesDone = fileStartBytes + uploadSize
		filesDone++
		summary.Uploaded++
		summary.BytesTransferred += uploadSize
		emit("syncing", true)
		now := time.Now().Unix()
		return repo.UpsertSyncState(ctx, db.SyncStateEntry{
			JobID:       job.ID,
			RelPath:     relPath,
			RemotePath:  remoteRel,
			LocalFileID: li.File.ID,
			LocalSHA256: li.File.SHA256,
			LocalSize:   li.File.Size,
			LocalMtime:  li.File.CreatedAt,
			RemoteSize:  uploadSize,
			RemoteMtime: now,
			SyncedAt:    now,
		})
	}

	downloadFile := func(relPath string, ri remoteItem, existingLocal *localItem, targetRelOverride string) error {
		rc, err := target.Get(ctx, job.TargetPath, ri.RemoteRelPath)
		if err != nil {
			return fmt.Errorf("téléchargement %s : %w", relPath, err)
		}
		defer rc.Close()

		var reader io.Reader = rc
		if job.EncryptMode == "content" || job.EncryptMode == "full" {
			dr, err := NewDecryptReader(rc, encKey)
			if err != nil {
				return err
			}
			reader = dr
		}

		destRel := relPath
		if targetRelOverride != "" {
			destRel = targetRelOverride
		}
		currentAct = "download"
		currentFile = destRel
		fileStartBytes := bytesDone
		emit("syncing", true)
		var streamed int64
		trackedReader := &progressReader{
			r: reader,
			onRead: func(n int64) {
				streamed += n
				bytesDone = fileStartBytes + streamed
				emit("syncing", false)
			},
		}
		storageKey := uuid.NewString()
		putRes, err := store.Put(ctx, storageKey, trackedReader, maxFileBytes)
		if err != nil {
			return fmt.Errorf("écriture locale %s : %w", destRel, err)
		}
		bytesDone = fileStartBytes + putRes.Size
		filesDone++

		// Résolution du dossier parent
		parentID := job.LocalFolderID
		dirPart := path.Dir(destRel)
		fileName := path.Base(destRel)
		if dirPart != "." && dirPart != "" && dirPart != "/" {
			segs := strings.Split(dirPart, "/")
			folder, err := repo.EnsureFolderPath(ctx, job.UserID, job.LocalFolderID, segs)
			if err != nil {
				_ = store.Delete(ctx, storageKey)
				return fmt.Errorf("création dossier local %s : %w", dirPart, err)
			}
			fid := folder.ID
			parentID = &fid
		}

		var savedRec db.FileRecord
		if existingLocal != nil && targetRelOverride == "" {
			oldKey, updated, err := repo.UpdateFileContent(ctx, job.UserID, existingLocal.File.ID, storageKey, putRes.Size, putRes.SHA256)
			if err != nil {
				_ = store.Delete(ctx, storageKey)
				return fmt.Errorf("mise à jour fichier local %s : %w", destRel, err)
			}
			if oldKey != "" && oldKey != storageKey {
				_ = store.Delete(ctx, oldKey)
			}
			savedRec = updated
		} else {
			mimeType := mime.TypeByExtension(path.Ext(fileName))
			if mimeType == "" {
				mimeType = "application/octet-stream"
			}
			rec := db.FileRecord{
				ID:         uuid.NewString(),
				UserID:     job.UserID,
				FolderID:   parentID,
				StorageKey: storageKey,
				Name:       fileName,
				Size:       putRes.Size,
				MimeType:   mimeType,
				SHA256:     putRes.SHA256,
				CreatedAt:  time.Now().Unix(),
			}
			if err := repo.CreateFile(ctx, rec); err != nil {
				_ = store.Delete(ctx, storageKey)
				return fmt.Errorf("création fichier local %s : %w", destRel, err)
			}
			savedRec = rec
		}

		summary.Downloaded++
		summary.BytesTransferred += putRes.Size
		emit("syncing", true)
		if targetRelOverride == "" {
			return repo.UpsertSyncState(ctx, db.SyncStateEntry{
				JobID:       job.ID,
				RelPath:     relPath,
				RemotePath:  ri.RemoteRelPath,
				LocalFileID: savedRec.ID,
				LocalSHA256: savedRec.SHA256,
				LocalSize:   savedRec.Size,
				LocalMtime:  savedRec.CreatedAt,
				RemoteETag:  ri.Entry.ETag,
				RemoteSize:  ri.Entry.Size,
				RemoteMtime: ri.Entry.ModTime,
				SyncedAt:    time.Now().Unix(),
			})
		}
		return nil
	}

	isRemoteChanged := func(ri remoteItem, st db.SyncStateEntry, hasState bool) bool {
		if !hasState {
			return true
		}
		if ri.Entry.Size != st.RemoteSize {
			return true
		}
		if ri.Entry.ETag != "" && st.RemoteETag != "" && ri.Entry.ETag != st.RemoteETag {
			return true
		}
		if ri.Entry.ModTime > 0 && st.RemoteMtime > 0 && ri.Entry.ModTime > st.RemoteMtime+2 {
			return true
		}
		return false
	}

	// Pré-calcul du volume total à transférer pour la barre de progression
	expectedUploadSize := func(plain int64) int64 {
		if job.EncryptMode == "content" || job.EncryptMode == "full" {
			return EncryptedSize(plain)
		}
		return plain
	}
	for _, relPath := range allKeys {
		li, hasLocal := localMap[relPath]
		ri, hasRemote := remoteMap[relPath]
		st, hasState := stateMap[relPath]
		localChanged := hasLocal && (!hasState || li.File.SHA256 != st.LocalSHA256 || li.File.Size != st.LocalSize)
		remoteChanged := hasRemote && isRemoteChanged(ri, st, hasState)

		switch job.Direction {
		case "push":
			if hasLocal {
				exp := expectedUploadSize(li.File.Size)
				if !hasRemote || localChanged || ri.Entry.Size != exp {
					filesTotal++
					bytesTotal += exp
				}
			} else if hasRemote && job.DeleteMirror {
				filesTotal++
			}
		case "pull":
			if hasRemote {
				if !hasLocal || remoteChanged {
					filesTotal++
					bytesTotal += ri.Entry.Size
				}
			} else if hasLocal && job.DeleteMirror {
				filesTotal++
			}
		case "bi":
			switch {
			case hasLocal && hasRemote:
				if localChanged && !remoteChanged {
					filesTotal++
					bytesTotal += expectedUploadSize(li.File.Size)
				} else if !localChanged && remoteChanged {
					filesTotal++
					bytesTotal += ri.Entry.Size
				} else if localChanged && remoteChanged {
					switch job.ConflictPolicy {
					case "local":
						filesTotal++
						bytesTotal += expectedUploadSize(li.File.Size)
					case "remote":
						filesTotal++
						bytesTotal += ri.Entry.Size
					case "newest":
						filesTotal++
						if ri.Entry.ModTime > li.File.CreatedAt {
							bytesTotal += ri.Entry.Size
						} else {
							bytesTotal += expectedUploadSize(li.File.Size)
						}
					default:
						filesTotal += 2
						bytesTotal += ri.Entry.Size + expectedUploadSize(li.File.Size)
					}
				}
			case hasLocal && !hasRemote:
				filesTotal++
				if !hasState {
					bytesTotal += expectedUploadSize(li.File.Size)
				}
			case !hasLocal && hasRemote:
				filesTotal++
				if !hasState {
					bytesTotal += ri.Entry.Size
				}
			}
		}
	}
	emit("syncing", true)

	for _, relPath := range allKeys {
		if ctx.Err() != nil {
			return summary, ctx.Err()
		}
		li, hasLocal := localMap[relPath]
		ri, hasRemote := remoteMap[relPath]
		st, hasState := stateMap[relPath]

		localChanged := hasLocal && (!hasState || li.File.SHA256 != st.LocalSHA256 || li.File.Size != st.LocalSize)
		remoteChanged := hasRemote && isRemoteChanged(ri, st, hasState)

		switch job.Direction {
		case "push":
			if hasLocal {
				expectedRemoteSize := li.File.Size
				if job.EncryptMode == "content" || job.EncryptMode == "full" {
					expectedRemoteSize = EncryptedSize(li.File.Size)
				}
				if !hasRemote || localChanged || ri.Entry.Size != expectedRemoteSize {
					if err := uploadFile(relPath, li); err != nil {
						return summary, err
					}
				} else {
					summary.Skipped++
				}
			} else if hasRemote && job.DeleteMirror {
				currentAct = "delete"
				currentFile = relPath
				emit("syncing", true)
				if err := target.Delete(ctx, job.TargetPath, ri.RemoteRelPath); err != nil {
					return summary, fmt.Errorf("suppression distante %s : %w", relPath, err)
				}
				_ = repo.DeleteSyncState(ctx, job.ID, relPath)
				filesDone++
				summary.Deleted++
				emit("syncing", true)
			} else if !hasLocal && !hasRemote && hasState {
				_ = repo.DeleteSyncState(ctx, job.ID, relPath)
			}

		case "pull":
			if hasRemote {
				if !hasLocal || remoteChanged {
					var existing *localItem
					if hasLocal {
						tmp := li
						existing = &tmp
					}
					if err := downloadFile(relPath, ri, existing, ""); err != nil {
						return summary, err
					}
				} else {
					summary.Skipped++
				}
			} else if hasLocal && job.DeleteMirror {
				currentAct = "delete"
				currentFile = relPath
				emit("syncing", true)
				if err := repo.TrashFile(ctx, job.UserID, li.File.ID); err != nil {
					return summary, fmt.Errorf("mise en corbeille %s : %w", relPath, err)
				}
				_ = repo.DeleteSyncState(ctx, job.ID, relPath)
				filesDone++
				summary.Deleted++
				emit("syncing", true)
			} else if !hasLocal && !hasRemote && hasState {
				_ = repo.DeleteSyncState(ctx, job.ID, relPath)
			}

		case "bi":
			switch {
			case hasLocal && hasRemote:
				if !localChanged && !remoteChanged {
					summary.Skipped++
				} else if localChanged && !remoteChanged {
					if err := uploadFile(relPath, li); err != nil {
						return summary, err
					}
				} else if !localChanged && remoteChanged {
					tmp := li
					if err := downloadFile(relPath, ri, &tmp, ""); err != nil {
						return summary, err
					}
				} else {
					// Conflit : modifié des deux côtés (ou premier passage avec fichier déjà présent des deux côtés)
					summary.Conflicts++
					switch job.ConflictPolicy {
					case "local":
						if err := uploadFile(relPath, li); err != nil {
							return summary, err
						}
					case "remote":
						tmp := li
						if err := downloadFile(relPath, ri, &tmp, ""); err != nil {
							return summary, err
						}
					case "newest":
						if ri.Entry.ModTime > li.File.CreatedAt {
							tmp := li
							if err := downloadFile(relPath, ri, &tmp, ""); err != nil {
								return summary, err
							}
						} else {
							if err := uploadFile(relPath, li); err != nil {
								return summary, err
							}
						}
					default: // "keep_both"
						conflictRel := makeConflictPath(relPath)
						if err := downloadFile(relPath, ri, nil, conflictRel); err != nil {
							return summary, err
						}
						if err := uploadFile(relPath, li); err != nil {
							return summary, err
						}
					}
				}
			case hasLocal && !hasRemote:
				if hasState {
					// Supprimé sur la cible depuis la dernière synchro -> mise en corbeille locale
					currentAct = "delete"
					currentFile = relPath
					emit("syncing", true)
					if err := repo.TrashFile(ctx, job.UserID, li.File.ID); err != nil {
						return summary, fmt.Errorf("mise en corbeille %s : %w", relPath, err)
					}
					_ = repo.DeleteSyncState(ctx, job.ID, relPath)
					filesDone++
					summary.Deleted++
					emit("syncing", true)
				} else {
					// Nouveau fichier local -> upload
					if err := uploadFile(relPath, li); err != nil {
						return summary, err
					}
				}
			case !hasLocal && hasRemote:
				if hasState {
					// Supprimé en local depuis la dernière synchro -> suppression distante
					currentAct = "delete"
					currentFile = relPath
					emit("syncing", true)
					if err := target.Delete(ctx, job.TargetPath, ri.RemoteRelPath); err != nil {
						return summary, fmt.Errorf("suppression distante %s : %w", relPath, err)
					}
					_ = repo.DeleteSyncState(ctx, job.ID, relPath)
					filesDone++
					summary.Deleted++
					emit("syncing", true)
				} else {
					// Nouveau fichier distant -> download
					if err := downloadFile(relPath, ri, nil, ""); err != nil {
						return summary, err
					}
				}
			default:
				if hasState {
					_ = repo.DeleteSyncState(ctx, job.ID, relPath)
				}
			}
		}
	}

	return summary, nil
}

func makeConflictPath(relPath string) string {
	dir := path.Dir(relPath)
	base := path.Base(relPath)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	stamp := time.Now().Format("2006-01-02_15h04")
	name := fmt.Sprintf("%s (conflit %s)%s", stem, stamp, ext)
	if dir == "." || dir == "" {
		return name
	}
	return dir + "/" + name
}

func scanLocalTree(ctx context.Context, repo db.Repository, userID string, rootFolderID *string) (map[string]localItem, error) {
	out := make(map[string]localItem)
	var walk func(folderID *string, prefix string, depth int) error
	walk = func(folderID *string, prefix string, depth int) error {
		if ctx.Err() != nil || depth > 24 {
			return ctx.Err()
		}
		files, err := repo.ListFiles(ctx, userID, folderID)
		if err != nil {
			return err
		}
		for _, f := range files {
			rel := f.Name
			if prefix != "" {
				rel = prefix + "/" + f.Name
			}
			out[rel] = localItem{RelPath: rel, File: f}
		}
		folders, err := repo.ListFolders(ctx, userID, folderID)
		if err != nil {
			return err
		}
		for _, d := range folders {
			sub := d.Name
			if prefix != "" {
				sub = prefix + "/" + d.Name
			}
			id := d.ID
			if err := walk(&id, sub, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(rootFolderID, "", 0); err != nil {
		return nil, err
	}
	return out, nil
}

func parseExcludePatterns(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ';'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		p := strings.TrimSpace(strings.ReplaceAll(f, "\\", "/"))
		p = strings.Trim(p, "/")
		if p != "" && !strings.HasPrefix(p, "#") {
			out = append(out, p)
		}
	}
	return out
}

func isExcluded(relPath string, patterns []string) bool {
	if len(patterns) == 0 {
		return false
	}
	clean := strings.Trim(strings.ReplaceAll(relPath, "\\", "/"), "/")
	segs := strings.Split(clean, "/")
	for _, pat := range patterns {
		if strings.Contains(pat, "/") {
			if ok, _ := path.Match(pat, clean); ok {
				return true
			}
		} else {
			for _, seg := range segs {
				if ok, _ := path.Match(pat, seg); ok {
					return true
				}
			}
		}
	}
	return false
}

func (s RunSummary) JSON() string {
	b, _ := json.Marshal(s)
	return string(b)
}
