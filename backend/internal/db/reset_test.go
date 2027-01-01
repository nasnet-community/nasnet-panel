package db

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jmoiron/sqlx"
)

func reset(t *testing.T, registry *Registry) *sqlx.DB {
	t.Helper()
	if err := registry.Reset(t.Context(), "ABCD-1234", nil); err != nil {
		t.Fatal(err)
	}
	conn, err := registry.ForRouter(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestResetLosesNoConfirmedWrite(t *testing.T) {
	registry, conn := openTestRegistry(t)
	add(t, conn, "panel", "", SeverityInfo, "First")

	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		confirmed []int64
		once      sync.Once
	)
	writing := make(chan struct{})
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// The old handle, as a request that began before the reset has it.
			for range 40 {
				n, err := AddNotification(t.Context(), conn, &Notification{Source: "monitor", Severity: SeverityInfo, Title: "x"})
				if err != nil {
					return // closed by the reset, so the plugin was told
				}
				mu.Lock()
				confirmed = append(confirmed, n.ID)
				mu.Unlock()
				once.Do(func() { close(writing) })
			}
		}()
	}
	<-writing
	fresh := reset(t, registry)
	wg.Wait()

	list, err := ListNotifications(t.Context(), fresh)
	if err != nil {
		t.Fatal(err)
	}
	kept := map[int64]bool{}
	for i := range list {
		kept[list[i].ID] = true
	}
	for _, id := range confirmed {
		if !kept[id] {
			t.Errorf("notification %d was confirmed and then lost", id)
		}
	}
}

func TestResetReleasesTheOldFilesBeforeTheSwap(t *testing.T) {
	registry, conn := openTestRegistry(t)
	add(t, conn, "panel", "", SeverityInfo, "Before")
	fresh := reset(t, registry)
	add(t, fresh, "panel", "", SeverityInfo, "After")
	if _, err := os.Stat(filepath.Join(registry.dir, "abcd1234.db-wal")); err != nil {
		t.Errorf("the new database lost its log: %v", err)
	}

	// What is on disk, not just in the open connection.
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := registry.ForRouter(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
	if got := count(t, reopened); got != 2 {
		t.Errorf("%d notifications after reopening, want 2", got)
	}
}

func TestFailedResetLeavesTheDatabaseAlone(t *testing.T) {
	for name, breakIt := range map[string]func(t *testing.T, registry *Registry){
		"reading what to keep fails": func(t *testing.T, registry *Registry) {
			t.Helper()
			if _, err := registry.conns["abcd1234"].ExecContext(t.Context(), `DROP TABLE plugin_tokens`); err != nil {
				t.Fatal(err)
			}
		},
		"building the new one fails": func(t *testing.T, registry *Registry) {
			t.Helper()
			// A folder that isn't empty can be neither removed nor opened as a database.
			if err := os.MkdirAll(filepath.Join(registry.dir, "abcd1234.new.db", "x"), 0o750); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			registry, conn := openTestRegistry(t)
			add(t, conn, "monitor", "offline", SeverityCritical, "Offline")
			if err := UpsertSetting(t.Context(), conn, "setting", "value"); err != nil {
				t.Fatal(err)
			}
			breakIt(t, registry)

			if err := registry.Reset(t.Context(), "ABCD-1234", nil); err == nil {
				t.Fatal("the reset reported success")
			}
			after, err := registry.ForRouter(t.Context(), "ABCD-1234")
			if err != nil {
				t.Fatal(err)
			}
			if got := count(t, after); got != 1 {
				t.Errorf("%d notifications left, want 1", got)
			}
			if _, err := GetSetting(t.Context(), after, "setting"); err != nil {
				t.Errorf("the setting is gone: %v", err)
			}
		})
	}
}

