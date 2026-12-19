package core

import (
	"net"
	"testing"
)

// A core restart generates a fresh token. An old client can still hold the
// previous one in memory; it must not authenticate or drive the new instance.
func TestTokenRotationIsolatesOldInstance(t *testing.T) {
	original := coreRPCToken
	t.Cleanup(func() { coreRPCToken = original })

	stopped := 0
	svc := &coreService{stop: func() { stopped++ }}
	oldToken := coreRPCToken
	newToken := "new-instance-token"
	coreRPCToken = newToken

	var pong BoolReply
	if err := svc.Ping(AuthArgs{Token: oldToken}, &pong); err != nil {
		t.Fatalf("Ping with stale token: %v", err)
	}
	if pong.Value {
		t.Fatal("stale token authenticated against the new core generation")
	}

	var empty EmptyArgs
	if err := svc.Shutdown(AuthArgs{Token: oldToken}, &empty); err == nil {
		t.Fatal("stale token shut down the new core generation")
	}
	if stopped != 0 {
		t.Fatal("stale token stopped the new core")
	}

	pong = BoolReply{}
	if err := svc.Ping(AuthArgs{Token: newToken}, &pong); err != nil || !pong.Value {
		t.Fatalf("current token rejected: err=%v value=%v", err, pong.Value)
	}
	if err := svc.Shutdown(AuthArgs{Token: newToken}, &empty); err != nil {
		t.Fatalf("current token rejected by Shutdown: %v", err)
	}
	if stopped != 1 {
		t.Fatalf("stop called %d times, want 1", stopped)
	}
}

// Handshake runs on every accepted connection. A connection opened with a
// previous generation's token must be rejected before any RPC is served.
func TestHandshakeRejectsPreviousGenerationToken(t *testing.T) {
	original := coreRPCToken
	t.Cleanup(func() { coreRPCToken = original })

	stale := coreRPCToken
	coreRPCToken = "rotated-generation-token"

	if ok := runHandshake(t, func(c net.Conn) error { return announceToken(c, stale) }); ok {
		t.Fatal("handshake accepted a token from the previous core generation")
	}
	if ok := runHandshake(t, func(c net.Conn) error { return announceToken(c, coreRPCToken) }); !ok {
		t.Fatal("handshake rejected the current core generation token")
	}
}

// A client must discard a cached token when the core restarts, otherwise the
// next dial still announces the previous generation's value.
func TestInvalidateTokenForcesReread(t *testing.T) {
	c := NewCoreClient()
	c.token = "previous-generation"
	if got := c.readToken(); got != "previous-generation" {
		t.Fatalf("cached token = %q", got)
	}
	c.invalidateToken()
	if got := c.readToken(); got != "" {
		t.Fatalf("token after invalidate = %q, want empty so disk is reread", got)
	}
}
