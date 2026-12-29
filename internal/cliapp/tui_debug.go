package cliapp

import (
	"fmt"
	"strings"

	"github.com/rivo/tview"

	"snishaper/internal/cliapp/i18n"
	"snishaper/internal/cliapp/pages"
)

const debugPage = "debug"

const debugProjectURL = "https://github.com/SnishaperTeam/SniShaper"

type debugAction struct {
	key string
	run func(*tuiApp) string
}

type debugOverlay struct {
	t       *tuiApp
	pal     pages.Palette
	view    *tview.Flex
	header  *tview.TextView
	info    *tview.TextView
	list    *tview.List
	close   *tview.Button
	buttons []*tview.Button
	actions []debugAction
	last    string
}

func newDebugOverlay(t *tuiApp) *debugOverlay {
	d := &debugOverlay{t: t}
	d.actions = []debugAction{
		{key: "state", run: func(a *tuiApp) string { return a.Msg("debug_done_state") }},
		{key: "pages", run: func(a *tuiApp) string { return a.debugJumpPages() }},
		{key: "language", run: func(a *tuiApp) string { return a.debugCycleLanguage() }},
		{key: "theme", run: func(a *tuiApp) string { return a.debugToggleTheme() }},
		{key: "focus", run: func(a *tuiApp) string { return a.debugCycleFocus() }},
		{key: "picker", run: func(a *tuiApp) string { return a.debugPickerProbe() }},
		{key: "form", run: func(a *tuiApp) string { return a.debugFormProbe() }},
		{key: "refresh", run: func(a *tuiApp) string { a.Refresh(); return a.Msg("debug_done_refresh") }},
		{key: "logs", run: func(a *tuiApp) string { return a.debugLogsProbe() }},
		{key: "copy", run: func(a *tuiApp) string { return a.debugCopyProbe() }},
		{key: "url", run: func(a *tuiApp) string { return a.debugURLProbe() }},
		{key: "selftest", run: func(a *tuiApp) string { return a.debugSelfTest() }},
		{key: "control", run: func(a *tuiApp) string { return a.debugControlAction() }},
		{key: "close", run: func(a *tuiApp) string { a.closeDebug(); return "" }},
	}

	d.header = tview.NewTextView().SetDynamicColors(true)
	d.info = tview.NewTextView().SetDynamicColors(true).SetScrollable(true).SetWrap(true)
	d.list = tview.NewList().ShowSecondaryText(false).SetHighlightFullLine(true).SetWrapAround(false)
	d.close = tview.NewButton("").SetSelectedFunc(func() { t.closeDebug() })
	d.buttons = []*tview.Button{d.close}

	d.list.SetSelectedFunc(func(index int, _ string, _ string, _ rune) {
		if index < 0 || index >= len(d.actions) {
			return
		}
		res := d.actions[index].run(t)
		if res != "" {
			d.last = res
		}
		d.refresh(t.cat)
	})

	top := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(d.header, 1, 0, false).
		AddItem(d.info, 3, 0, false)
	footer := tview.NewFlex().
		AddItem(nil, 1, 0, false).
		AddItem(d.close, 14, 0, true).
		AddItem(nil, 1, 0, false)
	body := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(top, 0, 1, false).
		AddItem(d.list, 0, 2, true).
		AddItem(footer, 1, 0, false)
	body.SetBorder(true)
	d.view = tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(body, 30, 0, true).
			AddItem(nil, 0, 1, false), 92, 0, true).
		AddItem(nil, 0, 1, false)
	return d
}

func (d *debugOverlay) refresh(cat *i18n.Catalog) {
	d.header.SetText(" " + d.pal.AccentBold() + tview.Escape(cat.Msg("debug_title")) + "[-:-:-]")
	d.close.SetLabel(" " + cat.Msg("debug_close") + " ")
	rows := make([]pages.ListRow, 0, len(d.actions))
	for _, act := range d.actions {
		key := "debug.menu." + act.key
		label := cat.Msg(key)
		if label == key {
			label = act.key
		}
		rows = append(rows, pages.ListRow{Main: " " + label})
	}
	pages.SyncList(d.list, rows)
	d.updateInfo()
}

func (d *debugOverlay) updateInfo() {
	t := d.t
	idx := int(t.pageIndex.Load())
	p := t.pageAt(idx)
	pageName := t.Msg("debug_focus_none")
	if p != nil {
		pageName = t.pageTitle(p)
	}
	focusName := t.Msg("debug_focus_none")
	if f := t.tv.GetFocus(); f != nil {
		focusName = fmt.Sprintf("%T", f)
	}
	chain := 0
	if p != nil {
		chain = len(p.Focus)
	}
	t.logMu.Lock()
	logs := len(t.pendingLogs)
	status := t.lastMsg
	t.logMu.Unlock()
	lang := t.cat.Lang()
	theme := t.Msg("debug_theme_dark")
	if !t.dark.Load() {
		theme = t.Msg("debug_theme_light")
	}
	info := t.Msg("debug_info", map[string]any{
		"page":   pageName,
		"lang":   lang,
		"theme":  theme,
		"focus":  focusName,
		"chain":  chain,
		"logs":   logs,
		"status": tview.Escape(status),
	})
	if d.last != "" {
		info += "\n" + t.Msg("debug_result", map[string]any{"result": d.last})
	}
	d.info.SetText(d.pal.MutedTag() + tview.Escape(info) + "[-:-:-]")
}

