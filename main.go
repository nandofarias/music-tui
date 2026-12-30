package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/nandofarias/music-tui/internal/library"
	"github.com/nandofarias/music-tui/internal/metadata"
	"github.com/nandofarias/music-tui/internal/player"
	echoSync "github.com/nandofarias/music-tui/internal/sync"
)

type mode int

const (
	modeBrowser mode = iota
	modeEdit
)

type node struct {
	label string
	track *library.Track
	depth int
}

type model struct {
	nodes      []node
	cursor     int
	expanded   map[string]bool
	artists    []library.Artist
	mode       mode
	editField  int // 0=title, 1=artist, 2=album artist, 3=album, 4=year
	editValue  string
	editTrack  *library.Track
	player     *player.Player
	syncStatus string
	syncing    bool
}

type syncDoneMsg struct {
	err error
}

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func buildNodes(artists []library.Artist, expanded map[string]bool) []node {
	var nodes []node
	for _, a := range artists {
		nodes = append(nodes, node{label: a.Name, depth: 0})
		if !expanded[a.Name] {
			continue
		}
		for _, al := range a.Albums {
			key := a.Name + "/" + al.Name
			nodes = append(nodes, node{label: al.Name, depth: 1})
			if !expanded[key] {
				continue
			}
			for i := range al.Tracks {
				t := al.Tracks[i]
				title := t.Title
				if title == "" {
					title = t.Name
				}
				nodes = append(nodes, node{label: title, track: &t, depth: 2})
			}
		}
	}
	return nodes
}

func initModel() model {
	tracks, _ := library.Scan(os.ExpandEnv("$HOME/Music/Downloads"))
	artists := library.BuildTree(tracks)
	expanded := make(map[string]bool)
	return model{
		artists:  artists,
		expanded: expanded,
		nodes:    buildNodes(artists, expanded),
		player:   player.New(),
	}
}

func (m model) Init() tea.Cmd {
	return tickCmd()
}

var editFields = []string{"title", "artist", "albumartist", "album", "date"}
var editLabels = []string{"Title", "Artist", "Album Artist", "Album", "Year"}

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("212")).
			PaddingLeft(2)

	artistStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("99"))

	albumStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("243"))

	trackStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252"))

	cursorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("212")).
			Bold(true)

	nowPlayingStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("42")).
			PaddingLeft(2)

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241")).
			PaddingLeft(2)

	editLabelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("99")).
			Width(16)

	editValueStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252"))

	editActiveStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("212")).
			Bold(true)
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		return m, tickCmd()
	case syncDoneMsg:
		m.syncing = false
		if msg.err != nil {
			m.syncStatus = fmt.Sprintf("Sync failed: %s", msg.err)
		} else {
			m.syncStatus = "Sync complete! ✅"
		}
		return m, nil
	default:
		_ = msg
	}

	if m.mode == modeEdit {
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "esc":
				m.mode = modeBrowser
			case "tab", "down", "j":
				// Save current field
				metadata.SetTag(m.editTrack.Path,
					editFields[m.editField], m.editValue)
				// Next field
				m.editField = (m.editField + 1) % len(editFields)
				m.editValue = getFieldValue(m.editTrack,
					m.editField)
			case "shift+tab", "up", "k":
				metadata.SetTag(m.editTrack.Path,
					editFields[m.editField], m.editValue)
				m.editField = (m.editField - 1 + len(editFields)) %
					len(editFields)
				m.editValue = getFieldValue(m.editTrack,
					m.editField)
			case "enter":
				metadata.SetTag(m.editTrack.Path,
					editFields[m.editField], m.editValue)
				m.mode = modeBrowser
				// Rescan to pick up changes
				tracks, _ :=
					library.Scan(os.ExpandEnv("$HOME/Music/Downloads"))
				m.artists = library.BuildTree(tracks)
				m.nodes = buildNodes(m.artists, m.expanded)
			case "backspace":
				if len(m.editValue) > 0 {
					m.editValue = m.editValue[:len(m.editValue)-1]
				}
			default:
				if len(msg.String()) == 1 {
					m.editValue += msg.String()
				}
			}
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "j", "down":
			if m.cursor < len(m.nodes)-1 {
				m.cursor++
			}
		case "k", "up":
			if m.cursor > 0 {
				m.cursor--
			}
		case "e":
			if m.cursor < len(m.nodes) && m.nodes[m.cursor].track != nil {
				t := m.nodes[m.cursor].track
				m.mode = modeEdit
				m.editTrack = t
				m.editField = 0
				m.editValue = t.Title
			}
		case " ":
			if m.player.State() == player.Stopped {
				if m.cursor < len(m.nodes) && m.nodes[m.cursor].track != nil {
					t := m.nodes[m.cursor].track
					title := t.Title
					if title == "" {
						title = t.Name
					}
					m.player.Play(t.Path, title, t.Artist)
				}
			} else {
				m.player.TogglePause()
			}
		case "enter", "l":
			if m.cursor < len(m.nodes) {
				n := m.nodes[m.cursor]
				if n.track != nil {
					title := n.track.Title
					if title == "" {
						title = n.track.Name
					}
					m.player.Play(n.track.Path, title, n.track.Artist)
				} else if n.depth == 0 {
					m.expanded[n.label] = !m.expanded[n.label]
					m.nodes = buildNodes(m.artists, m.expanded)
				} else if n.depth == 1 {
					for i := m.cursor - 1; i >= 0; i-- {
						if m.nodes[i].depth == 0 {
							key := m.nodes[i].label + "/" + n.label
							m.expanded[key] = !m.expanded[key]
							break
						}
					}
					m.nodes = buildNodes(m.artists, m.expanded)
				}
			}
		case "s":
			if m.syncing {
				m.syncStatus = "Already syncing, wait..."
				break
			}
			if m.cursor < len(m.nodes) {
				n := m.nodes[m.cursor]
				if n.depth == 1 {
					if !echoSync.IsMounted() {
						m.syncStatus = "Echo Mini not mounted!"
						break
					}
					var artistName string
					for i := m.cursor - 1; i >= 0; i-- {
						if m.nodes[i].depth == 0 {
							artistName = m.nodes[i].label
							break
						}
					}
					for _, a := range m.artists {
						if a.Name == artistName {
							for _, al := range a.Albums {
								if al.Name == n.label {
									m.syncing = true
									m.syncStatus = fmt.Sprintf("Syncing %s...", al.Name)
									artist := artistName
									album := al
									return m, func() tea.Msg {
										err := echoSync.SyncAlbum(artist, album, nil)
										return syncDoneMsg{err: err}
									}
								}
							}
							break
						}
					}
				}
			}
		}
	}
	return m, nil
}

