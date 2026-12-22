package failover

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"text/template"
	"time"

	nastemplate "nasnet-panel/internal/template"
	"nasnet-panel/pkg/routeros"
)

// ErrSegmentSetupTimeout means the router did not finish creating the pinned segments in time.
var ErrSegmentSetupTimeout = errors.New("the router did not finish creating the pinned segments in time")

// Segment is one of the pinned LAN segments as failover_segment.tmpl sees it. A segment belongs to a role,
// not to a VPN client: it is never removed with a client, and its default route follows whichever client holds the role.
type Segment struct {
	Name      string
	Bridge    string
	ListName  string
	Table     string
	Subnet    string
	Network   string
	Gateway   string
	Address   string
	PoolRange string
}

var segmentSetup sync.Mutex

func newSegment(name string, index int) Segment {
	subnet := fmt.Sprintf(segmentSubnetFormat, index)
	return Segment{
		Name:      name,
		Bridge:    segmentBridgePrefix + name,
		ListName:  name + segmentListSuffix,
		Table:     segmentTablePrefix + name,
		Subnet:    subnet + ".0/24",
		Network:   subnet + ".0",
		Gateway:   subnet + ".1",
		Address:   subnet + ".1/24",
		PoolRange: subnet + ".2-" + subnet + ".254",
	}
}

func legacySegment(name string) Segment {
	return Segment{
		Name:     name,
		Bridge:   legacyBridgePrefix + name,
		ListName: name + segmentListSuffix,
		Table:    segmentTablePrefix + name,
	}
}

// Segments returns the four pinned segments in role order: primary, backup1, backup2 and standby.
func Segments() []Segment {
	segments := make([]Segment, len(segmentNames))
	for i, name := range segmentNames {
		segments[i] = newSegment(name, i+1)
	}
	return segments
}

// Enroll puts a VPN client that is not in the failover yet through the failover setup: its routes,
// then the pinned segments when the router lacks any of them, and the distances and segment routes
// that follow from its place. A client that already is in the failover is left as it is. A client
// that finds no free probe address, which is every one after the standby, gets nothing.
func Enroll(client *routeros.Client, interfaceName string) error {
	entries, err := LoadEntries(client)
	if err != nil {
		return err
	}
	highest := 0
	enrolled := false
	for i := range entries {
		if entries[i].Interface == interfaceName {
			enrolled = true
		}
		if entries[i].Distance > highest {
			highest = entries[i].Distance
		}
	}

	if !enrolled {
		probe, err := freeProbe(entries)
		if err != nil {
			return err
		}

		label := standbyLabel
		if len(entries) < len(roleLabels) {
			label = roleLabels[len(entries)]
		}
		if err := addRoutes(client, interfaceName, probe, label, highest+1); err != nil {
			return err
		}
	}

	if err := EnsureSegments(client); err != nil {
		return fmt.Errorf("failed to create the pinned segments for %s: %w", interfaceName, err)
	}
	return errors.Join(Renumber(client), SyncSegments(client), SyncResolverGuards(client))
}

// Withdraw removes the failover routes of a VPN client. The pinned segments stay: the clients
// behind the removed one move up, and the segments follow them. Missing pieces are not an error.
func Withdraw(client *routeros.Client, interfaceName string) error {
	removed := removeRoutes(client, interfaceName)
	return errors.Join(removed, Renumber(client), SyncSegments(client))
}

// EnsureSegments creates every pinned segment the router lacks: the bridge, interface list, DHCP
// server, routing table, rules and DNS redirect of each role. A complete segment is left as it is;
// the leftovers of an unfinished one are removed first, in the same script. The per-client segments
// older versions made are removed in the same script, since they hold the same subnets.
func EnsureSegments(client *routeros.Client) error {
	segmentSetup.Lock()
	defer segmentSetup.Unlock()

	complete, err := completeSegments(client)
	if err != nil {
		return err
	}
	legacy, err := legacySegmentNames(client)
	if err != nil {
		return err
	}

	var lines []string
	for _, name := range legacy {
		lines = append(lines, withdrawScript(legacySegment(name)))
	}
	segments := Segments()
	var missing []Segment
	for i := range segments {
		if complete[segments[i].Name] {
			continue
		}
		script, err := renderSegment(segments[i])
		if err != nil {
			return err
		}
		missing = append(missing, segments[i])
		lines = append(lines, withdrawScript(segments[i]), script)
	}
	if len(lines) == 0 {
		return nil
	}

	if err := client.ExecuteScriptString(strings.Join(lines, "\n")); err != nil {
		return err
	}
	return waitSegmentsComplete(client, missing)
}

