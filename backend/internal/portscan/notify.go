package portscan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"

	"nasnet-panel/internal/db"
	"nasnet-panel/pkg/routeros"

	"github.com/jmoiron/sqlx"
)

// The codes of the notifications, which the frontend translates.
const (
	CodeInternet = "portScan.internet"
	CodeHome     = "portScan.home"
)

const (
	panelSource = "panel"

	keyPrefix     = "port-scan:"
	keyInternet   = keyPrefix + "internet"
	keyHomePrefix = keyPrefix + "home:"
)

// SyncNotifications brings the router's port scan notifications in step with what it is blocking. A
// router that never had detection on is not asked anything.
func SyncNotifications(ctx context.Context, client *routeros.Client, conn *sqlx.DB) error {
	defer lockRouter(conn)()

	enabled := false
	setting, err := db.GetSetting(ctx, conn, SettingKey)
	switch {
	case err == nil:
		enabled, _ = strconv.ParseBool(setting.Value)
	case !errors.Is(err, db.ErrSettingNotFound):
		return err
	}

	var wanted []db.Notification
	if enabled {
		blocked, err := ListBlocked(client)
		if err != nil {
			return err
		}
		names, err := DeviceNames(client, blocked)
		if err != nil {
			log.Printf("Failed to read the names of the blocked devices: %v", err)
		}
		wanted = notifications(blocked, names)
	}
	return store(ctx, conn, wanted)
}

// notifications returns one notification for all scans from the internet, as an address there is
// scanned all day long, and one for each home device, as that one needs looking at.
func notifications(blocked []Blocked, names map[string]string) []db.Notification {
	var wanted []db.Notification
	total, latest := 0, ""
	for i := range blocked {
		b := &blocked[i]
		if b.Source == SourceInternet {
			total++
			latest = b.Address
			continue
		}
		device := b.Address
		if name := names[b.Address]; name != "" {
			device = fmt.Sprintf("%s (%s)", name, b.Address)
		}
		// the key names the block, so that another scan by the same device is a new notification
		wanted = append(wanted, db.Notification{
			Key: keyHomePrefix + b.Address + " " + b.ID + " " + b.CreationTime, Severity: db.SeverityWarning, Code: CodeHome,
			Title:   "Port scan from your home network",
			Message: device + " scanned the ports of the router and is blocked for 1 hour.",
			Params:  params(map[string]string{"device": device}),
		})
	}
	if total > 0 {
		wanted = append(wanted, db.Notification{
			Key: keyInternet, Severity: db.SeverityInfo, Code: CodeInternet,
			Title:   "Port scan from the internet blocked",
			Message: fmt.Sprintf("Blocked addresses: %d. Latest: %s.", total, latest),
			Params:  params(map[string]string{"total": strconv.Itoa(total), "address": latest}),
		})
	}
	return wanted
}

func params(values map[string]string) string {
	encoded, err := json.Marshal(values)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

// store saves the wanted notifications that are new or changed, and resolves the open ones that are
// no longer wanted. It runs on every poll of the list, so it writes nothing when nothing changed.
func store(ctx context.Context, conn *sqlx.DB, wanted []db.Notification) error {
	open, err := db.ListOpenNotifications(ctx, conn, panelSource, keyPrefix)
	if err != nil {
		return err
	}
	stored := make(map[string]string, len(open))
	for i := range open {
		stored[open[i].Key] = open[i].Params
	}

	var errs []error
	for i := range wanted {
		n := &wanted[i]
		if saved, ok := stored[n.Key]; !ok || saved != n.Params {
			n.Source = panelSource
			_, err := db.AddNotification(ctx, conn, n)
			errs = append(errs, err)
		}
		delete(stored, n.Key)
	}
	for key := range stored {
		_, err := db.ResolveNotification(ctx, conn, panelSource, key)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
