package troubleshoot

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	ros "nasnet-panel/pkg/rosapi"
	"nasnet-panel/pkg/routeros"
)

// fakeRouter answers from tables. A ping is answered when "address", or "address%interface", is in alive.
type fakeRouter struct {
	tables     map[string][]row
	alive      map[string]bool
	listSize   int
	ntp        string
	clock      time.Time
	forwarders []routeros.DNSForwarder
	commands   []string
}

func (f *fakeRouter) GetAll(path string, args ...string) ([]map[string]string, error) {
	f.commands = append(f.commands, path+"/print")
	var found []row
	for _, item := range f.tables[path] {
		matches := true
		for _, arg := range args {
			if filter, ok := strings.CutPrefix(arg, "?="); ok {
				key, value, _ := strings.Cut(filter, "=")
				matches = matches && item[key] == value
			}
		}
		if matches {
			found = append(found, item)
		}
	}
	return found, nil
}

func (f *fakeRouter) Execute(command string, args ...string) (*ros.Reply, error) {
	f.commands = append(f.commands, command)
	reply := &ros.Reply{}
	if command != "/tool/ping" {
		reply.Done = &ros.Sentence{Map: row{"ret": strconv.Itoa(f.listSize)}}
		return reply, nil
	}
	params := row{}
	for _, arg := range args {
		key, value, _ := strings.Cut(strings.TrimPrefix(arg, "="), "=")
		params[key] = value
	}
	target := params["address"]
	if params["interface"] != "" {
		target += "%" + params["interface"]
	}
	received := "0"
	if f.alive[target] {
		received = "3"
	}
	reply.Re = append(reply.Re, &ros.Sentence{Map: row{"received": received}})
	return reply, nil
}

func (f *fakeRouter) ListDNSForwarders() ([]routeros.DNSForwarder, error) { return f.forwarders, nil }

func (f *fakeRouter) GetClockInfo() (*routeros.ClockInfo, error) {
	return &routeros.ClockInfo{Date: f.clock.Format("2006-01-02"), Time: f.clock.Format("15:04:05"), GmtOffset: f.clock.Format("-07:00")}, nil
}

func (f *fakeRouter) GetNTPConfig() (*routeros.NTPConfig, error) {
	return &routeros.NTPConfig{Status: f.ntp}, nil
}

// set changes a field of the entry whose key field has the value.
func (f *fakeRouter) set(path, key, value, field, to string) {
	for _, item := range f.tables[path] {
		if item[key] == value {
			item[field] = to
		}
	}
}

func (f *fakeRouter) remove(path, key, value string) {
	f.tables[path] = slices.DeleteFunc(f.tables[path], func(item row) bool { return item[key] == value })
}

