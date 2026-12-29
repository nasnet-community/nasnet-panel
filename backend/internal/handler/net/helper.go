package net

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"nasnet-panel/pkg/routeros"
)

// activeRouteTargets returns the addresses that have an active route in the main routing
// table, ignoring disabled routes and blackholes.
func activeRouteTargets(routes []routeros.IPRouteInfo) map[string]bool {
	targets := make(map[string]bool, len(routes))
	for i := range routes {
		route := &routes[i]
		if route.Active && !route.Disabled && route.Gateway != "" {
			targets[strings.TrimSuffix(route.DstAddress, "/32")] = true
		}
	}
	return targets
}

// netwatchTarget returns the address a probe checks.
func netwatchTarget(item *routeros.NetwatchItem) string {
	if item.Type == routeros.NetwatchTypeDNS && item.DNSServer != "" {
		return item.DNSServer
	}
	return item.Host
}

// pickNetwatchStatuses returns one probe per type: the one whose address has an active route,
// then the one that is up, then the one with the lowest rank. Its status is that of all the
// probes of the type together. A type without probes is left out.
func pickNetwatchStatuses(items []routeros.NetwatchItem, routes []routeros.IPRouteInfo) []NetStatusResponse {
	activeTargets := activeRouteTargets(routes)

	best := make(map[NetwatchHostType]*netwatchCandidate, len(netwatchHostTypeOrder))
	tallies := make(map[NetwatchHostType]netwatchTally, len(netwatchHostTypeOrder))
	for i := range items {
		item := &items[i]
		known, ok := netwatchComments[item.Comment]
		if !ok {
			continue
		}

		if !item.Disabled {
			tally := tallies[known.hostType]
			tally.total++
			switch item.Status {
			case routeros.NetwatchStatusUp:
				tally.up++
			case routeros.NetwatchStatusDown:
				tally.down++
			}
			tallies[known.hostType] = tally
		}

		target := netwatchTarget(item)
		candidate := &netwatchCandidate{
			response: NetStatusResponse{
				Host:        target,
				Status:      string(item.Status),
				Since:       item.Since,
				Type:        known.hostType,
				RouteActive: activeTargets[target],
			},
			rank:        known.rank,
			routeActive: activeTargets[target],
			up:          item.Status == routeros.NetwatchStatusUp,
		}
		if current, exists := best[known.hostType]; !exists || betterNetwatchCandidate(candidate, current) {
			best[known.hostType] = candidate
		}
	}

	picked := make([]NetStatusResponse, 0, len(best))
	for _, hostType := range netwatchHostTypeOrder {
		if candidate, ok := best[hostType]; ok {
			candidate.response.Status = tallyStatus(tallies[hostType])
			picked = append(picked, candidate.response)
		}
	}
	return picked
}

func tallyStatus(tally netwatchTally) string {
	switch {
	case tally.total > 0 && tally.up == tally.total:
		return string(routeros.NetwatchStatusUp)
	case tally.up > 0:
		return netStatusPartial
	case tally.down > 0:
		return string(routeros.NetwatchStatusDown)
	default:
		return string(routeros.NetwatchStatusUnknown)
	}
}

func betterNetwatchCandidate(a, b *netwatchCandidate) bool {
	if a.routeActive != b.routeActive {
		return a.routeActive
	}
	if a.up != b.up {
		return a.up
	}
	return a.rank < b.rank
}

func parseNetGraphFilter(link, hostType, state string) (GraphFilter, error) {
	filter := GraphFilter{Link: link, Type: NetwatchHostType(hostType), State: state}
	if _, known := netGraphLinks[link]; link != "" && !known {
		return filter, fmt.Errorf("unknown link %q", link)
	}
	if hostType != "" && !slices.Contains(netwatchHostTypeOrder, filter.Type) {
		return filter, fmt.Errorf("type must be foreign, domestic or vpn, got %q", hostType)
	}
	switch routeros.NetwatchStatus(state) {
	case "", routeros.NetwatchStatusUp, routeros.NetwatchStatusDown:
		return filter, nil
	default:
		return filter, fmt.Errorf("state must be up or down, got %q", state)
	}
}

func (f GraphFilter) matches(event *GraphEvent) bool {
	return (f.Link == "" || f.Link == event.Link) &&
		(f.Type == "" || f.Type == event.Type) &&
		(f.State == "" || f.State == event.State)
}

func readNetGraphEvents(client *routeros.Client, filter GraphFilter) ([]GraphEvent, error) {
	var logs []string
	for _, name := range []string{netGraphLogFileFirst, netGraphLogFileNext} {
		exists, err := client.FileExists(name)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		contents, err := client.GetFileContents(name, 0)
		if err != nil {
			return nil, err
		}
		logs = append(logs, contents)
	}
	return parseNetGraphEvents(logs, filter, netGraphMaxEvents), nil
}

// parseNetGraphEvents returns the newest limit events of the log files that match, oldest first.
func parseNetGraphEvents(logs []string, filter GraphFilter, limit int) []GraphEvent {
	events := []GraphEvent{}
	seen := map[string]bool{}
	for _, contents := range logs {
		for line := range strings.Lines(contents) {
			line = strings.TrimSpace(line)
			if seen[line] {
				continue
			}
			seen[line] = true
			if event, ok := parseNetGraphLine(line); ok && filter.matches(&event) {
				events = append(events, event)
			}
		}
	}
	slices.SortStableFunc(events, func(a, b GraphEvent) int { return a.Time.Compare(b.Time) })
	return events[max(0, len(events)-limit):]
}

// parseNetGraphLine reads "NW|link|state|date time|offset", which follows the prefix RouterOS adds.
func parseNetGraphLine(line string) (GraphEvent, bool) {
	start := strings.Index(line, netGraphLinePrefix)
	if start < 0 {
		return GraphEvent{}, false
	}
	fields := strings.Split(line[start:], "|")
	if len(fields) != netGraphLineFields {
		return GraphEvent{}, false
	}

	link, state := fields[1], routeros.NetwatchStatus(fields[2])
	hostType, known := netGraphLinks[link]
	if !known || (state != routeros.NetwatchStatusUp && state != routeros.NetwatchStatusDown) {
		return GraphEvent{}, false
	}

	offset, err := strconv.ParseInt(fields[4], 10, 64)
	if err != nil {
		return GraphEvent{}, false
	}
	if offset > math.MaxInt32 {
		offset -= 1 << 32
	}
	at, err := time.ParseInLocation(netGraphTimeLayout, fields[3], time.FixedZone("", int(offset)))
	if err != nil {
		return GraphEvent{}, false
	}

	return GraphEvent{Link: link, Type: hostType, State: string(state), Time: at}, true
}
