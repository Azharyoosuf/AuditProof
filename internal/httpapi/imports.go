package httpapi

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

type importStore interface {
	StageImportChecked(context.Context, string, string, ledger.StageImportInput, func([]ledger.Event) error) (ledger.ImportStage, error)
	ImportStageChecked(context.Context, string, string, string, func([]ledger.Event) error) (ledger.ImportStage, error)
	FinalizeImportChecked(context.Context, string, string, string, string, string, func([]ledger.Event) error) (ledger.FinanceResult, error)
	FinanceRecordChecked(context.Context, string, string, string, func([]ledger.Event) error) (ledger.FinanceInput, error)
}

type importResult struct {
	ID                string       `json:"id"`
	Event             ledger.Event `json:"event"`
	Replay            bool         `json:"replay"`
	Status            string       `json:"status"`
	PublicationStatus string       `json:"publication_status"`
}

func acceptedImport(v ledger.FinanceResult) importResult {
	return importResult{v.ID, v.Event, v.Replay, "committed", "not_checked"}
}

type importPreviewResponse struct {
	ID             string                `json:"id"`
	TenantID       string                `json:"tenant_id"`
	PrincipalID    string                `json:"principal_id"`
	RequestID      string                `json:"request_id"`
	SourceType     string                `json:"source_type"`
	Filename       string                `json:"filename"`
	OriginalSHA256 string                `json:"original_sha256"`
	ManifestSHA256 string                `json:"manifest_sha256"`
	Preview        finance.ImportPreview `json:"preview"`
	CreatedAt      time.Time             `json:"created_at"`
	ExpiresAt      time.Time             `json:"expires_at"`
	Replay         bool                  `json:"replay"`
	Finalized      *importResult         `json:"finalized,omitempty"`
}

func previewResponse(v ledger.ImportStage) importPreviewResponse {
	out := importPreviewResponse{v.ID, v.TenantID, v.PrincipalID, v.RequestID, v.SourceType, v.Filename, v.OriginalSHA256, v.ManifestSHA256, v.Preview, v.CreatedAt, v.ExpiresAt, v.Replay, nil}
	if v.Finalized != nil {
		f := acceptedImport(*v.Finalized)
		out.Finalized = &f
	}
	return out
}

func (s *Server) importContext(w http.ResponseWriter, r *http.Request, scope string, mutate bool) (Identity, importStore, func([]ledger.Event) error, bool) {
	who, ok := s.AuthorizeNamed(w, r, scope, mutate)
	if !ok {
		return Identity{}, nil, nil, false
	}
	store, ok := s.cfg.Store.(importStore)
	if !ok || s.cfg.Retained == nil {
		w.Header().Set("Retry-After", "30")
		problem(w, 503, "financial_import_unavailable")
		return Identity{}, nil, nil, false
	}
	view, err := s.cfg.Retained.Load(r.Context(), who.TenantID)
	if err != nil {
		problem(w, 409, "required_trust_invalid")
		return Identity{}, nil, nil, false
	}
	check := s.financialHistoryCheck(r, who, scope, mutate, view)
	return who, store, check, true
}

