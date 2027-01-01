package troubleshoot

// evaluation builds a report. It walks the parts in the order the traffic depends on them, so a problem
// that is explained by an earlier one is never reached.
type evaluation struct {
	snap   *snapshot
	report *Report
}

func evaluate(snap *snapshot) *Report {
	e := &evaluation{
		snap: snap,
		report: &Report{
			Checks: []CheckResult{}, Findings: []Finding{}, results: map[string]string{},
		},
	}
	if snap.foreign == nil && snap.domestic == nil {
		// Everything else waits for the setup, as the clock does for an internet connection.
		e.add(&Finding{Code: CodeNotConfigured, Check: CheckCable, Severity: SeverityCritical})
	} else {
		e.checkParts()
	}

	for _, name := range []string{
		CheckCable, CheckAddress, CheckInternet, CheckVPN, CheckDNS, CheckClock, CheckDomesticList, CheckLeakGuards,
	} {
		status, checked := e.report.results[name]
		if !checked {
			status = StatusSkipped
		}
		e.report.Checks = append(e.report.Checks, CheckResult{Name: name, Status: status})
	}
	return e.report
}

func (e *evaluation) checkParts() {
	for _, link := range []*wanLink{e.snap.foreign, e.snap.domestic} {
		if link != nil {
			e.checkLink(link)
		}
	}
	e.checkVPNs()
	e.checkDNS()
	e.checkClock()
	e.checkDomesticList()
	e.checkLeakGuards()
}

func (e *evaluation) add(finding *Finding) {
	e.report.Findings = append(e.report.Findings, *finding)
	for _, key := range []string{finding.Check, resultKey(finding.Check, finding.Link)} {
		e.report.results[key] = StatusProblem
	}
}

// passed records that a part is fine for one link. A problem or doubt about the other link stays.
func (e *evaluation) passed(check, link string) {
	for _, key := range []string{check, resultKey(check, link)} {
		if e.report.results[key] == "" {
			e.report.results[key] = StatusOK
		}
	}
}

func (e *evaluation) unsettled(check, link string) {
	for _, key := range []string{check, resultKey(check, link)} {
		if e.report.results[key] != StatusProblem {
			e.report.results[key] = StatusUnknown
		}
	}
}

func (e *evaluation) checkLink(link *wanLink) {
	problem := func(code, check string, fix *Fix) {
		e.add(&Finding{Code: code, Check: check, Severity: SeverityCritical, Link: link.name, Fix: fix})
	}

	switch {
	case link.disabled:
		problem(CodeWANDisabled, CheckCable, nil)
		return
	case !link.running && link.wifi:
		problem(CodeWANWiFiDisconnected, CheckCable, nil)
		return
	case !link.running:
		problem(CodeWANNoLink, CheckCable, nil)
		return
	}
	e.passed(CheckCable, link.name)

	if link.address == "" || (link.dhcpID != "" && !link.dhcpBound) {
		var fix *Fix
		if link.dhcpID != "" {
			fix = &Fix{}
		}
		problem(CodeWANNoAddress, CheckAddress, fix)
		return
	}
	e.passed(CheckAddress, link.name)

	if len(link.oldRoutes) > 0 {
		finding := Finding{
			Code: CodeWANOldGateway, Check: CheckInternet, Severity: SeverityCritical, Link: link.name, Fix: &Fix{},
		}
		if link.internet == works {
			finding.Severity = SeverityWarning
			finding.Fix.Interrupts = true
		}
		e.add(&finding)
		return
	}
	switch {
	case link.internet == works:
		e.passed(CheckInternet, link.name)
	case link.internet == unknown:
		e.unsettled(CheckInternet, link.name)
	case link.dishAnswer:
		problem(CodeWANStarlinkOffline, CheckInternet, nil)
	default:
		problem(CodeWANNoInternet, CheckInternet, nil)
	}
}

func (e *evaluation) foreignUsable() bool {
	link := e.snap.foreign
	return link != nil && !link.disabled && link.running && link.address != "" && link.internet != fails
}

func (e *evaluation) vpnWorks() bool {
	for i := range e.snap.vpns {
		if e.snap.vpns[i].traffic == works {
			return true
		}
	}
	return false
}

