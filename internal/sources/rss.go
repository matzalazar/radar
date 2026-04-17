package sources

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/mmcdole/gofeed"

	"github.com/matzalazar/radar/internal/core"
)

// RSSSource is a generic RSS/Atom feed source.
type RSSSource struct {
	id           string
	name         string
	feedURL      string
	pollInterval time.Duration
	tags         []string
	httpClient   *http.Client
	parser       *gofeed.Parser
}

// NewRSSSource creates a generic RSS/Atom feed source.
func NewRSSSource(name, feedURL string, pollInterval time.Duration, tags []string, httpClient *http.Client) *RSSSource {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	parser := gofeed.NewParser()
	parser.Client = httpClient

	return &RSSSource{
		id:           fmt.Sprintf("rss:%s", feedURL),
		name:         name,
		feedURL:      feedURL,
		pollInterval: pollInterval,
		tags:         tags,
		httpClient:   httpClient,
		parser:       parser,
	}
}

func (r *RSSSource) ID() string                  { return r.id }
func (r *RSSSource) Name() string                { return r.name }
func (r *RSSSource) PollInterval() time.Duration { return r.pollInterval }

// Fetch retrieves items from the RSS/Atom feed.
func (r *RSSSource) Fetch(ctx context.Context) ([]core.Item, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.feedURL, nil)
	if err != nil {
		return nil, fmt.Errorf("rss(%s): build request: %w", r.name, err)
	}
	req.Header.Set("User-Agent", "radar/1.0 (RSS reader)")

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("rss(%s): http get: %w", r.name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rss(%s): unexpected status %d", r.name, resp.StatusCode)
	}

	feed, err := r.parser.Parse(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("rss(%s): parse feed: %w", r.name, err)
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
			Metadata:    map[string]any{"feed_url": r.feedURL},
		}
		items = append(items, item)
	}
	return items, nil
}
