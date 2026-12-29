// Package pages holds one file per TUI page, mirroring the desktop WebView
// pages under frontend/src/pages. Each file owns the layout and the refresh
// logic of one page; the shell in internal/cliapp only handles the sidebar,
// top bar, footer, command input and focus routing.
package pages

import (
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"snishaper/app"
)

// Palette is the colour set the shell applies to every page.
type Palette struct {
	BG         tcell.Color
	Panel      tcell.Color
	Bar        tcell.Color
	Text       tcell.Color
	Muted      tcell.Color
	Border     tcell.Color
	Accent     tcell.Color
	AccentText tcell.Color
	Warn       tcell.Color
	OK         tcell.Color
	Bad        tcell.Color
}

// Host is the small surface a page may use to talk to the shell. Pages never
// touch the shell struct directly, so they stay independent and testable.
type Host interface {
	App() *app.App
	T(key string, params ...map[string]any) string
	Run(line string)
	Log(line string)
	Refresh()
	ClearLog()
	ToggleLogCapture()
	ShowLanguage()
	ReplayTutorial()
	ShowPicker(title string, options []Option)
	ShowForm(title string, fields []Field, onSubmit func(values map[string]string))
	OpenURL(url string)
	Copy(text string)
	SetFocus(p tview.Primitive)
}

// Field describes one input row in a modal form, mirroring a TextField in the
// WebView. Values are returned by Field.Key when the user submits the form.
type Field struct {
	Key         string
	Label       string
	Initial     string
	Placeholder string
	Secret      bool
	Multiline   bool
}

// Option is one selectable row in a modal picker, mirroring a Select menu
// item or radio option in the WebView. Group emits a non-selectable header
// and Disabled renders a non-selectable row.
type Option struct {
	Group    string
	Label    string
	Hint     string
	Selected bool
	Disabled bool
	OnSelect func()
}

// uiPrefsMu serializes read-modify-write access to tui_preferences.json from
// the Settings and Rules pages.
var uiPrefsMu sync.Mutex

// label resolves an i18n key when a host is available, so page constructors
// remain safe to call without a host in tests.
func label(h Host, key string, params ...map[string]any) string {
	if h == nil {
		return key
	}
	return h.T(key, params...)
}

// Action describes one button below a page body.
type Action struct {
	Label string
	Width int
	Run   func(Host)
}

// State is the result of one Refresh call. Body updates a text page; Labels
// updates the action buttons; Focus optionally replaces the page focus chain;
// Apply is used by pages with custom widgets and runs on the UI thread.
type State struct {
	Body   string
	Labels []string
	Focus  []tview.Primitive
	Apply  func()
}

// Page is one entry in the sidebar and one page in the content area.
type Page struct {
	Key      string
	Title    string
	TitleKey string
	View     tview.Primitive
	Focus    []tview.Primitive
	Refresh  func(Host) State
	Theme    func(Palette)
}

func hexTag(c tcell.Color, bold bool) string {
	hex := c.Hex()
	if hex < 0 {
		hex = 0x2563eb
	}
	if bold {
		return fmt.Sprintf("[#%06x::b]", hex)
	}
	return fmt.Sprintf("[#%06x]", hex)
}

// AccentTag returns the theme accent colour tag so text stays readable on
// both dark and light backgrounds.
func (p Palette) AccentTag() string { return hexTag(p.Accent, false) }

func (p Palette) AccentBold() string { return hexTag(p.Accent, true) }

func (p Palette) Bold() string { return hexTag(p.Text, true) }

func (p Palette) MutedTag() string { return hexTag(p.Muted, false) }

func (p Palette) WarnTag() string { return hexTag(p.Warn, false) }

func (p Palette) WarnBold() string { return hexTag(p.Warn, true) }

func (p Palette) OKTag() string { return hexTag(p.OK, false) }

func (p Palette) BadTag() string { return hexTag(p.Bad, false) }

// ButtonWidth returns a comfortable button cell width for a label.
func ButtonWidth(label string) int {
	w := tview.TaggedStringWidth(label) + 2
	if w < 8 {
		w = 8
	}
	return w
}

// ButtonStyles returns the normal and focused button styles for a palette.
func ButtonStyles(p Palette) (tcell.Style, tcell.Style) {
	return tcell.StyleDefault.Background(p.Border).Foreground(p.Text),
		tcell.StyleDefault.Background(p.Accent).Foreground(p.AccentText)
}

// ThemeButtons applies the palette to a list of action buttons.
func ThemeButtons(p Palette, buttons []*tview.Button) {
	normal, active := ButtonStyles(p)
	for _, b := range buttons {
		b.SetStyle(normal).SetActivatedStyle(active)
	}
}

// NewActionBar builds a horizontal row of buttons. It returns the bar and the
// buttons in declaration order so the page can theme them and add them to its
// focus chain.
func NewActionBar(host Host, actions []Action) (*tview.Flex, []*tview.Button) {
	bar := tview.NewFlex()
	bar.SetBackgroundColor(tcell.ColorDefault)
	bar.AddItem(nil, 1, 0, false)
	buttons := make([]*tview.Button, 0, len(actions))
	for _, act := range actions {
		act := act
		b := tview.NewButton(act.Label)
		b.SetSelectedFunc(func() {
			if act.Run != nil && host != nil {
				act.Run(host)
			}
		})
		w := act.Width
		if w <= 0 {
			w = ButtonWidth(act.Label)
		}
		bar.AddItem(b, w, 0, true)
		bar.AddItem(nil, 1, 0, false)
		buttons = append(buttons, b)
	}
	return bar, buttons
}

