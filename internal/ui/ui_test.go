package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/nandofarias/music-tui/internal/audiotest"
	"github.com/nandofarias/music-tui/internal/download"
	"github.com/nandofarias/music-tui/internal/echo"
	"github.com/nandofarias/music-tui/internal/library"
	"github.com/nandofarias/music-tui/internal/player"
	"github.com/nandofarias/music-tui/internal/store"
)

type fakePlayer struct {
	calls []string
	state player.State
}

func (p *fakePlayer) log(f string, a ...any) error {
	p.calls = append(p.calls, fmt.Sprintf(f, a...))
	return nil
}
func (p *fakePlayer) Load(paths []string, i int, from time.Duration) error {
	p.state.Playing, p.state.Paused, p.state.Index, p.state.Position = true, false, i, from
	return p.log("load %d %d %v", len(paths), i, from)
}
func (p *fakePlayer) Append(path string) error   { return p.log("append %s", filepath.Base(path)) }
func (p *fakePlayer) Remove(i int) error         { return p.log("remove %d", i) }
func (p *fakePlayer) Move(a, b int) error        { return p.log("move %d %d", a, b) }
func (p *fakePlayer) Jump(i int) error           { p.state.Index = i; return p.log("jump %d", i) }
func (p *fakePlayer) Pause(on bool) error        { p.state.Paused = on; return p.log("pause %v", on) }
func (p *fakePlayer) Seek(d time.Duration) error { return p.log("seek %v", d) }
func (p *fakePlayer) Restart() error             { return p.log("restart") }
func (p *fakePlayer) SetVolume(v int) error      { p.state.Volume = v; return nil }
func (p *fakePlayer) Stop() error                { p.state.Playing = false; return p.log("stop") }
func (p *fakePlayer) State() player.State        { return p.state }
func (p *fakePlayer) Changes() <-chan struct{}   { return nil }
func (p *fakePlayer) Close()                     {}

type fakeDownloads struct {
	calls []string
	jobs  []download.Snapshot
}

func (d *fakeDownloads) Add(r download.Request) int {
	d.jobs = append([]download.Snapshot{{ID: len(d.jobs) + 1, Request: r, Phase: download.Searching}}, d.jobs...)
	return len(d.jobs)
}
func (d *fakeDownloads) log(f string, a ...any)    { d.calls = append(d.calls, fmt.Sprintf(f, a...)) }
func (d *fakeDownloads) Choose(id, n int)          { d.log("choose %d %d", id, n) }
func (d *fakeDownloads) Stop(id int)               { d.log("stop %d", id) }
func (d *fakeDownloads) Retry(id int)              { d.log("retry %d", id) }
func (d *fakeDownloads) Remove(id int)             { d.log("remove %d", id) }
func (d *fakeDownloads) Jobs() []download.Snapshot { return slices.Clone(d.jobs) }
func (d *fakeDownloads) Active() int {
	n := 0
	for _, j := range d.jobs {
		if j.Phase.Active() {
			n++
		}
	}
	return n
}
func (d *fakeDownloads) Changes() <-chan struct{} { return nil }
func (d *fakeDownloads) Close()                   {}

type rig struct {
	t    *testing.T
	m    Model
	p    *fakePlayer
	d    *fakeDownloads
	quit bool
}

func track(dir, artist, album, title string, n int) library.Track {
	return library.Track{Path: fmt.Sprintf("/m/%s/%02d.flac", dir, n), Format: "flac", Size: 30 << 20, Title: title, Artist: artist, AlbumArtist: artist,
		Album: album, Year: "2024", Number: n, Duration: 3 * time.Minute}
}

func sample() []library.Album {
	return library.Albums("/m", []library.Track{
		track("b", "Laufey", "Bewitched", "Dreamer", 1), track("b", "Laufey", "Bewitched", "Second Best", 2), track("b", "Laufey", "Bewitched", "Haunted 🎧 (日本語 version)", 3),
		track("h", "Mgła", "With Hearts Toward None", "With Hearts Toward None I", 1),
		{Path: "/m/o/01.flac", Artist: "Olivia Rodrigo", Album: "sad", Title: "drop dead", Number: 1},
	})
}

