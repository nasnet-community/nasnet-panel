package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// ErrPluginTokenNotFound is returned when no plugin has the requested token.
var ErrPluginTokenNotFound = errors.New("plugin token not found")

const pluginTokenColumns = `plugin_id, plugin_name, token_hash, permissions, addresses, created_at` //nolint:gosec // column names, not credentials

// PluginToken is one row of the plugin_tokens table: the hash of the token a plugin calls the
// panel with, and as comma-separated lists its permissions and the IP addresses it may call from.
type PluginToken struct {
	PluginID    string `db:"plugin_id"`
	PluginName  string `db:"plugin_name"`
	TokenHash   string `db:"token_hash"`
	Permissions string `db:"permissions"`
	Addresses   string `db:"addresses"`
	CreatedAt   string `db:"created_at"`
}

// SavePluginToken stores the token of a plugin, replacing the one it had.
func SavePluginToken(ctx context.Context, conn *sqlx.DB, token *PluginToken) error {
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO plugin_tokens (`+pluginTokenColumns+`) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (plugin_id) DO UPDATE SET plugin_name = excluded.plugin_name, token_hash = excluded.token_hash,
			permissions = excluded.permissions, addresses = excluded.addresses, created_at = excluded.created_at`,
		token.PluginID, token.PluginName, token.TokenHash, token.Permissions, token.Addresses, timestamp()); err != nil {
		return fmt.Errorf("failed to save the token of plugin %s: %w", token.PluginID, err)
	}
	return nil
}

// PluginTokenByHash returns the plugin token with the given hash.
func PluginTokenByHash(ctx context.Context, conn *sqlx.DB, hash string) (*PluginToken, error) {
	var token PluginToken
	err := conn.GetContext(ctx, &token,
		`SELECT `+pluginTokenColumns+` FROM plugin_tokens WHERE token_hash = ?`, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPluginTokenNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read the plugin token: %w", err)
	}
	return &token, nil
}

// GetPluginToken returns the token of the plugin with the given ID.
func GetPluginToken(ctx context.Context, conn *sqlx.DB, pluginID string) (*PluginToken, error) {
	var token PluginToken
	err := conn.GetContext(ctx, &token,
		`SELECT `+pluginTokenColumns+` FROM plugin_tokens WHERE plugin_id = ?`, pluginID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPluginTokenNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read the token of plugin %s: %w", pluginID, err)
	}
	return &token, nil
}

// DeletePluginToken removes the token of a plugin, if it has one.
func DeletePluginToken(ctx context.Context, conn *sqlx.DB, pluginID string) error {
	if _, err := conn.ExecContext(ctx, `DELETE FROM plugin_tokens WHERE plugin_id = ?`, pluginID); err != nil {
		return fmt.Errorf("failed to delete the token of plugin %s: %w", pluginID, err)
	}
	return nil
}
