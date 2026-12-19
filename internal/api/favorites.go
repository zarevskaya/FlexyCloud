package api

import (
	"errors"
	"net/http"
	"strings"

	"cloud/internal/db"
)

func (s *Server) handleListFavorites(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	res, err := s.repo.ListStarred(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement des favoris impossible"})
		return
	}

	// Construit les chemins parents lisibles pour permettre de sauter directement dans le dossier source
	allFolders, err := s.repo.ListAllFolders(r.Context(), u.ID)
	folderPaths := map[string]string{}
	if err == nil {
		byID := make(map[string]db.Folder, len(allFolders))
		for _, f := range allFolders {
			byID[f.ID] = f
		}
		var buildPath func(id string, depth int) string
		buildPath = func(id string, depth int) string {
			if depth > 64 {
				return ""
			}
			if cached, ok := folderPaths[id]; ok {
				return cached
			}
			f, ok := byID[id]
			if !ok {
				return ""
			}
			var p string
			if f.ParentID == nil {
				p = "/" + f.Name
			} else {
				parent := buildPath(*f.ParentID, depth+1)
				if parent == "" {
					p = "/" + f.Name
				} else {
					p = parent + "/" + f.Name
				}
			}
			folderPaths[id] = p
			return p
		}
		for _, f := range allFolders {
			buildPath(f.ID, 0)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"folders":     res.Folders,
		"files":       res.Files,
		"folderPaths": folderPaths,
		"count":       len(res.Folders) + len(res.Files),
	})
}

func (s *Server) handleStarFile(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant manquant"})
		return
	}
	var req struct {
		Starred bool `json:"starred"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.repo.SetFileStarred(r.Context(), u.ID, id, req.Starred); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "fichier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "starred": req.Starred})
}

func (s *Server) handleStarFolder(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifiant manquant"})
		return
	}
	var req struct {
		Starred bool `json:"starred"`
	}
	if err := readJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.repo.SetFolderStarred(r.Context(), u.ID, id, req.Starred); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dossier introuvable"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mise à jour impossible"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "starred": req.Starred})
}
