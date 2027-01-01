// Package troubleshoot checks a router for connection problems, names their root cause and fixes the ones
// the panel knows how to fix.
package troubleshoot

import (
	"context"
	"errors"
	"slices"
	"time"

	"nasnet-panel/pkg/routeros"
	"nasnet-panel/pkg/sntp"
)

// Fix describes the repair the panel offers for a finding.
type Fix struct {
	// Interrupts tells that a connection that works now drops for a moment.
	Interrupts bool `json:"interrupts"`
}

// Finding is one problem. Link is foreign, domestic or vpn when it concerns one, and Items names the VPN
// clients, addresses or protocols it concerns. Fix is nil when the user has to act.
type Finding struct {
	Code     string   `json:"code"`
	Check    string   `json:"check"`
	Severity string   `json:"severity"`
	Link     string   `json:"link,omitempty"`
	Items    []string `json:"items,omitempty"`
	Fix      *Fix     `json:"fix,omitempty"`
}

// CheckResult is the result of one part of the check.
type CheckResult struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Report is the result of a check. Findings starts with the root cause, and leaves out the problems that
// another finding explains.
type Report struct {
	Checks   []CheckResult `json:"checks"`
	Findings []Finding     `json:"findings"`

	results map[string]string // the status of each part, and of each link within it
}

// Outcome is the result of a fix. Started tells that it keeps running on the router, so it is too early to
// know whether it worked. Report is the check made after the fix.
type Outcome struct {
	Fixed   bool    `json:"fixed"`
	Started bool    `json:"started"`
	Report  *Report `json:"report"`
}

// ErrNoFix is returned for a finding the panel can't fix.
var ErrNoFix = errors.New("the panel has no fix for this problem")

func (r *Report) find(code, link string) *Finding {
	for i := range r.Findings {
		if r.Findings[i].Code == code && r.Findings[i].Link == link {
			return &r.Findings[i]
		}
	}
	return nil
}

// solved tells whether the report proves that a finding is gone. It proves nothing when that part was not
// reached for the link, as after its cable was unplugged, or gave no clear result.
func (r *Report) solved(code, link string) bool {
	if r.find(code, link) != nil {
		return false
	}
	status := r.results[resultKey(findingKinds[code].check, link)]
	return status == StatusOK || status == StatusProblem
}

func resultKey(check, link string) string {
	if link == "" {
		return check
	}
	return check + "/" + link
}

// Known tells whether the check can return a finding with the code and link.
func Known(code, link string) bool {
	return slices.Contains(findingKinds[code].links, link)
}

// Run checks the router. It reads the configuration and sends test pings, and changes nothing.
func Run(ctx context.Context, client *routeros.Client) (*Report, error) {
	snap, err := collect(ctx, client, sntp.Query)
	if err != nil {
		return nil, err
	}
	return evaluate(snap), nil
}

// Repair fixes the finding with the code and link, then checks the router again until the finding is gone
// or the time for it is over. A finding that is already gone counts as fixed when this check proves it.
func Repair(ctx context.Context, client *routeros.Client, code, link string) (*Outcome, error) {
	snap, err := collect(ctx, client, sntp.Query)
	if err != nil {
		return nil, err
	}
	report := evaluate(snap)
	finding := report.find(code, link)
	if finding == nil {
		return &Outcome{Fixed: report.solved(code, link), Report: report}, nil
	}
	if finding.Fix == nil {
		return nil, ErrNoFix
	}

	started, err := applyFix(client, snap, finding)
	if err != nil {
		return nil, err
	}
	if started {
		return &Outcome{Started: true, Report: report}, nil
	}

	deadline := time.Now().Add(fixVerifyTime)
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(fixSettleTime):
		}
		report, err = Run(ctx, client)
		if err != nil {
			return nil, err
		}
		if report.solved(code, link) {
			return &Outcome{Fixed: true, Report: report}, nil
		}
		if time.Now().After(deadline) {
			return &Outcome{Report: report}, nil
		}
	}
}
