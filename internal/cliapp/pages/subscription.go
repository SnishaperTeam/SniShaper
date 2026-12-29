package pages

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rivo/tview"

	"snishaper/app"
)

const subTestConcurrency = 4
const subSearchDebounce = 200 * time.Millisecond

type subNodeResult struct {
	latency int
	status  string // "success", "timeout" or "error"
}

type subListItem struct {
	id        string
	main      string
	secondary string
}

type subNodeItem struct {
	subID     string
	group     string
	name      string
	main      string
	secondary string
	supported bool
}

type subPageModel struct {
	mu           sync.Mutex
	pal          Palette
	activeID     string // subscription currently being viewed/highlighted, mirroring activeId in TSX
	activeGroup  string
	search       string
	searchTimer  *time.Timer
	importing    bool
	addSeq       uint64
	busyID       string
	switching    bool
	switchSeq    uint64
	batchRunning bool
	batchDone    int
	batchTotal   int
	batchCancel  context.CancelFunc
	results      map[string]subNodeResult
	testing      map[string]bool
}

// SubscriptionPage mirrors frontend/src/pages/Subscription.tsx (the subscription
// tab embedded inside SubscriptionProfiles.tsx). It is exported separately from
// Subscriptions so the shell can host it inside its own tab container.
func SubscriptionPage(host Host) *Page {
	m := &subPageModel{
		results: make(map[string]subNodeResult),
		testing: make(map[string]bool),
	}

	header := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	body := tview.NewTextView().SetDynamicColors(true).SetScrollable(true).SetWrap(true)
	body.SetBorder(true).
		SetBorderPadding(0, 0, 1, 1).
		SetTitle(" " + label(host, "subscriptions.title") + " ").
		SetTitleAlign(tview.AlignLeft)
	modeStatus := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	progressView := tview.NewTextView().SetDynamicColors(true).SetWrap(false)

	subList := tview.NewList().
		ShowSecondaryText(true).
		SetHighlightFullLine(true).
		SetUseStyleTags(false, false).
		SetWrapAround(false)
	subList.SetBorder(true).
		SetBorderPadding(0, 0, 1, 1).
		SetTitle(" " + label(host, "subscriptions.my_subscriptions") + " ").
		SetTitleAlign(tview.AlignLeft)

	nodeList := tview.NewList().
		ShowSecondaryText(true).
		SetHighlightFullLine(true).
		SetUseStyleTags(false, false).
		SetWrapAround(false)
	nodeList.SetBorder(true).
		SetBorderPadding(0, 0, 1, 1).
		SetTitle(" " + label(host, "subscriptions.node_selection") + " ").
		SetTitleAlign(tview.AlignLeft)

	// UI-thread snapshots of what was last rendered in each list. Row
	// callbacks capture their own row snapshot; these are only for keyboard
	// actions that operate on the highlighted row.
	var uiSubItems []subListItem
	var uiNodeItems []subNodeItem

	searchInput := tview.NewInputField()
	searchInput.SetPlaceholder(label(host, "subscriptions.search_placeholder"))
	searchInput.SetChangedFunc(func(text string) {
		m.mu.Lock()
		changed := m.search != text
		m.search = text
		immediate := false
		if changed {
			if m.searchTimer != nil {
				m.searchTimer.Stop()
				m.searchTimer = nil
			}
			if strings.TrimSpace(text) == "" {
				immediate = true
			} else {
				m.searchTimer = time.AfterFunc(subSearchDebounce, func() {
					if host != nil {
						host.Refresh()
					}
				})
			}
		}
		m.mu.Unlock()
		if immediate && host != nil {
			host.Refresh()
		}
	})

	// Mode buttons are built by hand so the applied mode can keep an accent
	// highlight while the other buttons come from NewActionBar.
	modeDefaultBtn := tview.NewButton(label(host, "subscriptions.mode_default"))
	modeSubBtn := tview.NewButton(label(host, "subscriptions.mode_subscription"))
	modeBox := tview.NewFlex()
	modeBox.SetBorder(true).
		SetBorderPadding(0, 0, 1, 1).
		SetTitle(" " + label(host, "subscriptions.mode_aria") + " ")
	modeBox.AddItem(modeDefaultBtn, ButtonWidth(label(host, "subscriptions.mode_default")), 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(modeSubBtn, ButtonWidth(label(host, "subscriptions.mode_subscription")), 0, true).
		AddItem(nil, 2, 0, false).
		AddItem(modeStatus, 0, 1, false)

	activateByID := func(h Host, target app.SubscriptionInfo) {
		if h == nil {
			return
		}
		m.mu.Lock()
		if m.switching || m.busyID != "" || target.Active {
			m.mu.Unlock()
			return
		}
		if !target.Builtin && target.NodeCount == 0 {
			m.mu.Unlock()
			h.Log(h.T("subscriptions.no_nodes"))
			return
		}
		m.switching = true
		m.switchSeq++
		seq := m.switchSeq
		m.mu.Unlock()
		go func() {
			h.Refresh()
			err := h.App().ActivateSubscription(target.ID)
			m.mu.Lock()
			stale := seq != m.switchSeq
			if !stale {
				m.switching = false
				if err == nil {
					m.activeID = target.ID
				}
			}
			m.mu.Unlock()
			if stale {
				return
			}
			if err != nil {
				h.Log(h.T("subscriptions.switch_failed"))
				h.Log(err.Error())
			} else if target.Builtin {
				h.Log(h.T("subscriptions.switch_default_success"))
			} else {
				h.Log(h.T("subscriptions.switch_sub_success", map[string]any{"name": target.Name}))
			}
			h.Refresh()
		}()
	}

	openAddForm := func(h Host) {
		if h == nil {
			return
		}
		h.Log(h.T("subscriptions.add_hint"))
		h.ShowForm(h.T("subscriptions.add"), []Field{
			{Key: "name", Label: h.T("subscriptions.name"), Placeholder: h.T("subscriptions.name_placeholder")},
			{Key: "url", Label: h.T("subscriptions.url"), Placeholder: "https://"},
		}, func(values map[string]string) {
			name := strings.TrimSpace(values["name"])
			rawURL := strings.TrimSpace(values["url"])
			if rawURL == "" {
				h.Log(h.T("subscriptions.url_required"))
				return
			}
			m.mu.Lock()
			if m.importing {
				m.mu.Unlock()
				return
			}
			m.importing = true
			m.addSeq++
			seq := m.addSeq
			m.mu.Unlock()
			h.Log(h.T("subscriptions.importing"))
			h.Refresh()
			go func() {
				defer func() {
					m.mu.Lock()
					if seq == m.addSeq {
						m.importing = false
					}
					m.mu.Unlock()
					h.Refresh()
				}()
				h.Log(h.T("subscriptions.import"))
				_, err := h.App().AddSubscription(name, rawURL)
				m.mu.Lock()
				stale := seq != m.addSeq
				m.mu.Unlock()
				if stale {
					return
				}
				if err != nil {
					h.Log(err.Error())
					return
				}
				h.Log(h.T("subscriptions.add_success"))
			}()
		})
	}

	var syncingSubList bool
	viewSub := func(h Host, id string) {
		if id == "" {
			return
		}
		m.mu.Lock()
		if m.activeID == id {
			m.mu.Unlock()
			return
		}
		m.activeID = id
		m.activeGroup = ""
		m.mu.Unlock()
		if h != nil {
			h.Refresh()
		}
	}
	subList.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if syncingSubList || index < 0 || index >= len(uiSubItems) {
			return
		}
		viewSub(host, uiSubItems[index].id)
	})

	highlightedSub := func(h Host) *app.SubscriptionInfo {
		if h == nil || h.App() == nil {
			return nil
		}
		subs := h.App().GetSubscriptions()
		if len(uiSubItems) == 0 {
			return subViewedSnapshot(subs, m)
		}
		idx := subList.GetCurrentItem()
		if idx < 0 || idx >= len(uiSubItems) {
			return nil
		}
		id := uiSubItems[idx].id
		for i := range subs {
			if subs[i].ID == id {
				return &subs[i]
			}
		}
		return nil
	}

	selectNode := func(h Host, n subNodeItem) {
		if h == nil || h.App() == nil || n.subID == "" {
			return
		}
		m.mu.Lock()
		if m.busyID != "" {
			m.mu.Unlock()
			return
		}
		m.busyID = n.subID
		m.mu.Unlock()
		h.Refresh()
		go func() {
			defer func() {
				m.mu.Lock()
				if m.busyID == n.subID {
					m.busyID = ""
				}
				m.mu.Unlock()
				h.Refresh()
			}()
			if !n.supported {
				h.Log(h.T("subscriptions.unsupported"))
				return
			}
			if err := h.App().SelectSubscriptionNode(n.subID, n.group, n.name); err != nil {
				h.Log(err.Error())
				return
			}
			h.Log(h.T("subscriptions.node_selected", map[string]any{"name": n.name}))
		}()
	}

	testNode := func(h Host, n subNodeItem) {
		if h == nil || h.App() == nil || n.subID == "" || n.name == "" {
			return
		}
		key := subResultKey(n.subID, n.name)
		m.mu.Lock()
		if m.testing[key] {
			m.mu.Unlock()
			return
		}
		m.testing[key] = true
		m.mu.Unlock()
		h.Refresh()
		go func() {
			ms, err := h.App().TestSubscriptionNodeByID(n.subID, n.name)
			m.mu.Lock()
			delete(m.testing, key)
			if err == nil {
				m.results[key] = subNodeResult{latency: ms, status: "success"}
			} else if strings.Contains(strings.ToLower(err.Error()), "timeout") {
				m.results[key] = subNodeResult{status: "timeout"}
			} else {
				m.results[key] = subNodeResult{status: "error"}
			}
			m.mu.Unlock()
			if err != nil {
				h.Log(h.T("subscriptions.node_test_failed", map[string]any{"name": n.name}))
				h.Log(err.Error())
			}
			h.Refresh()
		}()
	}

	topActions := []Action{
		{Label: label(host, "subscriptions.add"), Run: func(h Host) { openAddForm(h) }},
	}
	topBar, topButtons := NewActionBar(host, topActions)

	subActions := []Action{
		{Label: label(host, "notices.refresh"), Run: func(h Host) {
			sub := highlightedSub(h)
			if sub == nil || sub.Builtin {
				return
			}
			m.mu.Lock()
			if m.busyID != "" {
				m.mu.Unlock()
				return
			}
			m.busyID = sub.ID
			m.mu.Unlock()
			h.Refresh()
			go func() {
				defer func() {
					m.mu.Lock()
					if m.busyID == sub.ID {
						m.busyID = ""
					}
					m.mu.Unlock()
					h.Refresh()
				}()
				_, err := h.App().UpdateSubscription(sub.ID)
				if err != nil {
					h.Log(err.Error())
					return
				}
				h.Log(h.T("subscriptions.update_success"))
			}()
		}},
		{Label: label(host, "common.delete"), Run: func(h Host) {
			sub := highlightedSub(h)
			if sub == nil || sub.Builtin {
				return
			}
			confirm := h.T("subscriptions.delete_confirm", map[string]any{"name": sub.Name})
			h.ShowPicker(confirm, []Option{
				{Label: h.T("common.cancel")},
				{Label: h.T("common.delete"), Hint: confirm, OnSelect: func() {
					m.mu.Lock()
					if m.busyID != "" {
						m.mu.Unlock()
						return
					}
					m.busyID = sub.ID
					m.mu.Unlock()
					h.Refresh()
					go func() {
						defer func() {
							m.mu.Lock()
							if m.busyID == sub.ID {
								m.busyID = ""
							}
							m.mu.Unlock()
							h.Refresh()
						}()
						err := h.App().DeleteSubscription(sub.ID)
						m.mu.Lock()
						if err == nil {
							if m.activeID == sub.ID {
								m.activeID = ""
							}
							prefix := subResultKey(sub.ID, "")
							for k := range m.results {
								if strings.HasPrefix(k, prefix) {
									delete(m.results, k)
								}
							}
							for k := range m.testing {
								if strings.HasPrefix(k, prefix) {
									delete(m.testing, k)
								}
							}
						}
						m.mu.Unlock()
						if err != nil {
							h.Log(err.Error())
							return
						}
						h.Log(h.T("common.success"))
					}()
				}},
			})
		}},
		{Label: label(host, "subscriptions.activate"), Run: func(h Host) {
			sub := highlightedSub(h)
			if sub == nil || sub.Active {
				return
			}
			activateByID(h, *sub)
		}},
	}
	subBar, subButtons := NewActionBar(host, subActions)

	groupBtn := tview.NewButton(label(host, "subscriptions.node_selection"))
	groupBtn.SetSelectedFunc(func() {
		subs := host.App().GetSubscriptions()
		sub := subViewedSnapshot(subs, m)
		if sub == nil || sub.Builtin || len(sub.Groups) == 0 {
			return
		}
		m.mu.Lock()
		curGroup := m.activeGroup
		m.mu.Unlock()
		options := make([]Option, 0, len(sub.Groups))
		for _, g := range sub.Groups {
			gName := g.Name
			options = append(options, Option{
				Label:    gName,
				Hint:     subGroupSelection(sub, gName, host.T("subscriptions.not_selected")),
				Selected: gName == curGroup,
				OnSelect: func() {
					m.mu.Lock()
					m.activeGroup = gName
					m.mu.Unlock()
				},
			})
		}
		host.ShowPicker(host.T("subscriptions.node_selection"), options)
	})

	checkBtn := tview.NewButton(label(host, "subscriptions.check"))
	checkBtn.SetSelectedFunc(func() {
		idx := nodeList.GetCurrentItem()
		if idx < 0 || idx >= len(uiNodeItems) {
			return
		}
		testNode(host, uiNodeItems[idx])
	})

	startBatch := func(h Host, scope string) {
		if h == nil {
			return
		}
		subs := h.App().GetSubscriptions()
		sub := subViewedSnapshot(subs, m)
		if sub == nil || sub.Builtin {
			return
		}
		pool := subTestPool(sub, scope, func() string { m.mu.Lock(); defer m.mu.Unlock(); return m.activeGroup }())
		if len(pool) == 0 {
			return
		}
		m.mu.Lock()
		if m.batchRunning {
			m.mu.Unlock()
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		m.batchRunning = true
		m.batchDone = 0
		m.batchTotal = len(pool)
		m.batchCancel = cancel
		m.mu.Unlock()

		go func() {
			var next int64
			var wg sync.WaitGroup
			for w := 0; w < subTestConcurrency && w < len(pool); w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for {
						if ctx.Err() != nil {
							return
						}
						idx := int(atomic.AddInt64(&next, 1)) - 1
						if idx >= len(pool) {
							return
						}
						nodeName := pool[idx].Name
						key := subResultKey(sub.ID, nodeName)
						m.mu.Lock()
						m.testing[key] = true
						m.mu.Unlock()

						ms, err := h.App().TestSubscriptionNodeByID(sub.ID, nodeName)

						m.mu.Lock()
						delete(m.testing, key)
						if err == nil {
							m.results[key] = subNodeResult{latency: ms, status: "success"}
						} else if strings.Contains(strings.ToLower(err.Error()), "timeout") {
							m.results[key] = subNodeResult{status: "timeout"}
						} else {
							m.results[key] = subNodeResult{status: "error"}
						}
						m.batchDone++
						m.mu.Unlock()
						h.Refresh()
					}
				}()
			}
			wg.Wait()
			cancel()
			m.mu.Lock()
			m.batchRunning = false
			m.batchDone = 0
			m.batchTotal = 0
			m.batchCancel = nil
			m.mu.Unlock()
			h.Refresh()
		}()
		go h.Refresh()
	}

	testGroupBtn := tview.NewButton(label(host, "subscriptions.test_group"))
	testGroupBtn.SetSelectedFunc(func() { startBatch(host, "group") })
	testAllBtn := tview.NewButton(label(host, "subscriptions.test_all"))
	testAllBtn.SetSelectedFunc(func() { startBatch(host, "all") })
	stopTestBtn := tview.NewButton(label(host, "subscriptions.stop_test"))
	stopTestBtn.SetSelectedFunc(func() {
		m.mu.Lock()
		cancel := m.batchCancel
		m.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	})

	nodeBar := tview.NewFlex().
		AddItem(groupBtn, ButtonWidth(label(host, "subscriptions.node_selection")), 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(searchInput, 0, 1, true).
		AddItem(nil, 1, 0, false).
		AddItem(checkBtn, ButtonWidth(label(host, "subscriptions.check")), 0, true)

	testBar := tview.NewFlex().
		AddItem(testGroupBtn, ButtonWidth(label(host, "subscriptions.test_group")), 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(testAllBtn, ButtonWidth(label(host, "subscriptions.test_all")), 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(stopTestBtn, ButtonWidth(label(host, "subscriptions.stop_test")), 0, true).
		AddItem(nil, 2, 0, false).
		AddItem(progressView, 0, 1, false)

	nodeArea := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nodeBar, 1, 0, false).
		AddItem(nodeList, 0, 1, false).
		AddItem(testBar, 1, 0, false)

	modeDefaultBtn.SetSelectedFunc(func() {
		for _, s := range host.App().GetSubscriptions() {
			if s.Builtin {
				activateByID(host, s)
				return
			}
		}
	})
	modeSubBtn.SetSelectedFunc(func() {
		avail := subNonBuiltin(host.App().GetSubscriptions())
		if len(avail) == 0 {
			host.Log(host.T("subscriptions.no_subscriptions"))
			return
		}
		target := avail[0]
		for _, s := range avail {
			if s.Active {
				target = s
				break
			}
		}
		activateByID(host, target)
	})

	view := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(header, 1, 0, false).
		AddItem(topBar, 1, 0, false).
		AddItem(modeBox, 3, 0, false).
		AddItem(subList, 8, 0, true).
		AddItem(subBar, 1, 0, false).
		AddItem(body, 4, 0, false).
		AddItem(nodeArea, 0, 1, false)

	allButtons := append([]*tview.Button{}, topButtons...)
	allButtons = append(allButtons, modeDefaultBtn, modeSubBtn)
	allButtons = append(allButtons, groupBtn, checkBtn)
	allButtons = append(allButtons, subButtons...)
	allButtons = append(allButtons, testGroupBtn, testAllBtn, stopTestBtn)

	var (
		lastBody          string
		lastBodyTitle     string
		lastHeader        string
		lastModeTitle     string
		lastModeStatus    string
		lastSubListTitle  string
		lastNodeListTitle string
		lastProgress      string
		lastSearchPH      string
		lastSubSig        string
		lastNodeSig       string
		lastNodeSubID     string
		lastNodeGroup     string
		nodeAreaAttached  = true
	)

	page := &Page{
		Key:      "sub",
		TitleKey: "subscriptions.title",
		Title:    label(host, "subscriptions.title"),
		View:     view,
		Focus: []tview.Primitive{
			subList,
			topButtons[0],
			modeDefaultBtn, modeSubBtn,
			subButtons[0], subButtons[1], subButtons[2],
			body,
			groupBtn, searchInput, checkBtn,
			nodeList,
			testGroupBtn, testAllBtn, stopTestBtn,
		},
	}

	page.Refresh = func(h Host) State {
		m.mu.Lock()
		pal := m.pal
		m.mu.Unlock()
		if h == nil || h.App() == nil {
			return State{Apply: func() {}}
		}
		subs := h.App().GetSubscriptions()

		m.mu.Lock()
		viewed := subSyncViewedLocked(m, subs)
		groupName := m.activeGroup
		query := m.search
		switching := m.switching
		busy := m.busyID != ""
		batchRunning := m.batchRunning
		batchDone := m.batchDone
		batchTotal := m.batchTotal
		results := make(map[string]subNodeResult, len(m.results))
		for k, v := range m.results {
			results[k] = v
		}
		testing := make(map[string]bool, len(m.testing))
		for k, v := range m.testing {
			testing[k] = v
		}
		m.mu.Unlock()

		appliedSub := subApplied(subs)
		appliedIsDefault := appliedSub == nil || appliedSub.Builtin
		var builtinSub *app.SubscriptionInfo
		var modeSubTarget *app.SubscriptionInfo
		for i := range subs {
			if subs[i].Builtin {
				if builtinSub == nil {
					builtinSub = &subs[i]
				}
				continue
			}
			if subs[i].Active || modeSubTarget == nil {
				modeSubTarget = &subs[i]
			}
		}

		headerText := pal.AccentBold() + tview.Escape(h.T("subscriptions.title")) + "[-:-:-]"
		modeTitle := " " + h.T("subscriptions.mode_aria") + " "
		subListTitle := " " + h.T("subscriptions.my_subscriptions") + " "
		nodeListTitle := " " + h.T("subscriptions.node_selection") + " "

		modeStatusText := ""
		switch {
		case switching:
			modeStatusText = pal.AccentTag() + tview.Escape(h.T("subscriptions.mode_switching")) + "[-:-:-]"
		case appliedIsDefault:
			modeStatusText = pal.MutedTag() + tview.Escape(h.T("subscriptions.rules_source_default")) + "[-:-:-]"
		default:
			modeStatusText = pal.MutedTag() + tview.Escape(h.T("subscriptions.rules_source_sub", map[string]any{"name": appliedSub.Name})) + "[-:-:-]"
		}

		subItems := make([]subListItem, 0, len(subs))
		for _, s := range subs {
			parts := make([]string, 0, 5)
			if s.Active {
				parts = append(parts, h.T("profiles.active"))
			}
			if s.Builtin {
				parts = append(parts, h.T("subscriptions.builtin_badge"))
			} else {
				parts = append(parts, h.T("subscriptions.node_count", map[string]any{"count": s.NodeCount}))
			}
			if s.Total > 0 {
				left := s.Left
				if left < 0 {
					left = 0
				}
				parts = append(parts, h.T("subscriptions.remaining")+" "+FormatBytes(left)+"/"+FormatBytes(s.Total))
			}
			if s.ExpireTime > 0 {
				parts = append(parts, h.T("subscriptions.expires", map[string]any{
					"date": time.Unix(s.ExpireTime, 0).Format("2006-01-02"),
				}))
			}
			if s.Error != "" {
				parts = append(parts, s.Error)
			}
			subItems = append(subItems, subListItem{id: s.ID, main: s.Name, secondary: strings.Join(parts, "  ")})
		}

		nodeItems := make([]subNodeItem, 0)
		var selectedName string
		var bodyTitle string
		showNodeSection := viewed != nil && !viewed.Builtin
		if viewed != nil {
			bodyTitle = " " + viewed.Name + " "
			selectedName = subGroupSelection(viewed, groupName, "")
			if showNodeSection {
				for _, n := range subVisibleNodes(viewed, groupName, query) {
					main := n.Name
					if n.Name == selectedName {
						main += "  " + h.T("profiles.active")
					}
					secondary := subNodeSecondary(h, viewed.ID, n, results, testing)
					nodeItems = append(nodeItems, subNodeItem{
						subID: viewed.ID, group: groupName, name: n.Name,
						main: main, secondary: secondary, supported: n.Supported,
					})
				}
			}
		} else {
			bodyTitle = " " + h.T("subscriptions.title") + " "
		}

		updateEnabled := viewed != nil && !viewed.Builtin && !busy
		deleteEnabled := updateEnabled
		activateEnabled := viewed != nil && !viewed.Active && !switching && !busy && (viewed.Builtin || viewed.NodeCount > 0)
		modeDefaultEnabled := !switching && !busy && builtinSub != nil
		modeSubEnabled := !switching && !busy && modeSubTarget != nil && modeSubTarget.NodeCount > 0
		groupEnabled := showNodeSection && len(viewed.Groups) > 0
		checkEnabled := showNodeSection && !batchRunning && len(nodeItems) > 0
		testGroupEnabled := showNodeSection && !batchRunning && len(nodeItems) > 0
		testAllEnabled := showNodeSection && !batchRunning && len(viewed.Nodes) > 0
		stopEnabled := showNodeSection && batchRunning

		activateLabel := h.T("subscriptions.activate")
		if viewed != nil && viewed.Builtin {
			activateLabel = h.T("subscriptions.activate_default")
		}
		if switching {
			activateLabel = h.T("subscriptions.mode_switching")
		}
		subLabels := []string{
			h.T("notices.refresh"),
			h.T("common.delete"),
			activateLabel,
		}
		buttonLabels := []string{
			h.T("subscriptions.add"),
			h.T("subscriptions.mode_default"),
			h.T("subscriptions.mode_subscription"),
			h.T("subscriptions.check"),
			h.T("subscriptions.test_group"),
			h.T("subscriptions.test_all"),
			h.T("subscriptions.stop_test"),
		}

		focus := []tview.Primitive{subList, topButtons[0]}
		if modeDefaultEnabled {
			focus = append(focus, modeDefaultBtn)
		}
		if modeSubEnabled {
			focus = append(focus, modeSubBtn)
		}
		if updateEnabled {
			focus = append(focus, subButtons[0])
		}
		if deleteEnabled {
			focus = append(focus, subButtons[1])
		}
		if activateEnabled {
			focus = append(focus, subButtons[2])
		}
		focus = append(focus, body)
		if showNodeSection {
			if groupEnabled {
				focus = append(focus, groupBtn)
			}
			focus = append(focus, searchInput)
			if checkEnabled {
				focus = append(focus, checkBtn)
			}
			focus = append(focus, nodeList)
			if testGroupEnabled {
				focus = append(focus, testGroupBtn)
			}
			if testAllEnabled {
				focus = append(focus, testAllBtn)
			}
			if stopEnabled {
				focus = append(focus, stopTestBtn)
			}
		}

		groupLabel := h.T("subscriptions.node_selection")
		if groupName != "" {
			groupLabel = groupName
		}

		progressText := ""
		if batchRunning {
			progressText = pal.AccentTag() + tview.Escape(h.T("subscriptions.test_progress", map[string]any{
				"done": batchDone, "total": batchTotal,
			})) + "[-:-:-]"
		}

		const barWidth = 20
		var b strings.Builder
		if viewed == nil {
			fmt.Fprintf(&b, "  %s%s[-:-:-]\n", pal.MutedTag(), tview.Escape(h.T("subscriptions.no_subscriptions")))
		} else {
			if viewed.Error != "" {
				fmt.Fprintf(&b, "  %s%s[-:-:-]\n", pal.BadTag(), tview.Escape(viewed.Error))
			}
			if viewed.Total > 0 {
				left := viewed.Left
				if left < 0 {
					left = 0
				}
				used := viewed.Upload + viewed.Download
				pct := used * 100 / viewed.Total
				if pct > 100 {
					pct = 100
				}
				barTag := pal.AccentTag()
				if pct > 90 {
					barTag = pal.BadTag()
				} else if pct > 70 {
					barTag = pal.WarnTag()
				}
				filled := int(pct * barWidth / 100)
				fmt.Fprintf(&b, "    %s%s[-:-:-]  %s / %s (%d%%)\n",
					pal.AccentBold(), tview.Escape(h.T("subscriptions.remaining")),
					tview.Escape(FormatBytes(left)), tview.Escape(FormatBytes(viewed.Total)), pct)
				fmt.Fprintf(&b, "    %s%s%s[-:-:-]\n", barTag,
					strings.Repeat("#", filled), strings.Repeat("-", barWidth-filled))
				fmt.Fprintf(&b, "    %s%s[-:-:-]\n", pal.MutedTag(),
					tview.Escape(h.T("subscriptions.used", map[string]any{"used": FormatBytes(used)})))
			}
			if viewed.ExpireTime > 0 {
				fmt.Fprintf(&b, "    %s%s[-:-:-]\n", pal.MutedTag(), tview.Escape(h.T("subscriptions.expires", map[string]any{
					"date": time.Unix(viewed.ExpireTime, 0).Format("2006-01-02"),
				})))
			}
			if viewed.Builtin && appliedIsDefault {
				fmt.Fprintf(&b, "  %s%s[-:-:-]\n", pal.OKTag(), tview.Escape(h.T("subscriptions.default_rules_active")))
				fmt.Fprintf(&b, "  %s%s[-:-:-]\n", pal.MutedTag(), tview.Escape(h.T("subscriptions.default_rules_desc")))
			}
			if !viewed.Builtin && len(viewed.Groups) > 0 {
				fmt.Fprintf(&b, "  %s%s[-:-:-]\n", pal.MutedTag(), tview.Escape(h.T("subscriptions.current_selection", map[string]any{
					"name": subGroupSelection(viewed, groupName, h.T("subscriptions.not_selected")),
				})))
			}
		}
		bodyText := b.String()
		searchPH := h.T("subscriptions.search_placeholder")
		noNodesLabel := h.T("subscriptions.no_nodes")
		viewedID := ""
		if viewed != nil {
			viewedID = viewed.ID
		}
		palSig := fmt.Sprintf("%d|%d|", pal.BG.Hex(), pal.Panel.Hex())
		subSig := palSig + viewedID + "\x00" + subItemsSig(subItems)
		nodeSig := palSig + noNodesLabel + "\x00" + viewedID + "\x00" + groupName + "\x00" + query + "\x00" + selectedName + "\x00" + nodeItemsSig(nodeItems)

		return State{Focus: focus, Apply: func() {
			if showNodeSection && !nodeAreaAttached {
				view.AddItem(nodeArea, 0, 1, false)
				nodeAreaAttached = true
			} else if !showNodeSection && nodeAreaAttached {
				view.RemoveItem(nodeArea)
				nodeAreaAttached = false
			}
			if headerText != lastHeader {
				header.SetText(headerText)
				lastHeader = headerText
			}
			if modeTitle != lastModeTitle {
				modeBox.SetTitle(modeTitle)
				lastModeTitle = modeTitle
			}
			if subListTitle != lastSubListTitle {
				subList.SetTitle(subListTitle)
				lastSubListTitle = subListTitle
			}
			if nodeListTitle != lastNodeListTitle {
				nodeList.SetTitle(nodeListTitle)
				lastNodeListTitle = nodeListTitle
			}
			if modeStatusText != lastModeStatus {
				modeStatus.SetText(modeStatusText)
				lastModeStatus = modeStatusText
			}
			if subSig != lastSubSig {
				lastSubSig = subSig
				syncingSubList = true
				offItems, offHoriz := subList.GetOffset()
				subList.Clear()
				for _, it := range subItems {
					row := it
					subList.AddItem(row.main, row.secondary, 0, func() {
						viewSub(host, row.id)
					})
				}
				uiSubItems = append([]subListItem(nil), subItems...)
				idx := 0
				for i, it := range subItems {
					if it.id == viewedID {
						idx = i
						break
					}
				}
				subList.SetCurrentItem(idx)
				subList.SetOffset(offItems, offHoriz)
				syncingSubList = false
			}
			if nodeSig != lastNodeSig {
				lastNodeSig = nodeSig
				prevIdx := nodeList.GetCurrentItem()
				offItems, offHoriz := nodeList.GetOffset()
				nodeList.Clear()
				for _, it := range nodeItems {
					row := it
					nodeList.AddItem(row.main, row.secondary, 0, func() {
						selectNode(host, row)
					})
				}
				uiNodeItems = append([]subNodeItem(nil), nodeItems...)
				if len(nodeItems) == 0 {
					nodeList.AddItem(noNodesLabel, "", 0, nil)
				}
				idx := 0
				if lastNodeSubID == viewedID && lastNodeGroup == groupName {
					idx = prevIdx
				} else {
					for i, it := range nodeItems {
						if it.name == selectedName {
							idx = i
							break
						}
					}
				}
				if idx >= len(nodeItems) {
					idx = len(nodeItems) - 1
				}
				if idx < 0 {
					idx = 0
				}
				nodeList.SetCurrentItem(idx)
				nodeList.SetOffset(offItems, offHoriz)
				lastNodeSubID = viewedID
				lastNodeGroup = groupName
			}
			if bodyTitle != lastBodyTitle {
				body.SetTitle(bodyTitle)
				lastBodyTitle = bodyTitle
			}
			if bodyText != lastBody {
				lastBody = bodyText
				row, col := body.GetScrollOffset()
				body.SetText(bodyText)
				body.ScrollTo(row, col)
			}
			SetButtonLabel(topButtons[0], buttonLabels[0])
			topBar.ResizeItem(topButtons[0], ButtonWidth(buttonLabels[0]), 0)
			for i, text := range subLabels {
				SetButtonLabel(subButtons[i], text)
				subBar.ResizeItem(subButtons[i], ButtonWidth(text), 0)
			}
			SetButtonLabel(modeDefaultBtn, buttonLabels[1])
			modeBox.ResizeItem(modeDefaultBtn, ButtonWidth(buttonLabels[1]), 0)
			SetButtonLabel(modeSubBtn, buttonLabels[2])
			modeBox.ResizeItem(modeSubBtn, ButtonWidth(buttonLabels[2]), 0)
			SetButtonLabel(groupBtn, groupLabel)
			nodeBar.ResizeItem(groupBtn, ButtonWidth(groupLabel), 0)
			SetButtonLabel(checkBtn, buttonLabels[3])
			nodeBar.ResizeItem(checkBtn, ButtonWidth(buttonLabels[3]), 0)
			SetButtonLabel(testGroupBtn, buttonLabels[4])
			testBar.ResizeItem(testGroupBtn, ButtonWidth(buttonLabels[4]), 0)
			SetButtonLabel(testAllBtn, buttonLabels[5])
			testBar.ResizeItem(testAllBtn, ButtonWidth(buttonLabels[5]), 0)
			SetButtonLabel(stopTestBtn, buttonLabels[6])
			testBar.ResizeItem(stopTestBtn, ButtonWidth(buttonLabels[6]), 0)

			normal, active := ButtonStyles(pal)
			disabledStyle := normal.Background(pal.Bar).Foreground(pal.Muted)
			for _, b := range allButtons {
				b.SetDisabledStyle(disabledStyle)
			}
			setEnabled := func(b *tview.Button, enabled bool) {
				b.SetDisabled(!enabled)
				SetButtonTheme(b, pal, enabled)
			}
			setEnabled(topButtons[0], true)
			setEnabled(subButtons[0], updateEnabled)
			setEnabled(subButtons[1], deleteEnabled)
			setEnabled(subButtons[2], activateEnabled)
			setEnabled(groupBtn, groupEnabled)
			setEnabled(checkBtn, checkEnabled)
			setEnabled(testGroupBtn, testGroupEnabled)
			setEnabled(testAllBtn, testAllEnabled)
			setEnabled(stopTestBtn, stopEnabled)
			modeDefaultBtn.SetDisabled(!modeDefaultEnabled)
			modeSubBtn.SetDisabled(!modeSubEnabled)
			normalFocus := normal.Bold(true).Underline(true)
			activeFocus := active.Bold(true).Underline(true)
			if appliedIsDefault {
				modeDefaultBtn.SetStyle(active).SetActivatedStyle(activeFocus)
				modeSubBtn.SetStyle(normal).SetActivatedStyle(normalFocus)
			} else {
				modeDefaultBtn.SetStyle(normal).SetActivatedStyle(normalFocus)
				modeSubBtn.SetStyle(active).SetActivatedStyle(activeFocus)
			}
			if progressText != lastProgress {
				progressView.SetText(progressText)
				lastProgress = progressText
			}
			if searchPH != lastSearchPH {
				searchInput.SetPlaceholder(searchPH)
				lastSearchPH = searchPH
			}
		}}
	}

	page.Theme = func(p Palette) {
		m.mu.Lock()
		m.pal = p
		m.mu.Unlock()
		header.SetTextColor(p.Text).
			SetBackgroundColor(p.BG)
		body.SetTextColor(p.Text).
			SetBackgroundColor(p.Panel).
			SetBorderColor(p.Border).
			SetTitleColor(p.Text)
		modeStatus.SetTextColor(p.Text).SetBackgroundColor(p.Panel)
		progressView.SetTextColor(p.Text).SetBackgroundColor(p.BG)
		modeBox.SetBackgroundColor(p.Panel).SetBorderColor(p.Border).SetTitleColor(p.Text)
		for _, l := range []*tview.List{subList, nodeList} {
			l.SetBackgroundColor(p.Panel)
			l.SetBorderColor(p.Border)
			l.SetTitleColor(p.Text)
			l.SetMainTextColor(p.Text).
				SetSecondaryTextColor(p.Muted).
				SetSelectedTextColor(p.AccentText).
				SetSelectedBackgroundColor(p.Accent)
		}
		view.SetBackgroundColor(p.BG)
		for _, box := range []*tview.Flex{topBar, subBar, nodeBar, testBar, nodeArea} {
			box.SetBackgroundColor(p.BG)
		}
		searchInput.SetFieldBackgroundColor(p.Panel).
			SetFieldTextColor(p.Text).
			SetPlaceholderTextColor(p.Muted).
			SetBackgroundColor(p.BG)
		normal, _ := ButtonStyles(p)
		disabled := normal.Background(p.Bar).Foreground(p.Muted)
		for _, b := range allButtons {
			b.SetDisabledStyle(disabled)
		}
		ThemeButtons(p, allButtons)
	}
	return page
}

func subNonBuiltin(subs []app.SubscriptionInfo) []app.SubscriptionInfo {
	out := make([]app.SubscriptionInfo, 0, len(subs))
	for _, s := range subs {
		if !s.Builtin {
			out = append(out, s)
		}
	}
	return out
}

func subApplied(subs []app.SubscriptionInfo) *app.SubscriptionInfo {
	for i := range subs {
		if subs[i].Active {
			return &subs[i]
		}
	}
	return nil
}

// subSyncViewedLocked reconciles the viewed subscription and active group with
// the freshly fetched list. Caller must hold m.mu.
func subSyncViewedLocked(m *subPageModel, subs []app.SubscriptionInfo) *app.SubscriptionInfo {
	var viewed *app.SubscriptionInfo
	for i := range subs {
		if subs[i].ID == m.activeID {
			viewed = &subs[i]
			break
		}
	}
	if viewed == nil {
		for i := range subs {
			if subs[i].Active {
				viewed = &subs[i]
				break
			}
		}
	}
	if viewed == nil && len(subs) > 0 {
		viewed = &subs[0]
	}
	if viewed == nil {
		m.activeID = ""
		m.activeGroup = ""
		return nil
	}
	m.activeID = viewed.ID
	if viewed.Builtin || len(viewed.Groups) == 0 {
		m.activeGroup = ""
		return viewed
	}
	for _, g := range viewed.Groups {
		if g.Name == m.activeGroup {
			return viewed
		}
	}
	m.activeGroup = viewed.Groups[0].Name
	return viewed
}

func subViewedSnapshot(subs []app.SubscriptionInfo, m *subPageModel) *app.SubscriptionInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return subSyncViewedLocked(m, subs)
}

