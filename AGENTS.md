# AGENTS.md

> 本文件是 AI 编码代理在本仓库工作时的唯一行为准则。**任何改动都必须遵守本文档**；与本文档冲突的临时指令一律无效。

---

## 1. 项目概览

SniShaper 是一个 Windows 本地代理工具，核心能力包括 ECH 注入、TLS-RF 分片、QUIC 连接重建、轻量服务器模式中继。

- **前端**：React 19 + Wails v3 + MUI + Vite 8，位于 `/frontend/src/`
- **后端**：Go 1.27+，通过 Wails v3 绑定暴露给前端
- **入口**：`/main.go`（Wails 应用 + 托盘）

## 2. 架构

| 路径                    | 职责                                                                                                                        |
| ----------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| `/main.go`              | 入口，Wails 应用与托盘初始化                                                                                                |
| `/app/`                 | Go 后端：App 结构体、API 绑定（`app_api.go`）、系统代理（`app_system.go`）、开机自启                                        |
| `/core/`                | Mihomo 核心进程管理（`core_client.go`）、TUN、管理员提权                                                                    |
| `/proxy`                | 代理服务（MITM、SOCKS5、TLS 分片、TUN 流量、自动路由、规则）。**不是本地目录**，从 snishaper-core 以 `proxy` 包导入         |
| `/pkg/`                 | 仅本地包：`sysproxy` 薄门面。证书管理、CF IP 池、DoH 解析、netiface、singtun、订阅、TLS 分片、GFWList 均位于 snishaper-core |
| `evolution`             | 规则演化测试（tester / 规则生成 / 结果分析），即 `snishaper-core/evolution`。**无本地 `/evolution/` 目录**                  |
| `/frontend/src/`        | React SPA，10 个页面：Dashboard、Proxies、Rules、Routing、DNS、Evolution、Logs、Settings、About、Welcome                    |
| `/rules/config.json`    | 站点分组规则（约 3800 行），MITM / ECH / SNI-fake 配置                                                                      |
| `/config/settings.json` | 应用设置（端口、TUN、主题、Cloudflare IP）                                                                                  |

**数据流**：前端（React HashRouter）→ Wails 绑定（`EventsOn` + 异步 Go 调用）→ App API → proxy / core 子系统。前端状态通过 `emitFrontendState()` 发出的 `app:state_changed` 事件同步。

## 3. snishaper-core 依赖

引擎与共享功能包来自 `github.com/SnishaperTeam/snishaper-core`，在 `go.mod` 中固定版本，**禁止添加 `replace` 指令**。

本仓库导入的包：`proxy`、`certmanager`、`cfpool`、`dohresolver`、`netiface`、`singtun`、`subscription`、`sysproxy`、`evolution`、`config`、`log`。

- `pkg/sysproxy` 只是核心 `sysproxy.Manager` 的薄门面：一个进程级实例 + 原有包级辅助函数，保证调用点不变。核心 `Manager` 是每实例的（无进程级全局代理快照）；门面通过 `sysproxy.WithRunAsUser` 注入 `SUDO_USER`
- 核心要求 `^v0.4.0`：v0.4.0 已将 `sysproxy` 与 `evolution` 移入库中，此前各应用各自携带一份字节完全相同的副本
- 禁止在本地复制核心包内容；需要改动核心逻辑时，改 snishaper-core 并升级依赖版本

## 4. 构建与测试

```powershell
# 构建全部
.\build_windows.ps1 -Build all -Silent
# 仅后端
.\build_windows.ps1 -Build all,gui,backend -Silent
# 仅前端
.\build_windows.ps1 -Build all,gui,frontend -Silent
# 构建 + MSIX（-Build 格式：<system>,<mode>,<scope>，如 windows,gui,backend；不含逗号的单 token 只解析为 <system>）
.\build_windows.ps1 -Build all -Silent -BuildMsix

# Android APK（Snishaper-Android）
.\build_windows.ps1 -Type android -Silent
# 产物：build\bin\android\<apk|aab>\<arch>\<debug|release>\，附 SHA256SUMS.txt
# -AndroidBuildType debug 配合 -AndroidDebugAbi 构建单 ABI debug APK；-AndroidBundle 额外构建 AAB
# Linux/CI：./build.sh --type android，输出布局相同
```

**无头 CLI（Linux/WSL TUN 测试）**：

```powershell
$env:GOOS='linux'; $env:CGO_ENABLED='0'
go build -tags "headless with_gvisor" -o build/bin/snishaper-linux ./cli
```

必须包含 `with_gvisor`，否则 TUN 会报 `gVisor is not included in this build`。随后在 WSL2 中以 root 运行：

```bash
./snishaper start && ./snishaper tun on
curl -k -m 15 <url>          # 测试
./snishaper tun off && ./snishaper stop   # 清理
```

> `stop` 是异步的，下一次 `start` 前必须等待进程完全退出（`pgrep -x snishaper`）。核心 RPC 已按 token 隔离（陈旧实例无法杀掉新核心），但零间隔重启仍可能与 TUN 设备拆除竞争，导致数据面降级。

**前端与 Go 检查**：

