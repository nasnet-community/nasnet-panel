package failover

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"nasnet-panel/internal/db"
	"nasnet-panel/pkg/routeros"
)

// Entry is one VPN client of the failover: its interface, the probe address its
// failover routes point at, its distance, and the routes that carry that distance.
type Entry struct {
	Interface string
	Gateway   string
	Distance  int
	Routes    []routeros.IPRouteInfo
}

// resolverTarget is one /32 the VPN resolver routes lead to, with the name of the DNS forwarder it belongs to.
type resolverTarget struct {
	Dst  string
	Name string
}

// RoleIndex returns the position of a role name, or -1 when it is not one.
func RoleIndex(role string) int {
	for i, name := range roleNames {
		if name == role {
			return i
		}
	}
	return -1
}

// ValidRole reports whether the name is one of the roles a client can be set to: primary, backup1,
// backup2, or standby for a client that has no role yet.
func ValidRole(role string) bool {
	return role == StandbyRole || RoleIndex(role) >= 0
}

// RoleNames returns the valid role names in failover order.
func RoleNames() []string {
	return append([]string(nil), roleNames[:]...)
}

// LoadEntries reads the failover clients from the router's routes, ordered by distance.
func LoadEntries(client *routeros.Client) ([]Entry, error) {
	routes, err := client.ListIPRoutesWithFilters(routeros.IPRouteFilter{
		RoutingTable: routingTable,
		DstAddress:   "0.0.0.0/0",
	})
	if err != nil {
		return nil, err
	}
	interfaceByProbe, err := probeInterfaces(client)
	if err != nil {
		return nil, err
	}

	resolverDsts, err := resolverRoutes(client)
	if err != nil {
		return nil, err
	}
	var resolvers []routeros.IPRouteInfo
	for _, target := range resolverDsts {
		found, err := client.ListIPRoutesWithFilters(routeros.IPRouteFilter{RoutingTable: "main", DstAddress: target.Dst})
		if err != nil {
			return nil, err
		}
		resolvers = append(resolvers, found...)
	}

	sort.SliceStable(routes, func(i, j int) bool { return routes[i].Distance < routes[j].Distance })

	entries := make([]Entry, 0, len(routes))
	for i := range routes {
		route := &routes[i]
		gateway, _, _ := strings.Cut(route.Gateway, "@")
		iface, ok := interfaceByProbe[gateway]
		if !ok {
			continue
		}
		entry := Entry{Interface: iface, Gateway: gateway, Distance: route.Distance, Routes: []routeros.IPRouteInfo{*route}}
		for j := range resolvers {
			if resolverGateway, _, _ := strings.Cut(resolvers[j].Gateway, "@"); resolverGateway == gateway {
				entry.Routes = append(entry.Routes, resolvers[j])
			}
		}
		entries = append(entries, entry)
	}

	return entries, nil
}

func probeInterfaces(client *routeros.Client) (map[string]string, error) {
	probes, err := client.ListIPRoutesWithFilters(routeros.IPRouteFilter{
		RoutingTable: "main",
		Scope:        probeScope,
		Dynamic:      "false",
	})
	if err != nil {
		return nil, err
	}

	interfaces := make(map[string]string, len(probes))
	for i := range probes {
		probe := &probes[i]
		if probe.Gateway == "" || !strings.HasSuffix(probe.DstAddress, "/32") {
			continue
		}
		interfaces[strings.TrimSuffix(probe.DstAddress, "/32")] = probe.Gateway
	}
	return interfaces, nil
}

// StandbyRole is the role name of a failover client that is behind the three roles.
const StandbyRole = "standby"

// Roles maps each failover client's interface to its role: the first three clients by
// distance are primary, backup1 and backup2, every one after them is standby.
func Roles(client *routeros.Client) (map[string]string, error) {
	entries, err := LoadEntries(client)
	if err != nil {
		return nil, err
	}

	result := make(map[string]string, len(roleNames))
	for i := range entries {
		if i >= len(roleNames) {
			result[entries[i].Interface] = StandbyRole
			continue
		}
		result[entries[i].Interface] = roleNames[i]
	}
	return result, nil
}

