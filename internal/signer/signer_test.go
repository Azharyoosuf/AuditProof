package signer

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func temp(t *testing.T) string {
	t.Helper()
	p, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func synthetic() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x31}, 32)) }
func fixture(t *testing.T) (truststate.State, receipts.Receipt) {
	t.Helper()
	key := synthetic()
	pub := key.Public().(ed25519.PublicKey)
	domain := ledger.Domain("tenant-a")
	keyring := truststate.Keyring{Format: truststate.KeyringFormat, Domain: domain, TenantID: "tenant-a", Keys: []truststate.Key{{ID: "synthetic-test-only", PublicKey: base64.RawURLEncoding.EncodeToString(pub), Status: "active"}}}
	kd, e := truststate.KeyringDigest(keyring)
	if e != nil {
		t.Fatal(e)
	}
	genesis, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: domain, TenantID: "tenant-a", KeyID: "synthetic-test-only"}, key)
	if e != nil {
		t.Fatal(e)
	}
	gd, e := receipts.Digest(genesis)
	if e != nil {
		t.Fatal(e)
	}
	cursor, e := receipts.Bootstrap(genesis, pub, receipts.Policy{Domain: domain, TenantID: "tenant-a", KeyID: "synthetic-test-only"}, gd)
	if e != nil {
		t.Fatal(e)
	}
	cp, e := auditproof.SignCheckpoint(auditproof.Checkpoint{Domain: domain, TenantID: "tenant-a", Sequence: 1, MerkleRoot: sha(nil), IssuedAt: time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC), KeyID: "synthetic-test-only"}, key)
	if e != nil {
		t.Fatal(e)
	}
	cd, e := truststate.CheckpointDigest(cp)
	if e != nil {
		t.Fatal(e)
	}
	s := truststate.State{Format: truststate.Format, Domain: domain, TenantID: "tenant-a", Keyring: keyring, KeyringSHA256: kd, Receipt: cursor, ReceiptKeySHA256: sha(pub), Checkpoint: cp, CheckpointSHA256: cd, CheckpointKeySHA256: sha(pub)}
	if _, e = truststate.Encode(s); e != nil {
		t.Fatal(e)
	}
	return s, genesis
}
func idle(t *testing.T, s truststate.State, at time.Time) truststate.State {
	t.Helper()
	s.Checkpoint.Sequence++
	s.Checkpoint.IssuedAt = at
	cp, e := auditproof.SignCheckpoint(s.Checkpoint, synthetic())
	if e != nil {
		t.Fatal(e)
	}
	s.Checkpoint = cp
	s.CheckpointSHA256, e = truststate.CheckpointDigest(cp)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func stateSHA(t *testing.T, s truststate.State) string {
	t.Helper()
	d, e := truststate.Digest(s)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func write(t *testing.T, p string, b []byte, mode os.FileMode) {
	t.Helper()
	if _, e := os.Stat(p); e == nil {
		_ = os.Chmod(p, 0600)
	}
	if e := os.WriteFile(p, b, mode); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(p, mode); e != nil {
		t.Fatal(e)
	}
}
func TestPrivateKeysAndNoClobberGeneration(t *testing.T) {
	dir := temp(t)
	key := synthetic()
	pub := key.Public().(ed25519.PublicKey)
	path := filepath.Join(dir, "synthetic.private")
	encoded := base64.RawURLEncoding.EncodeToString(key)
	for _, suffix := range []string{"", "\n"} {
		for _, mode := range []os.FileMode{0600, 0400} {
			write(t, path, []byte(encoded+suffix), mode)
			got, e := LoadPrivate(path, pub)
			if e != nil || !bytes.Equal(got, key) {
				t.Fatal("valid private key", e)
			}
		}
	}
	for name, bad := range map[string]string{"doubleLF": encoded + "\n\n", "CRLF": encoded + "\r\n", "padding": encoded + "=", "whitespace": " " + encoded, "oversize": strings.Repeat("A", 129), "seed-only": base64.RawURLEncoding.EncodeToString(key[:32]), "invalid": "!" + encoded[1:]} {
		t.Run(name, func(t *testing.T) {
			write(t, path, []byte(bad), 0600)
			if _, e := LoadPrivate(path, pub); e == nil {
				t.Fatal("invalid encoding")
			}
		})
	}
	mismatch := append([]byte{}, key...)
	mismatch[63] ^= 1
	write(t, path, []byte(base64.RawURLEncoding.EncodeToString(mismatch)), 0600)
	if _, e := LoadPrivate(path, pub); e == nil {
		t.Fatal("inconsistent seed/public half")
	}
	write(t, path, []byte(encoded), 0600)
	if _, e := LoadPrivate(path, make([]byte, 32)); e == nil {
		t.Fatal("wrong expected public")
	}
	if _, e := LoadPrivate(path, nil); e == nil {
		t.Fatal("missing pin")
	}
	for _, mode := range []os.FileMode{0644, 0700, 0660, 0000} {
		if e := os.Chmod(path, mode); e != nil {
			t.Fatal(e)
		}
		if _, e := LoadPrivate(path, pub); e == nil {
			t.Fatalf("permissions %o", mode)
		}
	}
	os.Chmod(path, 0600)
	link := filepath.Join(dir, "link")
	if e := os.Symlink(path, link); e != nil {
		t.Fatal(e)
	}
	if _, e := LoadPrivate(link, pub); e == nil {
		t.Fatal("symlink private key")
	}
	if _, e := LoadPrivate(dir, pub); e == nil {
		t.Fatal("directory private key")
	}
	genPriv, genPub := filepath.Join(dir, "generated.private"), filepath.Join(dir, "generated.public")
	if e := GenerateKeyFiles(genPriv, genPub); e != nil {
		t.Fatal(e)
	}
	p, e := os.ReadFile(genPub)
	if e != nil {
		t.Fatal(e)
	}
	generatedPub, e := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(string(p), "\n"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = LoadPrivate(genPriv, ed25519.PublicKey(generatedPub)); e != nil {
		t.Fatal(e)
	}
	st, e := os.Stat(genPub)
	if e != nil || st.Mode().Perm() != 0644 {
		t.Fatal("public permissions", e)
	}
	before, _ := os.ReadFile(genPriv)
	if e = GenerateKeyFiles(genPriv, genPub); e == nil {
		t.Fatal("overwrite")
	}
	after, _ := os.ReadFile(genPriv)
	if !bytes.Equal(before, after) {
		t.Fatal("clobbered existing key")
	}
	existing := filepath.Join(dir, "existing.public")
	write(t, existing, []byte("original"), 0644)
	notCreated := filepath.Join(dir, "not-created.private")
	if e = GenerateKeyFiles(notCreated, existing); e == nil {
		t.Fatal("existing public")
	}
	if _, e = os.Stat(notCreated); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("preflight created private key")
	}
	partial := filepath.Join(dir, "partial.private")
	if e = GenerateKeyFiles(partial, filepath.Join(dir, "missing-parent", "public")); e == nil || !strings.Contains(e.Error(), "private file created") {
		t.Fatal("partial generation not reported", e)
	}
	if _, e = LoadPrivate(partial, func() ed25519.PublicKey {
		b, _ := os.ReadFile(partial)
		k, _ := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(string(b), "\n"))
		return ed25519.PrivateKey(k).Public().(ed25519.PublicKey)
	}()); e != nil {
		t.Fatal("partial private remains intact", e)
	}
}
func TestPinnedStrictKeyring(t *testing.T) {
	s, _ := fixture(t)
	b, e := truststate.EncodeKeyring(s.Keyring)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(temp(t), "keyring.json")
	write(t, path, b, 0644)
	if _, e = LoadKeyring(path, sha(b)); e != nil {
		t.Fatal(e)
	}
	for _, pin := range []string{"", strings.Repeat("0", 64), strings.Repeat("A", 64)} {
		if _, e = LoadKeyring(path, pin); e == nil {
			t.Fatal("bad pin")
		}
	}
	for name, bad := range map[string][]byte{"trailing": append(append([]byte{}, b...), '\n'), "duplicate": bytes.Replace(b, []byte(`"tenant_id":"tenant-a"`), []byte(`"tenant_id":"tenant-a","tenant_id":"tenant-a"`), 1), "unknown": bytes.Replace(b, []byte(`"format":`), []byte(`"unknown":0,"format":`), 1), "invalidUTF8": bytes.Replace(b, []byte(`tenant-a`), []byte{0xff}, 1), "oversize": bytes.Repeat([]byte{' '}, (64<<10)+1)} {
		t.Run(name, func(t *testing.T) {
			write(t, path, bad, 0644)
			if _, e := LoadKeyring(path, sha(bad)); e == nil {
				t.Fatal("invalid keyring")
			}
		})
	}
	write(t, path, b, 0644)
	link := path + ".link"
	os.Symlink(path, link)
	if _, e = LoadKeyring(link, sha(b)); e == nil {
		t.Fatal("keyring symlink")
	}
}
func TestLocalStoreCASAndPinnedLoads(t *testing.T) {
	s, _ := fixture(t)
	d := stateSHA(t, s)
	store := LocalStore{Dir: filepath.Join(temp(t), "journal")}
	if _, e := store.Load(d); !errors.Is(e, ErrMissing) {
		t.Fatal("missing", e)
	}
	if e := store.Initialize(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	if e := store.Initialize(context.Background(), s); e != nil {
		t.Fatal("initialize replay", e)
	}
	loaded, e := store.Load(d)
	if e != nil || stateSHA(t, loaded) != d {
		t.Fatal("load", e)
	}
	if _, e = store.Load(""); e == nil {
		t.Fatal("unpinned load")
	}
	if _, e = store.Load(strings.Repeat("0", 64)); !errors.Is(e, ErrConflict) {
		t.Fatal("wrong pin", e)
	}
	next := idle(t, s, s.Checkpoint.IssuedAt.Add(time.Second))
	nd := stateSHA(t, next)
	if e = store.CompareAndSwap(context.Background(), d, next); e != nil {
		t.Fatal(e)
	}
	if e = store.CompareAndSwap(context.Background(), d, next); e != nil {
		t.Fatal("CAS retry", e)
	}
	other := idle(t, s, s.Checkpoint.IssuedAt.Add(2*time.Second))
	if e = store.CompareAndSwap(context.Background(), d, other); !errors.Is(e, ErrConflict) {
		t.Fatal("stale expected", e)
	}
	if e = store.CompareAndSwap(context.Background(), strings.Repeat("0", 64), next); e == nil {
		t.Fatal("idempotent CAS accepted nonexistent previous object")
	}
	if _, e = store.Load(nd); e != nil {
		t.Fatal(e)
	}
	rollback := s
	if e = store.CompareAndSwap(context.Background(), nd, rollback); e == nil {
		t.Fatal("rollback")
	}
	tampered, _ := truststate.Encode(next)
	tampered = append(tampered, ' ')
	write(t, store.object(nd), tampered, 0600)
	if _, e = store.Load(nd); e == nil {
		t.Fatal("object corruption")
	}
}
func TestJournalReservationRecoveryAndConflict(t *testing.T) {
	s, _ := fixture(t)
	d := stateSHA(t, s)
	store := LocalStore{Dir: filepath.Join(temp(t), "journal")}
	if e := store.Initialize(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	next := idle(t, s, s.Checkpoint.IssuedAt.Add(time.Second))
	r := Result{Format: ResultFormat, PreviousStateSHA256: d, Receipts: []receipts.Receipt{}, State: next}
	b, e := EncodeResult(r)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = store.Result(d, s.KeyringSHA256); !errors.Is(e, ErrMissing) {
		t.Fatal("missing result", e)
	}
	// Simulate interruption after durable result publication, before pointer CAS.
	// A restart long after the frozen checkpoint becomes stale must preserve the
	// exact historical signed bytes; freshness is the caller's separate policy.
	if e = store.publish(context.Background(), filepath.Base(store.result(d, s.KeyringSHA256)), b); e != nil {
		t.Fatal(e)
	}
	if _, e = store.Load(d); e != nil {
		t.Fatal("pointer advanced before result recovery", e)
	}
	historicalTime := next.Checkpoint.IssuedAt.Add(365 * 24 * time.Hour)
	if historicalTime.Sub(next.Checkpoint.IssuedAt) < time.Hour {
		t.Fatal("bad elapsed-time fixture")
	}
	recovered, e := (LocalStore{Dir: store.Dir}).Result(d, s.KeyringSHA256)
	if e != nil {
		t.Fatal(e)
	}
	got, e := EncodeResult(recovered)
	if e != nil || !bytes.Equal(got, b) {
		t.Fatal("reservation bytes changed", e)
	}
	if e = store.CommitResult(context.Background(), d, recovered); e != nil {
		t.Fatal(e)
	}
	if e = store.CommitResult(context.Background(), d, recovered); e != nil {
		t.Fatal("completed retry", e)
	}
	after, e := os.ReadFile(store.result(d, s.KeyringSHA256))
	if e != nil || !bytes.Equal(after, b) {
		t.Fatal("rewritten journal", e)
	}
	conflicting := r
	conflicting.State = idle(t, s, s.Checkpoint.IssuedAt.Add(2*time.Second))
	if e = store.CommitResult(context.Background(), d, conflicting); !errors.Is(e, ErrConflict) {
		t.Fatal("same previous changed result", e)
	}
	if _, e = store.Load(stateSHA(t, next)); e != nil {
		t.Fatal("conflict changed current", e)
	}
}
func eventResult(t *testing.T, old truststate.State) Result {
	t.Helper()
	event := ledger.Event{TenantID: old.TenantID, Sequence: 1, ID: "event-1", Actor: "actor", Action: "action", Resource: "resource", OccurredAt: old.Checkpoint.IssuedAt, Data: json.RawMessage(`{"x":1}`)}
	event.HashChain = auditproof.ComputeHashV2(old.Domain, auditproof.GenesisHash, event.Record().Fields...)
	r, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: old.Domain, TenantID: old.TenantID, EventSequence: 1, RecordCount: 1, EventID: event.ID, HeadHash: event.HashChain, PreviousReceiptSHA256: old.Receipt.ReceiptSHA256, KeyID: old.Receipt.KeyID}, synthetic())
	if e != nil {
		t.Fatal(e)
	}
	cursor, e := receipts.Advance(old.Receipt, r, []ledger.Event{event}, synthetic().Public().(ed25519.PublicKey), receipts.Policy{Domain: old.Domain, TenantID: old.TenantID, KeyID: old.Receipt.KeyID})
	if e != nil {
		t.Fatal(e)
	}
	next := idle(t, old, old.Checkpoint.IssuedAt.Add(time.Second))
	next.Receipt = cursor
	next.Checkpoint.RecordCount = 1
	next.Checkpoint.HeadHash = event.HashChain
	next.Checkpoint.MerkleRoot = auditproof.CalculateMerkleRoot([]string{event.HashChain})
	next.Checkpoint, e = auditproof.SignCheckpoint(next.Checkpoint, synthetic())
	if e != nil {
		t.Fatal(e)
	}
	next.CheckpointSHA256, e = truststate.CheckpointDigest(next.Checkpoint)
	if e != nil {
		t.Fatal(e)
	}
	return Result{Format: ResultFormat, PreviousStateSHA256: stateSHA(t, old), Receipts: []receipts.Receipt{r}, State: next}
}
func TestResultBytesAndReceiptCoupling(t *testing.T) {
	old, _ := fixture(t)
	result := eventResult(t, old)
	b, e := EncodeResult(result)
	if e != nil {
		t.Fatal(e)
	}
	decoded, e := DecodeResult(b)
	if e != nil {
		t.Fatal(e)
	}
	again, e := EncodeResult(decoded)
	if e != nil || !bytes.Equal(b, again) {
		t.Fatal("canonical result", e)
	}
	store := LocalStore{Dir: filepath.Join(temp(t), "journal")}
	if e = store.Initialize(context.Background(), old); e != nil {
		t.Fatal(e)
	}
	if e = store.CommitResult(context.Background(), result.PreviousStateSHA256, result); e != nil {
		t.Fatal(e)
	}
	for name, bad := range map[string][]byte{"newline": append(append([]byte{}, b...), '\n'), "duplicate": bytes.Replace(b, []byte(`"format":`), []byte(`"format":"auditproof-signer-result-v1","format":`), 1), "unknown": bytes.Replace(b, []byte(`"format":`), []byte(`"unknown":1,"format":`), 1), "UTF8": bytes.Replace(b, []byte(`tenant-a`), []byte{0xff}, 1), "oversize": bytes.Repeat([]byte{' '}, maxResultBytes+1)} {
		t.Run(name, func(t *testing.T) {
			if _, e := DecodeResult(bad); e == nil {
				t.Fatal("bad result bytes")
			}
		})
	}
	for name, change := range map[string]func(*Result){"format": func(r *Result) { r.Format = "bad" }, "previous": func(r *Result) { r.PreviousStateSHA256 = "bad" }, "cursor digest": func(r *Result) { r.State.Receipt.ReceiptSHA256 = strings.Repeat("0", 64) }, "receipt omitted": func(r *Result) { r.Receipts = nil }, "too many": func(r *Result) { r.Receipts = make([]receipts.Receipt, 1001) }} {
		t.Run(name, func(t *testing.T) {
			r := result
			change(&r)
			fresh := LocalStore{Dir: filepath.Join(temp(t), "journal")}
			if e := fresh.Initialize(context.Background(), old); e != nil {
				t.Fatal(e)
			}
			if e := fresh.CommitResult(context.Background(), result.PreviousStateSHA256, r); e == nil {
				t.Fatal("bad result accepted")
			}
			if _, e := fresh.Load(stateSHA(t, old)); e != nil {
				t.Fatal("failed result moved pointer", e)
			}
		})
	}
}
func TestSymlinksPermissionsAndCancellation(t *testing.T) {
	s, _ := fixture(t)
	d := stateSHA(t, s)
	parent := temp(t)
	bad := filepath.Join(parent, "world")
	if e := os.Mkdir(bad, 0755); e != nil {
		t.Fatal(e)
	}
	if e := (LocalStore{Dir: bad}).Initialize(context.Background(), s); e == nil {
		t.Fatal("insecure directory")
	}
	real := filepath.Join(parent, "real")
	os.Mkdir(real, 0700)
	link := filepath.Join(parent, "link")
	os.Symlink(real, link)
	if e := (LocalStore{Dir: link}).Initialize(context.Background(), s); e == nil {
		t.Fatal("symlink directory")
	}
	store := LocalStore{Dir: filepath.Join(parent, "journal")}
	if e := store.Initialize(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	pointer := filepath.Join(store.Dir, "current")
	if e := os.Remove(pointer); e != nil {
		t.Fatal(e)
	}
	target := filepath.Join(parent, "pointer-target")
	write(t, target, []byte(d+"\n"), 0600)
	os.Symlink(target, pointer)
	if _, e := store.Load(d); e == nil {
		t.Fatal("pointer symlink")
	}
	next := idle(t, s, s.Checkpoint.IssuedAt.Add(time.Second))
	if e := store.CompareAndSwap(context.Background(), d, next); e == nil {
		t.Fatal("CAS pointer symlink")
	}
	still, _ := os.ReadFile(target)
	if string(still) != d+"\n" {
		t.Fatal("symlink target clobbered")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	notCreated := LocalStore{Dir: filepath.Join(parent, "cancelled")}
	if e := notCreated.Initialize(cancelled, s); !errors.Is(e, context.Canceled) {
		t.Fatal("cancelled init", e)
	}
	if _, e := os.Stat(notCreated.Dir); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("cancelled operation created journal")
	}
}

// The helper is a separate OS process, not a goroutine sharing a mutex. Tests
// use only synthetic temporary files; no daemon or database is started.
func TestSignerLocalProcessHelper(t *testing.T) {
	mode := os.Getenv("AUDITPROOF_SIGNER_HELPER")
	if mode == "" {
		return
	}
	dir := os.Getenv("AUDITPROOF_SIGNER_DIR")
	if mode == "hold" {
		unlock, e := acquireLock(context.Background(), filepath.Join(dir, ".lock"))
		if e != nil {
			os.Exit(20)
		}
		defer unlock()
		fmt.Fprintln(os.Stdout, "locked")
		_, _ = io.ReadFull(os.Stdin, make([]byte, 1))
		return
	}
	if mode == "cas" {
		b, e := os.ReadFile(os.Getenv("AUDITPROOF_SIGNER_NEXT"))
		if e != nil {
			os.Exit(21)
		}
		s, e := truststate.Decode(b)
		if e != nil {
			os.Exit(22)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		e = (LocalStore{Dir: dir}).CompareAndSwap(ctx, os.Getenv("AUDITPROOF_SIGNER_PREVIOUS"), s)
		if errors.Is(e, ErrConflict) {
			os.Exit(13)
		}
		if e != nil {
			os.Exit(23)
		}
		return
	}
	os.Exit(24)
}
func helper(t *testing.T, ctx context.Context, mode, dir string) *exec.Cmd {
	t.Helper()
	c := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSignerLocalProcessHelper$")
	c.Env = append(os.Environ(), "AUDITPROOF_SIGNER_HELPER="+mode, "AUDITPROOF_SIGNER_DIR="+dir)
	return c
}
func TestCrossProcessLockCancellationAndCAS(t *testing.T) {
	s, _ := fixture(t)
	d := stateSHA(t, s)
	store := LocalStore{Dir: filepath.Join(temp(t), "journal")}
	if e := store.Initialize(context.Background(), s); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	holder := helper(t, ctx, "hold", store.Dir)
	in, e := holder.StdinPipe()
	if e != nil {
		t.Fatal(e)
	}
	out, e := holder.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = holder.Start(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = in.Close(); _ = holder.Process.Kill() })
	ready := make([]byte, len("locked\n"))
	if _, e = io.ReadFull(out, ready); e != nil || string(ready) != "locked\n" {
		t.Fatal("child lock readiness", e)
	}
	bounded, stop := context.WithTimeout(context.Background(), 30*time.Millisecond)
	e = store.CompareAndSwap(bounded, d, idle(t, s, s.Checkpoint.IssuedAt.Add(time.Second)))
	stop()
	if !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal("cross-process lock cancellation", e)
	}
	in.Close()
	if e = holder.Wait(); e != nil {
		t.Fatal(e)
	}
	var commands []*exec.Cmd
	for i := 0; i < 2; i++ {
		next := idle(t, s, s.Checkpoint.IssuedAt.Add(time.Duration(i+1)*time.Second))
		b, e := truststate.Encode(next)
		if e != nil {
			t.Fatal(e)
		}
		path := filepath.Join(temp(t), "next.json")
		write(t, path, b, 0600)
		child := helper(t, ctx, "cas", store.Dir)
		child.Env = append(child.Env, "AUDITPROOF_SIGNER_NEXT="+path, "AUDITPROOF_SIGNER_PREVIOUS="+d)
		commands = append(commands, child)
		if e = child.Start(); e != nil {
			t.Fatal(e)
		}
	}
	successes, conflicts := 0, 0
	for _, child := range commands {
		e := child.Wait()
		if e == nil {
			successes++
		} else if exit, ok := e.(*exec.ExitError); ok && exit.ExitCode() == 13 {
			conflicts++
		} else {
			t.Fatal("child CAS", e)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatal("cross-process CAS results", successes, conflicts)
	}
}

func TestPolicyScopedReservationsQuarantineOldContext(t *testing.T) {
	old, _ := fixture(t)
	previous := stateSHA(t, old)
	store := LocalStore{Dir: filepath.Join(temp(t), "journal")}
	if e := store.Initialize(context.Background(), old); e != nil {
		t.Fatal(e)
	}
	oldNext := idle(t, old, old.Checkpoint.IssuedAt.Add(time.Second))
	oldResult := Result{Format: ResultFormat, PreviousStateSHA256: previous, State: oldNext}
	oldBytes, e := EncodeResult(oldResult)
	if e != nil {
		t.Fatal(e)
	}
	// The old-policy signer stopped after publishing its result, before CAS.
	if e = store.publish(context.Background(), filepath.Base(store.result(previous, old.KeyringSHA256)), oldBytes); e != nil {
		t.Fatal(e)
	}
	newPrivate := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x42}, 32))
	newPub := newPrivate.Public().(ed25519.PublicKey)
	replacement := oldNext
	replacement.Keyring.Keys = append([]truststate.Key{}, old.Keyring.Keys...)
	replacement.Keyring.Keys[0].Status = "revoked"
	replacement.Keyring.Keys[0].LastSequence = 0
	replacement.Keyring.Keys = append(replacement.Keyring.Keys, truststate.Key{ID: "synthetic-emergency-replacement", PublicKey: base64.RawURLEncoding.EncodeToString(newPub), Status: "active", FirstSequence: 1})
	replacement.KeyringSHA256, e = truststate.KeyringDigest(replacement.Keyring)
	if e != nil {
		t.Fatal(e)
	}
	replacement.Checkpoint.KeyID = "synthetic-emergency-replacement"
	replacement.Checkpoint, e = auditproof.SignCheckpoint(replacement.Checkpoint, newPrivate)
	if e != nil {
		t.Fatal(e)
	}
	replacement.CheckpointSHA256, e = truststate.CheckpointDigest(replacement.Checkpoint)
	if e != nil {
		t.Fatal(e)
	}
	replacement.CheckpointKeySHA256 = sha(newPub)
	newResult := Result{Format: ResultFormat, PreviousStateSHA256: previous, State: replacement}
	if e = store.CommitResult(context.Background(), previous, newResult); e != nil {
		t.Fatal("new independently pinned policy reservation", e)
	}
	for _, policySHA := range []string{old.KeyringSHA256, replacement.KeyringSHA256} {
		if _, e = store.Result(previous, policySHA); e != nil {
			t.Fatal("both policy contexts retained", e)
		}
	}
	oldAgain, e := os.ReadFile(store.result(previous, old.KeyringSHA256))
	if e != nil || !bytes.Equal(oldAgain, oldBytes) {
		t.Fatal("old context overwritten", e)
	}
	if e = store.CommitResult(context.Background(), previous, oldResult); !errors.Is(e, ErrConflict) {
		t.Fatal("quarantined old policy won CAS after new policy", e)
	}
	if _, e = store.Load(stateSHA(t, replacement)); e != nil {
		t.Fatal(e)
	}
	historical, e := store.Historical(previous)
	if e != nil || stateSHA(t, historical) != previous {
		t.Fatal("exact historical object", e)
	}
	if _, e = store.Result(previous, strings.Repeat("0", 64)); !errors.Is(e, ErrMissing) {
		t.Fatal("result lookup fell back to another policy context", e)
	}
	if _, e = store.Historical(""); e == nil {
		t.Fatal("historical load without independent expected digest")
	}
}

