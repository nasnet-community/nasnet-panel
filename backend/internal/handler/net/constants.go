// Package net holds the net API group handlers.
package net

import "nasnet-panel/pkg/routeros"

// Netwatch host type constants.
const (
	NetwatchHostTypeForeign  NetwatchHostType = "foreign"
	NetwatchHostTypeVPN      NetwatchHostType = "vpn"
	NetwatchHostTypeDomestic NetwatchHostType = "domestic"
)

const netStatusPartial = "partial"

const (
	netGraphMaxEvents    = 1000
	netGraphLinePrefix   = "NW|"
	netGraphLineFields   = 5
	netGraphTimeLayout   = "2006-01-02 15:04:05"
	netGraphLogFileFirst = routeros.NasnetPanelDir + "/NetwatchLog.0.txt"
	netGraphLogFileNext  = routeros.NasnetPanelDir + "/NetwatchLog.1.txt"
)

// netGraphLinks maps the link name a Netwatch script logs to its type.
var netGraphLinks = map[string]NetwatchHostType{
	"wan-foreign":      NetwatchHostTypeForeign,
	"dns-foreign":      NetwatchHostTypeForeign,
	"wan-domestic":     NetwatchHostTypeDomestic,
	"dns-domestic":     NetwatchHostTypeDomestic,
	"dns-domestic-alt": NetwatchHostTypeDomestic,
	"dns-vpn-primary":  NetwatchHostTypeVPN,
	"dns-vpn-backup1":  NetwatchHostTypeVPN,
	"dns-vpn-backup2":  NetwatchHostTypeVPN,
}

// netwatchHostTypeOrder is the order GET /api/net/status returns the types in.
var netwatchHostTypeOrder = []NetwatchHostType{NetwatchHostTypeForeign, NetwatchHostTypeDomestic, NetwatchHostTypeVPN}

// netwatchComments maps a failover probe's comment to its type and its preference within the
// type: the lower the rank, the sooner it is picked when probes of a type are otherwise equal.
var netwatchComments = map[string]netwatchComment{
	"Failover Netwatch - Foreign Link":  {hostType: NetwatchHostTypeForeign, rank: 0},
	"Failover DNS probe Foreign":        {hostType: NetwatchHostTypeForeign, rank: 1},
	"Failover Netwatch - Domestic Link": {hostType: NetwatchHostTypeDomestic, rank: 0},
	"Failover DNS probe Domestic":       {hostType: NetwatchHostTypeDomestic, rank: 1},
	"Failover DNS probe Domestic-Alt":   {hostType: NetwatchHostTypeDomestic, rank: 2},
	"Failover DNS probe VPN-Primary":    {hostType: NetwatchHostTypeVPN, rank: 0},
	"Failover DNS probe VPN-Backup1":    {hostType: NetwatchHostTypeVPN, rank: 1},
	"Failover DNS probe VPN-Backup2":    {hostType: NetwatchHostTypeVPN, rank: 2},
}
