package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/syncengine"
)

type syncManager struct {
	mu       sync.Mutex
	running  map[string]bool
	cancels  map[string]context.CancelFunc
	progress map[string]syncengine.ProgressSnapshot
	debounce map[string]*time.Timer
}

func newSyncManager() *syncManager {
	return &syncManager{
		running:  make(map[string]bool),
		cancels:  make(map[string]context.CancelFunc),
		progress: make(map[string]syncengine.ProgressSnapshot),
		debounce: make(map[string]*time.Timer),
	}
}

func (m *syncManager) setProgress(jobID string, p syncengine.ProgressSnapshot) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running[jobID] {
		m.progress[jobID] = p
	}
}

func (m *syncManager) getProgress(jobID string) *syncengine.ProgressSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running[jobID] {
		return nil
	}
	p, ok := m.progress[jobID]
	if !ok {
		return nil
	}
	cp := p
	return &cp
}

func (m *syncManager) isRunning(jobID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running[jobID]
}

func (m *syncManager) tryStart(jobID string, cancel context.CancelFunc) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running[jobID] {
		return false
	}
	m.running[jobID] = true
	if cancel != nil {
		m.cancels[jobID] = cancel
	}
	return true
}

func (m *syncManager) cancelJob(jobID string) bool {
	m.mu.Lock()
	cancel := m.cancels[jobID]
	running := m.running[jobID]
	m.mu.Unlock()
	if !running || cancel == nil {
		return false
	}
	cancel()
	return true
}

func (m *syncManager) finish(jobID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.running, jobID)
	delete(m.cancels, jobID)
	delete(m.progress, jobID)
}

// StartSyncScheduler lance la boucle périodique (1 min) exécutant les tâches planifiées.
func (s *Server) StartSyncScheduler(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tickScheduledSyncJobs(ctx)
		}
	}
}

func (s *Server) tickScheduledSyncJobs(ctx context.Context) {
	jobs, err := s.repo.ListEnabledSyncJobs(ctx)
	if err != nil {
		return
	}
	now := time.Now().Unix()
	for _, job := range jobs {
		if job.ScheduleMinutes <= 0 {
			continue
		}
		if s.syncMgr.isRunning(job.ID) {
			continue
		}
		if job.LastRunAt != nil && now-*job.LastRunAt < int64(job.ScheduleMinutes)*60 {
			continue
		}
		j := job
		go s.executeSyncJob(context.Background(), j, "schedule")
	}
}

// notifySyncChange déclenche (avec debounce de 15s) les tâches auto_on_change de l'utilisateur
// dont le dossier synchronisé contient folderID (ou la racine).
func (s *Server) notifySyncChange(userID string, folderID *string) {
	if s.syncMgr == nil || userID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		jobs, err := s.repo.ListSyncJobsByUser(ctx, userID)
		if err != nil {
			return
		}
		// Collecte les ancêtres du dossier modifié pour savoir quelles tâches sont concernées
		ancestors := map[string]bool{}
		if folderID != nil && *folderID != "" {
			ancestors[*folderID] = true
			if crumbs, err := s.repo.FolderBreadcrumbs(ctx, userID, *folderID); err == nil {
				for _, c := range crumbs {
					ancestors[c.ID] = true
				}
			}
		}
		for _, job := range jobs {
			if !job.Enabled || !job.AutoOnChange {
				continue
			}
			// Racine (LocalFolderID == nil) couvre tout; sinon vérifie si le dossier modifié est dedans
			if job.LocalFolderID != nil && *job.LocalFolderID != "" {
				if folderID == nil || !ancestors[*job.LocalFolderID] {
					continue
				}
			}
			s.scheduleDebouncedSync(job.ID)
		}
	}()
}

func (s *Server) scheduleDebouncedSync(jobID string) {
	s.syncMgr.mu.Lock()
	defer s.syncMgr.mu.Unlock()
	if t, ok := s.syncMgr.debounce[jobID]; ok {
		t.Stop()
	}
	s.syncMgr.debounce[jobID] = time.AfterFunc(15*time.Second, func() {
		s.syncMgr.mu.Lock()
		delete(s.syncMgr.debounce, jobID)
		s.syncMgr.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		job, err := s.repo.GetSyncJob(ctx, jobID)
		if err != nil || !job.Enabled {
			return
		}
		s.executeSyncJob(ctx, job, "auto")
	})
}

