package auditproof

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"time"
)

const checkpointDomainSeparator = "auditproof-checkpoint-v2"

// Checkpoint represents an externally signed chain head commitment used to
// detect tail truncation or full-table wipes against a compromised database.
type Checkpoint struct {
	Domain      string    `json:"domain"`
	TenantID    string    `json:"tenant_id"`
	Sequence    int64     `json:"sequence"`
	HeadHash    string    `json:"head_hash"`
	MerkleRoot  string    `json:"merkle_root"`
	RecordCount int64     `json:"record_count"`
	IssuedAt    time.Time `json:"issued_at"`
	KeyID       string    `json:"key_id"`
	Signature   string    `json:"signature"`
}

// CheckpointPolicy binds a signature to the caller's expected chain context and
// freshness requirements. Public keys must come from a trusted configuration,
// never from the checkpoint being verified. MinSequence must be retained outside
// the mutable database when rollback detection is required. MaxAge is mandatory;
// MaxFutureSkew bounds tolerated clock skew. Now must be explicitly supplied.
type CheckpointPolicy struct {
	Domain        string
	TenantID      string
	KeyID         string
	MinSequence   int64
	MaxAge        time.Duration
	MaxFutureSkew time.Duration
	Now           time.Time
}

// VerifyCheckpointWithPolicy authenticates cp and enforces explicit context,
// monotonic-sequence floor, and freshness. It does not discover the latest
// checkpoint or prove that the signing clock was trustworthy.
func VerifyCheckpointWithPolicy(cp Checkpoint, pub ed25519.PublicKey, policy CheckpointPolicy) error {
	if policy.Domain == "" || policy.TenantID == "" || policy.KeyID == "" || policy.MinSequence < 0 || policy.MaxAge <= 0 || policy.MaxFutureSkew < 0 || policy.Now.IsZero() {
		return errors.New("auditproof: invalid checkpoint verification policy")
	}
	if err := VerifyCheckpoint(cp, pub); err != nil {
		return err
	}
	if cp.Domain != policy.Domain || cp.TenantID != policy.TenantID || cp.KeyID != policy.KeyID {
		return errors.New("auditproof: checkpoint context does not match expected domain, tenant, and key")
	}
	if cp.Sequence < policy.MinSequence {
		return errors.New("auditproof: checkpoint sequence is below trusted minimum")
	}
	if cp.IssuedAt.IsZero() || cp.IssuedAt.Before(policy.Now.Add(-policy.MaxAge)) || cp.IssuedAt.After(policy.Now.Add(policy.MaxFutureSkew)) {
		return errors.New("auditproof: checkpoint timestamp is outside freshness policy")
	}
	return nil
}

// VerifyChainWithCheckpointPolicy verifies a checkpoint under an explicit trust
// policy before checking the full chain and its committed prefix. Appended
// records beyond cp.RecordCount remain unanchored by this checkpoint.
func VerifyChainWithCheckpointPolicy(domainSep string, records []ChainRecord, cp Checkpoint, pub ed25519.PublicKey, legacyV1Fn func(string, ChainRecord) string, policy CheckpointPolicy) ChainVerificationResult {
	if domainSep != policy.Domain {
		return checkpointFailure(len(records), "CHECKPOINT_POLICY_INVALID: chain domain differs from policy")
	}
	if err := VerifyCheckpointWithPolicy(cp, pub, policy); err != nil {
		return checkpointFailure(len(records), fmt.Sprintf("CHECKPOINT_POLICY_INVALID: %v", err))
	}
	return VerifyChainWithCheckpoint(domainSep, records, cp, pub, legacyV1Fn)
}

func checkpointFailure(total int, message string) ChainVerificationResult {
	return ChainVerificationResult{TotalEntries: total, BrokenIndex: -1, ErrorMessage: message}
}

// GenerateKeyPair generates a fresh Ed25519 key pair for checkpoint signing.
func GenerateKeyPair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(rand.Reader)
}

// SignCheckpoint normalizes cp.IssuedAt to UTC microseconds, signs the canonical
// checkpoint payload with priv, and returns the checkpoint with Signature populated.
func SignCheckpoint(cp Checkpoint, priv ed25519.PrivateKey) (Checkpoint, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return Checkpoint{}, fmt.Errorf("auditproof: invalid ed25519 private key size %d (want %d)", len(priv), ed25519.PrivateKeySize)
	}
	if cp.Sequence < 0 {
		return Checkpoint{}, errors.New("auditproof: checkpoint sequence must be non-negative")
	}
	if cp.RecordCount < 0 {
		return Checkpoint{}, errors.New("auditproof: checkpoint record count must be non-negative")
	}

	cp.IssuedAt = NormalizeTimestampUTC(cp.IssuedAt)
	payload := checkpointSigningPayload(cp)
	sig := ed25519.Sign(priv, payload)
	cp.Signature = base64.RawURLEncoding.EncodeToString(sig)
	return cp, nil
}

