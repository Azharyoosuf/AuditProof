package ledger

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var ErrSeparation = errors.New("independent approval principal required")
var ErrReviewIncomplete = errors.New("review dispositions incomplete")

type RunCommand struct{ RequestID, InvoiceSourceID, PaymentSourceID, InvoiceFrom, InvoiceTo, PaymentsBefore string }
type ReviewCommand struct {
	RequestID, ExpectedReviewSHA256, Kind, ProposalID, SourceType string
	Ordinal                                                       int
	Decision, Reason                                              string
}
type ApprovalCommand struct{ RequestID, ExpectedReviewSHA256, Reason string }
type RunState struct {
	Run              finance.Run            `json:"run"`
	ManifestSHA256   string                 `json:"manifest_sha256"`
	Summary          finance.Summary        `json:"summary"`
	Reviews          []finance.Review       `json:"reviews"`
	ReviewHeadSHA256 string                 `json:"review_head_sha256"`
	Approval         *finance.Approval      `json:"approval,omitempty"`
	Approved         bool                   `json:"approved"`
	ReviewTargets    []finance.ReviewTarget `json:"review_targets"`
	ExceptionCount   int                    `json:"exception_count"`
	UnresolvedCount  int                    `json:"unresolved_count"`
}

func (s *Store) beginReconciliation(ctx context.Context, tenant, principal string, check func([]Event) error) (pgx.Tx, []Event, error) {
	if check == nil || ValidateTenant(tenant) != nil || !validText(principal, 128) {
		return nil, nil, ErrInvalidInput
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, nil, err
	}
	fail := func(e error) (pgx.Tx, []Event, error) {
		_ = tx.Rollback(context.WithoutCancel(ctx))
		return nil, nil, e
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, auditproof.AdvisoryLockKey("auditproof.events", tenant)); err != nil {
		return fail(err)
	}
	events, err := checkedImportHistory(ctx, tx, tenant, check)
	if err != nil {
		return fail(err)
	}
	if err = financeParentCoverage(ctx, tx, tenant, events); err != nil {
		return fail(err)
	}
	return tx, events, nil
}
func finishReconciliation(ctx context.Context, tx pgx.Tx, tenant string, check func([]Event) error) error {
	if _, err := checkedImportHistory(ctx, tx, tenant, check); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func reconciliationID(ctx context.Context, tx pgx.Tx) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT uuidv7()::text`).Scan(&id)
	return id, err
}
func reconciliationSource(ctx context.Context, tx pgx.Tx, tenant, id string, events []Event) (finance.Source, error) {
	in, d, _, err := verifyFinanceRecord(ctx, tx, tenant, "source", id, events)
	if errors.Is(err, pgx.ErrNoRows) {
		return finance.Source{}, ErrImportNotFound
	}
	if err != nil {
		return finance.Source{}, err
	}
	p := finance.ParseCSV(d.Source.SourceType, in.Original)
	if !p.Valid || p.ParserVersion != d.Source.ParserVersion || p.OriginalSHA256 != d.Source.OriginalSHA256 || !reflect.DeepEqual(p.Rows, d.Source.Rows) {
		return finance.Source{}, ErrIntegrity
	}
	return *d.Source, nil
}
func runSources(ctx context.Context, tx pgx.Tx, tenant string, r finance.Run, events []Event) (finance.Source, finance.Source, error) {
	inv, err := reconciliationSource(ctx, tx, tenant, r.InvoiceSourceID, events)
	if err != nil {
		return inv, finance.Source{}, err
	}
	pay, err := reconciliationSource(ctx, tx, tenant, r.PaymentSourceID, events)
	return inv, pay, err
}
func (s *Store) CreateRunChecked(ctx context.Context, tenant, principal string, in RunCommand, check func([]Event) error) (FinanceResult, error) {
	if check == nil || !validText(in.RequestID, 128) {
		return FinanceResult{}, ErrInvalidInput
	}
	tx, events, err := s.beginReconciliation(ctx, tenant, principal, check)
	if err != nil {
		return FinanceResult{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	id, err := reconciliationID(ctx, tx)
	if err != nil {
		return FinanceResult{}, err
	}
	inv, err := reconciliationSource(ctx, tx, tenant, in.InvoiceSourceID, events)
	if err != nil {
		return FinanceResult{}, err
	}
	pay, err := reconciliationSource(ctx, tx, tenant, in.PaymentSourceID, events)
	if err != nil {
		return FinanceResult{}, err
	}
	ib, _ := finance.EncodeSource(inv)
	pb, _ := finance.EncodeSource(pay)
	run, err := finance.Reconcile(finance.Run{Format: finance.RunFormat, TenantID: tenant, ID: id, PrincipalID: principal, InvoiceSourceID: in.InvoiceSourceID, PaymentSourceID: in.PaymentSourceID, InvoiceManifestSHA256: finance.Digest(ib), PaymentManifestSHA256: finance.Digest(pb), InvoiceFrom: in.InvoiceFrom, InvoiceTo: in.InvoiceTo, PaymentsBefore: in.PaymentsBefore, RuleVersion: "invoice-payment-v1"}, inv, pay)
	if err != nil {
		return FinanceResult{}, fmt.Errorf("%w: reconciliation: %v", ErrInvalidInput, err)
	}
	manifest, err := finance.EncodeRun(run)
	if err != nil {
		return FinanceResult{}, ErrInvalidInput
	}
	input := FinanceInput{RequestID: in.RequestID, Manifest: manifest, Original: []byte{}}
	doc, err := financeDocument(tenant, input)
	if err != nil {
		return FinanceResult{}, err
	}
	out, err := s.acceptFinanceInTx(ctx, tx, tenant, input, doc, func([]Event) error { return nil })
	if err != nil {
		return out, err
	}
	if out.Event.ID != reconciliationEventID("run", in.RequestID) {
		return FinanceResult{}, ErrIntegrity
	}
	if err = finishReconciliation(ctx, tx, tenant, check); err != nil {
		return FinanceResult{}, err
	}
	return out, nil
}

type runDetails struct {
	state              RunState
	invoices, payments finance.Source
	targets            []finance.ReviewTarget
}

func readRunDetails(ctx context.Context, tx pgx.Tx, tenant, id string, events []Event) (runDetails, error) {
	var out runDetails
	in, d, _, err := verifyFinanceRecord(ctx, tx, tenant, "run", id, events)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrImportNotFound
	}
	if err != nil {
		return out, err
	}
	out.state.Run = *d.Run
	out.state.ManifestSHA256 = finance.Digest(in.Manifest)
	out.invoices, out.payments, err = runSources(ctx, tx, tenant, *d.Run, events)
	if err != nil {
		return out, err
	}
	out.state.Summary, err = finance.Summarize(*d.Run, out.invoices, out.payments)
	if err != nil {
		return out, ErrIntegrity
	}
	out.targets, err = finance.ReviewTargets(*d.Run, out.invoices, out.payments)
	if err != nil {
		return out, ErrIntegrity
	}
	if err = verifyFinanceReviewHistory(ctx, tx, tenant, id, events); err != nil {
		return out, err
	}
	rows, err := tx.Query(ctx, `SELECT manifest FROM auditproof.finance_reviews WHERE tenant_id=$1 AND run_id::text=$2 ORDER BY version LIMIT 10001`, tenant, id)
	if err != nil {
		return out, err
	}
	out.state.Reviews = []finance.Review{}
	budget := 16 << 20
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			rows.Close()
			return out, ErrIntegrity
		}
		if consumeFinancePayload(&budget, len(out.state.Reviews), len(raw)) != nil {
			rows.Close()
			return out, ErrSnapshotLimit
		}
		review, e := finance.Decode(raw)
		if e != nil || review.Review == nil {
			rows.Close()
			return out, ErrIntegrity
		}
		out.state.Reviews = append(out.state.Reviews, *review.Review)
		out.state.ReviewHeadSHA256 = finance.Digest(raw)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	out.state.ReviewTargets = out.targets
	out.state.ExceptionCount = len(out.targets)
	proposals, dispositions := indexReviews(out.state.Reviews)
	for _, target := range out.targets {
		p := proposals[target]
		var disposition *finance.Review
		if p != nil {
			disposition = dispositions[p.ID]
		}
		if disposition == nil || disposition.Decision == "needs_information" || disposition.Decision == "disputed" {
			out.state.UnresolvedCount++
		}
	}
	return out, nil
}
func (s *Store) ReadRunChecked(ctx context.Context, tenant, id string, check func([]Event) error) (RunState, error) {
	tx, events, err := s.beginReconciliation(ctx, tenant, "read-run", check)
	if err != nil {
		return RunState{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	out, err := readRunDetails(ctx, tx, tenant, id, events)
	if err != nil {
		return RunState{}, err
	}
	approvals, err := readApprovals(ctx, tx, tenant, id, events, out)
	if err != nil {
		return RunState{}, err
	}
	if len(approvals) > 0 {
		out.state.Approval = &approvals[len(approvals)-1]
		out.state.Approved = out.state.Approval.ReviewHeadSHA256 == out.state.ReviewHeadSHA256
	}
	if err = finishReconciliation(ctx, tx, tenant, check); err != nil {
		return RunState{}, err
	}
	return out.state, nil
}
func hasReviewTarget(targets []finance.ReviewTarget, typ string, ordinal int) bool {
	for _, t := range targets {
		if t.SourceType == typ && t.Ordinal == ordinal {
			return true
		}
	}
	return false
}
func latestProposal(reviews []finance.Review, typ string, ordinal int) *finance.Review {
	for i := len(reviews) - 1; i >= 0; i-- {
		r := reviews[i]
		if r.Kind == "proposal" && r.SourceType == typ && r.Ordinal == ordinal {
			return &r
		}
	}
	return nil
}
func (s *Store) ReviewRunChecked(ctx context.Context, tenant, principal, runID string, in ReviewCommand, check func([]Event) error) (FinanceResult, error) {
	if check == nil || !validText(in.RequestID, 128) {
		return FinanceResult{}, ErrInvalidInput
	}
	tx, events, err := s.beginReconciliation(ctx, tenant, principal, check)
	if err != nil {
		return FinanceResult{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	details, err := readRunDetails(ctx, tx, tenant, runID, events)
	if err != nil {
		return FinanceResult{}, err
	}
	id, err := reconciliationID(ctx, tx)
	if err != nil {
		return FinanceResult{}, err
	}
	review := finance.Review{Format: finance.ReviewFormat, TenantID: tenant, ID: id, PrincipalID: principal, RunID: runID, PreviousSHA256: in.ExpectedReviewSHA256, Kind: in.Kind, ProposalID: in.ProposalID, SourceType: in.SourceType, Ordinal: in.Ordinal, Decision: in.Decision, Reason: in.Reason}
	manifest, err := finance.EncodeReview(review)
	if err != nil {
		return FinanceResult{}, ErrInvalidInput
	}
	var retry bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM auditproof.finance_commands WHERE tenant_id=$1 AND kind='review' AND request_id=$2)`, tenant, in.RequestID).Scan(&retry); err != nil {
		return FinanceResult{}, err
	}
	if !retry {
		if in.ExpectedReviewSHA256 != details.state.ReviewHeadSHA256 {
			return FinanceResult{}, ErrConflict
		}
		if len(details.state.Reviews) >= 10000 {
			return FinanceResult{}, ErrSnapshotLimit
		}
		if in.Kind == "note" {
			if in.SourceType != "" && !hasReviewTarget(details.targets, in.SourceType, in.Ordinal) {
				return FinanceResult{}, ErrInvalidInput
			}
		} else if !hasReviewTarget(details.targets, in.SourceType, in.Ordinal) {
			return FinanceResult{}, ErrInvalidInput
		}
		if in.Kind == "disposition" {
			proposal := latestProposal(details.state.Reviews, in.SourceType, in.Ordinal)
			if proposal == nil || proposal.ID != in.ProposalID {
				return FinanceResult{}, ErrConflict
			}
		}
	}
	input := FinanceInput{RequestID: in.RequestID, Manifest: manifest, Original: []byte{}}
	doc, err := financeDocument(tenant, input)
	if err != nil {
		return FinanceResult{}, err
	}
	result, err := s.acceptFinanceInTx(ctx, tx, tenant, input, doc, func([]Event) error { return nil })
	if err != nil {
		return result, err
	}
	if result.Event.ID != reconciliationEventID("review", in.RequestID) {
		return FinanceResult{}, ErrIntegrity
	}
	postEvents, err := readEvents(ctx, tx, tenant, 0, 0)
	if err != nil {
		return FinanceResult{}, err
	}
	if _, err = readRunDetails(ctx, tx, tenant, runID, postEvents); err != nil {
		return FinanceResult{}, err
	}
	if err = finishReconciliation(ctx, tx, tenant, check); err != nil {
		return FinanceResult{}, err
	}
	return result, nil
}

