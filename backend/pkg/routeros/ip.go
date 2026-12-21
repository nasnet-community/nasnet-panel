package routeros

import (
	"fmt"
	"strconv"
)

type IPAddressInfo struct {
	ID        string
	Address   string
	Interface string
	Network   string
	Broadcast string
	Disabled  bool
	Dynamic   bool
	Comment   string
}

type IPRouteInfo struct {
	ID          string
	DstAddress  string
	Gateway     string
	Distance    int
	Scope       string
	TargetScope string
	Disabled    bool
	Dynamic     bool
	Active      bool
	Comment     string
}

// IPPoolConfig represents an IP pool configuration.
type IPPoolConfig struct {
	Name    string
	Ranges  string // e.g., "192.168.1.100-192.168.1.200"
	Comment string
}

type IPAddressConfig struct {
	Interface string
	Address   string // e.g., "192.168.1.10/24"
	Network   string
	Broadcast string
	Disabled  bool
	Comment   string
}

type IPRouteConfig struct {
	DstAddress  string
	Gateway     string
	Distance    int
	Scope       int
	TargetScope int
	Table       string
	Disabled    bool
	Comment     string
}

type DNSConfig struct {
	Servers              []string
	AllowRemoteRequests  bool
	CacheSize            int
	CacheMaxTTL          int
	CacheDnsTimeout      int
	MaxUdpPacketSize     int
	QueryServerTimeout   int
	QueryTotalTimeout    int
	TrustHostsFile       bool
	DynamicServersUseTcp bool
}

func (c *Client) ListIPAddresses() ([]IPAddressInfo, error) {
	results, err := c.GetAll("/ip/address")
	if err != nil {
		return nil, fmt.Errorf("failed to list IP addresses: %w", err)
	}

	addresses := make([]IPAddressInfo, 0)
	for _, result := range results {
		addresses = append(addresses, IPAddressInfo{
			ID:        result[".id"],
			Address:   result["address"],
			Interface: result["interface"],
			Network:   result["network"],
			Broadcast: result["broadcast"],
			Disabled:  result["disabled"] == "true",
			Dynamic:   result["dynamic"] == "true",
			Comment:   result["comment"],
		})
	}

	return addresses, nil
}

func (c *Client) GetIPAddressesByInterface(ifName string) ([]IPAddressInfo, error) {
	results, err := c.GetAll("/ip/address", "?=interface="+ifName)
	if err != nil {
		return nil, fmt.Errorf("failed to get IP addresses for interface %s: %w", ifName, err)
	}

	addresses := make([]IPAddressInfo, 0)
	for _, result := range results {
		addresses = append(addresses, IPAddressInfo{
			ID:        result[".id"],
			Address:   result["address"],
			Interface: result["interface"],
			Network:   result["network"],
			Broadcast: result["broadcast"],
			Disabled:  result["disabled"] == "true",
			Dynamic:   result["dynamic"] == "true",
			Comment:   result["comment"],
		})
	}

	return addresses, nil
}

func (c *Client) AddIPAddress(config IPAddressConfig) (string, error) {
	args := []string{
		"=interface=" + config.Interface,
		"=address=" + config.Address,
	}

	if config.Network != "" {
		args = append(args, "=network="+config.Network)
	}
	if config.Broadcast != "" {
		args = append(args, "=broadcast="+config.Broadcast)
	}
	if config.Disabled {
		args = append(args, "=disabled=yes")
	}
	if config.Comment != "" {
		args = append(args, "=comment="+config.Comment)
	}

	id, err := c.Add("/ip/address", args...)
	if err != nil {
		return "", fmt.Errorf("failed to add IP address: %w", err)
	}

	return id, nil
}

func (c *Client) RemoveIPAddress(id string) error {
	_, err := c.Remove("/ip/address", "=.id="+id)
	if err != nil {
		return fmt.Errorf("failed to remove IP address: %w", err)
	}

	return nil
}

