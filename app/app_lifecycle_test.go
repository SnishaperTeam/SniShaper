package app

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// newLoopbackTestApp builds an App with a real proxy server on an ephemeral
// loopback port and a system proxy seam, so proxy lifecycle tests need no
// elevation, no core process and no fixed port.
func newLoopbackTestApp(t *testing.T) *App {
	t.Helper()
	a := newLifecycleTestApp(t)
	a.proxyServer.SetRuleManager(a.ruleManager)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve loopback port: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	if err := a.proxyServer.SetListenAddr(addr); err != nil {
		t.Fatalf("set loopback listen address: %v", err)
	}
	return a
}

// TestStartupAutoEnableCancellation checks that a canceled startup context
// stops the autostart retry loop instead of waiting out the next backoff.
func TestStartupAutoEnableCancellation(t *testing.T) {
	a := newLifecycleTestApp(t)
	a.cancel()

	done := make(chan struct{})
	go func() {
		a.autoEnableProxyAtStartup()
		close(done)
	}()

	// The ceiling must outlast one StartProxy attempt: it probes the port
	// and runs its own bounded 2s listen self-check before returning. The
	// assertions below still require cancellation to prevent any attempt 2.
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("autostart retry loop kept running after context cancellation")
	}

	lines := strings.Join(a.logBuffer.Snapshot(50), "\n")
	if !strings.Contains(lines, "AutoStart StartProxy attempt 1 failed") {
		t.Fatalf("expected a failed first attempt in log: %s", lines)
	}
	if strings.Contains(lines, "attempt 2 failed") {
		t.Fatalf("retry loop continued after cancellation: %s", lines)
	}
}

// TestConcurrentStartStopProxy drives the app proxy lifecycle from many
// goroutines at once. The final state must match the last successful
// operation and no call may observe a half-started proxy.
func TestConcurrentStartStopProxy(t *testing.T) {
	a := newLoopbackTestApp(t)
	withSimulatedSystemProxy(t, false, "", nil, func() {
		const workers = 16
		var wg sync.WaitGroup
		errs := make(chan error, workers*2)
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(index int) {
				defer wg.Done()
				if index%2 == 0 {
					if err := a.StartProxy(); err != nil {
						errs <- fmt.Errorf("StartProxy: %w", err)
					}
					if err := a.StopProxy(); err != nil {
						errs <- fmt.Errorf("StopProxy: %w", err)
					}
					return
				}
				if err := a.StopProxy(); err != nil {
					errs <- fmt.Errorf("StopProxy first: %w", err)
				}
				if err := a.StartProxy(); err != nil {
					errs <- fmt.Errorf("StartProxy second: %w", err)
				}
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Error(err)
		}

		// Leave a deterministic end state and verify it is observable.
		if err := a.StopProxy(); err != nil {
			t.Fatalf("final StopProxy: %v", err)
		}
		if a.IsProxyRunning() {
			t.Fatal("proxy still running after final StopProxy")
		}
	})
}
