package auditproof

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func runStreamingChain(t *testing.T, domainSep string, records []ChainRecord, legacyV1Fn func(string, ChainRecord) string, targets []int64) (ChainSummary, ChainVerificationResult, error) {
	t.Helper()
	v, err := NewChainVerifier(domainSep, legacyV1Fn, targets)
	if err != nil {
		return ChainSummary{}, ChainVerificationResult{}, err
	}
	var feedErr error
	for _, rec := range records {
		if err := v.Feed(rec); err != nil {
			feedErr = err
			break
		}
	}
	summary, res := v.Finish()
	return summary, res, feedErr
}

func TestChainVerifierEquivalenceWithVerifyChain(t *testing.T) {
	const domain = "auditproof-events-v1:tenant-eq"

	t.Run("empty", func(t *testing.T) {
		summary, got, feedErr := runStreamingChain(t, domain, nil, nil, []int64{0})
		if feedErr != nil {
			t.Fatalf("unexpected feed error: %v", feedErr)
		}
		want := VerifyChain(domain, nil, nil)
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
		if !summary.IsSealed() || summary.Domain() != domain || summary.TotalEntries() != 0 || summary.HeadHash() != GenesisHash || summary.UsedLegacyV1() {
			t.Fatalf("unexpected empty summary: sealed=%v domain=%q total=%d head=%q legacy=%v", summary.IsSealed(), summary.Domain(), summary.TotalEntries(), summary.HeadHash(), summary.UsedLegacyV1())
		}
		c, ok := summary.Prefix(0)
		if !ok || c.Count != 0 || c.HeadHash != GenesisHash || c.MerkleRoot != CalculateMerkleRoot(nil) {
			t.Fatalf("unexpected empty prefix commitment: %+v ok=%v", c, ok)
		}
	})

	rows := make([][]string, 19)
	for i := range rows {
		rows[i] = []string{fmt.Sprintf("evt-%d", i+1), "tenant-eq", fmt.Sprintf("amount-%d", (i+1)*10)}
	}
	records := buildTestV2Chain(domain, rows)

	t.Run("valid_v2_chain", func(t *testing.T) {
		summary, got, feedErr := runStreamingChain(t, domain, records, nil, []int64{0, 1, 7, 19})
		if feedErr != nil {
			t.Fatalf("unexpected feed error: %v", feedErr)
		}
		want := VerifyChain(domain, records, nil)
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
		if !summary.IsSealed() || summary.TotalEntries() != 19 || summary.HeadHash() != records[18].HashChain || summary.HeadEntryID() != records[18].ID || summary.UsedLegacyV1() {
			t.Fatalf("unexpected summary metadata: %+v", summary)
		}
	})

	for _, tamperIdx := range []int{0, 9, 18} {
		t.Run(fmt.Sprintf("tampered_index_%d", tamperIdx), func(t *testing.T) {
			tampered := append([]ChainRecord(nil), records...)
			tampered[tamperIdx].Fields = append([]string(nil), tampered[tamperIdx].Fields...)
			tampered[tamperIdx].Fields[2] = "tampered-value"

			summary, got, feedErr := runStreamingChain(t, domain, tampered, nil, []int64{19})
			if feedErr == nil {
				t.Fatal("expected Feed error on tampered record")
			}
			if summary.IsSealed() {
				t.Fatal("failed scan must never produce a sealed summary")
			}
			want := VerifyChain(domain, tampered, nil)
			if got.Valid || got.VerifiedCount != want.VerifiedCount || got.BrokenEntryID != want.BrokenEntryID || got.BrokenIndex != want.BrokenIndex || got.ExpectedHash != want.ExpectedHash || got.ActualHash != want.ActualHash || got.ErrorMessage != want.ErrorMessage {
				t.Fatalf("mismatch vs VerifyChain:\ngot:  %+v\nwant: %+v", got, want)
			}
		})
	}
}

