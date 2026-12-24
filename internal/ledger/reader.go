package ledger

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var ErrSnapshotLimit = errors.New("bounded history snapshot limit reached")

// NewReader requires the explicit signer-reader role and refuses privileged or
// controlled-write capabilities. Credentials remain operator-provisioned.
func NewReader(ctx context.Context, databaseURL string) (*Store, error) {
	s, err := New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	var safe bool
	err = s.pool.QueryRow(ctx, `SELECT current_user=session_user AND session_user::text=$1::text AND pg_has_role(current_user,'auditproof_reader','MEMBER')
 AND NOT pg_has_role(current_user,'auditproof_app','MEMBER')
 AND NOT (r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls)
 AND NOT EXISTS (SELECT 1 FROM pg_roles capability
 JOIN pg_proc p ON has_function_privilege(capability.oid,p.oid,'EXECUTE')
 JOIN pg_namespace n ON n.oid=p.pronamespace
 WHERE (pg_has_role(current_user,capability.oid,'USAGE') OR pg_has_role(current_user,capability.oid,'SET'))
 AND n.nspname='auditproof' AND p.prosecdef)
 FROM pg_roles r WHERE r.rolname=current_user`, s.pool.Config().ConnConfig.User).Scan(&safe)
	if err != nil || !safe {
		s.Close()
		return nil, errors.New("signer requires a restricted auditproof_reader login without signing-state or accepted-write privileges")
	}
	return s, nil
}

// ReaderSnapshot bounds complete, consistent verification input. It must not be
// used to silently truncate accepted history. Larger workloads fail explicitly.
func (s *Store) ReaderSnapshot(ctx context.Context, tenant string, maxEvents int, maxBytes int64) ([]Event, error) {
	if err := ValidateTenant(tenant); err != nil {
		return nil, err
	}
	if maxEvents < 1 || maxEvents > 10000 || maxBytes < 1 || maxBytes > 16*1024*1024 {
		return nil, ErrInvalidInput
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var count, bytes int64
	err = tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(octet_length(tenant_id)+octet_length(event_id)+octet_length(actor)+octet_length(action)+octet_length(resource)+octet_length(data)+octet_length(hash_chain)+128),0)::bigint FROM (SELECT tenant_id,event_id,actor,action,resource,data,hash_chain FROM auditproof.events WHERE tenant_id=$1 ORDER BY sequence LIMIT $2) AS bounded`, tenant, maxEvents+1).Scan(&count, &bytes)
	if err != nil {
		return nil, fmt.Errorf("read signer snapshot bounds: %w", err)
	}
	if count > int64(maxEvents) || bytes > maxBytes {
		return nil, fmt.Errorf("%w: signer history exceeds configured bounded snapshot; no prefix was accepted", ErrSnapshotLimit)
	}
	events, err := readEvents(ctx, tx, tenant, 0, maxEvents+1)
	if err != nil {
		return nil, err
	}
	if int64(len(events)) != count {
		return nil, ErrIntegrity
	}
	if err = VerifyEvents(tenant, events); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return events, nil
}
