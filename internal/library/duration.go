package library

import (
	"context"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func duration(path string, f *os.File) time.Duration {
	if strings.HasSuffix(strings.ToLower(path), ".flac") {
		return flacDuration(f)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
	if err != nil {
		return 0
	}
	s, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0
	}
	return time.Duration(s * float64(time.Second))
}

func flacDuration(r io.ReaderAt) time.Duration {
	head := make([]byte, 26)
	if _, err := r.ReadAt(head, 0); err != nil || string(head[:4]) != "fLaC" {
		return 0
	}
	bits := binary.BigEndian.Uint64(head[18:26])
	rate := bits >> 44
	samples := bits & (1<<36 - 1)
	if rate == 0 {
		return 0
	}
	return time.Duration(float64(samples) / float64(rate) * float64(time.Second))
}
