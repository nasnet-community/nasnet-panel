package troubleshoot

import "strings"

// text is the English title and message of a finding. The frontend has its own, translated ones.
type text struct{ title, message string }

var texts = map[string]text{
	CodeNotConfigured:       {"This router is not set up", "Complete the setup wizard first."},
	CodeClockWrong:          {"The router's clock is wrong", "A wrong clock can stop VPN connections and secure websites from working."},
	CodeWANDisabled:         {"The {link} link is turned off", "The interface of this link is disabled on the router."},
	CodeWANNoLink:           {"The {link} link is not connected", "Check that the cable is plugged in at both ends and that the modem or dish has power."},
	CodeWANWiFiDisconnected: {"The {link} link is not connected to its WiFi network", "Check that the WiFi network is on and in range, and that its password has not changed."},
	CodeWANNoAddress:        {"The {link} link has no IP address", "The router received no address from the modem or dish."},
	CodeWANOldGateway:       {"The {link} link uses an old gateway", "Some routes still use the previous gateway of the provider."},
	CodeWANNoInternet:       {"The {link} link has no internet", "The router is connected, but nothing on the internet answers."},
	CodeWANStarlinkOffline:  {"Starlink has no internet", "The dish answers, but it has no connection to the internet."},
	CodeVPNNotRouted:        {"The router has no route to the VPN server", "These VPN clients cannot reach their server."},
	CodeVPNStuck:            {"The VPN connection is stuck", "These VPN clients still use an old connection that no longer works."},
	CodeVPNDisconnected:     {"The VPN is not connected", "The VPN server does not answer these clients."},
	CodeVPNNoTraffic:        {"The VPN is connected but passes no traffic", "These VPN clients are connected, but no data comes through."},
	CodeDNSNotAnswering:     {"DNS servers do not answer on the {link} link", "The link works, but websites cannot be opened by name."},
	CodeDomesticListEmpty:   {"The domestic address list is empty", "Without this list, domestic websites do not use the Domestic link."},
	CodeLeakVPNTable:        {"The VPN routing table is missing", "Without it, the router cannot keep VPN traffic inside the VPN."},
	CodeLeakVPNRouting:      {"VPN traffic can leave outside the VPN", "The rule that keeps VPN traffic inside the VPN is missing."},
	CodeLeakDNS:             {"DNS requests can leave outside the VPN", "These DNS servers can be reached without the VPN."},
	CodeLeakVPNServer:       {"VPN connections can use the wrong link", "The rules that keep these VPN connections on the Foreign link are missing or turned off."},
}

var linkNames = map[string]string{LinkForeign: "Foreign", LinkDomestic: "Domestic", LinkVPN: "VPN"}

// Text returns the English title and message of the finding.
func (f *Finding) Text() (title, message string) {
	found := texts[f.Code]
	message = found.message
	if len(f.Items) > 0 {
		message += "\n" + strings.Join(f.Items, ", ")
	}
	return strings.ReplaceAll(found.title, "{link}", linkNames[f.Link]), message
}

// Gone tells whether the report shows that the problem of an earlier report is solved. A part that could
// not be settled, or that another problem hides, says nothing about it.
func (r *Report) Gone(code, link, check string) bool {
	if r.find(code, link) != nil {
		return false
	}
	for _, result := range r.Checks {
		if result.Name != check {
			continue
		}
		status := result.Status
		if r.results != nil {
			// The other link can pass a part that this link never reached.
			if status = r.results[resultKey(check, link)]; status == "" {
				status = StatusSkipped
			}
		}
		return status != StatusUnknown && (status != StatusSkipped || len(r.Findings) == 0)
	}
	return true
}

// Confirmed returns the findings of the report that the earlier one has too.
func (r *Report) Confirmed(earlier *Report) []Finding {
	confirmed := []Finding{}
	for i := range r.Findings {
		if earlier.find(r.Findings[i].Code, r.Findings[i].Link) != nil {
			confirmed = append(confirmed, r.Findings[i])
		}
	}
	return confirmed
}
