package app

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/SnishaperTeam/snishaper-core/proxy"

	"snishaper/pkg/sysproxy"
)

type fakeTunOps struct {
	mu           sync.Mutex
	running      bool
	startCalls   int
	stopCalls    int
	startErr     error
	startPanic   any
	startEntered chan struct{}
	startOnce    sync.Once
	startRelease chan struct{}
	stopEntered  chan struct{}
	stopOnce     sync.Once
	stopRelease  chan struct{}
	logCalls     int
}

func newFakeTunOps() *fakeTunOps {
	return &fakeTunOps{
		startEntered: make(chan struct{}),
		stopEntered:  make(chan struct{}),
	}
}

func (f *fakeTunOps) StartTUN() error {
	f.mu.Lock()
	f.startCalls++
	f.mu.Unlock()
	if f.startEntered != nil {
		f.startOnce.Do(func() { close(f.startEntered) })
	}
	if f.startRelease != nil {
		<-f.startRelease
	}
	if f.startPanic != nil {
		panic(f.startPanic)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return f.startErr
	}
	f.running = true
	return nil
}

func (f *fakeTunOps) StopTUN() error {
	f.mu.Lock()
	f.stopCalls++
	f.mu.Unlock()
	if f.stopEntered != nil {
		f.stopOnce.Do(func() { close(f.stopEntered) })
	}
	if f.stopRelease != nil {
		<-f.stopRelease
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = false
	return nil
}

func (f *fakeTunOps) GetTUNStatus() proxy.TUNStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return proxy.TUNStatus{Supported: true, Running: f.running, Enabled: f.running, Message: "fake"}
}

func (f *fakeTunOps) StartLogCapture() error {
	f.mu.Lock()
	f.logCalls++
	f.mu.Unlock()
	return nil
}

func (f *fakeTunOps) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.startCalls, f.stopCalls
}

func withTunOps(t *testing.T, a *App, f *fakeTunOps) {
	t.Helper()
	a.tunOps = f
	t.Cleanup(func() { a.tunOps = nil })
}

func waitForTUNStartClosure(t *testing.T, a *App) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		a.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("TUN start goroutine did not finish")
	}
}

// stubSystemProxyWrites replaces both OS write seams and the status seam. The
// status flips to disabled after the first disable, so the restore path is
// observable through the enable counter. No test here touches the real proxy.
func stubSystemProxyWrites(t *testing.T, a *App) (enable *int, disable *int) {
	t.Helper()
	oldEnable, oldDisable, oldStatus := sysproxyEnableFn, sysproxyDisableFn, sysproxyStatusFn
	enableCalls, disableCalls := 0, 0
	active := true
	var mu sync.Mutex
	sysproxyEnableFn = func(_ bool, _ string) error {
		mu.Lock()
		enableCalls++
		active = true
		mu.Unlock()
		return nil
	}
	sysproxyDisableFn = func() error {
		mu.Lock()
		disableCalls++
		active = false
		mu.Unlock()
		return nil
	}
	sysproxyStatusFn = func() sysproxy.SystemProxyStatus {
		mu.Lock()
		on := active
		mu.Unlock()
		return sysproxy.SystemProxyStatus{Enabled: on, Server: a.localProxyServer(a.GetListenPort())}
	}
	t.Cleanup(func() {
		sysproxyEnableFn, sysproxyDisableFn, sysproxyStatusFn = oldEnable, oldDisable, oldStatus
	})
	return &enableCalls, &disableCalls
}

// The managed system proxy must be disabled before TUN starts. A fire-and-
// forget disable can be overtaken by the start and leave a port conflict.
func TestStartTUNDisablesSystemProxySynchronously(t *testing.T) {
	a := newLifecycleTestApp(t)
	f := newFakeTunOps()
	f.startRelease = make(chan struct{})
	withTunOps(t, a, f)

	oldStatus := sysproxyStatusFn
	t.Cleanup(func() { sysproxyStatusFn = oldStatus })
	sysproxyStatusFn = func() sysproxy.SystemProxyStatus {
		return sysproxy.SystemProxyStatus{Enabled: true, Server: a.localProxyServer(a.GetListenPort())}
	}
	oldDisable := sysproxyDisableFn
	t.Cleanup(func() { sysproxyDisableFn = oldDisable })
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	sysproxyDisableFn = func() error {
		once.Do(func() { close(entered) })
		<-release
		return nil
	}

	done := make(chan struct{})
	go func() {
		_ = a.StartTUN()
		close(done)
	}()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("StartTUN never disabled the system proxy")
	}
	select {
	case <-done:
		close(release)
		t.Fatal("StartTUN returned before the system proxy was disabled")
	default:
	}
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("StartTUN did not return after the disable completed")
	}
	close(f.startRelease)
	waitForTUNStartClosure(t, a)
}

