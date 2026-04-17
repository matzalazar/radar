package sources

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/mmcdole/gofeed"

	"github.com/matzalazar/radar/internal/core"
)

// RedditSource fetches new posts from a subreddit using the public RSS feed.
// No API key is required.
type RedditSource struct {
	id           string
	name         string
	subreddit    string
	pollInterval time.Duration
	tags         []string
	httpClient   *http.Client
	parser       *gofeed.Parser
}

// NewRedditSource creates a Reddit RSS source for the given subreddit.
func NewRedditSource(name, subreddit string, pollInterval time.Duration, tags []string, httpClient *http.Client) *RedditSource {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	parser := gofeed.NewParser()
	parser.Client = httpClient

	return &RedditSource{
		id:           fmt.Sprintf("reddit:%s", subreddit),
		name:         name,
		subreddit:    subreddit,
		pollInterval: pollInterval,
		tags:         tags,
		httpClient:   httpClient,
		parser:       parser,
	}
}

func (r *RedditSource) ID() string                  { return r.id }
func (r *RedditSource) Name() string                { return r.name }
func (r *RedditSource) PollInterval() time.Duration { return r.pollInterval }

// Fetch retrieves the latest posts from the subreddit's public RSS feed.
func (r *RedditSource) Fetch(ctx context.Context) ([]core.Item, error) {
	url := fmt.Sprintf("https://www.reddit.com/r/%s/new.rss", r.subreddit)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("reddit: build request: %w", err)
	}
	// Reddit blocks default Go UA; use a browser-like string.
	req.Header.Set("User-Agent", "radar/1.0 (RSS reader)")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reddit: http get: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("reddit: unexpected status %d", resp.StatusCode)
	}

	feed, err := r.parser.Parse(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reddit: parse feed: %w", err)
	}

	now := time.Now()
	items := make([]core.Item, 0, len(feed.Items))
	for _, fi := range feed.Items {
		publishedAt := now
		if fi.PublishedParsed != nil {
			publishedAt = *fi.PublishedParsed
		}

		externalID := fi.Link
		if fi.GUID != "" {
			externalID = fi.GUID
		}

		item := core.Item{
			ID:          core.ItemID(r.id, externalID),
			SourceID:    r.id,
			SourceName:  r.name,
			ExternalID:  externalID,
			Title:       fi.Title,
			URL:         fi.Link,
			Summary:     fi.Description,
			Tags:        r.tags,
			PublishedAt: publishedAt,
			SeenAt:      now,
			Read:        false,
			Metadata:    map[string]any{"subreddit": r.subreddit},
		}
		items = append(items, item)
	}
	return items, nil
}
