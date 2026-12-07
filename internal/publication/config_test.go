package publication

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRuntimeConfigStrictTenantPolicyAndExplicitRetention(t *testing.T) {
	f := workerTestFixtureNew(t, 0)
	dir := rootTempDir(t)
	cfg := RuntimeConfig{Format: ConfigFormat, Tenants: []TenantConfig{{TenantID: "tenant-a", JournalDir: filepath.Join(dir, "journal"), GenesisStateSHA256: f.worker.GenesisStateSHA256, PolicyPath: filepath.Join(dir, "policy.json"), PolicySHA256: f.genesis.State.KeyringSHA256, MinimumRetention: f.worker.RetainUntil, MaxAgeSeconds: 60, FutureSkewSeconds: 5, Vault: f.custody.config}}}
	path := filepath.Join(dir, "runtime.json")
	write := func(c RuntimeConfig) {
		b, e := json.Marshal(c)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(cfg)
	if _, e := LoadConfig(path); e != nil {
		t.Fatal(e)
	}
	for name, change := range map[string]func(*RuntimeConfig){
		"unknownformat":    func(c *RuntimeConfig) { c.Format = "unversioned" },
		"tenantmismatch":   func(c *RuntimeConfig) { c.Tenants[0].Vault.TenantID = "tenant-b" },
		"missingpin":       func(c *RuntimeConfig) { c.Tenants[0].GenesisStateSHA256 = "" },
		"missingpolicy":    func(c *RuntimeConfig) { c.Tenants[0].PolicySHA256 = "" },
		"missingretention": func(c *RuntimeConfig) { c.Tenants[0].MinimumRetention = time.Time{} },
		"fractionalretention": func(c *RuntimeConfig) {
			c.Tenants[0].MinimumRetention = c.Tenants[0].MinimumRetention.Add(time.Nanosecond)
		},
		"unboundedage":      func(c *RuntimeConfig) { c.Tenants[0].MaxAgeSeconds = 1 << 62 },
		"negativeclockskew": func(c *RuntimeConfig) { c.Tenants[0].FutureSkewSeconds = -1 },
		"duplicatetenant":   func(c *RuntimeConfig) { c.Tenants = append(c.Tenants, c.Tenants[0]) },
	} {
		t.Run(name, func(t *testing.T) {
			b, _ := json.Marshal(cfg)
			var bad RuntimeConfig
			_ = json.Unmarshal(b, &bad)
			change(&bad)
			write(bad)
			if _, e := LoadConfig(path); e == nil {
				t.Fatal("accepted invalid config")
			}
		})
	}
	write(cfg)
	b, _ := os.ReadFile(path)
	for _, bad := range [][]byte{append(append([]byte(nil), b...), []byte(` {}`)...), []byte(strings.Replace(string(b), `"format":`, `"format":"shadow","format":`, 1)), []byte(strings.Replace(string(b), `"tenants":`, `"unknown":1,"tenants":`, 1))} {
		if e := os.WriteFile(path, bad, 0600); e != nil {
			t.Fatal(e)
		}
		if _, e := LoadConfig(path); e == nil {
			t.Fatal("accepted ambiguous or unknown configuration")
		}
	}
}
