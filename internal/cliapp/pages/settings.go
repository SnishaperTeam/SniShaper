package pages

import (
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SnishaperTeam/snishaper-core/certmanager"
	"github.com/SnishaperTeam/snishaper-core/proxy"
	"github.com/rivo/tview"

	"snishaper/app"
	"snishaper/internal/cliapp/i18n"
)

var settingsTabKeys = []string{
	"settings.tabs.main",
	"settings.tabs.ip_pools",
}

type settingsOptionDef struct {
	value    string
	labelKey string
	label    string
	hintKey  string
}

var settingsThemes = []settingsOptionDef{
	{value: "default", labelKey: "settings.theme.default"},
	{value: "sniShaper", labelKey: "settings.theme.sniShaper"},
	{value: "forest", labelKey: "settings.theme.forest"},
	{value: "sunset", labelKey: "settings.theme.sunset"},
	{value: "ocean", labelKey: "settings.theme.ocean"},
	{value: "graphite", labelKey: "settings.theme.graphite"},
}

var settingsDefaultPages = []settingsOptionDef{
	{value: "/dashboard", labelKey: "sidebar.dashboard"},
	{value: "/rules", labelKey: "sidebar.rules"},
	{value: "/subscriptions", labelKey: "sidebar.subscriptions"},
	{value: "/dns", labelKey: "sidebar.dns"},
	{value: "/proxies", labelKey: "sidebar.proxies"},
	{value: "/routing", labelKey: "sidebar.routing"},
	{value: "/evolution", labelKey: "evolution.title"},
	{value: "/logs", labelKey: "sidebar.logs"},
	{value: "/connections", labelKey: "sidebar.connections"},
	{value: "/settings", labelKey: "sidebar.settings"},
	{value: "/about", labelKey: "sidebar.about"},
}

var settingsRulesGroups = []settingsOptionDef{
	{value: "all", labelKey: "rules.source_all"},
	{value: "default", labelKey: "rules.source_default"},
	{value: "override", labelKey: "rules.source_override"},
	{value: "user", labelKey: "rules.source_user"},
}

var settingsChannels = []settingsOptionDef{
	{value: "stable", labelKey: "about.channel_stable", hintKey: "settings.update_channel.stable"},
	{value: "beta", labelKey: "about.channel_beta", hintKey: "settings.update_channel.beta"},
	{value: "alpha", labelKey: "about.channel_alpha", hintKey: "settings.update_channel.alpha"},
	{value: "rc", labelKey: "about.channel_rc", hintKey: "settings.update_channel.rc"},
}

var settingsAutoStartMethods = []settingsOptionDef{
	{value: "task", labelKey: "settings.auto_start_method.task", hintKey: "settings.auto_start_method.task_desc"},
	{value: "service", labelKey: "settings.auto_start_method.service", hintKey: "settings.auto_start_method.service_desc"},
	{value: "registry", labelKey: "settings.auto_start_method.registry", hintKey: "settings.auto_start_method.registry_desc"},
}

var settingsDownloadSources = []settingsOptionDef{
	{value: "smart", labelKey: "settings.download_source.smart"},
	{value: "direct", labelKey: "settings.download_source.direct"},
	{value: "down.mxw.qzz.io", label: "down.mxw.qzz.io"},
	{value: "gh-proxy.org", label: "gh-proxy.org"},
	{value: "v4.gh-proxy.org", label: "v4.gh-proxy.org"},
	{value: "v6.gh-proxy.org", label: "v6.gh-proxy.org"},
	{value: "cdn.gh-proxy.org", label: "cdn.gh-proxy.org"},
	{value: "axisnow.gh-proxy.org", label: "axisnow.gh-proxy.org"},
	{value: "custom", labelKey: "settings.download_source.custom"},
}

var settingsAppearanceModes = []settingsOptionDef{
	{value: "light", labelKey: "settings.appearance.light"},
	{value: "dark", labelKey: "settings.appearance.dark"},
	{value: "system", labelKey: "settings.appearance.system"},
}

var settingsTUNStacks = []settingsOptionDef{
	{value: "gvisor", labelKey: "settings.tun.stack.gvisor"},
	{value: "mixed", labelKey: "settings.tun.stack.mixed"},
	{value: "system", labelKey: "settings.tun.stack.system"},
}

type settingsSourceResult struct {
	name      string
	latencyMS int64
	ok        bool
}

type settingsSnapshot struct {
	tab             int
	pal             Palette
	measuring       bool
	sources         []settingsSourceResult
	pools           []proxy.IPPoolConfig
	selectedPool    string
	selectedIPs     map[string]bool
	highlightedIP   int
	highlightedCert int
	highlightedLog  int
	busy            map[string]bool
	defaultPage     string
	rulesGroup      string
	ipEntries       []string
	certTokens      []string
	logNames        []string
}

type settingsPageState struct {
	mu              sync.Mutex
	tab             int
	pal             Palette
	measuring       bool
	sources         []settingsSourceResult
	pools           []proxy.IPPoolConfig
	selectedPool    string
	selectedIPs     map[string]bool
	highlightedIP   int
	highlightedCert int
	highlightedLog  int
	busy            map[string]bool
	defaultPage     string
	rulesGroup      string
	ipEntries       []string
	certTokens      []string
	certSubjects    []string
	logNames        []string
	fieldActions    []func(Host)
	syncingList     bool
	cfInit          bool
}

func (s *settingsPageState) snapshot() settingsSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	sources := make([]settingsSourceResult, len(s.sources))
	copy(sources, s.sources)
	selected := make(map[string]bool, len(s.selectedIPs))
	for k, v := range s.selectedIPs {
		selected[k] = v
	}
	busy := make(map[string]bool, len(s.busy))
	for k, v := range s.busy {
		busy[k] = v
	}
	pools := make([]proxy.IPPoolConfig, len(s.pools))
	copy(pools, s.pools)
	ipEntries := make([]string, len(s.ipEntries))
	copy(ipEntries, s.ipEntries)
	certTokens := make([]string, len(s.certTokens))
	copy(certTokens, s.certTokens)
	logNames := make([]string, len(s.logNames))
	copy(logNames, s.logNames)
	return settingsSnapshot{
		tab:             s.tab,
		pal:             s.pal,
		measuring:       s.measuring,
		sources:         sources,
		pools:           pools,
		selectedPool:    s.selectedPool,
		selectedIPs:     selected,
		highlightedIP:   s.highlightedIP,
		highlightedCert: s.highlightedCert,
		highlightedLog:  s.highlightedLog,
		busy:            busy,
		defaultPage:     s.defaultPage,
		rulesGroup:      s.rulesGroup,
		ipEntries:       ipEntries,
		certTokens:      certTokens,
		logNames:        logNames,
	}
}

func (s *settingsPageState) setTab(i int) {
	s.mu.Lock()
	s.tab = i
	s.mu.Unlock()
}

func (s *settingsPageState) setPalette(p Palette) {
	s.mu.Lock()
	s.pal = p
	s.mu.Unlock()
}

func (s *settingsPageState) setBusy(key string, busy bool) {
	s.mu.Lock()
	if s.busy == nil {
		s.busy = make(map[string]bool)
	}
	if busy {
		s.busy[key] = true
	} else {
		delete(s.busy, key)
	}
	s.mu.Unlock()
}

func (s *settingsPageState) tryBeginBusy(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy == nil {
		s.busy = make(map[string]bool)
	}
	if s.busy[key] {
		return false
	}
	s.busy[key] = true
	return true
}

func (s *settingsPageState) setHighlightedIP(i int) {
	s.mu.Lock()
	if i < 0 {
		i = 0
	}
	s.highlightedIP = i
	s.mu.Unlock()
}

func (s *settingsPageState) setSelectedPool(name string) {
	s.mu.Lock()
	s.selectedPool = name
	s.mu.Unlock()
}

func (s *settingsPageState) setPools(pools []proxy.IPPoolConfig) {
	s.mu.Lock()
	s.pools = pools
	s.mu.Unlock()
}

func (s *settingsPageState) setHighlightedCert(i int) {
	s.mu.Lock()
	if i < 0 {
		i = 0
	}
	s.highlightedCert = i
	s.mu.Unlock()
}

func (s *settingsPageState) setHighlightedLog(i int) {
	s.mu.Lock()
	if i < 0 {
		i = 0
	}
	s.highlightedLog = i
	s.mu.Unlock()
}

func (s *settingsPageState) currentPoolName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.selectedPool
}

func (s *settingsPageState) listSyncing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.syncingList
}

func (s *settingsPageState) beginListSync() {
	s.mu.Lock()
	s.syncingList = true
	s.mu.Unlock()
}

func (s *settingsPageState) endListSync() {
	s.mu.Lock()
	s.syncingList = false
	s.mu.Unlock()
}

func (s *settingsPageState) setIPEntries(entries []string) {
	s.mu.Lock()
	s.ipEntries = entries
	s.mu.Unlock()
}

func (s *settingsPageState) setCertEntries(tokens, subjects []string) {
	s.mu.Lock()
	s.certTokens = tokens
	s.certSubjects = subjects
	s.mu.Unlock()
}

func (s *settingsPageState) certAt(index int) (string, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if index < 0 || index >= len(s.certTokens) {
		return "", "", false
	}
	subject := ""
	if index < len(s.certSubjects) {
		subject = s.certSubjects[index]
	}
	return s.certTokens[index], subject, true
}

func (s *settingsPageState) tryMarkCFInit() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfInit {
		return false
	}
	s.cfInit = true
	return true
}

func (s *settingsPageState) setLogNames(names []string) {
	s.mu.Lock()
	s.logNames = names
	s.mu.Unlock()
}

func (s *settingsPageState) setFieldActions(actions []func(Host)) {
	s.mu.Lock()
	s.fieldActions = actions
	s.mu.Unlock()
}

// fieldAction returns the action at index, or the nearest editable row when
// index points to a non-selectable group header.
func (s *settingsPageState) fieldAction(index int) (func(Host), int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if index < 0 || index >= len(s.fieldActions) {
		return nil, -1
	}
	for i := index; i < len(s.fieldActions); i++ {
		if s.fieldActions[i] != nil {
			return s.fieldActions[i], i
		}
	}
	for i := index - 1; i >= 0; i-- {
		if s.fieldActions[i] != nil {
			return s.fieldActions[i], i
		}
	}
	return nil, -1
}

func settingsIPAddress(entry string) string {
	entry = strings.TrimSpace(entry)
	if i := strings.Index(entry, "#"); i >= 0 {
		return strings.TrimSpace(entry[:i])
	}
	return entry
}

func settingsIPKey(pool, address string) string {
	return pool + "\x00" + settingsIPAddress(address)
}