func TestConflictingReservationBeforePointerCAS(t *testing.T) {
	old, _ := fixture(t)
	d := stateSHA(t, old)
	store := LocalStore{Dir: filepath.Join(temp(t), "journal")}
	if e := store.Initialize(context.Background(), old); e != nil {
		t.Fatal(e)
	}
	first := Result{Format: ResultFormat, PreviousStateSHA256: d, State: idle(t, old, old.Checkpoint.IssuedAt.Add(time.Second))}
	b, e := EncodeResult(first)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.publish(context.Background(), filepath.Base(store.result(d, old.KeyringSHA256)), b); e != nil {
		t.Fatal(e)
	}
	changed := first
	changed.State = idle(t, old, old.Checkpoint.IssuedAt.Add(2*time.Second))
	if e = store.CommitResult(context.Background(), d, changed); !errors.Is(e, ErrConflict) {
		t.Fatal("changed reservation before pointer CAS", e)
	}
	if _, e = store.Load(d); e != nil {
		t.Fatal("failed reservation advanced pointer", e)
	}
}

func TestDirectCASHonorsReservationAndRejectsObjectSymlinks(t *testing.T) {
	old, _ := fixture(t)
	d := stateSHA(t, old)
	store := LocalStore{Dir: filepath.Join(temp(t), "journal")}
	if e := store.Initialize(context.Background(), old); e != nil {
		t.Fatal(e)
	}
	reserved := Result{Format: ResultFormat, PreviousStateSHA256: d, State: idle(t, old, old.Checkpoint.IssuedAt.Add(time.Second))}
	b, e := EncodeResult(reserved)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.publish(context.Background(), filepath.Base(store.result(d, old.KeyringSHA256)), b); e != nil {
		t.Fatal(e)
	}
	changed := idle(t, old, old.Checkpoint.IssuedAt.Add(2*time.Second))
	if e = store.CompareAndSwap(context.Background(), d, changed); !errors.Is(e, ErrConflict) {
		t.Fatal("direct CAS bypassed reserved signed result", e)
	}
	if _, e = store.Load(d); e != nil {
		t.Fatal("conflict changed pointer", e)
	}
	object := store.object(d)
	original, e := os.ReadFile(object)
	if e != nil {
		t.Fatal(e)
	}
	outside := filepath.Join(temp(t), "object.json")
	write(t, outside, original, 0600)
	if e = os.Remove(object); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(outside, object); e != nil {
		t.Fatal(e)
	}
	if _, e = store.Load(d); e == nil {
		t.Fatal("immutable state object symlink")
	}
	if _, e = store.Historical(d); e == nil {
		t.Fatal("historical object symlink")
	}
}