func (s *Server) openSyncTarget(ctx context.Context, u db.User, job db.SyncJob) (syncengine.RemoteTarget, string, error) {
	requireWrite := job.Direction == "push" || job.Direction == "bi"
	switch job.TargetType {
	case "s3":
		m, cli, _, msg := s.resolveAccessibleMount(ctx, u, job.TargetMountID, requireWrite)
		if cli == nil {
			return nil, "", errors.New(msg)
		}
		return syncengine.NewS3Target(cli), m.Name, nil
	case "sftp":
		m, cli, _, msg := s.resolveAccessibleSFTPMount(ctx, u, job.TargetMountID, requireWrite)
		if cli == nil {
			return nil, "", errors.New(msg)
		}
		return syncengine.NewSFTPTarget(cli), m.Name, nil
	case "webdav":
		m, cli, _, msg := s.resolveAccessibleWebDAVMount(ctx, u, job.TargetMountID, requireWrite)
		if cli == nil {
			return nil, "", errors.New(msg)
		}
		return syncengine.NewWebDAVTarget(cli), m.Name, nil
	default:
		return nil, "", errors.New("type de cible inconnu")
	}
}

func (s *Server) executeSyncJob(ctx context.Context, job db.SyncJob, trigger string) {
	runCtx, cancel := context.WithCancel(ctx)
	if !s.syncMgr.tryStart(job.ID, cancel) {
		cancel()
		return
	}
	defer func() {
		cancel()
		s.syncMgr.finish(job.ID)
	}()

	now := time.Now().Unix()
	run := db.SyncRun{
		ID:        uuid.NewString(),
		JobID:     job.ID,
		Trigger:   trigger,
		Status:    "running",
		StartedAt: now,
	}
	_ = s.repo.CreateSyncRun(context.Background(), run)
	_ = s.repo.UpdateSyncJobStatus(context.Background(), job.ID, "running", "", job.LastSummary, &now)

	fail := func(err error) {
		fin := time.Now().Unix()
		cancelled := errors.Is(err, context.Canceled)
		msg := err.Error()
		if cancelled {
			msg = "Synchronisation annulée par l'utilisateur"
		}
		run.Status = "error"
		run.ErrorMsg = msg
		run.FinishedAt = &fin
		_ = s.repo.FinishSyncRun(context.Background(), run)
		_ = s.repo.UpdateSyncJobStatus(context.Background(), job.ID, "error", msg, job.LastSummary, &fin)
		if s.log != nil {
			s.log.Warn("synchronisation échouée", "jobId", job.ID, "name", job.Name, "cancelled", cancelled, "error", msg)
		}
		if !cancelled {
			ncfg := s.loadNotifyConfig(context.Background())
			if ncfg.Enabled && ncfg.AlertSyncError {
				go func(jobName, errMsg string) {
					nctx, ncancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer ncancel()
					_ = s.sendAlert(
						nctx,
						ncfg,
						fmt.Sprintf("FlexyCloud — Échec synchro « %s »", jobName),
						fmt.Sprintf("La synchronisation « %s » (%s) a échoué : %s", jobName, trigger, errMsg),
					)
				}(job.Name, msg)
			}
		}
	}

	u, err := s.repo.GetUserByID(runCtx, job.UserID)
	if err != nil {
		fail(errors.New("utilisateur propriétaire introuvable"))
		return
	}

	var encKey []byte
	if job.EncryptMode == "content" || job.EncryptMode == "full" {
		if s.s3Secrets == nil || job.EncryptKeyEnc == "" {
			fail(errors.New("clé de chiffrement indisponible"))
			return
		}
		rawB64, err := s.s3Secrets.Decrypt("sync:"+job.ID, job.EncryptKeyEnc)
		if err != nil {
			fail(errors.New("déchiffrement de la clé de synchronisation impossible"))
			return
		}
		encKey, err = base64.RawStdEncoding.DecodeString(rawB64)
		if err != nil || len(encKey) != 32 {
			fail(errors.New("clé de chiffrement corrompue"))
			return
		}
	}

	target, _, err := s.openSyncTarget(runCtx, u, job)
	if err != nil {
		fail(err)
		return
	}
	defer target.Close()

	summary, err := syncengine.RunWithProgress(runCtx, s.repo, s.store, job, target, encKey, s.cfg.MaxUploadBytes, func(p syncengine.ProgressSnapshot) {
		s.syncMgr.setProgress(job.ID, p)
	})
	if err != nil {
		fail(err)
		return
	}

	fin := time.Now().Unix()
	run.Status = "ok"
	run.Uploaded = summary.Uploaded
	run.Downloaded = summary.Downloaded
	run.Deleted = summary.Deleted
	run.Conflicts = summary.Conflicts
	run.Skipped = summary.Skipped
	run.BytesTransferred = summary.BytesTransferred
	run.FinishedAt = &fin
	_ = s.repo.FinishSyncRun(context.Background(), run)
	_ = s.repo.UpdateSyncJobStatus(context.Background(), job.ID, "ok", "", summary.JSON(), &fin)
}