// ActiveInterface returns the interface whose to-VPN default route the router is using, or
// an empty string when none is active.
func ActiveInterface(client *routeros.Client) (string, error) {
	entries, err := LoadEntries(client)
	if err != nil {
		return "", err
	}
	for i := range entries {
		if len(entries[i].Routes) > 0 && entries[i].Routes[0].Active {
			return entries[i].Interface, nil
		}
	}
	return "", nil
}

// Records returns the failover clients as the database stores them.
func Records(client *routeros.Client) ([]db.FailoverInterface, error) {
	entries, err := LoadEntries(client)
	if err != nil {
		return nil, err
	}

	rows := make([]db.FailoverInterface, 0, len(entries))
	for i := range entries {
		rows = append(rows, db.FailoverInterface{Interface: entries[i].Interface, ProbeIP: entries[i].Gateway, Distance: entries[i].Distance})
	}
	return rows, nil
}

// Assign gives the interface the failover role. The client that held the role takes the
// interface's previous position, or goes behind every failover client when the interface is
// new. An interface that is not in the failover yet gets its routes created, and the pinned segments
// when the router lacks any; when every probe address is taken, the client at the back of the failover
// leaves it to make room. The pinned segments follow the new order.
func Assign(client *routeros.Client, interfaceName, role string) error {
	if err := applyRole(client, interfaceName, role); err != nil {
		return err
	}
	if err := EnsureSegments(client); err != nil {
		return fmt.Errorf("failed to create the pinned segments for %s: %w", interfaceName, err)
	}
	errs := append(SyncResolvers(client), Renumber(client), SyncSegments(client))
	return errors.Join(errs...)
}

// Renumber gives the failover clients the distances 1 to n in their current order, closing the gaps that
// deleted clients and role swaps leave. Only a client whose distance is wrong is written, from the first
// to the last: each moves to a value no later client holds, so the order never inverts or ties on the way.
func Renumber(client *routeros.Client) error {
	entries, err := LoadEntries(client)
	if err != nil {
		return err
	}
	for i := range entries {
		want := i + 1
		if entries[i].Distance == want {
			continue
		}
		if err := setDistance(client, &entries[i], want); err != nil {
			return fmt.Errorf("failover interface %s: %w", entries[i].Interface, err)
		}
	}
	return nil
}

func applyRole(client *routeros.Client, interfaceName, role string) error {
	if role == StandbyRole {
		return applyStandby(client, interfaceName)
	}
	slot := RoleIndex(role)
	if slot < 0 {
		return fmt.Errorf("failoverRole must be one of %s", strings.Join(roleNames[:], ", "))
	}

	entries, err := LoadEntries(client)
	if err != nil {
		return err
	}

	target := -1
	highest := len(roleNames)
	for i := range entries {
		if entries[i].Interface == interfaceName {
			target = i
		}
		if entries[i].Distance > highest {
			highest = entries[i].Distance
		}
	}
	if target == slot {
		return nil
	}

	if target < 0 {
		probe, err := freeProbe(entries)
		if errors.Is(err, ErrNoFreeProbe) {
			entries, probe, err = evictForProbe(client, entries)
			highest = len(roleNames)
			for i := range entries {
				highest = max(highest, entries[i].Distance)
			}
		}
		if err != nil {
			return err
		}
		slotDistance := slot + 1
		if slot < len(entries) {
			slotDistance = entries[slot].Distance
		}
		if err := addRoutes(client, interfaceName, probe, roleLabels[slot], slotDistance); err != nil {
			return err
		}
		if slot < len(entries) {
			return setDistance(client, &entries[slot], highest+1)
		}
		return nil
	}

	return applyDistances(client, entries, planDistances(entries, target, slot))
}

