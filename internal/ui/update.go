package ui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/nandofarias/music-tui/internal/download"
	"github.com/nandofarias/music-tui/internal/echo"
	"github.com/nandofarias/music-tui/internal/library"
	"github.com/nandofarias/music-tui/internal/player"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	if d, ok := msg.(doneMsg); ok {
		cmds = append(cmds, m.serial.wait())
		msg = d.msg
	}
	cmds = append(cmds, m.handle(msg))
	m.clamp()
	m.clampFix()
	m.loadWords()
	for _, w := range m.wanted() {
		cmds = append(cmds, m.covers.load(w))
	}
	if !m.ticking && !m.opts.Frozen && m.busy() {
		m.ticking = true
		cmds = append(cmds, frame())
	}
	return m, tea.Batch(cmds...)
}

func (m *Model) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ratio = m.opts.Cell()
	case frameMsg:
		m.frameNo++
		m.ticking = m.busy()
		if m.ticking {
			return frame()
		}
	case clearMsg:
		if msg.seq == m.statusSeq {
			m.status = ""
		}
	case scannedMsg:
		return m.gotLibrary(msg)
	case deviceMsg:
		m.device, m.devErr, m.devScanned, m.devLoading = msg.device, msg.err, true, false
	case mountMsg:
		cmds := []tea.Cmd{m.watchMount()}
		if msg.mounted != m.device.Mounted && !m.devLoading && !m.ejecting && !m.syncer.active() {
			m.devLoading = true
			cmds = append(cmds, m.scanDevice())
		}
		return tea.Batch(cmds...)
	case ejectedMsg:
		m.ejecting = false
		if msg.err != nil {
			return m.fail("could not eject the Echo Mini: " + msg.err.Error())
		}
		m.device = echo.Device{Mount: m.device.Mount}
		return m.say("safe to unplug the Echo Mini")
	case playerPeek:
		m.play = m.opts.Player.State()
	case playerMsg:
		return tea.Batch(m.waitPlayer(), m.gotPlayer())
	case loadedMsg:
		if msg.seq == m.loadSeq {
			m.live = true
			return m.gotPlayer()
		}
	case downloadsMsg:
		return tea.Batch(m.waitDownloads(), m.gotDownloads())
	case syncMsg:
		return tea.Batch(m.waitSync(), m.gotSync())
	case errMsg:
		if !errors.Is(msg.err, player.ErrStopped) {
			return m.fail(msg.err.Error())
		}
	case savedMsg:
		m.scanning = true
		m.covers.forget()
		note := m.say(fmt.Sprintf("saved the tags of %s", plural(msg.count, "track")))
		if msg.err != nil {
			note = m.fail(msg.err.Error())
		}
		return tea.Batch(note, m.scan())
	case fixFoundMsg:
		return m.fixFound(msg)
	case fixStepMsg:
		return m.waitFix()
	case fixedMsg:
		return m.fixed(msg)
	case trashedMsg:
		return m.trashed(msg)
	case deletedMsg:
		m.devLoading = true
		note := m.say("deleted " + msg.name + " from the Echo Mini")
		if msg.err != nil {
			note = m.fail(msg.err.Error())
		}
		return tea.Batch(note, m.scanDevice())
	case coverMsg:
		if a := m.covers.cache[msg.want]; a != nil {
			a.lines, a.loading = msg.lines, false
		}
	case tea.KeyMsg:
		return m.key(msg)
	}
	return nil
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func (m *Model) gotLibrary(msg scannedMsg) tea.Cmd {
	keep := ""
	if a, ok := m.selectedAlbum(); ok && m.tab == Library && m.inside == "" && len(a.Tracks) > 0 {
		keep = a.Tracks[0].Path
	}
	first := !m.scanned
	m.albums, m.scanErr, m.scanning, m.scanned = msg.albums, msg.err, false, true
	byPath := map[string]library.Track{}
	for _, a := range m.albums {
		for _, t := range a.Tracks {
			byPath[t.Path] = t
		}
	}
	if m.inside != "" {
		if _, ok := byPath[m.inside]; !ok {
			m.inside = ""
			m.cursor[Library], m.top[Library] = m.outer, m.outerTop
		}
	}
	if keep != "" {
		for i, a := range m.visibleAlbums() {
			if slices.ContainsFunc(a.Tracks, func(t library.Track) bool { return t.Path == keep }) {
				m.cursor[Library] = i
			}
		}
	}
	for i, t := range m.queue {
		if fresh, ok := byPath[t.Path]; ok {
			m.queue[i] = fresh
		}
	}
	if first && len(m.queue) == 0 {
		m.restore(byPath)
	}
	m.wordsPath = ""
	return nil
}

