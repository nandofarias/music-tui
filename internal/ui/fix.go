package ui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nandofarias/music-tui/internal/catalog"
	"github.com/nandofarias/music-tui/internal/library"
	"github.com/nandofarias/music-tui/internal/repair"
	"github.com/nandofarias/music-tui/internal/tags"
)

type Catalog interface {
	Find(ctx context.Context, artist, album string) ([]catalog.Edition, error)
}

type fixView struct {
	album    library.Album
	loading  bool
	err      string
	editions []catalog.Edition
	at       int
	plan     repair.Plan
	cursor   int
	top      int
	report   []string
	summary  string
	cancel   context.CancelFunc
}

type fixer struct {
	mu     sync.Mutex
	dir    string
	name   string
	text   string
	cancel context.CancelFunc
	idle   sync.WaitGroup
	notify chan struct{}
}

type (
	fixFoundMsg struct {
		view     *fixView
		editions []catalog.Edition
		err      error
	}
	fixStepMsg struct{}
	fixedMsg   struct {
		album  library.Album
		result repair.Result
	}
)

func newFixer() *fixer { return &fixer{notify: make(chan struct{}, 1)} }

func (f *fixer) step(text string) {
	f.mu.Lock()
	f.text = text
	f.mu.Unlock()
	select {
	case f.notify <- struct{}{}:
	default:
	}
}

func (f *fixer) now() (name, text string, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.name, f.text, f.dir != ""
}

func (f *fixer) active() bool { _, _, ok := f.now(); return ok }

func (f *fixer) has(dir string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return dir != "" && f.dir == dir
}

func (f *fixer) stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dir != "" {
		f.cancel()
	}
}

func (f *fixer) run(p repair.Plan, t repair.Tools) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	f.mu.Lock()
	f.dir, f.name, f.text, f.cancel = p.Album.Dir, p.Album.Name, "starting", cancel
	f.mu.Unlock()
	f.idle.Add(1)
	return func() tea.Msg {
		defer f.idle.Done()
		defer cancel()
		r := repair.Apply(ctx, p, t, f.step)
		f.mu.Lock()
		f.dir = ""
		f.mu.Unlock()
		return fixedMsg{p.Album, r}
	}
}

func (m Model) waitFix() tea.Cmd {
	return func() tea.Msg { <-m.fixer.notify; return fixStepMsg{} }
}

func (m *Model) openFix() tea.Cmd {
	a, ok := m.selectedAlbum()
	switch {
	case !ok:
		return m.say("nothing to fix here")
	case m.opts.Catalog == nil:
		return m.say("no catalog to compare with")
	case m.fixer.active():
		return m.say("one fix at a time: wait, or stop it with K")
	case filepath.Clean(a.Dir) == filepath.Clean(m.opts.Config.Library):
		return m.say("only an album in its own folder can be fixed")
	case m.syncer.has(a.Key()):
		return m.say("it is syncing: wait, or stop it with K")
	case m.downloadingInto(a.Dir):
		return m.say("it is still downloading")
	}
	ctx, cancel := context.WithCancel(context.Background())
	v := &fixView{album: a, loading: true, cancel: cancel}
	m.fix = v
	c := m.opts.Catalog
	return func() tea.Msg {
		list, err := c.Find(ctx, a.Artist, a.Name)
		if err == nil {
			list = slices.DeleteFunc(repair.Best(a, list), func(e catalog.Edition) bool { return !repair.Related(a, e) })
			if len(list) == 0 {
				err = errors.New("the official album has other songs, so there is nothing to compare")
			}
		}
		return fixFoundMsg{v, list, err}
	}
}

func (m *Model) fixFound(msg fixFoundMsg) tea.Cmd {
	if m.fix != msg.view {
		return nil
	}
	v := *msg.view
	v.loading, v.editions = false, msg.editions
	if msg.err != nil {
		v.err = msg.err.Error()
	} else {
		v.plan = repair.Build(v.album, v.editions[0])
	}
	m.fix = &v
	return nil
}

