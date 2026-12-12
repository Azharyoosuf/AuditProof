package financeevidence

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

type eventKey struct{ kind, id string }
type sequencedReview struct {
	review   finance.Review
	raw      []byte
	sequence int64
}
type sequencedApproval struct {
	approval finance.Approval
	sequence int64
}

// Verify authenticates a historical retained prefix with caller-selected trust
// and recomputes only the selected run. Other review/approval manifests establish
// that selected history was not omitted; their financial dependencies are not
// supplied or claimed recomputed. Offline verification cannot establish latest.
func Verify(ctx context.Context, b Bundle, tenant, runID string, keyring truststate.Keyring, minCycle int64) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if tenant == "" || runID == "" || minCycle < 0 || b.TenantID != tenant || b.RunID != runID {
		return Result{}, ErrInvalid
	}
	if _, e := Encode(b); e != nil {
		return Result{}, e
	}
	if publication.VerifyBundle(b.Evidence, tenant, keyring, minCycle) != nil {
		return Result{}, ErrInvalid
	}
	events := map[eventKey]ledger.Event{}
	reviewCount, approvalCount := 0, 0
	for _, event := range b.Evidence.Events {
		if e := ctx.Err(); e != nil {
			return Result{}, e
		}
		kind := strings.TrimSuffix(strings.TrimPrefix(event.Action, "finance."), ".accepted")
		switch event.Action {
		case "finance.source.accepted", "finance.run.accepted", "finance.review.accepted", "finance.approval.accepted":
		default:
			continue
		}
		k := eventKey{kind, event.Resource}
		if _, ok := events[k]; ok {
			return Result{}, ErrInvalid
		}
		events[k] = event
		if kind == "review" {
			reviewCount++
		}
		if kind == "approval" {
			approvalCount++
		}
	}
	if len(b.Reviews) != reviewCount || len(b.Approvals) != approvalCount {
		return Result{}, ErrInvalid
	}
	bind := func(kind, id, principal string, manifest []byte) (int64, error) {
		event, ok := events[eventKey{kind, id}]
		if !ok {
			return 0, ErrInvalid
		}
		expected, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": kind, "id": id, "principal_id": principal, "manifest_sha256": finance.Digest(manifest)})
		if event.TenantID != tenant || event.Actor != principal || !bytes.Equal(event.Data, expected) {
			return 0, ErrInvalid
		}
		return event.Sequence, nil
	}
	doc, e := finance.Decode(b.Run)
	if e != nil || doc.Run == nil || doc.TenantID != tenant || doc.ID != runID {
		return Result{}, ErrInvalid
	}
	run := *doc.Run
	runSequence, e := bind("run", run.ID, run.PrincipalID, b.Run)
	if e != nil {
		return Result{}, e
	}
	selected := [2]finance.Source{}
	for n, p := range b.Sources {
		if e := ctx.Err(); e != nil {
			return Result{}, e
		}
		d, e := finance.Decode(p.Manifest)
		if e != nil || d.Source == nil || d.TenantID != tenant {
			return Result{}, ErrInvalid
		}
		wantKind, wantID, wantSHA := "invoice", run.InvoiceSourceID, run.InvoiceManifestSHA256
		if n == 1 {
			wantKind, wantID, wantSHA = "payment", run.PaymentSourceID, run.PaymentManifestSHA256
		}
		if d.Source.SourceType != wantKind || d.ID != wantID || finance.Digest(p.Manifest) != wantSHA {
			return Result{}, ErrInvalid
		}
		sequence, e := bind("source", d.ID, d.PrincipalID, p.Manifest)
		if e != nil || sequence >= runSequence {
			return Result{}, ErrInvalid
		}
		parsed := finance.ParseCSV(wantKind, p.Original)
		if !parsed.Valid || parsed.ParserVersion != d.Source.ParserVersion || parsed.OriginalSHA256 != d.Source.OriginalSHA256 || !reflect.DeepEqual(parsed.Rows, d.Source.Rows) {
			return Result{}, ErrInvalid
		}
		selected[n] = *d.Source
	}
	result := Result{Scope: "selected_run_historical", Run: run, Sources: []finance.Source{selected[0], selected[1]}, Reviews: []finance.Review{}}
	result.Summary, e = finance.Summarize(run, selected[0], selected[1])
	if e != nil {
		return Result{}, ErrInvalid
	}
	targets, e := finance.ReviewTargets(run, selected[0], selected[1])
	if e != nil {
		return Result{}, ErrInvalid
	}
	result.ExceptionCount = len(targets)
	reviews := []sequencedReview{}
	seen := map[string]bool{}
	lastSequence := int64(0)
	for _, raw := range b.Reviews {
		if e := ctx.Err(); e != nil {
			return Result{}, e
		}
		d, e := finance.Decode(raw)
		if e != nil || d.Review == nil || d.TenantID != tenant || seen[d.ID] {
			return Result{}, ErrInvalid
		}
		seen[d.ID] = true
		sequence, e := bind("review", d.ID, d.PrincipalID, raw)
		if e != nil || sequence <= lastSequence {
			return Result{}, ErrInvalid
		}
		lastSequence = sequence
		if d.Review.RunID == runID {
			if sequence <= runSequence {
				return Result{}, ErrInvalid
			}
			reviews = append(reviews, sequencedReview{*d.Review, raw, sequence})
		}
	}
	if e = validateReviews(reviews, targets); e != nil {
		return Result{}, e
	}
	for _, r := range reviews {
		result.Reviews = append(result.Reviews, r.review)
		result.ReviewHeadSHA256 = finance.Digest(r.raw)
	}
	proposals, dispositions := indexReviews(result.Reviews)
	for _, t := range targets {
		p := proposals[t]
		d, ok := dispositions[p.ID]
		if !ok || d.Decision == "needs_information" || d.Decision == "disputed" {
			result.UnresolvedCount++
		}
	}
	approvals := []sequencedApproval{}
	seen = map[string]bool{}
	lastSequence = 0
	for _, raw := range b.Approvals {
		if e := ctx.Err(); e != nil {
			return Result{}, e
		}
		a, e := finance.DecodeApproval(raw)
		if e != nil || a.TenantID != tenant || seen[a.ID] {
			return Result{}, ErrInvalid
		}
		seen[a.ID] = true
		sequence, e := bind("approval", a.ID, a.PrincipalID, raw)
		if e != nil || sequence <= lastSequence {
			return Result{}, ErrInvalid
		}
		lastSequence = sequence
		if a.RunID == runID {
			if sequence <= runSequence {
				return Result{}, ErrInvalid
			}
			approvals = append(approvals, sequencedApproval{a, sequence})
		}
	}
	for _, item := range approvals {
		if e := ctx.Err(); e != nil {
			return Result{}, e
		}
		prefix := []finance.Review{}
		head := ""
		for _, r := range reviews {
			if r.sequence < item.sequence {
				prefix = append(prefix, r.review)
				head = finance.Digest(r.raw)
			}
		}
		a := item.approval
		if a.RunSHA256 != finance.Digest(b.Run) || a.ReviewHeadSHA256 != head || a.PrincipalID == run.PrincipalID || a.PrincipalID == selected[0].PrincipalID || a.PrincipalID == selected[1].PrincipalID {
			return Result{}, ErrInvalid
		}
		p, d := indexReviews(prefix)
		expected := []finance.ApprovalEntry{}
		for _, target := range targets {
			proposal, ok := p[target]
			if !ok || proposal.PrincipalID == a.PrincipalID {
				return Result{}, ErrInvalid
			}
			disposition, ok := d[proposal.ID]
			if !ok {
				return Result{}, ErrInvalid
			}
			expected = append(expected, finance.ApprovalEntry{SourceType: target.SourceType, Ordinal: target.Ordinal, ProposalID: proposal.ID, ProposalPrincipalID: proposal.PrincipalID, DispositionID: disposition.ID, DispositionPrincipalID: disposition.PrincipalID, Decision: disposition.Decision})
		}
		if !reflect.DeepEqual(expected, a.Entries) {
			return Result{}, ErrInvalid
		}
		copy := a
		result.Approval = &copy
	}
	result.Approved = result.Approval != nil && result.Approval.ReviewHeadSHA256 == result.ReviewHeadSHA256
	return result, nil
}
func indexReviews(reviews []finance.Review) (map[finance.ReviewTarget]finance.Review, map[string]finance.Review) {
	p := map[finance.ReviewTarget]finance.Review{}
	d := map[string]finance.Review{}
	for _, r := range reviews {
		if r.Kind == "proposal" {
			p[finance.ReviewTarget{SourceType: r.SourceType, Ordinal: r.Ordinal}] = r
		}
		if r.Kind == "disposition" {
			d[r.ProposalID] = r
		}
	}
	return p, d
}
func validateReviews(records []sequencedReview, targets []finance.ReviewTarget) error {
	allowed := map[finance.ReviewTarget]bool{}
	for _, t := range targets {
		allowed[t] = true
	}
	proposals := map[finance.ReviewTarget]string{}
	previous := ""
	for _, r := range records {
		v := r.review
		if v.PreviousSHA256 != previous {
			return ErrInvalid
		}
		target := finance.ReviewTarget{SourceType: v.SourceType, Ordinal: v.Ordinal}
		if v.Kind == "note" && v.SourceType == "" && v.Ordinal == 0 {
		} else if !allowed[target] {
			return ErrInvalid
		}
		if v.Kind == "proposal" {
			proposals[target] = v.ID
		}
		if v.Kind == "disposition" && proposals[target] != v.ProposalID {
			return ErrInvalid
		}
		previous = finance.Digest(r.raw)
	}
	return nil
}
