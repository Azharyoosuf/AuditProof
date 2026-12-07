package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
)

// Child helper calls the same command handler in a genuinely separate process.
// Clock injection exists only in this test binary, never the production CLI.
func TestSignerCommandWorker(t *testing.T) {
	if os.Getenv("AP_SIGNER_TEST_WORKER") != "1" {
		t.Skip("subprocess helper only")
	}
	var args []string
	if json.Unmarshal([]byte(os.Getenv("AP_SIGNER_TEST_ARGS")), &args) != nil {
		os.Exit(2)
	}
	now, e := time.Parse(time.RFC3339Nano, os.Getenv("AP_SIGNER_TEST_NOW"))
	if e != nil {
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if runAt(ctx, args, os.Stdout, now) != nil {
		_, _ = os.Stderr.WriteString("synthetic signer operation failed\n")
		os.Exit(1)
	}
	os.Exit(0)
}
func TestSignerRejectsIncompleteConfiguration(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}, {"keygen"}, {"sign"}, {"genesis"}} {
		if e := runAt(context.Background(), args, &bytes.Buffer{}, time.Now()); e == nil {
			t.Fatalf("incomplete args accepted: %v", args)
		}
	}
}
func TestSignerPostgres(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("explicit disposable PostgreSQL fixture required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if os.Getenv("AUDITPROOF_TEST_SIGNER_BINARY") == "" {
		binary := filepath.Join(t.TempDir(), "auditproof-signer")
		build := exec.CommandContext(ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-o", binary, ".")
		build.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off")
		if output, e := build.CombinedOutput(); e != nil {
			t.Fatalf("build standalone signer for test: %s", output)
		}
		t.Setenv("AUDITPROOF_TEST_SIGNER_BINARY", binary)
	}
	control, e := pgx.Connect(ctx, base)
	if e != nil {
		t.Fatal(e)
	}
	defer control.Close(context.Background())
	random := make([]byte, 8)
	if _, e = rand.Read(random); e != nil {
		t.Fatal(e)
	}
	suffix := hex.EncodeToString(random)
	dbname := "ap_signer_" + suffix
	readerRole := dbname + "_reader"
	writerRole := dbname + "_writer"
	if _, e = control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbname}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if _, e := control.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{dbname}.Sanitize()+" WITH (FORCE)"); e != nil {
			t.Error(e)
		}
	}()
	for _, role := range []string{readerRole, writerRole} {
		if _, e = control.Exec(ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" LOGIN PASSWORD '"+suffix+"' INHERIT"); e != nil {
			t.Fatal(e)
		}
	}
	// Roles are cluster-scoped; close all pools/connections before dropping them.
	defer func() {
		for _, role := range []string{readerRole, writerRole} {
			if _, e := control.Exec(context.Background(), "DROP ROLE "+pgx.Identifier{role}.Sanitize()); e != nil {
				t.Error(e)
			}
		}
	}()
	u, e := url.Parse(base)
	if e != nil {
		t.Fatal(e)
	}
	u.Path = "/" + dbname
	admin, e := pgx.Connect(ctx, u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer admin.Close(context.Background())
	if e = migrations.Apply(ctx, admin); e != nil {
		t.Fatal(e)
	}
	if _, e = control.Exec(ctx, "GRANT auditproof_reader TO "+pgx.Identifier{readerRole}.Sanitize()+"; GRANT auditproof_app TO "+pgx.Identifier{writerRole}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	maskedAdmin, e := url.Parse(base)
	if e != nil {
		t.Fatal(e)
	}
	maskedAdmin.Path = "/" + dbname
	options := maskedAdmin.Query()
	options.Set("options", "-c role=auditproof_reader")
	maskedAdmin.RawQuery = options.Encode()
	if unsafe, e := ledger.NewReader(ctx, maskedAdmin.String()); e == nil {
		unsafe.Close()
		t.Fatal("signer accepted an administrator masked by SET ROLE")
	}
	options.Set("options", "-c session_authorization=auditproof_reader")
	maskedAdmin.RawQuery = options.Encode()
	if unsafe, e := ledger.NewReader(ctx, maskedAdmin.String()); e == nil {
		unsafe.Close()
		t.Fatal("signer accepted administrator masked by SESSION AUTHORIZATION")
	}
	u.User = url.UserPassword(readerRole, suffix)
	readerURL := u.String()
	u.User = url.UserPassword(writerRole, suffix)
	writerURL := u.String()
	if unsafe, e := ledger.NewReader(ctx, writerURL); e == nil {
		unsafe.Close()
		t.Fatal("signer accepted writer credential")
	}
	reader, e := ledger.NewReader(ctx, readerURL)
	if e != nil {
		t.Fatal(e)
	}
	defer reader.Close()
	writer, e := ledger.New(ctx, writerURL)
	if e != nil {
		t.Fatal(e)
	}
	defer writer.Close()
	// A direct function grant is unsafe even without writer-role membership.
	signature := "auditproof.append_event_v1(text,bigint,text,text,text,text,timestamptz,text,text,text)"
	if _, e = admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION "+signature+" TO "+pgx.Identifier{readerRole}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	unsafe, e := ledger.NewReader(ctx, readerURL)
	if unsafe != nil {
		unsafe.Close()
	}
	if e == nil {
		t.Fatal("signer accepted individual controlled-write grant")
	}
	if _, e = admin.Exec(ctx, "REVOKE EXECUTE ON FUNCTION "+signature+" FROM "+pgx.Identifier{readerRole}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	seed, _ := hex.DecodeString("9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60")
	private := ed25519.NewKeyFromSeed(seed)
	public := private.Public().(ed25519.PublicKey)
	ring := truststate.Keyring{Format: truststate.KeyringFormat, Domain: ledger.Domain("signer-test"), TenantID: "signer-test", Keys: []truststate.Key{{ID: "synthetic-one", PublicKey: base64.RawURLEncoding.EncodeToString(public), Status: "active"}}}
	ringPath := filepath.Join(root, "policy.json")
	keyPath := filepath.Join(root, "private.key")
	stateDir := filepath.Join(root, "journal")
	if e = os.WriteFile(keyPath, []byte(base64.RawURLEncoding.EncodeToString(private)+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	writeRing := func(r truststate.Keyring) string {
		t.Helper()
		b, e := truststate.EncodeKeyring(r)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(ringPath, b, 0600); e != nil {
			t.Fatal(e)
		}
		d, e := truststate.KeyringDigest(r)
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	ringSHA := writeRing(ring)
	now := time.Now().UTC().Truncate(time.Microsecond)
	issued := now.Format(time.RFC3339Nano)
	common := func(mode string) []string {
		return []string{mode, "--tenant", "signer-test", "--keyring", ringPath, "--policy-sha", ringSHA, "--private-key", keyPath, "--state-dir", stateDir, "--issued-at", issued}
	}
	invoke := func(args []string, clock time.Time, wantError bool, useProduction bool) output {
		t.Helper()
		encoded, _ := json.Marshal(args)
		executable, e := os.Executable()
		if e != nil {
			t.Fatal(e)
		}
		command := []string{"-test.run=^TestSignerCommandWorker$"}
		if useProduction {
			binary := os.Getenv("AUDITPROOF_TEST_SIGNER_BINARY")
			if binary == "" {
				t.Fatal("real signer binary must be built by approved fixture harness")
			}
			executable = binary
			command = args
		}
		child := exec.CommandContext(ctx, executable, command...)
		for _, entry := range os.Environ() {
			if !strings.HasPrefix(entry, "AUDITPROOF_TEST_DATABASE_URL=") && !strings.HasPrefix(entry, "AUDITPROOF_SIGNER_DATABASE_URL=") && !strings.HasPrefix(entry, "AP_SIGNER_TEST_") {
				child.Env = append(child.Env, entry)
			}
		}
		child.Env = append(child.Env, "AUDITPROOF_SIGNER_DATABASE_URL="+readerURL, "AP_SIGNER_TEST_WORKER=1", "AP_SIGNER_TEST_ARGS="+string(encoded), "AP_SIGNER_TEST_NOW="+clock.Format(time.RFC3339Nano))
		raw, e := child.CombinedOutput()
		if wantError {
			if e == nil {
				t.Fatal("invalid signer command succeeded")
			}
			if bytes.Contains(raw, []byte(suffix)) || bytes.Contains(raw, []byte(base64.RawURLEncoding.EncodeToString(private))) {
				t.Fatal("signer error leaked credentials/key")
			}
			return output{}
		}
		if e != nil {
			t.Fatalf("signer process failed: %s", raw)
		}
		var result output
		if e = json.Unmarshal(raw, &result); e != nil {
			t.Fatalf("invalid signer output: %v", e)
		}
		if result.Status != "genesis_requires_independent_pin" && result.Status != "locally_signed_pending_custody" {
			t.Fatalf("false custody status: %s", result.Status)
		}
		return result
	}
	genesis := invoke(common("genesis"), now, false, true)
	args := append(common("bootstrap"), "--genesis-sha", genesis.ReceiptSHA256)
	initial := invoke(args, now, false, true)
	if initial.State == nil || !initial.Live {
		t.Fatal("bootstrap state missing")
	}
	for i := 0; i < 2; i++ {
		if _, e = writer.Append(ctx, "signer-test", ledger.Input{ID: fmt.Sprintf("event-%d", i), Actor: "source", Action: "recorded", Resource: "synthetic"}); e != nil {
			t.Fatal(e)
		}
	}
	counts := func() string {
		t.Helper()
		var value string
		if e := admin.QueryRow(ctx, `SELECT concat((SELECT count(*) FROM auditproof.events),':',(SELECT count(*) FROM auditproof.publication_tasks),':',(SELECT count(*) FROM auditproof.publication_work),':',(SELECT pending_count FROM auditproof.publication_admission))`).Scan(&value); e != nil {
			t.Fatal(e)
		}
		return value
	}
	before := counts()
	if _, e = reader.ReaderSnapshot(ctx, "signer-test", 1, 16*1024*1024); e == nil {
		t.Fatal("bounded snapshot silently truncated")
	}
	if _, e = reader.ReaderSnapshot(ctx, "signer-test", 10000, 1); e == nil {
		t.Fatal("bounded snapshot ignored byte limit")
	}
	args = append(common("sign"), "--expected-state-sha", initial.StateSHA256)
	signed := invoke(args, now, false, true)
	if signed.Result == nil || signed.Result.State.Receipt.Sequence != 1 || len(signed.Result.Receipts) != 1 {
		t.Fatal("sign did not advance exactly one event")
	}
	again := invoke(args, now, false, true)
	a, _ := signer.EncodeResult(*signed.Result)
	b, _ := signer.EncodeResult(*again.Result)
	if !bytes.Equal(a, b) || signed.StateSHA256 != again.StateSHA256 {
		t.Fatal("retry changed signed bytes")
	}
	stale := invoke(args, now.Add(2*time.Minute), false, false)
	if stale.Live {
		t.Fatal("stale retry incorrectly live")
	}
	b, _ = signer.EncodeResult(*stale.Result)
	if !bytes.Equal(a, b) {
		t.Fatal("stale recovery refreshed signed result")
	}
	// Simulate a separate journal copy interrupted after result publication but
	// before current CAS, then recover that exact old timestamp/result.
	crashDir := filepath.Join(root, "crash-journal")
	crash := signer.LocalStore{Dir: crashDir}
	if e = crash.Initialize(ctx, *initial.State); e != nil {
		t.Fatal(e)
	}
	journalBytes, e := signer.EncodeResult(*signed.Result)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(crashDir, "result-"+initial.StateSHA256+"-"+ringSHA+".json")
	if e = os.WriteFile(path, journalBytes, 0600); e != nil {
		t.Fatal(e)
	}
	originalDir := stateDir
	stateDir = crashDir
	recovered := invoke(append(common("sign"), "--expected-state-sha", initial.StateSHA256), now.Add(2*time.Minute), false, false)
	if recovered.Live || recovered.StateSHA256 != signed.StateSHA256 {
		t.Fatal("interrupted stale journal recovery changed identity")
	}
	stateDir = originalDir
	// Re-evaluate actual time after I/O/CAS rather than reporting a start-time
	// freshness decision as live forever.
	clockDir := filepath.Join(root, "clock-journal")
	if e = (signer.LocalStore{Dir: clockDir}).Initialize(ctx, *initial.State); e != nil {
		t.Fatal(e)
	}
	stateDir = clockDir
	t.Setenv("AUDITPROOF_SIGNER_DATABASE_URL", readerURL)
	clockCalls := 0
	var clockOutput bytes.Buffer
	if e = runWithClock(ctx, append(common("sign"), "--expected-state-sha", initial.StateSHA256), &clockOutput, func() time.Time {
		clockCalls++
		if clockCalls > 2 {
			return now.Add(2 * time.Minute)
		}
		return now
	}); e != nil {
		t.Fatal(e)
	}
	var clockResult output
	if e = json.Unmarshal(clockOutput.Bytes(), &clockResult); e != nil || clockResult.Live {
		t.Fatal("signer reported start-time freshness after elapsed I/O")
	}
	stateDir = originalDir
	// Emergency policy change preserves the old unaccepted reservation and
	// selects a new policy context only while expected current is still old.
	emergencyDir := filepath.Join(root, "emergency-journal")
	if e = (signer.LocalStore{Dir: emergencyDir}).Initialize(ctx, *initial.State); e != nil {
		t.Fatal(e)
	}
	oldPolicySHA := ringSHA
	oldJournalPath := filepath.Join(emergencyDir, "result-"+initial.StateSHA256+"-"+oldPolicySHA+".json")
	if e = os.WriteFile(oldJournalPath, journalBytes, 0600); e != nil {
		t.Fatal(e)
	}
	oldRing := ring
	oldRing.Keys = append([]truststate.Key(nil), ring.Keys...)
	emergencyKey := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{11}, 32))
	ring.Keys[0].Status = "revoked"
	ring.Keys[0].LastSequence = 0
	ring.Keys = append(ring.Keys, truststate.Key{ID: "emergency", PublicKey: base64.RawURLEncoding.EncodeToString(emergencyKey.Public().(ed25519.PublicKey)), Status: "active", FirstSequence: 1})
	ringSHA = writeRing(ring)
	if e = os.WriteFile(keyPath, []byte(base64.RawURLEncoding.EncodeToString(emergencyKey)), 0600); e != nil {
		t.Fatal(e)
	}
	stateDir = emergencyDir
	emergency := invoke(append(common("sign"), "--expected-state-sha", initial.StateSHA256), now, false, true)
	if emergency.Result.State.Receipt.KeyID != "emergency" {
		t.Fatal("emergency policy fell back to revoked reservation")
	}
	preserved, e := os.ReadFile(oldJournalPath)
	if e != nil || !bytes.Equal(preserved, journalBytes) {
		t.Fatal("old policy reservation overwritten")
	}
	history, e := reader.ReaderSnapshot(ctx, "signer-test", 10000, 16*1024*1024)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = truststate.RecoverAdvance(*initial.State, signed.Result.Receipts, signed.Result.State.Checkpoint, history, truststate.Policy{Keyring: ring, Now: now, MaxAge: time.Minute, MaxFutureSkew: 5 * time.Second}); e == nil {
		t.Fatal("revoked old pending result accepted under new policy")
	}
	// Original journal already advanced under old policy: never roll it back.
	stateDir = originalDir
	invoke(append(common("sign"), "--expected-state-sha", initial.StateSHA256), now, true, true)
	if _, e = (signer.LocalStore{Dir: originalDir}).Load(signed.StateSHA256); e != nil {
		t.Fatal("emergency conflict changed current pointer")
	}
	ring = oldRing
	ringSHA = writeRing(ring)
	if e = os.WriteFile(keyPath, []byte(base64.RawURLEncoding.EncodeToString(private)), 0600); e != nil {
		t.Fatal(e)
	}
	// Fresh follow-up catches up event2; old stale state cannot deadlock recovery.
	now = time.Now().UTC().Truncate(time.Microsecond)
	issued = now.Format(time.RFC3339Nano)
	second := invoke(append(common("sign"), "--expected-state-sha", signed.StateSHA256), now, false, true)
	if !second.Live || second.Result.State.Receipt.Sequence != 2 {
		t.Fatal("fresh catch-up failed")
	}
	idle := invoke(append(common("sign"), "--expected-state-sha", second.StateSHA256), now, false, true)
	if len(idle.Result.Receipts) != 0 || idle.Result.State.Receipt != second.Result.State.Receipt {
		t.Fatal("idle checkpoint invented receipt")
	}
	// Rotate the active key after receipt2, while the tenant is idle.
	seed2 := bytes.Repeat([]byte{7}, 32)
	private2 := ed25519.NewKeyFromSeed(seed2)
	ring.Keys[0].Status = "retired"
	ring.Keys[0].LastSequence = 2
	ring.Keys = append(ring.Keys, truststate.Key{ID: "synthetic-two", PublicKey: base64.RawURLEncoding.EncodeToString(private2.Public().(ed25519.PublicKey)), Status: "active", FirstSequence: 3})
	ringSHA = writeRing(ring)
	if e = os.WriteFile(keyPath, []byte(base64.RawURLEncoding.EncodeToString(private2)), 0600); e != nil {
		t.Fatal(e)
	}
	rotated := invoke(append(common("sign"), "--expected-state-sha", idle.StateSHA256), now, false, true)
	if rotated.Result.State.Checkpoint.KeyID != "synthetic-two" || rotated.Result.State.Receipt.KeyID != "synthetic-one" {
		t.Fatal("idle rotation changed receipt identity")
	}
	// Revoke checkpoint-only key before any new receipt and rotate again.
	private3 := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, 32))
	ring.Keys[1].Status = "revoked"
	ring.Keys[1].LastSequence = 2 // empty receipt range First3,Last2
	ring.Keys = append(ring.Keys, truststate.Key{ID: "synthetic-three", PublicKey: base64.RawURLEncoding.EncodeToString(private3.Public().(ed25519.PublicKey)), Status: "active", FirstSequence: 3})
	ringSHA = writeRing(ring)
	if e = os.WriteFile(keyPath, []byte(base64.RawURLEncoding.EncodeToString(private3)), 0600); e != nil {
		t.Fatal(e)
	}
	revoke := invoke(append(common("sign"), "--expected-state-sha", rotated.StateSHA256), now, false, true)
	if revoke.Result.State.Checkpoint.KeyID != "synthetic-three" {
		t.Fatal("checkpoint-only revocation stuck")
	}
	// Stolen wrong private key cannot sign under the public policy pin.
	if e = os.WriteFile(keyPath, []byte(base64.RawURLEncoding.EncodeToString(private)), 0600); e != nil {
		t.Fatal(e)
	}
	invoke(append(common("sign"), "--expected-state-sha", revoke.StateSHA256), now, true, true)
	if after := counts(); after != before {
		t.Fatalf("signer mutated audit/jobs: %s -> %s", before, after)
	}
	if _, e = reader.ReaderSnapshot(ctx, "signer-test", 0, 1); !errors.Is(e, ledger.ErrInvalidInput) {
		t.Fatal("invalid snapshot bounds")
	}
}
