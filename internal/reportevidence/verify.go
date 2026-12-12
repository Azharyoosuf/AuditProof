package reportevidence

import (
	"bytes"
	"context"
	"encoding/json"
	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/reports"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type selection struct{ invoice, payment, ih, ph string }

func (s selection) match(r reports.Selection) bool {
	return s.invoice == r.InvoiceSourceID && s.payment == r.PaymentSourceID && s.ih == r.InvoiceManifestSHA256 && s.ph == r.PaymentManifestSHA256 && r.MissingInput == (s.invoice == "" || s.payment == "")
}
func captureSelection(c ReportCapture) reports.Selection {
	return reports.Selection{CapturedAt: c.CapturedAt, WatermarkSequence: c.WatermarkSequence, WatermarkHash: c.WatermarkHash, InvoiceSourceID: c.InvoiceSourceID, PaymentSourceID: c.PaymentSourceID, InvoiceManifestSHA256: c.InvoiceManifestSHA256, PaymentManifestSHA256: c.PaymentManifestSHA256, MissingInput: c.MissingInput}
}
func capturePeriod(c ReportCapture) finance.Period {
	return finance.Period{Kind: c.Kind, Timezone: c.Timezone, From: c.From, To: c.To, PaymentsBefore: c.PaymentsBefore, CloseAt: c.CloseAt}
}
func Verify(ctx context.Context, b Bundle, tenant, reportID string, keyring truststate.Keyring, minCycle int64) (Result, error) {
	if e := ctx.Err(); e != nil {
		return Result{}, e
	}
	if tenant == "" || reportID == "" || b.TenantID != tenant || b.ReportID != reportID || minCycle < 0 {
		return Result{}, ErrInvalid
	}
	if _, e := Encode(b); e != nil {
		return Result{}, e
	}
	if publication.VerifyBundle(b.Evidence, tenant, keyring, minCycle) != nil {
		return Result{}, ErrInvalid
	}
	sources := map[string]finance.Source{}
	proofs := map[string]SourceProof{}
	for _, p := range b.Sources {
		d, e := finance.Decode(p.Manifest)
		if e != nil || d.Source == nil || d.TenantID != tenant {
			return Result{}, ErrInvalid
		}
		if _, ok := sources[d.ID]; ok {
			return Result{}, ErrInvalid
		}
		sources[d.ID] = *d.Source
		proofs[d.ID] = p
	}
	manifests := map[string]reports.Manifest{}
	reportRequests := map[string]bool{}
	raws := map[string][]byte{}
	for _, raw := range b.Reports {
		m, e := reports.Decode(raw)
		if e != nil || m.TenantID != tenant {
			return Result{}, ErrInvalid
		}
		if _, ok := manifests[m.ID]; ok {
			return Result{}, ErrInvalid
		}
		if reportRequests[m.RequestID] {
			return Result{}, ErrInvalid
		}
		reportRequests[m.RequestID] = true
		manifests[m.ID] = m
		raws[m.ID] = raw
	}
	target, ok := manifests[reportID]
	if !ok {
		return Result{}, ErrInvalid
	}
	needed := map[string]bool{}
	ancestry := map[string]bool{}
	for m, n := target, 0; ; n++ {
		if n >= reports.MaxVersions || ancestry[m.ID] {
			return Result{}, ErrInvalid
		}
		ancestry[m.ID] = true
		for _, id := range []string{m.Selection.InvoiceSourceID, m.Selection.PaymentSourceID} {
			if id != "" {
				needed[id] = true
			}
		}
		if m.PreviousID == "" {
			break
		}
		var ok bool
		m, ok = manifests[m.PreviousID]
		if !ok {
			return Result{}, ErrInvalid
		}
	}
	for id, p := range proofs {
		if needed[id] {
			s := sources[id]
			parsed := finance.ParseCSV(s.SourceType, p.Original)
			if !parsed.Valid || parsed.ParserVersion != s.ParserVersion || parsed.OriginalSHA256 != s.OriginalSHA256 || !reflect.DeepEqual(parsed.Rows, s.Rows) {
				return Result{}, ErrInvalid
			}
		} else if p.Original != nil {
			return Result{}, ErrInvalid
		}
	}
	schedules := map[string]ReportSchedule{}
	scheduleRequests := map[string]bool{}
	captures := map[string]ReportCapture{}
	next := map[string]string{}
	latest := map[string]reports.Manifest{}
	seenSources := map[string]bool{}
	seenReports := map[string]bool{}
	selected := selection{}
	ri, si := 0, 0
	hash := auditproof.GenesisHash
	for _, event := range b.Evidence.Events {
		if e := ctx.Err(); e != nil {
			return Result{}, e
		}
		switch event.Action {
		case "finance.source.accepted":
			s, ok := sources[event.Resource]
			if !ok || seenSources[s.ID] || si >= len(b.Sources) || !bytes.Equal(b.Sources[si].Manifest, proofs[s.ID].Manifest) {
				return Result{}, ErrInvalid
			}
			si++
			seenSources[s.ID] = true
			expected, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": "source", "id": s.ID, "principal_id": s.PrincipalID, "manifest_sha256": finance.Digest(proofs[s.ID].Manifest)})
			if event.Actor != s.PrincipalID || !bytes.Equal(expected, event.Data) {
				return Result{}, ErrInvalid
			}
			if s.SourceType == "invoice" {
				selected.invoice = s.ID
				selected.ih = finance.Digest(proofs[s.ID].Manifest)
			} else {
				selected.payment = s.ID
				selected.ph = finance.Digest(proofs[s.ID].Manifest)
			}
		case "report.schedule.created":
			var p struct {
				Format string `json:"report_format"`
				ReportSchedule
			}
			if !canonical(event.Data, &p) || p.Format != "auditproof-report-schedule-v1" || p.TenantID != tenant || p.ID != event.Resource || event.ID != "report:"+p.ID || event.Actor != p.PrincipalID || !p.CreatedAt.Equal(event.OccurredAt) {
				return Result{}, ErrInvalid
			}
			if !idValid(p.ID) || !boundedText(p.PrincipalID, 128) || !boundedText(p.RequestID, 128) || !utc(p.CreatedAt) || scheduleRequests[p.RequestID] {
				return Result{}, ErrInvalid
			}
			scheduleRequests[p.RequestID] = true
			if _, ok := schedules[p.ID]; ok {
				return Result{}, ErrInvalid
			}
			period, e := finance.PeriodAt(finance.PeriodSpec{Kind: p.Kind, Timezone: p.Timezone, Anchor: p.Anchor}, p.FirstFrom)
			if e != nil || !period.CloseAt.After(p.CreatedAt) {
				return Result{}, ErrInvalid
			}
			schedules[p.ID] = p.ReportSchedule
			next[p.ID] = p.FirstFrom
		case "report.period.captured":
			var p struct {
				Format string `json:"report_format"`
				ReportCapture
			}
			if !canonical(event.Data, &p) || p.Format != "auditproof-report-capture-v1" || p.TenantID != tenant || p.ID != event.Resource || event.ID != "report:"+p.ID || !p.CapturedAt.Equal(event.OccurredAt) || p.CapturedAt.Before(p.CloseAt) || p.WatermarkSequence != event.Sequence-1 || p.WatermarkHash != hash || !selected.match(captureSelection(p.ReportCapture)) {
				return Result{}, ErrInvalid
			}
			if !idValid(p.ID) || !idValid(p.ScheduleID) || !utc(p.CapturedAt) {
				return Result{}, ErrInvalid
			}
			s, ok := schedules[p.ScheduleID]
			if !ok || next[s.ID] != p.From {
				return Result{}, ErrInvalid
			}
			period, e := finance.PeriodAt(finance.PeriodSpec{Kind: s.Kind, Timezone: s.Timezone, Anchor: s.Anchor}, p.From)
			if e != nil || !samePeriod(period, capturePeriod(p.ReportCapture)) {
				return Result{}, ErrInvalid
			}
			if _, ok := captures[p.ID]; ok {
				return Result{}, ErrInvalid
			}
			captures[p.ID] = p.ReportCapture
			next[s.ID] = p.To
		case "report.snapshot.issued":
			m, ok := manifests[event.Resource]
			if !ok || seenReports[m.ID] || ri >= len(b.Reports) || !bytes.Equal(b.Reports[ri], raws[m.ID]) {
				return Result{}, ErrInvalid
			}
			ri++
			seenReports[m.ID] = true
			expected, _ := json.Marshal(reportEvent{"auditproof-report-event-v1", m.ID, m.PrincipalID, m.CaptureID, finance.Digest(raws[m.ID])})
			if !bytes.Equal(expected, event.Data) || event.Actor != m.PrincipalID || event.ID != "report-version:"+m.ID || !m.IssuedAt.Equal(event.OccurredAt) {
				return Result{}, ErrInvalid
			}
			c, ok := captures[m.CaptureID]
			if !ok || !samePeriod(capturePeriod(c), m.Period) {
				return Result{}, ErrInvalid
			}
			prior, exists := latest[m.CaptureID]
			if !exists {
				if m.Version != 1 || m.Selection != captureSelection(c) {
					return Result{}, ErrInvalid
				}
			} else if m.Version != prior.Version+1 || m.PreviousID != prior.ID || m.PreviousSHA256 != finance.Digest(raws[prior.ID]) || m.Selection.WatermarkSequence != event.Sequence-1 || m.Selection.WatermarkHash != hash || !m.Selection.CapturedAt.Equal(m.IssuedAt) || !selected.match(m.Selection) {
				return Result{}, ErrInvalid
			}
			for _, id := range []string{m.Selection.InvoiceSourceID, m.Selection.PaymentSourceID} {
				if id != "" && !seenSources[id] {
					return Result{}, ErrInvalid
				}
			}
			if ancestry[m.ID] {
				var inv, pay *finance.Source
				if s, ok := sources[m.Selection.InvoiceSourceID]; ok {
					inv = &s
				}
				if s, ok := sources[m.Selection.PaymentSourceID]; ok {
					pay = &s
				}
				computed, e := reports.Compute(m, inv, pay)
				if e != nil {
					return Result{}, ErrInvalid
				}
				raw, e := reports.Encode(computed)
				if e != nil || !bytes.Equal(raw, raws[m.ID]) {
					return Result{}, ErrInvalid
				}
			}
			latest[m.CaptureID] = m
		}
		hash = event.HashChain
	}
	if len(seenSources) != len(sources) || len(seenReports) != len(manifests) {
		return Result{}, ErrInvalid
	}
	return Result{Report: target, Scope: "selected_report_historical"}, nil
}

var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func idValid(s string) bool {
	return uuid.MatchString(s) && s != "00000000-0000-0000-0000-000000000000"
}
func boundedText(s string, n int) bool {
	if s == "" || len(s) > n || !utf8.ValidString(s) || strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
func utc(t time.Time) bool { return !t.IsZero() && t.Location() == time.UTC }

func samePeriod(a, b finance.Period) bool {
	return a.Kind == b.Kind && a.Timezone == b.Timezone && a.From == b.From && a.To == b.To && a.PaymentsBefore == b.PaymentsBefore && a.CloseAt.Equal(b.CloseAt)
}

// Report summaries use the ledger's committed struct field order.
type reportEvent struct {
	Format         string `json:"report_format"`
	ID             string `json:"id"`
	PrincipalID    string `json:"principal_id"`
	CaptureID      string `json:"capture_id"`
	ManifestSHA256 string `json:"manifest_sha256"`
}
