package core

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"

	"github.com/SnishaperTeam/snishaper-core/certmanager"
	"github.com/SnishaperTeam/snishaper-core/cfpool"
	corelog "github.com/SnishaperTeam/snishaper-core/log"
	"github.com/SnishaperTeam/snishaper-core/netiface"
	"github.com/SnishaperTeam/snishaper-core/proxy"
	"github.com/SnishaperTeam/snishaper-core/singtun"
	"github.com/SnishaperTeam/snishaper-core/subscription"
	"snishaper/common"
)

// ProductName is the user-visible product name used when the core library
// needs a product identity (e.g. the subscription fetch User-Agent).
const ProductName = "SniShaper"

// tunDebugPrefix 是 core singtun 给 debug 级日志加的前缀。
// 前缀必须与 snishaper-core/singtun/logger.go 的 Handle 保持一致：
// debug 级写 "[sing-tun:debug] "，info 级写 "[sing-tun] "，warn/error 分别写
// "[sing-tun:warn] " 和 "[sing-tun:error] "。
const tunDebugPrefix = "[sing-tun:debug]"

// tunLogDebugEnabled 控制每连接级别的 TUN 详细日志，默认关闭。
// 这些日志在正常使用时每条 TCP 连接会打一到三行（TCP flow / CONNECT
// request / CONNECT response），每次 DNS 查询还会再打一行（fake-ip
// allocated），足以把有用的错误信息淹没在 5000 条环形缓冲里。
// 通过环境变量 SNISHAPER_TUN_DEBUG=1 打开。
//
// 之所以在 App 层过滤而不是改 core：snishaper-core 是共享库，它的
// logfHandler.Enabled 刻意对所有级别返回 true（logf 管道本身不过滤），
// 所以每连接日志的抑制逻辑由 SniShaper 在自己的边界上实施。
var tunLogDebugEnabled = os.Getenv("SNISHAPER_TUN_DEBUG") == "1"

// shouldEmitTunLog 判断一条 singtun 日志是否应当进入 App 日志管道。
// 只丢弃 debug 级（每连接）日志；info/warn/error 必须始终可见，否则隧道
// 出问题时就无从排查。
func shouldEmitTunLog(message string, debugEnabled bool) bool {
	if debugEnabled {
		return true
	}
	return !strings.HasPrefix(message, tunDebugPrefix)
}

// logBufPool provides reusable byte buffers for log formatting
// to reduce memory allocation and GC pressure in high-frequency logging.
var logBufPool = sync.Pool{
	New: func() interface{} {
		buf := make([]byte, 0, 256)
		return &buf
	},
}

type tunController interface {
	Start(cfg proxy.TUNConfig, proxyAddr string) error
	Stop() error
	Status() proxy.TUNStatus
	Shutdown() error
}

type tunPhase int

const (
	tunStopped tunPhase = iota
	tunStarting
	tunRunning
	tunStopping
	tunFailed
)

func (p tunPhase) String() string {
	switch p {
	case tunStarting:
		return "starting"
	case tunRunning:
		return "running"
	case tunStopping:
		return "stopping"
	case tunFailed:
		return "failed"
	default:
		return "stopped"
	}
}

var (
	isProcessElevatedFn = isProcessElevated
	verifyDataPlaneFn   = verifyTUNDataPlane
	tunConfigureFn      = func(r *coreRuntime, tunCfg proxy.TUNConfig) {
		r.proxyServer.SetTUNMode(true)
		r.ifaces.Invalidate()
		if binding, selErr := r.ifaces.Select(netiface.FamilyIPv4, tunCfg.InterfaceConfig(), r.appendLog); selErr == nil {
			r.appendLog("[core] TUN outbound interface: " + binding.Describe())
		}
	}
	tunProxyAddrFn = func(r *coreRuntime) (string, error) {
		if !r.proxyServer.IsRunning() {
			if err := r.startProxy(); err != nil {
				return "", fmt.Errorf("start proxy before TUN: %w", err)
			}
		}
		port := r.currentListenPort()
		if port == "" {
			return "", fmt.Errorf("proxy listen port is empty")
		}
		return net.JoinHostPort(common.LocalProxyHost(r.ruleManager.GetListenAddress()), port), nil
	}
)

