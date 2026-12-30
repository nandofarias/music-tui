package ui

import (
	"cmp"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/text/unicode/norm"

	"github.com/nandofarias/music-tui/internal/cover"
	"github.com/nandofarias/music-tui/internal/download"
	"github.com/nandofarias/music-tui/internal/echo"
	"github.com/nandofarias/music-tui/internal/library"
	"github.com/nandofarias/music-tui/internal/lyrics"
	"github.com/nandofarias/music-tui/internal/player"
	"github.com/nandofarias/music-tui/internal/repair"
	"github.com/nandofarias/music-tui/internal/store"
)

type Player interface {
	Load(paths []string, index int, from time.Duration) error
	Append(path string) error
	Remove(index int) error
	Move(from, to int) error
	Jump(index int) error
	Pause(on bool) error
	Seek(d time.Duration) error
	Restart() error
	SetVolume(v int) error
	Stop() error
	State() player.State
	Changes() <-chan struct{}
	Close()
}

type Downloader interface {
	Add(download.Request) int
	Choose(id, number int)
	Stop(id int)
	Retry(id int)
	Remove(id int)
	Jobs() []download.Snapshot
	Active() int
	Changes() <-chan struct{}
	Close()
}

type Options struct {
	Config    store.Config
	StatePath string
	State     store.State
	Player    Player
	Downloads Downloader
	Images    cover.Mode
	Cell      func() float64
	Out       io.Writer
	Catalog   Catalog
	Repair    repair.Tools
	Reveal    func(path string) error
	Trash     func(paths ...string) error
	Eject     func(mount string) error
	Frozen    bool
}

type echoRow struct {
	album  *library.Album
	folder *echo.Folder
	status echo.Status
	differ int
}

type question struct {
	text string
	yes  func(*Model) tea.Cmd
}

type Model struct {
	opts          Options
	width, height int
	tab           Tab
	cursor        [4]int
	top           [4]int

	albums   []library.Album
	scanned  bool
	scanning bool
	scanErr  error
	inside   string
	outer    int
	outerTop int

	device     echo.Device
	devScanned bool
	devLoading bool
	devErr     error
	ejecting   bool
	syncer     *syncer

	queue   []library.Track
	at      int
	resume  time.Duration
	live    bool
	loadSeq int
	play    player.State
	serial  *serial

	words     lyrics.Lyrics
	wordsPath string
	wordsOff  int

	jobs    []download.Snapshot
	phases  map[int]download.Phase
	picking int
	pick    int

	covers  *covers
	ratio   float64
	filter  string
	typing  bool
	preview int
	help    bool
	ask     *question
	form    *form
	fix     *fixView
	fixer   *fixer
	fetch   *fetch

	status    string
	statusBad bool
	statusSeq int
	frameNo   int
	ticking   bool
}

type fetch struct {
	input textinput.Model
	song  bool
}

func New(o Options) Model {
	if o.Reveal == nil {
		o.Reveal = func(string) error { return nil }
	}
	if o.Trash == nil {
		o.Trash = func(...string) error { return errors.New("no trash here") }
	}
	if o.Cell == nil {
		o.Cell = func() float64 { return 2 }
	}
	if o.Eject == nil {
		o.Eject = func(string) error { return nil }
	}
	if o.Out == nil {
		o.Out = io.Discard
	}
	m := Model{opts: o, width: 120, height: 40, scanning: true, devLoading: true, phases: map[int]download.Phase{},
		covers: newCovers(o.Images, o.Out), syncer: newSyncer(), fixer: newFixer(), serial: newSerial(o.Frozen)}
	m.ratio = o.Cell()
	m.play = o.Player.State()
	m.play.Volume = o.State.Volume
	m.ticking = !o.Frozen
	return m
}

type (
	scannedMsg struct {
		albums []library.Album
		err    error
	}
	deviceMsg struct {
		device echo.Device
		err    error
	}
	playerMsg    struct{}
	downloadsMsg struct{}
	syncMsg      struct{}
	mountMsg     struct{ mounted bool }
	frameMsg     struct{}
	loadedMsg    struct{ seq int }
	doneMsg      struct{ msg tea.Msg }
	errMsg       struct{ err error }
	clearMsg     struct{ seq int }
	savedMsg     struct {
		count int
		err   error
	}
	ejectedMsg struct{ err error }
	trashedMsg struct {
		name string
		gone map[string]bool
		err  error
	}
	deletedMsg struct {
		name string
		err  error
	}
)

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.scan(), m.scanDevice(), m.restoreVolume()}
	if !m.opts.Frozen {
		cmds = append(cmds, m.waitPlayer(), m.waitDownloads(), m.waitSync(), m.waitFix(), m.serial.wait(), m.watchMount(), frame())
	}
	return tea.Batch(cmds...)
}

