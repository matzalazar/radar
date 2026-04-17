package sources

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// roundTripFunc lets a plain function satisfy http.RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func mockClient(status int, body string) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: status,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}
}

const rssFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Test Channel</title>
    <link>https://example.com</link>
    <item>
      <title>Test Article</title>
      <link>https://example.com/article-1</link>
      <description>Article description</description>
      <pubDate>Mon, 01 Jan 2024 00:00:00 +0000</pubDate>
      <guid>https://example.com/article-1</guid>
    </item>
  </channel>
</rss>`

// --- Reddit ---

func TestRedditSource_Fetch_OK(t *testing.T) {
	src := NewRedditSource("Golang", "golang", time.Minute, []string{"go"}, mockClient(200, rssFeed))
	items, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].Title != "Test Article" {
		t.Errorf("unexpected title: %q", items[0].Title)
	}
	if items[0].SourceID != "reddit:golang" {
		t.Errorf("unexpected source ID: %q", items[0].SourceID)
	}
	if len(items[0].Tags) == 0 || items[0].Tags[0] != "go" {
		t.Errorf("expected tag go, got %v", items[0].Tags)
	}
}

func TestRedditSource_Fetch_HTTPError(t *testing.T) {
	src := NewRedditSource("Golang", "golang", time.Minute, nil, mockClient(503, ""))
	_, err := src.Fetch(context.Background())
	if err == nil {
		t.Fatal("expected error on HTTP 503")
	}
}

func TestRedditSource_Fetch_ContextCancelled(t *testing.T) {
	src := NewRedditSource("Golang", "golang", time.Minute, nil, &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return nil, r.Context().Err()
		}),
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := src.Fetch(ctx)
	if err == nil {
		t.Fatal("expected error on cancelled context")
	}
}

// --- GitHub Issues ---

func githubIssuesPayload(labels ...string) string {
	labelObjs := make([]map[string]string, len(labels))
	for i, l := range labels {
		labelObjs[i] = map[string]string{"name": l}
	}
	issues := []map[string]any{
		{
			"number":     42,
			"title":      "Bug: something broken",
			"html_url":   "https://github.com/owner/repo/issues/42",
			"body":       "Details here",
			"created_at": "2024-01-15T10:00:00Z",
			"labels":     labelObjs,
		},
	}
	b, _ := json.Marshal(issues)
	return string(b)
}

func TestGitHubIssuesSource_Fetch_OK(t *testing.T) {
	src := NewGitHubIssuesSource("MyRepo", "owner", "repo", nil, "", time.Minute, []string{"infra"}, mockClient(200, githubIssuesPayload()))
	items, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].ExternalID != "42" {
		t.Errorf("expected ExternalID=42, got %q", items[0].ExternalID)
	}
	if items[0].SourceID != "github:owner/repo" {
		t.Errorf("unexpected source ID: %q", items[0].SourceID)
	}
}

func TestGitHubIssuesSource_Fetch_LabelsMergedWithTags(t *testing.T) {
	src := NewGitHubIssuesSource("MyRepo", "owner", "repo", nil, "", time.Minute, []string{"infra"}, mockClient(200, githubIssuesPayload("bug", "help wanted")))
	items, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	tagSet := make(map[string]bool)
	for _, tag := range items[0].Tags {
		tagSet[tag] = true
	}
	for _, want := range []string{"infra", "bug", "help wanted"} {
		if !tagSet[want] {
			t.Errorf("missing expected tag %q in %v", want, items[0].Tags)
		}
	}
}

func TestGitHubIssuesSource_Fetch_Unauthorized(t *testing.T) {
	src := NewGitHubIssuesSource("MyRepo", "owner", "repo", nil, "bad-token", time.Minute, nil,
		mockClient(401, `{"message":"Bad credentials"}`))
	_, err := src.Fetch(context.Background())
	if err == nil {
		t.Fatal("expected error on HTTP 401")
	}
}

// --- RSS ---

func TestRSSSource_Fetch_OK(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(rssFeed))
	}))
	defer ts.Close()

	src := NewRSSSource("TestFeed", ts.URL, time.Minute, []string{"news"}, ts.Client())
	items, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].Title != "Test Article" {
		t.Errorf("unexpected title: %q", items[0].Title)
	}
	if len(items[0].Tags) == 0 || items[0].Tags[0] != "news" {
		t.Errorf("expected tag news, got %v", items[0].Tags)
	}
}

func TestRSSSource_Fetch_HTTPError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer ts.Close()

	src := NewRSSSource("TestFeed", ts.URL, time.Minute, nil, ts.Client())
	_, err := src.Fetch(context.Background())
	if err == nil {
		t.Fatal("expected error on HTTP 503")
	}
}

func TestRSSSource_Fetch_InvalidXML(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not valid xml or rss"))
	}))
	defer ts.Close()

	src := NewRSSSource("TestFeed", ts.URL, time.Minute, nil, ts.Client())
	_, err := src.Fetch(context.Background())
	if err == nil {
		t.Fatal("expected parse error on invalid XML")
	}
}

// --- Kaggle ---

func kagglePayload() string {
	datasets := []map[string]any{
		{
			"ref":         "owner/my-dataset",
			"title":       "My Dataset",
			"subtitle":    "A useful dataset",
			"url":         "https://www.kaggle.com/datasets/owner/my-dataset",
			"lastUpdated": "2024-03-01T12:00:00Z",
			"totalVotes":  99,
		},
	}
	b, _ := json.Marshal(datasets)
	return string(b)
}

func TestKaggleSource_Fetch_OK(t *testing.T) {
	src := &KaggleSource{
		id:           "kaggle:ml",
		name:         "Kaggle ML",
		search:       "ml",
		username:     "user",
		key:          "key123",
		pollInterval: time.Minute,
		httpClient:   mockClient(200, kagglePayload()),
	}
	items, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].Title != "My Dataset" {
		t.Errorf("unexpected title: %q", items[0].Title)
	}
	if items[0].ExternalID != "owner/my-dataset" {
		t.Errorf("unexpected externalID: %q", items[0].ExternalID)
	}
}

func TestKaggleSource_Fetch_AuthError(t *testing.T) {
	src := &KaggleSource{
		id: "kaggle:ml", name: "Kaggle ML", search: "ml",
		username:     "bad",
		key:          "bad",
		pollInterval: time.Minute,
		httpClient:   mockClient(401, `{"message":"Unauthorized"}`),
	}
	_, err := src.Fetch(context.Background())
	if err == nil {
		t.Fatal("expected error on HTTP 401")
	}
	if !strings.Contains(err.Error(), "authentication failed") {
		t.Errorf("unexpected error message: %v", err)
	}
}

// --- truncate ---

func TestTruncate(t *testing.T) {
	cases := []struct {
		input  string
		n      int
		expect string
	}{
		{"hello", 10, "hello"},
		{"hello world", 5, "hello…"},
		{"", 5, ""},
		{"exact", 5, "exact"},
	}
	for _, c := range cases {
		got := truncate(c.input, c.n)
		if got != c.expect {
			t.Errorf("truncate(%q, %d) = %q, want %q", c.input, c.n, got, c.expect)
		}
	}
}

// --- resolveKaggleCredentials ---

func TestResolveKaggleCredentials_DirectArgs(t *testing.T) {
	u, k, err := resolveKaggleCredentials("user1", "key1")
	if err != nil || u != "user1" || k != "key1" {
		t.Errorf("expected user1/key1, got %q/%q err=%v", u, k, err)
	}
}

func TestResolveKaggleCredentials_EnvVars(t *testing.T) {
	t.Setenv("KAGGLE_USERNAME", "envuser")
	t.Setenv("KAGGLE_KEY", "envkey")
	u, k, err := resolveKaggleCredentials("", "")
	if err != nil || u != "envuser" || k != "envkey" {
		t.Errorf("expected envuser/envkey, got %q/%q err=%v", u, k, err)
	}
}

func TestResolveKaggleCredentials_JSONFile(t *testing.T) {
	t.Setenv("KAGGLE_USERNAME", "")
	t.Setenv("KAGGLE_KEY", "")
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	kaggleDir := filepath.Join(tmp, ".kaggle")
	if err := os.MkdirAll(kaggleDir, 0o700); err != nil {
		t.Fatal(err)
	}
	creds := `{"username":"fileuser","key":"filekey"}`
	if err := os.WriteFile(filepath.Join(kaggleDir, "kaggle.json"), []byte(creds), 0o600); err != nil {
		t.Fatal(err)
	}
	u, k, err := resolveKaggleCredentials("", "")
	if err != nil || u != "fileuser" || k != "filekey" {
		t.Errorf("expected fileuser/filekey from file, got %q/%q err=%v", u, k, err)
	}
}

func TestResolveKaggleCredentials_NoCreds(t *testing.T) {
	t.Setenv("KAGGLE_USERNAME", "")
	t.Setenv("KAGGLE_KEY", "")
	t.Setenv("HOME", t.TempDir())
	_, _, err := resolveKaggleCredentials("", "")
	if err == nil {
		t.Fatal("expected error when no credentials available")
	}
}
