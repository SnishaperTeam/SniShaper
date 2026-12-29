package pages

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/SnishaperTeam/snishaper-core/proxy"
	"github.com/rivo/tview"
)

// proxiesState holds the mutable UI state shared by the migration service
// actions and the ECH/NAT64 profile actions. All fields are guarded by mu.
// pendingApply carries UI-thread work (such as reopening a modal form) back
// from a background goroutine via State.Apply.
type proxiesState struct {
	mu                  sync.Mutex
	pal                 Palette
	activeKind          string
	migrationServer     string
	migrationInput      string
	migrationInputDirty bool
	migrationSaving     bool
	migTesting          bool
	echBusy             bool
	echProbing          bool
	nat64Busy           bool
	deleteBusy          bool
	nat64Testing        map[string]bool
	nat64Latency        map[string]int64
	nat64Failed         map[string]bool
	echProfiles         []proxy.ECHProfile
	nat64Profiles       []proxy.NAT64Profile
	echSelected         int
	nat64Selected       int
	ipv6Available       bool
	ipv6Checked         bool
	ipv6Checking        bool
	ipv6At              time.Time
	pendingApply        func()
}

func migrationTestLabel(h Host, testing bool) string {
	if testing {
		return label(h, "proxies.testing")
	}
	return label(h, "proxies.migration_service") + ": " + label(h, "proxies.test_connect")
}

func nat64TestLabel(h Host, testing bool) string {
	if testing {
		return label(h, "proxies.testing")
	}
	return label(h, "proxies.nat64_management") + ": " + label(h, "proxies.test_connect")
}

