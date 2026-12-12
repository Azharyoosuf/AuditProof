package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"unicode/utf8"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

type reconciliationStore interface {
	CreateRunChecked(context.Context, string, string, ledger.RunCommand, func([]ledger.Event) error) (ledger.FinanceResult, error)
	ReadRunChecked(context.Context, string, string, func([]ledger.Event) error) (ledger.RunState, error)
	ReviewRunChecked(context.Context, string, string, string, ledger.ReviewCommand, func([]ledger.Event) error) (ledger.FinanceResult, error)
	ApproveRunChecked(context.Context, string, string, string, ledger.ApprovalCommand, func([]ledger.Event) error) (ledger.FinanceResult, error)
}

// Strict flat request objects reject duplicate keys before typed decoding.
func financialJSON(w http.ResponseWriter, r *http.Request, keys ...string) (map[string]json.RawMessage, error) {
	if r.Header.Get("Content-Encoding") != "" {
		return nil, ledger.ErrInvalidInput
	}
	b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if e != nil {
		return nil, e
	}
	if !utf8.Valid(b) {
		return nil, ledger.ErrInvalidInput
	}
	d := json.NewDecoder(bytes.NewReader(b))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return nil, ledger.ErrInvalidInput
	}
	allowed := map[string]bool{}
	for _, k := range keys {
		allowed[k] = true
	}
	out := map[string]json.RawMessage{}
	for d.More() {
		t, e = d.Token()
		if e != nil {
			return nil, ledger.ErrInvalidInput
		}
		k, ok := t.(string)
		if !ok || !allowed[k] {
			return nil, ledger.ErrInvalidInput
		}
		if _, ok = out[k]; ok {
			return nil, ledger.ErrInvalidInput
		}
		var v json.RawMessage
		if d.Decode(&v) != nil {
			return nil, ledger.ErrInvalidInput
		}
		out[k] = v
	}
	if t, e = d.Token(); e != nil || t != json.Delim('}') {
		return nil, ledger.ErrInvalidInput
	}
	if _, e = d.Token(); e != io.EOF || len(out) != len(keys) {
		return nil, ledger.ErrInvalidInput
	}
	return out, nil
}
func financialStrings(fields map[string]json.RawMessage, keys ...string) (map[string]string, bool) {
	values := map[string]string{}
	for _, k := range keys {
		b := fields[k]
		if len(b) == 0 || b[0] != '"' {
			return nil, false
		}
		var v string
		if json.Unmarshal(b, &v) != nil {
			return nil, false
		}
		values[k] = v
	}
	return values, true
}
func (s *Server) reconciliationContext(w http.ResponseWriter, r *http.Request, scope string, mutate bool) (Identity, reconciliationStore, func([]ledger.Event) error, bool) {
	who, _, check, ok := s.importContext(w, r, scope, mutate)
	if !ok {
		return Identity{}, nil, nil, false
	}
	store, ok := s.cfg.Store.(reconciliationStore)
	if !ok {
		w.Header().Set("Retry-After", "30")
		problem(w, 503, "financial_reconciliation_unavailable")
		return Identity{}, nil, nil, false
	}
	return who, store, check, true
}
func financialAccepted(w http.ResponseWriter, result ledger.FinanceResult) {
	code := 201
	if result.Replay {
		code = 200
	}
	writeJSON(w, code, acceptedImport(result))
}
func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reconciliationContext(w, r, ScopeFinanceRun, true)
	if !ok {
		return
	}
	fields, e := financialJSON(w, r, "request_id", "invoice_source_id", "payment_source_id", "invoice_from", "invoice_to", "payments_before")
	if e != nil {
		importProblem(w, e)
		return
	}
	v, ok := financialStrings(fields, "request_id", "invoice_source_id", "payment_source_id", "invoice_from", "invoice_to", "payments_before")
	if !ok || !importText(v["request_id"], 128) || !importID(v["invoice_source_id"]) || !importID(v["payment_source_id"]) {
		problem(w, 400, "invalid_run_request")
		return
	}
	out, e := store.CreateRunChecked(r.Context(), who.TenantID, who.PrincipalID, ledger.RunCommand{RequestID: v["request_id"], InvoiceSourceID: v["invoice_source_id"], PaymentSourceID: v["payment_source_id"], InvoiceFrom: v["invoice_from"], InvoiceTo: v["invoice_to"], PaymentsBefore: v["payments_before"]}, check)
	if e != nil {
		reconciliationProblem(w, e)
		return
	}
	financialAccepted(w, out)
}
func (s *Server) readRun(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reconciliationContext(w, r, ScopeFinanceView, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !importID(id) {
		problem(w, 400, "invalid_run_id")
		return
	}
	out, e := store.ReadRunChecked(r.Context(), who.TenantID, id, check)
	if e != nil {
		reconciliationProblem(w, e)
		return
	}
	writeJSON(w, 200, out)
}
func (s *Server) reviewRun(w http.ResponseWriter, r *http.Request) {
	// Authenticate before decoding; actual command scope is checked again below.
	if _, ok := s.who(w, r, true); !ok {
		return
	}
	fields, e := financialJSON(w, r, "request_id", "expected_review_sha256", "kind", "proposal_id", "source_type", "ordinal", "decision", "reason")
	if e != nil {
		importProblem(w, e)
		return
	}
	v, ok := financialStrings(fields, "request_id", "expected_review_sha256", "kind", "proposal_id", "source_type", "decision", "reason")
	var ordinal int
	if !ok || json.Unmarshal(fields["ordinal"], &ordinal) != nil || bytes.Equal(fields["ordinal"], []byte("null")) || !importText(v["request_id"], 128) || (v["expected_review_sha256"] != "" && !importDigest(v["expected_review_sha256"])) {
		problem(w, 400, "invalid_review_request")
		return
	}
	scope := ScopeFinancePropose
	if v["kind"] == "disposition" {
		scope = ScopeFinanceReview
	} else if v["kind"] != "proposal" && v["kind"] != "note" {
		problem(w, 400, "invalid_review_kind")
		return
	}
	who, store, check, ok := s.reconciliationContext(w, r, scope, true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !importID(id) {
		problem(w, 400, "invalid_run_id")
		return
	}
	out, e := store.ReviewRunChecked(r.Context(), who.TenantID, who.PrincipalID, id, ledger.ReviewCommand{RequestID: v["request_id"], ExpectedReviewSHA256: v["expected_review_sha256"], Kind: v["kind"], ProposalID: v["proposal_id"], SourceType: v["source_type"], Ordinal: ordinal, Decision: v["decision"], Reason: v["reason"]}, check)
	if e != nil {
		reconciliationProblem(w, e)
		return
	}
	financialAccepted(w, out)
}
func (s *Server) approveRun(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reconciliationContext(w, r, ScopeFinanceApprove, true)
	if !ok {
		return
	}
	if who.Kind != KindHuman {
		problem(w, 403, "human_approval_required")
		return
	}
	id := r.PathValue("id")
	if !importID(id) {
		problem(w, 400, "invalid_run_id")
		return
	}
	fields, e := financialJSON(w, r, "request_id", "expected_review_sha256", "reason")
	if e != nil {
		importProblem(w, e)
		return
	}
	v, ok := financialStrings(fields, "request_id", "expected_review_sha256", "reason")
	if !ok || !importText(v["request_id"], 128) || (v["expected_review_sha256"] != "" && !importDigest(v["expected_review_sha256"])) {
		problem(w, 400, "invalid_approval_request")
		return
	}
	out, e := store.ApproveRunChecked(r.Context(), who.TenantID, who.PrincipalID, id, ledger.ApprovalCommand{RequestID: v["request_id"], ExpectedReviewSHA256: v["expected_review_sha256"], Reason: v["reason"]}, check)
	if e != nil {
		reconciliationProblem(w, e)
		return
	}
	financialAccepted(w, out)
}
func reconciliationProblem(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, ledger.ErrSeparation):
		problem(w, 403, "independent_approver_required")
	case errors.Is(e, ledger.ErrReviewIncomplete):
		problem(w, 409, "review_incomplete")
	default:
		importProblem(w, e)
	}
}
