package troubleshoot

import (
	"strings"
	"testing"
)

func TestEveryFindingHasAText(t *testing.T) {
	for _, code := range []string{
		CodeNotConfigured, CodeClockWrong, CodeWANDisabled, CodeWANNoLink, CodeWANWiFiDisconnected, CodeWANNoAddress,
		CodeWANOldGateway, CodeWANNoInternet, CodeWANStarlinkOffline, CodeVPNNotRouted, CodeVPNStuck, CodeVPNDisconnected,
		CodeVPNNoTraffic, CodeDNSNotAnswering, CodeDomesticListEmpty, CodeLeakVPNRouting, CodeLeakDNS, CodeLeakVPNServer,
	} {
		title, message := (&Finding{Code: code, Link: LinkDomestic, Items: []string{"wg1", "wg2"}}).Text()
		if title == "" || strings.Contains(title, "{") || !strings.HasSuffix(message, "\nwg1, wg2") {
			t.Errorf("%s: %q, %q", code, title, message)
		}
	}
}

func TestOnlyProblemsSeenTwiceAreConfirmed(t *testing.T) {
	first := &Report{Findings: []Finding{{Code: CodeWANNoInternet, Link: LinkForeign}, {Code: CodeClockWrong}}}
	second := &Report{Findings: []Finding{{Code: CodeWANNoInternet, Link: LinkDomestic}, {Code: CodeClockWrong}}}
	confirmed := second.Confirmed(first)
	if len(confirmed) != 1 || confirmed[0].Code != CodeClockWrong {
		t.Errorf("got %+v", confirmed)
	}
}
