package echo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nandofarias/music-tui/internal/audiotest"
	"github.com/nandofarias/music-tui/internal/library"
)

func fixture(t *testing.T) (library.Album, string) {
	t.Helper()
	root, mount := t.TempDir(), t.TempDir()
	meta := func(title, n string) map[string]string {
		return map[string]string{"title": title, "artist": "Laufey", "album_artist": "Laufey", "album": "Bewitched: The Goddess Edition", "track": n}
	}
	audiotest.Tone(t, filepath.Join(root, "b", "01.flac"), "1", meta("Dreamer", "1"))
	audiotest.Tone(t, filepath.Join(root, "b", "02.flac"), "1", meta("AC/DC?", "2"))
	os.WriteFile(filepath.Join(root, "b", "01.lrc"), []byte("[00:01.00] hi"), 0o644)
	return reload(t, root), mount
}

func reload(t *testing.T, root string) library.Album {
	t.Helper()
	tracks, err := library.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return library.Albums(root, tracks)[0]
}

func scan(t *testing.T, mount string) Device {
	t.Helper()
	d, err := Scan(mount)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return strings.Join(out, "|")
}

func TestSyncCopiesAnAlbumWithSafeNames(t *testing.T) {
	a, mount := fixture(t)
	if s, n := scan(t, mount).Compare(a); s != Missing || n != 2 {
		t.Fatalf("status %v %d", s, n)
	}
	var last Progress
	if err := Sync(context.Background(), mount, a, true, func(p Progress) { last = p }); err != nil {
		t.Fatal(err)
	}
	if got := names(t, mount); got != "Laufey - Bewitched - The Goddess Edition" {
		t.Fatalf("folders %q", got)
	}
	if got := names(t, filepath.Join(mount, "Laufey - Bewitched - The Goddess Edition")); got != "01 - Dreamer.flac|01 - Dreamer.lrc|02 - AC-DC.flac" {
		t.Fatalf("files %q", got)
	}
	if last.Done != last.Total || last.Total == 0 {
		t.Fatalf("progress %+v", last)
	}
	if s, _ := scan(t, mount).Compare(a); s != Synced {
		t.Fatalf("status %v", s)
	}
}

func TestSyncReplacesAFolderWithAnotherName(t *testing.T) {
	a, mount := fixture(t)
	old := filepath.Join(mount, "Laufey - Bewitched")
	defer func() {
		if err := Sync(context.Background(), mount, a, false, func(Progress) {}); !errors.Is(err, ErrExists) {
			t.Fatalf("replaced without a yes: %v", err)
		}
	}()
	audiotest.Tone(t, filepath.Join(old, "09 - Gone.flac"), "1", map[string]string{"title": "Gone", "artist": "Laufey", "album_artist": "Laufey", "album": a.Name, "track": "9"})
	d := scan(t, mount)
	if s, _ := d.Compare(a); s != Changed {
		t.Fatalf("status %v", s)
	}
	if d.Extra(a) != 1 {
		t.Fatalf("extra %d", d.Extra(a))
	}
	if err := Sync(context.Background(), mount, a, true, func(Progress) {}); err != nil {
		t.Fatal(err)
	}
	if got := names(t, mount); got != "Laufey - Bewitched - The Goddess Edition" {
		t.Fatalf("folders %q", got)
	}
}

func TestAStoppedSyncKeepsTheOldCopy(t *testing.T) {
	a, mount := fixture(t)
	if err := Sync(context.Background(), mount, a, true, func(Progress) {}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	err := Sync(ctx, mount, a, true, func(p Progress) {
		if p.Done > p.Total/2 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if got := names(t, mount); got != "Laufey - Bewitched - The Goddess Edition" {
		t.Fatalf("folders %q", got)
	}
	if s, _ := scan(t, mount).Compare(a); s != Synced {
		t.Fatalf("status %v", s)
	}
}

func TestRecoverFinishesOrUndoesASwap(t *testing.T) {
	mount := t.TempDir()
	for _, d := range []string{newPrefix + "x", oldPrefix + "Lost", oldPrefix + "Done", "Done"} {
		os.MkdirAll(filepath.Join(mount, d), 0o755)
	}
	if err := Recover(mount); err != nil {
		t.Fatal(err)
	}
	if got := names(t, mount); got != "Done|Lost" {
		t.Fatalf("folders %q", got)
	}
}

func TestDeleteStaysInsideTheMount(t *testing.T) {
	root := t.TempDir()
	mount := filepath.Join(root, "echo")
	os.MkdirAll(filepath.Join(mount, "a", "b"), 0o755)
	for _, p := range []string{mount, root, filepath.Join(mount, "a", "b"), filepath.Join(mount, "..")} {
		if err := Delete(mount, Folder{Path: p}); err == nil {
			t.Fatalf("deleted %s", p)
		}
	}
	if err := Delete(mount, Folder{Path: filepath.Join(mount, "a")}); err != nil {
		t.Fatal(err)
	}
}

func TestSyncNeedsTheDevice(t *testing.T) {
	err := Sync(context.Background(), filepath.Join(t.TempDir(), "gone"), library.Album{}, false, func(Progress) {})
	if !errors.Is(err, ErrNotMounted) {
		t.Fatalf("err %v", err)
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{"AC/DC": "AC-DC", "Who?": "Who", "a: b": "a - b", "...": "Unknown", "end. ": "end", "Mgła": "Mgła"} {
		if got := Clean(in); got != want {
			t.Fatalf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}
