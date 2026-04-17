package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS items (
	id           TEXT PRIMARY KEY,
	source_id    TEXT NOT NULL,
	source_name  TEXT NOT NULL,
	external_id  TEXT NOT NULL,
	title        TEXT NOT NULL,
	url          TEXT NOT NULL,
	summary      TEXT NOT NULL DEFAULT '',
	tags         TEXT NOT NULL DEFAULT '[]',
	published_at INTEGER NOT NULL,
	seen_at      INTEGER NOT NULL,
	read         INTEGER NOT NULL DEFAULT 0,
	metadata     TEXT NOT NULL DEFAULT '{}'
);

CREATE INDEX IF NOT EXISTS idx_items_source_id    ON items(source_id);
CREATE INDEX IF NOT EXISTS idx_items_published_at ON items(published_at DESC);
CREATE INDEX IF NOT EXISTS idx_items_read         ON items(read);

CREATE TABLE IF NOT EXISTS sources_state (
	source_id    TEXT PRIMARY KEY,
	last_fetched INTEGER NOT NULL,
	last_error   TEXT NOT NULL DEFAULT ''
);
`

// Store provides SQLite-backed persistence for items and source state.
type Store struct {
	db *sql.DB
}

// OpenStore opens (or creates) the SQLite database at dbPath, applying the
// schema if it does not already exist.
func OpenStore(dbPath string) (*Store, error) {
	dbPath = expandHome(dbPath)
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("store: create db dir: %w", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite is single-writer
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("store: apply schema: %w", err)
	}
	// Idempotent migrations for existing databases.
	_, _ = db.Exec(`ALTER TABLE items ADD COLUMN saved INTEGER NOT NULL DEFAULT 0`)
	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS idx_items_saved ON items(saved)`)
	return &Store{db: db}, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// SaveItems inserts items that do not already exist (deduplication by ID).
// Returns the number of newly inserted items.
func (s *Store) SaveItems(ctx context.Context, items []Item) (int, error) {
	const q = `
INSERT OR IGNORE INTO items
	(id, source_id, source_name, external_id, title, url, summary, tags, published_at, seen_at, read, saved, metadata)
VALUES
	(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: begin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	stmt, err := tx.PrepareContext(ctx, q)
	if err != nil {
		return 0, fmt.Errorf("store: prepare insert: %w", err)
	}
	defer stmt.Close()

	inserted := 0
	for _, item := range items {
		tagsJSON, err := json.Marshal(item.Tags)
		if err != nil {
			return inserted, fmt.Errorf("store: marshal tags: %w", err)
		}
		metaJSON, err := json.Marshal(item.Metadata)
		if err != nil {
			return inserted, fmt.Errorf("store: marshal metadata: %w", err)
		}
		res, err := stmt.ExecContext(ctx,
			item.ID,
			item.SourceID,
			item.SourceName,
			item.ExternalID,
			item.Title,
			item.URL,
			item.Summary,
			string(tagsJSON),
			item.PublishedAt.Unix(),
			item.SeenAt.Unix(),
			boolToInt(item.Read),
			boolToInt(item.Saved),
			string(metaJSON),
		)
		if err != nil {
			return inserted, fmt.Errorf("store: insert item %s: %w", item.ID, err)
		}
		n, _ := res.RowsAffected()
		inserted += int(n)
	}

	if err := tx.Commit(); err != nil {
		return inserted, fmt.Errorf("store: commit: %w", err)
	}
	return inserted, nil
}

// LoadItems returns items matching the given filter, ordered by published_at DESC.
func (s *Store) LoadItems(ctx context.Context, filter ItemFilter) ([]Item, error) {
	where, args := filter.toSQL()
	q := `SELECT id, source_id, source_name, external_id, title, url, summary, tags,
	             published_at, seen_at, read, saved, metadata
	      FROM items` + where + ` ORDER BY published_at DESC LIMIT 500`

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: query items: %w", err)
	}
	defer rows.Close()

	var items []Item
	for rows.Next() {
		var (
			item        Item
			publishedAt int64
			seenAt      int64
			readInt     int
			savedInt    int
			tagsJSON    string
			metaJSON    string
		)
		if err := rows.Scan(
			&item.ID, &item.SourceID, &item.SourceName, &item.ExternalID,
			&item.Title, &item.URL, &item.Summary, &tagsJSON,
			&publishedAt, &seenAt, &readInt, &savedInt, &metaJSON,
		); err != nil {
			return nil, fmt.Errorf("store: scan row: %w", err)
		}
		item.PublishedAt = time.Unix(publishedAt, 0)
		item.SeenAt = time.Unix(seenAt, 0)
		item.Read = readInt != 0
		item.Saved = savedInt != 0
		if err := json.Unmarshal([]byte(tagsJSON), &item.Tags); err != nil {
			item.Tags = nil
		}
		if err := json.Unmarshal([]byte(metaJSON), &item.Metadata); err != nil {
			item.Metadata = nil
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// ClearTagsForNonGitHubSources sets tags to an empty array for every item
// whose source is not a GitHub Issues source. Safe to call on every startup —
// it is idempotent and fast when tags are already empty.
func (s *Store) ClearTagsForNonGitHubSources(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE items SET tags = '[]' WHERE source_id NOT LIKE 'github:%' AND tags != '[]'`,
	)
	if err != nil {
		return fmt.Errorf("store: clear non-github tags: %w", err)
	}
	return nil
}

