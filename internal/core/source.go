package core

import (
	"context"
	"time"
)

// Source is the interface every data connector must implement.
type Source interface {
	// ID returns a stable, unique identifier for this source (e.g. "reddit:AppIdeas").
	ID() string
	// Name returns a human-readable label shown in the TUI.
	Name() string
	// Fetch retrieves the latest items from the source.
	Fetch(ctx context.Context) ([]Item, error)
	// PollInterval returns how often the scheduler should call Fetch.
	PollInterval() time.Duration
}

// Item is the canonical domain object stored and displayed by radar.
type Item struct {
	ID          string         // deterministic hash: sourceID + externalID
	SourceID    string
	SourceName  string
	ExternalID  string
	Title       string
	URL         string
	Summary     string
	Tags        []string
	PublishedAt time.Time
	SeenAt      time.Time
	Read        bool
	Saved       bool
	Metadata    map[string]any
}
