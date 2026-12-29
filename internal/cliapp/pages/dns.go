package pages

import (
	"fmt"
	"strings"
	"sync"

	"github.com/SnishaperTeam/snishaper-core/proxy"
	"github.com/rivo/tview"
)

const dnsMaxConcurrentTests = 4

// Static key tables act as the whitelist for dynamic labels and hints.
var dnsCertVerifyModes = []struct {
	id       string
	labelKey string
	descKey  string
}{
	{"", "dns.modes.default", "dns.mode_descs.default"},
	{"strict_real", "dns.modes.strict", "dns.mode_descs.strict"},
	{"allow_names", "dns.modes.names", "dns.mode_descs.names"},
	{"allow_suffixes", "dns.modes.suffixes", "dns.mode_descs.suffixes"},
	{"allow_spki", "dns.modes.spki", "dns.mode_descs.spki"},
	{"chain_only", "dns.modes.chain", "dns.mode_descs.chain"},
}

var dnsDefaultModeOptions = []struct {
	id       string
	labelKey string
	descKey  string
}{
	{"", "dns.default_resolve.doh", "dns.default_resolve.doh_desc"},
	{"system", "dns.default_resolve.system", "dns.default_resolve.system_desc"},
}

type dnsNodeTestState struct {
	testing bool
	done    bool
	success bool
	latency int64
	errMsg  string
	ips     []string
}

type dnsNodeDraft struct {
	node   proxy.DNSNode
	isEdit bool
}

type dnsState struct {
	mu             sync.Mutex
	testStates     map[string]dnsNodeTestState
	nodes          []proxy.DNSNode
	defaultMode    string
	respectHosts   bool
	modePending    bool
	respectPending bool
	selectedIndex  int
	pal            Palette
}

func (s *dnsState) palette() Palette {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pal
}

func (s *dnsState) setPalette(p Palette) {
	s.mu.Lock()
	s.pal = p
	s.mu.Unlock()
}

func (s *dnsState) setSnapshot(nodes []proxy.DNSNode, mode string, respect bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cloned := make([]proxy.DNSNode, len(nodes))
	for i, n := range nodes {
		cloned[i] = cloneDNSNode(n)
	}
	s.nodes = cloned
	s.defaultMode = mode
	s.respectHosts = respect
	if s.testStates == nil {
		s.testStates = map[string]dnsNodeTestState{}
	}
	present := make(map[string]struct{}, len(cloned))
	for _, n := range cloned {
		present[n.ID] = struct{}{}
	}
	for id := range s.testStates {
		if _, ok := present[id]; !ok {
			delete(s.testStates, id)
		}
	}
	if len(s.nodes) == 0 {
		s.selectedIndex = -1
	} else if s.selectedIndex < 0 {
		s.selectedIndex = 0
	} else if s.selectedIndex >= len(s.nodes) {
		s.selectedIndex = len(s.nodes) - 1
	}
}

func (s *dnsState) setSelectedIndex(idx int) {
	s.mu.Lock()
	s.selectedIndex = idx
	s.mu.Unlock()
}

func (s *dnsState) nodeAt(index int) (proxy.DNSNode, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if index < 0 || index >= len(s.nodes) {
		return proxy.DNSNode{}, false
	}
	return cloneDNSNode(s.nodes[index]), true
}

func (s *dnsState) selectedNode() (proxy.DNSNode, int, int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := len(s.nodes)
	idx := s.selectedIndex
	if idx < 0 || idx >= total {
		return proxy.DNSNode{}, idx, total, false
	}
	return cloneDNSNode(s.nodes[idx]), idx, total, true
}

func (s *dnsState) testState(id string) (dnsNodeTestState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.testStates[id]
	return st, ok
}

func (s *dnsState) clearTest(id string) {
	s.mu.Lock()
	delete(s.testStates, id)
	s.mu.Unlock()
}