// ResetItems deletes all items and source state from the database.
func (s *Store) ResetItems(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM items`); err != nil {
		return fmt.Errorf("store: delete items: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sources_state`); err != nil {
		return fmt.Errorf("store: delete sources state: %w", err)
	}
	return nil
}

// MarkRead sets the read flag on a single item by ID.
func (s *Store) MarkRead(ctx context.Context, itemID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE items SET read = 1 WHERE id = ?`, itemID)
	if err != nil {
		return fmt.Errorf("store: mark read: %w", err)
	}
	return nil
}

// ToggleSaved flips the saved flag on a single item and returns the new state.
func (s *Store) ToggleSaved(ctx context.Context, itemID string) (bool, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE items SET saved = NOT saved WHERE id = ?`, itemID); err != nil {
		return false, fmt.Errorf("store: toggle saved: %w", err)
	}
	var saved int
	if err := s.db.QueryRowContext(ctx, `SELECT saved FROM items WHERE id = ?`, itemID).Scan(&saved); err != nil {
		return false, fmt.Errorf("store: get saved: %w", err)
	}
	return saved != 0, nil
}

// SetSourceState records the result of the last fetch for a source.
func (s *Store) SetSourceState(ctx context.Context, sourceID string, fetchedAt time.Time, fetchErr error) error {
	errMsg := ""
	if fetchErr != nil {
		errMsg = fetchErr.Error()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO sources_state (source_id, last_fetched, last_error) VALUES (?, ?, ?)`,
		sourceID, fetchedAt.Unix(), errMsg,
	)
	if err != nil {
		return fmt.Errorf("store: set source state: %w", err)
	}
	return nil
}

// GetSourceState returns the last fetch timestamp and error for a source.
// Returns zero time and empty error if the source has never been fetched.
func (s *Store) GetSourceState(ctx context.Context, sourceID string) (time.Time, string, error) {
	var (
		lastFetched int64
		lastError   string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT last_fetched, last_error FROM sources_state WHERE source_id = ?`, sourceID,
	).Scan(&lastFetched, &lastError)
	if err == sql.ErrNoRows {
		return time.Time{}, "", nil
	}
	if err != nil {
		return time.Time{}, "", fmt.Errorf("store: get source state: %w", err)
	}
	return time.Unix(lastFetched, 0), lastError, nil
}

// ItemFilter holds optional filter criteria for LoadItems.
type ItemFilter struct {
	UnreadOnly bool
	SavedOnly  bool
	SourceID   string
	Tag        string
}

func (f ItemFilter) toSQL() (string, []any) {
	var clauses []string
	var args []any

	if f.UnreadOnly {
		clauses = append(clauses, "read = 0")
	}
	if f.SavedOnly {
		clauses = append(clauses, "saved = 1")
	}
	if f.SourceID != "" {
		clauses = append(clauses, "source_id = ?")
		args = append(args, f.SourceID)
	}
	if f.Tag != "" {
		// Tags are stored as a JSON array; use LIKE for a simple substring match.
		clauses = append(clauses, `tags LIKE ?`)
		args = append(args, "%"+f.Tag+"%")
	}

	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}
