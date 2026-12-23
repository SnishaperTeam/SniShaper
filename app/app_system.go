package app

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"snishaper/common"
	"snishaper/pkg/sysproxy"
)

// localProxyServer returns the host:port local consumers (system proxy, TUN,
// diagnostics) should use to reach the proxy: a wildcard listen address is
// not a dialable target, so it maps to 127.0.0.1.
func (a *App) localProxyServer(port int) string {
	return net.JoinHostPort(common.LocalProxyHost(a.GetListenAddress()), strconv.Itoa(port))
}

func (a *App) isManagedSystemProxy(status SystemProxyStatus) bool {
	if !status.Enabled {
		return false
	}
	expected := a.localProxyServer(a.GetListenPort())
	if strings.EqualFold(strings.TrimSpace(status.Server), expected) {
		return true
	}

	data, err := os.ReadFile(a.proxyMarkerPath)
	if err != nil {
		return false
	}
	var marker map[string]interface{}
	if err := json.Unmarshal(data, &marker); err != nil {
		return false
	}
	if v, ok := marker["expected_server"]; ok {
		if s, ok := v.(string); ok && strings.EqualFold(strings.TrimSpace(status.Server), s) {
			return true
		}
	}
	return false
}

// IsManagedSystemProxy reports whether the system proxy currently in effect is
// the one this app configured, so callers can safely change it back.
func (a *App) IsManagedSystemProxy() bool {
	return a.GetSystemProxyStatus().Managed
}

func (a *App) saveManagedSystemProxyMarker(expected string) error {
	marker := map[string]interface{}{
		"expected_server": expected,
		"timestamp":       time.Now().Format(time.RFC3339),
	}
	data, err := json.Marshal(marker)
	if err != nil {
		return err
	}
	dir := filepath.Dir(a.proxyMarkerPath)
	_ = os.MkdirAll(dir, 0755)
	return os.WriteFile(a.proxyMarkerPath, data, 0644)
}

func (a *App) clearManagedSystemProxyMarker() error {
	_ = os.Remove(a.proxyMarkerPath)
	return nil
}

func (a *App) applySystemProxy(enabled bool, port int) error {
	return a.applySystemProxySync(enabled, port, false)
}

// applySystemProxyLocked does the guard and the OS write as one critical
// section. Callers must hold systemProxyOpMu: releasing it between the check
// and the write lets two callers both pass a stale guard and fight over the
// OS setting (or the marker file).
func (a *App) applySystemProxyLocked(enabled bool, port int) error {
	// An async enable (autostart, TUN restore) can reach this point after
	// shutdown has cleared the OS setting. Disables must still run so
	// shutdown and StopProxy can clean up.
	if enabled && a.ShouldQuit() {
		return fmt.Errorf("application is shutting down")
	}
	status := a.GetSystemProxyStatus()
	expected := a.localProxyServer(port)

	if enabled {
		if status.Enabled && strings.EqualFold(strings.TrimSpace(status.Server), expected) {
			if err := a.saveManagedSystemProxyMarker(expected); err != nil {
				a.appendLog("[warn] Failed to save managed system proxy marker: " + err.Error())
			}
			a.appendLog("[action] EnableSystemProxy skipped: already enabled")
			return nil
		}
	} else {
		if !status.Enabled || !a.isManagedSystemProxy(status) {
			if err := a.clearManagedSystemProxyMarker(); err != nil {
				a.appendLog("[warn] Failed to clear managed system proxy marker: " + err.Error())
			}
			if !status.Enabled {
				a.appendLog("[action] DisableSystemProxy skipped: already disabled")
			} else {
				a.appendLog("[action] DisableSystemProxy skipped: system proxy is not managed by SniShaper")
			}
			return nil
		}
	}

	a.appendLog(fmt.Sprintf("[action] %s system proxy...", map[bool]string{true: "Enabling", false: "Disabling"}[enabled]))

	var err error
	if enabled {
		err = sysproxyEnableFn(true, expected)
	} else if a.IsManagedSystemProxy() {
		// Re-check ownership under the same lock: a foreign proxy installed
		// between the guard and the write must never be disabled by us.
		err = sysproxyDisableFn()
	}
	if err != nil {
		return err
	}
	if enabled {
		if err := a.saveManagedSystemProxyMarker(expected); err != nil {
			a.appendLog("[warn] Failed to save managed system proxy marker: " + err.Error())
		}
		a.appendLog(fmt.Sprintf("[action] EnableSystemProxy success: %s", expected))
	} else {
		if err := a.clearManagedSystemProxyMarker(); err != nil {
			a.appendLog("[warn] Failed to clear managed system proxy marker: " + err.Error())
		}
		a.appendLog("[action] DisableSystemProxy success")
	}
	return nil
}

