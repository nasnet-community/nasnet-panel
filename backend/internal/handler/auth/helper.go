package auth

import (
	"context"
	"log"

	"nasnet-panel/internal/auth"
	"nasnet-panel/internal/handler/common"
	"nasnet-panel/internal/handler/config"
	"nasnet-panel/pkg/routeros"
)

func resumePendingReconfig(creds *auth.Credentials) {
	client, err := routeros.GetOrCreateClient(routeros.ConnectionConfig{
		Address:  creds.RouterOSHost,
		Username: creds.Username,
		Password: creds.Password,
	})
	if err != nil {
		log.Printf("Failed to check for a pending reconfiguration on router %s: %v", creds.RouterOSHost, err)
		return
	}
	common.PrepareRouter(creds.RouterOSHost, client)

	ctx, cancel := context.WithTimeout(context.Background(), resumeReconfigTimeout)
	defer cancel()
	config.ReconfigStatusAfterUpdate(ctx, client, creds)
}
