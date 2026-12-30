package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nandofarias/music-tui/internal/audiotest"
)

func TestScanReadsTagsDurationCoverAndLyrics(t *testing.T) {
	root := t.TempDir()
	path := audiotest.Tone(t, filepath.Join(root, "Mgla", "01 - One.flac"), "2", map[string]string{
		"title": "One", "artist": "Mgła, Guest", "album_artist": "Mgła", "album": "Hearts", "date": "20181023", "track": "1"})
	audiotest.AddCover(t, path)
	os.WriteFile(filepath.Join(root, "Mgla", "01 - One.lrc"), []byte("[00:01.00] hi"), 0o644)
	os.WriteFile(filepath.Join(root, "Mgla", "._01 - One.flac"), []byte("junk"), 0o644)
	tracks, err := Scan(root)
	if err != nil || len(tracks) != 1 {
		t.Fatalf("got %d tracks, err %v", len(tracks), err)
	}
	got := tracks[0]
	if got.Title != "One" || got.AlbumArtist != "Mgła" || got.Year != "2018" || got.Number != 1 || !got.Cover || got.Lyrics == "" {
		t.Fatalf("bad track %+v", got)
	}
	if got.Duration.Round(time.Second) != 2*time.Second {
		t.Fatalf("duration %v", got.Duration)
	}
	if len(Picture(path)) == 0 {
		t.Fatal("no picture")
	}
}

func TestAGuestOrAnUntaggedTrackDoesNotSplitAnAlbum(t *testing.T) {
	albums := Albums("/m", []Track{
		{Path: "/m/olivia/02.flac", Artist: "Olivia Rodrigo", Album: "sad", Title: "b", Number: 2},
		{Path: "/m/olivia/01.flac", Artist: "Olivia Rodrigo", Album: "sad", Title: "a", Number: 1},
		{Path: "/m/olivia/03.flac", Artist: "Olivia Rodrigo, Robert Smith", Album: "sad", Title: "c", Number: 3},
		{Path: "/m/olivia/04.flac", Artist: "Revive Music", Title: "Music Mix 2026", Number: 4},
	})
	if len(albums) != 1 {
		t.Fatalf("got %d albums", len(albums))
	}
	a := albums[0]
	if a.Artist != "Olivia Rodrigo" || a.Name != "sad" || len(a.Tracks) != 4 || a.Tracks[0].Title != "a" {
		t.Fatalf("bad album %+v", a)
	}
	if a.ToFix() != 4 {
		t.Fatalf("to fix = %d", a.ToFix())
	}
}

func TestLooseFilesGroupByArtistAndAlbum(t *testing.T) {
	albums := Albums("/m", []Track{
		{Path: "/m/a.flac", Artist: "Laufey", Title: "a"},
		{Path: "/m/b.flac", Artist: "Hillsong", Title: "b"},
	})
	if len(albums) != 2 || albums[0].Artist != "Hillsong" || albums[0].Name != "No album" {
		t.Fatalf("bad albums %+v", albums)
	}
}

func TestScanReportsAMissingFolder(t *testing.T) {
	if _, err := Scan(filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Fatal("want an error")
	}
}
