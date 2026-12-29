package pages

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SnishaperTeam/snishaper-core/proxy"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

var ruleFilterModes = []string{"ALL", "MITM", "TLS-RF", "QUIC", "TRANSPARENT", "MIGRATION"}
var ruleSourceFilters = []string{"all", "default", "override", "user"}

const ruleActionCount = 6

var ruleModeIDs = []string{"mitm", "tls-rf", "quic", "transparent", "direct", "migration"}
var ruleDNSOptionIDs = []string{"", "system", "prefer_ipv4", "prefer_ipv6", "ipv4_only", "ipv6_only"}
var ruleSNIPolicyIDs = []string{"", "none", "original", "fake", "upstream", "spoof"}
var ruleCertVerifyIDs = []string{"strict_real", "allow_names", "allow_suffixes", "allow_spki", "chain_only", ""}
var ruleQUICFieldIDs = []string{"reserved_bits", "prepend_ack", "decoy_crypto", "fragment_crypto", "double_hello", "punycode_sni"}

// ruleAllowedDynamicKeys is the whitelist of locale keys that may be composed
// at runtime from the fixed option lists above.
func ruleCertVerifyKeys(id string) (labelKey, descKey string) {
	switch id {
	case "strict_real":
		return "dns.modes.strict", "dns.mode_descs.strict"
	case "allow_names":
		return "dns.modes.names", "dns.mode_descs.names"
	case "allow_suffixes":
		return "dns.modes.suffixes", "dns.mode_descs.suffixes"
	case "allow_spki":
		return "dns.modes.spki", "dns.mode_descs.spki"
	case "chain_only":
		return "dns.modes.chain", "dns.mode_descs.chain"
	default:
		return "rules.cert_policy.ignore", "rules.cert_policy.ignore_hint"
	}
}

var ruleAllowedDynamicKeys = func() map[string]bool {
	m := map[string]bool{}
	for _, id := range ruleModeIDs {
		m["rules.modes."+id] = true
	}
	for _, id := range ruleDNSOptionIDs {
		base := id
		if base == "" {
			base = "default"
		}
		m["rules.dns_options."+base] = true
	}
	for _, id := range ruleSNIPolicyIDs {
		base := id
		if base == "" {
			base = "default"
		}
		m["rules.form.sni_policy_"+base] = true
		m["rules.form.sni_policy_"+base+"_desc"] = true
	}
	for _, id := range ruleCertVerifyIDs {
		labelKey, descKey := ruleCertVerifyKeys(id)
		m[labelKey] = true
		m[descKey] = true
	}
	for _, id := range ruleQUICFieldIDs {
		m["rules.quic_rewrite."+id] = true
	}
	for _, s := range ruleSourceFilters {
		m["rules.source_"+s] = true
	}
	for _, k := range []string{
		"rules.form.enable_rule", "rules.form.enable_hint", "rules.form.ech_enable", "rules.form.ech_hint",
		"rules.form.nat64_enable", "rules.form.nat64_hint", "rules.form.cf_pool", "rules.form.cf_pool_hint",
		"rules.fragment.tcp_only", "rules.fragment.randomize", "rules.fragment.randomize_hint",
		"rules.fragment.minorver", "rules.fragment.oob", "rules.quic_rewrite.enable", "rules.quic_rewrite.hint",
		"dns.allow_unknown", "rules.form.cert_verify_warn",
	} {
		m[k] = true
	}
	return m
}()

func ruleT(h Host, key string) string {
	if !ruleAllowedDynamicKeys[key] {
		return ""
	}
	if h == nil {
		return key
	}
	return h.T(key)
}

type ruleDiffRow struct {
	field    string
	current  string
	upstream string
}

type ruleRevertPrompt struct {
	group proxy.SiteGroup
	rows  []ruleDiffRow
}

type rulePageState struct {
	mu             sync.Mutex
	filterMode     string
	sourceFilter   string
	search         string
	selectedID     string
	updating       bool
	groups         []proxy.SiteGroup
	layers         map[string]string
	pendingExplain *proxy.MatchExplanation
	pendingRevert  *ruleRevertPrompt
	pendingForm    *ruleFormState
	explainRunning bool
	ipv6Available  bool
	ipv6Checked    bool
	ipv6Checking   bool
	ipv6At         time.Time
}

func (s *rulePageState) snapshot() (mode, source, query, selID string, updating bool, groups []proxy.SiteGroup, layers map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.filterMode, s.sourceFilter, s.search, s.selectedID, s.updating,
		append([]proxy.SiteGroup(nil), s.groups...), s.layers
}

func (s *rulePageState) takePendingExplain() *proxy.MatchExplanation {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.pendingExplain
	s.pendingExplain = nil
	return v
}

func (s *rulePageState) takePendingRevert() *ruleRevertPrompt {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.pendingRevert
	s.pendingRevert = nil
	return v
}

func (s *rulePageState) takePendingForm() *ruleFormState {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.pendingForm
	s.pendingForm = nil
	return v
}

func (s *rulePageState) selectedRule() (proxy.SiteGroup, string, bool) {
	mode, source, query, selID, _, groups, layers := s.snapshot()
	filtered := orderedRuleGroups(filterRuleGroups(groups, layers, mode, source, query))
	g, ok := ruleByID(filtered, selID)
	if !ok && len(filtered) > 0 {
		g, ok = filtered[0], true
		s.mu.Lock()
		if s.selectedID != g.ID {
			s.selectedID = g.ID
		}
		s.mu.Unlock()
	}
	return g, layers[g.ID], ok
}

func loadRuleViewState() (mode, source, search string) {
	mode, source, search = "ALL", "all", ""
	_, uiGroup := loadSettingsUIPrefs()
	if ruleSourceAllowed(uiGroup) {
		source = uiGroup
	}
	raw, err := os.ReadFile(settingsUIPrefsPath())
	if err != nil {
		return
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return
	}
	if v, ok := doc["filterMode"].(string); ok && ruleModeAllowed(v) {
		mode = v
	}
	if v, ok := doc["sourceFilter"].(string); ok && ruleSourceAllowed(v) {
		source = v
	}
	if v, ok := doc["search"].(string); ok {
		search = v
	}
	return
}

func saveRuleViewState(mode, source, search string) {
	go func() {
		uiPrefsMu.Lock()
		defer uiPrefsMu.Unlock()
		doc := map[string]any{}
		if raw, err := os.ReadFile(settingsUIPrefsPath()); err == nil {
			_ = json.Unmarshal(raw, &doc)
		}
		doc["filterMode"] = mode
		doc["sourceFilter"] = source
		doc["search"] = search
		doc["rules_group"] = source
		data, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return
		}
		path := settingsUIPrefsPath()
		if os.MkdirAll(filepath.Dir(path), 0755) == nil {
			_ = os.WriteFile(path, data, 0644)
		}
	}()
}

func ruleModeAllowed(v string) bool {
	for _, m := range ruleFilterModes {
		if m == v {
			return true
		}
	}
	return false
}

func ruleSourceAllowed(v string) bool {
	for _, s := range ruleSourceFilters {
		if s == v {
			return true
		}
	}
	return false
}

