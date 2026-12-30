package plugin

import (
	"sync"
	"time"
)

// pluginViewTarget is the host/port HandleViewPlugin resolves from a plugin's
// manifest, cached in pluginViewTargets so it doesn't have to be re-fetched
// on every proxied request.
type pluginViewTarget struct {
	Host string
	Port int
}

// pluginInstallPhase enumerates the stages of an async plugin installation,
// tracked in-process so GET /api/plugin/install/status/{pluginId} has something to
// report while the background goroutine runs independently of the request
// that started it.
type pluginInstallPhase string

// pluginInstallTask tracks one in-flight (or completed) async installation,
// identified by the id of the plugin being installed.
type pluginInstallTask struct {
	mu          sync.RWMutex
	pluginID    string
	phase       pluginInstallPhase
	message     string
	startedAt   time.Time
	containerID string
	iface       string
}

// pluginInstallPool tracks every plugin installation task, keyed by plugin id.
// At most one install per plugin may be in flight, so a plugin id is enough to
// identify its task. Different plugins may install concurrently, and
// re-installing a plugin replaces its previous, finished task.
type pluginInstallPool struct {
	mu    sync.RWMutex
	tasks map[string]*pluginInstallTask
}

// pluginUpdatePhase enumerates the stages of an async plugin update, tracked
// in-process so GET /api/plugin/update/status/{pluginId} has something to
// report while the background goroutine runs independently of the request
// that started it.
type pluginUpdatePhase string

// pluginUpdateTask tracks one in-flight (or completed) async update,
// identified by the id of the plugin being updated.
type pluginUpdateTask struct {
	mu        sync.RWMutex
	pluginID  string
	phase     pluginUpdatePhase
	message   string
	startedAt time.Time
	version   string
}

// pluginUpdatePool tracks every plugin update task, keyed by plugin id. Kept
// separate from pluginInstalls so an in-flight install and an in-flight
// update for the same plugin id are never conflated with one another.
type pluginUpdatePool struct {
	mu    sync.RWMutex
	tasks map[string]*pluginUpdateTask
}

// pluginRepairPhase enumerates the stages of an async plugin repair, tracked
// in-process so GET /api/plugin/repair/status/{pluginId} has something to
// report while the background goroutine runs.
type pluginRepairPhase string

// pluginRepairTask tracks one in-flight (or completed) async repair,
// identified by the id of the plugin being repaired.
type pluginRepairTask struct {
	mu        sync.RWMutex
	pluginID  string
	phase     pluginRepairPhase
	message   string
	startedAt time.Time
	errors    []string
}

// pluginRepairPool tracks every plugin repair task, keyed by plugin id.
type pluginRepairPool struct {
	mu    sync.RWMutex
	tasks map[string]*pluginRepairTask
}

// pluginLifecycleOp names one of the three operations pluginLifecycles
// serializes: an install, update or uninstall in progress for a plugin id.
// Setting an environment variable is one too: it rewrites the whole environment
// and would put back a panel token an update just replaced.
type pluginLifecycleOp string

// pluginLifecycle serializes install/update/uninstall operations per plugin
// id: at most one of the three may be in flight for a given plugin at a
// time. The pluginInstalls and pluginUpdates pools each guard against a
// second instance of their own operation, but that alone leaves install,
// update and uninstall free to run concurrently against each other, since
// each is tracked by a different pool (or, for uninstall, not tracked at
// all). A single reservation, acquired before any of the three does its
// real work and released only once that operation reaches a terminal state
// (or, for uninstall, completes), closes that gap.
type pluginLifecycle struct {
	mu   sync.Mutex
	busy map[string]pluginLifecycleOp
}

