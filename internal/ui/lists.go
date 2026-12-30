package ui

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/nandofarias/music-tui/internal/cover"
	"github.com/nandofarias/music-tui/internal/download"
	"github.com/nandofarias/music-tui/internal/echo"
	"github.com/nandofarias/music-tui/internal/library"
)

type cell struct {
	text  string
	style lipgloss.Style
}

type column struct {
	title string
	width int
	right bool
	flex  int
	from  int
}

func columns(cols []column, w int) []column {
	var out []column
	room, flex := w-3, 0
	for _, c := range cols {
		if w < c.from {
			c.width, c.flex = -1, 0
		}
		out = append(out, c)
		if c.width >= 0 {
			room -= c.width + 2
			flex += c.flex
		}
	}
	for i := range out {
		if out[i].flex > 0 {
			out[i].width = max(6, room*out[i].flex/flex)
		}
	}
	return out
}

func heads(cols []column) string {
	b := "   "
	for _, c := range cols {
		if c.width < 0 {
			continue
		}
		t := padLine(c.title, c.width)
		if c.right {
			t = padLeft(c.title, c.width)
		}
		b += styleBold.Render(t) + "  "
	}
	return b
}

func row(cols []column, cells []cell, selected bool, w int) string {
	bg := func(s lipgloss.Style) lipgloss.Style {
		if selected {
			return s.Background(colorSelected)
		}
		return s
	}
	b := bg(styleText).Render("   ")
	if selected {
		b = bg(styleAccent).Render("▌") + bg(styleText).Render("  ")
	}
	for i, c := range cols {
		if c.width < 0 {
			continue
		}
		t := padLine(trunc(cells[i].text, c.width), c.width)
		if c.right {
			t = padLeft(trunc(cells[i].text, c.width), c.width)
		}
		st := cells[i].style
		if selected && i == 0 {
			st = st.Bold(true)
		}
		b += bg(st).Render(t) + bg(styleText).Render("  ")
	}
	if selected && lipgloss.Width(b) < w {
		b += bg(styleText).Render(strings.Repeat(" ", w-lipgloss.Width(b)))
	}
	return b
}

func (m Model) echoCell(a library.Album) cell {
	if pct, copying, waiting := m.syncer.state(a.Key()); copying {
		return cell{fmt.Sprintf("%s %d%%", m.spin(), pct), styleOpen}
	} else if waiting {
		return cell{"queued", styleOpen}
	}
	if !m.device.Mounted {
		return cell{"-", styleFaint}
	}
	switch s, _ := m.device.Compare(a); s {
	case echo.Synced:
		return cell{"synced", styleSuccess}
	case echo.Changed:
		return cell{"changed", styleWarning}
	}
	return cell{"missing", styleFaint}
}

func part(n, of int) cell {
	switch n {
	case of:
		return cell{"all", styleSuccess}
	case 0:
		return cell{"none", styleFaint}
	}
	return cell{fmt.Sprintf("%d/%d", n, of), styleSecondary}
}

func (m Model) libraryLines(w, h int) []string {
	switch {
	case !m.scanned:
		return empty(w, h, m.spin()+" Reading your library", m.opts.Config.Library)
	case m.scanErr != nil:
		return empty(w, h, "Could not read the library", m.scanErr.Error())
	case len(m.albums) == 0:
		return empty(w, h, "No music yet", "press n to download an album into "+m.opts.Config.Library)
	case m.inside != "":
		return m.trackLines(w)
	}
	cols := columns([]column{{title: "Album", flex: 3}, {title: "Artist", flex: 2}, {title: "Year", width: 4, from: 84},
		{title: "Tracks", width: 6, right: true, from: 60}, {title: "Length", width: 8, right: true, from: 92},
		{title: "Tags", width: 9, from: 50}, {title: "Lyrics", width: 6, from: 76}, {title: "Echo", width: 7}}, w)
	out := []string{heads(cols)}
	list := m.visibleAlbums()
	if len(list) == 0 {
		return append(out, "", styleFaint.Render("   nothing matches /"+m.filter))
	}
	playing, _ := m.current()
	for i := m.top[Library]; i < min(len(list), m.top[Library]+m.listRows()); i++ {
		a := list[i]
		name := cell{a.Name, styleText}
		if m.live && playing.Path != "" && a.Dir == dirOf(playing) && has(a, playing.Path) {
			name = cell{"▶ " + a.Name, styleAccent}
		}
		tags := cell{"ok", styleSuccess}
		if n := a.ToFix(); n > 0 {
			tags = cell{fmt.Sprintf("%d to fix", n), styleWarning}
		}
		out = append(out, row(cols, []cell{name, {a.Artist, styleSecondary}, {a.Year, styleFaint}, {fmt.Sprint(len(a.Tracks)), styleSecondary},
			{clock(a.Duration()), styleFaint}, tags, part(a.WithLyrics(), len(a.Tracks)), m.echoCell(a)}, i == m.cursor[Library], w))
	}
	return out
}

