package pages

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SnishaperTeam/snishaper-core/proxy"
	"github.com/rivo/tview"

	"snishaper/app"
	"snishaper/common"
)

type profMergeDraft struct {
	preview   string
	newRules  []proxy.SiteGroup
	conflicts []mergeConflict
}

type profPageModel struct {
	mu           sync.Mutex
	pal          Palette
	profiles     []app.ProfileInfo
	active       string
	busy         bool
	busySeq      uint64
	merging      bool
	merge        *profMergeDraft
	pendingModal func(Host)
}

func (m *profPageModel) setModal(fn func(Host)) {
	m.mu.Lock()
	m.pendingModal = fn
	m.mu.Unlock()
}

func (m *profPageModel) takeModal() func(Host) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fn := m.pendingModal
	m.pendingModal = nil
	return fn
}

// runBusy executes one App or file operation off the UI thread. errKey is
// always a literal locale key from the call site whitelist.
func (m *profPageModel) canStart() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.busy && !m.merging
}

func (m *profPageModel) runBusy(h Host, errKey string, fn func() (string, string, error)) {
	m.mu.Lock()
	if m.busy || m.merging {
		m.mu.Unlock()
		return
	}
	m.busy = true
	m.busySeq++
	seq := m.busySeq
	m.mu.Unlock()
	h.Refresh()
	go func() {
		defer func() {
			m.mu.Lock()
			if seq == m.busySeq {
				m.busy = false
			}
			m.mu.Unlock()
			h.Refresh()
		}()
		title, detail, err := fn()
		if err != nil {
			h.Log(h.T(errKey))
			h.Log(err.Error())
			return
		}
		if title != "" {
			h.Log(title)
		}
		if detail != "" {
			h.Log(detail)
		}
	}()
}

