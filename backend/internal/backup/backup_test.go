package backup

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"nasnet-panel/pkg/routeros"
)

// fakeRouter holds file names relative to the backups directory, newest first.
type fakeRouter struct {
	files   []string
	saveErr error
}

func (r *fakeRouter) EnsureNasnetPanelDir() error { return nil }
func (r *fakeRouter) EnsureDir(string) error      { return nil }

func (r *fakeRouter) BackupSystem(name string) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	r.files = append([]string{relative(name) + ".backup"}, r.files...)
	return nil
}

func (r *fakeRouter) ListBackupFiles() ([]routeros.FileInfo, error) {
	var files []routeros.FileInfo
	for _, name := range r.files {
		if strings.HasSuffix(name, ".backup") {
			files = append(files, routeros.FileInfo{Name: routeros.NasnetBackupsDir + "/" + name})
		}
	}
	return files, nil
}

func (r *fakeRouter) FileExists(name string) (bool, error) {
	return slices.Contains(r.files, relative(name)), nil
}

func (r *fakeRouter) DeleteFile(name string) error {
	i := slices.Index(r.files, relative(name))
	if i < 0 {
		return errors.New("no such file")
	}
	r.files = slices.Delete(r.files, i, i+1)
	return nil
}

func relative(path string) string {
	return strings.TrimPrefix(path, routeros.NasnetBackupsDir+"/")
}

func TestPruneRemovesOnlyOldAutomaticBackups(t *testing.T) {
	router := &fakeRouter{files: []string{
		"auto_2026-12-05_10-00-00.backup",
		"2026-12-04_10-00-00.backup",
		"auto_2026-12-03_10-00-00.backup",
		"auto_2026-12-03_10-00-00.rsc",
		"auto_2026-12-02_10-00-00.backup",
		"auto_2026-12-02_10-00-00.rsc",
		"auto_2026-12-01_10-00-00.backup",
		"auto_mine.backup",
		"uploaded_2026-11-01_10-00-00.backup",
		"2026-10-01_10-00-00.backup",
		"2026-10-01_10-00-00.rsc",
	}}
	Prune(router, "prune", "auto_2026-12-05_10-00-00", 2)
	want := []string{
		"auto_2026-12-05_10-00-00.backup",
		"2026-12-04_10-00-00.backup",
		"auto_2026-12-03_10-00-00.backup",
		"auto_2026-12-03_10-00-00.rsc",
		"auto_mine.backup",
		"uploaded_2026-11-01_10-00-00.backup",
		"2026-10-01_10-00-00.backup",
		"2026-10-01_10-00-00.rsc",
	}
	if !slices.Equal(router.files, want) {
		t.Errorf("left %v, want %v", router.files, want)
	}
}

// A router without a battery can date a new file before the old ones.
func TestPruneKeepsTheNewestEvenWhenItLooksOld(t *testing.T) {
	router := &fakeRouter{files: []string{"auto_2026-12-02_10-00-00.backup", "auto_1970-01-01_00-00-10.backup"}}
	Prune(router, "clock", "auto_1970-01-01_00-00-10", 1)
	if want := []string{"auto_1970-01-01_00-00-10.backup"}; !slices.Equal(router.files, want) {
		t.Errorf("left %v, want %v", router.files, want)
	}
}

func TestSaveAutomaticKeepsTheLimit(t *testing.T) {
	router := &fakeRouter{files: []string{"auto_2025-12-02_10-00-00.backup", "auto_2025-12-01_10-00-00.backup"}}
	if err := SaveAutomatic(router, "save", 2); err != nil {
		t.Fatal(err)
	}
	if len(router.files) != 2 || router.files[1] != "auto_2025-12-02_10-00-00.backup" {
		t.Errorf("left %v", router.files)
	}
	if running := Begin("save", OperationRestore); running != "" {
		t.Errorf("%s still holds the router", running)
	}
	End("save")
}

func TestFailedSaveRemovesNothing(t *testing.T) {
	router := &fakeRouter{files: []string{"auto_2025-12-02_10-00-00.backup", "auto_2025-12-01_10-00-00.backup"}, saveErr: errors.New("disk full")}
	if err := SaveAutomatic(router, "full", 1); !errors.Is(err, router.saveErr) {
		t.Errorf("got %v", err)
	}
	if len(router.files) != 2 {
		t.Errorf("left %v", router.files)
	}
}

func TestOperationsExcludeEachOther(t *testing.T) {
	if running := Begin("busy", OperationRestore); running != "" {
		t.Fatalf("%s is running", running)
	}
	defer End("busy")

	router := &fakeRouter{files: []string{"auto_2025-12-02_10-00-00.backup", "auto_2025-12-01_10-00-00.backup"}}
	var conflict *ConflictError
	if err := SaveAutomatic(router, "busy", 1); !errors.As(err, &conflict) || conflict.Running != OperationRestore {
		t.Errorf("got %v", err)
	}
	Prune(router, "busy", "", 1)
	if len(router.files) != 2 {
		t.Errorf("left %v", router.files)
	}
	if running := Begin("other", OperationDelete); running != "" {
		t.Errorf("another router is blocked by %s", running)
	}
	End("other")
}

func TestAutomaticNameIsRecognised(t *testing.T) {
	name := AutomaticName(time.Date(2026, 12, 5, 9, 4, 3, 0, time.UTC))
	if name != "auto_2026-12-05_09-04-03" || !isAutomatic(name) {
		t.Errorf("got %q", name)
	}
}

func TestParseKeep(t *testing.T) {
	for value, want := range map[string]int{"3": 3, "1": 1, "100": 100, "0": 5, "-1": 5, "101": 5, "many": 5, "": 5} {
		if got := parseKeep(value); got != want {
			t.Errorf("parseKeep(%q) = %d, want %d", value, got, want)
		}
	}
}

// Another operation can remove the backup a prune was for before the prune runs.
func TestPruneKeepsTheLimitWhenTheNewestIsGone(t *testing.T) {
	for keep, want := range map[int]int{1: 1, 2: 2, 3: 2} {
		router := &fakeRouter{files: []string{"auto_2026-12-03_10-00-00.backup", "auto_2026-12-02_10-00-00.backup"}}
		Prune(router, "gone", "auto_2026-12-01_10-00-00", keep)
		if len(router.files) != want || router.files[0] != "auto_2026-12-03_10-00-00.backup" {
			t.Errorf("keep %d left %v", keep, router.files)
		}
	}
}

func TestHoldIsReleasedOnce(t *testing.T) {
	release, err := Hold("script")
	if err != nil {
		t.Fatal(err)
	}
	var conflict *ConflictError
	if _, err := Hold("script"); !errors.As(err, &conflict) {
		t.Errorf("got %v", err)
	}
	release()
	if running := Begin("script", OperationRestore); running != "" {
		t.Fatalf("%s still holds the router", running)
	}
	defer End("script")
	release()
	if running := Begin("script", OperationDelete); running != OperationRestore {
		t.Errorf("a second release freed the router, %q is running", running)
	}
}

func TestWaitHold(t *testing.T) {
	Begin("wait", OperationBackup)
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	var conflict *ConflictError
	if _, err := WaitHold(ended, "wait"); !errors.As(err, &conflict) {
		t.Errorf("got %v", err)
	}

	time.AfterFunc(20*time.Millisecond, func() { End("wait") })
	release, err := WaitHold(t.Context(), "wait")
	if err != nil {
		t.Fatal(err)
	}
	release()
}
