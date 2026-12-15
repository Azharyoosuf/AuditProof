package integration_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/financeevidence"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/reportevidence"
	"github.com/azharyoosuf/auditproof/internal/reports"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// The external coordinator owns base backups, WAL and selected isolated clusters.
func TestPhysicalRecoveryAcceptance(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_PITR64_DIR")
	if dir == "" {
		t.Skip("requires separately authorized Phase6.4a physical recovery coordinator")
	}
	target, err := url.Parse(os.Getenv("AUDITPROOF_RESTORE64_DATABASE_URL"))
	sourceControl, sourceErr := url.Parse(os.Getenv("AUDITPROOF_TEST_DATABASE_URL"))
	if err != nil || sourceErr != nil || target.Hostname() != "127.0.0.1" || target.Host == sourceControl.Host || target.User == nil || target.Path != "/postgres" {
		t.Fatal("distinct private physical target control URL required")
	}
	f := newRecoveryFixture(t)
	originalAdmin := f.AdminURL
	// Existing fixture cleanup must reconnect only to the original source after
	// the coordinator restores its availability. Defers also cover test failures.
	defer func() { f.AdminURL = originalAdmin }()
	if err = os.Chmod(f.Root, 0700); err != nil {
		t.Fatal("secure recovery artifact root")
	}
	x := fin55SeedNonempty(t, f)
	h := x.HTTP
	source := backup63DB(t, f.AdminURL)
	originalManifest, err := reports.Encode(x.First.Report)
	if err != nil {
		t.Fatal("encode original report")
	}
	baseEvents, err := f.Reader.Records(f.Ctx, f.Tenant)
	if err != nil || len(baseEvents) != 6 {
		t.Fatal("expected six base-backup events")
	}
	backup63Mark(t, dir, "base-ready.json", map[string]any{"source_db": source, "tenant_id": f.Tenant, "base_sequence": len(baseEvents)})
	physical64Wait(t, f.Ctx, dir, "base-backed-up")
	f.Policy.Now = time.Now().UTC()
	h.upload("invoice", "physical64-late-invoice", []byte(strings.Replace(fin55Invoices, "PART,A,2000-01-01,200,INR", "PART,A,2000-01-01,250,INR", 1)))
	command := map[string]string{"request_id": "physical64-amendment", "capture_id": x.CaptureID, "expected_previous_sha256": x.First.ManifestSHA256, "reason": "post-basebackup input recovered through archived WAL"}
	amendment := fin55Report(t, h, h.json("POST", "/api/finance/reports", "checker", command))
	if amendment.Report.Summary == nil || amendment.Report.Summary.DuePaise != "69000" || amendment.Report.Summary.VariancePaise != "19000" || amendment.Report.Version != 2 {
		t.Fatal("literal amended report oracle")
	}
	frozen := f.Sign(t, true)
	frozenBytes, err := signer.EncodeResult(frozen)
	if err != nil {
		t.Fatal("encode pending signer result")
	}
	before := systemRecoverySnapshot(t, f)
	snapshot, err := json.Marshal(before)
	if err != nil {
		t.Fatal("encode exact recovery oracle")
	}
	snapshotSHA := integrationSHA(snapshot)
	acknowledged, err := f.Reader.Records(f.Ctx, f.Tenant)
	if err != nil || len(acknowledged) != 8 {
		t.Fatal("expected eight acknowledged post-backup events")
	}
	last := acknowledged[len(acknowledged)-1]
	protected := faultCurrent(t, f)
	protectedBytes, err := publication.EncodeAccepted(protected)
	if err != nil {
		t.Fatal("encode protected external trust")
	}
	backupDir := filepath.Join(f.Root, "physical64-separate-artifact-backup")
	if err = os.Mkdir(backupDir, 0700); err != nil {
		t.Fatal("create external artifact backup")
	}
	for name, path := range map[string]string{"accepted": f.Journal.Dir, "signer": f.Source.Dir, "custody": f.Custody.Dir, "auth": filepath.Dir(h.policy)} {
		backup63CopyTree(t, path, filepath.Join(backupDir, name))
	}
	keyBackup := filepath.Join(backupDir, "separately-protected-signer.key")
	if err = os.WriteFile(keyBackup, []byte(base64.RawURLEncoding.EncodeToString(f.Private)), 0600); err != nil {
		t.Fatal("backup protected synthetic key")
	}
	pinnedPublic := append(ed25519.PublicKey(nil), f.Private.Public().(ed25519.PublicKey)...)
	backupDir = backup64ProtectArtifacts(t, f.Root, backupDir)
	keyBackup = filepath.Join(backupDir, "separately-protected-signer.key")
	backup63Mark(t, dir, "target-ready.json", map[string]any{"source_db": source, "tenant_id": f.Tenant, "snapshot_sha256": snapshotSHA, "acknowledged_sequence": last.Sequence, "acknowledged_at": last.OccurredAt, "restore_point": "auditproof_pitr64_target"})
	physical64Wait(t, f.Ctx, dir, "target-archived")
	f.Policy.Now = time.Now().UTC()
	// Complete the target's pending work only on the source after the restore
	// point. A later real API upload and its independently retained floor are
	// deliberately excluded from target recovery.
	if _, err = f.Worker(strings.Repeat("5", 64)).RunOnce(f.Ctx); err != nil {
		t.Fatal("complete source frozen publication before sentinel")
	}
	// New input bytes are required: reimporting the original CSV is an
	// idempotent replay, not the later transaction needed by this oracle.
	h.upload("invoice", "physical64-after-target-sentinel", []byte(strings.Replace(fin55Invoices, "PART,A,2000-01-01,200,INR", "PART,A,2000-01-01,300,INR", 1)))
	sentinelEvents, err := f.Reader.Records(f.Ctx, f.Tenant)
	if err != nil || len(sentinelEvents) != 9 {
		t.Fatal("expected later sentinel event")
	}
	newerFloor := faultCurrent(t, f)
	if newerFloor.State.Checkpoint.RecordCount != 9 {
		t.Fatal("sentinel must have independently retained newer floor")
	}
	f.Private = nil
	sentinel := sentinelEvents[len(sentinelEvents)-1]
	sentinelSnapshot, err := json.Marshal(systemRecoverySnapshot(t, f))
	if err != nil {
		t.Fatal("encode sentinel snapshot")
	}
	sentinelRows := make([]map[string]any, 0, len(sentinelEvents))
	for _, event := range sentinelEvents {
		sentinelRows = append(sentinelRows, map[string]any{"id": event.ID, "sequence": event.Sequence, "hash_chain": event.HashChain})
	}
	backup63Mark(t, dir, "sentinel-ready.json", map[string]any{"source_db": source, "sentinel_sequence": sentinel.Sequence, "sentinel_at": sentinel.OccurredAt, "target_sequence": last.Sequence, "snapshot_sha256": integrationSHA(sentinelSnapshot), "events": sentinelRows})
	physical64Wait(t, f.Ctx, dir, "restored")
	f.Policy.Now = time.Now().UTC()
	// The recovery oracle must not be able to query the original store.
	unavailableCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	sourceConn, sourceConnectErr := pgx.Connect(unavailableCtx, originalAdmin)
	cancel()
	if sourceConnectErr == nil {
		sourceConn.Close(context.Background())
		t.Fatal("source database still accessible during physical recovery verification")
	}
	recoveredArtifacts := filepath.Join(f.Root, "physical64-recovered-artifacts")
	if err = os.Mkdir(recoveredArtifacts, 0700); err != nil {
		t.Fatal("create recovered external artifact root")
	}
	for _, name := range []string{"accepted", "signer", "custody", "auth"} {
		backup63CopyTree(t, filepath.Join(backupDir, name), filepath.Join(recoveredArtifacts, name))
	}
	f.Journal.Dir = filepath.Join(recoveredArtifacts, "accepted")
	f.Source.Dir = filepath.Join(recoveredArtifacts, "signer")
	f.Custody.Dir = filepath.Join(recoveredArtifacts, "custody")
	h.policy = filepath.Join(recoveredArtifacts, "auth", filepath.Base(h.policy))
	for n, destination := range []*string{&f.AdminURL, &f.AppURL, &f.ReaderURL, &f.PublisherURL} {
		u, parseErr := url.Parse(*destination)
		if parseErr != nil {
			t.Fatal("invalid source recovery connection")
		}
		u.Host = target.Host
		if n == 0 {
			u.User = target.User
		}
		*destination = u.String()
	}
	f.Reconnect(t)
	h.providers[f.Tenant] = f.Provider
	h.api, err = httpapi.New(httpapiConfigForFin45(h))
	if err != nil {
		t.Fatal("reconstruct physical restored policy API")
	}
	if !reflect.DeepEqual(before, systemRecoverySnapshot(t, f)) {
		t.Fatal("PITR did not restore exact target application tables")
	}
	recovered, err := f.Reader.Records(f.Ctx, f.Tenant)
	if err != nil || !reflect.DeepEqual(acknowledged, recovered) || len(recovered) >= len(sentinelEvents) {
		t.Fatal("post-basebackup acknowledged cohort differs or later sentinel was recovered")
	}
	if err = publication.ValidateHistory(newerFloor, recovered, f.Policy, false); !errors.Is(err, publication.ErrTrust) {
		t.Fatal("target history accepted against newer independent retained floor")
	}
	if now, encodeErr := publication.EncodeAccepted(faultCurrent(t, f)); encodeErr != nil || !bytes.Equal(now, protectedBytes) {
		t.Fatal("recovered matching external trust changed")
	}
	replay := h.json("POST", "/api/finance/reports", "checker", command)
	h.expect(replay, 200)
	var got ledger.ReportResult
	if json.Unmarshal(replay.Body.Bytes(), &got) != nil || !got.Replay || got.Report.ID != amendment.Report.ID || got.ManifestSHA256 != amendment.ManifestSHA256 {
		t.Fatal("restored request replay lost original immutable identity")
	}
	if !reflect.DeepEqual(before, systemRecoverySnapshot(t, f)) {
		t.Fatal("restored replay changed durable state")
	}
	appConn, err := pgx.Connect(f.Ctx, f.AppURL)
	if err != nil {
		t.Fatal("connect recovered restricted role")
	}
	_, denied := appConn.Exec(f.Ctx, `UPDATE auditproof.events SET actor=actor`)
	appConn.Close(f.Ctx)
	var pgError *pgconn.PgError
	if !errors.As(denied, &pgError) || pgError.Code != "42501" {
		t.Fatal("physically recovered runtime gained direct modification")
	}
	f.Private = backup63RecoverKey(t, f.Root, keyBackup, pinnedPublic)
	published, err := f.Worker(strings.Repeat("6", 64)).RunOnce(f.Ctx)
	if err != nil || published.Result == nil {
		t.Fatal("resume physically recovered frozen publication")
	}
	actualFrozen, err := signer.EncodeResult(*published.Result)
	if err != nil || !bytes.Equal(actualFrozen, frozenBytes) {
		t.Fatal("restored publication changed frozen signature bytes")
	}
	idle := f.Sign(t, false)
	if _, err = f.Worker(strings.Repeat("7", 64)).RunOnce(f.Ctx); err != nil {
		t.Fatal("publish new signature using recovered private key")
	}
	view, err := f.Provider.Load(f.Ctx, f.Tenant)
	if err != nil || !reflect.DeepEqual(view.Accepted.State.Checkpoint, idle.State.Checkpoint) {
		t.Fatal("new recovered signature not independently retained")
	}
	for _, item := range []struct{ id, due, variance string }{{x.ReportID, "64000", "14000"}, {amendment.Report.ID, "69000", "19000"}} {
		response := h.request("GET", "/api/finance/reports/"+item.id+"/export", "auditor", "", nil)
		h.expect(response, 200)
		raw := append([]byte(nil), response.Body.Bytes()...)
		bundle, decodeErr := reportevidence.Decode(raw)
		if decodeErr != nil || !reflect.DeepEqual(bundle.Evidence.Accepted.State.Checkpoint, view.Accepted.State.Checkpoint) {
			t.Fatal("physical report proof differs from external trust")
		}
		fin55VerifyCLI(t, f, "verify-report", item.id, raw, "Due="+item.due, "variance="+item.variance)
		if item.id == x.ReportID {
			found := false
			for _, encoded := range bundle.Reports {
				manifest, decodeErr := reports.Decode(encoded)
				if decodeErr != nil {
					t.Fatal("decode original report")
				}
				if manifest.ID == x.ReportID {
					found = bytes.Equal(encoded, originalManifest)
				}
			}
			if !found {
				t.Fatal("physical recovery altered original report manifest")
			}
		}
	}
	runResponse := h.request("GET", "/api/finance/runs/"+x.RunID+"/export", "auditor", "", nil)
	h.expect(runResponse, 200)
	runRaw := append([]byte(nil), runResponse.Body.Bytes()...)
	runBundle, err := financeevidence.Decode(runRaw)
	if err != nil || !reflect.DeepEqual(runBundle.Evidence.Accepted.State.Checkpoint, view.Accepted.State.Checkpoint) {
		t.Fatal("physical financial proof differs from external trust")
	}
	fin55VerifyCLI(t, f, "verify-financial", x.RunID, runRaw, "Due=64000 paise", "applied=50000 paise", "variance=14000 paise")
	h.expect(h.request("GET", "/api/readiness", "auditor", "", nil), 200)
	backup63Mark(t, dir, "verified.json", map[string]any{"acknowledged_sequence": last.Sequence, "acknowledged_at": last.OccurredAt, "recovered_sequence": recovered[len(recovered)-1].Sequence, "recovered_at": recovered[len(recovered)-1].OccurredAt, "base_sequence": len(baseEvents), "post_basebackup_events_recovered": len(recovered) - len(baseEvents), "sentinel_sequence": sentinel.Sequence, "sentinel_excluded": true, "lost_target_cohort_records": 0, "snapshot_sha256": snapshotSHA, "source_unavailable_during_verification": true, "newer_floor_rejected": true, "restricted_roles_recovered": true, "private_key_recovered": true, "new_signature_verified": true, "frozen_result_preserved": true, "financial_report_cli_verified": true, "key_backup_encrypted": true, "physical_power_loss_proven": false})
	physical64Wait(t, f.Ctx, dir, "cleanup-ready")
	f.AdminURL = originalAdmin
	t.Log("PITR64: exact post-basebackup target history recovered in distinct cluster; later sentinel excluded; source unavailable; external trust/key recovery, restricted role/replay/frozen signature and original/amended offline CLI verified. Synthetic local custody/key files; no physical power-loss or production RPO/RTO claim.")
}

func physical64Wait(t *testing.T, ctx context.Context, dir, name string) {
	t.Helper()
	deadline := time.Now().Add(180 * time.Second)
	for {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err == nil {
			if !info.Mode().IsRegular() {
				t.Fatal("invalid physical recovery marker")
			}
			return
		}
		if !os.IsNotExist(err) || ctx.Err() != nil || time.Now().After(deadline) {
			t.Fatal("physical recovery coordinator handshake failed")
		}
		time.Sleep(25 * time.Millisecond)
	}
}