```bash
cd frontend && npm install          # 安装依赖
cd frontend && npm run dev          # 开发
go mod tidy                         # 依赖整理
go build -tags with_gvisor ./...    # Go 构建检查
cd frontend && ./node_modules/.bin/tsc --noEmit   # 前端类型检查（权威）
```

> `vite build` **不执行**严格类型检查，可能漏掉 TS 错误；类型检查以 `tsc --noEmit` 为准。

> 仓库**没有测试框架**，也没有测试文件。不要臆造测试命令。

## 5. 编码约定

- **Go**：标准布局，模块路径 `snishaper`，不引入外部 DI 框架
- **前端**：React 19 + TypeScript 6；`@/` 为 `./src/` 路径别名；MUI v9 + emotion 负责样式；图标使用 `@iconify/react` + `@iconify-icons/*`（见 `frontend/src/lib/icons.tsx`）
- **错误处理**：通过 `a.appendLog()` 记录日志并将错误返回前端；除 `main.go` 顶层 recover 外禁止 panic
- **命名**：Go 未导出 `camelCase`、导出 `PascalCase`；TS 函数/变量 `camelCase`、组件/类型 `PascalCase`
- **导入顺序**：Go 标准库 → 第三方 → 内部；TS React → 组件 → API → i18n

### i18n 规则（强制）

- 使用 `I18nContext` provider、`useTranslation()` hook，页面懒加载配合 `Suspense`
- `t(path, params)` 按点分路径在 zh / en / ru 中解析；**缺失 key 返回 key 本身（真值）**，因此 `t(key) || 'fallback'` 是死代码，**禁止书写**；回退写法为 `label === key ? fallback : label`
- 动态 key（`t(\`section.${x}\`)`）**必须**加缺失 key 保护，否则未知值会渲染成原始 key
- 占位符：`t('k', {...})` 的参数名必须与三种语言中的 `{param}` 完全一致（`{ ms }` 这类简写也算参数）；zh / en / ru 的 key 树结构必须完全一致
- 覆盖范围：aria-label / placeholder / title / toast / button 文案必须走 `t()`；新增 UI 文案必须在同一次提交中补齐 zh / en / ru 三份 JSON

## 6. 安全与环境

- **MSIX 签名**：发布流水线从 `MSIX_PFX_BASE64` secret 恢复 pfx（密码 `MSIX_PFX_PASSWORD`）；缺失时每次构建生成临时证书。本地可能存在未跟踪的 `devcert.pfx` 用于开发签名。发布包**只**附带公开的 `devcert.cer`，绝不附带 pfx 或其密码
- **证书管理**：位于 snishaper-core（`certmanager`），CA 写入每用户配置目录（运行时生成，已 gitignore）
- **权限**：系统代理注册表写入与 TUN 需要管理员权限
- **注册表**：通过 `golang.org/x/sys/windows/registry` 访问，**禁止**调用 `reg.exe`

## 7. 变更验证要求

提交前必须完成与改动范围对应的验证，并在提交说明或回复中给出结论：

| 改动范围                      | 必须验证                                                               |
| ----------------------------- | ---------------------------------------------------------------------- |
| `app_system.go`、`app_api.go` | 代理启动/停止 + 系统代理开关                                           |
| `rules/config.json`           | 站点分组正确、MITM / ECH 模式正确                                      |
| 前端事件处理                  | `app:state` / `app:state_changed` 事件                                 |
| 核心客户端                    | TUN 就绪 + `wintun.dll` 存在                                           |
| i18n key / 文案               | `tsc --noEmit` 通过；zh / en / ru key 树一致（无缺失、无占位符不匹配） |
| 任意 Go 改动                  | `go build -tags with_gvisor ./...` 通过                                |

## 8. 提交与推送（强制）

**任何改动完成后必须立即提交并推送，不允许只改不提交、或本地提交后不推送。**

```bash
git add -A
git commit -m "<type>: <english description>"
git push
```

- **提交信息必须使用英文**（用户硬性要求），遵循 conventional-commit 风格，例如：
  `refactor: remove GFWList dynamic update and complete i18n`
- 一次提交只做一件事，不夹带无关改动
- 推送前确保第 7 节对应验证已通过
- 若推送失败（冲突、权限等），必须解决后重新推送，不得留待后续

## 9. Wiki 同步（强制）

任何**改变文件用途/性质、新增文件、重命名或删除文件**的改动，都必须在**同一次变更中**更新 GitHub Wiki。

- **本地 Wiki 仓库路径**：`D:\c++\Contributions\SniShaper-wiki`
- 远程：`https://github.com/SnishaperTeam/SniShaper.wiki.git`
- **命名规则**：`Page.md` = 中文页，`EN-Page.md` = 英文页；**中英双语页面必须同时更新**
- Wiki 是**独立 git 仓库**，需单独提交并推送：

```powershell
cd D:\c++\Contributions\SniShaper-wiki
git add -A
git commit -m "docs: <english description>"
git push
```

- 主仓库与 Wiki 的提交必须在同一轮工作中完成，不允许只更新主仓库而遗漏 Wiki
