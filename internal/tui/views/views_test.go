package views

import (
	"testing"
	"time"
)

func TestTruncateStr(t *testing.T) {
	cases := []struct {
		input  string
		max    int
		expect string
	}{
		{"hello", 10, "hello"},
		{"hello world", 5, "hell…"},
		{"", 5, ""},
		{"exact", 5, "exact"},
		{"日本語テスト", 4, "日本語…"},
	}
	for _, c := range cases {
		got := truncateStr(c.input, c.max)
		if got != c.expect {
			t.Errorf("truncateStr(%q, %d) = %q, want %q", c.input, c.max, got, c.expect)
		}
	}
}

func TestRelativeDate(t *testing.T) {
	now := time.Now()
	cases := []struct {
		t      time.Time
		expect string
	}{
		{now.Add(-10 * time.Second), "now"},
		{now.Add(-5 * time.Minute), "5m"},
		{now.Add(-3 * time.Hour), "3h"},
		{time.Date(2020, 1, 15, 0, 0, 0, 0, time.UTC), "Jan 15"},
	}
	for _, c := range cases {
		got := relativeDate(c.t)
		if got != c.expect {
			t.Errorf("relativeDate(%v) = %q, want %q", c.t, got, c.expect)
		}
	}
}

func TestStripMarkdown(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"**bold**", "bold"},
		{"*italic*", "italic"},
		{"`code`", "code"},
		{"[link](https://example.com)", "link"},
		{"## Header", "HEADER"},
		{"- list item", "• list item"},
	}
	for _, c := range cases {
		got := stripMarkdown(c.input)
		if got != c.expect {
			t.Errorf("stripMarkdown(%q) = %q, want %q", c.input, got, c.expect)
		}
	}
}

func TestStripHTML(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"<b>bold</b>", "bold"},
		{"<a href=\"url\">link</a>", "link"},
		{"&lt;escaped&gt;", "<escaped>"},
		{"plain text", "plain text"},
		{"<p>para</p>", "para"},
	}
	for _, c := range cases {
		got := stripHTML(c.input)
		if got != c.expect {
			t.Errorf("stripHTML(%q) = %q, want %q", c.input, got, c.expect)
		}
	}
}
