package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"
	_ "golang.org/x/image/webp"

	"cloud/internal/db"
	"cloud/internal/storage"
)

const (
	maxWallpaperBytes  = 10 << 20 // 10 Mo
	maxWallpaperDim    = 10000
	maxWallpaperPixels = 40_000_000
)

type DashboardPreferences struct {
	QuickActions        bool `json:"quickActions"`
	KPIFiles            bool `json:"kpiFiles"`
	KPIFavorites        bool `json:"kpiFavorites"`
	KPIShares           bool `json:"kpiShares"`
	KPITrash            bool `json:"kpiTrash"`
	Storage             bool `json:"storage"`
	StorageCategories   bool `json:"storageCategories"`
	RecentFiles         bool `json:"recentFiles"`
	RecentFilesLimit    int  `json:"recentFilesLimit"`
	SyncJobs            bool `json:"syncJobs"`
	Services            bool `json:"services"`
	RecentActivity      bool `json:"recentActivity"`
	RecentActivityLimit int  `json:"recentActivityLimit"`
	AdminOverview       bool `json:"adminOverview"`
}

func defaultDashboardPreferences() DashboardPreferences {
	return DashboardPreferences{
		QuickActions:        true,
		KPIFiles:            true,
		KPIFavorites:        true,
		KPIShares:           true,
		KPITrash:            true,
		Storage:             true,
		StorageCategories:   true,
		RecentFiles:         true,
		RecentFilesLimit:    6,
		SyncJobs:            true,
		Services:            true,
		RecentActivity:      true,
		RecentActivityLimit: 6,
		AdminOverview:       true,
	}
}

func normalizeDashboardPreferences(d DashboardPreferences) DashboardPreferences {
	if d.RecentFilesLimit < 1 {
		d.RecentFilesLimit = 6
	} else if d.RecentFilesLimit > 20 {
		d.RecentFilesLimit = 20
	}
	if d.RecentActivityLimit < 1 {
		d.RecentActivityLimit = 6
	} else if d.RecentActivityLimit > 20 {
		d.RecentActivityLimit = 20
	}
	return d
}

type UserPreferences struct {
	Theme              string               `json:"theme"`
	Ambiance           string               `json:"ambiance"`
	Accent             string               `json:"accent"`
	FolderColor        string               `json:"folderColor"`
	SurfaceTint        string               `json:"surfaceTint"`
	Density            string               `json:"density"`
	DefaultView        string               `json:"defaultView"`
	FilesLayout        string               `json:"filesLayout"`
	FilesClickBehavior string               `json:"filesClickBehavior"`
	ShowPreviews       bool                 `json:"showPreviews"`
	TrashAutoEmpty     bool                 `json:"trashAutoEmpty"`
	TrashRetentionDays int                  `json:"trashRetentionDays"`
	StartTab           string               `json:"startTab"`
	Background         string               `json:"background"`
	Animation          string               `json:"animation"`
	CardOpacity        int                  `json:"cardOpacity"`
	BgBlur             int                  `json:"bgBlur"`
	BgDim              int                  `json:"bgDim"`
	Progress           string               `json:"progress"`
	UiGlow             bool                 `json:"uiGlow"`
	AntiCoilWhine      bool                 `json:"antiCoilWhine"`
	HasWallpaper       bool                 `json:"hasWallpaper"`
	Dashboard          DashboardPreferences `json:"dashboard"`
}

func defaultPreferences() UserPreferences {
	return UserPreferences{
		Theme:              "dark",
		Ambiance:           "graphite",
		Accent:             "auto",
		FolderColor:        "accent",
		SurfaceTint:        "default",
		Density:            "comfortable",
		DefaultView:        "list",
		FilesLayout:        "centered",
		FilesClickBehavior: "resume",
		ShowPreviews:       true,
		TrashAutoEmpty:     true,
		TrashRetentionDays: 0, // 0 = utilise la valeur par défaut de l'instance (.env)
		StartTab:           "files",
		Background:         "aurora",
		Animation:          "aurora-flow",
		CardOpacity:        90,
		BgBlur:             6,
		BgDim:              40,
		Progress:           "shimmer",
		UiGlow:             true,
		AntiCoilWhine:      false,
		Dashboard:          defaultDashboardPreferences(),
	}
}