// Info represents a single plugin entry from the community plugin registry.
type Info struct {
	ID               string `json:"id"`
	Version          string `json:"version"`
	Name             string `json:"name"`
	Author           string `json:"author"`
	Category         string `json:"category"`
	Tagline          string `json:"tagline"`
	URL              string `json:"url"`
	CanInstall       bool   `json:"canInstall"`
	Visible          bool   `json:"visible"`
	Icon             string `json:"icon"`
	Installed        bool   `json:"installed"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	UpdateAvailable  bool   `json:"updateAvailable"`
	Running          bool   `json:"running"`
	Installing       bool   `json:"installing"`
	Failed           bool   `json:"failed"`
	NeedsRepair      bool   `json:"needsRepair,omitempty"`
	Note             string `json:"note,omitempty"`
	// KeepDataOnUninstall is read from the manifest of installed plugins only,
	// so the uninstall dialog knows whether to offer deleting the data.
	KeepDataOnUninstall bool `json:"keepDataOnUninstall,omitempty"`
}

// ListResponse is the response for GET /api/plugin/plugins.
type ListResponse struct {
	ContainerSupport bool   `json:"containerSupport"`
	Plugins          []Info `json:"plugins"`
}

// InstalledPluginInfo is one entry in the GET /api/plugin/installed response.
type InstalledPluginInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Registry is the top-level structure of plugins.json fetched from the
// community plugin registry repository.
type Registry struct {
	RegistryVersion int    `json:"registryVersion"`
	Plugins         []Info `json:"plugins"`
}

// ManifestInterface describes the veth interface a plugin's container
// is attached to.
type ManifestInterface struct {
	Name    string    `json:"name"`
	Address Addresses `json:"address"`
	Gateway string    `json:"gateway"`
}

// Addresses are the addresses of a plugin's veth, each with its prefix
// length ("192.168.50.16/24"). A manifest writes one as a plain string, as they
// all used to, or several as a list. A string holding a comma-separated list is
// a list too: it is how RouterOS takes them, and how a manifest already does.
// The first address is the container's own.
type Addresses []string

// ManifestMount describes one directory a plugin's container mounts.
// Name groups this entry under a /container/mounts list of the same name.
type ManifestMount struct {
	Name string `json:"name"`
	Src  string `json:"src"`
	Dst  string `json:"dst"`
}

// ManifestPort describes one port a plugin's container publishes.
// HostPort may be given in the manifest as either a fixed JSON number (e.g.
// 443) or a string, often a "{{settings.<key>}}" placeholder resolved against
// the plugin's settings at install time; both forms decode to a string here.
type ManifestPort struct {
	Protocol      string `json:"protocol"`
	ContainerPort int    `json:"containerPort"`
	HostPort      string `json:"hostPort"`
	Description   string `json:"description"`
}

// ManifestContainer describes the container a plugin installs.
type ManifestContainer struct {
	Image     string            `json:"image"`
	Interface ManifestInterface `json:"interface"`
	Env       map[string]string `json:"env"`
	Mounts    []ManifestMount   `json:"mounts"`
	Ports     []ManifestPort    `json:"ports"`

	// The rest are optional container settings. They apply when the container
	// is created (updating a plugin leaves them alone) and are taken literally,
	// "{{settings.<key>}}" is not expanded. A bad value fails the install before
	// the router is touched; leave them out and the container is created as it
	// always was.
	MemoryHigh          string   `json:"memoryHigh"`          // size: bytes, or a number with a K, M or G suffix ("128M")
	MemoryMax           string   `json:"memoryMax"`           // size like memoryHigh, at least 1M and not below memoryHigh
	CPUList             string   `json:"cpuList"`             // cores to run on, named as RouterOS does: "cpu0" or "cpu0,cpu1"
	User                string   `json:"user"`                // user[:group], each a name or a numeric id: "1000:1000"
	Devices             []string `json:"devices"`             // devices to hand through, as RouterOS names them: ["serial0"]
	AutoRestartInterval string   `json:"autoRestartInterval"` // RouterOS time ("30s", "5m", "1h30m"): restart the container this long after it exits
}

// ManifestScripts names RouterOS scripts run at various install and
// uninstall stages. Paths are relative to the plugin's directory in the
// registry repository.
type ManifestScripts struct {
	PreInstall   string `json:"preInstall"`
	PostInstall  string `json:"postInstall"`
	PreUninstall string `json:"preUninstall"`
	// PostWizard runs after the wizard has rebuilt the router, which wipes what
	// install scripts set up. The panel keeps a copy on the router from install
	// on, so running it needs no network.
	PostWizard string `json:"postWizard"`
	// Repair brings the router side of an installed plugin back. A repair runs it in place
	// of the pre-install and post-wizard scripts when the manifest has one.
	Repair string `json:"repair"`
}

// Manifest is the per-plugin manifest.json fetched from the community
// plugin registry. Permissions are what the plugin may do through the panel's
// plugin API, such as "notifications:write". With any, its container gets the
// panel's URL and a token.
type Manifest struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Version        string            `json:"version"`
	Author         string            `json:"author"`
	License        string            `json:"license"`
	Website        string            `json:"website"`
	Category       string            `json:"category"`
	Tagline        string            `json:"tagline"`
	Description    string            `json:"description"`
	Icon           string            `json:"icon"`
	Architectures  []string          `json:"architectures"`
	Container      ManifestContainer `json:"container"`
	Scripts        ManifestScripts   `json:"scripts"`
	SettingsSchema string            `json:"settingsSchema"`
	// MinRouterOS is the oldest RouterOS the plugin works on ("7.11"). An install
	// on an older router is refused.
	MinRouterOS string `json:"minRouterOS"`
	// KeepDataOnUninstall is for plugins whose data folder holds something that
	// is hard to recreate (a certificate authority, say): uninstalling leaves the
	// folder in place unless the request asks for it to be deleted.
	KeepDataOnUninstall bool     `json:"keepDataOnUninstall"`
	Permissions         []string `json:"permissions"`
}

// SettingField describes one configurable setting for a plugin. Default
// may be a string or a number depending on Type, hence the untyped value.
type SettingField struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Options     []string `json:"options,omitempty"`
	Default     any      `json:"default,omitempty"`
	Required    bool     `json:"required"`
	Description string   `json:"description"`
	Generate    string   `json:"generate,omitempty"`
}

// SettingsSchema is the per-plugin settings.json fetched from the
// community plugin registry.
type SettingsSchema struct {
	Settings []SettingField `json:"settings"`
}

// InstallPluginRequest is the request body for POST /api/plugin/install.
type InstallPluginRequest struct {
	ID string `json:"id"`
}

// InstallPluginResponse is the response for POST /api/plugin/install.
// Installation runs asynchronously; poll GET /api/plugin/install/status/{pluginId} for
// progress and the resulting container details.
type InstallPluginResponse struct {
	ID       string `json:"id"`
	PluginID string `json:"pluginId"`
}

// UninstallPluginResponse is the response for DELETE /api/plugin/plugin/{name}.
// Warnings collects cleanup steps that failed after the plugin's container was
// already removed: the plugin is gone either way, but its mount lists or veth
// interface may have been left behind.
type UninstallPluginResponse struct {
	ID         string   `json:"id"`
	MountLists []string `json:"mountLists,omitempty"`
	VolumeDir  string   `json:"volumeDir,omitempty"`
	Interface  string   `json:"interface,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
}

