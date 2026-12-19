//go:build unix

package api

import (
	"math"
	"syscall"
)

func (s *Server) diskSpace() (totalBytes, freeBytes int64) {
	if s.cfg.DataDir == "" {
		return 0, 0
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(s.cfg.DataDir, &st); err != nil {
		return 0, 0
	}
	bsize := uint64(st.Bsize)
	if bsize == 0 {
		return 0, 0
	}
	total := st.Blocks * bsize
	free := st.Bavail * bsize
	if total > math.MaxInt64 {
		total = math.MaxInt64
	}
	if free > math.MaxInt64 {
		free = math.MaxInt64
	}
	return int64(total), int64(free)
}