// Rules mirrors frontend/src/pages/Rules.tsx: header actions (explain, update,
// export, add), subscription source notice, mode/source/search filters, and
// website groups sorted case-insensitively with Others last.
func Rules(host Host) *Page {
	initMode, initSource, initSearch := loadRuleViewState()
	st := &rulePageState{filterMode: initMode, sourceFilter: initSource, search: initSearch, ipv6Available: true}

	headerActions := []Action{
		{Label: label(host, "rules.explain_button"), Run: func(h Host) {
			openRuleExplainForm(h, st)
		}},
		{Label: label(host, "rules.update_rules"), Run: func(h Host) {
			st.mu.Lock()
			if st.updating {
				st.mu.Unlock()
				h.Log(h.T("rules.update_running"))
				return
			}
			st.updating = true
			st.mu.Unlock()
			h.Refresh()
			go func() {
				defer func() {
					st.mu.Lock()
					st.updating = false
					st.mu.Unlock()
					h.Refresh()
				}()
				runRuleUpdate(h)
			}()
		}},
		{Label: label(host, "rules.export_aria"), Run: func(h Host) {
			openRuleExportForm(h, st)
		}},
		{Label: label(host, "rules.add_rule"), Run: func(h Host) {
			openRuleForm(h, st, nil)
		}},
	}

	modeBar := tview.NewFlex()
	modeButtons := make([]*tview.Button, len(ruleFilterModes))
	for i, m := range ruleFilterModes {
		b := tview.NewButton(ruleModeFilterLabel(host, m))
		b.SetSelectedFunc(func() {
			if host == nil {
				return
			}
			st.mu.Lock()
			st.filterMode = m
			st.selectedID = ""
			fm, sf, q := st.filterMode, st.sourceFilter, st.search
			st.mu.Unlock()
			saveRuleViewState(fm, sf, q)
			host.Refresh()
		})
		modeButtons[i] = b
		modeBar.AddItem(b, 0, 1, true)
	}
	sourceBar := tview.NewFlex()
	sourceButtons := make([]*tview.Button, len(ruleSourceFilters))
	for i, src := range ruleSourceFilters {
		b := tview.NewButton(ruleT(host, "rules.source_"+src))
		b.SetSelectedFunc(func() {
			if host == nil {
				return
			}
			st.mu.Lock()
			st.sourceFilter = src
			st.selectedID = ""
			fm, sf, q := st.filterMode, st.sourceFilter, st.search
			st.mu.Unlock()
			saveRuleViewState(fm, sf, q)
			host.Refresh()
		})
		sourceButtons[i] = b
		sourceBar.AddItem(b, 0, 1, true)
	}
	searchField := tview.NewInputField().SetPlaceholder(label(host, "rules.search_placeholder"))
	suppressSearch := false
	searchField.SetChangedFunc(func(text string) {
		if suppressSearch || host == nil {
			return
		}
		st.mu.Lock()
		if st.search == text {
			st.mu.Unlock()
			return
		}
		st.search = text
		st.selectedID = ""
		fm, sf := st.filterMode, st.sourceFilter
		st.mu.Unlock()
		saveRuleViewState(fm, sf, text)
		host.Refresh()
	})
	clearBtn := tview.NewButton(label(host, "common.clear"))
	clearBtn.SetSelectedFunc(func() {
		if host == nil {
			return
		}
		st.mu.Lock()
		st.search = ""
		st.selectedID = ""
		fm, sf := st.filterMode, st.sourceFilter
		st.mu.Unlock()
		saveRuleViewState(fm, sf, "")
		host.Refresh()
	})
	searchRow := tview.NewFlex().
		AddItem(searchField, 0, 1, true).
		AddItem(nil, 1, 0, false).
		AddItem(clearBtn, ButtonWidth(label(host, "common.clear")), 0, true)

	actionActions := []Action{
		{Label: label(host, "rules.toggle_rule_aria"), Run: func(h Host) {
			g, _, ok := st.selectedRule()
			if !ok {
				h.Log(h.T("rules.no_results"))
				return
			}
			go func() {
				next := !g.Enabled
				g.Enabled = next
				if err := h.App().UpdateSiteGroup(g); err != nil {
					h.Log(h.T("rules.toggle_failed") + ": " + err.Error())
					h.Refresh()
					return
				}
				if next {
					h.Log(h.T("rules.rule_enabled", map[string]any{"name": g.Name}))
				} else {
					h.Log(h.T("rules.rule_disabled", map[string]any{"name": g.Name}))
				}
				h.Refresh()
			}()
		}},
		{Label: label(host, "common.edit"), Run: func(h Host) {
			g, _, ok := st.selectedRule()
			if !ok {
				h.Log(h.T("rules.no_results"))
				return
			}
			openRuleForm(h, st, &g)
		}},
		{Label: label(host, "common.delete"), Run: func(h Host) {
			g, _, ok := st.selectedRule()
			if !ok {
				h.Log(h.T("rules.no_results"))
				return
			}
			h.ShowPicker(h.T("rules.delete_rule"), []Option{
				{Group: h.T("rules.delete_hint")},
				{Label: h.T("common.delete") + " " + g.Name + h.T("rules.delete_warning"), Disabled: true},
				{
					Label: h.T("common.confirm"),
					OnSelect: func() {
						go func() {
							if err := h.App().DeleteSiteGroup(g.ID); err != nil {
								h.Log(h.T("rules.notifications.delete_error") + ": " + err.Error())
								h.Refresh()
								return
							}
							h.Log(h.T("rules.notifications.deleted"))
							h.Refresh()
						}()
					},
				},
				{Label: h.T("common.cancel")},
			})
		}},
		{Label: label(host, "rules.revert_rule"), Run: func(h Host) {
			g, layer, ok := st.selectedRule()
			if !ok {
				h.Log(h.T("rules.no_results"))
				return
			}
			if layer != "override" {
				h.Log(h.T("rules.revert_hint"))
				return
			}
			go func() {
				up := h.App().GetUpstreamSiteGroup(g.ID)
				var rows []ruleDiffRow
				if up != nil {
					rows = ruleComputeRevertDiff(g, *up)
				}
				st.mu.Lock()
				st.pendingRevert = &ruleRevertPrompt{group: g, rows: rows}
				st.mu.Unlock()
				h.Refresh()
			}()
		}},
		{Label: label(host, "rules.domain_click_hint"), Run: func(h Host) {
			g, _, ok := st.selectedRule()
			if !ok {
				h.Log(h.T("rules.no_results"))
				return
			}
			d := rulePrimaryDomain(g)
			if d == "" {
				h.Log(h.T("rules.form.no_domains"))
				return
			}
			h.Copy(d)
			h.Log(h.T("rules.domain_copied", map[string]any{"domain": d}))
		}},
		{Label: label(host, "common.view"), Run: func(h Host) {
			g, _, ok := st.selectedRule()
			if !ok {
				h.Log(h.T("rules.no_results"))
				return
			}
			d := rulePrimaryDomain(g)
			if d == "" {
				h.Log(h.T("rules.form.no_domains"))
				return
			}
			url := "https://" + strings.TrimPrefix(d, "*.")
			go h.OpenURL(url)
		}},
	}

	headerBar, headerButtons := NewActionBar(host, headerActions)
	actionBar, ruleButtons := NewActionBar(host, actionActions)
	allButtons := make([]*tview.Button, 0, len(headerButtons)+len(modeButtons)+len(sourceButtons)+1+len(ruleButtons))
	allButtons = append(allButtons, headerButtons...)
	allButtons = append(allButtons, modeButtons...)
	allButtons = append(allButtons, sourceButtons...)
	allButtons = append(allButtons, clearBtn)
	allButtons = append(allButtons, ruleButtons...)
	ruleButtonStart := len(headerButtons) + len(modeButtons) + len(sourceButtons) + 1

	ruleList := tview.NewList().
		ShowSecondaryText(false).
		SetHighlightFullLine(true).
		SetWrapAround(false)
	ruleList.SetBorder(true).SetTitle(" " + label(host, "rules.title") + " ").SetTitleAlign(tview.AlignLeft)

	view := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(headerBar, 1, 0, false).
		AddItem(modeBar, 1, 0, false).
		AddItem(sourceBar, 1, 0, false).
		AddItem(searchRow, 1, 0, false).
		AddItem(actionBar, 1, 0, false).
		AddItem(ruleList, 0, 1, true)

	var palMu sync.Mutex
	var pal Palette
	var visible []ruleListEntry
	var suppressChanged bool
	var lastSig, lastListTitle string
	var lastIdx int
	var lastEnabled [ruleActionCount]bool
	var lastEnabledInit, lastUpdating bool
	var lastBtnLabels []string
	var lastTabMode, lastTabSource string
	var lastTabStyled bool

	ruleChanged := func(index int, _, _ string, _ rune) {
		if suppressChanged || index < 0 || index >= len(visible) || !visible[index].isRule {
			return
		}
		st.mu.Lock()
		if st.selectedID != visible[index].group.ID {
			st.selectedID = visible[index].group.ID
		}
		st.mu.Unlock()
	}
	ruleList.SetChangedFunc(ruleChanged)
	ruleList.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if index < 0 || index >= len(visible) || !visible[index].isRule {
			return
		}
		g := visible[index].group
		openRuleForm(host, st, &g)
	})

	page := &Page{
		Key:      "rules",
		Title:    label(host, "rules.title"),
		TitleKey: "rules.title",
		View:     view,
		Focus:    append([]tview.Primitive{ruleList, searchField}, buttonsToPrimitives(allButtons)...),
	}
	page.Refresh = func(h Host) State {
		groups, layers := loadRuleGroups(h)
		st.mu.Lock()
		st.groups, st.layers = groups, layers
		needIPv6 := !st.ipv6Checking && (!st.ipv6Checked || time.Since(st.ipv6At) > 10*time.Minute)
		if needIPv6 {
			st.ipv6Checking = true
		}
		st.mu.Unlock()
		if needIPv6 {
			if a := h.App(); a != nil {
				go func() {
					ok := a.GetIPv6Available()
					st.mu.Lock()
					st.ipv6Available = ok
					st.ipv6Checked = true
					st.ipv6Checking = false
					st.ipv6At = time.Now()
					st.mu.Unlock()
					h.Refresh()
				}()
			} else {
				st.mu.Lock()
				st.ipv6Checking = false
				st.ipv6Checked = true
				st.mu.Unlock()
			}
		}
		fm, sf, q, selID, upd, groups, layers := st.snapshot()
		palMu.Lock()
		p := pal
		palMu.Unlock()

		filtered := filterRuleGroups(groups, layers, fm, sf, q)
		ordered := orderedRuleGroups(filtered)
		if idx := ruleIndexByID(ordered, selID); idx >= 0 {
			selID = ordered[idx].ID
		} else if len(ordered) > 0 {
			selID = ordered[0].ID
			st.mu.Lock()
			st.selectedID = selID
			st.mu.Unlock()
		} else {
			selID = ""
			st.mu.Lock()
			st.selectedID = ""
			st.mu.Unlock()
		}
		selGroup, hasSel := ruleByID(ordered, selID)
		selLayer := layers[selID]

		updateLabel := h.T("rules.update_rules")
		if upd {
			updateLabel = h.T("rules.update_running")
		}
		toggleLabel := h.T("rules.toggle_rule_aria")
		if hasSel {
			if selGroup.Enabled {
				toggleLabel = h.T("rules.rule_disable_aria")
			} else {
				toggleLabel = h.T("rules.rule_enable_aria")
			}
		}
		labels := make([]string, 0, len(allButtons))
		labels = append(labels,
			h.T("rules.explain_button"), updateLabel, h.T("rules.export_aria"), h.T("rules.add_rule"))
		for _, m := range ruleFilterModes {
			labels = append(labels, ruleModeFilterLabel(h, m))
		}
		for _, s := range ruleSourceFilters {
			labels = append(labels, ruleT(h, "rules.source_"+s))
		}
		labels = append(labels, h.T("common.clear"))
		labels = append(labels, toggleLabel, h.T("common.edit"), h.T("common.delete"), h.T("rules.revert_rule"),
			h.T("rules.domain_click_hint"), h.T("common.view"))
		enabled := [ruleActionCount]bool{
			hasSel, hasSel, hasSel, hasSel && selLayer == "override",
			hasSel && len(selGroup.Domains) > 0, hasSel && len(selGroup.Domains) > 0,
		}

		subName := ""
		for _, s := range h.App().GetSubscriptions() {
			if s.Active && !s.Builtin {
				subName = s.Name
				break
			}
		}
		listTitle := fmt.Sprintf(" %s (%d) ", h.T("rules.title"), len(ordered))
		if subName != "" {
			listTitle = fmt.Sprintf(" %s (%d) | %s ", h.T("rules.title"), len(ordered), Esc(subName))
		}

		rows := make([]ruleRow, 0, len(ordered))
		var sig strings.Builder
		if len(ordered) == 0 {
			fmt.Fprintf(&sig, "0:%s", Esc(h.T("rules.no_results")))
		}
		for _, g := range ordered {
			main := ruleListLine(h, g, layers[g.ID])
			rows = append(rows, ruleRow{group: g, main: main, isRule: true})
			fmt.Fprintf(&sig, "%d:%s|%d:%s|", len(g.ID), g.ID, len(main), main)
		}
		listSig := sig.String()

		return State{Labels: labels, Apply: func() {
			if listTitle != lastListTitle {
				lastListTitle = listTitle
				ruleList.SetTitle(listTitle)
			}
			if searchField.GetText() != q {
				suppressSearch = true
				searchField.SetText(q)
				suppressSearch = false
			}
			if fm != lastTabMode || sf != lastTabSource || !lastTabStyled {
				lastTabMode, lastTabSource, lastTabStyled = fm, sf, true
				for i, b := range modeButtons {
					setRuleTabStyle(b, p, ruleFilterModes[i] == fm)
				}
				for i, b := range sourceButtons {
					setRuleTabStyle(b, p, ruleSourceFilters[i] == sf)
				}
			}
			if listSig != lastSig {
				lastSig = listSig
				suppressChanged = true
				ruleList.SetChangedFunc(nil)
				ruleList.Clear()
				visible = nil
				for _, row := range rows {
					visible = append(visible, ruleListEntry{group: row.group, isRule: row.isRule})
					ruleList.AddItem(row.main, "", 0, nil)
				}
				if len(rows) == 0 {
					ruleList.AddItem(Esc(h.T("rules.no_results")), "", 0, nil)
				}
				suppressChanged = false
				ruleList.SetChangedFunc(ruleChanged)
				lastIdx = -1
			}
			idx := ruleEntryIndexByID(visible, selID)
			if idx < 0 {
				for i, entry := range visible {
					if entry.isRule {
						idx = i
						break
					}
				}
			}
			if idx < 0 {
				idx = 0
			}
			if idx != lastIdx {
				lastIdx = idx
				ruleList.SetCurrentItem(idx)
			}
			if !reflect.DeepEqual(lastBtnLabels, labels) {
				lastBtnLabels = append([]string(nil), labels...)
				for i, text := range labels {
					if i < len(allButtons) {
						SetButtonLabel(allButtons[i], text)
					}
				}
				for i, b := range headerButtons {
					headerBar.ResizeItem(b, ButtonWidth(labels[i]), 0)
				}
				searchRow.ResizeItem(clearBtn, ButtonWidth(labels[ruleButtonStart-1]), 0)
				for i, b := range ruleButtons {
					actionBar.ResizeItem(b, ButtonWidth(labels[ruleButtonStart+i]), 0)
				}
			}
			if !lastEnabledInit || lastEnabled != enabled || lastUpdating != upd {
				lastEnabledInit = true
				lastEnabled = enabled
				lastUpdating = upd
				for i, ok := range enabled {
					SetButtonTheme(ruleButtons[i], p, ok)
				}
				SetButtonTheme(headerButtons[1], p, !upd)
			}
			if explain := st.takePendingExplain(); explain != nil {
				showRuleExplainResult(h, *explain)
			}
			if revert := st.takePendingRevert(); revert != nil {
				showRuleRevertPrompt(h, *revert)
			}
			if form := st.takePendingForm(); form != nil {
				showRuleForm(h, form)
			}
		}}
	}
	page.Theme = func(p Palette) {
		palMu.Lock()
		pal = p
		palMu.Unlock()
		view.SetBackgroundColor(p.Panel)
		headerBar.SetBackgroundColor(p.Panel)
		modeBar.SetBackgroundColor(p.Panel)
		sourceBar.SetBackgroundColor(p.Panel)
		searchRow.SetBackgroundColor(p.Panel)
		actionBar.SetBackgroundColor(p.Panel)
		searchField.SetLabelColor(p.Accent).
			SetFieldBackgroundColor(p.Bar).
			SetFieldTextColor(p.Text).
			SetPlaceholderTextColor(p.Muted).
			SetBackgroundColor(p.Panel)
		ruleList.SetMainTextColor(p.Text).
			SetSelectedTextColor(p.AccentText).
			SetSelectedBackgroundColor(p.Accent).
			SetSecondaryTextColor(p.Muted).
			SetBorderColor(p.Border).
			SetTitleColor(p.Text).
			SetBackgroundColor(p.Panel)
		ThemeButtons(p, allButtons)
		lastTabStyled = false
		st.mu.Lock()
		fm, sf := st.filterMode, st.sourceFilter
		st.mu.Unlock()
		lastTabMode, lastTabSource, lastTabStyled = fm, sf, true
		for i, b := range modeButtons {
			setRuleTabStyle(b, p, ruleFilterModes[i] == fm)
		}
		for i, b := range sourceButtons {
			setRuleTabStyle(b, p, ruleSourceFilters[i] == sf)
		}
		if lastEnabledInit {
			for i, ok := range lastEnabled {
				SetButtonTheme(ruleButtons[i], p, ok)
			}
			SetButtonTheme(headerButtons[1], p, !lastUpdating)
		}
	}
	return page
}

