// Package pluginapi lets installed plugins call the panel: it issues each plugin a token and
// checks the token and its permissions on every request.
package pluginapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"nasnet-panel/internal/db"
	"nasnet-panel/internal/handler/common"
	"nasnet-panel/pkg/routeros"

	"github.com/jmoiron/sqlx"
)

// The permissions a plugin manifest may declare.
const (
	PermissionNotificationsRead  = "notifications:read"
	PermissionNotificationsWrite = "notifications:write"
)

// The variables a plugin's container gets when its manifest declares permissions.
const (
	EnvPanelURL   = "NASNET_PANEL_URL"
	EnvPanelToken = "NASNET_PANEL_TOKEN" //nolint:gosec // environment variable name, not a credential
)

// PanelSource is the notification source of the panel itself, so no plugin may be called that.
const PanelSource = "panel"

// The panel container's address on the containers bridge, VETH_IP in scripts/install.sh.
const defaultPanelURL = "http://192.168.50.2"

const (
	tokenPrefix = "nnp"
	tokenBytes  = 32
)

var knownPermissions = []string{PermissionNotificationsRead, PermissionNotificationsWrite}

var errInvalidToken = errors.New("invalid plugin token")

// IsPanelEnv reports whether key is a variable the panel manages on plugin containers.
func IsPanelEnv(key string) bool {
	return key == EnvPanelURL || key == EnvPanelToken
}

// KnownPermissions returns the permissions of declared that this panel has, without duplicates.
// A plugin made for a newer panel may declare others, which it goes without here.
func KnownPermissions(declared []string) []string {
	known := make([]string, 0, len(declared))
	for _, permission := range knownPermissions {
		if slices.Contains(declared, permission) {
			known = append(known, permission)
		}
	}
	return known
}

// NewToken makes a token for a plugin on the router the client is connected to. Nothing accepts
// it until Save is called.
func NewToken(client *routeros.Client) (string, error) {
	systemID, err := client.GetSystemID()
	if err != nil {
		return "", fmt.Errorf("failed to read the router system ID: %w", err)
	}
	return TokenFor(systemID)
}

// TokenFor is NewToken for a router whose system ID is known. The router's database name is part
// of the token: plugin requests carry no router login,
// so it is what tells the panel which database to check the token against.
func TokenFor(systemID string) (string, error) {
	router, err := db.SanitizeName(systemID)
	if err != nil {
		return "", err
	}
	secret := make([]byte, tokenBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	return tokenPrefix + "_" + router + "_" + hex.EncodeToString(secret), nil
}

// Save makes token the one token of the plugin, with the given permissions.
func Save(ctx context.Context, conn *sqlx.DB, token, pluginID, pluginName string, permissions []string) error {
	if pluginID == PanelSource {
		return fmt.Errorf("a plugin can't be called %q", pluginID)
	}
	return db.SavePluginToken(ctx, conn, &db.PluginToken{
		PluginID:    pluginID,
		PluginName:  pluginName,
		TokenHash:   hashToken(token),
		Permissions: strings.Join(permissions, ","),
	})
}

// Replace makes token the one token of the plugin and calls deliver, which hands it to the
// plugin's container. When that fails, the token the container still has is made valid again, but
// with the new permissions: what the plugin gave up must not come back.
func Replace(ctx context.Context, conn *sqlx.DB, token, pluginID, pluginName string, permissions []string, deliver func() error) error {
	previous, err := db.GetPluginToken(ctx, conn, pluginID)
	if err != nil && !errors.Is(err, db.ErrPluginTokenNotFound) {
		return err
	}
	if err := Save(ctx, conn, token, pluginID, pluginName, permissions); err != nil {
		return err
	}

	err = deliver()
	if err == nil {
		return nil
	}
	if previous == nil {
		return errors.Join(err, db.DeletePluginToken(ctx, conn, pluginID))
	}
	previous.Permissions = strings.Join(permissions, ",")
	return errors.Join(err, db.SavePluginToken(ctx, conn, previous))
}

// Revoke removes the plugin's token, if it has one.
func Revoke(ctx context.Context, client *routeros.Client, pluginID string) error {
	conn, err := common.DatabaseForClient(ctx, client)
	if err != nil {
		return err
	}
	return db.DeletePluginToken(ctx, conn, pluginID)
}

// PanelURL is where plugins reach the panel. PLUGIN_PANEL_URL overrides it for a panel that does
// not run on the router.
func PanelURL() string {
	if url := strings.TrimRight(strings.TrimSpace(os.Getenv("PLUGIN_PANEL_URL")), "/"); url != "" {
		return url
	}
	return defaultPanelURL
}

func tokenRouter(token string) (string, error) {
	parts := strings.Split(token, "_")
	if len(parts) != 3 || parts[0] != tokenPrefix || parts[1] == "" || len(parts[2]) != hex.EncodedLen(tokenBytes) {
		return "", errInvalidToken
	}
	return parts[1], nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
