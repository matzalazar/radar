package views

import (
	"fmt"
	"strings"

	"github.com/matzalazar/radar/config"
	"github.com/matzalazar/radar/internal/tui/styles"
	"github.com/charmbracelet/lipgloss"
)

type SourceTypeEntry struct {
	Key  string
	Name string
	Desc string
}

var AvailableSourceTypes = []SourceTypeEntry{
	{"reddit", "Reddit", "Subreddit feed"},
	{"github_issues", "GitHub Issues", "Repo tracking"},
	{"kaggle", "Kaggle", "Dataset listings"},
	{"rss", "RSS / Atom", "Universal feed"},
}

type FormField struct {
	Label    string
	Value    string
	Required bool
	Hint     string
}

func FormFieldsFor(srcType string) []FormField {
	switch srcType {
	case "reddit":
		return []FormField{
			{Label: "Name", Required: true, Hint: "Source name"},
			{Label: "Subreddit", Required: true, Hint: "MachineLearning"},
			{Label: "Poll interval", Value: "30m"},
		}
	case "github_issues":
		return []FormField{
			{Label: "Name", Required: true},
			{Label: "Owner", Required: true},
			{Label: "Repo", Required: true},
			{Label: "Labels"},
			{Label: "Token"},
			{Label: "Poll interval", Value: "1h"},
		}
	case "kaggle":
		return []FormField{
			{Label: "Name", Required: true},
			{Label: "Search"},
			{Label: "Username"},
			{Label: "Key"},
			{Label: "Poll interval", Value: "2h"},
		}
	case "rss":
		return []FormField{
			{Label: "Name", Required: true},
			{Label: "URL", Required: true},
			{Label: "Poll interval", Value: "1h"},
		}
	case "thn":
		return []FormField{
			{Label: "Name", Required: true, Value: "The Hacker News"},
			{Label: "Poll interval", Value: "3h"},
		}
	}
	return nil
}

func RenderSetupTypeList(cursor int, termWidth int) string {
	var sb strings.Builder
	sb.WriteString(styles.AppTitleStyle.Render("ADD SOURCE") + "\n\n")

	for i, st := range AvailableSourceTypes {
		if i == cursor {
			sb.WriteString(styles.ListSelectedStyle.Render("▶ "+st.Name) + "  " + styles.HelpStyle.Render(st.Desc) + "\n")
		} else {
			sb.WriteString(styles.ListNormalStyle.Render("  "+st.Name) + "  " + styles.HelpStyle.Render(st.Desc) + "\n")
		}
	}
	return lipgloss.NewStyle().Padding(1, 4).Render(sb.String())
}

func RenderSetupForm(srcType string, fields []FormField, cursor int, termWidth int) string {
	var sb strings.Builder
	sb.WriteString(styles.AppTitleStyle.Render("ADD "+strings.ToUpper(srcType)) + "\n\n")

	for i, f := range fields {
		active := i == cursor
		label := fmt.Sprintf("%-14s", f.Label)
		val := f.Value
		if active {
			val += "_"
		}
		
		input := fmt.Sprintf("[%s]", val)
		if active {
			sb.WriteString(styles.ListSelectedStyle.Render("▶ "+label+" "+input) + "\n")
		} else {
			sb.WriteString(styles.ListNormalStyle.Render("  "+label+" "+input) + "\n")
		}
	}

	sb.WriteString("\n" + styles.HelpStyle.Render("ctrl+s: save  esc: back") + "\n")
	return lipgloss.NewStyle().Padding(1, 4).Render(sb.String())
}

func RenderSetupResult(msg string, isErr bool, termWidth int) string {
	return lipgloss.NewStyle().Padding(2, 4).Render(msg + "\n\n[a] add another  [esc] back")
}

func RenderManageSources(srcs []config.SourceConfig, cursor int, confirmIdx int, termWidth int) string {
	var sb strings.Builder
	sb.WriteString(styles.AppTitleStyle.Render("SOURCES") + "\n\n")

	if len(srcs) == 0 {
		sb.WriteString(styles.HelpStyle.Render("  No sources configured yet.") + "\n\n")
	}

	for i, src := range srcs {
		active := cursor == i
		confirming := confirmIdx == i

		typeTag := styles.HelpStyle.Render(fmt.Sprintf("[%s]", src.Type))
		interval := styles.HelpStyle.Render(src.PollInterval.Duration.String())
		name := fmt.Sprintf("%-22s", src.Name)

		switch {
		case confirming:
			row := fmt.Sprintf("Remove %q? [y/n]", src.Name)
			sb.WriteString(styles.ListSelectedStyle.Render("▶ "+row) + "\n")
		case active:
			sb.WriteString(styles.ListSelectedStyle.Render("▶ "+name) + "  " + typeTag + "  " + interval + "\n")
		default:
			sb.WriteString(styles.ListNormalStyle.Render("  "+name) + "  " + typeTag + "  " + interval + "\n")
		}
	}

	sb.WriteString("\n")
	addIdx := len(srcs)
	if cursor == addIdx {
		sb.WriteString(styles.ListSelectedStyle.Render("▶ + Add new source") + "\n")
	} else {
		sb.WriteString(styles.ListNormalStyle.Render("  + Add new source") + "\n")
	}

	return lipgloss.NewStyle().Padding(1, 4).Render(sb.String())
}
