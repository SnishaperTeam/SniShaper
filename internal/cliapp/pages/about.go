package pages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rivo/tview"

	"snishaper/app"
)

const (
	aboutWebsiteURL    = "https://snishaperteam.dpdns.org"
	aboutGitHubURL     = "https://github.com/SnishaperTeam/SniShaper"
	aboutAdaptURL      = "https://github.com/SnishaperTeam/SniShaper/issues/195"
	aboutPlanURL       = "https://github.com/SnishaperTeam/SniShaper/blob/main/todo.md"
	aboutMatrixURL     = "https://matrix.to/#/!j7cXGinN6v1-6-FyjGKxAfoZrVjzQWRgrOmc3l6zxj4?via=matrix.org"
	aboutAfdianURL     = "https://afdian.com/a/Snishaper"
	aboutReleasesURL   = "https://github.com/SnishaperTeam/SniShaper/releases"
	aboutContribAPIURL = "https://api.github.com/repos/SnishaperTeam/SniShaper/contributors?per_page=100"
	aboutFallbackVer   = "1.29"
	aboutContribCache  = "about.contributors"
)

var aboutInstallErrorKeys = map[string]string{
	"dir_not_writable":        "about.dir_not_writable",
	"extract_failed":          "about.extract_failed",
	"bad_archive":             "about.bad_archive",
	"install_unknown_sources": "about.install_unknown_sources",
}

// aboutView is a consistent snapshot of the mutable closure state, read under
// the model mutex by Refresh. Widgets are never touched here.
type aboutView struct {
	checking      bool
	installing    bool
	downloading   string
	hasResult     bool
	result        app.CheckUpdateResult
	contributors  string
	restartPrompt bool
	version       string
	channel       string
}

type aboutModel struct {
	mu              sync.Mutex
	checking        bool
	installing      bool
	downloading     string
	hasResult       bool
	result          app.CheckUpdateResult
	restartPrompt   bool
	restartShown    bool
	contributors    string
	contribInFlight bool
	contribDone     bool
	version         string
	channel         string
	metaStarted     bool
	notices         []func(Host) string
}

func (m *aboutModel) notify(fn func(Host) string) {
	m.mu.Lock()
	m.notices = append(m.notices, fn)
	m.mu.Unlock()
}

func (m *aboutModel) drainNotices() []func(Host) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.notices
	m.notices = nil
	return out
}

func (m *aboutModel) view() aboutView {
	m.mu.Lock()
	defer m.mu.Unlock()
	return aboutView{
		checking:      m.checking,
		installing:    m.installing,
		downloading:   m.downloading,
		hasResult:     m.hasResult,
		result:        m.result,
		contributors:  m.contributors,
		restartPrompt: m.restartPrompt,
		version:       m.version,
		channel:       m.channel,
	}
}

// assets returns a copy of the last check result's assets under the lock.
func (m *aboutModel) assets() []app.ReleaseAsset {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]app.ReleaseAsset(nil), m.result.Assets...)
}

func (m *aboutModel) isChecking() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.checking
}

// takeRestartPrompt consumes the automatic restart modal once so dismissing
// it never makes it reappear.
func (m *aboutModel) takeRestartPrompt() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.restartPrompt && !m.restartShown {
		m.restartShown = true
		return true
	}
	return false
}

// ensureMeta reads GetAppVersion/GetReleaseChannel once on a background
// goroutine so Refresh never reads the manifest synchronously.
func (m *aboutModel) ensureMeta(h Host) {
	m.mu.Lock()
	if m.metaStarted {
		m.mu.Unlock()
		return
	}
	m.metaStarted = true
	m.mu.Unlock()
	go func() {
		var version, channel string
		if h != nil && h.App() != nil {
			version = h.App().GetAppVersion()
			channel = h.App().GetReleaseChannel()
		}
		m.mu.Lock()
		m.version = version
		m.channel = channel
		m.mu.Unlock()
		if h != nil {
			h.Refresh()
		}
	}()
}

func aboutVersionString(cached string) string {
	if strings.TrimSpace(cached) != "" {
		return cached
	}
	return aboutFallbackVer
}

