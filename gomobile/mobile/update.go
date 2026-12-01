package mobile

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// 桌面端 app/app_update.go 的 downloadSources 里除 smart/direct/custom 外的
// 镜像前缀。必须与桌面端和 frontend/src/pages/Settings.tsx 的列表保持一致。
var downloadSourcePrefixes = map[string]string{
	"down.mxw.qzz.io":      "https://down.mxw.qzz.io/",
	"gh-proxy.org":         "https://gh-proxy.org/",
	"v4.gh-proxy.org":      "https://v4.gh-proxy.org/",
	"v6.gh-proxy.org":      "https://v6.gh-proxy.org/",
	"cdn.gh-proxy.org":     "https://cdn.gh-proxy.org/",
	"axisnow.gh-proxy.org": "https://axisnow.gh-proxy.org/",
}

// defaultDownloadSource 与桌面端一致：从未手动选择过下载源时默认 smart。
const defaultDownloadSource = "smart"

func isValidDownloadSource(src string) bool {
	switch src {
	case "smart", "direct", "custom":
		return true
	}
	_, ok := downloadSourcePrefixes[src]
	return ok
}

// GetDownloadSource 返回配置的下载源。直读 settings.json 原始键，而不是
// RuleManager.GetDownloadSource()：snishaper-core 对未设置状态兜底返回
// down.mxw.qzz.io，会把「从未手动选择过」和「明确选择了它」混在一起；
// 这里未设置时返回 smart。
//
// 供两处使用：前端 Settings 页（Kotlin bridge 透传）与应用内 APK 更新器
// （按该设置决定下载镜像顺序）。
func (a *App) GetDownloadSource() (out string) {
	defer recoverString(&out)
	src := strings.ToLower(strings.TrimSpace(a.rawSettingString("download_source")))
	if src == "" {
		return defaultDownloadSource
	}
	if !isValidDownloadSource(src) {
		return defaultDownloadSource
	}
	return src
}

// SetDownloadSource 更新下载源设置（Settings 页绑定）。
func (a *App) SetDownloadSource(src string) (err error) {
	defer recoverError(&err)
	a.opMu.Lock()
	defer a.opMu.Unlock()
	rm, _, err := a.engineLocked()
	if err != nil {
		return err
	}
	src = strings.ToLower(strings.TrimSpace(src))
	if !isValidDownloadSource(src) {
		return fmt.Errorf("invalid download source: %s", src)
	}
	return rm.SetDownloadSource(src)
}

// GetCustomDownloadSource 返回自定义下载源前缀。
func (a *App) GetCustomDownloadSource() (out string) {
	defer recoverString(&out)
	return strings.TrimSpace(a.rawSettingString("custom_download_source"))
}

// SetCustomDownloadSource 更新自定义下载源前缀（Settings 页绑定）。
func (a *App) SetCustomDownloadSource(prefix string) (err error) {
	defer recoverError(&err)
	a.opMu.Lock()
	defer a.opMu.Unlock()
	rm, _, err := a.engineLocked()
	if err != nil {
		return err
	}
	return rm.SetCustomDownloadSource(strings.TrimSpace(prefix))
}

// rawSettingString 读取 settings.json 的一个顶层字符串键；文件缺失、损坏
// 或键不存在时返回 ""。与桌面端 app 包的同名助手语义一致。
func (a *App) rawSettingString(key string) string {
	raw, err := os.ReadFile(a.settingsPath)
	if err != nil {
		return ""
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ""
	}
	var value string
	if err := json.Unmarshal(doc[key], &value); err != nil {
		return ""
	}
	return value
}
