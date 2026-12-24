package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/mfa"
)

func TestMFAKeygenPrivateNewFileAndNoSecretOutput(t *testing.T) {
	dir := identityTestDir(t)
	path := filepath.Join(dir, "mfa.key")
	var out bytes.Buffer
	if err := runMFA(context.Background(), []string{"keygen", "--key-file", path}, &out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	secret := strings.TrimSpace(string(data))
	key, err := base64.RawURLEncoding.DecodeString(secret)
	if err != nil || len(key) != 32 {
		t.Fatal("invalid key")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("key must be private")
	}
	if strings.Contains(out.String(), secret) {
		t.Fatal("secret printed")
	}
	if err = runMFA(context.Background(), []string{"keygen", "--key-file", path}, &out); err == nil {
		t.Fatal("overwrote key")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(data, after) {
		t.Fatal("existing key changed")
	}
	symlink := filepath.Join(dir, "link")
	if err = os.Symlink(path, symlink); err != nil {
		t.Fatal(err)
	}
	if _, err = readMFAKey(symlink); err == nil {
		t.Fatal("accepted symlink")
	}
	if err = os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = readMFAKey(path); err == nil {
		t.Fatal("accepted public key file")
	}
}
func mfaTestPolicy(t *testing.T, required bool) string {
	t.Helper()
	p := filepath.Join(identityTestDir(t), "auth.json")
	b, err := json.Marshal(httpapi.AuthFile{HumanMFARequired: required, Credentials: []httpapi.Credential{{TenantID: "tenant", PrincipalID: "person", Kind: httpapi.KindHuman, Roles: []string{"auditor"}, TokenHash: httpapi.TokenHash("human")}, {TenantID: "tenant", PrincipalID: "machine", Kind: httpapi.KindMachine, Scopes: []string{httpapi.ScopeEventsAppend}, TokenHash: httpapi.TokenHash("machine")}, {TenantID: "tenant", PrincipalID: "revoked", Kind: httpapi.KindHuman, Roles: []string{"auditor"}, TokenHash: httpapi.TokenHash("revoked"), Revoked: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(p, b, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestMFAOperatorPolicyAndAcknowledgement(t *testing.T) {
	t.Setenv("AUDITPROOF_MFA_ADMIN_DATABASE_URL", "")
	ctx := context.Background()
	policy := mfaTestPolicy(t, true)
	subject, err := mfaHuman(ctx, policy, "tenant", "person")
	if err != nil || subject.TokenHash != httpapi.TokenHash("human") {
		t.Fatal("human binding", err)
	}
	for _, target := range [][2]string{{"other", "person"}, {"tenant", "machine"}, {"tenant", "revoked"}, {"tenant", "missing"}} {
		if _, err = mfaHuman(ctx, policy, target[0], target[1]); err == nil {
			t.Fatalf("accepted %v", target)
		}
	}
	ticket := filepath.Join(identityTestDir(t), "ticket")
	base := []string{"enroll", "--policy", policy, "--tenant", "tenant", "--principal-id", "person", "--ticket-file", ticket}
	for _, extra := range [][]string{nil, {"--identity-verified"}, {"--identity-verified", "--verification-reference", "operator reference"}, {"--identity-verified", "--verification-reference", "line\nbreak"}, {"--key-file", "wrong-command-flag"}} {
		args := append(append([]string{}, base...), extra...)
		var out bytes.Buffer
		if err = runMFA(ctx, args, &out); err == nil {
			t.Fatal("enrollment unexpectedly succeeded without admin database")
		}
		if out.Len() != 0 {
			t.Fatal("failed enrollment printed success")
		}
		if _, err = os.Lstat(ticket); !os.IsNotExist(err) {
			t.Fatal("failed preconditions created capability")
		}
	}
}
func TestMFAEnableFailurePreservesPolicy(t *testing.T) {
	t.Setenv("AUDITPROOF_MFA_ADMIN_DATABASE_URL", "")
	ctx := context.Background()
	policy := mfaTestPolicy(t, false)
	key := filepath.Join(identityTestDir(t), "key")
	var out bytes.Buffer
	if err := runMFA(ctx, []string{"keygen", "--key-file", key}, &out); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(policy)
	for _, rp := range []string{"localhost", "https://localhost", "127.0.0.1"} {
		err := runMFA(ctx, []string{"enable", "--policy", policy, "--key-file", key, "--rp-id", rp, "--origin", "http://localhost:8080"}, &out)
		if err == nil {
			t.Fatal("enable succeeded without admin database")
		}
		after, _ := os.ReadFile(policy)
		if !bytes.Equal(before, after) {
			t.Fatal("failed enable changed policy")
		}
	}
}
func TestMFACancellationAndFlagScoping(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runMFA(ctx, []string{"keygen"}, &bytes.Buffer{}); err != context.Canceled {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"unknown"}, {"keygen", "--key-file", "unused", "--recovery"}, {"keygen", "--key-file", "unused", "unexpected"}} {
		if err := runMFA(context.Background(), args, &bytes.Buffer{}); err == nil {
			t.Fatal("accepted invalid command")
		}
	}
}

func TestIdentityCommandsPreserveRequiredMFAMarker(t *testing.T) {
	ctx := context.Background()
	policy := mfaTestPolicy(t, true)
	dir := identityTestDir(t)
	commands := [][]string{
		{"add", "--tenant", "tenant", "--principal-id", "new-person", "--kind", "human", "--roles", "auditor", "--token-file", filepath.Join(dir, "initial")},
		{"rotate", "--principal-id", "new-person", "--token-file", filepath.Join(dir, "rotated")},
		{"update", "--principal-id", "new-person", "--roles", "reviewer"},
		{"list"},
		{"revoke", "--principal-id", "new-person"},
	}
	for _, args := range commands {
		args = append(args, "--policy", policy)
		if err := runIdentity(ctx, args, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		p, err := httpapi.LoadPolicy(policy)
		if err != nil || !p.HumanMFARequired {
			t.Fatalf("%s cleared MFA marker: %v", args[0], err)
		}
	}
}

func TestMFAStartupPolicyAndConfigMustAgree(t *testing.T) {
	ctx := context.Background()
	enabled := httpapi.FilePolicy{Path: mfaTestPolicy(t, true)}
	reference := httpapi.FilePolicy{Path: mfaTestPolicy(t, false)}
	key := filepath.Join(identityTestDir(t), "key")
	if err := runMFA(ctx, []string{"keygen", "--key-file", key}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if cfg, err := prepareMFA(ctx, reference, false, "", "", "http://localhost:8080"); err != nil || cfg != nil {
		t.Fatal("reference configuration denied", err)
	}
	if cfg, err := prepareMFA(ctx, enabled, true, "localhost", key, "http://localhost:8080"); err != nil || cfg == nil {
		t.Fatal("required configuration denied", err)
	}
	cases := []struct {
		policy          httpapi.FilePolicy
		required        bool
		rp, key, origin string
	}{
		{enabled, false, "", "", "http://localhost:8080"},
		{reference, true, "localhost", key, "http://localhost:8080"},
		{reference, false, "localhost", key, "http://localhost:8080"},
		{enabled, true, "", key, "http://localhost:8080"},
		{enabled, true, "localhost", "", "http://localhost:8080"},
		{enabled, true, "example.com", key, "http://localhost:8080"},
		{httpapi.FilePolicy{Path: filepath.Join(identityTestDir(t), "missing")}, false, "", "", "http://localhost:8080"},
	}
	for i, c := range cases {
		if _, err := prepareMFA(ctx, c.policy, c.required, c.rp, c.key, c.origin); err == nil {
			t.Fatalf("case %d allowed configuration mismatch", i)
		}
	}
}

func TestMFAEnableReportsInitializationBeforePolicyFailure(t *testing.T) {
	policy := mfaTestPolicy(t, false)
	before, err := os.ReadFile(policy)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	initialized := false
	err = enableMFAPolicy(ctx, policy, mfa.Realm{}, func(context.Context, mfa.Realm) error {
		initialized = true
		// Inject cancellation after initialization commits and before policy replacement.
		cancel()
		return nil
	})
	if !initialized || err == nil {
		t.Fatal("missing partial activation failure")
	}
	for _, guidance := range []string{"realm initialized", "outcome is uncertain", "Preserve the MFA state key", "inspect human_mfa_required", "same RP ID, origin and state key"} {
		if !strings.Contains(err.Error(), guidance) {
			t.Fatalf("missing recovery guidance %q: %v", guidance, err)
		}
	}
	after, err := os.ReadFile(policy)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("cancellation changed the live policy")
	}
	// Retrying the same installation can finish the policy activation.
	if err = enableMFAPolicy(context.Background(), policy, mfa.Realm{}, func(context.Context, mfa.Realm) error { return nil }); err != nil {
		t.Fatal(err)
	}
	active, err := httpapi.LoadPolicy(policy)
	if err != nil || !active.HumanMFARequired {
		t.Fatal("retry did not activate policy", err)
	}
}

func TestMFAEnableInitializationErrorRedacted(t *testing.T) {
	policy := mfaTestPolicy(t, false)
	err := enableMFAPolicy(context.Background(), policy, mfa.Realm{}, func(context.Context, mfa.Realm) error { return errors.New("private connection credentials") })
	if err == nil || strings.Contains(err.Error(), "private connection credentials") || strings.Contains(err.Error(), "realm initialized") {
		t.Fatalf("incorrect initialization diagnostic: %v", err)
	}
	active, loadErr := httpapi.LoadPolicy(policy)
	if loadErr != nil || active.HumanMFARequired {
		t.Fatal("failed initialization activated policy", loadErr)
	}
}
