package history

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// TimeLayout is the timestamp format stored in local history.
const TimeLayout = "2006-01-02 15:04:05"

// Status describes the lifecycle of a sync batch.
type Status string

const (
	StatusProcessing        Status = "processing"
	StatusUploading         Status = "uploading"
	StatusSynced            Status = "synced"
	StatusUploadFailed      Status = "upload_failed"
	StatusRecognitionFailed Status = "recognition_failed"
	StatusNoItems           Status = "no_items"
	StatusCaptureFailed     Status = "capture_failed"
)

// ErrNotFound is returned when a batch does not exist.
var ErrNotFound = errors.New("sync batch not found")

// Batch is one capture/recognition/upload attempt.
type Batch struct {
	ID           string
	CapturedAt   string
	CompletedAt  string
	Status       Status
	WindowTitle  string
	StallCount   int
	ItemCount    int
	Server       string
	TargetSheet  string
	RemoteRange  string
	ErrorMessage string
	Warnings     string
	AttemptCount int
	Items        []Item
}

// Item is one recognized stall item row.
type Item struct {
	Position  int
	StallType string
	StallName string
	ItemName  string
	Detail    string
	Level     int
	Price     int64
	RawPrice  string
}

// Store persists local sync history in SQLite.
type Store struct {
	db        *sql.DB
	path      string
	closeOnce sync.Once
	closeErr  error
}

// DefaultPath returns the default history database path in the user config dir.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "mhxy", "history.db"), nil
}

// ResolvePath returns the configured path or the default path when empty.
func ResolvePath(configured string) (string, error) {
	if p := strings.TrimSpace(configured); p != "" {
		return filepath.Clean(p), nil
	}
	return DefaultPath()
}

// Open opens (and creates if needed) the history database at path.
// When path is empty the default user config directory is used.
func Open(configured string) (*Store, error) {
	path, err := ResolvePath(configured)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create history db directory: %w", err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open history db: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	for _, pragma := range []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("configure history db: %w", err)
		}
	}

	store := &Store{db: db, path: path}
	if err := store.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := store.recoverInterrupted(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

// Path returns the resolved database file path.
func (s *Store) Path() string {
	return s.path
}

// Close releases the database connection.
func (s *Store) Close() error {
	s.closeOnce.Do(func() {
		s.closeErr = s.db.Close()
	})
	return s.closeErr
}

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS sync_batches (
	id TEXT PRIMARY KEY,
	captured_at TEXT NOT NULL,
	completed_at TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	window_title TEXT NOT NULL DEFAULT '',
	stall_count INTEGER NOT NULL DEFAULT 0,
	item_count INTEGER NOT NULL DEFAULT 0,
	server TEXT NOT NULL DEFAULT '',
	target_sheet TEXT NOT NULL DEFAULT '',
	remote_range TEXT NOT NULL DEFAULT '',
	error_message TEXT NOT NULL DEFAULT '',
	warnings TEXT NOT NULL DEFAULT '',
	attempt_count INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS sync_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	batch_id TEXT NOT NULL,
	position INTEGER NOT NULL,
	stall_type TEXT NOT NULL,
	stall_name TEXT NOT NULL DEFAULT '',
	item_name TEXT NOT NULL,
	detail TEXT NOT NULL DEFAULT '',
	level INTEGER NOT NULL,
	price INTEGER NOT NULL,
	raw_price TEXT NOT NULL DEFAULT '',
	FOREIGN KEY(batch_id) REFERENCES sync_batches(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_sync_items_batch ON sync_items(batch_id, position);
CREATE INDEX IF NOT EXISTS idx_sync_batches_captured ON sync_batches(captured_at DESC);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate history db: %w", err)
	}
	if err := s.ensureColumn("sync_items", "detail", `ALTER TABLE sync_items ADD COLUMN detail TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	if err := s.ensureColumn("sync_batches", "server", `ALTER TABLE sync_batches ADD COLUMN server TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	return nil
}

func (s *Store) ensureColumn(table, column, alterSQL string) error {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return fmt.Errorf("inspect %s columns: %w", table, err)
	}
	exists := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan %s column: %w", table, err)
		}
		if name == column {
			exists = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate %s columns: %w", table, err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close %s columns: %w", table, err)
	}
	if exists {
		return nil
	}
	if _, err := s.db.Exec(alterSQL); err != nil {
		return fmt.Errorf("add %s.%s column: %w", table, column, err)
	}
	return nil
}

