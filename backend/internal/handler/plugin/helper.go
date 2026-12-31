package plugin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"

	"nasnet-panel/internal/buildinfo"
	"nasnet-panel/internal/db"
	"nasnet-panel/internal/handler/common"
	"nasnet-panel/internal/notify"
	"nasnet-panel/internal/pluginapi"
	"nasnet-panel/pkg/routeros"
	"nasnet-panel/pkg/utils"
)

func uninstallPlugin(c echo.Context, client *routeros.Client, name string, keepData *bool) error {
	ctx := c.Request().Context()

	registry, err := getCachedPluginRegistry(ctx)
	if err != nil {
		return common.ErrorResponse(c, http.StatusBadGateway, "Failed to fetch plugin registry", err)
	}
	if !registryHasPlugin(registry, name) {
		return common.ErrorResponse(c, http.StatusNotFound, "Plugin not found in registry",
			fmt.Errorf("no plugin with id %s in the registry", name))
	}

	container, err := client.GetContainer(name)
	if err != nil {
		return common.ErrorResponse(c, http.StatusNotFound, "Plugin is not installed", err)
	}

	manifest, err := fetchPluginManifest(ctx, name)
	if err != nil {
		return common.ErrorResponse(c, http.StatusBadGateway, "Failed to fetch plugin manifest", err)
	}

	warnings := []string{}

	revoked, err := revokePluginAccess(ctx, client, name)
	if err != nil {
		if revoked != nil || envKeySet(container.Env)[pluginapi.EnvPanelToken] {
			return common.ErrorResponse(c, http.StatusInternalServerError, "Failed to revoke the plugin's access to the panel", err)
		}
		log.Printf("[plugin-uninstall %s] failed to check for a token to revoke: %v", name, err)
	}

	if manifest.Scripts.PreUninstall != "" {
		settingsValues := map[string]string{}
		var settingsErr error
		if manifest.SettingsSchema != "" {
			var settingsSchema *SettingsSchema
			if settingsSchema, settingsErr = fetchPluginSettings(ctx, name, manifest.SettingsSchema); settingsErr == nil {
				settingsValues, settingsErr = settingsDefaults(settingsSchema)
			}
		}
		if settingsErr != nil {
			warnings = append(warnings, "pre-uninstall script skipped, failed to resolve plugin settings: "+settingsErr.Error())
			log.Printf("[plugin-uninstall %s] failed to resolve settings for pre-uninstall script: %v", name, settingsErr)
		} else if err := runPluginScript(ctx, client, name, manifest.Scripts.PreUninstall, settingsValues); err != nil {
			warnings = append(warnings, "pre-uninstall script failed: "+err.Error())
			log.Printf("[plugin-uninstall %s] pre-uninstall script failed: %v", name, err)
		}
	}

	if err := client.StopContainer(name); err != nil {
		log.Printf("[plugin-uninstall %s] failed to stop container: %v", name, err)
		if container.Running || container.Healthy {
			warnings = append(warnings, "failed to stop container: "+err.Error())
		}
	}

	time.Sleep(pluginUninstallStopDelay)

	if err := client.RemoveContainer(name); err != nil {
		if err := restorePluginAccess(ctx, client, revoked); err != nil {
			log.Printf("[plugin-uninstall %s] failed to give back its access to the panel: %v", name, err)
		}
		return common.ErrorResponse(c, http.StatusInternalServerError, "Failed to remove plugin container", err)
	}

	if err := removePluginState(client, name); err != nil {
		warnings = append(warnings, "failed to remove the plugin's saved post-wizard script: "+err.Error())
		log.Printf("[plugin-uninstall %s] failed to remove its saved state: %v", name, err)
	}

	removedLists := make([]string, 0, len(manifest.Container.Mounts))
	seen := make(map[string]bool, len(manifest.Container.Mounts))
	for i := range manifest.Container.Mounts {
		listName := strings.TrimSpace(manifest.Container.Mounts[i].Name)
		if listName == "" || seen[listName] {
			continue
		}
		seen[listName] = true

		if err := client.RemoveContainerMount(listName); err != nil {
			warnings = append(warnings, "failed to remove mount list "+listName+": "+err.Error())
			log.Printf("[plugin-uninstall %s] failed to remove mount list %s: %v", name, listName, err)
			continue
		}
		removedLists = append(removedLists, listName)
	}

	removedVolumeDir := ""
	if !keepPluginData(manifest, keepData) {
		removedVolumeDir, err = removePluginVolumeDir(client, name)
		if err != nil {
			warnings = append(warnings, "failed to remove plugin volume directory: "+err.Error())
			log.Printf("[plugin-uninstall %s] failed to remove volume directory: %v", name, err)
		}
	}

	removedInterface := strings.TrimSpace(manifest.Container.Interface.Name)
	if removedInterface != "" {
		if err := client.RemoveBridgeMember(pluginContainersBridge, removedInterface); err != nil {
			warnings = append(warnings, "failed to remove veth interface from "+pluginContainersBridge+" bridge: "+err.Error())
			log.Printf("[plugin-uninstall %s] failed to remove bridge member: %v", name, err)
		}

		if err := client.RemoveVethInterface(removedInterface); err != nil {
			warnings = append(warnings, "failed to remove veth interface "+removedInterface+": "+err.Error())
			log.Printf("[plugin-uninstall %s] failed to remove veth interface %s: %v", name, removedInterface, err)
			removedInterface = ""
		}
	}

	message := "Plugin uninstalled"
	if len(warnings) > 0 {
		message = "Plugin uninstalled with warnings"
	}

	return common.SuccessResponse(c, http.StatusOK, message, UninstallPluginResponse{
		ID:         name,
		MountLists: removedLists,
		VolumeDir:  removedVolumeDir,
		Interface:  removedInterface,
		Warnings:   warnings,
	})
}

func catalogURL(override string) string {
	if u := strings.TrimRight(strings.TrimSpace(override), "/"); u != "" {
		return u
	}
	return "https://raw.githubusercontent.com/nasnet-community/nasnet-panel-plugins/main"
}

func iconURL(override string) string {
	if u := strings.TrimRight(strings.TrimSpace(override), "/"); u != "" {
		return u
	}
	return "https://raw.githubusercontent.com/nasnet-community/nasnet-panel-plugins/refs/heads/main/plugins"
}

func cachePluginRegistry(registry *Registry) {
	pluginRegistryCacheMu.Lock()
	defer pluginRegistryCacheMu.Unlock()
	pluginRegistryCache = registry
}

func cachedPluginRegistry() *Registry {
	pluginRegistryCacheMu.RLock()
	defer pluginRegistryCacheMu.RUnlock()
	return pluginRegistryCache
}

func getCachedPluginRegistry(ctx context.Context) (*Registry, error) {
	if registry := cachedPluginRegistry(); registry != nil {
		return registry, nil
	}

	registry, err := fetchPluginRegistry(ctx)
	if err != nil {
		return nil, err
	}
	cachePluginRegistry(registry)
	return registry, nil
}

func (t *InstallTask) set(phase InstallPhase, message string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.phase = phase
	t.message = message
}

func (t *InstallTask) setContainer(containerID, iface string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.containerID = containerID
	t.iface = iface
}

func (t *InstallTask) terminal() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.phase == pluginInstallPhaseDone || t.phase == pluginInstallPhaseError
}

func (t *InstallTask) snapshot() InstallStatusResponse {
	t.mu.RLock()
	defer t.mu.RUnlock()

	return InstallStatusResponse{
		PluginID:    t.pluginID,
		Phase:       string(t.phase),
		Message:     t.message,
		StartedAt:   t.startedAt.Format(time.RFC3339),
		ContainerID: t.containerID,
		Interface:   t.iface,
	}
}

