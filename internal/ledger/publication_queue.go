package ledger

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var ErrLeaseBusy = errors.New("tenant publication lease is busy")
var ErrLeaseLost = errors.New("publication lease is lost or expired")

type PublicationLease struct {
	TenantID           string
	Sequence           int64
	EventHash, Owner   string
	Fence              int64
	ExpiresAt          time.Time
	CompletedSequence  int64
	StateSHA256        string
	CheckpointSequence int64
}
type PublicationCompletion struct {
	PreviousStateSHA256, StateSHA256    string
	ReceiptSequence, CheckpointSequence int64
	ReferencesJSON                      []byte
	IdleRecovery                        bool
}
type PublicationStore struct{ store *Store }

// NewPublisher requires its dedicated restricted login. Original, session and
// current identities must agree, including when startup parameters mask roles.
func NewPublisher(ctx context.Context, dsn string) (*PublicationStore, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	s, err := newStore(ctx, dsn, true)
	if err != nil {
		return nil, err
	}
	var safe bool
	err = s.pool.QueryRow(ctx, `SELECT current_user=session_user AND session_user::text=$1::text
 AND pg_has_role(current_user,'auditproof_publisher','MEMBER')
 AND NOT pg_has_role(current_user,'auditproof_owner','MEMBER')
 AND NOT pg_has_role(current_user,'auditproof_app','MEMBER')
 AND NOT pg_has_role(current_user,'auditproof_reader','MEMBER')
 AND NOT(r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls)
 AND NOT EXISTS(SELECT 1 FROM pg_roles capability WHERE (capability.rolsuper OR capability.rolcreaterole OR capability.rolcreatedb OR capability.rolreplication OR capability.rolbypassrls) AND pg_has_role(current_user,capability.oid,'MEMBER'))
 AND to_regprocedure('auditproof.release_publication_v1(text,bigint,text,text,bigint)') IS NOT NULL
 AND to_regprocedure('auditproof.claim_publication_v1(text,text,bigint)') IS NOT NULL
 AND to_regprocedure('auditproof.renew_publication_v1(text,bigint,text,text,bigint,bigint)') IS NOT NULL
 AND to_regprocedure('auditproof.check_publication_completion_v1(text,bigint,text,text,bigint,text,text,bigint,bigint,text,boolean)') IS NOT NULL
 AND to_regprocedure('auditproof.record_publication_v1(text,bigint,text,text,bigint,text,text,bigint,bigint,text,boolean)') IS NOT NULL
 AND has_function_privilege(current_user,'auditproof.release_publication_v1(text,bigint,text,text,bigint)','EXECUTE')
 AND has_function_privilege(current_user,'auditproof.claim_publication_v1(text,text,bigint)','EXECUTE')
 AND has_function_privilege(current_user,'auditproof.renew_publication_v1(text,bigint,text,text,bigint,bigint)','EXECUTE')
 AND has_function_privilege(current_user,'auditproof.check_publication_completion_v1(text,bigint,text,text,bigint,text,text,bigint,bigint,text,boolean)','EXECUTE')
 AND has_function_privilege(current_user,'auditproof.record_publication_v1(text,bigint,text,text,bigint,text,text,bigint,bigint,text,boolean)','EXECUTE')
 AND NOT EXISTS(SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='auditproof' AND p.prosecdef AND has_function_privilege(current_user,p.oid,'EXECUTE')
 AND p.oid NOT IN(to_regprocedure('auditproof.release_publication_v1(text,bigint,text,text,bigint)'),to_regprocedure('auditproof.claim_publication_v1(text,text,bigint)'),to_regprocedure('auditproof.renew_publication_v1(text,bigint,text,text,bigint,bigint)'),to_regprocedure('auditproof.check_publication_completion_v1(text,bigint,text,text,bigint,text,text,bigint,bigint,text,boolean)'),to_regprocedure('auditproof.record_publication_v1(text,bigint,text,text,bigint,text,text,bigint,bigint,text,boolean)')))
 FROM pg_roles r WHERE r.rolname=current_user`, s.pool.Config().ConnConfig.User).Scan(&safe)
	if err != nil || !safe {
		s.Close()
		return nil, errors.New("publisher requires a restricted auditproof_publisher login without app, signer, owner or other controlled-write capabilities")
	}
	return &PublicationStore{store: s}, nil
}
func (p *PublicationStore) Close() {
	if p != nil && p.store != nil {
		p.store.Close()
	}
}
func (p *PublicationStore) Snapshot(ctx context.Context, tenant string) ([]Event, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return p.store.ReaderSnapshot(ctx, tenant, 10000, 16<<20)
}
func (p *PublicationStore) StreamVerify(ctx context.Context, tenant string, opts StreamOptions) (HistorySummary, error) {
	if p == nil || p.store == nil {
		return HistorySummary{}, ErrInvalidInput
	}
	if opts.Timeout == 0 {
		opts.Timeout = DefaultStreamTimeout
	}
	return p.store.StreamVerify(ctx, tenant, opts)
}
func publicationSHA(s string) bool {
	if len(s) != 64 {
		return false
	}
	b, e := hex.DecodeString(s)
	return e == nil && hex.EncodeToString(b) == s
}
func publicationTTL(ttl time.Duration) bool { return ttl >= 30*time.Second && ttl <= 15*time.Minute }
func validPublicationLease(l PublicationLease) bool {
	if ValidateTenant(l.TenantID) != nil || l.Sequence < 0 || !publicationSHA(l.Owner) || l.Fence < 1 || l.ExpiresAt.IsZero() {
		return false
	}
	if l.CompletedSequence < 0 || l.CheckpointSequence < 0 || (l.CheckpointSequence == 0 && (l.CompletedSequence != 0 || l.StateSHA256 != "")) || (l.CheckpointSequence > 0 && !publicationSHA(l.StateSHA256)) {
		return false
	}
	if l.Sequence == 0 {
		return l.EventHash == ""
	}
	return validV2Hash(l.EventHash)
}
func validV2Hash(s string) bool { // Existing event validation uses the same v2 wire shape.
	if len(s) != 46 || s[:3] != "v2:" {
		return false
	}
	b, e := base64.RawURLEncoding.DecodeString(s[3:])
	return e == nil && len(b) == 32 && base64.RawURLEncoding.EncodeToString(b) == s[3:]
}
func normalizePublicationCompletion(tenant string, c PublicationCompletion) (PublicationCompletion, error) {
	if !publicationSHA(c.PreviousStateSHA256) || !publicationSHA(c.StateSHA256) || c.PreviousStateSHA256 == c.StateSHA256 || c.ReceiptSequence < 0 || c.CheckpointSequence < 1 || len(c.ReferencesJSON) == 0 {
		return PublicationCompletion{}, ErrInvalidInput
	}
	in, err := ValidateInput(tenant, Input{ID: "publication-completion", Actor: "publisher", Action: "publication.completed", Resource: "accepted-state", Data: c.ReferencesJSON})
	if err != nil {
		return PublicationCompletion{}, ErrInvalidInput
	}
	c.ReferencesJSON = in.Data
	return c, nil
}
func (p *PublicationStore) Claim(ctx context.Context, tenant, owner string, ttl time.Duration) (PublicationLease, error) {
	if ValidateTenant(tenant) != nil || !publicationSHA(owner) || !publicationTTL(ttl) {
		return PublicationLease{}, ErrInvalidInput
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var l PublicationLease
	l.TenantID = tenant
	err := p.store.pool.QueryRow(ctx, `SELECT event_sequence,event_hash,lease_owner,lease_fence,expires_at,completed_sequence,state_sha256,checkpoint_sequence FROM auditproof.claim_publication_v1($1,$2,$3)`, tenant, owner, ttl.Microseconds()).Scan(&l.Sequence, &l.EventHash, &l.Owner, &l.Fence, &l.ExpiresAt, &l.CompletedSequence, &l.StateSHA256, &l.CheckpointSequence)
	if err != nil {
		return PublicationLease{}, publicationError(err)
	}
	l.ExpiresAt = auditproof.NormalizeTimestampUTC(l.ExpiresAt)
	if !validPublicationLease(l) {
		return PublicationLease{}, ErrIntegrity
	}
	return l, nil
}
func (p *PublicationStore) Renew(ctx context.Context, l PublicationLease, ttl time.Duration) (PublicationLease, error) {
	if !validPublicationLease(l) || !publicationTTL(ttl) {
		return PublicationLease{}, ErrInvalidInput
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var expiration time.Time
	err := p.store.pool.QueryRow(ctx, `SELECT expires_at,completed_sequence,state_sha256,checkpoint_sequence FROM auditproof.renew_publication_v1($1,$2,$3,$4,$5,$6)`, l.TenantID, l.Sequence, l.EventHash, l.Owner, l.Fence, ttl.Microseconds()).Scan(&expiration, &l.CompletedSequence, &l.StateSHA256, &l.CheckpointSequence)
	if err != nil {
		return PublicationLease{}, publicationError(err)
	}
	l.ExpiresAt = auditproof.NormalizeTimestampUTC(expiration)
	return l, nil
}

// Complete holds the tenant/lease/task/accounting locks during a bounded LOCAL
// protected-pointer promotion. Cloud work must finish before this call. A local
// CAS can survive a later DB rollback; callers reconcile it using retained refs.
func (p *PublicationStore) Complete(ctx context.Context, l PublicationLease, c PublicationCompletion, promote func(context.Context) error) error {
	if promote == nil || !validPublicationLease(l) || (c.IdleRecovery && l.Sequence == 0) {
		return ErrInvalidInput
	}
	c, err := normalizePublicationCompletion(l.TenantID, c)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tx, err := p.store.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return publicationError(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	args := []any{l.TenantID, l.Sequence, l.EventHash, l.Owner, l.Fence, c.PreviousStateSHA256, c.StateSHA256, c.ReceiptSequence, c.CheckpointSequence, string(c.ReferencesJSON), c.IdleRecovery}
	var replay bool
	err = tx.QueryRow(ctx, `SELECT auditproof.check_publication_completion_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, args...).Scan(&replay)
	if err != nil {
		return publicationError(err)
	}
	if !replay {
		// Do not spawn a timeout goroutine: it could outlive the lease transaction.
		// The local callback must honor this context and never re-enter the store.
		if err = promote(ctx); err != nil {
			return fmt.Errorf("promote protected publication state: %w", err)
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `SELECT auditproof.record_publication_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, args...); err != nil {
			return publicationError(err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return publicationError(err)
	}
	return nil
}
func publicationError(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "AP001":
			return ErrIntegrity
		case "AP004":
			return ErrInvalidInput
		case "AP005":
			return ErrLeaseBusy
		case "AP006":
			return ErrLeaseLost
		}
	}
	return err
}

// Release makes an unfinished generation immediately claimable. It cannot
// abandon a newer worker, acknowledge trust or decrement pending admission.
func (p *PublicationStore) Release(ctx context.Context, l PublicationLease) error {
	if !validPublicationLease(l) {
		return ErrInvalidInput
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := p.store.pool.Exec(ctx, `SELECT auditproof.release_publication_v1($1,$2,$3,$4,$5)`, l.TenantID, l.Sequence, l.EventHash, l.Owner, l.Fence)
	if err != nil {
		return publicationError(err)
	}
	return nil
}