func (c *Client) ListIPRoutes() ([]IPRouteInfo, error) {
	results, err := c.GetAll("/ip/route")
	if err != nil {
		return nil, fmt.Errorf("failed to list IP routes: %w", err)
	}

	routes := make([]IPRouteInfo, 0)
	for _, result := range results {
		distance, _ := strconv.Atoi(result["distance"])
		routes = append(routes, IPRouteInfo{
			ID:          result[".id"],
			DstAddress:  result["dst-address"],
			Gateway:     result["gateway"],
			Distance:    distance,
			Scope:       result["scope"],
			TargetScope: result["target-scope"],
			Disabled:    result["disabled"] == "true",
			Dynamic:     result["dynamic"] == "true",
			Active:      result["active"] == "true",
			Comment:     result["comment"],
		})
	}

	return routes, nil
}

// IPRouteFilter represents filter criteria for querying IP routes. Fields are
// RouterOS wire-format strings (e.g. Disabled/Dynamic as "true"/"false"), not
// parsed types, since they're passed straight through to a ?= query argument;
// an empty field is omitted from the query.
type IPRouteFilter struct {
	DstAddress   string
	Gateway      string
	Distance     string
	Disabled     string
	Dynamic      string
	CheckGateway string
	Scope        string
	TargetScope  string
	RoutingTable string
	Comment      string
}

// ListIPRoutesWithFilters lists IP routes matching the given filter criteria.
// If all filter fields are empty, returns every route.
func (c *Client) ListIPRoutesWithFilters(filter IPRouteFilter) ([]IPRouteInfo, error) {
	args := []string{}

	if filter.DstAddress != "" {
		args = append(args, "?=dst-address="+filter.DstAddress)
	}
	if filter.Gateway != "" {
		args = append(args, "?=gateway="+filter.Gateway)
	}
	if filter.Distance != "" {
		args = append(args, "?=distance="+filter.Distance)
	}
	if filter.Disabled != "" {
		args = append(args, "?=disabled="+filter.Disabled)
	}
	if filter.Dynamic != "" {
		args = append(args, "?=dynamic="+filter.Dynamic)
	}
	if filter.CheckGateway != "" {
		args = append(args, "?=check-gateway="+filter.CheckGateway)
	}
	if filter.Scope != "" {
		args = append(args, "?=scope="+filter.Scope)
	}
	if filter.TargetScope != "" {
		args = append(args, "?=target-scope="+filter.TargetScope)
	}
	if filter.RoutingTable != "" {
		args = append(args, "?=routing-table="+filter.RoutingTable)
	}
	if filter.Comment != "" {
		args = append(args, "?=comment="+filter.Comment)
	}

	results, err := c.GetAll("/ip/route", args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list IP routes with filters: %w", err)
	}

	routes := make([]IPRouteInfo, 0)
	for _, result := range results {
		distance, _ := strconv.Atoi(result["distance"])
		routes = append(routes, IPRouteInfo{
			ID:          result[".id"],
			DstAddress:  result["dst-address"],
			Gateway:     result["gateway"],
			Distance:    distance,
			Scope:       result["scope"],
			TargetScope: result["target-scope"],
			Disabled:    result["disabled"] == "true",
			Dynamic:     result["dynamic"] == "true",
			Active:      result["active"] == "true",
			Comment:     result["comment"],
		})
	}

	return routes, nil
}

func (c *Client) AddIPRoute(config IPRouteConfig) (string, error) {
	args := []string{
		"dst-address=" + config.DstAddress,
		"gateway=" + config.Gateway,
	}

	if config.Distance > 0 {
		args = append(args, "distance="+strconv.Itoa(config.Distance))
	}
	if config.Scope > 0 {
		args = append(args, "scope="+strconv.Itoa(config.Scope))
	}
	if config.TargetScope > 0 {
		args = append(args, "target-scope="+strconv.Itoa(config.TargetScope))
	}
	if config.Table != "" {
		args = append(args, "table="+config.Table)
	}
	if config.Disabled {
		args = append(args, "disabled=yes")
	}
	if config.Comment != "" {
		args = append(args, "comment="+config.Comment)
	}

	id, err := c.Add("/ip/route", args...)
	if err != nil {
		return "", fmt.Errorf("failed to add IP route: %w", err)
	}

	return id, nil
}