func newRig(t *testing.T, albums []library.Album, dev echo.Device) *rig {
	t.Helper()
	r := &rig{t: t, p: &fakePlayer{state: player.State{Index: -1, Volume: 100}}, d: &fakeDownloads{}}
	r.m = New(Options{Config: store.Config{Library: "/m", Echo: "/echo"}, State: store.State{Volume: 100}, Player: r.p, Downloads: r.d, Frozen: true,
		StatePath: filepath.Join(t.TempDir(), "state.json")})
	r.send(tea.WindowSizeMsg{Width: 140, Height: 40})
	r.send(scannedMsg{albums: albums})
	r.send(deviceMsg{device: dev})
	return r
}

func (r *rig) send(msg tea.Msg) {
	r.t.Helper()
	next, cmd := r.m.Update(msg)
	r.m = next.(Model)
	r.run(cmd)
}

func (r *rig) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			r.run(c)
		}
	case tea.QuitMsg:
		r.quit = true
	default:
		r.send(msg)
	}
}

func (r *rig) keys(list ...string) *rig {
	r.t.Helper()
	special := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"shift+up": tea.KeyShiftUp, "shift+down": tea.KeyShiftDown, "backspace": tea.KeyBackspace, "ctrl+u": tea.KeyCtrlU}
	for _, k := range list {
		if t, ok := special[k]; ok {
			r.send(tea.KeyMsg{Type: t})
		} else if k == " " {
			r.send(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})
		} else {
			r.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
		}
	}
	return r
}

func (r *rig) sees(want ...string) {
	r.t.Helper()
	view := ansi.Strip(r.m.View())
	for _, w := range want {
		if !strings.Contains(view, w) {
			r.t.Fatalf("no %q in:\n%s", w, view)
		}
	}
}

func (r *rig) called(want ...string) {
	r.t.Helper()
	if !reflect.DeepEqual(r.p.calls, want) {
		r.t.Fatalf("player calls %q, want %q", r.p.calls, want)
	}
}

func device(folders ...echo.Folder) echo.Device {
	return echo.Device{Mounted: true, Mount: "/echo", Free: 2 << 30, Total: 7 << 30, Folders: folders}
}

func TestLibraryShowsWhatEachAlbumNeeds(t *testing.T) {
	a := sample()
	r := newRig(t, a, device(echo.Folder{Name: "x", Path: "/echo/x", Artist: "Laufey", Album: "Bewitched", Tracks: a[0].Tracks}))
	r.sees("1 Library (3)", "Bewitched", "synced", "missing", "1 to fix", "4 Echo Mini (1) ●2", "2.0 GB free")
}

func TestPlayAnAlbumAndTheRestOfTheControls(t *testing.T) {
	r := newRig(t, sample(), device())
	r.keys("p", ">", " ", "left", "<")
	r.called("load 3 0 0s", "jump 1", "pause false", "pause true", "seek -5s", "jump 0", "pause false")
	r.sees("Dreamer", "next: Second Best")
}

func TestPlayFromATrackAndQueueMore(t *testing.T) {
	r := newRig(t, sample(), device())
	r.keys("enter", "j", "enter", "esc", "j", "a", "2", "G", "shift+up", "x")
	r.called("load 3 1 0s", "append 01.flac", "move 3 2", "remove 2")
	if len(r.m.queue) != 3 || r.m.at != 1 {
		t.Fatalf("queue %d at %d", len(r.m.queue), r.m.at)
	}
}

func TestTheEndOfTheQueueRewindsIt(t *testing.T) {
	r := newRig(t, sample(), device())
	r.keys("p", ">", ">")
	r.p.state = player.State{Index: -1, Volume: 100}
	r.m.gotPlayer()
	if r.m.live || r.m.at != 0 {
		t.Fatalf("live %v at %d", r.m.live, r.m.at)
	}
	r.p.calls = nil
	r.keys(" ")
	r.called("load 3 0 0s")
}

func TestTheQueueComesBackWhereItWas(t *testing.T) {
	r := newRig(t, nil, device())
	r.m.scanned = false
	r.m.opts.State = store.State{Queue: []string{"/gone", "/m/b/01.flac", "/m/b/02.flac"}, Index: 2, Position: time.Minute, Volume: 60}
	r.m.Close()
	if got := store.LoadState(r.m.opts.StatePath); len(got.Queue) != 3 {
		t.Fatalf("an early quit lost the queue: %+v", got)
	}
	r.send(scannedMsg{albums: sample()})
	r.keys(" ")
	r.called("load 2 1 1m0s")
}

