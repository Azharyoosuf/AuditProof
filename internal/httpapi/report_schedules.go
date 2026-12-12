package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

type reportScheduleStore interface {
	CreateReportScheduleChecked(context.Context, string, string, ledger.ScheduleCommand, func([]ledger.Event) error) (ledger.ScheduleResult, error)
	ListReportSchedulesChecked(context.Context, string, func([]ledger.Event) error) ([]ledger.ReportSchedule, error)
	CaptureReportPeriodsChecked(context.Context, string, string, string, int, func([]ledger.Event) error) ([]ledger.ReportCapture, error)
	ListReportCapturesChecked(context.Context, string, string, func([]ledger.Event) error) ([]ledger.ReportCapture, error)
}

func (s *Server) reportScheduleContext(w http.ResponseWriter, r *http.Request, scope string, mutate bool) (Identity, reportScheduleStore, func([]ledger.Event) error, bool) {
	who, _, check, ok := s.importContext(w, r, scope, mutate)
	if !ok {
		return Identity{}, nil, nil, false
	}
	store, ok := s.cfg.Store.(reportScheduleStore)
	if !ok {
		problem(w, 503, "report_schedule_unavailable")
		return Identity{}, nil, nil, false
	}
	if r.URL.RawQuery != "" {
		problem(w, 400, "invalid_schedule_query")
		return Identity{}, nil, nil, false
	}
	return who, store, check, true
}
func (s *Server) createReportSchedule(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reportScheduleContext(w, r, ScopeFinanceSchedule, true)
	if !ok {
		return
	}
	fields, err := financialJSON(w, r, "request_id", "kind", "timezone", "anchor", "first_from")
	if err != nil {
		problem(w, 400, "invalid_schedule_request")
		return
	}
	v, ok := financialStrings(fields, "request_id", "kind", "timezone", "anchor", "first_from")
	if !ok {
		problem(w, 400, "invalid_schedule_request")
		return
	}
	out, err := store.CreateReportScheduleChecked(r.Context(), who.TenantID, who.PrincipalID, ledger.ScheduleCommand{RequestID: v["request_id"], Kind: v["kind"], Timezone: v["timezone"], Anchor: v["anchor"], FirstFrom: v["first_from"]}, check)
	if err != nil {
		reconciliationProblem(w, err)
		return
	}
	code := 201
	if out.Replay {
		code = 200
	}
	writeJSON(w, code, out)
}
func (s *Server) reportSchedules(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reportScheduleContext(w, r, ScopeFinanceView, false)
	if !ok {
		return
	}
	out, err := store.ListReportSchedulesChecked(r.Context(), who.TenantID, check)
	if err != nil {
		reconciliationProblem(w, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *Server) reportCaptures(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reportScheduleContext(w, r, ScopeFinanceView, false)
	if !ok {
		return
	}
	if !importID(r.PathValue("id")) {
		problem(w, 400, "invalid_schedule_id")
		return
	}
	out, err := store.ListReportCapturesChecked(r.Context(), who.TenantID, r.PathValue("id"), check)
	if err != nil {
		reconciliationProblem(w, err)
		return
	}
	writeJSON(w, 200, out)
}
func (s *Server) captureReportPeriods(w http.ResponseWriter, r *http.Request) {
	who, store, check, ok := s.reportScheduleContext(w, r, ScopeFinanceSchedule, true)
	if !ok {
		return
	}
	if !importID(r.PathValue("id")) {
		problem(w, 400, "invalid_schedule_id")
		return
	}
	fields, err := financialJSON(w, r, "limit")
	var limit int
	if err != nil || json.Unmarshal(fields["limit"], &limit) != nil || limit < 1 || limit > 10 {
		problem(w, 400, "invalid_capture_limit")
		return
	}
	out, err := store.CaptureReportPeriodsChecked(r.Context(), who.TenantID, who.PrincipalID, r.PathValue("id"), limit, check)
	if err != nil {
		reconciliationProblem(w, err)
		return
	}
	writeJSON(w, 200, out)
}
