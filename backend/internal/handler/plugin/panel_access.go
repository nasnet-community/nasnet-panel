package plugin

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"

	"nasnet-panel/internal/db"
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
		if _, err := revokePluginAccess(ctx, client, pluginID); err != nil {
			log.Printf("[plugin-access %s] failed to check for an old token: %v", pluginID, err)
		}
		return nil
	}

	systemID, err := client.GetSystemID()
	if err != nil {
		return err
	}
	token, err := pluginapi.TokenFor(systemID)
	if err != nil {
		return err
	}
	addresses, err := panelAddresses(client, manifest.Container.Interface.Name)
	if err != nil {
		return err
	}
	conn, err := pluginapi.DatabaseOf(systemID)(ctx)
	if err != nil {
		return err
	}
	grant := &pluginapi.Grant{PluginID: pluginID, PluginName: manifest.Name, Permissions: permissions, Addresses: addresses}
	if err := pluginapi.Save(ctx, conn, token, grant); err != nil {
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
		// Also without a token in the container: one can be left by an earlier install.
		if _, err := revokePluginAccess(ctx, client, pluginID); err != nil {
			return err
		}
		if _, hadToken := env[pluginapi.EnvPanelToken]; !hadToken {
			return nil
		}
		delete(env, pluginapi.EnvPanelURL)
		delete(env, pluginapi.EnvPanelToken)
		return setEnv()
	}

	systemID, err := client.GetSystemID()
	if err != nil {
		return err
	}
	token, err := pluginapi.TokenFor(systemID)
	if err != nil {
		return err
	}
	addresses, err := panelAddresses(client, container.Interface)
	if err != nil {
		return err
	}
	env[pluginapi.EnvPanelURL] = pluginapi.PanelURL()
	env[pluginapi.EnvPanelToken] = token
	grant := &pluginapi.Grant{PluginID: pluginID, PluginName: manifest.Name, Permissions: permissions, Addresses: addresses}
	return pluginapi.Replace(ctx, pluginapi.DatabaseOf(systemID), token, grant, pluginapi.Container{
		Deliver: setEnv,
		Token: func(ctx context.Context) (string, error) {
			return containerToken(ctx, client, pluginID)
		},
	})
}

// panelAddresses returns the addresses the plugin calls the panel from. It asks the router, as an
// install keeps a veth that is already there, whatever address the manifest has.
func panelAddresses(client *routeros.Client, vethName string) ([]string, error) {
	veth, err := client.GetVethInterface(vethName)
	if err != nil {
		return nil, fmt.Errorf("failed to read the plugin's address: %w", err)
	}
	return pluginapi.OwnAddresses(veth.Address)
}

// containerToken returns the token in the environment of the plugin's container, giving up when
// ctx ends.
func containerToken(ctx context.Context, client *routeros.Client, pluginID string) (string, error) {
	bound, release, err := client.Bound(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	container, err := bound.GetContainer(pluginID)
	if err != nil {
		return "", err
	}
	return envToMap(container.Env)[pluginapi.EnvPanelToken], nil
}

// revokePluginAccess takes the plugin's token away, even if the request that asked for it is gone,
// and returns it, or nil if there was none.
func revokePluginAccess(ctx context.Context, client *routeros.Client, pluginID string) (*db.PluginToken, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pluginRevokeTimeout)
	defer cancel()
	open, err := boundDatabase(ctx, client)
	if err != nil {
		return nil, err
	}
	return pluginapi.Revoke(ctx, open, pluginID)
}

// restorePluginAccess gives the plugin back the token it had before an uninstall that failed, if
// its container is certain to be still there. A nil token is nothing to restore.
func restorePluginAccess(ctx context.Context, client *routeros.Client, token *db.PluginToken) error {
	if token == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pluginRevokeTimeout)
	defer cancel()
	bound, release, err := client.Bound(ctx)
	if err != nil {
		return err
	}
	defer release()
	if _, err := bound.GetContainer(token.PluginID); err != nil {
		if errors.Is(err, routeros.ErrContainerNotFound) {
			return nil
		}
		return err
	}
	systemID, err := bound.GetSystemID()
	if err != nil {
		return err
	}
	return pluginapi.Restore(ctx, pluginapi.DatabaseOf(systemID), token)
}

// dropUnusedAccess revokes the token of an install that failed to create its container. When the
// router may have created it after all, the token stays.
func dropUnusedAccess(ctx context.Context, client *routeros.Client, pluginID string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pluginRevokeTimeout)
	defer cancel()
	bound, release, err := client.Bound(ctx)
	if err != nil {
		return err
	}
	defer release()
	if _, err := bound.GetContainer(pluginID); !errors.Is(err, routeros.ErrContainerNotFound) {
		return err
	}
	systemID, err := bound.GetSystemID()
	if err != nil {
		return err
	}
	_, err = pluginapi.Revoke(ctx, pluginapi.DatabaseOf(systemID), pluginID)
	return err
}

// boundDatabase asks the router which database is its own, giving up when ctx ends.
func boundDatabase(ctx context.Context, client *routeros.Client) (pluginapi.Database, error) {
	bound, release, err := client.Bound(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	systemID, err := bound.GetSystemID()
	if err != nil {
		return nil, err
	}
	return pluginapi.DatabaseOf(systemID), nil
}

// hidePanelEnv drops the variables the panel manages, so the token never reaches a browser.
func hidePanelEnv(vars []EnvVar) []EnvVar {
	return slices.DeleteFunc(vars, func(v EnvVar) bool { return pluginapi.IsPanelEnv(v.Key) })
}