func setRuleTabStyle(b *tview.Button, p Palette, selected bool) {
	if b == nil {
		return
	}
	normal, active := ButtonStyles(p)
	if selected {
		sel := tcell.StyleDefault.Background(p.Accent).Foreground(p.AccentText).Bold(true)
		b.SetStyle(sel).SetActivatedStyle(sel)
		return
	}
	b.SetStyle(normal).SetActivatedStyle(active)
}

func loadRuleGroups(h Host) ([]proxy.SiteGroup, map[string]string) {
	a := h.App()
	return a.GetSiteGroups(), a.GetRulesLayerInfo().SiteGroupLayers
}

func filterRuleGroups(groups []proxy.SiteGroup, layers map[string]string, mode, source, search string) []proxy.SiteGroup {
	q := strings.ToLower(search)
	filtered := make([]proxy.SiteGroup, 0, len(groups))
	for _, g := range groups {
		haystack := strings.ToLower(g.Name + g.Website + strings.Join(g.Domains, ""))
		if !strings.Contains(haystack, q) {
			continue
		}
		if mode != "ALL" && effectiveRuleMode(g.Mode) != mode {
			continue
		}
		layer := layers[g.ID]
		switch source {
		case "all":
		case "default":
			if layer == "override" || layer == "user" {
				continue
			}
		default:
			if layer != source {
				continue
			}
		}
		filtered = append(filtered, g)
	}
	return filtered
}

func ruleByID(groups []proxy.SiteGroup, id string) (proxy.SiteGroup, bool) {
	for _, g := range groups {
		if g.ID == id {
			return g, true
		}
	}
	return proxy.SiteGroup{}, false
}

type ruleRow struct {
	group     proxy.SiteGroup
	main      string
	secondary string
	isRule    bool
}

type ruleListEntry struct {
	group  proxy.SiteGroup
	isRule bool
}

// orderedRuleGroups preserves the source order so the default ALL view shows
// a mix of modes immediately instead of one alphabetical block of fragment
// rules; website labels are still shown on every row.
func orderedRuleGroups(filtered []proxy.SiteGroup) []proxy.SiteGroup {
	return append([]proxy.SiteGroup(nil), filtered...)
}

func ruleEntryIndexByID(entries []ruleListEntry, id string) int {
	if id == "" {
		return -1
	}
	for i, e := range entries {
		if e.isRule && e.group.ID == id {
			return i
		}
	}
	return -1
}

func rulePrimaryDomain(g proxy.SiteGroup) string {
	for _, d := range g.Domains {
		if s := strings.TrimSpace(d); s != "" {
			return s
		}
	}
	return ""
}

// ruleListLine renders one compact selectable rule row without color tags so
// the selected-row highlight keeps readable contrast in both themes.
func ruleListLine(h Host, g proxy.SiteGroup, layer string) string {
	name := strings.TrimSpace(g.Name)
	if name == "" {
		name = h.T("common.unknown")
	}
	parts := []string{name}
	if website := strings.TrimSpace(g.Website); website != "" {
		parts = append(parts, website)
	}
	parts = append(parts, ruleModeDisplay(h, effectiveRuleMode(g.Mode)))
	if len(g.Domains) > 0 {
		d := strings.TrimSpace(g.Domains[0])
		if d != "" {
			if len(g.Domains) > 1 {
				d += fmt.Sprintf(" +%d", len(g.Domains)-1)
			}
			parts = append(parts, d)
		}
	}
	if proc := strings.TrimSpace(g.Process); proc != "" {
		parts = append(parts, proc)
	}
	switch layer {
	case "override":
		parts = append(parts, h.T("rules.override_badge"))
	case "user":
		parts = append(parts, h.T("rules.custom_badge"))
	}
	if !g.Enabled {
		parts = append(parts, h.T("common.disabled"))
	}
	return Esc(strings.Join(parts, " | "))
}