// NewTextPage builds the common "text body + action bar" page used by most
// screens. Logs can supply their own scrolling text view instead of a new one.
func NewTextPage(host Host, key, title string, body *tview.TextView, refresh func(Host, Palette) State, theme func(Palette), actions ...Action) *Page {
	if body == nil {
		body = tview.NewTextView().
			SetDynamicColors(true).
			SetScrollable(true).
			SetWrap(true)
		body.SetBorder(true).SetTitle(" " + title + " ").SetTitleAlign(tview.AlignLeft)
	}
	bar, buttons := NewActionBar(host, actions)
	view := tview.NewFlex().AddItem(body, 0, 1, false)
	focus := []tview.Primitive{body}
	if len(buttons) > 0 {
		view.AddItem(bar, 1, 0, false)
		focus = append(focus, buttonsToPrimitives(buttons)...)
	}
	var pal Palette
	page := &Page{
		Key:   key,
		Title: title,
		View:  view,
		Focus: focus,
		Refresh: func() func(Host) State {
			lastBody := ""
			return func(h Host) State {
				st := refresh(h, pal)
				custom := st.Apply
				bodyText := st.Body
				labels := st.Labels
				st.Apply = func() {
					if bodyText != "" && bodyText != lastBody {
						lastBody = bodyText
						row, col := body.GetScrollOffset()
						body.SetText(bodyText)
						body.ScrollTo(row, col)
					}
					for i, text := range labels {
						if i < len(buttons) && buttons[i].GetLabel() != text {
							buttons[i].SetLabel(text)
						}
					}
					if custom != nil {
						custom()
					}
				}
				return st
			}
		}(),
		Theme: func(p Palette) {
			pal = p
			body.SetTextColor(p.Text)
			body.SetBorderColor(p.Border).SetTitleColor(p.Text)
			body.SetBackgroundColor(p.Panel)
			bar.SetBackgroundColor(p.Panel)
			ThemeButtons(p, buttons)
			if theme != nil {
				theme(p)
			}
		},
	}
	return page
}

func buttonsToPrimitives(buttons []*tview.Button) []tview.Primitive {
	out := make([]tview.Primitive, 0, len(buttons))
	for _, b := range buttons {
		out = append(out, b)
	}
	return out
}

// TextPageTheme is used by pages that need to style extra widgets created by
// their refresh function. It returns a no-op when nothing extra exists.
func TextPageTheme(fn func(Palette)) func(Palette) {
	if fn == nil {
		return nil
	}
	return fn
}

// OKText renders a coloured on/off label using palette colours.
func OKText(p Palette, on bool, onText, offText string) string {
	if on {
		return p.OKTag() + onText + "[-:-:-]"
	}
	return p.BadTag() + offText + "[-:-:-]"
}

// KV formats one key/value row inside a card.
func KV(key, value string) string {
	return fmt.Sprintf("  %-10s %s\n", key, value)
}

// FormatBytes formats a byte counter for the connections page.
func FormatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
	}
}

// JoinNonEmpty joins non-empty lines with a newline.
func JoinNonEmpty(lines ...string) string {
	var out []string
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// Esc escapes dynamic text before it enters any tview colour-tag renderer.
func Esc(s string) string { return tview.Escape(s) }

// SetButtonLabel updates a button label only when it actually changed.
func SetButtonLabel(b *tview.Button, text string) {
	if b != nil && b.GetLabel() != text {
		b.SetLabel(text)
	}
}

// SetButtonTheme switches a button between enabled and disabled palette styles.
func SetButtonTheme(b *tview.Button, p Palette, enabled bool) {
	if b == nil {
		return
	}
	normal, active := ButtonStyles(p)
	if !enabled {
		normal = tcell.StyleDefault.Background(p.Bar).Foreground(p.Muted)
		active = normal
	}
	b.SetStyle(normal).SetActivatedStyle(active)
}

// SameFocus reports whether two focus chains contain the identical primitives.
func SameFocus(a, b []tview.Primitive) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ListRow is one row of a rebuilt tview.List.
type ListRow struct {
	Main      string
	Secondary string
	Shortcut  rune
	Selected  func()
}

// SyncList replaces list items only when their text and callbacks differ,
// preserving the highlighted row and avoiding refresh flicker.
func SyncList(list *tview.List, rows []ListRow) {
	if list == nil {
		return
	}
	if list.GetItemCount() == len(rows) {
		same := true
		for i, r := range rows {
			main, secondary := list.GetItemText(i)
			if main != r.Main || secondary != r.Secondary || !sameCallback(list.GetItemSelectedFunc(i), r.Selected) {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	idx := list.GetCurrentItem()
	list.Clear()
	for _, r := range rows {
		list.AddItem(r.Main, r.Secondary, r.Shortcut, r.Selected)
	}
	if idx >= len(rows) {
		idx = len(rows) - 1
	}
	if idx < 0 {
		idx = 0
	}
	list.SetCurrentItem(idx)
}

func sameCallback(a, b func()) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}