// ProfilesPage mirrors frontend/src/pages/Profiles.tsx: active-profile chip,
// import / import-rules / merge-config / create toolbar, a focusable list of
// named profile snapshots with direct row actions, and a single-page conflict
// resolver when merging rules.
func ProfilesPage(host Host) *Page {
	m := &profPageModel{}

	header := tview.NewTextView().SetDynamicColors(true).SetWrap(true).SetScrollable(true)
	if host != nil {
		header.SetText(tview.Escape(host.T("common.loading")))
	}
	list := tview.NewList().
		ShowSecondaryText(true).
		SetHighlightFullLine(true).
		SetSelectedFocusOnly(false).
		SetWrapAround(false).
		SetUseStyleTags(true, true)
	list.SetBorder(true).SetTitleAlign(tview.AlignLeft)

	current := func() (string, bool) {
		idx := list.GetCurrentItem()
		m.mu.Lock()
		defer m.mu.Unlock()
		if idx < 0 || idx >= len(m.profiles) {
			return "", false
		}
		p := m.profiles[idx]
		return p.Name, p.Active || (m.active != "" && p.Name == m.active)
	}

	toolbar := []Action{
		{Label: label(host, "profiles.import"), Run: func(h Host) { showProfileImportForm(m, h) }},
		{Label: label(host, "rules.import_rules"), Run: func(h Host) { showRulesImportPathForm(m, h) }},
		{Label: label(host, "rules.merge_config"), Run: func(h Host) { showMergeConfigForm(m, h) }},
		{Label: label(host, "profiles.create"), Run: func(h Host) { showProfileNameForm(m, h, "create", "") }},
	}
	profileActions := []Action{
		{Label: label(host, "profiles.switch"), Run: func(h Host) {
			if name, active := current(); name != "" && !active {
				confirmProfileSwitch(m, h, name)
			}
		}},
		{Label: label(host, "profiles.rename"), Run: func(h Host) {
			if name, _ := current(); name != "" {
				showProfileNameForm(m, h, "rename", name)
			}
		}},
		{Label: label(host, "profiles.duplicate"), Run: func(h Host) {
			if name, _ := current(); name != "" {
				showProfileNameForm(m, h, "duplicate", name)
			}
		}},
		{Label: label(host, "profiles.export"), Run: func(h Host) {
			if name, _ := current(); name != "" {
				showProfileExportForm(m, h, name)
			}
		}},
		{Label: label(host, "common.delete"), Run: func(h Host) {
			if name, active := current(); name != "" && !active {
				confirmProfileDelete(m, h, name)
			}
		}},
	}
	actionBar, actionButtons := NewActionBar(host, profileActions)
	toolbarBar, toolbarButtons := NewActionBar(host, toolbar)

	mainView := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(header, 0, 1, false).
		AddItem(list, 0, 3, true).
		AddItem(actionBar, 1, 0, false).
		AddItem(toolbarBar, 1, 0, false)

	mergeInfo := tview.NewTextView().SetDynamicColors(true).SetWrap(true).SetScrollable(true)
	mergeList := tview.NewList().
		ShowSecondaryText(true).
		SetHighlightFullLine(true).
		SetWrapAround(false).
		SetUseStyleTags(true, true)
	mergeList.SetBorder(true).SetTitleAlign(tview.AlignLeft)

	setMergeChoice := func(h Host, useIncoming bool) {
		idx := mergeList.GetCurrentItem()
		m.mu.Lock()
		if m.merge == nil || idx < 0 || idx >= len(m.merge.conflicts) {
			m.mu.Unlock()
			return
		}
		m.merge.conflicts[idx].useIncoming = useIncoming
		m.mu.Unlock()
		h.Refresh()
	}
	mergeList.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		m.mu.Lock()
		if m.merge == nil || index < 0 || index >= len(m.merge.conflicts) {
			m.mu.Unlock()
			return
		}
		m.merge.conflicts[index].useIncoming = !m.merge.conflicts[index].useIncoming
		m.mu.Unlock()
		host.Refresh()
	})

	mergeActions := []Action{
		{Label: label(host, "rules.merge_keep_current"), Run: func(h Host) { setMergeChoice(h, false) }},
		{Label: label(host, "rules.merge_use_incoming"), Run: func(h Host) { setMergeChoice(h, true) }},
		{Label: label(host, "rules.merge_apply"), Run: func(h Host) {
			m.mu.Lock()
			if m.merging || m.busy || m.merge == nil {
				m.mu.Unlock()
				return
			}
			draft := m.merge
			newRules := append([]proxy.SiteGroup(nil), draft.newRules...)
			conflicts := append([]mergeConflict(nil), draft.conflicts...)
			m.merging = true
			m.mu.Unlock()
			h.Refresh()
			go m.commitMerge(h, newRules, conflicts, true)
		}},
		{Label: label(host, "common.cancel"), Run: func(h Host) {
			m.mu.Lock()
			m.merge = nil
			m.mu.Unlock()
			h.Refresh()
		}},
	}
	mergeBar, mergeButtons := NewActionBar(host, mergeActions)
	mergeView := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(mergeInfo, 0, 1, false).
		AddItem(mergeList, 0, 3, true).
		AddItem(mergeBar, 1, 0, false)

	inner := tview.NewPages()
	inner.AddPage("main", mainView, true, true)
	inner.AddPage("merge", mergeView, true, false)

	mainFocus := []tview.Primitive{list, header}
	mainFocus = append(mainFocus, buttonsToPrimitives(actionButtons)...)
	mainFocus = append(mainFocus, buttonsToPrimitives(toolbarButtons)...)
	mergeFocus := []tview.Primitive{mergeList, mergeInfo}
	mergeFocus = append(mergeFocus, buttonsToPrimitives(mergeButtons)...)

	list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		m.mu.Lock()
		if index < 0 || index >= len(m.profiles) {
			m.mu.Unlock()
			return
		}
		p := m.profiles[index]
		active := m.active
		m.mu.Unlock()
		if p.Active || (active != "" && p.Name == active) {
			return
		}
		confirmProfileSwitch(m, host, p.Name)
	})

	var (
		lastHeader      string
		lastTitle       string
		lastSig         string
		lastMergeHeader string
		lastMergeTitle  string
		lastMergeSig    string
		lastInnerPage   = "main"
		lastThemePal    Palette
		lastButtonState string
		lastProfiles    []app.ProfileInfo
	)

	return &Page{
		Key:      "profiles",
		Title:    label(host, "profiles.title"),
		TitleKey: "profiles.title",
		View:     inner,
		Focus:    mainFocus,
		Refresh: func(h Host) State {
			m.mu.Lock()
			pal := m.pal
			m.mu.Unlock()
			if h == nil || h.App() == nil {
				return State{Apply: func() {}}
			}
			active := h.App().GetActiveProfile()
			profiles := h.App().ListProfiles()
			title := h.T("profiles.title")
			activeLabel := h.T("profiles.active")
			noneActive := h.T("profiles.none_active")
			desc := h.T("profiles.desc")
			updatedLabel := h.T("profiles.updated")
			emptyLabel := h.T("profiles.empty")

			m.mu.Lock()
			draft := m.merge
			m.mu.Unlock()

			var sig strings.Builder
			fmt.Fprintf(&sig, "%s|%s|%s|%s|%s|%s|%s|%s|%s|%d|%d|",
				title, activeLabel, updatedLabel, emptyLabel, active,
				pal.Bold(), pal.OKTag(), pal.MutedTag(), pal.Bold(),
				pal.BG.Hex(), pal.Panel.Hex())
			for _, p := range profiles {
				isActive := p.Active || (active != "" && p.Name == active)
				fmt.Fprintf(&sig, "%s|%t|%s|", p.Name, isActive, p.UpdatedAt)
			}
			itemsSig := sig.String()

			var hb strings.Builder
			fmt.Fprintf(&hb, "%s%s[-:-:-]\n", pal.Bold(), tview.Escape(title))
			if active != "" {
				fmt.Fprintf(&hb, "%s%s[-:-:-]: %s%s[-:-:-]\n", pal.OKTag(),
					tview.Escape(activeLabel), pal.AccentBold(), tview.Escape(active))
			} else {
				fmt.Fprintf(&hb, "%s%s[-:-:-]\n", pal.MutedTag(), tview.Escape(noneActive))
			}
			fmt.Fprintf(&hb, "%s%s[-:-:-]\n", pal.MutedTag(), tview.Escape(desc))
			if len(profiles) == 0 {
				fmt.Fprintf(&hb, "\n%s%s[-:-:-]\n", pal.MutedTag(), tview.Escape(emptyLabel))
			}
			headerText := hb.String()

			actionLabels := []string{
				h.T("profiles.switch"), h.T("profiles.rename"), h.T("profiles.duplicate"),
				h.T("profiles.export"), h.T("common.delete"),
			}
			toolbarLabels := []string{
				h.T("profiles.import"), h.T("rules.import_rules"),
				h.T("rules.merge_config"), h.T("profiles.create"),
			}
			mergeLabels := []string{
				h.T("rules.merge_keep_current"), h.T("rules.merge_use_incoming"),
				h.T("rules.merge_apply"), h.T("common.cancel"),
			}

			mergeActive := draft != nil

			st := State{Apply: func() {
				m.mu.Lock()
				m.profiles = append([]app.ProfileInfo(nil), profiles...)
				m.active = active
				liveDraft := m.merge
				liveBusy := m.busy
				liveMerging := m.merging
				m.mu.Unlock()
				pageName := "main"
				if liveDraft != nil {
					pageName = "merge"
				}
				if pageName != lastInnerPage {
					lastInnerPage = pageName
					inner.SwitchToPage(pageName)
				}
				if headerText != lastHeader {
					lastHeader = headerText
					header.SetText(headerText)
				}
				if title != lastTitle {
					lastTitle = title
					list.SetTitle(" " + title + " ")
				}
				if liveDraft != nil {
					mergeTitle, mergeHeader, mergeSig, mergeRows := buildMergeRows(h, pal, liveDraft)
					if mergeHeader != lastMergeHeader {
						lastMergeHeader = mergeHeader
						mergeInfo.SetText(mergeHeader)
					}
					if mergeTitle != lastMergeTitle {
						lastMergeTitle = mergeTitle
						mergeList.SetTitle(mergeTitle)
					}
					if mergeSig != lastMergeSig {
						lastMergeSig = mergeSig
						SyncList(mergeList, mergeRows)
					}
				}
				resize := func(bar *tview.Flex, buttons []*tview.Button, labels []string) {
					for i, text := range labels {
						if i >= len(buttons) {
							break
						}
						SetButtonLabel(buttons[i], text)
						bar.ResizeItem(buttons[i], ButtonWidth(text), 0)
					}
				}
				resize(actionBar, actionButtons, actionLabels)
				resize(toolbarBar, toolbarButtons, toolbarLabels)
				resize(mergeBar, mergeButtons, mergeLabels)
				name, isActive := current()
				hasSelection := name != ""
				enabled := !liveBusy && !liveMerging
				actionEnabled := []bool{
					enabled && hasSelection && !isActive,
					enabled && hasSelection,
					enabled && hasSelection,
					enabled && hasSelection,
					enabled && hasSelection && !isActive,
				}
				toolbarEnabled := []bool{enabled, enabled, enabled, enabled}
				mergeEnabled := []bool{enabled, enabled, enabled, enabled}
				stateSig := fmt.Sprint(actionEnabled, toolbarEnabled, mergeEnabled)
				if lastThemePal != pal || lastButtonState != stateSig {
					lastThemePal = pal
					lastButtonState = stateSig
					apply := func(buttons []*tview.Button, flags []bool) {
						for i, b := range buttons {
							if i < len(flags) {
								SetButtonTheme(b, pal, flags[i])
								b.SetDisabled(!flags[i])
							}
						}
					}
					apply(actionButtons, actionEnabled)
					apply(toolbarButtons, toolbarEnabled)
					apply(mergeButtons, mergeEnabled)
				}
				if itemsSig != lastSig {
					lastSig = itemsSig
					prev := ""
					if idx := list.GetCurrentItem(); idx >= 0 && idx < len(lastProfiles) {
						prev = lastProfiles[idx].Name
					}
					rows := make([]ListRow, 0, len(profiles))
					selected := 0
					for i, p := range profiles {
						isActive := p.Active || (active != "" && p.Name == active)
						main := p.Name
						if isActive {
							main += "  " + activeLabel
						}
						secondary := ""
						if p.UpdatedAt != "" {
							secondary = updatedLabel + ": " + formatProfileTime(p.UpdatedAt)
						}
						rows = append(rows, ListRow{Main: main, Secondary: secondary})
						if prev != "" && p.Name == prev {
							selected = i
						}
					}
					SyncList(list, rows)
					if selected >= len(rows) {
						selected = len(rows) - 1
					}
					if selected < 0 {
						selected = 0
					}
					list.SetCurrentItem(selected)
				}
				lastProfiles = append([]app.ProfileInfo(nil), profiles...)
				if fn := m.takeModal(); fn != nil {
					fn(h)
				}
			}}
			if mergeActive {
				st.Focus = mergeFocus
			} else {
				st.Focus = mainFocus
			}
			return st
		},
		Theme: func(p Palette) {
			m.mu.Lock()
			m.pal = p
			m.mu.Unlock()
			mainView.SetBackgroundColor(p.BG)
			mergeView.SetBackgroundColor(p.BG)
			inner.SetBackgroundColor(p.BG)
			actionBar.SetBackgroundColor(p.Panel)
			toolbarBar.SetBackgroundColor(p.Panel)
			mergeBar.SetBackgroundColor(p.Panel)
			header.SetTextColor(p.Text).SetBackgroundColor(p.BG)
			mergeInfo.SetTextColor(p.Text).SetBackgroundColor(p.BG)
			for _, l := range []*tview.List{list, mergeList} {
				l.SetMainTextColor(p.Text).
					SetSecondaryTextColor(p.Muted).
					SetSelectedTextColor(p.AccentText).
					SetSelectedBackgroundColor(p.Accent).
					SetBackgroundColor(p.Panel).
					SetBorderColor(p.Border).
					SetTitleColor(p.Text)
			}
			ThemeButtons(p, actionButtons)
			ThemeButtons(p, toolbarButtons)
			ThemeButtons(p, mergeButtons)
			lastHeader, lastSig, lastMergeSig = "", "", ""
			lastThemePal = Palette{}
			lastButtonState = ""
		},
	}
}

