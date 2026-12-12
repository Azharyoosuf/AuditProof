package reportevidence

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/reports"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
	"strings"
	"testing"
	"time"
)

// Signing fixture follows the existing financial-evidence synthetic helper.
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
func fixture(t *testing.T) (Bundle, truststate.Keyring) { return fixtureZone(t, "UTC") }
func fixtureZone(t *testing.T, zone string) (Bundle, truststate.Keyring) {
	t.Helper()
	tenant := "report-test"
	id := func(n int) string { return fmt.Sprintf("019b0000-0000-7000-8000-%012d", n) }
	now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	events := []ledger.Event{}
	appendEvent := func(action, eid, resource, actor string, at time.Time, data any) {
		raw, _ := json.Marshal(data)
		prev := proof.GenesisHash
		if len(events) > 0 {
			prev = events[len(events)-1].HashChain
		}
		ev := ledger.Event{TenantID: tenant, Sequence: int64(len(events) + 1), ID: eid, Resource: resource, Actor: actor, Action: action, OccurredAt: at, Data: raw}
		ev.HashChain = proof.ComputeHashV2(ledger.Domain(tenant), prev, ev.Record().Fields...)
		events = append(events, ev)
	}
	p, _ := finance.PeriodAt(finance.PeriodSpec{Kind: "year", Timezone: zone}, "2026-01-01")
	schedule := ReportSchedule{ID: id(1), TenantID: tenant, PrincipalID: "issuer", RequestID: "schedule", Kind: "year", Timezone: zone, FirstFrom: p.From, CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	appendEvent("report.schedule.created", "report:"+schedule.ID, schedule.ID, "issuer", schedule.CreatedAt, struct {
		Format string `json:"report_format"`
		ReportSchedule
	}{"auditproof-report-schedule-v1", schedule})
	sources := []SourceProof{}
	models := []finance.Source{}
	for n, raw := range []string{"invoice_id,party_id,invoice_date,amount,currency\nI,P,2026-01-01,10.00,INR\n", "payment_id,invoice_id,party_id,payment_date,amount,currency\nP1,I,P,2026-01-02,4.00,INR\n"} {
		kind := "invoice"
		if n == 1 {
			kind = "payment"
		}
		parsed := finance.ParseCSV(kind, []byte(raw))
		s := finance.Source{Format: finance.SourceFormat, TenantID: tenant, ID: id(n + 2), PrincipalID: "maker", SourceType: kind, ParserVersion: parsed.ParserVersion, OriginalSHA256: parsed.OriginalSHA256, Rows: parsed.Rows}
		sb, e := finance.EncodeSource(s)
		if e != nil {
			t.Fatal(e)
		}
		models = append(models, s)
		sources = append(sources, SourceProof{sb, []byte(raw)})
		appendEvent("finance.source.accepted", "finance:source:"+finance.Digest([]byte(fmt.Sprint(n))), s.ID, "maker", now, map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": "source", "id": s.ID, "principal_id": "maker", "manifest_sha256": finance.Digest(sb)})
	}
	c := ReportCapture{ID: id(4), ScheduleID: schedule.ID, TenantID: tenant, From: p.From, To: p.To, PaymentsBefore: p.PaymentsBefore, Timezone: p.Timezone, Kind: p.Kind, InvoiceSourceID: models[0].ID, PaymentSourceID: models[1].ID, InvoiceManifestSHA256: finance.Digest(sources[0].Manifest), PaymentManifestSHA256: finance.Digest(sources[1].Manifest), WatermarkHash: events[len(events)-1].HashChain, WatermarkSequence: int64(len(events)), CloseAt: p.CloseAt, CapturedAt: now}
	appendEvent("report.period.captured", "report:"+c.ID, c.ID, "issuer", now, struct {
		Format string `json:"report_format"`
		ReportCapture
	}{"auditproof-report-capture-v1", c})
	rawReports := [][]byte{}
	var previous reports.Manifest
	for n := 0; n < 2; n++ {
		m := reports.Manifest{Format: reports.Format, TenantID: tenant, ID: id(5 + n), PrincipalID: "issuer", CaptureID: c.ID, RequestID: fmt.Sprint("report-", n), Version: n + 1, IssuedAt: now, Period: p, Selection: captureSelection(c)}
		if n > 0 {
			m.PreviousID = previous.ID
			m.PreviousSHA256 = finance.Digest(rawReports[n-1])
			m.Reason = "=safe amendment"
			m.Selection.WatermarkSequence = int64(len(events))
			m.Selection.WatermarkHash = events[len(events)-1].HashChain
		}
		m, e := reports.Compute(m, &models[0], &models[1])
		if e != nil {
			t.Fatal(e)
		}
		raw, e := reports.Encode(m)
		if e != nil {
			t.Fatal(e)
		}
		rawReports = append(rawReports, raw)
		appendEvent("report.snapshot.issued", "report-version:"+m.ID, m.ID, "issuer", now, productionReportEvent{"auditproof-report-event-v1", m.ID, "issuer", m.CaptureID, finance.Digest(raw)})
		previous = m
	}
	accepted, ring := signed(t, tenant, events, now)
	return Bundle{Format: BundleFormat, TenantID: tenant, ReportID: previous.ID, Evidence: publication.Bundle{Format: publication.BundleFormat, TenantID: tenant, Events: events, Accepted: accepted}, Reports: rawReports, Sources: sources}, ring
}
func resign(t *testing.T, b *Bundle) truststate.Keyring {
	t.Helper()
	prev := proof.GenesisHash
	for i := range b.Evidence.Events {
		e := &b.Evidence.Events[i]
		e.HashChain = proof.ComputeHashV2(ledger.Domain(b.TenantID), prev, e.Record().Fields...)
		prev = e.HashChain
	}
	a, k := signed(t, b.TenantID, b.Evidence.Events, time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC))
	b.Evidence.Accepted = a
	return k
}
func rebind(t *testing.T, b *Bundle, n int, m reports.Manifest) {
	t.Helper()
	raw, e := reports.Encode(m)
	if e != nil {
		t.Fatal(e)
	}
	b.Reports[n] = raw
	for i := range b.Evidence.Events {
		ev := &b.Evidence.Events[i]
		if ev.Resource == m.ID {
			ev.Data, _ = json.Marshal(productionReportEvent{"auditproof-report-event-v1", m.ID, m.PrincipalID, m.CaptureID, finance.Digest(raw)})
		}
	}
}
func TestHistoricalReportAndCSV(t *testing.T) {
	b, k := fixture(t)
	r, e := Verify(context.Background(), b, b.TenantID, b.ReportID, k, 0)
	if e != nil {
		t.Fatal(e)
	}
	if r.Report.Summary.VariancePaise != "600" || r.Report.Version != 2 || r.LiveFreshnessVerified || r.IndependentCustodyVerified {
		t.Fatal(r)
	}
	raw, e := Encode(b)
	if e != nil {
		t.Fatal(e)
	}
	out, e := Decode(raw)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Verify(context.Background(), out, b.TenantID, b.ReportID, k, 0); e != nil {
		t.Fatal(e)
	}
	csvRaw, e := RenderCSV(r)
	if e != nil {
		t.Fatal(e)
	}
	rows, e := csv.NewReader(bytes.NewReader(csvRaw)).ReadAll()
	if e != nil || len(rows) != 4 {
		t.Fatal(e, len(rows))
	}
	for _, row := range rows[1:] {
		if row[1] != b.ReportID || row[7] != "not_assessed" || row[19] == "" || row[31] != "'=safe amendment" {
			t.Fatal(row)
		}
	}
	for _, bad := range [][]byte{append(raw, '\n'), bytes.Replace(raw, []byte(`"report_id":`), []byte(`"report_id":"x","report_id":`), 1)} {
		if _, e = Decode(bad); e == nil {
			t.Fatal("noncanonical accepted")
		}
	}
}
func TestAuthenticSemanticNegatives(t *testing.T) {
	for _, name := range []string{"summary", "parent_omission", "source_omission", "report_order", "source_order", "watermark", "source_original", "capture_latest_omission", "parent_digest", "version", "duplicate_request", "schedule_uuid", "schedule_principal", "schedule_end"} {
		t.Run(name, func(t *testing.T) {
			b, k := fixture(t)
			switch name {
			case "duplicate_request":
				first, _ := reports.Decode(b.Reports[0])
				m, _ := reports.Decode(b.Reports[1])
				m.RequestID = first.RequestID
				rebind(t, &b, 1, m)
				k = resign(t, &b)
			case "schedule_uuid", "schedule_principal", "schedule_end":
				var p struct {
					Format string `json:"report_format"`
					ReportSchedule
				}
				json.Unmarshal(b.Evidence.Events[0].Data, &p)
				if name == "schedule_uuid" {
					p.ID = "malformed"
					b.Evidence.Events[0].Resource = p.ID
					b.Evidence.Events[0].ID = "report:" + p.ID
				}
				if name == "schedule_principal" {
					p.PrincipalID = "bad\nname"
					b.Evidence.Events[0].Actor = p.PrincipalID
				}
				if name == "schedule_end" {
					p.FirstFrom = "9999-01-01"
				}
				b.Evidence.Events[0].Data, _ = json.Marshal(p)
				k = resign(t, &b)
			case "summary":
				m, _ := reports.Decode(b.Reports[1])
				m.Summary.VariancePaise = "1"
				rebind(t, &b, 1, m)
				k = resign(t, &b)
			case "parent_omission":
				b.Reports = b.Reports[1:]
			case "source_omission":
				b.Sources = b.Sources[1:]
			case "report_order":
				b.Reports[0], b.Reports[1] = b.Reports[1], b.Reports[0]
			case "source_order":
				b.Sources[0], b.Sources[1] = b.Sources[1], b.Sources[0]
			case "watermark":
				m, _ := reports.Decode(b.Reports[1])
				m.Selection.WatermarkSequence--
				rebind(t, &b, 1, m)
				k = resign(t, &b)
			case "source_original":
				b.Sources[0].Original = bytes.ReplaceAll(b.Sources[0].Original, []byte("10.00"), []byte("11.00"))
			case "capture_latest_omission":
				var p struct {
					Format string `json:"report_format"`
					ReportCapture
				}
				json.Unmarshal(b.Evidence.Events[3].Data, &p)
				p.PaymentSourceID = ""
				p.PaymentManifestSHA256 = ""
				p.MissingInput = true
				b.Evidence.Events[3].Data, _ = json.Marshal(p)
				k = resign(t, &b)
			case "parent_digest":
				m, _ := reports.Decode(b.Reports[1])
				m.PreviousSHA256 = strings.Repeat("a", 64)
				rebind(t, &b, 1, m)
				k = resign(t, &b)
			case "version":
				m, _ := reports.Decode(b.Reports[1])
				m.Version = 3
				rebind(t, &b, 1, m)
				k = resign(t, &b)
			}
			if _, e := Verify(context.Background(), b, b.TenantID, b.ReportID, k, 0); e == nil {
				t.Fatal("accepted signed semantic corruption")
			}
		})
	}
}
func TestMissingReportVerifiesAvailableOriginal(t *testing.T) {
	b, _ := fixture(t)
	b.Evidence.Events = append(b.Evidence.Events[:2], b.Evidence.Events[3:5]...)
	b.Sources = b.Sources[:1]
	b.Reports = b.Reports[:1]
	var cap struct {
		Format string `json:"report_format"`
		ReportCapture
	}
	json.Unmarshal(b.Evidence.Events[2].Data, &cap)
	cap.PaymentSourceID = ""
	cap.PaymentManifestSHA256 = ""
	cap.MissingInput = true
	cap.WatermarkSequence = 2
	cap.WatermarkHash = b.Evidence.Events[1].HashChain
	b.Evidence.Events[2].Data, _ = json.Marshal(cap)
	b.Evidence.Events[2].Sequence = 3
	b.Evidence.Events[3].Sequence = 4
	m, _ := reports.Decode(b.Reports[0])
	m.Selection = captureSelection(cap.ReportCapture)
	d, _ := finance.Decode(b.Sources[0].Manifest)
	m, e := reports.Compute(m, d.Source, nil)
	if e != nil {
		t.Fatal(e)
	}
	rebind(t, &b, 0, m)
	b.ReportID = m.ID
	k := resign(t, &b)
	r, e := Verify(context.Background(), b, b.TenantID, b.ReportID, k, 0)
	if e != nil || r.Report.Status != "missing_input" || r.Report.Summary != nil || r.Report.ExceptionCount != nil {
		t.Fatal(r, e)
	}
	csvRaw, e := RenderCSV(r)
	if e != nil {
		t.Fatal(e)
	}
	rows, e := csv.NewReader(bytes.NewReader(csvRaw)).ReadAll()
	if e != nil || len(rows) != 2 || rows[1][26] != "" || rows[1][34] != "" {
		t.Fatal(rows, e)
	}
	b.Sources[0].Original = nil
	if _, e = Verify(context.Background(), b, b.TenantID, b.ReportID, k, 0); e == nil {
		t.Fatal("missing report accepted absent available original")
	}
}
func TestWireDuplicateRawEventAndBudgets(t *testing.T) {
	b, _ := fixture(t)
	b.Evidence.Events[0].Data = []byte(`{"id":1,"id":1}`)
	if _, e := Encode(b); e == nil {
		t.Fatal("duplicate event key accepted")
	}
	if unique([]byte(strings.Repeat("[", 65) + "0" + strings.Repeat("]", 65))) {
		t.Fatal("excess depth accepted")
	}
	if _, e := Decode(make([]byte, MaxBundleBytes+1)); e == nil {
		t.Fatal("wire bound ignored")
	}
}
func TestNonUTCCivilScheduleAndWire(t *testing.T) {
	for _, zone := range []string{"Asia/Kolkata", "America/New_York"} {
		t.Run(zone, func(t *testing.T) {
			b, k := fixtureZone(t, zone)
			raw, e := Encode(b)
			if e != nil {
				t.Fatal(e)
			}
			decoded, e := Decode(raw)
			if e != nil {
				t.Fatal(e)
			}
			r, e := Verify(context.Background(), decoded, b.TenantID, b.ReportID, k, 0)
			if e != nil {
				t.Fatal(e)
			}
			if r.Report.Period.Timezone != zone {
				t.Fatal(r.Report.Period)
			}
		})
	}
}
func TestAuthenticDuplicateScheduleRequest(t *testing.T) {
	b, _ := fixture(t)
	ev := b.Evidence.Events[0]
	var p struct {
		Format string `json:"report_format"`
		ReportSchedule
	}
	json.Unmarshal(ev.Data, &p)
	p.ID = "019b0000-0000-7000-8000-000000000099"
	ev.ID = "report:" + p.ID
	ev.Resource = p.ID
	ev.Sequence = int64(len(b.Evidence.Events) + 1)
	ev.Data, _ = json.Marshal(p)
	b.Evidence.Events = append(b.Evidence.Events, ev)
	k := resign(t, &b)
	if _, e := Verify(context.Background(), b, b.TenantID, b.ReportID, k, 0); e == nil {
		t.Fatal("accepted duplicate schedule request")
	}
}

// Match the production ledger reportEvent field order, rather than map sorting.
type productionReportEvent struct {
	Format         string `json:"report_format"`
	ID             string `json:"id"`
	PrincipalID    string `json:"principal_id"`
	CaptureID      string `json:"capture_id"`
	ManifestSHA256 string `json:"manifest_sha256"`
}

func TestProductionReportEventCanonicalBytes(t *testing.T) {
	raw, e := json.Marshal(productionReportEvent{"auditproof-report-event-v1", "report-id", "issuer", "capture-id", "manifest-digest"})
	if e != nil {
		t.Fatal(e)
	}
	const expected = `{"report_format":"auditproof-report-event-v1","id":"report-id","principal_id":"issuer","capture_id":"capture-id","manifest_sha256":"manifest-digest"}`
	if string(raw) != expected {
		t.Fatalf("report event bytes changed: %s", raw)
	}
}
