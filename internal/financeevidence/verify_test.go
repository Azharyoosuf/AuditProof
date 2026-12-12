package financeevidence

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

func fixture(t *testing.T) (Bundle, truststate.Keyring) {
	t.Helper()
	tenant := "synthetic-finance-evidence"
	id := func(n int) string { return fmt.Sprintf("019b0000-0000-7000-8000-%012d", n) }
	invoiceRaw := []byte("invoice_id,party_id,invoice_date,amount,currency\r\nI,P,2026-01-01,10.00,INR\r\n")
	paymentRaw := []byte("payment_id,invoice_id,party_id,payment_date,amount,currency\nP1,I,P,2026-01-02,4.00,INR\n")
	sources := []finance.Source{}
	proofs := []SourceProof{}
	for n, raw := range [][]byte{invoiceRaw, paymentRaw} {
		kind := "invoice"
		if n == 1 {
			kind = "payment"
		}
		p := finance.ParseCSV(kind, raw)
		s := finance.Source{Format: finance.SourceFormat, TenantID: tenant, ID: id(n + 1), PrincipalID: "maker", SourceType: kind, ParserVersion: p.ParserVersion, OriginalSHA256: p.OriginalSHA256, Rows: p.Rows}
		encoded, e := finance.EncodeSource(s)
		if e != nil {
			t.Fatal(e)
		}
		sources = append(sources, s)
		proofs = append(proofs, SourceProof{encoded, raw})
	}
	run, e := finance.Reconcile(finance.Run{Format: finance.RunFormat, TenantID: tenant, ID: id(3), PrincipalID: "maker", InvoiceSourceID: id(1), PaymentSourceID: id(2), InvoiceManifestSHA256: finance.Digest(proofs[0].Manifest), PaymentManifestSHA256: finance.Digest(proofs[1].Manifest), InvoiceFrom: "2026-01-01", InvoiceTo: "2026-02-01", PaymentsBefore: "2026-02-01", RuleVersion: "invoice-payment-v1"}, sources[0], sources[1])
	if e != nil {
		t.Fatal(e)
	}
	rb, e := finance.EncodeRun(run)
	if e != nil {
		t.Fatal(e)
	}
	proposal := finance.Review{Format: finance.ReviewFormat, TenantID: tenant, ID: id(4), PrincipalID: "maker", RunID: id(3), Kind: "proposal", SourceType: "invoice", Ordinal: 1, Reason: "=SUM(1,2)"}
	pb, e := finance.EncodeReview(proposal)
	if e != nil {
		t.Fatal(e)
	}
	disposition := finance.Review{Format: finance.ReviewFormat, TenantID: tenant, ID: id(5), PrincipalID: "checker", RunID: id(3), PreviousSHA256: finance.Digest(pb), Kind: "disposition", ProposalID: id(4), SourceType: "invoice", Ordinal: 1, Decision: "needs_information", Reason: "Awaiting statement"}
	db, e := finance.EncodeReview(disposition)
	if e != nil {
		t.Fatal(e)
	}
	approval := finance.Approval{Format: finance.ApprovalFormat, TenantID: tenant, ID: id(6), PrincipalID: "checker", RunID: id(3), RunSHA256: finance.Digest(rb), ReviewHeadSHA256: finance.Digest(db), Reason: "Reviewed with unresolved differences", Entries: []finance.ApprovalEntry{{SourceType: "invoice", Ordinal: 1, ProposalID: id(4), ProposalPrincipalID: "maker", DispositionID: id(5), DispositionPrincipalID: "checker", Decision: "needs_information"}}}
	ab, e := finance.EncodeApproval(approval)
	if e != nil {
		t.Fatal(e)
	}
	b := Bundle{Format: BundleFormat, TenantID: tenant, RunID: id(3), Sources: proofs, Run: rb, Reviews: [][]byte{pb, db}, Approvals: [][]byte{ab}}
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	events := []ledger.Event{}
	previous := proof.GenesisHash
	for n, item := range []struct {
		kind, id, principal string
		raw                 []byte
	}{{"source", id(1), "maker", proofs[0].Manifest}, {"source", id(2), "maker", proofs[1].Manifest}, {"run", id(3), "maker", rb}, {"review", id(4), "maker", pb}, {"review", id(5), "checker", db}, {"approval", id(6), "checker", ab}} {
		data, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": item.kind, "id": item.id, "principal_id": item.principal, "manifest_sha256": finance.Digest(item.raw)})
		event := ledger.Event{TenantID: tenant, Sequence: int64(n + 1), ID: "finance:" + item.kind + ":" + finance.Digest([]byte(fmt.Sprintf("request-%d", n))), Actor: item.principal, Action: "finance." + item.kind + ".accepted", Resource: item.id, OccurredAt: now, Data: data}
		event.HashChain = proof.ComputeHashV2(ledger.Domain(tenant), previous, event.Record().Fields...)
		events = append(events, event)
		previous = event.HashChain
	}
	accepted, ring := signed(t, tenant, events, now)
	b.Evidence = publication.Bundle{Format: publication.BundleFormat, TenantID: tenant, Events: events, Accepted: accepted}
	return b, ring
}
func signed(t *testing.T, tenant string, events []ledger.Event, now time.Time) (publication.Accepted, truststate.Keyring) {
	t.Helper()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x44}, 32))
	pub := key.Public().(ed25519.PublicKey)
	domain := ledger.Domain(tenant)
	ring := truststate.Keyring{Format: truststate.KeyringFormat, Domain: domain, TenantID: tenant, Keys: []truststate.Key{{ID: "synthetic-finance-evidence-key", PublicKey: base64.RawURLEncoding.EncodeToString(pub), Status: "active"}}}
	policy := truststate.Policy{Keyring: ring, Now: now, MaxAge: time.Minute, MaxFutureSkew: time.Second}
	receipt, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: domain, TenantID: tenant, KeyID: ring.Keys[0].ID}, key)
	if e != nil {
		t.Fatal(e)
	}
	rd, e := receipts.Digest(receipt)
	if e != nil {
		t.Fatal(e)
	}
	cp, e := proof.SignCheckpoint(proof.Checkpoint{Domain: domain, TenantID: tenant, Sequence: 1, MerkleRoot: proof.CalculateMerkleRoot(nil), IssuedAt: now, KeyID: ring.Keys[0].ID}, key)
	if e != nil {
		t.Fatal(e)
	}
	state, e := truststate.Bootstrap(receipt, cp, nil, policy, rd)
	if e != nil {
		t.Fatal(e)
	}
	var result *signer.Result
	previousState := ""
	for _, event := range events {
		previousState, e = truststate.Digest(state)
		if e != nil {
			t.Fatal(e)
		}
		receipt, e = receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: domain, TenantID: tenant, EventSequence: event.Sequence, RecordCount: event.Sequence, EventID: event.ID, HeadHash: event.HashChain, PreviousReceiptSHA256: state.Receipt.ReceiptSHA256, KeyID: ring.Keys[0].ID}, key)
		if e != nil {
			t.Fatal(e)
		}
		cp = state.Checkpoint
		cp.Sequence++
		cp.RecordCount = event.Sequence
		cp.HeadHash = event.HashChain
		cp.IssuedAt = cp.IssuedAt.Add(time.Second)
		hashes := []string{}
		for _, v := range events[:event.Sequence] {
			hashes = append(hashes, v.HashChain)
		}
		cp.MerkleRoot = proof.CalculateMerkleRoot(hashes)
		cp, e = proof.SignCheckpoint(cp, key)
		if e != nil {
			t.Fatal(e)
		}
		policy.Now = cp.IssuedAt
		state, e = truststate.RecoverAdvance(state, []receipts.Receipt{receipt}, cp, events, policy)
		if e != nil {
			t.Fatal(e)
		}
		result = &signer.Result{Format: signer.ResultFormat, PreviousStateSHA256: previousState, Receipts: []receipts.Receipt{receipt}, State: state}
	}
	a := publication.Accepted{Format: publication.Format, PreviousStateSHA256: previousState, State: state, Receipt: receipt, Result: result, References: []publication.ArtifactRef{}}
	artifacts, e := publication.Artifacts(a)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"keyring", "receipt", "state", "result"} {
		raw := artifacts[kind]
		if raw == nil {
			continue
		}
		artifact, e := vault.Prepare(kind, tenant, raw, finance.Digest(raw))
		if e != nil {
			t.Fatal(e)
		}
		ref := vault.Reference{Format: vault.ReferenceFormat, Region: "us-east-1", OwnerAccount: "123456789012", Bucket: "synthetic-finance-evidence", Key: "commitments/" + artifact.SHA256, VersionID: "synthetic-" + kind, TenantID: tenant, Kind: kind, Identity: artifact.Identity, SHA256: artifact.SHA256, RetainUntil: now.Add(24 * time.Hour), KMSKeyARN: "arn:aws:kms:us-east-1:123456789012:key/00000000-0000-4000-8000-000000000001"}
		a.References = append(a.References, publication.ArtifactRef{Kind: kind, SHA256: artifact.SHA256, Reference: ref})
	}
	if e := publication.ValidateAccepted(a); e != nil {
		t.Fatal(e)
	}
	return a, ring
}
func clone(t *testing.T, b Bundle) Bundle {
	t.Helper()
	raw, e := Encode(b)
	if e != nil {
		t.Fatal(e)
	}
	out, e := Decode(raw)
	if e != nil {
		t.Fatal(e)
	}
	return out
}

