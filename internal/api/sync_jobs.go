package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"cloud/internal/auth"
	"cloud/internal/db"
	"cloud/internal/storage"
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

func parseScheduleHHMM(v string) (int, int, bool) {
	v = strings.TrimSpace(v)
	if len(v) != 5 || v[2] != ':' {
		return 0, 0, false
	}
	h := int(v[0]-'0')*10 + int(v[1]-'0')
	m := int(v[3]-'0')*10 + int(v[4]-'0')
	if v[0] < '0' || v[0] > '9' || v[1] < '0' || v[1] > '9' || v[3] < '0' || v[3] > '9' || v[4] < '0' || v[4] > '9' {
		return 0, 0, false
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

func computeNextRunAt(j db.SyncJob, now time.Time) *int64 {
	if !j.Enabled || j.ScheduleMinutes <= 0 {
		return nil
	}
	if j.ScheduleMinutes == 1440 {
		if h, m, ok := parseScheduleHHMM(j.ScheduleTime); ok {
			todayTarget := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
			if now.Before(todayTarget) {
				ts := todayTarget.Unix()
				return &ts
			}
			// Si déjà passé aujourd'hui et pas encore tourné depuis todayTarget, imminent
			if j.LastRunAt == nil || *j.LastRunAt < todayTarget.Unix() {
				ts := now.Unix()
				return &ts
			}
			ts := todayTarget.Add(24 * time.Hour).Unix()
			return &ts
		}
	}
	if j.LastRunAt == nil {
		ts := now.Unix()
		return &ts
	}
	ts := *j.LastRunAt + int64(j.ScheduleMinutes)*60
	return &ts
}

func (s *Server) tickScheduledSyncJobs(ctx context.Context) {
	jobs, err := s.repo.ListEnabledSyncJobs(ctx)
	if err != nil {
		return
	}
	nowTime := time.Now()
	now := nowTime.Unix()
	for _, job := range jobs {
		if job.ScheduleMinutes <= 0 {
			continue
		}
		if s.syncMgr.isRunning(job.ID) {
			continue
		}
		if job.ScheduleMinutes == 1440 {
			if h, m, ok := parseScheduleHHMM(job.ScheduleTime); ok {
				todayTarget := time.Date(nowTime.Year(), nowTime.Month(), nowTime.Day(), h, m, 0, 0, nowTime.Location()).Unix()
				if now < todayTarget {
					continue
				}
				if job.LastRunAt != nil && *job.LastRunAt >= todayTarget {
					continue
				}
				j := job
				go s.executeSyncJob(context.Background(), j, "schedule", false)
				continue
			}
		}
		if job.LastRunAt != nil && now-*job.LastRunAt < int64(job.ScheduleMinutes)*60 {
			continue
		}
		j := job
		go s.executeSyncJob(context.Background(), j, "schedule", false)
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
		s.executeSyncJob(ctx, job, "auto", false)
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

func (s *Server) decryptSyncJobKey(job db.SyncJob) ([]byte, error) {
	if job.EncryptMode != "content" && job.EncryptMode != "full" {
		return nil, nil
	}
	if s.s3Secrets == nil || job.EncryptKeyEnc == "" {
		return nil, errors.New("clé de chiffrement indisponible")
	}
	rawB64, err := s.s3Secrets.Decrypt("sync:"+job.ID, job.EncryptKeyEnc)
	if err != nil {
		return nil, errors.New("déchiffrement de la clé de synchronisation impossible")
	}
	encKey, err := base64.RawStdEncoding.DecodeString(rawB64)
	if err != nil || len(encKey) != 32 {
		return nil, errors.New("clé de chiffrement corrompue")
	}
	return encKey, nil
}

func (s *Server) executeSyncJob(ctx context.Context, job db.SyncJob, trigger string, forceDeleteGuard bool) {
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

	sendSyncAlert := func(jobName, errMsg string) {
		ncfg := s.loadNotifyConfig(context.Background())
		if ncfg.Enabled && ncfg.AlertSyncError {
			go func(name, msg string) {
				nctx, ncancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer ncancel()
				_ = s.sendAlert(
					nctx,
					ncfg,
					fmt.Sprintf("FlexyCloud — Alerte synchro « %s »", name),
					fmt.Sprintf("La synchronisation « %s » (%s) nécessite votre attention : %s", name, trigger, msg),
				)
			}(jobName, errMsg)
		}
	}

	fail := func(err error) {
		fin := time.Now().Unix()
		cancelled := errors.Is(err, context.Canceled)
		guardBlocked := errors.Is(err, syncengine.ErrDeleteGuardTriggered)
		msg := err.Error()
		status := "error"
		if cancelled {
			msg = "Synchronisation annulée par l'utilisateur"
		} else if guardBlocked {
			status = "guard_blocked"
		}
		run.Status = status
		run.ErrorMsg = msg
		run.FinishedAt = &fin
		_ = s.repo.FinishSyncRun(context.Background(), run)
		_ = s.repo.UpdateSyncJobStatus(context.Background(), job.ID, status, msg, job.LastSummary, &fin)
		if s.log != nil {
			s.log.Warn("synchronisation interrompue", "jobId", job.ID, "name", job.Name, "status", status, "error", msg)
		}
		if !cancelled {
			sendSyncAlert(job.Name, msg)
		}
	}

	u, err := s.repo.GetUserByID(runCtx, job.UserID)
	if err != nil {
		fail(errors.New("utilisateur propriétaire introuvable"))
		return
	}

	encKey, err := s.decryptSyncJobKey(job)
	if err != nil {
		fail(err)
		return
	}

	target, _, err := s.openSyncTarget(runCtx, u, job)
	if err != nil {
		fail(err)
		return
	}
	defer target.Close()

	summary, err := syncengine.RunWithOptions(runCtx, s.repo, s.store, job, target, encKey, syncengine.RunOptions{
		MaxFileBytes:     s.maxUploadBytes(runCtx),
		QuotaBytes:       u.QuotaBytes,
		ForceDeleteGuard: forceDeleteGuard,
		OnProgress: func(p syncengine.ProgressSnapshot) {
			s.syncMgr.setProgress(job.ID, p)
		},
		ScanBlob: func(sctx context.Context, fileName, storageKey string) (string, bool) {
			return s.scanUploadedBlob(sctx, nil, u, fileName, storageKey)
		},
	})
	if err != nil {
		fail(err)
		return
	}

	fin := time.Now().Unix()
	status := "ok"
	errMsg := ""
	if summary.Failed > 0 {
		status = "partial"
		errMsg = fmt.Sprintf("%d fichier(s) en erreur (consultez l'historique détaillé)", summary.Failed)
		sendSyncAlert(job.Name, errMsg)
	}
	run.Status = status
	run.Uploaded = summary.Uploaded
	run.Downloaded = summary.Downloaded
	run.Deleted = summary.Deleted
	run.Conflicts = summary.Conflicts
	run.Skipped = summary.Skipped
	run.Failed = summary.Failed
	run.BytesTransferred = summary.BytesTransferred
	run.ErrorMsg = errMsg
	run.DetailsJSON = summary.DetailsJSON()
	run.FinishedAt = &fin
	_ = s.repo.FinishSyncRun(context.Background(), run)
	_ = s.repo.UpdateSyncJobStatus(context.Background(), job.ID, status, errMsg, summary.JSON(), &fin)
}

// --- Handlers HTTP REST ---

type syncJobResponse struct {
	db.SyncJob
	LocalFolderName string                       `json:"localFolderName"`
	TargetMountName string                       `json:"targetMountName"`
	Running         bool                         `json:"running"`
	NextRunAt       *int64                       `json:"nextRunAt,omitempty"`
	Progress        *syncengine.ProgressSnapshot `json:"progress,omitempty"`
}

func (s *Server) enrichSyncJob(ctx context.Context, u db.User, j db.SyncJob) syncJobResponse {
	resp := syncJobResponse{
		SyncJob:         j,
		LocalFolderName: "Mes fichiers (racine)",
		TargetMountName: j.TargetMountID,
		Running:         s.syncMgr.isRunning(j.ID),
		NextRunAt:       computeNextRunAt(j, time.Now()),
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
	Name               string  `json:"name"`
	LocalFolderID      *string `json:"localFolderId"`
	TargetType         string  `json:"targetType"`
	TargetMountID      string  `json:"targetMountId"`
	TargetPath         string  `json:"targetPath"`
	Direction          string  `json:"direction"`
	DeleteMirror       bool    `json:"deleteMirror"`
	ConflictPolicy     string  `json:"conflictPolicy"`
	EncryptMode        string  `json:"encryptMode"`
	EncryptPassword    string  `json:"encryptPassword"`
	ScheduleMinutes    int     `json:"scheduleMinutes"`
	ScheduleTime       *string `json:"scheduleTime"`
	AutoOnChange       bool    `json:"autoOnChange"`
	ExcludePatterns    *string `json:"excludePatterns"`
	BandwidthLimitKbps *int    `json:"bandwidthLimitKbps"`
	Concurrency        *int    `json:"concurrency"`
	MaxDeletePct       *int    `json:"maxDeletePct"`
	ContinueOnError    *bool   `json:"continueOnError"`
	Enabled            *bool   `json:"enabled"`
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
		release, ok := auth.AcquireArgonSlot()
		if !ok {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": auth.ErrAuthBusy.Error()})
			return
		}
		derived, err := syncengine.DeriveKey(req.EncryptPassword, salt)
		release()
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
	scheduleTime := ""
	if req.ScheduleTime != nil && strings.TrimSpace(*req.ScheduleTime) != "" {
		if _, _, ok := parseScheduleHHMM(*req.ScheduleTime); !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "heure planifiée invalide (format HH:MM attendu)"})
			return
		}
		scheduleTime = strings.TrimSpace(*req.ScheduleTime)
	}
	bwKbps := 0
	if req.BandwidthLimitKbps != nil {
		bwKbps = max(0, min(*req.BandwidthLimitKbps, 1024*1024))
	}
	concurrency := 3
	if req.Concurrency != nil {
		concurrency = max(1, min(*req.Concurrency, 4))
	}
	maxDeletePct := 30
	if req.MaxDeletePct != nil {
		maxDeletePct = max(0, min(*req.MaxDeletePct, 100))
	}
	continueOnError := true
	if req.ContinueOnError != nil {
		continueOnError = *req.ContinueOnError
	}
	job := db.SyncJob{
		ID:                 jobID,
		UserID:             u.ID,
		Name:               req.Name,
		LocalFolderID:      req.LocalFolderID,
		TargetType:         req.TargetType,
		TargetMountID:      req.TargetMountID,
		TargetPath:         normalizeTargetPath(req.TargetPath),
		Direction:          req.Direction,
		DeleteMirror:       req.DeleteMirror,
		ConflictPolicy:     req.ConflictPolicy,
		EncryptMode:        req.EncryptMode,
		EncryptKeyEnc:      keyEnc,
		EncryptSalt:        salt,
		HasEncryptKey:      keyEnc != "",
		ScheduleMinutes:    max(0, req.ScheduleMinutes),
		ScheduleTime:       scheduleTime,
		AutoOnChange:       req.AutoOnChange,
		ExcludePatterns:    excludePatterns,
		BandwidthLimitKbps: bwKbps,
		Concurrency:        concurrency,
		MaxDeletePct:       maxDeletePct,
		ContinueOnError:    continueOnError,
		Enabled:            enabled,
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
	if req.ScheduleTime != nil {
		st := strings.TrimSpace(*req.ScheduleTime)
		if st != "" {
			if _, _, ok := parseScheduleHHMM(st); !ok {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "heure planifiée invalide (format HH:MM attendu)"})
				return
			}
		}
		cur.ScheduleTime = st
	}
	cur.AutoOnChange = req.AutoOnChange
	if req.ExcludePatterns != nil {
		ep := strings.TrimSpace(*req.ExcludePatterns)
		if len(ep) > 2000 {
			ep = ep[:2000]
		}
		cur.ExcludePatterns = ep
	}
	if req.BandwidthLimitKbps != nil {
		cur.BandwidthLimitKbps = max(0, min(*req.BandwidthLimitKbps, 1024*1024))
	}
	if req.Concurrency != nil {
		cur.Concurrency = max(1, min(*req.Concurrency, 4))
	}
	if req.MaxDeletePct != nil {
		cur.MaxDeletePct = max(0, min(*req.MaxDeletePct, 100))
	}
	if req.ContinueOnError != nil {
		cur.ContinueOnError = *req.ContinueOnError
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
		release, ok := auth.AcquireArgonSlot()
		if !ok {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": auth.ErrAuthBusy.Error()})
			return
		}
		derived, err := syncengine.DeriveKey(req.EncryptPassword, salt)
		release()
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
	var body struct {
		ForceDeleteGuard bool `json:"forceDeleteGuard"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	go s.executeSyncJob(context.Background(), job, "manual", body.ForceDeleteGuard)
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true, "jobId": job.ID})
}

func (s *Server) handleRunAllSyncJobs(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	jobs, err := s.repo.ListSyncJobsByUser(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des synchronisations impossible"})
		return
	}
	started := 0
	for _, j := range jobs {
		if !j.Enabled || s.syncMgr.isRunning(j.ID) {
			continue
		}
		jobCopy := j
		go s.executeSyncJob(context.Background(), jobCopy, "manual", false)
		started++
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"started": started})
}

func (s *Server) handleDryRunSyncJob(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	id := r.PathValue("id")
	job, err := s.repo.GetSyncJob(ctx, id)
	if err != nil || job.UserID != u.ID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "synchronisation introuvable"})
		return
	}
	encKey, err := s.decryptSyncJobKey(job)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	target, _, err := s.openSyncTarget(ctx, u, job)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	defer target.Close()

	res, err := syncengine.DryRun(ctx, s.repo, job, target, encKey)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleResetSyncJobState(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	id := r.PathValue("id")
	job, err := s.repo.GetSyncJob(ctx, id)
	if err != nil || job.UserID != u.ID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "synchronisation introuvable"})
		return
	}
	if s.syncMgr.isRunning(job.ID) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "impossible pendant une synchronisation en cours"})
		return
	}
	if err := s.repo.ResetSyncState(ctx, job.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "réinitialisation impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"reset": true})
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

func estimatePlainSize(encryptMode string, remoteSize int64) int64 {
	if encryptMode != "content" && encryptMode != "full" {
		return remoteSize
	}
	// Format FXC1 : header 16 o + par bloc de 64 Kio : 4 o longueur + 16 o tag GCM = 20 o
	const header = int64(16)
	const chunkOverhead = int64(20)
	const encChunk = int64(64*1024) + chunkOverhead
	if remoteSize <= header+chunkOverhead {
		return 0
	}
	body := remoteSize - header
	fullChunks := body / encChunk
	rem := body % encChunk
	plain := fullChunks * int64(64*1024)
	if rem > chunkOverhead {
		plain += rem - chunkOverhead
	}
	return plain
}

type syncBrowseFolder struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	FileCount int    `json:"fileCount"`
}

type syncBrowseFile struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	ModTime  int64  `json:"modTime"`
	MimeType string `json:"mimeType"`
}

func (s *Server) handleBrowseSyncJob(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	id := r.PathValue("id")
	job, err := s.repo.GetSyncJob(ctx, id)
	if err != nil || job.UserID != u.ID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "synchronisation introuvable"})
		return
	}
	encKey, err := s.decryptSyncJobKey(job)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	target, _, err := s.openSyncTarget(ctx, u, job)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	defer target.Close()

	rawRemote, err := target.ListRecursive(ctx, job.TargetPath)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": fmt.Sprintf("lecture distante impossible : %v", err)})
		return
	}

	curPath := normalizeTargetPath(r.URL.Query().Get("path"))
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

	folderCounts := map[string]int{}
	files := []syncBrowseFile{}
	totalFiles := 0

	for _, re := range rawRemote {
		plainRel, ok, err := syncengine.DecodeRemotePath(job.EncryptMode, encKey, re.RelPath)
		if err != nil || !ok {
			continue
		}
		plainRel = strings.Trim(plainRel, "/")
		if plainRel == "" {
			continue
		}
		totalFiles++
		plainSize := estimatePlainSize(job.EncryptMode, re.Size)
		mt := mime.TypeByExtension(path.Ext(plainRel))
		if mt == "" {
			mt = "application/octet-stream"
		}

		if query != "" {
			if strings.Contains(strings.ToLower(plainRel), query) {
				files = append(files, syncBrowseFile{
					Name:     path.Base(plainRel),
					Path:     plainRel,
					Size:     plainSize,
					ModTime:  re.ModTime,
					MimeType: mt,
				})
			}
			continue
		}

		// Filtrage par dossier courant
		relUnderCur := plainRel
		if curPath != "" {
			if !strings.HasPrefix(plainRel, curPath+"/") {
				continue
			}
			relUnderCur = strings.TrimPrefix(plainRel, curPath+"/")
		}
		if slash := strings.IndexByte(relUnderCur, '/'); slash >= 0 {
			subName := relUnderCur[:slash]
			folderCounts[subName]++
		} else {
			files = append(files, syncBrowseFile{
				Name:     relUnderCur,
				Path:     plainRel,
				Size:     plainSize,
				ModTime:  re.ModTime,
				MimeType: mt,
			})
		}
	}

	folders := make([]syncBrowseFolder, 0, len(folderCounts))
	for name, cnt := range folderCounts {
		fp := name
		if curPath != "" {
			fp = curPath + "/" + name
		}
		folders = append(folders, syncBrowseFolder{
			Name:      name,
			Path:      fp,
			FileCount: cnt,
		})
	}
	sort.Slice(folders, func(i, j int) bool {
		return strings.ToLower(folders[i].Name) < strings.ToLower(folders[j].Name)
	})
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"path":       curPath,
		"folders":    folders,
		"files":      files,
		"totalFiles": totalFiles,
	})
}

func (s *Server) handleDownloadSyncJobFile(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	id := r.PathValue("id")
	job, err := s.repo.GetSyncJob(ctx, id)
	if err != nil || job.UserID != u.ID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "synchronisation introuvable"})
		return
	}
	relPath := normalizeTargetPath(r.URL.Query().Get("path"))
	if relPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chemin de fichier manquant"})
		return
	}
	encKey, err := s.decryptSyncJobKey(job)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	remoteRel, err := syncengine.EncodeRemotePath(job.EncryptMode, encKey, relPath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	target, _, err := s.openSyncTarget(ctx, u, job)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	defer target.Close()

	rc, err := target.Get(ctx, job.TargetPath, remoteRel)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable sur la cible"})
		return
	}
	defer rc.Close()

	var reader io.Reader = rc
	if job.EncryptMode == "content" || job.EncryptMode == "full" {
		dr, err := syncengine.NewDecryptReader(rc, encKey)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "déchiffrement impossible"})
			return
		}
		reader = dr
	}

	fileName := path.Base(relPath)
	mt := mime.TypeByExtension(path.Ext(fileName))
	if mt == "" {
		mt = "application/octet-stream"
	}
	inline := r.URL.Query().Get("inline") == "1"
	safeInline := strings.HasPrefix(mt, "image/") ||
		strings.HasPrefix(mt, "video/") ||
		strings.HasPrefix(mt, "audio/") ||
		strings.HasPrefix(mt, "text/") ||
		mt == "application/pdf" ||
		mt == "application/json"

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	if inline && safeInline && !strings.Contains(mt, "svg") && !strings.Contains(mt, "html") {
		w.Header().Set("Content-Type", mt)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": fileName}))
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName}))
	}
	_, _ = io.Copy(w, reader)
}

func (s *Server) handleRestoreSyncJobFiles(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	id := r.PathValue("id")
	job, err := s.repo.GetSyncJob(ctx, id)
	if err != nil || job.UserID != u.ID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "synchronisation introuvable"})
		return
	}

	var body struct {
		Paths          []string `json:"paths"`
		TargetFolderID *string  `json:"targetFolderId"`
		UseJobFolder   bool     `json:"useJobFolder"`
	}
	if err := readJSONLimit(w, r, &body, 256<<10); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if len(body.Paths) == 0 || len(body.Paths) > 50 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sélectionnez entre 1 et 50 fichiers à restaurer"})
		return
	}

	rootFolderID := body.TargetFolderID
	if body.UseJobFolder {
		rootFolderID = job.LocalFolderID
	} else if rootFolderID != nil && *rootFolderID != "" {
		if _, err := s.repo.GetFolder(ctx, u.ID, *rootFolderID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dossier de destination introuvable"})
			return
		}
	} else {
		rootFolderID = nil
	}

	encKey, err := s.decryptSyncJobKey(job)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	target, _, err := s.openSyncTarget(ctx, u, job)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	defer target.Close()

	restored := 0
	var errs []string
	maxBytes := s.maxUploadBytes(ctx)
	if maxBytes <= 0 {
		maxBytes = 5 << 30
	}

	for _, rawP := range body.Paths {
		relPath := normalizeTargetPath(rawP)
		if relPath == "" {
			continue
		}
		dirPart := path.Dir(relPath)
		rawFileName := path.Base(relPath)
		fileName, vErr := validateName(rawFileName)
		if vErr != nil {
			errs = append(errs, fmt.Sprintf("%s : nom de fichier invalide", relPath))
			continue
		}
		var cleanSegs []string
		if dirPart != "." && dirPart != "" && dirPart != "/" {
			validDir := true
			for _, seg := range strings.Split(dirPart, "/") {
				cleanSeg, sErr := validateName(seg)
				if sErr != nil {
					errs = append(errs, fmt.Sprintf("%s : nom de dossier invalide", relPath))
					validDir = false
					break
				}
				cleanSegs = append(cleanSegs, cleanSeg)
			}
			if !validDir {
				continue
			}
		}

		fileLimit := maxBytes
		if u.QuotaBytes != nil {
			used, qErr := s.repo.UserUsedBytes(ctx, u.ID)
			if qErr != nil {
				errs = append(errs, fmt.Sprintf("%s : vérification du quota impossible", relPath))
				continue
			}
			remaining := *u.QuotaBytes - used
			if remaining <= 0 {
				errs = append(errs, fmt.Sprintf("%s : quota de stockage dépassé", relPath))
				continue
			}
			if remaining < fileLimit {
				fileLimit = remaining
			}
		}

		remoteRel, err := syncengine.EncodeRemotePath(job.EncryptMode, encKey, relPath)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s : %v", relPath, err))
			continue
		}
		rc, err := target.Get(ctx, job.TargetPath, remoteRel)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s : introuvable", relPath))
			continue
		}
		var reader io.Reader = rc
		if job.EncryptMode == "content" || job.EncryptMode == "full" {
			dr, derr := syncengine.NewDecryptReader(rc, encKey)
			if derr != nil {
				_ = rc.Close()
				errs = append(errs, fmt.Sprintf("%s : déchiffrement impossible", relPath))
				continue
			}
			reader = dr
		}
		storageKey := uuid.NewString()
		putRes, perr := s.store.Put(ctx, storageKey, reader, fileLimit)
		_ = rc.Close()
		if perr != nil {
			_ = s.store.Delete(context.Background(), storageKey)
			if errors.Is(perr, storage.ErrTooLarge) {
				errs = append(errs, fmt.Sprintf("%s : fichier trop volumineux ou quota dépassé", relPath))
			} else {
				errs = append(errs, fmt.Sprintf("%s : %v", relPath, perr))
			}
			continue
		}

		if sig, blocked := s.scanUploadedBlob(ctx, r, u, fileName, storageKey); blocked {
			_ = s.store.Delete(context.Background(), storageKey)
			errs = append(errs, fmt.Sprintf("%s : bloqué par l'antivirus (%s)", relPath, sig))
			continue
		}

		parentID := rootFolderID
		if len(cleanSegs) > 0 {
			folder, ferr := s.repo.EnsureFolderPath(ctx, u.ID, rootFolderID, cleanSegs)
			if ferr != nil {
				_ = s.store.Delete(context.Background(), storageKey)
				errs = append(errs, fmt.Sprintf("%s : %v", relPath, ferr))
				continue
			}
			fid := folder.ID
			parentID = &fid
		}

		mt := mime.TypeByExtension(path.Ext(fileName))
		if mt == "" {
			mt = "application/octet-stream"
		}
		rec := db.FileRecord{
			ID:         uuid.NewString(),
			UserID:     u.ID,
			FolderID:   parentID,
			StorageKey: storageKey,
			Name:       fileName,
			Size:       putRes.Size,
			MimeType:   mt,
			SHA256:     putRes.SHA256,
			CreatedAt:  time.Now().Unix(),
		}
		if err := s.repo.CreateFile(ctx, rec); err != nil {
			// Si un fichier du même nom existe déjà, on restaure sous un nom suffixé pour ne rien écraser
			ext := path.Ext(fileName)
			stem := strings.TrimSuffix(fileName, ext)
			rec.Name = fmt.Sprintf("%s (restauré %s)%s", stem, time.Now().Format("15h04m05"), ext)
			if err2 := s.repo.CreateFile(ctx, rec); err2 != nil {
				_ = s.store.Delete(context.Background(), storageKey)
				errs = append(errs, fmt.Sprintf("%s : %v", relPath, err2))
				continue
			}
		}
		restored++
	}

	if restored > 0 {
		s.notifySyncChange(u.ID, rootFolderID)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"restored": restored,
		"errors":   errs,
	})
}
