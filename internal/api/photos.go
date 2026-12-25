package api

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cloud/internal/db"
)

type photoItem struct {
	db.FileRecord
	TakenAt   int64  `json:"takenAt"`
	MediaKind string `json:"mediaKind"` // "image" | "video"
}

var (
	exifCacheMu sync.RWMutex
	exifCache   = make(map[string]int64)
)

// readJPEGExifDate extrait la date EXIF DateTimeOriginal (0x9003) ou DateTime (0x0132)
// depuis les 64 premiers Kio d'un JPEG (100 % stdlib, sans dépendance externe).
func readJPEGExifDate(r io.Reader) int64 {
	buf := make([]byte, 64*1024)
	n, _ := io.ReadFull(r, buf)
	data := buf[:n]
	if len(data) < 12 || data[0] != 0xFF || data[1] != 0xD8 {
		return 0
	}
	pos := 2
	for pos+4 <= len(data) {
		if data[pos] != 0xFF {
			break
		}
		marker := data[pos+1]
		pos += 2
		if marker == 0xDA || marker == 0xD9 {
			break
		}
		if pos+2 > len(data) {
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(data) {
			break
		}
		if marker == 0xE1 && segLen > 8 && bytes.HasPrefix(data[pos+2:pos+segLen], []byte("Exif\x00\x00")) {
			return parseTIFFExifDate(data[pos+8 : pos+segLen])
		}
		pos += segLen
	}
	return 0
}

func parseTIFFExifDate(tiff []byte) int64 {
	if len(tiff) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	if bo.Uint16(tiff[2:4]) != 42 {
		return 0
	}
	ifd0 := int(bo.Uint32(tiff[4:8]))
	var fallback int64
	var exifIFDOffset int
	scanIFD := func(off int) (dateOrig int64, dateMod int64, subIFD int) {
		if off < 0 || off+2 > len(tiff) {
			return 0, 0, 0
		}
		count := int(bo.Uint16(tiff[off : off+2]))
		off += 2
		for i := 0; i < count && off+12 <= len(tiff); i++ {
			tag := bo.Uint16(tiff[off : off+2])
			typ := bo.Uint16(tiff[off+2 : off+4])
			cnt := int(bo.Uint32(tiff[off+4 : off+8]))
			valOff := int(bo.Uint32(tiff[off+8 : off+12]))
			if tag == 0x8769 && typ == 4 {
				subIFD = valOff
			} else if (tag == 0x9003 || tag == 0x0132) && typ == 2 && cnt >= 19 && valOff >= 0 && valOff+19 <= len(tiff) {
				raw := string(tiff[valOff : valOff+19])
				if t, err := time.Parse("2006:01:02 15:04:05", raw); err == nil {
					if tag == 0x9003 {
						dateOrig = t.Unix()
					} else {
						dateMod = t.Unix()
					}
				}
			}
			off += 12
		}
		return
	}
	orig, mod, sub := scanIFD(ifd0)
	if orig > 0 {
		return orig
	}
	fallback = mod
	exifIFDOffset = sub
	if exifIFDOffset > 0 {
		orig2, mod2, _ := scanIFD(exifIFDOffset)
		if orig2 > 0 {
			return orig2
		}
		if fallback == 0 {
			fallback = mod2
		}
	}
	return fallback
}

func (s *Server) resolvePhotoTakenAt(ctx context.Context, f db.FileRecord) int64 {
	if !strings.EqualFold(f.MimeType, "image/jpeg") && !strings.HasSuffix(strings.ToLower(f.Name), ".jpg") && !strings.HasSuffix(strings.ToLower(f.Name), ".jpeg") {
		return f.CreatedAt
	}
	exifCacheMu.RLock()
	cached, ok := exifCache[f.StorageKey]
	exifCacheMu.RUnlock()
	if ok {
		if cached > 0 {
			return cached
		}
		return f.CreatedAt
	}
	var taken int64
	if rc, _, err := s.store.Get(ctx, f.StorageKey); err == nil {
		taken = readJPEGExifDate(rc)
		_ = rc.Close()
	}
	exifCacheMu.Lock()
	if len(exifCache) > 10000 {
		exifCache = make(map[string]int64)
	}
	exifCache[f.StorageKey] = taken
	exifCacheMu.Unlock()
	if taken > 0 {
		return taken
	}
	return f.CreatedAt
}

// GET /api/v1/photos
func (s *Server) handleListPhotos(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx := r.Context()
	kindFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind"))) // "" | "image" | "video"
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 1000 {
			limit = v
		}
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			offset = v
		}
	}

	allFiles, err := s.repo.ListAllActiveFiles(ctx)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "chargement de la galerie impossible"})
		return
	}

	items := make([]photoItem, 0, 64)
	for _, f := range allFiles {
		if f.UserID != u.ID {
			continue
		}
		var kind string
		if strings.HasPrefix(f.MimeType, "image/") && f.MimeType != "image/svg+xml" {
			kind = "image"
		} else if strings.HasPrefix(f.MimeType, "video/") {
			kind = "video"
		} else {
			continue
		}
		if kindFilter != "" && kind != kindFilter {
			continue
		}
		items = append(items, photoItem{
			FileRecord: f,
			TakenAt:    s.resolvePhotoTakenAt(ctx, f),
			MediaKind:  kind,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].TakenAt != items[j].TakenAt {
			return items[i].TakenAt > items[j].TakenAt
		}
		return items[i].CreatedAt > items[j].CreatedAt
	})

	total := len(items)
	if offset >= total {
		items = []photoItem{}
	} else {
		end := offset + limit
		if end > total {
			end = total
		}
		items = items[offset:end]
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"offset": offset,
		"limit":  limit,
	})
}
