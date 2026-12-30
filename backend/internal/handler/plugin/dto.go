package plugin

import (
	"net/netip"
	"sync"
	"time"
)

// ViewTarget is the host and port a plugin's page is proxied to.
type ViewTarget struct {
	Host string
	Port int
}

// InstallPhase is a stage of an asynchronous plugin installation.
type InstallPhase string

// InstallTask tracks one asynchronous plugin installation.
type InstallTask struct {
	mu          sync.RWMutex
	pluginID    string
	phase       InstallPhase
	message     string
	startedAt   time.Time
	containerID string
	iface       string
}

// InstallPool holds the installation tasks by plugin id.
type InstallPool struct {
	mu    sync.RWMutex
	tasks map[string]*InstallTask
}

// UpdatePhase is a stage of an asynchronous plugin update.
type UpdatePhase string

// UpdateTask tracks one asynchronous plugin update.
type UpdateTask struct {
	mu        sync.RWMutex
	pluginID  string
	phase     UpdatePhase
	message   string
	startedAt time.Time
	version   string
}

// UpdatePool holds the update tasks by plugin id.
type UpdatePool struct {
	mu    sync.RWMutex
	tasks map[string]*UpdateTask
}

// RepairPhase is a stage of an asynchronous plugin repair.
type RepairPhase string

// RepairTask tracks one asynchronous plugin repair.
type RepairTask struct {
	mu        sync.RWMutex
	pluginID  string
	phase     RepairPhase
	message   string
	startedAt time.Time
	errors    []string
}

// RepairPool holds the repair tasks by plugin id.
type RepairPool struct {
	mu    sync.RWMutex
	tasks map[string]*RepairTask
}

// LifecycleOp is an operation that reserves a plugin.
type LifecycleOp string

// Lifecycle keeps one operation running on a plugin at a time.
type Lifecycle struct {
	mu   sync.Mutex
	busy map[string]LifecycleOp
}

// Info represents a single plugin entry from the community plugin registry.
type Info struct {
	ID                  string `json:"id"`
	Version             string `json:"version"`
	Name                string `json:"name"`
	Author              string `json:"author"`
	Category            string `json:"category"`
	Tagline             string `json:"tagline"`
	URL                 string `json:"url"`
	CanInstall          bool   `json:"canInstall"`
	Visible             bool   `json:"visible"`
	Icon                string `json:"icon"`
	Installed           bool   `json:"installed"`
	InstalledVersion    string `json:"installedVersion,omitempty"`
	UpdateAvailable     bool   `json:"updateAvailable"`
	Running             bool   `json:"running"`
	Installing          bool   `json:"installing"`
	Failed              bool   `json:"failed"`
	NeedsRepair         bool   `json:"needsRepair,omitempty"`
	Note                string `json:"note,omitempty"`
	KeepDataOnUninstall bool   `json:"keepDataOnUninstall,omitempty"`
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

	MemoryHigh          string   `json:"memoryHigh"`
	MemoryMax           string   `json:"memoryMax"`
	CPUList             string   `json:"cpuList"`
	User                string   `json:"user"`
	Devices             []string `json:"devices"`
	AutoRestartInterval string   `json:"autoRestartInterval"`
}

// ManifestScripts names RouterOS scripts run at various install and
// uninstall stages. Paths are relative to the plugin's directory in the
// registry repository.
type ManifestScripts struct {
	PreInstall   string `json:"preInstall"`
	PostInstall  string `json:"postInstall"`
	PreUninstall string `json:"preUninstall"`
	PostWizard   string `json:"postWizard"`
	Repair       string `json:"repair"`
}

// Manifest is the per-plugin manifest.json fetched from the community
// plugin registry. Permissions are what the plugin may do through the panel's
// plugin API, such as "notifications:write". With any, its container gets the
// panel's URL and a token.
type Manifest struct {
	ID                  string            `json:"id"`
	Name                string            `json:"name"`
	Version             string            `json:"version"`
	Author              string            `json:"author"`
	License             string            `json:"license"`
	Website             string            `json:"website"`
	Category            string            `json:"category"`
	Tagline             string            `json:"tagline"`
	Description         string            `json:"description"`
	Icon                string            `json:"icon"`
	Architectures       []string          `json:"architectures"`
	Container           ManifestContainer `json:"container"`
	Scripts             ManifestScripts   `json:"scripts"`
	SettingsSchema      string            `json:"settingsSchema"`
	MinRouterOS         string            `json:"minRouterOS"`
	KeepDataOnUninstall bool              `json:"keepDataOnUninstall"`
	Permissions         []string          `json:"permissions"`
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
	Phase       string `json:"phase"`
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
	Phase     string `json:"phase"`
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
	Phase     string   `json:"phase"`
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

// ContainerOptions is a manifest container's checked optional settings.
type ContainerOptions struct {
	MemoryHigh          int64
	MemoryMax           int64
	CPUList             string
	User                string
	Devices             string
	AutoRestartInterval string
}

// ExitClass is a block of source addresses and the routing table it leaves through.
type ExitClass struct {
	Name  string
	Src   netip.Prefix
	Table string
}

// ExitClassRule is one routing rule of the exit class set.
type ExitClassRule struct {
	Comment string
	Src     string
	Dst     string
	Action  string
	Table   string
}