// --- Handlers HTTP REST ---

type syncJobResponse struct {
	db.SyncJob
	LocalFolderName string                       `json:"localFolderName"`
	TargetMountName string                       `json:"targetMountName"`
	Running         bool                         `json:"running"`
	Progress        *syncengine.ProgressSnapshot `json:"progress,omitempty"`
}

func (s *Server) enrichSyncJob(ctx context.Context, u db.User, j db.SyncJob) syncJobResponse {
	resp := syncJobResponse{
		SyncJob:         j,
		LocalFolderName: "Mes fichiers (racine)",
		TargetMountName: j.TargetMountID,
		Running:         s.syncMgr.isRunning(j.ID),
		Progress:        s.syncMgr.getProgress(j.ID),
	}
	if j.LocalFolderID != nil && *j.LocalFolderID != "" {
		if crumbs, err := s.repo.FolderBreadcrumbs(ctx, u.ID, *j.LocalFolderID); err == nil && len(crumbs) > 0 {
			parts := make([]string, len(crumbs))
			for i, c := range crumbs {
				parts[i] = c.Name
			}
			resp.LocalFolderName = "/" + strings.Join(parts, "/")
		}
	}
	switch j.TargetType {
	case "s3":
		if m, err := s.repo.GetS3Mount(ctx, j.TargetMountID); err == nil {
			resp.TargetMountName = m.Name
		}
	case "sftp":
		if m, err := s.repo.GetSFTPMount(ctx, j.TargetMountID); err == nil {
			resp.TargetMountName = m.Name
		}
	case "webdav":
		if m, err := s.repo.GetWebDAVMount(ctx, j.TargetMountID); err == nil {
			resp.TargetMountName = m.Name
		}
	}
	return resp
}

func (s *Server) handleListSyncJobs(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	jobs, err := s.repo.ListSyncJobsByUser(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des synchronisations impossible"})
		return
	}
	out := make([]syncJobResponse, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, s.enrichSyncJob(r.Context(), u, j))
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": out})
}

type syncJobInput struct {
	Name            string  `json:"name"`
	LocalFolderID   *string `json:"localFolderId"`
	TargetType      string  `json:"targetType"`
	TargetMountID   string  `json:"targetMountId"`
	TargetPath      string  `json:"targetPath"`
	Direction       string  `json:"direction"`
	DeleteMirror    bool    `json:"deleteMirror"`
	ConflictPolicy  string  `json:"conflictPolicy"`
	EncryptMode     string  `json:"encryptMode"`
	EncryptPassword string  `json:"encryptPassword"`
	ScheduleMinutes int     `json:"scheduleMinutes"`
	AutoOnChange    bool    `json:"autoOnChange"`
	ExcludePatterns *string `json:"excludePatterns"`
	Enabled         *bool   `json:"enabled"`
}

