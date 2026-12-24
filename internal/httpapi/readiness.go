package httpapi

import (
	"context"
	"net/http"
	"time"
)

// readiness is a tenant-scoped observation, not admission or independent custody.
func (s *Server) readiness(w http.ResponseWriter, r *http.Request) {
	who, ok := s.authorize(w, r, ScopeEventsRead, false)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if s.cfg.Retained == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ready": false, "trust_mode": "legacy_checkpoint", "reason": "retained_mode_required",
		})
		return
	}
	st, err := s.retainedStatusSummary(ctx, who.TenantID)
	if err != nil {
		problem(w, http.StatusServiceUnavailable, "readiness_unavailable")
		return
	}
	ready := st.Verification.Valid && st.CheckpointStatus == "retained" && st.UnanchoredCount == 0 && ctx.Err() == nil
	code := http.StatusOK
	if !ready {
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{
		"ready": ready, "trust_mode": st.TrustMode, "checkpoint_status": st.CheckpointStatus,
		"custody_status": st.CustodyStatus, "unanchored_count": st.UnanchoredCount,
		"independent_custody_verified": false,
	})
}
