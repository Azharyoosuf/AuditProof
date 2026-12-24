package auditproof

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"math"
	"slices"
)

// MaxPrefixTargets bounds the number of distinct prefix checkpoint boundaries
// that a single ChainVerifier scan may request.
const MaxPrefixTargets = 16

var (
	// ErrInvalidVerifierConfig indicates invalid domain or prefix-target settings.
	ErrInvalidVerifierConfig = errors.New("auditproof: invalid chain verifier configuration")
	// ErrVerifierFinalized indicates Feed was called after Finish sealed the verifier.
	ErrVerifierFinalized = errors.New("auditproof: chain verifier is already finalized")
	// ErrVerifierFailed indicates Feed was called on a verifier in a terminal failed state.
	ErrVerifierFailed = errors.New("auditproof: chain verifier is in a failed state")
)

type verifierState uint8

const (
	verifierUninitialized verifierState = iota
	verifierActive
	verifierFinalized
	verifierFailed
)

// PrefixCommitment holds the verified chain head and RFC 6962 Merkle root at a
// requested prefix length captured during a completed streaming scan.
type PrefixCommitment struct {
	Count       int64
	HeadEntryID string
	HeadHash    string
	MerkleRoot  string
}

// ChainSummary is a sealed, context-bound, read-only summary produced only by a
// cleanly finalized ChainVerifier. It cannot be constructed externally as sealed
// and must not be reused across domains or unrequested checkpoint boundaries.
type ChainSummary struct {
	sealed           bool
	domainSep        string
	totalEntries     int64
	headEntryID      string
	headHash         string
	usedLegacyV1     bool
	requestedTargets []int64
	prefixes         map[int64]PrefixCommitment
}

// IsSealed reports whether the summary came from a cleanly completed ChainVerifier.
func (s ChainSummary) IsSealed() bool { return s.sealed }

// Domain returns the chain domain separator bound to this sealed summary.
func (s ChainSummary) Domain() string {
	if !s.sealed {
		return ""
	}
	return s.domainSep
}

// TotalEntries returns the total number of verified records in the completed scan.
func (s ChainSummary) TotalEntries() int64 {
	if !s.sealed {
		return 0
	}
	return s.totalEntries
}

// HeadEntryID returns the diagnostic ID of the last verified entry, or empty for
// an empty or unsealed summary.
func (s ChainSummary) HeadEntryID() string {
	if !s.sealed {
		return ""
	}
	return s.headEntryID
}

// HeadHash returns the final verified chain hash, or GenesisHash for an empty
// or unsealed summary.
func (s ChainSummary) HeadHash() string {
	if !s.sealed {
		return ""
	}
	return s.headHash
}

// UsedLegacyV1 reports whether any non-v2 legacy prefix entry was verified.
func (s ChainSummary) UsedLegacyV1() bool {
	if !s.sealed {
		return false
	}
	return s.usedLegacyV1
}

// RequestedTargets returns a fresh copy of the sorted checkpoint prefix targets
// requested for this scan.
func (s ChainSummary) RequestedTargets() []int64 {
	if !s.sealed || len(s.requestedTargets) == 0 {
		return nil
	}
	out := make([]int64, len(s.requestedTargets))
	copy(out, s.requestedTargets)
	return out
}

// HasRequestedTarget reports whether count was explicitly requested as a prefix
// boundary for this sealed scan.
func (s ChainSummary) HasRequestedTarget(count int64) bool {
	if !s.sealed || count < 0 {
		return false
	}
	_, found := slices.BinarySearch(s.requestedTargets, count)
	return found
}

// Prefix returns the captured PrefixCommitment at count if the summary is sealed
// and the requested boundary was reached during the scan.
func (s ChainSummary) Prefix(count int64) (PrefixCommitment, bool) {
	if !s.sealed || count < 0 {
		return PrefixCommitment{}, false
	}
	c, ok := s.prefixes[count]
	return c, ok
}

