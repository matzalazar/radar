package views

import (
	"fmt"
	"strings"

	"github.com/matzalazar/radar/config"
	"github.com/matzalazar/radar/internal/tui/styles"
	"github.com/charmbracelet/lipgloss"
)

func RenderSettingsList(
	sources []config.SourceConfig,
	cursor int,
	confirmIdx int,
	confirmReset bool,
	termWidth int,
) string {
	var sb strings.Builder

	sb.WriteString(styles.AppTitleStyle.Render("SETTINGS") + "\n\n")

	// Sources
	for i, src := range sources {
		active := cursor == i
		confirming := confirmIdx == i

		if confirming {
			row := fmt.Sprintf("Remove %s? [y/n]", src.Name)
			sb.WriteString(styles.ListSelectedStyle.Render("▶ " + row) + "\n")
		} else if active {
			sb.WriteString(styles.ListSelectedStyle.Render(fmt.Sprintf("▶ %-20s %s", src.Name, src.Type)) + "\n")
		} else {
			sb.WriteString(styles.ListNormalStyle.Render(fmt.Sprintf("  %-20s %s", src.Name, src.Type)) + "\n")
		}
	}

	sb.WriteString("\n")
	addIdx := len(sources)
	resetIdx := len(sources) + 1

	// Add
	if cursor == addIdx {
		sb.WriteString(styles.ListSelectedStyle.Render("▶ Add source") + "\n")
	} else {
		sb.WriteString(styles.ListNormalStyle.Render("  Add source") + "\n")
	}

	// Reset
	if confirmReset {
		sb.WriteString(styles.ListSelectedStyle.Render("▶ Confirm Reset? [y/n]") + "\n")
	} else if cursor == resetIdx {
		sb.WriteString(styles.ListSelectedStyle.Render("▶ Reset database") + "\n")
	} else {
		sb.WriteString(styles.ListReadStyle.Render("  Reset database") + "\n")
	}

	return lipgloss.NewStyle().Padding(1, 4).Render(sb.String())
}

func RenderSettingsResult(msg string, isErr bool) string {
	return lipgloss.NewStyle().Padding(2, 4).Render(msg + "\n\n[esc] back")
}

func truncateLabel(s string, max int) string {
	if len(s) <= max { return s }
	return s[:max-1] + "…"
}