func (p *InstallPool) activeLocked(pluginID string) bool {
	task := p.tasks[pluginID]
	return task != nil && !task.terminal()
}

func (p *InstallPool) start(pluginID string) (*InstallTask, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.activeLocked(pluginID) {
		return nil, fmt.Errorf("plugin %s is already being installed", pluginID)
	}

	task := &InstallTask{
		pluginID:  pluginID,
		phase:     pluginInstallPhasePreparing,
		message:   "starting install",
		startedAt: time.Now(),
	}
	p.tasks[pluginID] = task
	return task, nil
}

func (t *UpdateTask) set(phase UpdatePhase, message string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.phase = phase
	t.message = message
}

func (t *UpdateTask) setVersion(version string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.version = version
}

func (t *UpdateTask) terminal() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.phase == pluginUpdatePhaseDone || t.phase == pluginUpdatePhaseError || t.phase == pluginUpdatePhaseUnconfirmed
}

func (t *UpdateTask) snapshot() UpdateStatusResponse {
	t.mu.RLock()
	defer t.mu.RUnlock()

	return UpdateStatusResponse{
		PluginID:  t.pluginID,
		Phase:     string(t.phase),
		Message:   t.message,
		StartedAt: t.startedAt.Format(time.RFC3339),
		Version:   t.version,
	}
}

func (p *UpdatePool) activeLocked(pluginID string) bool {
	task := p.tasks[pluginID]
	return task != nil && !task.terminal()
}

func (p *UpdatePool) start(pluginID string) (*UpdateTask, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.activeLocked(pluginID) {
		return nil, fmt.Errorf("plugin %s is already being updated", pluginID)
	}

	task := &UpdateTask{
		pluginID:  pluginID,
		phase:     pluginUpdatePhaseCheckingVersion,
		message:   "checking for update",
		startedAt: time.Now(),
	}
	p.tasks[pluginID] = task
	return task, nil
}

func (t *RepairTask) finish(phase RepairPhase, message string, errs []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.phase = phase
	t.message = message
	t.errors = errs
}

func (t *RepairTask) snapshot() RepairStatusResponse {
	t.mu.RLock()
	defer t.mu.RUnlock()

	return RepairStatusResponse{
		PluginID:  t.pluginID,
		Phase:     string(t.phase),
		Message:   t.message,
		StartedAt: t.startedAt.Format(time.RFC3339),
		Errors:    append([]string(nil), t.errors...),
	}
}

func (p *RepairPool) start(pluginID string) (*RepairTask, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if task := p.tasks[pluginID]; task != nil && task.snapshot().Phase == string(pluginRepairPhaseRunning) {
		return nil, fmt.Errorf("plugin %s is already being repaired", pluginID)
	}

	task := &RepairTask{
		pluginID:  pluginID,
		phase:     pluginRepairPhaseRunning,
		message:   "repairing the plugin",
		startedAt: time.Now(),
	}
	p.tasks[pluginID] = task
	return task, nil
}

func repairPluginAsync(client *routeros.Client, task *RepairTask) {
	errs := repairPlugin(context.Background(), client, task.pluginID)
	if len(errs) == 0 {
		task.finish(pluginRepairPhaseDone, "plugin repaired", nil)
		return
	}

	messages := make([]string, len(errs))
	for i := range errs {
		messages[i] = errs[i].Error()
		log.Printf("[plugin-repair %s] %v", task.pluginID, errs[i])
	}
	task.finish(pluginRepairPhaseError, "plugin repaired with errors", messages)
}

func (l *Lifecycle) acquire(pluginID string, op LifecycleOp) (func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if existing, ok := l.busy[pluginID]; ok {
		return nil, fmt.Errorf("plugin %s is currently being %s", pluginID, existing)
	}

	l.busy[pluginID] = op
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.busy, pluginID)
	}, nil
}

