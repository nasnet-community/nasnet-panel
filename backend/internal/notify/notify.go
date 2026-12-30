// Package notify adds the panel's own notifications to a router's list.
package notify

import (
	"context"
	"encoding/json"
	"log"

	"nasnet-panel/internal/db"
	"nasnet-panel/internal/handler/common"
	"nasnet-panel/internal/pluginapi"
	"nasnet-panel/pkg/routeros"

	"github.com/jmoiron/sqlx"
)

// The codes of the panel's notifications. The frontend translates them, filling in the params.
const (
	CodePluginInstalled         = "plugin.installed"
	CodePluginInstallFailed     = "plugin.installFailed"
	CodePluginUpdated           = "plugin.updated"
	CodePluginUpdateFailed      = "plugin.updateFailed"
	CodePluginUpdateUnconfirmed = "plugin.updateUnconfirmed"
)

// Notification is a notification from the panel. Title and Message are its English text, for
// plugins and for a frontend that doesn't know Code. A notification with a Key replaces the
// unresolved one with the same key, until Resolve is called for it.
type Notification struct {
	Key      string
	Severity string
	Title    string
	Message  string
	Code     string
	Params   map[string]string
}

// Publish adds a notification to the list of the router the client is connected to. A failure is
// only logged: what the notification reports has already happened.
func Publish(ctx context.Context, client *routeros.Client, n *Notification) {
	params, err := json.Marshal(n.Params)
	if err != nil || n.Params == nil {
		params = []byte("{}")
	}
	common.PersistInRouterDB(ctx, log.Printf, client, "save the notification "+n.Code,
		func(ctx context.Context, conn *sqlx.DB) error {
			_, err := db.AddNotification(ctx, conn, &db.Notification{
				Source: pluginapi.PanelSource, Key: n.Key, Severity: n.Severity,
				Title: n.Title, Message: n.Message, Code: n.Code, Params: string(params),
			})
			return err
		})
}

// Resolve marks the panel's unresolved notification with the key as resolved, if there is one.
func Resolve(ctx context.Context, client *routeros.Client, key string) {
	common.PersistInRouterDB(ctx, log.Printf, client, "resolve the notification "+key,
		func(ctx context.Context, conn *sqlx.DB) error {
			_, err := db.ResolveNotification(ctx, conn, pluginapi.PanelSource, key)
			return err
		})
}