// financialHistoryCheck shares the current-authority and pinned-trust boundary
// across ingestion, reconciliation and read-only financial export snapshots.
func (s *Server) financialHistoryCheck(r *http.Request, who Identity, scope string, mutate bool, view publication.View) func([]ledger.Event) error {
	return func(events []ledger.Event) error {
		current, failure := s.resolveIdentity(r, mutate)
		if failure != nil {
			return failure
		}
		if current.RequireNamedScope(scope) != nil {
			return &authenticationFailure{403, "insufficient_scope"}
		}
		if current.TenantID != who.TenantID || current.PrincipalID != who.PrincipalID || current.Kind != who.Kind {
			return &authenticationFailure{403, "identity_changed"}
		}
		if len(events) > 10000 {
			return ledger.ErrSnapshotLimit
		}
		budget := 16 << 20
		for _, e := range events {
			n := len(e.TenantID) + len(e.ID) + len(e.Actor) + len(e.Action) + len(e.Resource) + len(e.Data) + len(e.HashChain) + 128
			if n > budget {
				return ledger.ErrSnapshotLimit
			}
			budget -= n
		}
		policy := view.Policy
		policy.Now = time.Now().UTC()
		if publication.ValidateHistory(view.Accepted, events, policy, true) != nil {
			return ledger.ErrIntegrity
		}
		if view.Confirm != nil && view.Confirm() != nil {
			return ledger.ErrIntegrity
		}
		return nil
	}
}
func importProblem(w http.ResponseWriter, err error) {
	var authErr *authenticationFailure
	var sizeErr *http.MaxBytesError
	switch {
	case errors.As(err, &authErr):
		if authErr.code == 503 {
			w.Header().Set("Retry-After", "30")
		}
		problem(w, authErr.code, authErr.name)
	case errors.As(err, &sizeErr):
		problem(w, 413, "import_too_large")
	case errors.Is(err, ledger.ErrImportNotFound):
		problem(w, 404, "import_not_found")
	case errors.Is(err, ledger.ErrImportExpired):
		problem(w, 410, "import_expired")
	case errors.Is(err, ledger.ErrImportInvalid):
		problem(w, 422, "invalid_csv")
	case errors.Is(err, ledger.ErrInvalidInput):
		problem(w, 400, "invalid_import_request")
	case errors.Is(err, ledger.ErrConflict):
		problem(w, 409, "import_conflict")
	case errors.Is(err, ledger.ErrIntegrity), errors.Is(err, publication.ErrTrust):
		problem(w, 409, "required_trust_invalid")
	case errors.Is(err, ledger.ErrImportQuota), errors.Is(err, ledger.ErrBackpressure), errors.Is(err, ledger.ErrSnapshotLimit):
		w.Header().Set("Retry-After", "30")
		problem(w, 503, "import_capacity_unavailable")
	default:
		w.Header().Set("Retry-After", "30")
		problem(w, 503, "financial_import_unavailable")
	}
}
func importText(s string, max int) bool {
	if s == "" || len(s) > max || !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return false
	}
	for _, c := range s {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}
