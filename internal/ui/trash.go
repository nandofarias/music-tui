package ui

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nandofarias/music-tui/internal/download"
	"github.com/nandofarias/music-tui/internal/library"
)

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func trashPaths(root string, tracks []library.Track) []string {
	if len(tracks) == 0 {
		return nil
	}
	mine := map[string]bool{}
	dir := filepath.Dir(tracks[0].Path)
	for _, t := range tracks {
		mine[t.Path] = true
		if filepath.Dir(t.Path) != dir {
			dir = root
		}
	}
	if within(root, dir) && onlyThese(dir, mine) {
		return []string{dir}
	}
	var out []string
	for _, t := range tracks {
		out = append(out, t.Path)
		if t.Lyrics != "" {
			out = append(out, t.Lyrics)
		}
	}
	return out
}

func onlyThese(dir string, mine map[string]bool) bool {
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && path != dir, library.Supported(path) && !mine[path] && !strings.HasPrefix(d.Name(), "."):
			return fs.ErrExist
		}
		return nil
	})
	return err == nil
}

func (m *Model) downloadingInto(dir string) bool {
	return slices.ContainsFunc(m.opts.Downloads.Jobs(), func(j download.Snapshot) bool {
		return j.Phase.Active() && strings.HasPrefix(dir+"/", filepath.Join(m.opts.Config.Library, j.Request.Query)+"/")
	})
}

func (m *Model) trash() tea.Cmd {
	a, ok := m.selectedAlbum()
	if !ok {
		return m.say("nothing to delete here")
	}
	switch {
	case m.syncer.has(a.Key()):
		return m.say("it is syncing: wait, or stop it with K")
	case m.fixer.has(a.Dir):
		return m.say("it is being fixed: wait, or stop it with K")
	case m.downloadingInto(a.Dir):
		return m.say("it is still downloading")
	}
	tracks, name := a.Tracks, a.Name
	text := fmt.Sprintf("move %s by %s to the Trash (%s)?", a.Name, a.Artist, plural(len(a.Tracks), "track"))
	if m.inside != "" {
		t, ok := m.selectedTrack()
		if !ok {
			return m.say("nothing to delete here")
		}
		tracks, name = []library.Track{t}, t.Name()
		text = fmt.Sprintf("move %s to the Trash?", t.Name())
	}
	m.ask = &question{text: text, yes: func(m *Model) tea.Cmd {
		root, trash := m.opts.Config.Library, m.opts.Trash
		return tea.Batch(m.say("moving "+name+" to the Trash"), func() tea.Msg {
			paths := trashPaths(root, tracks)
			for _, p := range paths {
				if !within(root, p) {
					return trashedMsg{name: name, err: fmt.Errorf("%s is outside the library", p)}
				}
			}
			out := trashedMsg{name: name, gone: map[string]bool{}, err: trash(paths...)}
			for _, t := range tracks {
				if _, err := os.Lstat(t.Path); os.IsNotExist(err) {
					out.gone[t.Path] = true
				} else if out.err == nil {
					out.err = fmt.Errorf("%s is still there", filepath.Base(t.Path))
				}
			}
			return out
		})
	}}
	return nil
}

func (m *Model) trashed(msg trashedMsg) tea.Cmd {
	if a, ok := m.opened(); ok && msg.gone[m.inside] {
		for _, t := range a.Tracks {
			if !msg.gone[t.Path] {
				m.inside = t.Path
				break
			}
		}
	}
	note := m.say("moved " + msg.name + " to the Trash")
	if msg.err != nil {
		note = m.fail("could not delete " + msg.name + ": " + msg.err.Error())
	}
	m.scanning = true
	cmds := []tea.Cmd{note, m.scan()}
	for i := len(m.queue) - 1; i >= 0; i-- {
		if i < len(m.queue) && msg.gone[m.queue[i].Path] {
			cmds = append(cmds, m.dequeue(i))
		}
	}
	return tea.Batch(cmds...)
}