func formatProfileTime(raw string) string {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Local().Format("2006-01-02 15:04:05")
	}
	return raw
}

func buildMergeRows(h Host, p Palette, draft *profMergeDraft) (string, string, string, []ListRow) {
	title := " " + h.T("rules.merge_conflict") + " "
	var mb strings.Builder
	fmt.Fprintf(&mb, "%s%s[-:-:-]\n", p.AccentBold(), tview.Escape(h.T("rules.merge_config")))
	fmt.Fprintf(&mb, "%s%s[-:-:-]\n", p.MutedTag(), tview.Escape(h.T("rules.merge_hint")))
	fmt.Fprintf(&mb, "  %s%s[-:-:-]\n", p.Bold(), tview.Escape(draft.preview))
	header := mb.String()
	conflictLabel := h.T("rules.merge_conflict")
	keepLabel := h.T("rules.merge_keep_current")
	useLabel := h.T("rules.merge_use_incoming")
	unknownLabel := h.T("common.unknown")
	var sig strings.Builder
	fmt.Fprintf(&sig, "%s|%s|%d|%d|", title, header, p.BG.Hex(), p.Panel.Hex())
	rows := make([]ListRow, 0, len(draft.conflicts))
	for _, c := range draft.conflicts {
		name := c.incoming.Name
		if name == "" {
			name = c.current.Name
		}
		if name == "" && len(c.incoming.Domains) > 0 {
			name = c.incoming.Domains[0]
		}
		if name == "" {
			name = unknownLabel
		}
		choice := keepLabel
		if c.useIncoming {
			choice = useLabel
		}
		main := name + "  " + conflictLabel + ": " + choice
		domains := c.incoming.Domains
		secondary := ""
		if len(domains) > 0 {
			shown := domains
			if len(shown) > 3 {
				shown = shown[:3]
			}
			secondary = strings.Join(shown, ", ")
			if len(domains) > 3 {
				secondary += ", ..."
			}
		}
		fmt.Fprintf(&sig, "%s|%t|%s|", main, c.useIncoming, secondary)
		rows = append(rows, ListRow{Main: main, Secondary: secondary})
	}
	return title, header, sig.String(), rows
}

