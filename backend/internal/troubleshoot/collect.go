package troubleshoot

import (
	"context"
	"fmt"
	"log"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"nasnet-panel/internal/failover"
	"nasnet-panel/pkg/routeros"
	"nasnet-panel/pkg/utils"

	ros "nasnet-panel/pkg/rosapi"
)

// router is what the check needs of a RouterOS client.
type router interface {
	GetAll(path string, args ...string) ([]map[string]string, error)
	Execute(command string, args ...string) (*ros.Reply, error)
	ListDNSForwarders() ([]routeros.DNSForwarder, error)
	GetClockInfo() (*routeros.ClockInfo, error)
	GetNTPConfig() (*routeros.NTPConfig, error)
}

type timeQuery func(ctx context.Context, server string, timeout time.Duration) (time.Time, error)

type row = map[string]string

// answer is the result of a test, which stays unknown when it was not made or proves nothing.
type answer int

const (
	unknown answer = iota
	works
	fails
)

// wanLink is the state of the Foreign or the Domestic link.
type wanLink struct {
	name       string
	iface      string
	wifi       bool
	disabled   bool
	running    bool
	address    string
	dhcpID     string
	dhcpBound  bool
	gateway    string
	oldRoutes  map[string]string // the .id of a route with an old gateway, and the gateway it should have
	internet   answer
	dishAnswer bool
}

// vpnClient is the state of an enabled VPN client, or of one that waits for a route to its server.
type vpnClient struct {
	name      string
	server    string
	protocol  string
	ipsec     bool
	pending   bool
	connected bool
	routed    bool
	oldRoute  bool // the route to its server has the old gateway of the Foreign link
	traffic   answer
	stale     []string // the .id of each connection that holds the tunnel back
}

// snapshot is everything the findings are derived from.
type snapshot struct {
	foreign  *wanLink
	domestic *wanLink
	vpns     []vpnClient

	clock answer

	dns map[string]answer // by link, for the links that have probes

	domesticListSize    int
	domesticListLoading bool

	vpnTable          bool
	vpnRule           bool
	vpnRuleID         string // a rule that is there but disabled
	unguardedDNS      []string
	missingLeakDrops  []string
	disabledLeakDrops []string // .id
	brokenLeakDrops   []string // the .id of each rule that has the comment but does not block the connections
	hasRefreshScript  bool
}

type collector struct {
	ctx    context.Context //nolint:containedctx // lives for one check only
	router router
	routes []row
}

func collect(ctx context.Context, client router, query timeQuery) (*snapshot, error) {
	c := &collector{ctx: ctx, router: client}
	snap := &snapshot{dns: map[string]answer{}}

	routes, err := client.GetAll("/ip/route")
	if err != nil {
		return nil, fmt.Errorf("failed to list the routes: %w", err)
	}
	c.routes = routes

	for _, step := range []func(*snapshot) error{c.readWANs, c.readVPNs, c.readDNS, c.readDomesticList, c.readLeakGuards} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := step(snap); err != nil {
			return nil, err
		}
	}
	snap.clock, err = c.readClock(query)
	return snap, err
}

