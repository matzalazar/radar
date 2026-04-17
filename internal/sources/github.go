package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/matzalazar/radar/internal/core"
)

// GitHubIssuesSource fetches issues from a GitHub repository using the public REST API v3.
type GitHubIssuesSource struct {
	id           string
	name         string
	owner        string
	repo         string
	labels       []string
	token        string // optional; enables higher rate limits
	pollInterval time.Duration
	tags         []string
	httpClient   *http.Client
}

// NewGitHubIssuesSource creates a GitHub Issues source.
func NewGitHubIssuesSource(name, owner, repo string, labels []string, token string, pollInterval time.Duration, tags []string, httpClient *http.Client) *GitHubIssuesSource {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &GitHubIssuesSource{
		id:           fmt.Sprintf("github:%s/%s", owner, repo),
		name:         name,
		owner:        owner,
		repo:         repo,
		labels:       labels,
		token:        token,
		pollInterval: pollInterval,
		tags:         tags,
		httpClient:   httpClient,
	}
}

func (g *GitHubIssuesSource) ID() string                  { return g.id }
func (g *GitHubIssuesSource) Name() string                { return g.name }
func (g *GitHubIssuesSource) PollInterval() time.Duration { return g.pollInterval }

// githubIssue is the subset of the GitHub Issues API response we care about.
type githubIssue struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	HTMLURL   string    `json:"html_url"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

// Fetch retrieves open issues from the GitHub repository, optionally filtered by labels.
func (g *GitHubIssuesSource) Fetch(ctx context.Context) ([]core.Item, error) {
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/issues", g.owner, g.repo)

	params := url.Values{}
	params.Set("state", "open")
	params.Set("per_page", "50")
	params.Set("sort", "created")
	params.Set("direction", "desc")
	if len(g.labels) > 0 {
		params.Set("labels", strings.Join(g.labels, ","))
	}
	fullURL := apiURL + "?" + params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("github: build request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "radar/1.0")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github: http get: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github: unexpected status %d", resp.StatusCode)
	}

	var issues []githubIssue
	if err := json.NewDecoder(resp.Body).Decode(&issues); err != nil {
		return nil, fmt.Errorf("github: decode response: %w", err)
	}

	now := time.Now()
	items := make([]core.Item, 0, len(issues))
	for _, issue := range issues {
		externalID := fmt.Sprintf("%d", issue.Number)
		labelNames := make([]string, 0, len(issue.Labels))
		for _, l := range issue.Labels {
			labelNames = append(labelNames, l.Name)
		}

		allTags := append(append([]string(nil), g.tags...), labelNames...)

		item := core.Item{
			ID:          core.ItemID(g.id, externalID),
			SourceID:    g.id,
			SourceName:  g.name,
			ExternalID:  externalID,
			Title:       issue.Title,
			URL:         issue.HTMLURL,
			Summary:     truncate(issue.Body, 500),
			Tags:        allTags,
			PublishedAt: issue.CreatedAt,
			SeenAt:      now,
			Read:        false,
			Metadata: map[string]any{
				"owner":  g.owner,
				"repo":   g.repo,
				"number": issue.Number,
				"labels": labelNames,
			},
		}
		items = append(items, item)
	}
	return items, nil
}

// truncate shortens s to at most n bytes at a UTF-8 boundary.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
