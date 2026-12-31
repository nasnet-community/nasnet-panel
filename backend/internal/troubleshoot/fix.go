package troubleshoot

import (
	"errors"
	"fmt"

	"nasnet-panel/internal/failover"
	"nasnet-panel/pkg/routeros"
)

// applyFix repairs one finding. What it changes comes from the snapshot, never from the request. It returns
// true when the repair keeps running on the router.
func applyFix(client *routeros.Client, snap *snapshot, finding *Finding) (started bool, err error) {
	link := snap.foreign
	if finding.Link == LinkDomestic {
		link = snap.domestic
	}

	switch finding.Code {
	case CodeWANNoAddress:
		return false, renewAddress(client, link.dhcpID)
	case CodeWANOldGateway:
		return false, useCurrentGateway(client, link.oldRoutes)
	case CodeVPNNotRouted:
		if snap.hasRefreshScript {
			return false, client.RunScript(vpnRefreshScript)
		}
		return false, client.SyncVPNEndpointRoutes()
	case CodeVPNStuck:
		return false, closeStaleConnections(client, snap.vpns)
	case CodeClockWrong:
		return false, client.RestartNTPClient(defaultNTPServers)
	case CodeDomesticListEmpty:
		return true, client.RunScriptInBackground(domesticListScript)
	case CodeLeakVPNRouting:
		return false, restoreVPNRule(client, snap.vpnRuleID)
	case CodeLeakDNS:
		return false, failover.SyncResolverGuards(client)
	case CodeLeakVPNServer:
		for _, id := range snap.disabledLeakDrops {
			if _, err := client.Enable("/ip/firewall/filter", id); err != nil {
				return false, fmt.Errorf("failed to enable a VPN leak rule: %w", err)
			}
		}
		return false, client.RunScript(vpnRefreshScript)
	}
	return false, ErrNoFix
}

// renewAddress asks the provider for a new address by restarting the DHCP client.
func renewAddress(client *routeros.Client, dhcpID string) error {
	if _, err := client.Disable("/ip/dhcp-client", dhcpID); err != nil {
		return fmt.Errorf("failed to stop the DHCP client: %w", err)
	}
	if _, err := client.Enable("/ip/dhcp-client", dhcpID); err != nil {
		return fmt.Errorf("failed to start the DHCP client: %w", err)
	}
	return nil
}

func useCurrentGateway(client *routeros.Client, routes map[string]string) error {
	var errs []error
	for id, gateway := range routes {
		errs = append(errs, client.SetIPRouteGateway(id, gateway))
	}
	return errors.Join(errs...)
}

func closeStaleConnections(client *routeros.Client, vpns []vpnClient) error {
	var errs []error
	for i := range vpns {
		for _, id := range vpns[i].stale {
			if _, err := client.Remove("/ip/firewall/connection", "=.id="+id); err != nil {
				errs = append(errs, fmt.Errorf("failed to close a stale connection of %s: %w", vpns[i].name, err))
			}
		}
	}
	return errors.Join(errs...)
}

// restoreVPNRule makes traffic marked for the VPN use the VPN table only.
func restoreVPNRule(client *routeros.Client, disabledID string) error {
	if disabledID != "" {
		if _, err := client.Enable("/routing/rule", disabledID); err != nil {
			return fmt.Errorf("failed to enable the VPN routing rule: %w", err)
		}
		return nil
	}
	_, err := client.AddRoutingRule(routeros.RoutingRuleConfig{
		Action: lookupOnlyAction, RoutingMark: vpnRoutingMark, Table: vpnRoutingMark, Comment: "Routing the VPN Routing Mark",
	})
	return err
}
