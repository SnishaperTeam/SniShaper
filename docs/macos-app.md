# macOS 桌面应用（SniShaper.app）

SniShaper 在 macOS 上以完整的 **Wails WebView 桌面应用**交付：与 Windows / Linux 共用同一套 React 前端与 Go 后端，提供完整 WebView 界面、菜单栏托盘图标，并附带 headless `snishaper` CLI。

## 架构

```
SniShaper.app
├── Contents/MacOS/SniShaper                # Wails 桌面应用（WebView UI + 托盘）
├── Contents/Resources/bin/snishaper        # headless CLI（Go，代理引擎）
└── Contents/Info.plist
```

- GUI 进程内直接运行 Go 后端，所有功能（Dashboard、规则、订阅、DNS、Evolution、TUN、日志等）与 Windows / Linux 版本一致。
- 托盘图标提供显示主窗口、代理开关、系统代理开关与退出。
- 系统代理通过 `networksetup` 生效，TUN 依赖 utun；无管理员权限时相关操作可能触发授权弹窗。

## 构建

要求：macOS 13+、Xcode Command Line Tools（clang，Wails cgo 后端）、Go 1.27+、Node.js 24+。

```bash
# 一键打包（构建前端 + CLI + GUI，组装 .app 并 zip）
macos/scripts/bundle-app.sh

# 仅编译 GUI 二进制
./build.sh --ci --platform darwin --arch arm64 --type gui
```

产物：`build/bin/gui/Darwin/<arch>/SniShaper`、`build/bin/macos/SniShaper.app` 与 `SniShaper-macos-<arch>.zip`。

CI 在 Apple Silicon 原生 macOS runner 上构建并打包验证（`.github/workflows/build.yml` 的 `darwin` job，仅 arm64）。macOS x64（Intel）不再由 CI 构建和发布，仍可在 Intel Mac 上本地构建（`build.sh --platform darwin --arch x64 --type cli --type gui`）。

## 安装

1. 下载 `SniShaper-macos-<arch>.zip` 并解压。
2. 将 `SniShaper.app` 拖入 `/Applications`（或 `~/Applications`）。
3. 首次运行：**构建产物为 ad-hoc 签名、未公证**，Gatekeeper 会拦截。放行方式任选其一：
   - 在 `SniShaper.app` 上右键 →「打开」→ 确认（推荐，只放行这一个应用）；
   - 或系统设置 → 隐私与安全性 → 底部出现「已阻止…」→「仍要打开」。
4. 打开应用后显示完整 WebView 界面，菜单栏出现托盘图标。

## 升级

1. 退出应用（菜单栏托盘 → 退出）。
2. 用新版本 `SniShaper.app` 覆盖旧版本。
3. 重新打开应用。

配置与日志按可执行文件同级目录约定存放（与 CLI 单独使用时一致），升级**不删除**任何用户数据。

## 卸载

1. 退出应用。
2. 删除 `SniShaper.app`。
3. 手动关闭系统代理（若启用）：系统设置 → 网络 → 代理。
4. 可选：删除配置与日志目录（应用包同级目录下生成的 `config/`、`rules/`、`log/` 等）。

## 限制

- **ad-hoc 签名/未公证**：每次升级后需重新放行 Gatekeeper。
- **首次打开可能不显示授权提示**：系统代理通过 `networksetup` 生效，TUN 依赖 utun，均可能触发授权弹窗。
- macOS 应用内自动安装更新尚未实现，请下载新的 zip 覆盖安装。
- 平台支持细节见 [Platform.md](Platform.md)。
