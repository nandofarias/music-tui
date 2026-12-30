package sync

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nandofarias/music-tui/internal/library"
)

const DefaultMount = "/Volumes/ECHO MINI"

func IsMounted() bool {
	_, err := os.Stat(DefaultMount)
	return err == nil
}

func SyncAlbum(artistName string, album library.Album, onProgress func(current, total int, name string)) error {
	dest := filepath.Join(DefaultMount, artistName+" - "+album.Name)

	os.RemoveAll(dest)
	if err := os.MkdirAll(dest, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	tracks := make([]library.Track, len(album.Tracks))
	copy(tracks, album.Tracks)
	sort.Slice(tracks, func(i, j int) bool {
		return tracks[i].Track < tracks[j].Track
	})

	for i, t := range tracks {
		if onProgress != nil {
			onProgress(i+1, len(tracks), t.Name)
		}

		baseName := fmt.Sprintf("%02d - %s", t.Track, sanitize(t.Title))
		destFile := filepath.Join(dest, baseName+"."+t.Format)
		if err := copyFile(t.Path, destFile); err != nil {
			return fmt.Errorf("failed to copy %s: %w", t.Name, err)
		}

		// Copy .lrc lyrics file if it exists
		lrcSrc := strings.TrimSuffix(t.Path, filepath.Ext(t.Path)) + ".lrc"
		if _, err := os.Stat(lrcSrc); err == nil {
			lrcDest := filepath.Join(dest, baseName+".lrc")
			copyFile(lrcSrc, lrcDest)
		}
	}

	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}

func sanitize(name string) any {
	replacer := strings.NewReplacer(
		"/", "-",
		"\\", "-",
		":", "-",
		"*", "",
		"?", "",
		"\"", "",
		"<", "",
		">", "",
		"|", "",
	)
	return replacer.Replace(name)
}
