package db

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
)

func openTestRegistry(t *testing.T) (*Registry, *sqlx.DB) {
	t.Helper()
	registry, err := NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	conn, err := registry.ForRouter(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
	return registry, conn
}

func add(t *testing.T, conn *sqlx.DB, source, key, severity, title string) *Notification {
	t.Helper()
	n, err := AddNotification(t.Context(), conn, &Notification{Source: source, Key: key, Severity: severity, Title: title})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func count(t *testing.T, conn *sqlx.DB) int {
	t.Helper()
	list, err := ListNotifications(t.Context(), conn)
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

func TestRepeatedKeyUpdatesTheOpenNotification(t *testing.T) {
	_, conn := openTestRegistry(t)
	first := add(t, conn, "monitor", "offline", SeverityWarning, "Offline")
	if err := MarkNotificationRead(t.Context(), conn, first.ID); err != nil {
		t.Fatal(err)
	}

	again := add(t, conn, "monitor", "offline", SeverityWarning, "Still offline")
	if again.ID != first.ID || again.Title != "Still offline" || again.ReadAt == nil {
		t.Errorf("a repeat must update the row and leave it read, got %+v", again)
	}
	if lower := add(t, conn, "monitor", "offline", SeverityInfo, "Offline"); lower.ReadAt == nil {
		t.Error("a lower severity must leave it read")
	}
	if worse := add(t, conn, "monitor", "offline", SeverityCritical, "Offline"); worse.ID != first.ID || worse.ReadAt != nil {
		t.Errorf("a higher severity must make the same row unread, got %+v", worse)
	}

	add(t, conn, "other", "offline", SeverityInfo, "Offline")
	if got := count(t, conn); got != 2 {
		t.Errorf("the key of another source must not clash: %d rows, want 2", got)
	}
}

func TestResolvedKeyStartsANewNotification(t *testing.T) {
	_, conn := openTestRegistry(t)
	first := add(t, conn, "monitor", "offline", SeverityWarning, "Offline")

	if resolved, err := ResolveNotification(t.Context(), conn, "other", "offline"); err != nil || resolved {
		t.Errorf("another source resolved it: %v, %v", resolved, err)
	}
	if resolved, err := ResolveNotification(t.Context(), conn, "monitor", "offline"); err != nil || !resolved {
		t.Errorf("not resolved: %v, %v", resolved, err)
	}
	if resolved, err := ResolveNotification(t.Context(), conn, "monitor", "offline"); err != nil || resolved {
		t.Errorf("resolved twice: %v, %v", resolved, err)
	}
	if next := add(t, conn, "monitor", "offline", SeverityWarning, "Offline"); next.ID <= first.ID {
		t.Errorf("the next outage got id %d, not above %d", next.ID, first.ID)
	}
}

func TestNotificationsWithoutKeyAreNeverMerged(t *testing.T) {
	_, conn := openTestRegistry(t)
	add(t, conn, "panel", "", SeverityInfo, "Updated")
	add(t, conn, "panel", "", SeverityInfo, "Updated")
	if got := count(t, conn); got != 2 {
		t.Errorf("%d rows, want 2", got)
	}
}

func TestOldestNotificationsAreRemoved(t *testing.T) {
	_, conn := openTestRegistry(t)
	for range MaxNotifications + 5 {
		add(t, conn, "panel", "", SeverityInfo, "Updated")
	}
	list, err := ListNotificationsAfter(t.Context(), conn, 0, MaxNotifications+5)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != MaxNotifications || list[0].ID != 6 {
		t.Errorf("%d rows from id %d, want %d from 6", len(list), list[0].ID, MaxNotifications)
	}
}

func TestMarkRead(t *testing.T) {
	_, conn := openTestRegistry(t)
	if err := MarkNotificationRead(t.Context(), conn, 99); !errors.Is(err, ErrNotificationNotFound) {
		t.Errorf("got %v, want ErrNotificationNotFound", err)
	}
	add(t, conn, "panel", "", SeverityInfo, "One")
	add(t, conn, "panel", "", SeverityInfo, "Two")
	if err := MarkAllNotificationsRead(t.Context(), conn); err != nil {
		t.Fatal(err)
	}
	list, _ := ListNotifications(t.Context(), conn)
	for _, n := range list {
		if n.ReadAt == nil {
			t.Errorf("%q is still unread", n.Title)
		}
	}
}

func TestResetKeepsNotificationsAndTokensOnly(t *testing.T) {
	registry, conn := openTestRegistry(t)
	add(t, conn, "monitor", "gone", SeverityInfo, "First")
	open := add(t, conn, "monitor", "offline", SeverityCritical, "Offline")
	if err := MarkNotificationRead(t.Context(), conn, open.ID); err != nil {
		t.Fatal(err)
	}
	if err := SavePluginToken(t.Context(), conn, &PluginToken{PluginID: "monitor", TokenHash: "hash", Permissions: "p", Addresses: "192.168.50.15"}); err != nil {
		t.Fatal(err)
	}
	if err := UpsertSetting(t.Context(), conn, "setting", "value"); err != nil {
		t.Fatal(err)
	}

	fresh := reset(t, registry)
	if fresh == conn {
		t.Error("the registry still serves the old database")
	}
	list, err := ListNotifications(t.Context(), fresh)
	if err != nil || len(list) != 2 || list[0].ID != open.ID || list[0].ReadAt == nil {
		t.Errorf("notifications after the reset: %+v, %v", list, err)
	}
	if token, err := PluginTokenByHash(t.Context(), fresh, "hash"); err != nil || token.PluginID != "monitor" || token.Addresses != "192.168.50.15" {
		t.Errorf("token after the reset: %+v, %v", token, err)
	}
	if _, err := GetSetting(t.Context(), fresh, "setting"); !errors.Is(err, ErrSettingNotFound) {
		t.Errorf("the setting outlived the reset: %v", err)
	}
	if again := add(t, fresh, "monitor", "offline", SeverityCritical, "Offline"); again.ID != open.ID {
		t.Error("the open notification was not recognized after the reset")
	}
	if next := add(t, fresh, "monitor", "", SeverityInfo, "Next"); next.ID <= open.ID {
		t.Errorf("id %d was reused after the reset", next.ID)
	}
}

func TestForRouterRefFindsTheRouterAndCreatesNothing(t *testing.T) {
	registry, conn := openTestRegistry(t)
	if _, err := registry.ForRouter(t.Context(), "OTHER-9"); err != nil {
		t.Fatal(err)
	}
	ref, err := RouterRef("ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := registry.ForRouterRef(t.Context(), ref); err != nil || got != conn {
		t.Errorf("known router: %v", err)
	}

	// After a restart nothing is open yet, and only the files tell which routers there are.
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.ForRouterRef(t.Context(), ref); err != nil {
		t.Errorf("known router after a restart: %v", err)
	}

	// Nor after a panel that was stopped in the middle of a reset.
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}
	if err := registry.moveFiles("abcd1234", "abcd1234.old"); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.ForRouterRef(t.Context(), ref); err != nil {
		t.Errorf("known router after an interrupted reset: %v", err)
	}

	for _, unknown := range []string{"", "abcd1234", "ABCD-1234", "../..", "0000000000000000"} {
		if _, err := registry.ForRouterRef(t.Context(), unknown); !errors.Is(err, ErrUnknownRouter) {
			t.Errorf("%q: got %v, want ErrUnknownRouter", unknown, err)
		}
	}
	if files, _ := filepath.Glob(filepath.Join(registry.dir, "*.db")); len(files) != 2 {
		t.Errorf("databases: %v, want the 2 there were", files)
	}
}