func (s *settingsPageState) toggleSelectedIP(pool, entry string) {
	s.mu.Lock()
	if s.selectedIPs == nil {
		s.selectedIPs = make(map[string]bool)
	}
	key := settingsIPKey(pool, entry)
	if s.selectedIPs[key] {
		delete(s.selectedIPs, key)
	} else {
		s.selectedIPs[key] = true
	}
	s.mu.Unlock()
}

func (s *settingsPageState) clearSelectedPoolIPs(pool string) {
	s.mu.Lock()
	for key := range s.selectedIPs {
		if strings.HasPrefix(key, pool+"\x00") {
			delete(s.selectedIPs, key)
		}
	}
	s.mu.Unlock()
}

func (s *settingsPageState) selectedEntries(pool string, entries []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if s.selectedIPs[settingsIPKey(pool, entry)] {
			out = append(out, entry)
		}
	}
	return out
}

func (s *settingsPageState) selectedCount(pool string, entries []string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, entry := range entries {
		if s.selectedIPs[settingsIPKey(pool, entry)] {
			count++
		}
	}
	return count
}

func (s *settingsPageState) prefs(defaultPage, rulesGroup string) (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	if defaultPage != "" {
		s.defaultPage = defaultPage
		changed = true
	}
	if rulesGroup != "" {
		s.rulesGroup = rulesGroup
		changed = true
	}
	dp, rg := s.defaultPage, s.rulesGroup
	if changed {
		go saveSettingsUIPrefs(dp, rg)
	}
	return dp, rg
}

func settingsUIPrefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "SniShaper", "tui_preferences.json")
}

func loadSettingsUIPrefs() (string, string) {
	defPage, group := "/dashboard", "all"
	raw, err := os.ReadFile(settingsUIPrefsPath())
	if err == nil {
		var doc map[string]string
		if json.Unmarshal(raw, &doc) == nil {
			if v := doc["default_page"]; v != "" {
				defPage = v
			}
			if v := doc["rules_group"]; v != "" {
				group = v
			}
		}
	}
	return defPage, group
}

func saveSettingsUIPrefs(defaultPage, rulesGroup string) {
	uiPrefsMu.Lock()
	defer uiPrefsMu.Unlock()
	doc := map[string]any{}
	if raw, err := os.ReadFile(settingsUIPrefsPath()); err == nil {
		_ = json.Unmarshal(raw, &doc)
	}
	doc["default_page"] = defaultPage
	doc["rules_group"] = rulesGroup
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return
	}
	path := settingsUIPrefsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err == nil {
		_ = os.WriteFile(path, data, 0644)
	}
}

// settingsCleanText strips emoji and decorative symbols present in some locale
// strings so the TUI stays plain text on every terminal.
func settingsCleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == 0x00A9 || r == 0x00B7 || r == 0x2026 || r == 0x203C || r == 0x2049 ||
			r == 0x2122 || r == 0x2139 || r == 0x24C2 || r == 0x3030 || r == 0x303D ||
			r == 0x3297 || r == 0x3299 || (r >= 0xFE0E && r <= 0xFE0F):
			return -1
		case r >= 0x2190 && r <= 0x21FF, r >= 0x2500 && r <= 0x257F,
			r >= 0x2600 && r <= 0x27BF, r >= 0x1F000 && r <= 0x1FAFF,
			r >= 0x2934 && r <= 0x2935:
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

func settingsOptionLabel(h Host, def settingsOptionDef) string {
	if def.labelKey != "" {
		if v := h.T(def.labelKey); v != def.labelKey {
			return settingsCleanText(v)
		}
	}
	if def.label != "" {
		return def.label
	}
	return def.value
}

func settingsOptionHint(h Host, def settingsOptionDef) string {
	if def.hintKey == "" {
		return ""
	}
	if v := h.T(def.hintKey); v != def.hintKey {
		return settingsCleanText(v)
	}
	return ""
}

func settingsFindOption(defs []settingsOptionDef, value string) (settingsOptionDef, bool) {
	for _, d := range defs {
		if d.value == value {
			return d, true
		}
	}
	return settingsOptionDef{}, false
}

// settingsRunBusy guards an async App write/network call against re-entry and
// always refreshes the page from the background goroutine when done.
func settingsRunBusy(h Host, st *settingsPageState, key string, fn func(Host)) {
	if !st.tryBeginBusy(key) {
		return
	}
	h.Refresh()
	go func() {
		defer func() {
			st.setBusy(key, false)
			h.Refresh()
		}()
		fn(h)
	}()
}

func settingsNotifyResult(h Host, err error) {
	if err != nil {
		h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
		return
	}
	h.Log(settingsCleanText(h.T("settings.notifications.updated")))
}

func settingsParseLatencyMs(raw string) float64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	i := 0
	for i < len(s) && ((s[i] >= '0' && s[i] <= '9') || s[i] == '.') {
		i++
	}
	if i == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil || v < 0 {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(s[i:])) {
	case "", "ms":
		return v
	case "s":
		return v * 1000
	case "us", "µs", "μs":
		return v / 1000
	case "ns":
		return v / 1000000
	}
	return 0
}

func settingsLatencyBadge(pal Palette, latency float64, failures int, raw string) string {
	ok := latency > 0 && failures == 0
	text := "---"
	if raw != "" && latency > 0 {
		text = fmt.Sprintf("%.0fms", math.Round(latency))
	}
	tag := pal.BadTag()
	if ok {
		tag = pal.OKTag()
		if latency >= 200 {
			tag = pal.WarnTag()
		}
	}
	return tag + Esc(text) + "[-:-:-]"
}

func settingsIPRemark(entry string) string {
	i := strings.Index(entry, "#")
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(strings.Join(strings.Split(entry[i+1:], "#"), "#"))
}

func settingsSelectedPool(pools []proxy.IPPoolConfig, name string) (proxy.IPPoolConfig, bool) {
	if len(pools) == 0 {
		return proxy.IPPoolConfig{}, false
	}
	if name != "" {
		for _, p := range pools {
			if p.Name == name {
				return p, true
			}
		}
	}
	return pools[0], true
}

func settingsValueTag(tag, text string) string {
	if text == "" {
		text = "-"
	}
	return tag + Esc(text) + "[-:-:-]"
}

func settingsAccentValue(pal Palette, text string) string {
	return settingsValueTag(pal.AccentTag(), text)
}

func settingsMutedValue(pal Palette, text string) string {
	return settingsValueTag(pal.MutedTag(), text)
}

func settingsToggleValue(pal Palette, on bool, onText, offText string) string {
	if on {
		return settingsValueTag(pal.OKTag(), onText)
	}
	return settingsValueTag(pal.MutedTag(), offText)
}

