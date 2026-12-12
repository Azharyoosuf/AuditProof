package integration_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

// Internal service/storage integration only: literal row assertions do not run a
// parser/reconciliation engine or establish source truth or maker/checker approval.
// The existing synthetic signer and local custody fixture are not independent custody.
func TestFinancialInteractionStoragePublication(t *testing.T) {
	f := newRecoveryFixture(t)
	dir := filepath.Join(f.Root, "finance-policy")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "auth.json")
	if err := httpapi.UpdatePolicyFile(f.Ctx, path, func(p *httpapi.AuthFile) error {
		p.Credentials = []httpapi.Credential{
			{TenantID: f.Tenant, PrincipalID: "preparer", Kind: "human", Roles: []string{"preparer"}, TokenHash: httpapi.TokenHash("synthetic-finance-preparer")},
			{TenantID: f.Tenant, PrincipalID: "reviewer", Kind: "human", Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash("synthetic-finance-reviewer")},
			{TenantID: f.Tenant, Role: "writer", TokenHash: httpapi.TokenHash("synthetic-finance-legacy")},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	server, err := httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, PolicySource: httpapi.FilePolicy{Path: path}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	// This closure models a trusted internal caller of the existing named boundary;
	// it is deliberately not registered as a product HTTP route.
	checks, accepts := 0, 0
	service := func(id, scope string, build func(httpapi.Identity) ledger.FinanceInput) (ledger.FinanceResult, int, error) {
		r := httptest.NewRequest("POST", "http://localhost/internal-test-only?tenant_id=forged-tenant", nil)
		r.Header.Set("Authorization", "Bearer synthetic-finance-"+id)
		w := httptest.NewRecorder()
		who, ok := server.AuthorizeNamed(w, r, scope, true)
		if !ok {
			return ledger.FinanceResult{}, w.Code, nil
		}
		if who.TenantID != f.Tenant || who.PrincipalID != id {
			t.Fatal("named policy binding lost")
		}
		accepts++
		result, e := f.App.AcceptFinanceChecked(f.Ctx, who.TenantID, build(who), func(events []ledger.Event) error {
			checks++
			view, e := f.Provider.Load(f.Ctx, who.TenantID)
			if e != nil {
				return e
			}
			if e = truststate.VerifyLive(view.Accepted.State, events, view.Policy); e != nil {
				return e
			}
			return view.Confirm()
		})
		return result, 0, e
	}
	serial := 0
	uuid := func() string { serial++; return fmt.Sprintf("30000000-0000-0000-0000-%012d", serial) }
	source := func(kind string) func(httpapi.Identity) ledger.FinanceInput {
		id, request := uuid(), uuid()
		raw := []byte("synthetic " + kind + " original\n")
		return func(who httpapi.Identity) ledger.FinanceInput {
			row := finance.SourceRow{Ordinal: 1, InvoiceID: "INV-1", PartyID: "P-1", Date: "2026-01-01", OriginalAmount: "1.00", AmountPaise: "100"}
			if kind == "payment" {
				row.PaymentID = "PAY-1"
			}
			b, e := finance.EncodeSource(finance.Source{Format: finance.SourceFormat, TenantID: who.TenantID, ID: id, PrincipalID: who.PrincipalID, SourceType: kind, ParserVersion: "csv-v1", OriginalSHA256: finance.Digest(raw), Rows: []finance.SourceRow{row}})
			if e != nil {
				t.Fatal(e)
			}
			return ledger.FinanceInput{RequestID: request, Manifest: b, Original: raw}
		}
	}
	invBuilder, payBuilder := source("invoice"), source("payment")
	for _, tc := range []struct{ id, scope string }{{"legacy", "finance:import"}, {"reviewer", "finance:import"}, {"preparer", "finance:approve"}} {
		_, status, e := service(tc.id, tc.scope, func(httpapi.Identity) ledger.FinanceInput {
			t.Fatal("denied identity reached manifest builder")
			return ledger.FinanceInput{}
		})
		if e != nil || status != 403 {
			t.Fatalf("scope denial %s/%s: %d %v", tc.id, tc.scope, status, e)
		}
	}
	if accepts != 0 || checks != 0 {
		t.Fatal("denied scope reached storage")
	}
	faultCounts(t, f, 0, 0, 0)
	genesis := faultCurrent(t, f)
	// The real storage API rejects a foreign tenant manifest before trusted history
	// or SQL acceptance; it does not infer authorization from manifest identities.
	forged := invBuilder(httpapi.Identity{TenantID: "forged-tenant", PrincipalID: "preparer"})
	if _, e := f.App.AcceptFinanceChecked(f.Ctx, f.Tenant, forged, func([]ledger.Event) error { t.Fatal("forged tenant reached history acceptance"); return nil }); !errors.Is(e, ledger.ErrInvalidInput) {
		t.Fatalf("forged manifest: %v", e)
	}
	faultCounts(t, f, 0, 0, 0)
	type acceptedRecord struct {
		input  ledger.FinanceInput
		result ledger.FinanceResult
		kind   string
	}
	var records []acceptedRecord
	accept := func(id, scope string, build func(httpapi.Identity) ledger.FinanceInput) acceptedRecord {
		t.Helper()
		var in ledger.FinanceInput
		result, status, e := service(id, scope, func(who httpapi.Identity) ledger.FinanceInput { in = build(who); return in })
		if e != nil || status != 0 || result.Replay {
			t.Fatalf("new finance acceptance: status=%d replay=%v error=%v", status, result.Replay, e)
		}
		d, e := finance.Decode(in.Manifest)
		if e != nil {
			t.Fatal(e)
		}
		got, e := f.Reader.FinanceRecord(f.Ctx, f.Tenant, d.Kind, result.ID)
		if e != nil || !bytes.Equal(got.Manifest, in.Manifest) || !bytes.Equal(got.Original, in.Original) {
			t.Fatalf("canonical stored %s differs: %v", d.Kind, e)
		}
		if result.ID != d.ID || result.Event.TenantID != f.Tenant || result.Event.Actor != id || result.Event.Resource != d.ID || result.Event.Action != "finance."+d.Kind+".accepted" || result.Event.Sequence != int64(len(records)+1) {
			t.Fatal("finance identity/event relationship differs")
		}
		var eventData map[string]string
		if e = json.Unmarshal(result.Event.Data, &eventData); e != nil {
			t.Fatal(e)
		}
		expected := map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": d.Kind, "id": d.ID, "principal_id": id, "manifest_sha256": finance.Digest(in.Manifest)}
		if !reflect.DeepEqual(eventData, expected) {
			t.Fatal("finance event does not bind full canonical manifest/principal")
		}
		r := acceptedRecord{in, result, d.Kind}
		records = append(records, r)
		faultCounts(t, f, int64(len(records)), int64(len(records)), 0)
		return r
	}
	inv := accept("preparer", "finance:import", invBuilder)
	pay := accept("preparer", "finance:import", payBuilder)
	ptr := func(s string) *string { return &s }
	runID, runRequest := uuid(), uuid()
	run := accept("preparer", "finance:run", func(who httpapi.Identity) ledger.FinanceInput {
		b, e := finance.EncodeRun(finance.Run{Format: finance.RunFormat, TenantID: who.TenantID, ID: runID, PrincipalID: who.PrincipalID, InvoiceSourceID: inv.result.ID, PaymentSourceID: pay.result.ID, InvoiceManifestSHA256: finance.Digest(inv.input.Manifest), PaymentManifestSHA256: finance.Digest(pay.input.Manifest), InvoiceFrom: "2026-01-01", InvoiceTo: "2026-01-31", PaymentsBefore: "2026-02-01", RuleVersion: "invoice-payment-v1", Rows: []finance.ResultRow{{SourceType: "invoice", Ordinal: 1, Status: "exact", DuePaise: ptr("100"), AppliedPaise: ptr("100"), VariancePaise: ptr("0")}, {SourceType: "payment", Ordinal: 1, Status: "applied", AppliedPaise: ptr("100")}}})
		if e != nil {
			t.Fatal(e)
		}
		return ledger.FinanceInput{RequestID: runRequest, Manifest: b}
	})
	reviewID, reviewRequest := uuid(), uuid()
	accept("reviewer", "finance:propose", func(who httpapi.Identity) ledger.FinanceInput {
		b, e := finance.EncodeReview(finance.Review{Format: finance.ReviewFormat, TenantID: who.TenantID, ID: reviewID, PrincipalID: who.PrincipalID, RunID: run.result.ID, Kind: "proposal", SourceType: "invoice", Ordinal: 1, Reason: "Synthetic internal storage review"})
		if e != nil {
			t.Fatal(e)
		}
		return ledger.FinanceInput{RequestID: reviewRequest, Manifest: b}
	})
	// Retry all accepted commands, including review at its now-advanced head.
	for _, r := range records {
		id, scope := "preparer", "finance:import"
		if r.kind == "run" {
			scope = "finance:run"
		}
		if r.kind == "review" {
			id, scope = "reviewer", "finance:propose"
		}
		result, status, e := service(id, scope, func(httpapi.Identity) ledger.FinanceInput { return r.input })
		if e != nil || status != 0 || !result.Replay || result.ID != r.result.ID || !reflect.DeepEqual(result.Event, r.result.Event) {
			t.Fatalf("accepted replay changed record/event: %v", e)
		}
	}
	alias := inv.input
	d, e := finance.Decode(alias.Manifest)
	if e != nil {
		t.Fatal(e)
	}
	s := *d.Source
	s.ID = uuid()
	alias.RequestID = uuid()
	alias.Manifest, e = finance.EncodeSource(s)
	if e != nil {
		t.Fatal(e)
	}
	result, status, e := service("preparer", "finance:import", func(httpapi.Identity) ledger.FinanceInput { return alias })
	if e != nil || status != 0 || !result.Replay || result.ID != inv.result.ID || !reflect.DeepEqual(result.Event, inv.result.Event) {
		t.Fatalf("source dedup changed original identity/event: %v", e)
	}
	// Revocation is reloaded before even an accepted replay reaches the builder.
	if e := httpapi.UpdatePolicyFile(f.Ctx, path, func(p *httpapi.AuthFile) error { p.Credentials[0].Revoked = true; return nil }); e != nil {
		t.Fatal(e)
	}
	beforeAccepts, beforeChecks := accepts, checks
	_, status, e = service("preparer", "finance:import", func(httpapi.Identity) ledger.FinanceInput {
		t.Fatal("revoked replay reached builder")
		return inv.input
	})
	if e != nil || status != 401 || accepts != beforeAccepts || checks != beforeChecks {
		t.Fatal("revoked accepted retry reached storage")
	}
	if checks != 9 {
		t.Fatalf("trusted history callbacks=%d want=9", checks)
	}
	faultCounts(t, f, 4, 4, 0)
	faultUnchanged(t, f, genesis)
	// Assert exact detail projection bytes and their selected source/run links.
	for _, r := range records {
		d, e := finance.Decode(r.input.Manifest)
		if e != nil {
			t.Fatal(e)
		}
		if d.Source != nil {
			var b []byte
			var kind string
			e = f.Admin.QueryRow(f.Ctx, `SELECT source_type,row_data FROM auditproof.finance_source_rows WHERE tenant_id=$1 AND source_id=$2::uuid AND ordinal=1`, f.Tenant, r.result.ID).Scan(&kind, &b)
			var row finance.SourceRow
			if e != nil || json.Unmarshal(b, &row) != nil || kind != d.Source.SourceType || !reflect.DeepEqual(row, d.Source.Rows[0]) {
				t.Fatal("source row projection differs", e)
			}
		}
		if d.Run != nil {
			for _, want := range d.Run.Rows {
				var b []byte
				var sourceID string
				e = f.Admin.QueryRow(f.Ctx, `SELECT source_id::text,row_data FROM auditproof.finance_results WHERE tenant_id=$1 AND run_id=$2::uuid AND source_type=$3 AND ordinal=1`, f.Tenant, r.result.ID, want.SourceType).Scan(&sourceID, &b)
				var row finance.ResultRow
				if e != nil || json.Unmarshal(b, &row) != nil {
					t.Fatal("run projection unreadable", e)
				}
				expectedRow := want
				wantSource := inv.result.ID
				if want.SourceType == "payment" {
					wantSource = pay.result.ID
				}
				if sourceID != wantSource || !reflect.DeepEqual(row, expectedRow) {
					t.Fatal("run projection/source dependency differs")
				}
			}
		}
	}
	var reviewRun string
	var reviewSequence, reviewVersion int64
	e = f.Admin.QueryRow(f.Ctx, `SELECT run_id::text,event_sequence,version FROM auditproof.finance_reviews WHERE tenant_id=$1 AND id=$2::uuid`, f.Tenant, reviewID).Scan(&reviewRun, &reviewSequence, &reviewVersion)
	if e != nil || reviewRun != run.result.ID || reviewSequence != 4 || reviewVersion != 1 {
		t.Fatal("review projection/run/event relationship differs", e)
	}
	var boundTasks int
	e = f.Admin.QueryRow(f.Ctx, `SELECT count(*) FROM auditproof.events e JOIN auditproof.publication_tasks t ON t.tenant_id=e.tenant_id AND t.event_sequence=e.sequence AND t.event_hash=e.hash_chain AND t.predecessor_sequence=e.sequence-1 JOIN auditproof.publication_work w ON w.tenant_id=t.tenant_id AND w.event_sequence=t.event_sequence AND w.task_kind=t.task_kind WHERE e.tenant_id=$1`, f.Tenant).Scan(&boundTasks)
	if e != nil || boundTasks != 4 {
		t.Fatal("publication work does not bind each finance event/head", e)
	}

	var inventory string
	e = f.Admin.QueryRow(f.Ctx, `SELECT concat((SELECT count(*) FROM auditproof.finance_sources),':',(SELECT count(*) FROM auditproof.finance_source_rows),':',(SELECT count(*) FROM auditproof.finance_runs),':',(SELECT count(*) FROM auditproof.finance_results),':',(SELECT count(*) FROM auditproof.finance_reviews),':',(SELECT count(*) FROM auditproof.finance_commands),':',(SELECT count(*) FROM auditproof.publication_tasks),':',(SELECT count(*) FROM auditproof.publication_work))`).Scan(&inventory)
	if e != nil || inventory != "2:2:1:2:1:5:4:4" {
		t.Fatalf("transactional finance/task inventory=%s: %v", inventory, e)
	}
	events, e := f.Reader.ReaderSnapshot(f.Ctx, f.Tenant, 10000, 16<<20)
	if e != nil || len(events) != 4 || ledger.VerifyEvents(f.Tenant, events) != nil {
		t.Fatal("finance event chain", e)
	}
	for i, r := range records {
		if !reflect.DeepEqual(events[i], r.result.Event) {
			t.Fatal("reader event differs from accepted receipt")
		}
	}
	var accepted publication.Accepted
	for i := range records {
		// The current publisher consumes one contiguous event receipt per result.
		frozen := f.Sign(t, true)
		frozenBytes, e := signer.EncodeResult(frozen)
		if e != nil {
			t.Fatal(e)
		}
		accepted, e = f.Worker(strings.Repeat("f", 64)).RunOnce(f.Ctx)
		if e != nil || accepted.Result == nil {
			t.Fatal("finance publication", e)
		}
		publishedBytes, e := signer.EncodeResult(*accepted.Result)
		if e != nil || !bytes.Equal(frozenBytes, publishedBytes) || accepted.State.Checkpoint.RecordCount != int64(i+1) || accepted.State.Checkpoint.HeadHash != events[i].HashChain || accepted.Receipt.Payload.EventID != events[i].ID {
			t.Fatal("publication changed frozen finance history/receipt/evidence", e)
		}
		faultCounts(t, f, 4, int64(3-i), int64(i+1))
	}

	// Genesis is cycle 1; four publication cycles must reach literal cycle 5.
	if accepted.State.Checkpoint.Sequence != 5 {
		t.Fatalf("final checkpoint cycle=%d want=5", accepted.State.Checkpoint.Sequence)
	}
	current := faultCurrent(t, f)
	if !reflect.DeepEqual(current, accepted) {
		t.Fatal("protected head differs from completed publication")
	}
	r := httptest.NewRequest("GET", "http://localhost/api/export", nil)
	r.Header.Set("Authorization", "Bearer synthetic-finance-reviewer")
	w := httptest.NewRecorder()
	server.ServeHTTP(w, r)
	var bundle publication.Bundle
	if e = json.Unmarshal(w.Body.Bytes(), &bundle); e != nil || w.Code != 200 || !reflect.DeepEqual(bundle.Events, events) || !reflect.DeepEqual(bundle.Accepted, accepted) {
		t.Fatalf("retained finance export disagrees with full stored history/protected references: status=%d error=%v", w.Code, e)
	}
	if e = publication.VerifyBundle(bundle, f.Tenant, f.Policy.Keyring, 5); e != nil {
		t.Fatal("offline finance commitment bundle", e)
	}
	if publication.VerifyBundle(bundle, f.Tenant, f.Policy.Keyring, 6) == nil {
		t.Fatal("offline export accepted a floor beyond expected cycle 5")
	}
	t.Log("MX3 internal service/storage: named policy -> canonical sources/run/review -> exact projections/events/tasks -> frozen synthetic signer result -> local retained publication/export/offline verification; computation, source truth, maker/checker, public finance routes and independent custody unclaimed")
}