func TestCanceledResetLeavesTheDatabaseAlone(t *testing.T) {
	registry, conn := openTestRegistry(t)
	if err := UpsertSetting(t.Context(), conn, "setting", "value"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := registry.Reset(ctx, "ABCD-1234", nil); err == nil {
		t.Fatal("the reset reported success")
	}
	wantSetting(t, registry)
}

func TestResetIsFilledBeforeItReplaces(t *testing.T) {
	registry, conn := openTestRegistry(t)
	if err := UpsertSetting(t.Context(), conn, "setting", "old"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stored := func() string {
		t.Helper()
		conn, err := registry.ForRouter(t.Context(), "ABCD-1234")
		if err != nil {
			t.Fatal(err)
		}
		value, err := GetSetting(t.Context(), conn, "setting")
		if err != nil {
			t.Fatal(err)
		}
		return value.Value
	}
	fill := func(after error) func(context.Context, *sqlx.DB) error {
		return func(ctx context.Context, conn *sqlx.DB) error {
			if got := stored(); got != "old" {
				t.Errorf("while filling, the database in use has %q, want old", got)
			}
			return errors.Join(UpsertSetting(ctx, conn, "setting", "new"), after)
		}
	}

	failed := errors.New("disk full")
	if err := registry.Reset(ctx, "ABCD-1234", fill(failed)); !errors.Is(err, failed) || stored() != "old" {
		t.Errorf("after a failed fill: %v, setting %q, want old", err, stored())
	}
	// The wizard's time runs out right after its configuration was saved.
	expire := func(ctx context.Context, conn *sqlx.DB) error {
		defer cancel()
		return fill(nil)(ctx, conn)
	}
	if err := registry.Reset(ctx, "ABCD-1234", expire); err == nil || stored() != "old" {
		t.Errorf("after the time ran out: %v, setting %q, want old", err, stored())
	}
	if err := registry.Reset(t.Context(), "ABCD-1234", fill(nil)); err != nil || stored() != "new" {
		t.Errorf("after a reset: %v, setting %q, want new", err, stored())
	}
}

// expiringContext ends as soon as the reset has checked it for the last time, before the swap.
type expiringContext struct {
	context.Context
	expire      context.CancelFunc
	replacement string
	filled      atomic.Bool // read by the goroutines of database/sql too
}

func (c *expiringContext) Err() error {
	err := c.Context.Err()
	// Without its log the filled replacement is closed, which leaves only the swap.
	if _, statErr := os.Stat(c.replacement + "-wal"); c.filled.Load() && errors.Is(statErr, os.ErrNotExist) {
		c.expire()
	}
	return err
}

func TestSwapCompletesWhenTheTimeRunsOut(t *testing.T) {
	registry, conn := openTestRegistry(t)
	add(t, conn, "monitor", "offline", SeverityCritical, "Offline")
	if err := UpsertSetting(t.Context(), conn, "setting", "old"); err != nil {
		t.Fatal(err)
	}
	inner, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := &expiringContext{Context: inner, expire: cancel, replacement: filepath.Join(registry.dir, "abcd1234.new.db")}

	err := registry.Reset(ctx, "ABCD-1234", func(fillCtx context.Context, conn *sqlx.DB) error {
		ctx.filled.Store(true)
		return UpsertSetting(fillCtx, conn, "setting", "new")
	})
	if err != nil {
		t.Fatalf("the swap was not completed: %v", err)
	}
	if inner.Err() == nil {
		t.Fatal("the time did not run out")
	}
	fresh, err := registry.ForRouter(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
	if setting, err := GetSetting(t.Context(), fresh, "setting"); err != nil || setting.Value != "new" {
		t.Errorf("setting after the reset: %+v, %v, want new", setting, err)
	}
	if got := count(t, fresh); got != 1 {
		t.Errorf("%d notifications after the reset, want 1", got)
	}
}

func TestReplacementThatDoesNotOpenIsUndone(t *testing.T) {
	registry, conn := openTestRegistry(t)
	if err := UpsertSetting(t.Context(), conn, "setting", "value"); err != nil {
		t.Fatal(err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(registry.dir, "abcd1234.new.db")
	if err := os.WriteFile(broken, []byte(strings.Repeat("not a database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := registry.swapLocked(t.Context(), "abcd1234", "abcd1234.new"); err == nil {
		t.Fatal("the swap reported success")
	}
	wantSetting(t, registry)
}

func TestInterruptedSwapIsRecovered(t *testing.T) {
	registry, conn := openTestRegistry(t)
	if err := UpsertSetting(t.Context(), conn, "setting", "value"); err != nil {
		t.Fatal(err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}
	if err := registry.moveFiles("abcd1234", "abcd1234.old"); err != nil {
		t.Fatal(err)
	}
	wantSetting(t, registry)
}

func wantSetting(t *testing.T, registry *Registry) {
	t.Helper()
	conn, err := registry.ForRouter(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := GetSetting(t.Context(), conn, "setting"); err != nil {
		t.Errorf("the setting is gone: %v", err)
	}
	if files, _ := filepath.Glob(filepath.Join(registry.dir, "*.old*")); len(files) != 0 {
		t.Errorf("left behind: %v", files)
	}
}

func TestResetReplacesADamagedDatabase(t *testing.T) {
	registry, err := NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	path := filepath.Join(registry.dir, "abcd1234.db")
	if err := os.WriteFile(path, []byte("this is not a database, but long enough to have a header to check, which fails. Padding padding padding."), 0o600); err != nil {
		t.Fatal(err)
	}
	conn := reset(t, registry)
	add(t, conn, "panel", "", SeverityInfo, "Works again")
	files, _ := filepath.Glob(filepath.Join(registry.dir, "*.new*"))
	if len(files) != 0 {
		t.Errorf("left behind: %v", files)
	}
}

func TestResetKeepsTheNumberOfAutomaticBackups(t *testing.T) {
	registry, conn := openTestRegistry(t)
	for _, key := range []string{SettingKeyAutoBackupKeep, "other"} {
		if err := UpsertSetting(t.Context(), conn, key, "20"); err != nil {
			t.Fatal(err)
		}
	}
	fresh := reset(t, registry)
	setting, err := GetSetting(t.Context(), fresh, SettingKeyAutoBackupKeep)
	if err != nil {
		t.Fatal(err)
	}
	if setting.Value != "20" {
		t.Errorf("kept %q, want 20", setting.Value)
	}
	if _, err := GetSetting(t.Context(), fresh, "other"); !errors.Is(err, ErrSettingNotFound) {
		t.Errorf("another setting outlived the reset: %v", err)
	}
}
