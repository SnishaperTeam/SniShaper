package cliapp

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"snishaper/app"
	"snishaper/internal/cliapp/i18n"
	"snishaper/internal/cliapp/pages"
)

const (
	catalogPage  = "catalog"
	formPage     = "form"
	pickerPage   = "picker"
	sidebarWidth = 26
)

// tuiApp is the shell around the per-page definitions in internal/cliapp/pages.
// It owns the sidebar, top bar, footer, command input and focus routing; every
// page owns its own layout and refresh logic.
type tuiApp struct {
	app *app.App
	tv  *tview.Application

	// Root overlay pages: "main" plus the F1 command catalogue modal.
	pages *tview.Pages

	// Layout widgets.
	root       *tview.Flex
	sidebar    *tview.Flex
	brandView  *tview.TextView
	nav        *tview.List
	themeBtn   *tview.Button
	appBar     *tview.Flex
	appTitle   *tview.TextView
	appControl *tview.TextView
	content    *tview.Pages
	message    *tview.TextView
	input      *tview.InputField
	footer     *tview.TextView

	logView          *tview.TextView
	catalog          *tview.TextView
	cat              *i18n.Catalog
	welcome          *welcomeOverlay
	tutorial         *tutorialOverlay
	language         *languageOverlay
	debug            *debugOverlay
	control          *controlServer
	pickerFocusStack []tview.Primitive

	pagesDef   []*pages.Page
	pageIndex  atomic.Int32
	dark       atomic.Bool
	refreshSeq atomic.Uint64
	busy       atomic.Bool
	screenW    int
	screenH    int
	stopCh     chan struct{}
	stopOnce   sync.Once
	controlMu  sync.Mutex

	logMu       sync.Mutex
	pendingLogs []string
	lastMsg     string
	appAnchor   string
	coreAnchor  string

	catMu     sync.RWMutex
	refreshMu sync.RWMutex
}

func newTUI(a *app.App) *tuiApp {
	t := &tuiApp{app: a, tv: tview.NewApplication(), cat: i18n.Load(a.GetLanguage()), stopCh: make(chan struct{})}
	t.dark.Store(a == nil || a.GetAppearanceMode() != "light")
	t.welcome = newWelcomeOverlay(t)
	t.tutorial = newTutorialOverlay(t)
	t.language = newLanguageOverlay(t)
	t.debug = newDebugOverlay(t)
	t.logView = tview.NewTextView().
		SetScrollable(true).
		SetWrap(true).
		SetMaxLines(1500)
	t.catalog = tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(true)
	t.catalog.SetBorder(true).SetTitle(" " + t.cat.Msg("catalog_title") + " ")
	t.pages = tview.NewPages()
	t.input = tview.NewInputField().
		SetLabel(t.cat.Msg("input_label")).
		SetPlaceholder(t.cat.Msg("input_placeholder"))
	t.input.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			cmdline := t.input.GetText()
			t.input.SetText("")
			if strings.TrimSpace(cmdline) == "" {
				return
			}
			t.execCommand(strings.TrimSpace(cmdline))
		}
	})
	t.tv.SetInputCapture(t.onKey)
	return t
}

// pages.Host implementation. Pages only reach the shell through these methods.
func (t *tuiApp) App() *app.App { return t.app }

func (t *tuiApp) T(key string, params ...map[string]any) string {
	t.catMu.RLock()
	defer t.catMu.RUnlock()
	return t.cat.T(key, params...)
}

func (t *tuiApp) Msg(key string, params ...map[string]any) string {
	t.catMu.RLock()
	defer t.catMu.RUnlock()
	return t.cat.Msg(key, params...)
}

func (t *tuiApp) Run(line string) { t.execCommand(line) }

func (t *tuiApp) Log(line string) { t.emit(line) }

// Refresh is safe to call from button callbacks on the UI thread: tview's
// QueueUpdate blocks on a done channel served by the UI loop itself.
func (t *tuiApp) Refresh() { go t.refreshNow() }

// SetFocus moves keyboard focus to p on the UI thread.
func (t *tuiApp) SetFocus(p tview.Primitive) {
	if p != nil {
		t.tv.SetFocus(p)
	}
}

// Copy writes text to the system clipboard without blocking the UI thread.
func (t *tuiApp) Copy(text string) {
	go func() {
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "windows":
			cmd = exec.Command("clip")
		case "darwin":
			cmd = exec.Command("pbcopy")
		default:
			cmd = exec.Command("xclip", "-selection", "clipboard")
		}
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err != nil {
			t.emit(t.Msg("copy_failed", map[string]any{"err": err.Error()}))
		}
	}()
}

func (t *tuiApp) ClearLog() { t.clearLogView() }

func (t *tuiApp) ToggleLogCapture() { t.toggleLogCapture() }

func (t *tuiApp) ShowLanguage() { t.showLanguage() }

func (t *tuiApp) ReplayTutorial() { t.showTutorial() }

