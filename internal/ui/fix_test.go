package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nandofarias/music-tui/internal/audiotest"
	"github.com/nandofarias/music-tui/internal/catalog"
	"github.com/nandofarias/music-tui/internal/echo"
	"github.com/nandofarias/music-tui/internal/library"
	"github.com/nandofarias/music-tui/internal/repair"
)

type fakeCatalog struct {
	list []catalog.Edition
	err  error
}

func (c fakeCatalog) Find(context.Context, string, string) ([]catalog.Edition, error) {
	return c.list, c.err
}

func fixRig(t *testing.T) (*rig, string) {
	t.Helper()
	audiotest.Need(t, "metaflac")
	root := t.TempDir()
	for n, title := range []string{"", "one", "three", "two"} {
		if n > 0 {
			audiotest.Tone(t, filepath.Join(root, "sad", fmt.Sprintf("0%d - %s.flac", n, title)), fmt.Sprint(n+4), map[string]string{"title": title, "artist": "Olivia", "album": "sad", "track": fmt.Sprint(n)})
		}
	}
	tracks, err := library.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(t, library.Albums(root, tracks), echo.Device{})
	r.m.opts.Config.Library = root
	song := func(n int, title string, s int) catalog.Song {
		return catalog.Song{Number: n, Title: title, Duration: time.Duration(s) * time.Second}
	}
	songs := []catalog.Song{song(1, "one", 5), song(2, "two", 7), song(3, "three", 6)}
	r.m.opts.Catalog = fakeCatalog{list: []catalog.Edition{{Source: "Deezer", Title: "sad", Artist: "Olivia", Year: "2026", Songs: songs},
		{Source: "Deezer", Title: "sad (Deluxe)", Artist: "Olivia", Songs: append(songs[:3:3], song(4, "four", 9))}}}
	r.m.opts.Repair = repair.Tools{
		Trash:  func(...string) error { return errors.New("not here") },
		Fetch:  func(context.Context, string, catalog.Song, string) (string, error) { return "", errors.New("offline") },
		Lyrics: func(context.Context, string, string, time.Duration) (string, error) { return "", nil },
	}
	return r, root
}

func TestFixReviewThenApply(t *testing.T) {
	r, root := fixRig(t)
	r.keys("p", ">", "F")
	r.sees("Fix  sad", "3 official tracks", "edition 1 of 2", "was 3", "look for lyrics")
	r.keys("c")
	r.sees("sad (Deluxe)", "missing: download it")
	r.keys("esc")
	r.sees("nothing changed")
	if _, err := os.Stat(filepath.Join(root, "sad", "02 - three.flac")); err != nil {
		t.Fatal("esc changed files")
	}
	r.p.calls = nil
	r.m.resume = 2 * time.Second
	r.keys("F", "enter")
	r.sees("sad: fixed 3 tracks")
	for _, n := range []string{"01 - one", "02 - two", "03 - three"} {
		if _, err := os.Stat(filepath.Join(root, "sad", n+".flac")); err != nil {
			t.Fatal(err)
		}
	}
	r.called("load 3 1 2s")
	if got := filepath.Base(r.m.queue[1].Path); got != "03 - three.flac" {
		t.Fatalf("the queue plays %s", got)
	}
	if r.m.albums[0].ToFix() != 0 {
		t.Fatal("still to fix")
	}
}

func TestFixSkipsALineAndReportsProblems(t *testing.T) {
	r, root := fixRig(t)
	r.keys("F", "c", "j", " ", "enter")
	r.sees("fixed 2 tracks", "1 problem", "four: offline")
	if _, err := os.Stat(filepath.Join(root, "sad", "03 - two.flac")); err != nil {
		t.Fatal("a skipped line changed")
	}
	r.keys("esc")
	r.sees("1 Library (1)", "Album")
}

func TestFixSaysWhyItCannot(t *testing.T) {
	r, _ := fixRig(t)
	r.m.opts.Catalog = fakeCatalog{err: catalog.ErrNotFound}
	r.keys("F")
	r.sees("no official track list found")
	r.keys("esc")
	r.m.opts.Catalog = fakeCatalog{list: []catalog.Edition{{Title: "sad", Artist: "Olivia", Songs: []catalog.Song{{Number: 1, Title: "x"}, {Number: 2, Title: "y"}, {Number: 3, Title: "z"}}}}}
	r.keys("F")
	r.sees("the official album has other songs")
	r.keys("esc")
	r.m.fixer.dir = r.m.albums[0].Dir
	for key, want := range map[string]string{"F": "one fix at a time", "e": "it is being fixed", "x": "it is being fixed"} {
		r.keys(key)
		r.sees(want)
	}
}

func TestAPausedQueueStaysPausedAfterAFix(t *testing.T) {
	r, _ := fixRig(t)
	r.keys("p", " ")
	r.p.calls = nil
	r.m.requeue(repair.Result{Moved: map[string]string{r.m.queue[0].Path: "/new.flac"}})
	if r.m.live || r.m.queue[0].Path != "/new.flac" {
		t.Fatalf("live %v", r.m.live)
	}
	r.keys(" ")
	r.called("load 3 0 0s")
}

func TestFixFitsEverySize(t *testing.T) {
	r, _ := fixRig(t)
	r.keys("F", "c")
	for _, size := range [][2]int{{200, 60}, {120, 30}, {80, 24}, {60, 20}, {40, 12}} {
		r.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		lines := strings.Split(r.m.View(), "\n")
		if len(lines) != size[1] {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, l := range lines {
			if ansi.StringWidth(l) > size[0] {
				t.Errorf("%v: %q", size, ansi.Strip(l))
			}
		}
	}
}
