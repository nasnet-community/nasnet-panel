package routeros

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	vpnEndpointLookupList     = "VPNE-Lookup"
	vpnEndpointList           = "VPNE"
	vpnEndpointComment        = "VPN endpoint "
	vpnEndpointGuardComment   = "VPN endpoint guard "
	vpnEndpointRuleComment    = "VPN endpoints follow the main table"
	vpnEndpointWANComment     = "Route-to-Foreign-Foreign Link"
	vpnEndpointWANTable       = "to-Foreign"
	vpnEndpointDNSForwarder   = "Foreign"
	vpnEndpointGuardDistance  = "254"
	vpnEndpointLookupAttempts = 20
	vpnEndpointLookupInterval = 500 * time.Millisecond
	legacyVRFSuffix           = "@VRF-TunnelEnds"
)

var vpnEndpointLock sync.Mutex

// EnsureVPNEndpointRoutes routes every IPv4 address of a VPN server through the Foreign gateway and
// interface, with a blackhole behind each route so the tunnel cannot leave another way.
func (c *Client) EnsureVPNEndpointRoutes(server string) error {
	vpnEndpointLock.Lock()
	defer vpnEndpointLock.Unlock()

	host := endpointHost(server)
	if host == "" {
		return nil
	}
	ips, err := c.resolveVPNEndpoint(host)
	if err != nil {
		return err
	}
	return c.addVPNEndpoints(endpointsByIP(host, ips))
}

func (c *Client) ensureVPNClientEndpointRoutes(name string) error {
	var servers []string
	for path, lookup := range map[string]struct{ filter, property string }{
		"/interface/l2tp-client":     {"?=name=", "connect-to"},
		"/interface/sstp-client":     {"?=name=", "connect-to"},
		"/interface/wireguard/peers": {"?=interface=", "endpoint-address"},
	} {
		items, err := c.GetAll(path, lookup.filter+name)
		if err != nil {
			return fmt.Errorf("failed to read the server address of %s: %w", name, err)
		}
		for _, item := range items {
			servers = append(servers, item[lookup.property])
		}
	}
	for _, server := range servers {
		if err := c.EnsureVPNEndpointRoutes(server); err != nil {
			return err
		}
	}
	return nil
}

// SyncVPNEndpointRoutes makes the endpoint routes match the VPN clients the router has now. The routes
// of a server whose name cannot be resolved are left as they are, and so is an old address of a server
// while a connection to it is open. Nothing is removed when adding the current routes fails.
func (c *Client) SyncVPNEndpointRoutes() error {
	vpnEndpointLock.Lock()
	defer vpnEndpointLock.Unlock()

	hosts, err := c.vpnEndpointHosts()
	if err != nil {
		return err
	}

	var errs []error
	desired := make(map[string]string)
	failed := make(map[string]bool)
	for _, host := range hosts {
		ips, err := c.resolveVPNEndpoint(host)
		if err != nil {
			failed[host] = true
			errs = append(errs, err)
			continue
		}
		for ip, name := range endpointsByIP(host, ips) {
			desired[ip] = name
		}
	}

	if err := c.addVPNEndpoints(desired); err != nil {
		return errors.Join(append(errs, err)...)
	}
	errs = append(errs, c.removeStaleVPNEndpoints(hosts, desired, failed))
	return errors.Join(errs...)
}

func endpointHost(server string) string {
	return strings.TrimSpace(strings.TrimSuffix(server, legacyVRFSuffix))
}

func endpointsByIP(host string, ips []string) map[string]string {
	endpoints := make(map[string]string, len(ips))
	for _, ip := range ips {
		endpoints[ip] = host
	}
	return endpoints
}

func (c *Client) vpnEndpointHosts() ([]string, error) {
	var hosts []string
	for _, path := range []string{"/interface/l2tp-client", "/interface/sstp-client"} {
		clients, err := c.GetAll(path)
		if err != nil {
			return nil, fmt.Errorf("failed to list %s: %w", path, err)
		}
		for _, client := range clients {
			hosts = append(hosts, endpointHost(client["connect-to"]))
		}
	}

	members, err := c.GetAll("/interface/list/member", "?=list=VPN-WAN")
	if err != nil {
		return nil, fmt.Errorf("failed to list the VPN client interfaces: %w", err)
	}
	tunnels := make(map[string]bool, len(members))
	for _, member := range members {
		tunnels[member["interface"]] = true
	}
	peers, err := c.GetAll("/interface/wireguard/peers")
	if err != nil {
		return nil, fmt.Errorf("failed to list WireGuard peers: %w", err)
	}
	for _, peer := range peers {
		if tunnels[peer["interface"]] {
			hosts = append(hosts, endpointHost(peer["endpoint-address"]))
		}
	}

	slices.Sort(hosts)
	hosts = slices.Compact(hosts)
	return slices.DeleteFunc(hosts, func(host string) bool { return host == "" }), nil
}

