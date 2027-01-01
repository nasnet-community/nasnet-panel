package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

// The severities of a notification, from least to most serious.
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// MaxNotifications is how many notifications a router keeps. Adding one deletes the oldest past it.
const MaxNotifications = 200

// ErrNotificationNotFound is returned when no notification has the requested ID.
var ErrNotificationNotFound = errors.New("notification not found")

// Notification is one row of the notifications table. ReadAt is nil while it is unread, and
// ResolvedAt is nil while the problem it reports is still there. Params is a JSON object.
type Notification struct {
	ID         int64   `db:"id"`
	Source     string  `db:"source"`
	SourceName string  `db:"source_name"`
	Key        string  `db:"key"`
	Severity   string  `db:"severity"`
	Title      string  `db:"title"`
	Message    string  `db:"message"`
	Code       string  `db:"code"`
	Params     string  `db:"params"`
	CreatedAt  string  `db:"created_at"`
	ReadAt     *string `db:"read_at"`
	ResolvedAt *string `db:"resolved_at"`
}

const notificationColumns = `id, source, source_name, key, severity, title, message, code, params, created_at, read_at, resolved_at`

// AddNotification stores n and returns the stored row. When its source already has an unresolved
// notification with the same key, that one is updated instead: it keeps its ID and creation time,
// and becomes unread again only if the severity went up.
func AddNotification(ctx context.Context, conn *sqlx.DB, n *Notification) (*Notification, error) {
	params := n.Params
	if params == "" {
		params = "{}"
	}

	tx, err := conn.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to add the notification: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var stored Notification
	err = tx.GetContext(ctx, &stored,
		`INSERT INTO notifications (source, source_name, key, severity, title, message, code, params, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (source, key) WHERE key <> '' AND resolved_at IS NULL DO UPDATE SET
			read_at = CASE
				WHEN (CASE excluded.severity WHEN 'critical' THEN 2 WHEN 'warning' THEN 1 ELSE 0 END)
					> (CASE severity WHEN 'critical' THEN 2 WHEN 'warning' THEN 1 ELSE 0 END)
				THEN NULL ELSE read_at END,
			source_name = excluded.source_name,
			severity = excluded.severity,
			title = excluded.title,
			message = excluded.message,
			code = excluded.code,
			params = excluded.params
		RETURNING `+notificationColumns,
		n.Source, n.SourceName, n.Key, n.Severity, n.Title, n.Message, n.Code, params, timestamp())
	if err != nil {
		return nil, fmt.Errorf("failed to add the notification: %w", err)
	}

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM notifications WHERE id NOT IN (SELECT id FROM notifications ORDER BY id DESC LIMIT ?)`,
		MaxNotifications); err != nil {
		return nil, fmt.Errorf("failed to remove the oldest notifications: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to add the notification: %w", err)
	}

	return &stored, nil
}

// ListNotifications returns every notification, newest first.
func ListNotifications(ctx context.Context, conn *sqlx.DB) ([]Notification, error) {
	notifications := make([]Notification, 0)
	if err := conn.SelectContext(ctx, &notifications,
		`SELECT `+notificationColumns+` FROM notifications ORDER BY id DESC`); err != nil {
		return nil, fmt.Errorf("failed to list notifications: %w", err)
	}
	return notifications, nil
}

// ListNotificationsAfter returns up to limit notifications with an ID above after, oldest first.
func ListNotificationsAfter(ctx context.Context, conn *sqlx.DB, after int64, limit int) ([]Notification, error) {
	notifications := make([]Notification, 0)
	if err := conn.SelectContext(ctx, &notifications,
		`SELECT `+notificationColumns+` FROM notifications WHERE id > ? ORDER BY id LIMIT ?`, after, limit); err != nil {
		return nil, fmt.Errorf("failed to list notifications: %w", err)
	}
	return notifications, nil
}

// ListOpenNotifications returns the unresolved notifications of source whose key starts with keyPrefix.
func ListOpenNotifications(ctx context.Context, conn *sqlx.DB, source, keyPrefix string) ([]Notification, error) {
	notifications := make([]Notification, 0)
	if err := conn.SelectContext(ctx, &notifications,
		`SELECT `+notificationColumns+` FROM notifications
		WHERE source = ? AND substr(key, 1, length(?)) = ? AND key <> '' AND resolved_at IS NULL ORDER BY id`,
		source, keyPrefix, keyPrefix); err != nil {
		return nil, fmt.Errorf("failed to list the open notifications of %s: %w", source, err)
	}
	return notifications, nil
}

// MarkNotificationRead marks one notification as read, keeping the time of the first read, and
// fails with ErrNotificationNotFound if there is none.
func MarkNotificationRead(ctx context.Context, conn *sqlx.DB, id int64) error {
	result, err := conn.ExecContext(ctx,
		`UPDATE notifications SET read_at = COALESCE(read_at, ?) WHERE id = ?`, timestamp(), id)
	if err != nil {
		return fmt.Errorf("failed to mark notification %d as read: %w", id, err)
	}
	if affected, err := result.RowsAffected(); err == nil && affected == 0 {
		return fmt.Errorf("%w: %d", ErrNotificationNotFound, id)
	}
	return nil
}

// MarkAllNotificationsRead marks every unread notification as read.
func MarkAllNotificationsRead(ctx context.Context, conn *sqlx.DB) error {
	if _, err := conn.ExecContext(ctx,
		`UPDATE notifications SET read_at = ? WHERE read_at IS NULL`, timestamp()); err != nil {
		return fmt.Errorf("failed to mark all notifications as read: %w", err)
	}
	return nil
}

// ResolveNotification marks the unresolved notification source raised under key as resolved. It
// reports whether there was one.
func ResolveNotification(ctx context.Context, conn *sqlx.DB, source, key string) (bool, error) {
	result, err := conn.ExecContext(ctx,
		`UPDATE notifications SET resolved_at = ? WHERE source = ? AND key = ? AND key <> '' AND resolved_at IS NULL`,
		timestamp(), source, key)
	if err != nil {
		return false, fmt.Errorf("failed to resolve notification %s of %s: %w", key, source, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("failed to resolve notification %s of %s: %w", key, source, err)
	}
	return affected > 0, nil
}

func timestamp() string {
	return time.Now().UTC().Format(time.RFC3339)
}