func (t *tuiApp) ShowPicker(title string, options []pages.Option) {
	t.pushFocus()
	p := t.palette()
	list := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	selectable := make([]bool, 0, len(options)+4)
	selectedItem := 0
	lastGroup := ""
	for _, opt := range options {
		if opt.Group != "" && opt.Group != lastGroup {
			lastGroup = opt.Group
			list.AddItem(" "+p.WarnBold()+tview.Escape(opt.Group)+"[-:-:-]", "", 0, nil)
			selectable = append(selectable, false)
		}
		main := " " + tview.Escape(opt.Label)
		hint := tview.Escape(opt.Hint)
		if opt.Selected {
			active := t.T("profiles.active")
			if opt.Hint != "" {
				active += " " + opt.Hint
			}
			hint = active
		}
		if opt.Disabled {
			main = p.MutedTag() + main + "[-:-:-]"
		}
		idx := len(selectable)
		if opt.Disabled || opt.OnSelect == nil {
			list.AddItem(main, hint, 0, nil)
			selectable = append(selectable, false)
			continue
		}
		list.AddItem(main, hint, 0, func() {
			t.closePicker()
			// Runs on the UI thread so nested ShowPicker/ShowForm calls
			// are safe; long-running App calls belong in goroutines.
			opt.OnSelect()
			go t.refreshNow()
		})
		selectable = append(selectable, true)
		if opt.Selected {
			selectedItem = idx
		}
	}
	list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if index >= len(selectable) || selectable[index] {
			return
		}
		for step := 1; step <= len(selectable); step++ {
			next := (index + step) % len(selectable)
			if selectable[next] {
				list.SetCurrentItem(next)
				return
			}
		}
	})
	list.SetMainTextColor(p.Text).SetSecondaryTextColor(p.Muted).SetSelectedTextColor(p.AccentText).SetSelectedBackgroundColor(p.Accent)
	list.SetBackgroundColor(p.Panel)
	first := 0
	for i, ok := range selectable {
		if ok {
			first = i
			break
		}
	}
	if selectedItem >= len(selectable) || !selectable[selectedItem] {
		selectedItem = first
	}
	list.SetCurrentItem(selectedItem)

	closeLabel := " " + t.T("common.close") + " "
	closeBtn := tview.NewButton(closeLabel).SetSelectedFunc(func() { t.closePicker() })
	closeBtn.SetStyle(tcell.StyleDefault.Background(p.Border).Foreground(p.Text)).
		SetActivatedStyle(tcell.StyleDefault.Background(p.Accent).Foreground(p.AccentText))

	header := tview.NewTextView().SetDynamicColors(true).
		SetText(" " + p.AccentBold() + tview.Escape(title) + "[-:-:-]")
	header.SetBackgroundColor(p.Bar)
	header.SetTextColor(p.Text)
	footer := tview.NewFlex()
	footer.SetBackgroundColor(p.Panel)
	footer.AddItem(nil, 1, 0, false).AddItem(closeBtn, pages.ButtonWidth(closeLabel), 0, true).AddItem(nil, 1, 0, false)
	body := tview.NewFlex().SetDirection(tview.FlexRow)
	body.SetBackgroundColor(p.Panel)
	body.AddItem(header, 1, 0, false).
		AddItem(list, 0, 1, true).
		AddItem(footer, 1, 0, false)
	body.SetBorder(true).SetBorderColor(p.Border).SetBackgroundColor(p.Panel)

	height := len(selectable) + 4
	if height < 8 {
		height = 8
	}
	if height > 36 {
		height = 36
	}
	panelW := 88
	modal := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(body, height, 0, true).
			AddItem(nil, 0, 1, false), panelW, 0, true).
		AddItem(nil, 0, 1, false)

	t.pages.AddPage(pickerPage, modal, true, true)
	t.tv.SetFocus(list)
}

func (t *tuiApp) pushFocus() {
	t.pickerFocusStack = append(t.pickerFocusStack, t.tv.GetFocus())
}

func (t *tuiApp) popFocus() {
	if n := len(t.pickerFocusStack); n > 0 {
		f := t.pickerFocusStack[n-1]
		t.pickerFocusStack = t.pickerFocusStack[:n-1]
		if f != nil {
			t.tv.SetFocus(f)
			return
		}
	}
	t.tv.SetFocus(t.nav)
}

func (t *tuiApp) ensureFocusVisible() {
	cur := t.tv.GetFocus()
	for _, f := range t.focusables() {
		if f == cur {
			return
		}
	}
	if p := t.currentPage(); p != nil && len(p.Focus) > 0 {
		t.tv.SetFocus(p.Focus[0])
		return
	}
	t.tv.SetFocus(t.nav)
}

func (t *tuiApp) hasModalOpen() bool {
	return t.pages.HasPage(catalogPage) || t.pages.HasPage(formPage) || t.pages.HasPage(pickerPage) ||
		t.pages.HasPage(debugPage) || t.pages.HasPage(welcomePage) || t.pages.HasPage(tutorialPage) ||
		t.pages.HasPage(languagePage)
}

