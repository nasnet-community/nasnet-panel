// Package portscan makes a router detect port scans of it and block whoever runs one, and turns
// what the router blocked into notifications. The router does this with firewall rules alone, so it
// works while the panel is closed.
package portscan

import (
	"errors"
	"fmt"
	"slices"

	"nasnet-panel/pkg/routeros"
)

// SettingKey is the settings key that remembers whether detection is on.
const SettingKey = "port_scan_detection_enabled"

// Source is the side of the router a scan came from.
type Source string

// The sides of the router a scan can come from.
const (
	SourceInternet Source = "internet"
	SourceHome     Source = "home"
)

const (
	// Ports below 1024 count 3 and the others 1, and an address reaching 21 with less than 3 seconds
	// between its connections is scanning: 7 well-known ports, or 21 others.
	scanThreshold = "21,3s,3,1"

	ruleCommentPrefix = "NasNet Panel port scan: "
)

type side struct {
	source        Source
	interfaceList string
	addressList   string
	blockTime     string
}

// A home device is blocked for a shorter time, as a false alarm there cuts off someone in the house.
var sides = []side{
	{SourceInternet, "WAN", "NasNet-PortScan-Internet", "1d"},
	{SourceHome, "LAN", "NasNet-PortScan-Home", "1h"},
}

// ErrNoInterfaceLists is returned when the router has no WAN and LAN interface lists to tell the
// internet from the home network by.
var ErrNoInterfaceLists = errors.New("the router has no WAN and LAN interface lists")

// Blocked is an address the router is blocking for a port scan.
type Blocked struct {
	ID           string
	Address      string
	Source       Source
	Timeout      string // time left
	CreationTime string // in the format RouterOS reports
}

// rules returns the firewall rules, in the order they go in. Only new connections are dropped: the
// sender of a scan can be forged, and this way a forged one can't cut the router off from a server
// it uses itself. Each side only blocks what comes in on it, so that a scan from the internet can't
// get a home device blocked by forging its address.
func rules() []routeros.FirewallRuleConfig {
	configs := make([]routeros.FirewallRuleConfig, 0, 3*len(sides))
	for _, s := range sides {
		for _, chain := range []string{"input", "forward"} {
			configs = append(configs, routeros.FirewallRuleConfig{
				Chain: chain, Action: "drop", ConnectionState: "new",
				InInterfaceList: s.interfaceList, SrcAddressList: s.addressList,
				Comment: fmt.Sprintf("%sblock %s %s", ruleCommentPrefix, s.source, chain),
			})
		}
	}
	for _, s := range sides {
		configs = append(configs, routeros.FirewallRuleConfig{
			Chain: "input", Action: "add-src-to-address-list", Protocol: "tcp", ConnectionState: "new",
			PSD: scanThreshold, InInterfaceList: s.interfaceList,
			AddressList: s.addressList, AddressListTimeout: s.blockTime,
			Comment: fmt.Sprintf("%sdetect %s", ruleCommentPrefix, s.source),
		})
	}
	return configs
}

// Status reports whether every rule is active on the router and does what it should, and whether only
// some do. Rules that were all turned off count as off.
func Status(client *routeros.Client) (enabled, partial bool, err error) {
	existing, err := client.ListFirewallFilterRules()
	if err != nil {
		return false, false, err
	}
	wanted := rules()
	active, intact := 0, 0
	for i := range wanted {
		at := slices.IndexFunc(existing, func(r routeros.FirewallFilterRule) bool {
			return r.Comment == wanted[i].Comment && !r.Disabled
		})
		if at < 0 {
			continue
		}
		active++
		if unchanged(&existing[at], &wanted[i]) {
			intact++
		}
	}
	return intact == len(wanted), active > 0 && intact < len(wanted), nil
}

