package sources

import (
	"fmt"

	"github.com/matzalazar/radar/config"
	"github.com/matzalazar/radar/internal/core"
)

// BuildSources converts a slice of SourceConfig into concrete Source implementations.
// Sources that fail to initialize (e.g. missing credentials) are skipped; their
// errors are collected and returned alongside the successful sources so the caller
// can log warnings without crashing the whole application.
func BuildSources(cfgs []config.SourceConfig) ([]core.Source, []error) {
	var srcs []core.Source
	var errs []error
	for _, cfg := range cfgs {
		src, err := BuildSource(cfg)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", cfg.Name, err))
			continue
		}
		srcs = append(srcs, src)
	}
	return srcs, errs
}

// SourceIDFor returns the deterministic source ID that would be assigned to
// a source built from cfg. Useful when the source cannot be fully instantiated
// (e.g. missing credentials) but its scheduler ID is still needed.
func SourceIDFor(cfg config.SourceConfig) string {
	switch cfg.Type {
	case "reddit":
		return fmt.Sprintf("reddit:%s", cfg.Subreddit)
	case "github_issues":
		return fmt.Sprintf("github:%s/%s", cfg.Owner, cfg.Repo)
	case "kaggle":
		return fmt.Sprintf("kaggle:%s", cfg.Search)
	case "rss":
		return fmt.Sprintf("rss:%s", cfg.URL)
	case "thn":
		return "thn:feed"
	default:
		return cfg.Type + ":" + cfg.Name
	}
}

// BuildSource creates a single Source from a SourceConfig.
// Exported so callers (e.g. the setup TUI) can build sources on-the-fly.
func BuildSource(cfg config.SourceConfig) (core.Source, error) {
	switch cfg.Type {
	case "reddit":
		return NewRedditSource(cfg.Name, cfg.Subreddit, cfg.PollInterval.Duration, nil, nil), nil
	case "github_issues":
		// Only GitHub Issues carry tags — sourced from issue labels + any user-defined tags.
		return NewGitHubIssuesSource(cfg.Name, cfg.Owner, cfg.Repo, cfg.Labels, cfg.Token, cfg.PollInterval.Duration, cfg.Tags, nil), nil
	case "kaggle":
		return NewKaggleSource(cfg.Name, cfg.Search, cfg.Username, cfg.Key, cfg.PollInterval.Duration, nil, nil)
	case "rss":
		return NewRSSSource(cfg.Name, cfg.URL, cfg.PollInterval.Duration, nil, nil), nil
	case "thn":
		return NewRSSSource(cfg.Name, "https://feeds.feedburner.com/TheHackersNews", cfg.PollInterval.Duration, nil, nil), nil
	default:
		return nil, fmt.Errorf("sources: unknown type %q", cfg.Type)
	}
}
