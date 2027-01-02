package app

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/SnishaperTeam/snishaper-core/certmanager"
	"github.com/SnishaperTeam/snishaper-core/evolution"
	corelog "github.com/SnishaperTeam/snishaper-core/log"
	"github.com/SnishaperTeam/snishaper-core/netiface"
	"github.com/SnishaperTeam/snishaper-core/proxy"
	"snishaper/common"
	"snishaper/core"
)

// UIAdapter is an optional event sink used by headless builds (the CLI /
// TUI) to receive app-level state events without a wails runtime. The
// desktop build ignores it entirely.
type UIAdapter interface {
	Emit(event string, payload interface{})
}

type App struct {
	// GUI-only UI references. Kept as `any` so the headless build (with the
	// `headless` build tag) never links the wails runtime; the GUI build
	// accesses them through the typed helpers in app_ui_wails.go.
	wailsApp          any // *application.App
	mainWindow        any // *application.WebviewWindow
	systemTray        any // *application.SystemTray
	trayMenuV3        any // *application.Menu
	proxyItemV3       any // *application.MenuItem
	systemProxyItemV3 any // *application.MenuItem

	// Headless-only event sink (set via SetUIAdapter in the CLI build).
	ui           UIAdapter
	cliMode      bool
	silentStdout bool

	proxyServer        *proxy.ProxyServer
	certManager        *certmanager.CertManager
	certManagerMu      sync.Mutex // 保护 certManager：GUI 绑定与启动钩子并发初始化
	ruleManager        *proxy.RuleManager
	settingsPath       string
	rulesPath          string
	evolutionTester    *evolution.Tester
	evolutionTesterMu  sync.Mutex
	certPath           string
	proxyMarkerPath    string
	logBuffer          *common.RingLogWriter
	logBufferMu        sync.Mutex
	logDir             string
	logFilePath        string
	logFile            *os.File
	logFileMu          sync.Mutex
	logCaptureMu       sync.RWMutex
	logCaptureEnabled  bool
	shouldQuit         atomic.Bool
	proxyOpMu          sync.Mutex // lock order: proxyOpMu → systemProxyOpMu (never reverse)
	systemProxyOpMu    sync.Mutex
	shutdownOnce       sync.Once
	wg                 sync.WaitGroup
	ctx                context.Context
	cancel             context.CancelFunc
	launchedAtStartup  bool
	autoProxyAtStartup bool
	recoveryReport     LeftoverSystemProxyReport
	// postUpdatePrevVersion 非空表示本次启动紧跟一次版本更新（.last_version
	// 标记与当前版本不同），由 GetPostUpdateVersion 暴露给前端提示用户
	// 从应用内手动更新规则。
	postUpdatePrevVersion string
	// startupMigrationReport 是启动加载配置时产生的迁移/校验报告，
	// 由 GetLastMigrationReport 暴露给前端展示（无内容时各列表为空）。
	startupMigrationReport proxy.MigrationReport
	core                   *core.CoreClient
	tunOps                 tunOperations
	// ifaces 用于 UI 侧网卡列举与配置变更后的缓存失效。
	ifaces              *netiface.Selector
	tunSysProxyMu       sync.Mutex // 保护 tunRestoreSysProxy：调用方与 StartTUN 异步 goroutine 并发访问
	tunRestoreSysProxy  bool
	pendingShow         bool
	pendingUpdateMu     sync.Mutex
	pendingUpdatePath   string
	pendingUpdateSHA    string // 待安装更新包校验通过的 SHA-256
	downloadConcurrency int
	downloadChunkSize   int64
	// activeDownloads 注册进行中的下载任务（key=资产文件名），供前端
	// 取消按钮按任务中断下载（右下角下载管理器）。
	activeDownloadsMu sync.Mutex
	activeDownloads   map[string]context.CancelFunc
	sourceRankMu      sync.Mutex
	sourceRankCache   map[string][]string
	sourceRankAt      map[string]time.Time
	rulesWatchMu      sync.Mutex
	rulesWatchStop    func()

	noticesMu      sync.Mutex
	noticesPayload *NoticesPayload
	noticesFetched time.Time
}

// ShouldQuit returns whether the app should quit.
func (a *App) ShouldQuit() bool { return a.shouldQuit.Load() }

// RunSafeAsync runs a function safely in a goroutine.
func (a *App) RunSafeAsync(taskName string, fn func()) { a.runSafeAsync(taskName, fn) }

type gatedLogWriter struct {
	app *App
}