// unchanged compares the fields that decide what a rule does, including those that would limit it to
// some ports, addresses or interfaces. The scan threshold only has to be there,
// as another one still detects scans, while without one the rule would block every new connection.
func unchanged(rule *routeros.FirewallFilterRule, wanted *routeros.FirewallRuleConfig) bool {
	return rule.Chain == wanted.Chain &&
		rule.Action == wanted.Action &&
		rule.Protocol == wanted.Protocol &&
		rule.ConnectionState == wanted.ConnectionState &&
		rule.InInterfaceList == wanted.InInterfaceList &&
		rule.SrcAddressList == wanted.SrcAddressList &&
		rule.AddressList == wanted.AddressList &&
		rule.SrcAddr == wanted.SrcAddr &&
		rule.DstAddr == wanted.DstAddr &&
		rule.DstAddressList == wanted.DstAddressList &&
		rule.SrcPort == wanted.SrcPort &&
		rule.DstPort == wanted.DstPort &&
		rule.InIface == wanted.InIface &&
		rule.OutIface == wanted.OutIface &&
		rule.OutInterfaceList == wanted.OutInterfaceList &&
		(rule.PSD == "") == (wanted.PSD == "")
}

// Enable puts the rules at the top of the firewall, replacing any that are already there. When it
// fails, it leaves none behind.
func Enable(client *routeros.Client) error {
	lists, err := client.ListInterfaceLists()
	if err != nil {
		return err
	}
	for _, s := range sides {
		if !slices.ContainsFunc(lists, func(l routeros.InterfaceList) bool { return l.Name == s.interfaceList }) {
			return ErrNoInterfaceLists
		}
	}

	if err := removeRules(client); err != nil {
		return err
	}
	existing, err := client.ListFirewallFilterRules()
	if err != nil {
		return err
	}
	// RouterOS keeps its own dynamic rules first, and nothing can be placed before those.
	first := ""
	if i := slices.IndexFunc(existing, func(r routeros.FirewallFilterRule) bool { return !r.Dynamic }); i >= 0 {
		first = existing[i].ID
	}

	wanted := rules()
	for i := range wanted {
		wanted[i].PlaceBefore = first
		if _, err := client.AddFirewallRule(wanted[i]); err != nil {
			return errors.Join(err, removeRules(client))
		}
	}
	return nil
}

// Disable removes the rules and unblocks every address.
func Disable(client *routeros.Client) error {
	if err := removeRules(client); err != nil {
		return err
	}
	blocked, err := ListBlocked(client)
	if err != nil {
		return err
	}
	var errs []error
	for i := range blocked {
		errs = append(errs, client.RemoveFirewallAddressListItem(blocked[i].ID))
	}
	return errors.Join(errs...)
}

func removeRules(client *routeros.Client) error {
	existing, err := client.ListFirewallFilterRules()
	if err != nil {
		return err
	}
	own := rules()
	for i := range existing {
		if !slices.ContainsFunc(own, func(r routeros.FirewallRuleConfig) bool { return r.Comment == existing[i].Comment }) {
			continue
		}
		if err := client.RemoveFirewallRule(existing[i].ID); err != nil {
			return err
		}
	}
	return nil
}

// ListBlocked returns the addresses the router is blocking, oldest first on each side.
func ListBlocked(client *routeros.Client) ([]Blocked, error) {
	blocked := make([]Blocked, 0)
	for _, s := range sides {
		items, err := client.ListFirewallAddressListItems(routeros.FirewallAddressListFilter{ListName: s.addressList})
		if err != nil {
			return nil, err
		}
		for i := range items {
			blocked = append(blocked, Blocked{
				ID: items[i].ID, Address: items[i].Address, Source: s.source,
				Timeout: items[i].Timeout, CreationTime: items[i].CreationTime,
			})
		}
	}
	return blocked, nil
}

// DeviceNames returns the names of the home devices among blocked by address, for those that have
// one in the router's DHCP leases.
func DeviceNames(client *routeros.Client, blocked []Blocked) (map[string]string, error) {
	names := make(map[string]string)
	if !slices.ContainsFunc(blocked, func(b Blocked) bool { return b.Source == SourceHome }) {
		return names, nil
	}
	leases, err := client.ListDHCPLeases()
	if err != nil {
		return names, err
	}
	for i := range leases {
		name := leases[i].Comment
		if name == "" {
			name = leases[i].HostName
		}
		if name != "" {
			names[leases[i].Address] = name
		}
	}
	return names, nil
}
