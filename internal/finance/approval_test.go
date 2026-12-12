package finance

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestApprovalCanonicalBoundary(t *testing.T) {
	a := Approval{Format: ApprovalFormat, TenantID: "tenant", ID: "019b0000-0000-7000-8000-000000000001", PrincipalID: "checker", RunID: "019b0000-0000-7000-8000-000000000002", RunSHA256: strings.Repeat("a", 64), ReviewHeadSHA256: "", Reason: "No exceptions", Entries: []ApprovalEntry{}}
	b, e := EncodeApproval(a)
	if e != nil {
		t.Fatal(e)
	}
	got, e := DecodeApproval(b)
	if e != nil || got.PrincipalID != "checker" {
		t.Fatal(e)
	}
	for _, raw := range [][]byte{append(bytes.Clone(b), ' '), bytes.Replace(b, []byte(`"reason":`), []byte(`"reason":"other","reason":`), 1), bytes.Replace(b, []byte(`"format":`), []byte(`"unknown":1,"format":`), 1)} {
		if _, e := DecodeApproval(raw); e == nil {
			t.Fatal("noncanonical approval accepted")
		}
	}
	a.Reason = "bad\nreason"
	if _, e := EncodeApproval(a); e == nil {
		t.Fatal("control reason accepted")
	}
	a.Reason = "reason"
	a.Entries = []ApprovalEntry{{SourceType: "payment", Ordinal: 1, ProposalID: a.ID, ProposalPrincipalID: "maker", DispositionID: a.RunID, DispositionPrincipalID: "checker", Decision: "needs_information"}}
	a.ReviewHeadSHA256 = strings.Repeat("b", 64)
	if _, e := EncodeApproval(a); e != nil {
		t.Fatal(e)
	}
	a.Entries = append(a.Entries, a.Entries[0])
	if _, e := EncodeApproval(a); e == nil {
		t.Fatal("duplicate target accepted")
	}
}

func TestApprovalLiteralVector(t *testing.T) {
	b, e := os.ReadFile("../../docs/evidence/finance/approval-v1.canonical.json")
	if e != nil {
		t.Fatal(e)
	}
	hash, e := os.ReadFile("../../docs/evidence/finance/approval-v1.sha256")
	if e != nil {
		t.Fatal(e)
	}
	if Digest(b) != strings.TrimSpace(string(hash)) {
		t.Fatal("literal vector hash mismatch")
	}
	a, e := DecodeApproval(b)
	if e != nil {
		t.Fatal(e)
	}
	encoded, e := EncodeApproval(a)
	if e != nil || !bytes.Equal(encoded, b) {
		t.Fatal("literal bytes differ", e)
	}
	if len(a.Entries) != 1 || a.Entries[0].Decision != "needs_information" {
		t.Fatal("literal unresolved entry lost")
	}
}
