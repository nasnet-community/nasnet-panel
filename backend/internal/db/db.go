// Package db opens the panel's SQLite database and applies its schema migrations.
package db

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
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

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const (
	expiryCleanupTimeout = 10 * time.Second
	reopenTimeout        = 30 * time.Second
)

// ErrUnknownRouter is returned when a router has no database.
var ErrUnknownRouter = errors.New("the router has no database")

// Registry opens one SQLite database per router, each in its own file named
// after the router's system ID, and keeps the opened connections. Only
// one reset runs at a time: it holds resetMu, which is taken before mu.
type Registry struct {
	dir      string
	resetMu  sync.Mutex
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

// ForRouterRef returns the database of the router RouterRef made ref for. The ref comes from
// outside, in a plugin's token, so an unknown one fails with ErrUnknownRouter and creates nothing.
// A file that is no router's database, such as one a reset is building, is skipped. An original
// that an interrupted reset has set aside counts as the router's, as opening it puts it back.
func (r *Registry) ForRouterRef(ctx context.Context, ref string) (*sqlx.DB, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	files, err := filepath.Glob(filepath.Join(r.dir, "*.db"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		name := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(file), ".db"), originalSuffix)
		if clean, err := SanitizeName(name); err != nil || clean != name {
			continue
		}
		if hashRouterName(name) == ref {
			return r.openLocked(ctx, name)
		}
	}
	return nil, ErrUnknownRouter
}

// RouterRef returns a short hash that stands for the router with the given system ID where the ID
// itself should not be seen.
func RouterRef(systemID string) (string, error) {
	name, err := SanitizeName(systemID)
	if err != nil {
		return "", err
	}
	return hashRouterName(name), nil
}

// The prefix keeps the hash apart from the one in the router's api.joinnasnet.com user ID, so the
// two can't be linked.
func hashRouterName(name string) string {
	sum := sha256.Sum256([]byte("nasnet-panel/plugin-token/" + name))
	return hex.EncodeToString(sum[:8])
}