func aboutChannelTag(p Palette, channel string) string {
	switch channel {
	case "alpha":
		return p.BadTag()
	case "beta":
		return p.WarnTag()
	case "rc":
		return p.AccentTag()
	default:
		return p.OKTag()
	}
}

func aboutChannelKey(channel string) string {
	switch channel {
	case "alpha":
		return "about.channel_alpha"
	case "beta":
		return "about.channel_beta"
	case "rc":
		return "about.channel_rc"
	default:
		return "about.channel_stable"
	}
}

func aboutKindKey(kind string) string {
	switch kind {
	case "zip":
		return "about.asset_zip"
	case "7z":
		return "about.asset_7z"
	case "apk":
		return "about.asset_apk"
	default:
		return "about.asset_exe"
	}
}

func aboutFmtSize(size int64) string {
	switch {
	case size <= 0:
		return "---"
	case size >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	case size >= 1024:
		return fmt.Sprintf("%.0f KB", float64(size)/1024)
	default:
		return fmt.Sprintf("%d B", size)
	}
}

func aboutErrorDesc(h Host, detail string) string {
	key := "about." + detail
	if detail == "" {
		key = "about.check_failed"
	}
	text := h.T(key)
	if text == key {
		return h.T("about.check_failed_desc")
	}
	return text
}

func aboutInstallErrorDesc(h Host, detail string) string {
	if key, ok := aboutInstallErrorKeys[detail]; ok {
		return h.T(key)
	}
	if key := "about." + detail; h.T(key) != key {
		return h.T(key)
	}
	return detail
}

func aboutContribCachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "snishaper", aboutContribCache), nil
}

func aboutLoadContributors() string {
	path, err := aboutContribCachePath()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func aboutSaveContributors(names string) {
	path, err := aboutContribCachePath()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return
	}
	_ = os.WriteFile(path, []byte(names), 0644)
}

type cardLink struct {
	titleKey  string
	descKey   string
	actionKey string
	url       string
}

