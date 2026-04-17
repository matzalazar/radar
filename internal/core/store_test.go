package core_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/matzalazar/radar/internal/core"
)

func newTestStore(t *testing.T) *core.Store {
	t.Helper()
	store, err := core.OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func testItem(id, sourceID, sourceName string) core.Item {
	return core.Item{
		ID:          id,
		SourceID:    sourceID,
		SourceName:  sourceName,
		ExternalID:  id,
		Title:       "Title " + id,
		URL:         "https://example.com/" + id,
		Tags:        []string{"tag1"},
		PublishedAt: time.Now().Truncate(time.Second),
		SeenAt:      time.Now().Truncate(time.Second),
	}
}

func TestSaveItems_Insert(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	items := []core.Item{testItem("a1", "rss:feed", "Feed")}
	n, err := store.SaveItems(ctx, items)
	if err != nil {
		t.Fatalf("SaveItems: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1 inserted, got %d", n)
	}
}

func TestSaveItems_Deduplication(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	items := []core.Item{testItem("dup1", "rss:feed", "Feed")}
	if _, err := store.SaveItems(ctx, items); err != nil {
		t.Fatal(err)
	}
	n, err := store.SaveItems(ctx, items)
	if err != nil {
		t.Fatalf("SaveItems dedup: %v", err)
	}
	if n != 0 {
		t.Errorf("expected 0 re-inserted on dedup, got %d", n)
	}
}

func TestLoadItems_All(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	items := []core.Item{
		testItem("x1", "rss:feed", "Feed"),
		testItem("x2", "rss:feed", "Feed"),
	}
	if _, err := store.SaveItems(ctx, items); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadItems(ctx, core.ItemFilter{})
	if err != nil {
		t.Fatalf("LoadItems: %v", err)
	}
	if len(loaded) != 2 {
		t.Errorf("expected 2 items, got %d", len(loaded))
	}
}

func TestLoadItems_FilterBySourceID(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	items := []core.Item{
		testItem("f1", "rss:feed1", "Feed1"),
		testItem("f2", "rss:feed2", "Feed2"),
	}
	if _, err := store.SaveItems(ctx, items); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadItems(ctx, core.ItemFilter{SourceID: "rss:feed1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 || loaded[0].SourceID != "rss:feed1" {
		t.Errorf("unexpected filter result: %v", loaded)
	}
}

func TestLoadItems_FilterUnreadOnly(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	items := []core.Item{
		testItem("u1", "rss:feed", "Feed"),
		testItem("u2", "rss:feed", "Feed"),
	}
	if _, err := store.SaveItems(ctx, items); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkRead(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadItems(ctx, core.ItemFilter{UnreadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 || loaded[0].ID != "u2" {
		t.Errorf("expected only unread item u2, got %v", loaded)
	}
}

func TestMarkRead(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	item := testItem("mr1", "rss:feed", "Feed")
	if _, err := store.SaveItems(ctx, []core.Item{item}); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkRead(ctx, "mr1"); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	loaded, err := store.LoadItems(ctx, core.ItemFilter{UnreadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 0 {
		t.Errorf("expected 0 unread after MarkRead, got %d", len(loaded))
	}
}

func TestResetItems(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	if _, err := store.SaveItems(ctx, []core.Item{testItem("r1", "rss:feed", "Feed")}); err != nil {
		t.Fatal(err)
	}
	if err := store.ResetItems(ctx); err != nil {
		t.Fatalf("ResetItems: %v", err)
	}
	loaded, err := store.LoadItems(ctx, core.ItemFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 0 {
		t.Errorf("expected 0 items after reset, got %d", len(loaded))
	}
}

func TestSourceState(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	// No state yet: should return zero time and empty error string.
	ts, errStr, err := store.GetSourceState(ctx, "rss:feed")
	if err != nil {
		t.Fatalf("GetSourceState: %v", err)
	}
	if !ts.IsZero() || errStr != "" {
		t.Errorf("expected zero state, got ts=%v err=%q", ts, errStr)
	}

	now := time.Now().Truncate(time.Second)
	if err := store.SetSourceState(ctx, "rss:feed", now, nil); err != nil {
		t.Fatalf("SetSourceState: %v", err)
	}
	ts2, errStr2, err := store.GetSourceState(ctx, "rss:feed")
	if err != nil {
		t.Fatalf("GetSourceState after set: %v", err)
	}
	if !ts2.Equal(now) {
		t.Errorf("expected %v, got %v", now, ts2)
	}
	if errStr2 != "" {
		t.Errorf("expected empty error string, got %q", errStr2)
	}
}

func TestItemID_Deterministic(t *testing.T) {
	id1 := core.ItemID("reddit:golang", "post-1")
	id2 := core.ItemID("reddit:golang", "post-1")
	if id1 != id2 {
		t.Error("ItemID is not deterministic")
	}
}

func TestItemID_Unique(t *testing.T) {
	id1 := core.ItemID("reddit:golang", "post-1")
	id2 := core.ItemID("reddit:golang", "post-2")
	id3 := core.ItemID("reddit:python", "post-1")
	if id1 == id2 {
		t.Error("different external IDs should produce different ItemIDs")
	}
	if id1 == id3 {
		t.Error("different source IDs should produce different ItemIDs")
	}
}
