package evidence

import (
	"encoding/json"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
)

func buildEvidenceTestEvents(tenant string, n int) []ledger.Event {
	out := make([]ledger.Event, n)
	prev := proof.GenesisHash
	base := proof.NormalizeTimestampUTC(time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))
	for i := 0; i < n; i++ {
		e := ledger.Event{
			TenantID:   tenant,
			Sequence:   int64(i + 1),
			ID:         "ev-" + string(rune('a'+i)),
			Actor:      "alice",
			Action:     "doc.create",
			Resource:   "doc/1",
			OccurredAt: base.Add(time.Duration(i) * time.Second),
			Data:       json.RawMessage(`{"ok":true}`),
		}
		e.HashChain = proof.ComputeHashV2(ledger.Domain(tenant), prev, e.Record().Fields...)
		out[i] = e
		prev = e.HashChain
	}
	return out
}

func TestVerifySummaryParityAndMetadataEnforcement(t *testing.T) {
	const tenant = "tenant-ev-stream"
	pub, priv, err := proof.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	now := proof.NormalizeTimestampUTC(time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC))
	events := buildEvidenceTestEvents(tenant, 3)
	cp, err := proof.SignCheckpoint(proof.Checkpoint{
		Domain:      ledger.Domain(tenant),
		TenantID:    tenant,
		Sequence:    2,
		HeadHash:    events[1].HashChain,
		MerkleRoot:  proof.CalculateMerkleRoot([]string{events[0].HashChain, events[1].HashChain}),
		RecordCount: 2,
		IssuedAt:    now.Add(-time.Minute),
		KeyID:       "local-ed25519-1",
	}, priv)
	if err != nil {
		t.Fatal(err)
	}

	// Happy path (live and historical maxAge=0).
	summary, err := ledger.SummarizeEvents(tenant, events, ledger.StreamOptions{
		PrefixTargets:         []int64{2},
		ValidateEventMetadata: true,
		MaxEvents:             10,
		MaxBytes:              1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySummary(tenant, summary, cp, pub, time.Hour, now); err != nil {
		t.Fatalf("live VerifySummary failed: %v", err)
	}
	if err := VerifySummary(tenant, summary, cp, pub, 0, now); err != nil {
		t.Fatalf("historical VerifySummary failed: %v", err)
	}

	// Summary scanned WITHOUT ValidateEventMetadata must be rejected by VerifySummary.
	noMetaSummary, err := ledger.SummarizeEvents(tenant, events, ledger.StreamOptions{
		PrefixTargets: []int64{2},
		MaxEvents:     10,
		MaxBytes:      1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySummary(tenant, noMetaSummary, cp, pub, time.Hour, now); err == nil {
		t.Fatal("VerifySummary accepted summary without ValidateEventMetadata")
	}

	// Unsealed, cross-tenant, missing boundary, stale, future, and wrong-key cases must fail.
	if err := VerifySummary(tenant, ledger.HistorySummary{}, cp, pub, time.Hour, now); err == nil {
		t.Fatal("accepted unsealed summary")
	}
	if err := VerifySummary("other-tenant", summary, cp, pub, time.Hour, now); err == nil {
		t.Fatal("accepted cross-tenant summary")
	}
	missingBoundary, err := ledger.SummarizeEvents(tenant, events, ledger.StreamOptions{
		PrefixTargets:         []int64{3},
		ValidateEventMetadata: true,
		MaxEvents:             10,
		MaxBytes:              1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySummary(tenant, missingBoundary, cp, pub, time.Hour, now); err == nil {
		t.Fatal("accepted summary missing checkpoint boundary 2")
	}
	if err := VerifySummary(tenant, summary, cp, pub, time.Second, now); err == nil {
		t.Fatal("accepted stale checkpoint")
	}
	otherPub, _, err := proof.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySummary(tenant, summary, cp, otherPub, time.Hour, now); err == nil {
		t.Fatal("accepted wrong public key")
	}

	// Tail deletion (empty history against cp expecting 2 records) must fail.
	emptySummary, err := ledger.SummarizeEvents(tenant, nil, ledger.StreamOptions{
		PrefixTargets:         []int64{0},
		ValidateEventMetadata: true,
		MaxEvents:             10,
		MaxBytes:              1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySummary(tenant, emptySummary, cp, pub, time.Hour, now); err == nil {
		t.Fatal("accepted truncated empty history")
	}
}