func (c *Client) foreignGateway() (string, error) {
	routes, err := c.GetAll("/ip/route", "?=comment="+vpnEndpointWANComment, "?=routing-table="+vpnEndpointWANTable,
		"?=dst-address=0.0.0.0/0")
	if err != nil {
		return "", fmt.Errorf("failed to read the Foreign default route: %w", err)
	}
	for _, route := range routes {
		if strings.Contains(route["gateway"], "%") {
			return route["gateway"], nil
		}
	}
	return "", errors.New("the router has no Foreign default route with a gateway and interface")
}

func (c *Client) resolveVPNEndpoint(host string) ([]string, error) {
	if ip := net.ParseIP(host); ip != nil {
		if ip.To4() == nil {
			return nil, nil
		}
		return []string{ip.String()}, nil
	}

	if err := c.ensureVPNEndpointForwarding(host); err != nil {
		return nil, err
	}
	if err := c.clearVPNEndpointLookup(); err != nil {
		return nil, err
	}
	if _, err := c.Add("/ip/firewall/address-list", "=list="+vpnEndpointLookupList, "=address="+host); err != nil {
		return nil, fmt.Errorf("failed to look up VPN server %s: %w", host, err)
	}

	var ips []string
	var lookupErr error
	for range vpnEndpointLookupAttempts {
		time.Sleep(vpnEndpointLookupInterval)
		entries, err := c.GetAll("/ip/firewall/address-list", "?=list="+vpnEndpointLookupList)
		if err != nil {
			lookupErr = fmt.Errorf("failed to read the addresses of VPN server %s: %w", host, err)
			break
		}
		var found []string
		for _, entry := range entries {
			if ip := net.ParseIP(entry["address"]); ip != nil && ip.To4() != nil {
				found = append(found, ip.String())
			}
		}
		slices.Sort(found)
		if len(found) > 0 && slices.Equal(found, ips) {
			break
		}
		ips = found
	}

	if err := errors.Join(lookupErr, c.clearVPNEndpointLookup()); err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("VPN server %s did not resolve to an IPv4 address", host)
	}
	return ips, nil
}

func (c *Client) ensureVPNEndpointForwarding(host string) error {
	existing, err := c.GetAll("/ip/dns/static", "?=name="+host)
	if err != nil {
		return fmt.Errorf("failed to read the static DNS entries of %s: %w", host, err)
	}
	if len(existing) > 0 {
		return nil
	}
	forwarders, err := c.GetAll("/ip/dns/forwarders", "?=name="+vpnEndpointDNSForwarder)
	if err != nil {
		return fmt.Errorf("failed to read the DNS forwarders: %w", err)
	}
	if len(forwarders) == 0 {
		return nil
	}
	if _, err := c.Add("/ip/dns/static", "=name="+host, "=type=FWD", "=forward-to="+vpnEndpointDNSForwarder,
		"=comment="+vpnEndpointComment+host); err != nil {
		return fmt.Errorf("failed to forward DNS queries for %s: %w", host, err)
	}
	return nil
}

func (c *Client) clearVPNEndpointLookup() error {
	entries, err := c.GetAll("/ip/firewall/address-list", "?=list="+vpnEndpointLookupList, "?=dynamic=false")
	if err != nil {
		return fmt.Errorf("failed to list %s: %w", vpnEndpointLookupList, err)
	}
	for _, entry := range entries {
		if _, err := c.Remove("/ip/firewall/address-list", "=.id="+entry[".id"]); err != nil {
			return fmt.Errorf("failed to clear %s: %w", vpnEndpointLookupList, err)
		}
	}
	return nil
}

