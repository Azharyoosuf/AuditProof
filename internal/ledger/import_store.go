package ledger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrImportNotFound = errors.New("import not found")
	ErrImportExpired  = errors.New("import expired")
	ErrImportInvalid  = errors.New("invalid import")
	ErrImportQuota    = errors.New("import quota exceeded")
)

const importAdmissionLock int64 = 4707761634006376453

type StageImportInput struct {
	RequestID, SourceType, Filename string
	Original                        []byte
}

type ImportStage struct {
	ID, TenantID, PrincipalID, RequestID, SourceType, Filename, OriginalSHA256, ManifestSHA256 string
	Preview                                                                                    finance.ImportPreview
	CreatedAt, ExpiresAt                                                                       time.Time
	Replay                                                                                     bool
	Finalized                                                                                  *FinanceResult
}

func importError(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "AP101":
			return ErrImportNotFound
		case "AP102":
			return ErrImportExpired
		case "AP103":
			return ErrImportInvalid
		case "AP105":
			return ErrImportQuota
		}
	}
	return financeError(err)
}

func checkedImportHistory(ctx context.Context, tx pgx.Tx, tenant string, check func([]Event) error) ([]Event, error) {
	events, err := readEvents(ctx, tx, tenant, 0, 0)
	if err != nil {
		return nil, err
	}
	if err = VerifyEvents(tenant, events); err != nil {
		return nil, err
	}
	snapshot := make([]Event, len(events))
	for i, e := range events {
		snapshot[i] = e
		snapshot[i].Data = bytes.Clone(e.Data)
	}
	if err = check(snapshot); err != nil {
		return nil, fmt.Errorf("check trusted history: %w", err)
	}
	return events, nil
}

func (s *Store) beginImport(ctx context.Context, tenant, principal string, check func([]Event) error) (pgx.Tx, []Event, error) {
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
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, importAdmissionLock); err != nil {
		return fail(err)
	}
	return tx, events, nil
}

func importCandidate(st ImportStage, original []byte) (finance.ImportPreview, []byte, error) {
	preview := finance.ParseCSV(st.SourceType, original)
	if preview.OriginalSHA256 != st.OriginalSHA256 {
		return preview, nil, ErrIntegrity
	}
	if !preview.Valid {
		return preview, []byte{}, nil
	}
	manifest, err := finance.EncodeSource(finance.Source{Format: finance.SourceFormat, TenantID: st.TenantID, ID: st.ID, PrincipalID: st.PrincipalID, SourceType: st.SourceType, ParserVersion: preview.ParserVersion, OriginalSHA256: preview.OriginalSHA256, Rows: preview.Rows})
	if err != nil {
		return preview, nil, ErrIntegrity
	}
	return preview, manifest, nil
}