// settings mirrors frontend/src/pages/Settings.tsx with two tabs: an inline
// editable list of main settings, plus the IP pools tab.
func Settings(host Host) *Page {
	initDefPage, initGroup := loadSettingsUIPrefs()
	st := &settingsPageState{defaultPage: initDefPage, rulesGroup: initGroup}
	fieldDefs := settingsFieldDefs()

	tabActions := make([]Action, 0, len(settingsTabKeys))
	for i, key := range settingsTabKeys {
		i := i
		tabActions = append(tabActions, Action{
			Label: label(host, key),
			Width: 16,
			Run: func(h Host) {
				st.setTab(i)
				h.Refresh()
			},
		})
	}
	tabBar, tabButtons := NewActionBar(host, tabActions)

	fieldsList := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	fieldsList.SetBorder(true).SetTitleAlign(tview.AlignLeft)
	fieldsList.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		act, target := st.fieldAction(index)
		if act == nil {
			return
		}
		if target != index {
			fieldsList.SetCurrentItem(target)
			return
		}
		if host != nil {
			act(host)
		}
	})

	poolList := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	poolList.SetBorder(true).SetTitleAlign(tview.AlignLeft)
	poolList.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if st.listSyncing() {
			return
		}
		snap := st.snapshot()
		if index < 0 || index >= len(snap.pools) {
			return
		}
		st.setSelectedPool(snap.pools[index].Name)
		st.setHighlightedIP(0)
		if host != nil {
			host.Refresh()
		}
	})
	poolList.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		snap := st.snapshot()
		if index < 0 || index >= len(snap.pools) || host == nil || host.App() == nil {
			return
		}
		openSettingsPoolURLForm(host, st, snap.pools[index])
	})

	ipList := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	ipList.SetBorder(true).SetTitleAlign(tview.AlignLeft)
	ipList.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if st.listSyncing() {
			return
		}
		st.setHighlightedIP(index)
		if host != nil {
			host.Refresh()
		}
	})
	ipList.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if host == nil || host.App() == nil {
			return
		}
		snap := st.snapshot()
		pool, ok := settingsSelectedPool(snap.pools, snap.selectedPool)
		if !ok || index < 0 || index >= len(snap.ipEntries) {
			return
		}
		st.toggleSelectedIP(pool.Name, snap.ipEntries[index])
		host.Refresh()
	})

	certList := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	certList.SetBorder(true).SetTitleAlign(tview.AlignLeft)
	certList.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if !st.listSyncing() {
			st.setHighlightedCert(index)
		}
	})
	certList.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if host == nil || host.App() == nil {
			return
		}
		token, subject, ok := st.certAt(index)
		if !ok {
			return
		}
		confirmCertUninstall(host, st, token, subject)
	})

	logList := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	logList.SetBorder(true).SetTitleAlign(tview.AlignLeft)
	logList.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if !st.listSyncing() {
			st.setHighlightedLog(index)
		}
	})
	logList.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if host == nil || host.App() == nil {
			return
		}
		snap := st.snapshot()
		if index < 0 || index >= len(snap.logNames) {
			return
		}
		name := snap.logNames[index]
		settingsRunBusy(host, st, "log_open", func(h Host) {
			h.App().OpenLogFile(name)
		})
	})

	body := tview.NewTextView().SetDynamicColors(true).SetScrollable(true).SetWrap(true)
	body.SetBorder(true).SetTitleAlign(tview.AlignLeft)

	poolActions := settingsPoolActions(host, st)
	split := settingsBarSplit(1, len(poolActions))
	if split > len(poolActions) {
		split = len(poolActions)
	}
	poolViews := make([]*tview.Flex, 0, 2)
	poolButtons := make([]*tview.Button, 0, len(poolActions))
	for start := 0; start < len(poolActions) && split > 0; start += split {
		end := start + split
		if end > len(poolActions) {
			end = len(poolActions)
		}
		bar, btns := NewActionBar(host, poolActions[start:end])
		poolViews = append(poolViews, bar)
		poolButtons = append(poolButtons, btns...)
	}

	// Main tab: inline editable rows plus the certificate and log browsers.
	mainSide := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(certList, 0, 2, false).
		AddItem(logList, 0, 1, false)
	mainView := tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(fieldsList, 0, 3, true).
		AddItem(mainSide, 0, 2, false)

	// IP pools tab: Cloudflare stats, pool list and per-pool IP health list.
	poolLeft := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(body, 0, 1, false).
		AddItem(poolList, 0, 1, true)
	poolMain := tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(poolLeft, 0, 3, true).
		AddItem(ipList, 0, 2, false)
	poolView := tview.NewFlex().SetDirection(tview.FlexRow)
	for _, bar := range poolViews {
		poolView.AddItem(bar, 1, 0, false)
	}
	poolView.AddItem(poolMain, 0, 1, true)

	contentPages := tview.NewPages().
		AddPage(settingsTabPageName(0), mainView, true, true).
		AddPage(settingsTabPageName(1), poolView, true, false)

	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(tabBar, 1, 0, false).
		AddItem(contentPages, 0, 1, true)

	allLists := []*tview.List{fieldsList, poolList, ipList, certList, logList}
	allButtons := append([]*tview.Button{}, tabButtons...)
	allButtons = append(allButtons, poolButtons...)

	// Dedup state is touched only by Apply on the UI thread.
	var lastTab, lastPoolBody, lastPoolSig, lastIPSig, lastCertSig, lastLogSig string
	lastTab = "-1"

	page := &Page{
		Key:      "settings",
		Title:    label(host, "settings.title"),
		TitleKey: "settings.title",
		View:     root,
		Focus:    settingsFocusForTab(0, body, tabButtons, poolButtons, fieldsList, certList, logList, poolList, ipList),
	}

	page.Refresh = func(h Host) State {
		if h == nil || h.App() == nil {
			return State{Apply: func() {}}
		}
		snap := st.snapshot()
		curTab := snap.tab
		if curTab < 0 || curTab >= len(settingsTabKeys) {
			curTab = 0
		}
		a := h.App()
		if curTab == 1 && st.tryMarkCFInit() {
			go func() {
				if err := h.App().TriggerCFHealthCheck(); err != nil {
					h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
					h.Refresh()
				}
			}()
		}
		defPage, rulesGroup := st.prefs("", "")
		on, off := settingsCleanText(h.T("common.on")), settingsCleanText(h.T("common.off"))

		fieldRows := make([]ListRow, 0, len(fieldDefs))
		fieldActions := make([]func(Host), 0, len(fieldDefs))
		for _, def := range fieldDefs {
			def := def
			if def.visible != nil && !def.visible(a) {
				continue
			}
			fieldLabel := ""
			if def.label != nil {
				fieldLabel = settingsCleanText(def.label(h, a))
			} else {
				fieldLabel = settingsCleanText(h.T(def.key))
			}
			if def.tech != "" {
				fieldLabel += " " + def.tech
			}
			if def.section {
				fieldRows = append(fieldRows, ListRow{
					Main: snap.pal.AccentBold() + Esc(fieldLabel) + "[-:-:-]",
				})
				fieldActions = append(fieldActions, nil)
				continue
			}
			secondary := ""
			if def.value != nil {
				secondary = def.value(h, snap.pal, a, snap, defPage, rulesGroup, on, off)
			}
			if desc := settingsFieldDesc(h, snap.pal, def); desc != "" {
				if secondary != "" {
					secondary += "  "
				}
				secondary += desc
			}
			fieldRows = append(fieldRows, ListRow{Main: Esc(fieldLabel), Secondary: secondary})
			if def.action != nil {
				fieldActions = append(fieldActions, func(host Host) { def.action(host, st) })
			} else {
				fieldActions = append(fieldActions, nil)
			}
			if def.key == "settings.download_source.measure" && len(snap.sources) > 0 {
				for _, src := range snap.sources {
					fieldRows = append(fieldRows, ListRow{Main: "  " + settingsSourceResultText(h, snap.pal, src)})
					fieldActions = append(fieldActions, nil)
				}
			}
		}
		fieldsTitle := " " + settingsCleanText(h.T("settings.tabs.main")) + " "
		certs := a.GetInstalledCerts()
		certRows, certTokens, certSubjects := settingsCertListRows(h, certs)
		certTitle := " " + settingsCleanText(h.T("settings.ca_management.title")) + " | " +
			settingsCleanText(h.T("settings.certs_count", map[string]any{"count": len(certTokens)})) + " "
		if !a.GetCAInstallStatus().Installed {
			certTitle = " " + settingsCleanText(h.T("settings.ca_management.title")) + " | " +
				settingsCleanText(h.T("common.off")) + " "
		}
		logTitle := " " + settingsCleanText(h.T("settings.logs.title")) + " "
		var certSig strings.Builder
		for _, r := range certRows {
			certSig.WriteString(r.Main)
			certSig.WriteString("\t")
			certSig.WriteString(r.Secondary)
			certSig.WriteString("\n")
		}
		logRows, logNames := settingsLogListRows(h, a.GetLogFiles())
		var logSig strings.Builder
		for _, r := range logRows {
			logSig.WriteString(r.Main)
			logSig.WriteString("\t")
			logSig.WriteString(r.Secondary)
			logSig.WriteString("\n")
		}

		pools := a.GetIPPools()
		sel, hasSel := settingsSelectedPool(pools, snap.selectedPool)
		poolIndex := 0
		for i, p := range pools {
			if hasSel && p.Name == sel.Name {
				poolIndex = i
				break
			}
		}
		poolRows, _, poolSig := settingsPoolListRows(h, pools)
		poolTitle := " " + settingsCleanText(h.T("settings.ip_pools.title")) + " "
		var ipRows []ListRow
		var ipEntries []string
		if hasSel {
			ipRows, ipEntries = settingsPoolIPListItems(h, snap.pal, a, sel, snap.selectedIPs)
		} else {
			ipRows = []ListRow{{Main: settingsMutedValue(snap.pal, settingsCleanText(h.T("settings.ip_pools.stats_empty")))}}
		}
		ipTitle := " " + settingsCleanText(h.T("settings.ip_pools.title")) + " "
		if hasSel {
			ipTitle = " " + settingsCleanText(h.T("settings.ip_pools.stats_title")) + " | " + Esc(sel.Name) + " "
		}
		var ipSig strings.Builder
		ipSig.WriteString(ipTitle)
		for _, r := range ipRows {
			ipSig.WriteString("\n")
			ipSig.WriteString(r.Main)
			ipSig.WriteString("\t")
			ipSig.WriteString(r.Secondary)
		}
		bodyText := renderSettingsPoolsBody(h, snap.pal, a, snap.selectedPool, snap.selectedIPs, snap.busy)
		bodyTitle := " " + settingsCleanText(h.T("rules.form.cf_pool")) + " "
		highlightedAddr := settingsHighlightedAddress(snap)
		btnStates := settingsPoolButtonStates(h, snap, hasSel, sel, highlightedAddr, st)

		newFocus := settingsFocusForTab(curTab, body, tabButtons, poolButtons, fieldsList, certList, logList, poolList, ipList)

		return State{
			Body:   bodyText,
			Labels: nil,
			Focus:  newFocus,
			Apply: func() {
				contentPages.SwitchToPage(settingsTabPageName(curTab))
				for i, key := range settingsTabKeys {
					SetButtonLabel(tabButtons[i], settingsCleanText(h.T(key)))
				}
				st.setFieldActions(fieldActions)
				if fieldsList.GetTitle() != fieldsTitle {
					fieldsList.SetTitle(fieldsTitle)
				}
				SyncList(fieldsList, fieldRows)
				if certList.GetTitle() != certTitle {
					certList.SetTitle(certTitle)
				}
				if certSig.String() != lastCertSig {
					lastCertSig = certSig.String()
					st.beginListSync()
					SyncList(certList, certRows)
					st.endListSync()
					st.setHighlightedCert(certList.GetCurrentItem())
					st.setCertEntries(certTokens, certSubjects)
				}
				if logList.GetTitle() != logTitle {
					logList.SetTitle(logTitle)
				}
				if logSig.String() != lastLogSig {
					lastLogSig = logSig.String()
					st.beginListSync()
					SyncList(logList, logRows)
					st.endListSync()
					st.setHighlightedLog(logList.GetCurrentItem())
					st.setLogNames(logNames)
				}
				if curTab == 1 {
					st.setPools(pools)
					if hasSel {
						st.setSelectedPool(sel.Name)
					} else {
						st.setSelectedPool("")
					}
					if body.GetTitle() != bodyTitle {
						body.SetTitle(bodyTitle)
					}
					if tabChanged := strconv.Itoa(curTab) != lastTab; tabChanged || bodyText != lastPoolBody {
						lastTab = strconv.Itoa(curTab)
						lastPoolBody = bodyText
						row, col := body.GetScrollOffset()
						body.SetText(bodyText)
						if tabChanged {
							body.ScrollTo(0, 0)
						} else {
							body.ScrollTo(row, col)
						}
					}
					for i, bs := range btnStates {
						if i < len(poolButtons) {
							SetButtonLabel(poolButtons[i], bs.label)
							SetButtonTheme(poolButtons[i], snap.pal, bs.enabled)
						}
					}
					if poolList.GetTitle() != poolTitle {
						poolList.SetTitle(poolTitle)
					}
					pkey := strconv.Itoa(poolIndex) + ":" + poolSig
					if pkey != lastPoolSig {
						lastPoolSig = pkey
						st.beginListSync()
						SyncList(poolList, poolRows)
						poolList.SetCurrentItem(poolIndex)
						st.endListSync()
					}
					if ipList.GetTitle() != ipTitle {
						ipList.SetTitle(ipTitle)
					}
					if ipSig.String() != lastIPSig {
						lastIPSig = ipSig.String()
						st.beginListSync()
						SyncList(ipList, ipRows)
						st.endListSync()
						st.setHighlightedIP(ipList.GetCurrentItem())
						st.setIPEntries(ipEntries)
					}
				}
			},
		}
	}

	page.Theme = func(p Palette) {
		st.setPalette(p)
		body.SetTextColor(p.Text)
		body.SetBorderColor(p.Border).SetTitleColor(p.Text)
		body.SetBackgroundColor(p.Panel)
		contentPages.SetBackgroundColor(p.Panel)
		for _, f := range []*tview.Flex{root, tabBar, mainSide, mainView, poolLeft, poolMain, poolView} {
			f.SetBackgroundColor(p.Panel)
		}
		for _, bar := range poolViews {
			bar.SetBackgroundColor(p.Panel)
		}
		for _, l := range allLists {
			l.SetMainTextColor(p.Text).
				SetSecondaryTextColor(p.Muted).
				SetSelectedTextColor(p.AccentText).
				SetSelectedBackgroundColor(p.Accent).
				SetBackgroundColor(p.Panel).
				SetBorderColor(p.Border).
				SetTitleColor(p.Text)
		}
		ThemeButtons(p, allButtons)
	}

	return page
}

type settingsButtonState struct {
	label   string
	enabled bool
}