type coreRuntime struct {
	mu                sync.RWMutex
	execPath          string
	execDir           string
	certPath          string
	ruleManager       *proxy.RuleManager
	subStore          *subscription.Store
	proxyServer       *proxy.ProxyServer
	tun               tunController
	certManager       *certmanager.CertManager
	logBuffer         *common.RingLogWriter
	logCaptureMu      sync.RWMutex
	logCaptureEnabled bool
	proxyOpMu         sync.Mutex
	tunOpMu           sync.Mutex
	shutdownOnce      sync.Once
	tunStateMu        sync.RWMutex
	tunState          tunPhase
	tunStartErr       string
	routeEventsMu     sync.Mutex
	routeEvents       []RouteEvent
	rulesWatchStop    func()
	// ifaces 网卡选择器实例；原包级缓存已随库化改为实例持有。
	ifaces *netiface.Selector
}

func (r *coreRuntime) phase() tunPhase {
	r.tunStateMu.RLock()
	defer r.tunStateMu.RUnlock()
	return r.tunState
}

func (r *coreRuntime) setPhase(p tunPhase, err error) {
	r.tunStateMu.Lock()
	defer r.tunStateMu.Unlock()
	r.tunState = p
	if err != nil {
		r.tunStartErr = strings.TrimSpace(err.Error())
		return
	}
	r.tunStartErr = ""
}

// beginStart reports whether the caller should perform the device start.
// A running or starting instance is idempotent; a stop in progress is an
// error, because starting during teardown would race the device release.
func (r *coreRuntime) beginStart() (bool, error) {
	r.tunStateMu.Lock()
	defer r.tunStateMu.Unlock()
	switch r.tunState {
	case tunRunning, tunStarting:
		return false, nil
	case tunStopping:
		return false, fmt.Errorf("TUN stop in progress")
	default:
		r.tunState = tunStarting
		r.tunStartErr = ""
		return true, nil
	}
}

func (r *coreRuntime) beginStop() bool {
	r.tunStateMu.Lock()
	defer r.tunStateMu.Unlock()
	switch r.tunState {
	case tunStopped, tunFailed:
		return false
	default:
		r.tunState = tunStopping
		r.tunStartErr = ""
		return true
	}
}

