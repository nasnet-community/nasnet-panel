// Package dbsync keeps a router's database in step with the router by copying the router's existing
// configuration into it the first time the database is used.
package dbsync

import (
	"context"
	"log"
	"sync"

	"github.com/jmoiron/sqlx"

	"nasnet-panel/internal/db"
	"nasnet-panel/pkg/routeros"
)

var (
	initialSyncLocks sync.Map
	initialSynced    sync.Map
)

// EnsureInitialSync copies the router's existing configuration into its database the first
// time that database is used, so records created before the database existed are not missing.
// It is best effort: a part that fails to sync is logged and skipped, never blocks the request.
func EnsureInitialSync(ctx context.Context, client *routeros.Client, systemID string, conn *sqlx.DB) {
	if synced, ok := initialSynced.Load(systemID); ok && synced == conn {
		return
	}

	lock, _ := initialSyncLocks.LoadOrStore(systemID, &sync.Mutex{})
	mu, ok := lock.(*sync.Mutex)
	if !ok {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if synced, ok := initialSynced.Load(systemID); ok && synced == conn {
		return
	}

	done, err := db.InitialSyncDone(ctx, conn)
	if err != nil {
		log.Printf("Failed to check the initial database sync: %v", err)
		return
	}
	if !done {
		if err := InitialSync(ctx, client, conn); err != nil {
			log.Printf("Failed to record the initial database sync: %v", err)
			return
		}
	}

	initialSynced.Store(systemID, conn)
}

// InitialSync copies the router's existing configuration into conn, whether or not that was done
// before. A part that fails to sync is logged and skipped.
func InitialSync(ctx context.Context, client *routeros.Client, conn *sqlx.DB) error {
	syncExistingConfig(ctx, client, conn)
	return db.MarkInitialSyncDone(ctx, conn)
}
