// Package vpn holds the vpn API group handlers.
package vpn

import (
	"regexp"
	"sync"
	"time"

	"nasnet-panel/pkg/routeros"
)

// vpnLatencyIP is pinged through every VPN client, so their round-trip times can be compared.
const vpnLatencyIP = "1.1.1.1"

const (
	vpnPingRefreshAfter   = 10 * time.Second
	vpnPingMaxAge         = time.Minute
	vpnPingRefreshTimeout = 20 * time.Second
	vpnPingAttempts       = 3
)

var vpnPings = vpnPingCache{results: make(map[string]vpnPingResult), refreshing: make(map[string]bool)}

const (
	claimClientPrefix     = "L2TP-VPN-"
	claimWireGuardPrefix  = "WG-VPN-"
	claimWireGuardPeerSuf = "-peer"
	claimProfileName      = "default"
	vpnClientSettingsPath = "/api/vpn/clients/:name"
	vrfTunnelEndsName     = "VRF-TunnelEnds"
	vrfTunnelEnds         = "@" + vrfTunnelEndsName

	claimActionAdded   = "added"
	claimActionUpdated = "updated"
	claimActionRole    = "role"
	claimActionDeleted = "deleted"
	claimActionSkipped = "skipped"
)

// vpnAccountTimeout bounds the call to the NasNet API for the router's VPN account.
const vpnAccountTimeout = 30 * time.Second

const (
	claimRetryFirstDelay     = 20 * time.Second
	claimRetryInterval       = 2 * time.Minute
	claimHandshakeTimeout    = 20 * time.Second
	claimHandshakePoll       = 2 * time.Second
	claimHandshakeMaxAge     = 3 * time.Minute
	claimRetryAttemptTimeout = 90 * time.Second
)

var claimHandshakeAgePattern = regexp.MustCompile(`^(\d+(ms|w|d|h|m|s))+$`)

var claimRetries = struct {
	sync.Mutex
	clients map[string]*routeros.Client
}{clients: make(map[string]*routeros.Client)}

const failoverEnrollFailedMessage = "The VPN client was added, but its failover setup (routes, pinned LAN segments) failed: %v"

const fallbackAccountWarning = "This VPN client uses the shared fallback account because NasNet could not provide your own. Replace its credentials immediately."

// vpnLANAddressList is the firewall address list the VPN routing rules match
// on as src-address-list, set up by the wizard template.
const (
	VpnLANAddressList = "VPN-LAN"
	L2tpServerComment = "l2tp-server"
)

// L2tpServerRuleSpecs lists the rules L2TP-over-IPsec needs: accept/mark rules for the L2TP data port itself (udp/1701) plus the IPsec
// negotiation traffic that carries it: IKE (udp/500), NAT-T (udp/4500), and ESP (protocol ipsec-esp, no port).
var L2tpServerRuleSpecs = []L2tpRuleSpec{
	{Protocol: "udp", DstPort: "1701", Suffix: ""},
	{Protocol: "udp", DstPort: "500", Suffix: "-ike"},
	{Protocol: "udp", DstPort: "4500", Suffix: "-nat-t"},
	{Protocol: "ipsec-esp", DstPort: "", Suffix: "-esp"},
}

var ovpnServerPool = &OvpnServerPool{
	activeTasks: make(map[string]*OvpnServerTask),
}

// VpnServerAllowedInterfaceList is the interface list every VPN server's
// firewall accept rule restricts connections to.
const VpnServerAllowedInterfaceList = "Domestic-WAN"

var sstpServerPool = &SstpServerPool{
	activeTasks: make(map[string]*SstpServerTask),
}

// wireGuardNameGenerationAttempts bounds how many random candidates
// generateUniqueWireGuardInterfaceName tries before giving up.
const wireGuardNameGenerationAttempts = 10

// wireGuardRecentHandshakeThreshold is how recent a peer's last handshake
// must be for the interface to be considered actively connected.
const wireGuardRecentHandshakeThreshold = 3 * time.Minute

// wireGuardPeerCreationLocks holds one *sync.Mutex per WireGuard interface
// name, lazily created. Locking on the interface name (rather than a single
// global lock) serializes peer creation for that interface only, so
// concurrent requests for the same interface can't race to pick and create
// the same clientAddress, while requests against different interfaces still
// proceed independently.
var wireGuardPeerCreationLocks sync.Map

// activeWireGuardPeerHandshakeMaxAgeSeconds bounds how stale a WireGuard
// peer's last handshake may be for ToActiveVPNConnectionsResponse to still
// consider it actively connected.
const activeWireGuardPeerHandshakeMaxAgeSeconds = 5 * 60

// vpnClientOrder lists the VPN clients that come first in the client list, in order; every other client follows them.
var vpnClientOrder = [...]string{"L2TP-VPN-1", "WG-VPN-1", "L2TP-VPN-2", "WG-VPN-2", "L2TP-VPN-3", "WG-VPN-3"}
