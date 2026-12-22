package plugin

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"nasnet-panel/internal/handler/common"
	"nasnet-panel/pkg/routeros"
)

// What follows is for the wizard: it writes the containers' exit classes into
// its script and runs the installed plugins' post-wizard scripts.

// ExitClassesScript is the wizard script's part for the exit classes: the
// containers' gateway address, then the rules. The wizard removes every
// routing rule before it writes its own, and creates to-Foreign,
// to-Foreign-Foreign Link and to-VPN every time, and the two Domestic tables
// only when it is given a Domestic link, which is all it takes to tell which
// classes have a link.
func ExitClassesScript(domesticEnabled bool) string {
	tables := map[string]bool{"main": true, "to-Foreign": true, "to-Foreign-Foreign Link": true, "to-VPN": true}
	if domesticEnabled {
		tables["to-Domestic"] = true
		tables["to-Domestic-Domestic Link"] = true
	}

	var script strings.Builder
	// The wizard leaves the containers bridge's addresses in place, so this one
	// may be there already. A router with no bridge runs no plugins either.
	fmt.Fprintf(&script, ":if ([:len [/interface bridge find where name=%q]] > 0 && [:len [/ip address find where address=%q interface=%q]] = 0) do={ /ip address add address=%q interface=%q comment=%q }\n",
		pluginContainersBridge, exitClassGateway, pluginContainersBridge, exitClassGateway, pluginContainersBridge, exitClassGatewayID)
	script.WriteString("/routing rule\n")
	for _, rule := range exitClassRules(func(table string) bool { return tables[table] }) {
		script.WriteString(rule.rsc() + "\n")
	}
	return script.String()
}

// isPanelContainer reports whether name is the panel's own container or its update container, which are
// no plugins: setting a property on the panel's container restarts the panel.
func isPanelContainer(name string) bool {
	return name == common.AppContainerName || name == common.AppUpdateContainerName
}

