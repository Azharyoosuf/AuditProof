// Package auditproof provides zero-dependency cryptographic primitives for
// tamper-evident, append-only audit chains, RFC 6962 Merkle trees, monthly
// epoch sealing, Ed25519 checkpoint signatures, and PostgreSQL immutability guards.
package auditproof

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	// HashVersionV2 identifies the canonical length-prefixed v2 hash format.
	HashVersionV2 = "v2"
	// PrefixV2 is the string prefix prepended to all v2 hash-chain values.
	PrefixV2 = "v2:"
	// GenesisHash is the previous-hash value used for the first entry in a chain.
	GenesisHash = ""

	utcMicrosecondLayout = "2006-01-02T15:04:05.000000Z"
)

// ChainRecord represents a single entry in a hash-chained ledger or audit log.
// Only Fields are committed by the v2 hash. ID is a diagnostic label: callers
// must also include the record ID, tenant, schema version, and all other fields
// requiring integrity protection in Fields in a stable, documented order.
type ChainRecord struct {
	ID        string
	HashChain string
	Fields    []string
}

// ChainVerificationResult reports the outcome of verifying a hash chain.
type ChainVerificationResult struct {
	Valid         bool
	TotalEntries  int
	VerifiedCount int
	BrokenEntryID string
	BrokenIndex   int
	ExpectedHash  string
	ActualHash    string
	ErrorMessage  string
}

// NormalizeTimestampUTC converts t to UTC and truncates it to microsecond
// precision. Persist the normalized value itself; database/driver timestamp
// rounding and reduced-precision columns require integration testing.
func NormalizeTimestampUTC(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}

// FormatTimestampUTC formats t in canonical UTC 6-digit microsecond RFC 3339 form.
func FormatTimestampUTC(t time.Time) string {
	return NormalizeTimestampUTC(t).Format(utcMicrosecondLayout)
}

// ComputeHashV2 computes a canonical length-prefixed SHA-256 digest over
// domainSep, prevHash, and fields, encoded as "v2:<base64url-nopad>".
func ComputeHashV2(domainSep, prevHash string, fields ...string) string {
	h := sha256.New()
	writeLengthPrefixedString(h, domainSep)
	writeLengthPrefixedString(h, prevHash)
	for _, field := range fields {
		writeLengthPrefixedString(h, field)
	}
	sum := h.Sum(nil)
	return PrefixV2 + base64.RawURLEncoding.EncodeToString(sum)
}

// IsV2Hash reports whether hash carries the canonical v2 prefix.
func IsV2Hash(hash string) bool {
	return strings.HasPrefix(hash, PrefixV2)
}

// VerifyChain validates an ordered sequence of ChainRecord entries from index
// 0 to N-1. Legacy non-v2 entries are permitted only before the first v2 entry
// and require legacyV1Fn; any non-v2 entry encountered after a v2 entry fails
// immediately with a downgrade error.
func VerifyChain(domainSep string, records []ChainRecord, legacyV1Fn func(prevHash string, rec ChainRecord) string) ChainVerificationResult {
	prevHash := GenesisHash
	sawV2 := false

	for i, rec := range records {
		if !IsV2Hash(rec.HashChain) {
			if sawV2 {
				return ChainVerificationResult{
					Valid:         false,
					TotalEntries:  len(records),
					VerifiedCount: i,
					BrokenEntryID: rec.ID,
					BrokenIndex:   i,
					ActualHash:    rec.HashChain,
					ErrorMessage:  "DOWNGRADE_DETECTED: legacy v1 hash encountered after v2 entry",
				}
			}
			if legacyV1Fn == nil {
				return ChainVerificationResult{
					Valid:         false,
					TotalEntries:  len(records),
					VerifiedCount: i,
					BrokenEntryID: rec.ID,
					BrokenIndex:   i,
					ActualHash:    rec.HashChain,
					ErrorMessage:  "LEGACY_V1_VERIFIER_MISSING: encountered non-v2 hash without legacy verifier",
				}
			}

			expected := legacyV1Fn(prevHash, rec)
			if rec.HashChain != expected {
				return ChainVerificationResult{
					Valid:         false,
					TotalEntries:  len(records),
					VerifiedCount: i,
					BrokenEntryID: rec.ID,
					BrokenIndex:   i,
					ExpectedHash:  expected,
					ActualHash:    rec.HashChain,
					ErrorMessage:  fmt.Sprintf("HASH_MISMATCH at index %d (entry %s)", i, rec.ID),
				}
			}
		} else {
			sawV2 = true
			expected := ComputeHashV2(domainSep, prevHash, rec.Fields...)
			if rec.HashChain != expected {
				return ChainVerificationResult{
					Valid:         false,
					TotalEntries:  len(records),
					VerifiedCount: i,
					BrokenEntryID: rec.ID,
					BrokenIndex:   i,
					ExpectedHash:  expected,
					ActualHash:    rec.HashChain,
					ErrorMessage:  fmt.Sprintf("HASH_MISMATCH at index %d (entry %s)", i, rec.ID),
				}
			}
		}

		prevHash = rec.HashChain
	}

	return ChainVerificationResult{
		Valid:         true,
		TotalEntries:  len(records),
		VerifiedCount: len(records),
		BrokenIndex:   -1,
	}
}

func writeLengthPrefixedString(w io.Writer, s string) {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(s)))
	_, _ = w.Write(lenBuf[:])
	_, _ = io.WriteString(w, s)
}