// runTests marks pending nodes, refreshes once, then runs all probes with a
// concurrency cap and refreshes after each probe completes so results appear
// progressively.
func (s *dnsState) runTests(h Host, ids []string) {
	if h == nil || h.App() == nil || len(ids) == 0 {
		return
	}
	pending := make([]string, 0, len(ids))
	s.mu.Lock()
	if s.testStates == nil {
		s.testStates = map[string]dnsNodeTestState{}
	}
	for _, id := range ids {
		if st, ok := s.testStates[id]; ok && st.testing {
			continue
		}
		s.testStates[id] = dnsNodeTestState{testing: true}
		pending = append(pending, id)
	}
	s.mu.Unlock()
	if len(pending) == 0 {
		return
	}
	h.Refresh()
	sem := make(chan struct{}, dnsMaxConcurrentTests)
	for _, id := range pending {
		id := id
		go func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			res, err := h.App().TestDNSNode(id)
			st := dnsNodeTestState{done: true, success: res.Success && err == nil, latency: res.Latency, ips: res.IPs}
			if err != nil {
				st.errMsg = err.Error()
			} else {
				st.errMsg = res.Error
			}
			s.mu.Lock()
			s.testStates[id] = st
			s.mu.Unlock()
			h.Refresh()
		}()
	}
}

func dnsErrorLine(h Host, err error) string {
	return h.T("common.failed") + " " + err.Error()
}

func dnsNodeDisplayName(h Host, node proxy.DNSNode) string {
	if node.Name != "" {
		return node.Name
	}
	return h.T("common.unknown")
}

func dnsSetDefaultModeAsync(h Host, st *dnsState, mode string) {
	if h == nil || h.App() == nil || st == nil {
		return
	}
	st.mu.Lock()
	if st.modePending || st.defaultMode == mode {
		st.mu.Unlock()
		return
	}
	st.modePending = true
	st.mu.Unlock()
	go func() {
		err := h.App().SetDefaultDNSMode(mode)
		st.mu.Lock()
		st.modePending = false
		if err == nil {
			st.defaultMode = mode
		}
		st.mu.Unlock()
		if err != nil {
			h.Log(dnsErrorLine(h, err))
			h.Refresh()
			return
		}
		h.Log(h.T("dns.default_resolve.saved"))
		h.Refresh()
	}()
}

func dnsToggleRespectHostsAsync(h Host, st *dnsState) {
	if h == nil || h.App() == nil || st == nil {
		return
	}
	st.mu.Lock()
	if st.respectPending {
		st.mu.Unlock()
		return
	}
	next := !st.respectHosts
	st.respectPending = true
	st.mu.Unlock()
	go func() {
		err := h.App().SetRespectSystemHosts(next)
		st.mu.Lock()
		st.respectPending = false
		if err == nil {
			st.respectHosts = next
		}
		st.mu.Unlock()
		if err != nil {
			h.Log(dnsErrorLine(h, err))
			h.Refresh()
			return
		}
		h.Log(h.T("dns.respect_hosts.saved"))
		h.Refresh()
	}()
}

func dnsMoveNodeAsync(h Host, id string, target int) {
	go func() {
		if err := h.App().SetDNSNodePriority(id, target); err != nil {
			h.Log(dnsErrorLine(h, err))
			return
		}
		h.Refresh()
	}()
}