func (t *tuiApp) cycleOverlayFocus(dir int) {
	var list []tview.Primitive
	switch {
	case t.pages.HasPage(welcomePage):
		for _, b := range t.welcome.buttons {
			list = append(list, b)
		}
		list = append(list, t.welcome.start)
	case t.pages.HasPage(tutorialPage):
		for _, b := range t.tutorial.buttons {
			list = append(list, b)
		}
	case t.pages.HasPage(languagePage):
		for _, b := range t.language.buttons {
			list = append(list, b)
		}
	}
	if len(list) == 0 {
		return
	}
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

func (t *tuiApp) closeLanguage() {
	t.pages.RemovePage(languagePage)
	t.popFocus()
}

func (t *tuiApp) closePicker() {
	t.pages.RemovePage(pickerPage)
	t.popFocus()
}

func (t *tuiApp) OpenURL(url string) {
	if url != "" {
		t.app.OpenURL(url)
	}
}

func (t *tuiApp) ShowForm(title string, fields []pages.Field, onSubmit func(values map[string]string)) {
	t.pushFocus()
	p := t.palette()
	form := tview.NewForm()
	form.SetFieldTextColor(p.Text)
	form.SetLabelColor(p.Text)
	fieldBG := p.BG
	if !t.dark.Load() {
		fieldBG = p.Bar
	}
	form.SetFieldBackgroundColor(fieldBG)
	form.SetButtonsAlign(tview.AlignCenter)
	form.SetButtonStyle(tcell.StyleDefault.Background(p.Border).Foreground(p.Text))
	form.SetButtonActivatedStyle(tcell.StyleDefault.Background(p.Accent).Foreground(p.AccentText))
	form.SetBackgroundColor(p.Panel)
	form.SetBorder(true).SetBorderColor(p.Border).SetTitleColor(p.Text).SetTitle(" " + tview.Escape(title) + " ")

	for _, f := range fields {
		lbl := f.Label
		if lbl == "" {
			lbl = f.Key
		}
		if f.Multiline {
			ta := tview.NewTextArea().SetLabel(lbl+" ").SetText(f.Initial, false)
			ta.SetPlaceholder(f.Placeholder)
			ta.SetPlaceholderStyle(tcell.StyleDefault.Foreground(p.Muted).Background(fieldBG))
			ta.SetFormAttributes(0, p.Text, fieldBG, p.Text, fieldBG)
			ta.SetSize(3, 0)
			form.AddFormItem(ta)
			continue
		}
		form.AddInputField(lbl, f.Initial, 0, nil, nil)
		if in, ok := form.GetFormItem(form.GetFormItemCount() - 1).(*tview.InputField); ok {
			if f.Placeholder != "" {
				in.SetPlaceholder(f.Placeholder).SetPlaceholderTextColor(p.Muted)
			}
			if f.Secret {
				in.SetMaskCharacter('*')
			}
		}
	}

	submitFn := func() {
		values := map[string]string{}
		for i, f := range fields {
			if item := form.GetFormItem(i); item != nil {
				switch in := item.(type) {
				case *tview.InputField:
					values[f.Key] = in.GetText()
				case *tview.TextArea:
					values[f.Key] = in.GetText()
				}
			}
		}
		t.pages.RemovePage(formPage)
		t.popFocus()
		if onSubmit != nil {
			// UI thread: nested modals launched by onSubmit stay safe.
			onSubmit(values)
		}
		go t.refreshNow()
	}
	saveLabel := " " + t.T("common.save") + " "
	cancelLabel := " " + t.T("common.cancel") + " "
	form.AddButton(saveLabel, submitFn)
	form.AddButton(cancelLabel, func() {
		t.pages.RemovePage(formPage)
		t.popFocus()
	})

	height := len(fields)*2 + 8
	for _, f := range fields {
		if f.Multiline {
			height += 2
		}
	}
	if height > 36 {
		height = 36
	}
	modal := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(form, height, 0, true).
			AddItem(nil, 0, 1, false), 76, 0, true).
		AddItem(nil, 0, 1, false)
	t.pages.AddPage(formPage, modal, true, true)
	t.tv.SetFocus(form)
}

// onKey implements the WebView-like navigation: arrows move between sidebar
// and content, Tab cycles focus, Esc returns to the sidebar, F1 opens the
// command catalogue.
func (t *tuiApp) onKey(event *tcell.EventKey) *tcell.EventKey {
	if event.Key() == tcell.KeyCtrlC {
		t.tv.Stop()
		return nil
	}
	topModal := t.pages.HasPage(catalogPage) || t.pages.HasPage(formPage) || t.pages.HasPage(pickerPage) ||
		t.pages.HasPage(welcomePage) || t.pages.HasPage(tutorialPage) || t.pages.HasPage(languagePage)
	if event.Key() == tcell.KeyCtrlD && !topModal {
		t.showDebug()
		return nil
	}
	if t.pages.HasPage(catalogPage) {
		if event.Key() == tcell.KeyF1 || event.Key() == tcell.KeyEscape {
			t.closeCatalog()
			return nil
		}
		return event
	}
	if t.pages.HasPage(formPage) {
		if event.Key() == tcell.KeyEscape {
			t.pages.RemovePage(formPage)
			t.popFocus()
			return nil
		}
		return event
	}
	if t.pages.HasPage(pickerPage) {
		if event.Key() == tcell.KeyEscape {
			t.closePicker()
			return nil
		}
		return event
	}
	if t.pages.HasPage(debugPage) {
		switch event.Key() {
		case tcell.KeyEscape:
			t.closeDebug()
			return nil
		case tcell.KeyTab, tcell.KeyBacktab, tcell.KeyLeft, tcell.KeyRight:
			dir := 1
			if event.Key() == tcell.KeyBacktab || event.Key() == tcell.KeyLeft {
				dir = -1
			}
			t.cycleDebugFocus(dir)
			return nil
		}
		return event
	}
	if t.pages.HasPage(welcomePage) || t.pages.HasPage(tutorialPage) || t.pages.HasPage(languagePage) {
		if t.pages.HasPage(tutorialPage) {
			switch event.Key() {
			case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
				t.tutorial.text.InputHandler()(event, func(tview.Primitive) {})
				return nil
			}
		}
		switch event.Key() {
		case tcell.KeyTab, tcell.KeyBacktab, tcell.KeyLeft, tcell.KeyRight:
			dir := 1
			if event.Key() == tcell.KeyBacktab || event.Key() == tcell.KeyLeft {
				dir = -1
			}
			t.cycleOverlayFocus(dir)
			return nil
		case tcell.KeyEscape:
			if t.pages.HasPage(welcomePage) {
				t.welcome.onStart(t.welcome.selected)
				return nil
			}
			if t.pages.HasPage(tutorialPage) {
				t.tutorial.onDone()
				return nil
			}
			if t.pages.HasPage(languagePage) {
				t.closeLanguage()
				return nil
			}
		}
		return event
	}
	switch event.Key() {
	case tcell.KeyF2:
		t.showLanguage()
		return nil
	case tcell.KeyF1:
		t.openCatalog()
		return nil
	case tcell.KeyEscape:
		t.tv.SetFocus(t.nav)
		return nil
	case tcell.KeyTab:
		t.cycleFocus(1)
		return nil
	case tcell.KeyBacktab:
		t.cycleFocus(-1)
		return nil
	case tcell.KeyLeft, tcell.KeyRight, tcell.KeyUp, tcell.KeyDown:
		if t.handleArrow(event.Key()) {
			return nil
		}
	}
	return event
}

