package db

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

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
	fresh, err := registry.Reset(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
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
	fresh, err := registry.Reset(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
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

			if _, err := registry.Reset(t.Context(), "ABCD-1234"); err == nil {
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
	if _, err := registry.Reset(ctx, "ABCD-1234"); err == nil {
		t.Fatal("the reset reported success")
	}
	wantSetting(t, registry)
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
	if _, err := registry.swapLocked(t.Context(), "abcd1234", "abcd1234.new"); err == nil {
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
	conn, err := registry.Reset(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
	add(t, conn, "panel", "", SeverityInfo, "Works again")
	files, _ := filepath.Glob(filepath.Join(registry.dir, "*.new*"))
	if len(files) != 0 {
		t.Errorf("left behind: %v", files)
	}
}
