package mfastore

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/mfa"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeQuery struct {
	raw []byte
	err error
	sql string
	op  any
}
type fakeRow struct{ q *fakeQuery }

func (r fakeRow) Scan(dest ...any) error {
	if r.q.err != nil {
		return r.q.err
	}
	*dest[0].(*[]byte) = r.q.raw
	return nil
}
func (q *fakeQuery) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	q.sql = sql
	q.op = args[0]
	return fakeRow{q}
}
func TestCallDeniesNullAndSanitizesErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		err  error
		want error
	}{
		{"null", "null", nil, mfa.ErrDenied}, {"absent", "", nil, mfa.ErrDenied},
		{"capacity", "", &pgconn.PgError{Code: "54000", Message: "private database details"}, mfa.ErrCapacity},
		{"database", "", errors.New("private database details"), mfa.ErrUnavailable},
		{"bad JSON", "broken", nil, mfa.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := &fakeQuery{raw: []byte(tc.raw), err: tc.err}
			var out mfa.User
			if e := call(context.Background(), q, false, "user", struct{}{}, &out); e != tc.want {
				t.Fatalf("got %v want %v", e, tc.want)
			}
		})
	}
}
func TestCallPreservesTrustedSubject(t *testing.T) {
	subject := mfa.Subject{TenantID: "tenant", PrincipalID: "person", TokenHash: "rotated"}
	raw, _ := json.Marshal(mfa.User{Subject: subject, Epoch: 2, Handle: []byte("opaque")})
	q := &fakeQuery{raw: raw}
	var user mfa.User
	if e := call(context.Background(), q, false, "user", map[string]any{"subject": subject}, &user); e != nil {
		t.Fatal(e)
	}
	if user.Subject != subject {
		t.Fatal("trusted subject changed")
	}
	if q.sql != "SELECT auditproof_auth.runtime($1,$2::jsonb)" {
		t.Fatal("unexpected runtime function")
	}
	q.raw = []byte("{}")
	if e := call(context.Background(), q, true, "initialize", mfa.Realm{}, nil); e != nil {
		t.Fatal(e)
	}
	if q.sql != "SELECT auditproof_auth.admin($1,$2::jsonb)" {
		t.Fatal("unexpected admin function")
	}
}