// DNS mirrors frontend/src/pages/DNS.tsx: default resolver cards, system hosts
// switch, focusable DoH node list with test results, node CRUD, priority
// ordering and certificate verification settings.
func DNS(host Host) *Page {
	st := &dnsState{testStates: map[string]dnsNodeTestState{}, selectedIndex: -1}
	applying := false

	header := tview.NewTextView().
		SetDynamicColors(true).
		SetWrap(true).
		SetScrollable(true)
	settingsList := tview.NewList().
		ShowSecondaryText(true).
		SetUseStyleTags(false, false).
		SetHighlightFullLine(true).
		SetSelectedFocusOnly(false).
		SetWrapAround(false)
	nodeList := tview.NewList().
		ShowSecondaryText(true).
		SetUseStyleTags(false, false).
		SetHighlightFullLine(true).
		SetSelectedFocusOnly(false).
		SetWrapAround(false)
	nodeList.SetBorder(true).SetTitleAlign(tview.AlignLeft)
	emptyHint := tview.NewTextView().
		SetDynamicColors(true).
		SetWrap(true).
		SetScrollable(false).
		SetTextAlign(tview.AlignCenter)
	emptyHint.SetBorder(true).SetTitleAlign(tview.AlignLeft)
	nodeArea := tview.NewPages()
	nodeArea.AddPage("list", nodeList, true, true)
	nodeArea.AddPage("empty", emptyHint, true, false)

	nodeList.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if host == nil {
			return
		}
		node, ok := st.nodeAt(index)
		if !ok {
			return
		}
		copyNode := cloneDNSNode(node)
		showDNSNodeForm(host, st, &copyNode)
	})
	nodeList.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if applying {
			return
		}
		st.setSelectedIndex(index)
		if host != nil {
			host.Refresh()
		}
	})

	buttonWidth := func(labels ...string) int {
		w := 0
		for _, l := range labels {
			if n := ButtonWidth(l); n > w {
				w = n
			}
		}
		return w
	}
	actions := []Action{
		{
			Label: label(host, "dns.add_node"),
			Width: buttonWidth(label(host, "dns.add_node")),
			Run: func(h Host) {
				showDNSNodeForm(h, st, nil)
			},
		},
		{
			Label: label(host, "dns.test_all"),
			Width: buttonWidth(label(host, "dns.test_all")),
			Run: func(h Host) {
				st.mu.Lock()
				ids := make([]string, 0, len(st.nodes))
				for _, n := range st.nodes {
					ids = append(ids, n.ID)
				}
				st.mu.Unlock()
				st.runTests(h, ids)
			},
		},
		{
			Label: label(host, "dns.test"),
			Width: buttonWidth(label(host, "dns.test")),
			Run: func(h Host) {
				node, _, _, ok := st.selectedNode()
				if !ok {
					return
				}
				if ts, has := st.testState(node.ID); has && ts.testing {
					return
				}
				st.runTests(h, []string{node.ID})
			},
		},
		{
			Label: label(host, "common.edit"),
			Width: buttonWidth(label(host, "common.edit")),
			Run: func(h Host) {
				node, _, _, ok := st.selectedNode()
				if !ok {
					return
				}
				copyNode := cloneDNSNode(node)
				showDNSNodeForm(h, st, &copyNode)
			},
		},
		{
			Label: label(host, "dns.move_up"),
			Width: buttonWidth(label(host, "dns.move_up")),
			Run: func(h Host) {
				node, idx, _, ok := st.selectedNode()
				if !ok || idx <= 0 {
					return
				}
				dnsMoveNodeAsync(h, node.ID, idx-1)
			},
		},
		{
			Label: label(host, "dns.move_down"),
			Width: buttonWidth(label(host, "dns.move_down")),
			Run: func(h Host) {
				node, idx, total, ok := st.selectedNode()
				if !ok || idx+1 >= total {
					return
				}
				dnsMoveNodeAsync(h, node.ID, idx+1)
			},
		},
		{
			Label: label(host, "common.delete"),
			Width: buttonWidth(label(host, "common.delete")),
			Run: func(h Host) {
				node, _, _, ok := st.selectedNode()
				if !ok {
					return
				}
				showDNSDeleteConfirm(h, node, st)
			},
		},
	}

	bar, buttons := NewActionBar(host, actions)
	lastComputedEnabled := make([]bool, len(buttons))
	prevEnabled := make([]bool, len(buttons))
	prevStyleEnabled := make([]bool, len(buttons))
	for i := range buttons {
		lastComputedEnabled[i] = true
		prevEnabled[i] = true
	}
	var lastStylePalette Palette
	stylePaletteSet := false
	applyButtonStates := func(p Palette, enabled []bool, forceStyle bool) {
		for i, b := range buttons {
			en := true
			if i < len(enabled) {
				en = enabled[i]
			}
			lastComputedEnabled[i] = en
			if forceStyle || !stylePaletteSet || lastStylePalette != p || prevStyleEnabled[i] != en {
				SetButtonTheme(b, p, en)
				prevStyleEnabled[i] = en
			}
			if prevEnabled[i] != en {
				b.SetDisabled(!en)
				prevEnabled[i] = en
			}
		}
		lastStylePalette = p
		stylePaletteSet = true
	}

	view := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(header, 9, 0, false).
		AddItem(settingsList, len(dnsDefaultModeOptions)+1, 0, true).
		AddItem(nodeArea, 0, 1, true).
		AddItem(bar, 1, 0, false)

	var lastHeader, lastListTitle, lastEmptyText string
	var lastEmpty bool
	page := &Page{
		Key:      "dns",
		Title:    label(host, "dns.title"),
		TitleKey: "dns.title",
		View:     view,
		Focus:    append([]tview.Primitive{header, settingsList, nodeList}, buttonsToPrimitives(buttons)...),
		Refresh: func(h Host) State {
			a := h.App()
			p := st.palette()
			onText, offText := h.T("common.on"), h.T("common.off")
			mode := a.GetDefaultDNSMode()
			respect := a.GetRespectSystemHosts()
			nodes := a.GetDNSNodes()
			st.setSnapshot(nodes, mode, respect)

			var b strings.Builder
			fmt.Fprintf(&b, "%s%s[-:-:-]\n\n", p.AccentBold(), Esc(h.T("dns.title")))
			fmt.Fprintf(&b, "%s%s[-:-:-]\n", p.Bold(), Esc(h.T("dns.default_resolve.title")))
			fmt.Fprintf(&b, "  %s%s[-:-:-]\n\n", p.MutedTag(), Esc(h.T("dns.default_resolve.hint")))
			fmt.Fprintf(&b, "%s%s[-:-:-]\n", p.Bold(), Esc(h.T("dns.respect_hosts.title")))
			fmt.Fprintf(&b, "  %s%s[-:-:-]\n", p.MutedTag(), Esc(h.T("dns.respect_hosts.hint")))
			headerText := b.String()

			settingsRows := make([]ListRow, 0, len(dnsDefaultModeOptions)+1)
			for _, opt := range dnsDefaultModeOptions {
				main := "  " + h.T(opt.labelKey)
				if mode == opt.id {
					main += "  " + h.T("profiles.active")
				}
				optID := opt.id
				settingsRows = append(settingsRows, ListRow{
					Main:      main,
					Secondary: "  " + h.T(opt.descKey),
					Selected: func() {
						dnsSetDefaultModeAsync(h, st, optID)
					},
				})
			}
			respectState := offText
			if respect {
				respectState = onText
			}
			settingsRows = append(settingsRows, ListRow{
				Main: "  " + h.T("dns.respect_hosts.title") + "  " + respectState,
				Selected: func() {
					dnsToggleRespectHostsAsync(h, st)
				},
			})

			nodeRows := make([]ListRow, 0, len(nodes))
			for i, n := range nodes {
				ts, hasTest := st.testState(n.ID)
				main, secondary := dnsNodeRowText(h, i, n, ts, hasTest)
				nodeRows = append(nodeRows, ListRow{Main: main, Secondary: secondary})
			}
			listTitle := " " + h.T("dns.title") + " "
			empty := len(nodes) == 0
			emptyText := ""
			if empty {
				emptyText = p.MutedTag() + Esc(h.T("dns.no_nodes")) + "[-:-:-]"
			}
			labels := []string{
				label(host, "dns.add_node"),
				label(host, "dns.test_all"),
				label(host, "dns.test"),
				label(host, "common.edit"),
				label(host, "dns.move_up"),
				label(host, "dns.move_down"),
				label(host, "common.delete"),
			}
			selected, selIdx, total, hasSelected := st.selectedNode()
			selectedTesting := false
			if hasSelected {
				if ts, has := st.testState(selected.ID); has && ts.testing {
					selectedTesting = true
				}
			}
			buttonEnabled := []bool{
				true,
				len(nodes) > 0,
				hasSelected && !selectedTesting,
				hasSelected,
				hasSelected && selIdx > 0,
				hasSelected && selIdx+1 < total,
				hasSelected,
			}
			focus := []tview.Primitive{header, settingsList}
			if !empty {
				focus = append(focus, nodeList)
			}
			focus = append(focus, buttonsToPrimitives(buttons)...)

			return State{
				Labels: labels,
				Focus:  focus,
				Apply: func() {
					applying = true
					if headerText != lastHeader {
						lastHeader = headerText
						header.SetText(headerText)
					}
					SyncList(settingsList, settingsRows)
					if listTitle != lastListTitle {
						lastListTitle = listTitle
						nodeList.SetTitle(listTitle)
						emptyHint.SetTitle(listTitle)
					}
					SyncList(nodeList, nodeRows)
					if empty {
						st.setSelectedIndex(-1)
					} else {
						st.setSelectedIndex(nodeList.GetCurrentItem())
					}
					applying = false
					if empty != lastEmpty {
						lastEmpty = empty
						if empty {
							nodeArea.SwitchToPage("empty")
						} else {
							nodeArea.SwitchToPage("list")
						}
					}
					if emptyText != lastEmptyText {
						lastEmptyText = emptyText
						emptyHint.SetText(emptyText)
					}
					for i, text := range labels {
						if i < len(buttons) {
							SetButtonLabel(buttons[i], text)
						}
					}
					applyButtonStates(p, buttonEnabled, false)
				},
			}
		},
		Theme: func(p Palette) {
			st.setPalette(p)
			header.SetTextColor(p.Text).SetBackgroundColor(p.Panel)
			settingsList.SetMainTextColor(p.Text).
				SetSecondaryTextColor(p.Muted).
				SetSelectedTextColor(p.AccentText).
				SetSelectedBackgroundColor(p.Accent).
				SetBackgroundColor(p.Panel)
			nodeList.SetMainTextColor(p.Text).
				SetSecondaryTextColor(p.Muted).
				SetSelectedTextColor(p.AccentText).
				SetSelectedBackgroundColor(p.Accent).
				SetBackgroundColor(p.Panel).
				SetBorderColor(p.Border).
				SetTitleColor(p.Text)
			emptyHint.SetTextColor(p.Muted).
				SetBackgroundColor(p.Panel).
				SetBorderColor(p.Border).
				SetTitleColor(p.Text)
			bar.SetBackgroundColor(p.Panel)
			applyButtonStates(p, lastComputedEnabled, true)
		},
	}
	return page
}