func completeSegments(client *routeros.Client) (map[string]bool, error) {
	bridges, err := client.ListBridges()
	if err != nil {
		return nil, err
	}
	rules, err := client.ListNATRules(routeros.NATRuleFilter{Action: "dst-nat"})
	if err != nil {
		return nil, err
	}

	redirected := make(map[string]bool)
	for i := range rules {
		if name, ok := strings.CutPrefix(rules[i].Comment, segmentDNSCommentPrefix); ok && rules[i].Protocol == "tcp" {
			redirected[name] = true
		}
	}
	present := make(map[string]bool, len(bridges))
	for i := range bridges {
		present[bridges[i].Name] = true
	}

	complete := make(map[string]bool, len(segmentNames))
	segments := Segments()
	for i := range segments {
		complete[segments[i].Name] = present[segments[i].Bridge] && redirected[segments[i].Name]
	}
	return complete, nil
}

func legacySegmentNames(client *routeros.Client) ([]string, error) {
	bridges, err := client.ListBridges()
	if err != nil {
		return nil, err
	}

	var names []string
	for i := range bridges {
		if !strings.HasPrefix(bridges[i].Name, legacyBridgePrefix) || bridges[i].Comment == nil {
			continue
		}
		if name, ok := strings.CutPrefix(*bridges[i].Comment, segmentCommentPrefix); ok && bridges[i].Name == legacyBridgePrefix+name {
			names = append(names, name)
		}
	}
	return names, nil
}

func waitSegmentsComplete(client *routeros.Client, segments []Segment) error {
	deadline := time.Now().Add(segmentSetupTimeout)
	for {
		complete, err := completeSegments(client)
		if err != nil {
			return err
		}
		done := true
		for i := range segments {
			if !complete[segments[i].Name] {
				done = false
				break
			}
		}
		if done {
			return nil
		}
		if time.Now().After(deadline) {
			return ErrSegmentSetupTimeout
		}
		time.Sleep(segmentSetupPollInterval)
	}
}

// SyncSegments points the default route of each pinned segment at the probe of the client that holds its
// role by distance order: primary at the first client, backup1 at the second, and so on. A role no client
// holds has no default route, so only its blackhole is left and its devices have no internet.
func SyncSegments(client *routeros.Client) error {
	entries, err := LoadEntries(client)
	if err != nil {
		return err
	}

	var errs []error
	segments := Segments()
	for i := range segments {
		if err := syncSegmentRoute(client, &segments[i], entries, i); err != nil {
			errs = append(errs, fmt.Errorf("segment %s: %w", segments[i].Name, err))
		}
	}
	return errors.Join(errs...)
}

