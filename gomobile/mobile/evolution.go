package mobile

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SnishaperTeam/snishaper-core/evolution"
	"github.com/SnishaperTeam/snishaper-core/proxy"
)

// The evolution tester talks to upstream servers directly; every generated
// rule method (domain_fronting / ech / quic / tls_fragment / direct) can be
// applied now that the MITM/QUIC CA paths are available.

// StartEvolutionTest starts an asynchronous domain evolution run.
// candidateIPsJSON is a JSON array of IPs; when non-empty the run probes
// exactly those candidates instead of the DNS results.
// domainFrontingSNIsJSON is a JSON array of SNI hosts; when non-empty it
// overrides the default domain-fronting candidates.
func (a *App) StartEvolutionTest(domainsJSON string, enableIPv6 bool, candidateIPsJSON string, domainFrontingSNIsJSON string) (err error) {
	defer recoverError(&err)

	var domains []string
	if err := json.Unmarshal([]byte(domainsJSON), &domains); err != nil {
		return fmt.Errorf("parse domains: %w", err)
	}
	var candidateIPs []string
	if trimmed := strings.TrimSpace(candidateIPsJSON); trimmed != "" && trimmed != "[]" {
		if err := json.Unmarshal([]byte(trimmed), &candidateIPs); err != nil {
			return fmt.Errorf("parse candidate IPs: %w", err)
		}
	}
	var domainFrontingSNIs []string
	if trimmed := strings.TrimSpace(domainFrontingSNIsJSON); trimmed != "" && trimmed != "[]" {
		if err := json.Unmarshal([]byte(trimmed), &domainFrontingSNIs); err != nil {
			return fmt.Errorf("parse domain fronting SNIs: %w", err)
		}
	}
	clean := make([]string, 0, len(domains))
	seen := make(map[string]struct{}, len(domains))
	for _, domain := range domains {
		domain = strings.TrimSpace(strings.ToLower(domain))
		if domain == "" {
			continue
		}
		if _, ok := seen[domain]; ok {
			continue
		}
		seen[domain] = struct{}{}
		clean = append(clean, domain)
		if len(clean) >= 200 {
			break
		}
	}
	if len(clean) == 0 {
		return fmt.Errorf("domain list is empty")
	}

	a.opMu.Lock()
	defer a.opMu.Unlock()
	rm, srv, err := a.engineLocked()
	if err != nil {
		return err
	}

	a.mu.Lock()
	router := a.evoAutoRouter
	oldPoll := a.evoPollStop
	poll := make(chan struct{})
	a.evoPollStop = poll
	a.mu.Unlock()
	if router == nil {
		close(poll)
		return fmt.Errorf("engine is not started")
	}
	if oldPoll != nil {
		close(oldPoll)
	}

	tester := evolution.NewTester(rm, srv, srv.GetDoHResolver(), router, a.appendLog)
	cfg := evolution.DefaultTestConfig()
	cfg.EnableIPv6 = enableIPv6
	for _, raw := range candidateIPs {
		if s := strings.TrimSpace(raw); s != "" {
			cfg.CandidateIPs = append(cfg.CandidateIPs, s)
		}
	}
	var snis []string
	for _, raw := range domainFrontingSNIs {
		if s := strings.TrimSpace(raw); s != "" {
			snis = append(snis, s)
		}
	}
	if len(snis) > 0 {
		cfg.DomainFrontingSNIs = snis
	}
	task, err := tester.StartTest(clean, cfg)
	if err != nil {
		a.mu.Lock()
		if a.evoPollStop == poll {
			a.evoPollStop = nil
		}
		a.mu.Unlock()
		close(poll)
		return fmt.Errorf("start evolution test: %w", err)
	}

	a.mu.Lock()
	a.tester = tester
	a.evoRunning = true
	a.mu.Unlock()

	a.dispatchLog(fmt.Sprintf("[evolution] started for %d domain(s)", len(clean)))
	if task != nil {
		a.pushEvolution(marshalJSON(task))
	}
	go a.pollEvolution(poll, tester)
	return nil
}

// ResolveEvolutionIPsJSON resolves the given domains via the DoH resolver and
// returns a deduplicated JSON array of IP strings. When enableIPv6 is false
// only IPv4 candidates are returned, matching the test-time filter.
func (a *App) ResolveEvolutionIPsJSON(domainsJSON string, enableIPv6 bool) (out string, err error) {
	defer recoverError(&err)

	var domains []string
	if err := json.Unmarshal([]byte(domainsJSON), &domains); err != nil {
		return "", fmt.Errorf("parse domains: %w", err)
	}

	a.opMu.Lock()
	defer a.opMu.Unlock()
	_, srv, err := a.engineLocked()
	if err != nil {
		return "", err
	}

	resolver := srv.GetDoHResolver()
	seen := make(map[string]struct{})
	ips := make([]string, 0)
	for _, domain := range domains {
		domain = strings.TrimSpace(domain)
		if domain == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		resolved, rerr := resolver.ResolveIPAddrs(ctx, domain)
		cancel()
		if rerr != nil {
			a.appendLog(fmt.Sprintf("[evolution] resolve %s failed: %v", domain, rerr))
			continue
		}
		for _, ip := range resolved {
			if !enableIPv6 && ip.To4() == nil {
				continue
			}
			s := ip.String()
			if _, ok := seen[s]; ok {
				continue
			}
			seen[s] = struct{}{}
			ips = append(ips, s)
		}
	}
	if len(ips) == 0 {
		return "", fmt.Errorf("no IPs resolved")
	}
	return marshalJSON(ips), nil
}