// Proxies mirrors frontend/src/pages/Proxies.tsx: connection migration service,
// ECH profile management (probe/fetch, add, edit, delete, auto-sync flag) and
// NAT64 profile management (add, test, edit, delete and IPv6 warning banner).
func Proxies(host Host) *Page {
	st := &proxiesState{
		activeKind:    "ech",
		ipv6Available: true,
		nat64Testing:  make(map[string]bool),
		nat64Latency:  make(map[string]int64),
		nat64Failed:   make(map[string]bool),
	}
	if host != nil && host.App() != nil {
		st.migrationServer = host.App().GetMigrationServer()
		st.migrationInput = st.migrationServer
	}

	echList := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	echList.SetBorder(true).SetTitle(" " + label(host, "proxies.ech_management") + " ").SetTitleAlign(tview.AlignLeft)
	echList.SetFocusFunc(func() { setProxiesActiveKind(st, "ech") })
	echList.SetChangedFunc(func(index int, _ string, _ string, _ rune) {
		st.mu.Lock()
		st.echSelected = index
		st.mu.Unlock()
	})
	echList.SetSelectedFunc(func(index int, _ string, _ string, _ rune) {
		if echBusyNow(st) {
			return
		}
		if p, ok := selectedECHProfile(st, index); ok {
			openECHAutoSyncPicker(host, p, st)
		}
	})

	nat64List := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	nat64List.SetBorder(true).SetTitle(" " + label(host, "proxies.nat64_management") + " ").SetTitleAlign(tview.AlignLeft)
	nat64List.SetFocusFunc(func() { setProxiesActiveKind(st, "nat64") })
	nat64List.SetChangedFunc(func(index int, _ string, _ string, _ rune) {
		st.mu.Lock()
		st.nat64Selected = index
		st.mu.Unlock()
	})
	nat64List.SetSelectedFunc(func(index int, _ string, _ string, _ rune) {
		if nat64BusyNow(st) {
			return
		}
		if p, ok := selectedNAT64Profile(st, index); ok {
			openNAT64Form(host, p, st)
		}
	})

	actions1 := []Action{
		{Label: label(host, "common.edit"), Width: ButtonWidth(label(host, "common.edit")), Run: func(h Host) {
			saveMigrationForm(h, st)
		}},
		{Label: migrationTestLabel(host, false), Width: ButtonWidth(migrationTestLabel(host, false)), Run: func(h Host) {
			testMigration(h, st)
		}},
		{Label: label(host, "proxies.add_ech"), Width: ButtonWidth(label(host, "proxies.add_ech")), Run: func(h Host) {
			if !echBusyNow(st) {
				openECHAutoSyncPicker(h, proxy.ECHProfile{AutoUpdate: true}, st)
			}
		}},
		{Label: label(host, "proxies.add_nat64"), Width: ButtonWidth(label(host, "proxies.add_nat64")), Run: func(h Host) {
			if !nat64BusyNow(st) {
				openNAT64Form(h, proxy.NAT64Profile{}, st)
			}
		}},
	}
	actions2 := []Action{
		{Label: label(host, "common.edit"), Width: ButtonWidth(label(host, "common.edit")), Run: func(h Host) {
			editActiveProfile(h, st, echList, nat64List)
		}},
		{Label: label(host, "common.delete"), Width: ButtonWidth(label(host, "common.delete")), Run: func(h Host) {
			deleteActiveProfile(h, st, echList, nat64List)
		}},
		{Label: label(host, "ech_form.probe_and_resolve"), Width: ButtonWidth(label(host, "ech_form.probe_and_resolve")), Run: func(h Host) {
			probeActiveECH(h, st, echList)
		}},
		{Label: nat64TestLabel(host, false), Width: ButtonWidth(nat64TestLabel(host, false)), Run: func(h Host) {
			testActiveNAT64(h, st, nat64List)
		}},
	}

	bar1, buttons1 := NewActionBar(host, actions1)
	bar2, buttons2 := NewActionBar(host, actions2)
	buttons := append(append([]*tview.Button{}, buttons1...), buttons2...)
	lists := tview.NewFlex().
		AddItem(echList, 0, 1, true).
		AddItem(nat64List, 0, 1, false)

	body := tview.NewTextView().SetDynamicColors(true).SetScrollable(true).SetWrap(true)
	body.SetBorder(true).SetTitle(" " + label(host, "proxies.title") + " ").SetTitleAlign(tview.AlignLeft)

	view := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(body, 0, 1, false).
		AddItem(lists, 0, 2, false).
		AddItem(bar1, 1, 0, false).
		AddItem(bar2, 1, 0, false)

	focus := []tview.Primitive{body, echList, nat64List}
	focus = append(focus, buttonsToPrimitives(buttons)...)

	lastBody := ""
	lastTitle := ""
	lastECHTitle := ""
	lastNAT64Title := ""
	lastBtnSig := ""
	return &Page{
		Key:      "proxies",
		Title:    label(host, "proxies.title"),
		TitleKey: "proxies.title",
		View:     view,
		Focus:    focus,
		Refresh: func(h Host) State {
			a := h.App()
			server := strings.TrimSpace(a.GetMigrationServer())
			st.mu.Lock()
			if !st.migrationInputDirty && !st.migrationSaving {
				st.migrationServer = server
				st.migrationInput = server
			}
			activeKind := st.activeKind
			pal := st.pal
			ipv6Available := st.ipv6Available
			needIPv6 := !st.ipv6Checking && (!st.ipv6Checked || time.Since(st.ipv6At) > 10*time.Minute)
			if needIPv6 {
				st.ipv6Checking = true
			}
			st.mu.Unlock()

			// GetIPv6Available performs network interface IO, so cache it in
			// the background instead of blocking the refresh snapshot.
			if needIPv6 {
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
			}

			ech := a.GetECHProfiles()
			nat64 := a.GetNAT64Profiles()

			st.mu.Lock()
			validIDs := make(map[string]struct{}, len(nat64))
			for _, p := range nat64 {
				validIDs[p.ID] = struct{}{}
			}
			for id := range st.nat64Testing {
				if _, ok := validIDs[id]; !ok {
					delete(st.nat64Testing, id)
				}
			}
			for id := range st.nat64Latency {
				if _, ok := validIDs[id]; !ok {
					delete(st.nat64Latency, id)
				}
			}
			for id := range st.nat64Failed {
				if _, ok := validIDs[id]; !ok {
					delete(st.nat64Failed, id)
				}
			}
			saving := st.migrationSaving
			testing := st.migTesting
			echBusy := st.echBusy
			echProbing := st.echProbing
			nat64Busy := st.nat64Busy
			deleteBusy := st.deleteBusy
			migInput := st.migrationInput
			nat64Selected := st.nat64Selected
			selectedNAT64Testing := false
			if nat64Selected >= 0 && nat64Selected < len(st.nat64Profiles) {
				selectedNAT64Testing = st.nat64Testing[st.nat64Profiles[nat64Selected].ID]
			}
			testingMap := make(map[string]bool, len(st.nat64Testing))
			for k, v := range st.nat64Testing {
				testingMap[k] = v
			}
			latMap := make(map[string]int64, len(st.nat64Latency))
			for k, v := range st.nat64Latency {
				latMap[k] = v
			}
			failMap := make(map[string]bool, len(st.nat64Failed))
			for k, v := range st.nat64Failed {
				failMap[k] = v
			}
			st.mu.Unlock()

			var b strings.Builder
			reset := "[-:-:-]"
			muted := pal.MutedTag()

			// Connection migration service.
			fmt.Fprintf(&b, "%s%s%s\n", pal.AccentBold(), Esc(h.T("proxies.migration_service")), reset)
			fmt.Fprintf(&b, "  %s%s%s\n", muted, Esc(h.T("proxies.migration_service_desc")), reset)
			if migInput == "" {
				fmt.Fprintf(&b, "  %s%s%s %s%s%s\n", pal.Bold(), Esc(h.T("proxies.migration_service_title")), reset, muted, Esc(h.T("proxies.migration_service_hint")), reset)
			} else {
				fmt.Fprintf(&b, "  %s%s%s %s\n", pal.Bold(), Esc(h.T("proxies.migration_service_title")), reset, Esc(migInput))
			}
			if saving {
				fmt.Fprintf(&b, "  %s%s%s\n", pal.WarnTag(), Esc(h.T("common.saving")), reset)
			}
			if testing {
				fmt.Fprintf(&b, "  %s%s%s\n", pal.WarnTag(), Esc(h.T("proxies.testing")), reset)
			}

			// ECH management.
			b.WriteByte('\n')
			fmt.Fprintf(&b, "%s%s%s\n", pal.AccentBold(), Esc(h.T("proxies.ech_management")), reset)
			if echBusy {
				busyText := h.T("common.saving")
				if echProbing {
					busyText = h.T("ech_form.probing")
				}
				fmt.Fprintf(&b, "  %s%s%s\n", pal.WarnTag(), Esc(busyText), reset)
			}
			if len(ech) == 0 {
				fmt.Fprintf(&b, "  %s%s%s\n", muted, Esc(h.T("proxies.no_ech")), reset)
			}
			echRows := make([]ListRow, 0, len(ech))
			for _, p := range ech {
				syncTag := pal.OKTag()
				syncText := h.T("proxies.auto_sync")
				if !p.AutoUpdate {
					syncTag = muted
					syncText = h.T("proxies.static_config")
				}
				echRows = append(echRows, ListRow{
					Main:      " " + pal.Bold() + Esc(p.Name) + reset,
					Secondary: " " + syncTag + Esc(syncText) + reset,
				})
			}

			// NAT64 management.
			b.WriteByte('\n')
			fmt.Fprintf(&b, "%s%s%s\n", pal.AccentBold(), Esc(h.T("proxies.nat64_management")), reset)
			if !ipv6Available {
				fmt.Fprintf(&b, "  %s%s%s %s%s%s\n", pal.WarnTag(), Esc(h.T("network.ipv6_disabled_title")), reset, pal.WarnTag(), Esc(h.T("network.ipv6_disabled_desc")), reset)
			}
			if nat64Busy {
				fmt.Fprintf(&b, "  %s%s%s\n", pal.WarnTag(), Esc(h.T("common.saving")), reset)
			}
			if len(nat64) == 0 {
				fmt.Fprintf(&b, "  %s%s%s\n", muted, Esc(h.T("proxies.no_nat64")), reset)
			}
			nat64Rows := make([]ListRow, 0, len(nat64))
			for _, p := range nat64 {
				secondary := " " + Esc(h.T("rules.form.prefix_label", map[string]any{"prefix": p.Prefix}))
				if testingMap[p.ID] {
					secondary += " " + pal.WarnTag() + Esc(h.T("proxies.testing")) + reset
				} else if ms, ok := latMap[p.ID]; ok && !failMap[p.ID] {
					secondary += " " + pal.OKTag() + Esc(h.T("evolution.delay", map[string]any{"ms": ms})) + reset
				} else if failMap[p.ID] {
					secondary += " " + pal.BadTag() + Esc(h.T("common.failed")) + reset
				}
				nat64Rows = append(nat64Rows, ListRow{
					Main:      " " + pal.Bold() + Esc(p.Name) + reset,
					Secondary: secondary,
				})
			}

			labels := []string{
				h.T("common.edit"),
				migrationTestLabel(h, testing),
				h.T("proxies.add_ech"),
				h.T("proxies.add_nat64"),
				h.T("common.edit"),
				h.T("common.delete"),
				h.T("ech_form.probe_and_resolve"),
				nat64TestLabel(h, selectedNAT64Testing),
			}
			if saving {
				labels[0] = h.T("common.saving")
			}
			if echProbing {
				labels[6] = h.T("ech_form.probing")
			}
			enabled := [8]bool{
				!saving,
				!testing && !saving,
				!echBusy && !deleteBusy,
				!nat64Busy && !deleteBusy,
				!echBusy && !nat64Busy && !deleteBusy,
				!echBusy && !nat64Busy && !deleteBusy,
				activeKind == "ech" && !echBusy && !deleteBusy,
				activeKind == "nat64" && !nat64Busy && !deleteBusy && !selectedNAT64Testing,
			}
			title := h.T("proxies.title")
			echTitle := h.T("proxies.ech_management")
			nat64Title := h.T("proxies.nat64_management")
			bodyText := b.String()
			return State{
				Body:   bodyText,
				Labels: labels,
				Apply: func() {
					SyncList(echList, echRows)
					SyncList(nat64List, nat64Rows)
					st.mu.Lock()
					st.echProfiles = append([]proxy.ECHProfile(nil), ech...)
					st.nat64Profiles = append([]proxy.NAT64Profile(nil), nat64...)
					st.echSelected = echList.GetCurrentItem()
					st.nat64Selected = nat64List.GetCurrentItem()
					st.mu.Unlock()
					if bodyText != lastBody {
						lastBody = bodyText
						row, col := body.GetScrollOffset()
						body.SetText(bodyText)
						body.ScrollTo(row, col)
					}
					if title != lastTitle {
						lastTitle = title
						body.SetTitle(" " + title + " ")
					}
					if echTitle != lastECHTitle {
						lastECHTitle = echTitle
						echList.SetTitle(" " + echTitle + " ")
					}
					if nat64Title != lastNAT64Title {
						lastNAT64Title = nat64Title
						nat64List.SetTitle(" " + nat64Title + " ")
					}
					btnSig := fmt.Sprintf("%v|%v", labels, enabled)
					if btnSig != lastBtnSig {
						lastBtnSig = btnSig
						for i, text := range labels {
							if i >= len(buttons) {
								break
							}
							SetButtonLabel(buttons[i], text)
							SetButtonTheme(buttons[i], pal, enabled[i])
							bar := bar1
							if i >= len(buttons1) {
								bar = bar2
							}
							bar.ResizeItem(buttons[i], ButtonWidth(text)+2, 0)
						}
					}
					st.mu.Lock()
					pending := st.pendingApply
					st.pendingApply = nil
					st.mu.Unlock()
					if pending != nil {
						pending()
					}
				},
			}
		},
		Theme: func(p Palette) {
			st.mu.Lock()
			st.pal = p
			st.mu.Unlock()
			lastBody, lastECHTitle, lastNAT64Title, lastBtnSig = "", "", "", ""
			view.SetBackgroundColor(p.BG)
			lists.SetBackgroundColor(p.BG)
			body.SetTextColor(p.Text)
			body.SetBorderColor(p.Border).SetTitleColor(p.Text)
			body.SetBackgroundColor(p.Panel)
			bar1.SetBackgroundColor(p.Panel)
			bar2.SetBackgroundColor(p.Panel)
			for _, lst := range []*tview.List{echList, nat64List} {
				lst.SetBorderColor(p.Border).SetTitleColor(p.Text).SetBackgroundColor(p.Panel)
				lst.SetMainTextColor(p.Text).SetSecondaryTextColor(p.Muted)
				lst.SetSelectedTextColor(p.AccentText).SetSelectedBackgroundColor(p.Accent)
			}
			ThemeButtons(p, buttons1)
			ThemeButtons(p, buttons2)
		},
	}
}