// applyStandby gives a client that has no role the standby position, behind every other failover client.
// The client that held it loses its role: its failover routes are removed. A client that already has a
// role cannot be set to standby.
func applyStandby(client *routeros.Client, interfaceName string) error {
	entries, err := LoadEntries(client)
	if err != nil {
		return err
	}
	for i := range entries {
		if entries[i].Interface == interfaceName {
			return ErrHasRole
		}
	}

	if len(entries) > len(roleNames) {
		for i := len(roleNames); i < len(entries); i++ {
			if err := removeRoutes(client, entries[i].Interface); err != nil {
				return fmt.Errorf("failed to remove the failover routes of %s: %w", entries[i].Interface, err)
			}
		}
		if entries, err = LoadEntries(client); err != nil {
			return err
		}
	}

	probe, err := freeProbe(entries)
	if errors.Is(err, ErrNoFreeProbe) {
		entries, probe, err = evictForProbe(client, entries)
	}
	if err != nil {
		return err
	}

	highest := 0
	for i := range entries {
		highest = max(highest, entries[i].Distance)
	}
	label := standbyLabel
	if len(entries) < len(roleLabels) {
		label = roleLabels[len(entries)]
	}
	return addRoutes(client, interfaceName, probe, label, highest+1)
}

// evictForProbe takes the failover clients from the back, one at a time, until a probe address is free,
// and returns the clients that are left with the free probe. A client taken out only loses its failover
// routes: it stays a VPN client, and the pinned segments stay.
func evictForProbe(client *routeros.Client, entries []Entry) ([]Entry, string, error) {
	for len(entries) > 0 {
		last := entries[len(entries)-1].Interface
		if err := removeRoutes(client, last); err != nil {
			return nil, "", fmt.Errorf("failed to remove the failover routes of %s: %w", last, err)
		}
		before := len(entries)
		var err error
		if entries, err = LoadEntries(client); err != nil {
			return nil, "", err
		}
		if len(entries) >= before {
			return nil, "", fmt.Errorf("the failover routes of %s are still there", last)
		}
		if probe, err := freeProbe(entries); err == nil {
			return entries, probe, nil
		}
	}
	return nil, "", ErrNoFreeProbe
}

// planDistances returns the distance each entry should have once the target holds the slot.
// The slot's holder takes the target's old position. When any distances are tied, before or
// after the swap, every entry is renumbered in its new order so the target ends up strictly
// ahead of the holder it displaced.
func planDistances(entries []Entry, target, slot int) []int {
	planned := make([]int, len(entries))
	for i := range entries {
		planned[i] = entries[i].Distance
	}
	if slot < len(entries) {
		planned[target], planned[slot] = entries[slot].Distance, entries[target].Distance
	} else {
		highest := 0
		for i := range entries {
			highest = max(highest, entries[i].Distance)
		}
		planned[target] = highest + 1
	}

	current := make([]int, len(entries))
	for i := range entries {
		current[i] = entries[i].Distance
	}
	if !hasDuplicate(current) && !hasDuplicate(planned) && planned[target] <= maxRouteDistance {
		return planned
	}

	order := make([]int, len(entries))
	for i := range order {
		order[i] = i
	}
	if slot < len(entries) {
		order[slot], order[target] = target, slot
	} else {
		order = append(append(order[:target:target], order[target+1:]...), target)
	}
	for position, index := range order {
		planned[index] = position + 1
	}
	return planned
}

func hasDuplicate(values []int) bool {
	seen := make(map[int]bool, len(values))
	for _, value := range values {
		if seen[value] {
			return true
		}
		seen[value] = true
	}
	return false
}

// applyDistances sets the planned distances. When one write fails, every entry already
// changed is put back to its original distance, and a failure of that is returned with it.
func applyDistances(client *routeros.Client, entries []Entry, planned []int) error {
	var changed []int
	for i := range entries {
		if planned[i] == entries[i].Distance {
			continue
		}
		changed = append(changed, i)
		if err := setDistance(client, &entries[i], planned[i]); err != nil {
			errs := []error{err}
			for _, j := range changed {
				if rollbackErr := setDistance(client, &entries[j], entries[j].Distance); rollbackErr != nil {
					errs = append(errs, fmt.Errorf("restoring the distance of %s: %w", entries[j].Interface, rollbackErr))
				}
			}
			return errors.Join(errs...)
		}
	}
	return nil
}