func settingsFocusForTab(tab int, body *tview.TextView, tabButtons, poolButtons []*tview.Button,
	fieldsList, certList, logList, poolList, ipList *tview.List) []tview.Primitive {
	var focus []tview.Primitive
	if tab == 0 {
		focus = append(focus, fieldsList, certList, logList)
	} else {
		focus = append(focus, body, poolList, ipList)
	}
	for _, b := range tabButtons {
		focus = append(focus, b)
	}
	if tab == 1 {
		for _, b := range poolButtons {
			focus = append(focus, b)
		}
	}
	return focus
}

func settingsCertToken(c certmanager.InstalledCert) string {
	if c.Token != "" {
		return c.Token
	}
	return c.Thumbprint
}

func settingsCertListRows(h Host, certs []certmanager.InstalledCert) ([]ListRow, []string, []string) {
	rows := make([]ListRow, 0, len(certs))
	tokens := make([]string, 0, len(certs))
	subjects := make([]string, 0, len(certs))
	for _, c := range certs {
		secondary := c.StoreLocation + " / " + c.StoreName + " / " + c.Thumbprint
		if c.NotAfter != "" {
			secondary += " | " + c.NotAfter
		}
		rows = append(rows, ListRow{Main: Esc(c.Subject), Secondary: Esc(secondary)})
		tokens = append(tokens, settingsCertToken(c))
		subjects = append(subjects, c.Subject)
	}
	if len(rows) == 0 {
		rows = append(rows, ListRow{Main: Esc(settingsCleanText(h.T("proxies.no_ech")))})
	}
	return rows, tokens, subjects
}

func settingsLogListRows(h Host, files []app.LogFileInfo) ([]ListRow, []string) {
	rows := make([]ListRow, 0, len(files))
	names := make([]string, 0, len(files))
	for i, f := range files {
		main := settingsLogDate(f.Name)
		if i == 0 {
			main += "  " + settingsCleanText(h.T("settings.logs.current"))
		}
		rows = append(rows, ListRow{Main: Esc(main), Secondary: settingsLogSize(f.Size)})
		names = append(names, f.Name)
	}
	if len(rows) == 0 {
		rows = append(rows, ListRow{Main: Esc(settingsCleanText(h.T("settings.logs.empty")))})
	}
	return rows, names
}

// confirmCertUninstall uses a single-level confirmation picker for the
// highlighted certificate, never a second hidden picker listing all certs.
func confirmCertUninstall(h Host, st *settingsPageState, token, subject string) {
	label := settingsCleanText(h.T("common.delete")) + " " + subject
	h.ShowPicker(settingsCleanText(h.T("common.delete")), []Option{
		{
			Label: label,
			OnSelect: func() {
				settingsRunBusy(h, st, "cert_uninstall", func(h Host) {
					if err := h.App().UninstallCert(token); err != nil {
						h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
						return
					}
					h.Log(settingsCleanText(h.T("common.success")))
				})
			},
		},
		{Label: settingsCleanText(h.T("common.cancel"))},
	})
}

func settingsTabPageName(i int) string {
	return "settings-tab-" + strconv.Itoa(i)
}

func settingsBarSplit(tab, n int) int {
	if tab == 1 && n > 5 {
		return 5
	}
	return n
}

type settingsFieldDef struct {
	key     string
	tech    string
	descKey string
	section bool
	visible func(a *app.App) bool
	label   func(h Host, a *app.App) string
	value   func(h Host, pal Palette, a *app.App, snap settingsSnapshot, defPage, rulesGroup, on, off string) string
	action  func(h Host, st *settingsPageState)
}

func settingsFieldDesc(h Host, pal Palette, def settingsFieldDef) string {
	if def.descKey == "" {
		return ""
	}
	v := h.T(def.descKey)
	if v == def.descKey {
		return ""
	}
	return pal.MutedTag() + Esc(settingsCleanText(v)) + "[-:-:-]"
}

func settingsSourceResultText(h Host, pal Palette, r settingsSourceResult) string {
	if r.ok {
		return Esc(r.name) + " " + pal.OKTag() + Esc(fmt.Sprintf("%dms", r.latencyMS)) + "[-:-:-]"
	}
	return Esc(r.name) + " " + pal.BadTag() + Esc(settingsCleanText(h.T("settings.download_source.unreachable"))) + "[-:-:-]"
}