func TestFilterIgnoresAccentsAndSearchesTracks(t *testing.T) {
	r := newRig(t, sample(), device())
	r.keys("/", "m", "g", "l", "a")
	if l := r.m.visibleAlbums(); len(l) != 1 || l[0].Artist != "Mgła" {
		t.Fatalf("got %d", len(l))
	}
	r.keys("esc", "/", "h", "a", "u", "n", "t", "enter", "enter")
	r.sees("‹ Bewitched", "Second Best")
	r.keys("esc")
	r.sees("With Hearts")
}

func TestQuestionsNeedAYes(t *testing.T) {
	a := sample()
	other := track("z", "Laufey", "Bewitched", "Gone", 9)
	r := newRig(t, a, device(echo.Folder{Name: "Laufey - Bewitched", Path: "/echo/x", Artist: "Laufey", Album: "Bewitched", Tracks: []library.Track{other}}))
	r.keys("s")
	r.sees("replace Laufey - Bewitched on the Echo Mini? 1 track there not in your copy will be deleted. y/N")
	r.keys("n")
	if r.m.syncer.active() {
		t.Fatal("it synced")
	}
	r.keys("4", "x")
	r.sees("delete Laufey - Bewitched from the Echo Mini")
	r.keys("esc")
	r.sees("cancelled")
}

func TestSyncSaysWhyItCannot(t *testing.T) {
	r := newRig(t, sample(), echo.Device{})
	r.keys("s")
	r.sees("the Echo Mini is not connected")
	full := device()
	full.Free = 1 << 20
	r.send(deviceMsg{device: full})
	r.keys("s")
	r.sees("not enough space")
}

func TestEject(t *testing.T) {
	r := newRig(t, sample(), device())
	var calls []string
	var result error
	r.m.opts.Eject = func(mount string) error { calls = append(calls, mount); return result }
	r.m.devLoading = true
	r.keys("E")
	r.sees("still reading the Echo Mini")
	r.m.devLoading = false
	r.m.syncer.running = true
	r.keys("E")
	r.sees("a sync is running")
	r.m.syncer.running = false
	if len(calls) != 0 {
		t.Fatal("ejected while busy")
	}
	result = errors.New("in use")
	r.keys("E")
	r.sees("could not eject the Echo Mini: in use", "2.0 GB free")
	result = nil
	r.keys("E")
	r.sees("safe to unplug the Echo Mini", "no Echo Mini")
	r.keys("E")
	r.sees("the Echo Mini is not connected")
	if !reflect.DeepEqual(calls, []string{"/echo", "/echo"}) {
		t.Fatalf("calls %q", calls)
	}
}

func TestDownloadFlow(t *testing.T) {
	r := newRig(t, sample(), device())
	r.keys("n", "L", "q", " ", "2", "tab", "enter")
	if len(r.d.jobs) != 1 || r.d.jobs[0].Request != (download.Request{Query: "Lq 2", Song: true}) || r.m.tab != Downloads {
		t.Fatalf("jobs %+v", r.d.jobs)
	}
	r.d.jobs[0].Phase = download.Choosing
	r.d.jobs[0].Choices = []download.Choice{{Number: 1, Text: "one"}, {Number: 2, Text: "two"}}
	r.m.gotDownloads()
	r.keys("j", "enter")
	if !reflect.DeepEqual(r.d.calls, []string{"choose 1 2"}) {
		t.Fatalf("calls %q", r.d.calls)
	}
	r.keys("q")
	r.sees("stop 1 download and quit? y/N")
	r.keys("y")
	if !r.quit {
		t.Fatal("did not quit")
	}
}