func profileSuccessKey(mode string) string {
	switch mode {
	case "rename":
		return "profiles.renamed"
	case "duplicate":
		return "profiles.duplicated"
	default:
		return "profiles.created"
	}
}

func profileTitleKey(mode string) string {
	switch mode {
	case "rename":
		return "profiles.rename_title"
	case "duplicate":
		return "profiles.duplicate_title"
	default:
		return "profiles.create_title"
	}
}

// confirmProfileSwitch is the single-level confirmation required by the
// WebView before stopping the proxy and dropping active connections.
func confirmProfileSwitch(m *profPageModel, h Host, name string) {
	if !m.canStart() {
		return
	}
	h.ShowPicker(h.T("profiles.switch_confirm_title"), []Option{
		{Label: h.T("common.cancel"), Hint: h.T("profiles.switch_confirm_desc", map[string]any{"name": name})},
		{
			Label: h.T("profiles.switch"),
			Hint:  h.T("profiles.switch_confirm_desc", map[string]any{"name": name}),
			OnSelect: func() {
				m.runBusy(h, "profiles.action_failed", func() (string, string, error) {
					if err := h.App().SwitchProfile(name); err != nil {
						return "", "", err
					}
					return h.T("profiles.switched"), name, nil
				})
			},
		},
	})
}