func (d *debugOverlay) theme(p pages.Palette) {
	d.pal = p
	d.view.SetBackgroundColor(p.BG)
	d.header.SetTextColor(p.Text).SetBackgroundColor(p.Bar)
	d.info.SetTextColor(p.Muted).SetBackgroundColor(p.Panel)
	d.list.SetMainTextColor(p.Text).SetSelectedTextColor(p.AccentText).SetSelectedBackgroundColor(p.Accent).SetBackgroundColor(p.Panel)
	if body, ok := d.view.GetItem(1).(*tview.Flex); ok {
		body.SetBackgroundColor(p.Panel).SetBorderColor(p.Border)
	}
	normal, active := pages.ButtonStyles(p)
	d.close.SetStyle(normal).SetActivatedStyle(active)
	d.close.SetBackgroundColor(p.Panel)
}

func (t *tuiApp) showDebug() {
	if t.pages.HasPage(debugPage) {
		t.closeDebug()
		return
	}
	t.pushFocus()
	t.debug.refresh(t.cat)
	t.pages.AddPage(debugPage, t.debug.view, true, true)
	t.tv.SetFocus(t.debug.list)
}

func (t *tuiApp) closeDebug() {
	if !t.pages.HasPage(debugPage) {
		return
	}
	t.pages.RemovePage(debugPage)
	t.popFocus()
}

func (t *tuiApp) cycleDebugFocus(dir int) {
	list := []tview.Primitive{t.debug.list, t.debug.info, t.debug.close}
	cur := t.tv.GetFocus()
	idx := -1
	for i, p := range list {
		if p == cur {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.tv.SetFocus(list[0])
		return
	}
	t.tv.SetFocus(list[(idx+dir+len(list))%len(list)])
}

func (t *tuiApp) debugJumpPages() string {
	options := make([]pages.Option, 0, len(t.pagesDef))
	for i, p := range t.pagesDef {
		i, p := i, p
		options = append(options, pages.Option{
			Label:    t.pageTitle(p),
			Selected: i == int(t.pageIndex.Load()),
			OnSelect: func() { t.switchPage(i) },
		})
	}
	t.ShowPicker(t.Msg("debug.menu.pages"), options)
	return ""
}

func (t *tuiApp) debugCycleLanguage() string {
	order := []string{"zh", "en", "ru"}
	cur := t.cat.Lang()
	next := order[0]
	for i, lang := range order {
		if lang == cur {
			next = order[(i+1)%len(order)]
			break
		}
	}
	t.setLanguage(next)
	return t.Msg("debug_done_lang", map[string]any{"lang": next})
}

func (t *tuiApp) debugToggleTheme() string {
	t.toggleTheme()
	name := t.Msg("debug_theme_dark")
	if !t.dark.Load() {
		name = t.Msg("debug_theme_light")
	}
	return t.Msg("debug_done_theme", map[string]any{"theme": name})
}

func (t *tuiApp) debugCycleFocus() string {
	t.cycleDebugFocus(1)
	name := t.Msg("debug_focus_none")
	if f := t.tv.GetFocus(); f != nil {
		name = fmt.Sprintf("%T", f)
	}
	return t.Msg("debug_done_focus", map[string]any{"focus": name})
}

func (t *tuiApp) debugPickerProbe() string {
	t.ShowPicker(t.Msg("debug_sample_picker_title"), []pages.Option{
		{Group: t.Msg("debug_sample_group"), Label: t.Msg("debug_sample_option_a"), Selected: true, OnSelect: func() {
			t.emit(t.Msg("debug_sample_option_a"))
		}},
		{Label: t.Msg("debug_sample_option_b"), OnSelect: func() {
			t.emit(t.Msg("debug_sample_option_b"))
		}},
		{Label: t.Msg("debug_sample_disabled"), Disabled: true, OnSelect: func() {
			t.emit(t.Msg("debug_sample_disabled"))
		}},
	})
	return ""
}

func (t *tuiApp) debugFormProbe() string {
	t.ShowForm(t.Msg("debug_sample_form_title"), []pages.Field{
		{Key: "name", Label: t.Msg("debug_field_name"), Initial: "probe"},
		{Key: "note", Label: t.Msg("debug_field_note"), Placeholder: t.Msg("debug_field_note_ph"), Multiline: true},
		{Key: "secret", Label: t.Msg("debug_field_secret"), Secret: true},
	}, func(values map[string]string) {
		t.emit(t.Msg("debug_form_submitted", map[string]any{"name": values["name"]}))
	})
	return ""
}

func (t *tuiApp) debugLogsProbe() string {
	for _, level := range []string{"INFO", "WARN", "ERR"} {
		t.emit(t.Msg("debug_sample_log", map[string]any{"level": level}))
	}
	return t.Msg("debug_done_logs")
}

func (t *tuiApp) debugCopyProbe() string {
	t.Copy(t.Msg("debug_sample_copy"))
	return t.Msg("debug_done_copy")
}

func (t *tuiApp) debugURLProbe() string {
	t.OpenURL(debugProjectURL)
	return t.Msg("debug_done_url")
}

func (t *tuiApp) debugSelfTest() string {
	issues := 0
	for _, p := range t.pagesDef {
		if len(p.Focus) == 0 {
			issues++
		}
	}
	keys := 0
	for _, lang := range []string{"zh", "en", "ru"} {
		cat := i18n.Load(lang)
		for _, name := range i18n.DebugMessageKeys() {
			if strings.HasPrefix(name, "debug") && cat.Msg(name) == name {
				issues++
			}
			if lang == "zh" && strings.HasPrefix(name, "debug") {
				keys++
			}
		}
	}
	if issues > 0 {
		return t.Msg("debug_selftest_bad", map[string]any{"count": issues})
	}
	return t.Msg("debug_selftest_ok", map[string]any{
		"pages": len(t.pagesDef),
		"focus": len(t.pagesDef),
		"keys":  keys,
	})
}
