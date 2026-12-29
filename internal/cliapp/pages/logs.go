package pages

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

var (
	logLineRe = regexp.MustCompile(`^(\d{4}/\d{2}/\d{2}) (\d{2}:\d{2}:\d{2})(?:\.\d+)?\s+(.*)$`)
	logErrRe  = regexp.MustCompile(`(?i)error|failed|panic`)
	logWarnRe = regexp.MustCompile(`(?i)warn`)
)

func logButtonWidth(labels ...string) int {
	w := 0
	for _, l := range labels {
		if bw := ButtonWidth(l); bw > w {
			w = bw
		}
	}
	return w
}

func logFormatBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	return FormatBytes(n)
}

// Logs mirrors frontend/src/pages/Logs.tsx. Refresh reads the core log
// snapshot and builds a State; all widget writes happen in State.Apply.
func Logs(host Host, logView *tview.TextView) *Page {
	if logView == nil {
		logView = tview.NewTextView().SetDynamicColors(false).SetScrollable(true).SetWrap(true)
	}

	var (
		mu                  sync.Mutex
		paused              bool
		togglingCapture     bool
		diagExporting       bool
		diagPreviewPending  bool
		diagOpen            bool
		diagClosePending    bool
		diagError           string
		diagPreviewSeq      int
		diagPreviewReady    bool
		diagPreviewText     string
		follow              = true
		newSinceAway        int
		lastRawText         string
		rawLines            []string
		frozenLines         []string
		lastFiltered        []string
		clearPending        bool
		clearSearchPending  bool
		scrollTopPending    bool
		scrollEndPending    bool
		suppressSearchInput bool
		refreshGen          uint64
		appliedGen          uint64
	)

	enabledNow := func(h Host) bool {
		return h != nil && h.App() != nil && h.App().IsLogCaptureEnabled()
	}
	// Optional because the shared Host interface currently has no focus setter.
	type focusSetter interface{ SetFocus(tview.Primitive) }
	setFocus := func(h Host, p tview.Primitive) {
		if fs, ok := h.(focusSetter); ok {
			fs.SetFocus(p)
		}
	}
	refreshUI := func() {
		if host != nil {
			host.Refresh()
		}
	}

	body := tview.NewTextView().SetDynamicColors(true).SetScrollable(true).SetWrap(true)
	body.SetBorder(true).SetTitle(" " + label(host, "logs.title") + " ").SetTitleAlign(tview.AlignLeft)
	search := tview.NewInputField().SetPlaceholder(label(host, "logs.search_placeholder"))

	scrollGeom := func() (scrollable, atBottom bool, row int) {
		_, _, _, height := body.GetInnerRect()
		maxRow := body.GetWrappedLineCount() - height
		if maxRow < 0 {
			maxRow = 0
		}
		row, _ = body.GetScrollOffset()
		return maxRow > 0, maxRow <= 0 || row >= maxRow, row
	}

	actionWidths := func(h Host) []int {
		return []int{
			logButtonWidth(label(h, "logs.capture"), label(h, "logs.stop_capture")),
			logButtonWidth(label(h, "logs.pause"), label(h, "logs.resume")),
			logButtonWidth(label(h, "logs.scroll_top")),
			logButtonWidth(label(h, "logs.clear")),
			logButtonWidth(label(h, "logs.export")),
			logButtonWidth(label(h, "logs.diag_button"), label(h, "logs.diag_exporting"), label(h, "logs.diag_export")),
		}
	}

	startDiagExport := func(h Host) {
		if h == nil || h.App() == nil {
			if h != nil {
				h.Log(h.T("logs.diag_failed"))
			}
			return
		}
		mu.Lock()
		if diagExporting || diagPreviewPending {
			mu.Unlock()
			return
		}
		diagExporting = true
		diagError = ""
		mu.Unlock()
		h.Refresh()
		app := h.App()
		go func() {
			path, err := app.ExportDiagnostics()
			if err != nil || path == "" {
				msg := h.T("logs.diag_failed")
				mu.Lock()
				diagExporting = false
				diagError = msg
				mu.Unlock()
				h.Log(msg)
				h.Refresh()
				return
			}
			mu.Lock()
			diagExporting = false
			diagOpen = false
			diagPreviewReady = false
			diagClosePending = true
			diagError = ""
			mu.Unlock()
			app.RevealDiagnosticsExport(path)
			h.Log(h.T("logs.diag_success") + " " + path)
			h.Refresh()
		}()
	}

	closeDiag := func(h Host) {
		mu.Lock()
		diagOpen = false
		diagPreviewReady = false
		diagClosePending = true
		diagError = ""
		mu.Unlock()
		if h != nil {
			h.Refresh()
		}
	}

	initWidths := actionWidths(host)
	actions := []Action{
		{Label: label(host, "logs.capture"), Width: initWidths[0], Run: func(h Host) {
			mu.Lock()
			if togglingCapture {
				mu.Unlock()
				return
			}
			togglingCapture = true
			mu.Unlock()
			h.Refresh()
			go func() {
				defer func() {
					mu.Lock()
					togglingCapture = false
					mu.Unlock()
					h.Refresh()
				}()
				if h.App() == nil {
					h.Log(h.T("common.failed"))
					return
				}
				wasEnabled := h.App().IsLogCaptureEnabled()
				var err error
				if wasEnabled {
					err = h.App().StopLogCapture()
				} else {
					err = h.App().StartLogCapture()
				}
				if err != nil {
					h.Log(h.T("common.failed") + " " + err.Error())
					return
				}
				mu.Lock()
				if !wasEnabled {
					paused = false
					frozenLines = nil
					lastFiltered = nil
					follow = true
					newSinceAway = 0
					lastRawText = ""
					rawLines = nil
				}
				mu.Unlock()
			}()
		}},
		{Label: label(host, "logs.pause"), Width: initWidths[1], Run: func(h Host) {
			if !enabledNow(h) {
				return
			}
			mu.Lock()
			if !paused {
				frozenLines = append([]string(nil), rawLines...)
			}
			paused = !paused
			mu.Unlock()
			h.Refresh()
		}},
		{Label: label(host, "logs.scroll_top"), Width: initWidths[2], Run: func(h Host) {
			scrollable, _, row := scrollGeom()
			if !scrollable || row <= 0 {
				return
			}
			mu.Lock()
			follow = false
			scrollTopPending = true
			mu.Unlock()
			h.Refresh()
		}},
		{Label: label(host, "logs.clear"), Width: initWidths[3], Run: func(h Host) {
			go func() {
				if h.App() != nil {
					if err := h.App().ClearLogs(); err != nil {
						h.Log(h.T("common.failed") + " " + err.Error())
						return
					}
				}
				mu.Lock()
				clearPending = true
				lastRawText = ""
				rawLines = nil
				frozenLines = nil
				lastFiltered = nil
				newSinceAway = 0
				follow = true
				mu.Unlock()
				h.Refresh()
			}()
		}},
		{Label: label(host, "logs.export"), Width: initWidths[4], Run: func(h Host) {
			mu.Lock()
			lines := append([]string(nil), lastFiltered...)
			mu.Unlock()
			if !enabledNow(h) || len(lines) == 0 {
				return
			}
			defName := "snishaper-logs-" + time.Now().UTC().Format("2006-01-02-15-04-05") + ".txt"
			h.ShowForm(h.T("logs.export"), []Field{{
				Key:         "path",
				Label:       h.T("logs.export"),
				Initial:     defName,
				Placeholder: defName,
			}}, func(values map[string]string) {
				path := strings.TrimSpace(values["path"])
				if path == "" {
					path = defName
				}
				mu.Lock()
				lines := append([]string(nil), lastFiltered...)
				mu.Unlock()
				if len(lines) == 0 {
					h.Log(h.T("common.failed"))
					return
				}
				go func() {
					dir := filepath.Dir(path)
					if dir != "" && dir != "." {
						if err := os.MkdirAll(dir, 0o755); err != nil {
							h.Log(h.T("common.failed") + " " + err.Error())
							return
						}
					}
					f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
					if err != nil {
						h.Log(h.T("common.failed") + " " + err.Error())
						return
					}
					_, werr := f.WriteString(strings.Join(lines, "\n"))
					cerr := f.Close()
					if werr != nil {
						h.Log(h.T("common.failed") + " " + werr.Error())
						return
					}
					if cerr != nil {
						h.Log(h.T("common.failed") + " " + cerr.Error())
						return
					}
					h.Log(h.T("logs.export") + " " + path)
					h.Refresh()
				}()
			})
		}},
		{Label: label(host, "logs.diag_button"), Width: initWidths[5], Run: func(h Host) {
			if h == nil || h.App() == nil {
				if h != nil {
					h.Log(h.T("logs.diag_failed"))
				}
				return
			}
			mu.Lock()
			if diagExporting || diagPreviewPending || diagOpen {
				mu.Unlock()
				return
			}
			diagPreviewPending = true
			diagPreviewSeq++
			diagPreviewReady = false
			diagError = ""
			mu.Unlock()
			h.Refresh()
			app := h.App()
			go func() {
				preview := app.PreviewDiagnosticsExport()
				redactedLabels := map[string]string{
					"api_key":         h.T("logs.diag_redacted_api_key"),
					"url_credentials": h.T("logs.diag_redacted_url_credentials"),
					"query_token":     h.T("logs.diag_redacted_query_token"),
					"bearer":          h.T("logs.diag_redacted_bearer"),
				}
				var b strings.Builder
				b.WriteString(h.T("logs.diag_hint") + "\n\n")
				b.WriteString(h.T("logs.diag_files_title") + "\n")
				for _, f := range preview.Files {
					b.WriteString("  " + f.Name + "  " + logFormatBytes(f.Size) + "  " + f.Description + "\n")
				}
				b.WriteString("\n" + h.T("logs.diag_redacted_title") + "\n")
				for _, k := range preview.RedactedFields {
					lbl := redactedLabels[k]
					if lbl == "" {
						lbl = k
					}
					b.WriteString("  " + lbl + "\n")
				}
				mu.Lock()
				diagPreviewText = strings.TrimRight(b.String(), "\n")
				diagPreviewReady = true
				diagOpen = true
				diagPreviewPending = false
				mu.Unlock()
				h.Refresh()
			}()
		}},
	}
	bar, buttons := NewActionBar(host, actions)

	clearSearch := tview.NewButton(label(host, "common.clear"))
	clearSearch.SetSelectedFunc(func() {
		if clearSearch.IsDisabled() {
			return
		}
		mu.Lock()
		clearSearchPending = true
		mu.Unlock()
		refreshUI()
	})
	search.SetChangedFunc(func(string) {
		mu.Lock()
		suppressed := suppressSearchInput
		mu.Unlock()
		if suppressed {
			return
		}
		refreshUI()
	})
	body.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		if ev == nil {
			return nil
		}
		scrollable, _, row := scrollGeom()
		away, down := false, false
		switch ev.Key() {
		case tcell.KeyUp, tcell.KeyPgUp, tcell.KeyHome:
			away = true
		case tcell.KeyDown, tcell.KeyPgDn, tcell.KeyEnd:
			down = true
		case tcell.KeyRune:
			switch ev.Rune() {
			case 'k', 'g':
				away = true
			case 'j', 'G':
				down = true
			}
		}
		if away && scrollable && row > 0 {
			mu.Lock()
			changed := follow
			follow = false
			newSinceAway = 0
			mu.Unlock()
			if changed {
				refreshUI()
			}
		}
		if down {
			refreshUI()
		}
		return ev
	})

	status := tview.NewTextView().SetDynamicColors(true)
	latestBtn := tview.NewButton(label(host, "logs.latest"))
	latestBtn.SetSelectedFunc(func() {
		if latestBtn.IsDisabled() {
			return
		}
		mu.Lock()
		follow = true
		newSinceAway = 0
		scrollEndPending = true
		mu.Unlock()
		refreshUI()
	})
	allButtons := append(append([]*tview.Button(nil), buttons...), clearSearch, latestBtn)
	latestWidth := logButtonWidth("+999 " + label(host, "logs.latest"))
	initialFlags := [8]bool{true, enabledNow(host), true, true, false, true, false, true}
	btnEnabled := initialFlags
	lastActionWidths := append([]int(nil), initWidths...)
	var lastDiagExportWidth, lastDiagCancelWidth int

	searchRow := tview.NewFlex()
	searchRow.AddItem(search, 0, 1, false)
	searchRow.AddItem(clearSearch, logButtonWidth(label(host, "common.clear")), 0, false)
	statusRow := tview.NewFlex()
	statusRow.AddItem(status, 0, 1, false)

	view := tview.NewFlex().SetDirection(tview.FlexRow)
	view.AddItem(bar, 1, 0, false)
	view.AddItem(searchRow, 1, 0, false)
	view.AddItem(body, 0, 1, false)
	view.AddItem(statusRow, 1, 0, false)

	diagPageKey := "diag"
	pagesRoot := tview.NewPages()
	pagesRoot.AddPage("main", view, true, true)
	diagView := tview.NewTextView().SetDynamicColors(false).SetScrollable(true).SetWrap(true)
	diagView.SetBorder(true)
	diagStatus := tview.NewTextView().SetDynamicColors(true)
	diagExportBtn := tview.NewButton(label(host, "logs.diag_export"))
	diagCancelBtn := tview.NewButton(label(host, "common.cancel"))
	diagExportBtn.SetSelectedFunc(func() {
		if diagExportBtn.IsDisabled() {
			return
		}
		startDiagExport(host)
	})
	diagCancelBtn.SetSelectedFunc(func() {
		if diagCancelBtn.IsDisabled() {
			return
		}
		closeDiag(host)
	})
	diagBtnRow := tview.NewFlex()
	diagBtnRow.AddItem(nil, 0, 1, false)
	diagBtnRow.AddItem(diagCancelBtn, logButtonWidth(label(host, "common.cancel")), 0, true)
	diagBtnRow.AddItem(nil, 1, 0, false)
	diagBtnRow.AddItem(diagExportBtn, logButtonWidth(label(host, "logs.diag_export")), 0, true)
	diagBtnRow.AddItem(nil, 0, 1, false)
	diagBox := tview.NewFlex().SetDirection(tview.FlexRow)
	diagBox.AddItem(diagView, 0, 1, false)
	diagBox.AddItem(diagStatus, 1, 0, false)
	diagBox.AddItem(diagBtnRow, 1, 0, true)
	diagModal := tview.NewFlex()
	diagModal.AddItem(nil, 0, 1, false)
	diagModal.AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(diagBox, 22, 1, true).
		AddItem(nil, 0, 1, false), 76, 0, true)
	diagModal.AddItem(nil, 0, 1, false)

	buildFocus := func(showLatest, showModal bool) []tview.Primitive {
		if showModal {
			return []tview.Primitive{diagView, diagExportBtn, diagCancelBtn}
		}
		chain := make([]tview.Primitive, 0, len(buttons)+4)
		chain = append(chain, buttonsToPrimitives(buttons)...)
		chain = append(chain, search, clearSearch, body)
		if showLatest {
			chain = append(chain, latestBtn)
		}
		return chain
	}

	var (
		pal             Palette
		themed          bool
		lastBody        string
		lastStatus      string
		lastPlaceholder string
		lastClearLabel  string
		lastLatestLabel string
		lastDiagText    string
		diagShownSeq    int
		latestShown     bool
		lastBtnTheme    [8]bool
		lastDiagTitle   string
		lastDiagStatus  string
	)

	setBtnState := func(b *tview.Button, enabled bool, p Palette) {
		if b == nil {
			return
		}
		normal, active := ButtonStyles(p)
		if !enabled {
			normal = tcell.StyleDefault.Background(p.Bar).Foreground(p.Muted)
			active = normal
		}
		b.SetStyle(normal).SetActivatedStyle(active).SetDisabledStyle(normal).SetDisabled(!enabled)
	}

	applyDiagChrome := func(h Host, p Palette) {
		mu.Lock()
		open := diagOpen
		exporting := diagExporting
		pending := diagPreviewPending
		errText := diagError
		mu.Unlock()
		title := " " + label(h, "logs.diag_title") + " "
		if title != lastDiagTitle {
			lastDiagTitle = title
			diagView.SetTitle(title)
		}
		diagView.SetTextColor(p.Text).SetBackgroundColor(p.Panel).SetBorderColor(p.Border).SetTitleColor(p.Text)
		diagStatus.SetTextColor(p.Text).SetBackgroundColor(p.Panel)
		statusText := ""
		if errText != "" {
			statusText = p.BadTag() + Esc(errText) + "[-:-:-]"
		}
		if statusText != lastDiagStatus {
			lastDiagStatus = statusText
			diagStatus.SetText(statusText)
		}
		exportLabel := label(h, "logs.diag_export")
		if exporting {
			exportLabel = label(h, "logs.diag_exporting")
		}
		SetButtonLabel(diagExportBtn, exportLabel)
		SetButtonLabel(diagCancelBtn, label(h, "common.cancel"))
		exportW := logButtonWidth(label(h, "logs.diag_export"), label(h, "logs.diag_exporting"))
		cancelW := logButtonWidth(label(h, "common.cancel"))
		if exportW != lastDiagExportWidth {
			lastDiagExportWidth = exportW
			diagBtnRow.ResizeItem(diagExportBtn, exportW, 0)
		}
		if cancelW != lastDiagCancelWidth {
			lastDiagCancelWidth = cancelW
			diagBtnRow.ResizeItem(diagCancelBtn, cancelW, 0)
		}
		setBtnState(diagExportBtn, open && !exporting && !pending, p)
		setBtnState(diagCancelBtn, true, p)
		diagBox.SetBackgroundColor(p.Panel)
		diagBtnRow.SetBackgroundColor(p.Panel)
		diagModal.SetBackgroundColor(p.BG)
	}

	render := func(h Host, gen uint64, enabled bool, fetched bool, raw string) {
		mu.Lock()
		if gen < appliedGen {
			mu.Unlock()
			return
		}
		appliedGen = gen
		needClear := clearPending
		clearPending = false
		needClearSearch := clearSearchPending
		clearSearchPending = false
		needTop := scrollTopPending
		scrollTopPending = false
		needEnd := scrollEndPending
		scrollEndPending = false
		closeDiagNow := diagClosePending
		diagClosePending = false
		if closeDiagNow {
			diagOpen = false
			diagPreviewReady = false
		}
		if fetched && raw != lastRawText {
			lastRawText = raw
			var next []string
			if raw != "" {
				for _, l := range strings.Split(raw, "\n") {
					if strings.TrimSpace(l) != "" {
						next = append(next, l)
					}
				}
			}
			rawLines = next
			if !paused {
				if follow {
					newSinceAway = 0
				} else {
					newSinceAway++
				}
			}
		}
		isPaused := paused
		isToggling := togglingCapture
		diagBusy := diagExporting || diagPreviewPending || diagOpen
		diagIsOpen := diagOpen
		previewReady := diagPreviewReady
		previewText := diagPreviewText
		previewSeq := diagPreviewSeq
		var lines []string
		if isPaused {
			lines = append([]string(nil), frozenLines...)
		} else {
			lines = append([]string(nil), rawLines...)
		}
		scrollable, atBottomNow, _ := scrollGeom()
		followChanged := false
		if !needTop && !needEnd {
			if follow && scrollable && !atBottomNow {
				follow = false
				newSinceAway = 0
				followChanged = true
			} else if !follow && (!scrollable || atBottomNow) {
				follow = true
				newSinceAway = 0
				followChanged = true
			}
		}
		curFollow := follow
		curAway := newSinceAway
		mu.Unlock()

		if needClear {
			h.ClearLog()
			lastBody = ""
		}
		if needClearSearch {
			mu.Lock()
			suppressSearchInput = true
			mu.Unlock()
			search.SetText("")
			mu.Lock()
			suppressSearchInput = false
			mu.Unlock()
		}

		if closeDiagNow || !diagIsOpen {
			if pagesRoot.HasPage(diagPageKey) {
				modalFocused := diagView.HasFocus() || diagExportBtn.HasFocus() || diagCancelBtn.HasFocus()
				pagesRoot.RemovePage(diagPageKey)
				if modalFocused {
					setFocus(h, body)
				}
			}
		}
		if diagIsOpen && previewReady && previewSeq != diagShownSeq {
			diagShownSeq = previewSeq
			if previewText != lastDiagText {
				lastDiagText = previewText
				diagView.SetText(previewText)
				diagView.ScrollToBeginning()
			}
			if !pagesRoot.HasPage(diagPageKey) {
				pagesRoot.AddPage(diagPageKey, diagModal, true, true)
				setFocus(h, diagView)
			} else {
				pagesRoot.SwitchToPage(diagPageKey)
			}
		}

		q := strings.ToLower(search.GetText())
		var filtered []string
		for _, l := range lines {
			if q == "" || strings.Contains(strings.ToLower(l), q) {
				filtered = append(filtered, l)
			}
		}
		mu.Lock()
		lastFiltered = filtered
		mu.Unlock()

		labels := []string{
			h.T("logs.capture"),
			h.T("logs.pause"),
			h.T("logs.scroll_top"),
			h.T("logs.clear"),
			h.T("logs.export"),
			h.T("logs.diag_button"),
		}
		if enabled {
			labels[0] = h.T("logs.stop_capture")
		}
		if isPaused {
			labels[1] = h.T("logs.resume")
		}
		if diagBusy {
			labels[5] = h.T("logs.diag_exporting")
		}
		widths := actionWidths(h)
		for i, b := range buttons {
			SetButtonLabel(b, labels[i])
			if widths[i] != lastActionWidths[i] {
				lastActionWidths[i] = widths[i]
				bar.ResizeItem(b, widths[i], 0)
			}
		}
		cl := h.T("common.clear")
		if cl != lastClearLabel {
			lastClearLabel = cl
			SetButtonLabel(clearSearch, cl)
			searchRow.ResizeItem(clearSearch, logButtonWidth(cl), 0)
		}
		latestLabel := h.T("logs.latest")
		if curAway > 0 {
			latestLabel = "+" + strconv.Itoa(curAway) + " " + latestLabel
		}
		if latestLabel != lastLatestLabel {
			lastLatestLabel = latestLabel
			SetButtonLabel(latestBtn, latestLabel)
		}
		w := logButtonWidth("+999 " + h.T("logs.latest"))
		if w != latestWidth {
			latestWidth = w
			if latestShown {
				statusRow.ResizeItem(latestBtn, w, 0)
			}
		}

		flags := [8]bool{
			!isToggling,
			enabled,
			true,
			true,
			enabled && len(filtered) > 0,
			!diagBusy,
			strings.TrimSpace(search.GetText()) != "",
			true,
		}
		for i, b := range allButtons {
			changed := flags[i] != btnEnabled[i]
			if changed {
				btnEnabled[i] = flags[i]
			}
			if changed || b.IsDisabled() == flags[i] {
				b.SetDisabled(!flags[i])
			}
			if themed && (changed || flags[i] != lastBtnTheme[i]) {
				lastBtnTheme[i] = flags[i]
				setBtnState(b, flags[i], pal)
			}
		}
		if themed {
			applyDiagChrome(h, pal)
		}

		showLatestNow := enabled && !curFollow
		if showLatestNow != latestShown {
			wasShown := latestShown
			latestShown = showLatestNow
			if showLatestNow {
				statusRow.AddItem(latestBtn, latestWidth, 0, false)
			} else {
				if wasShown && latestBtn.HasFocus() {
					setFocus(h, body)
				}
				statusRow.RemoveItem(latestBtn)
			}
			followChanged = true
		}

		title := " " + h.T("logs.title") + " "
		if body.GetTitle() != title {
			body.SetTitle(title)
		}
		ph := h.T("logs.search_placeholder")
		if ph != lastPlaceholder {
			lastPlaceholder = ph
			search.SetPlaceholder(ph)
		}

		var statusText string
		if enabled {
			statusText = pal.OKTag() + h.T("logs.capture_on") + "[-:-:-]"
		} else {
			statusText = pal.MutedTag() + h.T("logs.capture_off") + "[-:-:-]"
		}
		statusText += "  " + pal.MutedTag() + h.T("logs.buffer", map[string]any{"count": len(lines)}) + "[-:-:-]"
		if enabled && isPaused {
			statusText += "  " + pal.AccentBold() + h.T("logs.refresh_paused") + "[-:-:-]"
		}
		if statusText != lastStatus {
			lastStatus = statusText
			status.SetText(statusText)
		}

		var text string
		if !enabled {
			text = h.T("logs.capture_disabled") + "\n" + h.T("logs.capture_hint")
		} else if len(lines) == 0 || len(filtered) == 0 {
			text = h.T("logs.no_logs")
		} else {
			var out strings.Builder
			lastDate := ""
			for _, line := range filtered {
				tm := "--:--:--"
				msg := line
				date := ""
				if m := logLineRe.FindStringSubmatch(line); m != nil {
					date, tm, msg = m[1], m[2], m[3]
				}
				rowTag, badgeTag := pal.Bold(), pal.AccentBold()
				lvlText := h.T("logs.level_info")
				if logErrRe.MatchString(msg) {
					rowTag, badgeTag = pal.BadTag(), pal.BadTag()
					lvlText = h.T("logs.level_error")
				} else if logWarnRe.MatchString(msg) {
					rowTag, badgeTag = pal.WarnTag(), pal.WarnBold()
					lvlText = h.T("logs.level_warn")
				}
				if date != "" && date != lastDate {
					lastDate = date
					out.WriteString(pal.MutedTag() + Esc(date) + "[-:-:-]\n")
				}
				out.WriteString(rowTag + Esc(tm) + "[-:-:-]  ")
				out.WriteString(badgeTag + Esc(lvlText) + "[-:-:-]  ")
				out.WriteString(rowTag + Esc(msg) + "[-:-:-]\n")
			}
			text = strings.TrimRight(out.String(), "\n")
		}
		if text != lastBody {
			lastBody = text
			if needEnd || curFollow {
				body.SetText(text)
				body.ScrollToEnd()
			} else {
				row, col := body.GetScrollOffset()
				body.SetText(text)
				body.ScrollTo(row, col)
				if needTop {
					body.ScrollToBeginning()
				}
			}
		} else {
			if needEnd {
				body.ScrollToEnd()
			}
			if needTop {
				body.ScrollToBeginning()
			}
		}

		scrollable2, atBottom2, _ := scrollGeom()
		mu.Lock()
		if !needTop {
			if follow && scrollable2 && !atBottom2 {
				follow = false
				newSinceAway = 0
				followChanged = true
			} else if !follow && (!scrollable2 || atBottom2) {
				follow = true
				newSinceAway = 0
				followChanged = true
			}
		}
		curFollow = follow
		mu.Unlock()
		showLatestNow = enabled && !curFollow
		if showLatestNow != latestShown {
			wasShown := latestShown
			latestShown = showLatestNow
			if showLatestNow {
				statusRow.AddItem(latestBtn, latestWidth, 0, false)
			} else {
				if wasShown && latestBtn.HasFocus() {
					setFocus(h, body)
				}
				statusRow.RemoveItem(latestBtn)
			}
			followChanged = true
		}
		if followChanged {
			if h != nil {
				h.Refresh()
			} else {
				refreshUI()
			}
		}
	}

	page := &Page{
		Key:      "logs",
		Title:    label(host, "sidebar.logs"),
		TitleKey: "sidebar.logs",
		View:     pagesRoot,
		Focus:    buildFocus(false, false),
	}
	page.Refresh = func(h Host) State {
		enabled := enabledNow(h)
		mu.Lock()
		refreshGen++
		gen := refreshGen
		isPaused := paused
		isToggling := togglingCapture
		showLatest := enabled && !follow
		showModal := diagOpen && diagPreviewReady && !diagClosePending
		mu.Unlock()

		var fetched bool
		var raw string
		if enabled && !isPaused && !isToggling && h != nil && h.App() != nil {
			raw = h.App().GetRecentLogs(400)
			fetched = true
		}
		return State{
			Focus: buildFocus(showLatest, showModal),
			Apply: func() {
				render(h, gen, enabled, fetched, raw)
			},
		}
	}
	page.Theme = func(p Palette) {
		pal = p
		themed = true
		body.SetTextColor(p.Text).SetBackgroundColor(p.Panel).SetBorderColor(p.Border).SetTitleColor(p.Text)
		search.SetFieldBackgroundColor(p.Bar).SetFieldTextColor(p.Text).SetPlaceholderTextColor(p.Muted)
		search.SetBackgroundColor(p.Panel)
		status.SetTextColor(p.Text).SetBackgroundColor(p.Panel)
		bar.SetBackgroundColor(p.Panel)
		searchRow.SetBackgroundColor(p.Panel)
		statusRow.SetBackgroundColor(p.Panel)
		view.SetBackgroundColor(p.BG)
		pagesRoot.SetBackgroundColor(p.BG)
		for i, b := range allButtons {
			lastBtnTheme[i] = btnEnabled[i]
			setBtnState(b, btnEnabled[i], p)
		}
		applyDiagChrome(host, p)
	}
	return page
}
