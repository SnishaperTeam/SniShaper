package core

import (
	"errors"
	"strings"
	"testing"
)

// A core process that cannot be launched must surface the launch error, not
// silently continue into a retry loop against an instance that never started.
func TestEnsureRunningReturnsStartError(t *testing.T) {
	want := errors.New("start rejected")
	old := startCoreProcessFn
	startCoreProcessFn = func(string, bool) error { return want }
	t.Cleanup(func() { startCoreProcessFn = old })

	err := NewCoreClient().EnsureRunning()
	if !errors.Is(err, want) {
		t.Fatalf("EnsureRunning error = %v, want %v", err, want)
	}
}

// A failed restart must discard the cached token from the dead instance.
// Reusing it would keep Ping pointing at a process that no longer exists.
func TestEnsureRunningFailureClearsStaleToken(t *testing.T) {
	c := NewCoreClient()
	if c.Ping() {
		t.Skip("a real core is already listening on the fixed RPC port")
	}
	c.token = "stale-token"

	oldStart := startCoreProcessFn
	startCoreProcessFn = func(string, bool) error { return errors.New("start failed") }
	t.Cleanup(func() { startCoreProcessFn = oldStart })

	if err := c.EnsureRunning(); err == nil {
		t.Fatal("EnsureRunning must report the failed start")
	}
	if c.token != "" {
		t.Fatalf("stale token survived a failed core start: %q", c.token)
	}
}

// A process that starts but never answers RPC must fail with a bounded error.
// The attempt count is injected so the test does not wait 15 seconds.
func TestEnsureRunningFailsWhenCoreNeverReady(t *testing.T) {
	c := NewCoreClient()
	if c.Ping() {
		t.Skip("a real core is already listening on the fixed RPC port")
	}

	oldStart := startCoreProcessFn
	oldAttempts := corePingAttempts
	startCoreProcessFn = func(string, bool) error { return nil }
	corePingAttempts = 2
	t.Cleanup(func() {
		startCoreProcessFn = oldStart
		corePingAttempts = oldAttempts
	})

	err := c.EnsureRunning()
	if err == nil {
		t.Fatal("EnsureRunning must fail when the new core never answers Ping")
	}
	if !strings.Contains(err.Error(), "did not become ready") {
		t.Fatalf("unexpected error: %v", err)
	}
}