func (m *Model) fixKey(k string) tea.Cmd {
	v := *m.fix
	v.plan.Lines = slices.Clone(v.plan.Lines)
	n := max(len(v.plan.Lines), len(v.report))
	switch k {
	case "ctrl+c":
		return tea.Quit
	case "esc", "q":
		if v.cancel != nil {
			v.cancel()
		}
		m.fix = nil
		if v.report == nil && v.err == "" {
			return m.say("nothing changed")
		}
		return nil
	case "j", "down":
		v.cursor++
	case "k", "up":
		v.cursor--
	case "g", "home":
		v.cursor = 0
	case "G", "end":
		v.cursor = n - 1
	case "ctrl+d", "pgdown":
		v.cursor += m.fixRows() / 2
	case "ctrl+u", "pgup":
		v.cursor -= m.fixRows() / 2
	case " ":
		if v.cursor < len(v.plan.Lines) && !v.plan.Lines[v.cursor].Idle() {
			v.plan.Lines[v.cursor].On = !v.plan.Lines[v.cursor].On
		}
	case "c":
		if len(v.editions) > 1 {
			v.at = (v.at + 1) % len(v.editions)
			v.plan, v.cursor = repair.Build(v.album, v.editions[v.at]), 0
		}
	case "enter":
		if v.loading {
			return nil
		}
		if v.report != nil || v.err != "" {
			m.fix = nil
			return nil
		}
		if !slices.ContainsFunc(v.plan.Lines, func(l repair.Line) bool { return l.On }) {
			m.fix = nil
			return m.say("nothing to fix")
		}
		if m.syncer.has(v.album.Key()) {
			return m.say("it is syncing: wait, or stop it with K")
		}
		m.fix = nil
		return tea.Batch(m.say("fixing "+v.album.Name), m.fixer.run(v.plan, m.opts.Repair))
	}
	v.cursor = max(0, min(v.cursor, n-1))
	m.fix = &v
	return nil
}

func (m *Model) fixed(msg fixedMsg) tea.Cmd {
	r := msg.result
	if to, ok := r.Moved[m.inside]; ok {
		m.inside = to
	} else if r.Gone[m.inside] {
		for _, t := range msg.album.Tracks {
			if !r.Gone[t.Path] {
				m.inside = t.Path
				if to, ok := r.Moved[t.Path]; ok {
					m.inside = to
				}
				break
			}
		}
	}
	text := summary(r)
	cmds := []tea.Cmd{m.requeue(r), m.scan()}
	m.scanning = true
	m.covers.forget()
	switch {
	case len(r.Problems) == 0:
		cmds = append(cmds, m.say(msg.album.Name+": "+text))
	case m.fix == nil && m.form == nil && m.fetch == nil && m.ask == nil:
		m.fix = &fixView{album: msg.album, report: r.Problems, summary: text}
	default:
		cmds = append(cmds, m.fail(fmt.Sprintf("%s: %s, %s: %s", msg.album.Name, text, plural(len(r.Problems), "problem"), r.Problems[0])))
	}
	return tea.Batch(cmds...)
}

func summary(r repair.Result) string {
	var out []string
	for _, c := range []struct {
		n    int
		text string
	}{{r.Fixed, "fixed %s"}, {r.Downloaded, "downloaded %s"}, {r.Trashed, "moved %s to the Trash"}, {r.Lyrics, "found lyrics for %s"}} {
		if c.n > 0 {
			out = append(out, fmt.Sprintf(c.text, plural(c.n, "track")))
		}
	}
	if len(out) == 0 {
		out = []string{"nothing changed"}
	}
	if r.Stopped {
		out = append(out, "stopped early")
	}
	return strings.Join(out, ", ")
}

func (m *Model) requeue(r repair.Result) tea.Cmd {
	var queue []library.Track
	at, resume, changed := 0, m.resume, false
	for i, t := range m.queue {
		if i == m.at {
			at = len(queue)
		}
		if r.Gone[t.Path] {
			changed = true
			if i == m.at {
				resume = 0
			}
			continue
		}
		if to, ok := r.Moved[t.Path]; ok {
			t.Path, changed = to, true
			if t.Lyrics != "" {
				t.Lyrics = strings.TrimSuffix(to, filepath.Ext(to)) + ".lrc"
			}
		}
		queue = append(queue, t)
	}
	if !changed {
		return nil
	}
	if len(queue) == 0 {
		return m.clearQueue()
	}
	live, paused := m.live, m.play.Paused
	m.queue, m.at, m.resume = queue, min(at, len(queue)-1), resume
	switch {
	case live && !paused:
		return m.load(resume)
	case live:
		m.live = false
		m.loadSeq++
		return m.serial.do(m.opts.Player.Stop, playerPeek{})
	}
	return nil
}

func (m Model) fixRows() int { return max(1, m.bodyHeight()-7) }

func (m Model) fixHints() []hint {
	v := m.fix
	switch {
	case v.loading:
		return []hint{{"esc", "cancel"}}
	case v.report != nil || v.err != "":
		return []hint{{"esc", "close"}}
	case len(v.editions) > 1:
		return []hint{{"enter", "apply"}, {"space", "skip or take a line"}, {"c", "other edition"}, {"esc", "change nothing"}}
	}
	return []hint{{"enter", "apply"}, {"space", "skip or take a line"}, {"esc", "change nothing"}}
}

