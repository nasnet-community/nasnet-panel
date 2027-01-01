package troubleshoot

import "time"

// The parts of the check, in the order the traffic depends on them.
const (
	CheckClock        = "clock"
	CheckCable        = "cable"
	CheckAddress      = "address"
	CheckInternet     = "internet"
	CheckVPN          = "vpn"
	CheckDNS          = "dns"
	CheckDomesticList = "domesticList"
	CheckLeakGuards   = "leakGuards"
)

// The results of one part. A part is skipped when an earlier problem explains it or when the router has
// nothing to check, and unknown when the tests could not settle it.
const (
	StatusOK      = "ok"
	StatusProblem = "problem"
	StatusSkipped = "skipped"
	StatusUnknown = "unknown"
)

// The severities of a finding.
const (
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// The links a finding can be about.
const (
	LinkForeign  = "foreign"
	LinkDomestic = "domestic"
	LinkVPN      = "vpn"
)

// The codes of the findings. The frontend translates them.
const (
	CodeNotConfigured       = "router.notConfigured"
	CodeClockWrong          = "clock.wrong"
	CodeWANDisabled         = "wan.disabled"
	CodeWANNoLink           = "wan.noLink"
	CodeWANWiFiDisconnected = "wan.wifiDisconnected"
	CodeWANNoAddress        = "wan.noAddress"
	CodeWANOldGateway       = "wan.oldGateway"
	CodeWANNoInternet       = "wan.noInternet"
	CodeWANStarlinkOffline  = "wan.starlinkOffline"
	CodeVPNNotRouted        = "vpn.notRouted"
	CodeVPNStuck            = "vpn.stuck"
	CodeVPNDisconnected     = "vpn.disconnected"
	CodeVPNNoTraffic        = "vpn.noTraffic"
	CodeDNSNotAnswering     = "dns.notAnswering"
	CodeDomesticListEmpty   = "domesticList.empty"
	CodeLeakVPNTable        = "leak.vpnTable"
	CodeLeakVPNRouting      = "leak.vpnRouting"
	CodeLeakDNS             = "leak.dns"
	CodeLeakVPNServer       = "leak.vpnServer"
)

// findingKind tells which part of the check a finding comes from and which links it can be about.
type findingKind struct {
	check string
	links []string
}

var (
	wanLinks = []string{LinkForeign, LinkDomestic}
	anyLinks = []string{LinkForeign, LinkDomestic, LinkVPN}
	vpnOnly  = []string{LinkVPN}
	noLink   = []string{""}
)

var findingKinds = map[string]findingKind{
	CodeNotConfigured:       {CheckCable, noLink},
	CodeClockWrong:          {CheckClock, noLink},
	CodeWANDisabled:         {CheckCable, wanLinks},
	CodeWANNoLink:           {CheckCable, wanLinks},
	CodeWANWiFiDisconnected: {CheckCable, wanLinks},
	CodeWANNoAddress:        {CheckAddress, wanLinks},
	CodeWANOldGateway:       {CheckInternet, wanLinks},
	CodeWANNoInternet:       {CheckInternet, wanLinks},
	CodeWANStarlinkOffline:  {CheckInternet, []string{LinkForeign}},
	CodeVPNNotRouted:        {CheckVPN, vpnOnly},
	CodeVPNStuck:            {CheckVPN, vpnOnly},
	CodeVPNDisconnected:     {CheckVPN, vpnOnly},
	CodeVPNNoTraffic:        {CheckVPN, vpnOnly},
	CodeDNSNotAnswering:     {CheckDNS, anyLinks},
	CodeDomesticListEmpty:   {CheckDomesticList, []string{LinkDomestic}},
	CodeLeakVPNTable:        {CheckLeakGuards, vpnOnly},
	CodeLeakVPNRouting:      {CheckLeakGuards, vpnOnly},
	CodeLeakDNS:             {CheckLeakGuards, vpnOnly},
	CodeLeakVPNServer:       {CheckLeakGuards, vpnOnly},
}

const (
	foreignWANComment  = "WAN - Foreign Link"
	domesticWANComment = "WAN - Domestic Link"

	foreignRouteComment     = "Route-to-Foreign-Foreign Link"
	foreignVPNRouteComment  = "Route-to-Foreign-Foreign Link 1"
	domesticRouteComment    = "Route-to-Domestic-Domestic Link"
	dishRouteComment        = "Route-to-192.168.100.1"
	vpnEndpointComment      = "VPN endpoint "
	vpnEndpointGuardComment = "VPN endpoint guard "

	vpnInterfaceList    = "VPN-WAN"
	pendingVPNList      = "VPNE-Pending"
	vpnRefreshScript    = "VPNE-Refresh"
	vpnRoutingMark      = "to-VPN"
	lookupOnlyAction    = "lookup-only-in-table"
	domesticList        = "DOMAddList"
	domesticListScript  = "DomesticIPUpdate"
	domesticListRunning = "domesticIPUpdateRunning"
	// The size under which the router's own boot check loads the list again.
	domesticListMinSize = 100

	mainTable    = "main"
	defaultRoute = "0.0.0.0/0"
	dishIP       = "192.168.100.1"
	// An address of the router whose traffic always leaves through the Foreign link.
	foreignSourceIP = "192.168.39.12"
	// Test addresses that don't depend on the DNS settings.
	foreignSecondIP  = "4.2.2.2"
	domesticSecondIP = "2.185.239.133"

	leakDropL2TP      = "VPN leak drop L2TP"
	leakDropIPsec     = "VPN leak drop IPsec"
	leakDropWireGuard = "VPN leak drop WireGuard" //nolint:gosec // the comment of a firewall rule

	domesticWANList = "Domestic-WAN"

	typeWiFi      = "wifi"
	typeWireGuard = "wireguard"
	dhcpBound     = "bound"
	yes           = "true"

	ntpSynchronized  = "synchronized"
	maxClockOffset   = 5 * time.Minute
	ntpQueryTimeout  = 2 * time.Second
	maxHandshakeAge  = 3 * time.Minute
	maxEndpointPings = 2
	maxDNSAliases    = 4

	pingCount    = "3"
	pingInterval = "500ms"

	fixSettleTime = 3 * time.Second
	fixVerifyTime = 40 * time.Second
)

// vpnTestIPs are pinged through each VPN client.
var vpnTestIPs = []string{"1.1.1.1", "9.9.9.9"}

var defaultNTPServers = []string{"pool.ntp.org", "time.cloudflare.com", "time.google.com"}

// dnsProbes maps the comment of a DNS probe on the router to the link its server is reached through.
var dnsProbes = map[string]string{
	"Failover DNS probe Foreign":      LinkForeign,
	"Failover DNS probe Domestic":     LinkDomestic,
	"Failover DNS probe Domestic-Alt": LinkDomestic,
	"Failover DNS probe VPN-Primary":  LinkVPN,
	"Failover DNS probe VPN-Backup1":  LinkVPN,
	"Failover DNS probe VPN-Backup2":  LinkVPN,
}
