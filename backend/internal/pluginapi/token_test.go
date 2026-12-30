package pluginapi

import (
	"errors"
	"testing"

	"nasnet-panel/internal/db"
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
		return Replace(t.Context(), conn, token, "monitor", "Monitor", permissions, func() error { return delivery })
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