func (t *tuiApp) pageAt(index int) *pages.Page {
	if index < 0 || index >= len(t.pagesDef) {
		return nil
	}
	return t.pagesDef[index]
}

func (t *tuiApp) currentPage() *pages.Page {
	return t.pageAt(int(t.pageIndex.Load()))
}

// focusables is the Tab order of the current page, mirroring the visual
// layout: sidebar -> theme switch -> page body and buttons -> command input.
func (t *tuiApp) focusables() []tview.Primitive {
	list := []tview.Primitive{t.nav, t.themeBtn}
	if p := t.currentPage(); p != nil {
		list = append(list, p.Focus...)
	}
	return append(list, t.input)
}

func (t *tuiApp) cycleFocus(dir int) {
	list := t.focusables()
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
	next := (idx + dir + len(list)) % len(list)
	t.tv.SetFocus(list[next])
}

// handleArrow moves focus with the arrow keys and returns true when the key
// was consumed. Up/Down stay native for list, text, table and input widgets;
// Left/Right always travel the focus chain.
func (t *tuiApp) handleArrow(key tcell.Key) bool {
	cur := t.tv.GetFocus()
	if cur == t.catalog {
		return false
	}
	switch cur.(type) {
	case *tview.List, *tview.TextView, *tview.InputField, *tview.Table:
		if key == tcell.KeyUp || key == tcell.KeyDown {
			return false
		}
	case *tview.Form, *tview.TextArea:
		return false
	}
	p := t.currentPage()
	var focus []tview.Primitive
	if p != nil {
		focus = p.Focus
	}
	focusIdx := -1
	for i, item := range focus {
		if item == cur {
			focusIdx = i
			break
		}
	}
	switch key {
	case tcell.KeyLeft:
		t.cycleFocus(-1)
		return true
	case tcell.KeyRight:
		t.cycleFocus(1)
		return true
	case tcell.KeyUp:
		if focusIdx > 0 {
			t.tv.SetFocus(focus[0])
			return true
		}
		return false
	case tcell.KeyDown:
		if focusIdx > 0 {
			t.tv.SetFocus(t.input)
			return true
		}
		return false
	}
	return false
}

func (t *tuiApp) build() tview.Primitive {
	t.brandView = tview.NewTextView().
		SetDynamicColors(true).
		SetText(" SniShaper\n " + t.cat.Msg("brand_subtitle"))
	t.nav = tview.NewList().
		ShowSecondaryText(false).
		SetHighlightFullLine(true).
		SetSelectedFocusOnly(false).
		SetWrapAround(false)
	t.themeBtn = tview.NewButton(" " + t.T("sidebar.dark_mode")).
		SetSelectedFunc(t.toggleTheme)

	t.pagesDef = pages.All(t, t.logView)
	for _, p := range t.pagesDef {
		t.nav.AddItem(" "+t.navTitle(p), "", 0, nil)
	}
	t.nav.SetChangedFunc(func(index int, _ string, _ string, _ rune) {
		if index != int(t.pageIndex.Load()) {
			t.switchPage(index)
		}
	})
	t.nav.SetSelectedFunc(func(index int, _ string, _ string, _ rune) {
		if p := t.pageAt(index); p != nil && len(p.Focus) > 0 {
			t.tv.SetFocus(p.Focus[0])
		}
	})

	t.appTitle = tview.NewTextView().SetDynamicColors(true)
	t.appControl = tview.NewTextView().
		SetTextAlign(tview.AlignRight).
		SetText(t.cat.Msg("shortcut_hint"))
	t.appBar = tview.NewFlex().
		AddItem(t.appTitle, 0, 1, false).
		AddItem(t.appControl, 14, 0, false)

	t.content = tview.NewPages()
	for i, p := range t.pagesDef {
		t.content.AddPage(p.Key, p.View, true, i == 0)
	}
	if len(t.pagesDef) > 0 {
		t.content.SwitchToPage(t.pagesDef[0].Key)
	}

	t.message = tview.NewTextView().SetDynamicColors(true)
	t.footer = tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignCenter).
		SetText(t.cat.Msg("footer_text"))

	t.sidebar = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(t.brandView, 2, 0, false).
		AddItem(t.nav, 0, 1, true).
		AddItem(t.themeBtn, 1, 0, false)
	t.sidebar.SetBorder(true)

	main := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(t.appBar, 1, 0, false).
		AddItem(t.content, 0, 1, true).
		AddItem(t.message, 1, 0, false).
		AddItem(t.input, 1, 0, true).
		AddItem(t.footer, 1, 0, false)

	t.root = tview.NewFlex().
		AddItem(t.sidebar, sidebarWidth, 0, false).
		AddItem(main, 0, 1, true)

	t.applyTheme()
	t.switchPage(0)
	return t.root
}