func subGroupSelection(sub *app.SubscriptionInfo, groupName, fallback string) string {
	if sub.Selection != nil {
		if v := sub.Selection[groupName]; v != "" {
			return v
		}
	}
	for _, g := range sub.Groups {
		if g.Name == groupName && g.Selected != "" {
			return g.Selected
		}
	}
	return fallback
}

func subVisibleNodes(sub *app.SubscriptionInfo, groupName, query string) []app.SubscriptionNodeInfo {
	if sub == nil || len(sub.Nodes) == 0 {
		return nil
	}
	byName := make(map[string]app.SubscriptionNodeInfo, len(sub.Nodes))
	for _, n := range sub.Nodes {
		byName[n.Name] = n
	}
	var groupFound bool
	var members []string
	for _, g := range sub.Groups {
		if g.Name == groupName {
			groupFound = true
			members = g.Members
			break
		}
	}
	var all []app.SubscriptionNodeInfo
	if groupFound {
		inMembers := make(map[string]bool, len(members))
		for _, name := range members {
			inMembers[name] = true
			if n, ok := byName[name]; ok {
				all = append(all, n)
			}
		}
		for _, n := range sub.Nodes {
			if !inMembers[n.Name] {
				all = append(all, n)
			}
		}
	} else {
		all = append(all, sub.Nodes...)
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return all
	}
	out := make([]app.SubscriptionNodeInfo, 0, len(all))
	for _, n := range all {
		if strings.Contains(strings.ToLower(n.Name), q) || strings.Contains(strings.ToLower(n.Server), q) {
			out = append(out, n)
		}
	}
	return out
}

