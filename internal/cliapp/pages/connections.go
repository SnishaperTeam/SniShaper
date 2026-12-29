package pages

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/SnishaperTeam/snishaper-core/proxy"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const (
	connCopyResetDelay = 1200 * time.Millisecond
	connSearchDebounce = 150 * time.Millisecond
)

// connRow holds the rendered text of one connection row so the table can be
// updated in place only when a row's identity or content actually changes.
type connRow struct {
	id      uint64
	cells   [10]string
	copied  bool
	closing bool
	active  bool
}

var (
	// Action columns (8, 9) have no width cap so full localized labels render.
	connColMaxWidth = [10]int{32, 26, 18, 12, 12, 12, 12, 12, 0, 0}
	connColExpand   = [10]int{2, 2, 1, 0, 0, 0, 0, 0, 0, 0}
)

// Connections mirrors frontend/src/pages/Connections.tsx: header with count and
// totals, live search field, active connection table with the exact TSX columns,
// and per-connection copy-detail and close actions.
func Connections(host Host) *Page {
	header := tview.NewTextView().SetDynamicColors(true)
	emptyView := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter)
	search := tview.NewInputField().SetPlaceholder(label(host, "connections.search_placeholder"))
	table := tview.NewTable().SetFixed(1, 0).SetSelectable(true, false)

	tableArea := tview.NewFlex()
	tableArea.AddItem(emptyView, 0, 1, false)

	topRow := tview.NewFlex().
		AddItem(header, 0, 1, false).
		AddItem(search, 38, 0, false)
	view := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(topRow, 1, 0, false).
		AddItem(tableArea, 0, 1, true)

	// Shared between the UI thread and async Refresh/close/copy callbacks.
	var (
		mu        sync.Mutex
		queryText string
		copiedID  uint64
		closingID uint64
		loaded    bool
	)
	// UI-thread-only rendering state.
	var (
		pal             Palette
		lastHeader      string
		lastHeaderCells string
		lastPlaceholder string
		lastEmptyText   string
		lastMode        = 0 // 0 loading, 1 empty, 2 table
		lastCloseEnable = true
		lastRows        []connRow
		displayed       []proxy.ConnInfo
		debounce        *time.Timer
	)

	findDisplayed := func(id uint64) (proxy.ConnInfo, bool) {
		for _, c := range displayed {
			if c.ID == id {
				return c, true
			}
		}
		return proxy.ConnInfo{}, false
	}

	copyConnDetail := func(h Host, c proxy.ConnInfo) {
		if h == nil {
			return
		}
		data, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			h.Log(h.T("common.failed") + ": " + err.Error())
			return
		}
		h.Copy(string(data))
		h.Log(h.T("connections.copy_detail") + ": " + h.T("common.success"))
		mu.Lock()
		copiedID = c.ID
		mu.Unlock()
		time.AfterFunc(connCopyResetDelay, func() {
			mu.Lock()
			if copiedID == c.ID {
				copiedID = 0
			}
			mu.Unlock()
			h.Refresh()
		})
		h.Refresh()
	}

	startCloseConn := func(h Host, id uint64) {
		if h == nil || h.App() == nil {
			return
		}
		mu.Lock()
		if closingID != 0 {
			mu.Unlock()
			return
		}
		closingID = id
		mu.Unlock()
		h.Refresh()
		go func() {
			ok := h.App().CloseConnection(id)
			if ok {
				h.Log(h.T("connections.close_success"))
			} else {
				h.Log(h.T("connections.close_failed"))
			}
			mu.Lock()
			if closingID == id {
				closingID = 0
			}
			mu.Unlock()
			h.Refresh()
		}()
	}

	render := func(h Host, conns, filtered []proxy.ConnInfo, totalUp, totalDown int64, now time.Time, mode int, copied, closing uint64) {
		title := hT(h, "connections.title")
		countText := hT(h, "connections.count", map[string]any{"n": len(conns)})
		headerStr := pal.AccentBold() + Esc(title) + "[-:-:-]  " +
			pal.MutedTag() + Esc(countText) + "[-:-:-]"
		if len(conns) > 0 {
			totals := hT(h, "connections.col_up") + " " + formatConnBytes(totalUp) + "  " +
				hT(h, "connections.col_down") + " " + formatConnBytes(totalDown)
			headerStr += "  " + pal.MutedTag() + Esc(totals) + "[-:-:-]"
		}

		copyLabel := Esc(hT(h, "connections.copy_detail"))
		closeLabel := Esc(hT(h, "connections.close"))
		headers := [10]string{
			Esc(hT(h, "connections.col_host")), Esc(hT(h, "connections.col_dst")),
			Esc(hT(h, "connections.col_rule")), Esc(hT(h, "connections.col_mode")),
			Esc(hT(h, "connections.col_up")), Esc(hT(h, "connections.col_down")),
			Esc(hT(h, "connections.col_age")), Esc(hT(h, "connections.col_state")),
			Esc(hT(h, "connections.actions")), "",
		}

		emptyText := ""
		switch mode {
		case 0:
			emptyText = Esc(hT(h, "common.loading"))
		case 1:
			if len(conns) == 0 {
				emptyText = Esc(hT(h, "connections.empty"))
			} else {
				emptyText = Esc(hT(h, "connections.no_match"))
			}
		}

		orDash := func(s string) string {
			if s == "" {
				return "-"
			}
			return Esc(s)
		}
		loadingLabel := Esc(hT(h, "common.loading"))
		stateActive := Esc(hT(h, "connections.state_active"))

		rows := make([]connRow, 0, len(filtered))
		for _, c := range filtered {
			r := connRow{id: c.ID, copied: copied == c.ID, closing: closing == c.ID}
			r.cells[0] = orDash(c.Host)
			r.cells[1] = orDash(c.DstAddr)
			r.cells[2] = orDash(c.Rule)
			r.cells[3] = orDash(c.Mode)
			r.cells[4] = formatConnBytes(c.BytesUp)
			r.cells[5] = formatConnBytes(c.BytesDown)
			r.cells[6] = Esc(connAgeText(c.StartedAt, now, func(key string, params map[string]any) string {
				return hT(h, key, params)
			}))
			r.cells[7] = orDash(c.State)
			if c.State == "active" {
				r.active = true
				r.cells[7] = stateActive
			}
			r.cells[8] = copyLabel
			if r.closing {
				r.cells[9] = loadingLabel
			} else {
				r.cells[9] = closeLabel
			}
			rows = append(rows, r)
		}

		if mode != lastMode {
			lastMode = mode
			tableArea.Clear()
			if mode == 2 {
				tableArea.AddItem(table, 0, 1, true)
			} else {
				tableArea.AddItem(emptyView, 0, 1, false)
			}
		}
		if headerStr != lastHeader {
			lastHeader = headerStr
			header.SetText(headerStr)
		}
		if placeholder := hT(h, "connections.search_placeholder"); placeholder != lastPlaceholder {
			lastPlaceholder = placeholder
			search.SetPlaceholder(placeholder)
		}
		if mode != 2 {
			tag := pal.MutedTag()
			if mode == 0 {
				tag = pal.AccentTag()
			}
			text := tag + emptyText + "[-:-:-]"
			if text != lastEmptyText {
				lastEmptyText = text
				emptyView.SetText(text)
			}
		} else {
			headerSig := strings.Join(headers[:], "|")
			if headerSig != lastHeaderCells {
				lastHeaderCells = headerSig
				for col, text := range headers {
					align := tview.AlignLeft
					if col >= 4 && col <= 6 {
						align = tview.AlignRight
					}
					table.SetCell(0, col, tview.NewTableCell(pal.AccentBold()+text+"[-:-:-]").
						SetTextColor(pal.Text).SetBackgroundColor(pal.Panel).
						SetAttributes(tcell.AttrBold).SetAlign(align).
						SetMaxWidth(connColMaxWidth[col]).SetExpansion(connColExpand[col]).
						SetSelectable(false))
				}
			}

			selectedID := selectedTableID(table)
			offRow, offCol := table.GetOffset()
			for i, r := range rows {
				row := i + 1
				if i < len(lastRows) && lastRows[i] == r {
					continue
				}
				id := r.id
				for col, text := range r.cells {
					align := tview.AlignLeft
					if col >= 4 && col <= 6 {
						align = tview.AlignRight
					}
					cell := tview.NewTableCell(text).SetTextColor(pal.Text).
						SetBackgroundColor(pal.Panel).SetAlign(align).
						SetMaxWidth(connColMaxWidth[col]).SetExpansion(connColExpand[col]).
						SetReference(id)
					switch col {
					case 7:
						if r.active {
							cell.SetTextColor(pal.OK).SetBackgroundColor(pal.Panel).
								SetAttributes(tcell.AttrBold)
						}
					case 8:
						tag := pal.MutedTag()
						if r.copied {
							tag = pal.OKTag()
						}
						cell.SetText(tag + text + "[-:-:-]").SetClickedFunc(func() bool {
							if c, ok := findDisplayed(id); ok {
								copyConnDetail(h, c)
							}
							return true
						})
					case 9:
						tag := pal.AccentTag()
						if r.closing {
							tag = pal.MutedTag()
						} else {
							cell.SetClickedFunc(func() bool {
								startCloseConn(h, id)
								return true
							})
						}
						cell.SetText(tag + text + "[-:-:-]")
					}
					table.SetCell(row, col, cell)
				}
			}
			for table.GetRowCount() > len(rows)+1 {
				table.RemoveRow(table.GetRowCount() - 1)
			}
			if len(rows) > 0 {
				selRow := 1
				for i, r := range rows {
					if r.id == selectedID {
						selRow = i + 1
						break
					}
				}
				table.Select(selRow, 0)
				table.SetOffset(offRow, offCol)
			}
			lastRows = rows
		}
		displayed = filtered
	}

	selectedConn := func() (proxy.ConnInfo, bool) {
		id := selectedTableID(table)
		if id != 0 {
			return findDisplayed(id)
		}
		return proxy.ConnInfo{}, false
	}

	actions := []Action{
		{Label: label(host, "connections.copy_detail"), Run: func(h Host) {
			if c, ok := selectedConn(); ok {
				copyConnDetail(h, c)
			}
		}},
		{Label: label(host, "connections.close"), Run: func(h Host) {
			if c, ok := selectedConn(); ok {
				startCloseConn(h, c.ID)
			}
		}},
		{Label: label(host, "common.clear"), Run: func(h Host) {
			if debounce != nil {
				debounce.Stop()
			}
			search.SetText("")
			h.Refresh()
		}},
	}
	bar, buttons := NewActionBar(host, actions)
	view.AddItem(bar, 1, 0, false)

	search.SetChangedFunc(func(text string) {
		q := strings.ToLower(strings.TrimSpace(text))
		mu.Lock()
		queryText = q
		mu.Unlock()
		if debounce != nil {
			debounce.Stop()
		}
		if q == "" {
			if host != nil {
				host.Refresh()
			}
			return
		}
		debounce = time.AfterFunc(connSearchDebounce, func() {
			if host != nil {
				host.Refresh()
			}
		})
	})
	table.SetSelectedFunc(func(row, _ int) {
		if row > 0 && row-1 < len(displayed) {
			copyConnDetail(host, displayed[row-1])
		}
	})

	focus := []tview.Primitive{search, emptyView}
	focus = append(focus, buttonsToPrimitives(buttons)...)

	page := &Page{
		Key:      "connections",
		Title:    label(host, "connections.title"),
		TitleKey: "sidebar.connections",
		View:     view,
		Focus:    focus,
	}
	page.Refresh = func(h Host) State {
		var conns []proxy.ConnInfo
		if h.App() != nil {
			conns = h.App().GetActiveConnections()
		}
		now := time.Now()
		mu.Lock()
		q, copied, closing, isLoaded := queryText, copiedID, closingID, loaded
		mu.Unlock()

		filtered := make([]proxy.ConnInfo, 0, len(conns))
		var totalUp, totalDown int64
		for _, c := range conns {
			totalUp += c.BytesUp
			totalDown += c.BytesDown
			if q == "" || connMatches(c, q) {
				filtered = append(filtered, c)
			}
		}
		mode := 2
		switch {
		case !isLoaded:
			mode = 0
		case len(filtered) == 0:
			mode = 1
		}

		labels := []string{
			hT(h, "connections.copy_detail"),
			hT(h, "connections.close"),
			hT(h, "common.clear"),
		}
		var activePrim tview.Primitive = emptyView
		if mode == 2 {
			activePrim = table
		}
		focusOut := append([]tview.Primitive{search, activePrim}, buttonsToPrimitives(buttons)...)

		return State{
			Labels: labels,
			Focus:  focusOut,
			Apply: func() {
				render(h, conns, filtered, totalUp, totalDown, now, mode, copied, closing)
				for i, text := range labels {
					if i < len(buttons) {
						SetButtonLabel(buttons[i], text)
					}
				}
				mu.Lock()
				loaded = true
				closeEnabled := closingID == 0
				mu.Unlock()
				if closeEnabled != lastCloseEnable {
					lastCloseEnable = closeEnabled
					if len(buttons) > 1 {
						SetButtonTheme(buttons[1], pal, closeEnabled)
					}
				}
			},
		}
	}
	page.Theme = func(p Palette) {
		pal = p
		view.SetBackgroundColor(p.BG)
		topRow.SetBackgroundColor(p.BG)
		tableArea.SetBackgroundColor(p.Panel)
		bar.SetBackgroundColor(p.Panel)
		header.SetBackgroundColor(p.BG)
		header.SetTextColor(p.Text)
		emptyView.SetBackgroundColor(p.Panel)
		emptyView.SetTextColor(p.Text)
		search.SetLabelColor(p.Text).
			SetFieldBackgroundColor(p.Panel).SetFieldTextColor(p.Text).
			SetPlaceholderTextColor(p.Muted).
			SetBackgroundColor(p.Panel)
		table.SetBackgroundColor(p.Panel)
		table.SetBordersColor(p.Border).
			SetSelectedStyle(tcell.StyleDefault.Background(p.Accent).Foreground(p.AccentText))
		ThemeButtons(p, buttons)
		mu.Lock()
		closeEnabled := closingID == 0
		mu.Unlock()
		lastCloseEnable = closeEnabled
		if len(buttons) > 1 {
			SetButtonTheme(buttons[1], p, closeEnabled)
		}
		lastHeader = ""
		lastHeaderCells = ""
		lastPlaceholder = ""
		lastEmptyText = ""
		lastRows = nil
	}
	return page
}