func TestChainVerifierLegacyPrefixAndDowngrade(t *testing.T) {
	suite := loadGoldenVectors(t)
	const domain = "auditproof-events-v1:legacy-test"

	for _, tc := range suite.ChainTransitionCases {
		t.Run("golden/"+tc.Name, func(t *testing.T) {
			records := make([]ChainRecord, len(tc.Sequence))
			prev := GenesisHash
			for i, kind := range tc.Sequence {
				rec := ChainRecord{
					ID:     fmt.Sprintf("entry-%d", i),
					Fields: []string{fmt.Sprintf("entry-%d", i), "actor", "action"},
				}
				if kind == "v1" {
					rec.HashChain = legacyV1TestHash(prev, rec)
				} else {
					rec.HashChain = ComputeHashV2(domain, prev, rec.Fields...)
				}
				records[i] = rec
				prev = rec.HashChain
			}

			summary, got, feedErr := runStreamingChain(t, domain, records, legacyV1TestHash, []int64{int64(len(records))})
			want := VerifyChain(domain, records, legacyV1TestHash)

			if got.Valid != tc.ExpectValid || got.Valid != want.Valid {
				t.Fatalf("Valid=%v (want %v, VerifyChain=%v) err=%q feedErr=%v", got.Valid, tc.ExpectValid, want.Valid, got.ErrorMessage, feedErr)
			}
			if tc.ExpectDowngradeError && !strings.Contains(got.ErrorMessage, "DOWNGRADE_DETECTED") {
				t.Fatalf("expected DOWNGRADE_DETECTED, got %q", got.ErrorMessage)
			}
			if got.Valid {
				if !summary.IsSealed() {
					t.Fatal("valid transition must seal summary")
				}
				expectLegacy := len(tc.Sequence) > 0 && tc.Sequence[0] == "v1"
				if summary.UsedLegacyV1() != expectLegacy {
					t.Fatalf("UsedLegacyV1() = %v, want %v", summary.UsedLegacyV1(), expectLegacy)
				}
			} else if summary.IsSealed() {
				t.Fatal("failed transition must not seal summary")
			}
		})
	}

	t.Run("missing_legacy_verifier", func(t *testing.T) {
		rec := ChainRecord{ID: "legacy-0", Fields: []string{"legacy-0"}}
		rec.HashChain = legacyV1TestHash(GenesisHash, rec)
		records := []ChainRecord{rec}

		summary, got, feedErr := runStreamingChain(t, domain, records, nil, []int64{1})
		want := VerifyChain(domain, records, nil)
		if feedErr == nil || summary.IsSealed() || got != want {
			t.Fatalf("got=(sealed=%v, %+v, feedErr=%v), want=%+v", summary.IsSealed(), got, feedErr, want)
		}
	})

	t.Run("tampered_legacy_prefix", func(t *testing.T) {
		rec := ChainRecord{ID: "legacy-0", Fields: []string{"legacy-0"}, HashChain: strings.Repeat("a", 64)}
		records := []ChainRecord{rec}

		summary, got, feedErr := runStreamingChain(t, domain, records, legacyV1TestHash, []int64{1})
		want := VerifyChain(domain, records, legacyV1TestHash)
		if feedErr == nil || summary.IsSealed() || got != want {
			t.Fatalf("got=(sealed=%v, %+v, feedErr=%v), want=%+v", summary.IsSealed(), got, feedErr, want)
		}
	})
}

