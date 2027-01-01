package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// carryOver is what outlives a reset of a router's database: the plugins installed on the router
// still hold their tokens, the notifications are history, not configuration, and how many automatic
// backups to keep decides which files are removed from the router.
type carryOver struct {
	notifications []Notification
	tokens        []PluginToken
	settings      []Setting
}

func (k *carryOver) read(ctx context.Context, conn sqlx.QueryerContext) error {
	if err := sqlx.SelectContext(ctx, conn, &k.notifications,
		`SELECT `+notificationColumns+` FROM notifications ORDER BY id`); err != nil {
		return fmt.Errorf("failed to read the notifications: %w", err)
	}
	if err := sqlx.SelectContext(ctx, conn, &k.tokens,
		`SELECT `+pluginTokenColumns+` FROM plugin_tokens`); err != nil {
		return fmt.Errorf("failed to read the plugin tokens: %w", err)
	}
	if err := sqlx.SelectContext(ctx, conn, &k.settings,
		`SELECT key, value, updated_at FROM settings WHERE key = ?`, SettingKeyAutoBackupKeep); err != nil {
		return fmt.Errorf("failed to read the settings to keep: %w", err)
	}
	return nil
}

// write puts the rows into an empty database under the IDs they had, which plugins remember.
func (k *carryOver) write(ctx context.Context, conn *sqlx.DB) error {
	tx, err := conn.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var errs []error
	for i := range k.notifications {
		_, err := tx.NamedExecContext(ctx,
			`INSERT INTO notifications (`+notificationColumns+`) VALUES (:id, :source, :source_name, :key, :severity,
				:title, :message, :code, :params, :created_at, :read_at, :resolved_at)`, &k.notifications[i])
		errs = append(errs, err)
	}
	for i := range k.tokens {
		_, err := tx.NamedExecContext(ctx,
			`INSERT INTO plugin_tokens (`+pluginTokenColumns+`)
			VALUES (:plugin_id, :plugin_name, :token_hash, :permissions, :addresses, :created_at)`, &k.tokens[i])
		errs = append(errs, err)
	}
	for i := range k.settings {
		errs = append(errs, upsertSettingImpl(ctx, tx, k.settings[i].Key, k.settings[i].Value))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return tx.Commit()
}
