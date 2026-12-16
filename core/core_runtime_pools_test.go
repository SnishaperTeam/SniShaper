package core

import (
	"path/filepath"
	"testing"

	"github.com/SnishaperTeam/snishaper-core/proxy"
)

// TestSyncNamedIPPoolsRegistersAndRemoves 核心进程必须按持久化配置注册命名池，
// 否则 GUI 选中的自定义 CDN 池 / SNI Proxy 池在核心进程里不存在，规则回落
// DNS 解析（issue #244）。
func TestSyncNamedIPPoolsRegistersAndRemoves(t *testing.T) {
	dir := t.TempDir()
	rm := proxy.NewRuleManager(filepath.Join(dir, "settings.json"), filepath.Join(dir, "rules.json"))
	if err := rm.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if err := rm.UpdateIPPoolsConfig([]proxy.IPPoolConfig{
		{Name: "vps2", PreferredIPs: []string{"13.226.69.219:8443"}},
	}); err != nil {
		t.Fatalf("UpdateIPPoolsConfig: %v", err)
	}

	r := &coreRuntime{
		ruleManager: rm,
		proxyServer: proxy.NewProxyServer("127.0.0.1:0"),
	}
	r.syncNamedIPPools()

	pool := r.proxyServer.GetIPPool("vps2")
	if pool == nil {
		t.Fatal("named pool not registered in core process")
	}
	if !r.proxyServer.IPPoolUsable("vps2") {
		t.Fatal("named pool should be dialable after sync")
	}
	if addrs := pool.CandidateAddrs("443", ""); len(addrs) != 1 || addrs[0] != "13.226.69.219:8443" {
		t.Fatalf("candidate addrs = %v, want [13.226.69.219:8443]", addrs)
	}

	if err := rm.UpdateIPPoolsConfig(nil); err != nil {
		t.Fatalf("clear pools: %v", err)
	}
	r.syncNamedIPPools()
	if r.proxyServer.GetIPPool("vps2") != nil {
		t.Fatal("removed pool should be dropped from core process")
	}
}
