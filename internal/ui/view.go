package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/nandofarias/music-tui/internal/download"
	"github.com/nandofarias/music-tui/internal/echo"
)

const previewMin = 120

func (m Model) previewShown() bool {
	switch m.preview {
	case 1:
		return m.width >= 70
	case -1:
		return false
	}
	return m.width >= previewMin
}

func (m Model) previewWidth() int {
	if (m.tab != Library && m.tab != Echo) || !m.previewShown() {
		return 0
	}
	return min(48, m.width*40/100)
}

func (m Model) barShown() bool { return len(m.queue) > 0 }

func (m Model) helpLines() []string {
	if !m.help {
		return nil
	}
	h := help.New()
	h.Styles = help.Styles{FullKey: styleBold.Bold(false), FullDesc: styleFaint, FullSeparator: styleSecondary, Ellipsis: styleSecondary}
	h.Width = 0
	sections := helpSections(m.tab)
	view := h.FullHelpView(sections)
	if lipgloss.Width(view) > m.width-1 {
		var one []key.Binding
		for _, s := range sections {
			one = append(one, s...)
		}
		view = h.FullHelpView([][]key.Binding{one})
	}
	out := []string{""}
	for _, l := range strings.Split(view, "\n") {
		out = append(out, " "+l)
	}
	return out
}

func (m Model) helpOver() bool { return m.help && m.height-4-len(m.helpLines()) < 8 }

func (m Model) bodyHeight() int {
	h := m.height - 3 - strings.Count(m.footer(), "\n")
	if m.barShown() {
		h--
	}
	if !m.helpOver() {
		h -= len(m.helpLines())
	}
	return max(3, h)
}

func (m Model) listRows() int {
	switch m.tab {
	case Playing:
		_, _, h := m.queueBox()
		return h - 1
	case Downloads:
		return min(8, m.bodyHeight()/3)
	case Echo:
		return m.bodyHeight() - 3
	}
	return m.bodyHeight() - m.listHead()
}

func (m Model) listHead() int {
	if m.inside != "" {
		return 3
	}
	return 1
}

func trunc(s string, w int) string { return ansi.Truncate(s, max(0, w), "…") }

func padLine(s string, w int) string {
	if lw := lipgloss.Width(s); lw < w {
		return s + strings.Repeat(" ", w-lw)
	} else if lw > w {
		return ansi.Truncate(s, w, "")
	}
	return s
}

func padLeft(s string, w int) string {
	if lw := lipgloss.Width(s); lw < w {
		return strings.Repeat(" ", w-lw) + s
	}
	return s
}