// A panic in the async TUN start must still restore the managed system proxy.
// runSafeAsync recovers outside the closure, so restoration lives in a defer.
func TestStartTUNPanicRestoresSystemProxy(t *testing.T) {
	a := newLifecycleTestApp(t)
	f := newFakeTunOps()
	f.startPanic = "fake wintun panic"
	withTunOps(t, a, f)
	enableCalls, disableCalls := stubSystemProxyWrites(t, a)

	if err := a.StartTUN(); err != nil {
		t.Fatalf("StartTUN: %v", err)
	}
	waitForTUNStartClosure(t, a)

	if *enableCalls == 0 {
		t.Fatal("panic in TUN start did not trigger system proxy restoration")
	}
	if *disableCalls == 0 {
		t.Fatal("managed system proxy was not disabled before TUN start")
	}
	if a.tunRestoreSysProxy {
		t.Fatal("restore flag still set after restoration")
	}
}

// A failed TUN start must restore the system proxy; the user would otherwise
// lose both the proxy and the tunnel.
func TestStartTUNFailureRestoresSystemProxy(t *testing.T) {
	a := newLifecycleTestApp(t)
	f := newFakeTunOps()
	f.startErr = errors.New("gvisor init failed")
	withTunOps(t, a, f)
	enableCalls, _ := stubSystemProxyWrites(t, a)

	if err := a.StartTUN(); err != nil {
		t.Fatalf("StartTUN: %v", err)
	}
	waitForTUNStartClosure(t, a)
	if f.running {
		t.Fatal("fake TUN running after a failed start")
	}
	if *enableCalls == 0 {
		t.Fatal("failed TUN start did not restore the system proxy")
	}
	if a.tunRestoreSysProxy {
		t.Fatal("restore flag still set after a failed start")
	}
}

// Fast restart: Start → Stop → Start must not leave stale state.
func TestFastRestartTUN(t *testing.T) {
	a := newLifecycleTestApp(t)
	f := newFakeTunOps()
	withTunOps(t, a, f)

	if err := a.StartTUN(); err != nil {
		t.Fatalf("first StartTUN: %v", err)
	}
	waitForTUNStartClosure(t, a)
	if err := a.StopTUN(); err != nil {
		t.Fatalf("StopTUN: %v", err)
	}
	if err := a.StartTUN(); err != nil {
		t.Fatalf("second StartTUN: %v", err)
	}
	waitForTUNStartClosure(t, a)

	starts, stops := f.counts()
	if starts != 2 || stops != 1 {
		t.Fatalf("calls = (start %d, stop %d), want (2, 1)", starts, stops)
	}
	if !f.running {
		t.Fatal("TUN not running after fast restart")
	}
}

// Double Stop must not corrupt the restore flag.
func TestDoubleStopTUN(t *testing.T) {
	a := newLifecycleTestApp(t)
	f := newFakeTunOps()
	withTunOps(t, a, f)

	if err := a.StartTUN(); err != nil {
		t.Fatalf("StartTUN: %v", err)
	}
	waitForTUNStartClosure(t, a)
	if err := a.StopTUN(); err != nil {
		t.Fatalf("first StopTUN: %v", err)
	}
	if err := a.StopTUN(); err != nil {
		t.Fatalf("second StopTUN: %v", err)
	}
	if a.tunRestoreSysProxy {
		t.Fatal("restore flag set after double stop")
	}
}

// Concurrent Start/Stop must finish without leaving a transient phase.
func TestConcurrentTUNStartStop(t *testing.T) {
	a := newLifecycleTestApp(t)
	f := newFakeTunOps()
	f.startEntered, f.stopEntered = nil, nil
	withTunOps(t, a, f)

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			if index%2 == 0 {
				_ = a.StartTUN()
			} else {
				_ = a.StopTUN()
			}
		}(i)
	}
	wg.Wait()
	waitForTUNStartClosure(t, a)

	if a.tunRestoreSysProxy {
		t.Fatal("restore flag left set after concurrent operations")
	}
}
