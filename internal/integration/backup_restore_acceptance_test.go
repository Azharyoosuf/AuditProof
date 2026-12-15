package integration_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/financeevidence"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/reportevidence"
	"github.com/azharyoosuf/auditproof/internal/reports"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"net/http/httptest"
)

// Only the approved coordinator makes archives and creates fresh restore targets.
func TestBackupRestoreAcceptance(t *testing.T) { runBackupRestoreAcceptance(t, false) }

func TestFreshClusterRestoreAcceptance(t *testing.T) {
	if os.Getenv("AUDITPROOF_FRESH64_DIR") == "" {
		t.Skip("requires approved fresh-cluster restore coordinator")
	}
	runBackupRestoreAcceptance(t, true)
}

func runBackupRestoreAcceptance(t *testing.T, fresh bool) {
	dir := os.Getenv("AUDITPROOF_BACKUP63_DIR")
	if dir == "" {
		t.Skip("requires separately authorized Phase6.3 logical backup/restore coordinator")
	}
	f := newRecoveryFixture(t)
	if err := os.Chmod(f.Root, 0700); err != nil {
		t.Fatal("secure synthetic backup root")
	}
	x := fin55SeedNonempty(t, f)
	h := x.HTTP
	source := backup63DB(t, f.AdminURL)
	restored, old, foreign, corrupt := source+"_restore", source+"_old", source+"_foreign", source+"_corrupt"
	original, err := reports.Encode(x.First.Report)
	if err != nil {
		t.Fatal(err)
	}
	early := systemRecoverySnapshot(t, f)
	backup63Mark(t, dir, "early.json", map[string]any{"source_db": source, "tenant_id": f.Tenant, "target_db": old})
	backup63Wait(t, f.Ctx, dir, "early-dumped")
	h.upload("invoice", "backup63-late-invoice", []byte(strings.Replace(fin55Invoices, "PART,A,2000-01-01,200,INR", "PART,A,2000-01-01,250,INR", 1)))
	command := map[string]string{"request_id": "backup63-amendment", "capture_id": x.CaptureID, "expected_previous_sha256": x.First.ManifestSHA256, "reason": "late source restored with evidence"}
	amendment := fin55Report(t, h, h.json("POST", "/api/finance/reports", "checker", command))
	if amendment.Report.Summary == nil || amendment.Report.Summary.DuePaise != "69000" || amendment.Report.Summary.VariancePaise != "19000" || amendment.Report.Version != 2 {
		t.Fatal("literal amendment oracle")
	}
	frozen := f.Sign(t, true)
	frozenBytes, err := signer.EncodeResult(frozen)
	if err != nil {
		t.Fatal(err)
	}
	before := systemRecoverySnapshot(t, f)
	snapshot, _ := json.Marshal(before)
	snapshotSHA := integrationSHA(snapshot)
	acknowledged, err := f.Reader.Records(f.Ctx, f.Tenant)
	if err != nil || len(acknowledged) != 8 {
		t.Fatal("expected eight acknowledged source events")
	}
	last := acknowledged[len(acknowledged)-1]
	protected, err := publication.EncodeAccepted(faultCurrent(t, f))
	if err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(f.Root, "separate-artifact-backup")
	if err = os.Mkdir(backupDir, 0700); err != nil {
		t.Fatal("create separate protected backup")
	}
	for name, path := range map[string]string{"accepted": f.Journal.Dir, "signer": f.Source.Dir, "custody": f.Custody.Dir, "auth": filepath.Dir(h.policy)} {
		backup63CopyTree(t, path, filepath.Join(backupDir, name))
	}
	keyBackup := filepath.Join(backupDir, "separately-protected-signer.key")
	if err = os.WriteFile(keyBackup, []byte(base64.RawURLEncoding.EncodeToString(f.Private)), 0600); err != nil {
		t.Fatal("create protected synthetic key backup")
	}
	if fresh {
		backupDir = backup64ProtectArtifacts(t, f.Root, backupDir)
		keyBackup = filepath.Join(backupDir, "separately-protected-signer.key")
	}
	pinnedPublic := append(ed25519.PublicKey(nil), f.Private.Public().(ed25519.PublicKey)...)
	f.Private = nil

	// A separate valid database with another tenant, not a renamed manifest.
	other := newRecoveryFixture(t)
	const foreignTenant = "foreign-backup63"
	foreignProvider := fin45ForeignProvider(t, other, foreignTenant)
	foreignAPI, err := httpapi.New(httpapi.Config{Store: other.App, Retained: publication.Providers{foreignTenant: foreignProvider}, Credentials: []httpapi.Credential{{TenantID: foreignTenant, Role: "writer", TokenHash: httpapi.TokenHash("synthetic-integration-writer")}}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if err != nil {
		t.Fatal("construct valid foreign tenant API")
	}
	if w := integrationRequest(foreignAPI, "POST", "/api/events", `{"id":"foreign-backup-record","actor":"fixture","action":"append","resource":"foreign-only","data":{}}`); w.Code != 201 {
		t.Fatal("create valid foreign tenant history")
	}
	foreignEvents, err := other.Reader.Records(other.Ctx, foreignTenant)
	if err != nil || len(foreignEvents) != 1 || ledger.VerifyEvents(foreignTenant, foreignEvents) != nil {
		t.Fatal("foreign history is not independently chain-valid")
	}
	backup63Mark(t, dir, "current.json", map[string]any{
		"source_db": source, "tenant_id": f.Tenant, "target_db": restored, "old_db": old,
		"foreign_source_db": backup63DB(t, other.AdminURL), "foreign_tenant_id": foreignTenant,
		"foreign_target_db": foreign, "corrupt_db": corrupt, "snapshot_sha256": snapshotSHA,
		"acknowledged_sequence": last.Sequence, "acknowledged_at": last.OccurredAt,
	})
	backup63Wait(t, f.Ctx, dir, "restored")
	var restoreMetadata map[string]any
	restoredRaw, err := os.ReadFile(filepath.Join(dir, "restored.json"))
	if err != nil || json.Unmarshal(restoredRaw, &restoreMetadata) != nil {
		t.Fatal("restore metadata required before acceptance")
	}

	// Recover files into fresh paths. Providers below use these copies exclusively.
	recoveredArtifacts := filepath.Join(f.Root, "recovered-artifacts")
	if err = os.Mkdir(recoveredArtifacts, 0700); err != nil {
		t.Fatal("create recovered public-artifact root")
	}
	for _, name := range []string{"accepted", "signer", "custody", "auth"} {
		backup63CopyTree(t, filepath.Join(backupDir, name), filepath.Join(recoveredArtifacts, name))
	}
	f.Journal.Dir = filepath.Join(recoveredArtifacts, "accepted")
	f.Source.Dir = filepath.Join(recoveredArtifacts, "signer")
	f.Custody.Dir = filepath.Join(recoveredArtifacts, "custody")
	h.policy = filepath.Join(recoveredArtifacts, "auth", filepath.Base(h.policy))
	if fresh {
		backup64SwitchCluster(t, f)
		// Exercise recovered original credentials before provisioning new logins.
		backup63Reconnect(t, f, h, restored)
	}
	backup63FreshLogins(t, f)
	backup63Reconnect(t, f, h, restored)
	if !reflect.DeepEqual(before, systemRecoverySnapshot(t, f)) {
		t.Fatal("fresh logical restore differs from all-table snapshot")
	}
	if now, err := publication.EncodeAccepted(faultCurrent(t, f)); err != nil || !bytes.Equal(protected, now) {
		t.Fatal("recovered external trust changed")
	}
	checkReplay := func(body map[string]string, expected ledger.ReportResult) {
		t.Helper()
		w := h.json("POST", "/api/finance/reports", "checker", body)
		h.expect(w, 200)
		var got ledger.ReportResult
		if json.Unmarshal(w.Body.Bytes(), &got) != nil || !got.Replay || got.Report.ID != expected.Report.ID || got.ManifestSHA256 != expected.ManifestSHA256 || !reflect.DeepEqual(got.Report, expected.Report) {
			t.Fatal("restored immutable command replay changed identity")
		}
	}
	checkReplay(map[string]string{"request_id": "fin55-first", "capture_id": x.CaptureID, "expected_previous_sha256": "", "reason": ""}, x.First)
	checkReplay(command, amendment)
	if !reflect.DeepEqual(before, systemRecoverySnapshot(t, f)) {
		t.Fatal("restored replays inserted or changed durable state")
	}
	appConn, err := pgx.Connect(f.Ctx, f.AppURL)
	if err != nil {
		t.Fatal("connect fresh restricted restored app")
	}
	_, deniedDML := appConn.Exec(f.Ctx, `UPDATE auditproof.events SET actor=actor`)
	appConn.Close(f.Ctx)
	var pgError *pgconn.PgError
	if !errors.As(deniedDML, &pgError) || pgError.Code != "42501" {
		t.Fatal("restored runtime gained direct history modification")
	}
	key := backup63RecoverKey(t, f.Root, keyBackup, pinnedPublic)
	f.Private = key
	published, err := f.Worker(strings.Repeat("3", 64)).RunOnce(f.Ctx)
	if err != nil || published.Result == nil {
		t.Fatal("frozen pending publication failed after restore")
	}
	actualFrozen, err := signer.EncodeResult(*published.Result)
	if err != nil || !bytes.Equal(frozenBytes, actualFrozen) {
		t.Fatal("restored frozen signer result changed")
	}
	// Sign an idle observation using the recovered private key, then verify it live.
	idle := f.Sign(t, false)
	if _, err = f.Worker(strings.Repeat("4", 64)).RunOnce(f.Ctx); err != nil {
		t.Fatal("recovered key could not publish a new signed observation")
	}
	view, err := f.Provider.Load(f.Ctx, f.Tenant)
	if err != nil || !reflect.DeepEqual(view.Accepted.State.Checkpoint, idle.State.Checkpoint) {
		t.Fatal("recovered key observation was not retained")
	}
	export := func(path string) []byte {
		t.Helper()
		w := h.request("GET", path, "auditor", "", nil)
		h.expect(w, 200)
		return append([]byte(nil), w.Body.Bytes()...)
	}
	for _, item := range []struct{ id, due, variance string }{{x.ReportID, "64000", "14000"}, {amendment.Report.ID, "69000", "19000"}} {
		raw := export("/api/finance/reports/" + item.id + "/export")
		bundle, err := reportevidence.Decode(raw)
		if err != nil || !reflect.DeepEqual(bundle.Evidence.Accepted.State.Checkpoint, view.Accepted.State.Checkpoint) {
			t.Fatal("restored report checkpoint differs from independent protected journal")
		}
		fin55VerifyCLI(t, f, "verify-report", item.id, raw, "Due="+item.due, "variance="+item.variance)
		if item.id == x.ReportID {
			found := false
			for _, manifest := range bundle.Reports {
				decoded, err := reports.Decode(manifest)
				if err != nil {
					t.Fatal("invalid restored report manifest")
				}
				if decoded.ID == x.ReportID {
					found = bytes.Equal(manifest, original)
				}
			}
			if !found {
				t.Fatal("original report manifest changed after restore")
			}
		}
	}
	runRaw := export("/api/finance/runs/" + x.RunID + "/export")
	runBundle, err := financeevidence.Decode(runRaw)
	if err != nil || !reflect.DeepEqual(runBundle.Evidence.Accepted.State.Checkpoint, view.Accepted.State.Checkpoint) {
		t.Fatal("restored financial checkpoint differs from protected journal")
	}
	fin55VerifyCLI(t, f, "verify-financial", x.RunID, runRaw, "Due=64000 paise", "applied=50000 paise", "variance=14000 paise")
	h.expect(h.request("GET", "/api/readiness", "auditor", "", nil), 200)
	h.expect(h.request("GET", "/api/finance/reports/"+x.ReportID+"/export", "preparer", "", nil), 403)
	for n, c := range h.credentials {
		if c.PrincipalID == "checker" {
			h.credentials[n].Revoked = true
			break
		}
	}
	h.save()
	h.expect(h.json("POST", "/api/finance/reports", "checker", command), 401)

	backup63Reconnect(t, f, h, old)
	if !reflect.DeepEqual(early, systemRecoverySnapshot(t, f)) {
		t.Fatal("earlier backup did not restore its complete known snapshot")
	}
	oldEvents, err := f.Reader.Records(f.Ctx, f.Tenant)
	if err != nil || ledger.VerifyEvents(f.Tenant, oldEvents) != nil || len(oldEvents) >= len(acknowledged) {
		t.Fatal("old archive must contain a valid earlier history")
	}
	if err = publication.ValidateHistory(view.Accepted, oldEvents, view.Policy, false); !errors.Is(err, publication.ErrTrust) {
		t.Fatal("old archive was not rejected against independently retained history")
	}
	for _, path := range []string{"/api/readiness", "/api/finance/reports/" + x.ReportID + "/export"} {
		w := h.request("GET", path, "auditor", "", nil)
		if w.Code != 409 && w.Code != 503 {
			t.Fatal("old archive returned apparently ready evidence")
		}
	}
	backup63Reconnect(t, f, h, foreign)
	restoredForeign, err := f.Reader.Records(f.Ctx, foreignTenant)
	if err != nil || !reflect.DeepEqual(restoredForeign, foreignEvents) || ledger.VerifyEvents(foreignTenant, restoredForeign) != nil {
		t.Fatal("foreign archive must restore complete valid foreign history")
	}
	for _, path := range []string{"/api/readiness", "/api/finance/reports/" + x.ReportID + "/export"} {
		w := h.request("GET", path, "auditor", "", nil)
		if w.Code != 409 && w.Code != 503 {
			t.Fatal("wrong tenant archive accepted as expected tenant")
		}
	}
	partialURL := backup63URL(t, f.AdminURL, corrupt)
	partial, err := pgx.Connect(f.Ctx, partialURL)
	if err != nil {
		t.Fatal("corrupt negative target must exist")
	}
	saved := f.Admin
	f.Admin = partial
	partialRows := systemRecoverySnapshot(t, f)
	f.Admin = saved
	partial.Close(f.Ctx)
	if reflect.DeepEqual(before, partialRows) {
		t.Fatal("truncated archive was accepted as complete data")
	}
	partialApp, err := ledger.New(f.Ctx, backup63URL(t, f.AppURL, corrupt))
	if err == nil {
		cfg := httpapiConfigForFin45(h)
		cfg.Store = partialApp
		api, makeErr := httpapi.New(cfg)
		if makeErr != nil {
			t.Fatal("partial schema API setup failure is not a trust result")
		}
		request := httptest.NewRequest("GET", "http://localhost/api/readiness", nil)
		request.Header.Set("Authorization", "Bearer fin45-auditor")
		response := httptest.NewRecorder()
		api.ServeHTTP(response, request)
		partialApp.Close()
		if response.Code != 409 && response.Code != 503 {
			t.Fatal("partial archive unexpectedly ready")
		}
	} else {
		var schemaError *pgconn.PgError
		if !strings.Contains(err.Error(), "controlled-append migration") && (!errors.As(err, &schemaError) || (schemaError.Code != "42P01" && schemaError.Code != "42883" && schemaError.Code != "42501")) {
			t.Fatal("partial restore startup failed for an unrelated reason")
		}
	}
	backup63Reconnect(t, f, h, restored)
	final, err := f.Reader.Records(f.Ctx, f.Tenant)
	if err != nil || !reflect.DeepEqual(final, acknowledged) {
		t.Fatal("restored acknowledged cohort lost or changed an event")
	}
	h.expect(h.request("GET", "/api/readiness", "auditor", "", nil), 200)
	backup63Mark(t, dir, "verified.json", map[string]any{
		"recovered_sequence": final[len(final)-1].Sequence, "recovered_at": final[len(final)-1].OccurredAt,
		"acknowledged_sequence": last.Sequence, "acknowledged_at": last.OccurredAt, "lost_count": 0,
		"snapshot_sha256": snapshotSHA, "private_key_recovered": true, "new_signature_verified": true,
		"wrong_tenant_rejected": true, "old_backup_rejected": true, "corrupt_partial_rejected": true,
		"snapshot_cohort_only": true, "fresh_cluster": fresh, "key_backup_encrypted": fresh,
	})
	if fresh {
		t.Log("BACKUP64: fresh cluster with recovered global roles and authenticated encrypted database/artifact/key backups; remaining same-host custody/systemd/PITR limits remain explicit")
	} else {
		t.Log("BACKUP63: exact fresh-database logical restore, new restricted logins, original retries, protected artifact/key recovery and new signing, frozen publication, report/financial source CLI verification; valid old/foreign and partial corrupt archives rejected. Same cluster/global roles retained; no encrypted-key custody or PITR claim.")
	}
}