func dirOf(t library.Track) string { return t.Path[:max(0, strings.LastIndex(t.Path, "/"))] }

func has(a library.Album, path string) bool {
	for _, t := range a.Tracks {
		if t.Path == path {
			return true
		}
	}
	return false
}

func (m Model) trackLines(w int) []string {
	a, _ := m.opened()
	cols := columns([]column{{title: "#", width: 3, right: true}, {title: "Title", flex: 3}, {title: "Artist", flex: 2, from: 70},
		{title: "Length", width: 8, right: true}, {title: "Lyrics", width: 6, from: 60}, {title: "To fix", width: 20, from: 90}}, w)
	info := fmt.Sprintf(" · %s · %s", plural(len(a.Tracks), "track"), clock(a.Duration()))
	out := []string{" " + styleAccent.Render("‹ ") + styleBold.Render(trunc(a.Name, w/2)) + styleSecondary.Render("  "+trunc(a.Artist, w/4)) + styleFaint.Render(info), "", heads(cols)}
	list := m.visibleTracks()
	if len(list) == 0 {
		return append(out, "", styleFaint.Render("   nothing matches /"+m.filter))
	}
	playing, _ := m.current()
	for i := m.top[Library]; i < min(len(list), m.top[Library]+m.listRows()); i++ {
		t := list[i]
		number, title := cell{fmt.Sprint(t.Number), styleFaint}, cell{t.Name(), styleText}
		if t.Number == 0 {
			number.text = "-"
		}
		if m.live && t.Path == playing.Path {
			number, title.style = cell{"▶", styleAccent}, styleAccent
		}
		lyrics := cell{"-", styleFaint}
		if t.Lyrics != "" {
			lyrics = cell{"yes", styleSuccess}
		}
		length := cell{clock(t.Duration), styleFaint}
		if long(t) {
			length.style = styleWarning
		}
		out = append(out, row(cols, []cell{number, title, {t.Artist, styleSecondary}, length, lyrics,
			{strings.Join(a.Problems(t), ", "), styleWarning}}, i == m.cursor[Library], w))
	}
	return out
}

func long(t library.Track) bool { return t.Duration.Minutes() > 30 }

func (m Model) echoLines(w, h int) []string {
	switch {
	case !m.devScanned:
		return empty(w, h, m.spin()+" Looking for the Echo Mini", m.opts.Config.Echo)
	case m.devErr != nil:
		return empty(w, h, "Could not read the Echo Mini", m.devErr.Error())
	case !m.device.Mounted:
		return empty(w, h, "The Echo Mini is not connected", "plug it in and it shows up here by itself")
	}
	used := m.device.Total - m.device.Free
	share := 0.0
	if m.device.Total > 0 {
		share = float64(used) / float64(m.device.Total)
	}
	st := styleAccent
	if share > 0.9 {
		st = styleWarning
	}
	text := fmt.Sprintf("  %s of %s used · %s free", echo.Bytes(used), echo.Bytes(m.device.Total), echo.Bytes(m.device.Free))
	out := []string{"   " + fill(share, max(10, min(40, w-lipgloss.Width(text)-6)), st) + styleSecondary.Render(text), ""}
	cols := columns([]column{{title: "Album", flex: 3}, {title: "Artist", flex: 2, from: 60}, {title: "Tracks", width: 6, right: true, from: 50},
		{title: "Size", width: 8, right: true}, {title: "State", width: 16}}, w)
	out = append(out, heads(cols))
	list := m.echoRows()
	if len(list) == 0 {
		return append(out, "", styleFaint.Render("   nothing here"))
	}
	for i := m.top[Echo]; i < min(len(list), m.top[Echo]+m.listRows()); i++ {
		r := list[i]
		state, n, size := cell{"only here", styleFaint}, 0, int64(0)
		if r.folder != nil {
			n, size = len(r.folder.Tracks), r.folder.Size
		}
		if r.album != nil {
			n, size = len(r.album.Tracks), r.album.Size()
			state = m.echoCell(*r.album)
			if state.text == "changed" {
				state.text = fmt.Sprintf("changed (%d)", r.differ)
			}
		}
		out = append(out, row(cols, []cell{{r.name(), styleText}, {r.artist(), styleSecondary}, {fmt.Sprint(n), styleSecondary}, {echo.Bytes(size), styleFaint}, state}, i == m.cursor[Echo], w))
	}
	return out
}

