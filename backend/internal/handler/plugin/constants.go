// Package plugin holds the plugin API group handlers.
package plugin

import (
	"errors"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"sync"
	"time"
)

var pluginCatalogURL = catalogURL(os.Getenv("PLUGIN_CATALOG_URL"))

var (
	pluginRegistryURL = pluginCatalogURL + "/plugins.json"
	pluginFilesURL    = pluginCatalogURL + "/plugins"
)

const pluginContainersBridge = "containers"

var (
	pluginViewTargets   = map[string]ViewTarget{}
	pluginViewTargetsMu sync.RWMutex
)

var (
	pluginRegistryCache   *Registry
	pluginRegistryCacheMu sync.RWMutex
)

const (
	pluginInstallPollInterval = 3 * time.Second
	pluginInstallTimeout      = 5 * time.Minute
	pluginRepairFetchTimeout  = time.Minute

	pluginScriptTimeout      = 5 * time.Minute
	pluginScriptStartTimeout = 30 * time.Second
	pluginScriptPollInterval = time.Second
	pluginScriptCleanupLimit = 10 * time.Second

	pluginScriptStateRunning = "running"
	pluginScriptStateDone    = "done"
	pluginScriptStateFailed  = "failed"

	pluginUninstallStopDelay = 2 * time.Second

	pluginRevokeTimeout = 30 * time.Second
	pluginNotifyTimeout = 30 * time.Second

	pluginFetchTimeout = 30 * time.Second

	pluginUpdateImageChangeGrace = 15 * time.Second
)

var pluginHTTPClient = &http.Client{Timeout: pluginFetchTimeout}

const (
	pluginInstallPhasePreparing          InstallPhase = "preparing"
	pluginInstallPhaseCreatingInterface  InstallPhase = "creating_interface"
	pluginInstallPhaseCreatingMounts     InstallPhase = "creating_mounts"
	pluginInstallPhaseRunningPreInstall  InstallPhase = "running_pre_install_script"
	pluginInstallPhaseCreatingContainer  InstallPhase = "creating_container"
	pluginInstallPhasePulling            InstallPhase = "pulling"
	pluginInstallPhaseStartingContainer  InstallPhase = "starting_container"
	pluginInstallPhaseRunningPostInstall InstallPhase = "running_post_install_script"
	pluginInstallPhaseDone               InstallPhase = "done"
	pluginInstallPhaseError              InstallPhase = "error"
)

var pluginInstalls = &InstallPool{tasks: make(map[string]*InstallTask)}

const (
	pluginUpdatePhaseCheckingVersion   UpdatePhase = "checking_version"
	pluginUpdatePhaseStoppingContainer UpdatePhase = "stopping_container"
	pluginUpdatePhaseRepulling         UpdatePhase = "repulling"
	pluginUpdatePhaseStartingContainer UpdatePhase = "starting_container"
	pluginUpdatePhaseUpdatingComment   UpdatePhase = "updating_comment"
	pluginUpdatePhaseDone              UpdatePhase = "done"
	pluginUpdatePhaseUnconfirmed       UpdatePhase = "unconfirmed"
	pluginUpdatePhaseError             UpdatePhase = "error"
)

var pluginUpdates = &UpdatePool{tasks: make(map[string]*UpdateTask)}

const pluginNeedsRepairEnv = "NEEDS_REPAIR"

const (
	pluginRepairPhaseRunning RepairPhase = "running"
	pluginRepairPhaseDone    RepairPhase = "done"
	pluginRepairPhaseError   RepairPhase = "error"
)

var pluginRepairs = &RepairPool{tasks: make(map[string]*RepairTask)}

const (
	pluginLifecycleOpInstall    LifecycleOp = "installed"
	pluginLifecycleOpUpdate     LifecycleOp = "updated"
	pluginLifecycleOpUninstall  LifecycleOp = "uninstalled"
	pluginLifecycleOpPostWizard LifecycleOp = "restored after the wizard"
	pluginLifecycleOpRepair     LifecycleOp = "repaired"
	pluginLifecycleOpSetEnv     LifecycleOp = "reconfigured"
)

var pluginLifecycles = &Lifecycle{busy: make(map[string]LifecycleOp)}

var pluginAssetsBaseURL = iconURL(os.Getenv("PLUGIN_ICON_URL"))

var errPanelAccess = errors.New("failed to set the plugin's access to the panel")

var (
	pluginKeepData   = map[string]bool{}
	pluginKeepDataMu sync.Mutex
)

const minContainerMemoryMax = 1 << 20

var (
	memorySizePattern      = regexp.MustCompile(`^(\d+)([kKmMgG]?)$`)
	cpuListPattern         = regexp.MustCompile(`^cpu\d{1,3}(,cpu\d{1,3})*$`)
	userNamePattern        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,31}$`)
	deviceNamePattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/+-]*$`)
	restartIntervalPattern = regexp.MustCompile(`^(\d+w)?(\d+d)?(\d+h)?(\d+m)?(\d+s)?$`)
)

var (
	routerOS720 = mustParseVersion("7.20")
	routerOS723 = mustParseVersion("7.23")
)

const (
	exitClassGateway   = "192.168.150.254/24"
	exitClassPrefix    = "Exit-Class-"
	exitClassLocal     = exitClassPrefix + "Local"
	exitClassUnclassed = exitClassPrefix + "None"
	exitClassGatewayID = exitClassPrefix + "Gateway"
)

var exitClassNetwork = netip.MustParsePrefix("192.168.150.0/24")

var exitClasses = []ExitClass{
	{"Exit-Class-Domestic-Failover", netip.MustParsePrefix("192.168.150.0/28"), "to-Domestic"},
	{"Exit-Class-Domestic-1", netip.MustParsePrefix("192.168.150.16/28"), "to-Domestic-Domestic Link"},
	{"Exit-Class-Domestic-2", netip.MustParsePrefix("192.168.150.32/28"), ""},
	{"Exit-Class-Domestic-3", netip.MustParsePrefix("192.168.150.48/28"), ""},
	{"Exit-Class-Domestic-4", netip.MustParsePrefix("192.168.150.64/28"), ""},
	{"Exit-Class-Foreign-Failover", netip.MustParsePrefix("192.168.150.80/28"), "to-Foreign"},
	{"Exit-Class-Foreign-1", netip.MustParsePrefix("192.168.150.96/28"), "to-Foreign-Foreign Link"},
	{"Exit-Class-Foreign-2", netip.MustParsePrefix("192.168.150.112/28"), ""},
	{"Exit-Class-Foreign-3", netip.MustParsePrefix("192.168.150.128/28"), ""},
	{"Exit-Class-Foreign-4", netip.MustParsePrefix("192.168.150.144/28"), ""},
	{"Exit-Class-VPN-Failover", netip.MustParsePrefix("192.168.150.160/28"), "to-VPN"},
	{"Exit-Class-VPN-Primary", netip.MustParsePrefix("192.168.150.176/28"), "to-VPN"},
	{"Exit-Class-VPN-Backup-1", netip.MustParsePrefix("192.168.150.192/28"), ""},
	{"Exit-Class-VPN-Backup-2", netip.MustParsePrefix("192.168.150.208/28"), ""},
}

var exitClassLocalNets = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}

var exitClassMu sync.Mutex

const pluginStatePostWizard = "post-wizard.rsc"

var pluginIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
