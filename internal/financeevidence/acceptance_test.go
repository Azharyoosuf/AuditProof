package financeevidence

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

func TestFinancialEvidenceAuthenticSourceRowLossAndReorder(t *testing.T) {
	b, ring := fixture(t)
	b.Reviews = [][]byte{}
	b.Approvals = [][]byte{}
	b.Evidence.Events = b.Evidence.Events[:3]
	b.Sources[0].Original = append(b.Sources[0].Original, []byte("I2,P,2026-01-03,2.00,INR\r\n")...)
	source, e := finance.Decode(b.Sources[0].Manifest)
	if e != nil {
		t.Fatal(e)
	}
	parsed := finance.ParseCSV("invoice", b.Sources[0].Original)
	if !parsed.Valid {
		t.Fatal("invalid two-row fixture")
	}
	source.Source.Rows = parsed.Rows
	source.Source.OriginalSHA256 = parsed.OriginalSHA256
	b.Sources[0].Manifest, e = finance.EncodeSource(*source.Source)
	if e != nil {
		t.Fatal(e)
	}
	payment, e := finance.Decode(b.Sources[1].Manifest)
	if e != nil {
		t.Fatal(e)
	}
	run, e := finance.Decode(b.Run)
	if e != nil {
		t.Fatal(e)
	}
	run.Run.InvoiceManifestSHA256 = finance.Digest(b.Sources[0].Manifest)
	run.Run.Rows = nil
	recomputed, e := finance.Reconcile(*run.Run, *source.Source, *payment.Source)
	if e != nil {
		t.Fatal(e)
	}
	b.Run, e = finance.EncodeRun(recomputed)
	if e != nil {
		t.Fatal(e)
	}
	resignFinancial(t, &b)
	result, e := Verify(context.Background(), b, b.TenantID, b.RunID, ring, 0)
	if e != nil || result.Summary.DuePaise != "1200" || result.Summary.VariancePaise != "800" || result.Approved {
		t.Fatal("valid two-row baseline failed", e)
	}
	for _, name := range []string{"dropped", "reordered"} {
		t.Run(name, func(t *testing.T) {
			bad := clone(t, b)
			d, e := finance.Decode(bad.Sources[0].Manifest)
			if e != nil {
				t.Fatal(e)
			}
			if name == "dropped" {
				d.Source.Rows = d.Source.Rows[:1]
			} else {
				d.Source.Rows[0], d.Source.Rows[1] = d.Source.Rows[1], d.Source.Rows[0]
				d.Source.Rows[0].Ordinal = 1
				d.Source.Rows[1].Ordinal = 2
			}
			bad.Sources[0].Manifest, e = finance.EncodeSource(*d.Source)
			if e != nil {
				t.Fatal(e)
			}
			r, e := finance.Decode(bad.Run)
			if e != nil {
				t.Fatal(e)
			}
			r.Run.InvoiceManifestSHA256 = finance.Digest(bad.Sources[0].Manifest)
			r.Run.Rows = nil
			falseRun, e := finance.Reconcile(*r.Run, *d.Source, *payment.Source)
			if e != nil {
				t.Fatal(e)
			}
			bad.Run, e = finance.EncodeRun(falseRun)
			if e != nil {
				t.Fatal(e)
			}
			resignFinancial(t, &bad)
			if e = publication.VerifyBundle(bad.Evidence, b.TenantID, ring, 0); e != nil {
				t.Fatal("negative is not cryptographically authentic", e)
			}
			if _, e = Verify(context.Background(), bad, b.TenantID, b.RunID, ring, 0); e == nil {
				t.Fatal("authenticated row loss/reorder escaped original comparison")
			}
		})
	}
}

func TestFinancialEvidenceUnrelatedApprovalOmission(t *testing.T) {
	b, ring := fixture(t)
	a := finance.Approval{Format: finance.ApprovalFormat, TenantID: b.TenantID, ID: "019b0000-0000-7000-8000-000000000008", PrincipalID: "other-checker", RunID: "019b0000-0000-7000-8000-000000000009", RunSHA256: strings.Repeat("a", 64), Reason: "Unrelated run metadata only", Entries: []finance.ApprovalEntry{}}
	raw, e := finance.EncodeApproval(a)
	if e != nil {
		t.Fatal(e)
	}
	b.Approvals = append(b.Approvals, raw)
	data, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": "approval", "id": a.ID, "principal_id": a.PrincipalID, "manifest_sha256": finance.Digest(raw)})
	b.Evidence.Events = append(b.Evidence.Events, ledger.Event{TenantID: b.TenantID, Sequence: int64(len(b.Evidence.Events) + 1), ID: "finance:approval:" + finance.Digest([]byte("other-approval")), Actor: a.PrincipalID, Action: "finance.approval.accepted", Resource: a.ID, OccurredAt: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), Data: data})
	resignFinancial(t, &b)
	result, e := Verify(context.Background(), b, b.TenantID, b.RunID, ring, 0)
	if e != nil || !result.Approved || result.Approval.ID != "019b0000-0000-7000-8000-000000000006" {
		t.Fatal("unrelated approval changed selected state", e)
	}
	b.Approvals = b.Approvals[:1]
	if _, e = Verify(context.Background(), b, b.TenantID, b.RunID, ring, 0); e == nil {
		t.Fatal("unrelated approval omission accepted")
	}
}
