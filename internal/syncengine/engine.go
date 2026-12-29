package syncengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"cloud/internal/db"
	"cloud/internal/storage"
)

const (
	maxDetailsEntries   = 300
	minDeleteGuardCount = 10
)

// ErrDeleteGuardTriggered indique que le garde-fou anti-suppression massive a bloqué le lancement
// avant qu'aucun fichier ne soit supprimé.
var ErrDeleteGuardTriggered = errors.New("garde-fou anti-suppression déclenché")

// ActionDetail décrit une opération individuelle planifiée ou exécutée sur un fichier.
type ActionDetail struct {
	Action string `json:"action"` // "upload" | "download" | "delete_local" | "delete_remote" | "conflict_keep_both" | "error"
	Path   string `json:"path"`
	Size   int64  `json:"size,omitempty"`
	Error  string `json:"error,omitempty"`
}

type RunSummary struct {
	Uploaded         int            `json:"uploaded"`
	Downloaded       int            `json:"downloaded"`
	Deleted          int            `json:"deleted"`
	Conflicts        int            `json:"conflicts"`
	Skipped          int            `json:"skipped"`
	Failed           int            `json:"failed"`
	BytesTransferred int64          `json:"bytesTransferred"`
	Details          []ActionDetail `json:"-"`
}

// DryRunResult décrit le plan complet calculé sans modifier aucun fichier.
type DryRunResult struct {
	Items             []ActionDetail `json:"items"`
	TotalItems        int            `json:"totalItems"`
	Truncated         bool           `json:"truncated"`
	Uploaded          int            `json:"uploaded"`
	Downloaded        int            `json:"downloaded"`
	DeletedLocal      int            `json:"deletedLocal"`
	DeletedRemote     int            `json:"deletedRemote"`
	Conflicts         int            `json:"conflicts"`
	Skipped           int            `json:"skipped"`
	BytesToTransfer   int64          `json:"bytesToTransfer"`
	DeleteGuardAlert  bool           `json:"deleteGuardAlert"`
	DeleteGuardReason string         `json:"deleteGuardReason,omitempty"`
}

// RunOptions configure l'exécution d'une synchronisation.
type RunOptions struct {
	MaxFileBytes     int64
	QuotaBytes       *int64
	ForceDeleteGuard bool
	OnProgress       func(ProgressSnapshot)
	ScanBlob         func(ctx context.Context, fileName, storageKey string) (signature string, blocked bool)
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
	Failed      int    `json:"failed"`
	StartedAt   int64  `json:"startedAt"`
}

// rateLimiter applique un plafond global de bande passante (octets/sec) partagé entre tous les workers.
type rateLimiter struct {
	mu           sync.Mutex
	bytesPerSec  float64
	tokens       float64
	maxBurst     float64
	lastRefillAt time.Time
}

func newRateLimiter(kbps int) *rateLimiter {
	if kbps <= 0 {
		return nil
	}
	bps := float64(kbps) * 1024
	burst := bps * 0.5
	if burst < 32*1024 {
		burst = 32 * 1024
	}
	return &rateLimiter{
		bytesPerSec:  bps,
		tokens:       burst,
		maxBurst:     burst,
		lastRefillAt: time.Now(),
	}
}