func dnsNodeRowText(h Host, idx int, n proxy.DNSNode, st dnsNodeTestState, hasTest bool) (string, string) {
	name := dnsNodeDisplayName(h, n)
	stateText := h.T("common.disabled")
	if n.Enabled {
		stateText = h.T("common.enabled")
	}
	mainParts := []string{fmt.Sprintf("%d.", idx+1), name, stateText}
	if n.ECHEnabled {
		mainParts = append(mainParts, h.T("evolution.methods.ech"))
	}
	if n.QUIC {
		mainParts = append(mainParts, h.T("evolution.methods.quic"))
	}
	if n.SNI != "" {
		mainParts = append(mainParts, h.T("evolution.sni")+": "+n.SNI)
	}
	if n.CertVerify.Mode != "" {
		mainParts = append(mainParts, h.T("dns.verify_mode")+": "+dnsCertModeLabel(h, n.CertVerify.Mode))
	}
	if n.CertVerify.AllowUnknownAuthority {
		mainParts = append(mainParts, h.T("dns.allow_unknown"))
	}
	main := " " + strings.Join(mainParts, "  ")

	secondaryParts := []string{n.URL}
	if len(n.IPs) > 0 {
		secondaryParts = append(secondaryParts, h.T("dns.bootstrap_ips")+": "+strings.Join(n.IPs, ", "))
	}
	switch {
	case st.testing:
		secondaryParts = append(secondaryParts, h.T("dns.test")+"...")
	case hasTest && st.done && st.success:
		result := h.T("evolution.delay", map[string]any{"ms": st.latency})
		if len(st.ips) > 0 {
			result += ": " + strings.Join(st.ips, ", ")
		}
		secondaryParts = append(secondaryParts, result)
	case hasTest && st.done:
		errText := st.errMsg
		if errText == "" {
			errText = h.T("common.failed")
		}
		secondaryParts = append(secondaryParts, errText)
	}
	return main, strings.Join(secondaryParts, "  ")
}

