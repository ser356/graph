package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"google.golang.org/adk/v2/session"
)

// Store is the SQLite envelope for graph sessions. It intentionally
// mirrors only what Start/Submit needs, plus an event log we can replay
// on process restart via ReconstructRunState.
type Store struct {
	db *sql.DB
}

// OpenStore opens (or creates) the SQLite file at path. Parent
// directories are created if missing.
func OpenStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("store: mkdir: %w", err)
	}
	// Pure-Go driver from modernc.org/sqlite; no CGO required.
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	if err := initSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close closes the underlying handle.
func (s *Store) Close() error { return s.db.Close() }

func initSchema(db *sql.DB) error {
	const schema = `
	CREATE TABLE IF NOT EXISTS sessions (
		id                TEXT PRIMARY KEY,
		request           TEXT NOT NULL,
		status            TEXT NOT NULL DEFAULT 'paused',
		last_interrupt_id TEXT NOT NULL DEFAULT '',
		trace             TEXT NOT NULL DEFAULT '[]',
		created_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS events (
		session_id TEXT NOT NULL,
		seq        INTEGER NOT NULL,
		json       TEXT NOT NULL,
		PRIMARY KEY (session_id, seq)
	);
	CREATE INDEX IF NOT EXISTS idx_sessions_status ON sessions(status);
	`
	_, err := db.Exec(schema)
	if err != nil {
		return fmt.Errorf("store: init schema: %w", err)
	}
	return nil
}

// SaveSession inserts a fresh session row.
func (s *Store) SaveSession(ctx context.Context, id, request string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (id, request) VALUES (?, ?)
	`, id, request)
	if err != nil {
		return fmt.Errorf("store: insert session: %w", err)
	}
	return nil
}

// UpdateSession writes the latest status/trace snapshot back.
func (s *Store) UpdateSession(ctx context.Context, id, status, interruptID string, trace []TraceEntry) error {
	tr, err := json.Marshal(trace)
	if err != nil {
		return fmt.Errorf("store: encode trace: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE sessions
		SET status = ?, last_interrupt_id = ?, trace = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, status, interruptID, string(tr), id)
	if err != nil {
		return fmt.Errorf("store: update session: %w", err)
	}
	return nil
}

// AppendEvent stores one ADK event verbatim so the run can be rehydrated
// on a fresh process via Workflow.ReconstructRunState.
func (s *Store) AppendEvent(ctx context.Context, sessionID string, seq int, ev *session.Event) error {
	b, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("store: encode event: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO events (session_id, seq, json) VALUES (?, ?, ?)
	`, sessionID, seq, string(b))
	if err != nil {
		return fmt.Errorf("store: append event: %w", err)
	}
	return nil
}

// LoadEvents returns the ordered event log for a session.
func (s *Store) LoadEvents(ctx context.Context, sessionID string) ([]*session.Event, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT json FROM events WHERE session_id = ? ORDER BY seq ASC
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("store: load events: %w", err)
	}
	defer rows.Close()
	var out []*session.Event
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("store: scan: %w", err)
		}
		ev := &session.Event{}
		if err := json.Unmarshal([]byte(raw), ev); err != nil {
			return nil, fmt.Errorf("store: decode event: %w", err)
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// SessionEnvelope is the persisted view of a session row.
type SessionEnvelope struct {
	ID              string       `json:"id"`
	Request         string       `json:"request"`
	Status          string       `json:"status"`
	LastInterruptID string       `json:"last_interrupt_id"`
	Trace           []TraceEntry `json:"trace"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

// GetSession reads one row. Returns (nil, nil) if not found.
func (s *Store) GetSession(ctx context.Context, id string) (*SessionEnvelope, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, request, status, last_interrupt_id, trace, created_at, updated_at
		FROM sessions WHERE id = ?
	`, id)
	var e SessionEnvelope
	var traceRaw string
	err := row.Scan(&e.ID, &e.Request, &e.Status, &e.LastInterruptID, &traceRaw, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("store: get session: %w", err)
	}
	if err := json.Unmarshal([]byte(traceRaw), &e.Trace); err != nil {
		return nil, fmt.Errorf("store: decode trace: %w", err)
	}
	return &e, nil
}
