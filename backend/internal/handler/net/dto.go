package net

import "time"

// NetwatchHostType categorizes a monitored host.
type NetwatchHostType string

// netwatchComment is the type and preference of one failover probe.
type netwatchComment struct {
	hostType NetwatchHostType
	rank     int
}

// netwatchTally counts the enabled probes of one type by state.
type netwatchTally struct {
	total int
	up    int
	down  int
}

// netwatchCandidate is a probe that may represent its type in the status response.
type netwatchCandidate struct {
	response    NetStatusResponse
	rank        int
	routeActive bool
	up          bool
}

// GraphEvent is one up or down transition of a Netwatch probe. Time carries the router's UTC offset.
type GraphEvent struct {
	Link  string           `json:"link"`
	Type  NetwatchHostType `json:"type"`
	State string           `json:"state"`
	Time  time.Time        `json:"time"`
}

// GraphFilter narrows the events of GET /api/net/graph. An empty field matches every event.
type GraphFilter struct {
	Link  string
	Type  NetwatchHostType
	State string
}

// NetStatusResponse represents the probe that stands for one type in the status response.
// Status is "up" when every probe of the type is up, "partial" when only some are, "down" when
// none is up and at least one is down, and "unknown" otherwise. Disabled probes are not counted.
// Host is the address the probe checks: the DNS server of a DNS probe, otherwise its host.
// RouteActive tells whether an active route to Host exists in the main routing table.
type NetStatusResponse struct {
	Host        string           `json:"host"`
	Status      string           `json:"status"`
	Since       string           `json:"since"`
	Type        NetwatchHostType `json:"type"`
	RouteActive bool             `json:"routeActive"`
}