func TestTagsAreWrittenOnlyOnEnter(t *testing.T) {
	audiotest.Need(t, "metaflac")
	root := t.TempDir()
	for i, artist := range []string{"Olivia", "Olivia, Robert"} {
		audiotest.Tone(t, filepath.Join(root, "o", fmt.Sprintf("0%d.flac", i+1)), "1", map[string]string{"title": "a", "artist": artist, "album": "sad", "track": fmt.Sprint(i + 1)})
	}
	load := func() []library.Album {
		tracks, err := library.Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		return library.Albums(root, tracks)
	}
	r := newRig(t, load(), echo.Device{})
	r.m.opts.Config.Library = root
	r.keys("e")
	r.sees("Edit album", "changes 2 tracks", "enter writes 2 files")
	r.keys("j", "k", "ł", "tab", "esc")
	if load()[0].ToFix() != 2 {
		t.Fatal("esc wrote tags")
	}
	r.keys("e", "enter")
	r.sees("saved the tags of 2 tracks")
	if a := load(); len(a) != 1 || a[0].ToFix() != 0 || a[0].Tracks[1].Artist != "Olivia, Robert" {
		t.Fatalf("got %+v", a)
	}
	r.keys("enter", "e", "j", "k", "ł", "enter")
	if got := r.m.albums[0].Tracks[0].Title; got != "ajkł" {
		t.Fatalf("title %q", got)
	}
	r.keys("e", "tab", "tab", "tab", "tab", "x", "enter")
	r.sees("the year needs four digits")
}

func TestSyncFromTheKeyToTheDevice(t *testing.T) {
	root, mount := t.TempDir(), t.TempDir()
	audiotest.Tone(t, filepath.Join(root, "o", "01.flac"), "1", map[string]string{"title": "a", "artist": "Olivia", "album_artist": "Olivia", "album": "sad", "track": "1"})
	tracks, _ := library.Scan(root)
	dev, _ := echo.Scan(mount)
	r := newRig(t, library.Albums(root, tracks), dev)
	r.m.opts.Config.Echo = mount
	r.keys("s")
	r.m.syncer.drain()
	r.run(r.m.gotSync())
	r.sees("sad is on the Echo Mini", "synced")
	if _, err := os.Stat(filepath.Join(mount, "Olivia - sad", "01 - a.flac")); err != nil {
		t.Fatal(err)
	}
}

func TestEveryScreenFitsEverySize(t *testing.T) {
	old := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
	for _, profile := range []termenv.Profile{termenv.Ascii, termenv.TrueColor} {
		lipgloss.SetColorProfile(profile)
		r := newRig(t, sample(), device(echo.Folder{Name: "x", Path: "/echo/x", Artist: "Laufey", Album: "Bewitched", Tracks: sample()[0].Tracks}))
		r.d.jobs = []download.Snapshot{
			{ID: 2, Request: download.Request{Query: strings.Repeat("long query ", 9)}, Phase: download.Downloading, Item: 3, Items: 12, Percent: 40, Log: []string{strings.Repeat("log ", 90)}},
			{ID: 1, Request: download.Request{Query: "b"}, Phase: download.Choosing, Choices: []download.Choice{{Number: 1, Text: strings.Repeat("choice ", 40)}}},
		}
		r.m.gotDownloads()
		r.keys("p")
		screens := map[string][]string{"albums": {"1", "esc"}, "tracks": {"1", "esc", "enter"}, "playing": {"2"}, "downloads": {"3"}, "pick": {"3", "G", "enter"}, "echo": {"4"},
			"edit": {"1", "e"}, "fetch": {"n"}, "help": {"?"}, "ask": {"4", "G", "x"}, "filter": {"1", "/", "z", "z"}}
		for name, keys := range screens {
			for _, size := range [][2]int{{200, 60}, {150, 40}, {120, 30}, {100, 30}, {80, 24}, {60, 20}, {40, 15}} {
				r.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				r.keys(keys...)
				lines := strings.Split(r.m.View(), "\n")
				if len(lines) != size[1] {
					t.Errorf("%s at %v: %d lines", name, size, len(lines))
				}
				for i, l := range lines {
					if got := ansi.StringWidth(l); got > size[0] {
						t.Errorf("%s at %v: line %d is %d wide: %q", name, size, i, got, ansi.Strip(l))
						break
					}
				}
				r.keys("esc", "esc", "esc")
			}
		}
	}
}

func TestEachKeyMeansOneThingPerTab(t *testing.T) {
	for _, tab := range every {
		seen := map[string]string{}
		for _, e := range registry {
			if !slices.Contains(e.tabs, tab) {
				continue
			}
			for _, k := range e.keys {
				if seen[k] != "" {
					t.Errorf("%s: %q is %s and %s", tabNames[tab], k, seen[k], e.id)
				}
				seen[k] = e.id
			}
		}
	}
}