func ruleIndexByID(groups []proxy.SiteGroup, id string) int {
	if id == "" {
		return -1
	}
	for i, g := range groups {
		if g.ID == id {
			return i
		}
	}
	return -1
}

func ruleModeDisplay(h Host, mode string) string {
	switch mode {
	case "TRANSPARENT":
		return h.T("rules.display.transparent")
	case "DIRECT":
		return h.T("rules.display.direct")
	case "TLS-RF":
		return h.T("rules.display.fragment")
	case "MIGRATION":
		return h.T("rules.display.migration")
	default:
		return mode
	}
}

func openRuleExplainForm(h Host, st *rulePageState) {
	showRuleExplainForm(h, st, "", "")
}

func showRuleExplainForm(h Host, st *rulePageState, hostInput, processInput string) {
	st.mu.Lock()
	running := st.explainRunning
	st.mu.Unlock()
	if running {
		h.Log(h.T("rules.explain_running"))
		return
	}
	title := h.T("rules.explain_title") + " - " + h.T("rules.explain_subtitle")
	h.ShowForm(title, []Field{
		{Key: "host", Label: h.T("rules.explain_host_label"), Initial: hostInput, Placeholder: "example.com"},
		{Key: "process", Label: h.T("rules.explain_process_label"), Initial: processInput, Placeholder: "chrome.exe"},
	}, func(values map[string]string) {
		hostName := strings.TrimSpace(values["host"])
		if hostName == "" {
			h.Log(h.T("rules.notifications.save_error_hint"))
			showRuleExplainForm(h, st, values["host"], values["process"])
			return
		}
		process := strings.TrimSpace(values["process"])
		st.mu.Lock()
		if st.explainRunning {
			st.mu.Unlock()
			h.Log(h.T("rules.explain_running"))
			return
		}
		st.explainRunning = true
		st.mu.Unlock()
		go func() {
			res := h.App().ExplainMatch(hostName, process)
			st.mu.Lock()
			st.pendingExplain = &res
			st.explainRunning = false
			st.mu.Unlock()
			h.Refresh()
		}()
	})
}

func showRuleExplainResult(h Host, res proxy.MatchExplanation) {
	opts := []Option{
		{Group: h.T("rules.explain_subtitle")},
		{Group: h.T("rules.explain_simulated_badge")},
		{Label: h.T("rules.explain_host") + ": " + res.Host, Disabled: true},
		{Label: h.T("rules.explain_mode") + ": " + strings.ToUpper(ruleDash(res.Mode)), Disabled: true},
		{Label: h.T("rules.explain_source") + ": " + ruleDash(res.Source), Disabled: true},
		{Label: h.T("rules.explain_rule") + ": " + ruleDash(res.RuleDomain), Disabled: true},
		{Label: h.T("rules.explain_upstream") + ": " + ruleDash(res.Upstream), Disabled: true},
	}
	if res.DNSMode != "" {
		opts = append(opts, Option{Label: h.T("rules.explain_dns") + ": " + res.DNSMode, Disabled: true})
	}
	if res.SniFake != "" {
		opts = append(opts, Option{Label: h.T("rules.explain_sni_fake") + ": " + res.SniFake, Disabled: true})
	}
	echText := h.T("common.disabled")
	if res.ECHEnabled {
		echText = h.T("common.enabled")
	}
	opts = append(opts, Option{Label: h.T("rules.form.ech_enable") + ": " + echText, Disabled: true})
	if res.Downgraded {
		opts = append(opts, Option{Label: h.T("rules.explain_downgraded"), Disabled: true})
	}
	if len(res.Candidates) > 1 {
		opts = append(opts, Option{Group: h.T("rules.explain_candidates")})
		for _, c := range res.Candidates {
			opts = append(opts, Option{
				Label:    fmt.Sprintf("%d  %s  %s", c.Score, c.Domain, strings.ToUpper(c.Mode)),
				Disabled: true,
			})
		}
	}
	for _, note := range res.Notes {
		if s := strings.TrimSpace(note); s != "" {
			opts = append(opts, Option{Label: s, Disabled: true})
		}
	}
	opts = append(opts, Option{Label: h.T("common.close")})
	h.ShowPicker(h.T("rules.explain_title"), opts)
}

func showRuleRevertPrompt(h Host, prompt ruleRevertPrompt) {
	opts := []Option{
		{Group: h.T("rules.revert_hint")},
		{Label: h.T("rules.revert_prefix") + prompt.group.Name + h.T("rules.revert_warning"), Disabled: true},
	}
	if len(prompt.rows) > 0 {
		opts = append(opts, Option{Group: h.T("rules.revert_diff.field") + " | " + h.T("rules.revert_diff.current") + " | " + h.T("rules.revert_diff.upstream")})
		for _, r := range prompt.rows {
			opts = append(opts, Option{Label: r.field + " | " + r.current + " | " + r.upstream, Disabled: true})
		}
	}
	opts = append(opts,
		Option{
			Label: h.T("common.confirm"),
			OnSelect: func() {
				go func() {
					if err := h.App().RevertSiteGroupToUpstream(prompt.group.ID); err != nil {
						h.Log(h.T("rules.notifications.revert_error") + ": " + err.Error())
					} else {
						h.Log(h.T("rules.notifications.reverted"))
					}
					h.Refresh()
				}()
			},
		},
		Option{Label: h.T("common.cancel")},
	)
	h.ShowPicker(h.T("rules.revert_rule"), opts)
}