func (m Model) restoreVolume() tea.Cmd {
	v := m.opts.State.Volume
	return func() tea.Msg {
		m.opts.Player.SetVolume(v)
		return playerPeek{}
	}
}

type playerPeek struct{}

func (m Model) scan() tea.Cmd {
	root := m.opts.Config.Library
	return func() tea.Msg {
		tracks, err := library.Scan(root)
		return scannedMsg{library.Albums(root, tracks), err}
	}
}

func (m Model) scanDevice() tea.Cmd {
	mount := m.opts.Config.Echo
	return func() tea.Msg {
		d, err := echo.Scan(mount)
		return deviceMsg{d, err}
	}
}

func (m Model) waitPlayer() tea.Cmd {
	return func() tea.Msg { <-m.opts.Player.Changes(); return playerMsg{} }
}

func (m Model) waitDownloads() tea.Cmd {
	return func() tea.Msg { <-m.opts.Downloads.Changes(); return downloadsMsg{} }
}

func (m Model) waitSync() tea.Cmd {
	return func() tea.Msg { <-m.syncer.notify; return syncMsg{} }
}

func (m Model) watchMount() tea.Cmd {
	mount := m.opts.Config.Echo
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return mountMsg{echo.Mounted(mount)} })
}

func frame() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return frameMsg{} })
}

func (m Model) busy() bool {
	return m.scanning || m.devLoading || m.ejecting || m.fixer.active() || (m.fix != nil && m.fix.loading) || m.syncer.active() || m.opts.Downloads.Active() > 0
}

var frames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m Model) spin() string {
	if m.opts.Frozen {
		return frames[0]
	}
	return frames[m.frameNo%len(frames)]
}

func fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r):
			return -1
		case r == 'ł':
			return 'l'
		case r == 'ø':
			return 'o'
		}
		return r
	}, norm.NFD.String(strings.ToLower(s)))
}

