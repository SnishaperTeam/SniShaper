package core

import (
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SnishaperTeam/snishaper-core/netiface"
	"github.com/SnishaperTeam/snishaper-core/proxy"
)

type fakeTUN struct {
	mu           sync.Mutex
	running      bool
	startCalls   int
	stopCalls    int
	startErr     error
	stopErr      error
	startPanic   any
	stopPanic    any
	startEntered chan struct{}
	startRelease chan struct{}
	stopEntered  chan struct{}
	stopRelease  chan struct{}
	active       atomic.Int32
	peak         atomic.Int32
}

func (f *fakeTUN) enter() {
	n := f.active.Add(1)
	for {
		old := f.peak.Load()
		if n <= old || f.peak.CompareAndSwap(old, n) {
			return
		}
	}
}

func (f *fakeTUN) leave() { f.active.Add(-1) }

func newFakeTUN() *fakeTUN {
	return &fakeTUN{
		startEntered: make(chan struct{}),
		stopEntered:  make(chan struct{}),
	}
}

func (f *fakeTUN) Start(_ proxy.TUNConfig, _ string) error {
	f.enter()
	defer f.leave()
	f.mu.Lock()
	f.startCalls++
	f.mu.Unlock()
	if f.startEntered != nil {
		close(f.startEntered)
	}
	if f.startRelease != nil {
		<-f.startRelease
	}
	if f.startPanic != nil {
		panic(f.startPanic)
	}
	if f.startErr != nil {
		return f.startErr
	}
	f.mu.Lock()
	f.running = true
	f.mu.Unlock()
	return nil
}

func (f *fakeTUN) Stop() error {
	f.enter()
	defer f.leave()
	f.mu.Lock()
	f.stopCalls++
	f.mu.Unlock()
	if f.stopEntered != nil {
		close(f.stopEntered)
	}
	if f.stopRelease != nil {
		<-f.stopRelease
	}
	if f.stopPanic != nil {
		panic(f.stopPanic)
	}
	if f.stopErr != nil {
		return f.stopErr
	}
	f.mu.Lock()
	f.running = false
	f.mu.Unlock()
	return nil
}

func (f *fakeTUN) Status() proxy.TUNStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return proxy.TUNStatus{Supported: true, Running: f.running, Enabled: f.running, Message: "fake"}
}

func (f *fakeTUN) Shutdown() error { return nil }

func (f *fakeTUN) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.startCalls, f.stopCalls
}

func newTUNTestRuntime(t *testing.T, f *fakeTUN) *coreRuntime {
	t.Helper()
	dir := t.TempDir()
	rm := proxy.NewRuleManager(filepath.Join(dir, "settings.json"), filepath.Join(dir, "rules.json"))
	if err := rm.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	r := &coreRuntime{
		ruleManager: rm,
		proxyServer: proxy.NewProxyServer("127.0.0.1:0"),
		tun:         f,
		ifaces:      netiface.NewSelector(),
	}
	if f.running {
		r.setPhase(tunRunning, nil)
	}
	return r
}

func withTUNSeams(t *testing.T) {
	t.Helper()
	oldElevated, oldData, oldAddr := isProcessElevatedFn, verifyDataPlaneFn, tunProxyAddrFn
	oldConfigure := tunConfigureFn
	isProcessElevatedFn = func() bool { return true }
	verifyDataPlaneFn = func(string, time.Duration) error { return nil }
	tunProxyAddrFn = func(*coreRuntime) (string, error) { return "127.0.0.1:1080", nil }
	tunConfigureFn = func(*coreRuntime, proxy.TUNConfig) {}
	t.Cleanup(func() {
		isProcessElevatedFn, verifyDataPlaneFn, tunProxyAddrFn = oldElevated, oldData, oldAddr
		tunConfigureFn = oldConfigure
	})
}