func (r *Registry) openLocked(ctx context.Context, name string) (*sqlx.DB, error) {
	if conn, ok := r.conns[name]; ok {
		if !r.fileMissing(name) {
			return conn, nil
		}
		r.discard(name, conn)
	}

	if err := r.recoverLocked(name); err != nil {
		return nil, err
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

// Reset replaces the database of the router with the given system ID with a new one, which holds
// what fill puts in it and the notifications and plugin tokens of the old. The new one is complete
// before it takes the old one's place, so a reset that fails leaves the old database as it was.
// Only a damaged database is replaced without keeping anything. A nil fill puts nothing in. As
// fill can take long, it runs while the databases stay in use.
func (r *Registry) Reset(ctx context.Context, systemID string, fill func(ctx context.Context, conn *sqlx.DB) error) error {
	name, err := SanitizeName(systemID)
	if err != nil {
		return err
	}

	r.resetMu.Lock()
	defer r.resetMu.Unlock()

	replacement := name + replacementSuffix
	if err := r.removeFiles(replacement); err != nil {
		return err
	}
	conn, err := Open(ctx, r.dir, replacement)
	if err == nil {
		if fill != nil {
			err = fill(ctx, conn)
		}
		if err == nil {
			err = r.replace(ctx, name, conn)
		}
		_ = conn.Close()
	}
	if err != nil {
		return errors.Join(fmt.Errorf("failed to reset database %s: %w", name, err), r.removeFiles(replacement))
	}
	return nil
}

// replace completes the replacement, which conn is open on, with what outlives a reset, closes it
// and puts it in the place of the database.
//
// The order matters. Closing conn moves its write-ahead log into the file, which is then all there
// is to swap in. The held connection to the old database is released before the swap and not on
// return: closing the last connection deletes the log next to the database, which after the swap
// is the log of the new one.
func (r *Registry) replace(ctx context.Context, name string, conn *sqlx.DB) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.recoverLocked(name); err != nil {
		return err
	}

	kept := &carryOver{}
	var held *sqlx.Conn
	release := func() {
		if held != nil {
			_ = held.Close()
		}
	}
	defer release()
	if !r.fileMissing(name) {
		var err error
		held, err = r.holdLocked(ctx, name, kept)
		if isDamaged(err) {
			log.Printf("Database %s is damaged, its notifications and plugin tokens are lost: %v", name, err)
			kept = &carryOver{}
		} else if err != nil {
			return fmt.Errorf("failed to read what it has to keep: %w", err)
		}
	}

	if err := errors.Join(kept.write(ctx, conn), conn.Close(), ctx.Err()); err != nil {
		return err
	}

	if old, ok := r.conns[name]; ok {
		delete(r.conns, name)
		if err := old.Close(); err != nil {
			log.Printf("Failed to close the old database %s: %v", name, err)
		}
	}
	release()
	return r.swapLocked(ctx, name, name+replacementSuffix)
}

// A sanitized name has no dot, so these are never the database of another router.
const (
	replacementSuffix = ".new"
	originalSuffix    = ".old"
)

// holdLocked reads what outlives a reset into kept, on the only connection the database has, and
// returns that connection still open. A write from elsewhere is thus either in kept or waiting for
// the connection, and then fails when the database is closed: none is confirmed and then lost.
// The caller must close the connection, which can be there even with an error.
func (r *Registry) holdLocked(ctx context.Context, name string, kept *carryOver) (*sqlx.Conn, error) {
	old, err := r.openLocked(ctx, name)
	if err != nil {
		return nil, err
	}
	held, err := old.Connx(ctx)
	if err != nil {
		return nil, err
	}
	return held, kept.read(ctx, held)
}

// swapLocked puts the replacement in the place of the database, which must be closed. The original
// is only deleted once the replacement has opened, and is put back when it doesn't. The swap is
// completed or undone even if ctx ends meanwhile.
func (r *Registry) swapLocked(ctx context.Context, name, replacement string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), reopenTimeout)
	defer cancel()

	original := name + originalSuffix
	if err := r.removeFiles(original); err != nil {
		return err
	}
	if err := r.moveFiles(name, original); err != nil {
		return errors.Join(err, r.moveFiles(original, name))
	}

	err := r.moveFiles(replacement, name)
	if err == nil {
		if _, err = r.openLocked(ctx, name); err == nil {
			if err := r.removeFiles(original); err != nil {
				log.Printf("Failed to clean up after replacing database %s: %v", name, err)
			}
			return nil
		}
	}
	return errors.Join(fmt.Errorf("failed to put the new one in place: %w", err),
		r.removeFiles(name), r.moveFiles(original, name))
}

// recoverLocked puts back the original of a swap that the panel was stopped in the middle of.
func (r *Registry) recoverLocked(name string) error {
	if !r.fileMissing(name) || r.fileMissing(name+originalSuffix) {
		return nil
	}
	log.Printf("Putting back database %s, whose replacement was interrupted", name)
	return r.moveFiles(name+originalSuffix, name)
}

// moveFiles renames a closed database. Its log goes first, as the database file is what tells
// whether there is a database to recover.
func (r *Registry) moveFiles(from, to string) error {
	for _, suffix := range []string{".db-wal", ".db-shm", ".db"} {
		err := os.Rename(filepath.Join(r.dir, from+suffix), filepath.Join(r.dir, to+suffix))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("failed to rename %s: %w", from+suffix, err)
		}
	}
	return nil
}

func (r *Registry) removeFiles(name string) error {
	var errs []error
	for _, suffix := range []string{".db", ".db-wal", ".db-shm"} {
		if err := os.Remove(filepath.Join(r.dir, name+suffix)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("failed to delete %s: %w", name+suffix, err))
		}
	}
	return errors.Join(errs...)
}

// isDamaged reports whether err says the database file itself is broken, as opposed to a problem
// that can pass, such as a full disk, a lock or a timeout. Only the low byte of the code counts,
// the rest of an extended code is detail.
func isDamaged(err error) bool {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	code := sqliteErr.Code() & 0xff
	return code == sqlite3.SQLITE_CORRUPT || code == sqlite3.SQLITE_NOTADB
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
// every pending migration. The "sqlite" driver is the pure Go one that
// modernc.org/sqlite registers, which needs no cgo.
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