func (c *collector) readWANs(snap *snapshot) error {
	interfaces, err := c.router.GetAll("/interface")
	if err != nil {
		return fmt.Errorf("failed to list the interfaces: %w", err)
	}
	addresses, err := c.router.GetAll("/ip/address")
	if err != nil {
		return fmt.Errorf("failed to list the addresses: %w", err)
	}
	dhcpClients, err := c.router.GetAll("/ip/dhcp-client")
	if err != nil {
		return fmt.Errorf("failed to list the DHCP clients: %w", err)
	}

	for _, iface := range interfaces {
		var link *wanLink
		switch iface["comment"] {
		case foreignWANComment:
			link = &wanLink{name: LinkForeign}
			snap.foreign = link
		case domesticWANComment:
			link = &wanLink{name: LinkDomestic}
			snap.domestic = link
		default:
			continue
		}
		link.iface = iface["name"]
		link.wifi = iface["type"] == typeWiFi
		link.disabled = iface["disabled"] == yes
		link.running = iface["running"] == yes

		for _, address := range addresses {
			if address["interface"] == link.iface && address["disabled"] != yes && address["invalid"] != yes {
				link.address, _, _ = strings.Cut(address["address"], "/")
			}
		}
		for _, dhcp := range dhcpClients {
			if dhcp["interface"] == link.iface && dhcp["disabled"] != yes {
				link.dhcpID = dhcp[".id"]
				link.dhcpBound = dhcp["status"] == dhcpBound
				link.gateway = dhcp["gateway"]
			}
		}
		link.oldRoutes = c.oldRoutes(link)
	}

	servers := c.endpointIPs()
	if link := snap.foreign; link != nil && link.running && link.address != "" {
		var targets []pingTarget
		if ip := c.testIP(foreignRouteComment); ip != "" {
			targets = append(targets, pingTarget{address: ip})
		}
		if c.hasDefaultRoute() && hasAddress(addresses, foreignSourceIP) {
			targets = append(targets, pingTarget{address: foreignSecondIP, source: foreignSourceIP})
		}
		for _, ip := range servers {
			targets = append(targets, pingTarget{address: ip})
		}
		link.internet = c.reaches(targets, link.gateway)
		if link.internet == fails {
			link.dishAnswer = c.ping(pingTarget{address: dishIP}) == works
		}
	}
	if link := snap.domestic; link != nil && link.running && link.address != "" {
		var targets []pingTarget
		if ip := c.testIP(domesticRouteComment); ip != "" {
			targets = append(targets, pingTarget{address: ip})
		}
		if c.hasDefaultRoute() {
			targets = append(targets, pingTarget{address: domesticSecondIP, source: link.address})
		}
		link.internet = c.reaches(targets, link.gateway)
	}
	return nil
}

func hasAddress(addresses []row, ip string) bool {
	for _, address := range addresses {
		if found, _, _ := strings.Cut(address["address"], "/"); found == ip && address["disabled"] != yes {
			return true
		}
	}
	return false
}

// oldRoutes returns the routes of a link that don't use the gateway its DHCP client holds now.
func (c *collector) oldRoutes(link *wanLink) map[string]string {
	old := map[string]string{}
	if !link.dhcpBound || net.ParseIP(link.gateway) == nil {
		return old
	}
	viaInterface := link.gateway + "%" + link.iface
	for _, route := range c.routes {
		if route["gateway"] == "" || route["dynamic"] == yes {
			continue
		}
		comment, want := route["comment"], ""
		switch {
		case link.name == LinkDomestic && comment == domesticRouteComment:
			want = viaInterface
		case link.name != LinkForeign:
		case comment == foreignRouteComment, comment == dishRouteComment,
			strings.HasPrefix(comment, vpnEndpointComment) && strings.Contains(route["gateway"], "%"):
			want = viaInterface
		case comment == foreignVPNRouteComment:
			want = link.gateway
		}
		if want != "" && route["gateway"] != want {
			old[route[".id"]] = want
		}
	}
	return old
}

// testIP returns the address that the main table routes through the link with the route comment only.
func (c *collector) testIP(comment string) string {
	for _, route := range c.routes {
		if route["comment"] == comment && route["routing-table"] == mainTable && route["dst-address"] != defaultRoute &&
			route["disabled"] != yes {
			return strings.TrimSuffix(route["dst-address"], "/32")
		}
	}
	return ""
}

func (c *collector) hasDefaultRoute() bool {
	for _, route := range c.routes {
		if route["routing-table"] == mainTable && route["dst-address"] == defaultRoute && route["active"] == yes {
			return true
		}
	}
	return false
}

// endpointIPs returns the first addresses of VPN servers, which are routed through the Foreign link only.
func (c *collector) endpointIPs() []string {
	var ips []string
	for _, route := range c.routes {
		if len(ips) < maxEndpointPings && isEndpointRoute(route) {
			ips = append(ips, strings.TrimSuffix(route["dst-address"], "/32"))
		}
	}
	return ips
}