// Restore makes the router's failover routes match the stored failover interfaces. An
// interface that already has failover routes only gets its distance set; one that has none
// gets them created, with its stored probe address or a free one when that is taken. The pinned
// segments the router lacks are created and pointed at their clients. Problems are returned per
// interface and do not stop the others.
func Restore(client *routeros.Client, rows []db.FailoverInterface) []error {
	entries, err := LoadEntries(client)
	if err != nil {
		return []error{err}
	}
	byInterface := make(map[string]*Entry, len(entries))
	for i := range entries {
		byInterface[entries[i].Interface] = &entries[i]
	}

	var errs []error
	for i := range rows {
		row := &rows[i]
		if entry, ok := byInterface[row.Interface]; ok {
			if entry.Distance != row.Distance {
				if err := setDistance(client, entry, row.Distance); err != nil {
					errs = append(errs, fmt.Errorf("failover interface %s: %w", row.Interface, err))
				}
			}
			continue
		}
		if _, err := client.GetVPNClient(row.Interface); err != nil {
			errs = append(errs, fmt.Errorf("failover interface %s: the VPN client does not exist: %w", row.Interface, err))
			continue
		}

		probe, err := restoreProbe(entries, row.ProbeIP)
		if err != nil {
			errs = append(errs, fmt.Errorf("failover interface %s: %w", row.Interface, err))
			continue
		}
		label := standbyLabel
		if len(entries) < len(roleLabels) {
			label = roleLabels[len(entries)]
		}
		if err := addRoutes(client, row.Interface, probe, label, row.Distance); err != nil {
			errs = append(errs, fmt.Errorf("failover interface %s: %w", row.Interface, err))
			continue
		}
		entries = append(entries, Entry{Interface: row.Interface, Gateway: probe, Distance: row.Distance})
		byInterface[row.Interface] = &entries[len(entries)-1]
	}

	if err := EnsureSegments(client); err != nil {
		errs = append(errs, err)
	}
	errs = append(errs, SyncResolvers(client)...)
	if err := Renumber(client); err != nil {
		errs = append(errs, err)
	}
	if err := SyncSegments(client); err != nil {
		errs = append(errs, err)
	}
	return errs
}

func restoreProbe(entries []Entry, preferred string) (string, error) {
	for i := range entries {
		if entries[i].Gateway == preferred {
			return freeProbe(entries)
		}
	}
	if preferred != "" && slices.Contains(ProbePool[:], preferred) {
		return preferred, nil
	}
	return freeProbe(entries)
}

// Relabel rewrites the comments of every failover route so each names the role its client
// holds by distance order: the probe, probe guard, default and resolver routes.
func Relabel(client *routeros.Client) error {
	entries, err := LoadEntries(client)
	if err != nil {
		return err
	}
	resolverDsts, err := resolverRoutes(client)
	if err != nil {
		return err
	}

	for i := range entries {
		entry := &entries[i]
		label := standbyLabel
		if i < len(roleLabels) {
			label = roleLabels[i]
		}
		suffix := " (" + entry.Interface + ")"

		for j := range entry.Routes {
			route := &entry.Routes[j]
			comment := failoverCommentPrefix + label + suffix
			if j > 0 {
				name := ""
				for _, target := range resolverDsts {
					if target.Dst == route.DstAddress {
						name = target.Name
						break
					}
				}
				if name == "" {
					continue
				}
				comment = failoverCommentPrefix + "resolver " + name + " " + label + suffix
			}
			if err := setComment(client, route, comment); err != nil {
				return err
			}
		}

		probes, err := client.ListIPRoutesWithFilters(routeros.IPRouteFilter{RoutingTable: "main", DstAddress: entry.Gateway + "/32"})
		if err != nil {
			return err
		}
		for j := range probes {
			route := &probes[j]
			var comment string
			switch {
			case strings.HasPrefix(route.Comment, probeGuardCommentPrefix):
				comment = probeGuardCommentPrefix + label
			case strings.HasPrefix(route.Comment, probeCommentPrefix):
				comment = probeCommentPrefix + label + suffix
			default:
				continue
			}
			if err := setComment(client, route, comment); err != nil {
				return err
			}
		}
	}
	return nil
}

