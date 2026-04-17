package core_test

import (
	"context"
	"testing"

	"github.com/matzalazar/radar/internal/core"
)

func TestToggleSaved(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	if _, err := store.SaveItems(ctx, []core.Item{testItem("s1", "rss:feed", "Feed")}); err != nil {
		t.Fatal(err)
	}

	saved, err := store.ToggleSaved(ctx, "s1")
	if err != nil {
		t.Fatalf("ToggleSaved: %v", err)
	}
	if !saved {
		t.Error("expected saved=true after first toggle")
	}

	saved, err = store.ToggleSaved(ctx, "s1")
	if err != nil {
		t.Fatalf("ToggleSaved second: %v", err)
	}
	if saved {
		t.Error("expected saved=false after second toggle")
	}
}

func TestLoadItems_FilterSavedOnly(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	items := []core.Item{
		testItem("sv1", "rss:feed", "Feed"),
		testItem("sv2", "rss:feed", "Feed"),
	}
	if _, err := store.SaveItems(ctx, items); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ToggleSaved(ctx, "sv1"); err != nil {
		t.Fatal(err)
	}

	loaded, err := store.LoadItems(ctx, core.ItemFilter{SavedOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 || loaded[0].ID != "sv1" {
		t.Errorf("expected only saved item sv1, got %v", loaded)
	}
}

func TestLoadItems_FilterByTag(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	goItem := testItem("t1", "rss:feed", "Feed")
	goItem.Tags = []string{"golang"}
	pyItem := testItem("t2", "rss:feed", "Feed")
	pyItem.Tags = []string{"python"}

	if _, err := store.SaveItems(ctx, []core.Item{goItem, pyItem}); err != nil {
		t.Fatal(err)
	}

	loaded, err := store.LoadItems(ctx, core.ItemFilter{Tag: "golang"})
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 || loaded[0].ID != "t1" {
		t.Errorf("expected item t1 tagged golang, got %v", loaded)
	}
}

func TestClearTagsForNonGitHubSources(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	rssItem := testItem("c1", "rss:feed", "Feed")
	rssItem.Tags = []string{"tag1"}
	ghItem := testItem("c2", "github:owner/repo", "GH")
	ghItem.Tags = []string{"label1"}

	if _, err := store.SaveItems(ctx, []core.Item{rssItem, ghItem}); err != nil {
		t.Fatal(err)
	}

	if err := store.ClearTagsForNonGitHubSources(ctx); err != nil {
		t.Fatalf("ClearTagsForNonGitHubSources: %v", err)
	}

	loaded, err := store.LoadItems(ctx, core.ItemFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range loaded {
		switch item.SourceID {
		case "rss:feed":
			if len(item.Tags) != 0 {
				t.Errorf("RSS item should have empty tags after clear, got %v", item.Tags)
			}
		case "github:owner/repo":
			if len(item.Tags) == 0 {
				t.Error("GitHub item should retain tags after clear")
			}
		}
	}
}