func echBusyNow(st *proxiesState) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.echBusy || st.deleteBusy
}

func nat64BusyNow(st *proxiesState) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.nat64Busy || st.deleteBusy
}

func setProxiesActiveKind(st *proxiesState, kind string) {
	st.mu.Lock()
	st.activeKind = kind
	st.mu.Unlock()
}

func proxiesActiveKind(st *proxiesState) string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.activeKind
}

func selectedECHProfile(st *proxiesState, index int) (proxy.ECHProfile, bool) {
	st.mu.Lock()
	profiles := st.echProfiles
	st.mu.Unlock()
	if index < 0 || index >= len(profiles) {
		return proxy.ECHProfile{}, false
	}
	return profiles[index], true
}

func selectedNAT64Profile(st *proxiesState, index int) (proxy.NAT64Profile, bool) {
	st.mu.Lock()
	profiles := st.nat64Profiles
	st.mu.Unlock()
	if index < 0 || index >= len(profiles) {
		return proxy.NAT64Profile{}, false
	}
	return profiles[index], true
}

func editActiveProfile(h Host, st *proxiesState, echList, nat64List *tview.List) {
	st.mu.Lock()
	busy := st.echBusy || st.nat64Busy || st.deleteBusy
	st.mu.Unlock()
	if busy {
		return
	}
	switch proxiesActiveKind(st) {
	case "ech":
		if p, ok := selectedECHProfile(st, echList.GetCurrentItem()); ok {
			openECHAutoSyncPicker(h, p, st)
		} else {
			h.Log(h.T("proxies.no_ech"))
		}
	case "nat64":
		if p, ok := selectedNAT64Profile(st, nat64List.GetCurrentItem()); ok {
			openNAT64Form(h, p, st)
		} else {
			h.Log(h.T("proxies.no_nat64"))
		}
	}
}

