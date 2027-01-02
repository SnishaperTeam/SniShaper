package pages

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/SnishaperTeam/snishaper-core/proxy"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const (
	routingMaxFlows = 40
	routingFlowTTL  = 15 * time.Second
)

type routingFlow struct {
	id       uint64
	domain   string
	mode     string
	lastSeen time.Time
}

// routingModeStyle mirrors the modeClass / modeDisplay mapping in
// frontend/src/pages/Routing.tsx.
func routingModeStyle(p Palette, mode string) (string, string) {
	upper := strings.ToUpper(mode)
	lower := strings.ToLower(mode)
	switch {
	case strings.Contains(lower, "direct") || strings.Contains(lower, "tcp"):
		return p.MutedTag(), "DIRECT"
	case strings.Contains(lower, "transparent"):
		return p.BadTag(), upper
	case strings.Contains(lower, "mitm") || strings.Contains(lower, "proxy"):
		return p.WarnTag(), upper
	default:
		return p.OKTag(), upper
	}
}

func routingFlowRow(p Palette, f routingFlow) string {
	tag, display := routingModeStyle(p, f.mode)
	return " " + Esc(f.domain) + "  " + tag + Esc(display) + "[-:-:-]"
}

// Routing mirrors frontend/src/pages/Routing.tsx: a focusable traffic flow
// card, a strategy card with staged mode buttons and Save & Apply, and a
// features card.
func Routing(host Host) *Page {
	var mu sync.Mutex
	var pal Palette
	var flows []routingFlow
	var currentFlows []routingFlow
	var stagedMode string
	var stagedDirty bool
	var stagedVersion uint64
	var saving bool
	var gfwBusy bool

	currentPalette := func() Palette {
		mu.Lock()
		defer mu.Unlock()
		return pal
	}

	// mergeFlows keeps the newest 40 observed flows first, deduplicated by
	// connection ID. Closed connections are retained briefly so a flow stays
	// readable after it ends, then expire so the waiting state can return.
	mergeFlows := func(conns []proxy.ConnInfo, now time.Time) []routingFlow {
		mu.Lock()
		defer mu.Unlock()
		seen := make(map[uint64]bool, len(conns))
		next := make([]routingFlow, 0, routingMaxFlows)
		for _, c := range conns {
			if c.ID == 0 {
				continue
			}
			seen[c.ID] = true
			domain := c.Host
			if domain == "" {
				domain = c.DstAddr
			}
			next = append(next, routingFlow{id: c.ID, domain: domain, mode: c.Mode, lastSeen: now})
			if len(next) >= routingMaxFlows {
				break
			}
		}
		for _, f := range flows {
			if len(next) >= routingMaxFlows {
				break
			}
			if seen[f.id] {
				continue
			}
			if now.Sub(f.lastSeen) > routingFlowTTL {
				continue
			}
			next = append(next, f)
		}
		flows = next
		out := make([]routingFlow, len(next))
		copy(out, next)
		return out
	}

	flowList := tview.NewList().
		ShowSecondaryText(false).
		SetHighlightFullLine(true).
		SetWrapAround(false)
	flowList.SetBorder(true).SetTitleAlign(tview.AlignLeft)

	emptyView := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter)
	emptyCard := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(emptyView, 1, 0, false).
		AddItem(nil, 0, 1, false)
	emptyCard.SetBorder(true).SetTitleAlign(tview.AlignLeft)

	// Keep both flow primitives attached and swap the visible page instead of
	// adding/removing them, so focus never lands on a detached primitive.
	flowArea := tview.NewPages()
	flowArea.AddPage("list", flowList, true, false)
	flowArea.AddPage("empty", emptyCard, true, true)

	modeLabel := tview.NewTextView().SetDynamicColors(true).SetWrap(true)
	offBtn := tview.NewButton(label(host, "routing.modes.off"))
	smartBtn := tview.NewButton(label(host, "routing.modes.smart"))
	saveBtn := tview.NewButton(label(host, "routing.save_apply"))
	modeButtons := tview.NewFlex().
		AddItem(offBtn, 0, 1, true).
		AddItem(nil, 1, 0, false).
		AddItem(smartBtn, 0, 1, true)
	statusView := tview.NewTextView().SetDynamicColors(true).SetWrap(true)

	strategyCard := tview.NewFlex().SetDirection(tview.FlexRow)
	strategyCard.SetBorder(true).SetBorderPadding(0, 0, 1, 1).SetTitleAlign(tview.AlignLeft)
	strategyCard.AddItem(modeLabel, 1, 0, false).
		AddItem(modeButtons, 1, 0, false).
		AddItem(statusView, 2, 0, false).
		AddItem(saveBtn, 1, 0, false)

	featuresCard := NewCard(label(host, "routing.features")).SetScrollable(true)

	copySelected := func(h Host) {
		if h == nil {
			return
		}
		mu.Lock()
		snap := append([]routingFlow(nil), currentFlows...)
		mu.Unlock()
		idx := flowList.GetCurrentItem()
		if idx < 0 || idx >= len(snap) {
			h.Log(h.T("common.failed") + ": " + h.T("routing.waiting_traffic"))
			return
		}
		f := snap[idx]
		_, display := routingModeStyle(currentPalette(), f.mode)
		h.Copy(f.domain + " " + display)
		h.Log(h.T("connections.copy_detail") + ": " + h.T("common.success"))
	}

	flowList.SetSelectedFunc(func(int, string, string, rune) {
		copySelected(host)
	})

	stageMode := func(h Host, mode string) {
		if h == nil {
			return
		}
		mu.Lock()
		stagedMode = mode
		stagedDirty = true
		stagedVersion++
		mu.Unlock()
		h.Refresh()
	}
	offBtn.SetSelectedFunc(func() { stageMode(host, "") })
	smartBtn.SetSelectedFunc(func() { stageMode(host, "default") })

	saveBtn.SetSelectedFunc(func() {
		if host == nil {
			return
		}
		a := host.App()
		if a == nil {
			return
		}
		mu.Lock()
		if saving {
			mu.Unlock()
			return
		}
		saving = true
		mode := stagedMode
		dirty := stagedDirty
		version := stagedVersion
		mu.Unlock()
		host.Refresh()
		go func() {
			cfg := a.GetAutoRoutingConfig()
			if dirty {
				cfg.Mode = proxy.AutoRoutingMode(mode)
			}
			err := a.UpdateAutoRoutingConfig(cfg)
			mu.Lock()
			saving = false
			if err == nil && stagedVersion == version {
				stagedMode = string(cfg.Mode)
				stagedDirty = false
			}
			mu.Unlock()
			if err != nil {
				host.Log(host.T("common.failed") + ": " + err.Error())
			} else {
				host.Log(host.T("routing.notifications.saved") + " " + host.T("routing.notifications.saved_desc"))
			}
			host.Refresh()
		}()
	})

	runRefreshGFW := func(h Host) {
		if h == nil {
			return
		}
		a := h.App()
		if a == nil {
			return
		}
		mu.Lock()
		if gfwBusy {
			mu.Unlock()
			return
		}
		gfwBusy = true
		mu.Unlock()
		h.Refresh()
		go func() {
			_, err := a.RefreshGFWList()
			st := a.GetAutoRoutingStatus()
			mu.Lock()
			gfwBusy = false
			mu.Unlock()
			if err != nil {
				h.Log(h.T("common.failed") + ": " + err.Error())
			} else {
				h.Log(h.T("routing.notifications.updated") + " " +
					h.T("routing.notifications.updated_desc", map[string]any{"count": st.DomainCount}))
			}
			h.Refresh()
		}()
	}

	actions := []Action{
		{Label: label(host, "connections.copy_detail"), Width: 24, Run: func(h Host) { copySelected(h) }},
		{Label: label(host, "routing.update_list"), Width: 24, Run: runRefreshGFW},
	}
	bar, buttons := NewActionBar(host, actions)

	lower := tview.NewFlex().
		AddItem(strategyCard, 0, 1, false).
		AddItem(nil, 1, 0, false).
		AddItem(featuresCard, 0, 1, false)
	view := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(flowArea, 0, 1, true).
		AddItem(nil, 1, 0, false).
		AddItem(lower, 0, 1, false).
		AddItem(bar, 1, 0, false)

	// The focus chain is stable: every primitive stays attached for the
	// lifetime of the page, including the hidden flow list in the empty state.
	focusFor := func() []tview.Primitive {
		chain := []tview.Primitive{flowList, offBtn, smartBtn, saveBtn, featuresCard}
		return append(chain, buttonsToPrimitives(buttons)...)
	}

	var lastSig string
	var lastEmpty = true

	page := &Page{
		Key:      "routing",
		Title:    label(host, "routing.title"),
		TitleKey: "routing.title",
		View:     view,
		Focus:    focusFor(),
	}
	page.Refresh = func(h Host) State {
		if h == nil {
			return State{}
		}
		var (
			cfg    proxy.AutoRoutingConfig
			status proxy.GFWListStatus
			snap   []routingFlow
		)
		if a := h.App(); a != nil {
			cfg = a.GetAutoRoutingConfig()
			status = a.GetAutoRoutingStatus()
			snap = mergeFlows(a.GetActiveConnections(), time.Now())
		} else {
			snap = mergeFlows(nil, time.Now())
		}

		mu.Lock()
		p := pal
		if !stagedDirty {
			stagedMode = string(cfg.Mode)
		}
		mode := stagedMode
		busy := saving
		gfwRefreshing := gfwBusy
		mu.Unlock()

		flowTitle := " " + h.T("routing.traffic_flow") + " "
		strategyTitle := " " + h.T("routing.strategy") + " "
		featuresTitle := " " + h.T("routing.features") + " "
		modeLabelText := p.MutedTag() + Esc(h.T("routing.mode_switch")) + "[-:-:-]"
		gfwText := p.Bold() + Esc(h.T("routing.gfwlist_check")) + "[-:-:-]\n"
		if status.Enabled {
			gfwText += p.OKTag() + Esc(h.T("routing.preloaded", map[string]any{"count": status.DomainCount})) + "[-:-:-]"
		} else {
			gfwText += p.MutedTag() + Esc(h.T("routing.inactive")) + "[-:-:-]"
		}
		featuresText := p.Bold() + Esc(h.T("routing.feature_smart")) + "[-:-:-]\n" +
			p.MutedTag() + Esc(h.T("routing.feature_smart_desc")) + "[-:-:-]\n\n" +
			p.Bold() + Esc(h.T("routing.feature_priority")) + "[-:-:-]\n" +
			p.MutedTag() + Esc(h.T("routing.feature_priority_desc")) + "[-:-:-]"
		emptyText := p.MutedTag() + Esc(h.T("routing.waiting_traffic")) + "[-:-:-]"

		rows := make([]ListRow, 0, len(snap))
		var sig strings.Builder
		sig.WriteString(mode)
		sig.WriteString("|")
		fmt.Fprintf(&sig, "busy:%t|", busy)
		fmt.Fprintf(&sig, "gfwbusy:%t|", gfwRefreshing)
		sig.WriteString(flowTitle)
		sig.WriteString("|")
		sig.WriteString(strategyTitle)
		sig.WriteString("|")
		sig.WriteString(featuresTitle)
		sig.WriteString("|")
		sig.WriteString(modeLabelText)
		sig.WriteString("|")
		sig.WriteString(gfwText)
		sig.WriteString("|")
		sig.WriteString(featuresText)
		sig.WriteString("|")
		sig.WriteString(emptyText)
		for _, f := range snap {
			main := routingFlowRow(p, f)
			rows = append(rows, ListRow{Main: main})
			fmt.Fprintf(&sig, "%d:%s;", f.id, main)
		}
		saveLabel := h.T("routing.save_apply")
		if busy {
			saveLabel = h.T("common.saving")
		}
		updateGFWLabel := h.T("routing.update_list")
		if gfwRefreshing {
			updateGFWLabel = h.T("routing.updating")
		}
		labels := []string{
			h.T("routing.modes.off"),
			h.T("routing.modes.smart"),
			saveLabel,
			h.T("connections.copy_detail"),
			updateGFWLabel,
		}
		sigStr := sig.String()
		isEmpty := len(snap) == 0

		return State{
			Apply: func() {
				if sigStr != lastSig {
					lastSig = sigStr
					flowList.SetTitle(flowTitle)
					emptyCard.SetTitle(flowTitle)
					strategyCard.SetTitle(strategyTitle)
					featuresCard.SetTitle(featuresTitle)
					modeLabel.SetText(modeLabelText)
					statusView.SetText(gfwText)
					featuresCard.SetText(featuresText)
					emptyView.SetText(emptyText)
					SetButtonLabel(offBtn, labels[0])
					SetButtonLabel(smartBtn, labels[1])
					SetButtonLabel(saveBtn, labels[2])
					if len(buttons) > 0 {
						SetButtonLabel(buttons[0], labels[3])
					}
					if len(buttons) > 1 {
						SetButtonLabel(buttons[1], labels[4])
					}
					selectedStyle := tcell.StyleDefault.Background(p.Accent).Foreground(p.AccentText).Bold(true)
					unselectedNormal := tcell.StyleDefault.Background(p.Bar).Foreground(p.Muted)
					unselectedActive := tcell.StyleDefault.Background(p.Border).Foreground(p.Text).Bold(true)
					setModeStyle := func(b *tview.Button, selected bool) {
						if selected {
							b.SetStyle(selectedStyle).SetActivatedStyle(selectedStyle)
							return
						}
						b.SetStyle(unselectedNormal).SetActivatedStyle(unselectedActive)
					}
					setModeStyle(offBtn, mode == "")
					setModeStyle(smartBtn, mode == "default")
					SetButtonTheme(saveBtn, p, !busy)
					if len(buttons) > 0 {
						SetButtonTheme(buttons[0], p, !isEmpty)
					}
					if len(buttons) > 1 {
						SetButtonTheme(buttons[1], p, !gfwRefreshing)
					}

					mu.Lock()
					prevFlows := append([]routingFlow(nil), currentFlows...)
					mu.Unlock()
					keepID := uint64(0)
					if idx := flowList.GetCurrentItem(); idx >= 0 && idx < len(prevFlows) {
						keepID = prevFlows[idx].id
					}
					SyncList(flowList, rows)
					if keepID != 0 {
						for i, f := range snap {
							if f.id == keepID {
								flowList.SetCurrentItem(i)
								break
							}
						}
					}
				}
				mu.Lock()
				currentFlows = snap
				mu.Unlock()
				if isEmpty != lastEmpty {
					lastEmpty = isEmpty
					if isEmpty {
						flowArea.ShowPage("empty")
					} else {
						flowArea.ShowPage("list")
					}
				}
			},
		}
	}
	page.Theme = func(p Palette) {
		mu.Lock()
		pal = p
		mu.Unlock()
		flowList.SetMainTextColor(p.Text).
			SetSelectedTextColor(p.AccentText).
			SetSelectedBackgroundColor(p.Accent).
			SetBackgroundColor(p.Panel).
			SetBorderColor(p.Border).
			SetTitleColor(p.Text)
		emptyView.SetBackgroundColor(p.Panel)
		emptyView.SetTextColor(p.Muted)
		emptyCard.SetBackgroundColor(p.Panel).SetBorderColor(p.Border).SetTitleColor(p.Text)
		flowArea.SetBackgroundColor(p.Panel)
		modeLabel.SetBackgroundColor(p.Panel)
		modeLabel.SetTextColor(p.Muted)
		statusView.SetBackgroundColor(p.Panel)
		statusView.SetTextColor(p.Text)
		strategyCard.SetBackgroundColor(p.Panel).SetBorderColor(p.Border).SetTitleColor(p.Text)
		featuresCard.SetBackgroundColor(p.Panel).SetBorderColor(p.Border).SetTitleColor(p.Text)
		ThemeButtons(p, buttons)
		lastSig = ""
	}
	return page
}
