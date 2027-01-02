package pages

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/SnishaperTeam/snishaper-core/netiface"
	"github.com/SnishaperTeam/snishaper-core/proxy"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"snishaper/app"
)

type dashOccupant struct {
	port int
	pid  int
	name string
}

type dashIfaceSnapshot struct {
	current string
	ifaces  []netiface.Descriptor
}

// dashTUNNotRunning is the core's own status message when the TUN device is
// idle; it is not an error to surface to the user.
const (
	dashTUNNotRunning = "TUN is not running"
	dashIfaceTTL      = 5 * time.Second
	dashSlowTTL       = 5 * time.Second
)

var dashPortBusyRe = regexp.MustCompile(`(?i)Only one usage|address already in use|occupied|forbidden by its access permissions|permission denied|access denied`)

// Dashboard mirrors frontend/src/pages/Dashboard.tsx: a page header with the
// proxy / system proxy / TUN buttons and outbound interface selector, notice
// alerts with dismiss buttons, and three cards (core, certificate, connection).
func Dashboard(host Host) *Page {
	header := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	coreCard := NewCard(label(host, "dashboard.core_status"))
	certCard := NewCard(label(host, "dashboard.cert_status"))
	connCard := NewCard(label(host, "dashboard.conn_info"))
	migView := NewCard(label(host, "dashboard.migration_report.title")).SetScrollable(true)
	postView := NewCard(label(host, "dashboard.post_update.title")).SetScrollable(true)

	noticeBanner := tview.NewTextView().SetDynamicColors(true).SetWrap(true).SetScrollable(true)
	noticeBanner.SetBorder(true).SetTitle(" " + label(host, "notices.title") + " ").SetTitleAlign(tview.AlignLeft)
	noticeStale := tview.NewTextView().SetDynamicColors(true).SetWrap(true)
	noticeList := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).
		SetSelectedFocusOnly(false).SetWrapAround(false)
	noticeList.SetBorder(true).SetTitle(" " + label(host, "notices.title") + " ").SetTitleAlign(tview.AlignLeft)
	noticeDetail := tview.NewTextView().SetDynamicColors(true).SetWrap(true).SetScrollable(true)
	noticeEmpty := tview.NewTextView().SetDynamicColors(true).SetWrap(true).SetTextAlign(tview.AlignCenter)
	noticeEmpty.SetBorder(true).SetTitle(" " + label(host, "notices.title") + " ").SetTitleAlign(tview.AlignLeft)

	proxyBtn := tview.NewButton(label(host, "dashboard.proxy_start"))
	sysBtn := tview.NewButton(label(host, "dashboard.sys_proxy"))
	tunBtn := tview.NewButton(label(host, "dashboard.tun_status"))
	ifaceBtn := tview.NewButton(label(host, "dashboard.outbound_interface_smart"))
	viewBtn := tview.NewButton(label(host, "common.view"))
	migCloseBtn := tview.NewButton(label(host, "common.close"))
	postCloseBtn := tview.NewButton(label(host, "common.close"))
	noticeLinkBtn := tview.NewButton(label(host, "notices.link_default"))
	noticeViewBtn := tview.NewButton(label(host, "notices.view_all"))
	noticeReadBtn := tview.NewButton(label(host, "notices.mark_read"))
	noticeRefreshBtn := tview.NewButton(label(host, "notices.refresh"))
	noticeCloseBtn := tview.NewButton(label(host, "notices.close"))
	allButtons := []*tview.Button{
		proxyBtn, sysBtn, tunBtn, ifaceBtn, migCloseBtn, postCloseBtn, viewBtn,
		noticeLinkBtn, noticeViewBtn, noticeReadBtn, noticeRefreshBtn, noticeCloseBtn,
	}

	topBar := tview.NewFlex().
		AddItem(proxyBtn, ButtonWidth(label(host, "dashboard.proxy_start")), 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(sysBtn, ButtonWidth(label(host, "dashboard.sys_proxy")), 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(tunBtn, ButtonWidth(label(host, "dashboard.tun_status")), 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(ifaceBtn, ButtonWidth(label(host, "dashboard.outbound_interface_smart")), 0, true)
	certCol := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(certCard, 0, 1, false).
		AddItem(viewBtn, ButtonWidth(label(host, "common.view")), 0, true)
	cards := tview.NewFlex().
		AddItem(coreCard, 0, 1, false).AddItem(nil, 1, 0, false).
		AddItem(certCol, 0, 1, false).AddItem(nil, 1, 0, false).
		AddItem(connCard, 0, 1, false)
	noticeBar := tview.NewFlex()
	noticeHistoryBar := tview.NewFlex().
		AddItem(nil, 1, 0, false).
		AddItem(noticeRefreshBtn, ButtonWidth(label(host, "notices.refresh")), 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(noticeCloseBtn, ButtonWidth(label(host, "notices.close")), 0, true).
		AddItem(nil, 1, 0, false)
	migWrap := tview.NewFlex().
		AddItem(migView, 0, 1, false).AddItem(nil, 1, 0, false).
		AddItem(migCloseBtn, ButtonWidth(label(host, "common.close")), 0, false)
	postWrap := tview.NewFlex().
		AddItem(postView, 0, 1, false).AddItem(nil, 1, 0, false).
		AddItem(postCloseBtn, ButtonWidth(label(host, "common.close")), 0, false)
	view := tview.NewFlex().SetDirection(tview.FlexRow)

	layout := func(showMig bool, migH int, showPost bool, showBanner, showNoticeBar, showStale, showHistory, showHistoryList, showEmpty bool) {
		view.Clear()
		view.AddItem(header, 1, 0, false).AddItem(topBar, 1, 0, false)
		if showBanner {
			view.AddItem(noticeBanner, 6, 0, false)
		}
		if showNoticeBar {
			view.AddItem(noticeBar, 1, 0, false)
		}
		if showStale {
			view.AddItem(noticeStale, 1, 0, false)
		}
		if showMig {
			view.AddItem(migWrap, migH, 0, false)
		}
		if showPost {
			view.AddItem(postWrap, 6, 0, false)
		}
		if showHistory {
			if showHistoryList {
				view.AddItem(noticeList, 5, 0, false)
				view.AddItem(noticeDetail, 4, 0, false)
			} else if showEmpty {
				view.AddItem(noticeEmpty, 3, 0, false)
			}
			view.AddItem(noticeHistoryBar, 1, 0, false)
		}
		view.AddItem(cards, 0, 1, false)
	}
	layout(false, 0, false, false, false, false, false, false, false)

	initialFocus := buttonsToPrimitives([]*tview.Button{proxyBtn, sysBtn, tunBtn, ifaceBtn, viewBtn})

	var (
		mu            sync.RWMutex
		pal           Palette
		ifaceSnap     dashIfaceSnapshot
		ifaceFetched  time.Time
		ifaceSeqSeen  int64
		slowFetched   time.Time
		slowMig       proxy.MigrationReport
		slowPost      string
		slowAuto      bool
		noticesData   *app.NoticesPayload
		noticesLoad   bool
		noticesTried  time.Time
		noticesRead   = map[string]bool{}
		showHistory   bool
		noticeSelIdx  int
		lastFocus     = initialFocus
		lastTUNMsg    string
		operating     atomic.Bool
		tunBusy       atomic.Bool
		ifaceBusy     atomic.Bool
		ifaceSeq      atomic.Int64
		migDismissed  atomic.Bool
		postDismissed atomic.Bool
		pendingOcc    atomic.Pointer[dashOccupant]
		modalSeq      atomic.Int64
		lastLayout    string
		lastTheme     string
		lastSeq       int64
		lastHeader    string
		lastCore      string
		lastCert      string
		lastConn      string
		lastMig       string
		lastPost      string
		lastBanner    string
		lastStale     string
		lastEmpty     string
		lastDetail    string
		lastNoticeBar string
		applying      bool
	)

	clearOcc := func(h Host) {
		pendingOcc.Store(nil)
		modalSeq.Add(1)
		h.Refresh()
	}

	startNoticesLoad := func(h Host, force bool) {
		if h == nil || h.App() == nil {
			return
		}
		now := time.Now()
		mu.Lock()
		if noticesLoad || (!force && noticesData != nil && now.Sub(noticesTried) < 10*time.Minute) ||
			(!force && noticesData == nil && !noticesTried.IsZero() && now.Sub(noticesTried) < time.Minute) {
			mu.Unlock()
			return
		}
		noticesLoad = true
		noticesTried = now
		mu.Unlock()
		a := h.App()
		go func() {
			payload, err := a.GetNotices(force)
			mu.Lock()
			noticesLoad = false
			if payload != nil {
				noticesData = payload
			} else if err != nil {
				noticesData = &app.NoticesPayload{Notices: []app.Notice{}, Stale: true, Error: err.Error()}
			}
			mu.Unlock()
			h.Refresh()
		}()
	}

	selectNoticeAt := func(index int) {
		if host == nil {
			return
		}
		var link string
		mu.Lock()
		noticeSelIdx = index
		if noticesData != nil && index >= 0 && index < len(noticesData.Notices) {
			n := noticesData.Notices[index]
			if n.ID != "" {
				noticesRead[n.ID] = true
			}
			link = n.Link
		}
		mu.Unlock()
		if link != "" {
			go host.OpenURL(link)
		}
		host.Refresh()
	}

	openNoticeHistory := func() {
		mu.Lock()
		showHistory = true
		noticeSelIdx = 0
		if noticesData != nil {
			for _, n := range noticesData.Notices {
				if n.ID != "" {
					noticesRead[n.ID] = true
				}
			}
		}
		mu.Unlock()
		if host != nil {
			host.Refresh()
		}
	}

	markBannerRead := func() {
		mu.Lock()
		if n := dashFirstUnread(noticesData, noticesRead, time.Now()); n != nil {
			noticesRead[n.ID] = true
		}
		mu.Unlock()
		if host != nil {
			host.Refresh()
		}
	}

	openBannerLink := func() {
		if host == nil {
			return
		}
		mu.RLock()
		n := dashFirstUnread(noticesData, noticesRead, time.Now())
		mu.RUnlock()
		if n != nil && n.Link != "" {
			go host.OpenURL(n.Link)
		}
	}

	closeNoticeHistory := func() {
		mu.Lock()
		showHistory = false
		mu.Unlock()
		if host != nil {
			host.Refresh()
		}
	}

	page := &Page{
		Key:      "dashboard",
		Title:    label(host, "dashboard.title"),
		TitleKey: "dashboard.title",
		View:     view,
		Focus:    initialFocus,
	}

	proxyBtn.SetSelectedFunc(func() {
		if host == nil || !operating.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer func() {
				operating.Store(false)
				host.Refresh()
			}()
			wasRunning := host.App().IsProxyRunning()
			var err error
			if wasRunning {
				err = host.App().StopProxy()
			} else {
				err = host.App().StartProxy()
			}
			if err != nil {
				msg := err.Error()
				host.Log(host.T("dashboard.notifications.proxy_toggle_failed") + ": " + msg)
				if !wasRunning && dashPortBusyRe.MatchString(msg) {
					if occ := host.App().GetPortOccupant(host.App().GetListenPort()); occ != nil {
						pendingOcc.Store(&dashOccupant{port: occ.Port, pid: occ.PID, name: occ.Name})
						modalSeq.Add(1)
					}
				}
			}
		}()
	})

	sysBtn.SetSelectedFunc(func() {
		if host == nil || !operating.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer func() {
				operating.Store(false)
				host.Refresh()
			}()
			enable := !host.App().GetSystemProxyStatus().Managed
			var err error
			if enable {
				err = host.App().EnableSystemProxy()
			} else {
				err = host.App().DisableSystemProxy()
			}
			if err != nil {
				host.Log(host.T("dashboard.notifications.sys_proxy_failed") + ": " + err.Error())
			}
		}()
	})

	tunBtn.SetSelectedFunc(func() {
		if host == nil || !tunBusy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer func() {
				ifaceSeq.Add(1)
				tunBusy.Store(false)
				host.Refresh()
			}()
			ts := host.App().GetTUNStatus()
			if !ts.Supported {
				return
			}
			if ts.Running {
				if err := host.App().StopTUN(); err != nil {
					host.Log(host.T("dashboard.notifications.tun_failed") + ": " + err.Error())
				} else {
					host.Log(host.T("dashboard.notifications.tun_updated") + ": " + host.T("dashboard.notifications.tun_stopped"))
					waitDashTUN(host, false, 60*time.Second)
				}
			} else {
				if err := host.App().StartTUN(); err != nil {
					host.Log(host.T("dashboard.notifications.tun_failed") + ": " + err.Error())
				} else {
					host.Log(host.T("dashboard.notifications.tun_updated") + ": " + host.T("dashboard.notifications.tun_starting"))
					if !waitDashTUN(host, true, 60*time.Second) {
						host.Log(host.T("dashboard.notifications.tun_failed") + ": " + host.T("dashboard.notifications.tun_timeout"))
					}
				}
			}
		}()
	})

	ifaceBtn.SetSelectedFunc(func() {
		if host == nil || ifaceBusy.Load() {
			return
		}
		mu.RLock()
		snap := ifaceSnap
		mu.RUnlock()
		if len(snap.ifaces) == 0 {
			return
		}
		openInterfacePicker(host, snap, &ifaceBusy, func() { ifaceSeq.Add(1) })
	})
	viewBtn.SetSelectedFunc(func() {
		if host == nil {
			return
		}
		go func() {
			defer host.Refresh()
			if err := host.App().OpenCAFile(); err != nil {
				host.Log(host.T("common.error") + ": " + err.Error())
			}
		}()
	})
	migCloseBtn.SetSelectedFunc(func() {
		migDismissed.Store(true)
		if host != nil {
			host.Refresh()
		}
	})
	postCloseBtn.SetSelectedFunc(func() {
		postDismissed.Store(true)
		if host != nil {
			host.Refresh()
		}
	})
	noticeLinkBtn.SetSelectedFunc(openBannerLink)
	noticeViewBtn.SetSelectedFunc(openNoticeHistory)
	noticeReadBtn.SetSelectedFunc(markBannerRead)
	noticeRefreshBtn.SetSelectedFunc(func() {
		if host == nil {
			return
		}
		startNoticesLoad(host, true)
		host.Refresh()
	})
	noticeCloseBtn.SetSelectedFunc(closeNoticeHistory)
	noticeList.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if applying {
			return
		}
		mu.Lock()
		noticeSelIdx = index
		mu.Unlock()
		if host != nil {
			host.Refresh()
		}
	})

	// Refresh runs on a background goroutine: cached/read-only data snapshots
	// only, with all widget writes deferred to State.Apply on the UI thread.
	page.Refresh = func(h Host) State {
		a := h.App()
		now := time.Now()
		mu.RLock()
		needNoticeLoad := !noticesLoad && noticesData == nil &&
			(noticesTried.IsZero() || now.Sub(noticesTried) >= time.Minute)
		mu.RUnlock()

		running := a.IsProxyRunning()
		sp := a.GetSystemProxyStatus()
		ts := a.GetTUNStatus()
		ca := a.GetCAInstallStatus()
		addr := a.GetListenAddress()
		if addr == "" {
			addr = "127.0.0.1"
		}
		port := a.GetListenPort()
		mode := strings.ToUpper(a.GetProxyMode())
		tunCfg := a.GetTUNConfig()
		lang := strings.ToLower(a.GetLanguage())

		seqNow := ifaceSeq.Load()
		mu.RLock()
		useIfaceCache := seqNow == ifaceSeqSeen && !ifaceFetched.IsZero() && now.Sub(ifaceFetched) < dashIfaceTTL
		var ifaces []netiface.Descriptor
		if useIfaceCache {
			ifaces = ifaceSnap.ifaces
		}
		mu.RUnlock()
		if !useIfaceCache {
			ifaces = a.GetNetworkInterfaces()
		}
		mu.Lock()
		ifaceSnap.current = tunCfg.InterfaceName
		if !useIfaceCache {
			ifaceSnap.ifaces = ifaces
			ifaceFetched = now
			ifaceSeqSeen = seqNow
		}
		mu.Unlock()

		mu.RLock()
		useSlow := !slowFetched.IsZero() && now.Sub(slowFetched) < dashSlowTTL
		rep := slowMig
		postVersion := slowPost
		autoRules := slowAuto
		mu.RUnlock()
		if !useSlow {
			rep = a.GetLastMigrationReport()
			postVersion = a.GetPostUpdateVersion()
			autoRules = a.GetAutoUpdateRules()
			mu.Lock()
			slowMig = rep
			slowPost = postVersion
			slowAuto = autoRules
			slowFetched = now
			mu.Unlock()
		}

		mu.RLock()
		p := pal
		payload := noticesData
		loading := noticesLoad
		readIDs := make(map[string]bool, len(noticesRead))
		for id, read := range noticesRead {
			readIDs[id] = read
		}
		historyOpen := showHistory
		selIdx := noticeSelIdx
		mu.RUnlock()

		ifaceText := dashSelectedIfaceLabel(h, tunCfg.InterfaceName, ifaces)

		headerText := p.AccentBold() + Esc(h.T("dashboard.title")) + "[-:-:-]"
		tunStateText := p.MutedTag() + Esc(h.T("common.off")) + "[-:-:-]"
		if ts.Running {
			tunStateText = p.WarnTag() + Esc(h.T("common.running")) + "[-:-:-]"
		}
		coreText := strings.Join([]string{
			KV(h.T("dashboard.run_status"), OKText(p, running, h.T("common.running"), h.T("common.stopped"))),
			KV(h.T("dashboard.work_mode"), p.AccentTag()+Esc(mode)+"[-:-:-]"),
			KV(h.T("dashboard.listen_port"), fmt.Sprintf("%d", port)),
			KV(h.T("dashboard.tun_status"), tunStateText),
		}, "")
		if ts.Message != "" && ts.Message != dashTUNNotRunning {
			tag := p.WarnTag()
			if ts.Running {
				tag = p.MutedTag()
			}
			coreText += "  " + tag + Esc(ts.Message) + "[-:-:-]\n"
		}
		certPath := ca.CertPath
		if certPath == "" {
			certPath = h.T("dashboard.path_pending")
		}
		certText := "  " + OKText(p, ca.Installed, h.T("dashboard.cert_installed"), h.T("dashboard.cert_not_installed")) + "\n\n" +
			"  " + p.MutedTag() + Esc(certPath) + "[-:-:-]\n"
		connText := fmt.Sprintf("  %s%s:%d[-:-:-]\n\n", p.AccentBold(), Esc(addr), port) +
			"  " + p.OKTag() + Esc(h.T("common.ready")) + "[-:-:-]\n"

		showMig := false
		migText := ""
		migH := 0
		if !migDismissed.Load() {
			migText = dashMigrationText(h, p, rep)
			if migText != "" {
				showMig = true
				migH = strings.Count(migText, "\n") + 3
				if migH > 16 {
					migH = 16
				}
			}
		}
		showPost := false
		postText := ""
		if postVersion != "" && !postDismissed.Load() && !autoRules {
			showPost = true
			postText = "  " + p.MutedTag() + Esc(h.T("dashboard.post_update.body")) + "[-:-:-]\n"
		}

		unread := dashUnreadNotices(payload, readIDs, now)
		var banner *app.Notice
		if len(unread) > 0 {
			n := unread[0]
			banner = &n
		}
		var noticeItems []app.Notice
		if payload != nil {
			noticeItems = payload.Notices
		}
		activeCount := dashActiveNoticeCount(payload, now)
		showBanner := !historyOpen && banner != nil
		showStale := payload != nil && payload.Stale
		showHistoryList := historyOpen && len(noticeItems) > 0
		showEmpty := historyOpen && len(noticeItems) == 0
		showNoticeBar := !historyOpen && (banner != nil || (payload != nil && len(noticeItems) > 0))
		showLink := showBanner && banner.Link != ""
		showRead := showBanner
		viewLabel := ""
		if showNoticeBar {
			if banner != nil {
				viewLabel = h.T("notices.view_all")
			} else {
				viewLabel = h.T("notices.history_entry", map[string]any{"count": activeCount})
			}
		}
		linkLabel := ""
		if showLink {
			linkLabel = banner.LinkText
			if linkLabel == "" {
				linkLabel = h.T("notices.link_default")
			}
			linkLabel = Esc(linkLabel)
		}
		readLabel := h.T("notices.mark_read")
		refreshLabel := h.T("notices.refresh")
		if loading {
			refreshLabel = h.T("common.loading")
		}
		closeLabel := h.T("notices.close")
		bannerText := ""
		if showBanner {
			bannerText = dashNoticeBannerText(h, p, *banner, lang, len(unread))
		}
		staleText := ""
		if showStale {
			staleText = "  " + p.WarnTag() + Esc(h.T("notices.stale")) + "[-:-:-]"
		}
		emptyText := ""
		if showEmpty {
			txt := h.T("notices.empty")
			if loading {
				txt = h.T("common.loading")
			}
			emptyText = "  " + p.MutedTag() + Esc(txt) + "[-:-:-]"
		}
		var noticeRows []ListRow
		if showHistoryList {
			for i, n := range noticeItems {
				idx := i
				expired := dashNoticeExpired(n, now)
				title := dashNoticeText(n, lang, "title")
				body := dashNoticeText(n, lang, "body")
				tag := dashNoticeTag(p, n.Level)
				if expired {
					tag = p.MutedTag()
				}
				main := " " + tag + Esc(title) + "[-:-:-]"
				if n.Pinned && !expired {
					main += "  " + p.WarnTag() + Esc(h.T("notices.pinned")) + "[-:-:-]"
				}
				if expired {
					main += "  " + p.MutedTag() + Esc(h.T("notices.expired")) + "[-:-:-]"
				}
				secondary := p.MutedTag() + Esc(dashNoticeTime(n.PublishedAt)) + "[-:-:-]"
				if one := dashOneLine(body); one != "" {
					secondary += " | " + Esc(one)
				}
				noticeRows = append(noticeRows, ListRow{
					Main:      main,
					Secondary: secondary,
					Selected:  func() { selectNoticeAt(idx) },
				})
			}
		}
		detailFor := func(idx int) string {
			if idx < 0 || idx >= len(noticeItems) {
				return ""
			}
			return dashNoticeDetailText(h, p, noticeItems[idx], lang, now)
		}
		layoutSig := fmt.Sprintf("%v:%d:%v:%v:%v:%v:%v:%v:%v",
			showMig, migH, showPost, showBanner, showNoticeBar, showStale,
			historyOpen, showHistoryList, showEmpty)
		noticeBarSig := fmt.Sprintf("%v:%v:%v:%s:%s:%s",
			showNoticeBar, showLink, showRead, linkLabel, viewLabel, readLabel)
		seq := modalSeq.Load()

		isOperating := operating.Load()
		tunBusyFlag := tunBusy.Load()
		proxyEnabled := !isOperating
		sysEnabled := !isOperating
		tunEnabled := ts.Supported && !tunBusyFlag
		ifaceEnabled := !ifaceBusy.Load() && len(ifaces) > 0
		themeSig := fmt.Sprintf("%v:%v:%v:%v:%v:%v:%v:%v",
			proxyEnabled, sysEnabled, tunEnabled, ifaceEnabled,
			running, sp.Managed, ts.Running, loading)

		proxyLabel := h.T("dashboard.proxy_start")
		if running {
			proxyLabel = h.T("dashboard.proxy_stop")
		}
		if isOperating {
			proxyLabel = h.T("common.loading")
		}
		onOff := h.T("common.off")
		if sp.Managed {
			onOff = h.T("common.on")
		}
		sysLabel := h.T("dashboard.sys_proxy") + ": " + onOff
		if isOperating {
			sysLabel = h.T("dashboard.sys_proxy") + ": " + h.T("common.loading")
		}
		tunOnOff := h.T("common.off")
		if ts.Running {
			tunOnOff = h.T("common.on")
		}
		tunLabel := h.T("dashboard.tun_status") + ": " + tunOnOff
		if tunBusyFlag {
			tunLabel = h.T("dashboard.tun_status") + ": " + h.T("common.loading")
		}

		focus := []tview.Primitive{}
		if proxyEnabled {
			focus = append(focus, proxyBtn)
		}
		if sysEnabled {
			focus = append(focus, sysBtn)
		}
		if tunEnabled {
			focus = append(focus, tunBtn)
		}
		if ifaceEnabled {
			focus = append(focus, ifaceBtn)
		}
		if !historyOpen {
			if showBanner {
				focus = append(focus, noticeBanner)
			}
			if showNoticeBar {
				if showLink {
					focus = append(focus, noticeLinkBtn)
				}
				if viewLabel != "" {
					focus = append(focus, noticeViewBtn)
				}
				if showRead {
					focus = append(focus, noticeReadBtn)
				}
			}
		}
		if showMig {
			focus = append(focus, migView, migCloseBtn)
		}
		if showPost {
			focus = append(focus, postView, postCloseBtn)
		}
		if historyOpen {
			if showHistoryList {
				focus = append(focus, noticeList)
			}
			if !loading {
				focus = append(focus, noticeRefreshBtn)
			}
			focus = append(focus, noticeCloseBtn)
		}
		focus = append(focus, viewBtn)
		mu.Lock()
		focusChanged := !SameFocus(focus, lastFocus)
		if focusChanged {
			lastFocus = append([]tview.Primitive(nil), focus...)
		}
		mu.Unlock()
		var focusOut []tview.Primitive
		if focusChanged {
			focusOut = focus
		}

		return State{
			Labels: []string{proxyLabel, sysLabel, tunLabel, ifaceText},
			Focus:  focusOut,
			Apply: func() {
				if needNoticeLoad {
					startNoticesLoad(h, false)
				}
				if ts.Message != "" && ts.Message != dashTUNNotRunning && ts.Message != lastTUNMsg {
					lastTUNMsg = ts.Message
					if !ts.Running {
						h.Log(h.T("dashboard.notifications.tun_failed") + ": " + ts.Message)
					}
				}
				if headerText != lastHeader {
					header.SetText(headerText)
					lastHeader = headerText
				}
				if coreText != lastCore {
					coreCard.SetText(coreText)
					lastCore = coreText
				}
				if certText != lastCert {
					certCard.SetText(certText)
					lastCert = certText
				}
				if connText != lastConn {
					connCard.SetText(connText)
					lastConn = connText
				}
				if showMig && migText != lastMig {
					migView.SetText(migText)
					lastMig = migText
				}
				if showPost && postText != lastPost {
					postView.SetText(postText)
					lastPost = postText
				}
				if showBanner && bannerText != lastBanner {
					noticeBanner.SetText(bannerText)
					lastBanner = bannerText
				}
				if showStale && staleText != lastStale {
					noticeStale.SetText(staleText)
					lastStale = staleText
				}
				if showEmpty && emptyText != lastEmpty {
					noticeEmpty.SetText(emptyText)
					lastEmpty = emptyText
				}
				titles := []struct {
					box  *tview.TextView
					text string
				}{
					{coreCard, " " + h.T("dashboard.core_status") + " "},
					{certCard, " " + h.T("dashboard.cert_status") + " "},
					{connCard, " " + h.T("dashboard.conn_info") + " "},
					{migView, " " + h.T("dashboard.migration_report.title") + " "},
					{postView, " " + h.T("dashboard.post_update.title") + " "},
					{noticeBanner, " " + h.T("notices.title") + " "},
					{noticeEmpty, " " + h.T("notices.title") + " "},
				}
				for _, it := range titles {
					if it.box.GetTitle() != it.text {
						it.box.SetTitle(it.text)
					}
				}
				if noticeList.GetTitle() != " "+h.T("notices.title")+" " {
					noticeList.SetTitle(" " + h.T("notices.title") + " ")
				}
				if noticeBarSig != lastNoticeBar {
					noticeBar.Clear()
					if showNoticeBar {
						addBtn := func(b *tview.Button, label string) {
							noticeBar.AddItem(b, ButtonWidth(label), 0, true)
							noticeBar.AddItem(nil, 1, 0, false)
						}
						if showLink {
							SetButtonLabel(noticeLinkBtn, linkLabel)
							addBtn(noticeLinkBtn, linkLabel)
						}
						if viewLabel != "" {
							SetButtonLabel(noticeViewBtn, viewLabel)
							addBtn(noticeViewBtn, viewLabel)
						}
						if showRead {
							SetButtonLabel(noticeReadBtn, readLabel)
							addBtn(noticeReadBtn, readLabel)
						}
					}
					lastNoticeBar = noticeBarSig
				}
				btnLabels := []struct {
					btn *tview.Button
					txt string
				}{
					{proxyBtn, proxyLabel},
					{sysBtn, sysLabel},
					{tunBtn, tunLabel},
					{ifaceBtn, ifaceText},
					{viewBtn, h.T("common.view")},
					{migCloseBtn, h.T("common.close")},
					{postCloseBtn, h.T("common.close")},
					{noticeRefreshBtn, refreshLabel},
					{noticeCloseBtn, closeLabel},
				}
				for _, it := range btnLabels {
					SetButtonLabel(it.btn, it.txt)
				}
				topBar.ResizeItem(proxyBtn, ButtonWidth(proxyLabel), 0)
				topBar.ResizeItem(sysBtn, ButtonWidth(sysLabel), 0)
				topBar.ResizeItem(tunBtn, ButtonWidth(tunLabel), 0)
				topBar.ResizeItem(ifaceBtn, ButtonWidth(ifaceText), 0)
				certCol.ResizeItem(viewBtn, ButtonWidth(h.T("common.view")), 0)
				migWrap.ResizeItem(migCloseBtn, ButtonWidth(h.T("common.close")), 0)
				postWrap.ResizeItem(postCloseBtn, ButtonWidth(h.T("common.close")), 0)
				noticeHistoryBar.ResizeItem(noticeRefreshBtn, ButtonWidth(refreshLabel), 0)
				noticeHistoryBar.ResizeItem(noticeCloseBtn, ButtonWidth(closeLabel), 0)
				if themeSig != lastTheme {
					dashSetButtonTheme(proxyBtn, p, proxyEnabled, running)
					dashSetButtonTheme(sysBtn, p, sysEnabled, sp.Managed)
					dashSetButtonTheme(tunBtn, p, tunEnabled, ts.Running)
					dashSetButtonTheme(ifaceBtn, p, ifaceEnabled, false)
					SetButtonTheme(viewBtn, p, true)
					SetButtonTheme(migCloseBtn, p, true)
					SetButtonTheme(postCloseBtn, p, true)
					SetButtonTheme(noticeLinkBtn, p, true)
					SetButtonTheme(noticeViewBtn, p, true)
					SetButtonTheme(noticeReadBtn, p, true)
					dashSetButtonTheme(noticeRefreshBtn, p, !loading, false)
					SetButtonTheme(noticeCloseBtn, p, true)
					proxyBtn.SetDisabled(!proxyEnabled)
					sysBtn.SetDisabled(!sysEnabled)
					tunBtn.SetDisabled(!tunEnabled)
					ifaceBtn.SetDisabled(!ifaceEnabled)
					noticeRefreshBtn.SetDisabled(loading)
					lastTheme = themeSig
				}
				if historyOpen && showHistoryList {
					applying = true
					SyncList(noticeList, noticeRows)
					applying = false
					idx := noticeList.GetCurrentItem()
					if idx < 0 {
						idx = 0
					}
					if idx >= len(noticeItems) {
						idx = len(noticeItems) - 1
					}
					if idx != selIdx {
						mu.Lock()
						noticeSelIdx = idx
						mu.Unlock()
					}
					if dt := detailFor(idx); dt != lastDetail {
						noticeDetail.SetText(dt)
						lastDetail = dt
					}
				}
				if layoutSig != lastLayout {
					layout(showMig, migH, showPost, showBanner, showNoticeBar, showStale,
						historyOpen, showHistoryList, showEmpty)
					lastLayout = layoutSig
				}
				if seq != lastSeq {
					lastSeq = seq
					if info := pendingOcc.Load(); info != nil {
						showDashPortPicker(h, info, &operating, clearOcc)
					}
				}
			},
		}
	}

	page.Theme = func(p Palette) {
		mu.Lock()
		pal = p
		mu.Unlock()
		lastTheme = ""
		header.SetTextColor(p.Text).SetBackgroundColor(p.BG)
		for _, box := range []*tview.TextView{
			coreCard, certCard, connCard, migView, postView,
			noticeBanner, noticeDetail, noticeEmpty,
		} {
			box.SetTextColor(p.Text).
				SetBackgroundColor(p.Panel).
				SetBorderColor(p.Border).
				SetTitleColor(p.Text)
		}
		noticeStale.SetTextColor(p.Text).SetBackgroundColor(p.BG)
		noticeList.SetMainTextColor(p.Text).
			SetSecondaryTextColor(p.Muted).
			SetSelectedTextColor(p.AccentText).
			SetSelectedBackgroundColor(p.Accent).
			SetBackgroundColor(p.Panel).
			SetBorderColor(p.Border).
			SetTitleColor(p.Text)
		for _, flex := range []*tview.Flex{view, topBar, cards, certCol, migWrap, postWrap, noticeBar, noticeHistoryBar} {
			flex.SetBackgroundColor(p.BG)
		}
		ThemeButtons(p, allButtons)
		disabled := tcell.StyleDefault.Background(p.Bar).Foreground(p.Muted)
		for _, b := range allButtons {
			b.SetDisabledStyle(disabled)
		}
	}
	return page
}