// VerifyCheckpoint verifies cp's Ed25519 signature against pub.
func VerifyCheckpoint(cp Checkpoint, pub ed25519.PublicKey) error {
	if len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("auditproof: invalid ed25519 public key size %d (want %d)", len(pub), ed25519.PublicKeySize)
	}
	if cp.Sequence < 0 {
		return errors.New("auditproof: checkpoint sequence must be non-negative")
	}
	if cp.RecordCount < 0 {
		return errors.New("auditproof: checkpoint record count must be non-negative")
	}
	if cp.Signature == "" {
		return errors.New("auditproof: empty checkpoint signature")
	}

	sig, err := base64.RawURLEncoding.DecodeString(cp.Signature)
	if err != nil {
		return fmt.Errorf("auditproof: invalid checkpoint signature encoding: %w", err)
	}
	if len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("auditproof: invalid ed25519 signature size %d (want %d)", len(sig), ed25519.SignatureSize)
	}

	payload := checkpointSigningPayload(cp)
	if !ed25519.Verify(pub, payload, sig) {
		return errors.New("auditproof: checkpoint signature verification failed")
	}
	return nil
}

// VerifyChainWithCheckpoint validates an Ed25519 checkpoint, detects tail-deletion
// or full-table wipes where len(records) < cp.RecordCount, verifies the full chain,
// and confirms the record at cp.RecordCount-1 matches cp.HeadHash and the
// committed prefix matches cp.MerkleRoot. This compatibility API does not enforce
// tenant, key ID, sequence progression, or freshness; prefer the policy variant.
func VerifyChainWithCheckpoint(domainSep string, records []ChainRecord, cp Checkpoint, pub ed25519.PublicKey, legacyV1Fn func(string, ChainRecord) string) ChainVerificationResult {
	if err := VerifyCheckpoint(cp, pub); err != nil {
		return ChainVerificationResult{
			Valid:        false,
			TotalEntries: len(records),
			BrokenIndex:  -1,
			ErrorMessage: fmt.Sprintf("CHECKPOINT_INVALID: %v", err),
		}
	}
	if cp.Domain != domainSep {
		return checkpointFailure(len(records), "CHECKPOINT_DOMAIN_MISMATCH: signed checkpoint domain differs from chain domain")
	}

	if int64(len(records)) < cp.RecordCount {
		return ChainVerificationResult{
			Valid:        false,
			TotalEntries: len(records),
			BrokenIndex:  len(records),
			ExpectedHash: cp.HeadHash,
			ErrorMessage: fmt.Sprintf("TAIL_DELETION_DETECTED: checkpoint expects at least %d records, got %d", cp.RecordCount, len(records)),
		}
	}

	res := VerifyChain(domainSep, records, legacyV1Fn)
	if !res.Valid {
		return res
	}

	if cp.RecordCount == 0 {
		if cp.HeadHash != GenesisHash {
			return ChainVerificationResult{
				Valid:         false,
				TotalEntries:  len(records),
				VerifiedCount: 0,
				BrokenIndex:   -1,
				ExpectedHash:  GenesisHash,
				ActualHash:    cp.HeadHash,
				ErrorMessage:  "CHECKPOINT_HEAD_MISMATCH: zero-record checkpoint must have empty head hash",
			}
		}
		if cp.MerkleRoot != CalculateMerkleRoot(nil) {
			return checkpointFailure(len(records), "CHECKPOINT_ROOT_MISMATCH: zero-record checkpoint must commit to empty Merkle root")
		}
		return res
	}

	headIdx := int(cp.RecordCount - 1)
	if records[headIdx].HashChain != cp.HeadHash {
		return ChainVerificationResult{
			Valid:         false,
			TotalEntries:  len(records),
			VerifiedCount: headIdx,
			BrokenEntryID: records[headIdx].ID,
			BrokenIndex:   headIdx,
			ExpectedHash:  cp.HeadHash,
			ActualHash:    records[headIdx].HashChain,
			ErrorMessage:  fmt.Sprintf("CHECKPOINT_HEAD_MISMATCH at index %d (entry %s)", headIdx, records[headIdx].ID),
		}
	}
	hashes := make([]string, int(cp.RecordCount))
	for i := range hashes {
		hashes[i] = records[i].HashChain
	}
	if root := CalculateMerkleRoot(hashes); root != cp.MerkleRoot {
		return checkpointFailure(len(records), "CHECKPOINT_ROOT_MISMATCH: signed Merkle root differs from committed chain prefix")
	}

	return res
}

func checkpointSigningPayload(cp Checkpoint) []byte {
	var buf bytes.Buffer
	fields := []string{
		checkpointDomainSeparator,
		cp.Domain,
		cp.TenantID,
		strconv.FormatInt(cp.Sequence, 10),
		cp.HeadHash,
		cp.MerkleRoot,
		strconv.FormatInt(cp.RecordCount, 10),
		FormatTimestampUTC(cp.IssuedAt),
		cp.KeyID,
	}
	for _, f := range fields {
		writeLengthPrefixedString(&buf, f)
	}
	return buf.Bytes()
}
