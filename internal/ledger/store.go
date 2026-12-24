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
	ErrBackpressure = errors.New("audit publication backlog is at capacity")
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

type Store struct {
	pool      *pgxpool.Pool
	streamSem chan struct{}
}

// New refuses privileged connections so a web-service misconfiguration cannot
// silently turn an append-only integration into a table-owner connection.
func New(ctx context.Context, databaseURL string) (*Store, error) {
	return newStore(ctx, databaseURL, false)
}

// Only the dedicated publisher constructor may opt into operational queue
// capabilities; it applies its own stricter role/identity/function allowlist.
func newStore(ctx context.Context, databaseURL string, allowPublisher bool) (*Store, error) {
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
	var controlledAppend bool
	if err := pool.QueryRow(ctx, `SELECT to_regprocedure('auditproof.append_event_v1(text,bigint,text,text,text,text,timestamptz,text,text,text)') IS NOT NULL`).Scan(&controlledAppend); err != nil || !controlledAppend {
		pool.Close()
		return nil, errors.New("auditproof requires the controlled-append migration; apply migrations with separate administrator credentials")
	}
	// Effective ACLs alone miss NOINHERIT roles the login can activate with
	// SET ROLE. PostgreSQL evaluates both transitive reachability graphs here.
	err = pool.QueryRow(ctx, `SELECT (NOT $1 AND (current_user<>session_user OR session_user::text<>$2::text)) OR EXISTS (
 SELECT 1 FROM pg_roles r WHERE
 (pg_has_role(current_user,r.oid,'USAGE') OR pg_has_role(current_user,r.oid,'SET')) AND (
 r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls OR
        pg_has_role(r.oid, 'auditproof_owner', 'MEMBER') OR
 (NOT $1 AND (coalesce(pg_has_role(r.oid,to_regrole('auditproof_publisher'),'MEMBER'),false)
 OR EXISTS(SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
 WHERE n.nspname='auditproof' AND p.proname IN ('claim_publication_v1','renew_publication_v1','check_publication_completion_v1','record_publication_v1','release_publication_v1')
 AND has_function_privilege(r.oid,p.oid,'EXECUTE')))) OR
 (coalesce(pg_has_role(r.oid,to_regrole('auditproof_publisher'),'MEMBER'),false)
 AND (pg_has_role(r.oid,'auditproof_app','MEMBER') OR pg_has_role(r.oid,'auditproof_reader','MEMBER'))) OR EXISTS (
          SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
          WHERE n.nspname='auditproof' AND c.relkind IN ('r','p')
          AND c.relname IN ('events','publication_tasks','publication_work','publication_admission',
            'finance_workspaces','finance_sources','finance_source_rows','finance_runs',
            'finance_results','finance_reviews','finance_commands','finance_approvals','finance_approval_commands','report_schedules','report_captures','report_snapshots','report_commands','import_stages','publication_tenants','publication_completions')
          AND (has_table_privilege(r.oid,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE')
            OR has_any_column_privilege(r.oid,c.oid,'INSERT,UPDATE'))
        )))`, allowPublisher, config.ConnConfig.User).Scan(&privileged)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("check database role (apply migrations with separate credentials first): %w", err)
	}
	if privileged {
		pool.Close()
		return nil, errors.New("auditproof refuses database superuser, owner, direct accepted-state writes, or publication-worker capabilities; use a restricted auditproof_app or auditproof_reader login")
	}
	maxStreamConns := int(config.MaxConns) - 2
	if maxStreamConns < 1 {
		maxStreamConns = 1
	}
	return &Store{pool: pool, streamSem: make(chan struct{}, maxStreamConns)}, nil
}

