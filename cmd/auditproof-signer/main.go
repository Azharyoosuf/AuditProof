// Command auditproof-signer is an operator-only, one-shot signing process.
// It exposes no HTTP/socket service and never marks local output anchored.
package main

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"math"
	"os"
	"os/signal"
	"syscall"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

type output struct {
	Status        string            `json:"status"`
	Live          bool              `json:"live"`
	StateSHA256   string            `json:"state_sha256,omitempty"`
	ReceiptSHA256 string            `json:"receipt_sha256,omitempty"`
	Receipt       *receipts.Receipt `json:"receipt,omitempty"`
	State         *truststate.State `json:"state,omitempty"`
	Result        *signer.Result    `json:"result,omitempty"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := runWithClock(ctx, os.Args[1:], os.Stdout, func() time.Time { return time.Now().UTC() }); err != nil {
		// Do not print nested connection errors, key bytes or customer input.
		_, _ = io.WriteString(os.Stderr, "auditproof-signer: operation failed; check operator policy, permissions and trusted state\n")
		os.Exit(1)
	}
}
func runAt(ctx context.Context, args []string, out io.Writer, now time.Time) error {
	return runWithClock(ctx, args, out, func() time.Time { return now })
}

func runWithClock(ctx context.Context, args []string, out io.Writer, clock func() time.Time) error {
	now := clock()
	if len(args) == 0 {
		return errors.New("signer command required")
	}
	mode := args[0]
	if mode != "genesis" && mode != "bootstrap" && mode != "sign" && mode != "keygen" {
		return errors.New("unknown signer command")
	}
	f := flag.NewFlagSet("auditproof-signer "+mode, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	tenant := f.String("tenant", "", "operator tenant")
	ringPath := f.String("keyring", "", "public canonical keyring")
	ringSHA := f.String("policy-sha", "", "independently pinned keyring SHA256")
	privatePath := f.String("private-key", "", "signer-only key file")
	publicPath := f.String("public-key", "", "keygen public output file")
	stateDir := f.String("state-dir", "", "local reference journal (not independent custody)")
	expected := f.String("expected-state-sha", "", "independently expected previous state SHA256")
	genesisSHA := f.String("genesis-sha", "", "independently pinned signed genesis SHA256")
	issued := f.String("issued-at", "", "stable UTC microsecond checkpoint timestamp")
	maxAge := f.Duration("max-age", 60*time.Second, "required checkpoint maximum age")
	skew := f.Duration("future-skew", 5*time.Second, "future clock tolerance")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if mode == "keygen" {
		if *privatePath == "" || *publicPath == "" {
			return errors.New("keygen paths required")
		}
		if err := signer.GenerateKeyFiles(*privatePath, *publicPath); err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(output{Status: "operator_key_files_created"})
	}
	ring, err := signer.LoadKeyring(*ringPath, *ringSHA)
	if err != nil {
		return err
	}
	if *tenant == "" || ring.TenantID != *tenant {
		return errors.New("tenant differs from pinned policy")
	}
	if *maxAge <= 0 || *skew < 0 || now.IsZero() {
		return errors.New("invalid freshness policy")
	}
	policy := truststate.Policy{Keyring: ring, Now: now, MaxAge: *maxAge, MaxFutureSkew: *skew}
	live := func(state truststate.State, events []ledger.Event) bool {
		current := policy
		current.Now = clock()
		return truststate.VerifyLive(state, events, current) == nil
	}
	active, err := truststate.ActiveKey(ring)
	if err != nil {
		return err
	}
	public, err := truststate.PublicKey(ring, active.ID)
	if err != nil {
		return err
	}
	loadPrivate := func() (ed25519.PrivateKey, error) { return signer.LoadPrivate(*privatePath, public) }
	genesis := func() (receipts.Receipt, error) {
		if len(ring.Keys) != 1 || active.FirstSequence != 0 {
			return receipts.Receipt{}, errors.New("genesis requires initial active policy")
		}
		key, e := loadPrivate()
		if e != nil {
			return receipts.Receipt{}, e
		}
		return receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: ring.Domain, TenantID: ring.TenantID, KeyID: active.ID}, key)
	}
	if mode == "genesis" {
		receipt, e := genesis()
		if e != nil {
			return e
		}
		digest, e := receipts.Digest(receipt)
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(output{Status: "genesis_requires_independent_pin", Receipt: &receipt, ReceiptSHA256: digest})
	}
	issuedAt, err := time.Parse(time.RFC3339Nano, *issued)
	if err != nil || issuedAt.IsZero() || !issuedAt.Equal(proof.NormalizeTimestampUTC(issuedAt)) || issuedAt.Format(time.RFC3339Nano) != proof.NormalizeTimestampUTC(issuedAt).Format(time.RFC3339Nano) {
		return errors.New("canonical UTC microsecond issued-at required")
	}
	dsn := os.Getenv("AUDITPROOF_SIGNER_DATABASE_URL")
	if dsn == "" {
		return errors.New("signer reader URL required")
	}
	db, err := ledger.NewReader(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	events, err := db.ReaderSnapshot(ctx, *tenant, 10000, 16*1024*1024)
	if err != nil {
		return err
	}
	store := signer.LocalStore{Dir: *stateDir}
	if mode == "bootstrap" {
		if len(events) != 0 {
			return errors.New("refuse nonempty-history bootstrap")
		}
		receipt, e := genesis()
		if e != nil {
			return e
		}
		key, e := loadPrivate()
		if e != nil {
			return e
		}
		cp, e := proof.SignCheckpoint(proof.Checkpoint{Domain: ring.Domain, TenantID: ring.TenantID, Sequence: 1, HeadHash: proof.GenesisHash, MerkleRoot: proof.CalculateMerkleRoot(nil), RecordCount: 0, IssuedAt: issuedAt, KeyID: active.ID}, key)
		if e != nil {
			return e
		}
		policy.Now = clock()
		state, e := truststate.Bootstrap(receipt, cp, events, policy, *genesisSHA)
		if e != nil {
			return e
		}
		if e = store.Initialize(ctx, state); e != nil {
			return e
		}
		digest, e := truststate.Digest(state)
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(output{Status: "locally_signed_pending_custody", Live: live(state, events), StateSHA256: digest, State: &state, Receipt: &receipt})
	}
	// Exact request identity includes the independently pinned policy epoch. A new
	// policy can quarantine an unaccepted old-policy result without overwriting it.
	saved, err := store.Result(*expected, *ringSHA)
	if err == nil {
		if saved.PreviousStateSHA256 != *expected || saved.State.KeyringSHA256 != *ringSHA || !saved.State.Checkpoint.IssuedAt.Equal(issuedAt) {
			return errors.New("signer retry context conflict")
		}
		previous, e := store.Historical(*expected)
		if e != nil {
			return e
		}
		policy.Now = clock()
		recovered, e := truststate.RecoverAdvance(previous, saved.Receipts, saved.State.Checkpoint, events, policy)
		if e != nil {
			return e
		}
		actual, e := truststate.Digest(recovered)
		if e != nil {
			return e
		}
		stored, e := truststate.Digest(saved.State)
		if e != nil || actual != stored {
			return errors.New("saved result state mismatch")
		}
		if e = store.CommitResult(ctx, *expected, saved); e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(output{Status: "locally_signed_pending_custody", Live: live(saved.State, events), StateSHA256: stored, Result: &saved})
	}
	if !errors.Is(err, signer.ErrMissing) {
		return err
	}
	previous, err := store.Load(*expected)
	if err != nil {
		return err
	}
	if err = truststate.VerifyHistorical(previous, events, ring); err != nil {
		return err
	}
	key, err := loadPrivate()
	if err != nil {
		return err
	}
	additions := []receipts.Receipt{}
	count := previous.Receipt.Sequence
	if count < int64(len(events)) {
		if count == math.MaxInt64 {
			return errors.New("receipt sequence exhausted")
		}
		selected, e := truststate.ReceiptKey(ring, count+1)
		if e != nil || selected.ID != active.ID || selected.Status != "active" {
			return errors.New("new receipt requires active policy key")
		}
		event := events[count]
		receipt, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: ring.Domain, TenantID: ring.TenantID, EventSequence: count + 1, RecordCount: count + 1, EventID: event.ID, HeadHash: event.HashChain, PreviousReceiptSHA256: previous.Receipt.ReceiptSHA256, KeyID: active.ID}, key)
		if e != nil {
			return e
		}
		additions = append(additions, receipt)
		count++
	}
	if previous.Checkpoint.Sequence == math.MaxInt64 {
		return errors.New("checkpoint cycle exhausted")
	}
	hashes := make([]string, int(count))
	for i := range hashes {
		hashes[i] = events[i].HashChain
	}
	head := proof.GenesisHash
	if count > 0 {
		head = events[count-1].HashChain
	}
	cp, err := proof.SignCheckpoint(proof.Checkpoint{Domain: ring.Domain, TenantID: ring.TenantID, Sequence: previous.Checkpoint.Sequence + 1, HeadHash: head, MerkleRoot: proof.CalculateMerkleRoot(hashes), RecordCount: count, IssuedAt: issuedAt, KeyID: active.ID}, key)
	if err != nil {
		return err
	}
	policy.Now = clock()
	next, err := truststate.Advance(previous, additions, cp, events, policy)
	if err != nil {
		return err
	}
	result := signer.Result{Format: signer.ResultFormat, PreviousStateSHA256: *expected, Receipts: additions, State: next}
	if err = store.CommitResult(ctx, *expected, result); err != nil {
		return err
	}
	digest, err := truststate.Digest(next)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(output{Status: "locally_signed_pending_custody", Live: live(next, events), StateSHA256: digest, Result: &result})
}
