package config

import (
	"maps"
	"regexp"
	"testing"

	"nasnet-panel/pkg/utils"
)

func TestWizardDHCPUsesSelectedEthernetWANs(t *testing.T) {
	// Cleanup may remove legacy MACVLANs, but a new one would need a second MAC on the VM's port.
	addMACVLAN := regexp.MustCompile(`(?i)/interface[\s/]+macvlan[\s/]+(#[^\n]*\n\s*)*add\b`)
	client := regexp.MustCompile(`(?m)^add add-default-route=no comment="([^"]+)" interface="([^"]+)"`)
	for _, domestic := range []bool{false, true} {
		data := wizardData(domestic)
		data["ForeignInterface"] = InterfaceConfig{Interface: "ether4", Type: "ether", Type2: "ethernet"}
		out, err := utils.RenderTemplate("base_config.tmpl", escapeWizardTemplateData(data))
		if err != nil {
			t.Fatal(err)
		}
		if addMACVLAN.MatchString(out) {
			t.Errorf("domestic=%v: wizard creates a MACVLAN", domestic)
		}
		want := map[string]string{"Foreign Link to Foreign": "ether4"}
		if domestic {
			want["Domestic Link to Domestic"] = "ether2"
		}
		got := make(map[string]string)
		for _, match := range client.FindAllStringSubmatch(out, -1) {
			got[match[1]] = match[2]
		}
		if !maps.Equal(got, want) {
			t.Errorf("domestic=%v: DHCP client interfaces = %v, want %v", domestic, got, want)
		}
	}
}
