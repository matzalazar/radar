package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/matzalazar/radar/internal/core"
)

// KaggleSource fetches datasets from the Kaggle REST API v1.
//
// Credentials are resolved in priority order:
//  1. username / key fields in the radar.toml source block
//  2. KAGGLE_USERNAME and KAGGLE_KEY environment variables
//  3. ~/.kaggle/kaggle.json (the standard Kaggle CLI credentials file)
type KaggleSource struct {
	id           string
	name         string
	search       string
	username     string
	key          string
	pollInterval time.Duration
	tags         []string
	httpClient   *http.Client
}

// NewKaggleSource creates a Kaggle datasets API source.
// search is an optional query string to filter datasets (e.g. "python tabular").
// username and key are optional overrides; if empty, credentials are resolved
// from environment variables or ~/.kaggle/kaggle.json.
func NewKaggleSource(name, search, username, key string, pollInterval time.Duration, tags []string, httpClient *http.Client) (*KaggleSource, error) {
	resolvedUser, resolvedKey, err := resolveKaggleCredentials(username, key)
	if err != nil {
		return nil, err
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &KaggleSource{
		id:           fmt.Sprintf("kaggle:%s", search),
		name:         name,
		search:       search,
		username:     resolvedUser,
		key:          resolvedKey,
		pollInterval: pollInterval,
		tags:         tags,
		httpClient:   httpClient,
	}, nil
}

func (k *KaggleSource) ID() string                  { return k.id }
func (k *KaggleSource) Name() string                { return k.name }
func (k *KaggleSource) PollInterval() time.Duration { return k.pollInterval }

// kaggleDataset holds the fields we use from the Kaggle API response.
// The API returns additional fields (usabilityRating, downloadCount, etc.)
// that are intentionally ignored here.
type kaggleDataset struct {
	Ref         string `json:"ref"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle"`
	URL         string `json:"url"`
	LastUpdated string `json:"lastUpdated"`
	TotalVotes  int    `json:"totalVotes"`
}

// Fetch retrieves the latest datasets from GET /api/v1/datasets/list.
func (k *KaggleSource) Fetch(ctx context.Context) ([]core.Item, error) {
	params := url.Values{}
	params.Set("sortBy", "hottest")
	params.Set("pageSize", "20")
	if k.search != "" {
		params.Set("search", k.search)
	}
	apiURL := "https://www.kaggle.com/api/v1/datasets/list?" + params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("kaggle: build request: %w", err)
	}
	req.SetBasicAuth(k.username, k.key)
	req.Header.Set("Accept", "application/json")

	resp, err := k.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("kaggle: http get: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		// ok
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, fmt.Errorf("kaggle: authentication failed (status %d) — verify your API credentials", resp.StatusCode)
	default:
		return nil, fmt.Errorf("kaggle: unexpected status %d", resp.StatusCode)
	}

	var datasets []kaggleDataset
	if err := json.NewDecoder(resp.Body).Decode(&datasets); err != nil {
		return nil, fmt.Errorf("kaggle: decode response: %w", err)
	}

	now := time.Now()
	items := make([]core.Item, 0, len(datasets))
	for _, d := range datasets {
		publishedAt := now
		if d.LastUpdated != "" {
			if t, err := time.Parse(time.RFC3339, d.LastUpdated); err == nil {
				publishedAt = t
			}
		}

		datasetURL := d.URL
		if datasetURL == "" {
			datasetURL = fmt.Sprintf("https://www.kaggle.com/datasets/%s", d.Ref)
		}

		items = append(items, core.Item{
			ID:          core.ItemID(k.id, d.Ref),
			SourceID:    k.id,
			SourceName:  k.name,
			ExternalID:  d.Ref,
			Title:       d.Title,
			URL:         datasetURL,
			Summary:     d.Subtitle,
			Tags:        k.tags,
			PublishedAt: publishedAt,
			SeenAt:      now,
			Read:        false,
			Metadata:    map[string]any{"search": k.search, "votes": d.TotalVotes},
		})
	}
	return items, nil
}

// resolveKaggleCredentials returns the API username and key to use.
// Priority order:
//  1. Explicit arguments (username/key set in radar.toml)
//  2. KAGGLE_USERNAME and KAGGLE_KEY environment variables
//  3. ~/.kaggle/kaggle.json  (created by `kaggle` CLI or downloaded from kaggle.com)
func resolveKaggleCredentials(username, key string) (string, string, error) {
	if username != "" && key != "" {
		return username, key, nil
	}

	if u := os.Getenv("KAGGLE_USERNAME"); u != "" {
		if k := os.Getenv("KAGGLE_KEY"); k != "" {
			return u, k, nil
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", fmt.Errorf("kaggle: resolve home directory: %w", err)
	}
	credPath := filepath.Join(home, ".kaggle", "kaggle.json")
	data, err := os.ReadFile(credPath)
	if err != nil {
		return "", "", fmt.Errorf(
			"kaggle: credentials not found — provide username/key in radar.toml, "+
				"set KAGGLE_USERNAME/KAGGLE_KEY environment variables, "+
				"or download %s from kaggle.com/settings: %w",
			credPath, err,
		)
	}

	var creds struct {
		Username string `json:"username"`
		Key      string `json:"key"`
	}
	if err := json.Unmarshal(data, &creds); err != nil {
		return "", "", fmt.Errorf("kaggle: parse %s: %w", credPath, err)
	}
	if creds.Username == "" || creds.Key == "" {
		return "", "", fmt.Errorf("kaggle: %s is missing username or key fields", credPath)
	}
	return creds.Username, creds.Key, nil
}
