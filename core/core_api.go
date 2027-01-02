package core

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/rpc"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/SnishaperTeam/snishaper-core/proxy"
	"snishaper/common"
)

// coreRPCAddrDefault is the default loopback address of the core RPC service.
//
// The port is fixed so that a second instance of the app (and the autostart /
// tray helpers) can locate the already-running core instead of spawning a
// competing one.
//
// Override it with SNISHAPER_CORE_RPC_ADDR to run an isolated instance
// alongside a real one. This is not just about a busy port: EnsureRunning()
// deliberately shuts down a core it does not recognise as its own build (see
// ensureRunningWithElevation), so an isolated instance that shares this address
// would tear down the user's running proxy.
const coreRPCAddrDefault = "127.0.0.1:18933"

// coreRPCAddress returns the core RPC address to bind/connect to.
//
// It is resolved on every call rather than cached in an init, because a
// development launcher needs to set SNISHAPER_CORE_RPC_ADDR from main(), which
// runs after package init. The value is read from the environment of the
// current process; a spawned core child inherits it.
func coreRPCAddress() string {
	if v := strings.TrimSpace(os.Getenv("SNISHAPER_CORE_RPC_ADDR")); v != "" {
		return v
	}
	return coreRPCAddrDefault
}

// coreRPCTokenPath returns the token file used to authenticate against the core
// listening on the current RPC address.
//
// The default listener is a per-user singleton, but the GUI and the CLI are
// built into different directories (build/bin/gui/... and build/bin/cli/...).
// Keeping the token next to each executable made a CLI running from its own
// directory read no token at all, so Ping failed and every runtime command
// reported "service not running" even while the GUI's core was serving traffic.
// The shared user-level file fixes that. Instances on an overridden address
// (isolated development builds) keep an executable-local token so they do not
// overwrite the real instance's token.
func coreRPCTokenPath(execDir string) string {
	if coreRPCAddress() == coreRPCAddrDefault {
		return common.UserConfigPath("core_rpc_token")
	}
	return filepath.Join(execDir, "core_rpc_token")
}

const (
	// coreRPCHandshakeTimeout bounds how long either side waits for the
	// token announcement, so a rogue connection cannot hold a goroutine.
	coreRPCHandshakeTimeout = 5 * time.Second
	// maxRPCTokenLen caps the announced token length (one size byte is
	// already the hard limit at 255; this is a sanity bound).
	maxRPCTokenLen = 128
)

var (
	coreRPCToken string
	// coreTokenErr is set when the RPC token could not be generated from a
	// cryptographic source. A time-based fallback would be guessable while
	// guarding an elevated core, so core startup fails closed instead.
	coreTokenErr error
)

// tokenMatches 常数时间比较 RPC token：短路比较会把前缀匹配长度泄露给
// 能反复探测固定 RPC 端口的本地进程。
func tokenMatches(token string) bool {
	return subtle.ConstantTimeCompare([]byte(token), []byte(coreRPCToken)) == 1
}

func init() {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		coreTokenErr = fmt.Errorf("failed to generate core RPC token: %w", err)
		return
	}
	coreRPCToken = hex.EncodeToString(b)
}

type coreService struct {
	runtime *coreRuntime
	stop    func()
}

type EmptyArgs struct{}

type AuthArgs struct {
	Token string
}

type BoolReply struct {
	Value bool
}

type IntReply struct {
	Value int
}

type StringReply struct {
	Value string
}

type StatsReply struct {
	Down int64
	Up   int64
	Etc  int64
}

type CoreInfoReply struct {
	PID        int
	Executable string
	Elevated   bool
	ModTime    int64
}

type TUNStatusReply struct {
	Status proxy.TUNStatus
}

type SetModeArgs struct {
	Mode string
}

type ConnectionArgs struct {
	ID uint64
}

type ActiveConnectionsReply struct {
	Connections []proxy.ConnInfo
}

type LogsArgs struct {
	Limit int
}

func (s *coreService) Authenticate(args AuthArgs, reply *BoolReply) error {
	reply.Value = tokenMatches(args.Token)
	return nil
}

// Ping 要求 token 匹配：使"core 存活"判定按实例隔离——持有旧实例
// token 的客户端（如正在退出的 --serve）不会把复用固定端口的新 core
// 当成自己的 core，从而既不会误杀它，也不会因 ping 成功而永不退出。
func (s *coreService) Ping(args AuthArgs, reply *BoolReply) error {
	reply.Value = tokenMatches(args.Token)
	return nil
}

func (s *coreService) GetInfo(_ EmptyArgs, reply *CoreInfoReply) error {
	reply.PID = os.Getpid()
	reply.Executable = s.runtime.execPath
	reply.Elevated = isProcessElevated()

	info, err := os.Stat(s.runtime.execPath)
	if err == nil {
		reply.ModTime = info.ModTime().UnixNano()
	}
	return nil
}

