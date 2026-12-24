package ledger

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
)

func TestHistoryVerifierCanonicalDomainEventsAndLifecycle(t *testing.T) {
	event := Event{TenantID: "tenant-a", Sequence: 1, ID: "finance:source", Actor: "actor", Action: "finance.source.accepted", Resource: "source", OccurredAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Data: []byte(`{"x":1}`)}
	event.HashChain = proof.ComputeHashV2(Domain(event.TenantID), proof.GenesisHash, event.Record().Fields...)
	opts := StreamOptions{MaxEvents: 1, MaxBytes: 1 << 20, PrefixTargets: []int64{1}, CaptureSeqFrom: 1, CaptureSeqTo: 1}
	v, err := NewHistoryVerifier(event.TenantID, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Feed(event); err != nil {
		t.Fatal("reserved event rejected", err)
	}
	s, err := v.Finish()
	if err != nil || !s.IsSealed() || s.VerifiedCount() != 1 {
		t.Fatal("valid history not sealed", err)
	}
	if _, err = v.Finish(); err == nil {
		t.Fatal("finish twice")
	}
	if v.Feed(event) == nil {
		t.Fatal("feed after finish")
	}
	for name, data := range map[string]string{"duplicate": `{"x":1,"x":1}`, "noncanonical": `{ "x": 1 }`, "nonobject": `[]`, "nestedduplicate": `{"x":{"y":1,"y":2}}`, "transportescape": `{"x":"<"}`} {
		t.Run(name, func(t *testing.T) {
			v, err := NewHistoryVerifier(event.TenantID, opts)
			if err != nil {
				t.Fatal(err)
			}
			bad := event
			bad.Data = []byte(data)
			if v.Feed(bad) == nil {
				t.Fatal("invalid payload accepted")
			}
			if _, err = v.Finish(); err == nil {
				t.Fatal("invalid history sealed")
			}
		})
	}
}

func TestHistoryVerifierPreservesReportEventFieldOrder(t *testing.T) {
	data, err := json.Marshal(reportEvent{"auditproof-report-event-v1", "report-id", "principal-id", "capture-id", strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte(`{"report_format":`)) {
		t.Fatal("fixture no longer uses production report struct order")
	}
	event := Event{TenantID: "tenant-a", Sequence: 1, ID: "report-version:report-id", Actor: "principal-id", Action: "report.snapshot.issued", Resource: "report-id", OccurredAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Data: data}
	event.HashChain = proof.ComputeHashV2(Domain(event.TenantID), proof.GenesisHash, event.Record().Fields...)
	if err = VerifyEvents(event.TenantID, []Event{event}); err != nil {
		t.Fatal("stored report history", err)
	}
	v, err := NewHistoryVerifier(event.TenantID, StreamOptions{MaxEvents: 1, MaxBytes: 1 << 20, PrefixTargets: []int64{1}, CaptureSeqFrom: 1, CaptureSeqTo: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Feed(event); err != nil {
		t.Fatal("legitimate report event rejected", err)
	}
	summary, err := v.Finish()
	if err != nil || !summary.IsSealed() || summary.HeadHash() != event.HashChain || !bytes.Equal(event.Data, data) {
		t.Fatalf("report bytes or commitment changed: %v", err)
	}
}