func selectedTableID(table *tview.Table) uint64 {
	row, _ := table.GetSelection()
	cell := table.GetCell(row, 0)
	if cell == nil {
		return 0
	}
	id, _ := cell.GetReference().(uint64)
	return id
}

func hT(h Host, key string, params ...map[string]any) string {
	if h == nil {
		return label(nil, key, params...)
	}
	return h.T(key, params...)
}

func connMatches(c proxy.ConnInfo, q string) bool {
	hay := strings.ToLower(strings.Join([]string{c.Host, c.DstAddr, c.Rule, c.Mode, c.Protocol}, " "))
	return strings.Contains(hay, q)
}

func connAgeText(start, now time.Time, t func(string, map[string]any) string) string {
	if start.IsZero() {
		return "-"
	}
	secs := int(now.Sub(start).Seconds())
	if secs < 0 {
		secs = 0
	}
	if secs < 60 {
		return t("connections.age_seconds", map[string]any{"s": secs})
	}
	if secs < 3600 {
		return t("connections.age_minutes", map[string]any{"m": secs / 60})
	}
	return t("connections.age_hours", map[string]any{"h": secs / 3600})
}

// formatConnBytes mirrors frontend/src/lib/utils.ts formatBytes(bytes, true):
// binary units up to GiB, one decimal below 100 and rounded above.
func formatConnBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	units := []string{"B", "KiB", "MiB", "GiB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f %s", v, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}
