package core

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// FetchResultMsg is sent to the Bubble Tea program when a source completes a fetch.
type FetchResultMsg struct {
	SourceID  string
	NewItems  []Item
	FetchedAt time.Time
	Err       error
}

// Scheduler runs one goroutine per Source, respecting each source's PollInterval.
// New items are delivered to the Bubble Tea program via tea.Program.Send.
type Scheduler struct {
	store         *Store
	program       *tea.Program
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup
	mu            sync.RWMutex // protects sources and sourceCancels
	sources       []Source
	sourceCancels map[string]context.CancelFunc
	// FetchTimeout caps each individual Fetch call. Defaults to 30s.
	// Override in tests to keep test durations short.
	FetchTimeout time.Duration
}

// NewScheduler creates a Scheduler for the given sources.
func NewScheduler(sources []Source, store *Store) *Scheduler {
	return &Scheduler{
		sources: sources,
		store:   store,
	}
}

// Start launches one polling goroutine per source. Call SetProgram before
// calling Start so that results can be delivered.
func (s *Scheduler) Start(ctx context.Context, pollOnStartup bool) {
	ctx, cancel := context.WithCancel(ctx)
	s.ctx = ctx
	s.cancel = cancel
	s.sourceCancels = make(map[string]context.CancelFunc)

	s.mu.RLock()
	srcs := make([]Source, len(s.sources))
	copy(srcs, s.sources)
	s.mu.RUnlock()

	for _, src := range srcs {
		srcCtx, srcCancel := context.WithCancel(ctx)
		s.mu.Lock()
		s.sourceCancels[src.ID()] = srcCancel
		s.mu.Unlock()
		s.wg.Add(1)
		go s.pollLoop(srcCtx, src, pollOnStartup)
	}
}

// SetProgram wires the Bubble Tea program that receives FetchResultMsg messages.
func (s *Scheduler) SetProgram(p *tea.Program) {
	s.program = p
}

// AddSource adds a new source at runtime and starts polling it immediately.
// Safe to call after Start.
func (s *Scheduler) AddSource(src Source) {
	if s.ctx == nil {
		return
	}
	srcCtx, srcCancel := context.WithCancel(s.ctx)
	s.mu.Lock()
	s.sources = append(s.sources, src)
	s.sourceCancels[src.ID()] = srcCancel
	s.mu.Unlock()

	s.wg.Add(1)
	go s.pollLoop(srcCtx, src, true)
}

// RemoveSource stops the polling goroutine for the given source ID and removes
// it from the scheduler. No-op if the source is not found.
func (s *Scheduler) RemoveSource(sourceID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if cancel, ok := s.sourceCancels[sourceID]; ok {
		cancel()
		delete(s.sourceCancels, sourceID)
	}

	filtered := s.sources[:0]
	for _, src := range s.sources {
		if src.ID() != sourceID {
			filtered = append(filtered, src)
		}
	}
	s.sources = filtered
}

// FetchAll triggers an immediate fetch of all sources, bypassing the poll
// interval. Used for manual refresh.
func (s *Scheduler) FetchAll(ctx context.Context) {
	s.mu.RLock()
	srcs := make([]Source, len(s.sources))
	copy(srcs, s.sources)
	s.mu.RUnlock()

	for _, src := range srcs {
		go s.fetchOnce(ctx, src)
	}
}

// Stop cancels all polling goroutines and waits for them to finish.
func (s *Scheduler) Stop() {
	if s.cancel != nil {
		s.cancel()
	}
	s.wg.Wait()
}

func (s *Scheduler) pollLoop(ctx context.Context, src Source, pollOnStartup bool) {
	defer s.wg.Done()

	if pollOnStartup {
		s.fetchOnce(ctx, src)
	}

	ticker := time.NewTicker(src.PollInterval())
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.fetchOnce(ctx, src)
		}
	}
}

func (s *Scheduler) fetchOnce(ctx context.Context, src Source) {
	timeout := s.FetchTimeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	fetchCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	fetchedAt := time.Now()
	items, err := src.Fetch(fetchCtx)

	var newItems []Item
	if err == nil && len(items) > 0 {
		var storeErr error
		_, storeErr = s.store.SaveItems(ctx, items)
		if storeErr != nil {
			log.Printf("scheduler: save items for %s: %v", src.ID(), storeErr)
		}
		// Identify which items were actually new (not yet seen by the TUI).
		// We deliver all fetched items; the TUI/store handles dedup display.
		newItems = items
	}

	if stateErr := s.store.SetSourceState(ctx, src.ID(), fetchedAt, err); stateErr != nil {
		log.Printf("scheduler: set source state for %s: %v", src.ID(), stateErr)
	}

	if s.program != nil {
		s.program.Send(FetchResultMsg{
			SourceID:  src.ID(),
			NewItems:  newItems,
			FetchedAt: fetchedAt,
			Err:       err,
		})
	}
}

// ItemID returns a deterministic ID for an item given its source ID and an
// external identifier (e.g. post URL, issue number).
func ItemID(sourceID, externalID string) string {
	h := sha256.Sum256([]byte(sourceID + "\x00" + externalID))
	return fmt.Sprintf("%x", h[:8])
}
