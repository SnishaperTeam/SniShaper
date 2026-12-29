package cliapp

import (
	"fmt"

	"github.com/rivo/tview"

	"snishaper/internal/cliapp/i18n"
	"snishaper/internal/cliapp/pages"
)

const (
	welcomePage  = "welcome"
	tutorialPage = "tutorial"
	languagePage = "language"
)

type langChoice struct {
	id    string
	label string
	sub   string
}

func langChoices() []langChoice {
	out := make([]langChoice, 0, len(i18n.Languages))
	for _, l := range i18n.Languages {
		out = append(out, langChoice{id: l.ID, label: l.Label, sub: l.Sub})
	}
	return out
}

// welcomeOverlay mirrors frontend/src/pages/Welcome.tsx.
type welcomeOverlay struct {
	pal      pages.Palette
	view     *tview.Flex
	panel    *tview.Flex
	body     *tview.Flex
	langRow  *tview.Flex
	title    *tview.TextView
	sub      *tview.TextView
	buttons  []*tview.Button
	start    *tview.Button
	choices  []langChoice
	selected string
	onStart  func(lang string)
}

func newWelcomeOverlay(t *tuiApp) *welcomeOverlay {
	w := &welcomeOverlay{
		choices:  langChoices(),
		selected: "zh",
		onStart: func(lang string) {
			t.setLanguage(lang)
			t.pages.RemovePage(welcomePage)
			t.tv.SetFocus(t.nav)
			if !t.app.GetTutorialDone() {
				t.showTutorial()
			}
		},
	}
	w.title = tview.NewTextView().SetTextAlign(tview.AlignCenter).SetDynamicColors(true)
	w.sub = tview.NewTextView().SetTextAlign(tview.AlignCenter).SetDynamicColors(true)
	w.langRow = tview.NewFlex().AddItem(nil, 1, 0, false)
	for _, c := range w.choices {
		c := c
		b := tview.NewButton(c.label + "  " + c.sub)
		b.SetSelectedFunc(func() {
			w.selected = c.id
			t.applyLanguage(c.id)
			w.refresh(t.cat)
		})
		w.buttons = append(w.buttons, b)
		w.langRow.AddItem(b, 24, 1, true).AddItem(nil, 1, 0, false)
	}
	w.start = tview.NewButton("").SetSelectedFunc(func() {
		w.onStart(w.selected)
	})
	w.body = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(w.title, 1, 0, false).
		AddItem(w.sub, 1, 0, false).
		AddItem(nil, 1, 0, false).
		AddItem(w.langRow, 3, 0, false).
		AddItem(nil, 1, 0, false).
		AddItem(w.start, 3, 0, true).
		AddItem(nil, 0, 1, false)
	w.panel = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(w.body, 15, 0, true).
		AddItem(nil, 0, 1, false)
	w.panel.SetBorder(true)
	w.view = tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(w.panel, 76, 0, true).
		AddItem(nil, 0, 1, false)
	return w
}

func (w *welcomeOverlay) refresh(cat *i18n.Catalog) {
	w.title.SetText(w.pal.AccentBold() + tview.Escape(cat.T("welcome.title")) + "[-:-:-]")
	w.sub.SetText(w.pal.MutedTag() + tview.Escape(cat.T("welcome.subtitle")) + "[-:-:-]")
	w.start.SetLabel(" " + cat.T("welcome.start") + " ")
	w.applyStyles()
}

func (w *welcomeOverlay) applyStyles() {
	normal, active := pages.ButtonStyles(w.pal)
	for i, b := range w.buttons {
		if i < len(w.choices) && w.choices[i].id == w.selected {
			b.SetStyle(active).SetActivatedStyle(active)
		} else {
			b.SetStyle(normal).SetActivatedStyle(active)
		}
	}
	w.start.SetStyle(normal).SetActivatedStyle(active)
}

