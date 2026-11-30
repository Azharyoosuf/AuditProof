package auditproof

import (
	"fmt"
	"strconv"
)

// EpochDomainSeparator binds sealed monthly epoch commitments to the v2 domain.
const EpochDomainSeparator = "auditproof-epoch-v2"

// EpochInput captures the canonical fields committed into a sealed monthly epoch.
type EpochInput struct {
	TenantID          string
	Year              int
	Month             int
	PreviousEpochHash string
	MerkleRoot        string
	RecordCount       int
}

// ComputeEpochHash computes the canonical v2 commitment hash for a sealed epoch.
func ComputeEpochHash(in EpochInput) string {
	return ComputeHashV2(
		EpochDomainSeparator,
		in.PreviousEpochHash,
		in.TenantID,
		strconv.Itoa(in.Year),
		strconv.Itoa(in.Month),
		in.MerkleRoot,
		strconv.Itoa(in.RecordCount),
	)
}

// VerifyEpoch validates record count, RFC 6962 Merkle root, and inter-epoch v2 hash
// consistency against storedEpochHash and entryHashes.
func VerifyEpoch(in EpochInput, storedEpochHash string, entryHashes []string) (bool, string) {
	if in.TenantID == "" || in.Year < 1 || in.Year > 9999 || in.Month < 1 || in.Month > 12 || in.RecordCount < 0 {
		return false, "INVALID_EPOCH_INPUT: require tenant, year 1..9999, month 1..12, and non-negative count"
	}
	if len(entryHashes) != in.RecordCount {
		return false, fmt.Sprintf("RECORD_COUNT_MISMATCH: expected=%d actual=%d", in.RecordCount, len(entryHashes))
	}

	recomputedRoot := CalculateMerkleRoot(entryHashes)
	if recomputedRoot != in.MerkleRoot {
		return false, fmt.Sprintf("MERKLE_ROOT_MISMATCH: stored=%s recomputed=%s", in.MerkleRoot, recomputedRoot)
	}

	recomputedEpochHash := ComputeEpochHash(in)
	if recomputedEpochHash != storedEpochHash {
		return false, fmt.Sprintf("EPOCH_HASH_MISMATCH: stored=%s recomputed=%s", storedEpochHash, recomputedEpochHash)
	}

	return true, "INTEGRITY_VERIFIED"
}