func newCoreRuntime() (*coreRuntime, error) {
	execPath, err := os.Executable()
	if err != nil {
		return nil, err
	}
	execDir := filepath.Dir(execPath)
	settingsPath := common.ConfigSettingsPath(execDir)
	rulesPath := common.ConfigRulesPath(execDir)

	ruleManager := proxy.NewRuleManager(settingsPath, rulesPath,
		proxy.WithLogger(corelog.Std), proxy.WithRouterDebug(os.Getenv("SNISHAPER_ROUTER_DEBUG") == "1"))
	if err := ruleManager.LoadConfig(); err != nil {
		return nil, err
	}

	// The core process serves the actual traffic, so it must honour the active
	// subscription exactly like the GUI does.
	subStore := subscription.NewStore(
		common.ConfigSubscriptionPath(execDir),
		nil,
		subscription.WithProductName(ProductName),
	)
	ruleManager.SetSubscriptionStore(subStore)

	port := ruleManager.GetListenPort()
	if port == "" {
		port = "8080"
	}

	r := &coreRuntime{
		execPath:    execPath,
		execDir:     execDir,
		certPath:    common.ConfigCertDir(execDir),
		ruleManager: ruleManager,
		subStore:    subStore,
		proxyServer: proxy.NewProxyServer(net.JoinHostPort(ruleManager.GetListenAddress(), port), proxy.WithLogger(corelog.Std)),
		ifaces:      netiface.NewSelector(),
		logBuffer:   common.NewRingLogWriter(5000),
	}
	// Initialize native TUN with DoH resolver
	// 日志经 appendTunLog 过滤：core 不过滤级别，每连接 debug 日志默认在这里丢弃。
	tunMgr := singtun.NewManager(r.proxyServer.GetDoHResolver(), r.appendTunLog)
	// TUN DNS honours OS hosts-file mappings when respect_system_hosts is on.
	tunMgr.SetHostsLookup(r.proxyServer.LookupSystemHosts)
	// TUN UDP traffic must be able to use the bound subscription node.
	tunMgr.SetUDPRelay(r.proxyServer)
	// TUN fake-ip UDP：按站点规则重写 QUIC Initial（CircumVolve QUIC rewrite）。
	// MatchQUICStrategies 每次调用都读当前规则，规则热加载自动生效；
	// 未命中重写策略的域名保持丢弃回退 TCP 的旧行为。
	tunMgr.SetQUICRewrite(r.ruleManager.MatchQUICStrategies)
	r.tun = tunMgr

	if err := r.start(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *coreRuntime) start() error {
	r.setupLogger()
	var err error
	r.certManager, err = certmanager.InitCertManager(r.certPath)
	if err != nil {
		r.appendLog("[core] Failed to init cert manager: " + err.Error())
	}
	r.proxyServer.SetRuleManager(r.ruleManager)
	r.proxyServer.SetSubscriptionDialer(r.subStore)
	r.proxyServer.SetCFRefreshCallback(r.refreshCloudflareIPPool)
	r.proxyServer.UpdateCloudflareIPPool(r.ruleManager.GetCloudflareConfig().PreferredIPs)
	r.syncNamedIPPools()
	r.proxyServer.SetCertGenerator(r.certManager)
	r.proxyServer.SetLogCallback(r.appendLog)
	r.ruleManager.InitAutoRouter(r.proxyServer.GetDoHResolver())

	r.ruleManager.SetRouteEventCallback(func(domain, mode string) {
		r.routeEventsMu.Lock()
		defer r.routeEventsMu.Unlock()
		r.routeEvents = append(r.routeEvents, RouteEvent{Domain: domain, Mode: mode})
		if len(r.routeEvents) > 200 {
			// Create new slice to release underlying array memory
			newSlice := make([]RouteEvent, 100)
			copy(newSlice, r.routeEvents[len(r.routeEvents)-100:])
			r.routeEvents = newSlice
		}
	})

	if stop, err := r.ruleManager.WatchRulesFile(func() {
		if err := r.reloadConfig(); err != nil {
			r.appendLog("[core] rules file changed but reload failed: " + err.Error())
			return
		}
		r.appendLog("[core] rules file changed, reloaded automatically")
	}); err != nil {
		r.appendLog("[core] rules file watch unavailable: " + err.Error())
	} else {
		r.rulesWatchStop = stop
	}

	r.appendLog("[core] runtime ready")
	return nil
}

func (r *coreRuntime) shutdown() {
	r.shutdownOnce.Do(func() {
		// StopTUN runs in its own goroutine and holds tunOpMu until the Wintun
		// device and gvisor stack are released. Wait for it before the terminal
		// Shutdown call, otherwise both paths close the same device.
		r.tunOpMu.Lock()
		defer r.tunOpMu.Unlock()

		if r.rulesWatchStop != nil {
			r.rulesWatchStop()
			r.rulesWatchStop = nil
		}
		if r.tun != nil {
			// 进程退出路径用 Shutdown：这是唯一允许终态关闭 Handler 的地方，
			// 可确保 TUN 停止后残留派发的连接也无法再生效。
			_ = r.tun.Shutdown()
		}
		if r.proxyServer != nil {
			_ = r.proxyServer.Stop()
		}
		r.appendLog("[core] runtime stopped")
	})
}

func (r *coreRuntime) reloadConfig() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.ruleManager.LoadConfig(); err != nil {
		return err
	}
	// subscriptions.json is written by the GUI process (activate / switch /
	// node selection). The file watcher only covers the rules file, so the
	// subscription store must be re-read here explicitly — otherwise the core
	// keeps routing with the stale subscription state forever.
	if r.subStore != nil {
		if err := r.subStore.Reload(); err != nil {
			r.appendLog("[core] subscription store reload failed: " + err.Error())
		}
		// SetSubscriptionStore re-applies the active subscription's rules on
		// the freshly loaded rule set (and releases stale WG dialers).
		r.ruleManager.SetSubscriptionStore(r.subStore)
	}
	port := r.ruleManager.GetListenPort()
	if port == "" {
		port = "8080"
	}
	if err := r.proxyServer.SetListenAddr(net.JoinHostPort(r.ruleManager.GetListenAddress(), port)); err != nil {
		return err
	}
	r.proxyServer.SetRuleManager(r.ruleManager)
	r.proxyServer.SetSubscriptionDialer(r.subStore)
	r.proxyServer.UpdateCloudflareIPPool(r.ruleManager.GetCloudflareConfig().PreferredIPs)
	r.syncNamedIPPools()
	r.proxyServer.SetCertGenerator(r.certManager)
	r.ruleManager.InitAutoRouter(r.proxyServer.GetDoHResolver())
	// nativeTUN doesn't need restart on config reload
	r.appendLog("[core] config reloaded")
	return nil
}