func runProxiesDelete(h Host, st *proxiesState, cleanup func(), remove func() error) {
	st.mu.Lock()
	if st.deleteBusy || st.echBusy || st.nat64Busy {
		st.mu.Unlock()
		return
	}
	st.deleteBusy = true
	st.mu.Unlock()
	h.Refresh()
	go func() {
		err := remove()
		if err == nil && cleanup != nil {
			cleanup()
		}
		st.mu.Lock()
		st.deleteBusy = false
		st.mu.Unlock()
		if err != nil {
			h.Log(err.Error())
		} else {
			h.Log(h.T("common.success"))
		}
		h.Refresh()
	}()
}

func deleteActiveProfile(h Host, st *proxiesState, echList, nat64List *tview.List) {
	switch proxiesActiveKind(st) {
	case "ech":
		p, ok := selectedECHProfile(st, echList.GetCurrentItem())
		if !ok {
			h.Log(h.T("proxies.no_ech"))
			return
		}
		aria := h.T("proxies.delete_aria", map[string]any{"name": p.Name})
		confirmDelete(h, h.T("proxies.delete_confirm"), aria, func() {
			runProxiesDelete(h, st, nil, func() error { return h.App().DeleteECHProfile(p.ID) })
		})
	case "nat64":
		p, ok := selectedNAT64Profile(st, nat64List.GetCurrentItem())
		if !ok {
			h.Log(h.T("proxies.no_nat64"))
			return
		}
		aria := h.T("proxies.delete_aria", map[string]any{"name": p.Name})
		confirmDelete(h, h.T("proxies.delete_nat64_confirm"), aria, func() {
			runProxiesDelete(h, st, func() {
				st.mu.Lock()
				delete(st.nat64Testing, p.ID)
				delete(st.nat64Latency, p.ID)
				delete(st.nat64Failed, p.ID)
				st.mu.Unlock()
			}, func() error { return h.App().DeleteNAT64Profile(p.ID) })
		})
	}
}