func installPluginAsync(client *routeros.Client, task *InstallTask) {
	pluginID := task.pluginID
	ctx := context.Background()

	manifest, err := fetchInstallManifest(ctx, pluginID)
	if err != nil {
		task.set(pluginInstallPhaseError, "failed to fetch plugin manifest: "+err.Error())
		log.Printf("[plugin-install %s] failed to fetch manifest: %v", pluginID, err)
		return
	}

	resources, err := client.GetResourceInfo()
	if err != nil {
		task.set(pluginInstallPhaseError, "failed to check router architecture: "+err.Error())
		log.Printf("[plugin-install %s] failed to get resource info: %v", pluginID, err)
		return
	}
	if !supportsArchitecture(manifest.Architectures, resources.Architecture) {
		task.set(pluginInstallPhaseError, fmt.Sprintf("router architecture %s not supported (plugin supports %s)",
			resources.Architecture, strings.Join(manifest.Architectures, ", ")))
		return
	}
	if err := checkMinRouterOS(manifest.MinRouterOS, resources.Version); err != nil {
		task.set(pluginInstallPhaseError, err.Error())
		log.Printf("[plugin-install %s] %v", pluginID, err)
		return
	}

	containerOpts, err := parseContainerOptions(manifest.Container)
	if err != nil {
		task.set(pluginInstallPhaseError, "plugin manifest has an invalid container setting: "+err.Error())
		log.Printf("[plugin-install %s] invalid container settings: %v", pluginID, err)
		return
	}
	containerOpts, dropped := containerOpts.forRouterOS(resources.Version)
	if len(dropped) > 0 {
		log.Printf("[plugin-install %s] RouterOS %s has no %s: left out", pluginID, resources.Version, strings.Join(dropped, ", "))
	}

	iface := manifest.Container.Interface
	if iface.Name == "" {
		task.set(pluginInstallPhaseError, "plugin manifest is missing a container interface name")
		return
	}

	settingsValues := map[string]string{}
	if manifest.SettingsSchema != "" {
		settingsSchema, err := fetchPluginSettings(ctx, pluginID, manifest.SettingsSchema)
		if err != nil {
			task.set(pluginInstallPhaseError, "failed to fetch plugin settings schema: "+err.Error())
			log.Printf("[plugin-install %s] failed to fetch settings: %v", pluginID, err)
			return
		}
		settingsValues, err = settingsDefaults(settingsSchema)
		if err != nil {
			task.set(pluginInstallPhaseError, "failed to resolve plugin settings defaults: "+err.Error())
			log.Printf("[plugin-install %s] failed to resolve settings defaults: %v", pluginID, err)
			return
		}
	}

	postWizardScript := ""
	if manifest.Scripts.PostWizard != "" {
		script, err := fetchPluginScript(ctx, pluginID, manifest.Scripts.PostWizard)
		if err != nil {
			task.set(pluginInstallPhaseError, "failed to fetch post-wizard script: "+err.Error())
			log.Printf("[plugin-install %s] failed to fetch post-wizard script: %v", pluginID, err)
			return
		}
		postWizardScript = resolveSettingsPlaceholders(script, settingsValues)
	}

	task.set(pluginInstallPhaseCreatingInterface, "creating veth interface "+iface.Name)
	if _, err := client.GetInterface(iface.Name); err != nil {
		if _, err := client.AddVethInterface(routeros.VethConfig{
			Name:    iface.Name,
			Address: iface.Address.RouterOS(),
			Gateway: iface.Gateway,
		}); err != nil {
			task.set(pluginInstallPhaseError, "failed to create veth interface: "+err.Error())
			log.Printf("[plugin-install %s] failed to create veth interface: %v", pluginID, err)
			return
		}
	}

	onBridge, err := client.BridgeMemberExists(pluginContainersBridge, iface.Name)
	if err != nil {
		task.set(pluginInstallPhaseError, "failed to check "+pluginContainersBridge+" bridge membership: "+err.Error())
		log.Printf("[plugin-install %s] failed to check bridge membership: %v", pluginID, err)
		return
	}
	if !onBridge {
		if err := client.AddBridgeMember(pluginContainersBridge, iface.Name, pluginID); err != nil {
			task.set(pluginInstallPhaseError, "failed to add veth interface to "+pluginContainersBridge+" bridge: "+err.Error())
			log.Printf("[plugin-install %s] failed to add veth interface to bridge: %v", pluginID, err)
			return
		}
	}

	if iface.Address.usesExitClasses() {
		task.set(pluginInstallPhaseCreatingInterface, "setting up the containers' exit classes")
		if err := ensureExitClasses(client); err != nil {
			task.set(pluginInstallPhaseError, "failed to set up the containers' exit classes: "+err.Error())
			log.Printf("[plugin-install %s] failed to set up the exit classes: %v", pluginID, err)
			return
		}
	}
	if err := savePluginPostWizard(client, pluginID, postWizardScript); err != nil {
		task.set(pluginInstallPhaseError, "failed to keep the post-wizard script on the router: "+err.Error())
		log.Printf("[plugin-install %s] failed to save the post-wizard script: %v", pluginID, err)
		return
	}

	task.set(pluginInstallPhaseCreatingMounts, "creating container mounts")
	mountListNames := make([]string, 0, len(manifest.Container.Mounts))
	for _, mount := range manifest.Container.Mounts {
		name := strings.TrimSpace(mount.Name)
		if name == "" {
			continue
		}
		exists, err := client.ContainerMountExists(name)
		if err != nil {
			task.set(pluginInstallPhaseError, "failed to check container mount "+name+": "+err.Error())
			log.Printf("[plugin-install %s] failed to check mount %s: %v", pluginID, name, err)
			return
		}
		if !exists {
			volumeDir, err := preparePluginVolumeDir(client, pluginID, mount.Src)
			if err != nil {
				task.set(pluginInstallPhaseError, "failed to prepare container volume directory for mount "+name+": "+err.Error())
				log.Printf("[plugin-install %s] failed to prepare volume dir for mount %s: %v", pluginID, name, err)
				return
			}
			if _, err := client.AddContainerMount(name, volumeDir, mount.Dst); err != nil {
				task.set(pluginInstallPhaseError, "failed to create container mount "+name+": "+err.Error())
				log.Printf("[plugin-install %s] failed to create mount %s: %v", pluginID, name, err)
				return
			}
		}
		mountListNames = append(mountListNames, name)
	}

	if manifest.Scripts.PreInstall != "" {
		task.set(pluginInstallPhaseRunningPreInstall, "running pre-install script")
		if err := runPluginScript(ctx, client, pluginID, manifest.Scripts.PreInstall, settingsValues); err != nil {
			task.set(pluginInstallPhaseError, "pre-install script failed: "+err.Error())
			log.Printf("[plugin-install %s] pre-install script failed: %v", pluginID, err)
			return
		}
	}

	task.set(pluginInstallPhaseCreatingContainer, "creating container "+pluginID)
	rootDir, err := PreparePluginRootDir(client, pluginID)
	if err != nil {
		task.set(pluginInstallPhaseError, "failed to prepare plugin container directory: "+err.Error())
		log.Printf("[plugin-install %s] failed to prepare root dir: %v", pluginID, err)
		return
	}
	env := resolveEnvPlaceholders(manifest.Container.Env, settingsValues)
	if err := setPanelAccess(ctx, client, pluginID, manifest, env); err != nil {
		task.set(pluginInstallPhaseError, "failed to give the plugin access to the panel: "+err.Error())
		log.Printf("[plugin-install %s] failed to set up its token: %v", pluginID, err)
		return
	}
	containerID, err := client.AddContainer(routeros.ContainerConfig{
		Name:        pluginID,
		Interface:   iface.Name,
		RootDir:     rootDir,
		RemoteImage: manifest.Container.Image,
		Env:         joinEnvPairs(env),
		MountLists:  strings.Join(mountListNames, ","),
		MemoryHigh:  containerOpts.MemoryHigh,
		MemoryMax:   containerOpts.MemoryMax,
		CPUList:     containerOpts.CPUList,
		User:        containerOpts.User,
		Devices:     containerOpts.Devices,
		Logging:     true,
		StartOnBoot: true,
		Comment:     manifest.Version,

		AutoRestartInterval: containerOpts.AutoRestartInterval,
	})
	if err != nil {
		task.set(pluginInstallPhaseError, "failed to create plugin container: "+err.Error())
		log.Printf("[plugin-install %s] failed to create container: %v", pluginID, err)
		if err := dropUnusedAccess(ctx, client, pluginID); err != nil {
			log.Printf("[plugin-install %s] failed to revoke its unused token: %v", pluginID, err)
		}
		return
	}
	task.setContainer(containerID, iface.Name)

	task.set(pluginInstallPhasePulling, "pulling "+manifest.Container.Image)

	deadline := time.Now().Add(pluginInstallTimeout)
	for time.Now().Before(deadline) {
		time.Sleep(pluginInstallPollInterval)

		info, err := client.GetContainer(pluginID)
		if err != nil {
			task.set(pluginInstallPhaseError, "lost track of container during pull: "+err.Error())
			log.Printf("[plugin-install %s] failed to poll container: %v", pluginID, err)
			return
		}

		if info.DownloadExtractFailed {
			msg := info.About
			if msg == "" {
				msg = "image pull failed"
			}
			task.set(pluginInstallPhaseError, msg)
			log.Printf("[plugin-install %s] pull failed: %s", pluginID, msg)
			return
		}

		if info.DownloadingExtracting {
			task.set(pluginInstallPhasePulling, "pulling "+info.RemoteImage)
			continue
		}

		startPluginContainer(ctx, client, task, pluginID, manifest.Scripts.PostInstall, settingsValues)
		return
	}

	task.set(pluginInstallPhaseError, "timed out waiting for image pull to finish")
}

func startPluginContainer(ctx context.Context, client *routeros.Client, task *InstallTask, pluginID, postInstallScript string, settingsValues map[string]string) {
	task.set(pluginInstallPhaseStartingContainer, "starting container "+pluginID)
	if err := client.StartContainer(pluginID); err != nil {
		task.set(pluginInstallPhaseError, "failed to start container: "+err.Error())
		log.Printf("[plugin-install %s] failed to start container: %v", pluginID, err)
		return
	}

	deadline := time.Now().Add(pluginInstallTimeout)
	for {
		info, err := client.GetContainer(pluginID)
		if err != nil {
			task.set(pluginInstallPhaseError, "lost track of container while starting: "+err.Error())
			log.Printf("[plugin-install %s] failed to poll container while starting: %v", pluginID, err)
			return
		}
		if info.Running || info.Healthy {
			break
		}
		if !time.Now().Before(deadline) {
			task.set(pluginInstallPhaseError, "timed out waiting for container to start")
			return
		}
		time.Sleep(pluginInstallPollInterval)
	}

	if postInstallScript != "" {
		task.set(pluginInstallPhaseRunningPostInstall, "running post-install script")
		if err := runPluginScript(ctx, client, pluginID, postInstallScript, settingsValues); err != nil {
			task.set(pluginInstallPhaseError, "post-install script failed: "+err.Error())
			log.Printf("[plugin-install %s] post-install script failed: %v", pluginID, err)
			return
		}
	}

	task.set(pluginInstallPhaseDone, "plugin installed")
}