func (c *Client) RemoveIPRoute(id string) error {
	_, err := c.Remove("/ip/route", "=.id="+id)
	if err != nil {
		return fmt.Errorf("failed to remove IP route: %w", err)
	}

	return nil
}

// SetIPRouteDistance changes only the distance of a route, leaving its other
// properties, including whether it is disabled, as they are.
func (c *Client) SetIPRouteDistance(id string, distance int) error {
	if _, err := c.Set("/ip/route", "=.id="+id, "=distance="+strconv.Itoa(distance)); err != nil {
		return fmt.Errorf("failed to set the distance of IP route %s: %w", id, err)
	}
	return nil
}

// SetIPRouteGateway changes only the gateway of a route.
func (c *Client) SetIPRouteGateway(id, gateway string) error {
	if _, err := c.Set("/ip/route", "=.id="+id, "=gateway="+gateway); err != nil {
		return fmt.Errorf("failed to set the gateway of IP route %s: %w", id, err)
	}
	return nil
}

// SetIPRouteComment sets the comment of an IP route.
func (c *Client) SetIPRouteComment(id, comment string) error {
	if _, err := c.Set("/ip/route", "=.id="+id, "=comment="+comment); err != nil {
		return fmt.Errorf("failed to set the comment of IP route %s: %w", id, err)
	}
	return nil
}

// UpdateIPRoute updates an existing IP route with new configuration.
func (c *Client) UpdateIPRoute(id string, config IPRouteConfig) error {
	args := []string{"=.id=" + id}

	if config.DstAddress != "" {
		args = append(args, "=dst-address="+config.DstAddress)
	}
	if config.Gateway != "" {
		args = append(args, "=gateway="+config.Gateway)
	}
	if config.Distance > 0 {
		args = append(args, "=distance="+strconv.Itoa(config.Distance))
	}
	if config.Scope > 0 {
		args = append(args, "=scope="+strconv.Itoa(config.Scope))
	}
	if config.TargetScope > 0 {
		args = append(args, "=target-scope="+strconv.Itoa(config.TargetScope))
	}
	if config.Table != "" {
		args = append(args, "=table="+config.Table)
	}
	if config.Disabled {
		args = append(args, "=disabled=yes")
	} else {
		args = append(args, "=disabled=no")
	}
	if config.Comment != "" {
		args = append(args, "=comment="+config.Comment)
	}

	_, err := c.Set("/ip/route", args...)
	if err != nil {
		return fmt.Errorf("failed to update IP route: %w", err)
	}

	return nil
}

func (c *Client) GetDNSConfig() (*DNSConfig, error) {
	result, err := c.GetFirst("/ip/dns")
	if err != nil {
		return nil, fmt.Errorf("failed to get DNS config: %w", err)
	}

	cacheSize, _ := strconv.Atoi(result["cache-size"])
	cacheMaxTTL, _ := strconv.Atoi(result["cache-max-ttl"])
	cacheDnsTimeout, _ := strconv.Atoi(result["cache-dns-timeout"])
	maxUdpPacketSize, _ := strconv.Atoi(result["max-udp-packet-size"])
	queryServerTimeout, _ := strconv.Atoi(result["query-server-timeout"])
	queryTotalTimeout, _ := strconv.Atoi(result["query-total-timeout"])

	return &DNSConfig{
		Servers:              []string{result["servers"]},
		AllowRemoteRequests:  result["allow-remote-requests"] == "true",
		CacheSize:            cacheSize,
		CacheMaxTTL:          cacheMaxTTL,
		CacheDnsTimeout:      cacheDnsTimeout,
		MaxUdpPacketSize:     maxUdpPacketSize,
		QueryServerTimeout:   queryServerTimeout,
		QueryTotalTimeout:    queryTotalTimeout,
		TrustHostsFile:       result["use-doh-server"] == "true",
		DynamicServersUseTcp: result["dynamic-servers"] == "true",
	}, nil
}