func parseUserPreferences(u db.User) UserPreferences {
	p := defaultPreferences()
	if strings.TrimSpace(u.Preferences) != "" && u.Preferences != "{}" {
		_ = json.Unmarshal([]byte(u.Preferences), &p)
	}
	p = normalizePreferences(p)
	p.HasWallpaper = u.WallpaperKey != nil && *u.WallpaperKey != ""
	if p.Background == "custom" && !p.HasWallpaper {
		p.Background = "aurora"
	}
	return p
}

func normalizeBackground(v string) string {
	switch v {
	case "none", "aurora", "mesh", "grid", "sunset", "ocean", "forest", "cosmos", "dots", "custom":
		return v
	default:
		return "aurora"
	}
}

func normalizeAnimation(v string) string {
	switch v {
	case "none", "aurora-flow", "starfield", "particles", "waves", "meteor", "pulse-rings", "bokeh", "matrix-rain", "prism", "snow":
		return v
	default:
		return "none"
	}
}

func normalizeAccent(v string) string {
	switch v {
	case "auto", "sky", "violet", "emerald", "cyan", "indigo", "amber", "coral", "rose", "slate":
		return v
	default:
		return "auto"
	}
}

func normalizeLoginAccent(v string) string {
	switch v {
	case "sky", "violet", "emerald", "cyan", "indigo", "amber", "coral", "rose", "slate":
		return v
	default:
		return "sky"
	}
}

func normalizeAmbiance(v string) string {
	switch v {
	case "graphite", "nuit", "moka", "noir", "catppuccin", "gruvbox", "nord", "tokyo", "dracula", "rose-pine", "forest":
		return v
	default:
		return "graphite"
	}
}

func normalizeProgress(v string) string {
	switch v {
	case "aucun", "shimmer", "pulse", "rayures", "flux", "neon":
		return v
	default:
		return "shimmer"
	}
}

func normalizePreferences(p UserPreferences) UserPreferences {
	switch p.Theme {
	case "dark", "midnight", "light", "system":
	default:
		p.Theme = "dark"
	}
	p.Ambiance = normalizeAmbiance(p.Ambiance)
	p.Accent = normalizeAccent(p.Accent)
	switch p.FolderColor {
	case "accent", "amber", "sky", "violet", "emerald", "rose", "cyan", "slate":
	default:
		p.FolderColor = "accent"
	}
	switch p.SurfaceTint {
	case "default", "accent", "navy", "indigo", "emerald", "amber", "rose", "carbon":
	default:
		p.SurfaceTint = "default"
	}
	switch p.Density {
	case "comfortable", "compact":
	default:
		p.Density = "comfortable"
	}
	switch p.DefaultView {
	case "list", "grid":
	default:
		p.DefaultView = "list"
	}
	switch p.FilesLayout {
	case "centered", "full", "split":
	default:
		p.FilesLayout = "centered"
	}
	switch p.FilesClickBehavior {
	case "resume", "root":
	default:
		p.FilesClickBehavior = "resume"
	}
	if p.TrashRetentionDays < 0 {
		p.TrashRetentionDays = 0
	} else if p.TrashRetentionDays > 3650 {
		p.TrashRetentionDays = 3650
	}
	switch p.StartTab {
	case "dashboard", "files", "favorites", "shares", "trash":
	default:
		p.StartTab = "files"
	}
	p.Background = normalizeBackground(p.Background)
	p.Animation = normalizeAnimation(p.Animation)
	if p.CardOpacity < 40 {
		p.CardOpacity = 40
	} else if p.CardOpacity > 100 {
		p.CardOpacity = 100
	}
	if p.BgBlur < 0 {
		p.BgBlur = 0
	} else if p.BgBlur > 24 {
		p.BgBlur = 24
	}
	if p.BgDim < 0 {
		p.BgDim = 0
	} else if p.BgDim > 80 {
		p.BgDim = 80
	}
	p.Progress = normalizeProgress(p.Progress)
	p.Dashboard = normalizeDashboardPreferences(p.Dashboard)
	return p
}

func (s *Server) handleGetPreferences(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	writeJSON(w, http.StatusOK, parseUserPreferences(u))
}

