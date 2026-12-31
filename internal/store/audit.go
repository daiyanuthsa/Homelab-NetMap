package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// AuditEntry represents a single logged control action.
type AuditEntry struct {
	ID           int64     `json:"id"`
	Timestamp    time.Time `json:"timestamp"`
	Actor        string    `json:"actor"`
	DeviceID     string    `json:"device_id"`
	Action       string    `json:"action"`
	Target       string    `json:"target,omitempty"`
	Payload      string    `json:"payload,omitempty"`
	Status       string    `json:"status"`
	ErrorMessage string    `json:"error_message,omitempty"`
}

// AuditStore persists control action history in pure-Go SQLite (no CGO).
type AuditStore struct {
	db *sql.DB
}

// OpenAuditStore opens/initializes the SQLite database at dbPath.
func OpenAuditStore(dbPath string) (*AuditStore, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create sqlite dir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", dbPath, err)
	}
	db.SetMaxOpenConns(1)

	const schema = `
CREATE TABLE IF NOT EXISTS audit_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	timestamp TEXT NOT NULL,
	actor TEXT NOT NULL,
	device_id TEXT NOT NULL,
	action TEXT NOT NULL,
	target TEXT NOT NULL DEFAULT '',
	payload TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	error_message TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_timestamp ON audit_logs (id DESC);
`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init audit schema: %w", err)
	}

	return &AuditStore{db: db}, nil
}

// Close closes the underlying SQLite connection.
func (s *AuditStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Insert appends a new audit log record.
func (s *AuditStore) Insert(entry AuditEntry) error {
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	if entry.Actor == "" {
		entry.Actor = "admin"
	}
	_, err := s.db.Exec(
		`INSERT INTO audit_logs (timestamp, actor, device_id, action, target, payload, status, error_message)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.Timestamp.UTC().Format(time.RFC3339Nano),
		entry.Actor,
		entry.DeviceID,
		entry.Action,
		entry.Target,
		entry.Payload,
		entry.Status,
		entry.ErrorMessage,
	)
	return err
}

// ListRecent returns the most recent limit audit entries (default 50).
func (s *AuditStore) ListRecent(limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, timestamp, actor, device_id, action, target, payload, status, error_message
		 FROM audit_logs
		 ORDER BY id DESC
		 LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]AuditEntry, 0, limit)
	for rows.Next() {
		var e AuditEntry
		var ts string
		if err := rows.Scan(&e.ID, &ts, &e.Actor, &e.DeviceID, &e.Action, &e.Target, &e.Payload, &e.Status, &e.ErrorMessage); err != nil {
			return nil, err
		}
		if parsed, err := time.Parse(time.RFC3339Nano, ts); err == nil {
			e.Timestamp = parsed
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