func isEndpointRoute(route row) bool {
	return strings.HasPrefix(route["comment"], vpnEndpointComment) && !strings.HasPrefix(route["comment"], vpnEndpointGuardComment) &&
		route["gateway"] != "" && route["disabled"] != yes
}

type pingTarget struct {
	address string
	source  string
	iface   string
}

// ping reports whether any of a few pings to the target was answered.
func (c *collector) ping(target pingTarget) answer {
	args := []string{"=address=" + target.address, "=count=" + pingCount, "=interval=" + pingInterval}
	if target.source != "" {
		args = append(args, "=src-address="+target.source)
	}
	if target.iface != "" {
		args = append(args, "=interface="+target.iface)
	}
	reply, err := c.router.Execute("/tool/ping", args...)
	if err != nil {
		log.Printf("troubleshoot: failed to ping %s: %v", target.address, err)
		return unknown
	}
	for _, sentence := range reply.Re {
		if received, err := strconv.Atoi(sentence.Map["received"]); err == nil && received > 0 {
			return works
		}
	}
	return fails
}

// reaches reports whether a link reaches the internet. One answer proves that it does. It only counts as
// down when two independent addresses don't answer, where the gateway can be one of them: it proves
// nothing when it answers, as the internet starts behind it.
func (c *collector) reaches(targets []pingTarget, gateway string) answer {
	failed := 0
	for _, target := range targets {
		switch c.ping(target) {
		case works:
			return works
		case fails:
			failed++
		}
	}
	if failed == 1 && net.ParseIP(gateway) != nil && c.ping(pingTarget{address: gateway}) == fails {
		failed++
	}
	if failed > 1 {
		return fails
	}
	return unknown
}

func (c *collector) readVPNs(snap *snapshot) error {
	members, err := c.router.GetAll("/interface/list/member")
	if err != nil {
		return fmt.Errorf("failed to list the interface list members: %w", err)
	}
	pending, tunnels := map[string]bool{}, map[string]bool{}
	for _, member := range members {
		switch member["list"] {
		case pendingVPNList:
			pending[member["interface"]] = true
		case vpnInterfaceList:
			tunnels[member["interface"]] = true
		}
	}

	var vpns []vpnClient
	for _, protocol := range []string{"l2tp", "sstp"} {
		clients, err := c.router.GetAll("/interface/" + protocol + "-client")
		if err != nil {
			return fmt.Errorf("failed to list the %s clients: %w", protocol, err)
		}
		for _, client := range clients {
			name := client["name"]
			if client["disabled"] == yes && !pending[name] {
				continue
			}
			vpns = append(vpns, vpnClient{
				name: name, server: client["connect-to"], protocol: protocol, pending: pending[name],
				ipsec:     client["use-ipsec"] == yes || client["use-ipsec"] == "yes" || client["use-ipsec"] == "required",
				connected: client["running"] == yes,
			})
		}
	}
	wireGuards, err := c.readWireGuards(tunnels, pending)
	if err != nil {
		return err
	}
	vpns = append(vpns, wireGuards...)
	snap.vpns = vpns

	// Servers that share an address also share a route, which only has the name of one of them.
	routed, outdated := map[string]bool{}, map[string]bool{}
	for _, route := range c.routes {
		if !isEndpointRoute(route) {
			continue
		}
		old := false
		if snap.foreign != nil {
			_, old = snap.foreign.oldRoutes[route[".id"]]
		}
		for _, server := range []string{
			strings.TrimPrefix(route["comment"], vpnEndpointComment), strings.TrimSuffix(route["dst-address"], "/32"),
		} {
			routed[server] = true
			outdated[server] = outdated[server] || old
		}
	}
	foreignDown := snap.foreign == nil || !snap.foreign.running || snap.foreign.address == "" || snap.foreign.internet == fails
	for i := range snap.vpns {
		vpn := &snap.vpns[i]
		vpn.server = strings.TrimSpace(strings.TrimSuffix(vpn.server, "@VRF-TunnelEnds"))
		vpn.routed, vpn.oldRoute = routed[vpn.server], outdated[vpn.server]
		if !vpn.routed && net.ParseIP(vpn.server) == nil {
			addresses, err := c.cachedAddresses(vpn.server)
			if err != nil {
				return err
			}
			vpn.routed = slices.ContainsFunc(addresses, func(ip string) bool { return routed[ip] })
			vpn.oldRoute = slices.ContainsFunc(addresses, func(ip string) bool { return outdated[ip] })
		}
		if vpn.pending || foreignDown {
			continue
		}
		vpn.traffic = fails
		if vpn.protocol != typeWireGuard && !vpn.connected {
			continue
		}
		for _, ip := range vpnTestIPs {
			if vpn.traffic = c.ping(pingTarget{address: ip, iface: vpn.name}); vpn.traffic == works {
				break
			}
		}
	}
	return nil
}

