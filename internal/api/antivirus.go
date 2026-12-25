package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"cloud/internal/antivirus"
	"cloud/internal/db"
)

type AntivirusConfig struct {
	Enabled             bool   `json:"enabled"`
	Mode                string `json:"mode"` // "local" (intégré 1-clic) ou "clamd" (démon TCP externe)
	Host                string `json:"host"`
	ScanOnUpload        bool   `json:"scanOnUpload"`
	Schedule            string `json:"schedule"` // "off", "daily", "weekly"
	ScheduleHour        int    `json:"scheduleHour"`
	NotifyOnThreat      bool   `json:"notifyOnThreat"`
	NotifyOnScanSummary bool   `json:"notifyOnScanSummary"`
}

type AntivirusFinding struct {
	FileID    string `json:"fileId"`
	FileName  string `json:"fileName"`
	Signature string `json:"signature"`
	FoundAt   int64  `json:"foundAt"`
}

type AntivirusScanReport struct {
	LastScanAt int64              `json:"lastScanAt"`
	Scanned    int                `json:"scanned"`
	Infected   int                `json:"infected"`
	Error      string             `json:"error,omitempty"`
	Findings   []AntivirusFinding `json:"findings"`
}

type NotifyConfig struct {
	Enabled        bool   `json:"enabled"`
	Channel        string `json:"channel"` // "webhook", "gotify", "ntfy", "discord"
	URL            string `json:"url"`
	TokenEnc       string `json:"tokenEnc,omitempty"`
	AlertAntivirus bool   `json:"alertAntivirus"`
	AlertSyncError bool   `json:"alertSyncError"`
}

var (
	avScanRunning atomic.Bool
	avDBUpdating  atomic.Bool
)

func (s *Server) clamavDBDir() string {
	if s.cfg.DataDir != "" {
		return filepath.Join(s.cfg.DataDir, "clamav")
	}
	return filepath.Join(os.TempDir(), "flexycloud-clamav")
}

func defaultAntivirusConfig() AntivirusConfig {
	return AntivirusConfig{
		Enabled:             false,
		Mode:                "local",
		Host:                "clamav:3310",
		ScanOnUpload:        true,
		Schedule:            "off",
		ScheduleHour:        3,
		NotifyOnThreat:      true,
		NotifyOnScanSummary: false,
	}
}

func (s *Server) loadAntivirusConfig(ctx context.Context) AntivirusConfig {
	cfg := defaultAntivirusConfig()
	settings, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return cfg
	}
	if raw, ok := settings["antivirus_config"]; ok && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if cfg.Mode != "local" && cfg.Mode != "clamd" {
		cfg.Mode = "local"
	}
	if strings.TrimSpace(cfg.Host) == "" {
		cfg.Host = "clamav:3310"
	}
	switch cfg.Schedule {
	case "off", "daily", "weekly":
	default:
		cfg.Schedule = "off"
	}
	if cfg.ScheduleHour < 0 || cfg.ScheduleHour > 23 {
		cfg.ScheduleHour = 3
	}
	return cfg
}

func (s *Server) loadAntivirusReport(ctx context.Context) AntivirusScanReport {
	rep := AntivirusScanReport{Findings: []AntivirusFinding{}}
	settings, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return rep
	}
	if raw, ok := settings["antivirus_last_scan"]; ok && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &rep)
	}
	if rep.Findings == nil {
		rep.Findings = []AntivirusFinding{}
	}
	return rep
}

func (s *Server) saveAntivirusReport(ctx context.Context, rep AntivirusScanReport) {
	if len(rep.Findings) > 50 {
		rep.Findings = rep.Findings[:50]
	}
	if raw, err := json.Marshal(rep); err == nil {
		_ = s.repo.SetAppSetting(ctx, "antivirus_last_scan", string(raw))
	}
}

func (s *Server) loadNotifyConfig(ctx context.Context) NotifyConfig {
	cfg := NotifyConfig{
		Enabled:        false,
		Channel:        "webhook",
		AlertAntivirus: true,
		AlertSyncError: true,
	}
	settings, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return cfg
	}
	if raw, ok := settings["notify_config"]; ok && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	switch cfg.Channel {
	case "webhook", "gotify", "ntfy", "discord":
	default:
		cfg.Channel = "webhook"
	}
	return cfg
}

