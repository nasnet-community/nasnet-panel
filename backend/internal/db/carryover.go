package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
)

// carryOver is what outlives a reset of a router's database: the plugins installed on the router
// still hold their tokens, and the notifications are history, not configuration.
type carryOver struct {
	notifications []Notification
	tokens        []PluginToken
}

func readCarryOver(ctx context.Context, conn *sqlx.DB) (*carryOver, error) {
	var kept carryOver
	if err := conn.SelectContext(ctx, &kept.notifications,
		`SELECT `+notificationColumns+` FROM notifications ORDER BY id`); err != nil {
		return nil, fmt.Errorf("failed to read the notifications: %w", err)
	}
	if err := conn.SelectContext(ctx, &kept.tokens,
		`SELECT plugin_id, plugin_name, token_hash, permissions, created_at FROM plugin_tokens`); err != nil {
		return nil, fmt.Errorf("failed to read the plugin tokens: %w", err)
	}
	return &kept, nil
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
			`INSERT INTO plugin_tokens (plugin_id, plugin_name, token_hash, permissions, created_at)
			VALUES (:plugin_id, :plugin_name, :token_hash, :permissions, :created_at)`, &k.tokens[i])
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return tx.Commit()
}
