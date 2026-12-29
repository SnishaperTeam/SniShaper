package cliapp

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"snishaper/app"
	"snishaper/internal/cliapp/i18n"
)

func debugStep(tb *testing.T, t *tuiApp, fn func()) {
	tb.Helper()
	done := make(chan struct{})
	t.tv.QueueUpdate(func() {
		defer close(done)
		fn()
	})
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		tb.Fatal("UI loop timeout")
	}
}

func debugKey(tb *testing.T, sim tcell.SimulationScreen, key tcell.Key, r rune) {
	tb.Helper()
	sim.InjectKey(key, r, tcell.ModNone)
	time.Sleep(150 * time.Millisecond)
}

func debugRunAction(tb *testing.T, t *tuiApp, key string) {
	tb.Helper()
	debugStep(tb, t, func() {
		for _, act := range t.debug.actions {
			if act.key == key {
				res := act.run(t)
				if res != "" {
					t.debug.last = res
				}
				t.debug.refresh(t.cat)
				return
			}
		}
		tb.Errorf("debug action %q not found", key)
	})
}

func TestDebugBackdoorKeyboardAndActions(t *testing.T) {
	defer cleanTUIRenderArtifacts()
	tui, sim := startTestTUI(t)
	go func() { _ = tui.tv.Run() }()
	defer func() {
		tui.tv.Stop()
		sim.Fini()
	}()

	debugKey(t, sim, tcell.KeyCtrlD, 4)
	debugStep(t, tui, func() {
		if !tui.pages.HasPage(debugPage) {
			t.Error("Ctrl+D did not open debug overlay")
		}
		if tui.tv.GetFocus() != tui.debug.list {
			t.Error("debug overlay did not focus its action list")
		}
	})
	if isKnownCommand("debug") || isKnownCommand("control") {
		t.Fatal("debug and control commands must stay hidden from command catalogue")
	}

	debugRunAction(t, tui, "state")
	debugStep(t, tui, func() {
		if got := tui.debug.last; got != tui.Msg("debug_done_state") {
			t.Errorf("state action result = %q", got)
		}
	})

	beforeLang := tui.cat.Lang()
	nextLang := map[string]string{"zh": "en", "en": "ru", "ru": "zh"}[beforeLang]
	debugRunAction(t, tui, "language")
	debugStep(t, tui, func() {
		if tui.cat.Lang() != nextLang {
			t.Errorf("language cycle = %q, want %q", tui.cat.Lang(), nextLang)
		}
	})
	debugRunAction(t, tui, "theme")
	debugStep(t, tui, func() {
		if tui.dark.Load() {
			t.Error("theme toggle did not switch to light")
		}
	})
	debugRunAction(t, tui, "focus")
	debugRunAction(t, tui, "refresh")
	debugRunAction(t, tui, "logs")
	debugStep(t, tui, func() {
		if tui.debug.last != tui.Msg("debug_done_logs") {
			t.Errorf("logs probe result = %q", tui.debug.last)
		}
	})
	debugRunAction(t, tui, "picker")
	debugStep(t, tui, func() {
		if !tui.pages.HasPage(pickerPage) {
			t.Error("picker probe did not open picker")
		}
	})
	debugKey(t, sim, tcell.KeyDown, 0)
	debugKey(t, sim, tcell.KeyEnter, 13)
	debugStep(t, tui, func() {
		if tui.pages.HasPage(pickerPage) {
			t.Error("picker probe did not close on Enter")
		}
	})
	debugRunAction(t, tui, "form")
	debugStep(t, tui, func() {
		if !tui.pages.HasPage(formPage) {
			t.Error("form probe did not open form")
		}
	})
	for _, r := range "probe-ok" {
		debugKey(t, sim, tcell.KeyRune, r)
	}
	debugStep(t, tui, func() {
		var findForm func(tview.Primitive) *tview.Form
		findForm = func(p tview.Primitive) *tview.Form {
			if f, ok := p.(*tview.Form); ok {
				return f
			}
			if f, ok := p.(*tview.Flex); ok {
				for j := 0; j < f.GetItemCount(); j++ {
					if got := findForm(f.GetItem(j)); got != nil {
						return got
					}
				}
			}
			return nil
		}
		_, front := tui.pages.GetFrontPage()
		if f := findForm(front); f != nil {
			f.SetFocus(3)
		}
	})
	debugKey(t, sim, tcell.KeyEnter, 13)
	debugStep(t, tui, func() {
		if tui.pages.HasPage(formPage) {
			t.Error("form probe did not close on submit")
		}
		tui.logMu.Lock()
		lines := strings.Join(tui.pendingLogs, "\n")
		tui.logMu.Unlock()
		if !strings.Contains(lines, "probe-ok") {
			t.Errorf("form submit result missing from logs: %q", lines)
		}
	})
	debugRunAction(t, tui, "selftest")
	debugStep(t, tui, func() {
		want := tui.Msg("debug_selftest_ok", map[string]any{
			"pages": len(tui.pagesDef), "focus": len(tui.pagesDef), "keys": debugMessageKeyCount(),
		})
		if tui.debug.last != want {
			t.Errorf("self-test failed: got %q, want %q", tui.debug.last, want)
		}
	})
	debugRunAction(t, tui, "control")
	debugStep(t, tui, func() {
		if tui.control == nil || tui.controlAddr() == "" {
			t.Error("control channel did not start")
		}
	})
	debugRunAction(t, tui, "control")
	debugStep(t, tui, func() {
		if tui.control != nil {
			t.Error("control channel did not stop")
		}
	})

	debugStep(t, tui, func() { tui.tv.SetFocus(tui.debug.list) })
	debugKey(t, sim, tcell.KeyTab, 9)
	debugStep(t, tui, func() {
		if tui.tv.GetFocus() != tui.debug.info {
			t.Error("Tab did not move focus inside debug overlay")
		}
	})
	debugKey(t, sim, tcell.KeyEscape, 27)
	debugStep(t, tui, func() {
		if tui.pages.HasPage(debugPage) {
			t.Error("Esc did not close debug overlay")
		}
	})

	debugStep(t, tui, func() { tui.execCommand("debug") })
	debugStep(t, tui, func() {
		if !tui.pages.HasPage(debugPage) {
			t.Error("hidden debug command did not open overlay")
		}
	})
	debugKey(t, sim, tcell.KeyCtrlD, 4)
	debugStep(t, tui, func() {
		if tui.pages.HasPage(debugPage) {
			t.Error("Ctrl+D did not toggle debug overlay closed")
		}
	})
}

