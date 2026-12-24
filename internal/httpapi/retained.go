package httpapi

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

// RetainedTrust is operator-configured. HTTP bodies never select tenant policy,
// custody credentials, keyrings, pointers or a legacy trust fallback.
type RetainedTrust interface {
	Load(context.Context, string) (publication.View, error)
	Keyring(string) (truststate.Keyring, error)
}
type boundedRecords interface {
	ReaderSnapshot(context.Context, string, int, int64) ([]ledger.Event, error)
}
type streamingStore interface {
	StreamVerify(context.Context, string, ledger.StreamOptions) (ledger.HistorySummary, error)
	AppendStreamChecked(context.Context, string, ledger.Input, ledger.StreamOptions, func(ledger.HistorySummary) error) (ledger.Event, error)
}

func retainedStreamOptions(view publication.View, trustErr error) ledger.StreamOptions {
	opts := ledger.StreamOptions{
		MaxEvents: ledger.DefaultStreamMaxEvents,
		MaxBytes:  ledger.DefaultStreamMaxBytes,
	}
	if trustErr == nil {
		cpCount := view.Accepted.State.Checkpoint.RecordCount
		if cpCount >= 0 {
			opts.PrefixTargets = []int64{cpCount}
		}
		if seq := view.Accepted.State.Receipt.Sequence; seq > 0 {
			opts.CaptureSeqFrom = seq
			opts.CaptureSeqTo = seq
		}
	}
	return opts
}

func (s *Server) retainedStatusSummary(ctx context.Context, tenant string) (status, error) {
	st := status{TenantID: tenant, Mode: "postgresql", TrustMode: "retained_manifest", CheckpointStatus: "unavailable", CustodyStatus: "unverified"}
	view, trustErr := s.cfg.Retained.Load(ctx, tenant)
	opts := retainedStreamOptions(view, trustErr)
	var (
		summary ledger.HistorySummary
		e       error
	)
	if ss, ok := s.cfg.Store.(streamingStore); ok {
		summary, e = ss.StreamVerify(ctx, tenant, opts)
	} else {
		var events []ledger.Event
		events, e = s.cfg.Store.(boundedRecords).ReaderSnapshot(ctx, tenant, 10000, 16<<20)
		if e == nil {
			summary, e = ledger.SummarizeEvents(tenant, events, opts)
		}
	}
	if e != nil {
		if errors.Is(e, ledger.ErrIntegrity) {
			if trustErr == nil {
				cp := view.Accepted.State.Checkpoint
				st.Checkpoint = &cp
			}
			st.CheckpointStatus = "invalid"
			st.Verification.ErrorMessage = "Retained trust does not satisfy history and freshness policy"
			return st, nil
		}
		return st, e
	}
	st.RecordCount = int(summary.VerifiedCount())
	st.UnanchoredCount = summary.VerifiedCount()
	st.HeadHash = summary.HeadHash()
	if trustErr != nil {
		st.Verification.ErrorMessage = "Required retained trust is unavailable or invalid"
		return st, nil
	}
	cp := view.Accepted.State.Checkpoint
	st.Checkpoint = &cp
	policy := view.Policy
	policy.Now = time.Now().UTC()
	if e = publication.ValidateHistorySummary(view.Accepted, summary, policy, true); e == nil && view.Confirm != nil {
		e = view.Confirm()
	}
	if e != nil {
		st.CheckpointStatus = "invalid"
		if policy.MaxAge > 0 && policy.Now.Sub(cp.IssuedAt) > policy.MaxAge {
			st.CheckpointStatus = "stale"
		}
		st.Verification.ErrorMessage = "Retained trust does not satisfy history and freshness policy"
		return st, nil
	}
	st.UnanchoredCount = summary.VerifiedCount() - cp.RecordCount
	st.CheckpointStatus = "retained"
	st.CustodyStatus = publication.CustodyStatus
	st.Verification = verification{Valid: true, VerifiedCount: int(summary.VerifiedCount())}
	return st, nil
}

func (s *Server) retainedStreamCheck(ctx context.Context, tenant string, input ledger.Input) (ledger.StreamOptions, func(ledger.HistorySummary) error, error) {
	view, e := s.cfg.Retained.Load(ctx, tenant)
	if e != nil {
		return ledger.StreamOptions{}, nil, publication.ErrTrust
	}
	opts := retainedStreamOptions(view, nil)
	opts.MatchEventID = input.ID
	check := func(summary ledger.HistorySummary) error {
		if !summary.IsSealed() || summary.TenantID() != tenant || summary.MatchEventID() != input.ID {
			return fmt.Errorf("%w: unsealed or mismatched stream summary", ledger.ErrIntegrity)
		}
		if summary.VerifiedCount() > ledger.DefaultStreamMaxEvents || summary.TotalBytes() > ledger.DefaultStreamMaxBytes {
			return fmt.Errorf("%w: bounded history exceeded", ledger.ErrIntegrity)
		}
		// The newly committed head must remain signable by the same bounded reader.
		// Idempotent retries at capacity are still allowed and checked by the store.
		if _, exists := summary.MatchedEvent(); !exists {
			needed := int64(len(tenant) + len(input.ID) + len(input.Actor) + len(input.Action) + len(input.Resource) + len(input.Data) + 46 + 128)
			if summary.VerifiedCount() >= ledger.DefaultStreamMaxEvents || needed > ledger.DefaultStreamMaxBytes-summary.TotalBytes() {
				return ledger.ErrSnapshotLimit
			}
		}
		policy := view.Policy
		policy.Now = time.Now().UTC()
		if publication.ValidateHistorySummary(view.Accepted, summary, policy, true) != nil {
			return fmt.Errorf("%w: required retained trust mismatch", ledger.ErrIntegrity)
		}
		if view.Confirm != nil && view.Confirm() != nil {
			return fmt.Errorf("%w: observed trust rollback", ledger.ErrIntegrity)
		}
		return nil
	}
	return opts, check, nil
}