func (a *App) applySystemProxySync(enabled bool, port int, sync bool) error {
	apply := func(mode string) error {
		a.systemProxyOpMu.Lock()
		err := a.applySystemProxyLocked(enabled, port)
		a.systemProxyOpMu.Unlock()
		if err != nil {
			a.appendLog("[error] " + mode + " ApplySystemProxy failed: " + err.Error())
		}
		a.UpdateTrayMenu()
		a.emitFrontendState()
		return err
	}

	if sync {
		return apply("Sync")
	}

	go func() {
		_ = apply("Async")
	}()
	return nil
}

func (a *App) EnableSystemProxy() error {
	a.appendLog("[action] EnableSystemProxy called")

	if a.GetTUNStatus().Running {
		a.appendLog("[warn] EnableSystemProxy blocked: TUN is running")
		return fmt.Errorf("TUN is running, disable TUN before enabling system proxy")
	}

	if !a.IsProxyRunning() {
		a.appendLog("[action] Proxy not running, starting proxy before enabling system proxy...")
		if err := a.StartProxy(); err != nil {
			a.appendLog("[error] EnableSystemProxy failed to auto-start proxy: " + err.Error())
			return err
		}
	}

	addr := a.proxyServer.GetListenAddr()
	var port int
	if host, portStr, err := net.SplitHostPort(addr); err == nil && host != "" {
		if p, err := strconv.Atoi(portStr); err == nil {
			port = p
		}
	}
	if port == 0 {
		port = 8080
	}
	if err := a.waitForProxyListen(a.localProxyServer(port), 500*time.Millisecond); err != nil {
		a.appendLog("[warn] EnableSystemProxy probe timeout (expected if already running): " + err.Error())
	}
	err := a.applySystemProxySync(true, port, true)
	if err != nil {
		a.appendLog("[error] EnableSystemProxy failed: " + err.Error())
		return err
	}
	a.appendLog(fmt.Sprintf("[action] EnableSystemProxy succeeded: %s", a.localProxyServer(port)))
	return nil
}

func (a *App) DisableSystemProxy() error {
	a.appendLog("[action] DisableSystemProxy called")
	err := a.applySystemProxySync(false, 0, true)
	if err != nil {
		a.appendLog("[error] DisableSystemProxy failed: " + err.Error())
		return err
	}
	a.appendLog("[action] DisableSystemProxy succeeded")
	return nil
}

// Platform seams for the regression tests: tests swap these package vars to
// simulate system proxy state without mutating the proxy settings of the
// machine the tests run on. Production code must call these, never the
// sysproxy package directly.
var (
	sysproxyStatusFn  = sysproxy.GetSystemProxyStatus
	sysproxyDisableFn = sysproxy.DisableSystemProxy
	sysproxyEnableFn  = sysproxy.SetSystemProxy
)

func (a *App) GetSystemProxyStatus() SystemProxyStatus {
	raw := sysproxyStatusFn()
	status := SystemProxyStatus{
		Enabled:  raw.Enabled,
		Server:   raw.Server,
		Override: raw.Override,
	}
	status.Managed = raw.Enabled && a.isManagedSystemProxy(status)
	return status
}

func (a *App) GetAutoStart() bool {
	return a.ruleManager.GetAutoStart()
}

func (a *App) SetAutoStart(enabled bool) error {
	a.appendLog(fmt.Sprintf("[action] SetAutoStart called: %v", enabled))
	err := a.ruleManager.SetAutoStart(enabled)
	if err != nil {
		a.appendLog(fmt.Sprintf("[error] SetAutoStart failed: %v", err))
		return err
	}
	if err := a.syncAutoStartRegistration(); err != nil {
		a.appendLog(fmt.Sprintf("[error] SetAutoStart register failed: %v", err))
		return err
	}
	a.UpdateTrayMenu()
	return nil
}

func (a *App) syncAutoStartRegistration() error {
	if !a.GetAutoStart() {
		return setAutoStartEnabled(false, a.GetAutoStartMethod(), "")
	}
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to resolve executable path")
	}
	command := buildAutoStartCommand(execPath, a.GetShowMainWindowOnAutoStart(), a.GetAutoEnableProxyOnAutoStart())
	return setAutoStartEnabled(true, a.GetAutoStartMethod(), command)
}