func (s *coreService) ReloadConfig(_ EmptyArgs, _ *EmptyArgs) error {
	return s.runtime.reloadConfig()
}

func (s *coreService) ReloadCertificate(_ EmptyArgs, _ *EmptyArgs) error {
	return s.runtime.reloadCertificate()
}

// Shutdown 要求 token：否则任何本地进程都能经固定 RPC 端口杀掉 core，
// 且旧 --serve 退出流程会误杀刚接任固定端口的新 core。
func (s *coreService) Shutdown(args AuthArgs, _ *EmptyArgs) error {
	if !tokenMatches(args.Token) {
		return errors.New("shutdown rejected: invalid token")
	}
	// Teardown finishes before the RPC returns. The client uses a failed Ping
	// as the signal that the old core is gone, so a second core must not start
	// while the first one still owns the TUN device.
	if s.runtime != nil {
		s.runtime.shutdown()
	}
	if s.stop != nil {
		s.stop()
	}
	return nil
}

func (s *coreService) StartProxy(_ EmptyArgs, _ *EmptyArgs) error {
	return s.runtime.startProxy()
}

func (s *coreService) GetListenAddr(_ EmptyArgs, reply *StringReply) error {
	reply.Value = s.runtime.proxyServer.GetListenAddr()
	return nil
}

func (s *coreService) StopProxy(_ EmptyArgs, _ *EmptyArgs) error {
	return s.runtime.stopProxy()
}

func (s *coreService) IsProxyRunning(_ EmptyArgs, reply *BoolReply) error {
	reply.Value = s.runtime.proxyServer.IsRunning()
	return nil
}

func (s *coreService) GetStats(_ EmptyArgs, reply *StatsReply) error {
	reply.Down, reply.Up, reply.Etc = s.runtime.proxyServer.GetStats()
	return nil
}

func (s *coreService) StartTUN(_ EmptyArgs, _ *EmptyArgs) error {
	err := s.runtime.startTUN()
	if err != nil {
		s.runtime.appendLog("[core] StartTUN failed: " + err.Error())
	}
	return err
}

func (s *coreService) StopTUN(_ EmptyArgs, _ *EmptyArgs) error {
	err := s.runtime.stopTUN()
	if err != nil {
		s.runtime.appendLog("[core] StopTUN failed: " + err.Error())
	}
	return err
}

func (s *coreService) GetTUNStatus(_ EmptyArgs, reply *TUNStatusReply) error {
	reply.Status = s.runtime.getTUNStatus()
	return nil
}

func (s *coreService) StartLogCapture(_ EmptyArgs, _ *EmptyArgs) error {
	s.runtime.startLogCapture()
	return nil
}

func (s *coreService) StopLogCapture(_ EmptyArgs, _ *EmptyArgs) error {
	s.runtime.stopLogCapture()
	return nil
}

func (s *coreService) IsLogCaptureEnabled(_ EmptyArgs, reply *BoolReply) error {
	reply.Value = s.runtime.isLogCaptureEnabled()
	return nil
}

func (s *coreService) GetRecentLogs(args LogsArgs, reply *StringReply) error {
	reply.Value = s.runtime.recentLogs(args.Limit)
	return nil
}

func (s *coreService) ClearLogs(_ EmptyArgs, _ *EmptyArgs) error {
	s.runtime.clearLogs()
	return nil
}

func (s *coreService) GetRouteEvents(_ EmptyArgs, reply *RouteEventsReply) error {
	reply.Events = s.runtime.popRouteEvents()
	return nil
}

// GetActiveConnections 透传连接跟踪快照（有界注册表，见 core 的
// proxy.ActiveConnections）；供 GUI 的实时连接查看器轮询。
func (s *coreService) GetActiveConnections(_ EmptyArgs, reply *ActiveConnectionsReply) error {
	reply.Connections = s.runtime.proxyServer.ActiveConnections()
	if reply.Connections == nil {
		reply.Connections = []proxy.ConnInfo{}
	}
	return nil
}

// CloseConnection 关闭指定 ID 的活动连接。入口的 verifyHandshake 已按
// token 隔离调用方，因此与其余 RPC 一样不会被本地无 token 进程驱动。
// 返回值表示是否找到并关闭了该连接。
func (s *coreService) CloseConnection(args ConnectionArgs, reply *BoolReply) error {
	reply.Value = s.runtime.proxyServer.CloseConnection(args.ID)
	return nil
}

func (s *coreService) SetProxyMode(args SetModeArgs, _ *EmptyArgs) error {
	return s.runtime.proxyServer.SetMode(args.Mode)
}