func (g *gatedLogWriter) Write(p []byte) (n int, err error) {
	if g.app != nil {
		g.app.appendLog(string(p))
	}
	return len(p), nil
}

func (a *App) logWriter() *common.RingLogWriter {
	a.logBufferMu.Lock()
	defer a.logBufferMu.Unlock()
	if a.logBuffer == nil {
		a.logBuffer = common.NewRingLogWriter(500)
	}
	return a.logBuffer
}

func (a *App) hasLogFile() bool {
	a.logFileMu.Lock()
	defer a.logFileMu.Unlock()
	return a.logFile != nil
}

func (a *App) setupFileLogger() {
	_ = a.logWriter()
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	if a.silentStdout {
		log.SetOutput(&gatedLogWriter{app: a})
	} else {
		log.SetOutput(io.MultiWriter(&gatedLogWriter{app: a}, os.Stdout))
	}
	a.openLogFile()
	a.noteCrashLog()
	a.reportPreviousRun()
}

// openLogFile creates a new timestamped log file for this run in
// <execDir>/log/. One file per run: opened at startup, closed at shutdown.
func (a *App) openLogFile() {
	if a.logDir == "" {
		if ep, err := os.Executable(); err == nil {
			a.logDir = filepath.Join(filepath.Dir(ep), "log")
		} else {
			return
		}
	}
	if err := os.MkdirAll(a.logDir, 0755); err != nil {
		a.appendLog("[warn] Failed to create log dir: " + err.Error())
		return
	}
	name := time.Now().Format("2006-01-02_15-04-05") + ".log"
	f, err := os.OpenFile(filepath.Join(a.logDir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		a.appendLog("[warn] Failed to open log file: " + err.Error())
		return
	}
	a.logFileMu.Lock()
	a.logFile = f
	a.logFilePath = filepath.Join(a.logDir, name)
	a.logFileMu.Unlock()
	a.appendLog("[startup] Log file: " + a.logFilePath)
}

func (a *App) closeLogFile() {
	a.logFileMu.Lock()
	defer a.logFileMu.Unlock()
	if a.logFile != nil {
		_ = a.logFile.Close()
		a.logFile = nil
	}
}

func (a *App) writeLogFile(s string) {
	a.logFileMu.Lock()
	defer a.logFileMu.Unlock()
	if a.logFile != nil {
		_, _ = a.logFile.WriteString(s)
	}
}

// Hoisted so appendLog's hot path (every log line) does not recompile or
// re-lookup the pattern per call.
var logLinePrefixRe = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}`)

func (a *App) appendLog(message string) {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return
	}

	var formatted string
	if logLinePrefixRe.MatchString(trimmed) {
		formatted = trimmed
	} else {
		formatted = time.Now().Format("2006/01/02 15:04:05.000000") + " " + trimmed
	}

	a.logWriter().Write([]byte(formatted + "\n"))
	a.writeLogFile(formatted + "\n")
}

// startLogFileMirror continuously appends the core process's logs into the
// current log file, so the persisted log captures both app and core activity.
// ponytail: anchor-line dedup; safe while the core ring (5000 lines) still
// holds the last mirrored line between 2s polls.
func (a *App) startLogFileMirror() {
	a.runSafeAsync("core log file mirror", func() {
		anchor := ""
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
			}
			if a.core == nil || !a.hasLogFile() {
				continue
			}
			logs := strings.TrimSpace(a.core.GetRecentLogs(200))
			if logs == "" {
				continue
			}
			lines := strings.Split(logs, "\n")
			if anchor != "" {
				idx := -1
				for i, l := range lines {
					if strings.TrimSpace(l) == anchor {
						idx = i
					}
				}
				if idx >= 0 {
					lines = lines[idx+1:]
				}
			}
			if len(lines) == 0 {
				continue
			}
			anchor = strings.TrimSpace(lines[len(lines)-1])
			a.writeLogFile(strings.Join(lines, "\n") + "\n")
		}
	})
}

func (a *App) IsLogCaptureEnabled() bool {
	a.logCaptureMu.RLock()
	defer a.logCaptureMu.RUnlock()
	return a.logCaptureEnabled
}

func (a *App) StartLogCapture() error {
	a.logCaptureMu.Lock()
	a.logCaptureEnabled = true
	a.logCaptureMu.Unlock()
	if a.core != nil {
		_ = a.core.StartLogCapture()
	}
	a.appendLog("[action] StartLogCapture")
	return nil
}

func (a *App) StopLogCapture() error {
	a.logCaptureMu.Lock()
	a.logCaptureEnabled = false
	a.logCaptureMu.Unlock()
	if a.core != nil {
		_ = a.core.StopLogCapture()
	}
	return nil
}

// startupV3 performs the shared service startup sequence; the wails
// Service entry points (app_ui_wails.go) and the headless entry point
// (StartupCLI, app_headless.go) both delegate here.
func (a *App) startupV3() {
	a.setupFileLogger()
	log.Printf("[startup] SniShaper startup hook entered")
	a.appendLog("[startup] in-memory log channel ready")

	// Boot diagnostics: helps root-cause autostart failures (args missing,
	// wrong CWD, not elevated) without attaching a debugger.
	if execPath, err := os.Executable(); err == nil {
		cwd, _ := os.Getwd()
		a.appendLog(fmt.Sprintf("[startup] args=%v cwd=%q execDir=%q elevated=%v startupFlag=%v autoProxyFlag=%v autoEnableCfg=%v",
			os.Args, cwd, filepath.Dir(execPath), core.IsProcessElevated(),
			a.launchedAtStartup, a.autoProxyAtStartup, a.GetAutoEnableProxyOnAutoStart()))
	}

	if cm, cmErr := certmanager.InitCertManager(a.certPath, certmanager.WithLogger(
		corelog.Func(func(format string, args ...any) {
			msg := fmt.Sprintf(format, args...)
			a.appendLog(msg)
			log.Print(msg)
		}),
	)); cmErr != nil {
		a.appendLog("[startup] Failed to init cert manager: " + cmErr.Error())
	} else {
		a.setCertManager(cm)
		a.appendLog("[startup] Cert manager initialized: " + a.certPath)
	}

	if err := a.ruleManager.LoadConfig(); err != nil {
		a.appendLog("[startup] Failed to load config: " + err.Error())
	}
	if !a.cliMode {
		if err := a.syncAutoStartRegistration(); err != nil {
			a.appendLog("[startup] Auto-start sync check failed: " + err.Error())
		}
	}

	if a.core != nil {
		if err := a.core.EnsureRunning(); err != nil {
			a.appendLog("[startup] WARNING: Core service client start failed: " + err.Error())
		} else {
			a.appendLog("[startup] Core process synchronized successfully")
		}
	}

	// Recover network state a crashed previous instance may have left behind
	// (system proxy still pointing at a dead listener). Runs before the
	// auto-enable logic so a re-enable lands on top of a clean state.
	a.recoveryReport = a.recoverLeftoverSystemProxy()

	// Detect "first launch after an update" so the UI can prompt the user to
	// refresh rules from inside the app (updates never touch rules/settings).
	a.detectVersionChange()

	if a.ShouldAutoEnableProxyOnAutoStart() {
		a.appendLog("[startup] AutoStart: Auto-enabling proxy as configured")
		a.runSafeAsync("startup proxy sync", func() {
			a.autoEnableProxyAtStartup()
		})
	}

	if a.GetAutoUpdateRules() {
		a.appendLog("[startup] AutoUpdate: rules sync scheduled")
		a.runSafeAsync("startup rules update", func() {
			select {
			case <-time.After(autoRulesUpdateDelay):
			case <-a.ctx.Done():
				return
			}
			a.syncRemoteRules()
		})
	}

	// GFWList cache is refreshed on startup when missing or stale; failures keep
	// the bundled cache so auto-routing stays usable offline.
	a.runSafeAsync("startup gfwlist update", func() {
		select {
		case <-time.After(autoRulesUpdateDelay):
		case <-a.ctx.Done():
			return
		}
		a.refreshGFWListIfNeeded()
	})

	a.startIPv6Monitor()
	a.RefreshIPv6Check()
	a.startRouteEventsPoller()
	a.startLogFileMirror()
	a.serveInstanceListener()
	a.startRulesWatcher()
}

// autoEnableProxyAtStartup starts the proxy (and system proxy) with backoff
// retries so transient boot-time failures — network stack or Wintun driver not
// ready, port still held by a previous instance, core RPC race — don't leave
// autostart silently dead. Manual clicks work later because the system has settled.
// ponytail: 4 attempts @ 0/2s/4s/8s; make counts configurable if users ask.
func (a *App) autoEnableProxyAtStartup() {
	delays := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second}
	for attempt := 0; ; attempt++ {
		err := a.StartProxy()
		if err == nil {
			if a.GetAutoEnableSysProxyOnAutoStart() {
				if sysErr := a.EnableSystemProxy(); sysErr != nil {
					a.appendLog("[startup] AutoStart EnableSystemProxy failed: " + sysErr.Error())
				}
			} else {
				a.appendLog("[startup] AutoStart: system proxy left off by configuration")
			}
			a.appendLog(fmt.Sprintf("[startup] AutoStart proxy enabled (attempt %d)", attempt+1))
			return
		}
		a.appendLog(fmt.Sprintf("[startup] AutoStart StartProxy attempt %d failed: %v", attempt+1, err))
		if attempt >= len(delays) {
			a.appendLog("[startup] AutoStart proxy enable failed after all retries; proxy left off")
			if a.systemTray != nil {
				a.setTrayTooltip("SniShaper: 开机自启代理启动失败，请手动开启代理")
			}
			return
		}
		select {
		case <-time.After(delays[attempt]):
		case <-a.ctx.Done():
			return
		}
	}
}

// startRouteEventsPoller forwards route events from the core process to the
// frontend (app:route), since the core RPC only buffers them for polling.
// Each poll is a fresh RPC connection, so an idle proxy backs off: 500 ms
// while events keep arriving, growing to 4 s when there is nothing to fetch.
func (a *App) startRouteEventsPoller() {
	a.runSafeAsync("route events poller", func() {
		interval := 500 * time.Millisecond
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
			}
			if a.core == nil || !a.hasUI() {
				// No UI to deliver events to: back off too, and leave events
				// buffered instead of draining them for a missing consumer.
				if interval < 4*time.Second {
					interval *= 2
					if interval > 4*time.Second {
						interval = 4 * time.Second
					}
					ticker.Reset(interval)
				}
				continue
			}
			events := a.core.GetRouteEvents()
			if len(events) == 0 {
				// Empty (or the core is unreachable): poll less often. The
				// core buffers at most 200 events, so a 4 s idle interval
				// still drains everything long before the buffer turns over.
				if interval < 4*time.Second {
					interval *= 2
					ticker.Reset(interval)
				}
				continue
			}
			if interval != 500*time.Millisecond {
				interval = 500 * time.Millisecond
				ticker.Reset(interval)
			}
			for _, e := range events {
				a.invokeAsync(func() {
					if !a.hasUI() || a.ShouldQuit() {
						return
					}
					a.emitEvent("app:route", map[string]interface{}{
						"domain": e.Domain,
						"mode":   e.Mode,
					})
				})
			}
		}
	})
}

func (a *App) shutdown() {
	a.shutdownOnce.Do(a.shutdownResources)
}

func (a *App) shutdownResources() {
	a.appendLog("[shutdown] SniShaper shutdown hook entered")
	// All shutdown entry points (QuitApp, ServiceShutdown, ShutdownCLI) must
	// look shutting down to async callers: a StartProxy already waiting on
	// proxyOpMu must not start a fresh proxy after the teardown below.
	a.shouldQuit.Store(true)
	a.cancel()
	a.stopRulesWatcher()

	// Serialize teardown with StartProxy/StopProxy/restartProxy. An
	// autostart StartProxy that is already in flight must finish before we
	// stop the resources it started; one that arrives later waits here and
	// then bails out via ShouldQuit. Lock order is proxyOpMu →
	// systemProxyOpMu, which applySystemProxySync below respects.
	// Release before wg.Wait: tracked goroutines (e.g. the autostart retry
	// loop) take proxyOpMu themselves and would otherwise deadlock.
	a.proxyOpMu.Lock()

	var errs []string

	// 1. Stop TUN first (depends on core/proxy running)
	if a.core != nil {
		tunStatus := a.core.GetTUNStatus()
		if tunStatus.Running {
			a.appendLog("[shutdown] Stopping TUN...")
			if err := a.core.StopTUN(); err != nil {
				errs = append(errs, "StopTUN: "+err.Error())
			}
		}
	}

	// 2. Disable system proxy synchronously — only when it is the proxy this
	// app configured. A user's own or third-party proxy setting must survive
	// our exit (same rule as StopProxy and startup recovery).
	if a.IsManagedSystemProxy() {
		a.appendLog("[shutdown] Disabling system proxy...")
		if err := a.applySystemProxySync(false, 0, true); err != nil {
			errs = append(errs, "SystemProxy: "+err.Error())
		}
	}

	// 3. Stop proxy server
	if a.IsProxyRunning() {
		a.appendLog("[shutdown] Stopping proxy...")
		if err := a.proxyServer.Stop(); err != nil {
			errs = append(errs, "StopProxy: "+err.Error())
		}
	}

	// 4. Shut down core process
	if a.core != nil {
		a.appendLog("[shutdown] Shutting down core...")
		a.core.ShutdownIfRunning()
	}

	a.proxyOpMu.Unlock()

	if len(errs) > 0 {
		log.Printf("[shutdown] Shutdown completed with errors: %s", strings.Join(errs, "; "))
	} else {
		a.clearRunMarker()
		log.Printf("[shutdown] Shutdown completed cleanly")
	}

	a.wg.Wait()
	a.closeLogFile()
}

func (a *App) runSafeAsync(taskName string, fn func()) {
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[App] panic in async task %s: %v\n%s", taskName, r, string(debug.Stack()))
			}
		}()
		fn()
	}()
}

func (a *App) UpdateTrayMenu() {
	if a.systemTray == nil || a.trayMenuV3 == nil {
		return
	}

	running := a.IsProxyRunning()
	proxyLabel := "代理: 关"
	if running {
		proxyLabel = "代理: 开"
	}
	if a.proxyItemV3 != nil {
		a.updateTrayProxyItem(proxyLabel, running)
	}

	status := a.GetSystemProxyStatus()
	sysProxyLabel := "系统代理: 关"
	if status.Managed {
		sysProxyLabel = "系统代理: 开"
	}
	if a.systemProxyItemV3 != nil {
		a.updateTraySysProxyItem(sysProxyLabel)
	}
}

func (a *App) emitFrontendState() {
	if a.ShouldQuit() {
		return
	}
	a.UpdateTrayMenu()
	if !a.hasUI() {
		return
	}
	a.invokeAsync(func() {
		if !a.hasUI() || a.ShouldQuit() {
			return
		}
		tunStatus := a.GetTUNStatus()
		a.emitEvent("app:state_changed", map[string]interface{}{
			"proxyRunning":      a.IsProxyRunning(),
			"systemProxyActive": a.GetSystemProxyStatus().Managed,
			"proxyMode":         a.GetProxyMode(),
			"tunRunning":        tunStatus.Running,
			"tunMessage":        tunStatus.Message,
			"ipv6Available":     a.checkIPv6Available(),
		})
	})
}

// Struct declarations required by frontend / main package
type CAInstallStatus struct {
	Installed   bool   `json:"Installed"`
	Platform    string `json:"Platform"`
	CertPath    string `json:"CertPath"`
	InstallHelp string `json:"InstallHelp"`
}

type SystemProxyStatus struct {
	Enabled  bool   `json:"Enabled"`
	Managed  bool   `json:"Managed"`
	Server   string `json:"Server"`
	Override string `json:"Override"`
}

type ReleaseAsset struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	DownloadURL string `json:"download_url"`
	Kind        string `json:"kind"`
}

type DownloadResult struct {
	LocalPath string `json:"local_path"`
	Size      int64  `json:"size"`
}

type CheckUpdateResult struct {
	HasUpdate     bool           `json:"has_update"`
	LatestVersion string         `json:"latest_version"`
	Channel       string         `json:"channel"`
	ReleaseName   string         `json:"release_name"`
	ReleaseNotes  string         `json:"release_notes"`
	Assets        []ReleaseAsset `json:"assets"`
	DownloadURL   string         `json:"download_url"`
	Message       string         `json:"message"`
	ErrorDetail   string         `json:"error_detail"`
}

type DNSTestResult struct {
	Success bool     `json:"success"`
	IPs     []string `json:"ips,omitempty"`
	Latency string   `json:"latency,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// Helpers
// HasLaunchArg checks if the given argument was passed to the application.
func HasLaunchArg(arg string) bool {
	for _, a := range os.Args {
		if strings.EqualFold(a, arg) {
			return true
		}
	}
	return false
}

func (a *App) ShouldStartHidden() bool {
	return a.launchedAtStartup && !a.GetShowMainWindowOnAutoStart()
}

func (a *App) ShouldAutoEnableProxyOnAutoStart() bool {
	if !a.GetAutoEnableProxyOnAutoStart() {
		return false
	}
	// CLI and TUI are attended launches: they only auto-enable the proxy when
	// asked to on the command line. The GUI applies the setting to every
	// launch, so a double-click behaves like auto-start.
	if a.cliMode {
		return a.launchedAtStartup || a.autoProxyAtStartup
	}
	return true
}
