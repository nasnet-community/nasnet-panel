package pluginapi

import (
	"context"
	"errors"
	"strings"
	"testing"

	"nasnet-panel/internal/db"

	"github.com/jmoiron/sqlx"
)

func grantOf(permissions ...string) *Grant {
	return &Grant{PluginID: "monitor", PluginName: "Monitor", Permissions: permissions, Addresses: []string{"192.168.50.15"}}
}

func container(deliver func() error, held string) Container {
	return Container{Deliver: deliver, Token: func(context.Context) (string, error) { return held, nil }}
}

func TestReplaceKeepsTheTokenTheContainerHas(t *testing.T) {
	registry, err := db.NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	open := func(ctx context.Context) (*sqlx.DB, error) { return registry.ForRouter(ctx, "abcd") }
	replace := func(token string, c Container) error {
		return Replace(t.Context(), open, token, grantOf(PermissionNotificationsWrite), c)
	}
	valid := func(token string) bool {
		t.Helper()
		conn, err := open(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.PluginTokenByHash(t.Context(), conn, hashToken(token))
		return err == nil
	}
	lost, unreachable := errors.New("answer lost"), errors.New("router unreachable")

	// The router took the token, but its answer never arrived.
	if err := replace("old", container(func() error { return lost }, "old")); err != nil || !valid("old") {
		t.Errorf("the token in the container must be the valid one: %v", err)
	}
	// Nobody can tell which one the container has.
	err = replace("new", Container{
		Deliver: func() error { return lost },
		Token:   func(context.Context) (string, error) { return "", unreachable },
	})
	if !errors.Is(err, lost) || !errors.Is(err, unreachable) || !valid("old") || valid("new") {
		t.Errorf("got %v, want both errors and the old token valid", err)
	}
}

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
		return Replace(t.Context(), open, token, grantOf(permissions...), container(func() error { return delivery }, ""))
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
		if err := registry.Reset(t.Context(), "abcd", nil); err != nil {
			t.Fatal(err)
		}
		return failed
	}

	if err := Replace(t.Context(), open, "first", grantOf(permissions...), container(resetThenFail, "")); !errors.Is(err, failed) || valid("first") {
		t.Errorf("a first token that was not delivered must not stay valid: %v", err)
	}
	if err := Replace(t.Context(), open, "old", grantOf(permissions...), container(func() error { return nil }, "")); err != nil {
		t.Fatal(err)
	}
	if err := Replace(t.Context(), open, "new", grantOf(permissions...), container(resetThenFail, "")); !errors.Is(err, failed) {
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
	if err := Save(t.Context(), conn, "token", grantOf(PermissionNotificationsWrite)); err != nil {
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

func TestTokenThatCannotBeRevokedIsReported(t *testing.T) {
	registry, err := db.NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	open := func(ctx context.Context) (*sqlx.DB, error) { return registry.ForRouter(ctx, "abcd") }
	conn, err := open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(t.Context(), conn, "token", grantOf()); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(t.Context(),
		`CREATE TRIGGER keep BEFORE DELETE ON plugin_tokens BEGIN SELECT RAISE(ABORT, 'no'); END`); err != nil {
		t.Fatal(err)
	}
	if token, err := Revoke(t.Context(), open, "monitor"); err == nil || token == nil {
		t.Errorf("got %v, %v, want the token that is still valid and an error", token, err)
	}
}

func TestRecoveredTokenWorksFromTheNewAddress(t *testing.T) {
	registry, err := db.NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	open := func(ctx context.Context) (*sqlx.DB, error) { return registry.ForRouter(ctx, "abcd") }
	if err := Replace(t.Context(), open, "old", grantOf(), container(func() error { return nil }, "")); err != nil {
		t.Fatal(err)
	}
	// The update has moved the plugin by the time it delivers the token.
	moved := grantOf()
	moved.Addresses = []string{"192.168.50.20"}
	if err := Replace(t.Context(), open, "new", moved, container(func() error { return errors.New("failed") }, "old")); err == nil {
		t.Fatal("the failed delivery was not reported")
	}
	conn, err := open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if stored, err := db.PluginTokenByHash(t.Context(), conn, hashToken("old")); err != nil || stored.Addresses != "192.168.50.20" {
		t.Errorf("got %+v, %v, want the old token at the new address", stored, err)
	}
}

func TestOwnAddresses(t *testing.T) {
	for veth, want := range map[string]string{
		"192.168.50.15/24":                   "192.168.50.15",
		"192.168.50.13/24,192.168.50.14/24":  "192.168.50.13,192.168.50.14",
		"192.168.50.16/24, 192.168.150.1/24": "192.168.50.16",
		"192.168.150.1/24":                   "",
		"":                                   "",
	} {
		own, err := OwnAddresses(veth)
		if strings.Join(own, ",") != want || (err == nil) != (want != "") {
			t.Errorf("%q: got %v, %v, want %q", veth, own, err, want)
		}
	}
}

func TestReplaceSurvivesAResetBeforeTheSave(t *testing.T) {
	registry, err := db.NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	current := func(ctx context.Context) (*sqlx.DB, error) { return registry.ForRouter(ctx, "abcd") }
	if err := Replace(t.Context(), current, "old", grantOf(), container(func() error { return nil }, "")); err != nil {
		t.Fatal(err)
	}

	closed, err := current(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Reset(t.Context(), "abcd", nil); err != nil {
		t.Fatal(err)
	}
	opened := 0
	open := func(ctx context.Context) (*sqlx.DB, error) {
		opened++
		if opened == 1 {
			return closed, nil // got just before the reset
		}
		return current(ctx)
	}
	moved := grantOf()
	moved.Addresses = []string{"192.168.50.20"}
	failed := errors.New("failed")
	if err := Replace(t.Context(), open, "new", moved, container(func() error { return failed }, "old")); !errors.Is(err, failed) {
		t.Fatalf("got %v, want only the delivery to fail", err)
	}
	conn, err := current(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if stored, err := db.PluginTokenByHash(t.Context(), conn, hashToken("old")); err != nil || stored.Addresses != "192.168.50.20" {
		t.Errorf("got %+v, %v, want the old token at the new address", stored, err)
	}
}
