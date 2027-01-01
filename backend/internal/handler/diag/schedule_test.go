package diag

import (
	"errors"
	"slices"
	"testing"
	"time"

	"nasnet-panel/internal/db"
	"nasnet-panel/internal/troubleshoot"
	"nasnet-panel/pkg/routeros"
)

func TestScheduleKeepsCheckingWithTheLatestCredentials(t *testing.T) {
	checked := make(chan string)
	s := &schedule{routers: map[string]routeros.ConnectionConfig{}, first: time.Millisecond, every: time.Millisecond}
	s.check = func(config routeros.ConnectionConfig) error {
		checked <- config.Password
		if config.Password == "refused" {
			return errors.New("login failed")
		}
		return errors.New("i/o timeout")
	}
	s.watch(routeros.ConnectionConfig{Address: "192.0.2.1", Password: "old"})
	<-checked
	<-checked

	s.watch(routeros.ConnectionConfig{Address: "192.0.2.1", Password: "refused"})
	for <-checked != "refused" {
	}
	select {
	case password := <-checked:
		t.Fatalf("checked again with %q after the router refused the login", password)
	case <-time.After(50 * time.Millisecond):
	}

	s.watch(routeros.ConnectionConfig{Address: "192.0.2.1", Password: "new"})
	if password := <-checked; password != "new" {
		t.Errorf("the next login checks with %q", password)
	}
	go func() {
		for range checked {
		}
	}()
}

func TestProblemNotifications(t *testing.T) {
	registry, err := db.NewRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	conn, err := registry.ForRouter(t.Context(), "ABCD-1234")
	if err != nil {
		t.Fatal(err)
	}

	unplugged := troubleshoot.Finding{
		Code: troubleshoot.CodeWANNoLink, Check: troubleshoot.CheckCable, Severity: troubleshoot.SeverityCritical,
		Link: troubleshoot.LinkForeign,
	}
	stuck := troubleshoot.Finding{
		Code: troubleshoot.CodeVPNStuck, Check: troubleshoot.CheckVPN, Severity: troubleshoot.SeverityWarning,
		Link: troubleshoot.LinkVPN, Items: []string{"wg1"},
	}
	report := func(vpn string, findings ...troubleshoot.Finding) *troubleshoot.Report {
		cable := troubleshoot.StatusOK
		if slices.ContainsFunc(findings, func(f troubleshoot.Finding) bool { return f.Check == troubleshoot.CheckCable }) {
			cable = troubleshoot.StatusProblem
		}
		return &troubleshoot.Report{Findings: findings, Checks: []troubleshoot.CheckResult{
			{Name: troubleshoot.CheckCable, Status: cable}, {Name: troubleshoot.CheckVPN, Status: vpn},
		}}
	}

	for _, step := range []struct {
		name   string
		report *troubleshoot.Report
		news   []troubleshoot.Finding
		total  int
		open   []string
	}{
		{"a new problem", report(troubleshoot.StatusProblem, stuck), []troubleshoot.Finding{stuck}, 1, []string{"check.vpn.stuck"}},
		{"the same problem", report(troubleshoot.StatusProblem, stuck), []troubleshoot.Finding{stuck}, 1, []string{"check.vpn.stuck"}},
		{"an unclear result", report(troubleshoot.StatusUnknown), nil, 1, []string{"check.vpn.stuck"}},
		{
			"another problem hides it", report(troubleshoot.StatusSkipped, unplugged), []troubleshoot.Finding{unplugged}, 2,
			[]string{"check.wan.noLink", "check.vpn.stuck"},
		},
		{"both are solved", report(troubleshoot.StatusOK), nil, 2, nil},
		{"it comes back", report(troubleshoot.StatusProblem, stuck), []troubleshoot.Finding{stuck}, 3, []string{"check.vpn.stuck"}},
		{"the VPN client was removed", report(troubleshoot.StatusSkipped), nil, 3, nil},
		{
			"a router without setup", report(troubleshoot.StatusSkipped),
			[]troubleshoot.Finding{{Code: troubleshoot.CodeNotConfigured, Check: troubleshoot.CheckCable}}, 3, nil,
		},
	} {
		if err := errors.Join(resolveGone(t.Context(), conn, step.report), addProblems(t.Context(), conn, step.news)); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		list, err := db.ListNotifications(t.Context(), conn)
		if err != nil {
			t.Fatal(err)
		}
		var open []string
		for i := range list {
			if list[i].ResolvedAt == nil {
				open = append(open, list[i].Code)
			}
		}
		if len(list) != step.total || !slices.Equal(open, step.open) {
			t.Errorf("%s: %d notifications, open %v, want %d and %v", step.name, len(list), open, step.total, step.open)
		}
	}
}