func (w *welcomeOverlay) theme(p pages.Palette) {
	w.pal = p
	w.view.SetBackgroundColor(p.BG)
	w.panel.SetBackgroundColor(p.Panel).SetBorderColor(p.Border)
	w.body.SetBackgroundColor(p.Panel)
	w.langRow.SetBackgroundColor(p.Panel)
	w.title.SetTextColor(p.Text).SetBackgroundColor(p.Panel)
	w.sub.SetTextColor(p.Muted).SetBackgroundColor(p.Panel)
	w.applyStyles()
}

// tutorialOverlay mirrors frontend/src/components/Tutorial.tsx (7 steps).
type tutorialOverlay struct {
	pal      pages.Palette
	view     *tview.Flex
	panel    *tview.Flex
	body     *tview.Flex
	bar      *tview.Flex
	title    *tview.TextView
	progress *tview.TextView
	text     *tview.TextView
	skip     *tview.Button
	next     *tview.Button
	wiki     *tview.Button
	buttons  []*tview.Button
	step     int
	routes   []int
	onDone   func()
}

func newTutorialOverlay(t *tuiApp) *tutorialOverlay {
	tr := &tutorialOverlay{
		routes: []int{0, 0, 2, 3, 9, 9, 9},
		onDone: func() {
			_ = t.app.SetTutorialDone()
			t.pages.RemovePage(tutorialPage)
			t.popFocus()
			t.ensureFocusVisible()
		},
	}
	tr.title = tview.NewTextView().SetDynamicColors(true)
	tr.progress = tview.NewTextView().SetDynamicColors(true)
	tr.text = tview.NewTextView().SetDynamicColors(true).SetWrap(true).SetScrollable(true)
	tr.skip = tview.NewButton("").SetSelectedFunc(tr.onDone)
	tr.next = tview.NewButton("").SetSelectedFunc(func() {
		if tr.step >= 6 {
			tr.onDone()
			return
		}
		tr.step++
		tr.refresh(t.cat)
		t.showTutorialRoute(tr)
	})
	tr.wiki = tview.NewButton("").SetSelectedFunc(func() {
		t.app.OpenURL("https://github.com/SnishaperTeam/SniShaper/wiki")
	})
	tr.bar = tview.NewFlex()
	tr.body = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(tr.title, 1, 0, false).
		AddItem(tr.progress, 1, 0, false).
		AddItem(nil, 1, 0, false).
		AddItem(tr.text, 6, 1, false).
		AddItem(nil, 1, 0, false).
		AddItem(tr.bar, 1, 0, false).
		AddItem(nil, 0, 1, false)
	tr.panel = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(tr.body, 16, 0, true).
		AddItem(nil, 0, 1, false)
	tr.panel.SetBorder(true)
	tr.view = tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tr.panel, 76, 0, true).
		AddItem(nil, 0, 1, false)
	return tr
}

func (tr *tutorialOverlay) refresh(cat *i18n.Catalog) {
	key := fmt.Sprintf("tutorial.s%d", tr.step+1)
	titleKey, textKey := key+".title", key+".text"
	title := cat.T(titleKey)
	if title == titleKey {
		title = ""
	}
	body := cat.T(textKey)
	if body == textKey {
		body = ""
	}
	tr.title.SetText(tr.pal.AccentBold() + tview.Escape(title) + "[-:-:-]")
	tr.progress.SetText(tr.pal.MutedTag() + fmt.Sprintf("%d / %d", tr.step+1, 7) + "[-:-:-]")
	tr.text.SetText(tview.Escape(body))
	tr.skip.SetLabel(" " + cat.T("tutorial.skip") + " ")
	tr.nextKeyLabel(cat)
	tr.wiki.SetLabel(" " + cat.T("tutorial.open_wiki") + " ")

	tr.bar.Clear()
	tr.buttons = nil
	tr.bar.AddItem(nil, 1, 0, false)
	add := func(b *tview.Button) {
		tr.bar.AddItem(b, pages.ButtonWidth(b.GetLabel()), 0, true)
		tr.bar.AddItem(nil, 1, 0, false)
		tr.buttons = append(tr.buttons, b)
	}
	if tr.step < 6 {
		add(tr.skip)
	}
	add(tr.next)
	if tr.step >= 6 {
		add(tr.wiki)
	}
	normal, active := pages.ButtonStyles(tr.pal)
	for _, b := range []*tview.Button{tr.skip, tr.next, tr.wiki} {
		b.SetStyle(normal).SetActivatedStyle(active)
	}
}