func updatePluginAsync(client *routeros.Client, task *UpdateTask, manifest *Manifest) {
	pluginID := task.pluginID
	ctx := context.Background()
	task.setVersion(manifest.Version)

	before, err := client.GetContainer(pluginID)
	if err != nil {
		task.set(pluginUpdatePhaseError, "failed to inspect container before repull: "+err.Error())
		log.Printf("[plugin-update %s] failed to get container: %v", pluginID, err)
		return
	}
	previousImageID := before.ImageID

	if before.Running || before.Healthy {
		task.set(pluginUpdatePhaseStoppingContainer, "stopping container "+pluginID)
		if err := client.StopContainer(pluginID); err != nil {
			task.set(pluginUpdatePhaseError, "failed to stop container: "+err.Error())
			log.Printf("[plugin-update %s] failed to stop container: %v", pluginID, err)
			return
		}

		stopDeadline := time.Now().Add(pluginInstallTimeout)
		for {
			info, err := client.GetContainer(pluginID)
			if err != nil {
				task.set(pluginUpdatePhaseError, "lost track of container while stopping: "+err.Error())
				log.Printf("[plugin-update %s] failed to poll container while stopping: %v", pluginID, err)
				return
			}
			if info.Stopped {
				break
			}
			if !time.Now().Before(stopDeadline) {
				task.set(pluginUpdatePhaseError, "timed out waiting for container to stop")
				return
			}
			time.Sleep(pluginInstallPollInterval)
		}
	}

	task.set(pluginUpdatePhaseRepulling, "repulling "+manifest.Container.Image)
	if err := client.RepullContainer(pluginID, manifest.Container.Image, ""); err != nil {
		task.set(pluginUpdatePhaseError, "failed to repull plugin image: "+err.Error())
		log.Printf("[plugin-update %s] failed to repull image: %v", pluginID, err)
		return
	}

	var settledAt time.Time

	deadline := time.Now().Add(pluginInstallTimeout)
	for time.Now().Before(deadline) {
		time.Sleep(pluginInstallPollInterval)

		info, err := client.GetContainer(pluginID)
		if err != nil {
			task.set(pluginUpdatePhaseError, "lost track of container during repull: "+err.Error())
			log.Printf("[plugin-update %s] failed to poll container: %v", pluginID, err)
			return
		}

		if info.DownloadExtractFailed {
			msg := info.About
			if msg == "" {
				msg = "image repull failed"
			}
			task.set(pluginUpdatePhaseError, msg)
			log.Printf("[plugin-update %s] repull failed: %s", pluginID, msg)
			return
		}

		if info.DownloadingExtracting {
			task.set(pluginUpdatePhaseRepulling, "repulling "+info.RemoteImage)
			continue
		}

		if !info.Stopped {
			continue
		}

		imageChanged := info.ImageID != previousImageID || info.ConfigJSON != before.ConfigJSON
		if !imageChanged {
			if settledAt.IsZero() {
				settledAt = time.Now()
			}
			if time.Since(settledAt) < pluginUpdateImageChangeGrace {
				continue
			}
		}

		task.set(pluginUpdatePhaseRepulling, "bringing the router up to date for "+pluginID)
		if err := applyManifestOnUpdate(ctx, client, pluginID, manifest); err != nil {
			task.set(pluginUpdatePhaseError, "failed to bring the router up to date: "+err.Error())
			log.Printf("[plugin-update %s] failed to apply the new manifest: %v", pluginID, err)
			if errors.Is(err, errPanelAccess) {
				if err := client.StartContainer(pluginID); err != nil {
					log.Printf("[plugin-update %s] failed to start container again: %v", pluginID, err)
				}
			}
			return
		}

		var recordErr error
		if imageChanged {
			task.set(pluginUpdatePhaseUpdatingComment, "recording updated version")
			recordErr = client.EditContainer(pluginID, map[string]string{"comment": manifest.Version})
		}

		task.set(pluginUpdatePhaseStartingContainer, "starting container "+pluginID)
		if err := client.StartContainer(pluginID); err != nil {
			task.set(pluginUpdatePhaseError, "failed to start container: "+err.Error())
			log.Printf("[plugin-update %s] failed to start container: %v", pluginID, err)
			return
		}

		if !imageChanged {
			task.set(pluginUpdatePhaseUnconfirmed,
				"container restarted but could not confirm the image changed; version not recorded")
			log.Printf("[plugin-update %s] repull settled without a confirmed image change after %s; container restarted, comment left untouched",
				pluginID, pluginUpdateImageChangeGrace)
			return
		}

		if recordErr != nil {
			task.set(pluginUpdatePhaseError, "failed to record updated version: "+recordErr.Error())
			log.Printf("[plugin-update %s] failed to update container comment: %v", pluginID, recordErr)
			return
		}

		task.set(pluginUpdatePhaseDone, "plugin updated")
		return
	}

	task.set(pluginUpdatePhaseError, "timed out waiting for image repull to finish")
}

func fetchPluginJSON(ctx context.Context, url string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := pluginHTTPClient.Do(req)
	if err != nil {
		return err
	}
	if resp == nil {
		return fmt.Errorf("empty response fetching %s", url)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %d", url, resp.StatusCode)
	}

	return json.NewDecoder(resp.Body).Decode(target)
}

func pluginStoragePrefix(client *routeros.Client) string {
	panel, err := client.GetContainer(common.AppContainerName)
	if err != nil {
		return ""
	}
	rootDir := strings.TrimPrefix(panel.RootDir, "/")
	if idx := strings.Index(rootDir, routeros.NasnetPanelDir+"/containers/"); idx >= 0 {
		return rootDir[:idx]
	}
	return ""
}