func normalizeTargetPath(p string) string {
	p = strings.Trim(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
	if strings.Contains(p, "..") {
		return ""
	}
	return p
}

func (s *Server) validateMountAccess(ctx context.Context, u db.User, targetType, mountID string, requireWrite bool) (int, string) {
	switch targetType {
	case "s3":
		_, cli, code, msg := s.resolveAccessibleMount(ctx, u, mountID, requireWrite)
		if cli == nil {
			return code, msg
		}
		return 0, ""
	case "sftp":
		m, err := s.repo.GetSFTPMount(ctx, mountID)
		if err != nil || !m.Enabled || !canAccessSFTPMount(u, m) {
			return http.StatusNotFound, "montage SFTP introuvable"
		}
		if requireWrite && m.ReadOnly {
			return http.StatusForbidden, "ce montage SFTP est en lecture seule"
		}
		return 0, ""
	case "webdav":
		_, cli, code, msg := s.resolveAccessibleWebDAVMount(ctx, u, mountID, requireWrite)
		if cli == nil {
			return code, msg
		}
		return 0, ""
	default:
		return http.StatusBadRequest, "type de cible invalide (s3, sftp ou webdav)"
	}
}

func (s *Server) handleCreateSyncJob(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	var req syncJobInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if len(req.Name) < 1 || len(req.Name) > 80 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "le nom doit contenir entre 1 et 80 caractères"})
		return
	}
	if req.Direction != "push" && req.Direction != "pull" && req.Direction != "bi" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "direction invalide (push, pull ou bi)"})
		return
	}
	if req.ConflictPolicy == "" {
		req.ConflictPolicy = "keep_both"
	}
	if req.ConflictPolicy != "keep_both" && req.ConflictPolicy != "newest" && req.ConflictPolicy != "local" && req.ConflictPolicy != "remote" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "politique de conflit invalide"})
		return
	}
	if req.EncryptMode == "" {
		req.EncryptMode = "none"
	}
	if req.EncryptMode != "none" && req.EncryptMode != "content" && req.EncryptMode != "full" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mode de chiffrement invalide"})
		return
	}
	if req.LocalFolderID != nil && *req.LocalFolderID != "" {
		if _, err := s.repo.GetFolder(ctx, u.ID, *req.LocalFolderID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dossier local introuvable"})
			return
		}
	} else {
		req.LocalFolderID = nil
	}

	if code, msg := s.validateMountAccess(ctx, u, req.TargetType, req.TargetMountID, req.Direction != "pull"); code != 0 {
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}

	jobID := uuid.NewString()
	var keyEnc, salt string
	if req.EncryptMode != "none" {
		if s.s3Secrets == nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "coffre de chiffrement indisponible"})
			return
		}
		var err error
		salt, err = syncengine.NewSalt()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "génération sel impossible"})
			return
		}
		derived, err := syncengine.DeriveKey(req.EncryptPassword, salt)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		keyEnc, err = s.s3Secrets.Encrypt("sync:"+jobID, base64.RawStdEncoding.EncodeToString(derived))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement clé impossible"})
			return
		}
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	excludePatterns := ""
	if req.ExcludePatterns != nil {
		excludePatterns = strings.TrimSpace(*req.ExcludePatterns)
		if len(excludePatterns) > 2000 {
			excludePatterns = excludePatterns[:2000]
		}
	}
	job := db.SyncJob{
		ID:              jobID,
		UserID:          u.ID,
		Name:            req.Name,
		LocalFolderID:   req.LocalFolderID,
		TargetType:      req.TargetType,
		TargetMountID:   req.TargetMountID,
		TargetPath:      normalizeTargetPath(req.TargetPath),
		Direction:       req.Direction,
		DeleteMirror:    req.DeleteMirror,
		ConflictPolicy:  req.ConflictPolicy,
		EncryptMode:     req.EncryptMode,
		EncryptKeyEnc:   keyEnc,
		EncryptSalt:     salt,
		HasEncryptKey:   keyEnc != "",
		ScheduleMinutes: max(0, req.ScheduleMinutes),
		AutoOnChange:    req.AutoOnChange,
		ExcludePatterns: excludePatterns,
		Enabled:         enabled,
	}
	if err := s.repo.CreateSyncJob(ctx, job); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "création de la synchronisation impossible"})
		return
	}
	writeJSON(w, http.StatusCreated, s.enrichSyncJob(ctx, u, job))
}

