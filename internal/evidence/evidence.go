// Package evidence publishes checkpoints outside the database and verifies portable exports.
package evidence

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
)

const Format = "auditproof-export-v1"

type Bundle struct {
	Format     string           `json:"format"`
	TenantID   string           `json:"tenant_id"`
	Events     []ledger.Event   `json:"events"`
	Checkpoint proof.Checkpoint `json:"checkpoint"`
}

func Records(events []ledger.Event) []proof.ChainRecord {
	records := make([]proof.ChainRecord, len(events))
	for i, e := range events {
		records[i] = e.Record()
	}
	return records
}

// ValidateEvents checks metadata that raw hash-chain verification alone does not interpret.
func ValidateEvents(tenant string, events []ledger.Event) error {
	if tenant == "" {
		return errors.New("empty tenant")
	}
	seen := make(map[string]bool, len(events))
	for i, e := range events {
		if e.TenantID != tenant || e.Sequence != int64(i+1) || e.ID == "" || seen[e.ID] {
			return fmt.Errorf("event context or sequence mismatch at index %d", i)
		}
		if e.OccurredAt.IsZero() || e.Actor == "" || e.Action == "" || e.Resource == "" || !json.Valid(e.Data) {
			return fmt.Errorf("invalid event at index %d", i)
		}
		seen[e.ID] = true
	}
	return nil
}

func Verify(tenant string, events []ledger.Event, cp proof.Checkpoint, pub ed25519.PublicKey, maxAge time.Duration, now time.Time) error {
	if err := ValidateEvents(tenant, events); err != nil {
		return err
	}
	if maxAge == 0 {
		if cp.TenantID != tenant || cp.KeyID != "local-ed25519-1" || cp.IssuedAt.IsZero() || cp.IssuedAt.After(now.Add(time.Minute)) {
			return errors.New("invalid historical checkpoint context")
		}
		res := proof.VerifyChainWithCheckpoint(ledger.Domain(tenant), Records(events), cp, pub, nil)
		if !res.Valid {
			return errors.New(res.ErrorMessage)
		}
		return nil
	}
	policy := proof.CheckpointPolicy{Domain: ledger.Domain(tenant), TenantID: tenant, KeyID: "local-ed25519-1", MaxAge: maxAge, MaxFutureSkew: time.Minute, Now: now}
	res := proof.VerifyChainWithCheckpointPolicy(ledger.Domain(tenant), Records(events), cp, pub, nil, policy)
	if !res.Valid {
		return errors.New(res.ErrorMessage)
	}
	return nil
}

// VerifySummary preserves legacy-checkpoint Verify semantics against a sealed,
// context-bound, metadata-validated ledger.HistorySummary without materializing
// an []Event slice. Callers must scan with StreamOptions{ValidateEventMetadata: true}.
func VerifySummary(tenant string, summary ledger.HistorySummary, cp proof.Checkpoint, pub ed25519.PublicKey, maxAge time.Duration, now time.Time) error {
	if tenant == "" || !summary.IsSealed() || !summary.MetadataValidated() || summary.TenantID() != tenant || summary.Domain() != ledger.Domain(tenant) {
		return errors.New("unsealed, unvalidated or mismatched history summary")
	}
	if maxAge == 0 {
		if cp.TenantID != tenant || cp.KeyID != "local-ed25519-1" || cp.IssuedAt.IsZero() || cp.IssuedAt.After(now.Add(time.Minute)) {
			return errors.New("invalid historical checkpoint context")
		}
		res := proof.VerifyCheckpointAgainstSummary(ledger.Domain(tenant), summary.ChainSummary(), cp, pub)
		if !res.Valid {
			return errors.New(res.ErrorMessage)
		}
		return nil
	}
	policy := proof.CheckpointPolicy{Domain: ledger.Domain(tenant), TenantID: tenant, KeyID: "local-ed25519-1", MaxAge: maxAge, MaxFutureSkew: time.Minute, Now: now}
	res := proof.VerifyCheckpointPolicyAgainstSummary(ledger.Domain(tenant), summary.ChainSummary(), cp, pub, policy)
	if !res.Valid {
		return errors.New(res.ErrorMessage)
	}
	return nil
}

