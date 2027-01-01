package troubleshoot

import (
	"strings"
	"testing"
)

func TestEveryFindingHasAText(t *testing.T) {
	for code := range findingKinds {
		title, message := (&Finding{Code: code, Link: LinkDomestic, Items: []string{"wg1", "wg2"}}).Text()
		if title == "" || texts[code].message == "" || strings.Contains(title, "{") || !strings.HasSuffix(message, "\nwg1, wg2") {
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

func TestProblemHiddenOnItsLinkIsNotGone(t *testing.T) {
	router := healthyRouter()
	router.set("/interface", "name", "ether1", "running", "false")
	_, report := check(t, router, noTime)
	if report.Gone(CodeWANNoAddress, LinkForeign, CheckAddress) {
		t.Error("the address problem is gone although the cable is unplugged")
	}
	if !report.Gone(CodeWANNoAddress, LinkDomestic, CheckAddress) {
		t.Error("the other link still has the problem")
	}
	if _, report = check(t, healthyRouter(), noTime); !report.Gone(CodeWANNoAddress, LinkForeign, CheckAddress) {
		t.Error("the problem is not gone on a healthy router")
	}
}
