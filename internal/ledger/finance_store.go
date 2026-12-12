package ledger

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// FinanceInput is an internal service command. Authenticated policy supplies the
// tenant and principal before encoding; these fields are never browser authority.
type FinanceInput struct {
	RequestID          string
	Manifest, Original []byte
}
type FinanceResult struct {
	ID     string
	Event  Event
	Replay bool
}

func financeDocument(tenant string, in FinanceInput) (finance.Document, error) {
	if err := ValidateTenant(tenant); err != nil {
		return finance.Document{}, err
	}
	if !validText(in.RequestID, 128) || len(in.Manifest) > 2097152 || len(in.Original) > 1048576 {
		return finance.Document{}, ErrInvalidInput
	}
	d, err := finance.Decode(in.Manifest)
	if err != nil || d.TenantID != tenant {
		return finance.Document{}, fmt.Errorf("%w: invalid finance manifest", ErrInvalidInput)
	}
	if d.Source != nil {
		if finance.Digest(in.Original) != d.Source.OriginalSHA256 {
			return finance.Document{}, fmt.Errorf("%w: original source digest mismatch", ErrInvalidInput)
		}
	} else if len(in.Original) != 0 {
		return finance.Document{}, ErrInvalidInput
	}
	return d, nil
}

// AcceptFinanceChecked atomically commits immutable finance details, one event
// and publication work. The history callback runs under the tenant lock on an
// isolated verified snapshot, including on retries and source aliases.
func (s *Store) AcceptFinanceChecked(ctx context.Context, tenant string, in FinanceInput, check func([]Event) error) (FinanceResult, error) {
	if check == nil {
		return FinanceResult{}, fmt.Errorf("%w: history check is required", ErrInvalidInput)
	}
	in.Manifest = bytes.Clone(in.Manifest)
	in.Original = append([]byte{}, in.Original...)
	d, err := financeDocument(tenant, in)
	if err != nil {
		return FinanceResult{}, err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return FinanceResult{}, fmt.Errorf("begin finance acceptance: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, auditproof.AdvisoryLockKey("auditproof.events", tenant)); err != nil {
		return FinanceResult{}, err
	}
	result, err := s.acceptFinanceInTx(ctx, tx, tenant, in, d, check)
	if err != nil {
		return FinanceResult{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return FinanceResult{}, fmt.Errorf("commit finance acceptance: %w", err)
	}
	return result, nil
}

// Caller owns the tenant lock and commits the transaction.
func (s *Store) acceptFinanceInTx(ctx context.Context, tx pgx.Tx, tenant string, in FinanceInput, d finance.Document, check func([]Event) error) (FinanceResult, error) {
	events, err := readEvents(ctx, tx, tenant, 0, 0)
	if err != nil {
		return FinanceResult{}, err
	}
	if err = VerifyEvents(tenant, events); err != nil {
		return FinanceResult{}, err
	}
	snapshot := make([]Event, len(events))
	for i, e := range events {
		snapshot[i] = e
		snapshot[i].Data = bytes.Clone(e.Data)
	}
	if err = check(snapshot); err != nil {
		return FinanceResult{}, fmt.Errorf("check trusted history: %w", err)
	}
	// Bind every dependency to the history just verified. Relational digest and
	// projection columns alone are not evidence against privileged DB rewrites.
	if d.Run != nil {
		for _, id := range []string{d.Run.InvoiceSourceID, d.Run.PaymentSourceID} {
			if _, _, _, err = verifyFinanceRecord(ctx, tx, tenant, "source", id, events); err != nil {
				return FinanceResult{}, err
			}
		}
	}
	if d.Review != nil {
		if err = verifyFinanceReviewHistory(ctx, tx, tenant, d.Review.RunID, events); err != nil {
			return FinanceResult{}, err
		}
	}
	seq := int64(1)
	previous := auditproof.GenesisHash
	if len(events) > 0 {
		head := events[len(events)-1]
		seq = head.Sequence
		if seq < int64(^uint64(0)>>1) {
			seq++
		}
		// At sequence exhaustion SQL can still return an existing command;
		// controlled append rejects any genuinely new event.
		previous = head.HashChain
	}
	sum := sha256.Sum256([]byte(in.RequestID))
	data, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": d.Kind, "id": d.ID, "principal_id": d.PrincipalID, "manifest_sha256": finance.Digest(in.Manifest)})
	e := Event{TenantID: tenant, Sequence: seq, ID: "finance:" + d.Kind + ":" + hex.EncodeToString(sum[:]), Actor: d.PrincipalID, Action: "finance." + d.Kind + ".accepted", Resource: d.ID, OccurredAt: auditproof.NormalizeTimestampUTC(time.Now()), Data: data}
	e.HashChain = auditproof.ComputeHashV2(Domain(tenant), previous, e.Record().Fields...)
	requestDigest := finance.RequestDigest(d)
	var result FinanceResult
	var storedSeq int64
	err = tx.QueryRow(ctx, `SELECT resource_id::text,event_sequence,replay FROM auditproof.accept_finance_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, tenant, seq, e.ID, e.Actor, e.Action, e.Resource, e.OccurredAt, string(e.Data), e.HashChain, previous, in.RequestID, requestDigest[:], in.Manifest, in.Original).Scan(&result.ID, &storedSeq, &result.Replay)
	if err != nil {
		return FinanceResult{}, financeError(err)
	}
	verified := events
	if !result.Replay {
		if result.ID != d.ID || storedSeq != e.Sequence {
			return FinanceResult{}, ErrIntegrity
		}
		verified = append(verified, e)
	}
	stored, storedDoc, boundSeq, err := verifyFinanceRecord(ctx, tx, tenant, d.Kind, result.ID, verified)
	if err != nil || boundSeq != storedSeq || storedSeq < 1 || storedSeq > int64(len(verified)) {
		return FinanceResult{}, ErrIntegrity
	}
	// Generated IDs may differ on a retry; a raw-content source alias also
	// retains the original accepting principal, as specified in the contract.
	incoming := d
	if incoming.Source != nil {
		copySource := *incoming.Source
		copySource.ID, copySource.PrincipalID = storedDoc.ID, storedDoc.PrincipalID
		canonical, encodeErr := finance.EncodeSource(copySource)
		if encodeErr != nil || !bytes.Equal(canonical, stored.Manifest) || !bytes.Equal(in.Original, stored.Original) {
			return FinanceResult{}, ErrIntegrity
		}
	} else {
		// RequestDigest excludes only the generated top-level ID.
		if finance.RequestDigest(incoming) != finance.RequestDigest(storedDoc) {
			return FinanceResult{}, ErrIntegrity
		}
	}
	result.Event = verified[storedSeq-1]
	return result, nil
}

func financeError(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "AP001":
			return ErrIntegrity
		case "AP002":
			return ErrBackpressure
		case "AP003", "23505":
			return ErrConflict
		case "AP004":
			return ErrInvalidInput
		}
	}
	return fmt.Errorf("accept finance command: %w", err)
}

// FinanceRecord reads canonical/original bytes in tenant scope and verifies the
// document's digest and event binding. It does not assert independent custody.
func (s *Store) FinanceRecord(ctx context.Context, tenant, kind, id string) (FinanceInput, error) {
	return s.financeRecord(ctx, tenant, kind, id, nil)
}

func (s *Store) FinanceRecordChecked(ctx context.Context, tenant, kind, id string, check func([]Event) error) (FinanceInput, error) {
	if check == nil {
		return FinanceInput{}, ErrInvalidInput
	}
	in, err := s.financeRecord(ctx, tenant, kind, id, check)
	if errors.Is(err, pgx.ErrNoRows) {
		return FinanceInput{}, ErrImportNotFound
	}
	return in, err
}

func (s *Store) financeRecord(ctx context.Context, tenant, kind, id string, check func([]Event) error) (FinanceInput, error) {
	if err := ValidateTenant(tenant); err != nil {
		return FinanceInput{}, err
	}
	if kind != "source" && kind != "run" && kind != "review" {
		return FinanceInput{}, ErrInvalidInput
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return FinanceInput{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	events, err := readEvents(ctx, tx, tenant, 0, 0)
	if err != nil {
		return FinanceInput{}, err
	}
	if err = VerifyEvents(tenant, events); err != nil {
		return FinanceInput{}, err
	}
	if check != nil {
		snapshot := make([]Event, len(events))
		for i, e := range events {
			snapshot[i] = e
			snapshot[i].Data = bytes.Clone(e.Data)
		}
		if err = check(snapshot); err != nil {
			return FinanceInput{}, fmt.Errorf("check trusted history: %w", err)
		}
	}
	in, _, _, err := verifyFinanceRecord(ctx, tx, tenant, kind, id, events)
	if err != nil {
		return FinanceInput{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return FinanceInput{}, err
	}
	return in, nil
}
