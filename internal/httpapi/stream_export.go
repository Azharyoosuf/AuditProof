package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

// StreamExportConfig configures bounded retained downloads for embedding hosts.
// Nil selects 10000 events, 64MiB, 30 seconds and two concurrent downloads.
// These format limits do not raise the runtime ingestion/history capacity.
type StreamExportConfig struct {
	MaxEvents   int64
	MaxBytes    int64
	Timeout     time.Duration
	Concurrency int
}

func streamExportConfig(input *StreamExportConfig) (StreamExportConfig, error) {
	limits := publication.DefaultStreamLimits()
	cfg := StreamExportConfig{MaxEvents: limits.MaxEvents, MaxBytes: limits.MaxBytes, Timeout: 30 * time.Second, Concurrency: 2}
	if input != nil {
		cfg = *input
	}
	if cfg.Timeout <= 0 || cfg.Timeout > 2*time.Minute || cfg.Concurrency < 1 || cfg.Concurrency > 4 {
		return StreamExportConfig{}, errors.New("invalid streaming export configuration")
	}
	if err := (publication.StreamLimits{MaxEvents: cfg.MaxEvents, MaxBytes: cfg.MaxBytes}).Validate(); err != nil {
		return StreamExportConfig{}, errors.New("invalid streaming export configuration")
	}
	return cfg, nil
}

type exportPager interface {
	ExportPage(context.Context, string, int64, int64, int) ([]ledger.Event, error)
}

type streamHTTPWriter struct {
	ctx     context.Context
	writer  http.ResponseWriter
	control *http.ResponseController
	started bool
}

func (w *streamHTTPWriter) Write(b []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	deadline := time.Now().Add(5 * time.Second)
	if overall, ok := w.ctx.Deadline(); ok && overall.Before(deadline) {
		deadline = overall
	}
	if err := w.control.SetWriteDeadline(deadline); err != nil {
		return 0, err
	}
	w.started = true
	n, err := w.writer.Write(b)
	if err == nil && n != len(b) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = w.control.Flush()
	}
	return n, err
}

func (s *Server) exportStream(w http.ResponseWriter, r *http.Request, tenant string) {
	pager, canPage := s.cfg.Store.(exportPager)
	store, canStream := s.cfg.Store.(streamingStore)
	if s.cfg.Retained == nil || !canPage || !canStream {
		problem(w, http.StatusServiceUnavailable, "stream_export_unavailable")
		return
	}
	select {
	case s.exportSlots <- struct{}{}:
		defer func() { <-s.exportSlots }()
	default:
		w.Header().Set("Retry-After", "5")
		problem(w, http.StatusServiceUnavailable, "stream_export_busy")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.exportConfig.Timeout)
	defer cancel()
	view, err := s.cfg.Retained.Load(ctx, tenant)
	if err != nil {
		problem(w, http.StatusConflict, "trusted_history_required")
		return
	}
	limits := publication.StreamLimits{MaxEvents: s.exportConfig.MaxEvents, MaxBytes: s.exportConfig.MaxBytes}
	count := view.Accepted.State.Checkpoint.RecordCount
	if count < 0 || count > limits.MaxEvents {
		problem(w, http.StatusServiceUnavailable, "export_snapshot_limit")
		return
	}
	// Preserve the existing full-history/tail check before publishing a prefix.
	// No database transaction survives this preflight or any page read.
	summary, err := store.StreamVerify(ctx, tenant, retainedStreamOptions(view, nil))
	policy := view.Policy
	policy.Now = time.Now().UTC()
	if err != nil || publication.ValidateHistorySummary(view.Accepted, summary, policy, true) != nil {
		problem(w, http.StatusConflict, "trusted_history_required")
		return
	}
	if view.Confirm != nil && view.Confirm() != nil {
		problem(w, http.StatusConflict, "trusted_history_required")
		return
	}
	control := http.NewResponseController(w)
	deadline, _ := ctx.Deadline()
	if control.SetWriteDeadline(deadline) != nil {
		problem(w, http.StatusServiceUnavailable, "stream_export_unavailable")
		return
	}
	defer func() { _ = control.SetWriteDeadline(time.Time{}) }()
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", `attachment; filename="auditproof-retained-evidence.ndjson"`)
	output := &streamHTTPWriter{ctx: ctx, writer: w, control: control}
	encoder, err := publication.NewStreamEncoder(ctx, output, view.Accepted, tenant, policy.Keyring, view.Accepted.State.Checkpoint.Sequence, limits)
	abort := func() {
		if !output.started {
			w.Header().Del("Content-Disposition")
			problem(w, http.StatusServiceUnavailable, "stream_export_unavailable")
		}
	}
	if err != nil {
		abort()
		return
	}
	for after := int64(0); after < count; {
		page, err := pager.ExportPage(ctx, tenant, after, count, ledger.MaxExportPageEvents)
		if err != nil || len(page) == 0 || len(page) > ledger.MaxExportPageEvents {
			abort()
			return
		}
		for _, event := range page {
			if event.TenantID != tenant || event.Sequence != after+1 || event.Sequence > count || encoder.WriteEvent(event) != nil {
				abort()
				return
			}
			after = event.Sequence
		}
	}
	// A pinned historical export may exclude concurrent later appends. Required
	// live trust must still satisfy policy before we issue a success trailer.
	policy.Now = time.Now().UTC()
	if ctx.Err() != nil || truststate.VerifyStreamLive(view.Accepted.State, summary, policy) != nil || (view.Confirm != nil && view.Confirm() != nil) {
		abort()
		return
	}
	if encoder.Finish() != nil {
		abort()
	}
}
