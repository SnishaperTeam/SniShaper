package cliapp

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const defaultControlAddr = "127.0.0.1:39991"

type controlServer struct {
	t     *tuiApp
	ln    net.Listener
	srv   *http.Server
	mu    sync.Mutex
	addr  string
	token string
}

type controlTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

var controlTools = []controlTool{
	{"state", "Inspect current page, language, theme, focus and overlays", map[string]any{"type": "object", "properties": map[string]any{}}},
	{"pages", "List all sidebar pages and their focus chains", map[string]any{"type": "object", "properties": map[string]any{}}},
	{"switch_page", "Switch to a page by index or key", map[string]any{"type": "object", "properties": map[string]any{"index": map[string]any{"type": "integer"}, "key": map[string]any{"type": "string"}}}},
	{"set_language", "Set language to zh, en or ru", map[string]any{"type": "object", "properties": map[string]any{"lang": map[string]any{"type": "string"}}}},
	{"set_theme", "Set dark or light theme", map[string]any{"type": "object", "properties": map[string]any{"dark": map[string]any{"type": "boolean"}}}},
	{"focus", "Focus a primitive by index in the focus chain", map[string]any{"type": "object", "properties": map[string]any{"index": map[string]any{"type": "integer"}}}},
	{"controls", "Inspect all focusable widgets, list items, table rows and field values", map[string]any{"type": "object", "properties": map[string]any{}}},
	{"key", "Inject a key event into the TUI", map[string]any{"type": "object", "properties": map[string]any{"key": map[string]any{"type": "string"}, "rune": map[string]any{"type": "string"}}}},
	{"list_select", "Highlight a row in a focused or indexed List", map[string]any{"type": "object", "properties": map[string]any{"index": map[string]any{"type": "integer"}, "control": map[string]any{"type": "integer"}}}},
	{"table_select", "Select a row and column in a focused Table", map[string]any{"type": "object", "properties": map[string]any{"row": map[string]any{"type": "integer"}, "col": map[string]any{"type": "integer"}}}},
	{"activate", "Press Enter on the focused widget", map[string]any{"type": "object", "properties": map[string]any{}}},
	{"set_text", "Set text on the focused InputField or TextArea", map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}}},
	{"command", "Execute a TUI command line", map[string]any{"type": "object", "properties": map[string]any{"line": map[string]any{"type": "string"}}}},
	{"debug", "Trigger a debug backdoor action", map[string]any{"type": "object", "properties": map[string]any{"action": map[string]any{"type": "string"}}}},
	{"logs", "Read recent rendered log lines", map[string]any{"type": "object", "properties": map[string]any{"count": map[string]any{"type": "integer"}}}},
	{"stop_control", "Stop the local control channel", map[string]any{"type": "object", "properties": map[string]any{}}},
}

func (t *tuiApp) controlAddr() string {
	t.controlMu.Lock()
	cs := t.control
	t.controlMu.Unlock()
	if cs == nil {
		return ""
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.addr
}

func (t *tuiApp) controlToken() string {
	t.controlMu.Lock()
	cs := t.control
	t.controlMu.Unlock()
	if cs == nil {
		return ""
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.token
}

func (t *tuiApp) startControl(addr string) (string, error) {
	fallback := false
	if addr == "" || addr == "1" {
		addr = defaultControlAddr
		fallback = true
	}
	if !strings.HasPrefix(addr, "127.0.0.1:") && !strings.HasPrefix(addr, "localhost:") {
		return "", fmt.Errorf("control channel is loopback only")
	}
	token := os.Getenv("SNISHAPER_TUI_CONTROL_TOKEN")
	if token == "" {
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			return "", err
		}
		token = hex.EncodeToString(raw)
	}
	t.stopControl()
	ln, err := net.Listen("tcp", addr)
	if err != nil && fallback {
		addr = "127.0.0.1:0"
		ln, err = net.Listen("tcp", addr)
	}
	if err != nil {
		return "", err
	}
	bound := ln.Addr().String()
	cs := &controlServer{t: t, ln: ln, addr: bound, token: token}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", cs.handleHealth)
	mux.HandleFunc("/mcp", cs.handleMCP)
	cs.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	t.controlMu.Lock()
	t.control = cs
	t.controlMu.Unlock()
	go func() { _ = cs.srv.Serve(ln) }()
	return bound, nil
}

func (t *tuiApp) stopControl() {
	t.controlMu.Lock()
	cs := t.control
	t.control = nil
	t.controlMu.Unlock()
	if cs == nil {
		return
	}
	cs.mu.Lock()
	cs.addr = ""
	cs.mu.Unlock()
	_ = cs.srv.Close()
	_ = cs.ln.Close()
}

func (cs *controlServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	if !cs.checkToken(w, r) {
		return
	}
	cs.mu.Lock()
	addr := cs.addr
	cs.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "addr": addr})
}

