package cliapp

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"snishaper/internal/cliapp/i18n"
	"snishaper/internal/cliapp/pages"
)

var (
	symbolCheckRe  = regexp.MustCompile(`[\x{00A9}\x{00B7}\x{2022}\x{2026}\x{2190}-\x{21FF}\x{2500}-\x{25FF}\x{2600}-\x{27BF}\x{1F000}-\x{1FAFF}]`)
	hardColorCheck = regexp.MustCompile(`\[(white|aqua|yellow|gray|green|red|black|blue|cyan|magenta)(?::[^\]]*)?\]|\[#[0-9a-fA-F]{3,6}|"(green|red|yellow|white|black|aqua|gray):`)
)

func TestShellHasNoHardcodedColorsOrSymbols(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, filepath.Join("i18n", "tui.go"), filepath.Join("i18n", "catalog.go"))
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if symbolCheckRe.MatchString(line) {
				t.Errorf("%s:%d: decorative symbol in %q", f, i+1, trimmed)
			}
			if hardColorCheck.MatchString(line) {
				t.Errorf("%s:%d: hardcoded colour in %q", f, i+1, trimmed)
			}
		}
	}
}

func TestCommandCatalogTranslationsCoverAllEntries(t *testing.T) {
	hasCJK := func(s string) bool {
		for _, r := range s {
			if r >= 0x4E00 && r <= 0x9FFF {
				return true
			}
		}
		return false
	}
	for _, lang := range []string{"en", "ru"} {
		cat := i18n.Load(lang)
		for _, group := range commandCatalog() {
			if got := cat.CatalogGroup(group.Title); hasCJK(got) {
				t.Errorf("%s: untranslated group %q", lang, group.Title)
			}
			for _, item := range group.Items {
				if got := cat.CatalogUsage(item.Usage); hasCJK(got) {
					t.Errorf("%s: untranslated usage %q -> %q", lang, item.Usage, got)
				}
				if got := cat.CatalogDesc(item.Desc); hasCJK(got) {
					t.Errorf("%s: untranslated desc %q -> %q", lang, item.Desc, got)
				}
			}
		}
	}
}

func TestTableArrowKeysAndOverlayFocus(t *testing.T) {
	tui, sim := startTestTUI(t)
	go func() { _ = tui.tv.Run() }()
	defer func() {
		tui.tv.Stop()
		sim.Fini()
	}()

	table := tview.NewTable().SetSelectable(true, false)
	done := make(chan bool, 1)
	tui.refreshMu.Lock()
	tui.tv.QueueUpdate(func() {
		tui.switchPage(8)
		orig := tui.pagesDef[8].Focus
		defer func() { tui.pagesDef[8].Focus = orig }()
		tui.pagesDef[8].Focus = []tview.Primitive{table, tui.input}
		tui.tv.SetFocus(table)
		consumed := tui.handleArrow(tcell.KeyUp)
		upNative := !consumed && tui.tv.GetFocus() == table
		consumed = tui.handleArrow(tcell.KeyLeft)
		tui.tv.SetFocus(table)
		consumedRight := tui.handleArrow(tcell.KeyRight)
		done <- upNative && consumed && consumedRight && tui.tv.GetFocus() == tui.input
	})
	ok := <-done
	tui.refreshMu.Unlock()
	if !ok {
		t.Fatal("Table Up/Down must stay native and Left/Right must move along focus chain")
	}

	tui.tv.QueueUpdate(func() {
		tui.showLanguage()
	})
	time.Sleep(80 * time.Millisecond)
	sim.InjectKey(tcell.KeyTab, 9, tcell.ModNone)
	time.Sleep(80 * time.Millisecond)
	tui.tv.QueueUpdate(func() {
		done <- tui.tv.GetFocus() == tui.language.buttons[1]
	})
	if !<-done {
		t.Fatal("language overlay Tab did not cycle focus")
	}
	sim.InjectKey(tcell.KeyEscape, 27, tcell.ModNone)
	time.Sleep(80 * time.Millisecond)
	tui.tv.QueueUpdate(func() {
		done <- !tui.pages.HasPage(languagePage)
	})
	if !<-done {
		t.Fatal("language overlay Esc did not close")
	}
}

func TestArrowKeysNativeUpDownAndFocusChainForInputFields(t *testing.T) {
	cleanTUIRenderArtifacts()
	defer cleanTUIRenderArtifacts()
	tui, sim := startTestTUI(t)
	go func() { _ = tui.tv.Run() }()
	defer func() {
		tui.tv.Stop()
		sim.Fini()
	}()

	done := make(chan string, 1)
	tui.tv.QueueUpdate(func() {
		tui.switchPage(8)
		field := tview.NewInputField().SetText("abc")
		text := tview.NewTextView()
		table := tview.NewTable()
		orig := tui.pagesDef[8].Focus
		defer func() { tui.pagesDef[8].Focus = orig }()
		tui.pagesDef[8].Focus = []tview.Primitive{field, text, table}

		tui.tv.SetFocus(field)
		if tui.handleArrow(tcell.KeyUp) || tui.handleArrow(tcell.KeyDown) {
			done <- "InputField Up/Down must stay native"
			return
		}
		if !tui.handleArrow(tcell.KeyRight) || tui.tv.GetFocus() != text {
			done <- "InputField Right must move along the focus chain"
			return
		}
		tui.tv.SetFocus(table)
		if tui.handleArrow(tcell.KeyUp) || tui.handleArrow(tcell.KeyDown) {
			done <- "Table Up/Down must stay native"
			return
		}
		if !tui.handleArrow(tcell.KeyRight) || tui.tv.GetFocus() != tui.input {
			done <- "Table Right must move to the command input"
			return
		}
		if !tui.handleArrow(tcell.KeyLeft) || tui.tv.GetFocus() != table {
			done <- "InputField Left must return to the previous focus"
			return
		}
		done <- ""
	})
	if msg := <-done; msg != "" {
		t.Fatal(msg)
	}
}

