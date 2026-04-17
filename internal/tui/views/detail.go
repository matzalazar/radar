package views

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/matzalazar/radar/internal/core"
	"github.com/matzalazar/radar/internal/tui/styles"
)

var (
	reMDFence       = regexp.MustCompile("(?m)^```[^\n]*$")
	reMDHeader      = regexp.MustCompile(`(?m)^#{1,6}\s+(.+)$`)
	reMDBoldItalic  = regexp.MustCompile(`\*{1,3}([^*\n]+)\*{1,3}`)
	reMDInlineCode  = regexp.MustCompile("`([^`\n]+)`")
	reMDLink        = regexp.MustCompile(`!?\[([^\]\n]*)\]\([^\)\n]*\)`)
	reMDList        = regexp.MustCompile(`(?m)^[ \t]*[-*+]\s+`)
	reMDBlockquote  = regexp.MustCompile(`(?m)^[ \t]*>+[ \t]*`)
	reMDHRule       = regexp.MustCompile(`(?m)^[-*_]{3,}\s*$`)
	reHTMLTag       = regexp.MustCompile(`<[^>]+>`)
	reExtraWS       = regexp.MustCompile(`[ \t]{2,}`)
	reRedditPreamble = regexp.MustCompile(`(?i)^.*?\[comments\]\s*`)
)

func stripMarkdown(s string) string {
	s = reMDFence.ReplaceAllString(s, "")
	s = reMDHeader.ReplaceAllStringFunc(s, func(m string) string {
		return strings.ToUpper(strings.TrimSpace(strings.TrimLeft(m, "#")))
	})
	s = reMDBoldItalic.ReplaceAllString(s, "$1")
	s = reMDInlineCode.ReplaceAllString(s, "$1")
	s = reMDLink.ReplaceAllString(s, "$1")
	s = reMDList.ReplaceAllString(s, "• ")
	s = reMDBlockquote.ReplaceAllString(s, "│ ")
	s = reMDHRule.ReplaceAllString(s, "───")
	s = reExtraWS.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func stripHTML(s string) string {
	s = reHTMLTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = reExtraWS.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func renderSummary(item core.Item) string {
	if item.Summary == "" {
		return ""
	}
	switch {
	case strings.HasPrefix(item.SourceID, "github:"):
		// GFM allows raw HTML inside Markdown — strip both layers.
		return stripHTML(stripMarkdown(item.Summary))
	case strings.HasPrefix(item.SourceID, "reddit:"):
		// Reddit RSS descriptions start with "submitted by … [comments]" noise.
		s := stripHTML(item.Summary)
		s = reRedditPreamble.ReplaceAllString(s, "")
		return strings.TrimSpace(s)
	case strings.HasPrefix(item.SourceID, "rss:"):
		return stripHTML(item.Summary)
	default:
		return item.Summary
	}
}

// renderMeta builds the source/date line with source-specific extras.
func renderMeta(item core.Item) string {
	parts := []string{strings.ToUpper(item.SourceName)}

	switch {
	case strings.HasPrefix(item.SourceID, "github:"):
		if owner, ok1 := item.Metadata["owner"]; ok1 {
			if repo, ok2 := item.Metadata["repo"]; ok2 {
				parts = append(parts, fmt.Sprintf("%v/%v", owner, repo))
			}
		}
		if num, ok := item.Metadata["number"]; ok {
			parts = append(parts, fmt.Sprintf("#%s", formatMetaValue(num)))
		}
	case strings.HasPrefix(item.SourceID, "kaggle:"):
		if votes, ok := item.Metadata["votes"]; ok {
			parts = append(parts, fmt.Sprintf("↑ %s votes", formatMetaValue(votes)))
		}
	}

	parts = append(parts, item.PublishedAt.Format("Jan 02, 15:04"))
	return strings.Join(parts, " • ")
}

// redundantMetaKey returns true for keys already shown elsewhere in the detail.
func redundantMetaKey(item core.Item, k string) bool {
	switch {
	case strings.HasPrefix(item.SourceID, "github:"):
		// owner/repo/number shown in meta line; labels shown as tags.
		return k == "owner" || k == "repo" || k == "number" || k == "labels"
	case strings.HasPrefix(item.SourceID, "rss:"):
		return k == "feed_url"
	case strings.HasPrefix(item.SourceID, "kaggle:"):
		return k == "votes"
	}
	return false
}

func formatMetaValue(v any) string {
	switch val := v.(type) {
	case []interface{}:
		strs := make([]string, 0, len(val))
		for _, elem := range val {
			strs = append(strs, fmt.Sprintf("%v", elem))
		}
		if len(strs) == 0 {
			return "—"
		}
		return strings.Join(strs, ", ")
	case float64:
		if val == float64(int64(val)) {
			return fmt.Sprintf("%d", int64(val))
		}
		return fmt.Sprintf("%g", val)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func RenderDetail(item core.Item, termWidth int) string {
	var sb strings.Builder
	cw := termWidth - 8

	sb.WriteString(styles.DetailTitleStyle.Width(cw).Render(item.Title))
	sb.WriteString("\n")

	sb.WriteString(styles.DetailMetaStyle.Render(renderMeta(item)))
	sb.WriteString("\n\n")

	if summary := renderSummary(item); summary != "" {
		sb.WriteString(styles.DetailContentStyle.Width(cw).Render(summary))
		sb.WriteString("\n\n")
	}

	sb.WriteString(styles.TagStyle.Render(item.URL))
	sb.WriteString("\n\n")

	if len(item.Tags) > 0 {
		var tags []string
		for _, t := range item.Tags {
			tags = append(tags, "#"+t)
		}
		sb.WriteString(styles.TagStyle.Render(strings.Join(tags, " ")))
		sb.WriteString("\n\n")
	}

	// Metadata table — skip keys already surfaced above.
	var metaKeys []string
	for k := range item.Metadata {
		if !redundantMetaKey(item, k) {
			metaKeys = append(metaKeys, k)
		}
	}
	if len(metaKeys) > 0 {
		sort.Strings(metaKeys)
		sb.WriteString(styles.RenderDivider(cw) + "\n")
		for _, k := range metaKeys {
			key := styles.HelpStyle.Render(fmt.Sprintf("%-12s", k))
			val := styles.DetailContentStyle.Render(formatMetaValue(item.Metadata[k]))
			sb.WriteString(fmt.Sprintf("%s  %s\n", key, val))
		}
	}

	return lipgloss.NewStyle().Padding(1, 4).Render(sb.String())
}
