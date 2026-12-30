// Package db opens the panel's SQLite database and applies its schema migrations.
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"

	// Registers the pure Go "sqlite" driver, which needs no cgo.
	_ "modernc.org/sqlite"
)

const expiryCleanupTimeout = 10 * time.Second

// ErrUnknownRouter is returned when a router has no database.
var ErrUnknownRouter = errors.New("the router has no database")

// Registry opens one SQLite database per router, each in its own file named
// after the router's system ID, and keeps the opened connections.
type Registry struct {
	dir      string
	mu       sync.Mutex
	conns    map[string]*sqlx.DB
	stop     chan struct{}
	stopOnce sync.Once
}

//go:embed migrations/*.sql
var migrationFiles embed.FS

// NewRegistry creates dir if it does not exist and returns a Registry that keeps its databases there.
func NewRegistry(dir string) (*Registry, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("failed to create database directory %s: %w", dir, err)
	}
	return &Registry{dir: dir, conns: make(map[string]*sqlx.DB), stop: make(chan struct{})}, nil
}

// ForRouter returns the database of the router with the given system ID,
// creating and migrating its file on first use.
func (r *Registry) ForRouter(ctx context.Context, systemID string) (*sqlx.DB, error) {
	name, err := SanitizeName(systemID)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	return r.openLocked(ctx, name)
}

// ForExistingRouter is ForRouter for a system ID that comes from outside, such as a plugin's
// token: it fails with ErrUnknownRouter instead of creating a database.
func (r *Registry) ForExistingRouter(ctx context.Context, systemID string) (*sqlx.DB, error) {
	name, err := SanitizeName(systemID)
	if err != nil {
		return nil, ErrUnknownRouter
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.fileMissing(name) {
		return nil, ErrUnknownRouter
	}
	return r.openLocked(ctx, name)
}

func (r *Registry) openLocked(ctx context.Context, name string) (*sqlx.DB, error) {
	if conn, ok := r.conns[name]; ok {
		if !r.fileMissing(name) {
			return conn, nil
		}
		r.discard(name, conn)
	}

	conn, err := Open(ctx, r.dir, name)
	if err != nil {
		return nil, err
	}
	r.conns[name] = conn
	if _, err := DeleteExpiredDomesticAddresses(ctx, conn); err != nil {
		log.Printf("Failed to remove the expired domestic addresses of database %s: %v", name, err)
	}

	return conn, nil
}

func (r *Registry) fileMissing(name string) bool {
	_, err := os.Stat(filepath.Join(r.dir, name+".db"))
	return errors.Is(err, os.ErrNotExist)
}

func (r *Registry) discard(name string, conn *sqlx.DB) {
	if err := conn.Close(); err != nil {
		log.Printf("Failed to close the deleted database %s: %v", name, err)
	}
	delete(r.conns, name)
	for _, suffix := range []string{".db-wal", ".db-shm"} {
		if err := os.Remove(filepath.Join(r.dir, name+suffix)); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("Failed to delete %s: %v", name+suffix, err)
		}
	}
}

// StartExpiryCleanup starts a goroutine that, every interval, deletes the expired domestic
// addresses from every database the registry has open. Close stops it.
func (r *Registry) StartExpiryCleanup(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-r.stop:
				return
			case <-ticker.C:
				r.deleteExpired()
			}
		}
	}()
}

func (r *Registry) deleteExpired() {
	r.mu.Lock()
	defer r.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), expiryCleanupTimeout)
	defer cancel()

	for name, conn := range r.conns {
		if _, err := DeleteExpiredDomesticAddresses(ctx, conn); err != nil {
			log.Printf("Failed to remove the expired domestic addresses of database %s: %v", name, err)
		}
	}
}