var phaseText = map[download.Phase]cell{
	download.Queued:      {"queued", styleFaint},
	download.Searching:   {"searching", styleOpen},
	download.Choosing:    {"pick one", styleWarning},
	download.Downloading: {"downloading", styleOpen},
	download.Finishing:   {"tags, art, lyrics", styleOpen},
	download.Done:        {"done", styleSuccess},
	download.Failed:      {"failed", styleError},
	download.Stopped:     {"stopped", styleFaint},
}

func overall(j download.Snapshot) float64 {
	if j.Phase == download.Done || j.Phase == download.Finishing {
		return 1
	}
	if j.Items > 0 {
		return (float64(max(0, j.Item-1)) + j.Percent/100) / float64(j.Items)
	}
	return j.Percent / 100
}

func (m Model) downloadLines(w, h int) []string {
	if len(m.jobs) == 0 {
		return empty(w, h, "No downloads yet", "press n and type Artist - Album, or paste a YouTube link")
	}
	cols := columns([]column{{title: "Download", flex: 1}, {title: "Track", width: 7, right: true, from: 60}, {title: "Progress", width: 24, from: 80}, {title: "State", width: 19}}, w)
	out := []string{heads(cols)}
	for i := m.top[Downloads]; i < min(len(m.jobs), m.top[Downloads]+m.listRows()); i++ {
		j := m.jobs[i]
		state := phaseText[j.Phase]
		if j.Phase == download.Searching || j.Phase == download.Downloading || j.Phase == download.Finishing {
			state.text = m.spin() + " " + state.text
		}
		track, bar := "", ""
		if j.Items > 0 {
			track = fmt.Sprintf("%d/%d", j.Item, j.Items)
		}
		if (j.Phase >= download.Downloading && j.Phase <= download.Done) && overall(j) > 0 {
			n := int(overall(j)*18 + 0.5)
			bar = strings.Repeat("█", n) + strings.Repeat("░", 18-n) + fmt.Sprintf(" %3.0f%%", overall(j)*100)
		}
		out = append(out, row(cols, []cell{{j.Request.Query, styleText}, {track, styleSecondary}, {bar, styleAccent}, state}, i == m.cursor[Downloads], w))
	}
	j, _ := m.selectedJob()
	out = append(out, styleRule.Render(strings.Repeat("─", w)))
	room := h - len(out)
	if j.Phase == download.Choosing {
		out = append(out, " "+styleBold.Render("Which one is it?")+styleFaint.Render("  a playlist gives one file per track"), "")
		room -= 2
		top := max(0, min(m.pick-room/2, len(j.Choices)-room))
		for i := top; i < min(len(j.Choices), top+room); i++ {
			c := j.Choices[i]
			on := m.choosing() && i == m.pick
			out = append(out, row([]column{{width: w - 5}}, []cell{{c.Text, styleText}}, on, w))
		}
		return out
	}
	if j.Phase == download.Failed {
		for _, l := range strings.Split(ansi.Wrap(cmp.Or(j.Err, "it failed"), w-4, ""), "\n") {
			out = append(out, " "+styleError.Render(l))
		}
		out = append(out, "")
		room = h - len(out)
	}
	for _, l := range j.Log[max(0, len(j.Log)-max(0, room)):] {
		out = append(out, " "+styleFaint.Render(trunc(l, w-2)))
	}
	return out
}

func (m Model) previewAlbum() (library.Album, bool) {
	if a, ok := m.selectedAlbum(); ok {
		return a, true
	}
	if r, ok := m.selectedEcho(); ok && m.tab == Echo && r.folder != nil {
		return library.Album{Name: r.folder.Album, Artist: r.folder.Artist, Dir: r.folder.Path, Tracks: r.folder.Tracks}, true
	}
	return library.Album{}, false
}

func coverPath(tracks []library.Track) string {
	for _, t := range tracks {
		if t.Cover {
			return t.Path
		}
	}
	return ""
}

func (m Model) previewCover() (want, bool) {
	a, ok := m.previewAlbum()
	w := m.previewWidth() - 4
	if !ok || w < 10 || lipgloss.ColorProfile() == termenv.Ascii || m.form != nil || m.fix != nil {
		return want{}, false
	}
	path := coverPath(a.Tracks)
	if t, ok := m.selectedTrack(); ok && t.Cover {
		path = t.Path
	}
	cw, h := cover.Fit(w, m.bodyHeight()*45/100, m.ratio)
	if path == "" || h < 4 {
		return want{}, false
	}
	return want{path, cw, h}, true
}

