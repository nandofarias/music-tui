package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/nandofarias/music-tui/internal/cover"
)

func (m Model) playingWidths() (left, middle, right int) {
	w := m.width
	switch {
	case w >= 130:
		left = min(w*32/100, int(float64(m.bodyHeight()-6)*m.ratio)+4)
		right = w * 32 / 100
	case w >= 76:
		left = min(w*42/100, int(float64(m.bodyHeight()-6)*m.ratio)+4)
	}
	left = max(0, left)
	return left, w - left - right, right
}

func (m Model) queueBox() (x, w, h int) {
	left, middle, right := m.playingWidths()
	if right > 0 {
		return left + middle, right, m.bodyHeight()
	}
	return left, middle, max(4, m.bodyHeight()*45/100)
}

func (m Model) playingCover() (want, bool) {
	t, ok := m.current()
	left, _, _ := m.playingWidths()
	cw, h := cover.Fit(left-4, m.bodyHeight()-6, m.ratio)
	if !ok || !t.Cover || h < 4 || lipgloss.ColorProfile() == termenv.Ascii || m.form != nil || m.fix != nil {
		return want{}, false
	}
	return want{t.Path, cw, h}, true
}

func (m Model) playingLines(w, h int) []string {
	if len(m.queue) == 0 {
		return empty(w, h, "Nothing is playing", "press p on an album in the Library, or a to add it to the queue")
	}
	left, middle, right := m.playingWidths()
	var a, b, c []string
	if left > 0 {
		a = m.nowLines(left)
	}
	_, qw, qh := m.queueBox()
	if right > 0 {
		b, c = m.wordLines(middle-2, h), m.queueLines(qw-2, qh)
	} else {
		b = append(m.wordLines(middle-2, h-qh), m.queueLines(middle-2, qh)...)
	}
	out := make([]string, h)
	at := func(l []string, i int) string {
		if i < len(l) {
			return l[i]
		}
		return ""
	}
	bar := styleRule.Render("│") + " "
	for i := range h {
		s := ""
		if left > 0 {
			s = padLine(at(a, i), left) + bar
		} else {
			s = "  "
		}
		s += padLine(at(b, i), middle-2)
		if right > 0 {
			s += bar + padLine(at(c, i), right-2)
		}
		out[i] = s
	}
	return out
}

func (m Model) nowLines(w int) []string {
	t, _ := m.current()
	out := []string{""}
	if c, ok := m.playingCover(); ok {
		pad := strings.Repeat(" ", max(0, (w-c.w)/2))
		for _, l := range m.art(c) {
			out = append(out, pad+l)
		}
		out = append(out, "")
	}
	center := func(st lipgloss.Style, s string) {
		s = trunc(s, w-2)
		out = append(out, strings.Repeat(" ", max(0, (w-lipgloss.Width(s))/2))+st.Render(s))
	}
	center(styleBold, t.Name())
	center(styleSecondary, t.Artist)
	album := t.Album
	if a, ok := m.albumOf(t.Path); ok {
		album = a.Name
	}
	center(styleFaint, album)
	return out
}

func (m Model) wordLines(w, h int) []string {
	out := []string{styleBold.Render("Lyrics")}
	h--
	if len(m.words.Lines) == 0 {
		return append(out, "", styleFaint.Render("no lyrics for this track"))
	}
	now := m.words.At(m.resume)
	var body []string
	focus := 0
	for i, l := range m.words.Lines {
		st := styleSecondary
		switch {
		case m.words.Synced && i == now:
			st = styleAccent.Bold(true)
			focus = len(body)
		case m.words.Synced && i < now:
			st = styleFaint
		}
		text := l.Text
		if text == "" && m.words.Synced {
			text = "♪"
		}
		for _, part := range strings.Split(ansi.Wrap(text, max(8, w-2), ""), "\n") {
			body = append(body, st.Render(part))
		}
	}
	top := m.wordsOff
	if m.words.Synced {
		top = focus - h/2
	}
	top = max(0, min(top, len(body)-h))
	return append(out, body[top:min(len(body), top+h)]...)
}

func (m Model) queueLines(w, h int) []string {
	out := []string{styleBold.Render("Queue") + styleFaint.Render(fmt.Sprintf("  %d of %d", m.at+1, len(m.queue)))}
	cols := columns([]column{{width: 1}, {flex: 1}, {width: 7, right: true}}, w)
	for i := m.top[Playing]; i < min(len(m.queue), m.top[Playing]+h-1); i++ {
		t := m.queue[i]
		mark, title := cell{"", styleFaint}, cell{t.Name(), styleText}
		switch {
		case i == m.at:
			mark, title.style = cell{"▶", styleAccent}, styleAccent
		case i < m.at:
			title.style = styleFaint
		}
		out = append(out, row(cols, []cell{mark, title, {clock(t.Duration), styleFaint}}, i == m.cursor[Playing], w))
	}
	for len(out) < h {
		out = append(out, "")
	}
	return out
}