// settingsFieldDefs mirrors the inline controls of Settings.tsx in order.
// Section entries become non-selectable separator rows in fieldsList.
func settingsFieldDefs() []settingsFieldDef {
	return []settingsFieldDef{
		{key: "settings.tabs.general", section: true},

		{
			key:     "settings.port_title",
			descKey: "settings.port_desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				return settingsAccentValue(pal, strconv.Itoa(a.GetListenPort()))
			},
			action: func(h Host, st *settingsPageState) { openSettingsPortForm(h, st) },
		},
		{
			key:     "settings.listen_address_title",
			descKey: "settings.listen_address_desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				addr := a.GetListenAddress()
				if addr == "" {
					addr = "127.0.0.1"
				}
				return settingsAccentValue(pal, addr)
			},
			action: func(h Host, st *settingsPageState) { openSettingsAddressForm(h, st) },
		},
		{
			key:     "settings.min_to_tray.title",
			descKey: "settings.min_to_tray.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, on, off string) string {
				return settingsToggleValue(pal, a.GetCloseToTray(), on, off)
			},
			action: func(h Host, st *settingsPageState) {
				settingsRunBusy(h, st, "min_to_tray", func(h Host) {
					settingsNotifyResult(h, h.App().SetCloseToTray(!h.App().GetCloseToTray()))
				})
			},
		},
		{
			key:     "settings.tutorial.title",
			descKey: "settings.tutorial.desc",
			value: func(h Host, pal Palette, _ *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				return settingsMutedValue(pal, settingsCleanText(h.T("settings.tutorial.replay")))
			},
			action: func(h Host, _ *settingsPageState) { h.ReplayTutorial() },
		},
		{
			key:     "settings.language.title",
			descKey: "settings.language.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				lang := a.GetLanguage()
				for _, l := range i18n.Languages {
					if l.ID == lang {
						lang = l.Label
						break
					}
				}
				return settingsAccentValue(pal, lang)
			},
			action: func(h Host, _ *settingsPageState) { h.ShowLanguage() },
		},
		{
			key:     "settings.appearance.title",
			descKey: "settings.appearance.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				label := a.GetAppearanceMode()
				if opt, ok := settingsFindOption(settingsAppearanceModes, label); ok {
					label = settingsOptionLabel(h, opt)
				}
				return settingsAccentValue(pal, label)
			},
			action: func(h Host, st *settingsPageState) { openSettingsAppearancePicker(h, st) },
		},
		{
			key:     "settings.theme.label",
			descKey: "settings.theme.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				label := a.GetTheme()
				if opt, ok := settingsFindOption(settingsThemes, label); ok {
					label = settingsOptionLabel(h, opt)
				}
				return settingsAccentValue(pal, label)
			},
			action: func(h Host, st *settingsPageState) { openSettingsThemePicker(h, st) },
		},
		{
			key:     "settings.default_page.title",
			descKey: "settings.default_page.desc",
			value: func(h Host, pal Palette, _ *app.App, _ settingsSnapshot, defPage, _, _, _ string) string {
				label := defPage
				if opt, ok := settingsFindOption(settingsDefaultPages, defPage); ok {
					label = settingsOptionLabel(h, opt)
				}
				return settingsAccentValue(pal, label)
			},
			action: func(h Host, st *settingsPageState) { openSettingsDefaultPagePicker(h, st) },
		},
		{
			key:     "settings.rules_default_group.title",
			descKey: "settings.rules_default_group.desc",
			value: func(h Host, pal Palette, _ *app.App, _ settingsSnapshot, _, rulesGroup, _, _ string) string {
				label := rulesGroup
				if opt, ok := settingsFindOption(settingsRulesGroups, rulesGroup); ok {
					label = settingsOptionLabel(h, opt)
				}
				return settingsAccentValue(pal, label)
			},
			action: func(h Host, st *settingsPageState) { openSettingsRulesGroupPicker(h, st) },
		},
		{
			key:     "settings.update_channel.title",
			descKey: "settings.update_channel.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				label := a.GetUpdateChannel()
				if opt, ok := settingsFindOption(settingsChannels, label); ok {
					label = settingsOptionLabel(h, opt)
				}
				return settingsAccentValue(pal, label)
			},
			action: func(h Host, st *settingsPageState) { openSettingsChannelPicker(h, st) },
		},
		{
			key:     "settings.download_source.title",
			descKey: "settings.download_source.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				label := a.GetDownloadSource()
				if opt, ok := settingsFindOption(settingsDownloadSources, label); ok {
					label = settingsOptionLabel(h, opt)
				}
				return settingsAccentValue(pal, label)
			},
			action: func(h Host, st *settingsPageState) { openSettingsDownloadSourcePicker(h, st) },
		},
		{
			key:     "settings.download_source.custom",
			visible: func(a *app.App) bool { return a.GetDownloadSource() == "custom" },
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				custom := strings.TrimSpace(a.GetCustomDownloadSource())
				if a.GetDownloadSource() == "custom" && custom != "" {
					return settingsAccentValue(pal, custom)
				}
				return settingsMutedValue(pal, "")
			},
			action: func(h Host, st *settingsPageState) { openSettingsCustomSourceForm(h, st) },
		},
		{
			key: "settings.download_source.measure",
			value: func(h Host, pal Palette, _ *app.App, snap settingsSnapshot, _, _, _, _ string) string {
				if snap.measuring {
					return settingsMutedValue(pal, settingsCleanText(h.T("settings.download_source.measuring")))
				}
				if len(snap.sources) == 0 {
					return settingsMutedValue(pal, "")
				}
				okCount := 0
				for _, r := range snap.sources {
					if r.ok {
						okCount++
					}
				}
				text := fmt.Sprintf("%d/%d", okCount, len(snap.sources))
				tag := pal.MutedTag()
				if okCount > 0 {
					tag = pal.OKTag()
				}
				return settingsValueTag(tag, text)
			},
			action: func(h Host, st *settingsPageState) { settingsMeasureSources(h, st) },
		},
		{
			key:     "settings.auto_update_rules.title",
			descKey: "settings.auto_update_rules.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, on, off string) string {
				return settingsToggleValue(pal, a.GetAutoUpdateRules(), on, off)
			},
			action: func(h Host, st *settingsPageState) {
				settingsRunBusy(h, st, "auto_update_rules", func(h Host) {
					settingsNotifyResult(h, h.App().SetAutoUpdateRules(!h.App().GetAutoUpdateRules()))
				})
			},
		},

		{key: "settings.tabs.tun", section: true},

		{
			key:     "settings.tun_mode.title",
			descKey: "settings.tun_mode.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, on, off string) string {
				return settingsToggleValue(pal, a.GetTUNConfig().Enabled, on, off)
			},
			action: func(h Host, st *settingsPageState) {
				settingsToggleTUNField(h, st, "tun_enabled", func(cfg proxy.TUNConfig) proxy.TUNConfig {
					cfg.Enabled = !cfg.Enabled
					return cfg
				})
			},
		},
		{
			key:     "settings.tun.stack.title",
			descKey: "settings.tun.stack.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				label := a.GetTUNConfig().Stack
				if opt, ok := settingsFindOption(settingsTUNStacks, label); ok {
					label = settingsOptionLabel(h, opt)
				}
				return settingsAccentValue(pal, label)
			},
			action: func(h Host, st *settingsPageState) { openSettingsStackPicker(h, st) },
		},
		{
			key:     "settings.tun.adapter_name.title",
			descKey: "settings.tun.adapter_name.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				name := a.GetTUNConfig().AdapterName
				if name == "" {
					name = "SniShaper"
				}
				return settingsAccentValue(pal, name)
			},
			action: func(h Host, st *settingsPageState) { openSettingsAdapterForm(h, st) },
		},
		{
			key:     "settings.tun.outbound_iface.title",
			descKey: "settings.tun.outbound_iface.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				name := a.GetTUNConfig().InterfaceName
				if name == "" {
					return settingsMutedValue(pal, settingsCleanText(h.T("settings.tun.outbound_iface.auto")))
				}
				return settingsAccentValue(pal, name)
			},
			action: func(h Host, st *settingsPageState) { openSettingsIfacePicker(h, st) },
		},
		{
			key:     "settings.tun.outbound_exclude.label",
			descKey: "settings.tun.outbound_exclude.hint",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				return settingsAccentValue(pal, strings.Join(a.GetTUNConfig().ExcludeInterfaces, ", "))
			},
			action: func(h Host, st *settingsPageState) { openSettingsExcludeForm(h, st) },
		},
		{
			key:     "settings.tun.route_exclude.title",
			descKey: "settings.tun.route_exclude.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				return settingsAccentValue(pal, strings.Join(a.GetTUNConfig().RouteExcludeAddresses, ", "))
			},
			action: func(h Host, st *settingsPageState) { openSettingsRouteExcludeForm(h, st) },
		},

		{key: "settings.tabs.startup", section: true},

		{
			key:     "settings.auto_start.title",
			descKey: "settings.auto_start.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, on, off string) string {
				return settingsToggleValue(pal, a.GetAutoStart(), on, off)
			},
			action: func(h Host, st *settingsPageState) {
				settingsRunBusy(h, st, "auto_start", func(h Host) {
					settingsNotifyResult(h, h.App().SetAutoStart(!h.App().GetAutoStart()))
				})
			},
		},
		{
			key:     "settings.auto_start_method.title",
			descKey: "settings.auto_start_method.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				label := a.GetAutoStartMethod()
				if opt, ok := settingsFindOption(settingsAutoStartMethods, label); ok {
					label = settingsOptionLabel(h, opt)
				}
				return settingsAccentValue(pal, label)
			},
			action: func(h Host, st *settingsPageState) { openSettingsAutoStartMethodPicker(h, st) },
		},
		{
			key:     "settings.auto_proxy.title",
			descKey: "settings.auto_proxy.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, on, off string) string {
				return settingsToggleValue(pal, a.GetAutoEnableProxyOnAutoStart(), on, off)
			},
			action: func(h Host, st *settingsPageState) {
				settingsRunBusy(h, st, "auto_proxy", func(h Host) {
					settingsNotifyResult(h, h.App().SetAutoEnableProxyOnAutoStart(!h.App().GetAutoEnableProxyOnAutoStart()))
				})
			},
		},
		{
			key:     "settings.auto_sysproxy.title",
			descKey: "settings.auto_sysproxy.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, on, off string) string {
				return settingsToggleValue(pal, a.GetAutoEnableSysProxyOnAutoStart(), on, off)
			},
			action: func(h Host, st *settingsPageState) {
				settingsRunBusy(h, st, "auto_sysproxy", func(h Host) {
					settingsNotifyResult(h, h.App().SetAutoEnableSysProxyOnAutoStart(!h.App().GetAutoEnableSysProxyOnAutoStart()))
				})
			},
		},
		{
			key:     "settings.show_main.title",
			descKey: "settings.show_main.desc",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, on, off string) string {
				return settingsToggleValue(pal, a.GetShowMainWindowOnAutoStart(), on, off)
			},
			action: func(h Host, st *settingsPageState) {
				settingsRunBusy(h, st, "show_main", func(h Host) {
					settingsNotifyResult(h, h.App().SetShowMainWindowOnAutoStart(!h.App().GetShowMainWindowOnAutoStart()))
				})
			},
		},

		{key: "settings.tabs.security", section: true},

		{
			key: "dashboard.cert_status",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				ca := a.GetCAInstallStatus()
				if ca.Installed {
					return settingsValueTag(pal.OKTag(), settingsCleanText(h.T("dashboard.cert_installed")))
				}
				return settingsMutedValue(pal, settingsCleanText(h.T("dashboard.cert_not_installed")))
			},
		},
		{
			key:     "settings.ca_management.reset",
			descKey: "settings.ca_management.reset_hint",
			value: func(h Host, pal Palette, _ *app.App, snap settingsSnapshot, _, _, _, _ string) string {
				text := settingsCleanText(h.T("common.apply"))
				if snap.busy["ca_reset"] {
					text = settingsCleanText(h.T("ech_form.probing"))
				}
				return settingsMutedValue(pal, text)
			},
			action: func(h Host, st *settingsPageState) {
				settingsRunBusy(h, st, "ca_reset", func(h Host) {
					if err := h.App().RegenerateCert(); err != nil {
						h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
					} else {
						h.Log(settingsCleanText(h.T("settings.ca_management.reset_success")))
					}
				})
			},
		},
		{
			key: "settings.ca_management.export",
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				view := settingsMutedValue(pal, settingsCleanText(h.T("common.view")))
				path := strings.TrimSpace(a.GetCAInstallStatus().CertPath)
				if path == "" {
					return view
				}
				return settingsMutedValue(pal, path) + "  " + view
			},
			action: func(h Host, st *settingsPageState) {
				settingsRunBusy(h, st, "ca_export", func(h Host) {
					if err := h.App().OpenCertDir(); err != nil {
						h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
					}
				})
			},
		},

		{key: "network.ipv6_title", section: true},

		{
			label: func(h Host, a *app.App) string {
				if a.GetIPv6Available() {
					return h.T("network.ipv6_ok")
				}
				return h.T("network.ipv6_disabled_title")
			},
			value: func(h Host, pal Palette, a *app.App, _ settingsSnapshot, _, _, _, _ string) string {
				if a.GetIPv6Available() {
					return settingsMutedValue(pal, settingsCleanText(h.T("network.ipv6_ok_desc")))
				}
				return settingsMutedValue(pal, settingsCleanText(h.T("network.ipv6_disabled_desc")))
			},
			action: func(h Host, st *settingsPageState) { settingsRefreshIPv6(h, st) },
		},
		{
			key: "network.ipv6_refresh",
			value: func(h Host, pal Palette, _ *app.App, snap settingsSnapshot, _, _, _, _ string) string {
				if snap.busy["ipv6"] {
					return settingsMutedValue(pal, settingsCleanText(h.T("network.ipv6_checking")))
				}
				return settingsMutedValue(pal, settingsCleanText(h.T("common.apply")))
			},
			action: func(h Host, st *settingsPageState) { settingsRefreshIPv6(h, st) },
		},

		{key: "settings.tabs.logs", section: true},

		{
			key:     "settings.logs.clean",
			descKey: "settings.logs.desc",
			value: func(h Host, pal Palette, _ *app.App, snap settingsSnapshot, _, _, _, _ string) string {
				text := settingsCleanText(h.T("common.apply"))
				if snap.busy["logs_clean"] {
					text = settingsCleanText(h.T("ech_form.probing"))
				}
				return settingsMutedValue(pal, text)
			},
			action: func(h Host, st *settingsPageState) {
				settingsRunBusy(h, st, "logs_clean", func(h Host) {
					n, err := h.App().CleanOldLogs()
					if err != nil {
						h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
					} else {
						h.Log(settingsCleanText(h.T("settings.logs.clean_done", map[string]any{"count": n})))
					}
				})
			},
		},
	}
}

func settingsMeasureSources(h Host, st *settingsPageState) {
	st.mu.Lock()
	if st.measuring {
		st.mu.Unlock()
		return
	}
	st.measuring = true
	st.mu.Unlock()
	h.Refresh()
	go func() {
		defer func() {
			st.mu.Lock()
			st.measuring = false
			st.mu.Unlock()
			h.Refresh()
		}()
		res := h.App().MeasureDownloadSources()
		out := make([]settingsSourceResult, 0, len(res))
		for _, r := range res {
			out = append(out, settingsSourceResult{name: r.Name, latencyMS: r.LatencyMS, ok: r.OK})
		}
		st.mu.Lock()
		st.sources = out
		st.mu.Unlock()
	}()
}

func settingsRefreshIPv6(h Host, st *settingsPageState) {
	settingsRunBusy(h, st, "ipv6", func(h Host) {
		if h.App().RefreshIPv6Check() {
			h.Log(settingsCleanText(h.T("network.ipv6_ok")))
		} else {
			h.Log(settingsCleanText(h.T("network.ipv6_disabled_title")))
		}
	})
}

func settingsToggleTUNField(h Host, st *settingsPageState, busyKey string, apply func(proxy.TUNConfig) proxy.TUNConfig) {
	settingsRunBusy(h, st, busyKey, func(h Host) {
		cfg := apply(h.App().GetTUNConfig())
		settingsNotifyResult(h, h.App().UpdateTUNConfig(cfg))
	})
}

func openSettingsPortForm(h Host, st *settingsPageState) {
	cur := strconv.Itoa(h.App().GetListenPort())
	h.ShowForm(settingsCleanText(h.T("settings.port_title")), []Field{{
		Key:     "port",
		Label:   settingsCleanText(h.T("settings.port_label")),
		Initial: cur,
	}}, func(values map[string]string) {
		raw := strings.TrimSpace(values["port"])
		n, err := strconv.Atoi(raw)
		if raw == "" || err != nil || n < 1 || n > 65535 {
			h.Log(settingsCleanText(h.T("common.failed")) + ": " + settingsCleanText(h.T("settings.notifications.port_invalid")))
			return
		}
		settingsRunBusy(h, st, "port", func(h Host) {
			if err := h.App().SetListenPort(n); err != nil {
				h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
				return
			}
			h.Log(settingsCleanText(h.T("settings.notifications.updated")) + " | " +
				settingsCleanText(h.T("settings.port_label")) + " " + strconv.Itoa(n))
		})
	})
}