// checkVPNs reports the VPN clients that don't pass traffic, one finding for each reason.
func (e *evaluation) checkVPNs() {
	if len(e.snap.vpns) == 0 || !e.foreignUsable() {
		return
	}
	severity := SeverityCritical
	if e.vpnWorks() {
		severity = SeverityWarning
	}

	names := map[string][]string{}
	fixes := map[string]*Fix{CodeVPNNotRouted: {}, CodeVPNStuck: {}}
	for i := range e.snap.vpns {
		vpn := &e.snap.vpns[i]
		switch {
		case vpn.traffic == works:
			e.passed(CheckVPN, LinkVPN)
			continue
		case vpn.pending:
			names[CodeVPNNotRouted] = append(names[CodeVPNNotRouted], vpn.name)
			if !e.snap.hasRefreshScript {
				// Only the script turns a waiting client on.
				fixes[CodeVPNNotRouted] = nil
			}
		case vpn.oldRoute, vpn.traffic == unknown:
			// The old gateway is a finding of its own, and its fix can bring the client back.
			e.unsettled(CheckVPN, LinkVPN)
		case vpn.connected:
			names[CodeVPNNoTraffic] = append(names[CodeVPNNoTraffic], vpn.name)
		case len(vpn.stale) > 0:
			names[CodeVPNStuck] = append(names[CodeVPNStuck], vpn.name)
		case !vpn.routed:
			names[CodeVPNNotRouted] = append(names[CodeVPNNotRouted], vpn.name)
		default:
			names[CodeVPNDisconnected] = append(names[CodeVPNDisconnected], vpn.name)
		}
	}
	for _, code := range []string{CodeVPNNotRouted, CodeVPNStuck, CodeVPNDisconnected, CodeVPNNoTraffic} {
		if len(names[code]) > 0 {
			e.add(&Finding{
				Code: code, Check: CheckVPN, Severity: severity, Link: LinkVPN, Items: names[code], Fix: fixes[code],
			})
		}
	}
}

// checkDNS reports the links that work while none of the DNS servers behind them answers.
func (e *evaluation) checkDNS() {
	usable := map[string]bool{
		LinkForeign:  e.snap.foreign != nil && e.snap.foreign.internet == works,
		LinkDomestic: e.snap.domestic != nil && e.snap.domestic.internet == works,
		LinkVPN:      e.vpnWorks(),
	}
	for _, link := range []string{LinkForeign, LinkDomestic, LinkVPN} {
		if !usable[link] {
			continue
		}
		answer, probed := e.snap.dns[link]
		if !probed {
			continue
		}
		switch answer {
		case works:
			e.passed(CheckDNS, link)
		case fails:
			e.add(&Finding{Code: CodeDNSNotAnswering, Check: CheckDNS, Severity: SeverityCritical, Link: link})
		default:
			e.unsettled(CheckDNS, link)
		}
	}
}

func (e *evaluation) checkClock() {
	switch e.snap.clock {
	case works:
		e.passed(CheckClock, "")
	case fails:
		e.add(&Finding{Code: CodeClockWrong, Check: CheckClock, Severity: SeverityWarning, Fix: &Fix{}})
	default:
		e.unsettled(CheckClock, "")
	}
}

func (e *evaluation) checkDomesticList() {
	switch {
	case e.snap.domestic == nil:
	case e.snap.domesticListLoading:
		e.unsettled(CheckDomesticList, LinkDomestic)
	case e.snap.domesticListSize < domesticListMinSize:
		e.add(&Finding{
			Code: CodeDomesticListEmpty, Check: CheckDomesticList, Severity: SeverityWarning, Link: LinkDomestic, Fix: &Fix{},
		})
	default:
		e.passed(CheckDomesticList, LinkDomestic)
	}
}

// checkLeakGuards reports the missing guards that keep VPN traffic and its DNS off the other links. They
// matter while everything works, so no other problem hides them.
func (e *evaluation) checkLeakGuards() {
	switch {
	case !e.snap.vpnTable && (len(e.snap.vpns) == 0 || e.snap.foreign == nil):
		return
	case !e.snap.vpnTable:
		// The rules that mark the traffic break along with the table, so only the setup wizard brings it back.
		e.add(&Finding{Code: CodeLeakVPNTable, Check: CheckLeakGuards, Severity: SeverityCritical, Link: LinkVPN})
	case !e.snap.vpnRule:
		e.add(&Finding{Code: CodeLeakVPNRouting, Check: CheckLeakGuards, Severity: SeverityCritical, Link: LinkVPN, Fix: &Fix{}})
	}
	if len(e.snap.unguardedDNS) > 0 {
		e.add(&Finding{
			Code: CodeLeakDNS, Check: CheckLeakGuards, Severity: SeverityCritical, Link: LinkVPN,
			Items: e.snap.unguardedDNS, Fix: &Fix{},
		})
	}
	if len(e.snap.missingLeakDrops) > 0 {
		var fix *Fix
		if e.snap.hasRefreshScript {
			fix = &Fix{}
		}
		e.add(&Finding{
			Code: CodeLeakVPNServer, Check: CheckLeakGuards, Severity: SeverityCritical, Link: LinkVPN,
			Items: e.snap.missingLeakDrops, Fix: fix,
		})
	}
	e.passed(CheckLeakGuards, LinkVPN)
}