// healthyRouter is a router the wizard set up with both links, a WireGuard and an L2TP client, all working.
func healthyRouter() *fakeRouter {
	const foreignGW, domesticGW = "100.64.0.1%ether1", "10.0.0.1%ether2"
	return &fakeRouter{
		tables: map[string][]row{
			"/interface": {
				{"name": "ether1", "type": "ether", "comment": "WAN - Foreign Link", "running": "true"},
				{"name": "ether2", "type": "ether", "comment": "WAN - Domestic Link", "running": "true"},
				{"name": "ether3", "type": "ether", "comment": "Split"},
			},
			"/ip/address": {
				{"address": "100.70.1.2/10", "interface": "ether1"},
				{"address": "10.0.0.9/24", "interface": "ether2"},
				{"address": "192.168.39.12/32", "interface": "FTAH"},
			},
			"/ip/dhcp-client": {
				{".id": "*D1", "interface": "ether1", "status": "bound", "gateway": "100.64.0.1"},
				{".id": "*D2", "interface": "ether2", "status": "bound", "gateway": "10.0.0.1"},
			},
			"/ip/route": {
				{".id": "*1", "comment": "CheckIP-Route-to-Domestic-Domestic Link", "routing-table": "main", "dst-address": "0.0.0.0/0", "gateway": "217.218.127.127", "active": "true"},
				{".id": "*2", "comment": "Route-to-Foreign-Foreign Link", "routing-table": "main", "dst-address": "149.112.112.112/32", "gateway": foreignGW},
				{".id": "*3", "comment": "Route-to-Domestic-Domestic Link", "routing-table": "main", "dst-address": "217.218.127.127/32", "gateway": domesticGW},
				{".id": "*4", "comment": "Route-to-Foreign-Foreign Link", "routing-table": "to-Foreign", "dst-address": "0.0.0.0/0", "gateway": foreignGW},
				{".id": "*5", "comment": "Route-to-Foreign-Foreign Link 1", "routing-table": "to-VPN", "dst-address": "192.168.100.0/24", "gateway": "100.64.0.1"},
				{".id": "*6", "comment": "VPN endpoint vpn.example", "routing-table": "main", "dst-address": "203.0.113.5/32", "gateway": foreignGW},
				{".id": "*7", "comment": "VPN endpoint l2tp.example", "routing-table": "main", "dst-address": "203.0.113.6/32", "gateway": foreignGW},
				{".id": "*8", "comment": "VPN-Primary DNS leak guard", "routing-table": "main", "dst-address": "9.9.9.9/32"},
				{".id": "*9", "comment": "Failover resolver guard VPN-Backup1", "routing-table": "main", "dst-address": "8.8.8.8/32"},
				{".id": "*A", "comment": "Failover resolver guard VPN-Backup2", "routing-table": "main", "dst-address": "8.8.4.4/32"},
			},
			"/interface/list/member": {
				{"list": "Foreign-WAN", "interface": "ether1"},
				{"list": "VPN-WAN", "interface": "wg1"},
				{"list": "VPN-WAN", "interface": "l2tp1"},
			},
			"/interface/l2tp-client": {{"name": "l2tp1", "connect-to": "l2tp.example", "running": "true"}},
			"/interface/wireguard":   {{"name": "wg1"}, {"name": "wg-server"}},
			"/interface/wireguard/peers": {
				{"interface": "wg1", "endpoint-address": "vpn.example", "current-endpoint-address": "203.0.113.5", "current-endpoint-port": "51820", "last-handshake": "40s"},
			},
			"/tool/netwatch": {
				{"comment": "Failover DNS probe Foreign", "status": "up"},
				{"comment": "Failover DNS probe Domestic", "status": "up"},
				{"comment": "Failover DNS probe Domestic-Alt", "status": "down"},
				{"comment": "Failover DNS probe VPN-Primary", "status": "up"},
				{"comment": "Failover DNS probe VPN-Backup1", "status": "up"},
				{"comment": "Failover DNS probe VPN-Backup2", "status": "up"},
			},
			"/system/script": {{"name": "VPNE-Refresh"}},
			"/routing/table": {{"name": "to-VPN"}},
			"/routing/rule":  {{".id": "*R", "routing-mark": "to-VPN", "table": "to-VPN", "action": "lookup-only-in-table"}},
			"/ip/firewall/filter": {
				{
					".id": "*F1", "chain": "output", "comment": "VPN leak drop L2TP", "action": "drop", "protocol": "udp",
					"dst-port": "1701", "connection-state": "new", "out-interface-list": "Domestic-WAN",
				},
				{
					".id": "*F2", "chain": "output", "comment": "VPN leak drop WireGuard", "action": "drop", "protocol": "udp",
					"src-port": "13231", "out-interface-list": "Domestic-WAN",
				},
			},
		},
		alive: map[string]bool{
			"149.112.112.112": true, "4.2.2.2": true, "217.218.127.127": true, "2.185.239.133": true, "192.168.100.1": true,
			"203.0.113.5": true, "203.0.113.6": true, "100.64.0.1": true, "10.0.0.1": true, "1.1.1.1%wg1": true, "1.1.1.1%l2tp1": true,
		},
		listSize: 2000,
		ntp:      "synchronized",
	}
}