func (r *coreRuntime) refreshCloudflareIPPool() {
	cfg := r.ruleManager.GetCloudflareConfig()
	ips, err := cfpool.FetchCloudflareIPs(cfg.APIKey)
	if err != nil {
		r.appendLog("[Cloudflare] Failed to fetch preferred IPs: " + err.Error())
		return
	}
	if len(ips) == 0 {
		return
	}
	r.mu.Lock()
	if err := r.ruleManager.LoadConfig(); err != nil {
		r.mu.Unlock()
		r.appendLog("[Cloudflare] Failed to reload config before saving preferred IPs: " + err.Error())
		return
	}
	current := r.ruleManager.GetCloudflareConfig()
	current.PreferredIPs = ips
	if err := r.ruleManager.UpdateCloudflareConfig(current); err != nil {
		r.mu.Unlock()
		r.appendLog("[Cloudflare] Failed to save preferred IPs: " + err.Error())
		return
	}
	r.proxyServer.UpdateCloudflareIPPool(ips)
	r.proxyServer.SetCFPoolFetchTime(time.Now())
	r.ensureCFPoolStarted()
	r.mu.Unlock()
	r.appendLog(fmt.Sprintf("[Cloudflare] Refreshed %d preferred IPs", len(ips)))
}

func (r *coreRuntime) ensureCFPoolStarted() {
	if pool := r.proxyServer.GetCFPool(); pool != nil {
		pool.Start()
	}
}

// syncNamedIPPools keeps the core process's named IP pools aligned with the
// persisted pool config (issue #244). The GUI owns settings.json and asks the
// core to reload after pool edits/fetches; without this the rules reference
// pools that were never registered in the process actually serving traffic.
func (r *coreRuntime) syncNamedIPPools() {
	wanted := make(map[string]bool)
	for _, pc := range r.ruleManager.GetIPPoolsConfig() {
		name := strings.ToLower(strings.TrimSpace(pc.Name))
		if name == "" || name == "cloudflare" {
			continue
		}
		wanted[name] = true
		r.proxyServer.UpdateIPPool(name, pc.PreferredIPs)
	}
	for _, name := range r.proxyServer.IPPoolNames() {
		if !wanted[name] {
			r.proxyServer.RemoveIPPool(name)
		}
	}
}

func (r *coreRuntime) reloadCertificate() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	cm, err := certmanager.InitCertManager(r.certPath)
	if err != nil {
		return err
	}
	r.certManager = cm
	r.proxyServer.SetCertGenerator(r.certManager)
	r.proxyServer.ClearCertCache()
	r.appendLog("[core] certificate reloaded")
	return nil
}

