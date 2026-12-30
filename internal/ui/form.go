package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/nandofarias/music-tui/internal/library"
	"github.com/nandofarias/music-tui/internal/tags"
)

type field struct {
	name  tags.Field
	input textinput.Model
}

type form struct {
	title  string
	album  bool
	tracks []library.Track
	fields []field
	at     int
	err    string
}

type change struct {
	path string
	tags map[tags.Field]string
}

func valueOf(t library.Track, f tags.Field) string {
	switch f {
	case tags.Title:
		return t.Title
	case tags.Artist:
		return t.Artist
	case tags.AlbumArtist:
		return t.AlbumArtist
	case tags.Album:
		return t.Album
	case tags.Year:
		return t.Year
	}
	if t.Number == 0 {
		return ""
	}
	return strconv.Itoa(t.Number)
}

func (m *Model) edit() tea.Cmd {
	a, ok := m.selectedAlbum()
	if !ok {
		return m.say("nothing to edit here")
	}
	if m.fixer.has(a.Dir) {
		return m.say("it is being fixed")
	}
	f := &form{title: a.Name, album: true, tracks: a.Tracks}
	names := []tags.Field{tags.AlbumArtist, tags.Album, tags.Year}
	values := map[tags.Field]string{tags.AlbumArtist: a.Artist, tags.Album: a.Name, tags.Year: a.Year}
	for _, t := range a.Tracks {
		if t.Year != a.Year {
			values[tags.Year] = ""
		}
	}
	if t, ok := m.selectedTrack(); ok {
		f = &form{title: filepath.Base(t.Path), tracks: []library.Track{t}}
		names = []tags.Field{tags.Title, tags.Artist, tags.AlbumArtist, tags.Album, tags.Year, tags.Number}
		for _, n := range names {
			values[n] = valueOf(t, n)
		}
	}
	for _, n := range names {
		in := textinput.New()
		in.Prompt = ""
		in.Cursor.SetMode(0)
		in.SetValue(values[n])
		if f.album && values[n] == "" {
			in.Placeholder = "mixed, empty keeps them"
		}
		f.fields = append(f.fields, field{n, in})
	}
	f.fields[0].input.Focus()
	m.form = f
	return nil
}

func (f *form) changes() []change {
	var out []change
	for _, t := range f.tracks {
		c := change{path: t.Path, tags: map[tags.Field]string{}}
		for _, fd := range f.fields {
			v := fd.input.Value()
			if v == valueOf(t, fd.name) || (f.album && v == "") {
				continue
			}
			c.tags[fd.name] = v
		}
		if len(c.tags) > 0 {
			out = append(out, c)
		}
	}
	return out
}

func (f *form) differ(fd field) int {
	n := 0
	for _, t := range f.tracks {
		if v := fd.input.Value(); v != valueOf(t, fd.name) && !(f.album && v == "") {
			n++
		}
	}
	return n
}

var yearShape = regexp.MustCompile(`^(\d{4})?$`)
var numberShape = regexp.MustCompile(`^\d{0,3}$`)

func (f *form) check() error {
	for _, fd := range f.fields {
		v := fd.input.Value()
		if fd.name == tags.Year && !yearShape.MatchString(v) {
			return errors.New("the year needs four digits")
		}
		if fd.name == tags.Number && !numberShape.MatchString(v) {
			return errors.New("the track needs to be a number")
		}
	}
	return nil
}

func (m *Model) formKey(msg tea.KeyMsg) tea.Cmd {
	f := m.form
	step := func(by int) {
		f.fields[f.at].input.Blur()
		f.at = (f.at + by + len(f.fields)) % len(f.fields)
		f.fields[f.at].input.Focus()
		f.fields[f.at].input.CursorEnd()
	}
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		m.form = nil
		return m.say("no tags changed")
	case "tab", "down":
		step(1)
		return nil
	case "shift+tab", "up":
		step(-1)
		return nil
	case "enter":
		if err := f.check(); err != nil {
			f.err = err.Error()
			return nil
		}
		list := f.changes()
		m.form = nil
		if len(list) == 0 {
			return m.say("no tags changed")
		}
		return tea.Batch(m.say("saving "+plural(len(list), "track")), save(list))
	}
	f.err = ""
	var cmd tea.Cmd
	f.fields[f.at].input, cmd = f.fields[f.at].input.Update(msg)
	return cmd
}

func save(list []change) tea.Cmd {
	return func() tea.Msg {
		saved := savedMsg{}
		for _, c := range list {
			if err := tags.Write(c.path, c.tags); err != nil {
				saved.err = fmt.Errorf("%s: %w", filepath.Base(c.path), err)
				continue
			}
			saved.count++
		}
		return saved
	}
}