func (s *coreService) GetProxyMode(_ EmptyArgs, reply *StringReply) error {
	reply.Value = s.runtime.proxyServer.GetMode()
	return nil
}

// verifyHandshake reads the client's token announcement from a freshly
// accepted connection and reports whether it matches this core instance.
// It is called before ServeConn, so every RPC method — not just the ones
// that carry AuthArgs — is unreachable for local processes that did not
// read the token file. The core runs elevated, and the RPC port is fixed,
// so without this check any local process could drive TUN up/down, stop
// the proxy or wipe logs with admin rights.
func verifyHandshake(conn net.Conn) bool {
	_ = conn.SetReadDeadline(time.Now().Add(coreRPCHandshakeTimeout))
	var size [1]byte
	if _, err := io.ReadFull(conn, size[:]); err != nil {
		return false
	}
	if size[0] == 0 || int(size[0]) > maxRPCTokenLen {
		return false
	}
	buf := make([]byte, size[0])
	if _, err := io.ReadFull(conn, buf); err != nil {
		return false
	}
	_ = conn.SetReadDeadline(time.Time{})
	return tokenMatches(string(buf))
}

// GetListenPort exposes the port the core actually listens on. It can differ
// from settings.json when the configured port was occupied at start time, so
// clients must not compute it from their own copy of the config.
func (s *coreService) GetListenPort(_ EmptyArgs, reply *StringReply) error {
	reply.Value = s.runtime.currentListenPort()
	return nil
}

// RunCoreMain starts the core RPC server. Called from main when --core flag is present.
func RunCoreMain() error {
	if coreTokenErr != nil {
		return coreTokenErr
	}

	// The core hosts the proxy, and its stderr goes nowhere when the desktop app
	// spawned it, so a fatal error would be lost: write crash reports to a file.
	if execPath, err := os.Executable(); err == nil {
		if path := common.EnableCrashLog(filepath.Join(filepath.Dir(execPath), "log")); path != "" {
			fmt.Println("[core] Crash report file: " + path)
		}
	}

	runtime, err := newCoreRuntime()
	if err != nil {
		return err
	}
	defer runtime.shutdown()

	server := rpc.NewServer()
	var (
		stopOnce sync.Once
		listener net.Listener
	)
	stopFn := func() {
		stopOnce.Do(func() {
			if listener != nil {
				_ = listener.Close()
			}
		})
	}

	if err := server.RegisterName("Core", &coreService{runtime: runtime, stop: stopFn}); err != nil {
		return err
	}

	// Bind before publishing the token: a losing instance must never overwrite
	// or later delete the token of the instance that owns the RPC port.
	listener, err = net.Listen("tcp", coreRPCAddress())
	if err != nil {
		return err
	}
	defer listener.Close()

	// Write RPC token to the shared per-user config dir for the client to read
	// (or next to the executable for an isolated instance on an overridden
	// RPC address). Not the exe dir by default: the portable install keeps the
	// exe in a user-writable directory, where a non-elevated process could
	// read the token and then drive the elevated core.
	tokenPath := coreRPCTokenPath(runtime.execDir)
	if err := os.MkdirAll(filepath.Dir(tokenPath), 0700); err != nil {
		return fmt.Errorf("failed to prepare RPC token dir: %w", err)
	}
	if err := os.WriteFile(tokenPath, []byte(coreRPCToken), 0600); err != nil {
		return fmt.Errorf("failed to write RPC token: %w", err)
	}
	defer func() {
		// 仅当文件仍属于本实例时才删除：新实例可能已覆盖写入自己的
		// token，退出时不得删掉别人的。
		if data, err := os.ReadFile(tokenPath); err == nil && tokenMatches(strings.TrimSpace(string(data))) {
			_ = os.Remove(tokenPath)
		}
	}()
	for {
		conn, err := listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			if ne, ok := err.(net.Error); ok && (ne.Timeout() || ne.Temporary()) {
				runtime.appendLog(fmt.Sprintf("[core] rpc accept temporary error: %v", err))
				continue
			}
			runtime.appendLog(fmt.Sprintf("[core] rpc accept error: %v", err))
			continue
		}
		go func(conn net.Conn) {
			defer func() {
				if r := recover(); r != nil {
					runtime.appendLog(fmt.Sprintf("[core] rpc panic: %v\n%s", r, string(debug.Stack())))
				}
				_ = conn.Close()
			}()
			// Rejected handshakes are closed silently: logging per attempt
			// would hand a local flooder a disk-fill vector.
			if !verifyHandshake(conn) {
				return
			}
			if !peerProcessAllowed(conn) {
				return
			}
			server.ServeConn(conn)
		}(conn)
	}
}