func openRuleExportForm(h Host, st *rulePageState) {
	h.ShowForm(h.T("rules.export_aria"), []Field{{
		Key:         "path",
		Label:       h.T("rules.export_aria"),
		Initial:     "snishaper-config-" + time.Now().Format("20060102") + ".json",
		Placeholder: h.T("rules.export_aria"),
	}}, func(values map[string]string) {
		path := strings.TrimSpace(values["path"])
		if path == "" {
			path = "snishaper-config-" + time.Now().Format("20060102") + ".json"
		}
		go func() {
			fm, sf, q, _, _, groups, layers := st.snapshot()
			filtered := orderedRuleGroups(filterRuleGroups(groups, layers, fm, sf, q))
			mitm := make([]map[string]any, 0)
			trans := make([]map[string]any, 0)
			for _, g := range filtered {
				rule := map[string]any{
					"name":             g.Name,
					"website":          g.Website,
					"mode":             g.Mode,
					"enabled":          g.Enabled,
					"domains":          nonNilStrings(g.Domains),
					"upstream":         g.Upstream,
					"upstreams":        nonNilStrings(g.Upstreams),
					"dns_mode":         g.DNSMode,
					"sni_fake":         g.SniFake,
					"connect_policy":   g.ConnectPolicy,
					"sni_policy":       g.SniPolicy,
					"ech_enabled":      g.ECHEnabled,
					"ech_profile_id":   g.ECHProfileID,
					"ech_domain":       g.ECHDomain,
					"use_cf_pool":      g.UseCFPool,
					"ip_pool":          g.IPPool,
					"cert_verify":      g.CertVerify,
					"nat64_enabled":    g.NAT64Enabled,
					"nat64_profile_id": g.NAT64ProfileID,
				}
				if strings.ToLower(strings.TrimSpace(g.Mode)) == "mitm" {
					mitm = append(mitm, rule)
				} else {
					trans = append(trans, rule)
				}
			}
			cfg := map[string]any{"exported": time.Now().Format("2006-01-02 15:04:05")}
			if len(mitm) > 0 {
				cfg["mitm"] = map[string]any{"version": "1.0", "type": "mitm", "rules": mitm}
			}
			if len(trans) > 0 {
				cfg["transparent"] = map[string]any{"version": "1.0", "type": "transparent", "rules": trans}
			}
			data, err := json.MarshalIndent(cfg, "", "  ")
			if err == nil {
				err = os.WriteFile(path, data, 0644)
			}
			if err != nil {
				h.Log(h.T("rules.export_failed") + ": " + err.Error())
			} else {
				h.Log(h.T("rules.export_success") + ": " + path)
			}
			h.Refresh()
		}()
	})
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

type ruleFragState struct {
	numRecords, numSegments, intervalMs  int
	randomMinSecs, randomMaxSecs         int
	modMinorVer, oob, randomize, tcpOnly bool
}

type ruleCertState struct {
	mode                  string
	names, suffixes, spki []string
	allowUnknown          bool
}

type ruleFormState struct {
	sg     proxy.SiteGroup
	isEdit bool
	page   *rulePageState
	frag   ruleFragState
	quic   map[string]bool
	cert   ruleCertState
}

func ruleFragFromBackend(raw *proxy.FragmentConfig) ruleFragState {
	f := ruleFragState{numRecords: 4, numSegments: 1, intervalMs: 50, modMinorVer: true, randomMinSecs: 30, randomMaxSecs: 300}
	if raw == nil {
		return f
	}
	if raw.NumRecords > 0 {
		f.numRecords = raw.NumRecords
	}
	if raw.NumSegments > 0 {
		f.numSegments = raw.NumSegments
	}
	if raw.IntervalMs != nil && *raw.IntervalMs >= 0 {
		f.intervalMs = *raw.IntervalMs
	}
	if raw.ModMinorVer != nil {
		f.modMinorVer = *raw.ModMinorVer
	}
	if raw.OOB != nil {
		f.oob = *raw.OOB
	}
	if raw.Randomize != nil {
		f.randomize = *raw.Randomize
	}
	if raw.RandomMinSecs > 0 {
		f.randomMinSecs = raw.RandomMinSecs
	}
	if raw.RandomMaxSecs > 0 {
		f.randomMaxSecs = raw.RandomMaxSecs
	}
	f.tcpOnly = f.numRecords == 1
	return f
}

func ruleQuicFromBackend(raw *proxy.QUICRewriteConfig) map[string]bool {
	flags := map[string]bool{}
	for _, f := range ruleQUICFieldIDs {
		flags[f] = false
	}
	if raw == nil {
		return flags
	}
	flags["reserved_bits"] = raw.ReservedBits != nil && *raw.ReservedBits
	flags["prepend_ack"] = raw.PrependACK != nil && *raw.PrependACK
	flags["decoy_crypto"] = raw.DecoyCrypto != nil && *raw.DecoyCrypto
	flags["fragment_crypto"] = raw.FragmentCrypto != nil && *raw.FragmentCrypto
	flags["double_hello"] = raw.DoubleHello != nil && *raw.DoubleHello
	flags["punycode_sni"] = raw.PunycodeSNI != nil && *raw.PunycodeSNI
	return flags
}

func ruleCertFromBackend(raw proxy.CertVerifyConfig) ruleCertState {
	mode := strings.TrimSpace(raw.Mode)
	if mode == "" {
		switch {
		case len(raw.Names) > 0:
			mode = "allow_names"
		case len(raw.Suffixes) > 0:
			mode = "allow_suffixes"
		case len(raw.SPKISHA256) > 0:
			mode = "allow_spki"
		}
	}
	return ruleCertState{
		mode:         mode,
		names:        raw.Names,
		suffixes:     raw.Suffixes,
		spki:         raw.SPKISHA256,
		allowUnknown: raw.AllowUnknownAuthority,
	}
}

func ruleBoolPtr(v bool) *bool { return &v }
func ruleIntPtr(v int) *int    { return &v }

func openRuleForm(h Host, page *rulePageState, initial *proxy.SiteGroup) {
	sg := proxy.SiteGroup{Mode: "mitm", Enabled: true}
	if initial != nil {
		sg = *initial
	}
	upstreamList := append([]string{}, sg.Upstreams...)
	if legacy := strings.TrimSpace(sg.Upstream); legacy != "" && !strings.EqualFold(legacy, "DIRECT") {
		found := false
		for _, u := range upstreamList {
			if strings.TrimSpace(u) == legacy {
				found = true
				break
			}
		}
		if !found {
			upstreamList = append([]string{legacy}, upstreamList...)
		}
	}
	sg.Upstreams = upstreamList
	sg.Upstream = ""
	modeID := strings.ToLower(strings.TrimSpace(sg.Mode))
	if modeID == "" {
		modeID = "mitm"
	}
	sg.Mode = modeID
	sniAllowed := false
	for _, id := range ruleSNIPolicyIDs {
		if id == sg.SniPolicy {
			sniAllowed = true
			break
		}
	}
	if !sniAllowed || ((modeID == "direct" || modeID == "transparent") && sg.SniPolicy != "" && sg.SniPolicy != "spoof") {
		sg.SniPolicy = ""
	}
	st := &ruleFormState{
		sg:     sg,
		isEdit: initial != nil && initial.ID != "",
		page:   page,
		frag:   ruleFragFromBackend(sg.Frag),
		quic:   ruleQuicFromBackend(sg.QUIC),
		cert:   ruleCertFromBackend(sg.CertVerify),
	}
	showRuleForm(h, st)
}

func showRuleForm(h Host, st *ruleFormState) {
	title := h.T("rules.create_rule")
	if st.isEdit {
		title = h.T("rules.edit_rule")
	}
	mode := strings.ToLower(strings.TrimSpace(st.sg.Mode))
	fields := []Field{
		{Key: "name", Label: h.T("rules.form.name"), Initial: st.sg.Name, Placeholder: h.T("rules.form.name_placeholder")},
		{Key: "website", Label: h.T("rules.form.website"), Initial: st.sg.Website, Placeholder: h.T("rules.form.website_placeholder")},
		{Key: "domains", Label: h.T("rules.form.domains"), Initial: strings.Join(st.sg.Domains, "\n"), Placeholder: h.T("rules.form.domain_placeholder"), Multiline: true},
		{Key: "process", Label: h.T("rules.form.process"), Initial: st.sg.Process, Placeholder: h.T("rules.form.process_placeholder")},
		{Key: "upstreams", Label: h.T("rules.form.upstreams"), Initial: strings.Join(st.sg.Upstreams, "\n"), Placeholder: h.T("rules.form.upstreams_placeholder"), Multiline: true},
	}
	showSni := mode == "mitm" || mode == "quic" || mode == "migration" || mode == "direct" || mode == "transparent"
	if showSni {
		fields = append(fields, Field{Key: "sni_fake", Label: h.T("dns.sni_fake"), Initial: st.sg.SniFake, Placeholder: h.T("rules.form.placeholder_mapped")})
	}
	if mode == "tls-rf" {
		fields = append(fields,
			Field{Key: "frag_records", Label: h.T("rules.fragment.records"), Initial: strconv.Itoa(st.frag.numRecords), Placeholder: h.T("rules.fragment.records")},
			Field{Key: "frag_segments", Label: h.T("rules.fragment.segments"), Initial: strconv.Itoa(st.frag.numSegments), Placeholder: h.T("rules.fragment.segments")},
			Field{Key: "frag_interval", Label: h.T("rules.fragment.interval"), Initial: strconv.Itoa(st.frag.intervalMs), Placeholder: h.T("rules.fragment.interval")},
			Field{Key: "frag_random_min", Label: h.T("rules.fragment.random_min"), Initial: strconv.Itoa(st.frag.randomMinSecs), Placeholder: h.T("rules.fragment.random_min")},
			Field{Key: "frag_random_max", Label: h.T("rules.fragment.random_max"), Initial: strconv.Itoa(st.frag.randomMaxSecs), Placeholder: h.T("rules.fragment.random_max")},
		)
	}
	if mode == "mitm" || mode == "quic" || mode == "migration" {
		switch st.cert.mode {
		case "allow_names":
			fields = append(fields, Field{Key: "cert_names", Label: h.T("dns.allow_names"), Initial: strings.Join(st.cert.names, "\n"), Placeholder: h.T("rules.form.placeholder_domains"), Multiline: true})
		case "allow_suffixes":
			fields = append(fields, Field{Key: "cert_suffixes", Label: h.T("dns.allow_suffixes"), Initial: strings.Join(st.cert.suffixes, "\n"), Placeholder: h.T("rules.form.placeholder_suffixes"), Multiline: true})
		case "allow_spki":
			fields = append(fields, Field{Key: "cert_spki", Label: h.T("rules.form.allow_spki_list"), Initial: strings.Join(st.cert.spki, "\n"), Placeholder: h.T("rules.form.placeholder_spki"), Multiline: true})
		}
	}
	h.ShowForm(title, fields, func(values map[string]string) {
		st.sg.Name = values["name"]
		st.sg.Website = values["website"]
		st.sg.Domains = splitRuleList(values["domains"])
		st.sg.Process = values["process"]
		st.sg.Upstreams = splitRuleList(values["upstreams"])
		if v, ok := values["sni_fake"]; ok {
			st.sg.SniFake = strings.TrimSpace(v)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(values["frag_records"])); err == nil && v > 0 {
			st.frag.numRecords = min(v, 8)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(values["frag_segments"])); err == nil && v > 0 {
			st.frag.numSegments = min(v, 16)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(values["frag_interval"])); err == nil && v >= 0 {
			st.frag.intervalMs = min(v, 500)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(values["frag_random_min"])); err == nil && v > 0 {
			st.frag.randomMinSecs = min(v, 86400)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(values["frag_random_max"])); err == nil && v > 0 {
			st.frag.randomMaxSecs = min(v, 86400)
		}
		if v, ok := values["cert_names"]; ok {
			st.cert.names = splitRuleList(v)
		}
		if v, ok := values["cert_suffixes"]; ok {
			st.cert.suffixes = splitRuleList(v)
		}
		if v, ok := values["cert_spki"]; ok {
			st.cert.spki = splitRuleList(v)
		}
		if strings.TrimSpace(st.sg.Name) == "" {
			h.Log(h.T("rules.notifications.save_error") + ": " + h.T("rules.notifications.save_error_hint"))
			showRuleForm(h, st)
			return
		}
		showRuleAdvancedMenu(h, st)
	})
}

func ruleModeLabelForForm(h Host, id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		id = "mitm"
	}
	if id == "mitm" || id == "quic" {
		return strings.ToUpper(id)
	}
	return ruleModeDisplay(h, effectiveRuleMode(id))
}

func showRuleModePicker(h Host, st *ruleFormState) {
	cur := strings.ToLower(strings.TrimSpace(st.sg.Mode))
	opts := make([]Option, 0, len(ruleModeIDs)+2)
	opts = append(opts, Option{Group: h.T("rules.form.mode")})
	for _, id := range ruleModeIDs {
		label := strings.ToUpper(id)
		if id != "mitm" && id != "quic" {
			label = ruleModeDisplay(h, effectiveRuleMode(id))
		}
		opts = append(opts, Option{
			Label:    label,
			Hint:     ruleT(h, "rules.modes."+id),
			Selected: cur == id,
			OnSelect: func() {
				st.sg.Mode = id
				if (id == "direct" || id == "transparent") && st.sg.SniPolicy != "" && st.sg.SniPolicy != "spoof" {
					st.sg.SniPolicy = ""
				}
				showRuleAdvancedMenu(h, st)
			},
		})
	}
	opts = append(opts, Option{Label: h.T("common.cancel")})
	h.ShowPicker(h.T("rules.form.mode"), opts)
}