func confirmProfileDelete(m *profPageModel, h Host, name string) {
	if !m.canStart() {
		return
	}
	h.ShowPicker(h.T("profiles.delete_confirm_title"), []Option{
		{Label: h.T("common.cancel"), Hint: h.T("profiles.delete_confirm_desc", map[string]any{"name": name})},
		{
			Label: h.T("common.delete"),
			Hint:  h.T("profiles.delete_confirm_desc", map[string]any{"name": name}),
			OnSelect: func() {
				m.runBusy(h, "profiles.action_failed", func() (string, string, error) {
					if err := h.App().DeleteProfile(name); err != nil {
						return "", "", err
					}
					return h.T("profiles.deleted"), name, nil
				})
			},
		},
	})
}

func showProfileNameForm(m *profPageModel, h Host, mode, source string) {
	if !m.canStart() {
		return
	}
	initial := ""
	if mode != "create" {
		initial = source
	}
	h.ShowForm(h.T(profileTitleKey(mode)), []Field{
		{Key: "name", Label: h.T("profiles.name_label"), Initial: initial},
	}, func(values map[string]string) {
		name := strings.TrimSpace(values["name"])
		if name == "" {
			return
		}
		m.runBusy(h, "profiles.action_failed", func() (string, string, error) {
			var err error
			switch mode {
			case "rename":
				err = h.App().RenameProfile(source, name)
			case "duplicate":
				err = h.App().DuplicateProfile(source, name)
			default:
				_, err = h.App().CreateProfile(name)
			}
			if err != nil {
				return "", "", err
			}
			return h.T(profileSuccessKey(mode)), name, nil
		})
	})
}