func TestFinancialEvidenceRecomputesHistoricalRun(t *testing.T) {
	b, ring := fixture(t)
	r, e := Verify(context.Background(), b, b.TenantID, b.RunID, ring, 7)
	if e != nil {
		t.Fatal(e)
	}
	if r.Summary.DuePaise != "1000" || r.Summary.AppliedPaise != "400" || r.Summary.VariancePaise != "600" || !r.Approved || r.UnresolvedCount != 1 || r.ExceptionCount != 1 || r.Scope != "selected_run_historical" || r.LiveFreshnessVerified || r.IndependentCustodyVerified {
		t.Fatalf("incorrect result %+v", r)
	}
	raw, e := Encode(b)
	if e != nil {
		t.Fatal(e)
	}
	decoded, e := Decode(raw)
	if e != nil || !bytes.Equal(decoded.Sources[0].Original, b.Sources[0].Original) {
		t.Fatal("original encoding changed", e)
	}
	if _, e := Verify(context.Background(), b, "another-tenant", b.RunID, ring, 7); e == nil {
		t.Fatal("tenant ignored")
	}
	if _, e := Verify(context.Background(), b, b.TenantID, "019b0000-0000-7000-8000-000000000999", ring, 7); e == nil {
		t.Fatal("run ignored")
	}
	if _, e := Verify(context.Background(), b, b.TenantID, b.RunID, ring, 8); e == nil {
		t.Fatal("floor ignored")
	}
	changed := ring
	changed.Keys = append([]truststate.Key{}, ring.Keys...)
	changed.Keys[0].PublicKey = base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x55}, 32))
	if _, e := Verify(context.Background(), b, b.TenantID, b.RunID, changed, 0); e == nil {
		t.Fatal("bundle's own key trusted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Verify(ctx, b, b.TenantID, b.RunID, ring, 0); e != context.Canceled {
		t.Fatal("cancellation lost", e)
	}
}
func TestFinancialEvidenceTamperAndOmission(t *testing.T) {
	b, ring := fixture(t)
	for name, change := range map[string]func(*Bundle){
		"original": func(b *Bundle) {
			b.Sources[0].Original = bytes.Replace(b.Sources[0].Original, []byte("10.00"), []byte("11.00"), 1)
		},
		"source_order": func(b *Bundle) { b.Sources[0], b.Sources[1] = b.Sources[1], b.Sources[0] },
		"run_result":   func(b *Bundle) { b.Run = bytes.Replace(b.Run, []byte(`"600"`), []byte(`"599"`), 1) },
		"rule": func(b *Bundle) {
			b.Run = bytes.Replace(b.Run, []byte("invoice-payment-v1"), []byte("invoice-payment-v2"), 1)
		},
		"omit_review":      func(b *Bundle) { b.Reviews = b.Reviews[:1] },
		"reorder_review":   func(b *Bundle) { b.Reviews[0], b.Reviews[1] = b.Reviews[1], b.Reviews[0] },
		"duplicate_review": func(b *Bundle) { b.Reviews[1] = b.Reviews[0] },
		"decision": func(b *Bundle) {
			b.Reviews[1] = bytes.Replace(b.Reviews[1], []byte("needs_information"), []byte("explained"), 1)
		},
		"omit_approval":   func(b *Bundle) { b.Approvals = nil },
		"approval_author": func(b *Bundle) { b.Approvals[0] = bytes.ReplaceAll(b.Approvals[0], []byte("checker"), []byte("maker")) },
		"event":           func(b *Bundle) { b.Evidence.Events[0].Actor = "forged" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := clone(t, b)
			change(&bad)
			if _, e := Verify(context.Background(), bad, b.TenantID, b.RunID, ring, 0); e == nil {
				t.Fatal("tamper accepted")
			}
		})
	}
}
func TestFinancialEvidenceStrictWire(t *testing.T) {
	b, _ := fixture(t)
	raw, e := Encode(b)
	if e != nil {
		t.Fatal(e)
	}
	for _, bad := range [][]byte{append(bytes.Clone(raw), '\n'), append([]byte(`{"unknown":1,`), raw[1:]...), append([]byte(`{"format":"ignored",`), raw[1:]...), append(bytes.Clone(raw), []byte(`{}`)...), bytes.Repeat([]byte{'['}, 65), bytes.Repeat([]byte{'x'}, MaxBundleBytes+1)} {
		if _, e := Decode(bad); e == nil {
			t.Fatal("noncanonical input accepted")
		}
	}
	b.Reviews = make([][]byte, 10001)
	if _, e := Encode(b); e == nil {
		t.Fatal("record limit ignored")
	}
}
func TestFinancialCSVSpreadsheetSafety(t *testing.T) {
	for _, cell := range []string{"=1+2", " +SUM(1,2)", "-1+2", "@SUM(1,2)", "\t=1", "\r=1", "\n=1"} {
		if safeCell(cell) != "'"+cell {
			t.Fatalf("unsafe cell %q", cell)
		}
	}
	b, ring := fixture(t)
	r, e := Verify(context.Background(), b, b.TenantID, b.RunID, ring, 0)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := RenderCSV(r)
	if e != nil {
		t.Fatal(e)
	}
	records, e := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, record := range records {
		for _, cell := range record {
			if cell == "'=SUM(1,2)" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("reason was not escaped")
	}
	again, e := RenderCSV(r)
	if e != nil || !bytes.Equal(raw, again) {
		t.Fatal("CSV nondeterministic", e)
	}
	if !reflect.DeepEqual(b.Sources[0].Original, []byte("invoice_id,party_id,invoice_date,amount,currency\r\nI,P,2026-01-01,10.00,INR\r\n")) {
		t.Fatal("CSV export rewrote originals")
	}
}
func TestWriteSyntheticFixture(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_FINANCIAL_FIXTURE_DIR")
	if dir == "" {
		t.Skip("optional explicit fixture generation")
	}
	b, ring := fixture(t)
	raw, e := Encode(b)
	if e != nil {
		t.Fatal(e)
	}
	policy, e := truststate.EncodeKeyring(ring)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(dir+"/bundle.json", raw, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(dir+"/keyring.json", policy, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(dir+"/policy.sha256", []byte(finance.Digest(policy)+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
}

// resignFinancial authenticates the modified assertions, not their truth. It
// distinguishes financial semantic rejection from a mere signature mismatch.
func resignFinancial(t *testing.T, b *Bundle) {
	t.Helper()
	payloads := map[eventKey][]byte{}
	for _, source := range b.Sources {
		d, e := finance.Decode(source.Manifest)
		if e != nil {
			t.Fatal(e)
		}
		payloads[eventKey{"source", d.ID}] = source.Manifest
	}
	run, e := finance.Decode(b.Run)
	if e != nil {
		t.Fatal(e)
	}
	payloads[eventKey{"run", run.ID}] = b.Run
	for _, raw := range b.Reviews {
		d, e := finance.Decode(raw)
		if e != nil {
			t.Fatal(e)
		}
		payloads[eventKey{"review", d.ID}] = raw
	}
	for _, raw := range b.Approvals {
		a, e := finance.DecodeApproval(raw)
		if e != nil {
			t.Fatal(e)
		}
		payloads[eventKey{"approval", a.ID}] = raw
	}
	previous := proof.GenesisHash
	for n := range b.Evidence.Events {
		event := &b.Evidence.Events[n]
		kind := strings.TrimSuffix(strings.TrimPrefix(event.Action, "finance."), ".accepted")
		raw := payloads[eventKey{kind, event.Resource}]
		if raw != nil {
			principal := ""
			if kind == "approval" {
				a, e := finance.DecodeApproval(raw)
				if e != nil {
					t.Fatal(e)
				}
				principal = a.PrincipalID
			} else {
				d, e := finance.Decode(raw)
				if e != nil {
					t.Fatal(e)
				}
				principal = d.PrincipalID
			}
			event.Actor = principal
			event.Data, _ = json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": kind, "id": event.Resource, "principal_id": principal, "manifest_sha256": finance.Digest(raw)})
		}
		event.HashChain = proof.ComputeHashV2(ledger.Domain(b.TenantID), previous, event.Record().Fields...)
		previous = event.HashChain
	}
	b.Evidence.Accepted, _ = signed(t, b.TenantID, b.Evidence.Events, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
}
func TestFinancialEvidenceRejectsAuthenticFalseAssertions(t *testing.T) {
	b, ring := fixture(t)
	for name, change := range map[string]func(*Bundle){
		"asserted_result_not_recomputed": func(b *Bundle) {
			d, _ := finance.Decode(b.Run)
			d.Run.Rows[0].AppliedPaise = stringPointer("500")
			d.Run.Rows[0].VariancePaise = stringPointer("500")
			d.Run.Rows[1].AppliedPaise = stringPointer("500")
			b.Run, _ = finance.EncodeRun(*d.Run)
		},
		"normalized_source_not_original": func(b *Bundle) {
			d, _ := finance.Decode(b.Sources[0].Manifest)
			d.Source.Rows[0].OriginalAmount = "11.00"
			d.Source.Rows[0].AmountPaise = "1100"
			b.Sources[0].Manifest, _ = finance.EncodeSource(*d.Source)
			r, _ := finance.Decode(b.Run)
			r.Run.InvoiceManifestSHA256 = finance.Digest(b.Sources[0].Manifest)
			b.Run, _ = finance.EncodeRun(*r.Run)
		},
		"disconnected_review_head": func(b *Bundle) {
			d, _ := finance.Decode(b.Reviews[1])
			d.Review.PreviousSHA256 = ""
			b.Reviews[1], _ = finance.EncodeReview(*d.Review)
		},
		"incomplete_approval": func(b *Bundle) {
			a, _ := finance.DecodeApproval(b.Approvals[0])
			a.Entries = []finance.ApprovalEntry{}
			b.Approvals[0], _ = finance.EncodeApproval(a)
		},
		"maker_self_approval": func(b *Bundle) {
			a, _ := finance.DecodeApproval(b.Approvals[0])
			a.PrincipalID = "maker"
			b.Approvals[0], _ = finance.EncodeApproval(a)
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := clone(t, b)
			change(&bad)
			resignFinancial(t, &bad)
			if e := publication.VerifyBundle(bad.Evidence, b.TenantID, ring, 0); e != nil {
				t.Fatal("authentic negative fixture is not trusted", e)
			}
			if _, e := Verify(context.Background(), bad, b.TenantID, b.RunID, ring, 0); e == nil {
				t.Fatal("authentic false financial assertion accepted")
			}
		})
	}
}
func stringPointer(s string) *string { return &s }
func FuzzFinancialWire(f *testing.F) {
	if raw, e := os.ReadFile("testdata/bundle.json"); e == nil {
		f.Add(raw)
	}
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"format":"auditproof-financial-evidence-v1"}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 2<<20 {
			return
		}
		b, e := Decode(raw)
		if e == nil {
			encoded, e := Encode(b)
			if e != nil || !bytes.Equal(raw, encoded) {
				t.Fatal("noncanonical roundtrip")
			}
		}
	})
}

func appendReviewEvent(t *testing.T, b *Bundle, review finance.Review) {
	t.Helper()
	raw, e := finance.EncodeReview(review)
	if e != nil {
		t.Fatal(e)
	}
	b.Reviews = append(b.Reviews, raw)
	data, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": "review", "id": review.ID, "principal_id": review.PrincipalID, "manifest_sha256": finance.Digest(raw)})
	b.Evidence.Events = append(b.Evidence.Events, ledger.Event{TenantID: b.TenantID, Sequence: int64(len(b.Evidence.Events) + 1), ID: "finance:review:" + finance.Digest([]byte(review.ID)), Actor: review.PrincipalID, Action: "finance.review.accepted", Resource: review.ID, OccurredAt: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), Data: data})
	resignFinancial(t, b)
}
func TestFinancialEvidenceDraftAndHistoricalInvalidation(t *testing.T) {
	b, ring := fixture(t)
	draft := clone(t, b)
	draft.Evidence.Events = draft.Evidence.Events[:len(draft.Evidence.Events)-1]
	draft.Approvals = nil
	resignFinancial(t, &draft)
	result, e := Verify(context.Background(), draft, draft.TenantID, draft.RunID, ring, 0)
	if e != nil || result.Approved || result.Approval != nil || result.UnresolvedCount != 1 {
		t.Fatal("unapproved historical draft rejected or mislabeled", e)
	}
	head := finance.Digest(b.Reviews[len(b.Reviews)-1])
	appendReviewEvent(t, &b, finance.Review{Format: finance.ReviewFormat, TenantID: b.TenantID, ID: "019b0000-0000-7000-8000-000000000007", PrincipalID: "checker", RunID: b.RunID, PreviousSHA256: head, Kind: "note", Reason: "Additional information after approval"})
	result, e = Verify(context.Background(), b, b.TenantID, b.RunID, ring, 0)
	if e != nil || result.Approved || result.Approval == nil || result.ReviewHeadSHA256 != finance.Digest(b.Reviews[2]) {
		t.Fatal("later review did not invalidate current approval or deleted history", e)
	}
}
func TestFinancialEvidenceRequiresUnrelatedMetadataForCompleteness(t *testing.T) {
	b, ring := fixture(t)
	appendReviewEvent(t, &b, finance.Review{Format: finance.ReviewFormat, TenantID: b.TenantID, ID: "019b0000-0000-7000-8000-000000000008", PrincipalID: "other-maker", RunID: "019b0000-0000-7000-8000-000000000009", Kind: "note", Reason: "Other run context"})
	result, e := Verify(context.Background(), b, b.TenantID, b.RunID, ring, 0)
	if e != nil || !result.Approved || len(result.Reviews) != 2 {
		t.Fatal("unrelated metadata contaminated selected result", e)
	}
	b.Reviews = b.Reviews[:2]
	if _, e = Verify(context.Background(), b, b.TenantID, b.RunID, ring, 0); e == nil {
		t.Fatal("omitted unselected metadata accepted")
	}
}
func TestFinancialEvidenceRawPayloadBudget(t *testing.T) {
	b, _ := fixture(t)
	remaining := 16 << 20
	for _, v := range [][]byte{b.Run, b.Sources[0].Manifest, b.Sources[0].Original, b.Sources[1].Manifest, b.Sources[1].Original, b.Approvals[0]} {
		remaining -= len(v)
	}
	b.Reviews = nil
	for remaining > 0 {
		n := finance.MaxManifestBytes
		if n > remaining {
			n = remaining
		}
		b.Reviews = append(b.Reviews, bytes.Repeat([]byte{'x'}, n))
		remaining -= n
	}
	if _, e := Encode(b); e != nil {
		t.Fatal("exact raw budget rejected", e)
	}
	b.Reviews = append(b.Reviews, []byte{'x'})
	if _, e := Encode(b); e == nil {
		t.Fatal("raw budget overshoot accepted")
	}
}

func TestFinancialCSVIncludesCohortMetadata(t *testing.T) {
	b, ring := fixture(t)
	r, e := Verify(context.Background(), b, b.TenantID, b.RunID, ring, 0)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := RenderCSV(r)
	if e != nil {
		t.Fatal(e)
	}
	records, e := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if e != nil {
		t.Fatal(e)
	}
	columns := map[string]int{}
	for n, name := range records[0] {
		columns[name] = n
	}
	for field, want := range map[string]string{"invoice_from": "2026-01-01", "invoice_to": "2026-02-01", "payments_before": "2026-02-01", "rule_version": "invoice-payment-v1", "currency": "INR", "basis": "invoice-cohort reconciliation with payments through cutoff"} {
		n, ok := columns[field]
		if !ok {
			t.Errorf("missing verified cohort column %s", field)
			continue
		}
		for _, row := range records[1:] {
			if row[n] != want {
				t.Errorf("%s=%q want%q", field, row[n], want)
			}
		}
	}
}
func TestFinancialEvidenceRejectsRawEventDuplicateKeys(t *testing.T) {
	b, _ := fixture(t)
	wire, e := Encode(b)
	if e != nil {
		t.Fatal(e)
	}
	for name, data := range map[string]string{"duplicate": `{"same":1,"same":2}`, "escaped_duplicate": `{"sa\u006de":1,"same":2}`, "nested_duplicate": `{"wrapper":{"same":1,"same":2}}`} {
		t.Run(name, func(t *testing.T) {
			bad := clone(t, b)
			bad.Evidence.Events[0].Data = json.RawMessage(data)
			if _, e := Encode(bad); e == nil {
				t.Error("Encode accepted duplicate raw event keys")
			}
			needle := append([]byte(`"data":`), b.Evidence.Events[0].Data...)
			replacement := append([]byte(`"data":`), []byte(data)...)
			raw := bytes.Replace(wire, needle, replacement, 1)
			if bytes.Equal(raw, wire) {
				t.Fatal("test failed to alter raw event data")
			}
			if _, e := Decode(raw); e == nil {
				t.Fatal("Decode accepted duplicate raw event keys")
			}
		})
	}
}
func TestFinancialEvidenceRawEventJSONBounds(t *testing.T) {
	b, _ := fixture(t)
	b.Evidence.Events[0].Data = json.RawMessage(`{"left":{"same":1e10000},"right":{"same":2}}`)
	raw, e := Encode(b)
	if e != nil {
		t.Fatal("separate object keys or exact JSON number rejected", e)
	}
	if _, e := Decode(raw); e != nil {
		t.Fatal("strict raw JSON roundtrip failed", e)
	}
	b.Evidence.Events[0].Data = json.RawMessage(`{"deep":` + strings.Repeat("[", 63) + "0" + strings.Repeat("]", 63) + "}")
	if _, e := Encode(b); e == nil {
		t.Fatal("event nesting escaped outer depth bound")
	}
}