// recoverInterrupted converts batches left in flight by a previous process
// into failed batches. Items already recognized are kept so the user can
// manually retry the upload; nothing is retried automatically.
func (s *Store) recoverInterrupted() error {
	const query = `
UPDATE sync_batches
SET status = CASE WHEN item_count > 0 THEN 'upload_failed' ELSE 'recognition_failed' END,
    completed_at = ?,
    error_message = CASE WHEN error_message = '' THEN '上次处理被中断' ELSE error_message END
WHERE status IN ('processing', 'uploading')
`
	if _, err := s.db.Exec(query, nowString()); err != nil {
		return fmt.Errorf("recover interrupted batches: %w", err)
	}
	return nil
}

// CreateBatch inserts a new batch record.
func (s *Store) CreateBatch(batch Batch) error {
	if strings.TrimSpace(batch.ID) == "" {
		return errors.New("batch id must not be empty")
	}
	if batch.CapturedAt == "" {
		batch.CapturedAt = nowString()
	}
	_, err := s.db.Exec(`
INSERT INTO sync_batches (
	id, captured_at, completed_at, status, window_title, stall_count, item_count,
	server, target_sheet, remote_range, error_message, warnings, attempt_count
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		batch.ID, batch.CapturedAt, batch.CompletedAt, string(batch.Status), batch.WindowTitle,
		batch.StallCount, batch.ItemCount, batch.Server, batch.TargetSheet, batch.RemoteRange, batch.ErrorMessage,
		batch.Warnings, batch.AttemptCount,
	)
	if err != nil {
		return fmt.Errorf("create sync batch: %w", err)
	}
	return nil
}

// SetBatchServer records the recognized server and its target Bitable table.
func (s *Store) SetBatchServer(id, server string) error {
	server = strings.TrimSpace(server)
	_, err := s.db.Exec(`
UPDATE sync_batches
SET server = ?, target_sheet = ?
WHERE id = ?`, server, server, id)
	if err != nil {
		return fmt.Errorf("set batch server: %w", err)
	}
	return nil
}

// SaveRecognition stores recognized items and moves a processing batch to
// uploading, incrementing the upload attempt counter.
func (s *Store) SaveRecognition(id string, items []Item, stallCount int, warnings string) (bool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return false, fmt.Errorf("begin recognition transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.Exec(`
UPDATE sync_batches
SET stall_count = ?, item_count = ?, warnings = ?, status = ?, completed_at = '',
    error_message = '', attempt_count = attempt_count + 1
WHERE id = ? AND status = ?`,
		stallCount, len(items), warnings, string(StatusUploading), id, string(StatusProcessing),
	)
	if err != nil {
		return false, fmt.Errorf("update batch recognition: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("check batch update: %w", err)
	}
	if affected == 0 {
		return false, nil
	}

	if _, err := tx.Exec(`DELETE FROM sync_items WHERE batch_id = ?`, id); err != nil {
		return false, fmt.Errorf("clear previous items: %w", err)
	}
	for i, item := range items {
		position := item.Position
		if position <= 0 {
			position = i + 1
		}
		if _, err := tx.Exec(`
INSERT INTO sync_items (batch_id, position, stall_type, stall_name, item_name, detail, level, price, raw_price)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, position, item.StallType, item.StallName, item.ItemName, item.Detail, item.Level, item.Price, item.RawPrice,
		); err != nil {
			return false, fmt.Errorf("insert sync item: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit recognition transaction: %w", err)
	}
	return true, nil
}

// MarkNoItems finalizes a processing batch that produced no valid items.
func (s *Store) MarkNoItems(id string, stallCount int, warnings string) error {
	_, err := s.db.Exec(`
UPDATE sync_batches
SET status = ?, stall_count = ?, item_count = 0, warnings = ?, completed_at = ?,
    error_message = ''
WHERE id = ? AND status = ?`,
		string(StatusNoItems), stallCount, warnings, nowString(), id, string(StatusProcessing),
	)
	if err != nil {
		return fmt.Errorf("mark batch no items: %w", err)
	}
	return nil
}

// MarkFailed marks a batch as failed with a user-facing error message.
func (s *Store) MarkFailed(id string, status Status, errMsg string) error {
	switch status {
	case StatusRecognitionFailed, StatusCaptureFailed, StatusUploadFailed:
	default:
		return fmt.Errorf("unsupported failure status %q", status)
	}
	_, err := s.db.Exec(`
UPDATE sync_batches
SET status = ?, completed_at = ?, error_message = ?
WHERE id = ?`,
		string(status), nowString(), truncateMessage(errMsg), id,
	)
	if err != nil {
		return fmt.Errorf("mark batch failed: %w", err)
	}
	return nil
}

