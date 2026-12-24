package receipts

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
)

func buildReceiptLedgerEvents(tenant string, n int) []ledger.Event {
	out := make([]ledger.Event, n)
	prev := auditproof.GenesisHash
	base := auditproof.NormalizeTimestampUTC(time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))
	for i := 0; i < n; i++ {
		e := ledger.Event{
			TenantID:   tenant,
			Sequence:   int64(i + 1),
			ID:         fmt.Sprintf("rcpt-evt-%04d", i+1),
			Actor:      "sys",
			Action:     "evt.add",
			Resource:   fmt.Sprintf("r/%d", i+1),
			OccurredAt: base.Add(time.Duration(i) * time.Second),
			Data:       json.RawMessage(`{}`),
		}
		e.HashChain = auditproof.ComputeHashV2(ledger.Domain(tenant), prev, e.Record().Fields...)
		out[i] = e
		prev = e.HashChain
	}
	return out
}

func TestAdvanceWithSummaryBatch1000AndRotation(t *testing.T) {
	const tenant = "tenant-rcpt-1000"
	const batchSize = 1000
	pub1, priv1, err := auditproof.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	pub2, priv2, err := auditproof.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	pol1 := Policy{Domain: ledger.Domain(tenant), TenantID: tenant, KeyID: "key-1"}
	pol2 := Policy{Domain: ledger.Domain(tenant), TenantID: tenant, KeyID: "key-2"}

	gen, err := Sign(Payload{Format: Format, Domain: pol1.Domain, TenantID: tenant, KeyID: pol1.KeyID}, priv1)
	if err != nil {
		t.Fatal(err)
	}
	genSHA, err := Digest(gen)
	if err != nil {
		t.Fatal(err)
	}
	cursor, err := Bootstrap(gen, pub1, pol1, genSHA)
	if err != nil {
		t.Fatal(err)
	}

	events := buildReceiptLedgerEvents(tenant, batchSize+5)
	summary, err := ledger.SummarizeEvents(tenant, events, ledger.StreamOptions{
		CaptureSeqFrom: 1,
		CaptureSeqTo:   batchSize,
		MaxEvents:      int64(len(events)),
		MaxBytes:       16 << 20,
	})
	if err != nil || !summary.IsSealed() {
		t.Fatalf("SummarizeEvents failed: %v", err)
	}

	// Advance 1,000 contiguous receipts, rotating from key-1 to key-2 at sequence 501.
	var r499, r500 Receipt
	for i := 1; i <= batchSize; i++ {
		ev := events[i-1]
		useKey := priv1
		usePub := pub1
		oldPol := pol1
		newPol := pol1
		if i > 500 {
			useKey = priv2
			usePub = pub2
			newPol = pol2
			if i > 501 {
				oldPol = pol2
			}
		}
		r, err := Sign(Payload{
			Format:                Format,
			Domain:                newPol.Domain,
			TenantID:              tenant,
			EventSequence:         ev.Sequence,
			RecordCount:           ev.Sequence,
			EventID:               ev.ID,
			HeadHash:              ev.HashChain,
			PreviousReceiptSHA256: cursor.ReceiptSHA256,
			KeyID:                 newPol.KeyID,
		}, useKey)
		if err != nil {
			t.Fatalf("Sign %d: %v", i, err)
		}
		if i == 499 {
			r499 = r
		}
		if i == 500 {
			r500 = r
		}
		next, err := AdvanceWithPoliciesSummary(cursor, r, summary, usePub, oldPol, newPol)
		if err != nil {
			t.Fatalf("AdvanceWithPoliciesSummary %d: %v", i, err)
		}
		cursor = next
	}
	if cursor.Sequence != batchSize || cursor.HeadHash != events[batchSize-1].HashChain || cursor.KeyID != "key-2" {
		t.Fatalf("unexpected final cursor: %+v", cursor)
	}

	// Cross-key replay at seq 500 must fail.
	r500Key2, err := Sign(Payload{
		Format:                Format,
		Domain:                pol2.Domain,
		TenantID:              tenant,
		EventSequence:         500,
		RecordCount:           500,
		EventID:               events[499].ID,
		HeadHash:              events[499].HashChain,
		PreviousReceiptSHA256: r500.Payload.PreviousReceiptSHA256,
		KeyID:                 pol2.KeyID,
	}, priv2)
	if err != nil {
		t.Fatal(err)
	}
	cursor500 := Cursor{Format: CursorFormat, Domain: pol1.Domain, TenantID: tenant, KeyID: pol1.KeyID, Sequence: 500, ReceiptSHA256: mustDigest(t, r500), HeadHash: events[499].HashChain}
	if _, err := AdvanceWithPoliciesSummary(cursor500, r500Key2, summary, pub2, pol1, pol2); err == nil || !strings.Contains(err.Error(), "cross-key replay") {
		t.Fatalf("expected cross-key replay refusal, got %v", err)
	}

	// Unsealed summary must fail.
	var unsealed ledger.HistorySummary
	if _, err := AdvanceWithSummary(cursor500, r500, unsealed, pub1, pol1); err == nil {
		t.Fatal("accepted unsealed summary")
	}

	// Cross-tenant summary must fail.
	otherEvents := buildReceiptLedgerEvents("other-tenant", 2)
	otherSummary, err := ledger.SummarizeEvents("other-tenant", otherEvents, ledger.StreamOptions{CaptureSeqFrom: 1, CaptureSeqTo: 2, MaxEvents: 10, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AdvanceWithSummary(cursor500, r500, otherSummary, pub1, pol1); err == nil {
		t.Fatal("accepted cross-tenant summary")
	}

	// Missing captured event reference (seq 1001 not in [1..1000]) must fail closed.
	r1001, err := Sign(Payload{
		Format:                Format,
		Domain:                pol2.Domain,
		TenantID:              tenant,
		EventSequence:         1001,
		RecordCount:           1001,
		EventID:               events[1000].ID,
		HeadHash:              events[1000].HashChain,
		PreviousReceiptSHA256: cursor.ReceiptSHA256,
		KeyID:                 pol2.KeyID,
	}, priv2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AdvanceWithSummary(cursor, r1001, summary, pub2, pol2); err == nil || !strings.Contains(err.Error(), "missing captured event reference") {
		t.Fatalf("expected missing captured event reference error, got %v", err)
	}

	// Same-sequence replay (identical receipt) succeeds; fork (different receipt at same sequence) fails; rollback fails.
	if same, err := AdvanceWithSummary(cursor500, r500, summary, pub1, pol1); err != nil || same != cursor500 {
		t.Fatalf("same-sequence replay failed: %+v err=%v", same, err)
	}
	fork500, err := Sign(Payload{
		Format:                Format,
		Domain:                pol1.Domain,
		TenantID:              tenant,
		EventSequence:         500,
		RecordCount:           500,
		EventID:               events[499].ID,
		HeadHash:              events[499].HashChain,
		PreviousReceiptSHA256: strings.Repeat("a", 64),
		KeyID:                 pol1.KeyID,
	}, priv1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AdvanceWithSummary(cursor500, fork500, summary, pub1, pol1); err == nil || !strings.Contains(err.Error(), "fork") {
		t.Fatalf("expected fork refusal, got %v", err)
	}
	if _, err := AdvanceWithSummary(cursor500, r499, summary, pub1, pol1); err == nil || !strings.Contains(err.Error(), "receipt rollback") {
		t.Fatalf("expected receipt rollback refusal, got %v", err)
	}

	// Missing captured cursor reference (seq 1000 not in [1..500]) must fail closed.
	smallSummary, err := ledger.SummarizeEvents(tenant, events, ledger.StreamOptions{
		CaptureSeqFrom: 1,
		CaptureSeqTo:   500,
		MaxEvents:      int64(len(events)),
		MaxBytes:       16 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AdvanceWithSummary(cursor, r1001, smallSummary, pub2, pol2); err == nil || !strings.Contains(err.Error(), "missing captured cursor reference") {
		t.Fatalf("expected missing captured cursor reference error, got %v", err)
	}
}

func mustDigest(t *testing.T, r Receipt) string {
	t.Helper()
	d, err := Digest(r)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