func dashSetButtonTheme(b *tview.Button, p Palette, enabled, active bool) {
	if b == nil {
		return
	}
	normal, act := ButtonStyles(p)
	disabled := tcell.StyleDefault.Background(p.Bar).Foreground(p.Muted)
	if !enabled {
		normal = disabled
		act = disabled
	} else if active {
		normal = tcell.StyleDefault.Background(p.OK).Foreground(p.AccentText)
	}
	b.SetStyle(normal).SetActivatedStyle(act).SetDisabledStyle(disabled)
}

func dashNoticeText(n app.Notice, lang, field string) string {
	var base, en, ru string
	if field == "title" {
		base, en, ru = n.Title, n.TitleEN, n.TitleRU
	} else {
		base, en, ru = n.Body, n.BodyEN, n.BodyRU
	}
	switch lang {
	case "en":
		if en != "" {
			return en
		}
	case "ru":
		if ru != "" {
			return ru
		}
	}
	return base
}

func dashNoticeTime(raw string) string {
	if raw == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Local().Format("2006-01-02 15:04")
		}
	}
	return raw
}

func dashNoticeExpired(n app.Notice, now time.Time) bool {
	if n.ExpiresAt == "" {
		return false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, n.ExpiresAt); err == nil {
			return !t.After(now)
		}
	}
	return false
}

