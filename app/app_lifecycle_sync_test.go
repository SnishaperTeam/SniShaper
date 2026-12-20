package app

// Lifecycle synchronization regressions. Everything here uses the existing
// sysproxy seams and an idle proxy server, so no real system proxy or core
// process is touched.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SnishaperTeam/snishaper-core/proxy"

	"snishaper/pkg/sysproxy"
)

func newLifecycleTestApp(t *testing.T) *App {
	t.Helper()
	a := newRecoveryTestApp(t)
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.proxyServer = proxy.NewProxyServer("127.0.0.1:0")
	return a
}

// TestShutdownSerializesWithProxyOperations fails if shutdown tears down
// while a proxy operation holds proxyOpMu (e.g. an in-flight autostart
// StartProxy).
func TestShutdownSerializesWithProxyOperations(t *testing.T) {
	a := newLifecycleTestApp(t)
	withSimulatedSystemProxy(t, false, "", nil, func() {
		a.proxyOpMu.Lock()
		done := make(chan struct{})
		go func() {
			a.shutdown()
			close(done)
		}()

		select {
		case <-a.ctx.Done(): // shutdown entered
		case <-time.After(2 * time.Second):
			a.proxyOpMu.Unlock()
			t.Fatal("shutdown did not start")
		}
		select {
		case <-done:
			a.proxyOpMu.Unlock()
			t.Fatal("shutdown completed while proxyOpMu was held by another operation")
		case <-time.After(50 * time.Millisecond):
		}
		a.proxyOpMu.Unlock()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("shutdown did not complete after proxyOpMu was released")
		}
	})
}

// TestStopProxyDisablesSystemProxySynchronously fails if StopProxy returns
// before the OS proxy setting has been cleared.
func TestStopProxyDisablesSystemProxySynchronously(t *testing.T) {
	a := newLifecycleTestApp(t)
	own := a.localProxyServer(a.GetListenPort())

	withSimulatedSystemProxy(t, true, own, nil, func() {
		oldDisable := sysproxyDisableFn
		defer func() { sysproxyDisableFn = oldDisable }()
		entered := make(chan struct{})
		release := make(chan struct{})
		var once sync.Once
		sysproxyDisableFn = func() error {
			once.Do(func() { close(entered) })
			<-release
			return nil
		}

		done := make(chan error, 1)
		go func() { done <- a.StopProxy() }()
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("StopProxy never reached the system proxy disable")
		}
		select {
		case <-done:
			close(release)
			t.Fatal("StopProxy returned before the system proxy was disabled")
		default:
		}
		close(release)
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("StopProxy: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("StopProxy did not finish after the disable completed")
		}
	})
}

// TestApplySystemProxyGuardRunsUnderLock fails if the ownership guard is
// evaluated outside systemProxyOpMu, which lets two callers both pass it.
func TestApplySystemProxyGuardRunsUnderLock(t *testing.T) {
	a := newLifecycleTestApp(t)
	oldStatus := sysproxyStatusFn
	defer func() { sysproxyStatusFn = oldStatus }()
	var statusCalls atomic.Int32
	sysproxyStatusFn = func() sysproxy.SystemProxyStatus {
		statusCalls.Add(1)
		return sysproxy.SystemProxyStatus{Enabled: false}
	}

	a.systemProxyOpMu.Lock()
	done := make(chan struct{})
	go func() {
		if err := a.applySystemProxySync(false, 0, true); err != nil {
			t.Errorf("applySystemProxySync: %v", err)
		}
		close(done)
	}()
	select {
	case <-done:
		a.systemProxyOpMu.Unlock()
		t.Fatal("applySystemProxySync returned while systemProxyOpMu was held")
	case <-time.After(50 * time.Millisecond):
	}
	if n := statusCalls.Load(); n != 0 {
		a.systemProxyOpMu.Unlock()
		t.Fatalf("ownership guard ran without systemProxyOpMu: %d status reads", n)
	}
	a.systemProxyOpMu.Unlock()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("applySystemProxySync did not finish after the lock was released")
	}
}
