package styles

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	// Everforest minimal palette
	colorBg      = lipgloss.Color("#2D353B")
	colorFg      = lipgloss.Color("#D3C6AA")
	colorPrimary = lipgloss.Color("#A7C080") // green
	colorMuted   = lipgloss.Color("#859289") // grey
	colorSubtle  = lipgloss.Color("#4F585E") // darker grey
	colorError   = lipgloss.Color("#E67E80") // red
	colorRead    = lipgloss.Color("#9DA9A0") // grey2

	// Base
	DocStyle = lipgloss.NewStyle().Padding(1, 2)

	// Header
	AppTitleStyle = lipgloss.NewStyle().
			Foreground(colorPrimary).
			Bold(true).
			MarginRight(2)

	UnreadCountStyle = lipgloss.NewStyle().
				Foreground(colorMuted)

	StatusStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			Italic(true)

	// Tabs (Minimal)
	TabActiveStyle = lipgloss.NewStyle().
			Foreground(colorFg).
			Bold(true).
			Underline(true).
			MarginRight(2)

	TabInactiveStyle = lipgloss.NewStyle().
				Foreground(colorMuted).
				MarginRight(2)

	// List
	ListNormalStyle = lipgloss.NewStyle().Foreground(colorFg)
	ListReadStyle   = lipgloss.NewStyle().Foreground(colorRead)
	ListSourceStyle = lipgloss.NewStyle().Foreground(colorMuted).Width(12).MarginRight(2)
	ListDateStyle   = lipgloss.NewStyle().Foreground(colorSubtle).Width(8)

	ListSelectedStyle = lipgloss.NewStyle().
				Foreground(colorPrimary).
				Bold(true)

	// Detail (Minimal)
	DetailTitleStyle = lipgloss.NewStyle().
				Foreground(colorFg).
				Bold(true).
				MarginBottom(1)

	DetailMetaStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			MarginBottom(1)

	DetailContentStyle = lipgloss.NewStyle().
				Foreground(colorFg).
				MarginTop(1)

	TagStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			Italic(true)

	// Help (Footer)
	HelpStyle = lipgloss.NewStyle().
			Foreground(colorSubtle).
			MarginTop(1)
)

func RenderDivider(width int) string {
	return lipgloss.NewStyle().
		Foreground(colorSubtle).
		Render(strings.Repeat("─", width))
}
