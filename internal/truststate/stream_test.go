package truststate

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
)

func buildTrustEvents(tenant string, n int) []ledger.Event {
	out := make([]ledger.Event, n)
	prev := auditproof.GenesisHash
	base := auditproof.NormalizeTimestampUTC(time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))
	for i := 0; i < n; i++ {
		e := ledger.Event{
			TenantID:   tenant,
			Sequence:   int64(i + 1),
			ID:         fmt.Sprintf("ts-evt-%04d", i+1),
			Actor:      "sys",
			Action:     "evt.write",
			Resource:   fmt.Sprintf("item/%d", i+1),
			OccurredAt: base.Add(time.Duration(i) * time.Second),
			Data:       json.RawMessage(`{}`),
		}
		e.HashChain = auditproof.ComputeHashV2(ledger.Domain(tenant), prev, e.Record().Fields...)
		out[i] = e
		prev = e.HashChain
	}
	return out
}

func TestTrustStateStreamAdvance1000BatchAndMultiCheckpoint(t *testing.T) {
	const tenant = "tenant-ts-stream"
	pub, priv, err := auditproof.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	now := auditproof.NormalizeTimestampUTC(time.Date(2026, 12, 15, 12, 30, 0, 0, time.UTC))
	ring := Keyring{
		Format:   KeyringFormat,
		Domain:   ledger.Domain(tenant),
		TenantID: tenant,
		Keys: []Key{{
			ID:            "key-1",
			PublicKey:     base64.RawURLEncoding.EncodeToString(pub),
			Status:        "active",
			FirstSequence: 0,
		}},
	}
	policy := Policy{Keyring: ring, Now: now, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}

	genReceipt, err := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: ring.Domain, TenantID: tenant, KeyID: "key-1"}, priv)
	if err != nil {
		t.Fatal(err)
	}
	genSHA, err := receipts.Digest(genReceipt)
	if err != nil {
		t.Fatal(err)
	}
	cp0, err := auditproof.SignCheckpoint(auditproof.Checkpoint{
		Domain:      ring.Domain,
		TenantID:    tenant,
		Sequence:    1,
		HeadHash:    auditproof.GenesisHash,
		MerkleRoot:  auditproof.CalculateMerkleRoot(nil),
		RecordCount: 0,
		IssuedAt:    now.Add(-2 * time.Minute),
		KeyID:       "key-1",
	}, priv)
	if err != nil {
		t.Fatal(err)
	}
	state0, err := Bootstrap(genReceipt, cp0, nil, policy, genSHA)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	// Build 1,005 events; advance by a full 1,000-receipt batch in one transition while leaving 5 unanchored tail events.
	events := buildTrustEvents(tenant, 1005)
	additions := make([]receipts.Receipt, 1000)
	prevReceiptSHA := state0.Receipt.ReceiptSHA256
	for i := 0; i < 1000; i++ {
		ev := events[i]
		r, err := receipts.Sign(receipts.Payload{
			Format:                receipts.Format,
			Domain:                ring.Domain,
			TenantID:              tenant,
			EventSequence:         ev.Sequence,
			RecordCount:           ev.Sequence,
			EventID:               ev.ID,
			HeadHash:              ev.HashChain,
			PreviousReceiptSHA256: prevReceiptSHA,
			KeyID:                 "key-1",
		}, priv)
		if err != nil {
			t.Fatalf("Sign %d: %v", i, err)
		}
		prevReceiptSHA, err = receipts.Digest(r)
		if err != nil {
			t.Fatal(err)
		}
		additions[i] = r
	}

	summary, err := ledger.SummarizeEvents(tenant, events, ledger.StreamOptions{
		PrefixTargets:  []int64{0, 1000},
		CaptureSeqFrom: 1,
		CaptureSeqTo:   1000,
		MaxEvents:      1005,
		MaxBytes:       16 << 20,
	})
	if err != nil || !summary.IsSealed() {
		t.Fatalf("SummarizeEvents: %v", err)
	}
	c1000, ok := summary.Prefix(1000)
	if !ok {
		t.Fatal("missing prefix 1000")
	}
	cp1000, err := auditproof.SignCheckpoint(auditproof.Checkpoint{
		Domain:      ring.Domain,
		TenantID:    tenant,
		Sequence:    2,
		HeadHash:    c1000.HeadHash,
		MerkleRoot:  c1000.MerkleRoot,
		RecordCount: 1000,
		IssuedAt:    now.Add(-time.Minute),
		KeyID:       "key-1",
	}, priv)
	if err != nil {
		t.Fatal(err)
	}

	nextState, err := AdvanceStream(state0, additions, cp1000, summary, policy)
	if err != nil {
		t.Fatalf("AdvanceStream(1000 batch): %v", err)
	}
	if nextState.Receipt.Sequence != 1000 || nextState.Checkpoint.RecordCount != 1000 || nextState.Checkpoint.Sequence != 2 {
		t.Fatalf("unexpected nextState: %+v", nextState)
	}
	if err := VerifyStreamLive(nextState, summary, policy); err != nil {
		t.Fatalf("VerifyStreamLive: %v", err)
	}

	// RecoverAdvanceStream works even when checkpoint is stale (historical recovery).
	stalePolicy := policy
	stalePolicy.Now = now.Add(24 * time.Hour)
	if err := VerifyStreamLive(nextState, summary, stalePolicy); err == nil {
		t.Fatal("VerifyStreamLive accepted stale checkpoint")
	}
	recovered, err := RecoverAdvanceStream(state0, additions, cp1000, summary, stalePolicy)
	if err != nil {
		t.Fatalf("RecoverAdvanceStream failed: %v", err)
	}
	d1, _ := Digest(nextState)
	d2, _ := Digest(recovered)
	if d1 != d2 {
		t.Fatal("RecoverAdvanceStream digest differs from AdvanceStream")
	}

	// Idle renewal (prev == next == 1000, 0 receipts) in one scan.
	cpIdle, err := auditproof.SignCheckpoint(auditproof.Checkpoint{
		Domain:      ring.Domain,
		TenantID:    tenant,
		Sequence:    3,
		HeadHash:    c1000.HeadHash,
		MerkleRoot:  c1000.MerkleRoot,
		RecordCount: 1000,
		IssuedAt:    now,
		KeyID:       "key-1",
	}, priv)
	if err != nil {
		t.Fatal(err)
	}
	idleState, err := AdvanceStream(nextState, nil, cpIdle, summary, policy)
	if err != nil || idleState.Checkpoint.Sequence != 3 || idleState.Receipt.Sequence != 1000 {
		t.Fatalf("idle AdvanceStream failed: state=%+v err=%v", idleState, err)
	}

	// Missing requested boundary (summary without target 1000) must fail closed.
	missingSummary, err := ledger.SummarizeEvents(tenant, events, ledger.StreamOptions{
		PrefixTargets:  []int64{0},
		CaptureSeqFrom: 1,
		CaptureSeqTo:   1000,
		MaxEvents:      1005,
		MaxBytes:       16 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AdvanceStream(state0, additions, cp1000, missingSummary, policy); err == nil {
		t.Fatal("AdvanceStream accepted summary missing next checkpoint boundary 1000")
	}

	// Unsealed summary must fail closed.
	if err := VerifyStreamHistorical(nextState, ledger.HistorySummary{}, ring); err == nil {
		t.Fatal("VerifyStreamHistorical accepted unsealed summary")
	}

	// 1,001 additions must fail closed.
	tooMany := append(append([]receipts.Receipt(nil), additions...), additions[999])
	if _, err := AdvanceStream(state0, tooMany, cp1000, summary, policy); err == nil {
		t.Fatal("AdvanceStream accepted 1,001 receipt additions")
	}

	// Key rotation to key-2 (retiring key-1 at 1000): VerifyStreamHistorical accepts key-1 checkpoint,
	// VerifyStreamLive rejects retired key-1, and AdvanceStream advances cleanly to 1001 with key-2.
	pub2, priv2, err := auditproof.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	rotatedRing := Keyring{
		Format:   KeyringFormat,
		Domain:   ring.Domain,
		TenantID: tenant,
		Keys: []Key{
			{ID: "key-1", PublicKey: ring.Keys[0].PublicKey, Status: "retired", FirstSequence: 0, LastSequence: 1000},
			{ID: "key-2", PublicKey: base64.RawURLEncoding.EncodeToString(pub2), Status: "active", FirstSequence: 1001},
		},
	}
	rotatedPolicy := Policy{Keyring: rotatedRing, Now: now, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	rotSummary, err := ledger.SummarizeEvents(tenant, events, ledger.StreamOptions{
		PrefixTargets:  []int64{1000, 1001},
		CaptureSeqFrom: 1000,
		CaptureSeqTo:   1001,
		MaxEvents:      1005,
		MaxBytes:       16 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyStreamHistorical(nextState, rotSummary, rotatedRing); err != nil {
		t.Fatalf("VerifyStreamHistorical with rotated ring failed: %v", err)
	}
	if err := VerifyStreamLive(nextState, rotSummary, rotatedPolicy); err == nil {
		t.Fatal("VerifyStreamLive accepted retired checkpoint key")
	}
	r1001, err := receipts.Sign(receipts.Payload{
		Format:                receipts.Format,
		Domain:                ring.Domain,
		TenantID:              tenant,
		EventSequence:         1001,
		RecordCount:           1001,
		EventID:               events[1000].ID,
		HeadHash:              events[1000].HashChain,
		PreviousReceiptSHA256: nextState.Receipt.ReceiptSHA256,
		KeyID:                 "key-2",
	}, priv2)
	if err != nil {
		t.Fatal(err)
	}
	c1001, _ := rotSummary.Prefix(1001)
	cp1001, err := auditproof.SignCheckpoint(auditproof.Checkpoint{
		Domain:      ring.Domain,
		TenantID:    tenant,
		Sequence:    3,
		HeadHash:    c1001.HeadHash,
		MerkleRoot:  c1001.MerkleRoot,
		RecordCount: 1001,
		IssuedAt:    now,
		KeyID:       "key-2",
	}, priv2)
	if err != nil {
		t.Fatal(err)
	}
	rotState, err := AdvanceStream(nextState, []receipts.Receipt{r1001}, cp1001, rotSummary, rotatedPolicy)
	if err != nil || rotState.Receipt.KeyID != "key-2" || rotState.Checkpoint.KeyID != "key-2" {
		t.Fatalf("rotated AdvanceStream failed: state=%+v err=%v", rotState, err)
	}

	// Authentically signed checkpoint with wrong Merkle root must fail AdvanceStream.
	badRootCP := cp1001
	badRootCP.MerkleRoot = c1000.MerkleRoot
	badRootCP, err = auditproof.SignCheckpoint(badRootCP, priv2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AdvanceStream(nextState, []receipts.Receipt{r1001}, badRootCP, rotSummary, rotatedPolicy); err == nil {
		t.Fatal("AdvanceStream accepted signed checkpoint with wrong Merkle root")
	}

	// Cross-tenant summary must fail VerifyStreamHistorical.
	otherEvents := buildTrustEvents("other-tenant", 2)
	otherSummary, err := ledger.SummarizeEvents("other-tenant", otherEvents, ledger.StreamOptions{PrefixTargets: []int64{0, 2}, MaxEvents: 10, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyStreamHistorical(state0, otherSummary, ring); err == nil {
		t.Fatal("VerifyStreamHistorical accepted cross-tenant summary")
	}
}
