package ui

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nandofarias/music-tui/internal/download"
	"github.com/nandofarias/music-tui/internal/echo"
	"github.com/nandofarias/music-tui/internal/library"
)

func trashRig(t *testing.T, files ...string) (*rig, string, *[]string) {
	t.Helper()
	root := t.TempDir()
	for _, f := range files {
		p := filepath.Join(root, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o644)
	}
	tracks, err := library.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t, library.Albums(root, tracks), echo.Device{})
	r.m.opts.Config.Library = root
	var calls []string
	r.m.opts.Trash = func(paths ...string) error {
		for _, p := range paths {
			rel, _ := filepath.Rel(root, p)
			calls = append(calls, rel)
			os.RemoveAll(p)
		}
		return nil
	}
	return r, root, &calls
}

func TestDeleteATrackKeepsTheAlbumOpenAndTheQueueRight(t *testing.T) {
	r, _, calls := trashRig(t, "a/1.flac", "a/1.lrc", "a/2.flac", "a/3.flac", "b/1.flac")
	r.keys("p", "enter", "x")
	r.sees("move 1 to the Trash? y/N")
	r.keys("n")
	if len(*calls) != 0 {
		t.Fatal("deleted without a yes")
	}
	r.p.calls = nil
	r.keys("x", "y")
	if !reflect.DeepEqual(*calls, []string{"a/1.flac", "a/1.lrc"}) {
		t.Fatalf("trashed %q", *calls)
	}
	r.called("remove 0")
	if len(r.m.queue) != 2 || len(r.m.visibleTracks()) != 2 {
		t.Fatalf("queue %d, tracks %d", len(r.m.queue), len(r.m.visibleTracks()))
	}
	r.sees("moved 1 to the Trash")
}

func TestDeleteAnAlbumTakesItsFolderAndStopsIt(t *testing.T) {
	r, root, calls := trashRig(t, "a/1.flac", "a/2.flac", "a/cover.jpg", "b/1.flac")
	r.keys("p", "x", "y")
	if !reflect.DeepEqual(*calls, []string{"a"}) {
		t.Fatalf("trashed %q", *calls)
	}
	if len(r.m.queue) != 0 || r.p.state.Playing || len(r.m.albums) != 1 {
		t.Fatalf("queue %d, albums %d", len(r.m.queue), len(r.m.albums))
	}
	if _, err := os.Stat(filepath.Join(root, "b", "1.flac")); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyTheAlbumsOwnFilesGoWhenTheFolderHoldsMore(t *testing.T) {
	root := t.TempDir()
	mk := func(p string) library.Track {
		p = filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
		return library.Track{Path: p}
	}
	loose, one := mk("loose.flac"), mk("a/1.flac")
	if got := trashPaths(root, []library.Track{loose}); !reflect.DeepEqual(got, []string{loose.Path}) {
		t.Fatalf("got %q", got)
	}
	mk("a/other.flac")
	if got := trashPaths(root, []library.Track{one}); !reflect.DeepEqual(got, []string{one.Path}) {
		t.Fatalf("got %q", got)
	}
	parent := mk("c/1.flac")
	mk("c/disc 2/1.flac")
	if got := trashPaths(root, []library.Track{parent}); !reflect.DeepEqual(got, []string{parent.Path}) {
		t.Fatalf("got %q", got)
	}
}

func TestAFailedDeleteKeepsTheQueue(t *testing.T) {
	r, _, _ := trashRig(t, "a/1.flac", "a/2.flac")
	r.m.opts.Trash = func(...string) error { return errors.New("no permission") }
	r.keys("p", "x", "y")
	r.sees("could not delete a: no permission")
	if len(r.m.queue) != 2 || len(r.m.albums) != 1 {
		t.Fatalf("queue %d, albums %d", len(r.m.queue), len(r.m.albums))
	}
	r.d.jobs = []download.Snapshot{{ID: 1, Request: download.Request{Query: "a"}, Phase: download.Downloading}}
	r.keys("x")
	r.sees("it is still downloading")
}
