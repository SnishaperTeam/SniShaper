package pages

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/SnishaperTeam/snishaper-core/evolution"
	"github.com/rivo/tview"

	"snishaper/app"
)

type evoSnapshot struct {
	id       string
	status   string
	progress int
	total    int
	results  []evolution.DomainTestResult
	rules    []*evolution.TempRule
}

type evoRuleItem struct {
	ID        string
	Name      string
	Domain    string
	SniFake   string
	Method    string
	Applied   bool
	main      string
	secondary string
}

type evoStepItem struct {
	Name    string
	Success bool
}

type evoResultItem struct {
	Domain        string
	Method        string
	Reachable     bool
	IsCloudflare  bool
	DelayMS       int64
	Error         string
	Timestamp     string
	BestIP        string
	NAT64SourceIP string
	SuccessIPs    []string
	Steps         []evoStepItem
	main          string
	secondary     string
	copyIPs       []string
}

func readEvoSnapshot(a *app.App) (evoSnapshot, bool) {
	snap := evoSnapshot{status: "idle"}
	if a == nil {
		return snap, true
	}
	st := a.GetEvolutionTestStatus()
	if st == nil {
		return snap, false
	}
	s, ok := st["status"].(string)
	if !ok || s == "" {
		return snap, false
	}
	snap.status = s
	if id, ok := st["id"].(string); ok {
		snap.id = id
	}
	snap.progress = evoInt(st["progress"])
	snap.total = evoInt(st["total"])
	if raw, ok := st["results"]; ok && raw != nil {
		if typed, ok := raw.([]evolution.DomainTestResult); ok {
			snap.results = typed
		} else if data, err := json.Marshal(raw); err == nil {
			_ = json.Unmarshal(data, &snap.results)
		}
	}
	if raw, ok := st["temp_rules"]; ok && raw != nil {
		if typed, ok := raw.([]*evolution.TempRule); ok {
			for _, r := range typed {
				if r != nil {
					snap.rules = append(snap.rules, r)
				}
			}
		} else if data, err := json.Marshal(raw); err == nil {
			_ = json.Unmarshal(data, &snap.rules)
		}
	}
	if len(snap.rules) == 0 {
		for _, r := range snap.results {
			if r.GeneratedRule != nil {
				snap.rules = append(snap.rules, r.GeneratedRule)
			}
		}
	}
	sort.SliceStable(snap.rules, func(i, j int) bool {
		if snap.rules[i].CreatedAt.Equal(snap.rules[j].CreatedAt) {
			return snap.rules[i].ID < snap.rules[j].ID
		}
		return snap.rules[i].CreatedAt.Before(snap.rules[j].CreatedAt)
	})
	return snap, true
}

func evoInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func evoMethodLabel(h Host, m string) string {
	switch m {
	case "direct":
		return h.T("evolution.methods.direct")
	case "domain_fronting":
		return h.T("evolution.methods.domain_fronting")
	case "tls_fragment":
		return h.T("evolution.methods.tls_fragment")
	case "ech":
		return h.T("evolution.methods.ech")
	case "quic":
		return h.T("evolution.methods.quic")
	case "unreachable", "":
		return h.T("evolution.methods.unreachable")
	default:
		return m
	}
}

func evoStepLabel(h Host, name string) string {
	key := strings.ReplaceAll(name, "-", "_")
	switch key {
	case "tcping":
		return h.T("evolution.steps.tcping")
	case "tcp_ping":
		return h.T("evolution.steps.tcp_ping")
	case "tcp_ping_nat64":
		return h.T("evolution.steps.tcp_ping_nat64")
	case "domain_fronting":
		return h.T("evolution.steps.domain_fronting")
	case "tls_fragment":
		return h.T("evolution.steps.tls_fragment")
	case "ech":
		return h.T("evolution.steps.ech")
	case "quic":
		return h.T("evolution.steps.quic")
	case "direct":
		return h.T("evolution.steps.direct")
	default:
		return strings.ReplaceAll(name, "_", " ")
	}
}

func evoRuleSummary(h Host, r evoRuleItem) string {
	summary := r.Name + " " + evoMethodLabel(h, r.Method) + " " +
		h.T("evolution.domain") + " " + r.Domain
	if r.SniFake != "" {
		summary += " " + h.T("evolution.sni") + " " + r.SniFake
	}
	return summary
}

func parseEvoDomains(s string) []string {
	var out []string
	for _, line := range strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func parseEvoIPs(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
}

func parseEvoSNIs(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '，'
	})
}

func evoCompletedKey(snap evoSnapshot) string {
	var b strings.Builder
	b.WriteString(snap.id)
	b.WriteString(fmt.Sprintf("|%d|%d|%d", len(snap.results), snap.total, snap.progress))
	for _, r := range snap.results {
		b.WriteString("|")
		b.WriteString(r.Domain)
		b.WriteString("@")
		b.WriteString(r.Timestamp.String())
	}
	return b.String()
}

func evoSingleLine(s string) string {
	return strings.Join(strings.Fields(s), ", ")
}

