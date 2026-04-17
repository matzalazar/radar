package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/matzalazar/radar/config"
)

func TestLoadMissingFile(t *testing.T) {
	cfg, err := config.Load("/nonexistent/path/radar.toml")
	if err != nil {
		t.Fatalf("expected no error for missing file, got %v", err)
	}
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}
	if len(cfg.Sources) != 0 {
		t.Errorf("expected empty sources, got %d", len(cfg.Sources))
	}
}

func TestLoadValid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "radar.toml")
	content := `
[general]
poll_on_startup = true
db_path = "~/.local/share/radar/radar.db"

[[sources]]
type          = "reddit"
name          = "Test Reddit"
poll_interval = "30m"
subreddit     = "golang"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Sources) != 1 {
		t.Fatalf("expected 1 source, got %d", len(cfg.Sources))
	}
	if cfg.Sources[0].Name != "Test Reddit" {
		t.Errorf("unexpected source name: %s", cfg.Sources[0].Name)
	}
	if cfg.Sources[0].PollInterval.Duration != 30*time.Minute {
		t.Errorf("unexpected poll interval: %v", cfg.Sources[0].PollInterval.Duration)
	}
	if !cfg.General.PollOnStartup {
		t.Error("expected poll_on_startup to be true")
	}
}

func TestValidationMissingType(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "radar.toml")
	content := `
[[sources]]
name          = "Missing Type"
poll_interval = "1h"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected validation error for missing type")
	}
}

func TestValidationMissingSubreddit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "radar.toml")
	content := `
[[sources]]
type          = "reddit"
name          = "No Subreddit"
poll_interval = "1h"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected validation error for missing subreddit")
	}
}

func TestValidationMissingGitHubOwnerOrRepo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "radar.toml")
	content := `
[[sources]]
type          = "github_issues"
name          = "No Owner"
poll_interval = "1h"
repo          = "go"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected validation error for missing owner")
	}
}

func TestValidationMissingRSSURL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "radar.toml")
	content := `
[[sources]]
type          = "rss"
name          = "No URL"
poll_interval = "1h"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected validation error for missing rss url")
	}
}

func TestValidationUnknownType(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "radar.toml")
	content := `
[[sources]]
type          = "unknown"
name          = "Bad Type"
poll_interval = "1h"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected validation error for unknown type")
	}
}

func TestValidationZeroPollInterval(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "radar.toml")
	content := `
[[sources]]
type          = "rss"
name          = "Zero Interval"
poll_interval = "0s"
url           = "https://example.com/feed.xml"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected validation error for zero poll_interval")
	}
}

func TestTomlDurationRoundTrip(t *testing.T) {
	var d config.TomlDuration
	if err := d.UnmarshalText([]byte("2h30m")); err != nil {
		t.Fatalf("UnmarshalText: %v", err)
	}
	if d.Duration != 2*time.Hour+30*time.Minute {
		t.Errorf("unexpected duration: %v", d.Duration)
	}
	text, err := d.MarshalText()
	if err != nil {
		t.Fatalf("MarshalText: %v", err)
	}
	if string(text) != "2h30m0s" {
		t.Errorf("unexpected text: %s", text)
	}
}

func TestTomlDurationInvalid(t *testing.T) {
	var d config.TomlDuration
	if err := d.UnmarshalText([]byte("not-a-duration")); err == nil {
		t.Fatal("expected error for invalid duration")
	}
}

func TestAppendAndRemoveSource(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "radar.toml")
	src := config.SourceConfig{
		Type:         "rss",
		Name:         "Test RSS",
		PollInterval: config.TomlDuration{Duration: time.Hour},
		URL:          "https://example.com/feed.xml",
	}
	if err := config.AppendSource(path, src); err != nil {
		t.Fatalf("AppendSource: %v", err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load after append: %v", err)
	}
	if len(cfg.Sources) != 1 {
		t.Fatalf("expected 1 source after append, got %d", len(cfg.Sources))
	}
	if cfg.Sources[0].Name != "Test RSS" {
		t.Errorf("unexpected source name: %s", cfg.Sources[0].Name)
	}
	if err := config.RemoveSource(path, "Test RSS"); err != nil {
		t.Fatalf("RemoveSource: %v", err)
	}
	cfg, err = config.Load(path)
	if err != nil {
		t.Fatalf("Load after remove: %v", err)
	}
	if len(cfg.Sources) != 0 {
		t.Fatalf("expected 0 sources after remove, got %d", len(cfg.Sources))
	}
}

func TestRemoveSourceNotFound(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "radar.toml")
	if err := os.WriteFile(path, []byte("[general]\npoll_on_startup = false\ndb_path = \"/tmp/r.db\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := config.RemoveSource(path, "nonexistent")
	if err == nil {
		t.Fatal("expected error when source not found")
	}
}