func noTime(context.Context, string, time.Duration) (time.Time, error) {
	return time.Time{}, errors.New("no reply")
}

func check(t *testing.T, router *fakeRouter, query timeQuery) (*snapshot, *Report) {
	t.Helper()
	snap, err := collect(t.Context(), router, query)
	if err != nil {
		t.Fatal(err)
	}
	return snap, evaluate(snap)
}

func codes(report *Report) []string {
	found := []string{}
	for i := range report.Findings {
		code := report.Findings[i].Code
		if link := report.Findings[i].Link; link != "" {
			code += "/" + link
		}
		found = append(found, code)
	}
	return found
}

func status(report *Report, name string) string {
	for _, result := range report.Checks {
		if result.Name == name {
			return result.Status
		}
	}
	return ""
}

func (f *fakeRouter) dead(targets ...string) {
	for _, target := range targets {
		delete(f.alive, target)
	}
}

// foreignDown makes every address behind the Foreign gateway unreachable.
func (f *fakeRouter) foreignDown() {
	f.dead("149.112.112.112", "4.2.2.2", "203.0.113.5", "203.0.113.6", "1.1.1.1%wg1", "1.1.1.1%l2tp1")
}

func TestFindings(t *testing.T) {
	tests := []struct {
		name    string
		breakIt func(*fakeRouter)
		want    []string
	}{
		{"healthy", func(*fakeRouter) {}, []string{}},
		{"unplugged Foreign cable is the only finding", func(r *fakeRouter) {
			r.set("/interface", "name", "ether1", "running", "false")
			r.foreignDown()
			for _, probe := range []string{"Foreign", "VPN-Primary", "VPN-Backup1", "VPN-Backup2"} {
				r.set("/tool/netwatch", "comment", "Failover DNS probe "+probe, "status", "down")
			}
		}, []string{"wan.noLink/foreign"}},
		{"Foreign over WiFi not connected", func(r *fakeRouter) {
			r.set("/interface", "name", "ether1", "type", "wifi")
			r.set("/interface", "name", "ether1", "running", "false")
		}, []string{"wan.wifiDisconnected/foreign"}},
		{"disabled Domestic port", func(r *fakeRouter) {
			r.set("/interface", "name", "ether2", "disabled", "true")
		}, []string{"wan.disabled/domestic"}},
		{"no address from the provider", func(r *fakeRouter) {
			r.set("/ip/dhcp-client", "interface", "ether2", "status", "searching...")
			r.remove("/ip/address", "interface", "ether2")
		}, []string{"wan.noAddress/domestic"}},
		{"Starlink offline", func(r *fakeRouter) { r.foreignDown() }, []string{"wan.starlinkOffline/foreign"}},
		{"provider offline", func(r *fakeRouter) {
			r.foreignDown()
			r.dead("192.168.100.1")
		}, []string{"wan.noInternet/foreign"}},
		{"one test address blocked", func(r *fakeRouter) { r.dead("149.112.112.112") }, []string{}},
		{"old gateway", func(r *fakeRouter) {
			r.set("/ip/dhcp-client", "interface", "ether2", "gateway", "10.0.0.254")
			r.dead("217.218.127.127", "2.185.239.133")
		}, []string{"wan.oldGateway/domestic"}},
		{"VPN client waiting for its route", func(r *fakeRouter) {
			r.tables["/interface/list/member"] = append(r.tables["/interface/list/member"], row{"list": "VPNE-Pending", "interface": "wg1"})
			r.set("/interface/wireguard", "name", "wg1", "disabled", "true")
			r.dead("1.1.1.1%wg1")
		}, []string{"vpn.notRouted/vpn"}},
		{"VPN server without a route", func(r *fakeRouter) {
			r.remove("/ip/route", "comment", "VPN endpoint l2tp.example")
			r.set("/interface/l2tp-client", "name", "l2tp1", "running", "false")
			r.dead("1.1.1.1%l2tp1")
		}, []string{"vpn.notRouted/vpn"}},
		{"VPN server down", func(r *fakeRouter) {
			r.set("/interface/l2tp-client", "name", "l2tp1", "running", "false")
			r.dead("1.1.1.1%l2tp1")
		}, []string{"vpn.disconnected/vpn"}},
		{"VPN connected without traffic", func(r *fakeRouter) { r.dead("1.1.1.1%wg1") }, []string{"vpn.noTraffic/vpn"}},
		{"disabled VPN client is left out", func(r *fakeRouter) {
			r.set("/interface/wireguard", "name", "wg1", "disabled", "true")
			r.dead("1.1.1.1%wg1")
		}, []string{}},
		{"VPN DNS down", func(r *fakeRouter) {
			for _, probe := range []string{"VPN-Primary", "VPN-Backup1", "VPN-Backup2"} {
				r.set("/tool/netwatch", "comment", "Failover DNS probe "+probe, "status", "down")
			}
		}, []string{"dns.notAnswering/vpn"}},
		{"one VPN DNS server down", func(r *fakeRouter) {
			r.set("/tool/netwatch", "comment", "Failover DNS probe VPN-Primary", "status", "down")
		}, []string{}},
		{"empty domestic list", func(r *fakeRouter) { r.listSize = 3 }, []string{"domesticList.empty/domestic"}},
		{"domestic list loading", func(r *fakeRouter) {
			r.listSize = 3
			r.tables["/system/script/environment"] = []row{{"name": "domesticIPUpdateRunning", "value": "true"}}
		}, []string{}},
		{"missing leak guards while all works", func(r *fakeRouter) {
			r.set("/routing/rule", ".id", "*R", "disabled", "true")
			r.remove("/ip/route", ".id", "*9")
			r.remove("/ip/firewall/filter", ".id", "*F2")
		}, []string{"leak.vpnRouting/vpn", "leak.dns/vpn", "leak.vpnServer/vpn"}},
		{"leak guards that were narrowed", func(r *fakeRouter) {
			r.set("/routing/rule", ".id", "*R", "src-address", "192.168.40.10/32")
			r.set("/ip/firewall/filter", ".id", "*F1", "dst-port", "1702")
			r.set("/ip/firewall/filter", ".id", "*F2", "action", "accept")
		}, []string{"leak.vpnRouting/vpn", "leak.vpnServer/vpn"}},
		{"missing VPN table does not hide the other guards", func(r *fakeRouter) {
			r.tables["/routing/table"] = nil
			r.remove("/ip/route", ".id", "*9")
			r.remove("/ip/firewall/filter", ".id", "*F2")
		}, []string{"leak.vpnTable/vpn", "leak.dns/vpn", "leak.vpnServer/vpn"}},
		{"VPN server that shares the address of another", func(r *fakeRouter) {
			r.set("/interface/l2tp-client", "name", "l2tp1", "connect-to", "alias.example")
			r.set("/interface/l2tp-client", "name", "l2tp1", "running", "false")
			r.tables["/ip/dns/cache"] = []row{
				{"name": "alias.example", "type": "CNAME", "data": "l2tp.example."},
				{"name": "l2tp.example", "type": "A", "data": "203.0.113.6"},
			}
			r.dead("1.1.1.1%l2tp1")
		}, []string{"vpn.disconnected/vpn"}},
		{"not configured", func(r *fakeRouter) {
			r.tables = map[string][]row{"/interface": {{"name": "ether1"}}}
		}, []string{"router.notConfigured"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := healthyRouter()
			test.breakIt(router)
			_, report := check(t, router, noTime)
			if !slices.Equal(codes(report), test.want) {
				t.Errorf("found %v, want %v", codes(report), test.want)
			}
			for _, finding := range report.Findings {
				if !Known(finding.Code, finding.Link) || findingKinds[finding.Code].check != finding.Check {
					t.Errorf("%s/%s from %s can't be fixed by the handler", finding.Code, finding.Link, finding.Check)
				}
			}
		})
	}
}

