package app

import (
	"os"
	"path/filepath"
	"strings"
)

// lastVersionMarker 记录上一次运行的版本，放在运行时 settings.json 同目录，
// 随用户数据一起在更新中保留，用来区分「更新后的首次启动」与普通启动。
const lastVersionMarker = ".last_version"

// detectVersionChange 在启动时记录当前版本，并在检测到上次运行的是不同
// 版本时记住旧版本号。更新流程（便携覆盖 / Inno 安装器 / Linux 自更新）
// 一律不覆盖 config/settings.json 与 rules/config.json，因此规则需要由
// 用户在应用内手动（或自动）更新，前端据此弹出提示。
func (a *App) detectVersionChange() {
	a.postUpdatePrevVersion = ""
	if a.settingsPath == "" {
		return
	}
	marker := filepath.Join(filepath.Dir(a.settingsPath), lastVersionMarker)
	if raw, err := os.ReadFile(marker); err == nil {
		if prev := strings.TrimSpace(string(raw)); prev != "" && prev != VersionString() {
			a.postUpdatePrevVersion = prev
		}
	}
	_ = os.WriteFile(marker, []byte(VersionString()), 0o644)
}

// GetPostUpdateVersion 返回更新前的旧版本号；为空表示本次启动不是更新后
// 的首次启动（或全新安装），前端无需提示。
func (a *App) GetPostUpdateVersion() string {
	return a.postUpdatePrevVersion
}