func setComment(client *routeros.Client, route *routeros.IPRouteInfo, comment string) error {
	if route.Comment == comment {
		return nil
	}
	return client.SetIPRouteComment(route.ID, comment)
}

func setDistance(client *routeros.Client, entry *Entry, distance int) error {
	for i := range entry.Routes {
		if err := client.SetIPRouteDistance(entry.Routes[i].ID, distance); err != nil {
			return err
		}
	}
	return nil
}

func freeProbe(entries []Entry) (string, error) {
	used := make(map[string]bool, len(entries))
	for i := range entries {
		used[entries[i].Gateway] = true
	}
	for _, probe := range ProbePool {
		if !used[probe] {
			return probe, nil
		}
	}
	return "", ErrNoFreeProbe
}

// resolverRoutes returns the /32 destinations of the VPN resolvers: the default address of each of the
// VPN-Primary, VPN-Backup1 and VPN-Backup2 DNS forwarders, which the failover DNS probes, the General
// forwarder and the segments' DNS redirect still use, and the first address the forwarder holds now when it
// differs from the default, as it does with ad-block on. A forwarder that is missing or empty has its default only.
func resolverRoutes(client *routeros.Client) ([]resolverTarget, error) {
	forwarders, err := client.ListDNSForwarders()
	if err != nil {
		return nil, err
	}
	return resolverTargets(forwarders), nil
}

// ResolverAddresses returns the addresses of the VPN resolvers, each of which needs a blackhole route as a
// guard: the default ones and those the DNS forwarders hold now.
func ResolverAddresses(forwarders []routeros.DNSForwarder) []string {
	targets := resolverTargets(forwarders)
	addresses := make([]string, 0, len(targets))
	for _, target := range targets {
		addresses = append(addresses, strings.TrimSuffix(target.Dst, "/32"))
	}
	return addresses
}

func resolverTargets(forwarders []routeros.DNSForwarder) []resolverTarget {
	targets := make([]resolverTarget, 0, 2*len(ResolverNames))
	seen := make(map[string]bool, 2*len(ResolverNames))
	add := func(address, name string) {
		dst := address + "/32"
		if seen[dst] {
			return
		}
		seen[dst] = true
		targets = append(targets, resolverTarget{Dst: dst, Name: name})
	}
	for i, name := range ResolverNames {
		add(defaultResolverIPs[i], name)
	}
	for _, name := range ResolverNames {
		for j := range forwarders {
			if strings.TrimSpace(forwarders[j].Name) == name && len(forwarders[j].DNSServers) > 0 {
				add(strings.TrimSpace(forwarders[j].DNSServers[0]), name)
				break
			}
		}
	}
	return targets
}

// SyncResolvers gives every failover client a resolver route for each VPN resolver address, at the
// distance of its default route, and moves the resolver routes it has to that distance. Routes made
// before the DNS forwarders changed their addresses, or kept at an old distance by a role change that
// did not see them, are brought in line. It removes nothing.
func SyncResolvers(client *routeros.Client) []error {
	entries, err := LoadEntries(client)
	if err != nil {
		return []error{err}
	}
	targets, err := resolverRoutes(client)
	if err != nil {
		return []error{err}
	}

	errs := ensureResolverGuards(client, targets)
	for i := range entries {
		entry := &entries[i]
		label := standbyLabel
		if i < len(roleLabels) {
			label = roleLabels[i]
		}

		have := make(map[string]bool, len(targets))
		for j := 1; j < len(entry.Routes); j++ {
			route := &entry.Routes[j]
			have[route.DstAddress] = true
			if route.Distance == entry.Distance {
				continue
			}
			if err := client.SetIPRouteDistance(route.ID, entry.Distance); err != nil {
				errs = append(errs, fmt.Errorf("failover interface %s: resolver route %s: %w", entry.Interface, route.DstAddress, err))
			}
		}
		for _, target := range targets {
			if have[target.Dst] {
				continue
			}
			if _, err := client.AddRoute(routeros.RouteConfig{
				DstAddress: target.Dst, Gateway: entry.Gateway, RoutingTable: "main", Distance: entry.Distance,
				TargetScope: targetScope, CheckGateway: "ping",
				Comment: failoverCommentPrefix + "resolver " + target.Name + " " + label + " (" + entry.Interface + ")",
			}); err != nil {
				errs = append(errs, fmt.Errorf("failover interface %s: resolver route %s: %w", entry.Interface, target.Dst, err))
			}
		}
	}
	if err := Relabel(client); err != nil {
		errs = append(errs, fmt.Errorf("failover route comments: %w", err))
	}
	return errs
}