func (s *Store) Close()                         { s.pool.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Append serializes writers across processes with a transaction advisory lock,
// verifies the previous chain, then atomically inserts one event. Input.ID is
// the tenant-scoped idempotency key: retrying an identical event returns it;
// reusing the ID with different content returns ErrConflict.
//
// This verifies internal consistency only. Service callers requiring an external
// trust anchor must use AppendChecked instead.
func (s *Store) Append(ctx context.Context, tenantID string, in Input) (Event, error) {
	return s.append(ctx, tenantID, in, nil)
}

// AppendChecked validates the existing history with check while holding the
// tenant's transaction lock, before either inserting or returning an idempotent
// retry. The callback receives an isolated snapshot; its changes are discarded.
// It must validate independently trusted checkpoint state and must not perform
// writes, call back into this tenant's store, or outlive the call.
// A failed check rolls back the transaction and preserves the original error.
func (s *Store) AppendChecked(ctx context.Context, tenantID string, in Input, check func([]Event) error) (Event, error) {
	if check == nil {
		return Event{}, fmt.Errorf("%w: history check is required", ErrInvalidInput)
	}
	return s.append(ctx, tenantID, in, check)
}

// AppendStreamChecked serializes writers across processes with the tenant's
// transaction advisory lock, streams and verifies the existing history in a
// single pass without materializing an []Event slice, runs check against the
// sealed immutable HistorySummary, preserves exact idempotency/conflict
// semantics, and atomically appends the event and durable publication work.
func (s *Store) AppendStreamChecked(ctx context.Context, tenantID string, in Input, opts StreamOptions, check func(HistorySummary) error) (Event, error) {
	if s == nil || s.pool == nil {
		return Event{}, errors.New("store is not initialized")
	}
	if check == nil {
		return Event{}, fmt.Errorf("%w: history check is required", ErrInvalidInput)
	}
	in, err := ValidateInput(tenantID, in)
	if err != nil {
		return Event{}, err
	}
	opts.MatchEventID = in.ID
	if err := validateStreamOptions(tenantID, opts); err != nil {
		return Event{}, err
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = DefaultStreamTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return Event{}, fmt.Errorf("begin append: %w", err)
	}
	defer func() {
		rbCtx, rbCancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer rbCancel()
		_ = tx.Rollback(rbCtx)
	}()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, auditproof.AdvisoryLockKey("auditproof.events", tenantID)); err != nil {
		return Event{}, fmt.Errorf("lock tenant chain: %w", err)
	}
	summary, err := streamVerifyQuery(ctx, tx, tenantID, opts, nil)
	if err != nil {
		return Event{}, err
	}
	if !summary.IsSealed() || summary.TenantID() != tenantID || summary.MatchEventID() != in.ID {
		return Event{}, fmt.Errorf("%w: unsealed or mismatched stream summary", ErrIntegrity)
	}
	if err := check(summary); err != nil {
		return Event{}, fmt.Errorf("check trusted history: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Event{}, err
	}
	if existing, ok := summary.MatchedEvent(); ok {
		if existing.Actor != in.Actor || existing.Action != in.Action || existing.Resource != in.Resource || !bytes.Equal(existing.Data, in.Data) {
			return Event{}, ErrConflict
		}
		if err := tx.Commit(ctx); err != nil {
			return Event{}, fmt.Errorf("commit idempotent append: %w", err)
		}
		return existing, nil
	}
	sequence := int64(1)
	previous := auditproof.GenesisHash
	if summary.VerifiedCount() > 0 {
		if summary.HeadSequence() == math.MaxInt64 {
			return Event{}, fmt.Errorf("%w: sequence exhausted", ErrIntegrity)
		}
		sequence = summary.HeadSequence() + 1
		previous = summary.HeadHash()
	}
	event := Event{TenantID: tenantID, Sequence: sequence, ID: in.ID, Actor: in.Actor, Action: in.Action, Resource: in.Resource, OccurredAt: auditproof.NormalizeTimestampUTC(time.Now()), Data: in.Data}
	event.HashChain = auditproof.ComputeHashV2(Domain(tenantID), previous, event.Record().Fields...)
	_, err = tx.Exec(ctx, `SELECT auditproof.append_event_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		event.TenantID, event.Sequence, event.ID, event.Actor, event.Action, event.Resource,
		event.OccurredAt, string(event.Data), event.HashChain, previous)
	if err != nil {
		var pgerr *pgconn.PgError
		if errors.As(err, &pgerr) && pgerr.Code == "23505" {
			return Event{}, ErrConflict
		}
		if errors.As(err, &pgerr) {
			switch pgerr.Code {
			case "AP001":
				return Event{}, fmt.Errorf("%w: append predecessor changed", ErrIntegrity)
			case "AP002":
				return Event{}, ErrBackpressure
			}
		}
		return Event{}, fmt.Errorf("append event and publication work: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Event{}, fmt.Errorf("commit event: %w", err)
	}
	return event, nil
}

func (s *Store) append(ctx context.Context, tenantID string, in Input, check func([]Event) error) (Event, error) {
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
	if check != nil {
		// Isolate both the Event structs and their mutable JSON byte slices.
		// The verified snapshot below remains authoritative for retry comparison
		// and predecessor selection even if a callback accidentally changes its copy.
		snapshot := make([]Event, len(events))
		for i, event := range events {
			snapshot[i] = event
			snapshot[i].Data = bytes.Clone(event.Data)
		}
		if err := check(snapshot); err != nil {
			return Event{}, fmt.Errorf("check trusted history: %w", err)
		}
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
	// The controlled function rechecks the predecessor under the same tenant
	// lock and atomically creates durable publication work with this event.
	_, err = tx.Exec(ctx, `SELECT auditproof.append_event_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		event.TenantID, event.Sequence, event.ID, event.Actor, event.Action, event.Resource,
		event.OccurredAt, string(event.Data), event.HashChain, previous)
	if err != nil {
		var pgerr *pgconn.PgError
		if errors.As(err, &pgerr) && pgerr.Code == "23505" {
			return Event{}, ErrConflict
		}
		if errors.As(err, &pgerr) {
			switch pgerr.Code {
			case "AP001":
				return Event{}, fmt.Errorf("%w: append predecessor changed", ErrIntegrity)
			case "AP002":
				return Event{}, ErrBackpressure
			}
		}
		return Event{}, fmt.Errorf("append event and publication work: %w", err)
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
	if strings.HasPrefix(in.ID, "report-version:") || in.Action == "report.snapshot.issued" || strings.HasPrefix(in.ID, "report:") || in.Action == "report.schedule.created" || in.Action == "report.period.captured" || strings.HasPrefix(in.ID, "finance:") || in.Action == "finance.source.accepted" || in.Action == "finance.run.accepted" || in.Action == "finance.review.accepted" || in.Action == "finance.approval.accepted" {
		return Input{}, fmt.Errorf("%w: reserved domain event namespace", ErrInvalidInput)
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