func (cs *controlServer) checkToken(w http.ResponseWriter, r *http.Request) bool {
	got := r.Header.Get("X-Control-Token")
	if cs.token != "" && subtle.ConstantTimeCompare([]byte(got), []byte(cs.token)) == 1 {
		return true
	}
	http.Error(w, "unauthorized", http.StatusUnauthorized)
	return false
}

func (cs *controlServer) handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && !isLoopbackOrigin(origin) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	if !cs.checkToken(w, r) {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var req struct {
		JSONRPC string         `json:"jsonrpc"`
		ID      any            `json:"id"`
		Method  string         `json:"method"`
		Params  map[string]any `json:"params"`
		Name    string         `json:"name"`
		Args    map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if req.JSONRPC == "2.0" {
		switch req.Method {
		case "tools/list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"tools": controlTools},
			})
			return
		case "tools/call":
			result, err := cs.call(req.Name, req.Args)
			if err != nil {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0", "id": req.ID,
					"result": map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": err.Error()}}},
				})
				return
			}
			encoded, _ := json.Marshal(result)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"content": []map[string]any{{"type": "text", "text": string(encoded)}}},
			})
			return
		}
	}
	result, err := cs.call(req.Method, req.Params)
	if err != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
}

func isLoopbackOrigin(origin string) bool {
	for _, prefix := range []string{"http://127.0.0.1", "http://localhost", "https://127.0.0.1", "https://localhost"} {
		if origin == prefix || strings.HasPrefix(origin, prefix+":") {
			return true
		}
	}
	return false
}

type controlCallResult struct {
	result any
	err    error
}

func (cs *controlServer) call(name string, args map[string]any) (any, error) {
	if args == nil {
		args = map[string]any{}
	}
	ch := make(chan controlCallResult, 1)
	go func() {
		cs.t.tv.QueueUpdate(func() {
			res, err := cs.t.dispatchControl(name, args)
			ch <- controlCallResult{result: res, err: err}
		})
	}()
	select {
	case r := <-ch:
		return r.result, r.err
	case <-time.After(5 * time.Second):
		return nil, fmt.Errorf("TUI control call timed out")
	}
}

