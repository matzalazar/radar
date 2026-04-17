package views

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/matzalazar/radar/internal/core"
	"github.com/matzalazar/radar/internal/tui/styles"
)

type itemDelegate struct{}

func NewItemDelegate() list.ItemDelegate { return itemDelegate{} }
func (d itemDelegate) Height() int                               { return 1 }
func (d itemDelegate) Spacing() int                              { return 0 }
func (d itemDelegate) Update(msg tea.Msg, m *list.Model) tea.Cmd { return nil }

func (d itemDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	it, ok := listItem.(interface{ Item() core.Item })
	if !ok {
		return
	}
	item := it.Item()
	isSelected := index == m.Index()

	prefix := "○ "
	if isSelected {
		prefix = "● "
	} else if item.Saved {
		prefix = "★ "
	} else if item.Read {
		prefix = "  "
	}

	src := styles.ListSourceStyle.Render(truncateStr(item.SourceName, 12))

	const dateWidth = 6
	dateStr := fmt.Sprintf("%*s", dateWidth, relativeDate(item.PublishedAt))

	// prefix(2) + source(14) + space(1) + date(dateWidth) + gap(1)
	titleW := m.Width() - 2 - 14 - 1 - dateWidth - 1
	if titleW < 10 {
		titleW = 10
	}
	title := truncateStr(item.Title, titleW)

	gap := m.Width() - 2 - lipgloss.Width(src) - 1 - lipgloss.Width(title) - dateWidth
	if gap < 1 {
		gap = 1
	}

	line := prefix + src + " " + title + strings.Repeat(" ", gap) + dateStr

	switch {
	case isSelected:
		fmt.Fprint(w, styles.ListSelectedStyle.Render(line))
	case item.Read:
		fmt.Fprint(w, styles.ListReadStyle.Render(line))
	default:
		fmt.Fprint(w, styles.ListNormalStyle.Render(line))
	}
}

func truncateStr(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

func relativeDate(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return t.Format("Jan 02")
	}
}
