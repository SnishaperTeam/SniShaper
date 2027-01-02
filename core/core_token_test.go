package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"snishaper/common"
)

func TestCoreRPCTokenPathUsesSharedFileOnDefaultAddress(t *testing.T) {
	t.Setenv("SNISHAPER_CORE_RPC_ADDR", "")
	want := common.UserConfigPath("core_rpc_token")
	if got := coreRPCTokenPath(`C:\app`); got != want {
		t.Fatalf("token path = %q, want shared path %q", got, want)
	}
}

func TestCoreRPCTokenPathKeepsOverrideLocal(t *testing.T) {
	t.Setenv("SNISHAPER_CORE_RPC_ADDR", "127.0.0.1:18934")
	want := filepath.Join(`C:\app`, "core_rpc_token")
	if got := coreRPCTokenPath(`C:\app`); got != want {
		t.Fatalf("token path = %q, want executable-local path %q", got, want)
	}
}

// 新旧版本混用时以最近写入的 token 为准：新版 core 只写共享文件，旧版
// core 只写可执行文件旁的副本，否则 CLI 会拿旧 token 去 ping 新 core。
func TestLatestTokenPicksNewestFile(t *testing.T) {
	dir := t.TempDir()
	shared := filepath.Join(dir, "shared_token")
	local := filepath.Join(dir, "core_rpc_token")
	if err := os.WriteFile(shared, []byte("shared-token"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, []byte("local-token"), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(shared, old, old); err != nil {
		t.Fatal(err)
	}

	if got := latestToken(shared, local); got != "local-token" {
		t.Fatalf("picked token %q, want newest local-token", got)
	}
}