// ChainVerifier incrementally validates a hash chain and RFC 6962 Merkle prefix
// commitments in a single streaming pass with an explicit lifecycle:
// Active -> Finalized (via Finish) or Active -> Failed (terminal on any error).
//
// It preserves VerifyChain's exact v2 commitment, optional legacyV1Fn prefix
// handling, and post-v2 downgrade rejection. Value copies keep independent
// accumulators and captured commitments; requestedTargets is immutable.
type ChainVerifier struct {
	domainSep        string
	legacyV1Fn       func(prevHash string, rec ChainRecord) string
	requestedTargets []int64
	nextTargetIdx    int
	prefixes         [MaxPrefixTargets]PrefixCommitment

	hasher       MerkleHasher
	prevHash     string
	headEntryID  string
	count        int64
	sawV2        bool
	usedLegacyV1 bool

	state   verifierState
	failure ChainVerificationResult
	summary ChainSummary
	result  ChainVerificationResult
}

// NewChainVerifier creates an active streaming verifier bound to domainSep and
// the requested prefixTargets (at most MaxPrefixTargets entries, each >= 0).
// Duplicate targets are deduplicated and sorted ascending.
func NewChainVerifier(domainSep string, legacyV1Fn func(prevHash string, rec ChainRecord) string, prefixTargets []int64) (*ChainVerifier, error) {
	if domainSep == "" {
		return nil, fmt.Errorf("%w: domain separator is required", ErrInvalidVerifierConfig)
	}
	if len(prefixTargets) > MaxPrefixTargets {
		return nil, fmt.Errorf("%w: prefix target count %d exceeds maximum %d", ErrInvalidVerifierConfig, len(prefixTargets), MaxPrefixTargets)
	}
	targets := make([]int64, len(prefixTargets))
	for i, target := range prefixTargets {
		if target < 0 {
			return nil, fmt.Errorf("%w: negative prefix target %d", ErrInvalidVerifierConfig, target)
		}
		targets[i] = target
	}
	slices.Sort(targets)
	targets = slices.Compact(targets)

	v := &ChainVerifier{
		domainSep:        domainSep,
		legacyV1Fn:       legacyV1Fn,
		requestedTargets: targets,
		prevHash:         GenesisHash,
		state:            verifierActive,
	}
	if len(v.requestedTargets) > 0 && v.requestedTargets[0] == 0 {
		root, err := v.hasher.Root()
		if err != nil {
			return nil, err
		}
		v.prefixes[0] = PrefixCommitment{
			Count:      0,
			HeadHash:   GenesisHash,
			MerkleRoot: root,
		}
		v.nextTargetIdx = 1
	}
	return v, nil
}