func TestChainVerifierMultiCheckpointBoundaries(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	const domain = "auditproof-events-v1:tenant-multi"
	const tenant = "tenant-multi"
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	rows := make([][]string, 15)
	for i := range rows {
		rows[i] = []string{fmt.Sprintf("id-%d", i+1), tenant, fmt.Sprintf("v-%d", i+1)}
	}
	records := buildTestV2Chain(domain, rows)

	signAt := func(seq, count int64) Checkpoint {
		t.Helper()
		head := GenesisHash
		var hashes []string
		if count > 0 {
			head = records[count-1].HashChain
			hashes = make([]string, count)
			for i := int64(0); i < count; i++ {
				hashes[i] = records[i].HashChain
			}
		}
		cp, err := SignCheckpoint(Checkpoint{
			Domain:      domain,
			TenantID:    tenant,
			Sequence:    seq,
			HeadHash:    head,
			MerkleRoot:  CalculateMerkleRoot(hashes),
			RecordCount: count,
			IssuedAt:    now.Add(-time.Minute),
			KeyID:       "key-1",
		}, priv)
		if err != nil {
			t.Fatal(err)
		}
		return cp
	}

	cp0 := signAt(1, 0)
	cpPrev := signAt(2, 5)
	cpNext := signAt(3, 11)
	cpEnd := signAt(4, 15)
	policy := CheckpointPolicy{Domain: domain, TenantID: tenant, KeyID: "key-1", MinSequence: 1, MaxAge: time.Hour, MaxFutureSkew: time.Second, Now: now}

	// Pass unsorted + duplicate targets; verify all four checkpoints against one scan.
	targets := []int64{11, 5, 0, 15, 5, 11}
	summary, scanRes, feedErr := runStreamingChain(t, domain, records, nil, targets)
	if feedErr != nil || !scanRes.Valid || !summary.IsSealed() {
		t.Fatalf("single scan failed: feedErr=%v res=%+v sealed=%v", feedErr, scanRes, summary.IsSealed())
	}
	// Mutating original input slice must not affect sealed summary.
	targets[0] = 999
	if !summary.HasRequestedTarget(11) || summary.HasRequestedTarget(999) {
		t.Fatal("mutating caller targets slice corrupted summary")
	}

	for name, cp := range map[string]Checkpoint{
		"genesis_0": cp0,
		"prev_5":    cpPrev,
		"next_11":   cpNext,
		"end_15":    cpEnd,
	} {
		got := VerifyCheckpointPolicyAgainstSummary(domain, summary, cp, pub, policy)
		want := VerifyChainWithCheckpointPolicy(domain, records, cp, pub, nil, policy)
		if got != want || !got.Valid {
			t.Fatalf("%s: got=%+v want=%+v", name, got, want)
		}
	}

	// Tamper in unanchored tail (after cpNext=11, at index 13) MUST still fail the scan,
	// and earlier captured boundary 5 must NOT be exposed or accepted via the unsealed summary.
	tailTampered := append([]ChainRecord(nil), records...)
	tailTampered[13].Fields = append([]string(nil), tailTampered[13].Fields...)
	tailTampered[13].Fields[2] = "tampered-tail"
	badSummary, badRes, badFeedErr := runStreamingChain(t, domain, tailTampered, nil, []int64{5, 11})
	if badFeedErr == nil || badRes.Valid || badSummary.IsSealed() || badRes.BrokenIndex != 13 {
		t.Fatalf("expected tail tamper detection at index 13, got sealed=%v res=%+v err=%v", badSummary.IsSealed(), badRes, badFeedErr)
	}
	if _, ok := badSummary.Prefix(5); ok {
		t.Fatal("unsealed failed summary must not expose earlier captured prefix 5")
	}
	if got := VerifyCheckpointPolicyAgainstSummary(domain, badSummary, cpPrev, pub, policy); got.Valid || !strings.Contains(got.ErrorMessage, "SUMMARY_UNSEALED") {
		t.Fatalf("failed summary must fail with SUMMARY_UNSEALED for earlier checkpoint, got %+v", got)
	}
}