func testActiveNAT64(h Host, st *proxiesState, nat64List *tview.List) {
	if proxiesActiveKind(st) != "nat64" {
		return
	}
	st.mu.Lock()
	busy := st.nat64Busy || st.deleteBusy
	st.mu.Unlock()
	if busy {
		return
	}
	p, ok := selectedNAT64Profile(st, nat64List.GetCurrentItem())
	if !ok {
		h.Log(h.T("proxies.no_nat64"))
		return
	}
	testNAT64(h, p, st)
}

func saveMigrationForm(h Host, st *proxiesState) {
	st.mu.Lock()
	if st.migrationSaving {
		st.mu.Unlock()
		return
	}
	initial := strings.TrimSpace(h.App().GetMigrationServer())
	if initial == "" {
		initial = st.migrationInput
	}
	st.mu.Unlock()
	h.ShowForm(h.T("proxies.migration_service"), []Field{{
		Key:         "server",
		Label:       h.T("proxies.migration_service_title"),
		Initial:     initial,
		Placeholder: h.T("proxies.migration_service_hint"),
	}}, func(values map[string]string) {
		server := strings.TrimSpace(values["server"])
		st.mu.Lock()
		if st.migrationSaving {
			st.mu.Unlock()
			return
		}
		st.migrationSaving = true
		st.migrationInput = server
		st.migrationInputDirty = true
		st.mu.Unlock()
		h.Refresh()
		go func() {
			err := h.App().SetMigrationServer(server)
			st.mu.Lock()
			st.migrationSaving = false
			if err == nil {
				st.migrationServer = server
				st.migrationInputDirty = false
			} else {
				st.migrationInputDirty = true
			}
			st.mu.Unlock()
			if err != nil {
				h.Log(err.Error())
			} else {
				h.Log(h.T("common.success"))
			}
			h.Refresh()
		}()
	})
}

