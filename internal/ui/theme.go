package ui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

var (
	colorAccent          = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#B48EFF"}
	colorAccentSurface   = lipgloss.AdaptiveColor{Light: "#E9DDFF", Dark: "#33224F"}
	colorOnAccent        = lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#1B1B1B"}
	colorPrimary         = lipgloss.AdaptiveColor{Light: "0", Dark: "15"}
	colorSecondary       = lipgloss.AdaptiveColor{Light: "244", Dark: "251"}
	colorFaint           = lipgloss.AdaptiveColor{Light: "245", Dark: "245"}
	colorPrimaryBorder   = lipgloss.AdaptiveColor{Light: "8", Dark: "8"}
	colorSecondaryBorder = lipgloss.AdaptiveColor{Light: "8", Dark: "7"}
	colorSelected        = lipgloss.AdaptiveColor{Light: "7", Dark: "236"}
	colorSuccess         = lipgloss.AdaptiveColor{Light: "2", Dark: "10"}
	colorWarning         = lipgloss.AdaptiveColor{Light: "#B8860B", Dark: "11"}
	colorError           = lipgloss.AdaptiveColor{Light: "1", Dark: "9"}
	colorOpen            = lipgloss.AdaptiveColor{Light: "#1F7FE0", Dark: "#42A0FA"}
)

var (
	styleText      = lipgloss.NewStyle()
	styleBold      = lipgloss.NewStyle().Bold(true).Foreground(colorPrimary)
	styleSecondary = lipgloss.NewStyle().Foreground(colorSecondary)
	styleFaint     = lipgloss.NewStyle().Foreground(colorFaint)
	styleAccent    = lipgloss.NewStyle().Foreground(colorAccent)
	styleSuccess   = lipgloss.NewStyle().Foreground(colorSuccess)
	styleWarning   = lipgloss.NewStyle().Foreground(colorWarning)
	styleError     = lipgloss.NewStyle().Foreground(colorError)
	styleOpen      = lipgloss.NewStyle().Foreground(colorOpen)
	styleRule      = lipgloss.NewStyle().Foreground(colorPrimaryBorder)
	styleTabSep    = lipgloss.NewStyle().Foreground(colorSecondaryBorder)
	styleTab       = lipgloss.NewStyle().Faint(true)
	styleActiveTab = lipgloss.NewStyle().Bold(true).Background(colorAccent).Foreground(colorOnAccent)
	styleLogo      = lipgloss.NewStyle().Bold(true).Padding(0, 1).Background(colorAccentSurface).Foreground(colorAccent)
	styleHelpPill  = lipgloss.NewStyle().Padding(0, 1).Background(colorFaint).Foreground(colorSelected)
)

func Profile(getenv func(string) string, current termenv.Profile) termenv.Profile {
	if getenv("NO_COLOR") != "" {
		return termenv.Ascii
	}
	return current
}

func onBar(st lipgloss.Style) lipgloss.Style { return st.Background(colorSelected) }