// Feed validates the next ordered ChainRecord and updates the running Merkle
// accumulator and any requested prefix boundary reached at this record.
// Any validation or lifecycle failure transitions the verifier to a terminal
// Failed state (or leaves a Finalized verifier unchanged).
func (v *ChainVerifier) Feed(rec ChainRecord) error {
	if v == nil || v.state == verifierUninitialized || v.state == verifierFailed || v.count < 0 {
		return ErrVerifierFailed
	}
	if v.state == verifierFinalized {
		return ErrVerifierFinalized
	}
	if v.count == math.MaxInt64 || v.count >= int64(math.MaxInt) {
		clamped := clampCountInt(v.count)
		v.fail(ChainVerificationResult{
			Valid:         false,
			TotalEntries:  clamped,
			VerifiedCount: clamped,
			BrokenEntryID: rec.ID,
			BrokenIndex:   -1,
			ErrorMessage:  "COUNTER_OVERFLOW: chain entry count exceeds maximum supported value",
		})
		return ErrCounterOverflow
	}

	idx := int(v.count)
	if !IsV2Hash(rec.HashChain) {
		if v.sawV2 {
			msg := "DOWNGRADE_DETECTED: legacy v1 hash encountered after v2 entry"
			v.fail(ChainVerificationResult{
				Valid:         false,
				TotalEntries:  idx + 1,
				VerifiedCount: idx,
				BrokenEntryID: rec.ID,
				BrokenIndex:   idx,
				ActualHash:    rec.HashChain,
				ErrorMessage:  msg,
			})
			return errors.New(msg)
		}
		if v.legacyV1Fn == nil {
			msg := "LEGACY_V1_VERIFIER_MISSING: encountered non-v2 hash without legacy verifier"
			v.fail(ChainVerificationResult{
				Valid:         false,
				TotalEntries:  idx + 1,
				VerifiedCount: idx,
				BrokenEntryID: rec.ID,
				BrokenIndex:   idx,
				ActualHash:    rec.HashChain,
				ErrorMessage:  msg,
			})
			return errors.New(msg)
		}
		expected := v.legacyV1Fn(v.prevHash, rec)
		if rec.HashChain != expected {
			msg := fmt.Sprintf("HASH_MISMATCH at index %d (entry %s)", idx, rec.ID)
			v.fail(ChainVerificationResult{
				Valid:         false,
				TotalEntries:  idx + 1,
				VerifiedCount: idx,
				BrokenEntryID: rec.ID,
				BrokenIndex:   idx,
				ExpectedHash:  expected,
				ActualHash:    rec.HashChain,
				ErrorMessage:  msg,
			})
			return errors.New(msg)
		}
		v.usedLegacyV1 = true
	} else {
		v.sawV2 = true
		expected := ComputeHashV2(v.domainSep, v.prevHash, rec.Fields...)
		if rec.HashChain != expected {
			msg := fmt.Sprintf("HASH_MISMATCH at index %d (entry %s)", idx, rec.ID)
			v.fail(ChainVerificationResult{
				Valid:         false,
				TotalEntries:  idx + 1,
				VerifiedCount: idx,
				BrokenEntryID: rec.ID,
				BrokenIndex:   idx,
				ExpectedHash:  expected,
				ActualHash:    rec.HashChain,
				ErrorMessage:  msg,
			})
			return errors.New(msg)
		}
	}

	if err := v.hasher.AddLeaf(rec.HashChain); err != nil {
		v.fail(ChainVerificationResult{
			Valid:         false,
			TotalEntries:  idx + 1,
			VerifiedCount: idx,
			BrokenEntryID: rec.ID,
			BrokenIndex:   idx,
			ErrorMessage:  fmt.Sprintf("MERKLE_ACCUMULATOR_FAILED: %v", err),
		})
		return err
	}

	v.prevHash = rec.HashChain
	v.headEntryID = rec.ID
	v.count++

	if v.nextTargetIdx < len(v.requestedTargets) && v.count == v.requestedTargets[v.nextTargetIdx] {
		root, err := v.hasher.Root()
		if err != nil {
			v.fail(ChainVerificationResult{
				Valid:         false,
				TotalEntries:  int(v.count),
				VerifiedCount: idx,
				BrokenEntryID: rec.ID,
				BrokenIndex:   idx,
				ErrorMessage:  fmt.Sprintf("MERKLE_ROOT_FAILED: %v", err),
			})
			return err
		}
		v.prefixes[v.nextTargetIdx] = PrefixCommitment{
			Count:       v.count,
			HeadEntryID: v.headEntryID,
			HeadHash:    v.prevHash,
			MerkleRoot:  root,
		}
		v.nextTargetIdx++
	}
	return nil
}

// Finish seals an active verifier and returns an immutable, context-bound
// ChainSummary alongside the ChainVerificationResult. A failed verifier always
// returns an unsealed zero ChainSummary and the recorded failure result.
func (v *ChainVerifier) Finish() (ChainSummary, ChainVerificationResult) {
	if v == nil || v.state == verifierUninitialized {
		return ChainSummary{}, ChainVerificationResult{
			Valid:        false,
			BrokenIndex:  -1,
			ErrorMessage: "VERIFIER_INVALID: uninitialized or nil chain verifier",
		}
	}
	if v.state == verifierFailed {
		return ChainSummary{}, v.failure
	}
	if v.state == verifierFinalized {
		return v.summary, v.result
	}
	if v.count < 0 || v.hasher.Failed() || v.hasher.Count() != v.count {
		clamped := clampCountInt(v.count)
		v.fail(ChainVerificationResult{
			Valid:         false,
			TotalEntries:  clamped,
			VerifiedCount: clamped,
			BrokenIndex:   -1,
			ErrorMessage:  "MERKLE_ACCUMULATOR_FAILED: verifier cannot seal after accumulator failure or count mismatch",
		})
		return ChainSummary{}, v.failure
	}

	targetsCopy := make([]int64, len(v.requestedTargets))
	copy(targetsCopy, v.requestedTargets)
	prefixesCopy := make(map[int64]PrefixCommitment, v.nextTargetIdx)
	for _, c := range v.prefixes[:v.nextTargetIdx] {
		prefixesCopy[c.Count] = c
	}

	v.summary = ChainSummary{
		sealed:           true,
		domainSep:        v.domainSep,
		totalEntries:     v.count,
		headEntryID:      v.headEntryID,
		headHash:         v.prevHash,
		usedLegacyV1:     v.usedLegacyV1,
		requestedTargets: targetsCopy,
		prefixes:         prefixesCopy,
	}
	v.result = ChainVerificationResult{
		Valid:         true,
		TotalEntries:  int(v.count),
		VerifiedCount: int(v.count),
		BrokenIndex:   -1,
	}
	v.state = verifierFinalized
	return v.summary, v.result
}

