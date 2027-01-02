package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SnishaperTeam/snishaper-core/proxy"
)

func TestEnsureRespectSystemHostsDefault(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")
	rulesPath := filepath.Join(dir, "rules.json")

	rm := proxy.NewRuleManager(settingsPath, rulesPath)
	if _, err := rm.LoadConfigWithMigration(); err != nil {
		t.Fatalf("load fresh config: %v", err)
	}
	ensureRespectSystemHostsDefault(rm, settingsPath)
	if !rm.GetRespectSystemHosts() {
		t.Fatal("fresh config must enable respect_system_hosts by default")
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if !strings.Contains(string(data), `"respect_system_hosts": true`) {
		t.Fatalf("settings file missing enabled default:\n%s", data)
	}

	explicitOff := filepath.Join(dir, "off-settings.json")
	if err := os.WriteFile(explicitOff, []byte(`{"config_version":1,"respect_system_hosts":false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	rm2 := proxy.NewRuleManager(explicitOff, rulesPath)
	if _, err := rm2.LoadConfigWithMigration(); err != nil {
		t.Fatalf("load explicit config: %v", err)
	}
	ensureRespectSystemHostsDefault(rm2, explicitOff)
	if rm2.GetRespectSystemHosts() {
		t.Fatal("explicit respect_system_hosts=false must be preserved")
	}
}
