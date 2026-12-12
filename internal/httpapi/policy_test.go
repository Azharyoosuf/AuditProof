package httpapi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func namedCredential() Credential {
	return Credential{TenantID: "tenant-a", PrincipalID: "alice", Kind: KindHuman, Roles: []string{"preparer"}, TokenHash: TokenHash("synthetic-alice")}
}
func policyFixture(t *testing.T, cs []Credential) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "auth.json")
	writePolicy(t, path, cs)
	return path
}
func writePolicy(t *testing.T, path string, cs []Credential) {
	t.Helper()
	b, err := json.Marshal(AuthFile{Credentials: cs})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func TestPolicyValidation(t *testing.T) {
	tests := map[string]func(*Credential){
		"uppercase hash":    func(c *Credential) { c.TokenHash = strings.ToUpper(c.TokenHash) },
		"invalid hash":      func(c *Credential) { c.TokenHash = "oops" },
		"missing tenant":    func(c *Credential) { c.TenantID = "" },
		"long principal":    func(c *Credential) { c.PrincipalID = strings.Repeat("a", 129) },
		"control principal": func(c *Credential) { c.PrincipalID = "alice\n" },
		"unknown kind":      func(c *Credential) { c.Kind = "robot" },
		"legacy mixture":    func(c *Credential) { c.Role = "writer" },
		"human scopes":      func(c *Credential) { c.Scopes = []string{ScopeFinanceApprove} },
		"unknown role":      func(c *Credential) { c.Roles = []string{"admin"} },
		"duplicate roles":   func(c *Credential) { c.Roles = []string{"reviewer", "reviewer"} },
		"missing roles":     func(c *Credential) { c.Roles = nil },
		"machine roles":     func(c *Credential) { c.Kind = KindMachine; c.Scopes = []string{ScopeFinanceRun} },
		"machine approval":  func(c *Credential) { c.Kind = KindMachine; c.Roles = nil; c.Scopes = []string{ScopeFinanceApprove} },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			c := namedCredential()
			mutate(&c)
			if ValidateCredentials([]Credential{c}) == nil {
				t.Fatal("accepted invalid policy")
			}
		})
	}
	c := namedCredential()
	other := c
	other.TokenHash = TokenHash("synthetic-other")
	if ValidateCredentials([]Credential{c, other}) == nil {
		t.Fatal("duplicate principal accepted")
	}
	other.PrincipalID = "bob"
	other.TokenHash = c.TokenHash
	if ValidateCredentials([]Credential{c, other}) == nil {
		t.Fatal("duplicate hash accepted")
	}
	if ValidateCredentials(nil) == nil {
		t.Fatal("empty policy accepted")
	}
	if ValidateCredentials(make([]Credential, 1001)) == nil {
		t.Fatal("oversized count accepted")
	}
}
func TestPolicyStrictFile(t *testing.T) {
	c := namedCredential()
	p := policyFixture(t, []Credential{c})
	b, _ := os.ReadFile(p)
	cases := map[string]string{
		"unknown":         strings.Replace(string(b), `"tenant_id"`, `"unknown"`, 1),
		"case alias":      strings.Replace(string(b), `"tenant_id"`, `"Tenant_ID"`, 1),
		"duplicate":       strings.Replace(string(b), `"tenant_id":"tenant-a"`, `"tenant_id":"tenant-a","tenant_id":"tenant-b"`, 1),
		"root duplicate":  `{"credentials":[],"credentials":[]}`,
		"trailing":        string(b) + `{}`,
		"null roles":      strings.Replace(string(b), `["preparer"]`, `null`, 1),
		"null credential": `{"credentials":[null]}`,
		"oversize":        strings.Repeat(" ", maxPolicyBytes+1),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(p, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadPolicy(p); err == nil {
				t.Fatal("accepted malformed policy")
			}
		})
	}
	writePolicy(t, p, []Credential{c})
	if _, err := LoadPolicy(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPolicy(p); err == nil {
		t.Fatal("accepted public file")
	}
	if err := os.Chmod(p, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(filepath.Dir(p), "link.json")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPolicy(link); err == nil {
		t.Fatal("accepted symlink")
	}
	if err := os.Chmod(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPolicy(p); err == nil {
		t.Fatal("accepted public directory")
	}
}
func TestEffectiveScopes(t *testing.T) {
	for _, role := range []string{"preparer", "reviewer", "auditor"} {
		c := namedCredential()
		c.Roles = []string{role}
		i := credentialIdentity(c)
		if !i.HasScope(ScopeEventsRead) || !i.HasScope(ScopeFinanceView) || i.HasScope(ScopeEventsAppend) {
			t.Fatalf("base scope %s", role)
		}
		if i.HasScope(ScopeFinanceApprove) != (role == "reviewer") {
			t.Fatalf("approval scope %s", role)
		}
		if i.HasScope(ScopeFinanceImport) != (role == "preparer") {
			t.Fatalf("import scope %s", role)
		}
		if i.HasScope(ScopeEvidenceExport) != (role != "preparer") {
			t.Fatalf("export scope %s", role)
		}
	}
	c := namedCredential()
	c.Roles = []string{"preparer", "reviewer", "auditor"}
	if err := ValidateCredentials([]Credential{c}); err != nil {
		t.Fatal(err)
	}
	i := credentialIdentity(c)
	if !i.HasScope(ScopeFinanceImport) || !i.HasScope(ScopeFinanceApprove) || i.HasScope(ScopeEventsAppend) {
		t.Fatal("combined roles")
	}
	legacy := credentialIdentity(Credential{TenantID: "a", Role: "writer"})
	if !legacy.HasScope(ScopeEventsAppend) || legacy.RequireNamedScope(ScopeEventsAppend) == nil {
		t.Fatal("legacy named privilege")
	}
	machine := namedCredential()
	machine.Kind = KindMachine
	machine.Roles = nil
	machine.Scopes = []string{ScopeFinanceImport, ScopeFinanceRun, ScopeEventsAppend}
	if err := ValidateCredentials([]Credential{machine}); err != nil {
		t.Fatal(err)
	}
	i = credentialIdentity(machine)
	if i.HasScope(ScopeEventsRead) || i.HasScope(ScopeEvidenceExport) || i.RequireNamedScope(ScopeFinanceRun) != nil {
		t.Fatal("machine permission")
	}
}
func TestFilePolicyCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (FilePolicy{Path: "unused"}).Credentials(ctx); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestPolicyUnsafeAncestors(t *testing.T) {
	root := t.TempDir()
	private := filepath.Join(root, "private")
	if err := os.Mkdir(private, 0700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(private, "auth.json")
	writePolicy(t, p, []Credential{namedCredential()})
	if err := os.Chmod(root, 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPolicy(p); err == nil {
		t.Fatal("accepted writable ancestor")
	}
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(private, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPolicy(filepath.Join(alias, "auth.json")); err == nil {
		t.Fatal("accepted symlink directory")
	}
	// Cleaning and opening must use the same path, including dot components.
	if _, err := LoadPolicy(root + "/alias/../private/auth.json"); err != nil {
		t.Fatal("canonical path failed", err)
	}
}

func TestPolicyFileOwnerPermissions(t *testing.T) {
	p := policyFixture(t, []Credential{namedCredential()})
	for _, mode := range []os.FileMode{0600, 0400, 0700, 0500, 0600 | os.ModeSetuid, 0600 | os.ModeSetgid, 0600 | os.ModeSticky} {
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
		info, statErr := os.Stat(p)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != mode&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) {
			t.Logf("filesystem did not retain requested special mode %v", mode)
			continue
		}
		_, err := LoadPolicy(p)
		allowed := mode == 0600 || mode == 0400
		if (err == nil) != allowed {
			t.Fatalf("mode %v: allowed=%v error=%v", mode, allowed, err)
		}
	}
}