func TestDebugBackdoorSweepsEveryPageLanguageAndTheme(t *testing.T) {
	defer cleanTUIRenderArtifacts()
	a := app.NewAppConfigOnly()
	a.SetSilentStdout(true)
	tui := newTUI(a)
	root := tui.build()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(150, 45)
	tui.tv.SetRoot(root, true)
	tui.showDebug()
	for _, lang := range []string{"zh", "en", "ru"} {
		tui.setLanguage(lang)
		for _, dark := range []bool{true, false} {
			tui.dark.Store(dark)
			tui.applyTheme()
			for i, p := range tui.pagesDef {
				tui.switchPage(i)
				tui.refreshPageSync(i)
				screen.Clear()
				tui.root.Draw(screen)
				screen.Show()
				cells, _, _ := screen.GetContents()
				painted := 0
				for _, cell := range cells {
					r := ' '
					if len(cell.Runes) > 0 {
						r = cell.Runes[0]
					}
					if r == ' ' || r == 0 || (r >= 0x2500 && r <= 0x257F) {
						continue
					}
					painted++
					if !dark {
						fg, bg, _ := cell.Style.Decompose()
						if isLightColor(fg) && isLightColor(bg) {
							t.Fatalf("light mode page %s (%s): low contrast fg=%v bg=%v rune=%q", p.Key, lang, fg, bg, r)
						}
					}
				}
				if painted < 20 {
					t.Fatalf("page %s (%s dark=%v) rendered %d cells", p.Key, lang, dark, painted)
				}
				if len(p.Focus) == 0 {
					t.Errorf("page %s has empty focus chain", p.Key)
				}
			}
		}
	}
	screen.Fini()
}

func debugMessageKeyCount() int {
	n := 0
	for _, k := range i18n.DebugMessageKeys() {
		if strings.HasPrefix(k, "debug") {
			n++
		}
	}
	return n
}