// The RPC must not return before TUN teardown finishes. A fast restart that
// trusts an early ack claims the device while the old one still owns it.
func TestStopTUNRPCWaitsForDeviceRelease(t *testing.T) {
	withTUNSeams(t)
	f := newFakeTUN()
	f.running = true
	f.stopRelease = make(chan struct{})
	r := newTUNTestRuntime(t, f)
	svc := &coreService{runtime: r}

	returned := make(chan error, 1)
	go func() { returned <- svc.StopTUN(EmptyArgs{}, &EmptyArgs{}) }()

	select {
	case <-f.stopEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("StopTUN never reached the device release")
	}
	select {
	case <-returned:
		t.Fatal("StopTUN RPC returned before the device was released")
	default:
	}
	close(f.stopRelease)
	select {
	case err := <-returned:
		if err != nil {
			t.Fatalf("StopTUN: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StopTUN did not return after the device was released")
	}
	if r.phase() != tunStopped {
		t.Fatalf("phase = %v, want stopped", r.phase())
	}
}

// A panic in the device release must still clear TUN mode and leave a
// terminal phase, so a subsequent Start does not inherit stale state.
func TestStopTUNPanicLeavesTerminalState(t *testing.T) {
	withTUNSeams(t)
	f := newFakeTUN()
	f.running = true
	f.stopPanic = "wintun panic"
	r := newTUNTestRuntime(t, f)
	svc := &coreService{runtime: r}

	if err := svc.StopTUN(EmptyArgs{}, &EmptyArgs{}); err == nil {
		t.Fatal("StopTUN must surface the panic as an error")
	}
	if r.phase() != tunFailed {
		t.Fatalf("phase = %v, want failed", r.phase())
	}
	if _, stopCalls := f.counts(); stopCalls != 1 {
		t.Fatalf("stop calls = %d, want 1", stopCalls)
	}
}

// Failure after the device was created must roll it back, otherwise the
// interface stays allocated and the next Start sees a stale device.
func TestStartTUNFailureRollsBackDevice(t *testing.T) {
	withTUNSeams(t)
	f := newFakeTUN()
	f.startErr = errors.New("gvisor init failed")
	r := newTUNTestRuntime(t, f)
	svc := &coreService{runtime: r}

	if err := svc.StartTUN(EmptyArgs{}, &EmptyArgs{}); err == nil {
		t.Fatal("StartTUN must return the injected error")
	}
	if r.phase() != tunFailed {
		t.Fatalf("phase = %v, want failed", r.phase())
	}
	starts, stops := f.counts()
	if starts != 1 || stops != 1 {
		t.Fatalf("calls = (start %d, stop %d), want (1, 1)", starts, stops)
	}
	if f.running {
		t.Fatal("fake device still running after failed start")
	}
}

// Panic during device creation must be contained, rolled back, and reported.
func TestStartTUNPanicRollsBack(t *testing.T) {
	withTUNSeams(t)
	f := newFakeTUN()
	f.startPanic = "wintun panic"
	r := newTUNTestRuntime(t, f)
	svc := &coreService{runtime: r}

	if err := svc.StartTUN(EmptyArgs{}, &EmptyArgs{}); err == nil {
		t.Fatal("StartTUN must surface the panic as an error")
	}
	if r.phase() != tunFailed {
		t.Fatalf("phase = %v, want failed", r.phase())
	}
	// Start may have created the device before panicking, so rollback always
	// attempts a release. A panic from that release is contained too.
	_, stops := f.counts()
	if stops != 1 {
		t.Fatalf("stop called %d times, want 1 for rollback", stops)
	}
}

// Concurrent Start/Stop calls must serialize on the lifecycle lock. The fake
// counts overlapping device operations with a CAS counter.
func TestConcurrentTUNOperationsSerialize(t *testing.T) {
	withTUNSeams(t)
	f := newFakeTUN()
	r := newTUNTestRuntime(t, f)
	svc := &coreService{runtime: r}

	// The fake counts concurrent device operations. With tunOpMu this must
	// never exceed one, regardless of how callers race Start and Stop.
	f.startEntered, f.stopEntered = nil, nil
	f.startRelease, f.stopRelease = nil, nil

	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			if index%2 == 0 {
				_ = svc.StartTUN(EmptyArgs{}, &EmptyArgs{})
			} else {
				_ = svc.StopTUN(EmptyArgs{}, &EmptyArgs{})
			}
		}(i)
	}
	wg.Wait()

	if peak := f.peak.Load(); peak > 1 {
		t.Fatalf("observed %d overlapping TUN device operations", peak)
	}
	if r.phase() == tunStarting || r.phase() == tunStopping {
		t.Fatalf("phase left transitional: %v", r.phase())
	}
}

// Double Stop must not touch the device twice.
func TestDoubleStopIsIdempotent(t *testing.T) {
	withTUNSeams(t)
	f := newFakeTUN()
	r := newTUNTestRuntime(t, f)
	svc := &coreService{runtime: r}

	if err := svc.StopTUN(EmptyArgs{}, &EmptyArgs{}); err != nil {
		t.Fatalf("first StopTUN: %v", err)
	}
	if err := svc.StopTUN(EmptyArgs{}, &EmptyArgs{}); err != nil {
		t.Fatalf("second StopTUN: %v", err)
	}
	_, stops := f.counts()
	if stops != 0 {
		t.Fatalf("device stop called %d times on an idle runtime", stops)
	}
}