func preparePluginVolumeDir(client *routeros.Client, pluginID, src string) (string, error) {
	dir := pluginStoragePrefix(client) + routeros.NasnetPanelDir
	dirs := []string{dir}
	for _, segment := range append([]string{"container-volumes", pluginID}, strings.Split(strings.Trim(src, "/"), "/")...) {
		if segment == "" || segment == "." {
			continue
		}
		if segment == ".." {
			return "", fmt.Errorf("mount path %q must not contain \"..\"", src)
		}
		dir += "/" + segment
		dirs = append(dirs, dir)
	}

	for _, d := range dirs {
		if err := client.EnsureDir(d); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func removePluginVolumeDir(client *routeros.Client, pluginID string) (string, error) {
	dir := pluginStoragePrefix(client) + routeros.NasnetPanelDir + "/container-volumes/" + pluginID
	exists, err := client.FileExists(dir)
	if err != nil || !exists {
		return "", err
	}
	if err := client.DeleteFile(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// PreparePluginRootDir returns <storage>/nasnet-panel/containers/<pluginID>,
// creating its parent directories first. <storage> is the one the panel's own
// container lives on (read from its root-dir), or the router's internal
// storage when the panel container isn't found or uses a different layout.
func PreparePluginRootDir(client *routeros.Client, pluginID string) (string, error) {
	panelDir := pluginStoragePrefix(client) + routeros.NasnetPanelDir
	containersDir := panelDir + "/containers"
	for _, dir := range []string{panelDir, containersDir} {
		if err := client.EnsureDir(dir); err != nil {
			return "", err
		}
	}
	return containersDir + "/" + pluginID, nil
}

func runPluginScript(ctx context.Context, client *routeros.Client, pluginID, scriptPath string, settingsValues map[string]string) error {
	script, err := fetchPluginScript(ctx, pluginID, scriptPath)
	if err != nil {
		return fmt.Errorf("failed to fetch %s: %w", scriptPath, err)
	}

	if strings.TrimSpace(script) == "" {
		return nil
	}

	return client.ExecuteScriptString(resolveSettingsPlaceholders(script, settingsValues))
}

func runScriptAndWait(ctx context.Context, client *routeros.Client, pluginID, script string) error {
	ctx, cancel := context.WithTimeout(ctx, pluginScriptTimeout)
	defer cancel()

	variable := scriptStateVariable(pluginID)
	wrapped := fmt.Sprintf(":global %[1]s %[2]q\n:do {\n%[3]s\n} on-error={ :set %[1]s %[4]q }\n:if ($%[1]s = %[2]q) do={ :set %[1]s %[5]q }",
		variable, pluginScriptStateRunning, script, pluginScriptStateFailed, pluginScriptStateDone)

	bound, release, err := client.Bound(ctx)
	if err != nil {
		return err
	}
	releaseCurrent := func() { release() }
	defer releaseCurrent()
	defer deleteScriptVariable(ctx, client, variable)

	if err := bound.ExecuteScriptString(wrapped); err != nil {
		return cmp.Or(scriptWaitError(ctx), err)
	}

	started := time.Now()
	ticker := time.NewTicker(pluginScriptPollInterval)
	defer ticker.Stop()
	for {
		if bound == nil {
			if opened, closeBound, err := client.Bound(ctx); err == nil {
				bound, release = opened, closeBound
			}
		}
		if bound != nil {
			variables, err := bound.GetEnvironmentVariables()
			if waitErr := scriptWaitError(ctx); waitErr != nil {
				return waitErr
			}
			state, found := variables[variable]
			switch {
			case err != nil:
				release()
				bound, release = nil, func() {}
			case state == pluginScriptStateDone:
				return nil
			case state == pluginScriptStateFailed:
				return errors.New("the script failed on the router, its log says why")
			case !found && time.Since(started) > pluginScriptStartTimeout:
				return errors.New("the script did not start, it may have a syntax error")
			}
		}

		select {
		case <-ctx.Done():
			return scriptWaitError(ctx)
		case <-ticker.C:
		}
	}
}

func scriptWaitError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("the script did not finish within %s", pluginScriptTimeout)
	}
	return ctx.Err()
}

func deleteScriptVariable(parent context.Context, client *routeros.Client, variable string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), pluginScriptCleanupLimit)
	defer cancel()

	bound, release, err := client.Bound(ctx)
	if err == nil {
		defer release()
		err = bound.DeleteEnvironmentVariable(variable)
	}
	if err != nil {
		log.Printf("[plugin-repair] failed to delete the script variable %s: %v", variable, err)
	}
}

func scriptStateVariable(pluginID string) string {
	letters := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, pluginID)
	return "NasnetScript" + letters + strconv.FormatInt(time.Now().UnixNano(), 36)
}

func fetchPluginScript(ctx context.Context, id, scriptPath string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pluginFilesURL+"/"+id+"/"+scriptPath, http.NoBody)
	if err != nil {
		return "", err
	}

	resp, err := pluginHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	if resp == nil {
		return "", fmt.Errorf("empty response fetching %s", scriptPath)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s returned %d", scriptPath, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func fetchPluginRegistry(ctx context.Context) (*Registry, error) {
	var registry Registry
	if err := fetchPluginJSON(ctx, pluginRegistryURL, &registry); err != nil {
		return nil, err
	}
	return &registry, nil
}

func fetchPluginManifest(ctx context.Context, id string) (*Manifest, error) {
	var manifest Manifest
	if err := fetchPluginJSON(ctx, pluginFilesURL+"/"+id+"/manifest.json", &manifest); err != nil {
		return nil, err
	}
	return &manifest, nil
}

func fetchInstallManifest(ctx context.Context, id string) (*Manifest, error) {
	manifest, err := fetchPluginManifest(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := manifest.validate(); err != nil {
		return nil, fmt.Errorf("manifest of %s: %w", id, err)
	}
	return manifest, nil
}

func fetchPluginSettings(ctx context.Context, id, settingsSchema string) (*SettingsSchema, error) {
	var schema SettingsSchema
	if err := fetchPluginJSON(ctx, pluginFilesURL+"/"+id+"/"+settingsSchema, &schema); err != nil {
		return nil, err
	}
	return &schema, nil
}

// UnmarshalJSON allows HostPort to be given as either a JSON string or a bare
// JSON number, normalizing either form to a string.
func (p *ManifestPort) UnmarshalJSON(data []byte) error {
	type alias ManifestPort
	aux := &struct {
		HostPort json.RawMessage `json:"hostPort"`
		*alias
	}{alias: (*alias)(p)}

	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}

	if len(aux.HostPort) == 0 {
		return nil
	}

	var asString string
	if err := json.Unmarshal(aux.HostPort, &asString); err == nil {
		p.HostPort = asString
		return nil
	}

	var asNumber json.Number
	if err := json.Unmarshal(aux.HostPort, &asNumber); err != nil {
		return fmt.Errorf("hostPort must be a string or number: %w", err)
	}
	p.HostPort = asNumber.String()
	return nil
}

func finalizePlugins(plugins []Info, containers []routeros.ContainerInfo) []Info {
	byName := make(map[string]*routeros.ContainerInfo, len(containers))
	for i := range containers {
		byName[containers[i].Name] = &containers[i]
	}

	result := make([]Info, len(plugins))
	for i := range plugins {
		result[i] = plugins[i]
		result[i].Icon = pluginAssetsBaseURL + "/" + result[i].ID + "/icon.svg"

		if container, ok := byName[result[i].ID]; ok {
			result[i].Installed = true
			result[i].InstalledVersion = container.Comment
			result[i].UpdateAvailable = utils.IsNewerVersion(result[i].Version, container.Comment)
			result[i].Running = container.Running || container.Healthy
			result[i].Installing = container.DownloadingExtracting
			result[i].Failed = container.DownloadExtractFailed
			result[i].NeedsRepair = envKeySet(container.Env)[pluginNeedsRepairEnv]
			if container.About != "" {
				result[i].Note = container.About
			}
		}
	}
	return result
}

func filterVisiblePlugins(plugins []Info) []Info {
	if strings.Contains(buildinfo.Version, "dev") {
		return plugins
	}
	visible := make([]Info, 0, len(plugins))
	for i := range plugins {
		if plugins[i].Visible {
			visible = append(visible, plugins[i])
		}
	}
	return visible
}

func registryHasPlugin(registry *Registry, id string) bool {
	for i := range registry.Plugins {
		if registry.Plugins[i].ID == id {
			return true
		}
	}
	return false
}

func joinEnvPairs(env map[string]string) string {
	if len(env) == 0 {
		return ""
	}

	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	pairs := make([]string, 0, len(env))
	for _, k := range keys {
		if v := env[k]; v != "" {
			pairs = append(pairs, k+"="+v)
		} else {
			pairs = append(pairs, k)
		}
	}
	return strings.Join(pairs, ",")
}

func checkEnvVar(key, value string) error {
	if strings.ContainsAny(key, ",=") {
		return errors.New("the name can't have a comma or an equals sign")
	}
	if strings.Contains(value, ",") {
		return errors.New("the value can't have a comma")
	}
	return nil
}

func parseEnvPairs(envCurrent, env string) []EnvVar {
	changeable := envKeySet(env)

	source := envCurrent
	if source == "" {
		source = env
	}
	if source == "" {
		return []EnvVar{}
	}

	entries := strings.Split(source, ",")
	vars := make([]EnvVar, 0, len(entries))
	for _, entry := range entries {
		key, value, _ := strings.Cut(entry, "=")
		vars = append(vars, EnvVar{Key: key, Value: value, Changeable: changeable[key]})
	}
	return vars
}