func TestVerifyCheckpointAgainstSummaryNegativeCases(t *testing.T) {
	records, cp, pub, priv, policy := checkpointFixture(t)
	otherPub, _, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	summary, scanRes, feedErr := runStreamingChain(t, "ledger", records, nil, []int64{0, 1, 2, 5})
	if feedErr != nil || !scanRes.Valid || !summary.IsSealed() {
		t.Fatalf("fixture scan failed: %v %+v", feedErr, scanRes)
	}

	t.Run("policy_inconsistent_signed_checkpoints", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			change func(*Checkpoint)
		}{
			{"wrong_domain", func(cp *Checkpoint) { cp.Domain = "another-ledger" }},
			{"wrong_tenant", func(cp *Checkpoint) { cp.TenantID = "tenant-b" }},
			{"wrong_key_id", func(cp *Checkpoint) { cp.KeyID = "key-b" }},
			{"wrong_head", func(cp *Checkpoint) { cp.HeadHash = ComputeHashV2("ledger", GenesisHash, "wrong") }},
			{"wrong_root", func(cp *Checkpoint) { cp.MerkleRoot = strings.Repeat("f", 64) }},
			{"rollback_sequence", func(cp *Checkpoint) { cp.Sequence = 6 }},
			{"stale", func(cp *Checkpoint) { cp.IssuedAt = policy.Now.Add(-2 * time.Hour) }},
			{"future", func(cp *Checkpoint) { cp.IssuedAt = policy.Now.Add(time.Minute) }},
			{"zero_time", func(cp *Checkpoint) { cp.IssuedAt = time.Time{} }},
			{"tail_deletion_requested_5", func(cp *Checkpoint) { cp.RecordCount = 5 }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				changed := cp
				tc.change(&changed)
				signed, err := SignCheckpoint(changed, priv)
				if err != nil {
					t.Fatal(err)
				}
				got := VerifyCheckpointPolicyAgainstSummary("ledger", summary, signed, pub, policy)
				want := VerifyChainWithCheckpointPolicy("ledger", records, signed, pub, nil, policy)
				if got.Valid || got != want {
					t.Fatalf("parity mismatch for %s:\ngot:  %+v\nwant: %+v", tc.name, got, want)
				}
			})
		}
	})

	t.Run("malformed_signatures_and_fields", func(t *testing.T) {
		badSig := cp
		badSig.Signature = "not-valid-base64!!!"
		emptySig := cp
		emptySig.Signature = ""
		negSeq := cp
		negSeq.Sequence = -1
		negCount := cp
		negCount.RecordCount = -1
		wrongKey := cp

		for _, tc := range []struct {
			name string
			cp   Checkpoint
			key  ed25519.PublicKey
		}{
			{"corrupt_sig_encoding", badSig, pub},
			{"empty_sig", emptySig, pub},
			{"negative_seq", negSeq, pub},
			{"negative_record_count", negCount, pub},
			{"wrong_public_key", wrongKey, otherPub},
			{"short_public_key", wrongKey, ed25519.PublicKey{1, 2, 3}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got := VerifyCheckpointAgainstSummary("ledger", summary, tc.cp, tc.key)
				want := VerifyChainWithCheckpoint("ledger", records, tc.cp, tc.key, nil)
				if got.Valid || got != want {
					t.Fatalf("parity mismatch for %s:\ngot:  %+v\nwant: %+v", tc.name, got, want)
				}
			})
		}
	})

	t.Run("zero_record_checkpoint_rules", func(t *testing.T) {
		validZero := cp
		validZero.RecordCount = 0
		validZero.HeadHash = GenesisHash
		validZero.MerkleRoot = CalculateMerkleRoot(nil)
		validZero, err := SignCheckpoint(validZero, priv)
		if err != nil {
			t.Fatal(err)
		}
		if got := VerifyCheckpointAgainstSummary("ledger", summary, validZero, pub); !got.Valid {
			t.Fatalf("expected valid zero checkpoint, got %+v", got)
		}

		badHead := validZero
		badHead.HeadHash = records[0].HashChain
		badHead, err = SignCheckpoint(badHead, priv)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := VerifyCheckpointAgainstSummary("ledger", summary, badHead, pub), VerifyChainWithCheckpoint("ledger", records, badHead, pub, nil); got.Valid || got != want {
			t.Fatalf("zero bad head mismatch:\ngot:  %+v\nwant: %+v", got, want)
		}

		badRoot := validZero
		badRoot.MerkleRoot = strings.Repeat("e", 64)
		badRoot, err = SignCheckpoint(badRoot, priv)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := VerifyCheckpointAgainstSummary("ledger", summary, badRoot, pub), VerifyChainWithCheckpoint("ledger", records, badRoot, pub, nil); got.Valid || got != want {
			t.Fatalf("zero bad root mismatch:\ngot:  %+v\nwant: %+v", got, want)
		}
	})

	t.Run("policy_domain_mismatch", func(t *testing.T) {
		p := policy
		p.Domain = "other-domain"
		got := VerifyCheckpointPolicyAgainstSummary("ledger", summary, cp, pub, p)
		want := VerifyChainWithCheckpointPolicy("ledger", records, cp, pub, nil, p)
		if got.Valid || got != want {
			t.Fatalf("got=%+v want=%+v", got, want)
		}
	})

	t.Run("direct_checkpoint_domain_mismatch", func(t *testing.T) {
		wrongDomain := cp
		wrongDomain.Domain = "other-ledger"
		wrongDomain, err := SignCheckpoint(wrongDomain, priv)
		if err != nil {
			t.Fatal(err)
		}
		got := VerifyCheckpointAgainstSummary("ledger", summary, wrongDomain, pub)
		want := VerifyChainWithCheckpoint("ledger", records, wrongDomain, pub, nil)
		if got.Valid || got != want || !strings.Contains(got.ErrorMessage, "CHECKPOINT_DOMAIN_MISMATCH") {
			t.Fatalf("got=%+v want=%+v", got, want)
		}
	})

	t.Run("full_tree_root_for_shorter_checkpoint_prefix", func(t *testing.T) {
		shortCP := cp
		shortCP.RecordCount = 1
		shortCP.HeadHash = records[0].HashChain
		shortCP.MerkleRoot = CalculateMerkleRoot([]string{records[0].HashChain, records[1].HashChain})
		shortCP, err := SignCheckpoint(shortCP, priv)
		if err != nil {
			t.Fatal(err)
		}
		got := VerifyCheckpointPolicyAgainstSummary("ledger", summary, shortCP, pub, policy)
		want := VerifyChainWithCheckpointPolicy("ledger", records, shortCP, pub, nil, policy)
		if got.Valid || got != want || !strings.Contains(got.ErrorMessage, "CHECKPOINT_ROOT_MISMATCH") {
			t.Fatalf("got=%+v want=%+v", got, want)
		}
	})

	t.Run("tail_deletion_unrequested_and_full_wipe", func(t *testing.T) {
		// Regression for F1: TAIL_DELETION_DETECTED must take precedence over
		// CHECKPOINT_BOUNDARY_NOT_CAPTURED when total < cp.RecordCount.
		unrequestedSummary, _, err := runStreamingChain(t, "ledger", records, nil, []int64{0, 2})
		if err != nil || !unrequestedSummary.IsSealed() {
			t.Fatalf("scan failed: %v", err)
		}
		cp5 := cp
		cp5.RecordCount = 5
		cp5, err = SignCheckpoint(cp5, priv)
		if err != nil {
			t.Fatal(err)
		}
		got := VerifyCheckpointPolicyAgainstSummary("ledger", unrequestedSummary, cp5, pub, policy)
		want := VerifyChainWithCheckpointPolicy("ledger", records, cp5, pub, nil, policy)
		if got.Valid || got != want || !strings.Contains(got.ErrorMessage, "TAIL_DELETION_DETECTED") {
			t.Fatalf("unrequested tail deletion mismatch:\ngot:  %+v\nwant: %+v", got, want)
		}

		// Full-table wipe (0 records) against cp expecting 2 records.
		emptySummary, _, err := runStreamingChain(t, "ledger", nil, nil, []int64{0})
		if err != nil || !emptySummary.IsSealed() {
			t.Fatalf("empty scan failed: %v", err)
		}
		gotWipe := VerifyCheckpointPolicyAgainstSummary("ledger", emptySummary, cp, pub, policy)
		wantWipe := VerifyChainWithCheckpointPolicy("ledger", nil, cp, pub, nil, policy)
		if gotWipe.Valid || gotWipe != wantWipe || !strings.Contains(gotWipe.ErrorMessage, "TAIL_DELETION_DETECTED") {
			t.Fatalf("full-wipe mismatch:\ngot:  %+v\nwant: %+v", gotWipe, wantWipe)
		}
	})

	t.Run("incomplete_checkpoint_policy_fields", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			change func(*CheckpointPolicy)
		}{
			{"empty_domain", func(p *CheckpointPolicy) { p.Domain = "" }},
			{"empty_tenant", func(p *CheckpointPolicy) { p.TenantID = "" }},
			{"empty_key_id", func(p *CheckpointPolicy) { p.KeyID = "" }},
			{"negative_min_seq", func(p *CheckpointPolicy) { p.MinSequence = -1 }},
			{"zero_max_age", func(p *CheckpointPolicy) { p.MaxAge = 0 }},
			{"negative_skew", func(p *CheckpointPolicy) { p.MaxFutureSkew = -1 }},
			{"zero_now", func(p *CheckpointPolicy) { p.Now = time.Time{} }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				p := policy
				tc.change(&p)
				got := VerifyCheckpointPolicyAgainstSummary("ledger", summary, cp, pub, p)
				want := VerifyChainWithCheckpointPolicy("ledger", records, cp, pub, nil, p)
				if got.Valid || got != want {
					t.Fatalf("%s: got=%+v want=%+v", tc.name, got, want)
				}
			})
		}
	})

	t.Run("legacy_v1_summary_v2_only_vs_opt_in", func(t *testing.T) {
		// Regression for F2: strict v2-only checkpoint verifiers must reject a
		// ChainSummary scanned with legacyV1Fn != nil, while explicit legacy
		// opt-in variants preserve parity with VerifyChainWithCheckpoint*.
		rec0 := ChainRecord{ID: "leg-0", Fields: []string{"leg-0", "tenant-a", "10"}}
		rec0.HashChain = legacyV1TestHash(GenesisHash, rec0)
		rec1 := ChainRecord{ID: "v2-1", Fields: []string{"v2-1", "tenant-a", "20"}}
		rec1.HashChain = ComputeHashV2("ledger", rec0.HashChain, rec1.Fields...)
		legRecords := []ChainRecord{rec0, rec1}

		legCP, err := SignCheckpoint(Checkpoint{
			Domain:      "ledger",
			TenantID:    "tenant-a",
			Sequence:    7,
			HeadHash:    rec1.HashChain,
			MerkleRoot:  CalculateMerkleRoot([]string{rec0.HashChain, rec1.HashChain}),
			RecordCount: 2,
			IssuedAt:    policy.Now.Add(-time.Minute),
			KeyID:       "key-a",
		}, priv)
		if err != nil {
			t.Fatal(err)
		}

		legSummary, scanRes, err := runStreamingChain(t, "ledger", legRecords, legacyV1TestHash, []int64{2})
		if err != nil || !scanRes.Valid || !legSummary.IsSealed() || !legSummary.UsedLegacyV1() {
			t.Fatalf("legacy scan failed: err=%v res=%+v sealed=%v legacy=%v", err, scanRes, legSummary.IsSealed(), legSummary.UsedLegacyV1())
		}

		if got := VerifyCheckpointAgainstSummary("ledger", legSummary, legCP, pub); got.Valid || !strings.Contains(got.ErrorMessage, "LEGACY_V1_NOT_ALLOWED") {
			t.Fatalf("strict VerifyCheckpointAgainstSummary accepted legacy summary: %+v", got)
		}
		if got := VerifyCheckpointPolicyAgainstSummary("ledger", legSummary, legCP, pub, policy); got.Valid || !strings.Contains(got.ErrorMessage, "LEGACY_V1_NOT_ALLOWED") {
			t.Fatalf("strict VerifyCheckpointPolicyAgainstSummary accepted legacy summary: %+v", got)
		}

		if got, want := VerifyCheckpointWithLegacyAgainstSummary("ledger", legSummary, legCP, pub), VerifyChainWithCheckpoint("ledger", legRecords, legCP, pub, legacyV1TestHash); !got.Valid || got != want {
			t.Fatalf("legacy opt-in mismatch:\ngot:  %+v\nwant: %+v", got, want)
		}
		if got, want := VerifyCheckpointPolicyWithLegacyAgainstSummary("ledger", legSummary, legCP, pub, policy), VerifyChainWithCheckpointPolicy("ledger", legRecords, legCP, pub, legacyV1TestHash, policy); !got.Valid || got != want {
			t.Fatalf("legacy policy opt-in mismatch:\ngot:  %+v\nwant: %+v", got, want)
		}
	})
}

