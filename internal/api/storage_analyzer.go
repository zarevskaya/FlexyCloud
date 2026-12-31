package api

import (
	"net/http"
	"sort"
	"strings"

	"cloud/internal/db"
)

type StorageFileEntry struct {
	ID         string  `json:"id"`
	FolderID   *string `json:"folderId"`
	FolderPath string  `json:"folderPath"`
	Name       string  `json:"name"`
	Size       int64   `json:"size"`
	MimeType   string  `json:"mimeType"`
	SHA256     string  `json:"sha256"`
	CreatedAt  int64   `json:"createdAt"`
}

type DuplicateGroup struct {
	SHA256           string             `json:"sha256"`
	Size             int64              `json:"size"`
	Count            int                `json:"count"`
	ReclaimableBytes int64              `json:"reclaimableBytes"`
	Files            []StorageFileEntry `json:"files"`
}

type StorageAnalysisResponse struct {
	TotalFiles            int                `json:"totalFiles"`
	TotalBytes            int64              `json:"totalBytes"`
	DuplicateGroupsCount  int                `json:"duplicateGroupsCount"`
	DuplicateFilesCount   int                `json:"duplicateFilesCount"`
	TotalReclaimableBytes int64              `json:"totalReclaimableBytes"`
	LargestFiles          []StorageFileEntry `json:"largestFiles"`
	DuplicateGroups       []DuplicateGroup   `json:"duplicateGroups"`
}

func buildFolderPathMap(folders []db.Folder) map[string]string {
	byID := make(map[string]db.Folder, len(folders))
	for _, f := range folders {
		byID[f.ID] = f
	}
	cache := make(map[string]string, len(folders))
	var resolve func(id string, depth int) string
	resolve = func(id string, depth int) string {
		if depth > 64 {
			return ""
		}
		if p, ok := cache[id]; ok {
			return p
		}
		f, ok := byID[id]
		if !ok {
			return ""
		}
		if f.ParentID == nil || *f.ParentID == "" {
			cache[id] = f.Name
			return f.Name
		}
		parent := resolve(*f.ParentID, depth+1)
		if parent == "" {
			cache[id] = f.Name
			return f.Name
		}
		full := parent + " / " + f.Name
		cache[id] = full
		return full
	}
	for _, f := range folders {
		resolve(f.ID, 0)
	}
	return cache
}

func (s *Server) handleStorageAnalyze(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	files, err := s.repo.ListUserActiveFiles(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "analyse du stockage impossible"})
		return
	}
	folders, err := s.repo.ListAllFolders(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "lecture des dossiers impossible"})
		return
	}
	folderPaths := buildFolderPathMap(folders)

	toEntry := func(f db.FileRecord) StorageFileEntry {
		fp := "Racine"
		if f.FolderID != nil && *f.FolderID != "" {
			if resolved := folderPaths[*f.FolderID]; resolved != "" {
				fp = resolved
			}
		}
		return StorageFileEntry{
			ID:         f.ID,
			FolderID:   f.FolderID,
			FolderPath: fp,
			Name:       f.Name,
			Size:       f.Size,
			MimeType:   f.MimeType,
			SHA256:     f.SHA256,
			CreatedAt:  f.CreatedAt,
		}
	}

	var totalBytes int64
	entries := make([]StorageFileEntry, 0, len(files))
	byHash := make(map[string][]StorageFileEntry)
	for _, f := range files {
		totalBytes += f.Size
		e := toEntry(f)
		entries = append(entries, e)
		if f.Size > 0 && strings.TrimSpace(f.SHA256) != "" {
			byHash[f.SHA256] = append(byHash[f.SHA256], e)
		}
	}

	// Top 25 des plus gros fichiers
	largest := make([]StorageFileEntry, len(entries))
	copy(largest, entries)
	sort.Slice(largest, func(i, j int) bool {
		if largest[i].Size != largest[j].Size {
			return largest[i].Size > largest[j].Size
		}
		return largest[i].CreatedAt > largest[j].CreatedAt
	})
	if len(largest) > 25 {
		largest = largest[:25]
	}

	// Groupes de doublons exacts par SHA-256
	dupGroups := make([]DuplicateGroup, 0)
	var totalReclaimable int64
	var dupFilesCount int
	for hash, grp := range byHash {
		if len(grp) < 2 {
			continue
		}
		sort.Slice(grp, func(i, j int) bool {
			return grp[i].CreatedAt < grp[j].CreatedAt
		})
		reclaimable := int64(len(grp)-1) * grp[0].Size
		totalReclaimable += reclaimable
		dupFilesCount += len(grp) - 1
		dupGroups = append(dupGroups, DuplicateGroup{
			SHA256:           hash,
			Size:             grp[0].Size,
			Count:            len(grp),
			ReclaimableBytes: reclaimable,
			Files:            grp,
		})
	}
	sort.Slice(dupGroups, func(i, j int) bool {
		if dupGroups[i].ReclaimableBytes != dupGroups[j].ReclaimableBytes {
			return dupGroups[i].ReclaimableBytes > dupGroups[j].ReclaimableBytes
		}
		return dupGroups[i].Count > dupGroups[j].Count
	})
	totalDupGroups := len(dupGroups)
	if len(dupGroups) > 50 {
		dupGroups = dupGroups[:50]
	}

	writeJSON(w, http.StatusOK, StorageAnalysisResponse{
		TotalFiles:            len(files),
		TotalBytes:            totalBytes,
		DuplicateGroupsCount:  totalDupGroups,
		DuplicateFilesCount:   dupFilesCount,
		TotalReclaimableBytes: totalReclaimable,
		LargestFiles:          largest,
		DuplicateGroups:       dupGroups,
	})
}