// pollEvolution pushes progress snapshots every 500 ms until the task ends.
func (a *App) pollEvolution(stop <-chan struct{}, tester *evolution.Tester) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			a.mu.Lock()
			a.evoRunning = false
			a.mu.Unlock()
			return
		case <-ticker.C:
			task := tester.Snapshot()
			if task == nil {
				continue
			}
			a.pushEvolution(marshalJSON(task))
			if task.Status != evolution.StatusRunning && task.Status != evolution.StatusPending {
				a.mu.Lock()
				a.evoRunning = false
				a.mu.Unlock()
				a.dispatchLog("[evolution] task finished: " + string(task.Status))
				return
			}
		}
	}
}

// StopEvolutionTest stops the running evolution task (if any).
func (a *App) StopEvolutionTest() (err error) {
	defer recoverError(&err)
	a.mu.Lock()
	tester := a.tester
	poll := a.evoPollStop
	a.evoPollStop = nil
	a.evoRunning = false
	a.mu.Unlock()
	if poll != nil {
		close(poll)
	}
	if tester == nil {
		return nil
	}
	tester.StopTest()
	a.dispatchLog("[evolution] stopped by user")
	return nil
}

// GetEvolutionStatusJSON returns the current evolution.TestTask snapshot.
func (a *App) GetEvolutionStatusJSON() (out string) {
	defer recoverString(&out)
	a.mu.Lock()
	tester := a.tester
	last := a.lastTaskJSON
	a.mu.Unlock()
	if tester == nil {
		if last != "" {
			return last
		}
		return "{}"
	}
	task := tester.Snapshot()
	if task == nil {
		if last != "" {
			return last
		}
		return "{}"
	}
	return marshalJSON(task)
}

// ApplyEvolutionRule applies one generated rule to the site group list.
// An existing group with the same mode + domain set is updated in place
// (keeping its ID); otherwise a new group is added. The temp rule is kept
// so the user can re-apply after editing the group elsewhere.
func (a *App) ApplyEvolutionRule(ruleID string) (err error) {
	defer recoverError(&err)

	a.opMu.Lock()
	defer a.opMu.Unlock()

	rm, _, err := a.engineLocked()
	if err != nil {
		return err
	}
	a.mu.Lock()
	tester := a.tester
	a.mu.Unlock()
	if tester == nil {
		return fmt.Errorf("no evolution task is available")
	}
	rule := tester.GetTempRule(strings.TrimSpace(ruleID))
	if rule == nil {
		return fmt.Errorf("evolution rule %s not found", ruleID)
	}

	group := proxy.SiteGroup{}
	data, marshalErr := json.Marshal(rule.ToSiteGroup())
	if marshalErr != nil {
		return fmt.Errorf("build rule: %w", marshalErr)
	}
	if unmarshalErr := json.Unmarshal(data, &group); unmarshalErr != nil {
		return fmt.Errorf("build rule: %w", unmarshalErr)
	}
	if strings.TrimSpace(group.Name) == "" {
		group.Name = rule.Domain
	}
	group.ID = ""
	if err := sanitizeSiteGroupForWrite(&group); err != nil {
		return err
	}
	if existing, found := findSiteGroupByKey(rm, group.Mode, group.Domains); found {
		group.ID = existing.ID
		if err := rm.UpdateSiteGroup(group); err != nil {
			return err
		}
	} else if err := rm.AddSiteGroup(group); err != nil {
		return err
	}
	a.afterConfigChangedLocked()
	a.dispatchLog("[evolution] applied " + string(rule.Method) + " rule for " + rule.Domain)
	return nil
}

// findSiteGroupByKey finds an existing site group by mode + domain set
// (order- and case-insensitive).
func findSiteGroupByKey(rm *proxy.RuleManager, mode string, domains []string) (proxy.SiteGroup, bool) {
	target := normalizeDomainSet(domains)
	for _, sg := range rm.GetSiteGroups() {
		if sg.Mode != mode {
			continue
		}
		if sameDomainSet(target, normalizeDomainSet(sg.Domains)) {
			return sg, true
		}
	}
	return proxy.SiteGroup{}, false
}

func normalizeDomainSet(domains []string) map[string]struct{} {
	set := make(map[string]struct{}, len(domains))
	for _, d := range domains {
		if trimmed := strings.TrimSpace(strings.ToLower(d)); trimmed != "" {
			set[trimmed] = struct{}{}
		}
	}
	return set
}

func sameDomainSet(a, b map[string]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for d := range a {
		if _, ok := b[d]; !ok {
			return false
		}
	}
	return true
}
