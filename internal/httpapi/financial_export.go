package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/azharyoosuf/auditproof/internal/financeevidence"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

type financialExportStore interface {
	FinanceExportChecked(context.Context, string, string, int64, func([]ledger.Event) error) (ledger.FinanceExportSnapshot, error)
}

func (s *Server) financialExport(w http.ResponseWriter, r *http.Request) {
	who, ok := s.AuthorizeNamed(w, r, ScopeFinanceExport, false)
	if !ok {
		return
	}
	store, ok := s.cfg.Store.(financialExportStore)
	if !ok || s.cfg.Retained == nil {
		w.Header().Set("Retry-After", "30")
		problem(w, 503, "financial_export_unavailable")
		return
	}
	id := r.PathValue("id")
	if !importID(id) {
		problem(w, 400, "invalid_run_id")
		return
	}
	format, err := canonicalExportQuery(r)
	if err != nil {
		problem(w, 400, "invalid_export_format")
		return
	}
	if format == "" {
		format = "json"
	}
	view, err := s.cfg.Retained.Load(r.Context(), who.TenantID)
	if err != nil {
		problem(w, 409, "required_trust_invalid")
		return
	}
	check := s.financialHistoryCheck(r, who, ScopeFinanceExport, false, view)
	snapshot, err := store.FinanceExportChecked(r.Context(), who.TenantID, id, view.Accepted.State.Checkpoint.RecordCount, check)
	if err != nil {
		financialExportProblem(w, err)
		return
	}
	b := financeevidence.Bundle{Format: financeevidence.BundleFormat, TenantID: who.TenantID, RunID: id, Evidence: publication.Bundle{Format: publication.BundleFormat, TenantID: who.TenantID, Events: snapshot.Events, Accepted: view.Accepted}, Run: snapshot.Run, Reviews: snapshot.Reviews, Approvals: snapshot.Approvals, Sources: []financeevidence.SourceProof{}}
	for _, source := range snapshot.Sources {
		b.Sources = append(b.Sources, financeevidence.SourceProof{Manifest: source.Manifest, Original: source.Original})
	}
	// The wire budget is smaller than some legitimate storage snapshots.
	// Refuse those as capacity failures before semantic verification, for both formats.
	encoded, err := financeevidence.Encode(b)
	if err != nil {
		w.Header().Set("Retry-After", "30")
		problem(w, 503, "financial_export_limit")
		return
	}
	result, err := financeevidence.Verify(r.Context(), b, who.TenantID, id, view.Policy.Keyring, view.Accepted.State.Checkpoint.Sequence)
	if err != nil {
		problem(w, 409, "financial_evidence_invalid")
		return
	}
	if format == "csv" {
		encoded, err = financeevidence.RenderCSV(result)
	}
	if err != nil {
		w.Header().Set("Retry-After", "30")
		problem(w, 503, "financial_export_limit")
		return
	}
	if err = check(snapshot.Events); err != nil {
		financialExportProblem(w, err)
		return
	}
	w.Header().Set("X-Auditproof-Verification-Scope", "selected-run-historical")
	status := "unapproved"
	if result.Approved {
		status = "approved"
	}
	w.Header().Set("X-Auditproof-Approval-Status", status)
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="auditproof-financial-results.csv"`)
	} else {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="auditproof-financial-evidence.json"`)
	}
	w.WriteHeader(200)
	_, _ = w.Write(encoded)
}
func financialExportProblem(w http.ResponseWriter, err error) {
	if errors.Is(err, ledger.ErrExportPending) {
		problem(w, 409, "financial_evidence_pending_publication")
		return
	}
	importProblem(w, err)
}

func canonicalExportQuery(r *http.Request) (string, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return "", err
	}
	if len(query) > 1 {
		return "", ledger.ErrInvalidInput
	}
	for key, values := range query {
		if key != "format" || len(values) != 1 || (values[0] != "json" && values[0] != "csv") {
			return "", ledger.ErrInvalidInput
		}
		return values[0], nil
	}
	return "json", nil
}