func testMigration(h Host, st *proxiesState) {
	st.mu.Lock()
	if st.migTesting || st.migrationSaving {
		st.mu.Unlock()
		return
	}
	dirty := st.migrationInputDirty
	input := strings.TrimSpace(st.migrationInput)
	st.mu.Unlock()
	server := input
	if !dirty {
		server = strings.TrimSpace(h.App().GetMigrationServer())
		if server == "" {
			server = input
		}
	}
	st.mu.Lock()
	if st.migTesting || st.migrationSaving {
		st.mu.Unlock()
		return
	}
	if server == "" {
		st.mu.Unlock()
		h.Log(h.T("proxies.notifications.migration_required"))
		return
	}
	st.migTesting = true
	st.mu.Unlock()
	h.Refresh()
	go func() {
		msg, err := h.App().TestMigration(server)
		st.mu.Lock()
		st.migTesting = false
		st.mu.Unlock()
		if err != nil {
			h.Log(err.Error())
		} else if strings.TrimSpace(msg) != "" {
			h.Log(msg)
		} else {
			h.Log(h.T("proxies.notifications.test_success"))
		}
		h.Refresh()
	}()
}

func defaultECHDoH(a interface{ GetDNSNodes() []proxy.DNSNode }) string {
	nodes := a.GetDNSNodes()
	for _, n := range nodes {
		if n.Enabled && n.URL != "" {
			return n.URL
		}
	}
	for _, n := range nodes {
		if n.URL != "" {
			return n.URL
		}
	}
	return "https://cloudflare-dns.com/dns-query"
}

func openECHAutoSyncPicker(h Host, initial proxy.ECHProfile, st *proxiesState) {
	hint := h.T("ech_form.auto_sync_hint")
	h.ShowPicker(h.T("ech_form.auto_sync"), []Option{
		{
			Label:    h.T("common.on"),
			Hint:     hint,
			Selected: initial.AutoUpdate,
			OnSelect: func() {
				draft := initial
				draft.AutoUpdate = true
				openECHForm(h, draft, st)
			},
		},
		{
			Label:    h.T("common.off"),
			Hint:     hint,
			Selected: !initial.AutoUpdate,
			OnSelect: func() {
				draft := initial
				draft.AutoUpdate = false
				openECHForm(h, draft, st)
			},
		},
		{
			Label:    h.T("common.cancel"),
			OnSelect: func() {},
		},
	})
}