func importID(s string) bool {
	if len(s) != 36 || s == "00000000-0000-0000-0000-000000000000" {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func importDigest(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && s == strings.ToLower(s)
}

func readImportUpload(w http.ResponseWriter, r *http.Request) (ledger.StageImportInput, error) {
	var in ledger.StageImportInput
	if r.Header.Get("Content-Encoding") != "" {
		return in, ledger.ErrInvalidInput
	}
	if r.ContentLength > 2<<20 {
		return in, &http.MaxBytesError{Limit: 2 << 20}
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		return in, ledger.ErrInvalidInput
	}
	seen := map[string]bool{}
	for {
		p, e := mr.NextRawPart()
		if e == io.EOF {
			break
		}
		if e != nil {
			var size *http.MaxBytesError
			if errors.As(e, &size) {
				return in, size
			}
			return in, ledger.ErrInvalidInput
		}
		name := p.FormName()
		if seen[name] || (name != "file" && name != "source_type" && name != "request_id") {
			return in, ledger.ErrInvalidInput
		}
		seen[name] = true
		if p.Header.Get("Content-Transfer-Encoding") != "" {
			return in, ledger.ErrInvalidInput
		}
		limit := int64(128)
		if name == "file" {
			limit = 1 << 20
			if !importText(p.FileName(), 255) {
				return in, ledger.ErrInvalidInput
			}
			in.Filename = p.FileName()
		} else if p.FileName() != "" {
			return in, ledger.ErrInvalidInput
		}
		b, e := io.ReadAll(io.LimitReader(p, limit+1))
		if e != nil {
			var size *http.MaxBytesError
			if errors.As(e, &size) {
				return in, size
			}
			return in, ledger.ErrInvalidInput
		}
		if int64(len(b)) > limit {
			return in, &http.MaxBytesError{Limit: limit}
		}
		if e = p.Close(); e != nil {
			return in, ledger.ErrInvalidInput
		}
		switch name {
		case "file":
			in.Original = b
		case "source_type":
			in.SourceType = string(b)
		case "request_id":
			in.RequestID = string(b)
		}
	}
	// Multipart parsing stops at its closing boundary. Still consume the bounded
	// transport remainder so a chunked epilogue cannot evade the body budget.
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return in, err
	}
	if len(seen) != 3 || (in.SourceType != "invoice" && in.SourceType != "payment") || !importText(in.RequestID, 128) {
		return in, ledger.ErrInvalidInput
	}
	return in, nil
}
func (s *Server) stageImport(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.importContext(w, r, ScopeFinanceImport, true)
	if !ok {
		return
	}
	in, err := readImportUpload(w, r)
	if err != nil {
		importProblem(w, err)
		return
	}
	out, err := store.StageImportChecked(r.Context(), who.TenantID, who.PrincipalID, in, check)
	if err != nil {
		importProblem(w, err)
		return
	}
	code := 201
	if out.Replay {
		code = 200
	}
	writeJSON(w, code, previewResponse(out))
}
func (s *Server) previewImport(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.importContext(w, r, ScopeFinanceImport, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !importID(id) {
		problem(w, 400, "invalid_import_id")
		return
	}
	out, err := store.ImportStageChecked(r.Context(), who.TenantID, who.PrincipalID, id, check)
	if err != nil {
		importProblem(w, err)
		return
	}
	writeJSON(w, 200, previewResponse(out))
}
func readFinalize(w http.ResponseWriter, r *http.Request) (string, string, error) {
	if r.Header.Get("Content-Encoding") != "" {
		return "", "", ledger.ErrInvalidInput
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil {
		return "", "", err
	}
	if !utf8.Valid(b) {
		return "", "", ledger.ErrInvalidInput
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return "", "", ledger.ErrInvalidInput
	}
	fields := map[string]string{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return "", "", ledger.ErrInvalidInput
		}
		k, ok := key.(string)
		if !ok || (k != "request_id" && k != "expected_manifest_sha256") {
			return "", "", ledger.ErrInvalidInput
		}
		if _, ok := fields[k]; ok {
			return "", "", ledger.ErrInvalidInput
		}
		var value string
		if d.Decode(&value) != nil {
			return "", "", ledger.ErrInvalidInput
		}
		fields[k] = value
	}
	if token, err = d.Token(); err != nil || token != json.Delim('}') {
		return "", "", ledger.ErrInvalidInput
	}
	if _, err = d.Token(); err != io.EOF || len(fields) != 2 || !importText(fields["request_id"], 128) || !importDigest(fields["expected_manifest_sha256"]) {
		return "", "", ledger.ErrInvalidInput
	}
	return fields["request_id"], fields["expected_manifest_sha256"], nil
}
func (s *Server) finalizeImport(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.importContext(w, r, ScopeFinanceImport, true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !importID(id) {
		problem(w, 400, "invalid_import_id")
		return
	}
	request, digest, err := readFinalize(w, r)
	if err != nil {
		importProblem(w, err)
		return
	}
	out, err := store.FinalizeImportChecked(r.Context(), who.TenantID, who.PrincipalID, id, request, digest, check)
	if err != nil {
		importProblem(w, err)
		return
	}
	code := 201
	if out.Replay {
		code = 200
	}
	writeJSON(w, code, acceptedImport(out))
}
func (s *Server) financeDataset(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.importContext(w, r, ScopeFinanceView, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !importID(id) {
		problem(w, 400, "invalid_dataset_id")
		return
	}
	out, err := store.FinanceRecordChecked(r.Context(), who.TenantID, "source", id, check)
	if err != nil {
		importProblem(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": id, "manifest": json.RawMessage(out.Manifest), "manifest_sha256": finance.Digest(out.Manifest), "status": "committed", "publication_status": "not_checked"})
}