func (r *coreRuntime) setupLogger() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	log.SetOutput(io.MultiWriter(r.logBuffer, os.Stdout))
}

func (r *coreRuntime) appendLog(message string) {
	if r.logBuffer == nil {
		r.logBuffer = common.NewRingLogWriter(500)
	}
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return
	}

	// Get buffer from pool to reduce allocation
	buf := logBufPool.Get().(*[]byte)
	*buf = (*buf)[:0] // Reset buffer

	// Write timestamp directly to buffer
	*buf = time.Now().AppendFormat(*buf, "2006/01/02 15:04:05.000000")
	*buf = append(*buf, ' ')
	*buf = append(*buf, trimmed...)
	if !strings.HasSuffix(trimmed, "\n") {
		*buf = append(*buf, '\n')
	}

	_, _ = r.logBuffer.Write(*buf)
	logBufPool.Put(buf) // Return to pool
}

// appendTunLog 是注入给 singtun 的日志回调。
// 它在 appendLog 之前做级别过滤：core 的 logf 管道对所有级别都放行，
// 每连接 debug 日志必须由 SniShaper 自己按 SNISHAPER_TUN_DEBUG 决定去留。
func (r *coreRuntime) appendTunLog(message string) {
	if !shouldEmitTunLog(message, tunLogDebugEnabled) {
		return
	}
	r.appendLog(message)
}

func (r *coreRuntime) isLogCaptureEnabled() bool {
	r.logCaptureMu.RLock()
	defer r.logCaptureMu.RUnlock()
	return r.logCaptureEnabled
}

func (r *coreRuntime) startLogCapture() {
	r.logCaptureMu.Lock()
	r.logCaptureEnabled = true
	r.logCaptureMu.Unlock()
	if r.logBuffer != nil {
		r.logBuffer.Clear()
	}
	r.appendLog("[core] log capture started")
}

func (r *coreRuntime) stopLogCapture() {
	r.appendLog("[core] log capture stopping")
	r.logCaptureMu.Lock()
	r.logCaptureEnabled = false
	r.logCaptureMu.Unlock()
}

func (r *coreRuntime) recentLogs(limit int) string {
	if r.logBuffer == nil {
		return ""
	}
	return strings.Join(r.logBuffer.Snapshot(limit), "\n")
}

func (r *coreRuntime) clearLogs() {
	if r.logBuffer != nil {
		r.logBuffer.Clear()
	}
	r.appendLog("[core] logs cleared")
}

func (r *coreRuntime) startProxy() error {
	r.proxyOpMu.Lock()
	defer r.proxyOpMu.Unlock()

	if r.proxyServer.IsRunning() {
		return nil
	}

	originalPort := r.getListenPort()
	if originalPort == 0 {
		originalPort = 8080
	}
	availablePort, err := proxy.EnsurePortAvailable(originalPort, []string{"snishaper", "usque"})
	if err != nil {
		availablePort = originalPort
	}
	if availablePort != originalPort {
		if err := r.setListenPort(availablePort); err != nil {
			return err
		}
	}
	if err := r.proxyServer.Start(); err != nil {
		return err
	}
	addr := r.proxyServer.GetListenAddr()
	if err := waitForListen(localDialAddr(addr), 2*time.Second); err != nil {
		_ = r.proxyServer.Stop()
		return fmt.Errorf("proxy started but not listening on %s: %w", addr, err)
	}
	r.appendLog("[core] proxy started")
	return nil
}

func (r *coreRuntime) stopProxy() error {
	r.proxyOpMu.Lock()
	defer r.proxyOpMu.Unlock()
	var errs []error
	if err := r.proxyServer.Stop(); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return errorsJoin(errs...)
	}
	r.appendLog("[core] proxy stopped")
	return nil
}