func (c *Client) addVPNEndpoints(endpoints map[string]string) error {
	if len(endpoints) == 0 {
		return nil
	}
	if err := c.ensureVPNEndpointRule(); err != nil {
		return err
	}

	routes, err := c.GetAll("/ip/route")
	if err != nil {
		return fmt.Errorf("failed to list IP routes: %w", err)
	}
	present := make(map[string]bool, len(routes))
	current := make(map[string]map[string]string, len(routes))
	for _, route := range routes {
		switch {
		case strings.HasPrefix(route["comment"], vpnEndpointGuardComment):
			present["guard "+route["dst-address"]] = true
		case strings.HasPrefix(route["comment"], vpnEndpointComment):
			current[route["dst-address"]] = route
		}
	}
	entries, err := c.GetAll("/ip/firewall/address-list", "?=list="+vpnEndpointList)
	if err != nil {
		return fmt.Errorf("failed to list %s: %w", vpnEndpointList, err)
	}
	for _, entry := range entries {
		present["entry "+entry["address"]] = true
	}

	gateway, gatewayErr := c.foreignGateway()

	for ip, host := range endpoints {
		destination := ip + "/32"
		if !present["guard "+destination] {
			if _, err := c.Add("/ip/route", "=dst-address="+destination, "=blackhole=", "=distance="+vpnEndpointGuardDistance,
				"=scope=30", "=comment="+vpnEndpointGuardComment+host); err != nil {
				return fmt.Errorf("failed to add the blackhole route for VPN server %s: %w", host, err)
			}
		}
		route, routed := current[destination]
		switch {
		case gatewayErr != nil:
		case !routed:
			if _, err := c.Add("/ip/route", "=dst-address="+destination, "=gateway="+gateway,
				"=comment="+vpnEndpointComment+host); err != nil {
				return fmt.Errorf("failed to add the route for VPN server %s: %w", host, err)
			}
		case route["gateway"] != gateway:
			if _, err := c.Set("/ip/route", "=.id="+route[".id"], "=gateway="+gateway); err != nil {
				return fmt.Errorf("failed to update the route for VPN server %s: %w", host, err)
			}
		}
		if !present["entry "+ip] {
			if _, err := c.Add("/ip/firewall/address-list", "=list="+vpnEndpointList, "=address="+ip,
				"=comment="+vpnEndpointComment+host); err != nil {
				return fmt.Errorf("failed to list VPN server %s: %w", host, err)
			}
		}
	}
	return gatewayErr
}

func (c *Client) ensureVPNEndpointRule() error {
	rules, err := c.GetAll("/ip/firewall/mangle", "?=chain=output")
	if err != nil {
		return fmt.Errorf("failed to list mangle rules: %w", err)
	}
	before := ""
	for _, rule := range rules {
		if rule["comment"] == vpnEndpointRuleComment {
			return nil
		}
		if before == "" && rule["action"] != "accept" {
			before = rule[".id"]
		}
	}
	args := []string{"=chain=output", "=action=accept", "=dst-address-list=" + vpnEndpointList, "=comment=" + vpnEndpointRuleComment}
	if before != "" {
		args = append(args, "=place-before="+before)
	}
	if _, err := c.Add("/ip/firewall/mangle", args...); err != nil {
		return fmt.Errorf("failed to add the VPN endpoint mangle rule: %w", err)
	}
	return nil
}

func (c *Client) removeStaleVPNEndpoints(hosts []string, desired map[string]string, failed map[string]bool) error {
	used := make(map[string]bool, len(hosts))
	for _, host := range hosts {
		used[host] = true
	}
	var connected map[string]bool
	var connectedErr error
	inUse := func(ip string) bool {
		if connected == nil && connectedErr == nil {
			connected, connectedErr = c.connectedAddresses()
		}
		return connectedErr != nil || connected[ip]
	}
	stale := func(address, comment string) bool {
		host, ok := strings.CutPrefix(comment, vpnEndpointGuardComment)
		if !ok {
			host, ok = strings.CutPrefix(comment, vpnEndpointComment)
		}
		if !ok || failed[host] {
			return false
		}
		ip := strings.TrimSuffix(address, "/32")
		if _, wanted := desired[ip]; wanted {
			return false
		}
		return !used[host] || !inUse(ip)
	}

	var errs []error
	for path, property := range map[string]string{"/ip/route": "dst-address", "/ip/firewall/address-list": "address"} {
		items, err := c.GetAll(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to list %s: %w", path, err))
			continue
		}
		for _, item := range items {
			if stale(item[property], item["comment"]) {
				if _, err := c.Remove(path, "=.id="+item[".id"]); err != nil {
					errs = append(errs, fmt.Errorf("failed to remove a stale VPN endpoint from %s: %w", path, err))
				}
			}
		}
	}

	errs = append(errs, connectedErr)

	entries, err := c.GetAll("/ip/dns/static", "?=type=FWD")
	if err != nil {
		return errors.Join(append(errs, fmt.Errorf("failed to list static DNS entries: %w", err))...)
	}
	for _, entry := range entries {
		if host, ok := strings.CutPrefix(entry["comment"], vpnEndpointComment); ok && !used[host] {
			if _, err := c.Remove("/ip/dns/static", "=.id="+entry[".id"]); err != nil {
				errs = append(errs, fmt.Errorf("failed to remove the DNS forwarding of %s: %w", host, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (c *Client) connectedAddresses() (map[string]bool, error) {
	connections, err := c.GetAll("/ip/firewall/connection", "=.proplist=dst-address")
	if err != nil {
		return nil, fmt.Errorf("failed to list the open connections: %w", err)
	}
	addresses := make(map[string]bool, len(connections))
	for _, connection := range connections {
		address, _, _ := strings.Cut(connection["dst-address"], ":")
		addresses[address] = true
	}
	return addresses, nil
}
