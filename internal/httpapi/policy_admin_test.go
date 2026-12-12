package httpapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func adminTestPath(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "auth.json")
}
func adminTestCredential(id string) Credential {
	return Credential{PrincipalID: id, TenantID: "tenant", Kind: KindHuman, Roles: []string{"auditor"}, TokenHash: TokenHash(id)}
}
func TestPolicyAdminConcurrentUpdates(t *testing.T) {
	path := adminTestPath(t)
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs <- UpdatePolicyFile(context.Background(), path, func(p *AuthFile) error {
				p.Credentials = append(p.Credentials, adminTestCredential(string(rune('a'+i))))
				return nil
			})
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := LoadPolicy(path)
	if err != nil || len(p.Credentials) != 12 {
		t.Fatalf("lost update: count=%d error=%v", len(p.Credentials), err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("policy permissions")
	}
}
func TestPolicyAdminAtomicFailureAndBindings(t *testing.T) {
	path := adminTestPath(t)
	if err := UpdatePolicyFile(context.Background(), path, func(p *AuthFile) error { p.Credentials = []Credential{adminTestCredential("a")}; return nil }); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	for _, change := range []func(*AuthFile) error{
		func(p *AuthFile) error { p.Credentials[0].TenantID = "other"; return nil },
		func(p *AuthFile) error { p.Credentials = nil; return nil },
		func(p *AuthFile) error { p.Credentials[0].Roles = []string{"unknown"}; return nil },
		func(p *AuthFile) error { return errors.New("callback refused") },
	} {
		if err := UpdatePolicyFile(context.Background(), path, change); err == nil {
			t.Fatal("accepted invalid update")
		}
		after, _ := os.ReadFile(path)
		if string(after) != string(before) {
			t.Fatal("failure changed policy")
		}
	}
	if err := UpdatePolicyFile(context.Background(), path, func(p *AuthFile) error { p.Credentials[0].Revoked = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := UpdatePolicyFile(context.Background(), path, func(p *AuthFile) error { p.Credentials[0].Revoked = false; return nil }); err == nil {
		t.Fatal("resurrected tombstone")
	}
}
func TestPolicyAdminCancellationAndUnsafeLock(t *testing.T) {
	path := adminTestPath(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error)
	go func() {
		done <- UpdatePolicyFile(context.Background(), path, func(p *AuthFile) error {
			close(entered)
			<-release
			p.Credentials = []Credential{adminTestCredential("a")}
			return nil
		})
	}()
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if err := UpdatePolicyFile(ctx, path, func(*AuthFile) error { t.Error("callback under occupied lock"); return nil }); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancel: %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	other := adminTestPath(t)
	if err := os.Symlink(path, other+".lock"); err != nil {
		t.Fatal(err)
	}
	if err := UpdatePolicyFile(context.Background(), other, func(*AuthFile) error { return nil }); err == nil {
		t.Fatal("accepted symlink lock")
	}
}