// palette returns the colour set shared by the shell and every page.
func (t *tuiApp) palette() pages.Palette {
	if t.dark.Load() {
		return pages.Palette{
			BG:         tcell.NewRGBColor(16, 18, 24),
			Panel:      tcell.NewRGBColor(24, 27, 35),
			Bar:        tcell.NewRGBColor(20, 23, 31),
			Text:       tcell.NewRGBColor(230, 232, 238),
			Muted:      tcell.NewRGBColor(154, 161, 176),
			Border:     tcell.NewRGBColor(52, 58, 74),
			Accent:     tcell.NewRGBColor(64, 120, 242),
			AccentText: tcell.NewRGBColor(255, 255, 255),
			Warn:       tcell.NewRGBColor(245, 166, 35),
			OK:         tcell.NewRGBColor(63, 185, 125),
			Bad:        tcell.NewRGBColor(239, 83, 80),
		}
	}
	return pages.Palette{
		BG:         tcell.NewRGBColor(240, 242, 247),
		Panel:      tcell.NewRGBColor(255, 255, 255),
		Bar:        tcell.NewRGBColor(232, 235, 242),
		Text:       tcell.NewRGBColor(28, 32, 40),
		Muted:      tcell.NewRGBColor(91, 98, 112),
		Border:     tcell.NewRGBColor(200, 205, 216),
		Accent:     tcell.NewRGBColor(37, 99, 235),
		AccentText: tcell.NewRGBColor(255, 255, 255),
		Warn:       tcell.NewRGBColor(180, 83, 9),
		OK:         tcell.NewRGBColor(21, 128, 61),
		Bad:        tcell.NewRGBColor(185, 28, 28),
	}
}

func (t *tuiApp) applyTheme() {
	t.refreshSeq.Add(1)
	t.refreshMu.Lock()
	defer t.refreshMu.Unlock()
	p := t.palette()
	normal, active := pages.ButtonStyles(p)

	if t.root != nil {
		t.root.SetBackgroundColor(p.BG)
	}
	if t.sidebar != nil {
		t.sidebar.SetBorderColor(p.Border)
		t.sidebar.SetBackgroundColor(p.Panel)
	}
	if t.brandView != nil {
		t.brandView.SetTextColor(p.Text)
		t.brandView.SetBackgroundColor(p.Panel)
	}
	if t.nav != nil {
		t.nav.SetMainTextColor(p.Text).
			SetSelectedTextColor(p.AccentText).
			SetSelectedBackgroundColor(p.Accent).
			SetSelectedFocusOnly(false)
		t.nav.SetBackgroundColor(p.Panel)
	}
	if t.themeBtn != nil {
		t.themeBtn.SetStyle(normal).SetActivatedStyle(active)
		if t.dark.Load() {
			t.themeBtn.SetLabel(" " + t.T("sidebar.dark_mode"))
		} else {
			t.themeBtn.SetLabel(" " + t.T("sidebar.light_mode"))
		}
	}
	if t.appBar != nil {
		t.appBar.SetBackgroundColor(p.Bar)
	}
	if t.appTitle != nil {
		t.appTitle.SetTextColor(p.Text)
		t.appTitle.SetBackgroundColor(p.Bar)
	}
	if t.appControl != nil {
		t.appControl.SetTextColor(p.Muted)
		t.appControl.SetBackgroundColor(p.Bar)
	}
	if t.message != nil {
		t.message.SetTextColor(p.Muted)
		t.message.SetBackgroundColor(p.BG)
	}
	if t.footer != nil {
		t.footer.SetTextColor(p.Muted)
		t.footer.SetBackgroundColor(p.BG)
	}
	if t.input != nil {
		t.input.SetLabelColor(p.Accent).
			SetFieldBackgroundColor(p.Panel).
			SetFieldTextColor(p.Text).
			SetPlaceholderTextColor(p.Muted)
		t.input.SetBackgroundColor(p.Panel)
	}
	if t.catalog != nil {
		t.catalog.SetTextColor(p.Text)
		t.catalog.SetBorderColor(p.Border)
		t.catalog.SetBackgroundColor(p.Panel)
	}
	if t.brandView != nil {
		t.brandView.SetText(p.AccentBold() + "SniShaper[-:-:-]\n" + p.MutedTag() + tview.Escape(t.cat.Msg("brand_subtitle")) + "[-:-:-]")
	}
	if t.footer != nil {
		t.footer.SetText(p.MutedTag() + tview.Escape(t.cat.Msg("footer_text")) + "[-:-:-]")
	}
	if t.input != nil {
		t.input.SetPlaceholder(t.cat.Msg("input_placeholder"))
	}
	for _, page := range t.pagesDef {
		if page.Theme != nil {
			page.Theme(p)
		}
	}
	t.welcome.theme(p)
	t.tutorial.theme(p)
	t.language.theme(p)
	t.debug.theme(p)
	t.refreshOverlays()
}

func (t *tuiApp) pageTitle(p *pages.Page) string {
	if p.TitleKey != "" {
		return t.T(p.TitleKey)
	}
	return p.Title
}

// navTitle mirrors the labels in frontend/src/components/Sidebar.tsx.
func (t *tuiApp) navTitle(p *pages.Page) string {
	if p == nil {
		return ""
	}
	key := map[string]string{
		"dashboard":     "sidebar.dashboard",
		"proxies":       "sidebar.proxies",
		"subscriptions": "sidebar.subscriptions",
		"rules":         "sidebar.rules",
		"routing":       "sidebar.routing",
		"dns":           "sidebar.dns",
		"evolution":     "evolution.title",
		"logs":          "sidebar.logs",
		"connections":   "sidebar.connections",
		"settings":      "sidebar.settings",
		"about":         "sidebar.about",
	}[p.Key]
	if key == "" {
		return t.pageTitle(p)
	}
	return t.T(key)
}

func (t *tuiApp) setLanguage(lang string) {
	t.applyLanguage(lang)
	_ = t.app.SetLanguage(lang)
}