func (r *coreRuntime) startTUN() (err error) {
	// 串行化 start/stop：core_api 的 TUN 请求都在各自的 goroutine 里执行，
	// 没有互斥时连点会并发进入 singtun.Manager 的锁，表现为界面长时间无响应。
	r.tunOpMu.Lock()
	defer r.tunOpMu.Unlock()

	proceed, err := r.beginStart()
	if err != nil || !proceed {
		return err
	}
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("TUN start panic: %v", rec)
			r.appendLog("[core] TUN start panic: " + fmt.Sprint(rec))
			r.appendLog(string(debug.Stack()))
		}
		if err != nil {
			// Start may have allocated the device before failing, so always
			// attempt release. A second panic here must not mask the first.
			func() {
				defer func() {
					if rec := recover(); rec != nil {
						r.appendLog("[core] TUN start rollback panic: " + fmt.Sprint(rec))
					}
				}()
				if stopErr := r.tun.Stop(); stopErr != nil {
					r.appendLog("[core] TUN start rollback Stop failed: " + stopErr.Error())
				}
			}()
			r.proxyServer.SetTUNMode(false)
			r.ifaces.Invalidate()
			r.setPhase(tunFailed, err)
			return
		}
		r.setPhase(tunRunning, nil)
	}()

	if !isProcessElevatedFn() {
		return fmt.Errorf("TUN requires administrator privileges on Windows; please restart SniShaper as administrator")
	}
	if r.tun == nil {
		return fmt.Errorf("native TUN manager is not initialized")
	}
	proxyAddr, err := tunProxyAddrFn(r)
	if err != nil {
		return err
	}
	tunCfg := r.ruleManager.GetTUNConfig()
	r.appendLog("[core] startTUN: calling nativeTUN.Start with proxy=" + proxyAddr)
	if err = r.tun.Start(tunCfg, proxyAddr); err != nil {
		r.appendLog("[core] startTUN: nativeTUN.Start failed: " + err.Error())
		return err
	}
	r.appendLog("[core] native sing-tun started, status=" + fmt.Sprintf("%v", r.tun.Status().Running))
	// SetTUNMode 必须在 Start 成功之后：Start 失败时 TUN 并不存在，
	// 此时打开 TUN 模式会让所有出站连接去找一张并不存在的网卡。
	tunConfigureFn(r, tunCfg)
	// TUN 数据面自检：通过 TUN 发送 DNS 查询，验证 gvisor 栈正常工作。
	// 解决 gvisor 数据面静默失效时（网卡存在但流量不通）无任何错误日志的问题。
	if err := verifyDataPlaneFn(singtun.TUNGateway4(), 2*time.Second); err != nil {
		r.appendLog("[error] TUN data plane check failed: " + err.Error())
	} else {
		r.appendLog("[core] TUN data plane check passed")
	}
	return nil
}

// verifyTUNDataPlane 通过 TUN 接口发送 DNS 查询（绑定 TUN 自身地址作为源），
// 验证 gvisor 数据面是否正常。查询会被 gvisor 劫持并由 Handler 返回 fake-ip 响应。
func verifyTUNDataPlane(tunIP string, timeout time.Duration) error {
	msg := new(dns.Msg)
	msg.Id = dns.Id()
	msg.RecursionDesired = true
	msg.Question = []dns.Question{{Name: "example.com.", Qtype: dns.TypeA, Qclass: dns.ClassINET}}
	query, err := msg.Pack()
	if err != nil {
		return err
	}

	laddr, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(tunIP, "0"))
	if err != nil {
		return err
	}
	conn, err := net.DialUDP("udp4", laddr, &net.UDPAddr{IP: net.ParseIP("1.1.1.1"), Port: 53})
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.Write(query); err != nil {
		return err
	}

	deadline := time.Now().Add(timeout)
	buf := make([]byte, 512)
	for time.Now().Before(deadline) {
		conn.SetReadDeadline(deadline)
		n, err := conn.Read(buf)
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				break
			}
			return err
		}
		resp := new(dns.Msg)
		if err := resp.Unpack(buf[:n]); err != nil || resp.Id != msg.Id {
			continue
		}
		return nil
	}
	return fmt.Errorf("no DNS response through TUN within %v (data plane may be down)", timeout)
}