func evoCopyClipboard(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "clip")
	case "darwin":
		cmd = exec.Command("pbcopy")
	default:
		for _, c := range [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "-ib"}} {
			if _, err := exec.LookPath(c[0]); err == nil {
				cmd = exec.Command(c[0], c[1:]...)
				break
			}
		}
	}
	if cmd == nil {
		return fmt.Errorf("clipboard tool not found")
	}
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func setEvoTV(tv *tview.TextView, s string) {
	if tv == nil || tv.GetText(false) == s {
		return
	}
	row, col := tv.GetScrollOffset()
	tv.SetText(s)
	tv.ScrollTo(row, col)
}

// Evolution mirrors frontend/src/pages/Evolution.tsx: test / rules / results
// tabs, domain and candidate IP inputs, fronting SNIs, temporary rules and
// detailed test results with step badges.
func Evolution(host Host) *Page {
	const (
		tabTest = iota
		tabRules
		tabResults
	)
	tabNames := []string{"test", "rules", "results"}

	var (
		mu            sync.Mutex
		pal           Palette
		tab           = tabTest
		domains       string
		candidateIPs  string
		frontingSNI   string
		enableIPv6    bool
		resolving     bool
		running       bool
		busy          bool
		ipv6Available bool
		statusFailed  bool
		completedKey  string
		appliedIDs    = map[string]bool{}
		ruleIdx       int
		resultIdx     int
		curRules      []evoRuleItem
		curResults    []evoResultItem
		btnEnabled    []bool
		lastBtnSig    string
		lastTabSig    string
		lastPageTab   = -1
	)

	header := tview.NewTextView().SetDynamicColors(true).SetWrap(true)
	domainHeader := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	ipv6Warn := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	progressTV := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	ipHeader := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	ipHint := tview.NewTextView().SetDynamicColors(true).SetWrap(true)
	sniHeader := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	sniHint := tview.NewTextView().SetDynamicColors(true).SetWrap(true)
	flowHeader := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	flowSteps := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	flowDesc := tview.NewTextView().SetDynamicColors(true).SetWrap(true)
	rulesHeader := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	resultsHeader := tview.NewTextView().SetDynamicColors(true).SetWrap(false)

	ruleList := tview.NewList().
		ShowSecondaryText(true).
		SetHighlightFullLine(true).
		SetSelectedFocusOnly(false).
		SetWrapAround(false)
	resultList := tview.NewList().
		ShowSecondaryText(true).
		SetHighlightFullLine(true).
		SetSelectedFocusOnly(false).
		SetWrapAround(false)
	allTexts := []*tview.TextView{
		header, domainHeader, ipv6Warn, progressTV, ipHeader,
		ipHint, sniHeader, sniHint, flowHeader, flowSteps, flowDesc,
		rulesHeader, resultsHeader,
	}

	domainEditBtn := tview.NewButton(label(host, "evolution.domain_list"))
	ipsEditBtn := tview.NewButton(label(host, "evolution.ip_list"))
	sniEditBtn := tview.NewButton(label(host, "evolution.fronting_sni"))
	ipv6Btn := tview.NewButton(label(host, "evolution.enable_ipv6"))
	startStopBtn := tview.NewButton(label(host, "evolution.start_test"))
	queryBtn := tview.NewButton(label(host, "evolution.query_ips"))
	randomBtn := tview.NewButton(label(host, "evolution.random_ips"))
	copyBtn := tview.NewButton(label(host, "evolution.copy_ips"))
	convertBtn := tview.NewButton(label(host, "evolution.convert_to_rule"))
	copyRowBtn := tview.NewButton(label(host, "evolution.copy_ips"))

	allButtons := []*tview.Button{
		domainEditBtn, ipsEditBtn, sniEditBtn, ipv6Btn, startStopBtn,
		queryBtn, randomBtn, copyBtn, convertBtn, copyRowBtn,
	}

	tabBtns := []*tview.Button{
		tview.NewButton(label(host, "evolution.tab_test")),
		tview.NewButton(label(host, "evolution.tab_rules")),
		tview.NewButton(label(host, "evolution.tab_results")),
	}
	tabBar := tview.NewFlex()
	tabBar.AddItem(nil, 1, 0, false)
	for _, b := range tabBtns {
		tabBar.AddItem(b, 16, 0, true).AddItem(nil, 1, 0, false)
	}

	editRow := tview.NewFlex().
		AddItem(ipsEditBtn, ButtonWidth(label(host, "evolution.ip_list"))+2, 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(sniEditBtn, ButtonWidth(label(host, "evolution.fronting_sni"))+2, 0, true).
		AddItem(nil, 0, 1, false)

	testCtrlRow := tview.NewFlex()
	testCtrlRow.AddItem(domainEditBtn, ButtonWidth(label(host, "evolution.domain_list"))+2, 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(ipv6Btn, 20, 0, true).
		AddItem(ipv6Warn, 0, 1, false).
		AddItem(startStopBtn, 16, 0, true)

	ipBtnBar := tview.NewFlex()
	ipBtnBar.AddItem(queryBtn, 16, 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(randomBtn, 18, 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(copyBtn, 16, 0, true).
		AddItem(nil, 0, 1, false)

	rulesActionRow := tview.NewFlex().
		AddItem(convertBtn, ButtonWidth(label(host, "evolution.convert_to_rule"))+2, 0, true).
		AddItem(nil, 0, 1, false)
	resultsActionRow := tview.NewFlex().
		AddItem(copyRowBtn, ButtonWidth(label(host, "evolution.copy_ips"))+2, 0, true).
		AddItem(nil, 0, 1, false)

	testPanel := tview.NewFlex().SetDirection(tview.FlexRow)
	testPanel.
		AddItem(domainHeader, 1, 0, false).
		AddItem(testCtrlRow, 1, 0, false).
		AddItem(progressTV, 1, 0, false).
		AddItem(ipHeader, 1, 0, false).
		AddItem(ipBtnBar, 1, 0, false).
		AddItem(ipHint, 2, 0, false).
		AddItem(sniHeader, 1, 0, false).
		AddItem(editRow, 1, 0, false).
		AddItem(sniHint, 2, 0, false).
		AddItem(flowHeader, 1, 0, false).
		AddItem(flowSteps, 1, 0, false).
		AddItem(flowDesc, 2, 0, false).
		AddItem(nil, 0, 1, false)

	rulesPanel := tview.NewFlex().SetDirection(tview.FlexRow)
	rulesPanel.
		AddItem(rulesHeader, 1, 0, false).
		AddItem(ruleList, 0, 1, true).
		AddItem(rulesActionRow, 1, 0, false)

	resultsPanel := tview.NewFlex().SetDirection(tview.FlexRow)
	resultsPanel.
		AddItem(resultsHeader, 1, 0, false).
		AddItem(resultList, 0, 1, true).
		AddItem(resultsActionRow, 1, 0, false)

	pagesView := tview.NewPages()
	pagesView.AddPage(tabNames[tabTest], testPanel, true, true)
	pagesView.AddPage(tabNames[tabRules], rulesPanel, true, false)
	pagesView.AddPage(tabNames[tabResults], resultsPanel, true, false)

	view := tview.NewFlex().SetDirection(tview.FlexRow)
	view.AddItem(header, 2, 0, false)
	view.AddItem(tabBar, 1, 0, false)
	view.AddItem(pagesView, 0, 1, true)

	buildFocus := func(curTab int) []tview.Primitive {
		out := buttonsToPrimitives(tabBtns)
		switch curTab {
		case tabRules:
			out = append(out, ruleList, convertBtn)
		case tabResults:
			out = append(out, resultList, copyRowBtn)
		default:
			out = append(out,
				domainEditBtn, ipv6Btn, startStopBtn,
				queryBtn, randomBtn, copyBtn, ipsEditBtn, sniEditBtn,
			)
		}
		return out
	}

	page := &Page{
		Key:      "evolution",
		Title:    label(host, "evolution.title"),
		TitleKey: "evolution.title",
		View:     view,
		Focus:    buildFocus(tabTest),
	}

	for i := range tabBtns {
		idx := i
		tabBtns[i].SetSelectedFunc(func() {
			mu.Lock()
			tab = idx
			mu.Unlock()
			go host.Refresh()
		})
	}

	selectedRule := func() (evoRuleItem, bool) {
		mu.Lock()
		defer mu.Unlock()
		idx := ruleList.GetCurrentItem()
		if idx < 0 || idx >= len(curRules) {
			return evoRuleItem{}, false
		}
		return curRules[idx], true
	}

	selectedResult := func() (evoResultItem, bool) {
		mu.Lock()
		defer mu.Unlock()
		idx := resultList.GetCurrentItem()
		if idx < 0 || idx >= len(curResults) {
			return evoResultItem{}, false
		}
		return curResults[idx], true
	}

	openRuleConfirm := func(h Host, rule evoRuleItem) {
		h.ShowPicker(h.T("evolution.confirm_title"), []Option{
			{
				Label: h.T("evolution.confirm_convert"),
				Hint:  h.T("evolution.confirm_desc") + " " + evoRuleSummary(h, rule),
				OnSelect: func() {
					go func() {
						if err := h.App().ApplyEvolutionRule(rule.ID); err != nil {
							h.Log(h.T("evolution.convert_failed", map[string]any{"error": err.Error()}))
						} else {
							mu.Lock()
							appliedIDs[rule.ID] = true
							mu.Unlock()
							h.Log(h.T("evolution.convert_success", map[string]any{"name": rule.Name}))
						}
						h.Refresh()
					}()
				},
			},
			{Label: h.T("common.cancel"), OnSelect: func() {}},
		})
	}

	updateConvertLabel := func(index int) {
		mu.Lock()
		applied := index >= 0 && index < len(curRules) && curRules[index].Applied
		mu.Unlock()
		lbl := host.T("evolution.convert_to_rule")
		if applied {
			lbl = host.T("evolution.reapply_rule")
		}
		SetButtonLabel(convertBtn, lbl)
		rulesActionRow.ResizeItem(convertBtn, ButtonWidth(lbl)+2, 0)
	}
	ruleList.SetChangedFunc(func(index int, _, _ string, _ rune) {
		mu.Lock()
		ruleIdx = index
		mu.Unlock()
		updateConvertLabel(index)
	})
	ruleList.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if r, ok := selectedRule(); ok {
			openRuleConfirm(host, r)
		}
	})
	convertBtn.SetSelectedFunc(func() {
		if r, ok := selectedRule(); ok {
			openRuleConfirm(host, r)
		}
	})

	updateCopyRow := func(index int) {
		mu.Lock()
		can := index >= 0 && index < len(curResults) && len(curResults[index].copyIPs) > 0
		p := pal
		mu.Unlock()
		SetButtonTheme(copyRowBtn, p, can)
		copyRowBtn.SetDisabled(!can)
	}
	resultList.SetChangedFunc(func(index int, _, _ string, _ rune) {
		mu.Lock()
		resultIdx = index
		mu.Unlock()
		updateCopyRow(index)
	})

	copyResultIPs := func(h Host, r evoResultItem) {
		if len(r.copyIPs) == 0 {
			return
		}
		text := strings.Join(r.copyIPs, "\n")
		n := len(r.copyIPs)
		go func() {
			if err := evoCopyClipboard(text); err != nil {
				h.Log(h.T("evolution.copy_failed", map[string]any{"error": err.Error()}))
				return
			}
			if n == 1 {
				h.Log(h.T("evolution.ip_copied"))
			} else {
				h.Log(h.T("evolution.ips_copied", map[string]any{"count": n}))
			}
		}()
	}
	resultList.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if r, ok := selectedResult(); ok {
			copyResultIPs(host, r)
		}
	})
	copyRowBtn.SetSelectedFunc(func() {
		if r, ok := selectedResult(); ok {
			copyResultIPs(host, r)
		}
	})

	domainEditBtn.SetSelectedFunc(func() {
		mu.Lock()
		cur, blocked := domains, running || busy
		mu.Unlock()
		if blocked {
			return
		}
		host.ShowForm(host.T("evolution.domain_list"), []Field{{
			Key:         "domains",
			Label:       host.T("evolution.domain_list"),
			Initial:     cur,
			Placeholder: host.T("evolution.placeholder"),
			Multiline:   true,
		}}, func(values map[string]string) {
			mu.Lock()
			domains = strings.Join(parseEvoDomains(values["domains"]), "\n")
			mu.Unlock()
			host.Refresh()
		})
	})

	ipsEditBtn.SetSelectedFunc(func() {
		mu.Lock()
		cur, blocked := candidateIPs, running || busy
		mu.Unlock()
		if blocked {
			return
		}
		host.ShowForm(host.T("evolution.ip_list"), []Field{{
			Key:         "ips",
			Label:       host.T("evolution.ip_list"),
			Initial:     cur,
			Placeholder: host.T("evolution.ip_placeholder"),
			Multiline:   true,
		}}, func(values map[string]string) {
			mu.Lock()
			candidateIPs = strings.Join(parseEvoIPs(values["ips"]), "\n")
			mu.Unlock()
			host.Refresh()
		})
	})

	sniEditBtn.SetSelectedFunc(func() {
		mu.Lock()
		cur, blocked := frontingSNI, running || busy
		mu.Unlock()
		if blocked {
			return
		}
		host.ShowForm(host.T("evolution.fronting_sni"), []Field{{
			Key:         "sni",
			Label:       host.T("evolution.fronting_sni"),
			Initial:     cur,
			Placeholder: host.T("evolution.fronting_sni_placeholder"),
		}}, func(values map[string]string) {
			mu.Lock()
			frontingSNI = strings.Join(parseEvoSNIs(values["sni"]), ", ")
			mu.Unlock()
			host.Refresh()
		})
	})

	ipv6Btn.SetSelectedFunc(func() {
		mu.Lock()
		if running || busy || !ipv6Available {
			mu.Unlock()
			return
		}
		enableIPv6 = !enableIPv6
		mu.Unlock()
		go host.Refresh()
	})

	startStopBtn.SetSelectedFunc(func() {
		mu.Lock()
		if busy {
			mu.Unlock()
			return
		}
		isRun := running
		curDomains := domains
		ips := candidateIPs
		sni := frontingSNI
		v6 := enableIPv6
		domainList := parseEvoDomains(curDomains)
		if !isRun && len(domainList) == 0 {
			mu.Unlock()
			host.Log(host.T("evolution.empty_rules"))
			return
		}
		busy = true
		mu.Unlock()
		go host.Refresh()
		if isRun {
			go func() {
				err := host.App().StopEvolutionTest()
				mu.Lock()
				busy = false
				if err == nil {
					running = false
				}
				mu.Unlock()
				if err != nil {
					host.Log(host.T("evolution.stop_failed", map[string]any{"error": err.Error()}))
				} else {
					host.Log(host.T("evolution.stop_success"))
				}
				host.Refresh()
			}()
			return
		}
		ipList := parseEvoIPs(ips)
		sniList := parseEvoSNIs(sni)
		go func() {
			_, err := host.App().StartEvolutionTest(domainList, v6, ipList, sniList)
			mu.Lock()
			busy = false
			mu.Unlock()
			if err != nil {
				host.Log(host.T("evolution.start_failed", map[string]any{"error": err.Error()}))
			} else {
				host.Log(host.T("evolution.start_success", map[string]any{"count": len(domainList)}))
			}
			host.Refresh()
		}()
	})

	queryBtn.SetSelectedFunc(func() {
		mu.Lock()
		if resolving || running || busy {
			mu.Unlock()
			return
		}
		curDomains := domains
		v6 := enableIPv6
		resolving = true
		mu.Unlock()
		domainList := parseEvoDomains(curDomains)
		if len(domainList) == 0 {
			mu.Lock()
			resolving = false
			mu.Unlock()
			host.Log(host.T("evolution.empty_rules"))
			return
		}
		go func() {
			ips, err := host.App().ResolveEvolutionIPs(domainList, v6)
			mu.Lock()
			resolving = false
			if err == nil {
				candidateIPs = strings.Join(ips, "\n")
			}
			mu.Unlock()
			if err != nil {
				host.Log(host.T("evolution.query_ips_failed", map[string]any{"error": err.Error()}))
			} else {
				host.Log(host.T("evolution.query_ips_success", map[string]any{"count": len(ips)}))
			}
			host.Refresh()
		}()
	})

	randomBtn.SetSelectedFunc(func() {
		mu.Lock()
		if running || busy {
			mu.Unlock()
			return
		}
		lines := parseEvoIPs(candidateIPs)
		mu.Unlock()
		existing := make(map[string]bool, len(lines))
		prefixSet := map[string]bool{}
		for _, s := range lines {
			existing[s] = true
			ip := net.ParseIP(s)
			if ip == nil || ip.To4() == nil {
				continue
			}
			parts := strings.Split(s, ".")
			if len(parts) == 4 {
				prefixSet[strings.Join(parts[:3], ".")] = true
			}
		}
		if len(prefixSet) == 0 {
			host.Log(host.T("evolution.random_ips_need_ipv4"))
			return
		}
		prefixes := make([]string, 0, len(prefixSet))
		for p := range prefixSet {
			prefixes = append(prefixes, p)
		}
		sort.Strings(prefixes)
		var added []string
		for _, prefix := range prefixes {
			generated, attempts := 0, 0
			for generated < 3 && attempts < 60 {
				attempts++
				ip := fmt.Sprintf("%s.%d", prefix, 1+rand.Intn(254))
				if existing[ip] {
					continue
				}
				existing[ip] = true
				added = append(added, ip)
				generated++
			}
		}
		if len(added) == 0 {
			host.Log(host.T("evolution.random_ips_full"))
			return
		}
		mu.Lock()
		candidateIPs = strings.Join(append(lines, added...), "\n")
		mu.Unlock()
		host.Log(host.T("evolution.random_ips_success", map[string]any{"count": len(added)}))
		go host.Refresh()
	})

	copyBtn.SetSelectedFunc(func() {
		mu.Lock()
		ips := parseEvoIPs(candidateIPs)
		mu.Unlock()
		if len(ips) == 0 {
			return
		}
		text := strings.Join(ips, "\n")
		n := len(ips)
		go func() {
			if err := evoCopyClipboard(text); err != nil {
				host.Log(host.T("evolution.copy_failed", map[string]any{"error": err.Error()}))
				return
			}
			host.Log(host.T("evolution.ips_copied", map[string]any{"count": n}))
		}()
	})

	page.Refresh = func(h Host) State {
		snap, statusOK := readEvoSnapshot(h.App())
		if !statusOK {
			return State{Apply: func() {
				mu.Lock()
				shouldLog := !statusFailed
				statusFailed = true
				mu.Unlock()
				if shouldLog {
					h.Log(h.T("evolution.status_failed"))
				}
			}}
		}
		ipv6OK := h.App() != nil && h.App().GetIPv6Available()

		mu.Lock()
		completionKey := evoCompletedKey(snap)
		justCompleted := snap.status == "completed" && completionKey != completedKey
		capturedTab := tab
		curTab := capturedTab
		if justCompleted {
			curTab = tabResults
		}
		domVal := domains
		ipVal := candidateIPs
		sniVal := frontingSNI
		v6 := enableIPv6
		isResolving := resolving
		curRuleIdx := ruleIdx
		curResultIdx := resultIdx
		busyNow := busy
		p := pal
		appliedCopy := make(map[string]bool, len(appliedIDs))
		for k, v := range appliedIDs {
			appliedCopy[k] = v
		}
		mu.Unlock()

		runningNow := snap.status == "running" || snap.status == "pending"
		domainList := parseEvoDomains(domVal)
		ipList := parseEvoIPs(ipVal)

		ruleItems := make([]evoRuleItem, 0, len(snap.rules))
		appliedCount := 0
		for _, r := range snap.rules {
			name := r.Name
			if name == "" {
				name = r.Domain
			}
			applied := r.IsApplied || appliedCopy[r.ID]
			if applied {
				appliedCount++
			}
			method := string(r.Method)
			main := "  " + name + "  " + evoMethodLabel(h, method)
			if applied {
				main += "  " + h.T("evolution.applied")
			}
			secondary := "    " + r.Domain
			if r.SniFake != "" {
				secondary += "  " + h.T("evolution.sni") + " " + r.SniFake
			}
			ruleItems = append(ruleItems, evoRuleItem{
				ID: r.ID, Name: name, Domain: r.Domain, SniFake: r.SniFake,
				Method: method, Applied: applied, main: main, secondary: secondary,
			})
		}

		successCount, failCount := 0, 0
		resultItems := make([]evoResultItem, 0, len(snap.results))
		for _, r := range snap.results {
			if r.Reachable {
				successCount++
			} else {
				failCount++
			}
			item := evoResultItem{
				Domain:        r.Domain,
				Method:        string(r.Method),
				Reachable:     r.Reachable,
				IsCloudflare:  r.IsCloudflare,
				DelayMS:       r.Delay.Milliseconds(),
				Error:         r.Error,
				BestIP:        r.BestIP,
				NAT64SourceIP: r.NAT64SourceIP,
			}
			if !r.Timestamp.IsZero() {
				item.Timestamp = r.Timestamp.Format("15:04:05")
			}
			if len(r.SuccessIPs) > 0 {
				item.SuccessIPs = append([]string(nil), r.SuccessIPs...)
			}
			for _, st := range r.StepResults {
				item.Steps = append(item.Steps, evoStepItem{Name: st.StepName, Success: st.Success})
			}
			main := "  " + r.Domain + "  "
			if r.Reachable {
				main += evoMethodLabel(h, item.Method)
				if r.IsCloudflare {
					main += "  " + h.T("evolution.cloudflare")
				}
				main += "  " + h.T("evolution.delay", map[string]any{"ms": item.DelayMS})
			} else {
				main += h.T("evolution.unreachable")
				if r.Error != "" {
					main += "  " + r.Error
				}
			}
			if item.Timestamp != "" {
				main += "  " + item.Timestamp
			}
			item.main = main

			seen := map[string]bool{}
			addIP := func(ip string) {
				if ip == "" || seen[ip] {
					return
				}
				seen[ip] = true
				item.copyIPs = append(item.copyIPs, ip)
			}
			addIP(r.BestIP)
			addIP(r.NAT64SourceIP)
			for _, ip := range r.SuccessIPs {
				addIP(ip)
			}
			var parts []string
			if r.BestIP != "" {
				parts = append(parts, r.BestIP)
			}
			if r.NAT64SourceIP != "" {
				parts = append(parts, "NAT64 "+r.NAT64SourceIP)
			}
			if len(r.SuccessIPs) > 0 {
				parts = append(parts, h.T("evolution.success_ips")+": "+strings.Join(r.SuccessIPs, ", "))
			}
			for _, st := range item.Steps {
				step := evoStepLabel(h, st.Name)
				if !st.Success {
					step += " " + h.T("evolution.unreachable")
				}
				parts = append(parts, step)
			}
			item.secondary = "    " + strings.Join(parts, "  ")
			resultItems = append(resultItems, item)
		}

		headerText := p.AccentBold() + Esc(h.T("evolution.title")) + "[-:-:-]"
		if len(snap.results) > 0 {
			headerText += "  " + p.OKTag() + fmt.Sprintf("%d", successCount) + "[-:-:-]" +
				"  " + p.BadTag() + fmt.Sprintf("%d", failCount) + "[-:-:-]"
		}
		headerText += "\n" + p.MutedTag() + Esc(h.T("evolution.subtitle")) + "[-:-:-]"

		domainPreview := h.T("evolution.placeholder")
		if domVal != "" {
			domainPreview = domVal
		}
		domainHeaderText := p.AccentBold() + Esc(h.T("evolution.domain_list")) + "[-:-:-]  " +
			p.MutedTag() + Esc(h.T("evolution.domain_count", map[string]any{"count": len(domainList)})) + "[-:-:-]" +
			"  " + p.MutedTag() + Esc(evoSingleLine(domainPreview)) + "[-:-:-]"
		ipv6State := h.T("common.off")
		if v6 {
			ipv6State = h.T("common.on")
		}
		ipv6Label := h.T("evolution.enable_ipv6") + " " + ipv6State
		ipv6WarnText := ""
		if !ipv6OK {
			ipv6WarnText = " " + p.WarnTag() + "(" + Esc(h.T("network.ipv6_warn_suffix")) + ")[-:-:-]"
		}
		startStopLabel := h.T("evolution.start_test")
		if runningNow {
			startStopLabel = h.T("evolution.stop_test")
		}
		progressText := ""
		if runningNow {
			cur, total := snap.progress, snap.total
			barWidth := 24
			filled := 0
			if total > 0 {
				filled = cur * barWidth / total
				if filled > barWidth {
					filled = barWidth
				}
			}
			bar := "[" + strings.Repeat("#", filled) + strings.Repeat("-", barWidth-filled) + "]"
			progressText = p.AccentBold() + Esc(h.T("evolution.test_progress")) + "[-:-:-] " +
				fmt.Sprintf("%d / %d", cur, total) + "  " +
				p.AccentTag() + bar + "[-:-:-]"
			if cur > 0 {
				progressText += "  " + p.MutedTag() + Esc(h.T("evolution.testing_domain", map[string]any{"current": cur})) + "[-:-:-]"
			}
		}

		ipPreview := h.T("evolution.ip_placeholder")
		if ipVal != "" {
			ipPreview = ipVal
		}
		ipHeaderText := p.AccentBold() + Esc(h.T("evolution.ip_list")) + "[-:-:-]  " +
			p.MutedTag() + Esc(h.T("evolution.ip_count", map[string]any{"count": len(ipList)})) + "[-:-:-]" +
			"  " + p.MutedTag() + Esc(evoSingleLine(ipPreview)) + "[-:-:-]"
		ipHintText := p.MutedTag() + Esc(h.T("evolution.ip_hint")) + "[-:-:-]"
		sniPreview := h.T("evolution.fronting_sni_placeholder")
		if sniVal != "" {
			sniPreview = sniVal
		}
		sniHeaderText := p.AccentBold() + Esc(h.T("evolution.fronting_sni")) + "[-:-:-]" +
			"  " + p.MutedTag() + Esc(evoSingleLine(sniPreview)) + "[-:-:-]"
		sniHintText := p.MutedTag() + Esc(h.T("evolution.fronting_sni_hint")) + "[-:-:-]"
		flowHeaderText := p.AccentBold() + Esc(h.T("evolution.test_flow")) + "[-:-:-]"
		stepNames := []string{
			h.T("evolution.steps.tcping"),
			h.T("evolution.steps.domain_fronting"),
			h.T("evolution.steps.tls_fragment"),
			h.T("evolution.steps.ech"),
			h.T("evolution.steps.quic"),
			h.T("evolution.steps.direct"),
		}
		flowStepsText := p.AccentTag() + Esc(strings.Join(stepNames, " -> ")) + "[-:-:-]"
		flowDescText := p.MutedTag() + Esc(h.T("evolution.test_flow_desc")) + "[-:-:-]"

		tabLabels := []string{h.T("evolution.tab_test"), h.T("evolution.tab_rules"), h.T("evolution.tab_results")}
		if len(ruleItems) > 0 {
			tabLabels[1] += fmt.Sprintf(" (%d)", len(ruleItems))
		}
		if len(resultItems) > 0 {
			tabLabels[2] += fmt.Sprintf(" (%d)", len(resultItems))
		}

		if curRuleIdx < 0 || curRuleIdx >= len(ruleItems) {
			curRuleIdx = 0
		}
		if curResultIdx < 0 || curResultIdx >= len(resultItems) {
			curResultIdx = 0
		}
		convertLabel := h.T("evolution.convert_to_rule")
		if curRuleIdx < len(ruleItems) && ruleItems[curRuleIdx].Applied {
			convertLabel = h.T("evolution.reapply_rule")
		}
		copyRowEnabled := curResultIdx < len(resultItems) && len(resultItems[curResultIdx].copyIPs) > 0
		labels := []string{
			h.T("evolution.domain_list"), h.T("evolution.ip_list"), h.T("evolution.fronting_sni"),
			ipv6Label, startStopLabel, h.T("evolution.query_ips"), h.T("evolution.random_ips"),
			h.T("evolution.copy_ips"), convertLabel, h.T("evolution.copy_ips"),
		}
		enabled := []bool{
			!runningNow && !busyNow,
			!runningNow && !busyNow,
			!runningNow && !busyNow,
			!runningNow && !busyNow && ipv6OK,
			!isResolving && !busyNow && (runningNow || len(domainList) > 0),
			!runningNow && !busyNow && !isResolving && len(domainList) > 0,
			!runningNow && !busyNow && len(ipList) > 0,
			len(ipList) > 0,
			len(ruleItems) > 0,
			copyRowEnabled,
		}
		btnSig := strings.Join(labels, "\x00") + "|" + fmt.Sprint(enabled)
		tabSig := strings.Join(tabLabels, "\x00")

		rulesHeaderText := ""
		if len(ruleItems) > 0 {
			rulesHeaderText = p.AccentBold() + Esc(h.T("evolution.temp_rules")) + "[-:-:-]  " +
				p.MutedTag() + Esc(h.T("evolution.applied_count", map[string]any{
				"applied": appliedCount, "total": len(ruleItems),
			})) + "[-:-:-]"
		}
		ruleRows := make([]ListRow, 0, len(ruleItems))
		if len(ruleItems) == 0 {
			ruleRows = append(ruleRows, ListRow{
				Main:      Esc("  " + h.T("evolution.empty_rules")),
				Secondary: Esc("    " + h.T("evolution.empty_rules_desc")),
			})
		} else {
			for _, r := range ruleItems {
				ruleRows = append(ruleRows, ListRow{Main: Esc(r.main), Secondary: Esc(r.secondary)})
			}
		}

		resultsHeaderText := ""
		if len(resultItems) > 0 {
			resultsHeaderText = p.AccentBold() + Esc(h.T("evolution.test_results")) + "[-:-:-]  " +
				p.MutedTag() + fmt.Sprintf("%d", len(resultItems)) + "[-:-:-]   " +
				p.OKTag() + Esc(h.T("evolution.success_count", map[string]any{"count": successCount})) + "[-:-:-]  " +
				p.BadTag() + Esc(h.T("evolution.fail_count", map[string]any{"count": failCount})) + "[-:-:-]"
		}
		resultRows := make([]ListRow, 0, len(resultItems))
		if len(resultItems) == 0 {
			resultRows = append(resultRows, ListRow{
				Main:      Esc("  " + h.T("evolution.empty_results")),
				Secondary: Esc("    " + h.T("evolution.empty_results_desc")),
			})
		} else {
			for _, r := range resultItems {
				resultRows = append(resultRows, ListRow{Main: Esc(r.main), Secondary: Esc(r.secondary)})
			}
		}

		return State{Focus: buildFocus(curTab), Apply: func() {
			mu.Lock()
			statusFailed = false
			running = runningNow
			ipv6Available = ipv6OK
			if justCompleted {
				completedKey = completionKey
				if tab == capturedTab {
					tab = curTab
				}
			}
			displayTab := tab
			curRules = append([]evoRuleItem(nil), ruleItems...)
			curResults = append([]evoResultItem(nil), resultItems...)
			ruleIdx = curRuleIdx
			resultIdx = curResultIdx
			mu.Unlock()

			if justCompleted {
				h.Log(h.T("evolution.complete_success", map[string]any{"count": len(snap.results)}))
			}

			setEvoTV(header, headerText)
			setEvoTV(domainHeader, domainHeaderText)
			setEvoTV(ipv6Warn, ipv6WarnText)
			setEvoTV(progressTV, progressText)
			setEvoTV(ipHeader, ipHeaderText)
			setEvoTV(ipHint, ipHintText)
			setEvoTV(sniHeader, sniHeaderText)
			setEvoTV(sniHint, sniHintText)
			setEvoTV(flowHeader, flowHeaderText)
			setEvoTV(flowSteps, flowStepsText)
			setEvoTV(flowDesc, flowDescText)
			setEvoTV(rulesHeader, rulesHeaderText)
			setEvoTV(resultsHeader, resultsHeaderText)

			if btnSig != lastBtnSig {
				lastBtnSig = btnSig
				for i, b := range allButtons {
					SetButtonLabel(b, labels[i])
					SetButtonTheme(b, p, enabled[i])
					b.SetDisabled(!enabled[i])
				}
				testCtrlRow.ResizeItem(domainEditBtn, ButtonWidth(labels[0])+2, 0)
				editRow.ResizeItem(ipsEditBtn, ButtonWidth(labels[1])+2, 0)
				editRow.ResizeItem(sniEditBtn, ButtonWidth(labels[2])+2, 0)
				testCtrlRow.ResizeItem(ipv6Btn, ButtonWidth(labels[3])+2, 0)
				testCtrlRow.ResizeItem(startStopBtn, ButtonWidth(labels[4])+2, 0)
				ipBtnBar.ResizeItem(queryBtn, ButtonWidth(labels[5])+2, 0)
				ipBtnBar.ResizeItem(randomBtn, ButtonWidth(labels[6])+2, 0)
				ipBtnBar.ResizeItem(copyBtn, ButtonWidth(labels[7])+2, 0)
				rulesActionRow.ResizeItem(convertBtn, ButtonWidth(labels[8])+2, 0)
				resultsActionRow.ResizeItem(copyRowBtn, ButtonWidth(labels[9])+2, 0)
				mu.Lock()
				btnEnabled = append([]bool(nil), enabled...)
				mu.Unlock()
			}

			if tabSig != lastTabSig {
				lastTabSig = tabSig
				for i, b := range tabBtns {
					SetButtonLabel(b, tabLabels[i])
					w := ButtonWidth(tabLabels[i]) + 4
					if w < 12 {
						w = 12
					}
					tabBar.ResizeItem(b, w, 0)
				}
			}
			normal, active := ButtonStyles(p)
			for i, b := range tabBtns {
				if i == displayTab {
					b.SetStyle(active).SetActivatedStyle(active)
				} else {
					b.SetStyle(normal).SetActivatedStyle(active)
				}
			}
			if displayTab != lastPageTab {
				lastPageTab = displayTab
				pagesView.SwitchToPage(tabNames[displayTab])
			}

			SyncList(ruleList, ruleRows)
			SyncList(resultList, resultRows)
			mu.Lock()
			ruleIdx = ruleList.GetCurrentItem()
			resultIdx = resultList.GetCurrentItem()
			mu.Unlock()
			updateConvertLabel(ruleList.GetCurrentItem())
			updateCopyRow(resultList.GetCurrentItem())
		}}
	}

	page.Theme = func(p Palette) {
		mu.Lock()
		pal = p
		en := append([]bool(nil), btnEnabled...)
		mu.Unlock()
		for _, t := range allTexts {
			t.SetTextColor(p.Text).SetBackgroundColor(p.BG)
		}
		for i, b := range allButtons {
			enabled := i >= len(en) || en[i]
			SetButtonTheme(b, p, enabled)
			b.SetDisabled(!enabled)
		}
		ThemeButtons(p, tabBtns)
		for _, box := range []*tview.Flex{
			view, testPanel, rulesPanel, resultsPanel, tabBar, testCtrlRow, ipBtnBar,
			editRow, rulesActionRow, resultsActionRow,
		} {
			box.SetBackgroundColor(p.BG)
		}
		for _, l := range []*tview.List{ruleList, resultList} {
			l.SetMainTextColor(p.Text).
				SetSecondaryTextColor(p.Muted).
				SetSelectedTextColor(p.AccentText).
				SetSelectedBackgroundColor(p.Accent).
				SetBackgroundColor(p.BG).
				SetBorderColor(p.Border)
		}
	}
	return page
}
