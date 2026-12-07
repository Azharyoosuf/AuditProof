package integration_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

// Contains restricted publisher credentials and PUBLIC signer material only.
// The parent-only synthetic signing key is never serialized into this file.
type recoveryChildConfig struct {
	PublisherURL, Root, Tenant, GenesisStateSHA, Boundary, Output string
	Keyring                                                       truststate.Keyring
	CustodyConfig                                                 vault.Config
	Until                                                         time.Time
}

func recoveryBoundary(boundary, want string) {
	if boundary != want {
		return
	}
	fmt.Println("REC35-READY")
	select {}
}

type recoveryProcessQueue struct {
	store    *ledger.PublicationStore
	boundary string
}

func (q *recoveryProcessQueue) Claim(ctx context.Context, tenant, owner string, ttl time.Duration) (ledger.PublicationLease, error) {
	return q.store.Claim(ctx, tenant, owner, ttl)
}
func (q *recoveryProcessQueue) Snapshot(ctx context.Context, tenant string) ([]ledger.Event, error) {
	return q.store.Snapshot(ctx, tenant)
}
func (q *recoveryProcessQueue) Release(ctx context.Context, l ledger.PublicationLease) error {
	return q.store.Release(ctx, l)
}
func (q *recoveryProcessQueue) Complete(ctx context.Context, l ledger.PublicationLease, c ledger.PublicationCompletion, promote func(context.Context) error) error {
	e := q.store.Complete(ctx, l, c, func(ctx context.Context) error {
		recoveryBoundary(q.boundary, "REC35-P3") // All artifact readbacks and validation completed.
		if e := promote(ctx); e != nil {
			return e
		}
		recoveryBoundary(q.boundary, "REC35-P4")
		return nil
	})
	if e == nil {
		recoveryBoundary(q.boundary, "REC35-P5")
	}
	return e
}
func TestRecoveryProcessChild(t *testing.T) {
	path := os.Getenv("AUDITPROOF_RECOVERY_CHILD_CONFIG")
	if path == "" {
		t.Skip("parent subprocess helper")
	}
	info, e := os.Stat(path)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private child configuration required")
	}
	body, e := os.ReadFile(path)
	if e != nil {
		t.Fatal("read child configuration")
	}
	var c recoveryChildConfig
	if json.Unmarshal(body, &c) != nil {
		t.Fatal("decode child configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	store, e := ledger.NewPublisher(ctx, c.PublisherURL)
	if e != nil {
		t.Fatal("construct child publisher")
	}
	defer store.Close()
	custody := &recoveryCustody{Config: c.CustodyConfig, Dir: filepath.Join(c.Root, "custody")}
	custody.hook = func(stage string) {
		if stage == "before-upload" {
			recoveryBoundary(c.Boundary, "REC35-P1")
		}
		if stage == "after-upload" {
			recoveryBoundary(c.Boundary, "REC35-P2")
		}
	}
	worker := &publication.Worker{Queue: &recoveryProcessQueue{store: store, boundary: c.Boundary}, Journal: publication.LocalJournal{Dir: filepath.Join(c.Root, "accepted"), TenantID: c.Tenant, GenesisStateSHA256: c.GenesisStateSHA}, Source: signer.LocalStore{Dir: filepath.Join(c.Root, "public-signer-results")}, Custody: custody, TenantID: c.Tenant, GenesisStateSHA256: c.GenesisStateSHA, Owner: strings.Repeat("b", 64), Keyring: c.Keyring, RetainUntil: c.Until, LeaseTTL: 30 * time.Second, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	accepted, e := worker.RunOnce(ctx)
	if c.Boundary == "retry-completed" {
		if !errors.Is(e, publication.ErrPending) {
			t.Fatal("completed retry generated evidence or failed unexpectedly")
		}
		fmt.Println("REC35-DONE")
		return
	}
	if e != nil {
		t.Fatal("fresh worker recovery failed", e)
	}
	encoded, e := publication.EncodeAccepted(accepted)
	if e != nil {
		t.Fatal(e)
	}
	if recoveryWrite(c.Output, encoded) != nil {
		t.Fatal("persist public recovery result")
	}
	fmt.Println("REC35-DONE")
}
func recoveryStartChild(t *testing.T, f *recoveryFixture, boundary string) (*exec.Cmd, <-chan string) {
	t.Helper()
	c := recoveryChildConfig{PublisherURL: f.PublisherURL, Root: f.Root, Tenant: f.Tenant, GenesisStateSHA: f.GenesisStateSHA, Boundary: boundary, Output: filepath.Join(f.Root, "recovered.json"), Keyring: f.Policy.Keyring, CustodyConfig: f.Custody.Config, Until: f.Until}
	body, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(f.Root, "child-"+boundary+".json")
	if e = recoveryWrite(path, body); e != nil {
		t.Fatal(e)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(exe, "-test.run=^TestRecoveryProcessChild$", "-test.timeout=95s")
	// Deliberately exclude admin/app credentials and unrelated environment secrets.
	cmd.Env = []string{"AUDITPROOF_RECOVERY_CHILD_CONFIG=" + path, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir()}
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	cmd.Stderr = io.Discard
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	signals := make(chan string, 8)
	go func() {
		defer close(signals)
		s := bufio.NewScanner(pipe)
		for s.Scan() {
			if s.Text() == "REC35-READY" || s.Text() == "REC35-DONE" {
				signals <- s.Text()
			}
		}
	}()
	return cmd, signals
}
func recoveryAwait(t *testing.T, signals <-chan string, want string) {
	t.Helper()
	select {
	case got, ok := <-signals:
		if !ok || got != want {
			t.Fatal("child stopped without expected bounded marker", want)
		}
	case <-time.After(45 * time.Second):
		t.Fatal("child boundary timeout", want)
	}
}
func recoveryDurableFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files, e := filepath.Glob(filepath.Join(dir, "*.object"))
	if e != nil {
		t.Fatal(e)
	}
	out := map[string][]byte{}
	for _, p := range files {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		out[p] = b
	}
	return out
}
func TestRecoveryProcessBoundaries(t *testing.T) {
	for _, boundary := range []string{"REC35-P1", "REC35-P2", "REC35-P3", "REC35-P4", "REC35-P5"} {
		t.Run(boundary, func(t *testing.T) {
			f := newRecoveryFixture(t)
			f.Append(t, "recovery-event")
			frozen := f.Sign(t, true)
			frozenBytes, e := signer.EncodeResult(frozen)
			if e != nil {
				t.Fatal(e)
			}
			initial, e := f.Journal.Current(f.Ctx, f.Tenant)
			if e != nil {
				t.Fatal(e)
			}
			initialBytes, e := publication.EncodeAccepted(initial)
			if e != nil {
				t.Fatal(e)
			}
			baseWrites := f.Custody.Writes()
			cmd, signals := recoveryStartChild(t, f, boundary)
			recoveryAwait(t, signals, "REC35-READY")
			if e = cmd.Process.Kill(); e != nil {
				t.Fatal(e)
			}
			e = cmd.Wait()
			var exit *exec.ExitError
			if !errors.As(e, &exit) {
				t.Fatal("child was not killed")
			}
			status, ok := exit.Sys().(syscall.WaitStatus)
			if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
				t.Fatal("expected actual SIGKILL")
			}
			events, pending, completions := f.Counts(t)
			wantPending, wantCompletions := int64(1), int64(0)
			if boundary == "REC35-P5" {
				wantPending, wantCompletions = 0, 1
			}
			if events != 1 || pending != wantPending || completions != wantCompletions {
				t.Fatal("killed boundary accounting", events, pending, completions)
			}
			killed, e := f.Journal.Current(f.Ctx, f.Tenant)
			if e != nil {
				t.Fatal(e)
			}
			killedBytes, e := publication.EncodeAccepted(killed)
			if e != nil {
				t.Fatal(e)
			}
			advanced := boundary == "REC35-P4" || boundary == "REC35-P5"
			if bytes.Equal(initialBytes, killedBytes) == advanced {
				t.Fatal("accepted pointer advanced at wrong boundary")
			}
			originalFiles := recoveryDurableFiles(t, f.Custody.Dir)
			if boundary == "REC35-P1" && f.Custody.Writes() != baseWrites {
				t.Fatal("preupload kill wrote artifacts")
			}
			if boundary == "REC35-P2" && f.Custody.Writes() != baseWrites+1 {
				t.Fatal("durable first upload boundary missing")
			}
			if boundary == "REC35-P4" {
				// Observe the actual database-clock expiry, no fixture expiry mutation here.
				var expires time.Time
				if e = f.Admin.QueryRow(f.Ctx, `SELECT expires_at FROM auditproof.publication_tenants WHERE tenant_id=$1`, f.Tenant).Scan(&expires); e != nil {
					t.Fatal(e)
				}
				if _, e = f.Worker(strings.Repeat("c", 64)).RunOnce(f.Ctx); !errors.Is(e, ledger.ErrLeaseBusy) {
					t.Fatal("live killed lease did not fence replacement", e)
				}
				deadline := time.Now().Add(35 * time.Second)
				for {
					var expired bool
					if e = f.Admin.QueryRow(f.Ctx, `SELECT expires_at<=clock_timestamp() FROM auditproof.publication_tenants WHERE tenant_id=$1`, f.Tenant).Scan(&expired); e != nil {
						t.Fatal(e)
					}
					if expired {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("real 30s lease did not expire")
					}
					time.Sleep(100 * time.Millisecond)
				}
				t.Log("observed real 30-second database-clock lease expiry", expires.UTC().Format(time.RFC3339))
			} else if boundary != "REC35-P5" {
				// Explicit fixture-only fast-forward; not a real-time lease expiry claim.
				if _, e = f.Admin.Exec(f.Ctx, `UPDATE auditproof.publication_tenants SET expires_at=clock_timestamp()-interval '1 second' WHERE tenant_id=$1`, f.Tenant); e != nil {
					t.Fatal(e)
				}
				t.Log("controlled fixture expiry via admin SQL")
			}
			mode := "recover"
			if boundary == "REC35-P5" {
				mode = "retry-completed"
			}
			replacement, done := recoveryStartChild(t, f, mode)
			recoveryAwait(t, done, "REC35-DONE")
			if e = replacement.Wait(); e != nil {
				t.Fatal("replacement child unsuccessful")
			}
			events, pending, completions = f.Counts(t)
			if events != 1 || pending != 0 || completions != 1 {
				t.Fatal("replacement duplicated event/completion/accounting", events, pending, completions)
			}
			current, e := f.Journal.Current(f.Ctx, f.Tenant)
			if e != nil {
				t.Fatal(e)
			}
			currentBytes, e := publication.EncodeAccepted(current)
			if e != nil {
				t.Fatal(e)
			}
			if advanced && !bytes.Equal(killedBytes, currentBytes) {
				t.Fatal("replacement changed surviving accepted bytes or version refs")
			}
			if current.Result == nil {
				t.Fatal("missing frozen result")
			}
			actual, e := signer.EncodeResult(*current.Result)
			if e != nil || !bytes.Equal(actual, frozenBytes) {
				t.Fatal("replacement changed frozen signer bytes")
			}
			for path, body := range originalFiles {
				got, e := os.ReadFile(path)
				if e != nil || !bytes.Equal(got, body) {
					t.Fatal("replacement changed original custody bytes/version refs")
				}
			}
			if f.Custody.Writes() != baseWrites+3 {
				t.Fatal("divergent or duplicate durable object versions", f.Custody.Writes(), baseWrites)
			}
			var refs string
			if e = f.Admin.QueryRow(f.Ctx, `SELECT references_json FROM auditproof.publication_completions WHERE tenant_id=$1`, f.Tenant).Scan(&refs); e != nil {
				t.Fatal(e)
			}
			var stored struct {
				References []publication.ArtifactRef `json:"references"`
			}
			if json.Unmarshal([]byte(refs), &stored) != nil {
				t.Fatal("completion refs invalid")
			}
			left, _ := json.Marshal(stored.References)
			right, _ := json.Marshal(current.References)
			if !bytes.Equal(left, right) {
				t.Fatal("SQL and protected accepted references differ")
			}
		})
	}
}