func (s *Server) handleUpdateSyncJob(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	id := r.PathValue("id")
	cur, err := s.repo.GetSyncJob(ctx, id)
	if err != nil || cur.UserID != u.ID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "synchronisation introuvable"})
		return
	}
	var req syncJobInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if strings.TrimSpace(req.Name) != "" {
		cur.Name = strings.TrimSpace(req.Name)
	}
	if req.Direction != "" {
		if req.Direction != "push" && req.Direction != "pull" && req.Direction != "bi" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "direction invalide"})
			return
		}
		cur.Direction = req.Direction
	}
	if req.ConflictPolicy != "" {
		cur.ConflictPolicy = req.ConflictPolicy
	}
	if req.TargetType != "" && req.TargetMountID != "" {
		if code, msg := s.validateMountAccess(ctx, u, req.TargetType, req.TargetMountID, cur.Direction != "pull"); code != 0 {
			writeJSON(w, code, map[string]string{"error": msg})
			return
		}
		cur.TargetType = req.TargetType
		cur.TargetMountID = req.TargetMountID
	}
	cur.TargetPath = normalizeTargetPath(req.TargetPath)
	cur.DeleteMirror = req.DeleteMirror
	cur.ScheduleMinutes = max(0, req.ScheduleMinutes)
	cur.AutoOnChange = req.AutoOnChange
	if req.ExcludePatterns != nil {
		ep := strings.TrimSpace(*req.ExcludePatterns)
		if len(ep) > 2000 {
			ep = ep[:2000]
		}
		cur.ExcludePatterns = ep
	}
	if req.Enabled != nil {
		cur.Enabled = *req.Enabled
	}
	if req.LocalFolderID != nil && *req.LocalFolderID != "" {
		if _, err := s.repo.GetFolder(ctx, u.ID, *req.LocalFolderID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dossier local introuvable"})
			return
		}
		cur.LocalFolderID = req.LocalFolderID
	} else if req.LocalFolderID != nil {
		cur.LocalFolderID = nil
	}
	if req.EncryptMode != "" {
		cur.EncryptMode = req.EncryptMode
	}
	if cur.EncryptMode == "none" {
		cur.EncryptKeyEnc = ""
		cur.EncryptSalt = ""
	} else if req.EncryptPassword != "" {
		salt, err := syncengine.NewSalt()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "génération sel impossible"})
			return
		}
		derived, err := syncengine.DeriveKey(req.EncryptPassword, salt)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		keyEnc, err := s.s3Secrets.Encrypt("sync:"+cur.ID, base64.RawStdEncoding.EncodeToString(derived))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement clé impossible"})
			return
		}
		cur.EncryptKeyEnc = keyEnc
		cur.EncryptSalt = salt
	} else if cur.EncryptKeyEnc == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "un mot de passe est requis pour activer le chiffrement"})
		return
	}

	if err := s.repo.UpdateSyncJob(ctx, cur); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	cur.HasEncryptKey = cur.EncryptKeyEnc != ""
	writeJSON(w, http.StatusOK, s.enrichSyncJob(ctx, u, cur))
}

func (s *Server) handleDeleteSyncJob(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := r.PathValue("id")
	if err := s.repo.DeleteSyncJob(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "synchronisation introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleRunSyncJob(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	id := r.PathValue("id")
	job, err := s.repo.GetSyncJob(ctx, id)
	if err != nil || job.UserID != u.ID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "synchronisation introuvable"})
		return
	}
	if s.syncMgr.isRunning(job.ID) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "cette synchronisation est déjà en cours"})
		return
	}
	go s.executeSyncJob(context.Background(), job, "manual")
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true, "jobId": job.ID})
}

func (s *Server) handleCancelSyncJob(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	id := r.PathValue("id")
	job, err := s.repo.GetSyncJob(ctx, id)
	if err != nil || job.UserID != u.ID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "synchronisation introuvable"})
		return
	}
	if !s.syncMgr.cancelJob(job.ID) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "aucune synchronisation en cours pour cette tâche"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": true, "jobId": job.ID})
}

func (s *Server) handleListSyncJobRuns(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	id := r.PathValue("id")
	job, err := s.repo.GetSyncJob(ctx, id)
	if err != nil || job.UserID != u.ID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "synchronisation introuvable"})
		return
	}
	runs, err := s.repo.ListSyncRuns(ctx, job.ID, 30)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture de l'historique impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}
