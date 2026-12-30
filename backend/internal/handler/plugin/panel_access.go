package plugin

import (
	"context"
	"fmt"
	"log"
	"slices"

	"nasnet-panel/internal/pluginapi"
	"nasnet-panel/pkg/routeros"
)

// setPanelAccess puts what the plugin calls the panel with into env: the panel's URL and a new
// token with the permissions of the manifest. Without permissions, or when that fails, env ends
// up with neither and the plugin runs without access, which it has to cope with anyway on a panel
// that predates the plugin API.
func setPanelAccess(ctx context.Context, client *routeros.Client, pluginID string, manifest *Manifest, env map[string]string) {
	delete(env, pluginapi.EnvPanelURL)
	delete(env, pluginapi.EnvPanelToken)

	permissions := pluginapi.KnownPermissions(manifest.Permissions)
	if len(permissions) == 0 {
		if err := pluginapi.Revoke(ctx, client, pluginID); err != nil {
			log.Printf("[plugin-access %s] failed to revoke the token: %v", pluginID, err)
		}
		return
	}

	token, err := pluginapi.NewToken(client)
	if err == nil {
		err = pluginapi.Save(ctx, client, token, pluginID, manifest.Name, permissions)
	}
	if err != nil {
		log.Printf("[plugin-access %s] the plugin has no access to the panel: %v", pluginID, err)
		return
	}
	env[pluginapi.EnvPanelURL] = pluginapi.PanelURL()
	env[pluginapi.EnvPanelToken] = token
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
	setPanelAccess(ctx, client, pluginID, manifest, env)
	updated := joinEnvPairs(env)
	if updated == joinEnvPairs(envToMap(container.Env)) {
		return nil
	}
	if err := client.EditContainer(pluginID, map[string]string{"env": updated}); err != nil {
		return fmt.Errorf("failed to set the plugin's access to the panel: %w", err)
	}
	return nil
}

// hidePanelEnv drops the variables the panel manages, so the token never reaches a browser.
func hidePanelEnv(vars []EnvVar) []EnvVar {
	return slices.DeleteFunc(vars, func(v EnvVar) bool { return pluginapi.IsPanelEnv(v.Key) })
}
