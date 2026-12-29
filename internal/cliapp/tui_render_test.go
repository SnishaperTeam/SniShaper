package cliapp

import (
	"os"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"snishaper/app"
	"snishaper/internal/cliapp/pages"
)

type errStr string

func (e errStr) Error() string { return string(e) }

// TestTUIRendersAllPagesAllLocalesAndThemes draws every page on a simulation
// screen in zh/en/ru and dark/light themes, and asserts light mode never
// paints light text on a light background.
func cleanTUIRenderArtifacts() {
	_ = os.Remove("config/settings.json")
	_ = os.Remove("config")
	_ = os.Remove("rules/config.json")
	_ = os.Remove("rules/config.upstream.json")
	_ = os.Remove("rules")
}

func TestTUIRendersAllPagesAllLocalesAndThemes(tb *testing.T) {
	tb.Cleanup(cleanTUIRenderArtifacts)
	a := app.NewAppConfigOnly()
	t := newTUI(a)
	t.app.SetSilentStdout(true)
	root := t.build()

	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		tb.Fatalf("screen init: %v", err)
	}
	defer screen.Fini()
	screen.SetSize(150, 45)
	t.tv.SetRoot(root, true)

	for _, lang := range []string{"zh", "en", "ru"} {
		t.setLanguage(lang)
		for _, dark := range []bool{true, false} {
			t.dark.Store(dark)
			t.applyTheme()
			for i, p := range t.pagesDef {
				t.switchPage(i)
				t.refreshPageSync(i)
				screen.Clear()
				t.root.Draw(screen)
				screen.Show()

				cells, w, h := screen.GetContents()
				_ = w
				_ = h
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
							tb.Errorf("light mode page %s (%s): low-contrast fg=%v on bg=%v rune=%q", p.Key, lang, fg, bg, r)
							return
						}
					}
				}
				if painted < 20 {
					tb.Errorf("page %s (%s dark=%v) rendered almost no text (%d cells)", p.Key, lang, dark, painted)
				}
			}
		}
	}
}

func isLightColor(c tcell.Color) bool {
	r, g, b := c.RGB()
	return r > 195 && g > 195 && b > 195
}

func startTestTUI(tb *testing.T) (*tuiApp, tcell.SimulationScreen) {
	tb.Helper()
	a := app.NewAppConfigOnly()
	a.SetSilentStdout(true)
	t := newTUI(a)
	root := t.build()
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		tb.Fatal(err)
	}
	sim.SetSize(140, 40)
	t.tv.SetScreen(sim)
	t.tv.SetRoot(t.pages, true)
	t.pages.AddPage("main", root, true, true)
	return t, sim
}

