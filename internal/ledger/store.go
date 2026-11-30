// Package ledger implements the PostgreSQL event store. Database credentials
// belong to the service; callers must authorize the tenant before invoking it.
package ledger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrConflict     = errors.New("event id already exists")
	ErrIntegrity    = errors.New("stored audit chain is inconsistent")
	ErrInvalidInput = errors.New("invalid audit event")
)

const MaxDataBytes = 65536

type Input struct {
	ID       string          `json:"id"`
	Actor    string          `json:"actor"`
	Action   string          `json:"action"`
	Resource string          `json:"resource"`
	Data     json.RawMessage `json:"data"`
}

type Event struct {
	TenantID   string          `json:"tenant_id"`
	Sequence   int64           `json:"sequence"`
	ID         string          `json:"id"`
	Actor      string          `json:"actor"`
	Action     string          `json:"action"`
	Resource   string          `json:"resource"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data"`
	HashChain  string          `json:"hash_chain"`
}

// Domain isolates event chains by product schema and tenant. The v1 suffix
// versions this event schema; hash values retain the primitive's v2 encoding.
func Domain(tenantID string) string { return "auditproof-events-v1:" + tenantID }

// Record binds every persisted event field, including its ID and sequence.
// Data is the canonical JSON byte sequence stored by Append, not jsonb output.
func (e Event) Record() auditproof.ChainRecord {
	return auditproof.ChainRecord{ID: e.ID, HashChain: e.HashChain, Fields: []string{
		e.TenantID, strconv.FormatInt(e.Sequence, 10), e.ID, e.Actor, e.Action,
		e.Resource, auditproof.FormatTimestampUTC(e.OccurredAt), string(e.Data),
	}}
}

type Store struct{ pool *pgxpool.Pool }