func (m Model) fixLines(w, h int) []string {
	v := m.fix
	out := []string{"", "  " + styleAccent.Bold(true).Render("Fix") + "  " + styleBold.Render(trunc(v.album.Name, w-10))}
	para := func(st lipgloss.Style, text string) {
		for _, l := range strings.Split(ansi.Wrap(text, max(10, w-4), ""), "\n") {
			out = append(out, "  "+st.Render(l))
		}
	}
	switch {
	case v.loading:
		return append(out, "", "  "+m.spin()+styleFaint.Render(" looking for the official track list"))
	case v.err != "":
		out = append(out, "")
		para(styleWarning, v.err)
		return out
	case v.report != nil:
		para(styleSecondary, v.summary)
		out = append(out, "", "  "+styleWarning.Render(plural(len(v.report), "problem")))
		for i := m.fix.top; i < min(len(v.report), m.fix.top+m.fixRows()); i++ {
			st := styleText
			if i == v.cursor && len(v.report) > m.fixRows() {
				st = styleBold
			}
			out = append(out, "  "+st.Render(trunc(v.report[i], w-4)))
		}
		return out
	}
	e := v.editions[v.at]
	facts := []string{fmt.Sprintf("%d official tracks", len(e.Songs)), "from " + e.Source}
	if e.Year != "" {
		facts = append([]string{e.Year}, facts...)
	}
	if len(v.editions) > 1 {
		facts = append(facts, fmt.Sprintf("edition %d of %d", v.at+1, len(v.editions)))
	}
	out = append(out, "  "+styleSecondary.Render(trunc(e.Artist+" - "+e.Title, w/2))+styleFaint.Render("  "+trunc(strings.Join(facts, " · "), w-6-min(w/2, lipgloss.Width(e.Artist+" - "+e.Title)))), "")
	cols := columns([]column{{title: "", width: 1}, {title: "#", width: 3, right: true}, {title: "Title", flex: 1}, {title: "Length", width: 8, right: true, from: 60}, {title: "What changes", flex: 1}}, w)
	out = append(out, heads(cols))
	for i := v.top; i < min(len(v.plan.Lines), v.top+m.fixRows()); i++ {
		out = append(out, m.fixRow(cols, v.plan.Lines[i], i == v.cursor, w))
	}
	for len(out) < h-1 {
		out = append(out, "")
	}
	out = out[:h-1]
	return append(out, "  "+styleFaint.Render(trunc(v.detail(), w-4)))
}

func (m Model) fixRow(cols []column, l repair.Line, selected bool, w int) string {
	mark := cell{" ", styleFaint}
	if !l.Idle() {
		mark.text = "·"
		if l.On {
			mark = cell{"✓", styleSuccess}
		}
	}
	number, title, length, note := fmt.Sprint(l.Song.Number), l.Song.Title, clock(l.Song.Duration), cell{l.Note, styleSecondary}
	switch l.Kind {
	case repair.Keep:
		if l.Idle() {
			note.style = styleSuccess
		}
	case repair.Missing, repair.Wrong:
		note.style = styleOpen
	case repair.Extra:
		number, title, length, note.style = "-", l.File.Name(), clock(l.File.Duration), styleFaint
		if l.On {
			note = cell{l.Note + ": to the Trash", styleWarning}
		}
	}
	text := styleText
	if !l.On && !l.Idle() {
		text = styleFaint
	}
	return row(cols, []cell{mark, {number, styleFaint}, {title, text}, {length, styleFaint}, note}, selected, w)
}

func (v *fixView) detail() string {
	if v.cursor >= len(v.plan.Lines) {
		return ""
	}
	l := v.plan.Lines[v.cursor]
	if l.Kind == repair.Missing {
		return "saved as " + repair.FileName(l.Song) + ".flac, only if the length matches"
	}
	name := filepath.Base(l.File.Path)
	switch {
	case l.Kind == repair.Wrong:
		return name + " goes to the Trash once the right one is downloaded"
	case l.Name != "":
		return name + " → " + l.Name + filepath.Ext(name)
	case l.Tags[tags.Title] != "":
		return name + ": " + l.File.Title + " → " + l.Tags[tags.Title]
	}
	return name
}

func (m *Model) clampFix() {
	if m.fix == nil {
		return
	}
	v := *m.fix
	n, room := max(len(v.plan.Lines), len(v.report)), m.fixRows()
	v.cursor = max(0, min(v.cursor, n-1))
	v.top = max(0, min(v.top, n-room))
	v.top = max(min(v.top, v.cursor), v.cursor-room+1)
	if v.top != m.fix.top || v.cursor != m.fix.cursor {
		m.fix = &v
	}
}