func indexReviews(reviews []finance.Review) (map[finance.ReviewTarget]*finance.Review, map[string]*finance.Review) {
	proposals := map[finance.ReviewTarget]*finance.Review{}
	dispositions := map[string]*finance.Review{}
	for i := range reviews {
		r := &reviews[i]
		if r.Kind == "proposal" {
			proposals[finance.ReviewTarget{SourceType: r.SourceType, Ordinal: r.Ordinal}] = r
		}
		if r.Kind == "disposition" {
			dispositions[r.ProposalID] = r
		}
	}
	return proposals, dispositions
}

func completeApproval(details runDetails, tenant, principal, id, reason string) (finance.Approval, error) {
	a := finance.Approval{Format: finance.ApprovalFormat, TenantID: tenant, ID: id, PrincipalID: principal, RunID: details.state.Run.ID, RunSHA256: details.state.ManifestSHA256, ReviewHeadSHA256: details.state.ReviewHeadSHA256, Reason: reason, Entries: []finance.ApprovalEntry{}}
	if principal == details.state.Run.PrincipalID || principal == details.invoices.PrincipalID || principal == details.payments.PrincipalID {
		return a, ErrSeparation
	}
	proposals, dispositions := indexReviews(details.state.Reviews)
	for _, target := range details.targets {
		p := proposals[finance.ReviewTarget{SourceType: target.SourceType, Ordinal: target.Ordinal}]
		if p == nil {
			return a, ErrReviewIncomplete
		}
		disposition := dispositions[p.ID]
		if disposition == nil {
			return a, ErrReviewIncomplete
		}
		if principal == p.PrincipalID {
			return a, ErrSeparation
		}
		a.Entries = append(a.Entries, finance.ApprovalEntry{SourceType: target.SourceType, Ordinal: target.Ordinal, ProposalID: p.ID, ProposalPrincipalID: p.PrincipalID, DispositionID: disposition.ID, DispositionPrincipalID: disposition.PrincipalID, Decision: disposition.Decision})
	}
	if _, err := finance.EncodeApproval(a); err != nil {
		return a, ErrInvalidInput
	}
	return a, nil
}
func approvalDigest(a finance.Approval) [32]byte {
	a.ID = ""
	b, _ := json.Marshal(a)
	return sha256.Sum256(append([]byte("auditproof-finance-approval-request-v1\x00"), b...))
}
func approvalError(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		if pe.Code == "AP106" {
			return ErrSeparation
		}
		if pe.Code == "AP107" {
			return ErrReviewIncomplete
		}
	}
	return financeError(err)
}
func readApprovals(ctx context.Context, tx pgx.Tx, tenant, runID string, events []Event, details runDetails) ([]finance.Approval, error) {
	rows, err := tx.Query(ctx, `SELECT manifest,manifest_sha256,event_sequence,review_head_sha256 FROM auditproof.finance_approvals WHERE tenant_id=$1 AND run_id::text=$2 ORDER BY event_sequence LIMIT 10001`, tenant, runID)
	if err != nil {
		return nil, err
	}
	type record struct {
		raw          []byte
		digest, head string
		seq          int64
	}
	records := []record{}
	budget := 16 << 20
	for rows.Next() {
		var r record
		if err = rows.Scan(&r.raw, &r.digest, &r.seq, &r.head); err != nil {
			rows.Close()
			return nil, ErrIntegrity
		}
		if consumeFinancePayload(&budget, len(records), len(r.raw)) != nil {
			rows.Close()
			return nil, ErrSnapshotLimit
		}
		records = append(records, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []finance.Approval{}
	reviewSequences := map[string]int64{}
	for _, e := range events {
		if e.Action == "finance.review.accepted" {
			reviewSequences[e.Resource] = e.Sequence
		}
	}
	for _, r := range records {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		a, e := finance.DecodeApproval(r.raw)
		if e != nil || a.TenantID != tenant || a.RunID != runID || a.ReviewHeadSHA256 != r.head || finance.Digest(r.raw) != r.digest || r.seq < 1 || r.seq > int64(len(events)) {
			return nil, ErrIntegrity
		}
		event := events[r.seq-1]
		expected, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": "approval", "id": a.ID, "principal_id": a.PrincipalID, "manifest_sha256": r.digest})
		if event.Action != "finance.approval.accepted" || event.Actor != a.PrincipalID || event.Resource != a.ID || !bytes.Equal(event.Data, expected) {
			return nil, ErrIntegrity
		}
		historic := details
		historic.state.Reviews = []finance.Review{}
		historic.state.ReviewHeadSHA256 = ""
		for _, review := range details.state.Reviews {
			seq := reviewSequences[review.ID]
			if seq < 1 {
				return nil, ErrIntegrity
			}
			if seq < r.seq {
				historic.state.Reviews = append(historic.state.Reviews, review)
				b, _ := finance.EncodeReview(review)
				historic.state.ReviewHeadSHA256 = finance.Digest(b)
			}
		}
		expectedApproval, e := completeApproval(historic, tenant, a.PrincipalID, a.ID, a.Reason)
		if e != nil {
			return nil, ErrIntegrity
		}
		canonical, e := finance.EncodeApproval(expectedApproval)
		if e != nil || !bytes.Equal(canonical, r.raw) {
			return nil, ErrIntegrity
		}
		out = append(out, a)
	}
	return out, nil
}
func (s *Store) ApproveRunChecked(ctx context.Context, tenant, principal, runID string, in ApprovalCommand, check func([]Event) error) (FinanceResult, error) {
	if check == nil || !validText(in.RequestID, 128) {
		return FinanceResult{}, ErrInvalidInput
	}
	tx, events, err := s.beginReconciliation(ctx, tenant, principal, check)
	if err != nil {
		return FinanceResult{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	details, err := readRunDetails(ctx, tx, tenant, runID, events)
	if err != nil {
		return FinanceResult{}, err
	}
	approvals, err := readApprovals(ctx, tx, tenant, runID, events, details)
	if err != nil {
		return FinanceResult{}, err
	}
	var previousID string
	err = tx.QueryRow(ctx, `SELECT approval_id::text FROM auditproof.finance_approval_commands WHERE tenant_id=$1 AND request_id=$2`, tenant, in.RequestID).Scan(&previousID)
	var approval finance.Approval
	if err == nil {
		found := false
		for _, a := range approvals {
			if a.ID == previousID {
				approval = a
				found = true
				break
			}
		}
		if !found {
			return FinanceResult{}, ErrConflict
		}
		if approval.PrincipalID != principal || approval.RunID != runID || approval.ReviewHeadSHA256 != in.ExpectedReviewSHA256 || approval.Reason != in.Reason {
			return FinanceResult{}, ErrConflict
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return FinanceResult{}, err
	} else {
		if in.ExpectedReviewSHA256 != details.state.ReviewHeadSHA256 {
			return FinanceResult{}, ErrConflict
		}
		id, e := reconciliationID(ctx, tx)
		if e != nil {
			return FinanceResult{}, e
		}
		approval, err = completeApproval(details, tenant, principal, id, in.Reason)
		if err != nil {
			return FinanceResult{}, err
		}
	}
	manifest, err := finance.EncodeApproval(approval)
	if err != nil {
		return FinanceResult{}, ErrInvalidInput
	}
	seq := int64(len(events)) + 1
	previous := auditproof.GenesisHash
	if len(events) > 0 {
		previous = events[len(events)-1].HashChain
	}
	sum := sha256.Sum256([]byte(in.RequestID))
	data, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": "approval", "id": approval.ID, "principal_id": principal, "manifest_sha256": finance.Digest(manifest)})
	event := Event{TenantID: tenant, Sequence: seq, ID: "finance:approval:" + hex.EncodeToString(sum[:]), Actor: principal, Action: "finance.approval.accepted", Resource: approval.ID, OccurredAt: auditproof.NormalizeTimestampUTC(time.Now()), Data: data}
	event.HashChain = auditproof.ComputeHashV2(Domain(tenant), previous, event.Record().Fields...)
	digest := approvalDigest(approval)
	result := FinanceResult{}
	var storedSeq int64
	err = tx.QueryRow(ctx, `SELECT resource_id::text,event_sequence,replay FROM auditproof.accept_approval_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, tenant, seq, event.ID, principal, event.Action, approval.ID, event.OccurredAt, string(data), event.HashChain, previous, in.RequestID, digest[:], manifest).Scan(&result.ID, &storedSeq, &result.Replay)
	if err != nil {
		return FinanceResult{}, approvalError(err)
	}
	verified := events
	if !result.Replay {
		if result.ID != approval.ID || storedSeq != seq {
			return FinanceResult{}, ErrIntegrity
		}
		verified = append(verified, event)
	}
	if storedSeq < 1 || storedSeq > int64(len(verified)) {
		return FinanceResult{}, ErrIntegrity
	}
	if err = financeParentCoverage(ctx, tx, tenant, verified); err != nil {
		return FinanceResult{}, err
	}
	result.Event = verified[storedSeq-1]
	if result.ID != approval.ID || result.Event.Resource != approval.ID || result.Event.ID != event.ID {
		return FinanceResult{}, ErrIntegrity
	}
	if _, err = readApprovals(ctx, tx, tenant, runID, verified, details); err != nil {
		return FinanceResult{}, err
	}
	if err = finishReconciliation(ctx, tx, tenant, check); err != nil {
		return FinanceResult{}, err
	}
	return result, nil
}

// Check before appending so accepted review/approval histories remain readable.
func consumeFinancePayload(remaining *int, count, size int) error {
	if count >= 10000 || size > *remaining {
		return ErrSnapshotLimit
	}
	*remaining -= size
	return nil
}

func reconciliationEventID(kind, request string) string {
	sum := sha256.Sum256([]byte(request))
	return "finance:" + kind + ":" + hex.EncodeToString(sum[:])
}