func TestHealthyRouterPassesEveryCheckAndIsOnlyRead(t *testing.T) {
	router := healthyRouter()
	_, report := check(t, router, noTime)
	for _, result := range report.Checks {
		if result.Status != StatusOK {
			t.Errorf("%s is %s", result.Name, result.Status)
		}
	}
	for _, command := range router.commands {
		if !strings.HasSuffix(command, "/print") && command != "/tool/ping" {
			t.Errorf("the check ran %s", command)
		}
	}
}

func TestLinkIsUnknownWhenOnlyOneAddressFails(t *testing.T) {
	router := healthyRouter()
	router.foreignDown()
	router.remove("/ip/address", "address", "192.168.39.12/32")
	router.tables["/ip/route"] = slices.DeleteFunc(router.tables["/ip/route"], func(r row) bool {
		return strings.HasPrefix(r["comment"], "VPN endpoint")
	})
	_, report := check(t, router, noTime)
	if status(report, CheckInternet) != StatusUnknown || report.find(CodeWANNoInternet, LinkForeign) != nil {
		t.Errorf("internet is %s with %v", status(report, CheckInternet), codes(report))
	}

	router.dead("100.64.0.1")
	if _, report = check(t, router, noTime); report.find(CodeWANStarlinkOffline, LinkForeign) == nil {
		t.Errorf("a silent gateway did not confirm that the link is down: %v", codes(report))
	}
}