func openECHForm(h Host, initial proxy.ECHProfile, st *proxiesState) {
	isEdit := initial.ID != ""
	title := h.T("proxies.probe_ech")
	subtitle := h.T("proxies.probe_hint")
	if isEdit {
		title = h.T("proxies.edit_ech")
		subtitle = h.T("proxies.modifying") + ": " + truncateRunes(initial.Name, 24)
	}
	doh := strings.TrimSpace(initial.DoHUpstream)
	if doh == "" {
		doh = defaultECHDoH(h.App())
	}
	fields := []Field{
		{Key: "name", Label: h.T("ech_form.config_name"), Initial: initial.Name, Placeholder: h.T("ech_form.name_placeholder")},
		{Key: "discovery_domain", Label: h.T("ech_form.discovery_domain"), Initial: initial.DiscoveryDomain, Placeholder: h.T("ech_form.domain_placeholder")},
		{Key: "doh_upstream", Label: h.T("ech_form.doh_source"), Initial: doh, Placeholder: defaultECHDoH(h.App())},
		{Key: "config", Label: h.T("ech_form.raw_content"), Initial: initial.Config, Placeholder: h.T("ech_form.raw_placeholder"), Multiline: true},
	}
	h.ShowForm(title+": "+subtitle, fields, func(values map[string]string) {
		draft := proxy.ECHProfile{
			ID:              initial.ID,
			Name:            strings.TrimSpace(values["name"]),
			DiscoveryDomain: strings.TrimSpace(values["discovery_domain"]),
			DoHUpstream:     strings.TrimSpace(values["doh_upstream"]),
			Config:          strings.TrimSpace(values["config"]),
			AutoUpdate:      initial.AutoUpdate,
		}
		if draft.DoHUpstream == "" {
			draft.DoHUpstream = defaultECHDoH(h.App())
		}
		submitECHDraft(h, draft, st)
	})
}

func reopenECHForm(h Host, draft proxy.ECHProfile, st *proxiesState) {
	st.mu.Lock()
	st.pendingApply = func() { openECHForm(h, draft, st) }
	st.mu.Unlock()
	h.Refresh()
}

func submitECHDraft(h Host, draft proxy.ECHProfile, st *proxiesState) {
	if draft.Name == "" {
		h.Log(h.T("ech_form.config_name"))
		reopenECHForm(h, draft, st)
		return
	}
	if draft.Config == "" && draft.DiscoveryDomain == "" {
		h.Log(h.T("ech_form.raw_content"))
		reopenECHForm(h, draft, st)
		return
	}
	if draft.Config == "" {
		probeECH(h, draft, st)
		return
	}
	saveECH(h, draft, st)
}

func probeActiveECH(h Host, st *proxiesState, echList *tview.List) {
	if proxiesActiveKind(st) != "ech" {
		return
	}
	if echBusyNow(st) {
		return
	}
	p, ok := selectedECHProfile(st, echList.GetCurrentItem())
	if !ok {
		h.Log(h.T("proxies.no_ech"))
		return
	}
	if strings.TrimSpace(p.DiscoveryDomain) == "" {
		h.Log(h.T("ech_form.discovery_domain"))
		openECHForm(h, p, st)
		return
	}
	draft := p
	if strings.TrimSpace(draft.DoHUpstream) == "" {
		draft.DoHUpstream = defaultECHDoH(h.App())
	}
	probeECH(h, draft, st)
}

func probeECH(h Host, draft proxy.ECHProfile, st *proxiesState) {
	if strings.TrimSpace(draft.DiscoveryDomain) == "" {
		h.Log(h.T("ech_form.discovery_domain"))
		reopenECHForm(h, draft, st)
		return
	}
	st.mu.Lock()
	if st.echBusy || st.deleteBusy {
		st.mu.Unlock()
		return
	}
	st.echBusy = true
	st.echProbing = true
	st.mu.Unlock()
	h.Refresh()
	go func() {
		fetched, err := h.App().FetchECHConfig(draft.DiscoveryDomain, draft.DoHUpstream)
		next := draft
		if err != nil {
			h.Log(err.Error())
		} else if len(fetched) <= 10 {
			h.Log(h.T("ech_form.probe_failed"))
		} else {
			next.Config = strings.TrimSpace(fetched)
			h.Log(h.T("ech_form.probe_success"))
		}
		st.mu.Lock()
		st.echBusy = false
		st.echProbing = false
		st.pendingApply = func() { openECHForm(h, next, st) }
		st.mu.Unlock()
		h.Refresh()
	}()
}