func syncSegmentRoute(client *routeros.Client, segment *Segment, entries []Entry, slot int) error {
	comment := segmentCommentPrefix + segment.Name + segmentDefaultRouteSuffix
	routes, err := client.ListIPRoutesWithFilters(routeros.IPRouteFilter{RoutingTable: segment.Table, DstAddress: "0.0.0.0/0", Dynamic: "false"})
	if err != nil {
		return err
	}

	var current []routeros.IPRouteInfo
	for i := range routes {
		if routes[i].Comment == comment {
			current = append(current, routes[i])
		}
	}

	if slot >= len(entries) {
		for i := range current {
			if err := client.RemoveIPRoute(current[i].ID); err != nil {
				return err
			}
		}
		return nil
	}

	probe := entries[slot].Gateway
	if len(current) == 0 {
		_, err := client.AddRoute(routeros.RouteConfig{
			DstAddress: "0.0.0.0/0", Gateway: probe + "@main", RoutingTable: segment.Table, Distance: 1,
			TargetScope: targetScope, CheckGateway: "ping", Comment: comment,
		})
		return err
	}

	for i := range current {
		if i > 0 {
			if err := client.RemoveIPRoute(current[i].ID); err != nil {
				return err
			}
			continue
		}
		if gateway, _, _ := strings.Cut(current[i].Gateway, "@"); gateway != probe {
			if err := client.SetIPRouteGateway(current[i].ID, probe+"@main"); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeRoutes(client *routeros.Client, interfaceName string) error {
	errs := []error{removeRoutesByComment(client, interfaceName)}

	entries, err := LoadEntries(client)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for i := range entries {
		if entries[i].Interface != interfaceName {
			continue
		}
		for j := range entries[i].Routes {
			errs = append(errs, client.RemoveIPRoute(entries[i].Routes[j].ID))
		}
		probes, err := client.ListIPRoutesWithFilters(routeros.IPRouteFilter{RoutingTable: "main", DstAddress: entries[i].Gateway + "/32"})
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for j := range probes {
			errs = append(errs, client.RemoveIPRoute(probes[j].ID))
		}
	}
	return errors.Join(errs...)
}

func removeRoutesByComment(client *routeros.Client, interfaceName string) error {
	routes, err := client.ListIPRoutesWithFilters(routeros.IPRouteFilter{Dynamic: "false"})
	if err != nil {
		return err
	}

	var errs []error
	suffix := " (" + interfaceName + ")"
	probes := make(map[string]bool)
	for i := range routes {
		route := &routes[i]
		if !strings.HasPrefix(route.Comment, failoverCommentPrefix) || !strings.HasSuffix(route.Comment, suffix) {
			continue
		}
		if strings.HasPrefix(route.Comment, probeCommentPrefix) {
			probes[route.DstAddress] = true
		}
		errs = append(errs, client.RemoveIPRoute(route.ID))
	}

	for i := range routes {
		if strings.HasPrefix(routes[i].Comment, probeGuardCommentPrefix) && probes[routes[i].DstAddress] {
			errs = append(errs, client.RemoveIPRoute(routes[i].ID))
		}
	}
	return errors.Join(errs...)
}

func renderSegment(segment Segment) (string, error) {
	raw, err := nastemplate.Files.ReadFile("failover_segment.tmpl")
	if err != nil {
		return "", err
	}
	tmpl, err := template.New("failover_segment").Parse(string(raw))
	if err != nil {
		return "", err
	}
	var out strings.Builder
	if err := tmpl.Execute(&out, segment); err != nil {
		return "", err
	}
	return out.String(), nil
}

func withdrawScript(segment Segment) string {
	name := segment.Name
	comment := segmentCommentPrefix + name
	lines := []string{
		fmt.Sprintf(`/ip firewall nat remove [find comment=%q]`, segmentDNSCommentPrefix+name),
		fmt.Sprintf(`/ip firewall mangle remove [find comment=%q]`, comment+" routing"),
		fmt.Sprintf(`/ip route remove [find comment=%q]`, comment+segmentDefaultRouteSuffix),
		fmt.Sprintf(`/ip route remove [find comment=%q]`, comment+" blackhole"),
		fmt.Sprintf(`/routing rule remove [find comment=%q]`, comment+" router"),
		fmt.Sprintf(`/routing rule remove [find comment=%q]`, comment+" SRC"),
		fmt.Sprintf(`/routing rule remove [find comment=%q]`, comment+" mark"),
		fmt.Sprintf(`/routing table remove [find name=%q]`, segment.Table),
		fmt.Sprintf(`/ip firewall address-list remove [find comment=%q]`, comment),
		fmt.Sprintf(`/ip nat-pmp interfaces remove [find interface=%q]`, segment.Bridge),
		fmt.Sprintf(`/ip dhcp-server remove [find name=%q]`, "DHCP-"+name),
		fmt.Sprintf(`/ip dhcp-server network remove [find comment=%q]`, comment),
		fmt.Sprintf(`/ip pool remove [find name=%q]`, "DHCP-pool-"+name),
		fmt.Sprintf(`/ip address remove [find comment=%q]`, comment),
		fmt.Sprintf(`/interface list member remove [find comment=%q]`, comment),
		fmt.Sprintf(`/interface list remove [find name=%q]`, segment.ListName),
		fmt.Sprintf(`/interface bridge remove [find name=%q]`, segment.Bridge),
	}
	return strings.Join(lines, "\n")
}