// New refuses privileged connections so a web-service misconfiguration cannot
// silently turn an append-only integration into a table-owner connection.
func New(ctx context.Context, databaseURL string) (*Store, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database configuration: %w", err)
	}
	config.MaxConns = 10
	config.MinConns = 0
	config.MaxConnLifetime = 30 * time.Minute
	config.ConnConfig.ConnectTimeout = 10 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("open database pool: %w", err)
	}
	var privileged bool
	err = pool.QueryRow(ctx, `SELECT r.rolsuper OR
        pg_has_role(current_user, 'auditproof_owner', 'MEMBER') OR
        has_table_privilege(current_user, 'auditproof.events', 'UPDATE') OR
        has_table_privilege(current_user, 'auditproof.events', 'DELETE') OR
        has_table_privilege(current_user, 'auditproof.events', 'TRUNCATE')
        FROM pg_roles r WHERE r.rolname = current_user`).Scan(&privileged)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("check database role (apply migrations with separate credentials first): %w", err)
	}
	if privileged {
		pool.Close()
		return nil, errors.New("auditproof refuses database superuser, owner, or event mutation privileges; use an auditproof_app or auditproof_reader login")
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close()                         { s.pool.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Append serializes writers across processes with a transaction advisory lock,
// verifies the previous chain, then atomically inserts one event. Input.ID is
// the tenant-scoped idempotency key: retrying an identical event returns it;
// reusing the ID with different content returns ErrConflict.
//
// This verifies internal consistency. Independent checkpoint verification must
// also be performed by the higher-level service to detect a rebuilt history.
func (s *Store) Append(ctx context.Context, tenantID string, in Input) (Event, error) {
	in, err := ValidateInput(tenantID, in)
	if err != nil {
		return Event{}, err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return Event{}, fmt.Errorf("begin append: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, auditproof.AdvisoryLockKey("auditproof.events", tenantID)); err != nil {
		return Event{}, fmt.Errorf("lock tenant chain: %w", err)
	}
	events, err := readEvents(ctx, tx, tenantID, 0, 0)
	if err != nil {
		return Event{}, err
	}
	if err := VerifyEvents(tenantID, events); err != nil {
		return Event{}, err
	}
	for _, event := range events {
		if event.ID == in.ID {
			if event.Actor != in.Actor || event.Action != in.Action || event.Resource != in.Resource || !bytes.Equal(event.Data, in.Data) {
				return Event{}, ErrConflict
			}
			if err := tx.Commit(ctx); err != nil {
				return Event{}, fmt.Errorf("commit idempotent append: %w", err)
			}
			return event, nil
		}
	}
	sequence := int64(1)
	previous := auditproof.GenesisHash
	if len(events) > 0 {
		head := events[len(events)-1]
		if head.Sequence == math.MaxInt64 {
			return Event{}, fmt.Errorf("%w: sequence exhausted", ErrIntegrity)
		}
		sequence = head.Sequence + 1
		previous = head.HashChain
	}
	event := Event{TenantID: tenantID, Sequence: sequence, ID: in.ID, Actor: in.Actor, Action: in.Action, Resource: in.Resource, OccurredAt: auditproof.NormalizeTimestampUTC(time.Now()), Data: in.Data}
	event.HashChain = auditproof.ComputeHashV2(Domain(tenantID), previous, event.Record().Fields...)
	_, err = tx.Exec(ctx, `INSERT INTO auditproof.events
        (tenant_id, sequence, event_id, actor, action, resource, occurred_at, data, hash_chain)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, event.TenantID, event.Sequence, event.ID,
		event.Actor, event.Action, event.Resource, event.OccurredAt, string(event.Data), event.HashChain)
	if err != nil {
		var pgerr *pgconn.PgError
		if errors.As(err, &pgerr) && pgerr.Code == "23505" {
			return Event{}, ErrConflict
		}
		return Event{}, fmt.Errorf("insert event: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Event{}, fmt.Errorf("commit event: %w", err)
	}
	return event, nil
}

// VerifyEvents enforces contiguous ordering and tenant scope in addition to
// cryptographic consistency. A trusted external checkpoint is still required.
func VerifyEvents(tenantID string, events []Event) error {
	if err := ValidateTenant(tenantID); err != nil {
		return err
	}
	records := make([]auditproof.ChainRecord, len(events))
	for i, e := range events {
		if e.TenantID != tenantID || e.Sequence != int64(i)+1 {
			return fmt.Errorf("%w: unexpected tenant or sequence at entry %d", ErrIntegrity, i)
		}
		records[i] = e.Record()
	}
	if result := auditproof.VerifyChain(Domain(tenantID), records, nil); !result.Valid {
		return fmt.Errorf("%w: %s", ErrIntegrity, result.ErrorMessage)
	}
	return nil
}

func (s *Store) List(ctx context.Context, tenantID string, after int64, limit int) ([]Event, error) {
	if err := ValidateTenant(tenantID); err != nil {
		return nil, err
	}
	if after < 0 || limit < 1 || limit > 500 {
		return nil, fmt.Errorf("%w: invalid pagination", ErrInvalidInput)
	}
	return readEvents(ctx, s.pool, tenantID, after, limit)
}

// Records reads one ordered statement snapshot for whole-chain verification.
func (s *Store) Records(ctx context.Context, tenantID string) ([]Event, error) {
	if err := ValidateTenant(tenantID); err != nil {
		return nil, err
	}
	return readEvents(ctx, s.pool, tenantID, 0, 0)
}

// Tenants is for trusted service/signer administration, never an unauthenticated
// enumeration endpoint. HTTP credentials must not be given arbitrary SQL access.
func (s *Store) Tenants(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT tenant_id FROM auditproof.events ORDER BY tenant_id`)
	if err != nil {
		return nil, fmt.Errorf("list tenants: %w", err)
	}
	defer rows.Close()
	result := make([]string, 0)
	for rows.Next() {
		var tenant string
		if err := rows.Scan(&tenant); err != nil {
			return nil, fmt.Errorf("read tenant: %w", err)
		}
		result = append(result, tenant)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tenants: %w", err)
	}
	return result, nil
}

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func readEvents(ctx context.Context, q queryer, tenantID string, after int64, limit int) ([]Event, error) {
	sql := `SELECT tenant_id, sequence, event_id, actor, action, resource, occurred_at, data, hash_chain
        FROM auditproof.events WHERE tenant_id = $1 AND sequence > $2 ORDER BY sequence`
	args := []any{tenantID, after}
	if limit > 0 {
		sql += ` LIMIT $3`
		args = append(args, limit)
	}
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("query events: %w", err)
	}
	defer rows.Close()
	events := make([]Event, 0)
	for rows.Next() {
		var event Event
		var data string
		if err := rows.Scan(&event.TenantID, &event.Sequence, &event.ID, &event.Actor, &event.Action,
			&event.Resource, &event.OccurredAt, &data, &event.HashChain); err != nil {
			return nil, fmt.Errorf("read event: %w", err)
		}
		event.OccurredAt = auditproof.NormalizeTimestampUTC(event.OccurredAt)
		event.Data = json.RawMessage(data)
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("query events: %w", err)
	}
	return events, nil
}

func ValidateTenant(tenantID string) error {
	if !validText(tenantID, 128) {
		return fmt.Errorf("%w: tenant_id must contain 1..128 UTF-8 bytes without control characters", ErrInvalidInput)
	}
	return nil
}

// ValidateInput validates and returns a copy with deterministic object-key
// ordering. JSON numbers retain their original lexical form (1 != 1.0). This is
// auditproof event-schema canonicalization, not an RFC 8785 implementation.
func ValidateInput(tenantID string, in Input) (Input, error) {
	if err := ValidateTenant(tenantID); err != nil {
		return Input{}, err
	}
	if !validText(in.ID, 128) || !validText(in.Actor, 512) || !validText(in.Action, 256) || !validText(in.Resource, 1024) {
		return Input{}, fmt.Errorf("%w: id, actor, action and resource are required and must be bounded UTF-8 strings without control characters", ErrInvalidInput)
	}
	if len(in.Data) == 0 {
		in.Data = json.RawMessage(`{}`)
	}
	if len(in.Data) > MaxDataBytes || !utf8.Valid(in.Data) {
		return Input{}, fmt.Errorf("%w: data must be a UTF-8 JSON object of at most %d bytes", ErrInvalidInput, MaxDataBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(in.Data))
	decoder.UseNumber()
	value, err := decodeUnique(decoder, 0)
	if err != nil {
		return Input{}, fmt.Errorf("%w: data: %v", ErrInvalidInput, err)
	}
	if _, ok := value.(map[string]any); !ok {
		return Input{}, fmt.Errorf("%w: data must be a JSON object", ErrInvalidInput)
	}
	if _, err = decoder.Token(); err != io.EOF {
		return Input{}, fmt.Errorf("%w: data has trailing content", ErrInvalidInput)
	}
	canonical, err := json.Marshal(value)
	if err != nil || len(canonical) > MaxDataBytes {
		return Input{}, fmt.Errorf("%w: data cannot be encoded within size limit", ErrInvalidInput)
	}
	in.Data = canonical
	return in, nil
}

func validText(s string, maxBytes int) bool {
	if len(s) == 0 || len(s) > maxBytes || !utf8.ValidString(s) || strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func decodeUnique(decoder *json.Decoder, depth int) (any, error) {
	if depth > 32 {
		return nil, errors.New("nesting exceeds 32 levels")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delim, isDelim := token.(json.Delim)
	if !isDelim {
		return token, nil
	}
	switch delim {
	case '{':
		object := make(map[string]any)
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, errors.New("object key is not a string")
			}
			if _, exists := object[key]; exists {
				return nil, fmt.Errorf("duplicate object key %q", key)
			}
			value, err := decodeUnique(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			object[key] = value
		}
		if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
			return nil, errors.New("unterminated object")
		}
		return object, nil
	case '[':
		array := make([]any, 0)
		for decoder.More() {
			value, err := decodeUnique(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		if end, err := decoder.Token(); err != nil || end != json.Delim(']') {
			return nil, errors.New("unterminated array")
		}
		return array, nil
	default:
		return nil, errors.New("unexpected JSON delimiter")
	}
}
