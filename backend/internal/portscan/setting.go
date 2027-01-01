package portscan

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"nasnet-panel/internal/db"
	"nasnet-panel/pkg/routeros"

	"github.com/jmoiron/sqlx"
)

// ErrNotSaved is returned when the router was changed but the setting could not be stored.
var ErrNotSaved = errors.New("the port scan detection setting was not saved")

// routerLocks holds one *sync.Mutex per router database. Under it, the stored setting can't end up
// different from the rules, and an older list of blocked addresses can't replace a newer one.
var routerLocks sync.Map

func lockRouter(conn *sqlx.DB) (unlock func()) {
	value, _ := routerLocks.LoadOrStore(conn, &sync.Mutex{})
	mu, ok := value.(*sync.Mutex)
	if !ok {
		return func() {}
	}
	mu.Lock()
	return mu.Unlock
}

// Set turns detection on or off on the router and stores the setting.
func Set(ctx context.Context, client *routeros.Client, conn *sqlx.DB, enabled bool) error {
	defer lockRouter(conn)()

	apply := Disable
	if enabled {
		apply = Enable
	}
	if err := apply(client); err != nil {
		return err
	}
	if err := db.UpsertSetting(ctx, conn, SettingKey, strconv.FormatBool(enabled)); err != nil {
		return errors.Join(ErrNotSaved, err)
	}
	return nil
}

// Restore puts the rules back after the router was reconfigured, if detection is on. It reads the
// setting itself, as the user may have changed it while the reconfiguration was running.
func Restore(ctx context.Context, client *routeros.Client, conn *sqlx.DB) error {
	defer lockRouter(conn)()

	enabled, err := storedEnabled(ctx, conn)
	if err != nil || !enabled {
		return err
	}
	return Enable(client)
}

func storedEnabled(ctx context.Context, conn *sqlx.DB) (bool, error) {
	setting, err := db.GetSetting(ctx, conn, SettingKey)
	if errors.Is(err, db.ErrSettingNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	enabled, _ := strconv.ParseBool(setting.Value)
	return enabled, nil
}