func TestOldGatewayIsReplacedOnTheRoutesOfTheLink(t *testing.T) {
	router := healthyRouter()
	router.set("/ip/dhcp-client", "interface", "ether1", "gateway", "100.99.0.1")
	snap, report := check(t, router, noTime)
	want := map[string]string{
		"*2": "100.99.0.1%ether1", "*4": "100.99.0.1%ether1", "*5": "100.99.0.1", "*6": "100.99.0.1%ether1", "*7": "100.99.0.1%ether1",
	}
	if len(snap.foreign.oldRoutes) != len(want) {
		t.Errorf("old routes are %v", snap.foreign.oldRoutes)
	}
	for id, gateway := range want {
		if snap.foreign.oldRoutes[id] != gateway {
			t.Errorf("route %s gets %q, want %q", id, snap.foreign.oldRoutes[id], gateway)
		}
	}
	finding := report.find(CodeWANOldGateway, LinkForeign)
	if finding == nil || finding.Severity != SeverityWarning || !finding.Fix.Interrupts {
		t.Errorf("a working link with an old gateway gives %+v", finding)
	}
}

func TestStuckWireGuard(t *testing.T) {
	router := healthyRouter()
	router.set("/interface/wireguard/peers", "interface", "wg1", "last-handshake", "2h3m")
	router.dead("1.1.1.1%wg1")
	connection := row{
		".id": "*C", "protocol": "udp", "dst-address": "203.0.113.5:51820", "reply-dst-address": "10.255.255.2:35576", "repl-packets": "0",
	}
	router.tables["/ip/firewall/connection"] = []row{connection}

	snap, report := check(t, router, noTime)
	finding := report.find(CodeVPNStuck, LinkVPN)
	if finding == nil || finding.Fix == nil || finding.Severity != SeverityWarning || !slices.Equal(finding.Items, []string{"wg1"}) {
		t.Fatalf("got %+v from %v", finding, codes(report))
	}
	if stale := snap.vpns[1].stale; !slices.Equal(stale, []string{"*C"}) {
		t.Errorf("stale connections are %v", stale)
	}

	// An unanswered connection from the link's own address is a server that is down, not a stuck tunnel.
	connection["reply-dst-address"] = "100.70.1.2:35576"
	if _, report = check(t, router, noTime); report.find(CodeVPNDisconnected, LinkVPN) == nil {
		t.Errorf("got %v", codes(report))
	}
}

