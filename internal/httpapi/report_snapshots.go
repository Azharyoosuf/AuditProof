package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/reportevidence"
)

type reportSnapshotStore interface {
	CreateReportChecked(context.Context, string, string, ledger.ReportCommand, func([]ledger.Event) error) (ledger.ReportResult, error)
	IssueDueReportsChecked(context.Context, string, string, int, func([]ledger.Event) error) ([]ledger.ReportResult, error)
	ReadReportChecked(context.Context, string, string, func([]ledger.Event) error) (ledger.ReportResult, error)
	ListReportsChecked(context.Context, string, string, func([]ledger.Event) error) ([]ledger.ReportResult, error)
	ReportExportChecked(context.Context, string, string, int64, func([]ledger.Event) error) (ledger.ReportExportSnapshot, error)
}

func (s *Server) reportSnapshotContext(w http.ResponseWriter, r *http.Request, scope string, mutate bool) (Identity, reportSnapshotStore, func([]ledger.Event) error, bool) {
	who, _, check, ok := s.importContext(w, r, scope, mutate)
	if !ok {
		return Identity{}, nil, nil, false
	}
	store, ok := s.cfg.Store.(reportSnapshotStore)
	if !ok {
		problem(w, 503, "financial_reports_unavailable")
		return Identity{}, nil, nil, false
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_report_query")
		return Identity{}, nil, nil, false
	}
	return who, store, check, true
}
func (s *Server) createReportSnapshot(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reportSnapshotContext(w, r, ScopeFinanceReport, true)
	if !ok {
		return
	}
	fields, e := financialJSON(w, r, "request_id", "capture_id", "expected_previous_sha256", "reason")
	if e != nil {
		problem(w, 400, "invalid_report_request")
		return
	}
	v, ok := financialStrings(fields, "request_id", "capture_id", "expected_previous_sha256", "reason")
	if !ok || !importText(v["request_id"], 128) || strings.HasPrefix(v["request_id"], "auto:") || !importID(v["capture_id"]) || (v["expected_previous_sha256"] != "" && !importDigest(v["expected_previous_sha256"])) {
		problem(w, 400, "invalid_report_request")
		return
	}
	result, e := store.CreateReportChecked(r.Context(), who.TenantID, who.PrincipalID, ledger.ReportCommand{RequestID: v["request_id"], CaptureID: v["capture_id"], ExpectedPreviousSHA256: v["expected_previous_sha256"], Reason: v["reason"]}, check)
	if e != nil {
		reconciliationProblem(w, e)
		return
	}
	code := 201
	if result.Replay {
		code = 200
	}
	writeJSON(w, code, result)
}

type issuedReport struct {
	ID             string `json:"id"`
	ManifestSHA256 string `json:"manifest_sha256"`
	Replay         bool   `json:"replay"`
}

func (s *Server) issueDueReports(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reportSnapshotContext(w, r, ScopeFinanceReport, true)
	if !ok {
		return
	}
	fields, e := financialJSON(w, r, "limit")
	var limit int
	if e != nil || json.Unmarshal(fields["limit"], &limit) != nil || limit < 1 || limit > 10 {
		problem(w, 400, "invalid_report_limit")
		return
	}
	results, e := store.IssueDueReportsChecked(r.Context(), who.TenantID, who.PrincipalID, limit, check)
	if e != nil {
		reconciliationProblem(w, e)
		return
	}
	out := []issuedReport{}
	for _, v := range results {
		out = append(out, issuedReport{v.Report.ID, v.ManifestSHA256, v.Replay})
	}
	writeJSON(w, 200, out)
}
func (s *Server) readReportSnapshot(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reportSnapshotContext(w, r, ScopeFinanceView, false)
	if !ok {
		return
	}
	if !importID(r.PathValue("id")) {
		problem(w, 400, "invalid_report_id")
		return
	}
	result, e := store.ReadReportChecked(r.Context(), who.TenantID, r.PathValue("id"), check)
	if e != nil {
		reconciliationProblem(w, e)
		return
	}
	writeJSON(w, 200, result)
}
func (s *Server) listReportSnapshots(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reportSnapshotContext(w, r, ScopeFinanceView, false)
	if !ok {
		return
	}
	if !importID(r.PathValue("id")) {
		problem(w, 400, "invalid_capture_id")
		return
	}
	result, e := store.ListReportsChecked(r.Context(), who.TenantID, r.PathValue("id"), check)
	if e != nil {
		reconciliationProblem(w, e)
		return
	}
	writeJSON(w, 200, result)
}
func (s *Server) reportSnapshotExport(w http.ResponseWriter, r *http.Request) {
	who, ok := s.AuthorizeNamed(w, r, ScopeFinanceExport, false)
	if !ok {
		return
	}
	store, ok := s.cfg.Store.(reportSnapshotStore)
	if !ok || s.cfg.Retained == nil {
		problem(w, 503, "financial_reports_unavailable")
		return
	}
	id := r.PathValue("id")
	if !importID(id) {
		problem(w, 400, "invalid_report_id")
		return
	}
	format, e := canonicalExportQuery(r)
	if e != nil {
		problem(w, 400, "invalid_export_format")
		return
	}
	if format == "" {
		format = "json"
	}
	view, e := s.cfg.Retained.Load(r.Context(), who.TenantID)
	if e != nil {
		problem(w, 409, "required_trust_invalid")
		return
	}
	check := s.financialHistoryCheck(r, who, ScopeFinanceExport, false, view)
	snapshot, e := store.ReportExportChecked(r.Context(), who.TenantID, id, view.Accepted.State.Checkpoint.RecordCount, check)
	if e != nil {
		if errors.Is(e, ledger.ErrExportPending) {
			problem(w, 409, "report_evidence_pending_publication")
		} else {
			financialExportProblem(w, e)
		}
		return
	}
	bundle := reportevidence.Bundle{Format: reportevidence.BundleFormat, TenantID: who.TenantID, ReportID: id, Evidence: publication.Bundle{Format: publication.BundleFormat, TenantID: who.TenantID, Events: snapshot.Events, Accepted: view.Accepted}, Reports: snapshot.Reports, Sources: []reportevidence.SourceProof{}}
	for _, v := range snapshot.Sources {
		bundle.Sources = append(bundle.Sources, reportevidence.SourceProof{Manifest: v.Manifest, Original: v.Original})
	}
	encoded, e := reportevidence.Encode(bundle)
	if e != nil {
		w.Header().Set("Retry-After", "30")
		problem(w, 503, "report_evidence_limit")
		return
	}
	result, e := reportevidence.Verify(r.Context(), bundle, who.TenantID, id, view.Policy.Keyring, view.Accepted.State.Checkpoint.Sequence)
	if e != nil {
		problem(w, 409, "report_evidence_invalid")
		return
	}
	if format == "csv" {
		encoded, e = reportevidence.RenderCSV(result)
	}
	if e != nil {
		w.Header().Set("Retry-After", "30")
		problem(w, 503, "report_evidence_limit")
		return
	}
	if e = check(snapshot.Events); e != nil {
		financialExportProblem(w, e)
		return
	}
	w.Header().Set("X-Auditproof-Verification-Scope", "selected-report-historical")
	w.Header().Set("X-Auditproof-Approval-Status", "unapproved")
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="auditproof-financial-report.csv"`)
	} else {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="auditproof-report-evidence.json"`)
	}
	w.WriteHeader(200)
	_, _ = w.Write(encoded)
}
