package plugin

import (
	"context"
	"time"

	"nasnet-panel/internal/db"
	"nasnet-panel/internal/notify"
	"nasnet-panel/pkg/routeros"
)

const pluginNotifyTimeout = 30 * time.Second

func notifyInstallResult(client *routeros.Client, task *pluginInstallTask) {
	status := task.snapshot()
	publishPluginResult(client, installNotification(pluginDisplayName(task.pluginID), pluginInstallPhase(status.Phase), status.Message))
}

func notifyUpdateResult(client *routeros.Client, task *pluginUpdateTask, manifest *Manifest) {
	status := task.snapshot()
	name := manifest.Name
	if name == "" {
		name = task.pluginID
	}
	publishPluginResult(client, updateNotification(name, manifest.Version, pluginUpdatePhase(status.Phase), status.Message))
}

func publishPluginResult(client *routeros.Client, n *notify.Notification) {
	ctx, cancel := context.WithTimeout(context.Background(), pluginNotifyTimeout)
	defer cancel()
	notify.Publish(ctx, client, n)
}

func installNotification(name string, phase pluginInstallPhase, message string) *notify.Notification {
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

func updateNotification(name, version string, phase pluginUpdatePhase, message string) *notify.Notification {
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

// pluginDisplayName is the plugin's name in the registry the panel last fetched, or its id.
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
