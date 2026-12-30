package pluginapi

import (
	"context"
	"errors"
	"testing"

	"nasnet-panel/internal/db"

	"github.com/jmoiron/sqlx"
)

func TestReplaceRecoversTheTokenTheContainerStillHas(t *testing.T) {
	registry, err := db.NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	conn, err := registry.ForRouter(t.Context(), "abcd")
	if err != nil {
		t.Fatal(err)
	}
	open := func(ctx context.Context) (*sqlx.DB, error) { return registry.ForRouter(ctx, "abcd") }
	valid := func(token string) string {
		t.Helper()
		stored, err := db.PluginTokenByHash(t.Context(), conn, hashToken(token))
		if errors.Is(err, db.ErrPluginTokenNotFound) {
			return ""
		}
		if err != nil {
			t.Fatal(err)
		}
		return stored.Permissions
	}
	replace := func(token string, permissions []string, delivery error) error {
		return Replace(t.Context(), open, token, "monitor", "Monitor", permissions, func() error { return delivery })
	}
	failed := errors.New("router unreachable")
	both := []string{PermissionNotificationsRead, PermissionNotificationsWrite}

	if err := replace("first", both, failed); !errors.Is(err, failed) || valid("first") != "" {
		t.Errorf("a first token that was not delivered must not stay valid: %v", err)
	}
	if err := replace("old", both, nil); err != nil || valid("old") == "" {
		t.Fatalf("delivered token: %v", err)
	}
	if err := replace("new", both[1:], failed); !errors.Is(err, failed) {
		t.Errorf("got %v, want the delivery error", err)
	}
	if valid("new") != "" || valid("old") != PermissionNotificationsWrite {
		t.Errorf("want only the old token, with only the new permissions: old %q, new %q", valid("old"), valid("new"))
	}
	if err := replace("new", both, nil); err != nil || valid("new") == "" || valid("old") != "" {
		t.Errorf("after a delivery only the new token is valid: %v", err)
	}
}

func TestReplaceRecoversAfterAReset(t *testing.T) {
	registry, err := db.NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	open := func(ctx context.Context) (*sqlx.DB, error) { return registry.ForRouter(ctx, "abcd") }
	valid := func(token string) bool {
		t.Helper()
		conn, err := open(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.PluginTokenByHash(t.Context(), conn, hashToken(token))
		return err == nil
	}
	permissions := []string{PermissionNotificationsWrite}
	failed := errors.New("router unreachable")
	// The wizard replaces the database while the container is being edited.
	resetThenFail := func() error {
		if _, err := registry.Reset(t.Context(), "abcd"); err != nil {
			t.Fatal(err)
		}
		return failed
	}

	if err := Replace(t.Context(), open, "first", "monitor", "Monitor", permissions, resetThenFail); !errors.Is(err, failed) || valid("first") {
		t.Errorf("a first token that was not delivered must not stay valid: %v", err)
	}
	if err := Replace(t.Context(), open, "old", "monitor", "Monitor", permissions, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := Replace(t.Context(), open, "new", "monitor", "Monitor", permissions, resetThenFail); !errors.Is(err, failed) {
		t.Errorf("got %v, want the delivery error", err)
	}
	if !valid("old") || valid("new") {
		t.Errorf("want only the old token valid: old %v, new %v", valid("old"), valid("new"))
	}
}

func TestRevokedTokenCanBeRestored(t *testing.T) {
	registry, err := db.NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	open := func(ctx context.Context) (*sqlx.DB, error) { return registry.ForRouter(ctx, "abcd") }
	if token, err := Revoke(t.Context(), open, "monitor"); token != nil || err != nil {
		t.Fatalf("no token to revoke: got %v, %v", token, err)
	}
	conn, err := open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(t.Context(), conn, "token", "monitor", "Monitor", []string{PermissionNotificationsWrite}); err != nil {
		t.Fatal(err)
	}
	revoked, err := Revoke(t.Context(), open, "monitor")
	if err != nil || revoked == nil {
		t.Fatalf("got %v, %v", revoked, err)
	}
	if _, err := db.PluginTokenByHash(t.Context(), conn, hashToken("token")); !errors.Is(err, db.ErrPluginTokenNotFound) {
		t.Errorf("the revoked token is still valid: %v", err)
	}
	if err := Restore(t.Context(), open, revoked); err != nil {
		t.Fatal(err)
	}
	stored, err := db.PluginTokenByHash(t.Context(), conn, hashToken("token"))
	if err != nil || stored.Permissions != PermissionNotificationsWrite {
		t.Errorf("after the restore: %v, %v", stored, err)
	}
}