// applyLanguage updates the in-memory catalog and all labels without saving
// the setting, so the Welcome overlay can preview a language before Start.
func (t *tuiApp) applyLanguage(lang string) {
	t.catMu.Lock()
	t.cat = i18n.Load(lang)
	cat := t.cat
	t.catMu.Unlock()
	t.catalog.SetTitle(" " + cat.Msg("catalog_title") + " ")
	t.input.SetPlaceholder(cat.Msg("input_placeholder"))
	t.appControl.SetText(cat.Msg("shortcut_hint"))
	for i, p := range t.pagesDef {
		t.nav.SetItemText(i, " "+t.navTitle(p), "")
	}
	t.applyTheme()
	t.refreshOverlays()
	t.switchPage(int(t.pageIndex.Load()))
}

func (t *tuiApp) refreshOverlays() {
	t.welcome.refresh(t.cat)
	t.tutorial.refresh(t.cat)
	t.language.refresh(t.cat)
	t.debug.refresh(t.cat)
}

func (t *tuiApp) showWelcome() {
	t.welcome.selected = t.cat.Lang()
	t.welcome.refresh(t.cat)
	t.pages.AddPage(welcomePage, t.welcome.view, true, true)
	t.tv.SetFocus(t.welcome.start)
}

func (t *tuiApp) showTutorial() {
	t.pushFocus()
	t.tutorial.step = 0
	t.tutorial.refresh(t.cat)
	t.showTutorialRoute(t.tutorial)
	t.pages.AddPage(tutorialPage, t.tutorial.view, true, true)
	t.tv.SetFocus(t.tutorial.next)
}

func (t *tuiApp) showTutorialRoute(tr *tutorialOverlay) {
	if tr.step < len(tr.routes) {
		t.switchPage(tr.routes[tr.step])
	}
}

func (t *tuiApp) showLanguage() {
	t.pushFocus()
	t.language.refresh(t.cat)
	t.pages.AddPage(languagePage, t.language.view, true, true)
	if len(t.language.buttons) > 0 {
		t.tv.SetFocus(t.language.buttons[0])
	}
}

func (t *tuiApp) toggleTheme() {
	next := !t.dark.Load()
	t.dark.Store(next)
	if t.app != nil {
		mode := "dark"
		if !next {
			mode = "light"
		}
		_ = t.app.SetAppearanceMode(mode)
	}
	t.applyTheme()
	t.switchPage(int(t.pageIndex.Load()))
}

func (t *tuiApp) switchPage(index int) {
	p := t.pageAt(index)
	if p == nil {
		return
	}
	t.pageIndex.Store(int32(index))
	t.content.SwitchToPage(p.Key)
	pal := t.palette()
	t.appTitle.SetText(" " + pal.AccentBold() + "SniShaper[-:-:-]  " + pal.MutedTag() + "/[-:-:-]  " + pal.Bold() + tview.Escape(t.navTitle(p)) + "[-:-:-]")
	if p.Key == "logs" {
		t.logView.ScrollToEnd()
	}
	go t.refreshPage(index, false)
}

func (t *tuiApp) applyPageState(p *pages.Page, st pages.State) {
	if p == nil {
		return
	}
	focusChanged := false
	if st.Focus != nil && !pages.SameFocus(p.Focus, st.Focus) {
		p.Focus = st.Focus
		focusChanged = true
	}
	if st.Apply != nil {
		st.Apply()
	}
	if focusChanged && !t.hasModalOpen() {
		t.ensureFocusVisible()
	}
}

// refreshPage computes a page snapshot on a background goroutine and hands
// only the resulting State.Apply to the UI thread.
func (t *tuiApp) refreshPage(index int, force bool) {
	seq := t.refreshSeq.Add(1)
	t.refreshMu.RLock()
	status := t.statusLine()
	p := t.pageAt(index)
	var st pages.State
	if p != nil {
		st = p.Refresh(t)
	}
	t.refreshMu.RUnlock()
	t.tv.QueueUpdateDraw(func() {
		if seq < t.refreshSeq.Load() {
			return
		}
		if !force && int(t.pageIndex.Load()) != index {
			return
		}
		t.applyPageState(p, st)
		if t.message != nil {
			t.message.SetText(status)
		}
	})
}

func (t *tuiApp) run() error {
	t.app.SetCLIMode(true)
	t.app.SetSilentStdout(true)
	if err := t.app.StartupCLI(); err != nil {
		return fmt.Errorf("%s: %w", t.cat.Msg("startup_failed"), err)
	}
	t.emit(t.cat.Msg("ready"))

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		t.tv.Stop()
	}()

	t.tv.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		if w, h := screen.Size(); w != t.screenW || h != t.screenH {
			t.screenW, t.screenH = w, h
		}
		t.flushLogs()
		return false
	})

	go t.pollLogs()
	go t.refreshLoop()
	defer t.stopBackground()

	t.pages.AddPage("main", t.build(), true, true)
	t.tv.SetRoot(t.pages, true).EnableMouse(true)
	if addr := os.Getenv("SNISHAPER_TUI_CONTROL"); addr != "" {
		if bound, err := t.startControl(addr); err == nil {
			t.emit(t.Msg("control_started", map[string]any{"addr": bound + " token=" + t.controlToken()}))
		} else {
			t.emit(t.Msg("control_failed", map[string]any{"err": err.Error()}))
		}
	}
	defer t.stopControl()
	switch {
	case t.app.GetLanguage() == "":
		t.showWelcome()
	case !t.app.GetTutorialDone():
		t.showTutorial()
	default:
		t.tv.SetFocus(t.nav)
	}
	if err := t.tv.Run(); err != nil {
		return err
	}
	return nil
}

