package antivirus

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var freshclamMu sync.Mutex

// LocalAvailable vérifie si clamscan est présent dans le conteneur et retourne sa version.
func LocalAvailable() (bool, string) {
	path, err := exec.LookPath("clamscan")
	if err != nil || path == "" {
		return false, ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").CombinedOutput()
	if err != nil {
		return true, "ClamAV local"
	}
	return true, strings.TrimSpace(string(out))
}

// HasSignatures vérifie si une base de signatures (.cvd ou .cld) est présente dans dbDir.
func HasSignatures(dbDir string) bool {
	entries, err := os.ReadDir(dbDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if strings.HasSuffix(name, ".cvd") || strings.HasSuffix(name, ".cld") {
			return true
		}
	}
	return false
}

// SignaturesLastUpdated retourne le timestamp Unix de la dernière mise à jour des signatures.
func SignaturesLastUpdated(dbDir string) int64 {
	entries, err := os.ReadDir(dbDir)
	if err != nil {
		return 0
	}
	var latest int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if strings.HasSuffix(name, ".cvd") || strings.HasSuffix(name, ".cld") {
			if info, err := e.Info(); err == nil {
				if ts := info.ModTime().Unix(); ts > latest {
					latest = ts
				}
			}
		}
	}
	return latest
}

// UpdateSignatures télécharge ou met à jour la base ClamAV dans dbDir via freshclam
// (compatible conteneur read_only + non-root car tout est écrit dans dbDir).
func UpdateSignatures(ctx context.Context, dbDir string) error {
	freshclamMu.Lock()
	defer freshclamMu.Unlock()

	bin, err := exec.LookPath("freshclam")
	if err != nil {
		return errors.New("freshclam introuvable dans le conteneur")
	}
	if err := os.MkdirAll(dbDir, 0o700); err != nil {
		return fmt.Errorf("création dossier ClamAV impossible : %w", err)
	}

	confPath := filepath.Join(dbDir, "freshclam.conf")
	confContent := fmt.Sprintf("DatabaseDirectory %s\nDatabaseMirror database.clamav.net\nForeground yes\n", dbDir)
	if err := os.WriteFile(confPath, []byte(confContent), 0o600); err != nil {
		return fmt.Errorf("écriture freshclam.conf impossible : %w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, "--config-file="+confPath, "--datadir="+dbDir, "--no-warnings")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		return fmt.Errorf("mise à jour signatures ClamAV échouée : %s", msg)
	}
	return nil
}

// ScanReaderLocal analyse le flux r avec clamscan intégré (0 RAM entre les scans).
func ScanReaderLocal(ctx context.Context, dbDir string, r io.Reader) (Result, error) {
	bin, err := exec.LookPath("clamscan")
	if err != nil {
		return Result{}, errors.New("clamscan introuvable dans le conteneur")
	}
	if !HasSignatures(dbDir) {
		if err := UpdateSignatures(ctx, dbDir); err != nil {
			return Result{}, err
		}
	}

	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, "--no-summary", "--database="+dbDir, "-")
	cmd.Stdin = r
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	raw := strings.TrimSpace(stdout.String())
	if err == nil {
		return Result{Infected: false, Raw: raw}, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		sig := parseClamscanSignature(raw)
		return Result{Infected: true, Signature: sig, Raw: raw}, nil
	}
	errMsg := strings.TrimSpace(stderr.String())
	if errMsg == "" {
		errMsg = raw
	}
	return Result{Raw: raw}, fmt.Errorf("erreur clamscan : %s", errMsg)
}

// ScanFilesBatchLocal analyse une liste de fichiers en une seule exécution de clamscan
// (la base virale n'est chargée qu'une seule fois en mémoire puis libérée).
// Retourne une map[filePath]signature pour les fichiers infectés.
func ScanFilesBatchLocal(ctx context.Context, dbDir string, filePaths []string) (map[string]string, error) {
	infected := make(map[string]string)
	if len(filePaths) == 0 {
		return infected, nil
	}
	bin, err := exec.LookPath("clamscan")
	if err != nil {
		return nil, errors.New("clamscan introuvable dans le conteneur")
	}
	if !HasSignatures(dbDir) {
		if err := UpdateSignatures(ctx, dbDir); err != nil {
			return nil, err
		}
	}

	listFile := filepath.Join(dbDir, fmt.Sprintf("scan-list-%d.txt", time.Now().UnixNano()))
	if err := os.WriteFile(listFile, []byte(strings.Join(filePaths, "\n")+"\n"), 0o600); err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(listFile) }()

	runCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, "--no-summary", "--infected", "--database="+dbDir, "--file-list="+listFile)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			errMsg := strings.TrimSpace(stderr.String())
			if errMsg == "" {
				errMsg = strings.TrimSpace(stdout.String())
			}
			return nil, fmt.Errorf("erreur scan batch clamscan : %s", errMsg)
		}
	}

	return parseClamscanBatchOutput(stdout.String()), nil
}

func parseClamscanBatchOutput(raw string) map[string]string {
	infected := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasSuffix(line, "FOUND") {
			continue
		}
		idx := strings.LastIndex(line, ": ")
		if idx <= 0 {
			continue
		}
		p := strings.TrimSpace(line[:idx])
		sig := strings.TrimSpace(strings.TrimSuffix(line[idx+2:], "FOUND"))
		if sig == "" {
			sig = "Malware détecté"
		}
		infected[p] = sig
	}
	return infected
}

func parseClamscanSignature(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, "FOUND") {
			if idx := strings.LastIndex(line, ": "); idx >= 0 {
				sig := strings.TrimSpace(strings.TrimSuffix(line[idx+2:], "FOUND"))
				if sig != "" {
					return sig
				}
			}
		}
	}
	return "Malware détecté"
}
