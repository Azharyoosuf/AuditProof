package finance

import "testing"

func TestReviewTargetsSelectionAndFlags(t *testing.T) {
	r, i, p := reconcileFixture(t, reconcileInvoiceHeader+"I,P,2026-01-15,1,INR\nOLD,P,2025-12-31,1,INR\n", reconcilePaymentHeader+"A,I,P,2026-01-01,1,INR\nB,OLD,P,2026-01-02,1,INR\nC,,P,2026-02-01,1,INR\n")
	r, e := Reconcile(r, i, p)
	if e != nil {
		t.Fatal(e)
	}
	targets, e := ReviewTargets(r, i, p)
	if e != nil {
		t.Fatal(e)
	}
	if len(targets) != 2 || targets[0] != (ReviewTarget{"invoice", 1}) || targets[1] != (ReviewTarget{"payment", 1}) {
		t.Fatalf("targets %+v", targets)
	}
	r.Rows[0].Flags = []string{}
	if _, e := ReviewTargets(r, i, p); e == nil {
		t.Fatal("tampered result accepted")
	}
}

func TestReviewTargetsDuplicateGroupsCrossingScope(t *testing.T) {
	r, i, p := reconcileFixture(t, reconcileInvoiceHeader+"I,P,2026-01-15,1,INR\nI,P,2025-12-31,1,INR\n", reconcilePaymentHeader+"D,I,P,2026-01-16,1,INR\nD,I,P,2026-02-01,1,INR\n")
	r, e := Reconcile(r, i, p)
	if e != nil {
		t.Fatal(e)
	}
	if r.Rows[0].Status != "ambiguous" || r.Rows[1].Status != "ambiguous" || r.Rows[2].Status != "duplicate" || r.Rows[3].Status != "duplicate" {
		t.Fatal("full-snapshot grouping lost")
	}
	targets, e := ReviewTargets(r, i, p)
	if e != nil {
		t.Fatal(e)
	}
	if len(targets) != 2 || targets[0] != (ReviewTarget{"invoice", 1}) || targets[1] != (ReviewTarget{"payment", 1}) {
		t.Fatalf("physicalscope targets %+v", targets)
	}
}
