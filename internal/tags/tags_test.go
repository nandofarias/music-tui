package tags

import (
	"path/filepath"
	"testing"

	"github.com/nandofarias/music-tui/internal/audiotest"
	"github.com/nandofarias/music-tui/internal/library"
)

func TestWriteChangesOnlyTheGivenFields(t *testing.T) {
	audiotest.Need(t, "metaflac", "ffprobe")
	for _, ext := range []string{"flac", "mp3", "m4a"} {
		t.Run(ext, func(t *testing.T) {
			path := audiotest.Tone(t, filepath.Join(t.TempDir(), "a."+ext), "1", map[string]string{"title": "Old", "artist": "Keep", "album": "Before"})
			if ext == "flac" {
				audiotest.AddCover(t, path)
			}
			err := Write(path, map[Field]string{Title: "Mgła = ż", AlbumArtist: "Mgła", Album: "", Year: "2012", Number: "7"})
			if err != nil {
				t.Fatal(err)
			}
			got := library.Read(path)
			if got.Title != "Mgła = ż" || got.Artist != "Keep" || got.AlbumArtist != "Mgła" || got.Album != "" || got.Year != "2012" || got.Number != 7 {
				t.Fatalf("got %+v", got)
			}
			if ext == "flac" && !got.Cover {
				t.Fatal("the cover is gone")
			}
			if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".*")); len(left) > 0 {
				t.Fatalf("left %v", left)
			}
		})
	}
}

func TestWriteReportsTheToolError(t *testing.T) {
	audiotest.Need(t, "metaflac")
	if err := Write(filepath.Join(t.TempDir(), "gone.flac"), map[Field]string{Title: "x"}); err == nil {
		t.Fatal("want an error")
	}
	if err := Write("a.wav", map[Field]string{Title: "x"}); err == nil {
		t.Fatal("want an error")
	}
}