func saveECH(h Host, draft proxy.ECHProfile, st *proxiesState) {
	st.mu.Lock()
	if st.echBusy || st.deleteBusy {
		st.mu.Unlock()
		return
	}
	st.echBusy = true
	st.echProbing = false
	st.mu.Unlock()
	h.Refresh()
	go func() {
		err := h.App().UpsertECHProfile(draft)
		st.mu.Lock()
		st.echBusy = false
		st.echProbing = false
		if err != nil {
			st.pendingApply = func() { openECHForm(h, draft, st) }
		}
		st.mu.Unlock()
		if err != nil {
			h.Log(err.Error())
		} else {
			h.Log(h.T("proxies.notifications.saved"))
		}
		h.Refresh()
	}()
}

func openNAT64Form(h Host, initial proxy.NAT64Profile, st *proxiesState) {
	isEdit := initial.ID != ""
	title := h.T("proxies.add_nat64")
	if isEdit {
		title = h.T("proxies.edit_nat64")
	}
	subtitle := h.T("proxies.nat64_form_subtitle")
	if isEdit {
		subtitle = h.T("proxies.modifying") + ": " + truncateRunes(initial.Name, 24)
	}
	fields := []Field{
		{Key: "name", Label: h.T("proxies.nat64_form_name"), Initial: initial.Name, Placeholder: h.T("proxies.nat64_placeholder_name")},
		{Key: "prefix", Label: h.T("proxies.nat64_form_prefix"), Initial: initial.Prefix, Placeholder: h.T("proxies.nat64_placeholder_prefix")},
	}
	h.ShowForm(title+": "+subtitle, fields, func(values map[string]string) {
		draft := proxy.NAT64Profile{
			ID:     initial.ID,
			Name:   strings.TrimSpace(values["name"]),
			Prefix: strings.TrimSpace(values["prefix"]),
		}
		if draft.Name == "" {
			h.Log(h.T("proxies.nat64_form_name"))
			openNAT64Form(h, draft, st)
			return
		}
		if draft.Prefix == "" {
			h.Log(h.T("proxies.nat64_form_prefix"))
			openNAT64Form(h, draft, st)
			return
		}
		st.mu.Lock()
		if st.nat64Busy || st.deleteBusy {
			st.mu.Unlock()
			return
		}
		st.nat64Busy = true
		st.mu.Unlock()
		h.Refresh()
		go func() {
			var err error
			if isEdit {
				err = h.App().UpdateNAT64Profile(draft)
			} else {
				err = h.App().AddNAT64Profile(draft)
			}
			st.mu.Lock()
			st.nat64Busy = false
			if err != nil {
				st.pendingApply = func() { openNAT64Form(h, draft, st) }
			}
			st.mu.Unlock()
			if err != nil {
				h.Log(err.Error())
			} else {
				h.Log(h.T("proxies.notifications.saved"))
			}
			h.Refresh()
		}()
	})
}

func testNAT64(h Host, p proxy.NAT64Profile, st *proxiesState) {
	st.mu.Lock()
	if st.nat64Busy || st.deleteBusy || st.nat64Testing[p.ID] {
		st.mu.Unlock()
		return
	}
	st.nat64Testing[p.ID] = true
	delete(st.nat64Failed, p.ID)
	delete(st.nat64Latency, p.ID)
	st.mu.Unlock()

	h.Refresh()
	go func() {
		ms, err := h.App().TestNAT64Profile(p.Prefix)
		st.mu.Lock()
		st.nat64Testing[p.ID] = false
		if err != nil {
			st.nat64Failed[p.ID] = true
		} else {
			st.nat64Latency[p.ID] = ms
		}
		st.mu.Unlock()

		if err != nil {
			h.Log(h.T("proxies.notifications.connect_failed", map[string]any{"name": p.Name, "error": err.Error()}))
		} else {
			h.Log(h.T("proxies.notifications.connect_success", map[string]any{"name": p.Name, "ms": ms}))
		}
		h.Refresh()
	}()
}

func confirmDelete(h Host, title, hint string, onConfirm func()) {
	h.ShowPicker(title, []Option{
		{Label: h.T("common.confirm"), Hint: hint, OnSelect: onConfirm},
		{Label: h.T("common.cancel")},
	})
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
