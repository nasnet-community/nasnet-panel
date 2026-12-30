package plugin

import (
	"context"
	"fmt"
	"log"
	"strings"

	"nasnet-panel/pkg/routeros"
)

// applyManifestOnUpdate brings what install made from the manifest in line
// with the new one, while the container is stopped: the container's memory
// limits and restart, the veth's addresses and gateway, the exit classes when
// one of them is in 192.168.150.0/24, the post-wizard script, and the plugin's
// access to the panel. That script is kept for the wizard and also run once
// now, since it puts back what the plugin sets up on the router, and the new
// version may set up something else. The access comes last, so that when it
// fails the router side is complete and the plugin can run meanwhile.
func applyManifestOnUpdate(ctx context.Context, client *routeros.Client, pluginID string, manifest *Manifest) error {
	if err := syncContainerLimits(client, pluginID, manifest.Container); err != nil {
		return err
	}
	if iface := manifest.Container.Interface; iface.Name != "" {
		if err := syncPluginVeth(client, iface); err != nil {
			return err
		}
		if iface.Address.usesExitClasses() {
			if err := ensureExitClasses(client); err != nil {
				return fmt.Errorf("failed to set up the containers' exit classes: %w", err)
			}
		}
		// The panel opens the plugin's page on the first address, which may have moved.
		pluginViewTargetsMu.Lock()
		delete(pluginViewTargets, pluginID)
		pluginViewTargetsMu.Unlock()
	}

	script := ""
	if manifest.Scripts.PostWizard != "" {
		settings := map[string]string{}
		if manifest.SettingsSchema != "" {
			schema, err := fetchPluginSettings(ctx, pluginID, manifest.SettingsSchema)
			if err != nil {
				return fmt.Errorf("failed to fetch the settings schema: %w", err)
			}
			if settings, err = settingsDefaults(schema); err != nil {
				return fmt.Errorf("failed to resolve the settings defaults: %w", err)
			}
		}
		fetched, err := fetchPluginScript(ctx, pluginID, manifest.Scripts.PostWizard)
		if err != nil {
			return fmt.Errorf("failed to fetch the post-wizard script: %w", err)
		}
		script = resolveSettingsPlaceholders(fetched, settings)
	}
	if err := savePluginPostWizard(client, pluginID, script); err != nil {
		return fmt.Errorf("failed to keep the post-wizard script on the router: %w", err)
	}
	if script != "" {
		if err := client.ExecuteScriptString(script); err != nil {
			return fmt.Errorf("the post-wizard script failed: %w", err)
		}
	}

	if err := syncPanelAccess(ctx, client, pluginID, manifest); err != nil {
		return fmt.Errorf("%w: %w", errPanelAccess, err)
	}
	return nil
}

// syncContainerLimits gives the container the manifest's memory limits and
// restart. An update used to keep the ones of the install, or none at all for
// a plugin installed before the manifest had them.
func syncContainerLimits(client *routeros.Client, pluginID string, c ManifestContainer) error {
	opts, err := parseContainerOptions(c)
	if err != nil {
		return fmt.Errorf("plugin manifest has an invalid container setting: %w", err)
	}
	updates := opts.limitUpdates()
	if len(updates) == 0 {
		return nil
	}
	resources, err := client.GetResourceInfo()
	if err != nil {
		return fmt.Errorf("failed to read the router's RouterOS version: %w", err)
	}
	opts, dropped := opts.forRouterOS(resources.Version)
	if len(dropped) > 0 {
		log.Printf("[plugin-update %s] RouterOS %s has no %s: left out", pluginID, resources.Version, strings.Join(dropped, ", "))
	}
	if err := client.EditContainer(pluginID, opts.limitUpdates()); err != nil {
		return fmt.Errorf("failed to set the container's memory limits and restart: %w", err)
	}
	return nil
}

// syncPluginVeth gives the plugin's veth the manifest's addresses and gateway,
// and sets nothing when it has them already.
func syncPluginVeth(client *routeros.Client, iface ManifestInterface) error {
	veth, err := client.GetVethInterface(iface.Name)
	if err != nil {
		return fmt.Errorf("the plugin's veth: %w; install the plugin again", err)
	}
	address := iface.Address.RouterOS()
	if veth.Address == address && veth.Gateway == iface.Gateway {
		return nil
	}
	return client.SetVethAddresses(veth.ID, address, iface.Gateway)
}