func TestVPNSeverityDependsOnAnotherClientWorking(t *testing.T) {
	router := healthyRouter()
	router.dead("1.1.1.1%wg1")
	if _, report := check(t, router, noTime); report.Findings[0].Severity != SeverityWarning {
		t.Error("one of two clients down is not a warning")
	}
	router.dead("1.1.1.1%l2tp1")
	_, report := check(t, router, noTime)
	if finding := report.Findings[0]; finding.Severity != SeverityCritical || !slices.Equal(finding.Items, []string{"l2tp1", "wg1"}) {
		t.Errorf("got %+v", finding)
	}
}

func TestClock(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	answers := func(context.Context, string, time.Duration) (time.Time, error) { return now, nil }
	tehran := time.FixedZone("", 12600)
	for _, test := range []struct {
		name  string
		clock time.Time
		query timeQuery
		want  string
	}{
		{"right in another time zone", now.In(tehran), answers, StatusOK},
		{"an hour off", now.Add(-time.Hour), answers, StatusProblem},
		{"no server to compare with", now.Add(-time.Hour), noTime, StatusUnknown},
	} {
		router := healthyRouter()
		router.ntp, router.clock = "waiting", test.clock
		if _, report := check(t, router, test.query); status(report, CheckClock) != test.want {
			t.Errorf("%s: clock is %s, want %s", test.name, status(report, CheckClock), test.want)
		}
	}
}

func TestLeakDropFixNeedsTheRefreshScript(t *testing.T) {
	router := healthyRouter()
	router.remove("/ip/firewall/filter", ".id", "*F1")
	router.tables["/system/script"] = nil
	_, report := check(t, router, noTime)
	if finding := report.find(CodeLeakVPNServer, LinkVPN); finding == nil || finding.Fix != nil || !slices.Equal(finding.Items, []string{"L2TP"}) {
		t.Errorf("got %+v", finding)
	}
}

func TestRulesThatBlockNothingAreReplaced(t *testing.T) {
	router := healthyRouter()
	router.set("/ip/firewall/filter", ".id", "*F1", "disabled", "true")
	router.set("/ip/firewall/filter", ".id", "*F2", "action", "accept")
	router.set("/routing/rule", ".id", "*R", "disabled", "true")
	router.set("/routing/rule", ".id", "*R", "interface", "ether5")
	snap, _ := check(t, router, noTime)
	if !slices.Equal(snap.disabledLeakDrops, []string{"*F1"}) || !slices.Equal(snap.brokenLeakDrops, []string{"*F2"}) {
		t.Errorf("turns on %v and removes %v", snap.disabledLeakDrops, snap.brokenLeakDrops)
	}
	if snap.vpnRuleID != "" {
		t.Error("the fix would turn a narrowed routing rule back on")
	}
}

func TestWaitingVPNClientNeedsTheRefreshScript(t *testing.T) {
	router := healthyRouter()
	router.tables["/interface/list/member"] = append(router.tables["/interface/list/member"], row{"list": "VPNE-Pending", "interface": "wg1"})
	router.set("/interface/wireguard", "name", "wg1", "disabled", "true")
	for _, scripts := range [][]row{{{"name": "VPNE-Refresh"}}, nil} {
		router.tables["/system/script"] = scripts
		_, report := check(t, router, noTime)
		if finding := report.find(CodeVPNNotRouted, LinkVPN); finding == nil || (finding.Fix != nil) != (scripts != nil) {
			t.Errorf("with the scripts %v: got %+v", scripts, finding)
		}
	}
}