func openSettingsAddressForm(h Host, st *settingsPageState) {
	h.ShowForm(settingsCleanText(h.T("settings.listen_address_title")), []Field{{
		Key:     "address",
		Label:   settingsCleanText(h.T("settings.listen_address_label")),
		Initial: h.App().GetListenAddress(),
	}}, func(values map[string]string) {
		addr := strings.TrimSpace(values["address"])
		if addr != "" && net.ParseIP(addr) == nil {
			h.Log(settingsCleanText(h.T("common.failed")) + ": " + settingsCleanText(h.T("settings.notifications.address_invalid")))
			return
		}
		settingsRunBusy(h, st, "listen_address", func(h Host) {
			if err := h.App().SetListenAddress(addr); err != nil {
				h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
				return
			}
			effective := addr
			if effective == "" {
				effective = "127.0.0.1"
			}
			h.Log(settingsCleanText(h.T("settings.notifications.updated")) + " | " +
				settingsCleanText(h.T("settings.listen_address_label")) + " " + effective)
		})
	})
}

func openSettingsAppearancePicker(h Host, st *settingsPageState) {
	cur := h.App().GetAppearanceMode()
	options := make([]Option, 0, len(settingsAppearanceModes))
	for _, m := range settingsAppearanceModes {
		m := m
		options = append(options, Option{
			Label:    settingsOptionLabel(h, m),
			Selected: cur == m.value,
			OnSelect: func() {
				settingsRunBusy(h, st, "appearance", func(h Host) {
					settingsNotifyResult(h, h.App().SetAppearanceMode(m.value))
				})
			},
		})
	}
	h.ShowPicker(settingsCleanText(h.T("settings.appearance.title")), options)
}

func openSettingsThemePicker(h Host, st *settingsPageState) {
	cur := h.App().GetTheme()
	options := make([]Option, 0, len(settingsThemes))
	for _, th := range settingsThemes {
		th := th
		options = append(options, Option{
			Label:    settingsOptionLabel(h, th),
			Selected: cur == th.value,
			OnSelect: func() {
				settingsRunBusy(h, st, "theme", func(h Host) {
					settingsNotifyResult(h, h.App().SetTheme(th.value))
				})
			},
		})
	}
	h.ShowPicker(settingsCleanText(h.T("settings.select_theme")), options)
}

func openSettingsDefaultPagePicker(h Host, st *settingsPageState) {
	cur, _ := st.prefs("", "")
	options := make([]Option, 0, len(settingsDefaultPages))
	for _, opt := range settingsDefaultPages {
		opt := opt
		options = append(options, Option{
			Label:    settingsOptionLabel(h, opt),
			Hint:     opt.value,
			Selected: cur == opt.value,
			OnSelect: func() {
				st.prefs(opt.value, "")
				h.Log(settingsCleanText(h.T("settings.notifications.updated")))
			},
		})
	}
	h.ShowPicker(settingsCleanText(h.T("settings.default_page.title")), options)
}

func openSettingsRulesGroupPicker(h Host, st *settingsPageState) {
	_, cur := st.prefs("", "")
	options := make([]Option, 0, len(settingsRulesGroups))
	for _, opt := range settingsRulesGroups {
		opt := opt
		options = append(options, Option{
			Label:    settingsOptionLabel(h, opt),
			Selected: cur == opt.value,
			OnSelect: func() {
				st.prefs("", opt.value)
				h.Log(settingsCleanText(h.T("settings.notifications.updated")))
			},
		})
	}
	h.ShowPicker(settingsCleanText(h.T("settings.rules_default_group.title")), options)
}

func openSettingsChannelPicker(h Host, st *settingsPageState) {
	cur := h.App().GetUpdateChannel()
	options := make([]Option, 0, len(settingsChannels))
	for _, ch := range settingsChannels {
		ch := ch
		options = append(options, Option{
			Label:    settingsOptionLabel(h, ch),
			Hint:     settingsOptionHint(h, ch),
			Selected: cur == ch.value,
			OnSelect: func() {
				settingsRunBusy(h, st, "update_channel", func(h Host) {
					settingsNotifyResult(h, h.App().SetUpdateChannel(ch.value))
				})
			},
		})
	}
	h.ShowPicker(settingsCleanText(h.T("settings.update_channel.title")), options)
}

func openSettingsDownloadSourcePicker(h Host, st *settingsPageState) {
	cur := h.App().GetDownloadSource()
	options := make([]Option, 0, len(settingsDownloadSources))
	for _, src := range settingsDownloadSources {
		src := src
		options = append(options, Option{
			Label:    settingsOptionLabel(h, src),
			Selected: cur == src.value,
			OnSelect: func() {
				settingsRunBusy(h, st, "download_source", func(h Host) {
					settingsNotifyResult(h, h.App().SetDownloadSource(src.value))
				})
			},
		})
	}
	h.ShowPicker(settingsCleanText(h.T("settings.download_source.title")), options)
}

func openSettingsCustomSourceForm(h Host, st *settingsPageState) {
	h.ShowForm(settingsCleanText(h.T("settings.download_source.custom")), []Field{{
		Key:         "custom",
		Label:       settingsCleanText(h.T("settings.download_source.custom")),
		Initial:     h.App().GetCustomDownloadSource(),
		Placeholder: settingsCleanText(h.T("settings.download_source.custom_placeholder")),
	}}, func(values map[string]string) {
		settingsRunBusy(h, st, "custom_source", func(h Host) {
			if err := h.App().SetCustomDownloadSource(strings.TrimSpace(values["custom"])); err != nil {
				h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
				return
			}
			h.Log(settingsCleanText(h.T("settings.notifications.updated")))
		})
	})
}

func (s *settingsPageState) highlightedPool() (proxy.IPPoolConfig, bool) {
	snap := s.snapshot()
	return settingsSelectedPool(snap.pools, snap.selectedPool)
}

// settingsPoolListRows renders the focusable pool list; Enter on a row opens
// that pool's subscription URL form.
func settingsPoolListRows(h Host, pools []proxy.IPPoolConfig) ([]ListRow, int, string) {
	rows := make([]ListRow, 0, len(pools))
	var sig strings.Builder
	for _, p := range pools {
		hint := Esc(settingsCleanText(h.T("settings.ip_pools.ip_count", map[string]any{
			"count": len(settingsUniqueIPs(p.PreferredIPs)),
		})))
		if p.URL != "" {
			hint += " | " + Esc(p.URL)
		}
		main := Esc(p.Name)
		rows = append(rows, ListRow{Main: main, Secondary: hint})
		sig.WriteString(main)
		sig.WriteString("\t")
		sig.WriteString(hint)
		sig.WriteString("\n")
	}
	if len(rows) == 0 {
		empty := Esc(settingsCleanText(h.T("settings.ip_pools.empty")))
		rows = append(rows, ListRow{Main: empty})
		sig.WriteString(empty)
	}
	return rows, 0, sig.String()
}

func settingsPoolActions(host Host, st *settingsPageState) []Action {
	return []Action{
		{Label: label(host, "settings.ip_pools.fetch_now"), Width: 14, Run: func(h Host) {
			pool, ok := st.highlightedPool()
			if !ok || pool.URL == "" {
				return
			}
			settingsRunBusy(h, st, "pool_fetch", func(h Host) {
				if err := h.App().ForceFetchIPPoolIPs(pool.Name); err != nil {
					h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
				} else {
					h.Log(settingsCleanText(h.T("settings.ip_pools.fetched", map[string]any{"name": pool.Name})))
				}
				settingsReloadPoolStats(h, 1200, 3000)
			})
		}},
		{Label: label(host, "settings.ip_pools.test"), Width: 12, Run: func(h Host) {
			pool, ok := st.highlightedPool()
			if !ok {
				h.Log(settingsCleanText(h.T("settings.ip_pools.empty")))
				return
			}
			settingsRunBusy(h, st, "test_pool", func(h Host) {
				h.App().TriggerIPPoolHealthCheck(pool.Name)
				h.Log(settingsCleanText(h.T("settings.ip_pools.test_started", map[string]any{"name": pool.Name})))
				settingsReloadPoolStats(h, 1200, 3000)
			})
		}},
		{Label: label(host, "settings.ip_pools.copy_selected"), Width: 18, Run: func(h Host) {
			pool, ok := st.highlightedPool()
			if !ok {
				h.Log(settingsCleanText(h.T("settings.ip_pools.empty")))
				return
			}
			selected := st.selectedEntries(pool.Name, settingsUniqueIPs(pool.PreferredIPs))
			if len(selected) == 0 {
				h.Log(settingsCleanText(h.T("settings.ip_pools.copy_selected_aria", map[string]any{"name": pool.Name})))
				return
			}
			h.Copy(strings.Join(selected, "\n"))
			h.Log(settingsCleanText(h.T("settings.ip_pools.copy_success")))
		}},
		{Label: label(host, "settings.ip_pools.delete_selected"), Width: 20, Run: func(h Host) {
			pool, ok := st.highlightedPool()
			if !ok {
				h.Log(settingsCleanText(h.T("settings.ip_pools.empty")))
				return
			}
			selected := st.selectedEntries(pool.Name, settingsUniqueIPs(pool.PreferredIPs))
			if len(selected) == 0 {
				h.Log(settingsCleanText(h.T("settings.ip_pools.delete_selected_aria", map[string]any{"name": pool.Name})))
				return
			}
			addrSet := make(map[string]bool, len(selected))
			for _, entry := range selected {
				addrSet[settingsIPAddress(entry)] = true
			}
			settingsRunBusy(h, st, "delete_selected_ips", func(h Host) {
				pools := h.App().GetIPPools()
				updated := make([]proxy.IPPoolConfig, 0, len(pools))
				removed := 0
				for _, p := range pools {
					if p.Name == pool.Name {
						remaining := make([]string, 0, len(p.PreferredIPs))
						for _, e := range p.PreferredIPs {
							if addrSet[settingsIPAddress(e)] {
								removed++
								continue
							}
							remaining = append(remaining, e)
						}
						if len(remaining) == 0 {
							continue
						}
						p.PreferredIPs = remaining
					}
					updated = append(updated, p)
				}
				if err := h.App().UpdateIPPools(updated); err != nil {
					h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
					return
				}
				st.clearSelectedPoolIPs(pool.Name)
				st.setHighlightedIP(0)
				h.Log(settingsCleanText(h.T("settings.ip_pools.delete_selected_done", map[string]any{
					"name": pool.Name, "count": removed,
				})))
			})
		}},
		{Label: label(host, "common.delete"), Width: 12, Run: func(h Host) {
			pool, ok := st.highlightedPool()
			if !ok {
				h.Log(settingsCleanText(h.T("settings.ip_pools.empty")))
				return
			}
			settingsRunBusy(h, st, "delete_pool", func(h Host) {
				all := h.App().GetIPPools()
				remaining := make([]proxy.IPPoolConfig, 0, len(all))
				for _, p := range all {
					if p.Name != pool.Name {
						remaining = append(remaining, p)
					}
				}
				if err := h.App().UpdateIPPools(remaining); err != nil {
					h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
					return
				}
				st.setSelectedPool("")
				st.setHighlightedIP(0)
				st.clearSelectedPoolIPs(pool.Name)
				h.Log(settingsCleanText(h.T("settings.ip_pools.removed", map[string]any{"name": pool.Name})))
			})
		}},
		{Label: label(host, "settings.ip_pools.url_label"), Width: 20, Run: func(h Host) {
			pool, ok := st.highlightedPool()
			if !ok {
				h.Log(settingsCleanText(h.T("settings.ip_pools.empty")))
				return
			}
			openSettingsPoolURLForm(h, st, pool)
		}},
		{Label: label(host, "settings.ip_pools.add"), Width: 12, Run: func(h Host) { openSettingsAddPoolForm(h, st) }},
		{Label: label(host, "common.edit"), Width: 12, Run: func(h Host) {
			snap := st.snapshot()
			pool, ok := settingsSelectedPool(snap.pools, snap.selectedPool)
			if !ok || snap.highlightedIP < 0 || snap.highlightedIP >= len(snap.ipEntries) {
				h.Log(settingsCleanText(h.T("settings.ip_pools.stats_empty")))
				return
			}
			st.toggleSelectedIP(pool.Name, snap.ipEntries[snap.highlightedIP])
			h.Refresh()
		}},
		{Label: label(host, "settings.cf_pool.fetch_now"), Width: 18, Run: func(h Host) {
			settingsRunBusy(h, st, "cf_fetch", func(h Host) {
				if err := h.App().ForceFetchCloudflareIPs(); err != nil {
					h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
				} else {
					h.Log(settingsCleanText(h.T("settings.cf_pool.fetch_now")))
				}
				settingsReloadPoolStats(h, 1200, 3000)
			})
		}},
		{Label: label(host, "dns.test"), Width: 12, Run: func(h Host) {
			settingsRunBusy(h, st, "cf_test", func(h Host) {
				if err := h.App().TriggerCFHealthCheck(); err != nil {
					h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
				} else {
					h.Log(settingsCleanText(h.T("common.loading")))
				}
				settingsReloadPoolStats(h, 1200, 3000)
			})
		}},
	}
}