// GetAutoStartMethod returns the configured autostart mechanism: "task"
// (Task Scheduler, default), "service" (Windows service host) or
// "registry" (HKCU Run value).
func (a *App) GetAutoStartMethod() string {
	return a.ruleManager.GetAutoStartMethod()
}

// SetAutoStartMethod selects the autostart mechanism and re-registers the
// entry under the new method, removing the previous one.
func (a *App) SetAutoStartMethod(method string) error {
	a.appendLog(fmt.Sprintf("[action] SetAutoStartMethod called: %s", method))
	if err := a.ruleManager.SetAutoStartMethod(method); err != nil {
		a.appendLog(fmt.Sprintf("[error] SetAutoStartMethod failed: %v", err))
		return err
	}
	return a.syncAutoStartRegistration()
}

func (a *App) GetShowMainWindowOnAutoStart() bool {
	return a.ruleManager.GetShowMainWindowOnAutoStart()
}

func (a *App) SetShowMainWindowOnAutoStart(enabled bool) error {
	a.appendLog(fmt.Sprintf("[action] SetShowMainWindowOnAutoStart called: %v", enabled))
	if err := a.ruleManager.SetShowMainWindowOnAutoStart(enabled); err != nil {
		return err
	}
	// Keep the registry auto-start command in sync with this toggle
	return a.syncAutoStartRegistration()
}

func (a *App) GetAutoEnableProxyOnAutoStart() bool {
	return a.ruleManager.GetAutoEnableProxyOnAutoStart()
}

func (a *App) SetAutoEnableProxyOnAutoStart(enabled bool) error {
	a.appendLog(fmt.Sprintf("[action] SetAutoEnableProxyOnAutoStart called: %v", enabled))
	if err := a.ruleManager.SetAutoEnableProxyOnAutoStart(enabled); err != nil {
		return err
	}
	// Keep the registry auto-start command in sync with this toggle
	return a.syncAutoStartRegistration()
}

func (a *App) GetAutoEnableSysProxyOnAutoStart() bool {
	return a.ruleManager.GetAutoEnableSysProxyOnAutoStart()
}

func (a *App) SetAutoEnableSysProxyOnAutoStart(enabled bool) error {
	a.appendLog(fmt.Sprintf("[action] SetAutoEnableSysProxyOnAutoStart called: %v", enabled))
	return a.ruleManager.SetAutoEnableSysProxyOnAutoStart(enabled)
}

// ForceCleanup is a last-resort synchronous cleanup for crash/force-exit paths.
// It stops TUN, core, proxy, and the system proxy this app configured. A
// system proxy the app does not own (user's own or third-party) is left in
// place, matching shutdown(), StopProxy and startup recovery.
func (a *App) ForceCleanup() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[ForceCleanup] panic: %v", r)
		}
	}()
	a.systemProxyOpMu.Lock()
	defer a.systemProxyOpMu.Unlock()
	if a.core != nil {
		_ = a.core.StopTUN()
		a.core.ShutdownIfRunning()
	}
	if a.proxyServer != nil {
		_ = a.proxyServer.Stop()
	}
	if a.IsManagedSystemProxy() {
		if err := sysproxyDisableFn(); err != nil {
			log.Printf("[ForceCleanup] sysproxy disable: %v", err)
		}
	}
	a.closeLogFile()
}

func (a *App) GetCloseToTray() bool {
	return a.ruleManager.GetCloseToTray()
}

func (a *App) SetCloseToTray(enabled bool) error {
	a.appendLog(fmt.Sprintf("[action] SetCloseToTray: %v", enabled))
	return a.ruleManager.SetCloseToTray(enabled)
}

func (a *App) GetHibernateOnClose() bool {
	return a.ruleManager.GetHibernateOnClose()
}

func (a *App) SetHibernateOnClose(enabled bool) error {
	a.appendLog(fmt.Sprintf("[action] SetHibernateOnClose: %v", enabled))
	return a.ruleManager.SetHibernateOnClose(enabled)
}

func (a *App) WindowMinimise() {
	a.minimiseMainWindow()
}

func (a *App) WindowToggleMaximise() {
	a.toggleMaximiseMainWindow()
}

func (a *App) WindowClose() {
	a.QuitApp()
}

func (a *App) HandleWindowClose() {
	if !a.ShouldQuit() && a.hasMainWindow() {
		if a.GetHibernateOnClose() {
			a.HibernateMainWindow()
			return
		}
		if a.GetCloseToTray() {
			a.hideMainWindow()
			return
		}
	}
	a.QuitApp()
}