func (r *coreRuntime) stopTUN() (err error) {
	// 与 startTUN 共用一把锁，保证同一时刻只有一个 TUN 生命周期操作在跑。
	r.tunOpMu.Lock()
	defer r.tunOpMu.Unlock()

	if !r.beginStop() {
		return nil
	}
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("TUN stop panic: %v", rec)
			r.appendLog("[core] TUN stop panic: " + fmt.Sprint(rec))
			r.appendLog(string(debug.Stack()))
		}
		// 无论 Stop 成功、失败还是 panic，都必须退出 TUN 模式并作废旧网卡索引：
		// 否则出站 socket 不再绑物理网卡，而设备/默认路由仍在，形成自激回环。
		r.proxyServer.SetTUNMode(false)
		r.ifaces.Invalidate()
		if err != nil {
			r.setPhase(tunFailed, err)
			return
		}
		r.setPhase(tunStopped, nil)
	}()

	if r.tun == nil {
		return fmt.Errorf("native TUN manager is not initialized")
	}
	// 顺序要求：必须先停 TUN 再退出 TUN 模式。
	if err = r.tun.Stop(); err != nil {
		return err
	}
	r.appendLog("[core] native sing-tun stopped")
	return nil
}

func (r *coreRuntime) getTUNStatus() proxy.TUNStatus {
	var status proxy.TUNStatus
	if r.tun != nil {
		status = r.tun.Status()
	} else {
		status = proxy.TUNStatus{
			Supported: false,
			Enabled:   false,
			Running:   false,
			Message:   "Native TUN is not initialized",
		}
	}

	r.tunStateMu.RLock()
	phase := r.tunState
	startErr := strings.TrimSpace(r.tunStartErr)
	r.tunStateMu.RUnlock()

	if status.Running {
		status.Enabled = true
		return status
	}
	status.Enabled = false
	if phase == tunStarting {
		return status
	}
	if startErr != "" {
		status.Message = startErr
	}
	return status
}

func (r *coreRuntime) getListenPort() int {
	addr := r.proxyServer.GetListenAddr()
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	port, _ := strconv.Atoi(portStr)
	return port
}

func (r *coreRuntime) currentListenPort() string {
	addr := strings.TrimSpace(r.proxyServer.GetListenAddr())
	if addr != "" {
		if _, port, err := net.SplitHostPort(addr); err == nil && strings.TrimSpace(port) != "" {
			return strings.TrimSpace(port)
		}
	}
	return strings.TrimSpace(r.ruleManager.GetListenPort())
}

func (r *coreRuntime) setListenPort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid port number: %d", port)
	}
	addr := net.JoinHostPort(r.ruleManager.GetListenAddress(), fmt.Sprintf("%d", port))
	if err := r.proxyServer.SetListenAddr(addr); err != nil {
		return err
	}
	r.ruleManager.SetListenPort(fmt.Sprintf("%d", port))
	return r.ruleManager.SaveConfig()
}

// localDialAddr converts a proxy listen address into one a local client can
// dial: wildcard binds ("0.0.0.0", "::") are not dial targets and map to
// 127.0.0.1.
func localDialAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return net.JoinHostPort(common.LocalProxyHost(host), port)
}

func waitForListen(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		lastErr = err
		time.Sleep(20 * time.Millisecond)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("timeout")
	}
	return lastErr
}

func errorsJoin(errs ...error) error {
	var filtered []error
	for _, err := range errs {
		if err != nil {
			filtered = append(filtered, err)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	if len(filtered) == 1 {
		return filtered[0]
	}
	msgs := make([]string, 0, len(filtered))
	for _, err := range filtered {
		msgs = append(msgs, err.Error())
	}
	return errors.New(strings.Join(msgs, "; "))
}

func (r *coreRuntime) popRouteEvents() []RouteEvent {
	r.routeEventsMu.Lock()
	defer r.routeEventsMu.Unlock()
	if len(r.routeEvents) == 0 {
		return nil
	}
	events := r.routeEvents
	r.routeEvents = nil
	return events
}