func (m *Model) restore(byPath map[string]library.Track) {
	for i, path := range m.opts.State.Queue {
		t, ok := byPath[path]
		if !ok {
			continue
		}
		if i == m.opts.State.Index {
			m.at, m.resume = len(m.queue), m.opts.State.Position
		}
		m.queue = append(m.queue, t)
	}
	m.cursor[Playing] = m.at
}

func (m *Model) gotPlayer() tea.Cmd {
	before := m.play.Err
	m.play = m.opts.Player.State()
	if m.live {
		switch {
		case m.play.Playing && m.play.Index >= 0:
			if m.cursor[Playing] == m.at {
				m.cursor[Playing] = m.play.Index
			}
			m.at, m.resume = m.play.Index, m.play.Position
		case m.play.Err == player.ErrStopped.Error():
			m.live = false
		default:
			m.live, m.at, m.resume = false, 0, 0
		}
	}
	if m.play.Err != "" && m.play.Err != before {
		return m.fail(m.play.Err)
	}
	return nil
}

func (m *Model) gotDownloads() tea.Cmd {
	keep, had := m.selectedJob()
	m.jobs = m.opts.Downloads.Jobs()
	var cmds []tea.Cmd
	for i, j := range m.jobs {
		if had && j.ID == keep.ID {
			m.cursor[Downloads] = i
		}
		was := m.phases[j.ID]
		m.phases[j.ID] = j.Phase
		if was == j.Phase {
			continue
		}
		switch j.Phase {
		case download.Choosing:
			if m.tab != Downloads {
				cmds = append(cmds, m.say("pick a result for "+j.Request.Query+" on tab 3"))
			}
		case download.Done, download.Failed, download.Stopped:
			m.scanning = true
			cmds = append(cmds, m.scan())
			if j.Phase == download.Done {
				cmds = append(cmds, m.say("downloaded "+j.Request.Query))
			} else if j.Phase == download.Failed {
				cmds = append(cmds, m.fail("download failed: "+j.Err))
			}
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) gotSync() tea.Cmd {
	var cmds []tea.Cmd
	for _, o := range m.syncer.take() {
		switch {
		case o.err == nil:
			cmds = append(cmds, m.say(o.album.Name+" is on the Echo Mini"))
		case strings.Contains(o.err.Error(), "context canceled"):
			cmds = append(cmds, m.say("sync stopped; the old copy is untouched"))
		default:
			cmds = append(cmds, m.fail(o.album.Name+": "+o.err.Error()))
		}
		if !m.devLoading {
			m.devLoading = true
			cmds = append(cmds, m.scanDevice())
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) clamp() {
	for t := range m.cursor {
		saved := m.tab
		m.tab = Tab(t)
		n, room := m.count(), max(1, m.listRows())
		m.tab = saved
		m.cursor[t] = max(0, min(m.cursor[t], n-1))
		m.top[t] = max(0, min(m.top[t], n-room))
		if m.cursor[t] < m.top[t] {
			m.top[t] = m.cursor[t]
		}
		if m.cursor[t] >= m.top[t]+room {
			m.top[t] = m.cursor[t] - room + 1
		}
	}
	if j, ok := m.selectedJob(); ok {
		m.pick = max(0, min(m.pick, len(j.Choices)-1))
	}
}

func (m *Model) key(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	switch {
	case m.ask != nil:
		q := m.ask
		m.ask = nil
		if k == "y" || k == "Y" {
			return q.yes(m)
		}
		if k == "ctrl+c" {
			return tea.Quit
		}
		return m.say("cancelled")
	case m.form != nil:
		return m.formKey(msg)
	case m.fetch != nil:
		return m.fetchKey(msg)
	case m.fix != nil:
		return m.fixKey(k)
	case m.typing:
		return m.filterKey(msg)
	}
	id := action(m.tab, k)
	if m.choosing() {
		j, _ := m.selectedJob()
		switch id {
		case "down":
			m.pick = min(m.pick+1, len(j.Choices)-1)
			return nil
		case "up":
			m.pick = max(0, m.pick-1)
			return nil
		case "enter":
			m.picking = 0
			m.opts.Downloads.Choose(j.ID, j.Choices[m.pick].Number)
			return nil
		case "back":
			m.picking = 0
			return nil
		}
	}
	return m.do(id)
}

func (m *Model) filterKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.Type {
	case tea.KeyEsc:
		m.typing, m.filter = false, ""
	case tea.KeyEnter:
		m.typing = false
	case tea.KeyCtrlC:
		return tea.Quit
	case tea.KeyBackspace:
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		m.filter += string(msg.Runes)
	}
	m.cursor[m.tab], m.top[m.tab] = 0, 0
	return nil
}

func (m *Model) goTo(t Tab) {
	if m.tab != t {
		m.filter = ""
	}
	m.tab = t
}

func (m *Model) do(id string) tea.Cmd {
	t := m.tab
	page := max(1, m.listRows()-1)
	switch id {
	case "down":
		m.cursor[t]++
	case "up":
		m.cursor[t]--
	case "top":
		m.cursor[t] = 0
	case "bottom":
		m.cursor[t] = m.count() - 1
	case "pagedown", "pageup":
		if id == "pageup" {
			page = -page
		}
		if t == Playing && !m.words.Synced {
			m.wordsOff = max(0, min(m.wordsOff+page/2, len(m.words.Lines)-1))
			return nil
		}
		m.cursor[t] += page
	case "tab1", "tab2", "tab3", "tab4":
		m.goTo(Tab(id[3] - '1'))
	case "nexttab":
		m.goTo((t + 1) % 4)
	case "prevtab":
		m.goTo((t + 3) % 4)
	case "filter":
		m.typing = true
	case "back":
		return m.back()
	case "preview":
		m.preview = 1
		if m.previewShown() {
			m.preview = -1
		}
	case "help":
		m.help = !m.help
	case "eject":
		return m.eject()
	case "refresh":
		if m.ejecting {
			return m.say("ejecting the Echo Mini")
		}
		m.scanning, m.devLoading = true, true
		return tea.Batch(m.say("scanning"), m.scan(), m.scanDevice())
	case "quit":
		return m.quit()
	case "enter":
		return m.enter()
	case "play":
		return m.playSelected()
	case "add":
		return m.enqueue()
	case "edit":
		return m.edit()
	case "fix":
		return m.openFix()
	case "new":
		in := textinput.New()
		in.Prompt = ""
		in.Placeholder = "Artist - Album, or a YouTube link"
		in.Cursor.SetMode(0)
		in.Focus()
		m.fetch = &fetch{input: in}
	case "sync":
		return m.sync()
	case "syncall":
		return m.syncAll()
	case "stop":
		return m.stop()
	case "retry":
		if j, ok := m.selectedJob(); ok {
			if j.Phase != download.Failed && j.Phase != download.Stopped {
				return m.say("only a failed or stopped download can be retried")
			}
			m.picking, m.pick = j.ID, 0
			m.opts.Downloads.Retry(j.ID)
		}
	case "remove":
		return m.remove()
	case "all":
		if len(m.queue) == 0 {
			return m.say("the queue is empty")
		}
		m.ask = &question{text: "clear the queue and stop the music?", yes: (*Model).clearQueue}
	case "moveup":
		return m.move(-1)
	case "movedown":
		return m.move(1)
	case "open":
		return m.reveal()
	default:
		return m.control(id)
	}
	return nil
}

func (m *Model) back() tea.Cmd {
	switch {
	case m.help:
		m.help = false
	case m.filter != "":
		m.filter = ""
		m.cursor[m.tab] = 0
	case m.tab == Library && m.inside != "":
		m.inside = ""
		m.cursor[Library], m.top[Library] = m.outer, m.outerTop
	}
	return nil
}

func (m *Model) quit() tea.Cmd {
	var busy []string
	if n := m.opts.Downloads.Active(); n > 0 {
		busy = append(busy, plural(n, "download"))
	}
	if m.syncer.active() {
		busy = append(busy, "the sync")
	}
	if m.fixer.active() {
		busy = append(busy, "the fix")
	}
	if len(busy) == 0 {
		return tea.Quit
	}
	m.ask = &question{text: "stop " + strings.Join(busy, " and ") + " and quit?", yes: func(*Model) tea.Cmd { return tea.Quit }}
	return nil
}

func (m *Model) enter() tea.Cmd {
	switch m.tab {
	case Library:
		if m.inside != "" {
			return m.playSelected()
		}
		if a, ok := m.selectedAlbum(); ok {
			m.outer, m.outerTop = m.cursor[Library], m.top[Library]
			if m.filter != "" {
				m.outer = slices.IndexFunc(m.albums, func(o library.Album) bool { return o.Key() == a.Key() })
			}
			m.inside, m.filter = a.Tracks[0].Path, ""
			m.cursor[Library], m.top[Library] = 0, 0
		}
	case Playing:
		if m.cursor[Playing] < len(m.queue) {
			return m.jump(m.cursor[Playing])
		}
	case Downloads:
		if j, ok := m.selectedJob(); ok && j.Phase == download.Choosing {
			m.picking, m.pick = j.ID, 0
		}
	}
	return nil
}

func (m *Model) load(from time.Duration) tea.Cmd {
	paths := make([]string, len(m.queue))
	for i, t := range m.queue {
		paths[i] = t.Path
	}
	m.loadSeq++
	m.live = false
	at := m.at
	return m.serial.do(func() error { return m.opts.Player.Load(paths, at, from) }, loadedMsg{m.loadSeq})
}

func (m *Model) playSelected() tea.Cmd {
	a, ok := m.selectedAlbum()
	if !ok {
		return m.say("nothing to play here")
	}
	m.queue, m.at, m.resume = slices.Clone(a.Tracks), 0, 0
	if t, ok := m.selectedTrack(); ok {
		m.at = slices.IndexFunc(m.queue, func(o library.Track) bool { return o.Path == t.Path })
	}
	m.cursor[Playing] = m.at
	return m.load(0)
}

func (m *Model) enqueue() tea.Cmd {
	var add []library.Track
	name := ""
	if t, ok := m.selectedTrack(); ok {
		add, name = []library.Track{t}, t.Name()
	} else if a, ok := m.selectedAlbum(); ok {
		add, name = a.Tracks, a.Name
	}
	if len(add) == 0 {
		return m.say("nothing to add here")
	}
	m.queue = append(slices.Clone(m.queue), add...)
	cmds := []tea.Cmd{m.say("added " + name + " to the queue")}
	if m.live {
		for _, t := range add {
			cmds = append(cmds, m.serial.do(func() error { return m.opts.Player.Append(t.Path) }, playerPeek{}))
		}
	} else if m.loadSeq > 0 && m.play.Playing {
		cmds = append(cmds, m.load(m.resume))
	}
	return tea.Batch(cmds...)
}

func (m *Model) jump(i int) tea.Cmd {
	m.at, m.resume = i, 0
	if !m.live {
		return m.load(0)
	}
	p := m.opts.Player
	return m.serial.do(func() error { return errors.Join(p.Jump(i), p.Pause(false)) }, playerPeek{})
}

func (m *Model) control(id string) tea.Cmd {
	p := m.opts.Player
	switch id {
	case "louder", "quieter":
		v := m.play.Volume + 5
		if id == "quieter" {
			v = m.play.Volume - 5
		}
		m.play.Volume = max(0, min(100, v))
		v = m.play.Volume
		return tea.Batch(m.say(fmt.Sprintf("volume %d%%", v)), m.serial.do(func() error { return p.SetVolume(v) }, playerPeek{}))
	case "pause", "next", "prev", "back5", "forward5":
	default:
		return nil
	}
	if len(m.queue) == 0 {
		return m.say("the queue is empty: press p on an album")
	}
	switch id {
	case "pause":
		if !m.live {
			return m.load(m.resume)
		}
		paused := !m.play.Paused
		m.play.Paused = paused
		return m.serial.do(func() error { return p.Pause(paused) }, playerPeek{})
	case "next":
		if m.at+1 >= len(m.queue) {
			return m.say("this is the last track")
		}
		return m.jump(m.at + 1)
	case "prev":
		if m.at == 0 || m.resume > 3*time.Second {
			if !m.live {
				m.resume = 0
				return nil
			}
			return m.serial.do(p.Restart, playerPeek{})
		}
		return m.jump(m.at - 1)
	case "back5", "forward5":
		if !m.live {
			return nil
		}
		d := 5 * time.Second
		if id == "back5" {
			d = -d
		}
		return m.serial.do(func() error { return p.Seek(d) }, playerPeek{})
	}
	return nil
}

func (m *Model) clearQueue() tea.Cmd {
	m.queue, m.at, m.resume, m.live = nil, 0, 0, false
	m.loadSeq++
	return m.serial.do(m.opts.Player.Stop, playerPeek{})
}

func (m *Model) move(by int) tea.Cmd {
	from := m.cursor[Playing]
	to := from + by
	if to < 0 || to >= len(m.queue) || from >= len(m.queue) {
		return nil
	}
	m.queue = slices.Clone(m.queue)
	m.queue[from], m.queue[to] = m.queue[to], m.queue[from]
	switch m.at {
	case from:
		m.at = to
	case to:
		m.at = from
	}
	m.cursor[Playing] = to
	if !m.live {
		return nil
	}
	return m.serial.do(func() error { return m.opts.Player.Move(from, to) }, playerPeek{})
}

func (m *Model) dequeue(i int) tea.Cmd {
	if i >= len(m.queue) {
		return nil
	}
	if len(m.queue) == 1 {
		return m.clearQueue()
	}
	m.queue = slices.Delete(slices.Clone(m.queue), i, i+1)
	switch {
	case i < m.at:
		m.at--
	case i == m.at:
		m.resume = 0
		m.at = min(m.at, len(m.queue)-1)
	}
	if !m.live {
		return nil
	}
	p := m.opts.Player
	return m.serial.do(func() error { return p.Remove(i) }, playerPeek{})
}

func (m *Model) remove() tea.Cmd {
	switch m.tab {
	case Playing:
		return m.dequeue(m.cursor[Playing])
	case Library:
		return m.trash()
	case Downloads:
		if j, ok := m.selectedJob(); ok {
			if j.Phase.Active() {
				return m.say("it is running: K stops it")
			}
			m.opts.Downloads.Remove(j.ID)
		}
	case Echo:
		r, ok := m.selectedEcho()
		if !ok {
			return nil
		}
		if r.folder == nil {
			return m.say("it is not on the Echo Mini")
		}
		if m.syncer.active() {
			return m.say("wait for the sync to finish")
		}
		if m.ejecting {
			return m.say("ejecting the Echo Mini")
		}
		f, mount := *r.folder, m.opts.Config.Echo
		text := fmt.Sprintf("delete %s from the Echo Mini (%s, %s)?", f.Name, plural(len(f.Tracks), "track"), echo.Bytes(f.Size))
		if r.album == nil {
			text = strings.TrimSuffix(text, "?") + ", not in your library?"
		}
		m.ask = &question{text: text, yes: func(m *Model) tea.Cmd {
			m.devLoading = true
			return tea.Batch(m.say("deleting "+f.Name), func() tea.Msg { return deletedMsg{f.Name, echo.Delete(mount, f)} })
		}}
	}
	return nil
}

func (m *Model) stop() tea.Cmd {
	if m.tab == Downloads {
		if j, ok := m.selectedJob(); ok && (j.Phase.Active() || j.Phase == download.Queued) {
			m.opts.Downloads.Stop(j.ID)
			return m.say("stopping " + j.Request.Query)
		}
		return m.say("nothing is running here")
	}
	if m.tab == Library && m.fixer.active() {
		m.fixer.stop()
		return m.say("stopping the fix; what is done stays")
	}
	if !m.syncer.active() {
		return m.say("nothing is running here")
	}
	m.syncer.stop()
	return m.say("stopping the sync")
}

func (m *Model) reveal() tea.Cmd {
	path := ""
	if t, ok := m.selectedTrack(); ok {
		path = t.Path
	} else if a, ok := m.selectedAlbum(); ok {
		path = a.Dir
	} else if r, ok := m.selectedEcho(); ok && m.tab == Echo && r.folder != nil {
		path = r.folder.Path
	} else if m.tab == Playing && m.cursor[Playing] < len(m.queue) {
		path = m.queue[m.cursor[Playing]].Path
	} else {
		path = m.opts.Config.Library
	}
	open := m.opts.Reveal
	return func() tea.Msg {
		if err := open(path); err != nil {
			return errMsg{err}
		}
		return playerPeek{}
	}
}

func (m *Model) startSync(albums ...library.Album) tea.Cmd {
	var list []request
	for _, a := range albums {
		s, _ := m.device.Compare(a)
		list = append(list, request{a, s == echo.Changed})
	}
	m.syncer.add(m.opts.Config.Echo, list...)
	if len(albums) == 1 {
		return m.say("syncing " + albums[0].Name)
	}
	return m.say("syncing " + plural(len(albums), "album"))
}

func (m *Model) eject() tea.Cmd {
	switch {
	case m.ejecting:
		return nil
	case m.syncer.active():
		return m.say("a sync is running: wait, or stop it with K on tab 4")
	case m.devLoading:
		return m.say("still reading the Echo Mini, try again in a moment")
	case !m.device.Mounted:
		return m.say("the Echo Mini is not connected")
	}
	m.ejecting = true
	eject, mount := m.opts.Eject, m.opts.Config.Echo
	return tea.Batch(m.say("ejecting the Echo Mini"), func() tea.Msg { return ejectedMsg{eject(mount)} })
}

func (m *Model) syncReady() (tea.Cmd, bool) {
	switch {
	case m.ejecting:
		return m.say("ejecting the Echo Mini"), false
	case !m.device.Mounted && m.devLoading:
		return m.say("still looking for the Echo Mini"), false
	case !m.device.Mounted:
		return m.say("the Echo Mini is not connected"), false
	case m.devLoading && !m.syncer.active():
		return m.say("still reading the Echo Mini"), false
	}
	return nil, true
}

func (m *Model) sync() tea.Cmd {
	if cmd, ok := m.syncReady(); !ok {
		return cmd
	}
	a, ok := m.selectedAlbum()
	if !ok {
		return m.say("this is only on the Echo Mini")
	}
	if m.syncer.has(a.Key()) {
		return m.say("it is already syncing")
	}
	if m.fixer.has(a.Dir) {
		return m.say("it is being fixed: sync it after")
	}
	status, _ := m.device.Compare(a)
	if status == echo.Synced {
		return m.say(a.Name + " is already on the Echo Mini")
	}
	if need := a.Size() + 16<<20; !m.syncer.active() && need > m.device.Free {
		return m.fail(fmt.Sprintf("not enough space: %s needs %s, %s free", a.Name, echo.Bytes(need), echo.Bytes(m.device.Free)))
	}
	if status == echo.Missing {
		return m.startSync(a)
	}
	f, _ := m.device.Find(a)
	text := "replace " + f.Name + " on the Echo Mini?"
	if n := m.device.Extra(a); n > 0 {
		text = fmt.Sprintf("replace %s on the Echo Mini? %s there not in your copy will be deleted.", f.Name, plural(n, "track"))
	}
	m.ask = &question{text: text, yes: func(m *Model) tea.Cmd { return m.startSync(a) }}
	return nil
}

func (m *Model) syncAll() tea.Cmd {
	if cmd, ok := m.syncReady(); !ok {
		return cmd
	}
	list := m.pending()
	if len(list) == 0 {
		return m.say("everything is on the Echo Mini")
	}
	var size int64
	changed, extra := 0, 0
	for _, a := range list {
		size += a.Size()
		if s, _ := m.device.Compare(a); s == echo.Changed {
			changed++
			extra += m.device.Extra(a)
		}
	}
	text := fmt.Sprintf("sync %s (%s, %s free)?", plural(len(list), "album"), echo.Bytes(size), echo.Bytes(m.device.Free))
	if changed > 0 {
		text += fmt.Sprintf(" %d replace what is there.", changed)
	}
	if extra > 0 {
		text += fmt.Sprintf(" %s not in your copy will be deleted.", plural(extra, "track"))
	}
	m.ask = &question{text: text, yes: func(m *Model) tea.Cmd { return m.startSync(list...) }}
	return nil
}

func (m *Model) fetchKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		m.fetch = nil
		return nil
	case "tab", "shift+tab":
		m.fetch.song = !m.fetch.song
		m.fetch.input.Placeholder = "Artist - Album, or a YouTube link"
		if m.fetch.song {
			m.fetch.input.Placeholder = "Artist - Song, or a YouTube link"
		}
		return nil
	case "enter":
		q := strings.TrimSpace(m.fetch.input.Value())
		if q == "" {
			return nil
		}
		id := m.opts.Downloads.Add(download.Request{Query: q, Song: m.fetch.song})
		m.fetch, m.picking, m.pick = nil, id, 0
		m.goTo(Downloads)
		m.jobs = m.opts.Downloads.Jobs()
		m.cursor[Downloads] = max(0, slices.IndexFunc(m.jobs, func(j download.Snapshot) bool { return j.ID == id }))
		return nil
	}
	var cmd tea.Cmd
	m.fetch.input, cmd = m.fetch.input.Update(msg)
	return cmd
}