func showRuleBoolPicker(h Host, titleKey, hintKey string, current bool, apply func(bool), after func()) {
	title := ruleT(h, titleKey)
	if title == "" {
		return
	}
	hint := ""
	if hintKey != "" {
		hint = ruleT(h, hintKey)
	}
	showRuleBoolPickerHint(h, title, hint, current, apply, after)
}

func showRuleBoolPickerHint(h Host, title, hint string, current bool, apply func(bool), after func()) {
	h.ShowPicker(title, []Option{
		{Group: title},
		{Label: h.T("common.enabled"), Hint: hint, Selected: current, OnSelect: func() {
			apply(true)
			after()
		}},
		{Label: h.T("common.disabled"), Hint: hint, Selected: !current, OnSelect: func() {
			apply(false)
			after()
		}},
		{Label: h.T("common.cancel")},
	})
}

func ruleIPv6Available(h Host, page *rulePageState) bool {
	if page != nil {
		page.mu.Lock()
		ok, checked := page.ipv6Available, page.ipv6Checked
		page.mu.Unlock()
		if checked {
			return ok
		}
	}
	if h == nil || h.App() == nil {
		return true
	}
	return h.App().GetIPv6Available()
}

func showRuleSniFakeForm(h Host, st *ruleFormState, back func()) {
	title := h.T("dns.sni_fake") + " - " + h.T("rules.form.sni_fake_hint")
	h.ShowForm(title, []Field{{
		Key: "sni_fake", Label: h.T("dns.sni_fake"), Initial: st.sg.SniFake,
		Placeholder: h.T("rules.form.placeholder_mapped"),
	}}, func(values map[string]string) {
		st.sg.SniFake = strings.TrimSpace(values["sni_fake"])
		back()
	})
}

func ruleSNIPolicyIDsForMode(mode string) []string {
	if mode == "direct" || mode == "transparent" {
		return []string{"", "spoof"}
	}
	ids := []string{"", "none", "original", "fake", "upstream"}
	if mode == "mitm" {
		ids = append(ids, "spoof")
	}
	return ids
}

func ruleSNIPolicyLabel(h Host, id string) string {
	if id == "" {
		id = "default"
	}
	return ruleT(h, "rules.form.sni_policy_"+id)
}

func showRuleAdvancedMenu(h Host, st *ruleFormState) {
	mode := strings.ToLower(strings.TrimSpace(st.sg.Mode))
	showSni := mode == "mitm" || mode == "quic" || mode == "migration" || mode == "direct" || mode == "transparent"
	showEch := mode == "mitm" || mode == "quic"
	showCert := mode == "mitm" || mode == "quic" || mode == "migration"
	showNat64 := mode == "mitm" || mode == "quic" || mode == "tls-rf" || mode == "transparent" || mode == "migration"
	showCf := mode == "mitm" || mode == "transparent" || mode == "tls-rf" || mode == "quic"
	showFrag := mode == "tls-rf"
	back := func() { showRuleAdvancedMenu(h, st) }

	formTitle := h.T("rules.create_rule")
	if st.isEdit {
		formTitle = h.T("rules.edit_rule")
	}
	opts := []Option{
		{Group: formTitle},
		{Label: h.T("rules.form.name") + " / " + h.T("rules.form.website"), OnSelect: func() {
			showRuleForm(h, st)
		}},
		{Label: h.T("rules.form.mode"), Hint: ruleModeLabelForForm(h, st.sg.Mode), OnSelect: func() {
			showRuleModePicker(h, st)
		}},
		{Group: h.T("rules.form.dns_policy")},
		{Label: h.T("rules.form.dns_policy"), Hint: ruleDNSLabel(h, st.sg.DNSMode), OnSelect: func() {
			showRuleDNSPicker(h, st)
		}},
		{Label: h.T("rules.form.enable_rule"), Hint: ruleBoolLabel(h, st.sg.Enabled), OnSelect: func() {
			showRuleBoolPicker(h, "rules.form.enable_rule", "rules.form.enable_hint", st.sg.Enabled, func(on bool) {
				st.sg.Enabled = on
			}, back)
		}},
	}
	if showSni {
		sniFakeHint := strings.TrimSpace(st.sg.SniFake)
		if sniFakeHint == "" {
			sniFakeHint = h.T("rules.form.sni_fake_hint")
		} else {
			sniFakeHint += " | " + h.T("rules.form.sni_fake_hint")
		}
		opts = append(opts,
			Option{Group: h.T("rules.form.sni_policy")},
			Option{Label: h.T("rules.form.sni_policy"), Hint: ruleSNIPolicyLabel(h, st.sg.SniPolicy), OnSelect: func() {
				showRuleSNIPicker(h, st)
			}},
			Option{Label: h.T("dns.sni_fake"), Hint: sniFakeHint, OnSelect: func() {
				showRuleSniFakeForm(h, st, back)
			}},
		)
	}
	if showEch {
		opts = append(opts,
			Option{Group: h.T("proxies.ech_management")},
			Option{Label: h.T("rules.form.ech_enable"), Hint: ruleBoolLabel(h, st.sg.ECHEnabled), OnSelect: func() {
				showRuleBoolPicker(h, "rules.form.ech_enable", "rules.form.ech_hint", st.sg.ECHEnabled, func(on bool) {
					st.sg.ECHEnabled = on
				}, back)
			}},
			Option{Label: h.T("rules.form.ech_auto"), Hint: st.sg.ECHProfileID, OnSelect: func() {
				showRuleECHProfilePicker(h, st)
			}},
		)
	}
	if showNat64 {
		ipv6OK := ruleIPv6Available(h, st.page)
		nat64Hint := ruleBoolLabel(h, st.sg.NAT64Enabled)
		if !ipv6OK {
			nat64Hint += " | " + h.T("network.ipv6_nat64_will_fail")
		}
		opts = append(opts,
			Option{Group: h.T("rules.form.nat64_enable")},
			Option{Label: h.T("rules.form.nat64_enable"), Hint: nat64Hint, OnSelect: func() {
				hint := h.T("rules.form.nat64_hint")
				if !ipv6OK {
					hint = h.T("network.ipv6_nat64_will_fail")
				}
				showRuleBoolPickerHint(h, h.T("rules.form.nat64_enable"), hint, st.sg.NAT64Enabled, func(on bool) {
					st.sg.NAT64Enabled = on
				}, back)
			}},
		)
		if st.sg.NAT64Enabled {
			opts = append(opts, Option{Label: h.T("rules.form.nat64_profile"), Hint: st.sg.NAT64ProfileID, OnSelect: func() {
				showRuleNAT64ProfilePicker(h, st)
			}})
		}
	}
	if showCf {
		opts = append(opts,
			Option{Group: h.T("rules.form.cf_pool")},
			Option{Label: h.T("rules.form.cf_pool"), Hint: ruleBoolLabel(h, st.sg.UseCFPool), OnSelect: func() {
				showRuleBoolPicker(h, "rules.form.cf_pool", "rules.form.cf_pool_hint", st.sg.UseCFPool, func(on bool) {
					st.sg.UseCFPool = on
				}, back)
			}},
			Option{Label: h.T("rules.form.ip_pool_select"), Hint: st.sg.IPPool, OnSelect: func() {
				showRuleIPPoolPicker(h, st)
			}},
		)
	}
	if showFrag {
		opts = append(opts,
			Option{Group: h.T("rules.fragment.title")},
			Option{Label: h.T("rules.fragment.tcp_only"), Hint: ruleBoolLabel(h, st.frag.tcpOnly), OnSelect: func() {
				showRuleBoolPicker(h, "rules.fragment.tcp_only", "", st.frag.tcpOnly, func(on bool) {
					st.frag.tcpOnly = on
					if on {
						st.frag.numRecords, st.frag.numSegments = 1, 4
					} else {
						st.frag.numRecords, st.frag.numSegments = 4, 1
					}
				}, back)
			}},
			Option{Label: h.T("rules.fragment.records") + " / " + h.T("rules.fragment.segments") + " / " + h.T("rules.fragment.interval"), OnSelect: func() {
				showRuleFragNumbersForm(h, st)
			}},
			Option{Label: h.T("rules.fragment.randomize"), Hint: ruleBoolLabel(h, st.frag.randomize), OnSelect: func() {
				showRuleBoolPicker(h, "rules.fragment.randomize", "rules.fragment.randomize_hint", st.frag.randomize, func(on bool) {
					st.frag.randomize = on
				}, func() {
					if st.frag.randomize {
						showRuleFragRandomForm(h, st)
					} else {
						back()
					}
				})
			}},
			Option{Label: h.T("rules.fragment.minorver"), Hint: ruleBoolLabel(h, st.frag.modMinorVer), OnSelect: func() {
				showRuleBoolPicker(h, "rules.fragment.minorver", "", st.frag.modMinorVer, func(on bool) {
					st.frag.modMinorVer = on
				}, back)
			}},
			Option{Label: h.T("rules.fragment.oob"), Hint: ruleBoolLabel(h, st.frag.oob), OnSelect: func() {
				showRuleBoolPicker(h, "rules.fragment.oob", "", st.frag.oob, func(on bool) {
					st.frag.oob = on
				}, back)
			}},
			Option{Label: h.T("rules.fragment.reset"), OnSelect: func() {
				st.frag = ruleFragFromBackend(nil)
				back()
			}},
		)
	}
	opts = append(opts,
		Option{Group: h.T("rules.quic_rewrite.title")},
		Option{Label: h.T("rules.quic_rewrite.enable"), Hint: ruleBoolLabel(h, ruleQuicAny(st.quic)), OnSelect: func() {
			showRuleBoolPicker(h, "rules.quic_rewrite.enable", "rules.quic_rewrite.hint", ruleQuicAny(st.quic), func(v bool) {
				for _, f := range ruleQUICFieldIDs {
					st.quic[f] = v && f == "reserved_bits"
				}
			}, back)
		}},
	)
	for _, f := range ruleQUICFieldIDs {
		opts = append(opts, Option{
			Label: ruleT(h, "rules.quic_rewrite."+f),
			Hint:  ruleBoolLabel(h, st.quic[f]),
			OnSelect: func() {
				showRuleBoolPicker(h, "rules.quic_rewrite."+f, "rules.quic_rewrite.hint", st.quic[f], func(on bool) {
					st.quic[f] = on
				}, back)
			},
		})
	}
	if showCert {
		opts = append(opts,
			Option{Group: h.T("dns.cert_policy")},
			Option{Label: h.T("dns.verify_mode"), Hint: ruleCertVerifyLabel(h, st.cert.mode), OnSelect: func() {
				showRuleCertVerifyPicker(h, st)
			}},
			Option{Label: h.T("dns.allow_unknown"), Hint: ruleBoolLabel(h, st.cert.allowUnknown), OnSelect: func() {
				showRuleBoolPicker(h, "dns.allow_unknown", "rules.form.cert_verify_warn", st.cert.allowUnknown, func(on bool) {
					st.cert.allowUnknown = on
				}, back)
			}},
		)
		var listKey string
		switch st.cert.mode {
		case "allow_names":
			listKey = "dns.allow_names"
		case "allow_suffixes":
			listKey = "dns.allow_suffixes"
		case "allow_spki":
			listKey = "rules.form.allow_spki_list"
		}
		if listKey != "" {
			opts = append(opts, Option{Label: h.T(listKey), OnSelect: func() {
				showRuleCertListsForm(h, st)
			}})
		}
	}
	opts = append(opts,
		Option{Label: h.T("common.save"), OnSelect: func() {
			go saveRuleForm(h, st)
		}},
		Option{Label: h.T("common.cancel")},
	)
	h.ShowPicker(formTitle, opts)
}