func (s *Server) decryptNotifyToken(cfg NotifyConfig) string {
	if cfg.TokenEnc == "" || s.s3Secrets == nil {
		return ""
	}
	plain, err := s.s3Secrets.Decrypt("notify:token", cfg.TokenEnc)
	if err != nil {
		return ""
	}
	return plain
}

// sendAlert envoie une notification externe (Webhook, Gotify, ntfy ou Discord).
func (s *Server) sendAlert(ctx context.Context, cfg NotifyConfig, title, message string) error {
	if !cfg.Enabled || strings.TrimSpace(cfg.URL) == "" {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(cfg.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("URL de notification invalide")
	}

	token := s.decryptNotifyToken(cfg)
	var body []byte
	contentType := "application/json"
	targetURL := u.String()
	headers := map[string]string{}

	switch cfg.Channel {
	case "gotify":
		if token != "" {
			headers["X-Gotify-Key"] = token
		}
		body, _ = json.Marshal(map[string]any{
			"title":    title,
			"message":  message,
			"priority": 7,
		})
	case "ntfy":
		contentType = "text/plain; charset=utf-8"
		headers["Title"] = title
		if token != "" {
			headers["Authorization"] = "Bearer " + token
		}
		body = []byte(message)
	case "discord":
		body, _ = json.Marshal(map[string]any{
			"content": fmt.Sprintf("**%s**\n%s", title, message),
		})
	default: // webhook générique JSON
		if token != "" {
			headers["Authorization"] = "Bearer " + token
		}
		body, _ = json.Marshal(map[string]any{
			"source":    "FlexyCloud",
			"title":     title,
			"message":   message,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext: safeAlertDialContext,
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("serveur de notification a répondu HTTP %d", resp.StatusCode)
	}
	return nil
}

var blockedIMDSPrefixes = []netip.Prefix{
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("fd00:ec2::254/128"),
}

func isBlockedIMDSIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	for _, p := range blockedIMDSPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func safeAlertDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("résolution DNS impossible pour %q", host)
	}
	var allowed []netip.Addr
	for _, ip := range ips {
		ip = ip.Unmap()
		if isBlockedIMDSIP(ip) {
			return nil, fmt.Errorf("adresse réseau réservée bloquée (protection anti-SSRF)")
		}
		allowed = append(allowed, ip)
	}
	d := &net.Dialer{Timeout: 5 * time.Second}
	var lastErr error
	for _, ip := range allowed {
		conn, derr := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if derr == nil {
			return conn, nil
		}
		lastErr = derr
	}
	return nil, lastErr
}

// scanUploadedBlob vérifie un fichier tout juste uploadé si ClamAV est activé + ScanOnUpload.
// Retourne (signature, true) si une menace est détectée et bloquée.
func (s *Server) scanUploadedBlob(ctx context.Context, r *http.Request, u db.User, fileName, storageKey string) (string, bool) {
	cfg := s.loadAntivirusConfig(ctx)
	if !cfg.Enabled || !cfg.ScanOnUpload {
		return "", false
	}
	rc, _, err := s.store.Get(ctx, storageKey)
	if err != nil {
		return "", false
	}
	defer rc.Close()

	var res antivirus.Result
	if cfg.Mode == "local" {
		res, err = antivirus.ScanReaderLocal(ctx, s.clamavDBDir(), rc)
	} else {
		res, err = antivirus.ScanReader(ctx, cfg.Host, rc)
	}
	if err != nil {
		if s.log != nil {
			s.log.Warn("scan ClamAV à l'envoi échoué (fichier autorisé par défaut)", "file", fileName, "error", err)
		}
		return "", false
	}
	if res.Infected {
		uid := u.ID
		s.audit(r, &uid, u.Username, "antivirus.threat", fmt.Sprintf("%s (%s)", fileName, res.Signature), false)
		if cfg.NotifyOnThreat {
			ncfg := s.loadNotifyConfig(ctx)
			if ncfg.Enabled && ncfg.AlertAntivirus {
				go func() {
					_ = s.sendAlert(context.Background(), ncfg,
						"FlexyCloud — Menace bloquée à l'envoi",
						fmt.Sprintf("Fichier : %s\nUtilisateur : %s\nSignature : %s", fileName, u.Username, res.Signature),
					)
				}()
			}
		}
		return res.Signature, true
	}
	return "", false
}

// RunScheduledAntivirusScan vérifie si un scan programmé doit être lancé (appelé chaque heure par RunMaintenance).
func (s *Server) RunScheduledAntivirusScan(ctx context.Context) {
	cfg := s.loadAntivirusConfig(ctx)
	if !cfg.Enabled || cfg.Schedule == "off" {
		return
	}
	now := time.Now()
	if now.Hour() != cfg.ScheduleHour {
		return
	}
	rep := s.loadAntivirusReport(ctx)
	if rep.LastScanAt > 0 {
		last := time.Unix(rep.LastScanAt, 0)
		if cfg.Schedule == "daily" && now.Sub(last) < 20*time.Hour {
			return
		}
		if cfg.Schedule == "weekly" && now.Sub(last) < 6*24*time.Hour {
			return
		}
	}
	go s.executeFullAntivirusScan(context.Background(), cfg, "système")
}

func (s *Server) executeFullAntivirusScan(ctx context.Context, cfg AntivirusConfig, trigger string) {
	if !avScanRunning.CompareAndSwap(false, true) {
		return
	}
	defer avScanRunning.Store(false)

	rep := AntivirusScanReport{
		LastScanAt: time.Now().Unix(),
		Findings:   []AntivirusFinding{},
	}

	files, err := s.repo.ListAllActiveFiles(ctx)
	if err != nil {
		rep.Error = "lecture de la liste des fichiers impossible"
		s.saveAntivirusReport(ctx, rep)
		return
	}

	if cfg.Mode == "local" {
		dbDir := s.clamavDBDir()
		// Met à jour automatiquement les signatures si absentes ou âgées de plus de 24h
		lastUpd := antivirus.SignaturesLastUpdated(dbDir)
		if !antivirus.HasSignatures(dbDir) || (lastUpd > 0 && time.Since(time.Unix(lastUpd, 0)) > 24*time.Hour) {
			if avDBUpdating.CompareAndSwap(false, true) {
				_ = antivirus.UpdateSignatures(ctx, dbDir)
				avDBUpdating.Store(false)
			}
		}

		pathToFile := make(map[string]db.FileRecord, len(files))
		paths := make([]string, 0, len(files))
		if s.cfg.StorageDir != "" {
			for _, f := range files {
				if len(f.StorageKey) >= 4 {
					p := filepath.Join(s.cfg.StorageDir, f.StorageKey[0:2], f.StorageKey[2:4], f.StorageKey)
					if _, stErr := os.Stat(p); stErr == nil {
						pathToFile[p] = f
						paths = append(paths, p)
					}
				}
			}
		}
		infectedMap, scanErr := antivirus.ScanFilesBatchLocal(ctx, dbDir, paths)
		if scanErr != nil {
			rep.Error = scanErr.Error()
			s.saveAntivirusReport(ctx, rep)
			return
		}
		rep.Scanned = len(paths)
		for p, sig := range infectedMap {
			if f, ok := pathToFile[p]; ok {
				rep.Infected++
				rep.Findings = append(rep.Findings, AntivirusFinding{
					FileID:    f.ID,
					FileName:  f.Name,
					Signature: sig,
					FoundAt:   time.Now().Unix(),
				})
			}
		}
	} else {
		if err := antivirus.Ping(ctx, cfg.Host); err != nil {
			rep.Error = err.Error()
			s.saveAntivirusReport(ctx, rep)
			return
		}
		for _, f := range files {
			rc, _, openErr := s.store.Get(ctx, f.StorageKey)
			if openErr != nil {
				continue
			}
			res, scanErr := antivirus.ScanReader(ctx, cfg.Host, rc)
			_ = rc.Close()
			if scanErr != nil {
				continue
			}
			rep.Scanned++
			if res.Infected {
				rep.Infected++
				rep.Findings = append(rep.Findings, AntivirusFinding{
					FileID:    f.ID,
					FileName:  f.Name,
					Signature: res.Signature,
					FoundAt:   time.Now().Unix(),
				})
			}
		}
	}

	s.saveAntivirusReport(ctx, rep)

	_ = s.repo.RecordAudit(ctx, db.AuditEntry{
		Username: trigger,
		Action:   "antivirus.scan",
		Target:   fmt.Sprintf("%d fichier(s) analysé(s), %d menace(s)", rep.Scanned, rep.Infected),
		OK:       rep.Infected == 0,
	})

	ncfg := s.loadNotifyConfig(ctx)
	if ncfg.Enabled && ncfg.AlertAntivirus {
		if rep.Infected > 0 && cfg.NotifyOnThreat {
			var lines []string
			for _, find := range rep.Findings {
				lines = append(lines, fmt.Sprintf("- %s (%s)", find.FileName, find.Signature))
			}
			_ = s.sendAlert(ctx, ncfg,
				fmt.Sprintf("FlexyCloud — %d menace(s) détectée(s)", rep.Infected),
				fmt.Sprintf("Scan ClamAV terminé (%d fichiers analysés) :\n%s", rep.Scanned, strings.Join(lines, "\n")),
			)
		} else if rep.Infected == 0 && cfg.NotifyOnScanSummary {
			_ = s.sendAlert(ctx, ncfg,
				"FlexyCloud — Rapport de scan antivirus",
				fmt.Sprintf("Scan ClamAV terminé : %d fichier(s) analysé(s), aucune menace détectée.", rep.Scanned),
			)
		}
	}
}

/* ---------- Handlers Admin Antivirus & Notifications ---------- */

func (s *Server) handleAdminGetAntivirus(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadAntivirusConfig(r.Context())
	rep := s.loadAntivirusReport(r.Context())
	localAvail, localVer := antivirus.LocalAvailable()
	dbDir := s.clamavDBDir()
	writeJSON(w, http.StatusOK, map[string]any{
		"config":            cfg,
		"report":            rep,
		"running":           avScanRunning.Load(),
		"updatingDb":        avDBUpdating.Load(),
		"localAvailable":    localAvail,
		"localVersion":      localVer,
		"signaturesReady":   antivirus.HasSignatures(dbDir),
		"signaturesUpdated": antivirus.SignaturesLastUpdated(dbDir),
	})
}

func (s *Server) handleAdminUpdateAntivirus(w http.ResponseWriter, r *http.Request) {
	cur := s.loadAntivirusConfig(r.Context())
	var body struct {
		Enabled             *bool   `json:"enabled"`
		Mode                *string `json:"mode"`
		Host                *string `json:"host"`
		ScanOnUpload        *bool   `json:"scanOnUpload"`
		Schedule            *string `json:"schedule"`
		ScheduleHour        *int    `json:"scheduleHour"`
		NotifyOnThreat      *bool   `json:"notifyOnThreat"`
		NotifyOnScanSummary *bool   `json:"notifyOnScanSummary"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if body.Enabled != nil {
		cur.Enabled = *body.Enabled
	}
	if body.Mode != nil {
		if *body.Mode != "local" && *body.Mode != "clamd" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mode invalide (local ou clamd)"})
			return
		}
		cur.Mode = *body.Mode
	}
	if body.Host != nil {
		h := strings.TrimSpace(*body.Host)
		if h == "" || len(h) > 255 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "adresse ClamAV invalide (ex. clamav:3310)"})
			return
		}
		cur.Host = h
	}
	if body.ScanOnUpload != nil {
		cur.ScanOnUpload = *body.ScanOnUpload
	}
	if body.Schedule != nil {
		switch *body.Schedule {
		case "off", "daily", "weekly":
			cur.Schedule = *body.Schedule
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "fréquence invalide (off, daily, weekly)"})
			return
		}
	}
	if body.ScheduleHour != nil {
		if *body.ScheduleHour < 0 || *body.ScheduleHour > 23 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "heure invalide (0 à 23)"})
			return
		}
		cur.ScheduleHour = *body.ScheduleHour
	}
	if body.NotifyOnThreat != nil {
		cur.NotifyOnThreat = *body.NotifyOnThreat
	}
	if body.NotifyOnScanSummary != nil {
		cur.NotifyOnScanSummary = *body.NotifyOnScanSummary
	}

	raw, _ := json.Marshal(cur)
	if err := s.repo.SetAppSetting(r.Context(), "antivirus_config", string(raw)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
		return
	}
	actor := currentUser(r)
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.antivirus.update", fmt.Sprintf("enabled=%v mode=%s", cur.Enabled, cur.Mode), true)

	// En mode 1-clic intégré : télécharge automatiquement la base de signatures dès l'activation
	if cur.Enabled && cur.Mode == "local" && !antivirus.HasSignatures(s.clamavDBDir()) {
		if avDBUpdating.CompareAndSwap(false, true) {
			dbDir := s.clamavDBDir()
			go func() {
				defer avDBUpdating.Store(false)
				if err := antivirus.UpdateSignatures(context.Background(), dbDir); err != nil && s.log != nil {
					s.log.Warn("téléchargement initial signatures ClamAV échoué", "error", err)
				}
			}()
		}
	}

	s.handleAdminGetAntivirus(w, r)
}

func (s *Server) handleAdminUpdateAntivirusDB(w http.ResponseWriter, r *http.Request) {
	if avail, _ := antivirus.LocalAvailable(); !avail {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ClamAV intégré non disponible dans cet environnement"})
		return
	}
	if !avDBUpdating.CompareAndSwap(false, true) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "mise à jour des signatures déjà en cours"})
		return
	}
	dbDir := s.clamavDBDir()
	go func() {
		defer avDBUpdating.Store(false)
		if err := antivirus.UpdateSignatures(context.Background(), dbDir); err != nil && s.log != nil {
			s.log.Warn("mise à jour signatures ClamAV échouée", "error", err)
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"updating": true})
}

func (s *Server) handleAdminTestAntivirus(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Host string `json:"host"`
	}
	_ = readJSON(w, r, &body)
	host := strings.TrimSpace(body.Host)
	if host == "" {
		host = s.loadAntivirusConfig(r.Context()).Host
	}
	if err := antivirus.Ping(r.Context(), host); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	ver, _ := antivirus.Version(r.Context(), host)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": ver})
}

func (s *Server) handleAdminTriggerAntivirusScan(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadAntivirusConfig(r.Context())
	if !cfg.Enabled {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "activez d'abord ClamAV avant de lancer un scan"})
		return
	}
	if avScanRunning.Load() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "un scan antivirus est déjà en cours"})
		return
	}
	actor := currentUser(r)
	go s.executeFullAntivirusScan(context.Background(), cfg, actor.Username)
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

func (s *Server) handleAdminGetNotifications(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadNotifyConfig(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":        cfg.Enabled,
		"channel":        cfg.Channel,
		"url":            cfg.URL,
		"hasToken":       cfg.TokenEnc != "",
		"alertAntivirus": cfg.AlertAntivirus,
		"alertSyncError": cfg.AlertSyncError,
	})
}

func (s *Server) handleAdminUpdateNotifications(w http.ResponseWriter, r *http.Request) {
	cur := s.loadNotifyConfig(r.Context())
	var body struct {
		Enabled        *bool   `json:"enabled"`
		Channel        *string `json:"channel"`
		URL            *string `json:"url"`
		Token          *string `json:"token"`
		AlertAntivirus *bool   `json:"alertAntivirus"`
		AlertSyncError *bool   `json:"alertSyncError"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if body.Enabled != nil {
		cur.Enabled = *body.Enabled
	}
	if body.Channel != nil {
		switch *body.Channel {
		case "webhook", "gotify", "ntfy", "discord":
			cur.Channel = *body.Channel
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "canal invalide"})
			return
		}
	}
	if body.URL != nil {
		uStr := strings.TrimSpace(*body.URL)
		if uStr != "" {
			u, err := url.Parse(uStr)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "URL http(s) invalide"})
				return
			}
		}
		cur.URL = uStr
	}
	if body.Token != nil {
		tok := strings.TrimSpace(*body.Token)
		if tok == "" {
			cur.TokenEnc = ""
		} else if s.s3Secrets != nil {
			enc, err := s.s3Secrets.Encrypt("notify:token", tok)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chiffrement du jeton impossible"})
				return
			}
			cur.TokenEnc = enc
		}
	}
	if body.AlertAntivirus != nil {
		cur.AlertAntivirus = *body.AlertAntivirus
	}
	if body.AlertSyncError != nil {
		cur.AlertSyncError = *body.AlertSyncError
	}

	raw, _ := json.Marshal(cur)
	if err := s.repo.SetAppSetting(r.Context(), "notify_config", string(raw)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
		return
	}
	actor := currentUser(r)
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.notifications.update", cur.Channel, true)
	s.handleAdminGetNotifications(w, r)
}

func (s *Server) handleAdminTestNotification(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadNotifyConfig(r.Context())
	cfg.Enabled = true
	if strings.TrimSpace(cfg.URL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "renseignez d'abord l'URL de notification et enregistrez"})
		return
	}
	if err := s.sendAlert(r.Context(), cfg, "FlexyCloud — Test de notification", "Les alertes FlexyCloud (antivirus et sécurité) sont opérationnelles."); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