func TestChainSummaryContextBindingAndImmutability(t *testing.T) {
	records, cp, pub, priv, policy := checkpointFixture(t)

	// 1. Unsealed zero summary must be rejected.
	var unsealed ChainSummary
	if unsealed.IsSealed() || unsealed.Domain() != "" || unsealed.TotalEntries() != 0 || unsealed.HasRequestedTarget(0) || unsealed.RequestedTargets() != nil {
		t.Fatal("zero ChainSummary must expose empty unsealed state")
	}
	if got := VerifyCheckpointAgainstSummary("ledger", unsealed, cp, pub); got.Valid || !strings.Contains(got.ErrorMessage, "SUMMARY_UNSEALED") {
		t.Fatalf("expected SUMMARY_UNSEALED, got %+v", got)
	}
	if got := VerifyCheckpointPolicyAgainstSummary("ledger", unsealed, cp, pub, policy); got.Valid || !strings.Contains(got.ErrorMessage, "SUMMARY_UNSEALED") {
		t.Fatalf("expected SUMMARY_UNSEALED in policy mode, got %+v", got)
	}

	// 2. Cross-domain reuse must be rejected even with a valid checkpoint for the other domain.
	summary, scanRes, feedErr := runStreamingChain(t, "ledger", records, nil, []int64{2})
	if feedErr != nil || !scanRes.Valid || !summary.IsSealed() {
		t.Fatalf("scan failed: %v %+v", feedErr, scanRes)
	}
	otherDomainCP := cp
	otherDomainCP.Domain = "other-ledger"
	otherDomainCP, err := SignCheckpoint(otherDomainCP, priv)
	if err != nil {
		t.Fatal(err)
	}
	otherPolicy := policy
	otherPolicy.Domain = "other-ledger"
	if got := VerifyCheckpointAgainstSummary("other-ledger", summary, otherDomainCP, pub); got.Valid || !strings.Contains(got.ErrorMessage, "SUMMARY_DOMAIN_MISMATCH") {
		t.Fatalf("expected SUMMARY_DOMAIN_MISMATCH, got %+v", got)
	}
	if got := VerifyCheckpointPolicyAgainstSummary("other-ledger", summary, otherDomainCP, pub, otherPolicy); got.Valid || !strings.Contains(got.ErrorMessage, "SUMMARY_DOMAIN_MISMATCH") {
		t.Fatalf("expected SUMMARY_DOMAIN_MISMATCH in policy mode, got %+v", got)
	}

	// 3. Unrequested checkpoint boundaries (including 0 and 1 when only [2] was requested) must be rejected.
	cpAt1 := cp
	cpAt1.RecordCount = 1
	cpAt1.HeadHash = records[0].HashChain
	cpAt1.MerkleRoot = CalculateMerkleRoot([]string{records[0].HashChain})
	cpAt1, err = SignCheckpoint(cpAt1, priv)
	if err != nil {
		t.Fatal(err)
	}
	if got := VerifyCheckpointAgainstSummary("ledger", summary, cpAt1, pub); got.Valid || !strings.Contains(got.ErrorMessage, "CHECKPOINT_BOUNDARY_NOT_CAPTURED") {
		t.Fatalf("expected CHECKPOINT_BOUNDARY_NOT_CAPTURED for unrequested boundary 1, got %+v", got)
	}

	cpAt0 := cp
	cpAt0.RecordCount = 0
	cpAt0.HeadHash = GenesisHash
	cpAt0.MerkleRoot = CalculateMerkleRoot(nil)
	cpAt0, err = SignCheckpoint(cpAt0, priv)
	if err != nil {
		t.Fatal(err)
	}
	if got := VerifyCheckpointAgainstSummary("ledger", summary, cpAt0, pub); got.Valid || !strings.Contains(got.ErrorMessage, "CHECKPOINT_BOUNDARY_NOT_CAPTURED") {
		t.Fatalf("expected CHECKPOINT_BOUNDARY_NOT_CAPTURED for unrequested boundary 0, got %+v", got)
	}

	// 4. Mutating Returned RequestedTargets slice must not mutate summary.
	gotTargets := summary.RequestedTargets()
	gotTargets[0] = 777
	if !summary.HasRequestedTarget(2) || summary.HasRequestedTarget(777) {
		t.Fatal("mutating RequestedTargets() slice corrupted internal summary state")
	}
}