// emit records a line for the log view and as the latest status message.
// It is safe to call from any goroutine: the tview widgets are only touched
// on the UI thread (flushLogs in BeforeDraw / refreshLoop's QueueUpdateDraw).
func (t *tuiApp) emit(line string) {
	t.logMu.Lock()
	t.pendingLogs = append(t.pendingLogs, line)
	t.lastMsg = line
	t.logMu.Unlock()
}

func (t *tuiApp) flushLogs() {
	t.logMu.Lock()
	lines := t.pendingLogs
	t.pendingLogs = nil
	t.logMu.Unlock()
	if len(lines) == 0 {
		return
	}
	for _, l := range lines {
		fmt.Fprintln(t.logView, l)
	}
	if row, _ := t.logView.GetScrollOffset(); row < 5 {
		t.logView.ScrollToEnd()
	}
}

func (t *tuiApp) stopBackground() {
	t.stopOnce.Do(func() { close(t.stopCh) })
}

func (t *tuiApp) pollLogs() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-t.stopCh:
			return
		case <-ticker.C:
		}
		if t.app == nil {
			continue
		}
		appLines := nonEmptyLines(t.app.GetAppRecentLogs(200))
		coreLines := nonEmptyLines(t.app.GetCoreRecentLogs(400))
		newLines := append(dedupLines(appLines, &t.appAnchor), dedupLines(coreLines, &t.coreAnchor)...)
		if len(newLines) == 0 {
			continue
		}
		if len(newLines) > 800 {
			newLines = newLines[len(newLines)-800:]
		}
		t.logMu.Lock()
		t.pendingLogs = append(t.pendingLogs, newLines...)
		t.logMu.Unlock()
	}
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func dedupLines(lines []string, anchor *string) []string {
	if len(lines) == 0 {
		return nil
	}
	last := lines[len(lines)-1]
	if *anchor == "" {
		*anchor = last
		return lines
	}
	idx := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == *anchor {
			idx = i
		}
	}
	if idx >= 0 {
		lines = lines[idx+1:]
	}
	*anchor = last
	return lines
}

// refreshLoop updates the status line and the current page once per second.
// The App getters run on this goroutine; only the final widget writes hop to
// the UI thread.
func (t *tuiApp) refreshLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-t.stopCh:
			return
		case <-ticker.C:
		}
		if t.app == nil {
			continue
		}
		t.refreshPage(int(t.pageIndex.Load()), false)
	}
}

func (t *tuiApp) statusLine() string {
	if t.app == nil {
		return "SniShaper"
	}
	proxyOn := t.app.IsProxyRunning()
	sysProxyOn := t.app.GetSystemProxyStatus().Enabled
	tunOn := t.app.GetTUNStatus().Running
	port := t.app.GetListenPort()
	mode := t.app.GetProxyMode()
	on, off := t.Msg("on"), t.Msg("off")
	pal := t.palette()
	line := fmt.Sprintf(" %s%s[-:-:-] %s%s[-:-:-] %s%s[-:-:-]  :%d  %s:%s",
		t.Msg("proxy"), statusColor(pal, proxyOn, on, off),
		t.Msg("sysproxy"), statusColor(pal, sysProxyOn, on, off),
		t.Msg("tun"), statusColor(pal, tunOn, on, off),
		port, t.Msg("mode"), tview.Escape(mode))
	t.logMu.Lock()
	msg := t.lastMsg
	t.logMu.Unlock()
	if msg != "" {
		line += "  " + pal.MutedTag() + "|[-:-:-]  " + tview.Escape(msg)
	}
	return line
}

func statusColor(p pages.Palette, on bool, onText, offText string) string {
	if on {
		return p.OKTag() + tview.Escape(onText) + "[-:-:-]"
	}
	return p.BadTag() + tview.Escape(offText) + "[-:-:-]"
}

// commandAliases maps the Chinese verbs the panel accepts onto the command
// names the shared dispatcher knows.
var commandAliases = map[string]string{
	"状态": "status", "证书": "ca", "配置": "config", "版本": "version",
	"规则": "sites", "站点": "sites", "上游": "upstreams", "节点": "dns",
	"路由": "route", "统计": "stats", "更新": "update", "日志": "logs",
	"订阅": "sub", "订阅列表": "sub",
}

func (t *tuiApp) openCatalog() {
	t.pushFocus()
	var b strings.Builder
	pal := t.palette()
	for _, group := range commandCatalog() {
		fmt.Fprintf(&b, "%s%s[-:-:-]\n", pal.AccentBold(), tview.Escape(t.cat.CatalogGroup(group.Title)))
		for _, item := range group.Items {
			fmt.Fprintf(&b, "  %s%s[-:-:-] %s%s[-:-:-]\n", pal.Bold(), tview.Escape(t.cat.CatalogUsage(item.Usage)), pal.MutedTag(), tview.Escape(t.cat.CatalogDesc(item.Desc)))
		}
		b.WriteString("\n")
	}
	t.catalog.SetText(b.String())
	t.catalog.ScrollToBeginning()
	t.pages.AddPage(catalogPage, t.catalogModal(), true, true)
	t.tv.SetFocus(t.catalog)
}

func (t *tuiApp) closeCatalog() {
	t.pages.RemovePage(catalogPage)
	t.popFocus()
}

func (t *tuiApp) toggleCatalog() {
	if t.pages.HasPage(catalogPage) {
		t.closeCatalog()
		return
	}
	t.openCatalog()
}