func (tr *tutorialOverlay) nextKeyLabel(cat *i18n.Catalog) {
	key := "tutorial.next"
	if tr.step >= 6 {
		key = "tutorial.done"
	}
	tr.next.SetLabel(" " + cat.T(key) + " ")
}

func (tr *tutorialOverlay) theme(p pages.Palette) {
	tr.pal = p
	tr.view.SetBackgroundColor(p.BG)
	tr.panel.SetBackgroundColor(p.Panel).SetBorderColor(p.Border)
	tr.body.SetBackgroundColor(p.Panel)
	tr.bar.SetBackgroundColor(p.Panel)
	tr.title.SetTextColor(p.Text).SetBackgroundColor(p.Panel)
	tr.progress.SetTextColor(p.Muted).SetBackgroundColor(p.Panel)
	tr.text.SetTextColor(p.Text).SetBackgroundColor(p.Panel)
	normal, active := pages.ButtonStyles(p)
	for _, b := range []*tview.Button{tr.skip, tr.next, tr.wiki} {
		b.SetStyle(normal).SetActivatedStyle(active)
	}
}

// languageOverlay mirrors the language selector in Settings -> general.
type languageOverlay struct {
	pal        pages.Palette
	view       *tview.Flex
	panel      *tview.Flex
	body       *tview.Flex
	row        *tview.Flex
	title      *tview.TextView
	buttons    []*tview.Button
	choices    []langChoice
	activeLang string
	onPick     func(lang string)
}

func newLanguageOverlay(t *tuiApp) *languageOverlay {
	lo := &languageOverlay{
		choices: langChoices(),
		onPick: func(lang string) {
			t.setLanguage(lang)
			t.pages.RemovePage(languagePage)
			t.popFocus()
		},
	}
	lo.title = tview.NewTextView().SetTextAlign(tview.AlignCenter).SetDynamicColors(true)
	lo.row = tview.NewFlex().AddItem(nil, 1, 0, false)
	for _, c := range lo.choices {
		c := c
		b := tview.NewButton(c.label + "  " + c.sub)
		b.SetSelectedFunc(func() { lo.onPick(c.id) })
		lo.buttons = append(lo.buttons, b)
		lo.row.AddItem(b, 24, 1, true).AddItem(nil, 1, 0, false)
	}
	lo.body = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(lo.title, 1, 0, false).
		AddItem(nil, 1, 0, false).
		AddItem(lo.row, 3, 0, true).
		AddItem(nil, 0, 1, false)
	lo.panel = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(lo.body, 9, 0, true).
		AddItem(nil, 0, 1, false)
	lo.panel.SetBorder(true)
	lo.view = tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(lo.panel, 76, 0, true).
		AddItem(nil, 0, 1, false)
	return lo
}

func (lo *languageOverlay) refresh(cat *i18n.Catalog) {
	lo.activeLang = cat.Lang()
	lo.title.SetText(lo.pal.AccentBold() + tview.Escape(cat.T("welcome.select_language")) + "[-:-:-]")
	lo.applyStyles(lo.activeLang)
}

func (lo *languageOverlay) applyStyles(activeLang string) {
	normal, active := pages.ButtonStyles(lo.pal)
	for i, b := range lo.buttons {
		if i < len(lo.choices) && lo.choices[i].id == activeLang {
			b.SetStyle(active).SetActivatedStyle(active)
		} else {
			b.SetStyle(normal).SetActivatedStyle(active)
		}
	}
}

func (lo *languageOverlay) theme(p pages.Palette) {
	lo.pal = p
	lo.view.SetBackgroundColor(p.BG)
	lo.panel.SetBackgroundColor(p.Panel).SetBorderColor(p.Border)
	lo.body.SetBackgroundColor(p.Panel)
	lo.row.SetBackgroundColor(p.Panel)
	lo.title.SetTextColor(p.Text).SetBackgroundColor(p.Panel)
	lo.applyStyles(lo.activeLang)
}
