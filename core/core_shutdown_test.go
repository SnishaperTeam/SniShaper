package core

import (
	"sync"
	"testing"
	"time"
)

// A restart polls Ping to learn that the old core is gone. Shutdown must not
// return until TUN teardown has finished, or the new core can claim the device
// while the old one still owns it.
func TestShutdownWaitsForTUNTeardown(t *testing.T) {
	r := &coreRuntime{}
	r.tunOpMu.Lock()

	release := make(chan struct{})
	unlocked := make(chan struct{})
	go func() {
		<-release
		r.tunOpMu.Unlock()
		close(unlocked)
	}()

	svc := &coreService{runtime: r, stop: func() {}}
	returned := make(chan struct{})
	go func() {
		_ = svc.Shutdown(AuthArgs{Token: coreRPCToken}, &EmptyArgs{})
		close(returned)
	}()

	select {
	case <-returned:
		t.Fatal("Shutdown returned while StopTUN still held the TUN lock")
	case <-time.After(100 * time.Millisecond):
	}

	close(release)
	<-unlocked
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown did not return after TUN teardown finished")
	}
}

// QuitApp, ServiceShutdown and the signal handler all call App.shutdown.
// The core receives the same Shutdown RPC from more than one path, so it must
// converge to the same state and stay safe when called repeatedly.
func TestCoreShutdownIsIdempotent(t *testing.T) {
	stops := 0
	teardowns := 0
	r := &coreRuntime{rulesWatchStop: func() { teardowns++ }}
	svc := &coreService{runtime: r, stop: func() { stops++ }}
	for i := 0; i < 3; i++ {
		if err := svc.Shutdown(AuthArgs{Token: coreRPCToken}, &EmptyArgs{}); err != nil {
			t.Fatalf("Shutdown call %d failed: %v", i+1, err)
		}
	}
	if stops != 3 {
		t.Fatalf("listener close called %d times, want 3", stops)
	}
	if teardowns != 1 {
		t.Fatalf("runtime resources torn down %d times, want 1", teardowns)
	}
}

func TestConcurrentShutdownTearsDownOnce(t *testing.T) {
	teardowns := 0
	r := &coreRuntime{rulesWatchStop: func() { teardowns++ }}
	svc := &coreService{runtime: r, stop: func() {}}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = svc.Shutdown(AuthArgs{Token: coreRPCToken}, &EmptyArgs{})
		}()
	}
	wg.Wait()

	if teardowns != 1 {
		t.Fatalf("concurrent Shutdown tore down resources %d times, want 1", teardowns)
	}
}
