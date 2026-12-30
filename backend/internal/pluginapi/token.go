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
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"

	"nasnet-panel/internal/db"
	"nasnet-panel/internal/handler/common"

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

const (
	writeAttempts   = 3
	recoveryTimeout = 30 * time.Second
)

var knownPermissions = []string{PermissionNotificationsRead, PermissionNotificationsWrite}

var errInvalidToken = errors.New("invalid plugin token")

// Grant is what a token gives access to, and to whom. Addresses are the plugin's own IP addresses,
// the only ones its token works from.
type Grant struct {
	PluginID    string
	PluginName  string
	Permissions []string
	Addresses   []string
}

// Database opens the database of one router. A reset closes the open one at any time, so what has
// to survive a reset opens it again instead of holding on to a connection.
type Database func(ctx context.Context) (*sqlx.DB, error)

// Container is the plugin's container as Replace needs it: Deliver hands it the new token, and
// Token returns the one it has.
type Container struct {
	Deliver func() error
	Token   func(ctx context.Context) (string, error)
}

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

// TokenFor makes a token for a plugin on the router with the given system ID. Nothing accepts it
// until Save is called. Plugin requests carry no router
// login, so the token says which router's database to check it against, by a hash that doesn't
// give the plugin the system ID.
func TokenFor(systemID string) (string, error) {
	router, err := db.RouterRef(systemID)
	if err != nil {
		return "", err
	}
	secret := make([]byte, tokenBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	return tokenPrefix + "_" + router + "_" + hex.EncodeToString(secret), nil
}

func (g *Grant) token(hash string) *db.PluginToken {
	return &db.PluginToken{
		PluginID:    g.PluginID,
		PluginName:  g.PluginName,
		TokenHash:   hash,
		Permissions: strings.Join(g.Permissions, ","),
		Addresses:   strings.Join(g.Addresses, ","),
	}
}

// Save makes token the one token of the plugin.
func Save(ctx context.Context, conn *sqlx.DB, token string, grant *Grant) error {
	if grant.PluginID == PanelSource {
		return fmt.Errorf("a plugin can't be called %q", grant.PluginID)
	}
	return db.SavePluginToken(ctx, conn, grant.token(hashToken(token)))
}

// OwnAddresses returns the IP addresses a plugin calls the panel from: those of its veth, given as
// RouterOS lists them, that are on the panel's network.
func OwnAddresses(veth string) ([]string, error) {
	var own []string
	for _, address := range strings.Split(veth, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(address))
		if err == nil && containerNetwork.Contains(prefix.Addr()) {
			own = append(own, prefix.Addr().String())
		}
	}
	if len(own) == 0 {
		return nil, fmt.Errorf("the plugin has no address in %s, where the panel is", containerNetwork)
	}
	return own, nil
}

// DatabaseOf returns the Database of the router with the given system ID.
func DatabaseOf(systemID string) Database {
	return func(ctx context.Context) (*sqlx.DB, error) {
		if common.AppDatabases == nil {
			return nil, errors.New("the router database is not available")
		}
		return common.AppDatabases.ForRouter(ctx, systemID)
	}
}

// write runs fn, which must be safe to repeat, again on a newly opened database when it fails.
func (open Database) write(ctx context.Context, fn func(conn *sqlx.DB) error) error {
	var err error
	for range writeAttempts {
		var conn *sqlx.DB
		if conn, err = open(ctx); err != nil {
			continue
		}
		if err = fn(conn); err == nil {
			return nil
		}
	}
	return err
}

// Replace makes token the one token of the plugin and delivers it to the plugin's container. When
// that fails, the token the container still has is made valid again, but with the new grant:
// what the plugin gave up must not come back. The container is asked which token it has, because
// the router may have taken the new one with only its answer getting lost.
//
// Saving can be repeated after an attempt that did save the token, so the new token is never taken
// for the previous one.
func Replace(ctx context.Context, open Database, token string, grant *Grant, container Container) error {
	var previous *db.PluginToken
	err := open.write(ctx, func(conn *sqlx.DB) error {
		stored, err := db.GetPluginToken(ctx, conn, grant.PluginID)
		if err != nil && !errors.Is(err, db.ErrPluginTokenNotFound) {
			return err
		}
		if stored != nil && stored.TokenHash != hashToken(token) {
			previous = stored
		}
		return Save(ctx, conn, token, grant)
	})
	if err != nil {
		return err
	}

	err = container.Deliver()
	if err == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recoveryTimeout)
	defer cancel()

	held, heldErr := container.Token(ctx)
	if heldErr != nil {
		err = errors.Join(err, fmt.Errorf("failed to check which token the container has: %w", heldErr))
	} else if held == token {
		return nil
	}
	return errors.Join(err, open.write(ctx, func(conn *sqlx.DB) error {
		if previous == nil {
			return db.DeletePluginToken(ctx, conn, grant.PluginID)
		}
		return db.SavePluginToken(ctx, conn, grant.token(previous.TokenHash))
	}))
}

// Revoke removes the plugin's token and returns it for Restore, or nil if it had none. A token
// returned with an error is still valid.
func Revoke(ctx context.Context, open Database, pluginID string) (*db.PluginToken, error) {
	conn, err := open(ctx)
	if err != nil {
		return nil, err
	}
	token, err := db.GetPluginToken(ctx, conn, pluginID)
	if errors.Is(err, db.ErrPluginTokenNotFound) {
		return nil, nil //nolint:nilnil // documented: no token and no error
	}
	if err != nil {
		return nil, err
	}
	return token, db.DeletePluginToken(ctx, conn, pluginID)
}

// Restore makes a revoked token valid again.
func Restore(ctx context.Context, open Database, token *db.PluginToken) error {
	return open.write(ctx, func(conn *sqlx.DB) error { return db.SavePluginToken(ctx, conn, token) })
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
