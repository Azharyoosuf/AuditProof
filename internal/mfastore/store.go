// Package mfastore persists operational MFA state through restricted PostgreSQL functions.
package mfastore

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/azharyoosuf/auditproof/internal/mfa"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }
type Admin struct{ pool *pgxpool.Pool }

var _ mfa.Repository = (*Store)(nil)

func open(ctx context.Context, dsn string, admin bool) (*pgxpool.Pool, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, mfa.ErrUnavailable
	}
	cfg.MaxConns = 4
	cfg.MinConns = 0
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "8000"
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "5000"
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "10000"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, mfa.ErrUnavailable
	}
	// Inspect both inherited and SET ROLE reachability, including column ACLs.
	var safe bool
	err = pool.QueryRow(ctx, `SELECT current_user=session_user AND
 NOT EXISTS(SELECT 1 FROM pg_catalog.pg_namespace n JOIN pg_catalog.pg_roles o ON o.oid=n.nspowner WHERE n.nspname='auditproof_auth' AND o.rolname<>'auditproof_owner') AND
 NOT EXISTS(SELECT 1 FROM pg_catalog.pg_proc f JOIN pg_catalog.pg_namespace n ON n.oid=f.pronamespace JOIN pg_catalog.pg_roles o ON o.oid=f.proowner WHERE n.nspname='auditproof_auth' AND (o.rolname<>'auditproof_owner' OR NOT ('search_path=pg_catalog'=ANY(coalesce(f.proconfig,ARRAY[]::text[]))) OR (f.proname IN ('runtime','admin') AND NOT f.prosecdef))) AND
 EXISTS(SELECT 1 FROM pg_catalog.pg_roles r WHERE r.rolname=CASE WHEN $1 THEN 'auditproof_mfa_admin' ELSE 'auditproof_app' END AND pg_catalog.pg_has_role(current_user,r.oid,'USAGE')) AND
 NOT EXISTS(SELECT 1 FROM pg_catalog.pg_roles r WHERE (r.rolname=current_user OR pg_catalog.pg_has_role(current_user,r.oid,'SET') OR pg_catalog.pg_has_role(current_user,r.oid,'USAGE')) AND (
 pg_catalog.has_schema_privilege(r.oid,'auditproof_auth','CREATE') OR r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls OR r.rolname IN ('auditproof_owner','auditproof_reader','auditproof_publisher') OR
 (r.rolname=CASE WHEN $1 THEN 'auditproof_app' ELSE 'auditproof_mfa_admin' END) OR
 EXISTS(SELECT 1 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname IN ('auditproof_auth','auditproof') AND c.relkind IN ('r','p','v','m','S') AND (c.relowner=r.oid OR (n.nspname='auditproof' AND c.relkind<>'S' AND (pg_catalog.has_table_privilege(r.oid,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') OR pg_catalog.has_any_column_privilege(r.oid,c.oid,'INSERT,UPDATE,REFERENCES'))) OR (n.nspname='auditproof_auth' AND c.relkind<>'S' AND (pg_catalog.has_table_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') OR pg_catalog.has_any_column_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE,REFERENCES'))))) OR
 EXISTS(SELECT 1 FROM pg_catalog.pg_proc f JOIN pg_catalog.pg_namespace n ON n.oid=f.pronamespace WHERE pg_catalog.has_function_privilege(r.oid,f.oid,'EXECUTE') AND (
 (n.nspname='auditproof_auth' AND f.oid<>CASE WHEN $1 THEN pg_catalog.to_regprocedure('auditproof_auth.admin(text,jsonb)') ELSE pg_catalog.to_regprocedure('auditproof_auth.runtime(text,jsonb)') END) OR
 (n.nspname='auditproof' AND ($1 OR f.proname IN ('claim_publication_v1','renew_publication_v1','check_publication_completion_v1','record_publication_v1','release_publication_v1')))))
 )) AND pg_catalog.to_regprocedure('auditproof_auth.runtime(text,jsonb)') IS NOT NULL AND pg_catalog.to_regprocedure('auditproof_auth.admin(text,jsonb)') IS NOT NULL`, admin).Scan(&safe)
	if err != nil || !safe {
		pool.Close()
		return nil, mfa.ErrUnavailable
	}
	return pool, nil
}
func New(ctx context.Context, dsn string) (*Store, error) {
	p, e := open(ctx, dsn, false)
	if e != nil {
		return nil, e
	}
	return &Store{p}, nil
}
func NewAdmin(ctx context.Context, dsn string) (*Admin, error) {
	p, e := open(ctx, dsn, true)
	if e != nil {
		return nil, e
	}
	return &Admin{p}, nil
}
func (s *Store) Close() { s.pool.Close() }
func (s *Admin) Close() { s.pool.Close() }

type querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func call(ctx context.Context, q querier, admin bool, op string, a any, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	b, err := json.Marshal(a)
	if err != nil || len(b) > 100000 {
		return mfa.ErrDenied
	}
	fn := "auditproof_auth.runtime"
	if admin {
		fn = "auditproof_auth.admin"
	}
	var raw []byte
	if err = q.QueryRow(ctx, "SELECT "+fn+"($1,$2::jsonb)", op, b).Scan(&raw); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "54000" {
			return mfa.ErrCapacity
		}
		return mfa.ErrUnavailable
	}
	if len(raw) == 0 || string(raw) == "null" {
		return mfa.ErrDenied
	}
	if out != nil && json.Unmarshal(raw, out) != nil {
		return mfa.ErrUnavailable
	}
	return nil
}
func (s *Store) Realm(ctx context.Context) (mfa.Realm, error) {
	var v mfa.Realm
	e := call(ctx, s.pool, false, "realm", struct{}{}, &v)
	return v, e
}
func (s *Store) GetUser(ctx context.Context, u mfa.Subject) (mfa.User, error) {
	var v mfa.User
	e := call(ctx, s.pool, false, "user", map[string]any{"subject": u}, &v)
	return v, e
}
func (s *Store) Begin(ctx context.Context, c mfa.Ceremony, grant string) error {
	return call(ctx, s.pool, false, "begin", map[string]any{"subject": c.Subject, "ceremony": c, "grant_hash": grant}, nil)
}
func (s *Store) LoadCeremony(ctx context.Context, id string) (mfa.Ceremony, error) {
	var c mfa.Ceremony
	e := call(ctx, s.pool, false, "load", map[string]any{"id_hash": id}, &c)
	return c, e
}
func (s *Store) CheckBinding(ctx context.Context, u mfa.Subject, b mfa.Binding) error {
	var ok bool
	e := call(ctx, s.pool, false, "binding", map[string]any{"subject": u, "credential_id": b.CredentialID, "epoch": b.Epoch}, &ok)
	if e != nil {
		return e
	}
	if !ok {
		return mfa.ErrDenied
	}
	return nil
}
func (s *Store) Finish(ctx context.Context, id, cookie, csrf string, verify mfa.VerifyFunc) (mfa.Verified, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	tx, e := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if e != nil {
		return mfa.Verified{}, mfa.ErrUnavailable
	}
	defer func() {
		cleanup, c := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer c()
		_ = tx.Rollback(cleanup)
	}()
	var state struct {
		User     mfa.User     `json:"user"`
		Ceremony mfa.Ceremony `json:"ceremony"`
	}
	a := map[string]any{"id_hash": id, "cookie_hash": cookie, "csrf_hash": csrf}
	if e = call(ctx, tx, false, "lock", a, &state); e != nil {
		return mfa.Verified{}, e
	}
	var credential mfa.CredentialRecord
	if verify == nil || cookie != state.Ceremony.CookieHash || csrf != state.Ceremony.CSRFHash {
		e = mfa.ErrDenied
	} else {
		credential, e = verify(state.User, state.Ceremony)
	}
	if e == nil && (credential.ID == "" || len(credential.ID) > 2048 || len(credential.Ciphertext) == 0 || len(credential.Ciphertext) > mfa.MaxPayloadBytes) {
		e = mfa.ErrDenied
	}
	if ctx.Err() != nil {
		return mfa.Verified{}, mfa.ErrUnavailable
	}
	if e != nil {
		if e = call(ctx, tx, false, "deny", a, nil); e != nil && !errors.Is(e, mfa.ErrDenied) {
			return mfa.Verified{}, e
		}
		if tx.Commit(ctx) != nil {
			return mfa.Verified{}, mfa.ErrUnavailable
		}
		return mfa.Verified{}, mfa.ErrDenied
	}
	a["credential"] = credential
	var b mfa.Binding
	e = call(ctx, tx, false, "finish", a, &b)
	if e != nil && !errors.Is(e, mfa.ErrDenied) {
		return mfa.Verified{}, e
	}
	if tx.Commit(ctx) != nil {
		return mfa.Verified{}, mfa.ErrUnavailable
	}
	if e != nil {
		return mfa.Verified{}, e
	}
	return mfa.Verified{Subject: state.Ceremony.Subject, Binding: b, Registration: state.Ceremony.Kind == mfa.Registration}, nil
}
func (s *Admin) Initialize(ctx context.Context, r mfa.Realm) error {
	return call(ctx, s.pool, true, "initialize", r, nil)
}
func (s *Admin) Grant(ctx context.Context, u mfa.Subject, hash, reference string, recovery bool) (mfa.User, error) {
	handle := make([]byte, 32)
	if _, e := rand.Read(handle); e != nil {
		return mfa.User{}, mfa.ErrUnavailable
	}
	op := "grant"
	if recovery {
		op = "recovery"
	}
	var result mfa.User
	e := call(ctx, s.pool, true, op, map[string]any{"subject": u, "handle": handle, "grant_hash": hash, "reference": reference}, &result)
	return result, e
}