func ruleBoolLabel(h Host, on bool) string {
	if on {
		return h.T("common.enabled")
	}
	return h.T("common.disabled")
}

func ruleDNSLabel(h Host, id string) string {
	if id == "" {
		id = "default"
	}
	return ruleT(h, "rules.dns_options."+id)
}

func ruleCertVerifyLabel(h Host, id string) string {
	labelKey, _ := ruleCertVerifyKeys(id)
	return ruleT(h, labelKey)
}

func ruleQuicAny(flags map[string]bool) bool {
	for _, f := range ruleQUICFieldIDs {
		if flags[f] {
			return true
		}
	}
	return false
}

func showRuleDNSPicker(h Host, st *ruleFormState) {
	back := func() { showRuleAdvancedMenu(h, st) }
	ipv6OK := ruleIPv6Available(h, st.page)
	opts := []Option{{Group: h.T("rules.form.dns_policy")}}
	for _, id := range ruleDNSOptionIDs {
		label := ruleDNSLabel(h, id)
		hint := ""
		if id == "system" {
			hint = h.T("rules.dns_options.system_desc")
		} else if id == "prefer_ipv6" || id == "ipv6_only" {
			if !ipv6OK {
				hint = h.T("network.ipv6_only_will_fail")
			} else {
				hint = label
			}
		} else if id != "" {
			hint = label
		}
		opts = append(opts, Option{
			Label:    label,
			Hint:     hint,
			Selected: st.sg.DNSMode == id,
			OnSelect: func() {
				st.sg.DNSMode = id
				back()
			},
		})
	}
	opts = append(opts, Option{Label: h.T("common.cancel")})
	h.ShowPicker(h.T("rules.form.dns_policy"), opts)
}

func showRuleSNIPicker(h Host, st *ruleFormState) {
	back := func() { showRuleAdvancedMenu(h, st) }
	opts := []Option{{Group: h.T("rules.form.sni_policy")}}
	for _, id := range ruleSNIPolicyIDsForMode(st.sg.Mode) {
		key := "rules.form.sni_policy_default"
		descKey := "rules.form.sni_policy_default_desc"
		if id != "" {
			key = "rules.form.sni_policy_" + id
			descKey = key + "_desc"
		}
		opts = append(opts, Option{
			Label:    ruleT(h, key),
			Hint:     ruleT(h, descKey),
			Selected: st.sg.SniPolicy == id,
			OnSelect: func() {
				st.sg.SniPolicy = id
				back()
			},
		})
	}
	opts = append(opts, Option{Label: h.T("common.cancel")})
	h.ShowPicker(h.T("rules.form.sni_policy"), opts)
}

func showRuleECHProfilePicker(h Host, st *ruleFormState) {
	back := func() { showRuleAdvancedMenu(h, st) }
	opts := []Option{
		{Group: h.T("proxies.ech_management")},
		{Label: h.T("rules.form.ech_auto"), Hint: h.T("rules.form.ech_auto_hint"), Selected: st.sg.ECHProfileID == "", OnSelect: func() {
			st.sg.ECHProfileID = ""
			back()
		}},
	}
	for _, p := range h.App().GetECHProfiles() {
		hint := p.DiscoveryDomain
		if hint == "" {
			hint = h.T("rules.form.manual_ech")
		}
		opts = append(opts, Option{
			Label:    p.Name,
			Hint:     hint,
			Selected: st.sg.ECHProfileID == p.ID,
			OnSelect: func() {
				st.sg.ECHProfileID = p.ID
				back()
			},
		})
	}
	opts = append(opts, Option{Label: h.T("common.cancel")})
	h.ShowPicker(h.T("rules.form.ech_auto"), opts)
}

func showRuleNAT64ProfilePicker(h Host, st *ruleFormState) {
	back := func() { showRuleAdvancedMenu(h, st) }
	profiles := h.App().GetNAT64Profiles()
	opts := []Option{{Group: h.T("rules.form.nat64_profile")}}
	if !ruleIPv6Available(h, st.page) {
		opts = append(opts, Option{Label: h.T("network.ipv6_nat64_will_fail"), Disabled: true})
	}
	if len(profiles) == 0 {
		opts = append(opts, Option{Label: h.T("proxies.no_nat64"), Disabled: true})
	}
	for _, p := range profiles {
		opts = append(opts, Option{
			Label:    p.Name,
			Hint:     h.T("rules.form.prefix_label", map[string]any{"prefix": p.Prefix}),
			Selected: st.sg.NAT64ProfileID == p.ID,
			OnSelect: func() {
				st.sg.NAT64ProfileID = p.ID
				back()
			},
		})
	}
	opts = append(opts,
		Option{Label: h.T("common.clear"), OnSelect: func() {
			st.sg.NAT64ProfileID = ""
			back()
		}},
		Option{Label: h.T("common.cancel")},
	)
	h.ShowPicker(h.T("rules.form.nat64_profile"), opts)
}

func ruleUniqueIPCount(entries []string) int {
	seen := map[string]bool{}
	for _, entry := range entries {
		addr := strings.TrimSpace(strings.SplitN(entry, "#", 2)[0])
		if addr != "" {
			seen[addr] = true
		}
	}
	return len(seen)
}

func showRuleIPPoolPicker(h Host, st *ruleFormState) {
	back := func() { showRuleAdvancedMenu(h, st) }
	opts := []Option{
		{Group: h.T("rules.form.ip_pool_select")},
		{Label: h.T("rules.dns_options.default"), Selected: st.sg.IPPool == "", OnSelect: func() {
			st.sg.IPPool = ""
			back()
		}},
	}
	for _, pool := range h.App().GetIPPools() {
		opts = append(opts, Option{
			Label:    pool.Name,
			Hint:     h.T("rules.form.ip_pool_count", map[string]any{"count": ruleUniqueIPCount(pool.PreferredIPs)}),
			Selected: st.sg.IPPool == pool.Name,
			OnSelect: func() {
				if st.sg.IPPool == pool.Name {
					st.sg.IPPool = ""
				} else {
					st.sg.IPPool = pool.Name
				}
				back()
			},
		})
	}
	opts = append(opts, Option{Label: h.T("common.cancel")})
	h.ShowPicker(h.T("rules.form.ip_pool_select"), opts)
}

func showRuleFragNumbersForm(h Host, st *ruleFormState) {
	h.ShowForm(h.T("rules.fragment.title"), []Field{
		{Key: "records", Label: h.T("rules.fragment.records"), Initial: strconv.Itoa(st.frag.numRecords), Placeholder: h.T("rules.fragment.records")},
		{Key: "segments", Label: h.T("rules.fragment.segments"), Initial: strconv.Itoa(st.frag.numSegments), Placeholder: h.T("rules.fragment.segments")},
		{Key: "interval", Label: h.T("rules.fragment.interval"), Initial: strconv.Itoa(st.frag.intervalMs), Placeholder: h.T("rules.fragment.interval")},
	}, func(values map[string]string) {
		if v, err := strconv.Atoi(strings.TrimSpace(values["records"])); err == nil && v > 0 {
			st.frag.numRecords = min(v, 8)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(values["segments"])); err == nil && v > 0 {
			st.frag.numSegments = min(v, 16)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(values["interval"])); err == nil && v >= 0 {
			st.frag.intervalMs = min(v, 500)
		}
		showRuleAdvancedMenu(h, st)
	})
}