func getFieldValue(t *library.Track, field int) string {
	switch field {
	case 0:
		return t.Title
	case 1:
		return t.Artist
	case 2:
		return t.AlbumArtist
	case 3:
		return t.Album
	case 4:
		return fmt.Sprintf("%d", t.Year)
	}
	return ""
}

func (m model) View() string {
	var b strings.Builder

	b.WriteString("\n")
	b.WriteString(titleStyle.Render(fmt.Sprintf("🎵 music-tui (%d artists)", len(m.artists))))
	b.WriteString("\n\n")

	if m.mode == modeEdit {
		b.WriteString(titleStyle.Render(fmt.Sprintf("🏷️  Editing: %s", m.editTrack.Name)))
		b.WriteString("\n\n")
		values := []string{
			m.editTrack.Title, m.editTrack.Artist,
			m.editTrack.AlbumArtist,
			m.editTrack.Album, fmt.Sprintf("%d", m.editTrack.Year),
		}
		for i, label := range editLabels {
			cursor := "  "
			if i == m.editField {
				cursor = cursorStyle.Render("▸ ")
				val := editActiveStyle.Render(m.editValue + "█")
				fmt.Fprintf(&b, "  %s%s%s\n", cursor, editLabelStyle.Render(label+":"), val)
			} else {
				fmt.Fprintf(&b, "  %s%s%s\n", cursor, editLabelStyle.Render(label+":"), editValueStyle.Render(values[i]))
			}
		}
		b.WriteString("\n")
		b.WriteString(helpStyle.Render("tab/shift+tab navigate • enter save • esc cancel"))
		b.WriteString("\n")
		return b.String()
	}

	for i, n := range m.nodes {
		cursor := "  "
		if m.cursor == i {
			cursor = cursorStyle.Render("▸ ")
		}

		indent := strings.Repeat("  ", n.depth)
		var line string
		switch n.depth {
		case 0:
			icon := "▶ "
			if m.expanded[n.label] {
				icon = "▼ "
			}
			line = artistStyle.Render(icon + n.label)
		case 1:
			line = albumStyle.Render("💿 " + n.label)
		case 2:
			line = trackStyle.Render("♪ " + n.label)
		}

		fmt.Fprintf(&b, "  %s%s%s\n", cursor, indent, line)
	}

	// Now playing bar
	if m.player.State() != player.Stopped {
		icon := "▶"
		if m.player.State() == player.Paused {
			icon = "⏸"
		}
		pos := m.player.Position().Truncate(time.Second)
		dur := m.player.Duration().Truncate(time.Second)
		b.WriteString("\n")
		b.WriteString(nowPlayingStyle.Render(
			fmt.Sprintf("%s %s - %s  [%s / %s]", icon, m.player.Artist, m.player.Title, pos, dur)))
		b.WriteString("\n")
	}
	if m.syncStatus != "" {
		b.WriteString("\n")
		b.WriteString(nowPlayingStyle.Render("🔄 " + m.syncStatus))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("j/k navigate • enter play • space pause • e edit • s sync album • q quit"))
	b.WriteString("\n")
	return b.String()
}

func main() {
	p := tea.NewProgram(initModel())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
