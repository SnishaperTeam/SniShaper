package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SnishaperTeam/snishaper-core/proxy"
)

func TestEnsureTUNDefaults(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")
	rulesPath := filepath.Join(dir, "rules.json")
	if err := os.WriteFile(settingsPath, []byte(`{"config_version":1,"respect_system_hosts":true,"tun":{"enabled":false,"mtu":9000,"stack":"gvisor","adapter_name":"SniShaper"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	rm := proxy.NewRuleManager(settingsPath, rulesPath)
	if _, err := rm.LoadConfigWithMigration(); err != nil {
		t.Fatalf("load config: %v", err)
	}
	ensureTUNDefaults(rm, settingsPath)
	cfg := rm.GetTUNConfig()
	if !cfg.AutoRoute || !cfg.DNSHijack {
		t.Fatalf("legacy TUN config missing defaults: %+v", cfg)
	}

	explicitOff := filepath.Join(dir, "off-settings.json")
	if err := os.WriteFile(explicitOff, []byte(`{"config_version":1,"respect_system_hosts":true,"tun":{"auto_route":false,"dns_hijack":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	rm2 := proxy.NewRuleManager(explicitOff, rulesPath)
	if _, err := rm2.LoadConfigWithMigration(); err != nil {
		t.Fatalf("load explicit config: %v", err)
	}
	ensureTUNDefaults(rm2, explicitOff)
	cfg2 := rm2.GetTUNConfig()
	if cfg2.AutoRoute || cfg2.DNSHijack {
		t.Fatalf("explicit TUN off values must be preserved: %+v", cfg2)
	}
}
