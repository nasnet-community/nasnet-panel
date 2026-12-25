// Package failover reads, changes, stores and restores the failover routes of the VPN clients.
package failover

import (
	"errors"
	"time"
)

const (
	routingTable  = "to-VPN"
	probeScope    = "10"
	targetScope   = 11
	guardScope    = 30
	guardDistance = 254

	maxRouteDistance = 255
	standbyLabel     = "Standby"

	failoverCommentPrefix   = "Failover "
	probeCommentPrefix      = "Failover probe "
	probeGuardCommentPrefix = "Failover probe guard "

	segmentBridgePrefix       = "LANBridge"
	legacyBridgePrefix        = "LANBridge-"
	segmentCommentPrefix      = "Failover pinned "
	segmentDefaultRouteSuffix = " default"
	segmentTablePrefix        = "to-"
	segmentListSuffix         = "-LAN"
	segmentSubnetFormat       = "192.168.6%d"
	segmentDNSCommentPrefix   = "Failover DNS "
	segmentSetupTimeout       = 30 * time.Second
	segmentSetupPollInterval  = time.Second
)

// Default addresses of the VPN resolvers, which the VPN-Primary, VPN-Backup1 and VPN-Backup2
// DNS forwarders hold and which the failover routes through the active VPN client.
const (
	ResolverPrimaryIP = "9.9.9.9"
	ResolverBackup1IP = "8.8.8.8"
	ResolverBackup2IP = "8.8.4.4"
)

var (
	roleNames  = [...]string{"primary", "backup1", "backup2"}
	roleLabels = [...]string{"Primary", "Backup1", "Backup2"}

	segmentNames = [...]string{"VPN-Primary", "VPN-Backup1", "VPN-Backup2", "VPN-Standby"}

	// ResolverNames are the names of the DNS forwarders that hold the VPN resolvers, in failover order.
	ResolverNames = [...]string{"VPN-Primary", "VPN-Backup1", "VPN-Backup2"}

	defaultResolverIPs = [...]string{ResolverPrimaryIP, ResolverBackup1IP, ResolverBackup2IP}

	// ProbePool lists the probe addresses a failover client can be given. The first three
	// belong to the wizard's clients, in failover order, and the fourth to the one standby.
	ProbePool = [...]string{
		"208.67.222.222", "94.140.14.14", "185.228.169.9",
		"208.67.220.220",
	}

	// ErrNoFreeProbe means every probe address already belongs to a failover client.
	ErrNoFreeProbe = errors.New("no free failover probe address is left")

	// ErrHasRole means a client that already has a role was set to standby, which only a client without one can be.
	ErrHasRole = errors.New("only a VPN client without a role can be set to standby")
)
