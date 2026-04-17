package sources_test

import (
	"testing"
	"time"

	"github.com/matzalazar/radar/config"
	"github.com/matzalazar/radar/internal/sources"
)

func dur(s string) config.TomlDuration {
	d, _ := time.ParseDuration(s)
	return config.TomlDuration{Duration: d}
}

func TestBuildSource_Reddit(t *testing.T) {
	cfg := config.SourceConfig{
		Type:         "reddit",
		Name:         "Golang",
		Subreddit:    "golang",
		PollInterval: dur("30m"),
	}
	src, err := sources.BuildSource(cfg)
	if err != nil {
		t.Fatalf("BuildSource reddit: %v", err)
	}
	if src.ID() != "reddit:golang" {
		t.Errorf("unexpected ID: %s", src.ID())
	}
	if src.Name() != "Golang" {
		t.Errorf("unexpected Name: %s", src.Name())
	}
	if src.PollInterval() != 30*time.Minute {
		t.Errorf("unexpected PollInterval: %v", src.PollInterval())
	}
}

func TestBuildSource_GitHub(t *testing.T) {
	cfg := config.SourceConfig{
		Type:         "github_issues",
		Name:         "Go Repo",
		Owner:        "golang",
		Repo:         "go",
		PollInterval: dur("1h"),
	}
	src, err := sources.BuildSource(cfg)
	if err != nil {
		t.Fatalf("BuildSource github_issues: %v", err)
	}
	if src.ID() != "github:golang/go" {
		t.Errorf("unexpected ID: %s", src.ID())
	}
}

func TestBuildSource_RSS(t *testing.T) {
	cfg := config.SourceConfig{
		Type:         "rss",
		Name:         "HN",
		URL:          "https://news.ycombinator.com/rss",
		PollInterval: dur("1h"),
	}
	src, err := sources.BuildSource(cfg)
	if err != nil {
		t.Fatalf("BuildSource rss: %v", err)
	}
	if src.ID() != "rss:https://news.ycombinator.com/rss" {
		t.Errorf("unexpected ID: %s", src.ID())
	}
}

func TestBuildSource_Unknown(t *testing.T) {
	cfg := config.SourceConfig{
		Type:         "unknown",
		Name:         "Bad",
		PollInterval: dur("1h"),
	}
	_, err := sources.BuildSource(cfg)
	if err == nil {
		t.Fatal("expected error for unknown source type")
	}
}

func TestSourceIDFor(t *testing.T) {
	tests := []struct {
		cfg  config.SourceConfig
		want string
	}{
		{config.SourceConfig{Type: "reddit", Subreddit: "golang"}, "reddit:golang"},
		{config.SourceConfig{Type: "github_issues", Owner: "golang", Repo: "go"}, "github:golang/go"},
		{config.SourceConfig{Type: "kaggle", Search: "nlp"}, "kaggle:nlp"},
		{config.SourceConfig{Type: "rss", URL: "https://example.com/feed.xml"}, "rss:https://example.com/feed.xml"},
	}
	for _, tc := range tests {
		got := sources.SourceIDFor(tc.cfg)
		if got != tc.want {
			t.Errorf("SourceIDFor(%+v) = %q, want %q", tc.cfg, got, tc.want)
		}
	}
}

func TestBuildSources_PartialFailure(t *testing.T) {
	cfgs := []config.SourceConfig{
		{Type: "reddit", Name: "Valid", Subreddit: "golang", PollInterval: dur("30m")},
		{Type: "unknown", Name: "Invalid", PollInterval: dur("1h")},
	}
	srcs, errs := sources.BuildSources(cfgs)
	if len(srcs) != 1 {
		t.Errorf("expected 1 valid source, got %d", len(srcs))
	}
	if len(errs) != 1 {
		t.Errorf("expected 1 error, got %d", len(errs))
	}
}

func TestBuildSources_AllValid(t *testing.T) {
	cfgs := []config.SourceConfig{
		{Type: "reddit", Name: "R1", Subreddit: "golang", PollInterval: dur("30m")},
		{Type: "rss", Name: "R2", URL: "https://example.com/feed.xml", PollInterval: dur("1h")},
	}
	srcs, errs := sources.BuildSources(cfgs)
	if len(srcs) != 2 {
		t.Errorf("expected 2 sources, got %d", len(srcs))
	}
	if len(errs) != 0 {
		t.Errorf("expected no errors, got %v", errs)
	}
}
