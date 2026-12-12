package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
)

func identityTestDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}
func TestIdentityLifecycleAndSecretOutput(t *testing.T) {
	dir := identityTestDir(t)
	policy := filepath.Join(dir, "auth.json")
	tokenPath := filepath.Join(dir, "token")
	run := func(command string, extra ...string) (string, error) {
		var out bytes.Buffer
		args := []string{command, "--policy", policy}
		args = append(args, extra...)
		err := runIdentity(context.Background(), args, &out)
		return out.String(), err
	}
	output, err := run("add", "--principal-id", "alice", "--tenant", "tenant", "--kind", "human", "--roles", "auditor", "--token-file", tokenPath)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(tokenPath)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimSpace(string(raw))
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		t.Fatal("not a 256-bit random token")
	}
	info, _ := os.Stat(tokenPath)
	if info.Mode().Perm() != 0600 {
		t.Fatal("token permissions")
	}
	hash := httpapi.TokenHash(token)
	if strings.Contains(output, token) || strings.Contains(output, hash) {
		t.Fatal("secret output")
	}
	output, err = run("list")
	if err != nil || strings.Contains(output, token) || strings.Contains(output, hash) {
		t.Fatal("list leaked secret or failed")
	}
	before, _ := os.ReadFile(policy)
	if _, err = run("rotate", "--principal-id", "alice", "--token-file", tokenPath); err == nil {
		t.Fatal("overwrote token")
	}
	after, _ := os.ReadFile(policy)
	if string(before) != string(after) {
		t.Fatal("failed rotation modified policy")
	}
	rotated := filepath.Join(dir, "rotated")
	if _, err = run("rotate", "--principal-id", "alice", "--token-file", rotated); err != nil {
		t.Fatal(err)
	}
	p, err := httpapi.LoadPolicy(policy)
	if err != nil || p.Credentials[0].TokenHash == hash {
		t.Fatal("rotation retained hash")
	}
	if _, err = run("update", "--principal-id", "alice", "--roles", "reviewer,auditor"); err != nil {
		t.Fatal(err)
	}
	if _, err = run("revoke", "--principal-id", "alice"); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"rotate", "add", "update"} {
		args := []string{"--principal-id", "alice"}
		if command == "rotate" || command == "add" {
			args = append(args, "--token-file", filepath.Join(dir, "rejected"))
		}
		if command == "add" {
			args = append(args, "--tenant", "tenant", "--kind", "human", "--roles", "auditor")
		}
		if command == "update" {
			args = append(args, "--roles", "auditor")
		}
		if _, err = run(command, args...); err == nil {
			t.Fatalf("accepted revoked %s", command)
		}
	}
	if _, err = os.Stat(filepath.Join(dir, "rejected")); !os.IsNotExist(err) {
		t.Fatal("failed command created token")
	}
}
func TestIdentityConcurrentAddNoLostUpdate(t *testing.T) {
	dir := identityTestDir(t)
	policy := filepath.Join(dir, "auth.json")
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := string(rune('a' + i))
			var out bytes.Buffer
			errs <- runIdentity(context.Background(), []string{"add", "--policy", policy, "--principal-id", id, "--tenant", "tenant", "--kind", "machine", "--scopes", "events:append", "--token-file", filepath.Join(dir, id)}, &out)
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := httpapi.LoadPolicy(policy)
	if err != nil || len(p.Credentials) != 6 {
		t.Fatalf("concurrent additions: %d %v", len(p.Credentials), err)
	}
}
func TestIdentityRejectsUnsafePathsAndArguments(t *testing.T) {
	dir := identityTestDir(t)
	policy := filepath.Join(dir, "auth.json")
	target := filepath.Join(dir, "token")
	args := []string{"add", "--policy", policy, "--principal-id", "alice", "--tenant", "tenant", "--kind", "human", "--roles", "unknown-secret-role", "--token-file", target}
	var out bytes.Buffer
	err := runIdentity(context.Background(), args, &out)
	if err == nil || strings.Contains(err.Error(), "unknown-secret-role") {
		t.Fatal("invalid role accepted or echoed")
	}
	if _, err = os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("invalid grant wrote token")
	}
	if err = os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	args[10] = "auditor"
	if err = runIdentity(context.Background(), args, &out); err == nil {
		t.Fatal("unsafe directory accepted")
	}
}

func TestIdentityPreservesLegacyAndRejectsTokenPolicyAlias(t *testing.T) {
	dir := identityTestDir(t)
	policy := filepath.Join(dir, "auth.json")
	var out bytes.Buffer
	args := []string{"add", "--policy", policy, "--principal-id", "alice", "--tenant", "tenant", "--kind", "human", "--roles", "auditor", "--token-file", policy}
	if err := runIdentity(context.Background(), args, &out); err == nil {
		t.Fatal("token overwrote policy alias")
	}
	if _, err := os.Stat(policy); !os.IsNotExist(err) {
		t.Fatal("alias created policy")
	}
	legacy := httpapi.Credential{TenantID: "tenant", Role: "reader", TokenHash: httpapi.TokenHash("bootstrap")}
	if err := httpapi.UpdatePolicyFile(context.Background(), policy, func(p *httpapi.AuthFile) error { p.Credentials = []httpapi.Credential{legacy}; return nil }); err != nil {
		t.Fatal(err)
	}
	args[len(args)-1] = filepath.Join(dir, "token")
	if err := runIdentity(context.Background(), args, &out); err != nil {
		t.Fatal(err)
	}
	p, err := httpapi.LoadPolicy(policy)
	if err != nil || len(p.Credentials) != 2 || p.Credentials[0].PrincipalID != "" || p.Credentials[0].TokenHash != legacy.TokenHash || p.Credentials[0].Role != "reader" {
		t.Fatal("legacy bootstrap changed")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	args[4] = "bob"
	args[len(args)-1] = filepath.Join(dir, "cancelled")
	if err = runIdentity(cancelled, args, &out); err == nil {
		t.Fatal("cancelled command accepted")
	}
	if _, err = os.Stat(args[len(args)-1]); !os.IsNotExist(err) {
		t.Fatal("cancelled command wrote token")
	}
}