// cachedAddresses returns the addresses the router's DNS cache holds for a name, also behind aliases.
func (c *collector) cachedAddresses(name string) ([]string, error) {
	var addresses []string
	for range maxDNSAliases {
		entries, err := c.router.GetAll("/ip/dns/cache", "?=name="+name)
		if err != nil {
			return nil, fmt.Errorf("failed to look up a VPN server in the DNS cache: %w", err)
		}
		alias := ""
		for _, entry := range entries {
			switch entry["type"] {
			case "A":
				addresses = append(addresses, entry["data"])
			case "CNAME":
				alias = strings.TrimSuffix(entry["data"], ".")
			}
		}
		if alias == "" {
			break
		}
		name = alias
	}
	return addresses, nil
}

func (c *collector) readWireGuards(tunnels, pending map[string]bool) ([]vpnClient, error) {
	interfaces, err := c.router.GetAll("/interface/wireguard")
	if err != nil {
		return nil, fmt.Errorf("failed to list the WireGuard interfaces: %w", err)
	}
	peers, err := c.router.GetAll("/interface/wireguard/peers")
	if err != nil {
		return nil, fmt.Errorf("failed to list the WireGuard peers: %w", err)
	}
	own, err := c.ownAddresses()
	if err != nil {
		return nil, err
	}

	var vpns []vpnClient
	for _, iface := range interfaces {
		name := iface["name"]
		if !tunnels[name] || (iface["disabled"] == yes && !pending[name]) {
			continue
		}
		vpn := vpnClient{name: name, protocol: typeWireGuard, pending: pending[name]}
		for _, peer := range peers {
			if peer["interface"] != name || peer["disabled"] == yes {
				continue
			}
			vpn.server = peer["endpoint-address"]
			age := time.Duration(utils.RouterOSDurationSeconds(peer["last-handshake"])) * time.Second
			vpn.connected = peer["last-handshake"] != "" && age <= maxHandshakeAge
			if vpn.connected || peer["current-endpoint-address"] == "" {
				continue
			}
			vpn.stale, err = c.staleConnections(net.JoinHostPort(peer["current-endpoint-address"], peer["current-endpoint-port"]), own)
			if err != nil {
				return nil, err
			}
		}
		vpns = append(vpns, vpn)
	}
	return vpns, nil
}

func (c *collector) ownAddresses() (map[string]bool, error) {
	addresses, err := c.router.GetAll("/ip/address")
	if err != nil {
		return nil, fmt.Errorf("failed to list the addresses: %w", err)
	}
	wans := map[string]bool{}
	members, err := c.router.GetAll("/interface/list/member", "?=list=Foreign-WAN")
	if err != nil {
		return nil, fmt.Errorf("failed to list the Foreign interfaces: %w", err)
	}
	for _, member := range members {
		wans[member["interface"]] = true
	}
	own := map[string]bool{}
	for _, address := range addresses {
		if wans[address["interface"]] && address["disabled"] != yes {
			ip, _, _ := strings.Cut(address["address"], "/")
			own[ip] = true
		}
	}
	return own, nil
}