func dashNoticeTag(p Palette, level string) string {
	switch strings.ToLower(level) {
	case "critical":
		return p.BadTag()
	case "important":
		return p.WarnTag()
	default:
		return p.AccentTag()
	}
}

func dashUnreadNotices(payload *app.NoticesPayload, read map[string]bool, now time.Time) []app.Notice {
	if payload == nil {
		return nil
	}
	out := make([]app.Notice, 0, len(payload.Notices))
	for _, n := range payload.Notices {
		if n.ID == "" || read[n.ID] || dashNoticeExpired(n, now) {
			continue
		}
		out = append(out, n)
	}
	return out
}

func dashFirstUnread(payload *app.NoticesPayload, read map[string]bool, now time.Time) *app.Notice {
	unread := dashUnreadNotices(payload, read, now)
	if len(unread) == 0 {
		return nil
	}
	n := unread[0]
	return &n
}

func dashActiveNoticeCount(payload *app.NoticesPayload, now time.Time) int {
	if payload == nil {
		return 0
	}
	count := 0
	for _, n := range payload.Notices {
		if !dashNoticeExpired(n, now) {
			count++
		}
	}
	return count
}

func dashOneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func dashNoticeBannerText(h Host, p Palette, n app.Notice, lang string, unread int) string {
	var b strings.Builder
	b.WriteString("  " + dashNoticeTag(p, n.Level) + Esc(dashNoticeText(n, lang, "title")) + "[-:-:-]")
	if n.Pinned {
		b.WriteString("  " + p.WarnTag() + Esc(h.T("notices.pinned")) + "[-:-:-]")
	}
	if unread > 1 {
		b.WriteString("  " + p.MutedTag() +
			Esc(h.T("notices.more_unread", map[string]any{"count": unread - 1})) + "[-:-:-]")
	}
	b.WriteString("\n")
	if body := dashNoticeText(n, lang, "body"); body != "" {
		b.WriteString("  " + Esc(body) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func dashNoticeDetailText(h Host, p Palette, n app.Notice, lang string, now time.Time) string {
	var b strings.Builder
	tag := dashNoticeTag(p, n.Level)
	if dashNoticeExpired(n, now) {
		tag = p.MutedTag()
	}
	b.WriteString("  " + tag + Esc(dashNoticeText(n, lang, "title")) + "[-:-:-]")
	if n.Pinned && !dashNoticeExpired(n, now) {
		b.WriteString("  " + p.WarnTag() + Esc(h.T("notices.pinned")) + "[-:-:-]")
	}
	if dashNoticeExpired(n, now) {
		b.WriteString("  " + p.MutedTag() + Esc(h.T("notices.expired")) + "[-:-:-]")
	}
	b.WriteString("\n")
	if published := dashNoticeTime(n.PublishedAt); published != "" {
		b.WriteString("  " + p.MutedTag() + Esc(published) + "[-:-:-]\n")
	}
	if body := dashNoticeText(n, lang, "body"); body != "" {
		b.WriteString("  " + Esc(body) + "\n")
	}
	if n.Link != "" {
		linkLabel := n.LinkText
		if linkLabel == "" {
			linkLabel = h.T("notices.link_default")
		}
		b.WriteString("  " + p.AccentTag() + Esc(linkLabel) + "[-:-:-]: " + p.MutedTag() + Esc(n.Link) + "[-:-:-]\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func dashMigrationText(h Host, pal Palette, rep proxy.MigrationReport) string {
	if len(rep.Errors)+len(rep.Warnings)+len(rep.Changes) == 0 {
		return ""
	}
	var b strings.Builder
	groups := []struct {
		title string
		tag   string
		items []string
	}{
		{h.T("dashboard.migration_report.errors"), pal.BadTag(), rep.Errors},
		{h.T("dashboard.migration_report.warnings"), pal.WarnTag(), rep.Warnings},
		{h.T("dashboard.migration_report.changes"), pal.Bold(), rep.Changes},
	}
	for _, g := range groups {
		if len(g.items) == 0 {
			continue
		}
		b.WriteString(g.tag + Esc(g.title) + "[-:-:-]\n")
		for _, item := range g.items {
			b.WriteString("  " + g.tag + Esc(item) + "[-:-:-]\n")
		}
	}
	if len(rep.BackupPaths) > 0 {
		b.WriteString(pal.MutedTag() + Esc(h.T("dashboard.migration_report.backups")) + ": " +
			Esc(strings.Join(rep.BackupPaths, " / ")) + "[-:-:-]\n")
	}
	return b.String()
}

func dashPortSummary(h Host, info *dashOccupant) string {
	if info == nil {
		return h.T("dashboard.listen_port")
	}
	if info.pid <= 0 {
		return h.T("dashboard.port_occupied.excluded_range", map[string]any{"port": info.port, "name": info.name})
	}
	name := info.name
	if name == "" {
		name = h.T("dashboard.port_occupied.unknown_process")
	}
	return h.T("dashboard.port_occupied.occupied_by", map[string]any{"port": info.port, "name": name, "pid": info.pid})
}

// showDashPortPicker renders the port-occupied modal via Host.ShowPicker when
// pendingOcc is non-nil. Must be called on the UI thread (from State.Apply).
func showDashPortPicker(h Host, info *dashOccupant, operating *atomic.Bool, clear func(Host)) {
	if h == nil || info == nil {
		return
	}
	title := h.T("dashboard.port_occupied.title_occupied")
	desc := h.T("dashboard.port_occupied.occupied_desc")
	summary := dashPortSummary(h, info)
	if info.pid <= 0 {
		title = h.T("dashboard.port_occupied.title_unavailable")
		desc = h.T("dashboard.port_occupied.excluded_desc")
		h.ShowPicker(title, []Option{{
			Label: h.T("dashboard.port_occupied.ok"),
			Hint:  summary + " / " + desc,
			OnSelect: func() {
				clear(h)
			},
		}})
		return
	}
	h.ShowPicker(title, []Option{
		{
			Label: h.T("dashboard.port_occupied.kill_and_retry"),
			Hint:  summary + " / " + desc,
			OnSelect: func() {
				clear(h)
				if operating == nil || !operating.CompareAndSwap(false, true) {
					return
				}
				go func() {
					defer func() {
						operating.Store(false)
						h.Refresh()
					}()
					if err := h.App().KillPortOccupant(info.port, info.pid); err != nil {
						h.Log(h.T("dashboard.notifications.kill_process_failed") + ": " + err.Error())
						return
					}
					time.Sleep(400 * time.Millisecond)
					if err := h.App().StartProxy(); err != nil {
						h.Log(h.T("dashboard.notifications.kill_process_failed") + ": " + err.Error())
					}
				}()
			},
		},
		{
			Label: h.T("common.cancel"),
			OnSelect: func() {
				clear(h)
			},
		},
	})
}

func waitDashTUN(h Host, want bool, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	delay := 300 * time.Millisecond
	for time.Now().Before(deadline) {
		if h.App().GetTUNStatus().Running == want {
			return true
		}
		time.Sleep(delay)
		delay += 200 * time.Millisecond
		if delay > 1500*time.Millisecond {
			delay = 1500 * time.Millisecond
		}
	}
	return h.App().GetTUNStatus().Running == want
}

// dashIfaceLabel mirrors Dashboard.tsx ifaceLabel: name / address / tags,
// joined with "/" so no decorative symbols leak into the TUI.
func dashIfaceLabel(h Host, d netiface.Descriptor, own bool) string {
	segs := []string{d.Name}
	if len(d.IPv4) > 0 {
		segs = append(segs, d.IPv4[0])
	} else if len(d.IPv6) > 0 {
		segs = append(segs, d.IPv6[0])
	}
	tags := []string{}
	if !d.Physical {
		tags = append(tags, h.T("dashboard.outbound_interface_virtual"))
	}
	if own {
		tags = append(tags, h.T("dashboard.outbound_interface_own"))
	}
	if d.DefaultRoute {
		tags = append(tags, h.T("dashboard.outbound_interface_default"))
	}
	if len(tags) > 0 {
		segs = append(segs, strings.Join(tags, "/"))
	}
	return strings.Join(segs, " / ")
}

func dashSelectedIfaceLabel(h Host, cur string, ifaces []netiface.Descriptor) string {
	if cur == "" {
		return h.T("dashboard.outbound_interface_smart")
	}
	for _, d := range ifaces {
		if strings.EqualFold(d.Name, cur) {
			return Esc(dashIfaceLabel(h, d, strings.Contains(strings.ToLower(d.Name), "snishaper")))
		}
	}
	return Esc(cur)
}

func dashApplyInterface(h Host, name, prev string, busy *atomic.Bool, invalidate func()) func() {
	return func() {
		if name == prev || busy == nil || !busy.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer func() {
				if invalidate != nil {
					invalidate()
				}
				busy.Store(false)
				h.Refresh()
			}()
			if err := h.App().SetTUNInterface(name); err != nil {
				detail := err.Error()
				if rbErr := h.App().SetTUNInterface(prev); rbErr != nil {
					detail += " / " + rbErr.Error()
				}
				h.Log(h.T("dashboard.outbound_interface_failed") + ": " + detail)
				return
			}
			applied := name
			if applied == "" {
				applied = h.T("dashboard.outbound_interface_smart")
			}
			h.Log(h.T("dashboard.outbound_interface_applied") + ": " + applied)
		}()
	}
}

// openInterfacePicker mirrors the outbound interface Select in Dashboard.tsx:
// smart choice plus grouped physical, virtual and disabled own adapters. It
// reads the refreshed snapshot only; no App calls occur on the UI thread.
func openInterfacePicker(h Host, snap dashIfaceSnapshot, busy *atomic.Bool, invalidate func()) {
	cur := snap.current
	options := []Option{{
		Label:    h.T("dashboard.outbound_interface_smart"),
		Hint:     h.T("dashboard.outbound_interface_hint"),
		Selected: cur == "",
		OnSelect: dashApplyInterface(h, "", cur, busy, invalidate),
	}}
	var physical, virtual, own []netiface.Descriptor
	for _, d := range snap.ifaces {
		isOwn := strings.Contains(strings.ToLower(d.Name), "snishaper")
		switch {
		case isOwn:
			own = append(own, d)
		case d.Physical:
			physical = append(physical, d)
		default:
			virtual = append(virtual, d)
		}
	}
	groups := []struct {
		title string
		items []netiface.Descriptor
		own   bool
	}{
		{h.T("dashboard.outbound_interface"), physical, false},
		{h.T("dashboard.outbound_interface_virtual"), virtual, false},
		{h.T("dashboard.outbound_interface_own"), own, true},
	}
	for _, g := range groups {
		for i, d := range g.items {
			opt := Option{
				Label:    dashIfaceLabel(h, d, g.own),
				Selected: strings.EqualFold(cur, d.Name),
				Disabled: g.own,
			}
			if i == 0 {
				opt.Group = g.title
			}
			if !g.own {
				if d.CurrentOutbound {
					opt.Hint = h.T("dashboard.outbound_interface_auto_pick")
				}
				opt.OnSelect = dashApplyInterface(h, d.Name, cur, busy, invalidate)
			}
			options = append(options, opt)
		}
	}
	h.ShowPicker(h.T("dashboard.outbound_interface"), options)
}

// NewCard builds a titled card box for multi-card page layouts.
func NewCard(title string) *tview.TextView { return newCard(title) }

func newCard(title string) *tview.TextView {
	v := tview.NewTextView().SetDynamicColors(true).SetWrap(true)
	v.SetBorder(true).
		SetBorderPadding(1, 0, 1, 1).
		SetTitle(" " + title + " ").
		SetTitleAlign(tview.AlignLeft)
	return v
}