func clock(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (m Model) badge(t Tab) (int, int) {
	switch t {
	case Library:
		return len(m.albums), 0
	case Playing:
		return len(m.queue), 0
	case Downloads:
		n := 0
		for _, j := range m.jobs {
			if j.Phase == download.Choosing || j.Phase == download.Failed {
				n++
			}
		}
		return len(m.jobs), n
	}
	return len(m.device.Folders), len(m.pending())
}

func (m Model) tabs(size int) string {
	var parts []string
	for i, name := range tabNames {
		t := Tab(i)
		label := fmt.Sprintf("%d %s", i+1, name)
		if size > 1 && t != m.tab {
			label = fmt.Sprint(i + 1)
		}
		n, urgent := m.badge(t)
		loading := (t == Library && m.scanning) || (t == Echo && m.devLoading)
		switch {
		case loading:
			label += " " + m.spin()
		case size == 0 || t == m.tab:
			label += fmt.Sprintf(" (%d)", n)
		}
		mark := ""
		if urgent > 0 {
			mark = fmt.Sprintf(" ●%d", urgent)
		}
		switch {
		case t == m.tab && lipgloss.ColorProfile() == termenv.Ascii:
			parts = append(parts, "["+label+mark+"]")
		case t == m.tab:
			parts = append(parts, styleActiveTab.Padding(0, 1).Render(label+mark))
		default:
			parts = append(parts, " "+styleTab.Render(label)+styleWarning.Render(mark)+" ")
		}
	}
	return strings.Join(parts, " "+styleTabSep.Render("|")+" ")
}

func (m Model) right(size int) string {
	var parts []string
	if a, p, n, ok := m.syncer.now(); ok && size < 2 {
		pct := 0
		if p.Total > 0 {
			pct = int(p.Done * 100 / p.Total)
		}
		text := fmt.Sprintf("%s sync %d%%", m.spin(), pct)
		if size == 0 {
			text = fmt.Sprintf("%s syncing %s %d%%", m.spin(), trunc(a.Name, 24), pct)
		}
		if n > 1 {
			text += fmt.Sprintf(" +%d", n-1)
		}
		parts = append(parts, styleOpen.Render(text))
	}
	if name, step, ok := m.fixer.now(); ok && size < 2 {
		text := m.spin() + " fixing"
		if size == 0 {
			text += " " + trunc(name, 20) + ": " + trunc(step, 36)
		} else {
			text += ": " + trunc(step, 28)
		}
		parts = append(parts, styleOpen.Render(text))
	}
	if m.device.Mounted {
		text := "●"
		if m.ejecting {
			text = m.spin()
		}
		if size == 0 {
			text += " " + echo.Bytes(m.device.Free) + " free"
		}
		parts = append(parts, styleSuccess.Render(text))
	} else if m.devScanned {
		text := "○"
		if size == 0 {
			text += " no Echo Mini"
		}
		parts = append(parts, styleFaint.Render(text))
	}
	if size < 2 {
		parts = append(parts, styleLogo.Render("music"))
	}
	return strings.Join(parts, "  ") + " "
}

func (m Model) header() string {
	tabs, right := "", ""
	for _, s := range [][2]int{{0, 0}, {0, 1}, {1, 1}, {1, 2}, {2, 2}} {
		tabs, right = m.tabs(s[0]), m.right(s[1])
		if lipgloss.Width(tabs)+lipgloss.Width(right) <= m.width {
			break
		}
	}
	gap := max(0, m.width-lipgloss.Width(tabs)-lipgloss.Width(right))
	return padLine(tabs+strings.Repeat(" ", gap)+right, m.width)
}

func (m Model) View() string {
	w := m.width
	out := []string{m.header(), styleRule.Render(strings.Repeat("━", w))}
	h := m.bodyHeight()
	var body []string
	switch {
	case m.form != nil:
		body = m.formLines(w, h)
	case m.fix != nil:
		body = m.fixLines(w, h)
	case m.helpOver():
		body = m.helpLines()[1:]
	default:
		body = m.body(w, h)
	}
	for i := range h {
		l := ""
		if i < len(body) {
			l = body[i]
		}
		out = append(out, padLine(l, w))
	}
	if m.barShown() {
		out = append(out, padLine(m.playBar(), w))
	}
	out = append(out, m.footer())
	if !m.helpOver() {
		for _, l := range m.helpLines() {
			out = append(out, padLine(l, w))
		}
	}
	return strings.Join(out, "\n")
}

func (m Model) body(w, h int) []string {
	switch m.tab {
	case Playing:
		return m.playingLines(w, h)
	case Downloads:
		return m.downloadLines(w, h)
	}
	pw := m.previewWidth()
	list, side := []string(nil), []string(nil)
	if m.tab == Library {
		list = m.libraryLines(w-pw, h)
	} else {
		list = m.echoLines(w-pw, h)
	}
	if pw == 0 {
		return list
	}
	side = m.previewLines(pw-2, h)
	out := make([]string, h)
	for i := range h {
		l, s := "", ""
		if i < len(list) {
			l = list[i]
		}
		if i < len(side) {
			s = side[i]
		}
		out[i] = padLine(l, w-pw) + styleRule.Render("│") + " " + padLine(s, pw-2)
	}
	return out
}

func meter(done float64, w int) string {
	if w < 1 {
		return ""
	}
	at := max(0, min(w-1, int(done*float64(w))))
	return styleAccent.Render(strings.Repeat("━", at)+"●") + styleFaint.Faint(true).Render(strings.Repeat("─", w-1-at))
}

func fill(done float64, w int, st lipgloss.Style) string {
	at := max(0, min(w, int(done*float64(w)+0.5)))
	return st.Render(strings.Repeat("█", at)) + styleFaint.Faint(true).Render(strings.Repeat("░", w-at))
}

func (m Model) playBar() string {
	t, ok := m.current()
	if !ok {
		return ""
	}
	icon := styleFaint.Render("■")
	if m.live && m.play.Paused {
		icon = styleWarning.Render("‖")
	} else if m.live {
		icon = styleSuccess.Render("▶")
	}
	total := t.Duration
	if m.live && m.play.Duration > 0 {
		total = m.play.Duration
	}
	times := styleSecondary.Render(clock(m.resume) + " / " + clock(total))
	next := ""
	if m.width >= 110 && m.at+1 < len(m.queue) {
		next = styleFaint.Render("  next: " + trunc(m.queue[m.at+1].Name(), 28))
	}
	name := styleBold.Render(trunc(t.Name(), m.width*30/100))
	if t.Artist != "" {
		name += styleFaint.Render(" · " + trunc(t.Artist, m.width*18/100))
	}
	left := " " + icon + " " + name + "  "
	right := "  " + times + next
	if m.play.Volume < 100 {
		right += styleFaint.Render(fmt.Sprintf("  vol %d%%", m.play.Volume))
	}
	right += " "
	done := 0.0
	if total > 0 {
		done = float64(m.resume) / float64(total)
	}
	return left + meter(done, m.width-lipgloss.Width(left)-lipgloss.Width(right)) + right
}

func (m Model) hints() []hint {
	switch m.tab {
	case Library:
		if m.inside != "" {
			return []hint{{"enter", "play"}, {"a", "queue"}, {"e", "edit tags"}, {"s", "sync"}, {"x", "delete"}, {"esc", "albums"}, {"/", "filter"}}
		}
		return []hint{{"enter", "open"}, {"p", "play"}, {"a", "queue"}, {"F", "fix"}, {"e", "edit tags"}, {"s", "sync"}, {"x", "delete"}, {"n", "download"}, {"/", "filter"}}
	case Playing:
		return []hint{{"space", "pause"}, {"enter", "play"}, {"</>", "skip"}, {"←/→", "seek"}, {"x", "remove"}, {"shift+↑/↓", "move"}}
	case Downloads:
		if m.choosing() {
			return []hint{{"enter", "download this"}, {"j/k", "choose"}, {"K", "stop"}, {"esc", "back to the list"}}
		}
		j, ok := m.selectedJob()
		switch {
		case !ok:
			return []hint{{"n", "download"}}
		case j.Phase == download.Choosing:
			return []hint{{"enter", "pick a result"}, {"K", "stop"}, {"n", "download"}}
		case j.Phase.Active() || j.Phase == download.Queued:
			return []hint{{"K", "stop"}, {"n", "download"}}
		case j.Phase == download.Done:
			return []hint{{"n", "download"}, {"x", "remove"}}
		}
		return []hint{{"r", "retry"}, {"n", "download"}, {"x", "remove"}}
	}
	if m.syncer.active() {
		return []hint{{"K", "stop the sync"}, {"s", "sync"}, {"S", "sync all"}}
	}
	return []hint{{"s", "sync"}, {"S", "sync all"}, {"x", "delete"}, {"E", "eject"}, {"p", "play"}, {"/", "filter"}}
}

func hintBar(all []hint, room int) string {
	sep := onBar(styleSecondary.Foreground(colorSecondaryBorder)).Render(" • ")
	pill := styleHelpPill.Render("? help")
	for n := len(all); n >= 0; n-- {
		var parts []string
		for _, h := range all[:n] {
			parts = append(parts, onBar(styleBold.Bold(false)).Render(h.key)+onBar(styleFaint).Render(" "+h.text))
		}
		s := strings.Join(parts, sep)
		if s != "" {
			s += onBar(styleText).Render("  ")
		}
		if s += pill; lipgloss.Width(s) <= room {
			return s
		}
	}
	return pill
}

func (m Model) bar(text string) string {
	return padLineOn(text, m.width)
}

func padLineOn(s string, w int) string {
	if lw := lipgloss.Width(s); lw < w {
		return s + onBar(styleText).Render(strings.Repeat(" ", w-lw))
	}
	return ansi.Truncate(s, w, "")
}

func (m Model) footer() string {
	warn := onBar(styleWarning.Bold(true))
	switch {
	case m.ask != nil:
		var out []string
		for _, l := range strings.Split(ansi.Wrap(m.ask.text+" y/N", max(10, m.width-2), ""), "\n") {
			out = append(out, m.bar(warn.Render(" "+l)))
		}
		return strings.Join(out, "\n")
	case m.form != nil:
		return m.bar(onBar(styleText).Render(" ") + hintBar([]hint{{"enter", "save"}, {"tab", "next field"}, {"esc", "cancel"}}, m.width-2))
	case m.fetch != nil:
		kind, other := "album", "song"
		if m.fetch.song {
			kind, other = other, kind
		}
		in := m.fetch.input
		tail := onBar(styleFaint).Render("  tab: " + other + " • enter • esc ")
		label := warn.Render(" download " + kind + ": ")
		in.Width = max(10, m.width-lipgloss.Width(label)-lipgloss.Width(tail)-2)
		return m.bar(label + in.View() + tail)
	}
	hints := m.hints()
	if m.fix != nil {
		hints = m.fixHints()
	}
	left := onBar(styleText).Render(" ")
	if m.typing || m.filter != "" {
		cursor := ""
		if m.typing {
			cursor = "▏"
		}
		left += onBar(styleAccent).Render("/" + m.filter + cursor + "  ")
	}
	switch {
	case m.status != "" && m.statusBad:
		left += onBar(styleError).Render(m.status)
	case m.status != "":
		left += onBar(styleText).Render(m.status)
	case !m.typing && m.filter == "" && m.count() > 0 && m.fix == nil:
		left += onBar(styleFaint).Render(fmt.Sprintf("%d/%d", m.cursor[m.tab]+1, m.count()))
	}
	right := hintBar(hints, max(8, m.width-lipgloss.Width(left)-2))
	if lipgloss.Width(left)+lipgloss.Width(right) > m.width {
		left = ansi.Truncate(left, max(0, m.width-lipgloss.Width(right)-1), "…")
	}
	gap := max(0, m.width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + onBar(styleText).Render(strings.Repeat(" ", gap)) + right
}

func (m Model) formLines(w, h int) []string {
	f := m.form
	what := "track"
	if f.album {
		what = "album"
	}
	out := []string{"", "  " + styleAccent.Bold(true).Render("Edit "+what) + styleFaint.Render("  "+trunc(f.title, w-20)), ""}
	for i, fd := range f.fields {
		mark, label := "  ", styleSecondary
		if i == f.at {
			mark, label = styleAccent.Render("▌ "), styleBold
		}
		note := ""
		if n := f.differ(fd); n > 0 && f.album {
			note = styleWarning.Render("  changes " + plural(n, "track"))
		} else if n > 0 {
			note = styleWarning.Render("  changed")
		}
		in := fd.input
		in.Width = max(10, min(70, w-44))
		out = append(out, "  "+mark+label.Render(padLine(strings.ToUpper(string(fd.name[:1]))+string(fd.name[1:]), 14))+" "+padLine(in.View(), in.Width+1)+note, "")
	}
	mixes := 0
	for _, t := range f.tracks {
		if f.album && long(t) {
			mixes++
		}
	}
	if mixes > 0 {
		out = append(out, "    "+styleWarning.Render("this includes "+plural(mixes, "track")+" over 30 minutes, maybe a mix"))
	}
	switch n := len(f.changes()); {
	case f.err != "":
		out = append(out, "    "+styleError.Render(f.err))
	case n == 0:
		out = append(out, "    "+styleFaint.Render("nothing to save yet"))
	default:
		out = append(out, "    "+styleFaint.Render("enter writes "+plural(n, "file")+", esc changes nothing"))
	}
	return out
}

func empty(w, h int, title, text string) []string {
	out := make([]string, max(1, h/3))
	for _, l := range []string{styleBold.Render(title), styleFaint.Render(text)} {
		out = append(out, strings.Repeat(" ", max(0, (w-lipgloss.Width(l))/2))+trunc(l, w))
	}
	return out
}