// About mirrors frontend/src/pages/About.tsx: version/channel banner, pending
// and available update flows, description, three features, three community
// cards, contributor/maintainer/website/GitHub cards and footer.
func About(host Host) *Page {
	model := &aboutModel{contributors: "wuguo13842, Calvin1-tech, lzpls"}
	pal := Palette{}
	palReady := false
	var palMu sync.RWMutex

	var installPending func(Host)
	var checkUpdates func(Host)
	var downloadAsset func(Host, app.ReleaseAsset)

	installPending = func(h Host) {
		if h == nil || h.App() == nil {
			return
		}
		a := h.App()
		model.mu.Lock()
		if model.installing {
			model.mu.Unlock()
			return
		}
		model.installing = true
		model.mu.Unlock()
		h.Refresh()
		go func() {
			defer func() {
				model.mu.Lock()
				model.installing = false
				model.mu.Unlock()
				h.Refresh()
			}()
			pending := a.GetPendingUpdate()
			if pending == "" {
				return
			}
			err := a.InstallUpdateAsset(pending)
			isArchive := strings.HasSuffix(strings.ToLower(pending), ".zip") || strings.HasSuffix(strings.ToLower(pending), ".7z")
			if err == nil {
				model.mu.Lock()
				model.restartPrompt = false
				model.mu.Unlock()
				model.notify(func(h Host) string {
					if isArchive {
						return h.T("about.install_archive_started")
					}
					return h.T("about.install_started")
				})
			} else {
				msg := err.Error()
				model.notify(func(h Host) string {
					return h.T("about.install_failed") + ": " + Esc(aboutInstallErrorDesc(h, msg))
				})
			}
		}()
	}

	checkUpdates = func(h Host) {
		if h == nil || h.App() == nil {
			return
		}
		a := h.App()
		model.mu.Lock()
		if model.checking {
			model.mu.Unlock()
			return
		}
		model.checking = true
		model.mu.Unlock()
		h.Refresh()

		go func() {
			res := a.CheckUpdate()
			model.mu.Lock()
			model.result = res
			model.hasResult = true
			model.checking = false
			model.mu.Unlock()

			switch res.Message {
			case "update_available":
				model.notify(func(h Host) string {
					name := res.ReleaseName
					if name == "" {
						name = res.LatestVersion
					}
					return h.T("about.update_available") + ": " + Esc(name)
				})
			case "up_to_date":
				model.notify(func(h Host) string {
					return h.T("about.up_to_date") + ": " + h.T("about.up_to_date_desc", map[string]any{
						"version": aboutVersionString(model.view().version),
					})
				})
			case "dev_version":
				model.notify(func(h Host) string {
					return h.T("about.dev_version") + ": " + h.T("about.dev_version_desc", map[string]any{
						"version":       aboutVersionString(model.view().version),
						"latestVersion": res.LatestVersion,
					})
				})
			case "no_release_found":
				model.notify(func(h Host) string {
					return h.T("about.no_release_found") + ": " + h.T("about.no_release_found_desc")
				})
			default:
				model.notify(func(h Host) string {
					return h.T("about.check_failed") + ": " + aboutErrorDesc(h, res.ErrorDetail)
				})
			}
			h.Refresh()
		}()
	}

	downloadAsset = func(h Host, asset app.ReleaseAsset) {
		if h == nil || h.App() == nil {
			return
		}
		a := h.App()
		model.mu.Lock()
		if model.downloading != "" {
			model.mu.Unlock()
			return
		}
		model.downloading = asset.Name
		model.restartPrompt = false
		model.restartShown = false
		model.mu.Unlock()

		model.notify(func(h Host) string { return h.T("downloads.started") + ": " + Esc(asset.Name) })
		h.Refresh()

		go func() {
			res, err := a.DownloadUpdateAsset(asset.DownloadURL)
			model.mu.Lock()
			model.downloading = ""
			model.mu.Unlock()
			if err != nil {
				if errors.Is(err, context.Canceled) {
					model.notify(func(h Host) string {
						return h.T("downloads.cancelled") + ": " + Esc(asset.Name)
					})
				} else {
					msg := err.Error()
					model.notify(func(h Host) string {
						return h.T("about.download_failed") + ": " + Esc(aboutInstallErrorDesc(h, msg))
					})
				}
				h.Refresh()
				return
			}
			model.notify(func(h Host) string { return h.T("about.download_done") + ": " + Esc(asset.Name) })

			if asset.Kind == "zip" || asset.Kind == "7z" {
				model.mu.Lock()
				model.restartPrompt = true
				model.mu.Unlock()
			} else {
				localPath := res.LocalPath
				if localPath != "" {
					if err := a.InstallUpdateAsset(localPath); err != nil {
						msg := err.Error()
						model.notify(func(h Host) string {
							return h.T("about.install_failed") + ": " + Esc(aboutInstallErrorDesc(h, msg))
						})
					} else {
						model.notify(func(h Host) string { return h.T("about.install_started") })
					}
				}
			}
			h.Refresh()
		}()
	}

	community := []cardLink{
		{titleKey: "about.site_adaptation", descKey: "about.site_adaptation_desc", actionKey: "about.participate_now", url: aboutAdaptURL},
		{titleKey: "about.development_plan", descKey: "about.development_plan_desc", actionKey: "about.view_plan", url: aboutPlanURL},
		{titleKey: "about.matrix", descKey: "about.matrix_desc", actionKey: "about.join_group", url: aboutMatrixURL},
		{titleKey: "about.sponsor", descKey: "about.sponsor_desc", actionKey: "about.sponsor_action", url: aboutAfdianURL},
	}

	var assetList *tview.List

	// Four main buttons mirroring the WebView quick actions; the fifth is a
	// contextual Download / Cancel / Open GitHub button, the sixth closes the
	// update result like the modal close in the WebView.
	buttons := make([]*tview.Button, 6)
	for i := range buttons {
		buttons[i] = tview.NewButton("")
	}
	SetButtonLabel(buttons[0], label(host, "about.check_update"))
	SetButtonLabel(buttons[1], label(host, "about.website"))
	SetButtonLabel(buttons[2], label(host, "about.github"))
	SetButtonLabel(buttons[3], label(host, "about.matrix"))
	SetButtonLabel(buttons[4], label(host, "about.download"))
	SetButtonLabel(buttons[5], label(host, "common.close"))

	buttons[0].SetSelectedFunc(func() {
		if host != nil {
			checkOrInstall(host, model, checkUpdates, installPending)
		}
	})
	buttons[1].SetSelectedFunc(func() {
		if host != nil {
			go func() { host.OpenURL(aboutWebsiteURL); host.Refresh() }()
		}
	})
	buttons[2].SetSelectedFunc(func() {
		if host != nil {
			go func() { host.OpenURL(aboutGitHubURL); host.Refresh() }()
		}
	})
	buttons[3].SetSelectedFunc(func() {
		if host != nil {
			go func() { host.OpenURL(community[2].url); host.Refresh() }()
		}
	})
	buttons[4].SetSelectedFunc(func() {
		if host == nil {
			return
		}
		v := model.view()
		if v.downloading != "" {
			cancelDownload(host, v.downloading)
			return
		}
		if !v.hasResult || v.result.Message != "update_available" {
			return
		}
		assets := model.assets()
		if len(assets) == 0 {
			go func() { host.OpenURL(aboutReleasesURL); host.Refresh() }()
			return
		}
		idx := assetList.GetCurrentItem()
		if idx >= 0 && idx < len(assets) {
			downloadAsset(host, assets[idx])
		}
	})
	buttons[5].SetSelectedFunc(func() {
		if host == nil {
			return
		}
		model.mu.Lock()
		model.hasResult = false
		model.result = app.CheckUpdateResult{}
		model.mu.Unlock()
		host.Refresh()
	})

	body := tview.NewTextView().SetDynamicColors(true).SetScrollable(true).SetWrap(true)
	body.SetBorder(true).SetTitleAlign(tview.AlignLeft)

	assetList = tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	assetList.SetBorder(true).SetTitleAlign(tview.AlignLeft)

	communityList := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	communityList.SetBorder(true).SetTitle(" " + label(host, "about.community") + " ").SetTitleAlign(tview.AlignLeft)

	infoList := tview.NewList().ShowSecondaryText(true).SetHighlightFullLine(true).SetWrapAround(false)
	infoList.SetBorder(true).SetTitleAlign(tview.AlignLeft)

	footer := tview.NewTextView().SetDynamicColors(true).SetWrap(true)

	cards := tview.NewFlex()
	cards.AddItem(communityList, 0, 1, false)
	cards.AddItem(infoList, 0, 1, false)

	bar := tview.NewFlex()
	layoutBar := func(visible [6]bool) {
		bar.Clear()
		bar.AddItem(nil, 1, 0, false)
		for i := 0; i < len(buttons); i++ {
			if !visible[i] {
				continue
			}
			w := ButtonWidth(buttons[i].GetLabel()) + 2
			bar.AddItem(buttons[i], w, 0, true)
			bar.AddItem(nil, 1, 0, false)
		}
	}
	baseVisible := [6]bool{true, true, true, true, false, false}
	layoutBar(baseVisible)

	view := tview.NewFlex().SetDirection(tview.FlexRow)
	layoutView := func(showAssets bool) {
		view.Clear()
		view.AddItem(body, 0, 4, false)
		if showAssets {
			view.AddItem(assetList, 0, 3, false)
		}
		view.AddItem(cards, 0, 4, false)
		view.AddItem(bar, 1, 0, false)
		view.AddItem(footer, 2, 0, false)
	}
	layoutView(false)

	pageFocus := func(showAssets bool, visible [6]bool) []tview.Primitive {
		f := []tview.Primitive{body}
		if showAssets {
			f = append(f, assetList)
		}
		f = append(f, communityList, infoList)
		for i := 0; i < len(buttons); i++ {
			if visible[i] {
				f = append(f, buttons[i])
			}
		}
		return f
	}

	var page *Page
	lastBody := ""
	lastFooter := ""
	lastTitle := ""
	lastAssetTitle := ""
	lastCommunityTitle := ""
	lastShowAssets := false
	lastVisible := baseVisible
	lastLabels := [6]string{}
	lastEnabled := [6]bool{true, true, true, true, true, true}

	refresh := func(h Host) State {
		if h == nil {
			return State{Apply: func() {}}
		}
		a := h.App()
		model.ensureMeta(h)

		model.mu.Lock()
		startContrib := !model.contribDone && !model.contribInFlight && a != nil
		if startContrib {
			model.contribInFlight = true
		}
		model.mu.Unlock()
		if startContrib {
			go func(h Host) {
				done := false
				defer func() {
					model.mu.Lock()
					model.contribInFlight = false
					if done {
						model.contribDone = true
					}
					model.mu.Unlock()
				}()
				if cached := aboutLoadContributors(); cached != "" {
					model.mu.Lock()
					model.contributors = cached
					model.mu.Unlock()
					h.Refresh()
				}
				client := &http.Client{Timeout: 10 * time.Second}
				req, err := http.NewRequest(http.MethodGet, aboutContribAPIURL, nil)
				if err != nil {
					return
				}
				req.Header.Set("User-Agent", "SniShaper")
				resp, err := client.Do(req)
				if err != nil {
					return
				}
				defer func() { _ = resp.Body.Close() }()
				if resp.StatusCode != http.StatusOK {
					return
				}
				var list []struct {
					Login string `json:"login"`
					Type  string `json:"type"`
				}
				if json.NewDecoder(resp.Body).Decode(&list) != nil {
					return
				}
				names := make([]string, 0, len(list))
				for _, c := range list {
					if c.Type != "Bot" && c.Login != "" {
						names = append(names, c.Login)
					}
				}
				if len(names) > 0 {
					joined := strings.Join(names, ", ")
					aboutSaveContributors(joined)
					model.mu.Lock()
					model.contributors = joined
					model.mu.Unlock()
					done = true
					h.Refresh()
				}
			}(h)
		}

		v := model.view()
		palMu.RLock()
		p := pal
		ready := palReady
		palMu.RUnlock()
		if !ready {
			return State{Apply: func() {}}
		}

		version := aboutVersionString(v.version)
		channel := v.channel
		if strings.TrimSpace(channel) == "" {
			channel = "stable"
		}
		pending := ""
		if a != nil {
			pending = a.GetPendingUpdate()
		}

		hasUpdate := v.hasResult && v.result.Message == "update_available"
		showAssets := hasUpdate && len(v.result.Assets) > 0
		downloading := v.downloading != ""
		visible := baseVisible
		visible[4] = hasUpdate || downloading
		visible[5] = v.hasResult

		labels := [6]string{
			h.T("about.check_update"),
			h.T("about.website"),
			h.T("about.github"),
			h.T("about.matrix"),
			h.T("about.download"),
			h.T("common.close"),
		}
		if v.checking {
			labels[0] = h.T("about.checking")
		} else if v.installing {
			labels[0] = h.T("about.install_pending_update")
		} else if pending != "" {
			labels[0] = h.T("about.restart_to_update")
		}
		if downloading {
			labels[4] = h.T("downloads.cancel")
		} else if hasUpdate && !showAssets {
			labels[4] = h.T("about.open_github")
		}
		enabled := [6]bool{!v.checking && !v.installing, true, true, true, hasUpdate || downloading, true}

		var assetRows []ListRow
		if showAssets {
			for _, asset := range v.result.Assets {
				busy := v.downloading == asset.Name
				stateText := h.T("about.download")
				if busy {
					stateText = h.T("about.downloading")
				}
				secondary := Esc(h.T(aboutKindKey(asset.Kind))) + " | " +
					Esc(h.T("about.asset_size")) + ": " + Esc(aboutFmtSize(asset.Size)) + " | " +
					Esc(stateText)
				var onSelect func()
				if !busy {
					onSelect = func() { downloadAsset(h, asset) }
				}
				assetRows = append(assetRows, ListRow{Main: Esc(asset.Name), Secondary: secondary, Selected: onSelect})
			}
		}

		communityRows := make([]ListRow, 0, len(community))
		for _, c := range community {
			communityRows = append(communityRows, ListRow{
				Main:      Esc(h.T(c.titleKey)),
				Secondary: Esc(h.T(c.descKey)) + " | " + Esc(h.T(c.actionKey)),
				Selected:  func() { go func() { h.OpenURL(c.url); h.Refresh() }() },
			})
		}

		infoRows := []ListRow{
			{Main: Esc(h.T("about.contributors")), Secondary: Esc(v.contributors)},
			{Main: Esc(h.T("about.maintainers")), Secondary: "JetCPP Team, SniShaper Team"},
			{
				Main:      Esc(h.T("about.website")),
				Secondary: aboutWebsiteURL,
				Selected:  func() { go func() { h.OpenURL(aboutWebsiteURL); h.Refresh() }() },
			},
			{
				Main:      Esc(h.T("about.github")),
				Secondary: "SnishaperTeam/SniShaper",
				Selected:  func() { go func() { h.OpenURL(aboutGitHubURL); h.Refresh() }() },
			},
		}

		title := " " + h.T("about.title") + " "
		assetTitle := " " + h.T("about.choose_download") + " "
		communityTitle := " " + h.T("about.community") + " "

		var b strings.Builder
		fmt.Fprintf(&b, "  %sSniShaper[-:-:-]\n", p.AccentBold())
		fmt.Fprintf(&b, "  %s%s[-:-:-]\n\n", p.MutedTag(), Esc(h.T("about.title")))
		fmt.Fprintf(&b, "  %s%s[-:-:-]: %s%s[-:-:-]   %s%s[-:-:-]\n",
			p.Bold(), Esc(h.T("about.version")), p.AccentBold(), Esc(version),
			aboutChannelTag(p, channel), Esc(h.T(aboutChannelKey(channel))))
		if v.downloading != "" {
			fmt.Fprintf(&b, "  %s%s[-:-:-]: %s\n", p.AccentTag(), Esc(h.T("about.downloading")), Esc(v.downloading))
		}
		b.WriteString("\n")

		if v.hasResult {
			switch v.result.Message {
			case "update_available":
				name := v.result.ReleaseName
				if name == "" {
					name = v.result.LatestVersion
				}
				fmt.Fprintf(&b, "%s%s[-:-:-]  %s  (%s %s)\n",
					p.AccentBold(), Esc(h.T("about.update_available")), Esc(name),
					Esc(v.result.Channel), Esc(v.result.LatestVersion))
				if len(v.result.Assets) == 0 {
					fmt.Fprintf(&b, "  %s%s[-:-:-]  %s\n",
						p.WarnTag(), Esc(h.T("about.no_assets")), Esc(h.T("about.no_assets_desc")))
				}
				b.WriteString("\n")
			case "up_to_date":
				fmt.Fprintf(&b, "%s%s[-:-:-]  %s\n\n", p.OKTag(), Esc(h.T("about.up_to_date")),
					Esc(h.T("about.up_to_date_desc", map[string]any{"version": version})))
			case "dev_version":
				fmt.Fprintf(&b, "%s%s[-:-:-]  %s\n\n", p.AccentBold(), Esc(h.T("about.dev_version")),
					Esc(h.T("about.dev_version_desc", map[string]any{"version": version, "latestVersion": v.result.LatestVersion})))
			case "no_release_found":
				fmt.Fprintf(&b, "%s%s[-:-:-]  %s\n\n", p.WarnTag(), Esc(h.T("about.no_release_found")),
					Esc(h.T("about.no_release_found_desc")))
			default:
				fmt.Fprintf(&b, "%s%s[-:-:-]  %s\n\n", p.BadTag(), Esc(h.T("about.check_failed")),
					Esc(aboutErrorDesc(h, v.result.ErrorDetail)))
			}
		}

		fmt.Fprintf(&b, "%s\n\n", Esc(h.T("about.description")))
		fmt.Fprintf(&b, "%s%s[-:-:-]\n", p.AccentBold(), Esc(h.T("about.features")))
		features := [][2]string{
			{"about.feature_ech", "about.feature_ech_desc"},
			{"about.feature_fast", "about.feature_fast_desc"},
			{"about.feature_open", "about.feature_open_desc"},
		}
		for _, f := range features {
			fmt.Fprintf(&b, "  %s%s[-:-:-]\n    %s%s[-:-:-]\n", p.Bold(), Esc(h.T(f[0])), p.MutedTag(), Esc(h.T(f[1])))
		}
		bodyText := b.String()

		var f strings.Builder
		fmt.Fprintf(&f, "%s%s %s[-:-:-]\n", p.MutedTag(), Esc(h.T("about.copyleft")), Esc(h.T("about.rights_reserved")))
		fmt.Fprintf(&f, "%s%s %s[-:-:-]\n", p.MutedTag(), Esc(h.T("about.made_with")), Esc(h.T("about.by_community")))
		footerText := f.String()

		return State{
			Focus: pageFocus(showAssets, visible),
			Apply: func() {
				if title != lastTitle {
					lastTitle = title
					body.SetTitle(title)
				}
				if assetTitle != lastAssetTitle {
					lastAssetTitle = assetTitle
					assetList.SetTitle(assetTitle)
				}
				if communityTitle != lastCommunityTitle {
					lastCommunityTitle = communityTitle
					communityList.SetTitle(communityTitle)
				}
				if bodyText != lastBody {
					lastBody = bodyText
					row, col := body.GetScrollOffset()
					body.SetText(bodyText)
					body.ScrollTo(row, col)
				}
				if footerText != lastFooter {
					lastFooter = footerText
					footer.SetText(footerText)
				}
				SyncList(assetList, assetRows)
				SyncList(communityList, communityRows)
				SyncList(infoList, infoRows)

				changed := false
				for i, text := range labels {
					if text == lastLabels[i] {
						continue
					}
					lastLabels[i] = text
					SetButtonLabel(buttons[i], text)
					if visible[i] {
						changed = true
					}
				}
				themeChanged := false
				for i, ok := range enabled {
					if ok != lastEnabled[i] {
						lastEnabled[i] = ok
						SetButtonTheme(buttons[i], p, ok)
						themeChanged = true
					}
				}
				if changed || themeChanged || visible != lastVisible {
					lastVisible = visible
					layoutBar(visible)
				}
				if showAssets != lastShowAssets {
					lastShowAssets = showAssets
					layoutView(showAssets)
				}
				for _, fn := range model.drainNotices() {
					if s := fn(h); s != "" {
						h.Log(s)
					}
				}
				if model.takeRestartPrompt() {
					h.ShowPicker(h.T("about.download_done"), []Option{
						{
							Group:    h.T("about.restart_prompt_desc"),
							Label:    h.T("about.restart_now"),
							OnSelect: func() { installPending(h) },
						},
						{
							Label: h.T("about.restart_later"),
							OnSelect: func() {
								model.mu.Lock()
								model.restartPrompt = false
								model.mu.Unlock()
								h.Refresh()
							},
						},
					})
				}
			},
		}
	}

	page = &Page{
		Key:      "about",
		Title:    label(host, "about.title"),
		TitleKey: "sidebar.about",
		View:     view,
		Focus:    pageFocus(false, baseVisible),
		Refresh:  refresh,
		Theme: func(p Palette) {
			palMu.Lock()
			pal = p
			palReady = true
			palMu.Unlock()
			body.SetTextColor(p.Text).SetBackgroundColor(p.Panel)
			body.SetBorderColor(p.Border).SetTitleColor(p.Text)
			footer.SetTextColor(p.Text).SetBackgroundColor(p.Panel)
			view.SetBackgroundColor(p.Panel)
			cards.SetBackgroundColor(p.Panel)
			bar.SetBackgroundColor(p.Panel)
			for _, l := range []*tview.List{assetList, communityList, infoList} {
				l.SetMainTextColor(p.Text).
					SetSecondaryTextColor(p.Muted).
					SetSelectedTextColor(p.AccentText).
					SetSelectedBackgroundColor(p.Accent).
					SetBackgroundColor(p.Panel).
					SetBorderColor(p.Border).
					SetTitleColor(p.Text)
			}
			for i := range buttons {
				SetButtonTheme(buttons[i], p, lastEnabled[i])
			}
		},
	}
	return page
}

func cancelDownload(h Host, assetName string) {
	if h == nil || h.App() == nil {
		return
	}
	a := h.App()
	go func() {
		_ = a.CancelUpdateDownload(assetName)
		h.Refresh()
	}()
}

func checkOrInstall(h Host, model *aboutModel, checkUpdates func(Host), installPending func(Host)) {
	if h == nil || h.App() == nil {
		return
	}
	a := h.App()
	go func() {
		if model.isChecking() {
			return
		}
		if a.GetPendingUpdate() != "" {
			installPending(h)
			return
		}
		checkUpdates(h)
	}()
}
