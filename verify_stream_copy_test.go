package auditproof

import (
	"crypto/ed25519"
	"fmt"
	"testing"
	"time"
)

func TestChainVerifierCopiesKeepIndependentPrefixCommitments(t *testing.T) {
	const domain = "auditproof-copy-regression"
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	pub := key.Public().(ed25519.PublicKey)
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	policy := CheckpointPolicy{Domain: domain, TenantID: "test", KeyID: "test", MinSequence: 1, MaxAge: time.Hour, Now: now}

	for _, copyAt := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("copy_after_%d_records", copyAt), func(t *testing.T) {
			rowsA := make([][]string, 3)
			rowsB := make([][]string, 3)
			for i := range rowsA {
				rowsA[i] = []string{fmt.Sprintf("common-%d", i)}
				rowsB[i] = rowsA[i]
				if i >= copyAt {
					rowsA[i] = []string{fmt.Sprintf("A-%d", i)}
					rowsB[i] = []string{fmt.Sprintf("B-%d", i)}
				}
			}
			recordsA := buildTestV2Chain(domain, rowsA)
			recordsB := buildTestV2Chain(domain, rowsB)
			a, err := NewChainVerifier(domain, nil, []int64{0, 1, 2, 3})
			if err != nil {
				t.Fatal(err)
			}
			for _, rec := range recordsA[:copyAt] {
				if err := a.Feed(rec); err != nil {
					t.Fatal(err)
				}
			}
			b := *a
			for i := copyAt; i < len(recordsA); i++ {
				if err := a.Feed(recordsA[i]); err != nil {
					t.Fatal(err)
				}
				if err := b.Feed(recordsB[i]); err != nil {
					t.Fatal(err)
				}
			}
			summaryA, resultA := a.Finish()
			summaryB, resultB := b.Finish()
			if !resultA.Valid || !resultB.Valid {
				t.Fatalf("independent scans failed: A=%+v B=%+v", resultA, resultB)
			}
			for _, scan := range []struct {
				name    string
				summary ChainSummary
				records []ChainRecord
				other   []ChainRecord
			}{{"A", summaryA, recordsA, recordsB}, {"B", summaryB, recordsB, recordsA}} {
				for count := 0; count <= len(scan.records); count++ {
					hashes := make([]string, count)
					head := GenesisHash
					for i := range hashes {
						hashes[i] = scan.records[i].HashChain
						head = hashes[i]
					}
					prefix, ok := scan.summary.Prefix(int64(count))
					if !ok || prefix.HeadHash != head || prefix.MerkleRoot != CalculateMerkleRoot(hashes) {
						t.Fatalf("%s prefix %d does not belong to its own scan: %+v", scan.name, count, prefix)
					}
					cp, err := SignCheckpoint(Checkpoint{Domain: domain, TenantID: "test", KeyID: "test", Sequence: 1, RecordCount: int64(count), HeadHash: head, MerkleRoot: CalculateMerkleRoot(hashes), IssuedAt: now}, key)
					if err != nil {
						t.Fatal(err)
					}
					if got := VerifyCheckpointPolicyAgainstSummary(domain, scan.summary, cp, pub, policy); !got.Valid {
						t.Fatalf("%s own checkpoint %d rejected: %+v", scan.name, count, got)
					}
					if count <= copyAt {
						continue
					}
					for i := range hashes {
						hashes[i] = scan.other[i].HashChain
					}
					cp.HeadHash = hashes[count-1]
					cp.MerkleRoot = CalculateMerkleRoot(hashes)
					cp, err = SignCheckpoint(cp, key)
					if err != nil {
						t.Fatal(err)
					}
					if got := VerifyChainWithCheckpoint(domain, scan.records, cp, pub, nil); got.Valid {
						t.Fatal("reference verifier unexpectedly accepted other branch")
					}
					if got := VerifyCheckpointAgainstSummary(domain, scan.summary, cp, pub); got.Valid {
						t.Fatalf("%s accepted other branch checkpoint %d", scan.name, count)
					}
					if got := VerifyCheckpointPolicyAgainstSummary(domain, scan.summary, cp, pub, policy); got.Valid {
						t.Fatalf("%s policy verifier accepted other branch checkpoint %d", scan.name, count)
					}
				}
			}
		})
	}
}