// SyncResolverGuards gives every VPN resolver address a blackhole route that is only used when no VPN
// route to it works, so queries to it can't leave through the WAN. It covers the default address of each
// VPN DNS forwarder and the address the forwarder holds now, which differs from the default with ad-block
// on. An address that already has an enabled blackhole, whatever its comment, is left as it is.
func SyncResolverGuards(client *routeros.Client) error {
	targets, err := resolverRoutes(client)
	if err != nil {
		return err
	}
	return errors.Join(ensureResolverGuards(client, targets)...)
}

func ensureResolverGuards(client *routeros.Client, targets []resolverTarget) []error {
	routes, err := client.ListIPRoutesWithFilters(routeros.IPRouteFilter{RoutingTable: "main", Dynamic: "false"})
	if err != nil {
		return []error{err}
	}

	guarded := make(map[string]bool, len(targets))
	for i := range routes {
		if routes[i].Gateway == "" && !routes[i].Disabled {
			guarded[routes[i].DstAddress] = true
		}
	}

	var errs []error
	for _, target := range targets {
		if guarded[target.Dst] {
			continue
		}
		if _, err := client.AddRoute(routeros.RouteConfig{
			DstAddress: target.Dst, Blackhole: true, RoutingTable: "main", Distance: guardDistance, Scope: guardScope,
			Comment: failoverCommentPrefix + "resolver guard " + target.Name,
		}); err != nil {
			errs = append(errs, fmt.Errorf("resolver guard %s: %w", target.Dst, err))
			continue
		}
		guarded[target.Dst] = true
	}
	return errs
}

func addRoutes(client *routeros.Client, interfaceName, probe, label string, distance int) error {
	resolverDsts, err := resolverRoutes(client)
	if err != nil {
		return err
	}

	var created []string
	add := func(config routeros.RouteConfig) error {
		id, err := client.AddRoute(config)
		if err != nil {
			return err
		}
		created = append(created, id)
		return nil
	}

	err = func() error {
		if err := add(routeros.RouteConfig{
			DstAddress: probe + "/32", Gateway: interfaceName, RoutingTable: "main", Scope: 10,
			Comment: "Failover probe " + label + " (" + interfaceName + ")",
		}); err != nil {
			return err
		}
		if err := add(routeros.RouteConfig{
			DstAddress: probe + "/32", Blackhole: true, RoutingTable: "main", Distance: guardDistance, Scope: guardScope,
			Comment: "Failover probe guard " + label,
		}); err != nil {
			return err
		}
		if err := add(routeros.RouteConfig{
			DstAddress: "0.0.0.0/0", Gateway: probe + "@main", RoutingTable: routingTable, Distance: distance,
			TargetScope: targetScope, CheckGateway: "ping",
			Comment: "Failover " + label + " (" + interfaceName + ")",
		}); err != nil {
			return err
		}
		for _, target := range resolverDsts {
			if err := add(routeros.RouteConfig{
				DstAddress: target.Dst, Gateway: probe, RoutingTable: "main", Distance: distance,
				TargetScope: targetScope, CheckGateway: "ping",
				Comment: "Failover resolver " + target.Name + " " + label + " (" + interfaceName + ")",
			}); err != nil {
				return err
			}
		}
		return nil
	}()
	if err != nil {
		for _, id := range created {
			_ = client.RemoveIPRoute(id)
		}
	}
	return err
}