func subTestPool(sub *app.SubscriptionInfo, scope, groupName string) []app.SubscriptionNodeInfo {
	if sub == nil {
		return nil
	}
	if scope == "group" {
		if sub.Builtin {
			return nil
		}
		for _, g := range sub.Groups {
			if g.Name == groupName {
				byName := make(map[string]app.SubscriptionNodeInfo, len(sub.Nodes))
				for _, n := range sub.Nodes {
					byName[n.Name] = n
				}
				pool := make([]app.SubscriptionNodeInfo, 0, len(g.Members))
				for _, member := range g.Members {
					if n, ok := byName[member]; ok {
						pool = append(pool, n)
					}
				}
				return pool
			}
		}
	}
	return append([]app.SubscriptionNodeInfo(nil), sub.Nodes...)
}

func subResultKey(subID, node string) string {
	return subID + "//" + node
}

func subNodeSecondary(h Host, subID string, n app.SubscriptionNodeInfo, results map[string]subNodeResult, testing map[string]bool) string {
	parts := []string{n.Type, fmt.Sprintf("%s:%d", n.Server, n.Port)}
	if !n.Supported {
		parts = append(parts, h.T("subscriptions.unsupported"))
	}
	if status := subNodeStatusText(h, subResultKey(subID, n.Name), results, testing); status != "" {
		parts = append(parts, status)
	}
	return strings.Join(parts, "  ")
}

func subNodeStatusText(h Host, key string, results map[string]subNodeResult, testing map[string]bool) string {
	if testing[key] {
		return h.T("subscriptions.testing")
	}
	r, ok := results[key]
	if !ok {
		return ""
	}
	switch r.status {
	case "success":
		return h.T("evolution.delay", map[string]any{"ms": r.latency})
	case "timeout":
		return h.T("common.timeout")
	default:
		return h.T("common.failed")
	}
}

func subItemsSig(items []subListItem) string {
	var b strings.Builder
	for _, it := range items {
		b.WriteString(it.id)
		b.WriteByte(0)
		b.WriteString(it.main)
		b.WriteByte(0)
		b.WriteString(it.secondary)
		b.WriteByte(1)
	}
	return b.String()
}

func nodeItemsSig(items []subNodeItem) string {
	var b strings.Builder
	for _, it := range items {
		b.WriteString(it.subID)
		b.WriteByte(0)
		b.WriteString(it.group)
		b.WriteByte(0)
		b.WriteString(it.name)
		b.WriteByte(0)
		b.WriteString(it.main)
		b.WriteByte(0)
		b.WriteString(it.secondary)
		b.WriteByte(0)
		if it.supported {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
		b.WriteByte(1)
	}
	return b.String()
}