func (v *ChainVerifier) fail(res ChainVerificationResult) {
	res.Valid = false
	v.state = verifierFailed
	v.failure = res
}

func clampCountInt(n int64) int {
	if n < 0 {
		return 0
	}
	if n > int64(math.MaxInt) {
		return math.MaxInt
	}
	return int(n)
}

// VerifyCheckpointPolicyAgainstSummary validates a checkpoint against an
// explicit trust policy and a sealed, context-bound v2-only ChainSummary from a
// single streaming scan. Summaries containing legacy v1 prefix entries are
// rejected fail-closed; callers explicitly permitting legacy v1 prefixes must
// use VerifyCheckpointPolicyWithLegacyAgainstSummary.
func VerifyCheckpointPolicyAgainstSummary(domainSep string, summary ChainSummary, cp Checkpoint, pub ed25519.PublicKey, policy CheckpointPolicy) ChainVerificationResult {
	return verifyCheckpointPolicyAgainstSummary(domainSep, summary, cp, pub, policy, false)
}

// VerifyCheckpointPolicyWithLegacyAgainstSummary validates a checkpoint against
// an explicit trust policy and a sealed ChainSummary that may include legacy v1
// entries verified by a caller-supplied legacyV1Fn during scanning.
func VerifyCheckpointPolicyWithLegacyAgainstSummary(domainSep string, summary ChainSummary, cp Checkpoint, pub ed25519.PublicKey, policy CheckpointPolicy) ChainVerificationResult {
	return verifyCheckpointPolicyAgainstSummary(domainSep, summary, cp, pub, policy, true)
}

func verifyCheckpointPolicyAgainstSummary(domainSep string, summary ChainSummary, cp Checkpoint, pub ed25519.PublicKey, policy CheckpointPolicy, allowLegacyV1 bool) ChainVerificationResult {
	if !summary.IsSealed() {
		return checkpointFailure(0, "SUMMARY_UNSEALED: chain summary is not sealed from a completed verification")
	}
	total := clampCountInt(summary.TotalEntries())
	if summary.Domain() != domainSep {
		return checkpointFailure(total, "SUMMARY_DOMAIN_MISMATCH: chain summary domain differs from expected domain")
	}
	if domainSep != policy.Domain {
		return checkpointFailure(total, "CHECKPOINT_POLICY_INVALID: chain domain differs from policy")
	}
	if err := VerifyCheckpointWithPolicy(cp, pub, policy); err != nil {
		return checkpointFailure(total, fmt.Sprintf("CHECKPOINT_POLICY_INVALID: %v", err))
	}
	return verifyCheckpointAgainstSummary(domainSep, summary, cp, pub, allowLegacyV1)
}

// VerifyCheckpointAgainstSummary authenticates cp with pub and checks its
// domain, record count, head hash, and RFC 6962 Merkle root against a sealed,
// context-bound v2-only ChainSummary. Summaries containing legacy v1 prefix
// entries are rejected fail-closed; callers explicitly permitting legacy v1
// prefixes must use VerifyCheckpointWithLegacyAgainstSummary.
func VerifyCheckpointAgainstSummary(domainSep string, summary ChainSummary, cp Checkpoint, pub ed25519.PublicKey) ChainVerificationResult {
	return verifyCheckpointAgainstSummary(domainSep, summary, cp, pub, false)
}

// VerifyCheckpointWithLegacyAgainstSummary validates cp against a sealed
// ChainSummary that may include legacy v1 entries verified by a caller-supplied
// legacyV1Fn during scanning.
func VerifyCheckpointWithLegacyAgainstSummary(domainSep string, summary ChainSummary, cp Checkpoint, pub ed25519.PublicKey) ChainVerificationResult {
	return verifyCheckpointAgainstSummary(domainSep, summary, cp, pub, true)
}