func envKeySet(env string) map[string]bool {
	keys := map[string]bool{}
	if env == "" {
		return keys
	}
	for _, entry := range strings.Split(env, ",") {
		key, _, _ := strings.Cut(entry, "=")
		keys[key] = true
	}
	return keys
}

func envToMap(env string) map[string]string {
	values := map[string]string{}
	if env == "" {
		return values
	}
	for _, entry := range strings.Split(env, ",") {
		key, value, _ := strings.Cut(entry, "=")
		values[key] = value
	}
	return values
}

func settingsDefaults(schema *SettingsSchema) (map[string]string, error) {
	defaults := make(map[string]string, len(schema.Settings))
	for i := range schema.Settings {
		field := &schema.Settings[i]
		switch {
		case field.Default != nil:
			defaults[field.Key] = fmt.Sprintf("%v", field.Default)
		case field.Generate == "uuid":
			id, err := utils.GenerateUUIDv4()
			if err != nil {
				return nil, fmt.Errorf("failed to generate value for setting %s: %w", field.Key, err)
			}
			defaults[field.Key] = id
		default:
			defaults[field.Key] = ""
		}
	}
	return defaults, nil
}

func resolveSettingsPlaceholders(value string, defaults map[string]string) string {
	for key, val := range defaults {
		value = strings.ReplaceAll(value, "{{settings."+key+"}}", val)
	}
	return value
}

func resolveEnvPlaceholders(env, defaults map[string]string) map[string]string {
	resolved := make(map[string]string, len(env))
	for k, v := range env {
		resolved[k] = resolveSettingsPlaceholders(v, defaults)
	}
	return resolved
}

func supportsArchitecture(manifestArchitectures []string, routerArch string) bool {
	normalized := routerArch
	if routerArch == "x86" {
		normalized = "amd64"
	}

	for _, arch := range manifestArchitectures {
		if arch == normalized {
			return true
		}
	}
	return false
}

func fillKeepDataOnUninstall(ctx context.Context, plugins []Info) {
	for i := range plugins {
		if !plugins[i].Installed {
			continue
		}

		key := plugins[i].ID + "@" + plugins[i].Version
		pluginKeepDataMu.Lock()
		keep, cached := pluginKeepData[key]
		pluginKeepDataMu.Unlock()

		if !cached {
			manifest, err := fetchPluginManifest(ctx, plugins[i].ID)
			if err != nil {
				log.Printf("[plugin-list %s] failed to fetch manifest for keepDataOnUninstall: %v", plugins[i].ID, err)
				continue
			}
			keep = manifest.KeepDataOnUninstall

			pluginKeepDataMu.Lock()
			pluginKeepData[key] = keep
			pluginKeepDataMu.Unlock()
		}
		plugins[i].KeepDataOnUninstall = keep
	}
}

func keepDataParam(c echo.Context) (*bool, error) {
	var keep bool
	switch c.QueryParam("keepData") {
	case "":
		return nil, nil
	case "true":
		keep = true
	case "false":
	default:
		return nil, errors.New("keepData must be true or false")
	}
	return &keep, nil
}

func keepPluginData(manifest *Manifest, keepData *bool) bool {
	if keepData != nil {
		return *keepData
	}
	return manifest.KeepDataOnUninstall
}

func parseContainerOptions(c ManifestContainer) (ContainerOptions, error) {
	var opts ContainerOptions
	var err error

	if opts.MemoryHigh, err = parseMemorySize(c.MemoryHigh); err != nil {
		return opts, fmt.Errorf("memoryHigh: %w", err)
	}
	if opts.MemoryMax, err = parseMemorySize(c.MemoryMax); err != nil {
		return opts, fmt.Errorf("memoryMax: %w", err)
	}
	if opts.MemoryMax > 0 && opts.MemoryMax < minContainerMemoryMax {
		return opts, fmt.Errorf("memoryMax: %q is below the 1M RouterOS accepts", c.MemoryMax)
	}
	if opts.MemoryHigh > 0 && opts.MemoryMax > 0 && opts.MemoryHigh > opts.MemoryMax {
		return opts, errors.New("memoryHigh must not be larger than memoryMax")
	}
	if opts.CPUList, err = parseCPUList(c.CPUList); err != nil {
		return opts, fmt.Errorf("cpuList: %w", err)
	}
	if opts.User, err = parseContainerUser(c.User); err != nil {
		return opts, fmt.Errorf("user: %w", err)
	}
	if opts.Devices, err = parseDevices(c.Devices); err != nil {
		return opts, fmt.Errorf("devices: %w", err)
	}
	if opts.AutoRestartInterval, err = parseRestartInterval(c.AutoRestartInterval); err != nil {
		return opts, fmt.Errorf("autoRestartInterval: %w", err)
	}
	return opts, nil
}

func parseMemorySize(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}

	m := memorySizePattern.FindStringSubmatch(value)
	if m == nil {
		return 0, fmt.Errorf("%q is not a size, use bytes or a number with a K, M or G suffix such as 256M", value)
	}
	multiplier := map[string]int64{"": 1, "K": 1 << 10, "M": 1 << 20, "G": 1 << 30}[strings.ToUpper(m[2])]

	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n > math.MaxInt64/multiplier {
		return 0, fmt.Errorf("%q is too large", value)
	}
	if n == 0 {
		return 0, fmt.Errorf("%q must be more than zero, leave the field out for no limit", value)
	}
	return n * multiplier, nil
}

func parseCPUList(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value != "" && !cpuListPattern.MatchString(value) {
		return "", fmt.Errorf("%q is not a CPU list, use core names such as cpu0 or cpu0,cpu1", value)
	}
	return value, nil
}

func parseContainerUser(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}

	user, group, hasGroup := strings.Cut(value, ":")
	if !validUserPart(user) || (hasGroup && !validUserPart(group)) {
		return "", fmt.Errorf("%q is not a user, use user[:group] with names or numeric ids such as 1000:1000", value)
	}
	return value, nil
}

func validUserPart(part string) bool {
	if part != "" && part[0] >= '0' && part[0] <= '9' {
		_, err := strconv.ParseUint(part, 10, 32)
		return err == nil
	}
	return userNamePattern.MatchString(part)
}

func parseDevices(devices []string) (string, error) {
	names := make([]string, 0, len(devices))
	for _, device := range devices {
		device = strings.TrimSpace(device)
		if !deviceNamePattern.MatchString(device) {
			return "", fmt.Errorf("%q is not a device name, use one RouterOS lists such as serial0", device)
		}
		names = append(names, device)
	}
	return strings.Join(names, ","), nil
}

func parseRestartInterval(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}

	if !restartIntervalPattern.MatchString(value) {
		return "", fmt.Errorf("%q is not a time, use a number with a unit such as 30s, 5m or 1h30m", value)
	}
	if strings.Trim(value, "0wdhms") == "" {
		return "", fmt.Errorf("%q must be more than zero, leave the field out for no restart", value)
	}
	return value, nil
}

func mustParseVersion(s string) routeros.Version {
	v, err := routeros.ParseVersion(s)
	if err != nil {
		panic(err)
	}
	return v
}

func (o ContainerOptions) forRouterOS(version string) (kept ContainerOptions, dropped []string) {
	have, err := routeros.ParseVersion(version)
	if err != nil {
		return o, nil
	}
	if o.MemoryHigh > 0 && have.Compare(routerOS720) < 0 {
		o.MemoryHigh = 0
		dropped = append(dropped, "memoryHigh")
	}
	if o.MemoryMax > 0 && have.Compare(routerOS723) < 0 {
		o.MemoryMax = 0
		dropped = append(dropped, "memoryMax")
	}
	if o.AutoRestartInterval != "" && have.Compare(routerOS723) < 0 {
		o.AutoRestartInterval = ""
		dropped = append(dropped, "autoRestartInterval")
	}
	return o, dropped
}