func TestDNSIsUnknownUntilAProbeReports(t *testing.T) {
	router := healthyRouter()
	for _, probe := range []string{"VPN-Primary", "VPN-Backup1"} {
		router.set("/tool/netwatch", "comment", "Failover DNS probe "+probe, "status", "down")
	}
	router.set("/tool/netwatch", "comment", "Failover DNS probe VPN-Backup2", "status", "unknown")
	if _, report := check(t, router, noTime); status(report, CheckDNS) != StatusUnknown || len(report.Findings) != 0 {
		t.Errorf("DNS is %s with %v", status(report, CheckDNS), codes(report))
	}
	router.tables["/tool/netwatch"] = nil
	if _, report := check(t, router, noTime); status(report, CheckDNS) != StatusSkipped {
		t.Errorf("DNS without probes is %s", status(report, CheckDNS))
	}
}

func TestHiddenFindingIsNotSolved(t *testing.T) {
	router := healthyRouter()
	_, report := check(t, router, noTime)
	for code, kind := range findingKinds {
		for _, link := range kind.links {
			if code != CodeNotConfigured && !report.solved(code, link) {
				t.Errorf("%s/%s is not solved on a healthy router", code, link)
			}
		}
	}

	router.remove("/ip/address", "interface", "ether1")
	if _, report = check(t, router, noTime); report.solved(CodeWANNoAddress, LinkForeign) {
		t.Error("a missing address counts as solved")
	}
	router.set("/interface", "name", "ether1", "running", "false")
	_, report = check(t, router, noTime)
	if report.solved(CodeWANNoAddress, LinkForeign) {
		t.Error("the address counts as solved after the cable was unplugged")
	}
	if !report.solved(CodeWANNoAddress, LinkDomestic) {
		t.Error("the other link is not solved")
	}
}

func TestEveryFindingIsKnown(t *testing.T) {
	for code, kind := range findingKinds {
		for _, link := range kind.links {
			if !Known(code, link) {
				t.Errorf("%s/%s is not known", code, link)
			}
		}
	}
	for _, request := range [][2]string{
		{"", ""}, {"unknown", ""}, {"unknown", LinkForeign}, {CodeWANNoAddress, ""}, {CodeWANNoAddress, "invalid"},
		{CodeWANNoAddress, LinkVPN}, {CodeClockWrong, LinkForeign},
	} {
		if Known(request[0], request[1]) {
			t.Errorf("%q is known", request)
		}
	}
}

func TestOldGatewayExplainsOnlyTheVPNClientsBehindIt(t *testing.T) {
	router := healthyRouter()
	router.set("/ip/route", ".id", "*7", "gateway", "100.64.0.99%ether1")
	router.set("/interface/l2tp-client", "name", "l2tp1", "running", "false")
	router.dead("1.1.1.1%l2tp1")
	_, report := check(t, router, noTime)
	if want := []string{"wan.oldGateway/foreign"}; !slices.Equal(codes(report), want) || status(report, CheckVPN) != StatusUnknown {
		t.Errorf("found %v with the VPN %s, want %v", codes(report), status(report, CheckVPN), want)
	}

	router.dead("1.1.1.1%wg1")
	_, report = check(t, router, noTime)
	if finding := report.find(CodeVPNNoTraffic, LinkVPN); finding == nil || !slices.Equal(finding.Items, []string{"wg1"}) {
		t.Errorf("the other client gives %+v", finding)
	}
}

func TestWrongClockWaitsForTheSetup(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	router := healthyRouter()
	router.tables = map[string][]row{"/interface": {{"name": "ether1"}}}
	router.ntp, router.clock = "stopped", now.Add(-1000*time.Hour)
	_, report := check(t, router, func(context.Context, string, time.Duration) (time.Time, error) { return now, nil })
	if want := []string{"router.notConfigured"}; !slices.Equal(codes(report), want) || status(report, CheckClock) != StatusSkipped {
		t.Errorf("found %v with the clock %s, want %v", codes(report), status(report, CheckClock), want)
	}
}