func verifyCheckpointAgainstSummary(domainSep string, summary ChainSummary, cp Checkpoint, pub ed25519.PublicKey, allowLegacyV1 bool) ChainVerificationResult {
	if !summary.IsSealed() {
		return checkpointFailure(0, "SUMMARY_UNSEALED: chain summary is not sealed from a completed verification")
	}
	total := clampCountInt(summary.TotalEntries())
	if summary.Domain() != domainSep {
		return checkpointFailure(total, "SUMMARY_DOMAIN_MISMATCH: chain summary domain differs from expected domain")
	}
	if !allowLegacyV1 && summary.UsedLegacyV1() {
		return checkpointFailure(total, "LEGACY_V1_NOT_ALLOWED: summary contains legacy v1 entries")
	}
	if err := VerifyCheckpoint(cp, pub); err != nil {
		return ChainVerificationResult{
			Valid:        false,
			TotalEntries: total,
			BrokenIndex:  -1,
			ErrorMessage: fmt.Sprintf("CHECKPOINT_INVALID: %v", err),
		}
	}
	if cp.Domain != domainSep {
		return checkpointFailure(total, "CHECKPOINT_DOMAIN_MISMATCH: signed checkpoint domain differs from chain domain")
	}
	if summary.TotalEntries() < cp.RecordCount {
		return ChainVerificationResult{
			Valid:        false,
			TotalEntries: total,
			BrokenIndex:  total,
			ExpectedHash: cp.HeadHash,
			ErrorMessage: fmt.Sprintf("TAIL_DELETION_DETECTED: checkpoint expects at least %d records, got %d", cp.RecordCount, summary.TotalEntries()),
		}
	}
	if !summary.HasRequestedTarget(cp.RecordCount) {
		return checkpointFailure(total, fmt.Sprintf("CHECKPOINT_BOUNDARY_NOT_CAPTURED: summary did not request checkpoint boundary %d", cp.RecordCount))
	}

	commitment, ok := summary.Prefix(cp.RecordCount)
	if !ok {
		return checkpointFailure(total, fmt.Sprintf("CHECKPOINT_BOUNDARY_NOT_CAPTURED: missing prefix commitment for boundary %d", cp.RecordCount))
	}

	if cp.RecordCount == 0 {
		if cp.HeadHash != GenesisHash {
			return ChainVerificationResult{
				Valid:         false,
				TotalEntries:  total,
				VerifiedCount: 0,
				BrokenIndex:   -1,
				ExpectedHash:  GenesisHash,
				ActualHash:    cp.HeadHash,
				ErrorMessage:  "CHECKPOINT_HEAD_MISMATCH: zero-record checkpoint must have empty head hash",
			}
		}
		if cp.MerkleRoot != commitment.MerkleRoot {
			return checkpointFailure(total, "CHECKPOINT_ROOT_MISMATCH: zero-record checkpoint must commit to empty Merkle root")
		}
		return ChainVerificationResult{
			Valid:         true,
			TotalEntries:  total,
			VerifiedCount: total,
			BrokenIndex:   -1,
		}
	}

	headIdx := int(cp.RecordCount - 1)
	if commitment.HeadHash != cp.HeadHash {
		return ChainVerificationResult{
			Valid:         false,
			TotalEntries:  total,
			VerifiedCount: headIdx,
			BrokenEntryID: commitment.HeadEntryID,
			BrokenIndex:   headIdx,
			ExpectedHash:  cp.HeadHash,
			ActualHash:    commitment.HeadHash,
			ErrorMessage:  fmt.Sprintf("CHECKPOINT_HEAD_MISMATCH at index %d (entry %s)", headIdx, commitment.HeadEntryID),
		}
	}
	if commitment.MerkleRoot != cp.MerkleRoot {
		return checkpointFailure(total, "CHECKPOINT_ROOT_MISMATCH: signed Merkle root differs from committed chain prefix")
	}

	return ChainVerificationResult{
		Valid:         true,
		TotalEntries:  total,
		VerifiedCount: total,
		BrokenIndex:   -1,
	}
}