// Reset replaces the database of the router with the given system ID with a new one that holds
// only the notifications and plugin tokens of the old, and returns it. It all happens under the
// registry's lock, so a plugin calling meanwhile waits instead of finding its token gone.
func (r *Registry) Reset(ctx context.Context, systemID string) (*sqlx.DB, error) {
	name, err := SanitizeName(systemID)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	kept := &carryOver{}
	if !r.fileMissing(name) {
		old, err := r.openLocked(ctx, name)
		if err == nil {
			var read *carryOver
			if read, err = readCarryOver(ctx, old); err == nil {
				kept = read
			}
		}
		if err != nil {
			// A damaged database must not stop the reset, which is what replaces it.
			log.Printf("The notifications and plugin tokens of database %s are lost: %v", name, err)
		}
	}

	var errs []error
	if conn, ok := r.conns[name]; ok {
		if err := conn.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close database %s: %w", name, err))
		}
		delete(r.conns, name)
	}
	for _, suffix := range []string{".db", ".db-wal", ".db-shm"} {
		if err := os.Remove(filepath.Join(r.dir, name+suffix)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("failed to delete %s: %w", name+suffix, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}

	conn, err := r.openLocked(ctx, name)
	if err != nil {
		return nil, err
	}
	if err := kept.write(ctx, conn); err != nil {
		log.Printf("The notifications and plugin tokens of database %s are lost: %v", name, err)
	}
	return conn, nil
}

// Close closes every database the registry has opened.
func (r *Registry) Close() error {
	r.stopOnce.Do(func() { close(r.stop) })

	r.mu.Lock()
	defer r.mu.Unlock()

	var errs []error
	for name, conn := range r.conns {
		if err := conn.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close database %s: %w", name, err))
		}
		delete(r.conns, name)
	}

	return errors.Join(errs...)
}

// deleteMissing deletes the rows of table whose column value is not in keep, limited to the rows
// matching where when it is not empty. With nothing to keep it deletes every row in scope. The
// table, column and where arguments are fixed strings from this package, never user input.
func deleteMissing(ctx context.Context, ext sqlx.ExtContext, table, column string, keep []string, where string, args ...interface{}) error {
	query := "DELETE FROM " + table + " WHERE 1 = 1"
	if where != "" {
		query += " AND " + where
	}
	if len(keep) > 0 {
		query += " AND " + column + " NOT IN (?" + strings.Repeat(", ?", len(keep)-1) + ")"
		for _, key := range keep {
			args = append(args, key)
		}
	}

	if _, err := ext.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to remove stale rows from %s: %w", table, err)
	}
	return nil
}

// InitialSyncDone reports whether the router's existing configuration has already been copied
// into this database. The flag lives in the SQLite user_version, so it never shows up as data.
func InitialSyncDone(ctx context.Context, conn *sqlx.DB) (bool, error) {
	var version int
	if err := conn.GetContext(ctx, &version, `PRAGMA user_version`); err != nil {
		return false, fmt.Errorf("failed to read the database version: %w", err)
	}
	return version > 0, nil
}

// MarkInitialSyncDone records that the router's existing configuration has been copied into this database.
func MarkInitialSyncDone(ctx context.Context, conn *sqlx.DB) error {
	if _, err := conn.ExecContext(ctx, `PRAGMA user_version = 1`); err != nil {
		return fmt.Errorf("failed to record the initial sync: %w", err)
	}
	return nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// SanitizeName turns a router system ID into a database file name: lower case,
// keeping only the characters a-z and 0-9.
func SanitizeName(systemID string) (string, error) {
	var name strings.Builder
	for _, char := range strings.ToLower(systemID) {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') {
			name.WriteRune(char)
		}
	}
	if name.Len() == 0 {
		return "", fmt.Errorf("system ID %q has no letters or digits to name the database after", systemID)
	}
	return name.String(), nil
}

// Open creates dir if it does not exist, opens <name>.db inside it and applies
// every pending migration.
func Open(ctx context.Context, dir, name string) (*sqlx.DB, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("failed to create database directory %s: %w", dir, err)
	}

	query := url.Values{}
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "journal_mode(WAL)")
	query.Add("_pragma", "foreign_keys(1)")
	dsn := "file:" + filepath.ToSlash(filepath.Join(dir, name+".db")) + "?" + query.Encode()

	conn, err := sqlx.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	conn.SetMaxOpenConns(1)

	if err := conn.PingContext(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}
	if err := Migrate(ctx, conn); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return conn, nil
}

// Migrate applies, in file name order, every embedded migration that has not
// been recorded in the schema_migrations table yet. Each migration runs in its
// own transaction.
func Migrate(ctx context.Context, conn *sqlx.DB) error {
	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return fmt.Errorf("failed to create schema_migrations: %w", err)
	}

	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)

	for _, name := range names {
		var applied int
		if err := conn.GetContext(ctx, &applied, `SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, name); err != nil {
			return fmt.Errorf("failed to check migration %s: %w", name, err)
		}
		if applied > 0 {
			continue
		}

		script, err := migrationFiles.ReadFile(name)
		if err != nil {
			return err
		}

		tx, err := conn.BeginTxx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(script)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s failed: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version) VALUES (?)`, name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("failed to record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("failed to commit migration %s: %w", name, err)
		}
	}

	return nil
}
