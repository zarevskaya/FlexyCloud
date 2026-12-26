package api

import (
	"encoding/json"
	"net/http"
)

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	branding := s.loadBranding(r.Context())
	name := branding.AppName
	if name == "" {
		name = "Cloud"
	}
	shortName := name
	if len([]rune(shortName)) > 16 {
		shortName = string([]rune(shortName)[:16])
	}
	themeColor := "#020617"
	switch branding.LoginAccent {
	case "violet":
		themeColor = "#0f0a1e"
	case "emerald":
		themeColor = "#041610"
	case "amber":
		themeColor = "#161006"
	case "rose":
		themeColor = "#190710"
	case "cyan":
		themeColor = "#04131a"
	case "indigo":
		themeColor = "#6366f1"
	case "slate":
		themeColor = "#64748b"
	}

	manifest := map[string]any{
		"name":             name,
		"short_name":       shortName,
		"description":      branding.Subtitle,
		"start_url":        "/",
		"scope":            "/",
		"display":          "standalone",
		"orientation":      "any",
		"background_color": "#020617",
		"theme_color":      themeColor,
		"icons": []map[string]any{
			{
				"src":     "/icon-192.png",
				"sizes":   "192x192",
				"type":    "image/png",
				"purpose": "any maskable",
			},
			{
				"src":     "/icon-512.png",
				"sizes":   "512x512",
				"type":    "image/png",
				"purpose": "any maskable",
			},
			{
				"src":     "/icon.svg",
				"sizes":   "any",
				"type":    "image/svg+xml",
				"purpose": "any",
			},
		},
	}

	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(manifest)
}