func matches(filter, text string) bool {
	text = fold(text)
	for _, w := range strings.Fields(fold(filter)) {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

func (m Model) visibleAlbums() []library.Album {
	if m.filter == "" {
		return m.albums
	}
	var out []library.Album
	for _, a := range m.albums {
		text := a.Artist + " " + a.Name
		for _, t := range a.Tracks {
			text += " " + t.Name() + " " + t.Artist
		}
		if matches(m.filter, text) {
			out = append(out, a)
		}
	}
	return out
}

func (m Model) opened() (library.Album, bool) {
	if m.inside == "" {
		return library.Album{}, false
	}
	return m.albumOf(m.inside)
}

func (m Model) albumOf(path string) (library.Album, bool) {
	for _, a := range m.albums {
		for _, t := range a.Tracks {
			if t.Path == path {
				return a, true
			}
		}
	}
	return library.Album{}, false
}

func (m Model) visibleTracks() []library.Track {
	a, _ := m.opened()
	if m.filter == "" {
		return a.Tracks
	}
	var out []library.Track
	for _, t := range a.Tracks {
		if matches(m.filter, t.Name()+" "+t.Artist) {
			out = append(out, t)
		}
	}
	return out
}

func (m Model) echoRows() []echoRow {
	if !m.device.Mounted {
		return nil
	}
	var wait, done, only []echoRow
	seen := map[string]bool{}
	for i := range m.albums {
		a := &m.albums[i]
		status, differ := m.device.Compare(*a)
		r := echoRow{album: a, status: status, differ: differ}
		if f, ok := m.device.Find(*a); ok {
			r.folder = &f
			seen[f.Path] = true
		}
		if status == echo.Synced {
			done = append(done, r)
		} else {
			wait = append(wait, r)
		}
	}
	for i := range m.device.Folders {
		if f := &m.device.Folders[i]; !seen[f.Path] {
			only = append(only, echoRow{folder: f, status: echo.Synced})
		}
	}
	rows := slices.Concat(wait, done, only)
	if m.filter == "" {
		return rows
	}
	return slices.DeleteFunc(rows, func(r echoRow) bool { return !matches(m.filter, r.artist()+" "+r.name()) })
}

func (r echoRow) artist() string {
	if r.album != nil {
		return r.album.Artist
	}
	return r.folder.Artist
}

func (r echoRow) name() string {
	if r.album != nil {
		return r.album.Name
	}
	return r.folder.Album
}

func (m Model) count() int {
	switch m.tab {
	case Library:
		if m.inside != "" {
			return len(m.visibleTracks())
		}
		return len(m.visibleAlbums())
	case Playing:
		return len(m.queue)
	case Downloads:
		return len(m.jobs)
	}
	return len(m.echoRows())
}

func (m Model) selectedAlbum() (library.Album, bool) {
	switch m.tab {
	case Library:
		if m.inside != "" {
			return m.opened()
		}
		if l := m.visibleAlbums(); m.cursor[Library] < len(l) {
			return l[m.cursor[Library]], true
		}
	case Echo:
		if r, ok := m.selectedEcho(); ok && r.album != nil {
			return *r.album, true
		}
	}
	return library.Album{}, false
}

func (m Model) selectedTrack() (library.Track, bool) {
	if m.tab == Library && m.inside != "" {
		if l := m.visibleTracks(); m.cursor[Library] < len(l) {
			return l[m.cursor[Library]], true
		}
	}
	return library.Track{}, false
}

func (m Model) selectedEcho() (echoRow, bool) {
	if l := m.echoRows(); m.cursor[Echo] < len(l) {
		return l[m.cursor[Echo]], true
	}
	return echoRow{}, false
}

func (m Model) selectedJob() (download.Snapshot, bool) {
	if m.cursor[Downloads] < len(m.jobs) {
		return m.jobs[m.cursor[Downloads]], true
	}
	return download.Snapshot{}, false
}

func (m Model) choosing() bool {
	j, ok := m.selectedJob()
	return m.tab == Downloads && ok && j.ID == m.picking && j.Phase == download.Choosing
}

func (m Model) current() (library.Track, bool) {
	if m.at >= 0 && m.at < len(m.queue) {
		return m.queue[m.at], true
	}
	return library.Track{}, false
}

func (m Model) pending() []library.Album {
	var out []library.Album
	if m.device.Mounted {
		for _, a := range m.albums {
			if s, _ := m.device.Compare(a); s != echo.Synced && !m.syncer.has(a.Key()) && !m.fixer.has(a.Dir) {
				out = append(out, a)
			}
		}
	}
	return out
}

func (m *Model) say(text string) tea.Cmd  { return m.tell(text, false) }
func (m *Model) fail(text string) tea.Cmd { return m.tell(text, true) }

func (m *Model) tell(text string, bad bool) tea.Cmd {
	m.status, m.statusBad = text, bad
	m.statusSeq++
	if m.opts.Frozen {
		return nil
	}
	seq, wait := m.statusSeq, 4*time.Second
	if bad {
		wait = 10 * time.Second
	}
	return tea.Tick(wait, func(time.Time) tea.Msg { return clearMsg{seq} })
}

func (m Model) snapshot() store.State {
	if !m.scanned || (m.scanErr != nil && len(m.queue) == 0) {
		s := m.opts.State
		s.Volume = m.play.Volume
		return s
	}
	s := store.State{Index: m.at, Position: m.resume, Volume: m.play.Volume}
	for _, t := range m.queue {
		s.Queue = append(s.Queue, t.Path)
	}
	return s
}

func (m Model) Close() {
	store.SaveState(m.opts.StatePath, m.snapshot())
	m.opts.Downloads.Close()
	m.syncer.stop()
	m.fixer.stop()
	m.syncer.drain()
	m.fixer.idle.Wait()
	m.opts.Player.Close()
	m.covers.drop()
}

func (m *Model) loadWords() {
	t, ok := m.current()
	if !ok {
		m.words, m.wordsPath = lyrics.Lyrics{}, ""
		return
	}
	if key := cmp.Or(t.Lyrics, t.Path); key != m.wordsPath {
		m.wordsPath, m.wordsOff = key, 0
		m.words = lyrics.Lyrics{}
		if t.Lyrics != "" {
			m.words = lyrics.Load(t.Lyrics)
		}
	}
}