func (o ContainerOptions) limitUpdates() map[string]string {
	updates := map[string]string{}
	if o.MemoryHigh > 0 {
		updates["memory-high"] = strconv.FormatInt(o.MemoryHigh, 10)
	}
	if o.MemoryMax > 0 {
		updates["memory-max"] = strconv.FormatInt(o.MemoryMax, 10)
	}
	if o.AutoRestartInterval != "" {
		updates["restart-policy"] = "always"
		updates["restart-interval"] = o.AutoRestartInterval
	}
	return updates
}

// UnmarshalJSON accepts a string or a list of strings.
func (a *Addresses) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		if strings.TrimSpace(one) == "" {
			*a = nil
			return nil
		}
		*a = splitAddresses([]string{one})
		return nil
	}

	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return errors.New("must be an address string or a list of address strings")
	}
	*a = splitAddresses(many)
	return nil
}

func splitAddresses(entries []string) Addresses {
	var addresses Addresses
	for _, entry := range entries {
		for _, address := range strings.Split(entry, ",") {
			addresses = append(addresses, strings.TrimSpace(address))
		}
	}
	return addresses
}

// Primary is the container's own address, with its prefix length.
func (a Addresses) Primary() string {
	if len(a) == 0 {
		return ""
	}
	return a[0]
}

// RouterOS renders the list as /interface/veth takes it.
func (a Addresses) RouterOS() string {
	return strings.Join(a, ",")
}

func (m *Manifest) validate() error {
	if err := validateVethAddresses(m.Container.Interface.Address); err != nil {
		return fmt.Errorf("container.interface.address: %w", err)
	}
	if m.MinRouterOS != "" {
		if _, err := routeros.ParseVersion(m.MinRouterOS); err != nil {
			return fmt.Errorf("minRouterOS: %w", err)
		}
	}
	return nil
}

func validateVethAddresses(addresses Addresses) error {
	seen := make(map[netip.Addr]bool, len(addresses))
	for _, address := range addresses {
		if address == "" {
			return errors.New("the list has an empty entry, a stray comma perhaps")
		}
		prefix, err := netip.ParsePrefix(address)
		if err != nil {
			return fmt.Errorf("%q is not an address with its prefix length, such as 192.168.50.16/24", address)
		}
		if seen[prefix.Addr()] {
			return fmt.Errorf("%s is listed twice", prefix.Addr())
		}
		seen[prefix.Addr()] = true
		if err := validateExitClassAddress(prefix); err != nil {
			return err
		}
	}
	return nil
}

func checkMinRouterOS(minVersion, routerVersion string) error {
	if minVersion == "" {
		return nil
	}
	need, err := routeros.ParseVersion(minVersion)
	if err != nil {
		return fmt.Errorf("minRouterOS: %w", err)
	}
	have, err := routeros.ParseVersion(routerVersion)
	if err != nil {
		return fmt.Errorf("can't tell which RouterOS the router runs: %w", err)
	}
	if have.Compare(need) < 0 {
		return fmt.Errorf("this plugin needs RouterOS %s or newer and the router runs %s: update RouterOS, then install it again", need, have)
	}
	return nil
}