func showProfileImportForm(m *profPageModel, h Host) {
	if !m.canStart() {
		return
	}
	h.ShowForm(h.T("profiles.import"), []Field{
		{Key: "path", Label: h.T("profiles.import")},
	}, func(values map[string]string) {
		path := strings.TrimSpace(values["path"])
		if path == "" {
			return
		}
		m.runBusy(h, "profiles.import_invalid", func() (string, string, error) {
			data, err := os.ReadFile(path)
			if err != nil {
				return "", "", err
			}
			res, err := h.App().ImportProfile(string(data))
			if err != nil {
				return "", "", err
			}
			if len(res.Warnings) > 0 {
				return h.T("profiles.imported_with_warnings"), strings.Join(res.Warnings, "; "), nil
			}
			return h.T("profiles.imported"), res.Name, nil
		})
	})
}

func showRulesImportPathForm(m *profPageModel, h Host) {
	if !m.canStart() {
		return
	}
	h.Log(h.T("rules.import_profile_hint"))
	h.ShowForm(h.T("rules.import_rules"), []Field{
		{Key: "path", Label: h.T("rules.import_rules")},
	}, func(values map[string]string) {
		path := strings.TrimSpace(values["path"])
		if path == "" {
			return
		}
		m.mu.Lock()
		if m.busy {
			m.mu.Unlock()
			return
		}
		m.busy = true
		m.busySeq++
		seq := m.busySeq
		m.mu.Unlock()
		h.Refresh()
		go func() {
			defer func() {
				m.mu.Lock()
				if seq == m.busySeq {
					m.busy = false
				}
				m.mu.Unlock()
				h.Refresh()
			}()
			data, err := os.ReadFile(path)
			if err == nil {
				_, err = parseMergeRules(string(data))
			}
			if err != nil {
				h.Log(h.T("rules.merge_invalid"))
				h.Log(err.Error())
				return
			}
			base := strings.TrimSuffix(filepath.Base(path), ".json")
			base = strings.TrimSuffix(base, ".JSON")
			if base == "" {
				base = "imported"
			}
			runes := []rune(base)
			if len(runes) > 64 {
				base = string(runes[:64])
			}
			content := string(data)
			m.setModal(func(h Host) {
				h.ShowForm(h.T("rules.import_confirm"), []Field{
					{Key: "name", Label: h.T("rules.import_profile_name"), Initial: base, Placeholder: h.T("rules.import_profile_hint")},
				}, func(values map[string]string) {
					name := strings.TrimSpace(values["name"])
					if name == "" {
						return
					}
					m.runBusy(h, "rules.import_failed", func() (string, string, error) {
						if _, err := h.App().ImportRulesAsProfile(name, content); err != nil {
							return "", "", err
						}
						return h.T("rules.import_success", map[string]any{"name": name}),
							h.T("rules.import_success_hint"), nil
					})
				})
			})
		}()
	})
}

type mergeRule struct {
	group proxy.SiteGroup
	key   string
}

type mergeConflict struct {
	current     proxy.SiteGroup
	incoming    proxy.SiteGroup
	useIncoming bool
}

