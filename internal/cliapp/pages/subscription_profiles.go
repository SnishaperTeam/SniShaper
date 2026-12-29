package pages

import (
	"sync"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// SubscriptionProfiles mirrors frontend/src/pages/SubscriptionProfiles.tsx:
// a full-width two-tab bar hosting Subscription.tsx and Profiles.tsx.
func SubscriptionProfiles(host Host) *Page {
	subPage := SubscriptionPage(host)
	profPage := ProfilesPage(host)
	var (
		mu          sync.Mutex
		tab         int
		lastTab     = -1
		normalStyle tcell.Style
		activeStyle tcell.Style
		lastStyle   bool
	)

	tabActions := []Action{
		{Label: label(host, "sidebar.subscriptions"), Run: func(h Host) {
			mu.Lock()
			tab = 0
			mu.Unlock()
			h.Refresh()
		}},
		{Label: label(host, "sidebar.profiles"), Run: func(h Host) {
			mu.Lock()
			tab = 1
			mu.Unlock()
			h.Refresh()
		}},
	}
	bar := tview.NewFlex()
	tabButtons := make([]*tview.Button, 0, len(tabActions))
	for _, act := range tabActions {
		act := act
		b := tview.NewButton(act.Label)
		b.SetSelectedFunc(func() {
			if act.Run != nil && host != nil {
				act.Run(host)
			}
		})
		bar.AddItem(b, 0, 1, true)
		tabButtons = append(tabButtons, b)
	}

	view := tview.NewFlex().SetDirection(tview.FlexRow)
	pagesBox := tview.NewPages()
	pagesBox.AddPage(subPage.Key, subPage.View, true, true)
	pagesBox.AddPage(profPage.Key, profPage.View, true, false)
	view.AddItem(bar, 1, 0, false)
	view.AddItem(pagesBox, 0, 1, true)

	page := &Page{
		Key:      "subscriptions",
		Title:    label(host, "sidebar.subscriptions"),
		TitleKey: "sidebar.subscriptions",
		View:     view,
		Focus:    buttonSlice(tabButtons),
	}

	page.Refresh = func(h Host) State {
		mu.Lock()
		curTab := tab
		mu.Unlock()
		active := subPage
		if curTab == 1 {
			active = profPage
		}
		st := active.Refresh(h)
		custom := st.Apply
		st.Focus = append(buttonSlice(tabButtons), st.Focus...)
		st.Apply = func() {
			mu.Lock()
			cur := tab
			styled := lastStyle
			normal, activeTab := normalStyle, activeStyle
			changed := cur != lastTab || !styled
			if changed {
				lastTab = cur
				lastStyle = true
			}
			mu.Unlock()
			if cur != curTab {
				// The tab changed while this snapshot was in flight; drop the
				// stale child state and let the next refresh build the right one.
				page.Focus = buttonSlice(tabButtons)
				go h.Refresh()
				return
			}
			if changed {
				if cur == 1 {
					pagesBox.SwitchToPage(profPage.Key)
				} else {
					pagesBox.SwitchToPage(subPage.Key)
				}
				for i, b := range tabButtons {
					b.SetStyle(normal).SetActivatedStyle(activeTab)
					if i == cur {
						b.SetStyle(activeTab)
					}
				}
			}
			SetButtonLabel(tabButtons[0], h.T("sidebar.subscriptions"))
			SetButtonLabel(tabButtons[1], h.T("sidebar.profiles"))
			if custom != nil {
				custom()
			}
		}
		return st
	}
	page.Theme = func(p Palette) {
		normal, active := ButtonStyles(p)
		bar.SetBackgroundColor(p.Panel)
		view.SetBackgroundColor(p.BG)
		mu.Lock()
		normalStyle, activeStyle = normal, active
		lastStyle = false
		mu.Unlock()
		for _, b := range tabButtons {
			b.SetStyle(normal).SetActivatedStyle(active)
		}
		if subPage.Theme != nil {
			subPage.Theme(p)
		}
		if profPage.Theme != nil {
			profPage.Theme(p)
		}
	}
	return page
}

func buttonSlice(buttons []*tview.Button) []tview.Primitive {
	out := make([]tview.Primitive, 0, len(buttons))
	for _, b := range buttons {
		out = append(out, b)
	}
	return out
}
