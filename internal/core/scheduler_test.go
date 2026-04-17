package core_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/matzalazar/radar/internal/core"
)

// mockSource is a test double for core.Source.
type mockSource struct {
	id       string
	name     string
	interval time.Duration
	fetchFn  func(ctx context.Context) ([]core.Item, error)
}

func (m *mockSource) ID() string                  { return m.id }
func (m *mockSource) Name() string                { return m.name }
func (m *mockSource) PollInterval() time.Duration { return m.interval }
func (m *mockSource) Fetch(ctx context.Context) ([]core.Item, error) {
	return m.fetchFn(ctx)
}

func newSchedulerStore(t *testing.T) *core.Store {
	t.Helper()
	s, err := core.OpenStore(filepath.Join(t.TempDir(), "sched_test.db"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// TestScheduler_FailingSourceDoesNotBlockOthers verifies that a source whose
// Fetch returns an error every time does not prevent other sources from
// delivering their items.
func TestScheduler_FailingSourceDoesNotBlockOthers(t *testing.T) {
	store := newSchedulerStore(t)

	failing := &mockSource{
		id:       "fail:source",
		name:     "Failing",
		interval: time.Minute,
		fetchFn: func(ctx context.Context) ([]core.Item, error) {
			return nil, fmt.Errorf("simulated network error")
		},
	}

	item := testItem("sched-ok-1", "ok:source", "OK Source")
	succeeding := &mockSource{
		id:       "ok:source",
		name:     "OK Source",
		interval: time.Minute,
		fetchFn: func(ctx context.Context) ([]core.Item, error) {
			return []core.Item{item}, nil
		},
	}

	sched := core.NewScheduler([]core.Source{failing, succeeding}, store)
	sched.FetchTimeout = 200 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	sched.Start(ctx, true) // pollOnStartup — both fetch immediately
	<-ctx.Done()
	sched.Stop()

	items, err := store.LoadItems(context.Background(), core.ItemFilter{})
	if err != nil {
		t.Fatalf("LoadItems: %v", err)
	}
	if len(items) == 0 {
		t.Error("expected items from the succeeding source; got none — failing source may have blocked it")
	}
}

// TestScheduler_FetchTimeoutCancelsSlowFetch verifies that a Fetch call that
// does not return within FetchTimeout is cancelled by the scheduler.
func TestScheduler_FetchTimeoutCancelsSlowFetch(t *testing.T) {
	store := newSchedulerStore(t)

	cancelled := make(chan struct{}, 1)
	slow := &mockSource{
		id:       "slow:source",
		name:     "Slow",
		interval: time.Minute,
		fetchFn: func(ctx context.Context) ([]core.Item, error) {
			<-ctx.Done() // block until the timeout fires
			cancelled <- struct{}{}
			return nil, ctx.Err()
		},
	}

	sched := core.NewScheduler([]core.Source{slow}, store)
	sched.FetchTimeout = 50 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sched.Start(ctx, true)

	select {
	case <-cancelled:
		// timeout fired and cancelled the in-progress fetch — correct
	case <-time.After(time.Second):
		t.Error("fetch was not cancelled within the expected timeout")
	}

	sched.Stop()
}

// TestScheduler_StopCancelsInProgressFetches verifies that calling Stop()
// cancels any Fetch calls that are still in flight.
func TestScheduler_StopCancelsInProgressFetches(t *testing.T) {
	store := newSchedulerStore(t)

	started := make(chan struct{})
	cancelled := make(chan struct{}, 1)

	blocking := &mockSource{
		id:       "blocking:source",
		name:     "Blocking",
		interval: time.Minute,
		fetchFn: func(ctx context.Context) ([]core.Item, error) {
			close(started)
			<-ctx.Done()
			cancelled <- struct{}{}
			return nil, ctx.Err()
		},
	}

	sched := core.NewScheduler([]core.Source{blocking}, store)
	sched.FetchTimeout = 30 * time.Second // long timeout — only Stop() should cancel

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sched.Start(ctx, true)

	select {
	case <-started:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("fetch did not start in time")
	}

	sched.Stop()

	select {
	case <-cancelled:
		// Stop() propagated cancellation to the in-progress fetch — correct
	case <-time.After(time.Second):
		t.Error("in-progress fetch was not cancelled after Stop()")
	}
}
