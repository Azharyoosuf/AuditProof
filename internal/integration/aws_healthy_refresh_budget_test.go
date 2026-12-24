package integration_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

type refreshReadFake struct {
	body  []byte
	err   error
	calls int
}

func (f *refreshReadFake) Verify(context.Context, vault.Reference, string, time.Time) ([]byte, error) {
	f.calls++
	return f.body, f.err
}
func TestHealthyAWSRefreshReuseAndScope(t *testing.T) {
	body := []byte("synthetic-opaque-public-keyring")
	sha := integrationSHA(body)
	until := time.Now().UTC().Add(time.Hour)
	ref := vault.Reference{SHA256: sha}
	v := &refreshReadFake{body: body}
	c := healthyRefreshCustody{verifier: v, minimum: until, current: publication.Accepted{References: []publication.ArtifactRef{{Kind: "keyring", SHA256: sha, Reference: ref}}}}
	artifact := vault.Artifact{Kind: "keyring", SHA256: sha, Bytes: body}
	got, err := c.Publish(context.Background(), artifact, until)
	if err != nil || got.SHA256 != sha || v.calls != 1 {
		t.Fatal("verified keyring not reused", err)
	}
	v.err = errors.New("unavailable")
	if _, err = c.Publish(context.Background(), artifact, until); err == nil {
		t.Fatal("unverified reuse allowed")
	}
	v.err = nil
	v.body = []byte("different")
	if _, err = c.Publish(context.Background(), artifact, until); err == nil {
		t.Fatal("different bytes reused")
	}
	v.body = body
	for _, kind := range []string{"receipt", "unknown"} {
		a := artifact
		a.Kind = kind
		if _, err = c.Publish(context.Background(), a, until); err == nil {
			t.Fatal("forbidden new artifact kind", kind)
		}
	}
	if _, err = c.Publish(context.Background(), artifact, until.Add(time.Second)); err == nil {
		t.Fatal("changed original minimum allowed")
	}
}
func TestHealthyAWSRefreshTwoNewObjectCap(t *testing.T) {
	body, err := os.ReadFile("../truststate/testdata/state2.json")
	if err != nil {
		t.Fatal(err)
	}
	artifact, err := vault.Prepare("state", "tenant-a", body, integrationSHA(body))
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().UTC().Add(time.Hour)
	fresh := until.Add(47 * time.Hour)
	f := &healthyBudgetFake{}
	b := &healthyBudget{custody: f, until: fresh, path: filepath.Join(t.TempDir(), "admissions.json"), maxCalls: 2, maxBytes: 2 << 20, config: vault.Config{Region: "ap-southeast-2", OwnerAccount: "123456789012", Bucket: "synthetic-budget-vault", Prefix: "test/v1/healthy-unit", KMSKeyARN: "arn:aws:kms:ap-southeast-2:123456789012:key/00000000-0000-4000-8000-000000000001", PublisherRole: "publisher", VerifierRole: "verifier", Profile: "publisher", TenantID: "tenant-a"}}
	c := healthyRefreshCustody{budget: b, minimum: until}
	for i := 0; i < 2; i++ {
		if _, err := c.Publish(context.Background(), artifact, until); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Publish(context.Background(), artifact, until); err == nil || f.calls != 2 {
		t.Fatal("third new-object admission allowed")
	}
}

func TestHealthyAWSRecoveryCannotPublish(t *testing.T) {
	c := healthyReadOnlyCustody{}
	if _, err := c.Publish(context.Background(), vault.Artifact{}, time.Now()); err == nil {
		t.Fatal("read-only recovery allowed upload")
	}
}
func TestHealthyAWSSignerOracleExistsPrivately(t *testing.T) {
	root := t.TempDir()
	body := []byte("synthetic-key-oracle")
	healthySignerOracle(t, root, body)
	path := filepath.Join(root, "separate-signer", "private.key")
	actual, err := os.ReadFile(path)
	if err != nil || string(actual) != string(body) {
		t.Fatal("missing signer isolation oracle", err)
	}
	for name, mode := range map[string]os.FileMode{filepath.Dir(path): 0700, path: 0600} {
		info, err := os.Stat(name)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatal("unsafe signer oracle permissions", err)
		}
	}
}

func TestHealthyAWSProbeInputsPrivate(t *testing.T) {
	root := t.TempDir()
	auth := filepath.Join(root, "auth")
	if err := os.Mkdir(auth, 0700); err != nil {
		t.Fatal(err)
	}
	if err := httpapi.UpdatePolicyFile(context.Background(), filepath.Join(auth, "auth.json"), func(p *httpapi.AuthFile) error {
		p.Credentials = []httpapi.Credential{{TenantID: "tenant-a", Role: "reader", TokenHash: httpapi.TokenHash("existing-synthetic-reader")}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cert, _, _ := deploy61Certificate(t)
	// An archive containing only child files can recreate parent directories0755.
	if err := os.Chmod(auth, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "private"), 0755); err != nil {
		t.Fatal(err)
	}
	healthyProbeAssets(t, context.Background(), root, "tenant-a", cert)
	token, err := httpapi.ReadMachineToken(filepath.Join(root, "private", "cli-probe-token"))
	if err != nil || len(token) < 32 {
		t.Fatal("invalid probe token", err)
	}
	for _, name := range []string{"probe-ca.pem", "cli-probe-token"} {
		p := filepath.Join(root, "private", name)
		if err := httpapi.ValidatePrivatePath(p); err != nil {
			t.Fatal("unsafe probe input ancestry", err)
		}
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("unsafe probe input mode", err)
		}
	}
	policy, err := httpapi.LoadPolicy(filepath.Join(auth, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range policy.Credentials {
		if c.TokenHash == httpapi.TokenHash(token) && c.Role == "reader" && c.TenantID == "tenant-a" {
			found = true
		}
	}
	if !found {
		t.Fatal("probe lacks scoped reader credential")
	}
}