// installedPluginNames lists the containers on the router, a plugin being
// installed as a container named after its id. A router without the container
// package, or with containers switched off, has none.
func installedPluginNames(client *routeros.Client) ([]string, error) {
	installed, err := client.IsPackageInstalled("container")
	if err != nil || !installed {
		return nil, err
	}
	enabled, err := client.IsDeviceModeFeatureEnabled("container")
	if err != nil || !enabled {
		return nil, err
	}
	containers, err := client.ListContainers()
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(containers))
	for i := range containers {
		if pluginIDPattern.MatchString(containers[i].Name) && !isPanelContainer(containers[i].Name) {
			names = append(names, containers[i].Name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// RunPostWizard runs the post-wizard script of each installed plugin that
// has one. The wizard has just removed every script and scheduler on the
// router, so this is what brings back the ones a plugin keeps there. The
// scripts run in the background on the router, one after another here. A
// failing one does not stop the rest; what failed is returned.
func RunPostWizard(client *routeros.Client) []error {
	names, err := installedPluginNames(client)
	if err != nil {
		return []error{fmt.Errorf("failed to list the installed plugins: %w", err)}
	}

	var errs []error
	for _, name := range names {
		if err := runPluginPostWizard(context.Background(), client, name, false); err != nil {
			errs = append(errs, fmt.Errorf("post-wizard script of %s: %w", name, err))
		}
	}
	return errs
}

// runPluginPostWizard holds the plugin while it reads and sends its script, so
// an uninstall can't remove the script in between and have it run for a plugin
// that is gone. A plugin busy installing, updating or uninstalling is skipped. With wait the script is
// waited for until it has run to its end; without it, it is left running on the router.
func runPluginPostWizard(ctx context.Context, client *routeros.Client, name string, wait bool) error {
	release, err := pluginLifecycles.acquire(name, pluginLifecycleOpPostWizard)
	if err != nil {
		return fmt.Errorf("skipped: %w", err)
	}
	defer release()

	file := pluginStateDir(client, name) + "/" + pluginStatePostWizard
	exists, err := client.FileExists(file)
	if err != nil {
		return fmt.Errorf("failed to look for it: %w", err)
	}
	if !exists {
		return nil
	}
	script, err := client.GetFileContents(file, 0)
	if err != nil {
		return fmt.Errorf("failed to read it: %w", err)
	}
	if strings.TrimSpace(script) == "" {
		return nil
	}
	if wait {
		return runScriptAndWait(ctx, client, name, script)
	}
	return client.ExecuteScriptString(script)
}

// RepairInstalled brings the router side of every plugin that is installed
// back: its veth's place on the containers bridge, the exit classes and, when the plugin's manifest has a repair
// script, that script, otherwise its pre-install script and the post-wizard script it keeps on the router. It installs nothing: a plugin whose container is gone is left alone. A
// failing plugin does not stop the rest; what failed is returned.
func RepairInstalled(ctx context.Context, client *routeros.Client) []error {
	names, err := installedPluginNames(client)
	if err != nil {
		return []error{fmt.Errorf("failed to list the installed plugins: %w", err)}
	}

	var errs []error
	for _, name := range names {
		errs = append(errs, repairPlugin(ctx, client, name)...)
	}
	return errs
}

func repairPlugin(ctx context.Context, client *routeros.Client, name string) []error {
	var errs []error
	manifest, err := fetchRepairManifest(ctx, name)
	if err != nil {
		errs = append(errs, fmt.Errorf("manifest of %s: %w", name, err))
	}

	if manifest != nil && manifest.Scripts.Repair != "" {
		if err := repairPluginNetwork(client, name); err != nil {
			errs = append(errs, fmt.Errorf("network of %s: %w", name, err))
		}
		if err := runManifestScript(ctx, client, name, manifest, manifest.Scripts.Repair); err != nil {
			errs = append(errs, fmt.Errorf("repair script of %s: %w", name, err))
		}
	} else {
		if manifest != nil && manifest.Scripts.PreInstall != "" {
			if err := runManifestScript(ctx, client, name, manifest, manifest.Scripts.PreInstall); err != nil {
				errs = append(errs, fmt.Errorf("pre-install script of %s: %w", name, err))
			}
		}
		if err := repairPluginNetwork(client, name); err != nil {
			errs = append(errs, fmt.Errorf("network of %s: %w", name, err))
		}
		if err := runPluginPostWizard(ctx, client, name, true); err != nil {
			errs = append(errs, fmt.Errorf("post-wizard script of %s: %w", name, err))
		}
	}

	if len(errs) == 0 {
		if err := setNeedsRepair(client, name, false); err != nil {
			errs = append(errs, fmt.Errorf("repair flag of %s: %w", name, err))
		}
	}
	return errs
}

// MarkNeedsRepair sets the NEEDS_REPAIR variable on the container of every
// installed plugin, for the wizard and a reconfiguration to say that what the
// plugins keep on the router is gone. A successful repair removes it. Setting
// a property of a running container restarts it. A failing plugin does not
// stop the rest; what failed is returned.
func MarkNeedsRepair(client *routeros.Client) []error {
	names, err := installedPluginNames(client)
	if err != nil {
		return []error{fmt.Errorf("failed to list the installed plugins: %w", err)}
	}

	var errs []error
	for _, name := range names {
		if err := setNeedsRepair(client, name, true); err != nil {
			errs = append(errs, fmt.Errorf("repair flag of %s: %w", name, err))
		}
	}
	return errs
}

func setNeedsRepair(client *routeros.Client, name string, needed bool) error {
	if isPanelContainer(name) {
		return fmt.Errorf("%s is the panel, not a plugin", name)
	}
	release, err := pluginLifecycles.acquire(name, pluginLifecycleOpRepair)
	if err != nil {
		return fmt.Errorf("skipped: %w", err)
	}
	defer release()

	container, err := client.GetContainer(name)
	if err != nil {
		return err
	}
	env := envToMap(container.Env)
	if _, set := env[pluginNeedsRepairEnv]; set == needed {
		return nil
	}
	if needed {
		env[pluginNeedsRepairEnv] = "true"
	} else {
		delete(env, pluginNeedsRepairEnv)
	}
	return client.EditContainer(name, map[string]string{"env": joinEnvPairs(env)})
}

// repairPluginNetwork puts the container's veth back on the containers bridge
// and sets up the exit classes when the veth is in their network. The veth
// itself must be there: what it was made with is in the plugin's manifest, and
// repairing does not fetch one.
func repairPluginNetwork(client *routeros.Client, name string) error {
	release, err := pluginLifecycles.acquire(name, pluginLifecycleOpRepair)
	if err != nil {
		return fmt.Errorf("skipped: %w", err)
	}
	defer release()

	container, err := client.GetContainer(name)
	if err != nil {
		return err
	}
	if container.Interface == "" {
		return nil
	}
	veth, err := client.GetVethInterface(container.Interface)
	if err != nil {
		return fmt.Errorf("%w; install the plugin again", err)
	}

	onBridge, err := client.BridgeMemberExists(pluginContainersBridge, veth.Name)
	if err != nil {
		return fmt.Errorf("failed to check %s bridge membership: %w", pluginContainersBridge, err)
	}
	if !onBridge {
		if err := client.AddBridgeMember(pluginContainersBridge, veth.Name, name); err != nil {
			return fmt.Errorf("failed to add %s to the %s bridge: %w", veth.Name, pluginContainersBridge, err)
		}
	}

	if splitAddresses(strings.Split(veth.Address, ",")).usesExitClasses() {
		if err := ensureExitClasses(client); err != nil {
			return fmt.Errorf("failed to set up the containers' exit classes: %w", err)
		}
	}
	return nil
}

func fetchRepairManifest(parent context.Context, name string) (*Manifest, error) {
	ctx, cancel := context.WithTimeout(parent, pluginRepairFetchTimeout)
	defer cancel()
	return fetchInstallManifest(ctx, name)
}

// runManifestScript runs one of the plugin's scripts as the registry has it now, with the settings'
// defaults, as an update does with the manifest, and waits for it to end. The router does not keep
// these scripts, so the registry must be reachable.
func runManifestScript(parent context.Context, client *routeros.Client, name string, manifest *Manifest, scriptPath string) error {
	release, err := pluginLifecycles.acquire(name, pluginLifecycleOpRepair)
	if err != nil {
		return fmt.Errorf("skipped: %w", err)
	}
	defer release()

	script, err := fetchManifestScript(parent, name, manifest, scriptPath)
	if err != nil || strings.TrimSpace(script) == "" {
		return err
	}
	return runScriptAndWait(parent, client, name, script)
}

func fetchManifestScript(parent context.Context, name string, manifest *Manifest, scriptPath string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, pluginRepairFetchTimeout)
	defer cancel()

	settings := map[string]string{}
	if manifest.SettingsSchema != "" {
		schema, err := fetchPluginSettings(ctx, name, manifest.SettingsSchema)
		if err != nil {
			return "", fmt.Errorf("failed to fetch the settings schema: %w", err)
		}
		if settings, err = settingsDefaults(schema); err != nil {
			return "", fmt.Errorf("failed to resolve the settings defaults: %w", err)
		}
	}

	script, err := fetchPluginScript(ctx, name, scriptPath)
	if err != nil {
		return "", fmt.Errorf("failed to fetch %s: %w", scriptPath, err)
	}
	return resolveSettingsPlaceholders(script, settings), nil
}