// StageImportChecked has a bounded retry window: unfinalized upload bindings
// expire after 24 hours. Filenames are unsigned display metadata.
func (s *Store) StageImportChecked(ctx context.Context, tenant, principal string, in StageImportInput, check func([]Event) error) (ImportStage, error) {
	if check == nil || !validText(in.RequestID, 128) || (in.SourceType != "invoice" && in.SourceType != "payment") || len(in.Original) > finance.MaxOriginalBytes || len(in.Filename) > 255 || (in.Filename != "" && !validText(in.Filename, 255)) {
		return ImportStage{}, ErrInvalidInput
	}
	in.Original = append([]byte{}, in.Original...)
	tx, events, err := s.beginImport(ctx, tenant, principal, check)
	if err != nil {
		return ImportStage{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	st := ImportStage{TenantID: tenant, PrincipalID: principal, SourceType: in.SourceType, OriginalSHA256: finance.Digest(in.Original)}
	if err = tx.QueryRow(ctx, `SELECT uuidv7()::text`).Scan(&st.ID); err != nil {
		return ImportStage{}, err
	}
	_, manifest, err := importCandidate(st, in.Original)
	if err != nil {
		return ImportStage{}, err
	}
	var id string
	var replay bool
	err = tx.QueryRow(ctx, `SELECT stage_id::text,replay FROM auditproof.stage_import_v1($1,$2,$3,$4,$5,$6,$7::uuid,$8)`, tenant, principal, in.RequestID, in.SourceType, in.Filename, in.Original, st.ID, manifest).Scan(&id, &replay)
	if err != nil {
		return ImportStage{}, importError(err)
	}
	st, _, err = s.readImportInTx(ctx, tx, tenant, principal, id, events)
	if err != nil {
		return ImportStage{}, err
	}
	st.Replay = replay
	if err = tx.Commit(ctx); err != nil {
		return ImportStage{}, err
	}
	return st, nil
}

func (s *Store) ImportStageChecked(ctx context.Context, tenant, principal, id string, check func([]Event) error) (ImportStage, error) {
	tx, events, err := s.beginImport(ctx, tenant, principal, check)
	if err != nil {
		return ImportStage{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	st, _, err := s.readImportInTx(ctx, tx, tenant, principal, id, events)
	if err != nil {
		return ImportStage{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return ImportStage{}, err
	}
	return st, nil
}

func (s *Store) readImportInTx(ctx context.Context, tx pgx.Tx, tenant, principal, id string, events []Event) (ImportStage, []byte, error) {
	if _, err := tx.Exec(ctx, `SELECT auditproof.lock_import_v1($1,$2,$3)`, tenant, principal, id); err != nil {
		return ImportStage{}, nil, importError(err)
	}
	var st ImportStage
	var original []byte
	var accepted *string
	var expired bool
	err := tx.QueryRow(ctx, `SELECT id::text,tenant_id,principal_id,request_id,source_type,filename,original_sha256,manifest_sha256,created_at,expires_at,original,finalized_source_id::text,expires_at<=clock_timestamp() FROM auditproof.import_stages WHERE tenant_id=$1 AND principal_id=$2 AND id::text=$3`, tenant, principal, id).Scan(&st.ID, &st.TenantID, &st.PrincipalID, &st.RequestID, &st.SourceType, &st.Filename, &st.OriginalSHA256, &st.ManifestSHA256, &st.CreatedAt, &st.ExpiresAt, &original, &accepted, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil, ErrImportNotFound
	}
	if err != nil {
		return st, nil, err
	}
	if accepted == nil && expired {
		return st, nil, ErrImportExpired
	}
	if accepted != nil {
		in, _, seq, e := verifyFinanceRecord(ctx, tx, tenant, "source", *accepted, events)
		if e != nil {
			return st, nil, e
		}
		original = in.Original
		if seq < 1 || seq > int64(len(events)) {
			return st, nil, ErrIntegrity
		}
		st.Finalized = &FinanceResult{ID: *accepted, Event: events[seq-1], Replay: true}
	}
	preview, manifest, err := importCandidate(st, original)
	if err != nil {
		return st, nil, err
	}
	st.Preview = preview
	digest := ""
	if preview.Valid {
		digest = finance.Digest(manifest)
	}
	if digest != st.ManifestSHA256 || (accepted != nil && !preview.Valid) {
		return st, nil, ErrIntegrity
	}
	return st, original, nil
}

func (s *Store) FinalizeImportChecked(ctx context.Context, tenant, principal, id, requestID, expectedManifestSHA string, check func([]Event) error) (FinanceResult, error) {
	if check == nil || !validText(requestID, 128) || len(expectedManifestSHA) != 64 {
		return FinanceResult{}, ErrInvalidInput
	}
	tx, events, err := s.beginImport(ctx, tenant, principal, check)
	if err != nil {
		return FinanceResult{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	st, original, err := s.readImportInTx(ctx, tx, tenant, principal, id, events)
	if err != nil {
		return FinanceResult{}, err
	}
	if !st.Preview.Valid {
		return FinanceResult{}, ErrImportInvalid
	}
	if st.ManifestSHA256 != expectedManifestSHA {
		return FinanceResult{}, ErrConflict
	}
	_, manifest, err := importCandidate(st, original)
	if err != nil {
		return FinanceResult{}, err
	}
	in := FinanceInput{RequestID: requestID, Manifest: manifest, Original: original}
	d, err := financeDocument(tenant, in)
	if err != nil {
		return FinanceResult{}, err
	}
	// The tenant lock holds the already checked history stable. The shared helper
	// still verifies that history and all accepted dependencies before writing.
	result, err := s.acceptFinanceInTx(ctx, tx, tenant, in, d, func([]Event) error { return nil })
	if err != nil {
		return FinanceResult{}, err
	}
	if st.Finalized != nil && st.Finalized.ID != result.ID {
		return FinanceResult{}, ErrIntegrity
	}
	if _, err = tx.Exec(ctx, `SELECT auditproof.finish_import_v1($1,$2,$3::uuid,$4,$5::uuid,$6)`, tenant, principal, id, requestID, result.ID, expectedManifestSHA); err != nil {
		return FinanceResult{}, importError(err)
	}
	// Include a newly appended event in the same authority, trust and signer-budget
	// checks before commit. Existing retries remain possible at history capacity.
	if _, err = checkedImportHistory(ctx, tx, tenant, check); err != nil {
		return FinanceResult{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return FinanceResult{}, err
	}
	return result, nil
}