func TestTUIRefreshAndModalsWorkFromEventLoop(t *testing.T) {
	defer cleanTUIRenderArtifacts()
	tui, sim := startTestTUI(t)
	go func() { _ = tui.tv.Run() }()
	defer func() {
		tui.tv.Stop()
		sim.Fini()
	}()

	uiDone := make(chan error, 1)
	tui.tv.QueueUpdate(func() {
		// Calling Host.Refresh() from the UI thread must never deadlock.
		tui.Refresh()
		tui.ShowPicker("Pick", []pages.Option{
			{Label: "first"},
			{Label: "second"},
		})
		if !tui.pages.HasPage(pickerPage) {
			uiDone <- errStr("picker not open")
			return
		}
		uiDone <- nil
	})
	select {
	case err := <-uiDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("UI thread deadlocked on Refresh or ShowPicker")
	}

	// Escape closes the picker (handled on the UI thread).
	closed := make(chan bool, 1)
	tui.tv.QueueUpdate(func() {
		tui.onKey(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
		closed <- !tui.pages.HasPage(pickerPage)
	})
	select {
	case ok := <-closed:
		if !ok {
			t.Fatal("picker still open after Esc")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout checking picker close")
	}

	// Keyboard selection in ShowPicker via simulation screen.
	picked := make(chan string, 1)
	tui.tv.QueueUpdate(func() {
		tui.ShowPicker("Pick", []pages.Option{
			{Label: "alpha", OnSelect: func() { picked <- "alpha" }},
			{Label: "beta", OnSelect: func() { picked <- "beta" }},
		})
	})
	time.Sleep(100 * time.Millisecond)
	sim.InjectKey(tcell.KeyDown, 0, tcell.ModNone)
	time.Sleep(50 * time.Millisecond)
	sim.InjectKey(tcell.KeyEnter, 13, tcell.ModNone)
	select {
	case got := <-picked:
		if got != "beta" {
			t.Fatalf("picked %q, want beta", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("picker selection callback not called")
	}

	// Keyboard typing in ShowForm and submitting via Save button.
	submitted := make(chan string, 1)
	tui.tv.QueueUpdate(func() {
		tui.ShowForm("Form", []pages.Field{{Key: "name", Label: "Name", Initial: ""}}, func(values map[string]string) {
			submitted <- values["name"]
		})
	})
	time.Sleep(100 * time.Millisecond)
	for _, r := range "xyz" {
		sim.InjectKey(tcell.KeyRune, r, tcell.ModNone)
		time.Sleep(20 * time.Millisecond)
	}
	// Move focus from input to first form button and press Enter.
	sim.InjectKey(tcell.KeyTab, 9, tcell.ModNone)
	time.Sleep(50 * time.Millisecond)
	sim.InjectKey(tcell.KeyEnter, 13, tcell.ModNone)
	select {
	case got := <-submitted:
		if got != "xyz" {
			t.Fatalf("submitted %q, want xyz", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("form submit callback not called")
	}
}

func TestTUIOverlayKeyboardNavigation(t *testing.T) {
	defer cleanTUIRenderArtifacts()
	tui, sim := startTestTUI(t)
	go func() { _ = tui.tv.Run() }()
	defer func() {
		tui.tv.Stop()
		sim.Fini()
	}()

	// Welcome: Tab cycles from Start to the language buttons.
	state := make(chan bool, 1)
	tui.tv.QueueUpdate(func() {
		tui.showWelcome()
		state <- tui.tv.GetFocus() == tui.welcome.start
	})
	if !<-state {
		t.Fatal("welcome did not focus start button")
	}
	sim.InjectKey(tcell.KeyTab, 9, tcell.ModNone)
	time.Sleep(100 * time.Millisecond)
	tui.tv.QueueUpdate(func() {
		state <- tui.tv.GetFocus() == tui.welcome.buttons[0]
	})
	if !<-state {
		t.Fatal("Tab on welcome overlay did not reach language buttons")
	}

	// Language overlay: Esc closes and restores focus.
	tui.tv.QueueUpdate(func() {
		tui.pages.RemovePage(welcomePage)
		tui.showLanguage()
		state <- tui.pages.HasPage(languagePage)
	})
	if !<-state {
		t.Fatal("language overlay did not open")
	}
	sim.InjectKey(tcell.KeyEscape, 27, tcell.ModNone)
	time.Sleep(100 * time.Millisecond)
	tui.tv.QueueUpdate(func() { state <- !tui.pages.HasPage(languagePage) })
	if !<-state {
		t.Fatal("Esc did not close language overlay")
	}

	// Tutorial: Esc skips and marks tutorial done.
	tui.tv.QueueUpdate(func() {
		tui.showTutorial()
		state <- tui.pages.HasPage(tutorialPage)
	})
	if !<-state {
		t.Fatal("tutorial overlay did not open")
	}
	sim.InjectKey(tcell.KeyEscape, 27, tcell.ModNone)
	time.Sleep(100 * time.Millisecond)
	tui.tv.QueueUpdate(func() {
		state <- !tui.pages.HasPage(tutorialPage) && tui.app.GetTutorialDone()
	})
	if !<-state {
		t.Fatal("Esc did not skip tutorial")
	}
}