// settingsPoolButtonStates returns the localized labels and enabled states
// aligned with settingsPoolActions, always targeting the highlighted pool.
func settingsPoolButtonStates(h Host, snap settingsSnapshot, hasSel bool, sel proxy.IPPoolConfig,
	highlightedAddr string, st *settingsPageState) []settingsButtonState {
	selectedCount := 0
	if hasSel {
		selectedCount = st.selectedCount(sel.Name, settingsUniqueIPs(sel.PreferredIPs))
	}
	testLabel := settingsCleanText(h.T("settings.ip_pools.test"))
	if snap.busy["test_pool"] {
		testLabel = settingsCleanText(h.T("settings.ip_pools.testing"))
	}
	cfFetchLabel := settingsCleanText(h.T("settings.cf_pool.fetch_now"))
	if snap.busy["cf_fetch"] {
		cfFetchLabel = settingsCleanText(h.T("ech_form.probing"))
	}
	cfTestLabel := settingsCleanText(h.T("dns.test"))
	if snap.busy["cf_test"] {
		cfTestLabel = settingsCleanText(h.T("ech_form.probing"))
	}
	return []settingsButtonState{
		{label: settingsCleanText(h.T("settings.ip_pools.fetch_now")), enabled: hasSel && sel.URL != ""},
		{label: testLabel, enabled: hasSel},
		{label: settingsCleanText(h.T("settings.ip_pools.copy_selected")), enabled: selectedCount > 0},
		{label: settingsCleanText(h.T("settings.ip_pools.delete_selected")), enabled: selectedCount > 0},
		{label: settingsCleanText(h.T("common.delete")), enabled: hasSel},
		{label: settingsCleanText(h.T("settings.ip_pools.url_label")), enabled: hasSel},
		{label: settingsCleanText(h.T("settings.ip_pools.add")), enabled: true},
		{label: settingsCleanText(h.T("common.edit")), enabled: highlightedAddr != "-"},
		{label: cfFetchLabel, enabled: true},
		{label: cfTestLabel, enabled: true},
	}
}

// settingsReloadPoolStats reloads stats after a health check or fetch, at
// 1200ms and 3000ms to match the WebView timers.
func settingsReloadPoolStats(h Host, firstMS, secondMS int) {
	time.Sleep(time.Duration(firstMS) * time.Millisecond)
	h.Refresh()
	time.Sleep(time.Duration(secondMS-firstMS) * time.Millisecond)
	h.Refresh()
}

func openSettingsPoolURLForm(h Host, st *settingsPageState, pool proxy.IPPoolConfig) {
	h.ShowForm(settingsCleanText(h.T("settings.ip_pools.url_label")), []Field{{
		Key:         "url",
		Label:       settingsCleanText(h.T("settings.ip_pools.url_label")),
		Initial:     pool.URL,
		Placeholder: "https://bestcf.pages.dev/cfyes/ipv6.txt",
	}}, func(values map[string]string) {
		u := strings.TrimSpace(values["url"])
		if u == strings.TrimSpace(pool.URL) {
			return
		}
		settingsRunBusy(h, st, "pool_url", func(h Host) {
			pools := h.App().GetIPPools()
			for i := range pools {
				if pools[i].Name == pool.Name {
					pools[i].URL = u
					pools[i].AutoUpdate = u != "" || pools[i].AutoUpdate
				}
			}
			if err := h.App().UpdateIPPools(pools); err != nil {
				h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
				return
			}
			h.Log(settingsCleanText(h.T("settings.ip_pools.url_saved", map[string]any{"name": pool.Name})))
			if u != "" {
				if err := h.App().ForceFetchIPPoolIPs(pool.Name); err != nil {
					h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
				}
			}
		})
	})
}

func openSettingsAddPoolForm(h Host, st *settingsPageState) {
	h.ShowForm(settingsCleanText(h.T("settings.ip_pools.add")), []Field{
		{Key: "name", Label: settingsCleanText(h.T("settings.ip_pools.name_label")), Placeholder: "cloudfront"},
		{Key: "ips", Label: settingsCleanText(h.T("settings.ip_pools.ips_label")), Placeholder: settingsCleanText(h.T("settings.ip_pools.ips_placeholder")), Multiline: true},
		{Key: "url", Label: settingsCleanText(h.T("settings.ip_pools.url_label")), Placeholder: "https://bestcf.pages.dev/cfyes/ipv6.txt"},
	}, func(values map[string]string) {
		name := strings.ToLower(strings.TrimSpace(values["name"]))
		ips := settingsParseIPInput(values["ips"])
		url := strings.TrimSpace(values["url"])
		if name == "" || name == "cloudflare" {
			h.Log(settingsCleanText(h.T("common.failed")) + ": " + settingsCleanText(h.T("settings.ip_pools.invalid_name")))
			return
		}
		if len(ips) == 0 && url == "" {
			h.Log(settingsCleanText(h.T("common.failed")) + ": " + settingsCleanText(h.T("settings.ip_pools.no_ips")))
			return
		}
		settingsRunBusy(h, st, "add_pool", func(h Host) {
			pools := h.App().GetIPPools()
			for _, p := range pools {
				if p.Name == name {
					h.Log(settingsCleanText(h.T("common.failed")) + ": " + settingsCleanText(h.T("settings.ip_pools.duplicate_name")))
					return
				}
			}
			pools = append(pools, proxy.IPPoolConfig{
				Name:         name,
				PreferredIPs: ips,
				AutoUpdate:   url != "",
				URL:          url,
			})
			if err := h.App().UpdateIPPools(pools); err != nil {
				h.Log(settingsCleanText(h.T("common.failed")) + ": " + err.Error())
				return
			}
			st.setSelectedPool(name)
			h.Log(settingsCleanText(h.T("settings.ip_pools.added", map[string]any{"name": name})))
		})
	})
}

func settingsUniqueIPs(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func settingsParseIPInput(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ';' || r == '，'
	})
	return settingsUniqueIPs(parts)
}

func openSettingsIfacePicker(h Host, st *settingsPageState) {
	cur := h.App().GetTUNConfig().InterfaceName
	apply := func(name string) func() {
		return func() {
			settingsRunBusy(h, st, "tun_iface", func(h Host) {
				settingsNotifyResult(h, h.App().SetTUNInterface(name))
			})
		}
	}
	options := []Option{{
		Label:    settingsCleanText(h.T("settings.tun.outbound_iface.auto")),
		Selected: cur == "",
		OnSelect: apply(""),
	}}
	ifaces := h.App().GetNetworkInterfaces()
	for _, group := range []string{"physical", "virtual"} {
		groupLabelKey := "settings.tun.outbound_iface.physical"
		if group == "virtual" {
			groupLabelKey = "settings.tun.outbound_iface.virtual"
		}
		groupLabel := settingsCleanText(h.T(groupLabelKey))
		if h.T(groupLabelKey) == groupLabelKey {
			groupLabel = group
		}
		groupUsed := false
		for _, d := range ifaces {
			if (group == "physical") != d.Physical {
				continue
			}
			tags := []string{groupLabel}
			if d.DefaultRoute {
				tags = append(tags, settingsCleanText(h.T("settings.tun.outbound_iface.default_route")))
			}
			if d.CurrentOutbound {
				tags = append(tags, settingsCleanText(h.T("settings.tun.outbound_iface.in_use")))
			}
			if len(d.IPv4) > 0 {
				tags = append(tags, d.IPv4[0])
			} else if len(d.IPv6) > 0 {
				tags = append(tags, d.IPv6[0])
			}
			opt := Option{
				Label:    d.Name,
				Hint:     strings.Join(tags, " | "),
				Selected: strings.EqualFold(cur, d.Name),
				OnSelect: apply(d.Name),
			}
			if !groupUsed {
				opt.Group = groupLabel
				groupUsed = true
			}
			options = append(options, opt)
		}
	}
	h.ShowPicker(settingsCleanText(h.T("settings.tun.outbound_iface.title")), options)
}

func settingsInvalidExclude(a *app.App, raw string) []string {
	var bad []string
	for _, item := range strings.Split(strings.ReplaceAll(raw, "，", ","), ",") {
		item = strings.TrimSpace(item)
		if item == "" || strings.Contains(item, "*") {
			continue
		}
		found := false
		for _, d := range a.GetNetworkInterfaces() {
			if strings.EqualFold(d.Name, item) {
				found = true
				break
			}
		}
		if !found {
			bad = append(bad, item)
		}
	}
	return bad
}