// staleConnections returns the unanswered connections to a WireGuard server whose replies would go to an
// address the Foreign link doesn't have. They were opened while the link was down or had another address,
// and the tunnel's own retries keep them alive.
func (c *collector) staleConnections(server string, own map[string]bool) ([]string, error) {
	if len(own) == 0 {
		return nil, nil
	}
	connections, err := c.router.GetAll("/ip/firewall/connection", "?=protocol=udp", "?=dst-address="+server)
	if err != nil {
		return nil, fmt.Errorf("failed to list the connections to a VPN server: %w", err)
	}
	var stale []string
	for _, connection := range connections {
		replyTo, _, _ := strings.Cut(connection["reply-dst-address"], ":")
		if replies := connection["repl-packets"]; (replies == "" || replies == "0") && replyTo != "" && !own[replyTo] {
			stale = append(stale, connection[".id"])
		}
	}
	return stale, nil
}

// readDNS takes the state of the DNS servers from the probes the router runs itself.
func (c *collector) readDNS(snap *snapshot) error {
	probes, err := c.router.GetAll("/tool/netwatch")
	if err != nil {
		return fmt.Errorf("failed to list the Netwatch probes: %w", err)
	}
	for _, probe := range probes {
		link, known := dnsProbes[probe["comment"]]
		if !known || probe["disabled"] == yes {
			continue
		}
		switch routeros.NetwatchStatus(probe["status"]) {
		case routeros.NetwatchStatusUp:
			snap.dns[link] = works
		case routeros.NetwatchStatusDown:
			if _, probed := snap.dns[link]; !probed {
				snap.dns[link] = fails
			}
		default:
			if snap.dns[link] != works {
				snap.dns[link] = unknown
			}
		}
	}
	return nil
}

func (c *collector) readDomesticList(snap *snapshot) error {
	if snap.domestic == nil {
		return nil
	}
	reply, err := c.router.Execute("/ip/firewall/address-list/print", "=count-only", "?=list="+domesticList)
	if err != nil {
		return fmt.Errorf("failed to count the domestic addresses: %w", err)
	}
	if reply.Done == nil {
		return fmt.Errorf("the router did not count the domestic addresses")
	}
	if snap.domesticListSize, err = strconv.Atoi(reply.Done.Map["ret"]); err != nil {
		return fmt.Errorf("failed to read the number of domestic addresses: %w", err)
	}
	running, err := c.router.GetAll("/system/script/environment", "?=name="+domesticListRunning)
	if err != nil {
		return fmt.Errorf("failed to read the state of the domestic address update: %w", err)
	}
	snap.domesticListLoading = len(running) > 0 && running[0]["value"] == yes
	return nil
}

func (c *collector) readLeakGuards(snap *snapshot) error {
	scripts, err := c.router.GetAll("/system/script", "=.proplist=name", "?=name="+vpnRefreshScript)
	if err != nil {
		return fmt.Errorf("failed to look for the VPN refresh script: %w", err)
	}
	snap.hasRefreshScript = len(scripts) > 0

	tables, err := c.router.GetAll("/routing/table", "?=name="+vpnRoutingMark)
	if err != nil {
		return fmt.Errorf("failed to look for the VPN routing table: %w", err)
	}
	snap.vpnTable = len(tables) > 0
	rules, err := c.router.GetAll("/routing/rule")
	if err != nil {
		return fmt.Errorf("failed to list the routing rules: %w", err)
	}
	for _, rule := range rules {
		if rule["routing-mark"] != vpnRoutingMark || rule["table"] != vpnRoutingMark || rule["action"] != lookupOnlyAction ||
			narrowed(rule, "src-address", "dst-address", "interface", "min-prefix") {
			continue
		}
		if rule["disabled"] == yes {
			snap.vpnRuleID = rule[".id"]
		} else {
			snap.vpnRule = true
		}
	}

	if len(snap.vpns) == 0 {
		return nil
	}
	forwarders, err := c.router.ListDNSForwarders()
	if err != nil {
		return err
	}
	guarded := map[string]bool{}
	for _, route := range c.routes {
		if route["routing-table"] == mainTable && route["gateway"] == "" && route["disabled"] != yes && route["dynamic"] != yes {
			guarded[route["dst-address"]] = true
		}
	}
	for _, address := range failover.ResolverAddresses(forwarders) {
		if !guarded[address+"/32"] {
			snap.unguardedDNS = append(snap.unguardedDNS, address)
		}
	}
	return c.readLeakDrops(snap)
}