func TestChainVerifierLifecycleAndOverflow(t *testing.T) {
	// Invalid configurations.
	if _, err := NewChainVerifier("", nil, nil); !errors.Is(err, ErrInvalidVerifierConfig) {
		t.Fatalf("empty domain err = %v, want ErrInvalidVerifierConfig", err)
	}
	if _, err := NewChainVerifier("ledger", nil, []int64{-1}); !errors.Is(err, ErrInvalidVerifierConfig) {
		t.Fatalf("negative target err = %v, want ErrInvalidVerifierConfig", err)
	}
	tooMany := make([]int64, MaxPrefixTargets+1)
	if _, err := NewChainVerifier("ledger", nil, tooMany); !errors.Is(err, ErrInvalidVerifierConfig) {
		t.Fatalf("too many targets (duplicates) err = %v, want ErrInvalidVerifierConfig", err)
	}
	// Exact upper bound MaxPrefixTargets (16 distinct targets) must succeed.
	exactMax := make([]int64, MaxPrefixTargets)
	for i := range exactMax {
		exactMax[i] = int64(i)
	}
	vMax, err := NewChainVerifier("ledger", nil, exactMax)
	if err != nil {
		t.Fatalf("exact MaxPrefixTargets failed: %v", err)
	}
	if sMax, rMax := vMax.Finish(); !sMax.IsSealed() || !rMax.Valid || len(sMax.RequestedTargets()) != MaxPrefixTargets {
		t.Fatalf("exact MaxPrefixTargets Finish unexpected: sealed=%v res=%+v targets=%d", sMax.IsSealed(), rMax, len(sMax.RequestedTargets()))
	}

	// Zero-value and nil verifiers must fail closed.
	var uninit ChainVerifier
	if err := uninit.Feed(ChainRecord{}); !errors.Is(err, ErrVerifierFailed) {
		t.Fatalf("uninitialized Feed err = %v, want ErrVerifierFailed", err)
	}
	if s, r := uninit.Finish(); s.IsSealed() || r.Valid {
		t.Fatalf("uninitialized Finish must fail closed, got sealed=%v res=%+v", s.IsSealed(), r)
	}
	var nilV *ChainVerifier
	if err := nilV.Feed(ChainRecord{}); !errors.Is(err, ErrVerifierFailed) {
		t.Fatalf("nil Feed err = %v, want ErrVerifierFailed", err)
	}
	if s, r := nilV.Finish(); s.IsSealed() || r.Valid {
		t.Fatalf("nil Finish must fail closed, got sealed=%v res=%+v", s.IsSealed(), r)
	}

	records := buildTestV2Chain("ledger", [][]string{{"id-1", "a"}, {"id-2", "b"}})

	// Feed after Finish must return ErrVerifierFinalized without altering the sealed summary.
	v, err := NewChainVerifier("ledger", nil, []int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Feed(records[0]); err != nil {
		t.Fatal(err)
	}
	summary1, res1 := v.Finish()
	if !summary1.IsSealed() || !res1.Valid || summary1.TotalEntries() != 1 {
		t.Fatalf("unexpected finish state: sealed=%v res=%+v", summary1.IsSealed(), res1)
	}
	if err := v.Feed(records[1]); !errors.Is(err, ErrVerifierFinalized) {
		t.Fatalf("Feed after Finish err = %v, want ErrVerifierFinalized", err)
	}
	summary2, res2 := v.Finish()
	if !summary2.IsSealed() || summary2.TotalEntries() != 1 || res2 != res1 {
		t.Fatalf("repeated Finish after rejected Feed changed state: sealed=%v total=%d res=%+v", summary2.IsSealed(), summary2.TotalEntries(), res2)
	}

	// Feed after failure must return ErrVerifierFailed and Finish must remain unsealed.
	vf, err := NewChainVerifier("ledger", nil, []int64{2})
	if err != nil {
		t.Fatal(err)
	}
	bad := records[0]
	bad.Fields = []string{"id-1", "tampered"}
	if err := vf.Feed(bad); err == nil {
		t.Fatal("expected mismatch error")
	}
	if err := vf.Feed(records[1]); !errors.Is(err, ErrVerifierFailed) {
		t.Fatalf("Feed after failure err = %v, want ErrVerifierFailed", err)
	}
	if s, r := vf.Finish(); s.IsSealed() || r.Valid || r.BrokenIndex != 0 {
		t.Fatalf("Finish after failure must return unsealed failure at index 0, got sealed=%v res=%+v", s.IsSealed(), r)
	}

	// Counter overflow transitions to Failed and refuses to seal (with non-negative clamped counts).
	vo, err := NewChainVerifier("ledger", nil, []int64{0})
	if err != nil {
		t.Fatal(err)
	}
	vo.count = int64(math.MaxInt)
	if err := vo.Feed(records[0]); !errors.Is(err, ErrCounterOverflow) {
		t.Fatalf("overflow Feed err = %v, want ErrCounterOverflow", err)
	}
	if err := vo.Feed(records[0]); !errors.Is(err, ErrVerifierFailed) {
		t.Fatalf("post-overflow Feed err = %v, want ErrVerifierFailed", err)
	}
	if s, r := vo.Finish(); s.IsSealed() || r.Valid || r.TotalEntries < 0 || r.VerifiedCount < 0 || !strings.Contains(r.ErrorMessage, "COUNTER_OVERFLOW") {
		t.Fatalf("post-overflow Finish must be unsealed COUNTER_OVERFLOW with non-negative counts, got sealed=%v res=%+v", s.IsSealed(), r)
	}

	// Negative internal count fails closed on both Feed and Finish.
	vNeg, err := NewChainVerifier("ledger", nil, []int64{0})
	if err != nil {
		t.Fatal(err)
	}
	vNeg.count = -1
	if err := vNeg.Feed(records[0]); !errors.Is(err, ErrVerifierFailed) {
		t.Fatalf("negative count Feed err = %v, want ErrVerifierFailed", err)
	}
	if s, r := vNeg.Finish(); s.IsSealed() || r.Valid {
		t.Fatalf("negative count Finish must fail closed, got sealed=%v res=%+v", s.IsSealed(), r)
	}
}