func (s *Server) retainedSnapshot(ctx context.Context, tenant string) (status, []ledger.Event, error) {
	st := status{TenantID: tenant, Mode: "postgresql", TrustMode: "retained_manifest", CheckpointStatus: "unavailable", CustodyStatus: "unverified"}
	view, trustErr := s.cfg.Retained.Load(ctx, tenant)
	events, e := s.cfg.Store.(boundedRecords).ReaderSnapshot(ctx, tenant, 10000, 16<<20)
	if e != nil {
		return st, nil, e
	}
	st.RecordCount = len(events)
	st.UnanchoredCount = int64(len(events))
	if len(events) > 0 {
		st.HeadHash = events[len(events)-1].HashChain
	}
	if trustErr != nil {
		st.Verification.ErrorMessage = "Required retained trust is unavailable or invalid"
		return st, events, nil
	}
	cp := view.Accepted.State.Checkpoint
	st.Checkpoint = &cp
	policy := view.Policy
	policy.Now = time.Now().UTC()
	if e = publication.ValidateHistory(view.Accepted, events, policy, true); e == nil && view.Confirm != nil {
		e = view.Confirm()
	}
	if e != nil {
		st.CheckpointStatus = "invalid"
		if policy.MaxAge > 0 && policy.Now.Sub(cp.IssuedAt) > policy.MaxAge {
			st.CheckpointStatus = "stale"
		}
		st.Verification.ErrorMessage = "Retained trust does not satisfy history and freshness policy"
		return st, events, nil
	}
	st.UnanchoredCount = int64(len(events)) - cp.RecordCount
	st.CheckpointStatus = "retained"
	st.CustodyStatus = publication.CustodyStatus
	st.Verification = verification{Valid: true, VerifiedCount: len(events)}
	return st, events, nil
}
func (s *Server) retainedCheck(ctx context.Context, tenant string, input ledger.Input) (func([]ledger.Event) error, error) {
	view, e := s.cfg.Retained.Load(ctx, tenant)
	if e != nil {
		return nil, publication.ErrTrust
	}
	return func(events []ledger.Event) error {
		if len(events) > 10000 {
			return fmt.Errorf("%w: bounded history exceeded", ledger.ErrIntegrity)
		}
		budget := 16 << 20
		for _, event := range events {
			n := len(event.TenantID) + len(event.ID) + len(event.Actor) + len(event.Action) + len(event.Resource) + len(event.Data) + len(event.HashChain) + 128
			if n > budget {
				return ledger.ErrIntegrity
			}
			budget -= n
		}
		exists := false
		for _, event := range events {
			if event.ID == input.ID {
				exists = true
				break
			}
		}
		// The newly committed head must remain signable by the same bounded reader.
		// Idempotent retries at capacity are still allowed and checked by the store.
		if !exists {
			needed := len(tenant) + len(input.ID) + len(input.Actor) + len(input.Action) + len(input.Resource) + len(input.Data) + 46 + 128
			if len(events) >= 10000 || needed > budget {
				return ledger.ErrSnapshotLimit
			}
		}
		policy := view.Policy
		policy.Now = time.Now().UTC()
		if publication.ValidateHistory(view.Accepted, events, policy, true) != nil {
			return fmt.Errorf("%w: required retained trust mismatch", ledger.ErrIntegrity)
		}
		if view.Confirm != nil && view.Confirm() != nil {
			return fmt.Errorf("%w: observed trust rollback", ledger.ErrIntegrity)
		}
		return nil
	}, nil
}
func (s *Server) retainedBundle(ctx context.Context, tenant string, events []ledger.Event) (publication.Bundle, error) {
	view, e := s.cfg.Retained.Load(ctx, tenant)
	if e != nil {
		return publication.Bundle{}, publication.ErrTrust
	}
	policy := view.Policy
	policy.Now = time.Now().UTC()
	if publication.ValidateHistory(view.Accepted, events, policy, true) != nil {
		return publication.Bundle{}, publication.ErrTrust
	}
	if view.Confirm != nil && view.Confirm() != nil {
		return publication.Bundle{}, publication.ErrTrust
	}
	count := view.Accepted.State.Checkpoint.RecordCount
	if count < 0 || count > int64(len(events)) {
		return publication.Bundle{}, publication.ErrTrust
	}
	prefix := events[:count]
	if prefix == nil {
		prefix = []ledger.Event{}
	}
	return publication.Bundle{Format: publication.BundleFormat, TenantID: tenant, Events: prefix, Accepted: view.Accepted}, nil
}
