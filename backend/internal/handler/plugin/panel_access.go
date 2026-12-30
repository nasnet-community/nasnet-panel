package plugin

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"

	"nasnet-panel/internal/handler/common"
	"nasnet-panel/internal/pluginapi"
	"nasnet-panel/pkg/routeros"
)

// errPanelAccess marks an update that failed at the plugin's access to the panel, after
// everything else was in place.
var errPanelAccess = errors.New("failed to set the plugin's access to the panel")

// setPanelAccess gives a plugin about to be installed its access to the panel: the panel's URL
// and a new token with the permissions of the manifest, put into env. A plugin without
// permissions gets neither.
func setPanelAccess(ctx context.Context, client *routeros.Client, pluginID string, manifest *Manifest, env map[string]string) error {
	delete(env, pluginapi.EnvPanelURL)
	delete(env, pluginapi.EnvPanelToken)

	permissions := pluginapi.KnownPermissions(manifest.Permissions)
	if len(permissions) == 0 {
		// One can only be left by an install that was removed by hand.
		if err := pluginapi.Revoke(ctx, client, pluginID); err != nil {
			log.Printf("[plugin-access %s] failed to check for an old token: %v", pluginID, err)
		}
		return nil
	}

	token, err := pluginapi.NewToken(client)
	if err != nil {
		return err
	}
	conn, err := common.DatabaseForClient(ctx, client)
	if err != nil {
		return err
	}
	if err := pluginapi.Save(ctx, conn, token, pluginID, manifest.Name, permissions); err != nil {
		return err
	}
	env[pluginapi.EnvPanelURL] = pluginapi.PanelURL()
	env[pluginapi.EnvPanelToken] = token
	return nil
}

// syncPanelAccess gives an updated plugin a new token with the new manifest's permissions, or
// takes its access away when it has none. A plugin installed before the plugin API gets its first
// token here. The container must be stopped: RouterOS restarts a running one when its env is set.
func syncPanelAccess(ctx context.Context, client *routeros.Client, pluginID string, manifest *Manifest) error {
	container, err := client.GetContainer(pluginID)
	if err != nil {
		return fmt.Errorf("failed to read the container's environment: %w", err)
	}
	env := envToMap(container.Env)
	setEnv := func() error {
		return client.EditContainer(pluginID, map[string]string{"env": joinEnvPairs(env)})
	}

	permissions := pluginapi.KnownPermissions(manifest.Permissions)
	if len(permissions) == 0 {
		_, hadToken := env[pluginapi.EnvPanelToken]
		err := pluginapi.Revoke(ctx, client, pluginID)
		if !hadToken {
			if err != nil {
				log.Printf("[plugin-access %s] failed to check for an old token: %v", pluginID, err)
			}
			return nil
		}
		if err != nil {
			return err
		}
		delete(env, pluginapi.EnvPanelURL)
		delete(env, pluginapi.EnvPanelToken)
		return setEnv()
	}

	token, err := pluginapi.NewToken(client)
	if err != nil {
		return err
	}
	conn, err := common.DatabaseForClient(ctx, client)
	if err != nil {
		return err
	}
	env[pluginapi.EnvPanelURL] = pluginapi.PanelURL()
	env[pluginapi.EnvPanelToken] = token
	return pluginapi.Replace(ctx, conn, token, pluginID, manifest.Name, permissions, setEnv)
}

// revokePluginAccess takes the plugin's token away even if the request that asked for it is gone.
func revokePluginAccess(ctx context.Context, client *routeros.Client, pluginID string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pluginRevokeTimeout)
	defer cancel()
	return pluginapi.Revoke(ctx, client, pluginID)
}

// hidePanelEnv drops the variables the panel manages, so the token never reaches a browser.
func hidePanelEnv(vars []EnvVar) []EnvVar {
	return slices.DeleteFunc(vars, func(v EnvVar) bool { return pluginapi.IsPanelEnv(v.Key) })
}