func mergeKeyFromFields(mode string, domains []string) string {
	seen := make(map[string]struct{}, len(domains))
	out := make([]string, 0, len(domains))
	for _, d := range domains {
		n := strings.ToLower(strings.TrimSpace(d))
		if n == "" {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	if len(out) == 0 {
		return ""
	}
	sort.Strings(out)
	return strings.ToLower(strings.TrimSpace(mode)) + "|" + strings.Join(out, ",")
}

// appendMergeGroup mirrors the WebView: site_groups keep their mode/enabled
// fields as exported, while rule sections default the mode and enable them.
func appendMergeGroup(out []mergeRule, group proxy.SiteGroup, forcedMode string) []mergeRule {
	group.Mode = strings.ToLower(strings.TrimSpace(group.Mode))
	if group.Mode == "" && forcedMode != "" {
		group.Mode = strings.ToLower(strings.TrimSpace(forcedMode))
	}
	if forcedMode != "" {
		group.Enabled = true
	}
	key := mergeKeyFromFields(group.Mode, group.Domains)
	if key == "" {
		return out
	}
	return append(out, mergeRule{group: group, key: key})
}

func decodeMergeSection(raw json.RawMessage) ([]proxy.SiteGroup, error) {
	text := strings.TrimSpace(string(raw))
	if strings.HasPrefix(text, "\"") {
		var nested string
		if err := json.Unmarshal(raw, &nested); err != nil {
			return nil, err
		}
		text = nested
	}
	var cfg struct {
		Type  string            `json:"type"`
		Rules []proxy.SiteGroup `json:"rules"`
	}
	if err := json.Unmarshal([]byte(text), &cfg); err != nil {
		return nil, err
	}
	return cfg.Rules, nil
}

// parseMergeRules reads the rule formats accepted by the WebView: site_groups,
// mitm/transparent sections (nested or escaped JSON), and a single rules file.
func parseMergeRules(content string) ([]mergeRule, error) {
	var wrapper map[string]json.RawMessage
	if err := json.Unmarshal([]byte(content), &wrapper); err != nil || wrapper == nil {
		return nil, fmt.Errorf("invalid config")
	}
	var out []mergeRule
	if raw, ok := wrapper["site_groups"]; ok && strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
		var groups []proxy.SiteGroup
		if err := json.Unmarshal(raw, &groups); err == nil {
			for _, sg := range groups {
				out = appendMergeGroup(out, sg, "")
			}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("no valid rules")
		}
		return out, nil
	}
	for _, section := range []string{"mitm", "transparent"} {
		raw, ok := wrapper[section]
		if !ok {
			continue
		}
		rules, err := decodeMergeSection(raw)
		if err != nil {
			continue
		}
		for _, rule := range rules {
			out = appendMergeGroup(out, rule, section)
		}
	}
	if len(out) == 0 {
		if raw, ok := wrapper["rules"]; ok {
			var rules []proxy.SiteGroup
			if err := json.Unmarshal(raw, &rules); err == nil {
				for _, rule := range rules {
					out = appendMergeGroup(out, rule, "mitm")
				}
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid rules")
	}
	return out, nil
}

func planMergeRules(h Host, incoming []mergeRule) ([]proxy.SiteGroup, []mergeConflict) {
	byKey := make(map[string]proxy.SiteGroup)
	for _, sg := range h.App().GetSiteGroups() {
		if key := mergeKeyFromFields(sg.Mode, sg.Domains); key != "" {
			byKey[key] = sg
		}
	}
	seen := make(map[string]struct{}, len(incoming))
	var newRules []proxy.SiteGroup
	var conflicts []mergeConflict
	for _, r := range incoming {
		if _, ok := seen[r.key]; ok {
			continue
		}
		seen[r.key] = struct{}{}
		if cur, ok := byKey[r.key]; ok {
			conflicts = append(conflicts, mergeConflict{current: cur, incoming: r.group})
		} else {
			newRules = append(newRules, r.group)
		}
	}
	return newRules, conflicts
}

// commitMerge runs off the UI thread and applies the selected groups through
// the same App APIs as the WebView: AddSiteGroup for new groups and
// UpdateSiteGroup with the existing ID for replacements.
func (m *profPageModel) commitMerge(h Host, newRules []proxy.SiteGroup, conflicts []mergeConflict, clearDraft bool) {
	defer func() {
		m.mu.Lock()
		m.merging = false
		if clearDraft {
			m.merge = nil
		}
		m.mu.Unlock()
		h.Refresh()
	}()
	app := h.App()
	added := 0
	for _, g := range newRules {
		if err := app.AddSiteGroup(g); err != nil {
			h.Log(h.T("rules.merge_failed"))
			h.Log(err.Error())
			return
		}
		added++
	}
	replaced := 0
	for _, c := range conflicts {
		if !c.useIncoming {
			continue
		}
		g := c.incoming
		g.ID = c.current.ID
		if err := app.UpdateSiteGroup(g); err != nil {
			h.Log(h.T("rules.merge_failed"))
			h.Log(err.Error())
			return
		}
		replaced++
	}
	if added+replaced == 0 {
		h.Log(h.T("rules.merge_nothing"))
		return
	}
	h.Log(h.T("rules.merge_summary", map[string]any{
		"added":    fmt.Sprintf("%d", added),
		"replaced": fmt.Sprintf("%d", replaced),
		"kept":     fmt.Sprintf("%d", len(conflicts)-replaced),
	}))
}

func showMergeConfigForm(m *profPageModel, h Host) {
	if !m.canStart() {
		return
	}
	h.ShowForm(h.T("rules.merge_config"), []Field{
		{Key: "path", Label: h.T("rules.merge_config")},
	}, func(values map[string]string) {
		path := strings.TrimSpace(values["path"])
		if path == "" {
			return
		}
		m.runBusy(h, "rules.merge_invalid", func() (string, string, error) {
			data, err := os.ReadFile(path)
			if err != nil {
				return "", "", err
			}
			incoming, err := parseMergeRules(string(data))
			if err != nil {
				return "", "", err
			}
			newRules, conflicts := planMergeRules(h, incoming)
			if len(newRules) == 0 && len(conflicts) == 0 {
				return h.T("rules.merge_nothing"), "", nil
			}
			preview := h.T("rules.merge_summary_preview", map[string]any{
				"added":     fmt.Sprintf("%d", len(newRules)),
				"conflicts": fmt.Sprintf("%d", len(conflicts)),
			})
			if len(conflicts) == 0 {
				m.mu.Lock()
				m.merging = true
				m.mu.Unlock()
				m.commitMerge(h, newRules, nil, true)
				return "", "", nil
			}
			m.mu.Lock()
			m.merge = &profMergeDraft{preview: preview, newRules: newRules, conflicts: conflicts}
			m.mu.Unlock()
			return preview, "", nil
		})
	})
}

func showProfileExportForm(m *profPageModel, h Host, name string) {
	if !m.canStart() {
		return
	}
	defPath := name + ".json"
	h.ShowForm(h.T("profiles.export"), []Field{
		{Key: "path", Label: h.T("profiles.export"), Initial: defPath},
	}, func(values map[string]string) {
		dest := strings.TrimSpace(values["path"])
		if dest == "" {
			return
		}
		m.runBusy(h, "profiles.action_failed", func() (string, string, error) {
			path, err := exportProfileToFile(name, dest)
			if err != nil {
				return "", "", err
			}
			return h.T("profiles.exported"), path, nil
		})
	})
}

// exportProfileToFile writes the portable profile bundle to dest. The desktop
// ExportProfile method relies on a Wails native save dialog, so the TUI asks
// for a destination path in a form and serializes the same bundle itself.
func exportProfileToFile(name, dest string) (string, error) {
	dir := common.UserConfigPath(filepath.Join("profiles", name))
	settings, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		return "", err
	}
	rules, err := os.ReadFile(filepath.Join(dir, "rules.json"))
	if err != nil {
		return "", err
	}
	bundle := struct {
		Format     string          `json:"format"`
		Version    int             `json:"version"`
		Name       string          `json:"name"`
		ExportedAt string          `json:"exported_at"`
		Settings   json.RawMessage `json:"settings"`
		Rules      json.RawMessage `json:"rules"`
	}{
		Format:     "snishaper-profile",
		Version:    1,
		Name:       name,
		ExportedAt: time.Now().Format(time.RFC3339),
		Settings:   json.RawMessage(settings),
		Rules:      json.RawMessage(rules),
	}
	data, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(dest, data, 0644); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dest)
	if err != nil {
		return dest, nil
	}
	return abs, nil
}