func openSettingsExcludeForm(h Host, st *settingsPageState) {
	cfg := h.App().GetTUNConfig()
	h.ShowForm(settingsCleanText(h.T("settings.tun.outbound_exclude.label")), []Field{{
		Key:         "exclude",
		Label:       settingsCleanText(h.T("settings.tun.outbound_exclude.label")),
		Initial:     strings.Join(cfg.ExcludeInterfaces, ","),
		Placeholder: settingsCleanText(h.T("settings.tun.outbound_exclude.placeholder")),
	}}, func(values map[string]string) {
		raw := strings.ReplaceAll(values["exclude"], "，", ",")
		if bad := settingsInvalidExclude(h.App(), raw); len(bad) > 0 {
			h.Log(settingsCleanText(h.T("settings.tun.outbound_exclude.error")))
			return
		}
		settingsRunBusy(h, st, "tun_exclude", func(h Host) {
			settingsNotifyResult(h, h.App().SetTUNInterfaceExclude(raw))
		})
	})
}

func openSettingsStackPicker(h Host, st *settingsPageState) {
	cur := h.App().GetTUNConfig().Stack
	options := make([]Option, 0, len(settingsTUNStacks))
	for _, s := range settingsTUNStacks {
		s := s
		options = append(options, Option{
			Label:    settingsOptionLabel(h, s),
			Selected: cur == s.value,
			OnSelect: func() {
				settingsRunBusy(h, st, "tun_stack", func(h Host) {
					cfg := h.App().GetTUNConfig()
					cfg.Stack = s.value
					settingsNotifyResult(h, h.App().UpdateTUNConfig(cfg))
				})
			},
		})
	}
	h.ShowPicker(settingsCleanText(h.T("settings.tun.stack.title")), options)
}

func openSettingsAdapterForm(h Host, st *settingsPageState) {
	cfg := h.App().GetTUNConfig()
	h.ShowForm(settingsCleanText(h.T("settings.tun.adapter_name.title")), []Field{{
		Key:         "adapter",
		Label:       settingsCleanText(h.T("settings.tun.adapter_name.title")),
		Initial:     cfg.AdapterName,
		Placeholder: "SniShaper",
	}}, func(values map[string]string) {
		settingsRunBusy(h, st, "tun_adapter", func(h Host) {
			cur := h.App().GetTUNConfig()
			cur.AdapterName = strings.TrimSpace(values["adapter"])
			settingsNotifyResult(h, h.App().UpdateTUNConfig(cur))
		})
	})
}

func openSettingsRouteExcludeForm(h Host, st *settingsPageState) {
	cfg := h.App().GetTUNConfig()
	h.ShowForm(settingsCleanText(h.T("settings.tun.route_exclude.title")), []Field{{
		Key:         "routes",
		Label:       settingsCleanText(h.T("settings.tun.route_exclude.title")),
		Initial:     strings.Join(cfg.RouteExcludeAddresses, ","),
		Placeholder: "192.168.0.0/16,10.0.0.0/8",
	}}, func(values map[string]string) {
		list := []string{}
		for _, item := range strings.Split(strings.ReplaceAll(values["routes"], "，", ","), ",") {
			if item = strings.TrimSpace(item); item != "" {
				list = append(list, item)
			}
		}
		settingsRunBusy(h, st, "tun_routes", func(h Host) {
			cur := h.App().GetTUNConfig()
			cur.RouteExcludeAddresses = list
			settingsNotifyResult(h, h.App().UpdateTUNConfig(cur))
		})
	})
}

func openSettingsAutoStartMethodPicker(h Host, st *settingsPageState) {
	cur := h.App().GetAutoStartMethod()
	options := make([]Option, 0, len(settingsAutoStartMethods))
	for _, m := range settingsAutoStartMethods {
		m := m
		options = append(options, Option{
			Label:    settingsOptionLabel(h, m),
			Hint:     settingsOptionHint(h, m),
			Selected: cur == m.value,
			OnSelect: func() {
				settingsRunBusy(h, st, "auto_start_method", func(h Host) {
					settingsNotifyResult(h, h.App().SetAutoStartMethod(m.value))
				})
			},
		})
	}
	h.ShowPicker(settingsCleanText(h.T("settings.auto_start_method.title")), options)
}

func settingsLogDate(name string) string {
	base := name
	if strings.HasSuffix(strings.ToLower(name), ".log") {
		base = name[:len(name)-4]
	}
	return strings.Replace(base, "_", " ", 1)
}

func settingsLogSize(n int64) string {
	switch {
	case n >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	case n >= 1024:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

type settingsBodyWriter struct {
	b   strings.Builder
	h   Host
	pal Palette
}

func (w *settingsBodyWriter) section(key string) {
	fmt.Fprintf(&w.b, "%s%s[-:-:-]\n", w.pal.AccentBold(), Esc(settingsCleanText(w.h.T(key))))
}

func (w *settingsBodyWriter) row(titleKey, value string) {
	fmt.Fprintf(&w.b, "  %s%s[-:-:-]  %s\n", w.pal.Bold(), Esc(settingsCleanText(w.h.T(titleKey))), value)
}

func (w *settingsBodyWriter) kv(label, value string) {
	fmt.Fprintf(&w.b, "  %s%s[-:-:-]  %s\n", w.pal.MutedTag(), Esc(label), value)
}

func (w *settingsBodyWriter) mutedText(text string) {
	fmt.Fprintf(&w.b, "  %s%s[-:-:-]\n", w.pal.MutedTag(), Esc(settingsCleanText(text)))
}

func (w *settingsBodyWriter) gap() { w.b.WriteString("\n") }

// settingsPoolIPListItems builds rows in backend stats order, matching each
// stat to its raw preferred_ips entry so #remarks are preserved.
func settingsPoolIPListItems(h Host, pal Palette, a *app.App, pool proxy.IPPoolConfig, selectedIPs map[string]bool) ([]ListRow, []string) {
	stats := a.GetIPPoolStats(pool.Name)
	rows := make([]ListRow, 0, len(stats))
	entries := make([]string, 0, len(stats))
	for _, st := range stats {
		if st == nil {
			continue
		}
		address := settingsIPAddress(st.IP)
		if address == "" {
			continue
		}
		rawEntry := address
		for _, pref := range pool.PreferredIPs {
			if settingsIPAddress(pref) == address {
				rawEntry = strings.TrimSpace(pref)
				break
			}
		}
		remark := settingsIPRemark(rawEntry)
		latency := settingsParseLatencyMs(st.Latency)
		selected := selectedIPs[settingsIPKey(pool.Name, rawEntry)]
		main := fmt.Sprintf("%2d. %s", len(rows)+1, Esc(address))
		if selected {
			main = pal.AccentTag() + Esc("* ") + "[-:-:-]" + main
		}
		parts := make([]string, 0, 3)
		if remark != "" {
			parts = append(parts, pal.MutedTag()+Esc(remark)+"[-:-:-]")
		}
		parts = append(parts, settingsLatencyBadge(pal, latency, st.Failures, st.Latency))
		if st.Failures > 0 {
			parts = append(parts, pal.BadTag()+Esc(settingsCleanText(h.T("settings.ip_pools.failures", map[string]any{"count": st.Failures})))+"[-:-:-]")
		}
		rows = append(rows, ListRow{Main: main, Secondary: strings.Join(parts, "  ")})
		entries = append(entries, rawEntry)
	}
	if len(rows) == 0 {
		rows = append(rows, ListRow{
			Main: pal.MutedTag() + Esc(settingsCleanText(h.T("settings.ip_pools.stats_empty"))) + "[-:-:-]",
		})
	}
	return rows, entries
}

func settingsHighlightedAddress(snap settingsSnapshot) string {
	if snap.highlightedIP < 0 || snap.highlightedIP >= len(snap.ipEntries) {
		return "-"
	}
	return settingsIPAddress(snap.ipEntries[snap.highlightedIP])
}

func renderSettingsPoolsBody(h Host, pal Palette, a *app.App, selectedPool string, selectedIPs, busy map[string]bool) string {
	w := &settingsBodyWriter{h: h, pal: pal}

	cfStats := a.GetCloudflareIPStats()
	w.section("rules.form.cf_pool")
	w.kv(settingsCleanText(h.T("settings.cf_pool.fetch_now"))+" / "+settingsCleanText(h.T("dns.test")),
		Esc(settingsCleanText(h.T("settings.ip_pool", map[string]any{"count": len(cfStats)}))))
	if busy["cf_fetch"] || busy["cf_test"] {
		w.mutedText(settingsCleanText(h.T("ech_form.probing")))
	}
	if len(cfStats) == 0 {
		w.mutedText(settingsCleanText(h.T("rules.form.no_domains")))
	}
	for _, st := range cfStats {
		if st == nil {
			continue
		}
		latency := settingsParseLatencyMs(st.Latency)
		w.kv(st.IP, settingsLatencyBadge(pal, latency, st.Failures, st.Latency))
	}
	w.gap()

	pools := a.GetIPPools()
	sel, hasSel := settingsSelectedPool(pools, selectedPool)
	w.section("settings.ip_pools.title")
	w.mutedText(settingsCleanText(h.T("settings.ip_pools.subtitle")))
	if len(pools) == 0 {
		w.mutedText(settingsCleanText(h.T("settings.ip_pools.empty")))
		return w.b.String()
	}
	selectedCount := 0
	for _, p := range pools {
		for _, entry := range settingsUniqueIPs(p.PreferredIPs) {
			if selectedIPs[settingsIPKey(p.Name, entry)] {
				selectedCount++
			}
		}
	}
	w.mutedText(settingsCleanText(h.T("settings.ip_pools.copy_selected")) + ": " +
		settingsCleanText(h.T("settings.ip_pools.ip_count", map[string]any{"count": selectedCount})))
	if hasSel {
		ips := settingsUniqueIPs(sel.PreferredIPs)
		fmt.Fprintf(&w.b, "%s%s[-:-:-]  %s%s[-:-:-]\n",
			pal.AccentBold(), Esc(sel.Name),
			pal.MutedTag(), Esc(settingsCleanText(h.T("settings.ip_pools.ip_count", map[string]any{"count": len(ips)}))))
		if sel.URL != "" {
			w.kv(settingsCleanText(h.T("settings.ip_pools.url_label")), Esc(sel.URL))
		} else {
			w.kv(settingsCleanText(h.T("settings.ip_pools.url_label")), pal.MutedTag()+"-[-:-:-]")
		}
		if len(a.GetIPPoolStats(sel.Name)) == 0 {
			w.mutedText(settingsCleanText(h.T("settings.ip_pools.stats_empty")))
		}
		if busy["test_pool"] {
			w.mutedText(settingsCleanText(h.T("settings.ip_pools.testing")))
		}
		w.gap()
	}
	return w.b.String()
}