// MarkSynced marks a batch as uploaded and records the remote updated range.
func (s *Store) MarkSynced(id, remoteRange string) error {
	_, err := s.db.Exec(`
UPDATE sync_batches
SET status = ?, remote_range = ?, completed_at = ?, error_message = ''
WHERE id = ?`,
		string(StatusSynced), remoteRange, nowString(), id,
	)
	if err != nil {
		return fmt.Errorf("mark batch synced: %w", err)
	}
	return nil
}

// MarkUploading atomically claims an upload_failed batch for a manual retry.
// It returns false when the batch is not retryable.
func (s *Store) MarkUploading(id string) (bool, error) {
	result, err := s.db.Exec(`
UPDATE sync_batches
SET status = ?, error_message = '', completed_at = '', attempt_count = attempt_count + 1
WHERE id = ? AND status = ? AND item_count > 0`,
		string(StatusUploading), id, string(StatusUploadFailed),
	)
	if err != nil {
		return false, fmt.Errorf("mark batch uploading: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("check batch retry state: %w", err)
	}
	return affected > 0, nil
}

// GetBatch returns a single batch with its items.
func (s *Store) GetBatch(id string) (*Batch, error) {
	row := s.db.QueryRow(`
SELECT id, captured_at, completed_at, status, window_title, stall_count, item_count,
       server, target_sheet, remote_range, error_message, warnings, attempt_count
FROM sync_batches WHERE id = ?`, id)

	batch, err := scanBatch(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get sync batch: %w", err)
	}
	items, err := s.loadItems(id)
	if err != nil {
		return nil, err
	}
	batch.Items = items
	return &batch, nil
}

// ListBatches returns the most recent batches (newest first) with their items.
func (s *Store) ListBatches(limit int) ([]Batch, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(`
SELECT id, captured_at, completed_at, status, window_title, stall_count, item_count,
       server, target_sheet, remote_range, error_message, warnings, attempt_count
FROM sync_batches
ORDER BY captured_at DESC, rowid DESC
LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list sync batches: %w", err)
	}
	defer rows.Close()

	batches := make([]Batch, 0)
	for rows.Next() {
		batch, err := scanBatch(rows)
		if err != nil {
			return nil, fmt.Errorf("scan sync batch: %w", err)
		}
		batches = append(batches, batch)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sync batches: %w", err)
	}

	for i := range batches {
		items, err := s.loadItems(batches[i].ID)
		if err != nil {
			return nil, err
		}
		batches[i].Items = items
	}
	return batches, nil
}

type batchScanner interface {
	Scan(dest ...any) error
}

func scanBatch(scanner batchScanner) (Batch, error) {
	var batch Batch
	var status string
	err := scanner.Scan(
		&batch.ID, &batch.CapturedAt, &batch.CompletedAt, &status, &batch.WindowTitle,
		&batch.StallCount, &batch.ItemCount, &batch.Server, &batch.TargetSheet, &batch.RemoteRange,
		&batch.ErrorMessage, &batch.Warnings, &batch.AttemptCount,
	)
	if err != nil {
		return Batch{}, err
	}
	batch.Status = Status(status)
	return batch, nil
}

func (s *Store) loadItems(batchID string) ([]Item, error) {
	rows, err := s.db.Query(`
SELECT position, stall_type, stall_name, item_name, detail, level, price, raw_price
FROM sync_items WHERE batch_id = ? ORDER BY position ASC, id ASC`, batchID)
	if err != nil {
		return nil, fmt.Errorf("load sync items: %w", err)
	}
	defer rows.Close()

	items := make([]Item, 0)
	for rows.Next() {
		var item Item
		if err := rows.Scan(
			&item.Position, &item.StallType, &item.StallName, &item.ItemName, &item.Detail,
			&item.Level, &item.Price, &item.RawPrice,
		); err != nil {
			return nil, fmt.Errorf("scan sync item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sync items: %w", err)
	}
	return items, nil
}

func nowString() string {
	return time.Now().Format(TimeLayout)
}

func truncateMessage(msg string) string {
	msg = strings.TrimSpace(msg)
	const maxLen = 1000
	runes := []rune(msg)
	if len(runes) > maxLen {
		return string(runes[:maxLen]) + "…"
	}
	return msg
}