func VerifyBundle(b Bundle, expectedTenant string, pub ed25519.PublicKey, minSequence int64) error {
	if b.Format != Format || b.TenantID != expectedTenant {
		return errors.New("export format or tenant mismatch")
	}
	if int64(len(b.Events)) != b.Checkpoint.RecordCount {
		return errors.New("export must contain exactly the committed prefix")
	}
	if b.Checkpoint.Sequence < minSequence {
		return errors.New("checkpoint older than required minimum sequence")
	}
	// An offline export is a historical artifact. Freshness must be supplied by the verifier's
	// trusted minimum sequence; its timestamp is not required to be recent today.
	return Verify(expectedTenant, b.Events, b.Checkpoint, pub, 0, time.Now().UTC())
}

// Directory assumes its contents are maintained under an independent trust boundary.
// A read-only mount protects against the API process; a host administrator can still alter it.
type Directory struct{ Path string }

func (d Directory) tenantDir(tenant string) string {
	return filepath.Join(d.Path, base64.RawURLEncoding.EncodeToString([]byte(tenant)))
}

var ErrMissing = errors.New("no independently published checkpoint")

func (d Directory) Latest(tenant string) (proof.Checkpoint, error) {
	entries, err := os.ReadDir(d.tenantDir(tenant))
	if errors.Is(err, os.ErrNotExist) {
		return proof.Checkpoint{}, ErrMissing
	}
	if err != nil {
		return proof.Checkpoint{}, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return proof.Checkpoint{}, ErrMissing
	}
	sort.Strings(names)
	name := names[len(names)-1]
	seq, err := strconv.ParseInt(strings.TrimSuffix(name, ".json"), 10, 64)
	if err != nil {
		return proof.Checkpoint{}, errors.New("invalid checkpoint filename")
	}
	f, err := os.Open(filepath.Join(d.tenantDir(tenant), name))
	if err != nil {
		return proof.Checkpoint{}, err
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 16385))
	dec.DisallowUnknownFields()
	var cp proof.Checkpoint
	if err = dec.Decode(&cp); err != nil {
		return cp, fmt.Errorf("decode checkpoint: %w", err)
	}
	var extra any
	if err = dec.Decode(&extra); err != io.EOF {
		return cp, errors.New("checkpoint contains trailing data")
	}
	if cp.Sequence != seq {
		return cp, errors.New("checkpoint filename sequence mismatch")
	}
	return cp, nil
}

// Publish uses a fully written temporary file and a no-clobber hard link. Readers never
// observe a partial JSON file; reusing a checkpoint sequence is rejected.
func (d Directory) Publish(cp proof.Checkpoint) error {
	if cp.Sequence < 1 || cp.TenantID == "" {
		return errors.New("invalid checkpoint publication context")
	}
	dir := d.tenantDir(cp.TenantID)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".checkpoint-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0640); err == nil {
		err = json.NewEncoder(f).Encode(cp)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	target := filepath.Join(dir, fmt.Sprintf("%020d.json", cp.Sequence))
	if err = os.Link(tmp, target); err != nil {
		return fmt.Errorf("publish immutable checkpoint: %w", err)
	}
	handle, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer handle.Close()
	return handle.Sync()
}

func (d Directory) Seal(tenant string, events []ledger.Event, pub ed25519.PublicKey, priv ed25519.PrivateKey, now time.Time) (proof.Checkpoint, error) {
	if err := ValidateEvents(tenant, events); err != nil {
		return proof.Checkpoint{}, err
	}
	seq := int64(1)
	old, err := d.Latest(tenant)
	if err == nil {
		if err = Verify(tenant, events, old, pub, 0, now); err != nil {
			return proof.Checkpoint{}, fmt.Errorf("refuse to sign inconsistent history: %w", err)
		}
		seq = old.Sequence + 1
	} else if !errors.Is(err, ErrMissing) {
		return proof.Checkpoint{}, err
	} else if len(events) > 0 {
		return proof.Checkpoint{}, errors.New("refuse to bootstrap nonempty history without trusted checkpoint")
	}
	hashes := make([]string, len(events))
	for i, e := range events {
		hashes[i] = e.HashChain
	}
	head := proof.GenesisHash
	if len(hashes) > 0 {
		head = hashes[len(hashes)-1]
	}
	cp, err := proof.SignCheckpoint(proof.Checkpoint{Domain: ledger.Domain(tenant), TenantID: tenant, Sequence: seq, HeadHash: head, MerkleRoot: proof.CalculateMerkleRoot(hashes), RecordCount: int64(len(events)), IssuedAt: now, KeyID: "local-ed25519-1"}, priv)
	if err != nil {
		return cp, err
	}
	if err = proof.VerifyCheckpoint(cp, pub); err != nil {
		return cp, err
	}
	return cp, d.Publish(cp)
}