func dnsCertModeLabel(h Host, mode string) string {
	for _, m := range dnsCertVerifyModes {
		if m.id == mode {
			return h.T(m.labelKey)
		}
	}
	return mode
}

func dnsSplitList(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if trimmed := strings.TrimSpace(f); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func cloneDNSNode(n proxy.DNSNode) proxy.DNSNode {
	n.IPs = append([]string(nil), n.IPs...)
	n.CertVerify.Names = append([]string(nil), n.CertVerify.Names...)
	n.CertVerify.Suffixes = append([]string(nil), n.CertVerify.Suffixes...)
	n.CertVerify.SPKISHA256 = append([]string(nil), n.CertVerify.SPKISHA256...)
	return n
}

func showDNSDeleteConfirm(h Host, node proxy.DNSNode, st *dnsState) {
	name := dnsNodeDisplayName(h, node)
	h.ShowPicker(h.T("dns.delete_node"), []Option{
		{Label: h.T("common.cancel")},
		{
			Label: h.T("common.confirm"),
			Hint:  h.T("dns.delete_hint") + " " + h.T("common.delete") + " " + name + h.T("dns.delete_warning"),
			OnSelect: func() {
				go func() {
					if err := h.App().DeleteDNSNode(node.ID); err != nil {
						h.Log(dnsErrorLine(h, err))
						return
					}
					st.clearTest(node.ID)
					h.Log(h.T("dns.notifications.deleted"))
					h.Refresh()
				}()
			},
		},
	})
}

// showDNSNodeForm collects all text fields in one form, then presents one
// settings picker for the certificate mode and boolean switches.
func showDNSNodeForm(h Host, st *dnsState, existing *proxy.DNSNode) {
	draft := &dnsNodeDraft{node: proxy.DNSNode{Enabled: true}}
	if existing != nil {
		draft.node = cloneDNSNode(*existing)
		draft.isEdit = true
	}
	showDNSNodeTextForm(h, st, draft)
}

func showDNSNodeTextForm(h Host, st *dnsState, draft *dnsNodeDraft) {
	title := h.T("dns.add_node")
	if draft.isEdit {
		title = h.T("dns.edit_node")
	}
	fields := []Field{
		{Key: "name", Label: h.T("dns.node_name"), Initial: draft.node.Name, Placeholder: h.T("dns.node_name")},
		{Key: "url", Label: h.T("dns.doh_url"), Initial: draft.node.URL, Placeholder: h.T("dns.doh_url")},
		{Key: "sni", Label: h.T("dns.sni_fake"), Initial: draft.node.SNI, Placeholder: h.T("dns.sni_fake")},
		{
			Key: "ips", Label: h.T("dns.bootstrap_ips"), Multiline: true,
			Initial: strings.Join(draft.node.IPs, "\n"), Placeholder: h.T("dns.bootstrap_ips"),
		},
		{
			Key: "allow_names", Label: h.T("dns.allow_names"), Multiline: true,
			Initial: strings.Join(draft.node.CertVerify.Names, "\n"), Placeholder: h.T("dns.mode_descs.names"),
		},
		{
			Key: "allow_suffixes", Label: h.T("dns.allow_suffixes"), Multiline: true,
			Initial: strings.Join(draft.node.CertVerify.Suffixes, "\n"), Placeholder: h.T("dns.mode_descs.suffixes"),
		},
	}
	h.ShowForm(title, fields, func(values map[string]string) {
		draft.node.Name = strings.TrimSpace(values["name"])
		draft.node.URL = strings.TrimSpace(values["url"])
		draft.node.SNI = strings.TrimSpace(values["sni"])
		draft.node.IPs = dnsSplitList(values["ips"])
		draft.node.CertVerify.Names = dnsSplitList(values["allow_names"])
		draft.node.CertVerify.Suffixes = dnsSplitList(values["allow_suffixes"])
		var missing []string
		if draft.node.Name == "" {
			missing = append(missing, h.T("dns.node_name"))
		}
		if draft.node.URL == "" {
			missing = append(missing, h.T("dns.doh_url"))
		}
		if len(missing) > 0 {
			h.Log(h.T("common.failed") + ": " + strings.Join(missing, " / "))
			showDNSNodeTextForm(h, st, draft)
			return
		}
		showDNSNodeSettingsPicker(h, st, draft)
	})
}

func showDNSNodeSettingsPicker(h Host, st *dnsState, draft *dnsNodeDraft) {
	options := make([]Option, 0, len(dnsCertVerifyModes)+6)
	generalToggles := []struct {
		label  string
		target *bool
	}{
		{h.T("common.enabled"), &draft.node.Enabled},
		{h.T("evolution.methods.ech"), &draft.node.ECHEnabled},
		{h.T("evolution.methods.quic"), &draft.node.QUIC},
	}
	for _, tg := range generalToggles {
		tg := tg
		hint := h.T("common.off")
		if *tg.target {
			hint = h.T("common.on")
		}
		options = append(options, Option{
			Label: tg.label,
			Hint:  hint,
			OnSelect: func() {
				*tg.target = !*tg.target
				showDNSNodeSettingsPicker(h, st, draft)
			},
		})
	}
	verifyGroup := h.T("dns.verify_mode") + ": " + dnsCertModeLabel(h, draft.node.CertVerify.Mode)
	for i, m := range dnsCertVerifyModes {
		m := m
		opt := Option{
			Label: h.T(m.labelKey),
			Hint:  h.T(m.descKey),
			OnSelect: func() {
				draft.node.CertVerify.Mode = m.id
				showDNSNodeSettingsPicker(h, st, draft)
			},
		}
		if i == 0 {
			opt.Group = verifyGroup
		}
		options = append(options, opt)
	}
	policyHint := h.T("common.off")
	if draft.node.CertVerify.AllowUnknownAuthority {
		policyHint = h.T("common.on")
	}
	options = append(options, Option{
		Group: h.T("dns.cert_policy"),
		Label: h.T("dns.allow_unknown"),
		Hint:  policyHint,
		OnSelect: func() {
			draft.node.CertVerify.AllowUnknownAuthority = !draft.node.CertVerify.AllowUnknownAuthority
			showDNSNodeSettingsPicker(h, st, draft)
		},
	})
	options = append(options,
		Option{
			Label: h.T("common.save"),
			OnSelect: func() {
				submitDNSDraft(h, st, &draft.node, draft.isEdit)
			},
		},
		Option{
			Label: h.T("common.cancel"),
			OnSelect: func() {
				showDNSNodeTextForm(h, st, draft)
			},
		},
	)
	title := h.T("dns.add_node")
	if draft.isEdit {
		title = h.T("dns.edit_node")
	}
	h.ShowPicker(title, options)
}

func submitDNSDraft(h Host, st *dnsState, draft *proxy.DNSNode, isEdit bool) {
	node := cloneDNSNode(*draft)
	go func() {
		var err error
		if isEdit {
			err = h.App().UpdateDNSNode(node)
		} else {
			err = h.App().AddDNSNode(node)
		}
		if err != nil {
			h.Log(dnsErrorLine(h, err))
			return
		}
		if isEdit {
			h.Log(h.T("dns.notifications.updated"))
		} else {
			h.Log(h.T("dns.notifications.added"))
		}
		h.Refresh()
	}()
}