func setPanelAccess(ctx context.Context, client *routeros.Client, pluginID string, manifest *Manifest, env map[string]string) error {
	delete(env, pluginapi.EnvPanelURL)
	delete(env, pluginapi.EnvPanelToken)

	permissions := pluginapi.KnownPermissions(manifest.Permissions)
	if len(permissions) == 0 {
		old, err := revokePluginAccess(ctx, client, pluginID)
		if err != nil {
			if old != nil {
				return fmt.Errorf("failed to revoke the token of an earlier install: %w", err)
			}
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

func panelAddresses(client *routeros.Client, vethName string) ([]string, error) {
	veth, err := client.GetVethInterface(vethName)
	if err != nil {
		return nil, fmt.Errorf("failed to read the plugin's address: %w", err)
	}
	return pluginapi.OwnAddresses(veth.Address)
}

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

func revokePluginAccess(ctx context.Context, client *routeros.Client, pluginID string) (*db.PluginToken, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), pluginRevokeTimeout)
	defer cancel()
	open, err := boundDatabase(ctx, client)
	if err != nil {
		return nil, err
	}
	return pluginapi.Revoke(ctx, open, pluginID)
}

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

func hidePanelEnv(vars []EnvVar) []EnvVar {
	return slices.DeleteFunc(vars, func(v EnvVar) bool { return pluginapi.IsPanelEnv(v.Key) })
}

func notifyInstallResult(client *routeros.Client, task *InstallTask) {
	status := task.snapshot()
	publishPluginResult(client, installNotification(pluginDisplayName(task.pluginID), InstallPhase(status.Phase), status.Message))
}

func notifyUpdateResult(client *routeros.Client, task *UpdateTask, manifest *Manifest) {
	status := task.snapshot()
	name := manifest.Name
	if name == "" {
		name = task.pluginID
	}
	publishPluginResult(client, updateNotification(name, manifest.Version, UpdatePhase(status.Phase), status.Message))
}

func publishPluginResult(client *routeros.Client, n *notify.Notification) {
	ctx, cancel := context.WithTimeout(context.Background(), pluginNotifyTimeout)
	defer cancel()
	bound, release, err := client.Bound(ctx)
	if err != nil {
		log.Printf("Failed to save the notification %s: %v", n.Code, err)
		return
	}
	defer release()
	notify.Publish(ctx, bound, n)
}

func installNotification(name string, phase InstallPhase, message string) *notify.Notification {
	if phase == pluginInstallPhaseDone {
		return &notify.Notification{
			Severity: db.SeverityInfo,
			Title:    name + " installed",
			Message:  "The plugin is ready to use.",
			Code:     notify.CodePluginInstalled,
			Params:   map[string]string{"plugin": name},
		}
	}
	return &notify.Notification{
		Severity: db.SeverityWarning,
		Title:    "Failed to install " + name,
		Message:  message,
		Code:     notify.CodePluginInstallFailed,
		Params:   map[string]string{"plugin": name, "error": message},
	}
}

func updateNotification(name, version string, phase UpdatePhase, message string) *notify.Notification {
	switch phase {
	case pluginUpdatePhaseDone:
		return &notify.Notification{
			Severity: db.SeverityInfo,
			Title:    name + " updated",
			Message:  "The plugin is now on version " + version + ".",
			Code:     notify.CodePluginUpdated,
			Params:   map[string]string{"plugin": name, "version": version},
		}
	case pluginUpdatePhaseUnconfirmed:
		return &notify.Notification{
			Severity: db.SeverityWarning,
			Title:    "Update of " + name + " not confirmed",
			Message:  "The plugin is running again, but the panel could not confirm that its version changed.",
			Code:     notify.CodePluginUpdateUnconfirmed,
			Params:   map[string]string{"plugin": name},
		}
	default:
		return &notify.Notification{
			Severity: db.SeverityWarning,
			Title:    "Failed to update " + name,
			Message:  message,
			Code:     notify.CodePluginUpdateFailed,
			Params:   map[string]string{"plugin": name, "error": message},
		}
	}
}

func pluginDisplayName(pluginID string) string {
	if registry := cachedPluginRegistry(); registry != nil {
		for i := range registry.Plugins {
			if registry.Plugins[i].ID == pluginID && registry.Plugins[i].Name != "" {
				return registry.Plugins[i].Name
			}
		}
	}
	return pluginID
}

func exitClassRules(hasTable func(string) bool) []ExitClassRule {
	network := exitClassNetwork.String()
	rules := make([]ExitClassRule, 0, len(exitClassLocalNets)+len(exitClasses)+1)
	for _, dst := range exitClassLocalNets {
		rules = append(rules, ExitClassRule{Comment: exitClassLocal, Src: network, Dst: dst, Action: "lookup-only-in-table", Table: "main"})
	}
	for _, class := range exitClasses {
		rule := ExitClassRule{Comment: class.Name, Src: class.Src.String(), Action: "drop"}
		if class.Table != "" && hasTable(class.Table) {
			rule.Action, rule.Table = "lookup-only-in-table", class.Table
		}
		rules = append(rules, rule)
	}
	return append(rules, ExitClassRule{Comment: exitClassUnclassed, Src: network, Action: "drop"})
}

func (r ExitClassRule) rsc() string {
	line := fmt.Sprintf("add action=%s comment=%q disabled=no src-address=%s", r.Action, r.Comment, r.Src)
	if r.Dst != "" {
		line += " dst-address=" + r.Dst
	}
	if r.Table != "" {
		line += " table=" + strconv.Quote(r.Table)
	}
	return line
}

func (r ExitClassRule) matches(have *routeros.RoutingRuleInfo) bool {
	return have.Comment == r.Comment && have.Action == r.Action && have.SrcAddress == r.Src &&
		have.DstAddress == r.Dst && have.Table == r.Table && have.RoutingMark == "" && !have.Disabled
}

// HoldExitClasses keeps installs and updates from changing the exit classes
// until release is called. The wizard holds it while its script removes every
// routing rule and writes the classes again: an install in between could have
// one of its rules removed and the next land ahead of the wizard's local ones.
// Calling release more than once is fine.
func HoldExitClasses() (release func()) {
	exitClassMu.Lock()
	var once sync.Once
	return func() { once.Do(exitClassMu.Unlock) }
}

func ensureExitClasses(client *routeros.Client) error {
	exitClassMu.Lock()
	defer exitClassMu.Unlock()

	if err := ensureExitClassGateway(client); err != nil {
		return err
	}

	tables, err := client.ListRoutingTables()
	if err != nil {
		return err
	}
	have := map[string]bool{"main": true}
	for i := range tables {
		have[tables[i].Name] = true
	}
	wanted := exitClassRules(func(table string) bool { return have[table] })

	existing, err := client.ListRoutingRules()
	if err != nil {
		return err
	}
	ours := make([]routeros.RoutingRuleInfo, 0, len(wanted))
	for i := range existing {
		if strings.HasPrefix(existing[i].Comment, exitClassPrefix) {
			ours = append(ours, existing[i])
		}
	}
	if len(ours) == len(wanted) {
		same := true
		for i := range wanted {
			same = same && wanted[i].matches(&ours[i])
		}
		if same {
			return nil
		}
	}

	for _, rule := range wanted {
		if _, err := client.AddRoutingRule(routeros.RoutingRuleConfig{
			Action:     rule.Action,
			SrcAddress: rule.Src,
			DstAddress: rule.Dst,
			Table:      rule.Table,
			Comment:    rule.Comment,
		}); err != nil {
			return err
		}
	}
	for i := len(ours) - 1; i >= 0; i-- {
		if err := client.RemoveRoutingRule(ours[i].ID); err != nil {
			return err
		}
	}
	return nil
}

func ensureExitClassGateway(client *routeros.Client) error {
	addresses, err := client.ListIPAddresses()
	if err != nil {
		return err
	}
	for i := range addresses {
		if addresses[i].Address != exitClassGateway {
			continue
		}
		if addresses[i].Interface != pluginContainersBridge {
			return fmt.Errorf("%s is on %s, where the containers can't reach it as their gateway", exitClassGateway, addresses[i].Interface)
		}
		return nil
	}
	_, err = client.AddIPAddress(routeros.IPAddressConfig{
		Address:   exitClassGateway,
		Interface: pluginContainersBridge,
		Comment:   exitClassGatewayID,
	})
	return err
}

func (a Addresses) usesExitClasses() bool {
	for _, address := range a {
		if prefix, err := netip.ParsePrefix(address); err == nil && exitClassNetwork.Contains(prefix.Addr()) {
			return true
		}
	}
	return false
}

func validateExitClassAddress(prefix netip.Prefix) error {
	addr := prefix.Addr()
	if !exitClassNetwork.Contains(addr) {
		return nil
	}
	switch {
	case prefix.Bits() != exitClassNetwork.Bits():
		return fmt.Errorf("write %s as %s/%d: the exit classes share one /%d", prefix, addr, exitClassNetwork.Bits(), exitClassNetwork.Bits())
	case addr == exitClassNetwork.Addr():
		return fmt.Errorf("%s is the network's own address", addr)
	}
	if gateway := netip.MustParsePrefix(exitClassGateway).Addr(); addr == gateway {
		return fmt.Errorf("%s is the router's, the containers' gateway", addr)
	}
	for _, class := range exitClasses {
		if class.Src.Contains(addr) {
			return nil
		}
	}
	return fmt.Errorf("%s is in no exit class (they end at 192.168.150.223)", addr)
}

func pluginStateDir(client *routeros.Client, pluginID string) string {
	return pluginStoragePrefix(client) + routeros.NasnetPanelDir + "/plugins/" + pluginID
}

func savePluginPostWizard(client *routeros.Client, pluginID, script string) error {
	if !pluginIDPattern.MatchString(pluginID) {
		if script == "" {
			return nil
		}
		return fmt.Errorf("%q is not a plugin id", pluginID)
	}

	dir := pluginStateDir(client, pluginID)
	if script != "" {
		panelDir := pluginStoragePrefix(client) + routeros.NasnetPanelDir
		for _, d := range []string{panelDir, panelDir + "/plugins", dir} {
			if err := client.EnsureDir(d); err != nil {
				return err
			}
		}
	}
	return syncStateFile(client, dir+"/"+pluginStatePostWizard, script)
}

func syncStateFile(client *routeros.Client, name, contents string) error {
	exists, err := client.FileExists(name)
	if err != nil {
		return err
	}
	if contents == "" {
		if exists {
			return client.DeleteFile(name)
		}
		return nil
	}
	if exists {
		current, err := client.GetFileContents(name, 0)
		if err != nil {
			return err
		}
		if current == contents {
			return nil
		}
	}
	return client.AddFile(name, contents)
}

func removePluginState(client *routeros.Client, pluginID string) error {
	if !pluginIDPattern.MatchString(pluginID) {
		return fmt.Errorf("%q is not a plugin id", pluginID)
	}
	dir := pluginStateDir(client, pluginID)
	exists, err := client.FileExists(dir)
	if err != nil || !exists {
		return err
	}
	return client.DeleteFile(dir)
}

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
	fmt.Fprintf(&script, ":if ([:len [/interface bridge find where name=%q]] > 0 && [:len [/ip address find where address=%q interface=%q]] = 0) do={ /ip address add address=%q interface=%q comment=%q }\n",
		pluginContainersBridge, exitClassGateway, pluginContainersBridge, exitClassGateway, pluginContainersBridge, exitClassGatewayID)
	script.WriteString("/routing rule\n")
	for _, rule := range exitClassRules(func(table string) bool { return tables[table] }) {
		script.WriteString(rule.rsc() + "\n")
	}
	return script.String()
}

func isPanelContainer(name string) bool {
	return name == common.AppContainerName || name == common.AppUpdateContainerName
}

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
