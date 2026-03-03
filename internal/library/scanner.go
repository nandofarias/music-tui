package library

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/dhowden/tag"
)

type Track struct {
	Path        string
	Name        string
	Format      string // "flac" or "mp3"
	Title       string
	Artist      string
	AlbumArtist string
	Album       string
	Track       int
	Year        int
}

func Scan(root string) ([]Track, error) {
	var tracks []Track

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".flac" && ext != ".mp3" {
			return nil
		}
		t := Track{
			Path:   path,
			Name:   info.Name(),
			Format: ext[1:], //remove the dot
		}

		if f, err := os.Open(path); err == nil {
			defer f.Close()
			if m, err := tag.ReadFrom(f); err == nil {
				t.Title = m.Title()
				t.Artist = m.Artist()
				t.AlbumArtist = m.AlbumArtist()
				t.Album = m.Album()
				t.Track, _ = m.Track()
				t.Year = m.Year()
			}
		}
		tracks = append(tracks, t)
		return nil
	})

	return tracks, err
}