// InstallStatusResponse is the response for GET /api/plugin/install/status/{pluginId}.
type InstallStatusResponse struct {
	PluginID    string `json:"pluginId"`
	Phase       string `json:"phase"` // preparing, creating_interface, creating_mounts, running_pre_install_script, creating_container, pulling, starting_container, running_post_install_script, done, error
	Message     string `json:"message,omitempty"`
	StartedAt   string `json:"startedAt,omitempty"`
	ContainerID string `json:"containerId,omitempty"`
	Interface   string `json:"interface,omitempty"`
}

// UpdatePluginResponse is the response for POST /api/plugin/update/{pluginId}.
// Updating runs asynchronously; poll GET /api/plugin/update/status/{pluginId}
// for progress and the resulting version.
type UpdatePluginResponse struct {
	PluginID string `json:"pluginId"`
}

// UpdateStatusResponse is the response for GET /api/plugin/update/status/{pluginId}.
type UpdateStatusResponse struct {
	PluginID  string `json:"pluginId"`
	Phase     string `json:"phase"` // checking_version, stopping_container, repulling, starting_container, updating_comment, done, unconfirmed, error
	Message   string `json:"message,omitempty"`
	StartedAt string `json:"startedAt,omitempty"`
	Version   string `json:"version,omitempty"`
}

// RepairPluginRequest is the body of POST /api/plugin/repair. Without a
// pluginId every installed plugin is repaired.
type RepairPluginRequest struct {
	PluginID string `json:"pluginId,omitempty"`
}

// RepairPluginResponse is the response for POST /api/plugin/repair. Repairing
// runs asynchronously; poll GET /api/plugin/repair/status/{pluginId} for each
// plugin id.
type RepairPluginResponse struct {
	PluginIDs []string `json:"pluginIds"`
}

// RepairStatusResponse is the response for GET /api/plugin/repair/status/{pluginId}.
type RepairStatusResponse struct {
	PluginID  string   `json:"pluginId"`
	Phase     string   `json:"phase"` // running_pre_install_script, repairing_network, running_post_wizard_script, done, error
	Message   string   `json:"message,omitempty"`
	StartedAt string   `json:"startedAt,omitempty"`
	Errors    []string `json:"errors,omitempty"`
}

// EnvVar is one entry in the GET /api/plugin/envs/{pluginId} response.
// Changeable reports whether Key can be edited: env-current reports every
// variable actually in effect, including ones pulled in from resolved
// /container/envs lists, but only a variable set directly on the container's
// own env property can be changed (e.g. via EditContainer).
type EnvVar struct {
	Key        string `json:"key"`
	Value      string `json:"value"`
	Changeable bool   `json:"changeable"`
}

// SetPluginEnvVarRequest is the request body for PUT /api/plugin/env/{pluginId}.
type SetPluginEnvVarRequest struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