func (s *Server) handleUpdatePreferences(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	cur := parseUserPreferences(u)

	var body struct {
		Theme              *string `json:"theme"`
		Ambiance           *string `json:"ambiance"`
		Accent             *string `json:"accent"`
		FolderColor        *string `json:"folderColor"`
		SurfaceTint        *string `json:"surfaceTint"`
		Density            *string `json:"density"`
		DefaultView        *string `json:"defaultView"`
		FilesLayout        *string `json:"filesLayout"`
		FilesClickBehavior *string `json:"filesClickBehavior"`
		ShowPreviews       *bool   `json:"showPreviews"`
		TrashAutoEmpty     *bool   `json:"trashAutoEmpty"`
		TrashRetentionDays *int    `json:"trashRetentionDays"`
		StartTab           *string `json:"startTab"`
		Background  *string `json:"background"`
		Animation   *string `json:"animation"`
		CardOpacity *int    `json:"cardOpacity"`
		BgBlur      *int    `json:"bgBlur"`
		BgDim       *int    `json:"bgDim"`
		Progress      *string `json:"progress"`
		UiGlow        *bool   `json:"uiGlow"`
		AntiCoilWhine *bool   `json:"antiCoilWhine"`
		Dashboard     *struct {
			QuickActions        *bool `json:"quickActions"`
			KPIFiles            *bool `json:"kpiFiles"`
			KPIFavorites        *bool `json:"kpiFavorites"`
			KPIShares           *bool `json:"kpiShares"`
			KPITrash            *bool `json:"kpiTrash"`
			Storage             *bool `json:"storage"`
			StorageCategories   *bool `json:"storageCategories"`
			RecentFiles         *bool `json:"recentFiles"`
			RecentFilesLimit    *int  `json:"recentFilesLimit"`
			SyncJobs            *bool `json:"syncJobs"`
			Services            *bool `json:"services"`
			RecentActivity      *bool `json:"recentActivity"`
			RecentActivityLimit *int  `json:"recentActivityLimit"`
			AdminOverview       *bool `json:"adminOverview"`
		} `json:"dashboard"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if body.Theme != nil {
		cur.Theme = *body.Theme
	}
	if body.Ambiance != nil {
		cur.Ambiance = *body.Ambiance
	}
	if body.Accent != nil {
		cur.Accent = *body.Accent
	}
	if body.FolderColor != nil {
		cur.FolderColor = *body.FolderColor
	}
	if body.SurfaceTint != nil {
		cur.SurfaceTint = *body.SurfaceTint
	}
	if body.Density != nil {
		cur.Density = *body.Density
	}
	if body.DefaultView != nil {
		cur.DefaultView = *body.DefaultView
	}
	if body.FilesLayout != nil {
		cur.FilesLayout = *body.FilesLayout
	}
	if body.FilesClickBehavior != nil {
		cur.FilesClickBehavior = *body.FilesClickBehavior
	}
	if body.ShowPreviews != nil {
		cur.ShowPreviews = *body.ShowPreviews
	}
	if body.TrashAutoEmpty != nil {
		cur.TrashAutoEmpty = *body.TrashAutoEmpty
	}
	if body.TrashRetentionDays != nil {
		cur.TrashRetentionDays = *body.TrashRetentionDays
	}
	if body.StartTab != nil {
		cur.StartTab = *body.StartTab
	}
	if body.Background != nil {
		cur.Background = *body.Background
	}
	if body.Animation != nil {
		cur.Animation = *body.Animation
	}
	if body.CardOpacity != nil {
		cur.CardOpacity = *body.CardOpacity
	}
	if body.BgBlur != nil {
		cur.BgBlur = *body.BgBlur
	}
	if body.BgDim != nil {
		cur.BgDim = *body.BgDim
	}
	if body.Progress != nil {
		cur.Progress = *body.Progress
	}
	if body.UiGlow != nil {
		cur.UiGlow = *body.UiGlow
	}
	if body.AntiCoilWhine != nil {
		cur.AntiCoilWhine = *body.AntiCoilWhine
	}
	if body.Dashboard != nil {
		d := body.Dashboard
		if d.QuickActions != nil {
			cur.Dashboard.QuickActions = *d.QuickActions
		}
		if d.KPIFiles != nil {
			cur.Dashboard.KPIFiles = *d.KPIFiles
		}
		if d.KPIFavorites != nil {
			cur.Dashboard.KPIFavorites = *d.KPIFavorites
		}
		if d.KPIShares != nil {
			cur.Dashboard.KPIShares = *d.KPIShares
		}
		if d.KPITrash != nil {
			cur.Dashboard.KPITrash = *d.KPITrash
		}
		if d.Storage != nil {
			cur.Dashboard.Storage = *d.Storage
		}
		if d.StorageCategories != nil {
			cur.Dashboard.StorageCategories = *d.StorageCategories
		}
		if d.RecentFiles != nil {
			cur.Dashboard.RecentFiles = *d.RecentFiles
		}
		if d.RecentFilesLimit != nil {
			cur.Dashboard.RecentFilesLimit = *d.RecentFilesLimit
		}
		if d.SyncJobs != nil {
			cur.Dashboard.SyncJobs = *d.SyncJobs
		}
		if d.Services != nil {
			cur.Dashboard.Services = *d.Services
		}
		if d.RecentActivity != nil {
			cur.Dashboard.RecentActivity = *d.RecentActivity
		}
		if d.RecentActivityLimit != nil {
			cur.Dashboard.RecentActivityLimit = *d.RecentActivityLimit
		}
		if d.AdminOverview != nil {
			cur.Dashboard.AdminOverview = *d.AdminOverview
		}
	}
	cur = normalizePreferences(cur)
	cur.HasWallpaper = u.WallpaperKey != nil && *u.WallpaperKey != ""

	toSave := cur
	toSave.HasWallpaper = false
	raw, _ := json.Marshal(toSave)
	if err := s.repo.UpdateUserPreferences(r.Context(), u.ID, string(raw)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement des préférences impossible"})
		return
	}
	writeJSON(w, http.StatusOK, cur)
}

/* ---------- Upload & service sécurisés d'images de fond ---------- */

func (s *Server) saveValidatedWallpaper(ctx context.Context, r *http.Request) (string, int, string) {
	mr, err := r.MultipartReader()
	if err != nil {
		return "", http.StatusBadRequest, "requête multipart/form-data attendue"
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return "", http.StatusBadRequest, "aucun champ « file » trouvé"
		}
		if err != nil {
			return "", http.StatusBadRequest, "flux multipart invalide"
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}
		// Lecture bornée en mémoire (max 10 Mo) pour valider l'en-tête d'image avant stockage
		data, err := io.ReadAll(io.LimitReader(part, maxWallpaperBytes+1))
		_ = part.Close()
		if err != nil {
			return "", http.StatusBadRequest, "lecture de l'image échouée"
		}
		if len(data) == 0 {
			return "", http.StatusBadRequest, "fichier image vide"
		}
		if int64(len(data)) > maxWallpaperBytes {
			return "", http.StatusRequestEntityTooLarge, "image trop volumineuse (10 Mo max)"
		}

		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
			return "", http.StatusUnsupportedMediaType, "format d'image requis : JPEG, PNG ou WebP"
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxWallpaperDim || cfg.Height > maxWallpaperDim || int64(cfg.Width)*int64(cfg.Height) > maxWallpaperPixels {
			return "", http.StatusBadRequest, "dimensions d'image trop élevées"
		}

		key := uuid.NewString()
		if _, err := s.store.Put(ctx, key, bytes.NewReader(data), maxWallpaperBytes); err != nil {
			return "", http.StatusInternalServerError, "enregistrement de l'image impossible"
		}
		return key, http.StatusOK, ""
	}
}

func (s *Server) serveWallpaperBlob(w http.ResponseWriter, r *http.Request, key string, cacheControl string) {
	rc, info, err := s.store.Get(r.Context(), key)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fond d'écran introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture impossible"})
		return
	}
	defer rc.Close()

	head := make([]byte, 512)
	n, _ := io.ReadFull(rc, head)
	_, _ = rc.Seek(0, io.SeekStart)
	ct := http.DetectContentType(head[:n])
	if ct != "image/jpeg" && ct != "image/png" && ct != "image/webp" {
		ct = "image/jpeg"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", cacheControl)
	http.ServeContent(w, r, "wallpaper", info.ModTime, rc)
}

func (s *Server) handleUploadUserWallpaper(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	key, status, errMsg := s.saveValidatedWallpaper(r.Context(), r)
	if status != http.StatusOK {
		writeJSON(w, status, map[string]string{"error": errMsg})
		return
	}
	oldKey, err := s.repo.SetUserWallpaper(r.Context(), u.ID, &key)
	if err != nil {
		_ = s.store.Delete(r.Context(), key)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
		return
	}
	if oldKey != nil {
		_ = s.store.Delete(r.Context(), *oldKey)
	}
	// Passe automatiquement le fond d'écran sur "custom"
	cur := parseUserPreferences(u)
	cur.Background = "custom"
	toSave := cur
	toSave.HasWallpaper = false
	raw, _ := json.Marshal(toSave)
	_ = s.repo.UpdateUserPreferences(r.Context(), u.ID, string(raw))
	cur.HasWallpaper = true
	writeJSON(w, http.StatusOK, cur)
}

func (s *Server) handleGetUserWallpaper(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u.WallpaperKey == nil || *u.WallpaperKey == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "aucun fond d'écran défini"})
		return
	}
	s.serveWallpaperBlob(w, r, *u.WallpaperKey, "private, no-cache")
}

func (s *Server) handleDeleteUserWallpaper(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	oldKey, err := s.repo.SetUserWallpaper(r.Context(), u.ID, nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "suppression impossible"})
		return
	}
	if oldKey != nil {
		_ = s.store.Delete(r.Context(), *oldKey)
	}
	cur := parseUserPreferences(u)
	cur.HasWallpaper = false
	if cur.Background == "custom" {
		cur.Background = "aurora"
	}
	toSave := cur
	raw, _ := json.Marshal(toSave)
	_ = s.repo.UpdateUserPreferences(r.Context(), u.ID, string(raw))
	writeJSON(w, http.StatusOK, cur)
}

/* ---------- Branding global d'instance (nom, page de connexion) ---------- */

type Branding struct {
	AppName         string `json:"appName"`
	Subtitle        string `json:"subtitle"`
	LoginOpacity    int    `json:"loginOpacity"`
	LoginBlur       int    `json:"loginBlur"`
	LoginDim        int    `json:"loginDim"`
	LoginGlow       bool   `json:"loginGlow"`
	LoginBackground string `json:"loginBackground"`
	LoginAnimation  string `json:"loginAnimation"`
	LoginAccent     string `json:"loginAccent"`
	HasLoginBg      bool   `json:"hasLoginBg"`
	LoginBgVersion  string `json:"loginBgVersion,omitempty"`
}

func sanitizeBrandText(s string, maxLen int) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsControl(r) {
			continue
		}
		if b.Len() >= maxLen {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (s *Server) loadBranding(ctx context.Context) Branding {
	b := Branding{
		AppName:         "Cloud",
		Subtitle:        "Espace personnel",
		LoginOpacity:    90,
		LoginBlur:       6,
		LoginDim:        40,
		LoginGlow:       true,
		LoginBackground: "aurora",
		LoginAnimation:  "aurora-flow",
		LoginAccent:     "sky",
	}
	kv, err := s.repo.GetAppSettings(ctx)
	if err != nil {
		return b
	}
	if v := strings.TrimSpace(kv["app_name"]); v != "" {
		b.AppName = v
	}
	if v, ok := kv["app_subtitle"]; ok {
		b.Subtitle = v
	}
	if v, err := strconv.Atoi(kv["login_opacity"]); err == nil && v >= 0 && v <= 100 {
		b.LoginOpacity = v
	}
	if v, err := strconv.Atoi(kv["login_blur"]); err == nil && v >= 0 && v <= 24 {
		b.LoginBlur = v
	}
	if v, err := strconv.Atoi(kv["login_dim"]); err == nil && v >= 0 && v <= 80 {
		b.LoginDim = v
	}
	if v, ok := kv["login_glow"]; ok {
		trimmed := strings.TrimSpace(v)
		b.LoginGlow = trimmed != "0" && trimmed != "false"
	}
	if v := strings.TrimSpace(kv["login_background"]); v != "" {
		b.LoginBackground = normalizeBackground(v)
	}
	if v, ok := kv["login_animation"]; ok {
		b.LoginAnimation = normalizeAnimation(strings.TrimSpace(v))
	}
	if v := strings.TrimSpace(kv["login_accent"]); v != "" {
		b.LoginAccent = normalizeLoginAccent(v)
	}
	if k := strings.TrimSpace(kv["login_wallpaper_key"]); k != "" {
		b.HasLoginBg = true
		if len(k) >= 8 {
			b.LoginBgVersion = k[:8]
		}
	}
	if b.LoginBackground == "custom" && !b.HasLoginBg {
		b.LoginBackground = "aurora"
	}
	return b
}

func (s *Server) handleGetBranding(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.loadBranding(r.Context()))
}

func (s *Server) handleUpdateBranding(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	var body struct {
		AppName         *string `json:"appName"`
		Subtitle        *string `json:"subtitle"`
		LoginOpacity    *int    `json:"loginOpacity"`
		LoginBlur       *int    `json:"loginBlur"`
		LoginDim        *int    `json:"loginDim"`
		LoginGlow       *bool   `json:"loginGlow"`
		LoginBackground *string `json:"loginBackground"`
		LoginAnimation  *string `json:"loginAnimation"`
		LoginAccent     *string `json:"loginAccent"`
	}
	if err := readJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requête JSON invalide"})
		return
	}
	if body.AppName != nil {
		name := sanitizeBrandText(*body.AppName, 48)
		if name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "le nom de l'instance ne peut pas être vide"})
			return
		}
		if err := s.repo.SetAppSetting(r.Context(), "app_name", name); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
			return
		}
	}
	if body.Subtitle != nil {
		sub := sanitizeBrandText(*body.Subtitle, 64)
		_ = s.repo.SetAppSetting(r.Context(), "app_subtitle", sub)
	}
	if body.LoginOpacity != nil {
		v := *body.LoginOpacity
		if v < 0 {
			v = 0
		} else if v > 100 {
			v = 100
		}
		_ = s.repo.SetAppSetting(r.Context(), "login_opacity", strconv.Itoa(v))
	}
	if body.LoginBlur != nil {
		v := *body.LoginBlur
		if v < 0 {
			v = 0
		} else if v > 24 {
			v = 24
		}
		_ = s.repo.SetAppSetting(r.Context(), "login_blur", strconv.Itoa(v))
	}
	if body.LoginDim != nil {
		v := *body.LoginDim
		if v < 0 {
			v = 0
		} else if v > 80 {
			v = 80
		}
		_ = s.repo.SetAppSetting(r.Context(), "login_dim", strconv.Itoa(v))
	}
	if body.LoginGlow != nil {
		v := "0"
		if *body.LoginGlow {
			v = "1"
		}
		_ = s.repo.SetAppSetting(r.Context(), "login_glow", v)
	}
	if body.LoginBackground != nil {
		_ = s.repo.SetAppSetting(r.Context(), "login_background", normalizeBackground(*body.LoginBackground))
	}
	if body.LoginAnimation != nil {
		_ = s.repo.SetAppSetting(r.Context(), "login_animation", normalizeAnimation(*body.LoginAnimation))
	}
	if body.LoginAccent != nil {
		_ = s.repo.SetAppSetting(r.Context(), "login_accent", normalizeLoginAccent(*body.LoginAccent))
	}
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.branding", "personnalisation instance", true)
	writeJSON(w, http.StatusOK, s.loadBranding(r.Context()))
}

func (s *Server) handleUploadLoginWallpaper(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	key, status, errMsg := s.saveValidatedWallpaper(r.Context(), r)
	if status != http.StatusOK {
		writeJSON(w, status, map[string]string{"error": errMsg})
		return
	}
	kv, _ := s.repo.GetAppSettings(r.Context())
	oldKey := strings.TrimSpace(kv["login_wallpaper_key"])
	if err := s.repo.SetAppSetting(r.Context(), "login_wallpaper_key", key); err != nil {
		_ = s.store.Delete(r.Context(), key)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enregistrement impossible"})
		return
	}
	if oldKey != "" {
		_ = s.store.Delete(r.Context(), oldKey)
	}
	_ = s.repo.SetAppSetting(r.Context(), "login_background", "custom")
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.branding", "fond d'écran connexion mis à jour", true)
	writeJSON(w, http.StatusOK, s.loadBranding(r.Context()))
}

func (s *Server) handleGetLoginWallpaper(w http.ResponseWriter, r *http.Request) {
	kv, err := s.repo.GetAppSettings(r.Context())
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "fond d'écran introuvable"})
		return
	}
	key := strings.TrimSpace(kv["login_wallpaper_key"])
	if key == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "aucun fond d'écran de connexion"})
		return
	}
	s.serveWallpaperBlob(w, r, key, "public, max-age=300")
}

func (s *Server) handleDeleteLoginWallpaper(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	kv, _ := s.repo.GetAppSettings(r.Context())
	oldKey := strings.TrimSpace(kv["login_wallpaper_key"])
	_ = s.repo.SetAppSetting(r.Context(), "login_wallpaper_key", "")
	if oldKey != "" {
		_ = s.store.Delete(r.Context(), oldKey)
	}
	_ = s.repo.SetAppSetting(r.Context(), "login_background", "aurora")
	uid := actor.ID
	s.audit(r, &uid, actor.Username, "admin.branding", "fond d'écran connexion supprimé", true)
	writeJSON(w, http.StatusOK, s.loadBranding(r.Context()))
}