func showRuleFragRandomForm(h Host, st *ruleFormState) {
	h.ShowForm(h.T("rules.fragment.randomize"), []Field{
		{Key: "min", Label: h.T("rules.fragment.random_min"), Initial: strconv.Itoa(st.frag.randomMinSecs), Placeholder: h.T("rules.fragment.random_min")},
		{Key: "max", Label: h.T("rules.fragment.random_max"), Initial: strconv.Itoa(st.frag.randomMaxSecs), Placeholder: h.T("rules.fragment.random_max")},
	}, func(values map[string]string) {
		if v, err := strconv.Atoi(strings.TrimSpace(values["min"])); err == nil && v > 0 {
			st.frag.randomMinSecs = min(v, 86400)
		}
		if v, err := strconv.Atoi(strings.TrimSpace(values["max"])); err == nil && v > 0 {
			st.frag.randomMaxSecs = min(v, 86400)
		}
		showRuleAdvancedMenu(h, st)
	})
}

func showRuleCertVerifyPicker(h Host, st *ruleFormState) {
	back := func() { showRuleAdvancedMenu(h, st) }
	opts := []Option{{Group: h.T("dns.cert_policy")}}
	for _, id := range ruleCertVerifyIDs {
		key, descKey := ruleCertVerifyKeys(id)
		opts = append(opts, Option{
			Label:    ruleT(h, key),
			Hint:     ruleT(h, descKey),
			Selected: st.cert.mode == id,
			OnSelect: func() {
				st.cert.mode = id
				if id == "allow_names" || id == "allow_suffixes" || id == "allow_spki" {
					showRuleCertListsForm(h, st)
				} else {
					back()
				}
			},
		})
	}
	opts = append(opts, Option{Label: h.T("common.cancel")})
	h.ShowPicker(h.T("dns.verify_mode"), opts)
}

func showRuleCertListsForm(h Host, st *ruleFormState) {
	var fields []Field
	switch st.cert.mode {
	case "allow_names":
		fields = append(fields, Field{Key: "names", Label: h.T("dns.allow_names"), Initial: strings.Join(st.cert.names, "\n"), Placeholder: h.T("rules.form.placeholder_domains"), Multiline: true})
	case "allow_suffixes":
		fields = append(fields, Field{Key: "suffixes", Label: h.T("dns.allow_suffixes"), Initial: strings.Join(st.cert.suffixes, "\n"), Placeholder: h.T("rules.form.placeholder_suffixes"), Multiline: true})
	case "allow_spki":
		fields = append(fields, Field{Key: "spki", Label: h.T("rules.form.allow_spki_list"), Initial: strings.Join(st.cert.spki, "\n"), Placeholder: h.T("rules.form.placeholder_spki"), Multiline: true})
	}
	if len(fields) == 0 {
		showRuleAdvancedMenu(h, st)
		return
	}
	h.ShowForm(h.T("dns.cert_policy"), fields, func(values map[string]string) {
		if v, ok := values["names"]; ok {
			st.cert.names = splitRuleList(v)
		}
		if v, ok := values["suffixes"]; ok {
			st.cert.suffixes = splitRuleList(v)
		}
		if v, ok := values["spki"]; ok {
			st.cert.spki = splitRuleList(v)
		}
		showRuleAdvancedMenu(h, st)
	})
}

func saveRuleForm(h Host, st *ruleFormState) {
	out := st.sg
	out.Name = strings.TrimSpace(out.Name)
	out.Website = strings.TrimSpace(out.Website)
	out.Process = strings.TrimSpace(out.Process)
	out.Upstream = ""
	out.Upstreams = splitRuleList(strings.Join(out.Upstreams, "\n"))
	out.CertVerify = proxy.CertVerifyConfig{
		Mode:                  st.cert.mode,
		Names:                 st.cert.names,
		Suffixes:              st.cert.suffixes,
		SPKISHA256:            st.cert.spki,
		AllowUnknownAuthority: st.cert.allowUnknown,
	}
	if strings.EqualFold(strings.TrimSpace(out.Mode), "tls-rf") {
		f := st.frag
		out.Frag = &proxy.FragmentConfig{
			NumRecords:    f.numRecords,
			NumSegments:   f.numSegments,
			IntervalMs:    ruleIntPtr(f.intervalMs),
			ModMinorVer:   ruleBoolPtr(f.modMinorVer),
			OOB:           ruleBoolPtr(f.oob),
			OOBEx:         ruleBoolPtr(false),
			Randomize:     ruleBoolPtr(f.randomize),
			RandomMinSecs: f.randomMinSecs,
			RandomMaxSecs: f.randomMaxSecs,
		}
	} else {
		out.Frag = nil
	}
	if ruleQuicAny(st.quic) {
		out.QUIC = &proxy.QUICRewriteConfig{
			ReservedBits:   ruleBoolPtr(st.quic["reserved_bits"]),
			PrependACK:     ruleBoolPtr(st.quic["prepend_ack"]),
			DecoyCrypto:    ruleBoolPtr(st.quic["decoy_crypto"]),
			FragmentCrypto: ruleBoolPtr(st.quic["fragment_crypto"]),
			DoubleHello:    ruleBoolPtr(st.quic["double_hello"]),
			PunycodeSNI:    ruleBoolPtr(st.quic["punycode_sni"]),
		}
	} else {
		out.QUIC = nil
	}
	var err error
	if st.isEdit {
		err = h.App().UpdateSiteGroup(out)
	} else {
		err = h.App().AddSiteGroup(out)
	}
	if err != nil {
		h.Log(h.T("rules.notifications.save_error") + ": " + err.Error())
		if st.page != nil {
			st.page.mu.Lock()
			st.page.pendingForm = st
			st.page.mu.Unlock()
		}
	} else {
		h.Log(h.T("rules.notifications.save_success"))
	}
	h.Refresh()
}

func splitRuleList(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func ruleComputeRevertDiff(current, upstream proxy.SiteGroup) []ruleDiffRow {
	curMap := ruleJSONMap(current)
	upMap := ruleJSONMap(upstream)
	keysMap := map[string]bool{}
	for k := range curMap {
		keysMap[k] = true
	}
	for k := range upMap {
		keysMap[k] = true
	}
	keys := make([]string, 0, len(keysMap))
	for k := range keysMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows := make([]ruleDiffRow, 0)
	for _, k := range keys {
		cv, cok := curMap[k]
		uv, uok := upMap[k]
		if !cok {
			cv = nil
		}
		if !uok {
			uv = nil
		}
		if ruleDiffCanonical(cv) != ruleDiffCanonical(uv) {
			rows = append(rows, ruleDiffRow{
				field:    k,
				current:  ruleDiffValue(cv),
				upstream: ruleDiffValue(uv),
			})
		}
	}
	return rows
}

// ruleDiffCanonical normalises nil and empty values so JSON serialisation
// treats them as equal (issue #238).
func ruleDiffCanonical(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice:
		if rv.IsNil() {
			v = reflect.MakeSlice(rv.Type(), 0, 0).Interface()
		}
	case reflect.Map:
		if rv.IsNil() {
			v = reflect.MakeMap(rv.Type()).Interface()
		}
	}
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(data)
}

func ruleJSONMap(v any) map[string]any {
	data, _ := json.Marshal(v)
	m := map[string]any{}
	_ = json.Unmarshal(data, &m)
	return m
}

func ruleDiffValue(v any) string {
	if v == nil {
		return "-"
	}
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) == "" {
			return "-"
		}
		return x
	case bool:
		return strconv.FormatBool(x)
	case []any:
		if len(x) == 0 {
			return "-"
		}
		parts := make([]string, 0, len(x))
		for _, e := range x {
			parts = append(parts, ruleDiffValue(e))
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		if len(x) == 0 {
			return "-"
		}
		data, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		return string(data)
	default:
		data, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return string(data)
	}
}

func runRuleUpdate(h Host) {
	res := h.App().UpdateRules()
	if res.Error != "" {
		h.Log(h.T("rules.update_failed") + ": " + res.Error)
		return
	}
	if res.Updated {
		h.Log(h.T("rules.update_applied", map[string]any{"added": res.Added, "changed": res.Changed, "removed": res.Removed}))
		h.Log(h.T("rules.update_applied_detail", map[string]any{
			"local": ruleShortHash(res.LocalHash), "remote": ruleShortHash(res.RemoteHash), "date": ruleDash(res.RemoteUpdatedAt),
		}))
		return
	}
	h.Log(h.T("rules.update_latest"))
	h.Log(h.T("rules.update_latest_detail", map[string]any{"date": ruleDash(res.RemoteUpdatedAt), "hash": ruleShortHash(res.RemoteHash)}))
}

func ruleShortHash(v string) string {
	if len(v) > 12 {
		return v[:12]
	}
	if v == "" {
		return "-"
	}
	return v
}

func ruleDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "-"
	}
	return v
}

func effectiveRuleMode(mode string) string {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "quic":
		return "QUIC"
	case "tls-rf":
		return "TLS-RF"
	case "mitm":
		return "MITM"
	case "transparent":
		return "TRANSPARENT"
	case "migration":
		return "MIGRATION"
	}
	if m == "" {
		return "DIRECT"
	}
	return strings.ToUpper(m)
}

func ruleModeFilterLabel(h Host, m string) string {
	if h == nil {
		return m
	}
	switch m {
	case "TLS-RF":
		return h.T("rules.display.fragment")
	case "TRANSPARENT":
		return h.T("rules.display.transparent")
	case "MIGRATION":
		return h.T("rules.display.migration")
	default:
		return m
	}
}
