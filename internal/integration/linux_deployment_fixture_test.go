package integration_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

// This opt-in fixture runs inside the separately approved disposable Linux guest.
// The production CLI cannot use the injected recovery custody. Its healthy AWS
// deployment is intentionally not claimed: guest egress must be blocked and
// retained readiness must fail closed while local TLS/liveness remain usable.
func TestLinuxDeploymentFixture(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_LINUX64_DIR")
	if dir == "" {
		t.Skip("requires approved isolated Linux deployment guest")
	}
	if err := linux64ValidateRoot(dir); err != nil {
		t.Fatal(err)
	}
	f := newRecoveryFixture(t)
	x := fin55SeedNonempty(t, f)
	if x.ReportID == "" {
		t.Fatal("nonempty known report required")
	}
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal("create guest asset directory")
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal("write guest private asset")
		}
		return path
	}
	if err := os.MkdirAll(filepath.Join(dir, "trust"), 0700); err != nil {
		t.Fatal("create guest trust directory")
	}
	journal := filepath.Join(dir, "trust", "accepted")
	backup63CopyTree(t, f.Journal.Dir, journal)
	keyring, err := truststate.EncodeKeyring(f.Policy.Keyring)
	if err != nil {
		t.Fatal("encode guest keyring")
	}
	policyPath := write("trust/keyring.json", keyring)
	policySHA, err := truststate.KeyringDigest(f.Policy.Keyring)
	if err != nil {
		t.Fatal("digest guest keyring")
	}
	cfg := publication.RuntimeConfig{Format: publication.ConfigFormat, Tenants: []publication.TenantConfig{{TenantID: f.Tenant, JournalDir: journal, GenesisStateSHA256: f.GenesisStateSHA, PolicyPath: policyPath, PolicySHA256: policySHA, MinimumRetention: f.Until, MaxAgeSeconds: 3600, FutureSkewSeconds: 5, Vault: f.Custody.Config}}}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal("encode guest runtime config")
	}
	runtimePath := write("runtime-trust.json", raw)
	if _, err := publication.LoadConfig(runtimePath); err != nil {
		t.Fatal("exported retained configuration rejected")
	}
	auth, err := os.ReadFile(x.HTTP.policy)
	if err != nil {
		t.Fatal("read synthetic auth")
	}
	authPath := write("auth/auth.json", auth)
	publicPath := write("auth/public.key", []byte(base64.RawURLEncoding.EncodeToString(f.Private.Public().(ed25519.PublicKey))))
	cert, key, _ := deploy61Certificate(t)
	certPath := write("server-cert.pem", cert)
	keyPath := write("private/tls-key.pem", key)
	dsnPath := write("private/database-url", []byte(f.AppURL))
	tokenPath := write("private/probe-token", []byte("fin45-auditor"))
	signerPath := write("separate-signer/private.key", []byte(base64.RawURLEncoding.EncodeToString(f.Private)))
	awsConfig := write("aws/config", []byte("[profile "+f.Custody.Config.Profile+"]\nregion = us-east-1\n"))
	awsCredentials := write("aws/credentials", []byte("["+f.Custody.Config.Profile+"]\naws_access_key_id = SYNTHETICLINUX64\naws_secret_access_key = SYNTHETIC-NOT-A-REAL-SECRET\n"))
	metadata := map[string]any{"format": "auditproof-linux64-fixture-v1", "tenant_id": f.Tenant, "runtime_config": runtimePath, "auth_config": filepath.Dir(authPath), "auth_file": authPath, "public_key": publicPath, "certificate": certPath, "tls_key": keyPath, "database_url_file": dsnPath, "probe_token_file": tokenPath, "signer_private_key": signerPath, "aws_config": awsConfig, "aws_credentials": awsCredentials, "journal_dir": journal, "expected_readiness": 503, "expected_health": 200, "report_id": x.ReportID, "synthetic_custody_only": true, "api_egress_must_be_blocked": true}
	raw, err = json.Marshal(metadata)
	if err != nil {
		t.Fatal("encode private deployment metadata")
	}
	write("fixture.json", raw)
	write("ready", []byte("ready\n"))
	// Keep isolated database and its restricted roles alive until root has driven
	// the actual service. All startup and VM lifecycle actions belong to root.
	deadline := time.Now().Add(180 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := os.Lstat(filepath.Join(dir, "done")); err == nil {
			if !info.Mode().IsRegular() {
				t.Fatal("invalid guest completion marker")
			}
			t.Log("Linux fixture exported; direct source-truth retained AWS readiness not claimed")
			return
		} else if !os.IsNotExist(err) {
			t.Fatal("guest completion marker unavailable")
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("guest deployment driver did not signal completion")
}

// The operator creates this directory before invocation. Refuse existing data
// before touching the database or exporting any credentials.
func linux64ValidateRoot(dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("absolute private guest fixture path required")
	}
	info, err := os.Lstat(filepath.Clean(dir))
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("guest fixture root must be an existing private0700 directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		return errors.New("guest fixture root must be empty")
	}
	return nil
}

func TestLinuxDeploymentFixtureRootSafety(t *testing.T) {
	t.Run("empty private directory", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := linux64ValidateRoot(dir); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Fatal("validation changed empty directory")
		}
	})
	t.Run("symlink does not access target", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "target")
		if err := os.Mkdir(target, 0700); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(root, "link")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{link, link + string(os.PathSeparator)} {
			if err := linux64ValidateRoot(path); err == nil {
				t.Fatal("symlink root accepted")
			}
		}
		entries, err := os.ReadDir(target)
		if err != nil || len(entries) != 0 {
			t.Fatal("symlink target changed")
		}
	})
	t.Run("existing data preserved", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "fixture.json")
		const original = "existing operator data"
		if err := os.WriteFile(path, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
		if err := linux64ValidateRoot(dir); err == nil {
			t.Fatal("nonempty root accepted")
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != original {
			t.Fatal("existing data changed")
		}
	})
	t.Run("unsafe permissions preserved", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := linux64ValidateRoot(dir); err == nil {
			t.Fatal("public root accepted")
		}
		info, err := os.Stat(dir)
		if err != nil || info.Mode().Perm() != 0755 {
			t.Fatal("validation changed permissions")
		}
	})
	t.Run("missing relative or file roots refused", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "file")
		if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{filepath.Join(dir, "missing"), "relative", path} {
			if err := linux64ValidateRoot(path); err == nil {
				t.Fatal("invalid fixture root accepted")
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
			t.Fatal("missing root created")
		}
	})
}