// narrowed tells whether a rule only covers a part of the traffic because one of the fields is set.
func narrowed(rule row, fields ...string) bool {
	return slices.ContainsFunc(fields, func(field string) bool { return rule[field] != "" })
}

// dropsLeaks tells whether a firewall rule keeps the connections its comment names off the Domestic link. The
// WireGuard ports are left out, as the router itself updates them every few minutes.
func dropsLeaks(rule row) bool {
	if rule["action"] != "drop" || rule["protocol"] != "udp" || rule["out-interface-list"] != domesticWANList ||
		narrowed(rule, "src-address", "dst-address", "src-address-list", "dst-address-list", "out-interface") {
		return false
	}
	if rule["comment"] == leakDropWireGuard {
		return true
	}
	if state := rule["connection-state"]; state != "" && !slices.Contains(strings.Split(state, ","), "new") {
		return false
	}
	ports := strings.Split(rule["dst-port"], ",")
	if rule["comment"] == leakDropL2TP {
		return slices.Contains(ports, "1701")
	}
	return slices.Contains(ports, "500") && slices.Contains(ports, "4500")
}

func (c *collector) readLeakDrops(snap *snapshot) error {
	if snap.domestic == nil {
		return nil
	}
	rules, err := c.router.GetAll("/ip/firewall/filter", "?=chain=output")
	if err != nil {
		return fmt.Errorf("failed to list the firewall rules: %w", err)
	}
	needed := map[string]bool{}
	for i := range snap.vpns {
		switch snap.vpns[i].protocol {
		case typeWireGuard:
			needed[leakDropWireGuard] = true
		case "l2tp":
			needed[leakDropL2TP] = true
			if snap.vpns[i].ipsec {
				needed[leakDropIPsec] = true
			}
		}
	}
	for _, comment := range []string{leakDropL2TP, leakDropIPsec, leakDropWireGuard} {
		if !needed[comment] {
			continue
		}
		enabled, disabledID, broken := false, "", []string(nil)
		for _, rule := range rules {
			if rule["comment"] != comment {
				continue
			}
			switch {
			case !dropsLeaks(rule):
				broken = append(broken, rule[".id"])
			case rule["disabled"] == yes:
				disabledID = rule[".id"]
			default:
				enabled = true
			}
		}
		if enabled {
			continue
		}
		snap.missingLeakDrops = append(snap.missingLeakDrops, strings.TrimPrefix(comment, "VPN leak drop "))
		snap.brokenLeakDrops = append(snap.brokenLeakDrops, broken...)
		if disabledID != "" {
			snap.disabledLeakDrops = append(snap.disabledLeakDrops, disabledID)
		}
	}
	return nil
}

// readClock compares the router's clock with an NTP server, unless the router follows one itself.
func (c *collector) readClock(query timeQuery) (answer, error) {
	ntp, err := c.router.GetNTPConfig()
	if err != nil {
		return unknown, err
	}
	if ntp.Status == ntpSynchronized {
		return works, nil
	}
	clock, err := c.router.GetClockInfo()
	if err != nil {
		return unknown, err
	}
	readAt := time.Now()
	for _, server := range defaultNTPServers {
		now, err := query(c.ctx, server, ntpQueryTimeout)
		if err != nil {
			continue
		}
		// Asking the server takes time, so go back to the moment the router's clock was read.
		offset, err := clock.OffsetFrom(now.Add(-time.Since(readAt)))
		if err != nil {
			return unknown, err
		}
		if offset.Abs() > maxClockOffset {
			return fails, nil
		}
		return works, nil
	}
	return unknown, nil
}
