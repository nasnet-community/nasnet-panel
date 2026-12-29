package iface

import (
	"regexp"
	"strings"
	"testing"

	"nasnet-panel/pkg/utils"
)

func TestChangeWANKeepsDHCPOnSelectedInterface(t *testing.T) {
	client := regexp.MustCompile(`(?m)^/ip dhcp-client\s+add [^\r\n]*interface="\$newIfaceName"`)
	for _, role := range []string{"foreign", "domestic"} {
		out, err := utils.RenderTemplate("change_wan.tmpl", wanChangeTemplateData{
			UpdateWANInterfaceRequest: UpdateWANInterfaceRequest{Type: role, Interface: "ether4"},
			Gateway:                   "192.0.2.1",
		})
		if err != nil {
			t.Fatal(err)
		}
		if !client.MatchString(out) {
			t.Errorf("%s: DHCP client does not use the selected interface", role)
		}
		if !strings.Contains(out, `interface="$newIfaceName" list="WAN"`) {
			t.Errorf("%s: selected interface is missing from the WAN list", role)
		}
	}
}