func (rl *rateLimiter) wait(ctx context.Context, n int) error {
	if rl == nil || n <= 0 {
		return nil
	}
	remaining := float64(n)
	for remaining > 0 {
		rl.mu.Lock()
		now := time.Now()
		elapsed := now.Sub(rl.lastRefillAt).Seconds()
		if elapsed > 0 {
			rl.tokens += elapsed * rl.bytesPerSec
			if rl.tokens > rl.maxBurst {
				rl.tokens = rl.maxBurst
			}
			rl.lastRefillAt = now
		}
		if rl.tokens >= remaining {
			rl.tokens -= remaining
			rl.mu.Unlock()
			return nil
		}
		if rl.tokens > 0 {
			remaining -= rl.tokens
			rl.tokens = 0
		}
		waitSec := remaining / rl.bytesPerSec
		if waitSec > 0.25 {
			waitSec = 0.25
		}
		if waitSec < 0.01 {
			waitSec = 0.01
		}
		rl.mu.Unlock()

		timer := time.NewTimer(time.Duration(waitSec * float64(time.Second)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}

type trackedReader struct {
	ctx     context.Context
	r       io.Reader
	limiter *rateLimiter
	onRead  func(n int64)
}

func (tr *trackedReader) Read(p []byte) (int, error) {
	if tr.ctx.Err() != nil {
		return 0, tr.ctx.Err()
	}
	if tr.limiter != nil && len(p) > 32*1024 {
		p = p[:32*1024]
	}
	n, err := tr.r.Read(p)
	if n > 0 {
		if tr.limiter != nil {
			if werr := tr.limiter.wait(tr.ctx, n); werr != nil {
				return n, werr
			}
		}
		if tr.onRead != nil {
			tr.onRead(int64(n))
		}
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

type plannedOpKind string

const (
	opUpload           plannedOpKind = "upload"
	opDownload         plannedOpKind = "download"
	opDeleteLocal      plannedOpKind = "delete_local"
	opDeleteRemote     plannedOpKind = "delete_remote"
	opConflictKeepBoth plannedOpKind = "conflict_keep_both"
	opCleanupState     plannedOpKind = "cleanup_state"
)

type plannedOp struct {
	Kind       plannedOpKind
	RelPath    string
	Local      *localItem
	Remote     *remoteItem
	Bytes      int64
	IsConflict bool
}

type syncPlan struct {
	Ops               []plannedOp
	Skipped           int
	FilesTotal        int
	BytesTotal        int64
	Uploaded          int
	Downloaded        int
	DeletedLocal      int
	DeletedRemote     int
	Conflicts         int
	DeleteGuardAlert  bool
	DeleteGuardReason string
}

func expectedUploadSize(encryptMode string, plain int64) int64 {
	if encryptMode == "content" || encryptMode == "full" {
		return EncryptedSize(plain)
	}
	return plain
}

func isRemoteChanged(ri remoteItem, st db.SyncStateEntry, hasState bool) bool {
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

func buildPlan(ctx context.Context, repo db.Repository, job db.SyncJob, target RemoteTarget, encKey []byte) (*syncPlan, error) {
	excludePatterns := parseExcludePatterns(job.ExcludePatterns)

	// 1. Scan local récursif sous job.LocalFolderID
	localMap, err := scanLocalTree(ctx, repo, job.UserID, job.LocalFolderID)
	if err != nil {
		return nil, fmt.Errorf("scan dossier local : %w", err)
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
		return nil, fmt.Errorf("scan cible distante : %w", err)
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

	// 3. État précédent
	prevList, err := repo.ListSyncState(ctx, job.ID)
	if err != nil {
		return nil, fmt.Errorf("lecture état sync : %w", err)
	}
	stateMap := make(map[string]db.SyncStateEntry, len(prevList))
	for _, st := range prevList {
		stateMap[st.RelPath] = st
	}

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

	plan := &syncPlan{}

	for _, relPath := range allKeys {
		li, hasLocal := localMap[relPath]
		ri, hasRemote := remoteMap[relPath]
		st, hasState := stateMap[relPath]
		localChanged := hasLocal && (!hasState || li.File.SHA256 != st.LocalSHA256 || li.File.Size != st.LocalSize)
		remoteChanged := hasRemote && isRemoteChanged(ri, st, hasState)

		var liPtr *localItem
		if hasLocal {
			cp := li
			liPtr = &cp
		}
		var riPtr *remoteItem
		if hasRemote {
			cp := ri
			riPtr = &cp
		}

		switch job.Direction {
		case "push":
			if hasLocal {
				exp := expectedUploadSize(job.EncryptMode, li.File.Size)
				if !hasRemote || localChanged || ri.Entry.Size != exp {
					plan.Ops = append(plan.Ops, plannedOp{
						Kind:    opUpload,
						RelPath: relPath,
						Local:   liPtr,
						Bytes:   exp,
					})
					plan.FilesTotal++
					plan.BytesTotal += exp
					plan.Uploaded++
				} else {
					plan.Skipped++
				}
			} else if hasRemote && job.DeleteMirror {
				plan.Ops = append(plan.Ops, plannedOp{
					Kind:    opDeleteRemote,
					RelPath: relPath,
					Remote:  riPtr,
				})
				plan.FilesTotal++
				plan.DeletedRemote++
			} else if !hasLocal && !hasRemote && hasState {
				plan.Ops = append(plan.Ops, plannedOp{Kind: opCleanupState, RelPath: relPath})
			}

		case "pull":
			if hasRemote {
				if !hasLocal || remoteChanged {
					plan.Ops = append(plan.Ops, plannedOp{
						Kind:    opDownload,
						RelPath: relPath,
						Local:   liPtr,
						Remote:  riPtr,
						Bytes:   ri.Entry.Size,
					})
					plan.FilesTotal++
					plan.BytesTotal += ri.Entry.Size
					plan.Downloaded++
				} else {
					plan.Skipped++
				}
			} else if hasLocal && job.DeleteMirror {
				plan.Ops = append(plan.Ops, plannedOp{
					Kind:    opDeleteLocal,
					RelPath: relPath,
					Local:   liPtr,
				})
				plan.FilesTotal++
				plan.DeletedLocal++
			} else if !hasLocal && !hasRemote && hasState {
				plan.Ops = append(plan.Ops, plannedOp{Kind: opCleanupState, RelPath: relPath})
			}

		case "bi":
			switch {
			case hasLocal && hasRemote:
				if !localChanged && !remoteChanged {
					plan.Skipped++
				} else if localChanged && !remoteChanged {
					exp := expectedUploadSize(job.EncryptMode, li.File.Size)
					plan.Ops = append(plan.Ops, plannedOp{
						Kind:    opUpload,
						RelPath: relPath,
						Local:   liPtr,
						Bytes:   exp,
					})
					plan.FilesTotal++
					plan.BytesTotal += exp
					plan.Uploaded++
				} else if !localChanged && remoteChanged {
					plan.Ops = append(plan.Ops, plannedOp{
						Kind:    opDownload,
						RelPath: relPath,
						Local:   liPtr,
						Remote:  riPtr,
						Bytes:   ri.Entry.Size,
					})
					plan.FilesTotal++
					plan.BytesTotal += ri.Entry.Size
					plan.Downloaded++
				} else {
					plan.Conflicts++
					switch job.ConflictPolicy {
					case "local":
						exp := expectedUploadSize(job.EncryptMode, li.File.Size)
						plan.Ops = append(plan.Ops, plannedOp{
							Kind:       opUpload,
							RelPath:    relPath,
							Local:      liPtr,
							Bytes:      exp,
							IsConflict: true,
						})
						plan.FilesTotal++
						plan.BytesTotal += exp
						plan.Uploaded++
					case "remote":
						plan.Ops = append(plan.Ops, plannedOp{
							Kind:       opDownload,
							RelPath:    relPath,
							Local:      liPtr,
							Remote:     riPtr,
							Bytes:      ri.Entry.Size,
							IsConflict: true,
						})
						plan.FilesTotal++
						plan.BytesTotal += ri.Entry.Size
						plan.Downloaded++
					case "newest":
						if ri.Entry.ModTime > li.File.CreatedAt {
							plan.Ops = append(plan.Ops, plannedOp{
								Kind:       opDownload,
								RelPath:    relPath,
								Local:      liPtr,
								Remote:     riPtr,
								Bytes:      ri.Entry.Size,
								IsConflict: true,
							})
							plan.FilesTotal++
							plan.BytesTotal += ri.Entry.Size
							plan.Downloaded++
						} else {
							exp := expectedUploadSize(job.EncryptMode, li.File.Size)
							plan.Ops = append(plan.Ops, plannedOp{
								Kind:       opUpload,
								RelPath:    relPath,
								Local:      liPtr,
								Bytes:      exp,
								IsConflict: true,
							})
							plan.FilesTotal++
							plan.BytesTotal += exp
							plan.Uploaded++
						}
					default: // "keep_both"
						exp := expectedUploadSize(job.EncryptMode, li.File.Size)
						plan.Ops = append(plan.Ops, plannedOp{
							Kind:       opConflictKeepBoth,
							RelPath:    relPath,
							Local:      liPtr,
							Remote:     riPtr,
							Bytes:      ri.Entry.Size + exp,
							IsConflict: true,
						})
						plan.FilesTotal += 2
						plan.BytesTotal += ri.Entry.Size + exp
						plan.Uploaded++
						plan.Downloaded++
					}
				}
			case hasLocal && !hasRemote:
				if hasState {
					if job.DeleteMirror {
						plan.Ops = append(plan.Ops, plannedOp{
							Kind:    opDeleteLocal,
							RelPath: relPath,
							Local:   liPtr,
						})
						plan.FilesTotal++
						plan.DeletedLocal++
					} else {
						// Suppression non propagée en mode bidirectionnel sans miroir : on conserve le fichier local
						plan.Skipped++
					}
				} else {
					exp := expectedUploadSize(job.EncryptMode, li.File.Size)
					plan.Ops = append(plan.Ops, plannedOp{
						Kind:    opUpload,
						RelPath: relPath,
						Local:   liPtr,
						Bytes:   exp,
					})
					plan.FilesTotal++
					plan.BytesTotal += exp
					plan.Uploaded++
				}
			case !hasLocal && hasRemote:
				if hasState {
					if job.DeleteMirror {
						plan.Ops = append(plan.Ops, plannedOp{
							Kind:    opDeleteRemote,
							RelPath: relPath,
							Remote:  riPtr,
						})
						plan.FilesTotal++
						plan.DeletedRemote++
					} else {
						// Suppression non propagée en mode bidirectionnel sans miroir : on conserve le fichier distant
						plan.Skipped++
					}
				} else {
					plan.Ops = append(plan.Ops, plannedOp{
						Kind:    opDownload,
						RelPath: relPath,
						Remote:  riPtr,
						Bytes:   ri.Entry.Size,
					})
					plan.FilesTotal++
					plan.BytesTotal += ri.Entry.Size
					plan.Downloaded++
				}
			default:
				if hasState {
					plan.Ops = append(plan.Ops, plannedOp{Kind: opCleanupState, RelPath: relPath})
				}
			}
		}
	}

	// Évaluation du garde-fou anti-suppression massive AVANT toute exécution
	totalDeletes := plan.DeletedLocal + plan.DeletedRemote
	if job.MaxDeletePct > 0 && totalDeletes >= minDeleteGuardCount {
		baseline := max(len(stateMap), max(len(localMap), len(remoteMap)))
		if baseline > 0 && totalDeletes*100 > baseline*job.MaxDeletePct {
			pct := (totalDeletes * 100) / baseline
			plan.DeleteGuardAlert = true
			plan.DeleteGuardReason = fmt.Sprintf(
				"Garde-fou déclenché avant toute suppression : %d suppressions prévues sur %d fichiers (%d %% > seuil de %d %%). Vérifiez votre montage ou utilisez la simulation / le lancement forcé.",
				totalDeletes, baseline, pct, job.MaxDeletePct,
			)
		}
	}

	return plan, nil
}

// DryRun calcule le plan complet d'une synchronisation sans modifier aucun fichier.
func DryRun(ctx context.Context, repo db.Repository, job db.SyncJob, target RemoteTarget, encKey []byte) (DryRunResult, error) {
	if job.EncryptMode != "" && job.EncryptMode != "none" && len(encKey) != 32 {
		return DryRunResult{}, fmt.Errorf("clé de chiffrement manquante pour le mode %s", job.EncryptMode)
	}
	plan, err := buildPlan(ctx, repo, job, target, encKey)
	if err != nil {
		return DryRunResult{}, err
	}
	res := DryRunResult{
		Items:             make([]ActionDetail, 0, min(len(plan.Ops), maxDetailsEntries)),
		Uploaded:          plan.Uploaded,
		Downloaded:        plan.Downloaded,
		DeletedLocal:      plan.DeletedLocal,
		DeletedRemote:     plan.DeletedRemote,
		Conflicts:         plan.Conflicts,
		Skipped:           plan.Skipped,
		BytesToTransfer:   plan.BytesTotal,
		DeleteGuardAlert:  plan.DeleteGuardAlert,
		DeleteGuardReason: plan.DeleteGuardReason,
	}
	for _, op := range plan.Ops {
		if op.Kind == opCleanupState {
			continue
		}
		res.TotalItems++
		if len(res.Items) < maxDetailsEntries {
			res.Items = append(res.Items, ActionDetail{
				Action: string(op.Kind),
				Path:   op.RelPath,
				Size:   op.Bytes,
			})
		} else {
			res.Truncated = true
		}
	}
	return res, nil
}

// Run exécute une tâche de synchronisation (push, pull ou bi) avec chiffrement optionnel.
func Run(ctx context.Context, repo db.Repository, store storage.StorageBackend, job db.SyncJob, target RemoteTarget, encKey []byte, maxFileBytes int64) (RunSummary, error) {
	return RunWithOptions(ctx, repo, store, job, target, encKey, RunOptions{MaxFileBytes: maxFileBytes})
}

// RunWithProgress exécute une tâche de synchronisation et notifie l'avancement via onProgress.
func RunWithProgress(ctx context.Context, repo db.Repository, store storage.StorageBackend, job db.SyncJob, target RemoteTarget, encKey []byte, maxFileBytes int64, onProgress func(ProgressSnapshot)) (RunSummary, error) {
	return RunWithOptions(ctx, repo, store, job, target, encKey, RunOptions{
		MaxFileBytes: maxFileBytes,
		OnProgress:   onProgress,
	})
}

func isRetryableError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return true
}

func withRetry(ctx context.Context, attempts int, fn func() error) error {
	var lastErr error
	for i := 0; i < attempts; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		lastErr = fn()
		if lastErr == nil || !isRetryableError(lastErr) {
			return lastErr
		}
		if i+1 < attempts {
			delay := time.Duration(400*(i+1)*(i+1)) * time.Millisecond
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return lastErr
}

// RunWithOptions exécute une tâche de synchronisation avec parallélisme, retries, throttling et garde-fou.
func RunWithOptions(ctx context.Context, repo db.Repository, store storage.StorageBackend, job db.SyncJob, target RemoteTarget, encKey []byte, opts RunOptions) (RunSummary, error) {
	var summary RunSummary

	if job.EncryptMode != "" && job.EncryptMode != "none" && len(encKey) != 32 {
		return summary, fmt.Errorf("clé de chiffrement manquante pour le mode %s", job.EncryptMode)
	}
	maxFileBytes := opts.MaxFileBytes
	if maxFileBytes <= 0 {
		maxFileBytes = 5 << 30 // 5 Go par défaut
	}

	startedAt := time.Now()
	var (
		progMu      sync.Mutex
		filesTotal  int
		filesDone   int
		bytesTotal  int64
		bytesDone   int64
		lastEmit    time.Time
		lastSpeedAt = startedAt
		lastSpeedB  int64
		smoothSpeed float64
		currentAct  string
		currentFile string
	)

	emitLocked := func(phase string, force bool) {
		if opts.OnProgress == nil {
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
		opts.OnProgress(ProgressSnapshot{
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
			Failed:      summary.Failed,
			StartedAt:   startedAt.Unix(),
		})
	}

	progMu.Lock()
	emitLocked("scanning", true)
	progMu.Unlock()

	plan, err := buildPlan(ctx, repo, job, target, encKey)
	if err != nil {
		return summary, err
	}

	// Garde-fou anti-suppression massive : bloque AVANT la moindre suppression
	if plan.DeleteGuardAlert && !opts.ForceDeleteGuard {
		return summary, fmt.Errorf("%w : %s", ErrDeleteGuardTriggered, plan.DeleteGuardReason)
	}

	summary.Skipped = plan.Skipped
	progMu.Lock()
	filesTotal = plan.FilesTotal
	bytesTotal = plan.BytesTotal
	emitLocked("syncing", true)
	progMu.Unlock()

	limiter := newRateLimiter(job.BandwidthLimitKbps)

	recordDetailLocked := func(d ActionDetail) {
		if len(summary.Details) < maxDetailsEntries {
			summary.Details = append(summary.Details, d)
		}
	}

	uploadFile := func(wctx context.Context, relPath string, li localItem) error {
		remoteRel, err := EncodeRemotePath(job.EncryptMode, encKey, relPath)
		if err != nil {
			return err
		}
		uploadSize := expectedUploadSize(job.EncryptMode, li.File.Size)

		progMu.Lock()
		currentAct = "upload"
		currentFile = relPath
		emitLocked("syncing", true)
		progMu.Unlock()

		var attemptBytes int64
		err = withRetry(wctx, 3, func() error {
			if attemptBytes > 0 {
				progMu.Lock()
				bytesDone -= attemptBytes
				if bytesDone < 0 {
					bytesDone = 0
				}
				progMu.Unlock()
				attemptBytes = 0
			}
			rc, _, err := store.Get(wctx, li.File.StorageKey)
			if err != nil {
				return fmt.Errorf("ouverture local %s : %w", relPath, err)
			}
			defer rc.Close()

			var reader io.Reader = rc
			if job.EncryptMode == "content" || job.EncryptMode == "full" {
				er, err := NewEncryptReader(rc, encKey)
				if err != nil {
					return err
				}
				reader = er
			}
			tr := &trackedReader{
				ctx:     wctx,
				r:       reader,
				limiter: limiter,
				onRead: func(n int64) {
					attemptBytes += n
					progMu.Lock()
					bytesDone += n
					emitLocked("syncing", false)
					progMu.Unlock()
				},
			}
			if err := target.Put(wctx, job.TargetPath, remoteRel, tr, uploadSize); err != nil {
				return fmt.Errorf("envoi %s : %w", relPath, err)
			}
			return nil
		})
		if err != nil {
			return err
		}

		now := time.Now().Unix()
		if err := repo.UpsertSyncState(wctx, db.SyncStateEntry{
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
		}); err != nil {
			return err
		}

		progMu.Lock()
		if delta := uploadSize - attemptBytes; delta > 0 {
			bytesDone += delta
		}
		filesDone++
		summary.Uploaded++
		summary.BytesTransferred += uploadSize
		recordDetailLocked(ActionDetail{Action: "upload", Path: relPath, Size: uploadSize})
		emitLocked("syncing", true)
		progMu.Unlock()
		return nil
	}

	downloadFile := func(wctx context.Context, relPath string, ri remoteItem, existingLocal *localItem, targetRelOverride string) error {
		destRel := relPath
		if targetRelOverride != "" {
			destRel = targetRelOverride
		}

		progMu.Lock()
		currentAct = "download"
		currentFile = destRel
		emitLocked("syncing", true)
		progMu.Unlock()

		fileLimit := maxFileBytes
		if opts.QuotaBytes != nil {
			used, qErr := repo.UserUsedBytes(wctx, job.UserID)
			if qErr != nil {
				return fmt.Errorf("vérification quota %s : %w", destRel, qErr)
			}
			var existingSize int64
			if existingLocal != nil && targetRelOverride == "" {
				existingSize = existingLocal.File.Size
			}
			remaining := *opts.QuotaBytes - (used - existingSize)
			if remaining <= 0 {
				return fmt.Errorf("quota de stockage dépassé pour %s", destRel)
			}
			if remaining < fileLimit {
				fileLimit = remaining
			}
		}

		var (
			storageKey   string
			putRes       storage.PutResult
			attemptBytes int64
		)
		err := withRetry(wctx, 3, func() error {
			if attemptBytes > 0 {
				progMu.Lock()
				bytesDone -= attemptBytes
				if bytesDone < 0 {
					bytesDone = 0
				}
				progMu.Unlock()
				attemptBytes = 0
			}
			rc, err := target.Get(wctx, job.TargetPath, ri.RemoteRelPath)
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
			tr := &trackedReader{
				ctx:     wctx,
				r:       reader,
				limiter: limiter,
				onRead: func(n int64) {
					attemptBytes += n
					progMu.Lock()
					bytesDone += n
					emitLocked("syncing", false)
					progMu.Unlock()
				},
			}
			storageKey = uuid.NewString()
			res, err := store.Put(wctx, storageKey, tr, fileLimit)
			if err != nil {
				_ = store.Delete(context.Background(), storageKey)
				return fmt.Errorf("écriture locale %s : %w", destRel, err)
			}
			putRes = res
			return nil
		})
		if err != nil {
			return err
		}

		if opts.ScanBlob != nil {
			if sig, blocked := opts.ScanBlob(wctx, path.Base(destRel), storageKey); blocked {
				_ = store.Delete(context.Background(), storageKey)
				return fmt.Errorf("fichier bloqué par l'antivirus (%s) : %s", sig, destRel)
			}
		}

		parentID := job.LocalFolderID
		dirPart := path.Dir(destRel)
		fileName := path.Base(destRel)
		if dirPart != "." && dirPart != "" && dirPart != "/" {
			segs := strings.Split(dirPart, "/")
			folder, err := repo.EnsureFolderPath(wctx, job.UserID, job.LocalFolderID, segs)
			if err != nil {
				_ = store.Delete(context.Background(), storageKey)
				return fmt.Errorf("création dossier local %s : %w", dirPart, err)
			}
			fid := folder.ID
			parentID = &fid
		}

		var savedRec db.FileRecord
		if existingLocal != nil && targetRelOverride == "" {
			oldKey, updated, err := repo.UpdateFileContent(wctx, job.UserID, existingLocal.File.ID, storageKey, putRes.Size, putRes.SHA256)
			if err != nil {
				_ = store.Delete(context.Background(), storageKey)
				return fmt.Errorf("mise à jour fichier local %s : %w", destRel, err)
			}
			if oldKey != "" && oldKey != storageKey {
				_ = store.Delete(context.Background(), oldKey)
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
			if err := repo.CreateFile(wctx, rec); err != nil {
				_ = store.Delete(context.Background(), storageKey)
				return fmt.Errorf("création fichier local %s : %w", destRel, err)
			}
			savedRec = rec
		}

		if targetRelOverride == "" {
			if err := repo.UpsertSyncState(wctx, db.SyncStateEntry{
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
			}); err != nil {
				return err
			}
		}

		progMu.Lock()
		if delta := putRes.Size - attemptBytes; delta > 0 {
			bytesDone += delta
		}
		filesDone++
		summary.Downloaded++
		summary.BytesTransferred += putRes.Size
		act := "download"
		if targetRelOverride != "" {
			act = "conflict_keep_both"
		}
		recordDetailLocked(ActionDetail{Action: act, Path: destRel, Size: putRes.Size})
		emitLocked("syncing", true)
		progMu.Unlock()
		return nil
	}

	execOp := func(wctx context.Context, op plannedOp) error {
		if op.IsConflict {
			progMu.Lock()
			summary.Conflicts++
			progMu.Unlock()
		}
		switch op.Kind {
		case opCleanupState:
			_ = repo.DeleteSyncState(wctx, job.ID, op.RelPath)
			return nil
		case opUpload:
			return uploadFile(wctx, op.RelPath, *op.Local)
		case opDownload:
			return downloadFile(wctx, op.RelPath, *op.Remote, op.Local, "")
		case opConflictKeepBoth:
			conflictRel := makeConflictPath(op.RelPath)
			if err := downloadFile(wctx, op.RelPath, *op.Remote, nil, conflictRel); err != nil {
				return err
			}
			return uploadFile(wctx, op.RelPath, *op.Local)
		case opDeleteRemote:
			progMu.Lock()
			currentAct = "delete"
			currentFile = op.RelPath
			emitLocked("syncing", true)
			progMu.Unlock()
			if err := withRetry(wctx, 3, func() error {
				return target.Delete(wctx, job.TargetPath, op.Remote.RemoteRelPath)
			}); err != nil {
				return fmt.Errorf("suppression distante %s : %w", op.RelPath, err)
			}
			_ = repo.DeleteSyncState(wctx, job.ID, op.RelPath)
			progMu.Lock()
			filesDone++
			summary.Deleted++
			recordDetailLocked(ActionDetail{Action: "delete_remote", Path: op.RelPath})
			emitLocked("syncing", true)
			progMu.Unlock()
			return nil
		case opDeleteLocal:
			progMu.Lock()
			currentAct = "delete"
			currentFile = op.RelPath
			emitLocked("syncing", true)
			progMu.Unlock()
			if err := repo.TrashFile(wctx, job.UserID, op.Local.File.ID); err != nil {
				return fmt.Errorf("mise en corbeille %s : %w", op.RelPath, err)
			}
			_ = repo.DeleteSyncState(wctx, job.ID, op.RelPath)
			progMu.Lock()
			filesDone++
			summary.Deleted++
			recordDetailLocked(ActionDetail{Action: "delete_local", Path: op.RelPath})
			emitLocked("syncing", true)
			progMu.Unlock()
			return nil
		default:
			return nil
		}
	}

	workers := job.Concurrency
	if workers < 1 {
		workers = 1
	} else if workers > 4 {
		workers = 4
	}
	if len(plan.Ops) < workers {
		workers = max(1, len(plan.Ops))
	}

	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	jobsCh := make(chan plannedOp)
	var (
		wg       sync.WaitGroup
		fatalErr error
		fatalMu  sync.Mutex
	)

	setFatal := func(err error) {
		fatalMu.Lock()
		if fatalErr == nil {
			fatalErr = err
		}
		fatalMu.Unlock()
		cancelRun()
	}

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for op := range jobsCh {
				if runCtx.Err() != nil {
					return
				}
				if err := execOp(runCtx, op); err != nil {
					if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
						setFatal(err)
						return
					}
					if job.ContinueOnError {
						progMu.Lock()
						summary.Failed++
						filesDone++
						recordDetailLocked(ActionDetail{
							Action: "error",
							Path:   op.RelPath,
							Error:  err.Error(),
						})
						emitLocked("syncing", true)
						progMu.Unlock()
					} else {
						setFatal(err)
						return
					}
				}
			}
		}()
	}

FeedLoop:
	for _, op := range plan.Ops {
		select {
		case <-runCtx.Done():
			break FeedLoop
		case jobsCh <- op:
		}
	}
	close(jobsCh)
	wg.Wait()

	if fatalErr != nil {
		return summary, fatalErr
	}
	if ctx.Err() != nil {
		return summary, ctx.Err()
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

func (s RunSummary) DetailsJSON() string {
	if len(s.Details) == 0 {
		return ""
	}
	b, _ := json.Marshal(s.Details)
	return string(b)
}