func (m Model) wanted() []want {
	var out []want
	add := func(w want, ok bool) {
		if ok {
			out = append(out, w)
		}
	}
	switch m.tab {
	case Library, Echo:
		add(m.previewCover())
	case Playing:
		add(m.playingCover())
	}
	return out
}

func (m Model) art(c want) []string {
	lines := m.covers.get(c)
	if len(lines) > 0 {
		return lines
	}
	out := make([]string, c.h)
	for i := range out {
		out[i] = lipgloss.NewStyle().Background(colorAccentSurface).Render(strings.Repeat(" ", c.w))
	}
	return out
}

func (m Model) previewLines(w, h int) []string {
	a, ok := m.previewAlbum()
	if !ok {
		return nil
	}
	var out []string
	if c, ok := m.previewCover(); ok {
		pad := strings.Repeat(" ", max(0, (w-c.w)/2))
		for _, l := range m.art(c) {
			out = append(out, pad+l)
		}
		out = append(out, "")
	}
	if t, ok := m.selectedTrack(); ok {
		return append(out, m.trackPreview(a, t, w)...)
	}
	for _, l := range strings.Split(ansi.Wrap(a.Name, w, ""), "\n") {
		out = append(out, styleBold.Render(l))
	}
	out = append(out, styleSecondary.Render(trunc(a.Artist, w)))
	facts := []string{plural(len(a.Tracks), "track"), clock(a.Duration()), echo.Bytes(a.Size())}
	if a.Year != "" {
		facts = append([]string{a.Year}, facts...)
	}
	out = append(out, styleFaint.Render(trunc(strings.Join(facts, " · "), w)))
	if n := a.ToFix(); n > 0 && m.tab == Library {
		out = append(out, styleWarning.Render(trunc(plural(n, "track")+" with tags to fix: F", w)))
	}
	if n := len(a.Tracks) - a.WithCover(); n > 0 {
		out = append(out, styleWarning.Render(plural(n, "track")+" with no cover"))
	}
	n := 0
	for _, t := range a.Tracks {
		if long(t) {
			n++
		}
	}
	if n > 0 {
		out = append(out, styleWarning.Render(trunc(plural(n, "track")+" over 30 minutes, maybe a mix", w)))
	}
	if r, ok := m.selectedEcho(); ok && m.tab == Echo && r.folder != nil {
		out = append(out, styleFaint.Render(trunc("on the Echo: "+r.folder.Name, w)))
	}
	out = append(out, "")
	for i, t := range a.Tracks {
		if len(out) == h-1 && i < len(a.Tracks)-1 {
			out = append(out, styleFaint.Render(fmt.Sprintf("    … %d more", len(a.Tracks)-i)))
			break
		}
		st := styleText
		if cur, ok := m.current(); ok && m.live && cur.Path == t.Path {
			st = styleAccent
		}
		length := clock(t.Duration)
		out = append(out, styleFaint.Render(padLeft(fmt.Sprint(t.Number), 2))+"  "+st.Render(padLine(trunc(t.Name(), w-6-len(length)), w-6-len(length)))+"  "+styleFaint.Render(length))
	}
	return out
}

func (m Model) trackPreview(a library.Album, t library.Track, w int) []string {
	var out []string
	for _, l := range strings.Split(ansi.Wrap(t.Name(), w, ""), "\n") {
		out = append(out, styleBold.Render(l))
	}
	out = append(out, "")
	line := func(k, v string) {
		st := styleText
		if v == "" {
			v, st = "missing", styleWarning
		}
		out = append(out, styleFaint.Render(padLine(k, 13))+st.Render(trunc(v, w-13)))
	}
	number := ""
	if t.Number > 0 {
		number = fmt.Sprint(t.Number)
	}
	line("Artist", t.Artist)
	line("Album artist", t.AlbumArtist)
	line("Album", t.Album)
	line("Year", t.Year)
	line("Track", number)
	line("Format", fmt.Sprintf("%s · %s · %s", strings.ToUpper(t.Format), clock(t.Duration), echo.Bytes(t.Size)))
	if p := a.Problems(t); len(p) > 0 {
		out = append(out, "", styleWarning.Render(trunc("to fix: "+strings.Join(p, ", "), w)))
	}
	if long(t) {
		out = append(out, styleWarning.Render("over 30 minutes, maybe a mix"))
	}
	return out
}