func TestWelcomeEscSkipsAndLanguagePickRestoresFocus(t *testing.T) {
	cleanTUIRenderArtifacts()
	defer cleanTUIRenderArtifacts()
	tui, sim := startTestTUI(t)
	go func() { _ = tui.tv.Run() }()
	defer func() {
		tui.tv.Stop()
		sim.Fini()
	}()
	if err := tui.app.SetTutorialDone(); err != nil {
		t.Fatal(err)
	}

	opened := make(chan struct{})
	tui.tv.QueueUpdate(func() {
		tui.showWelcome()
		close(opened)
	})
	<-opened
	time.Sleep(60 * time.Millisecond)
	sim.InjectKey(tcell.KeyEscape, 27, tcell.ModNone)
	time.Sleep(100 * time.Millisecond)
	afterEsc := make(chan bool, 1)
	tui.tv.QueueUpdate(func() {
		afterEsc <- !tui.pages.HasPage(welcomePage) && tui.app.GetLanguage() == "zh"
	})
	if !<-afterEsc {
		t.Fatal("Welcome Esc must skip using the selected language and persist it")
	}

	restored := make(chan bool, 1)
	tui.tv.QueueUpdate(func() {
		tui.tv.SetFocus(tui.nav)
		tui.showLanguage()
	})
	time.Sleep(60 * time.Millisecond)
	sim.InjectKey(tcell.KeyTab, 9, tcell.ModNone)
	time.Sleep(60 * time.Millisecond)
	sim.InjectKey(tcell.KeyEnter, 13, tcell.ModNone)
	time.Sleep(120 * time.Millisecond)
	tui.tv.QueueUpdate(func() {
		restored <- !tui.pages.HasPage(languagePage) && tui.tv.GetFocus() == tui.nav && len(tui.pickerFocusStack) == 0
	})
	if !<-restored {
		t.Fatal("language pick must close the overlay and pop the focus stack")
	}
}

func TestCatalogTakesFocusAndRestoresOnClose(t *testing.T) {
	cleanTUIRenderArtifacts()
	defer cleanTUIRenderArtifacts()
	tui, sim := startTestTUI(t)
	go func() { _ = tui.tv.Run() }()
	defer func() {
		tui.tv.Stop()
		sim.Fini()
	}()

	step := make(chan bool, 1)
	tui.tv.QueueUpdate(func() {
		tui.tv.SetFocus(tui.input)
		tui.openCatalog()
		step <- tui.pages.HasPage(catalogPage) && tui.tv.GetFocus() == tui.catalog
	})
	if !<-step {
		t.Fatal("catalogue must take keyboard focus for scrolling")
	}
	sim.InjectKey(tcell.KeyEscape, 27, tcell.ModNone)
	time.Sleep(80 * time.Millisecond)
	tui.tv.QueueUpdate(func() {
		step <- !tui.pages.HasPage(catalogPage) && tui.tv.GetFocus() == tui.input
	})
	if !<-step {
		t.Fatal("closing the catalogue must restore the previous focus")
	}
}

func TestArrowChainReachesThemeButton(t *testing.T) {
	cleanTUIRenderArtifacts()
	defer cleanTUIRenderArtifacts()
	tui, sim := startTestTUI(t)
	defer sim.Fini()
	tui.tv.SetFocus(tui.nav)
	tui.handleArrow(tcell.KeyRight)
	if tui.tv.GetFocus() != tui.themeBtn {
		t.Fatal("Right from the sidebar must reach the theme toggle in the focus chain")
	}
}

func TestPickerGroupDisabledAndCopy(t *testing.T) {
	cleanTUIRenderArtifacts()
	defer cleanTUIRenderArtifacts()
	tui, sim := startTestTUI(t)
	go func() { _ = tui.tv.Run() }()
	defer func() {
		tui.tv.Stop()
		sim.Fini()
	}()

	picked := make(chan string, 1)
	tui.tv.QueueUpdate(func() {
		tui.ShowPicker("Pick", []pages.Option{
			{Group: "Physical", Label: "eth0", OnSelect: func() { picked <- "eth0" }},
			{Group: "Self", Label: "tun0", Disabled: true, OnSelect: func() { picked <- "tun0" }},
			{Label: "wlan0", OnSelect: func() { picked <- "wlan0" }},
		})
	})
	time.Sleep(80 * time.Millisecond)
	sim.InjectKey(tcell.KeyDown, 0, tcell.ModNone)
	time.Sleep(50 * time.Millisecond)
	sim.InjectKey(tcell.KeyEnter, 13, tcell.ModNone)
	time.Sleep(50 * time.Millisecond)
	sim.InjectKey(tcell.KeyEnter, 13, tcell.ModNone)
	select {
	case got := <-picked:
		if got != "wlan0" {
			t.Fatalf("selected disabled row: got %q, want wlan0", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("picker skipped disabled row but did not select next option")
	}
}
