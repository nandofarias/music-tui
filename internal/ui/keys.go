package ui

import (
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/key"
)

type Tab int

const (
	Library Tab = iota
	Playing
	Downloads
	Echo
)

var tabNames = []string{"Library", "Playing", "Downloads", "Echo Mini"}

var every = []Tab{Library, Playing, Downloads, Echo}

type entry struct {
	id    string
	keys  []string
	label string
	desc  string
	tabs  []Tab
	group string
	per   map[Tab]string
}

func on(t ...Tab) []Tab { return t }

const (
	groupTab    = "TAB"
	groupPlayer = "PLAYER"
	groupView   = "VIEW"
)

var registry = []entry{
	{id: "enter", keys: []string{"enter"}, label: "enter", desc: "open", tabs: on(Library, Playing, Downloads), group: groupTab, per: map[Tab]string{
		Library: "open the album; on a track, play from it", Playing: "play this track", Downloads: "pick a result"}},
	{id: "play", keys: []string{"p"}, label: "p", desc: "play", tabs: on(Library, Echo), group: groupTab, per: map[Tab]string{
		Library: "play the album, or from this track", Echo: "play your copy"}},
	{id: "add", keys: []string{"a"}, label: "a", desc: "add to the queue", tabs: on(Library, Echo), group: groupTab},
	{id: "edit", keys: []string{"e"}, label: "e", desc: "edit tags", tabs: on(Library), group: groupTab},
	{id: "fix", keys: []string{"F"}, label: "F", desc: "fix the album: tags, order, lyrics, songs", tabs: on(Library), group: groupTab},
	{id: "sync", keys: []string{"s"}, label: "s", desc: "sync to the Echo Mini", tabs: on(Library, Echo), group: groupTab},
	{id: "syncall", keys: []string{"S"}, label: "S", desc: "sync all missing and changed", tabs: on(Library, Echo), group: groupTab},
	{id: "eject", keys: []string{"E"}, label: "E", desc: "eject the Echo Mini", tabs: every, group: groupTab},
	{id: "retry", keys: []string{"r"}, label: "r", desc: "retry", tabs: on(Downloads), group: groupTab},
	{id: "stop", keys: []string{"K"}, label: "K", desc: "stop", tabs: on(Library, Downloads, Echo), group: groupTab, per: map[Tab]string{
		Library: "stop the fix or the sync", Echo: "stop the sync", Downloads: "stop the download"}},
	{id: "remove", keys: []string{"x"}, label: "x", desc: "remove", tabs: every, group: groupTab, per: map[Tab]string{
		Library: "move the album or track to the Trash (asks)", Playing: "remove from the queue", Downloads: "remove from this list", Echo: "delete from the Echo Mini (asks)"}},
	{id: "all", keys: []string{"X"}, label: "X", desc: "clear the queue (asks)", tabs: on(Playing), group: groupTab},
	{id: "moveup", keys: []string{"shift+up"}, label: "shift+↑", desc: "move up in the queue", tabs: on(Playing), group: groupTab},
	{id: "movedown", keys: []string{"shift+down"}, label: "shift+↓", desc: "move down in the queue", tabs: on(Playing), group: groupTab},
	{id: "open", keys: []string{"o"}, label: "o", desc: "show in Finder", tabs: every, group: groupTab},
	{id: "new", keys: []string{"n"}, label: "n", desc: "download an album or song", tabs: every, group: groupTab},

	{id: "pause", keys: []string{" "}, label: "space", desc: "play, pause", tabs: every, group: groupPlayer},
	{id: "next", keys: []string{">", "."}, label: ">", desc: "next track", tabs: every, group: groupPlayer},
	{id: "prev", keys: []string{"<", ","}, label: "<", desc: "restart, or previous track", tabs: every, group: groupPlayer},
	{id: "back5", keys: []string{"left"}, label: "←", desc: "back 5 seconds", tabs: every, group: groupPlayer},
	{id: "forward5", keys: []string{"right"}, label: "→", desc: "forward 5 seconds", tabs: every, group: groupPlayer},
	{id: "louder", keys: []string{"=", "+"}, label: "+", desc: "louder", tabs: every, group: groupPlayer},
	{id: "quieter", keys: []string{"-"}, label: "-", desc: "quieter", tabs: every, group: groupPlayer},

	{id: "down", keys: []string{"j", "down"}, label: "↓/j", desc: "move down", tabs: every, group: groupView},
	{id: "up", keys: []string{"k", "up"}, label: "↑/k", desc: "move up", tabs: every, group: groupView},
	{id: "top", keys: []string{"g", "home"}, label: "g", desc: "top", tabs: every, group: groupView},
	{id: "bottom", keys: []string{"G", "end"}, label: "G", desc: "bottom", tabs: every, group: groupView},
	{id: "pagedown", keys: []string{"ctrl+d", "pgdown"}, label: "ctrl+d", desc: "page down", tabs: every, group: groupView},
	{id: "pageup", keys: []string{"ctrl+u", "pgup"}, label: "ctrl+u", desc: "page up", tabs: every, group: groupView},
	{id: "tab1", keys: []string{"1"}, label: "1-4", desc: "go to tab", tabs: every, group: groupView},
	{id: "tab2", keys: []string{"2"}, tabs: every},
	{id: "tab3", keys: []string{"3"}, tabs: every},
	{id: "tab4", keys: []string{"4"}, tabs: every},
	{id: "nexttab", keys: []string{"tab"}, label: "tab", desc: "next tab", tabs: every, group: groupView},
	{id: "prevtab", keys: []string{"shift+tab"}, label: "shift+tab", desc: "previous tab", tabs: every, group: groupView},
	{id: "filter", keys: []string{"/"}, label: "/", desc: "filter", tabs: on(Library, Echo), group: groupView},
	{id: "back", keys: []string{"esc"}, label: "esc", desc: "back, clear the filter", tabs: every, group: groupView},
	{id: "preview", keys: []string{`\`}, label: `\`, desc: "toggle preview", tabs: on(Library, Echo), group: groupView},
	{id: "refresh", keys: []string{"ctrl+r"}, label: "ctrl+r", desc: "scan again", tabs: every, group: groupView},
	{id: "help", keys: []string{"?"}, label: "?", desc: "help", tabs: every, group: groupView},
	{id: "quit", keys: []string{"q", "ctrl+c"}, label: "q", desc: "quit", tabs: every, group: groupView},
}

func action(t Tab, k string) string {
	for _, e := range registry {
		if slices.Contains(e.tabs, t) && slices.Contains(e.keys, k) {
			return e.id
		}
	}
	return ""
}

func (e entry) binding(t Tab) key.Binding {
	desc := e.desc
	if d := e.per[t]; d != "" {
		desc = d
	}
	return key.NewBinding(key.WithKeys(e.keys...), key.WithHelp(e.label, desc))
}

func heading(s string) key.Binding {
	return key.NewBinding(key.WithKeys("\x00"+s), key.WithHelp(s, ""))
}

func helpSections(t Tab) [][]key.Binding {
	var out [][]key.Binding
	for _, g := range []string{groupTab, groupPlayer, groupView} {
		title := g
		if g == groupTab {
			title = strings.ToUpper(tabNames[t])
		}
		col := []key.Binding{heading(title)}
		for _, e := range registry {
			if e.group == g && slices.Contains(e.tabs, t) {
				col = append(col, e.binding(t))
			}
		}
		out = append(out, col)
	}
	return out
}

type hint struct{ key, text string }