// catalogModal centres the command catalogue so it reads as a panel instead of
// taking over the page area.
func (t *tuiApp) catalogModal() tview.Primitive {
	width, height := t.screenW, t.screenH
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	panelWidth := width - 4
	if panelWidth > 100 {
		panelWidth = 100
	}
	panelHeight := height - 4
	if panelHeight > 30 {
		panelHeight = 30
	}
	if panelWidth < 20 {
		panelWidth = 20
	}
	if panelHeight < 6 {
		panelHeight = 6
	}
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(t.catalog, panelHeight, 1, true).
			AddItem(nil, 0, 1, false), panelWidth, 1, true).
		AddItem(nil, 0, 1, false)
}

// splitCommandArgs tokenizes a TUI command line the way a shell does, so
// quoted JSON values with spaces reach decodeJSONArg intact.
func splitCommandArgs(line string) []string {
	var args []string
	var cur strings.Builder
	inToken := false
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if quote == '"' && c == '\\' && i+1 < len(line) {
				i++
				cur.WriteByte(line[i])
				continue
			}
			if c == quote {
				quote = 0
				continue
			}
			cur.WriteByte(c)
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			inToken = true
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}
		if c == '\\' && i+1 < len(line) {
			i++
			cur.WriteByte(line[i])
			inToken = true
			continue
		}
		cur.WriteByte(c)
		inToken = true
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args
}

func (t *tuiApp) execCommand(cmdline string) {
	fields := splitCommandArgs(cmdline)
	if len(fields) == 0 {
		return
	}
	cmd := strings.ToLower(fields[0])
	args := fields[1:]

	t.emit("> " + cmdline)

	switch cmd {
	case "debug":
		t.showDebug()
		return
	case "control":
		addr := ""
		if len(args) > 0 {
			addr = args[0]
		}
		if bound, err := t.startControl(addr); err != nil {
			t.emit(t.Msg("control_failed", map[string]any{"err": err.Error()}))
		} else {
			t.emit(t.Msg("control_started", map[string]any{"addr": bound + " token=" + t.controlToken()}))
		}
		return
	case "help", "h", "?", "帮助", "目录", "catalog":
		// execCommand runs on the event loop, so the page change is applied
		// directly: QueueUpdateDraw from inside the loop would deadlock.
		t.openCatalog()
		return
	case "start", "启动", "on", "proxyon", "代理on":
		go func() {
			opStartProxy(t.emit)
			t.refreshNow()
		}()
		return
	case "stop", "停止", "off", "proxyoff", "代理off":
		go func() {
			opStopProxy(t.emit)
			t.refreshNow()
		}()
		return
	case "proxy", "代理":
		if len(args) == 1 && (args[0] == "off" || args[0] == "停止" || args[0] == "关") {
			go func() {
				opStopProxy(t.emit)
				t.refreshNow()
			}()
			return
		}
		go func() {
			opStartProxy(t.emit)
			t.refreshNow()
		}()
		return
	case "sysproxy", "sp", "系统代理":
		if len(args) == 0 {
			t.emit(t.cat.Msg("usage_sysproxy"))
			return
		}
		switch args[0] {
		case "on", "开":
			go func() {
				opEnableSysProxy(t.emit)
				t.refreshNow()
			}()
		case "off", "关":
			go func() {
				opDisableSysProxy(t.emit)
				t.refreshNow()
			}()
		default:
			t.emit(t.cat.Msg("usage_sysproxy"))
		}
		return
	case "clear", "cls", "清屏":
		t.clearLogView()
		return
	case "tui", "panel":
		t.emit(t.Msg("ready"))
		return
	case "quit", "exit", "q", "退出":
		t.tv.Stop()
		return
	}

	if alias, ok := commandAliases[cmd]; ok {
		cmd = alias
		fields[0] = alias
	}

	// Everything else goes through the same dispatcher the shell entry point
	// uses, so the panel exposes exactly the same command set.
	if !isKnownCommand(cmd) {
		t.emit(t.cat.Msg("unknown_cmd", map[string]any{"cmd": cmd}))
		return
	}
	go func() {
		if code := dispatchCommand(fields, t.emit); code != 0 {
			t.emit(t.cat.Msg("exit_code", map[string]any{"code": code}))
		}
		t.refreshNow()
	}()
}

func (t *tuiApp) clearLogView() {
	t.logView.Clear()
	t.logView.ScrollToEnd()
	t.emit(t.cat.Msg("log_cleared"))
}

func (t *tuiApp) toggleLogCapture() {
	if t.busy.Swap(true) {
		return
	}
	go func() {
		defer t.busy.Store(false)
		var err error
		if t.app.IsLogCaptureEnabled() {
			err = t.app.StopLogCapture()
		} else {
			err = t.app.StartLogCapture()
		}
		if err != nil {
			t.emit(t.cat.Msg("capture_failed", map[string]any{"err": err.Error()}))
		}
		t.refreshNow()
	}()
}

// refreshNow pushes an immediate UI refresh from any goroutine.
func (t *tuiApp) refreshNow() {
	t.refreshPage(int(t.pageIndex.Load()), false)
}

// refreshPageSync is used by deterministic render tests only.
func (t *tuiApp) refreshPageSync(index int) {
	seq := t.refreshSeq.Add(1)
	t.refreshMu.RLock()
	status := t.statusLine()
	p := t.pageAt(index)
	var st pages.State
	if p != nil {
		st = p.Refresh(t)
	}
	t.refreshMu.RUnlock()
	if seq == t.refreshSeq.Load() {
		t.applyPageState(p, st)
		if t.message != nil {
			t.message.SetText(status)
		}
	}
}

// isKnownCommand reports whether the verb appears in the command catalogue.
func isKnownCommand(verb string) bool {
	for _, group := range commandCatalog() {
		for _, item := range group.Items {
			if name, _, ok := strings.Cut(item.Usage, " "); ok && name == verb {
				return true
			}
			if item.Usage == verb {
				return true
			}
		}
	}
	return false
}