func (t *tuiApp) dispatchControl(name string, args map[string]any) (any, error) {
	switch name {
	case "state":
		return t.controlState(), nil
	case "pages":
		return t.controlPages(), nil
	case "switch_page":
		idx := -1
		if key, ok := args["key"].(string); ok && key != "" {
			for i, p := range t.pagesDef {
				if p.Key == key {
					idx = i
					break
				}
			}
		}
		if v, ok := args["index"].(float64); ok {
			idx = int(v)
		}
		if idx < 0 || idx >= len(t.pagesDef) {
			return nil, fmt.Errorf("page index out of range")
		}
		t.switchPage(idx)
		return t.controlState(), nil
	case "set_language":
		lang, _ := args["lang"].(string)
		if lang != "zh" && lang != "en" && lang != "ru" {
			return nil, fmt.Errorf("unsupported language %q", lang)
		}
		t.setLanguage(lang)
		return t.controlState(), nil
	case "set_theme":
		dark, _ := args["dark"].(bool)
		t.dark.Store(dark)
		if t.app != nil {
			mode := "dark"
			if !dark {
				mode = "light"
			}
			_ = t.app.SetAppearanceMode(mode)
		}
		t.applyTheme()
		return t.controlState(), nil
	case "focus":
		idx := 0
		if v, ok := args["index"].(float64); ok {
			idx = int(v)
		}
		list := t.focusables()
		if idx < 0 || idx >= len(list) {
			return nil, fmt.Errorf("focus index out of range")
		}
		t.tv.SetFocus(list[idx])
		return t.controlState(), nil
	case "controls":
		return t.controlWidgets(), nil
	case "key":
		key, _ := args["key"].(string)
		ch, _ := args["rune"].(string)
		var r rune
		if len(ch) > 0 {
			r = []rune(ch)[0]
		}
		ev := controlKeyEvent(key, r)
		if ev == nil {
			return nil, fmt.Errorf("unknown key %q", key)
		}
		t.injectKey(ev)
		return t.controlState(), nil
	case "activate":
		t.injectKey(tcell.NewEventKey(tcell.KeyEnter, 13, tcell.ModNone))
		return t.controlState(), nil
	case "list_select":
		idx := 0
		if v, ok := args["index"].(float64); ok {
			idx = int(v)
		}
		list := t.controlFindList(args)
		if list == nil {
			return nil, fmt.Errorf("no focused List")
		}
		if idx < 0 || idx >= list.GetItemCount() {
			return nil, fmt.Errorf("list index out of range")
		}
		list.SetCurrentItem(idx)
		main, secondary := list.GetItemText(idx)
		return map[string]any{"index": idx, "count": list.GetItemCount(), "main": main, "secondary": secondary}, nil
	case "table_select":
		row, col := 0, 0
		if v, ok := args["row"].(float64); ok {
			row = int(v)
		}
		if v, ok := args["col"].(float64); ok {
			col = int(v)
		}
		table, ok := t.tv.GetFocus().(*tview.Table)
		if !ok {
			return nil, fmt.Errorf("no focused Table")
		}
		if row < 0 || row >= table.GetRowCount() {
			return nil, fmt.Errorf("table row out of range")
		}
		cols := table.GetColumnCount()
		if col < 0 {
			col = 0
		}
		if col >= cols {
			col = cols - 1
		}
		if col < 0 {
			col = 0
		}
		table.Select(row, col)
		cells := make([]string, 0, cols)
		for c := 0; c < cols; c++ {
			text := ""
			if cell := table.GetCell(row, c); cell != nil {
				text = cell.Text
			}
			cells = append(cells, text)
		}
		return map[string]any{"row": row, "col": col, "cells": cells}, nil
	case "set_text":
		text, _ := args["text"].(string)
		switch in := t.tv.GetFocus().(type) {
		case *tview.InputField:
			in.SetText(text)
			return map[string]any{"text": in.GetText()}, nil
		case *tview.TextArea:
			in.SetText(text, true)
			return map[string]any{"text": in.GetText()}, nil
		default:
			return nil, fmt.Errorf("focused widget is not a text input")
		}
	case "command":
		line, _ := args["line"].(string)
		t.execCommand(line)
		return t.controlState(), nil
	case "debug":
		action, _ := args["action"].(string)
		switch action {
		case "open":
			t.showDebug()
		case "close":
			t.closeDebug()
		default:
			found := false
			for _, act := range t.debug.actions {
				if act.key == action {
					res := act.run(t)
					if res != "" {
						t.debug.last = res
					}
					t.debug.refresh(t.cat)
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("unknown debug action %q", action)
			}
		}
		return map[string]any{"debug_open": t.pages.HasPage(debugPage), "last": t.debug.last, "state": t.controlState()}, nil
	case "logs":
		count := 20
		if v, ok := args["count"].(float64); ok && v > 0 {
			count = int(v)
		}
		lines := strings.Split(t.logView.GetText(true), "\n")
		if count < len(lines) {
			lines = lines[len(lines)-count:]
		}
		return map[string]any{"lines": lines}, nil
	case "stop_control":
		t.stopControl()
		return map[string]any{"stopped": true}, nil
	default:
		return nil, fmt.Errorf("unknown tool %q", name)
	}
}

func (t *tuiApp) controlState() map[string]any {
	idx := int(t.pageIndex.Load())
	p := t.pageAt(idx)
	title := ""
	chain := []string{}
	if p != nil {
		title = t.pageTitle(p)
		for _, f := range p.Focus {
			chain = append(chain, fmt.Sprintf("%T", f))
		}
	}
	focus := ""
	if f := t.tv.GetFocus(); f != nil {
		focus = fmt.Sprintf("%T", f)
	}
	overlays := []string{}
	for _, name := range []string{welcomePage, tutorialPage, languagePage, debugPage, pickerPage, formPage, catalogPage} {
		if t.pages.HasPage(name) {
			overlays = append(overlays, name)
		}
	}
	theme := "dark"
	if !t.dark.Load() {
		theme = "light"
	}
	t.logMu.Lock()
	pending := len(t.pendingLogs)
	status := t.lastMsg
	t.logMu.Unlock()
	return map[string]any{
		"page_index":   idx,
		"page_key":     p.Key,
		"page_title":   title,
		"language":     t.cat.Lang(),
		"theme":        theme,
		"focus":        focus,
		"focus_chain":  chain,
		"overlays":     overlays,
		"pending_logs": pending,
		"last_message": status,
		"control_addr": t.controlAddr(),
	}
}

func (t *tuiApp) controlPages() []map[string]any {
	out := make([]map[string]any, 0, len(t.pagesDef))
	for i, p := range t.pagesDef {
		chain := make([]string, 0, len(p.Focus))
		for _, f := range p.Focus {
			chain = append(chain, fmt.Sprintf("%T", f))
		}
		out = append(out, map[string]any{
			"index": i, "key": p.Key, "title": t.pageTitle(p), "focus_chain": chain,
		})
	}
	return out
}

func (t *tuiApp) controlWidgets() []map[string]any {
	list := t.focusables()
	cur := t.tv.GetFocus()
	out := make([]map[string]any, 0, len(list))
	for i, f := range list {
		item := map[string]any{"index": i, "type": fmt.Sprintf("%T", f), "focused": f == cur}
		switch w := f.(type) {
		case *tview.List:
			items := make([]map[string]any, 0, w.GetItemCount())
			for j := 0; j < w.GetItemCount(); j++ {
				main, secondary := w.GetItemText(j)
				items = append(items, map[string]any{"index": j, "main": main, "secondary": secondary})
			}
			item["current"] = w.GetCurrentItem()
			item["count"] = w.GetItemCount()
			item["items"] = items
		case *tview.Table:
			row, col := w.GetSelection()
			cells := make([]string, 0, w.GetColumnCount())
			for c := 0; c < w.GetColumnCount(); c++ {
				text := ""
				if cell := w.GetCell(row, c); cell != nil {
					text = cell.Text
				}
				cells = append(cells, text)
			}
			item["selected_row"] = row
			item["selected_col"] = col
			item["rows"] = w.GetRowCount()
			item["columns"] = w.GetColumnCount()
			item["selected_cells"] = cells
		case *tview.Button:
			item["label"] = w.GetLabel()
		case *tview.InputField:
			item["label"] = w.GetLabel()
			item["text"] = w.GetText()
		case *tview.TextView:
			item["title"] = w.GetTitle()
			text := w.GetText(true)
			if len(text) > 600 {
				text = text[:600]
			}
			item["text"] = text
		case *tview.Form:
			item["items"] = w.GetFormItemCount()
			item["buttons"] = w.GetButtonCount()
		}
		out = append(out, item)
	}
	return out
}

func (t *tuiApp) controlFindList(args map[string]any) *tview.List {
	if v, ok := args["control"].(float64); ok {
		list := t.focusables()
		idx := int(v)
		if idx >= 0 && idx < len(list) {
			if l, ok := list[idx].(*tview.List); ok {
				return l
			}
		}
	}
	switch f := t.tv.GetFocus().(type) {
	case *tview.List:
		return f
	case *tview.Flex:
		for i := 0; i < f.GetItemCount(); i++ {
			if l, ok := f.GetItem(i).(*tview.List); ok {
				return l
			}
		}
	}
	return nil
}

func (t *tuiApp) injectKey(ev *tcell.EventKey) {
	if out := t.onKey(ev); out != nil {
		if f := t.tv.GetFocus(); f != nil {
			f.InputHandler()(out, func(p tview.Primitive) { t.tv.SetFocus(p) })
		}
	}
}

var controlKeyMap = map[string]tcell.Key{
	"Up": tcell.KeyUp, "Down": tcell.KeyDown, "Left": tcell.KeyLeft, "Right": tcell.KeyRight,
	"Enter": tcell.KeyEnter, "Tab": tcell.KeyTab, "Backtab": tcell.KeyBacktab,
	"Esc": tcell.KeyEscape, "Escape": tcell.KeyEscape, "F1": tcell.KeyF1, "F2": tcell.KeyF2,
	"CtrlD": tcell.KeyCtrlD, "CtrlC": tcell.KeyCtrlC, "Backspace": tcell.KeyBackspace2,
	"Delete": tcell.KeyDelete, "PgUp": tcell.KeyPgUp, "PgDn": tcell.KeyPgDn,
	"Home": tcell.KeyHome, "End": tcell.KeyEnd, "Space": tcell.KeyRune,
	"Rune": tcell.KeyRune,
}

func controlKeyEvent(name string, r rune) *tcell.EventKey {
	if k, ok := controlKeyMap[name]; ok {
		if k == tcell.KeyRune {
			if r == 0 {
				if name == "Space" {
					r = ' '
				} else {
					return nil
				}
			}
			return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)
		}
		return tcell.NewEventKey(k, 0, tcell.ModNone)
	}
	if len(name) == 1 {
		return tcell.NewEventKey(tcell.KeyRune, []rune(name)[0], tcell.ModNone)
	}
	return nil
}

func (t *tuiApp) debugControlAction() string {
	if t.controlAddr() == "" {
		addr, err := t.startControl("")
		if err != nil {
			return err.Error()
		}
		return addr + " token=" + t.controlToken()
	}
	t.stopControl()
	return t.Msg("debug_done_control_stopped")
}