func (c *Client) SetDNSConfig(config DNSConfig) error {
	args := []string{}

	if len(config.Servers) > 0 {
		args = append(args, "servers="+config.Servers[0])
	}
	if config.AllowRemoteRequests {
		args = append(args, "allow-remote-requests=yes")
	} else {
		args = append(args, "allow-remote-requests=no")
	}
	if config.CacheSize > 0 {
		args = append(args, "cache-size="+strconv.Itoa(config.CacheSize))
	}
	if config.CacheMaxTTL > 0 {
		args = append(args, "cache-max-ttl="+strconv.Itoa(config.CacheMaxTTL))
	}

	_, err := c.Set("/ip/dns", args...)
	if err != nil {
		return fmt.Errorf("failed to set DNS config: %w", err)
	}

	return nil
}

// ListIPPools returns all IP pools.
func (c *Client) ListIPPools() ([]map[string]string, error) {
	results, err := c.GetAll("/ip/pool")
	if err != nil {
		return nil, fmt.Errorf("failed to list IP pools: %w", err)
	}

	return results, nil
}

// AddIPPool creates a new IP pool.
func (c *Client) AddIPPool(config IPPoolConfig) (string, error) {
	args := []string{
		"=name=" + config.Name,
		"=ranges=" + config.Ranges,
	}

	if config.Comment != "" {
		args = append(args, "=comment="+config.Comment)
	}

	id, err := c.Add("/ip/pool", args...)
	if err != nil {
		return "", fmt.Errorf("failed to add IP pool: %w", err)
	}

	return id, nil
}

// RemoveIPPool deletes an IP pool.
func (c *Client) RemoveIPPool(name string) error {
	result, err := c.GetFirst("/ip/pool", "?=name="+name)
	if err != nil {
		return fmt.Errorf("failed to find IP pool %s: %w", name, err)
	}
	_, err = c.Remove("/ip/pool", "=.id="+result[".id"])
	if err != nil {
		return fmt.Errorf("failed to remove IP pool %s: %w", name, err)
	}
	return nil
}

// RouteConfig is an /ip/route entry. Blackhole routes carry no gateway.
type RouteConfig struct {
	DstAddress   string
	Gateway      string
	RoutingTable string
	CheckGateway string
	Distance     int
	Scope        int
	TargetScope  int
	Blackhole    bool
	Disabled     bool
	Comment      string
}

// AddRoute creates an /ip/route entry in the routing table named by config.RoutingTable and returns its .id.
func (c *Client) AddRoute(config RouteConfig) (string, error) {
	args := []string{"=dst-address=" + config.DstAddress}

	if config.Blackhole {
		args = append(args, "=blackhole=yes")
	} else {
		args = append(args, "=gateway="+config.Gateway)
	}
	if config.RoutingTable != "" {
		args = append(args, "=routing-table="+config.RoutingTable)
	}
	if config.CheckGateway != "" {
		args = append(args, "=check-gateway="+config.CheckGateway)
	}
	if config.Distance > 0 {
		args = append(args, "=distance="+strconv.Itoa(config.Distance))
	}
	if config.Scope > 0 {
		args = append(args, "=scope="+strconv.Itoa(config.Scope))
	}
	if config.TargetScope > 0 {
		args = append(args, "=target-scope="+strconv.Itoa(config.TargetScope))
	}
	if config.Disabled {
		args = append(args, "=disabled=yes")
	}
	if config.Comment != "" {
		args = append(args, "=comment="+config.Comment)
	}

	id, err := c.Add("/ip/route", args...)
	if err != nil {
		return "", fmt.Errorf("failed to add route to %s: %w", config.DstAddress, err)
	}

	return id, nil
}
