package integration_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

// This combines named HTTP access, restricted PostgreSQL, actual signer/offline
// executables and the publication worker. Durable custody is a local TEST FAKE;
// this test makes no AWS, WORM or independent-administration claim.
func TestComponentInteractionPipeline(t *testing.T) {
	f := newRecoveryFixture(t)
	binary := func(variable, name string) string {
		t.Helper()
		_, source, _, ok := runtime.Caller(0)
		if !ok {
			t.Fatal("resolve interaction test source")
		}
		root := filepath.Clean(filepath.Join(filepath.Dir(source), "..", ".."))
		path := os.Getenv(variable)
		if path == "" {
			path = filepath.Join(t.TempDir(), name)
			cmd := exec.CommandContext(f.Ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", path, "./cmd/"+name)
			cmd.Dir = root
			if _, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("build current-source %s failed", name)
			}
		}
		path, err := filepath.Abs(path)
		if err != nil {
			t.Fatal("resolve interaction binary")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read actual %s executable", name)
		}
		t.Logf("actual %s executable SHA256=%s (explicit override=%v)", name, integrationSHA(raw), os.Getenv(variable) != "")
		return path
	}
	signerBinary := binary("AUDITPROOF_INTERACTION_SIGNER_BINARY", "auditproof-signer")
	verifierBinary := binary("AUDITPROOF_INTERACTION_VERIFIER_BINARY", "auditproof")
	policyDir := filepath.Join(f.Root, "operator-policy")
	if err := os.Mkdir(policyDir, 0700); err != nil {
		t.Fatal(err)
	}
	policyPath := filepath.Join(policyDir, "auth.json")
	machine, rotated, reviewer := "synthetic-interaction-machine", "synthetic-interaction-rotated", "synthetic-interaction-reviewer"
	if err := httpapi.UpdatePolicyFile(f.Ctx, policyPath, func(p *httpapi.AuthFile) error {
		p.Credentials = []httpapi.Credential{
			{TenantID: f.Tenant, PrincipalID: "pipeline-machine", Kind: "machine", Scopes: []string{"events:append"}, TokenHash: httpapi.TokenHash(machine)},
			{TenantID: f.Tenant, PrincipalID: "pipeline-reviewer", Kind: "human", Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash(reviewer)},
			{TenantID: "foreign-pipeline", PrincipalID: "foreign-reviewer", Kind: "human", Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash("synthetic-interaction-foreign")},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	server, err := httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, PolicySource: httpapi.FilePolicy{Path: policyPath}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s status=%d want=%d", method, path, w.Code, want)
		}
		return w
	}
	counts := func(events, pending, completed int64) {
		t.Helper()
		e, p, c := f.Counts(t)
		if e != events || p != pending || c != completed {
			t.Fatalf("accounting got events/pending/completions=%d/%d/%d want=%d/%d/%d", e, p, c, events, pending, completed)
		}
	}
	status := func(retained, pending int64) {
		t.Helper()
		w := request("GET", "/api/status", "", reviewer, 200)
		var s struct {
			Unanchored   int64            `json:"unanchored_count"`
			Independent  bool             `json:"independent_custody_verified"`
			Checkpoint   proof.Checkpoint `json:"checkpoint"`
			Verification struct {
				Valid bool `json:"valid"`
			} `json:"verification"`
		}
		if json.Unmarshal(w.Body.Bytes(), &s) != nil || !s.Verification.Valid || s.Independent || s.Unanchored != pending || s.Checkpoint.RecordCount != retained {
			t.Fatal("named reviewer retained status/accounting mismatch")
		}
	}
	body := `{"id":"interaction-exact","actor":"source-assertion","action":"pipeline.append","resource":"synthetic","data":{"large":9007199254740993,"decimal":1.2300,"tiny":1e-30}}`
	forged := strings.TrimSuffix(body, "}") + `,"tenant_id":"foreign-pipeline"}`
	request("POST", "/api/events", forged, machine, 400)
	counts(0, 0, 0)
	first := request("POST", "/api/events", body, machine, 201)
	retry := request("POST", "/api/events", body, machine, 201)
	if !bytes.Equal(first.Body.Bytes(), retry.Body.Bytes()) {
		t.Fatal("idempotent HTTP retry changed committed event")
	}
	events, err := f.Reader.ReaderSnapshot(f.Ctx, f.Tenant, 10000, 16<<20)
	if err != nil || len(events) != 1 {
		t.Fatal("restricted reader did not observe exactly one committed event")
	}
	event := events[0]
	if event.TenantID != f.Tenant || event.Sequence != 1 || event.ID != "interaction-exact" || !strings.Contains(string(event.Data), "9007199254740993") {
		t.Fatal("server tenant/sequence/exact number binding lost")
	}
	var numbers map[string]json.Number
	if json.Unmarshal(event.Data, &numbers) != nil || numbers["decimal"].String() != "1.2300" || numbers["tiny"].String() != "1e-30" {
		t.Fatal("exact JSON numeric lexemes changed across HTTP/PostgreSQL")
	}
	counts(1, 1, 0)
	status(0, 1)
	// Live policy checks must precede reuse of an existing idempotency record.
	if err = httpapi.UpdatePolicyFile(f.Ctx, policyPath, func(p *httpapi.AuthFile) error { p.Credentials[0].TokenHash = httpapi.TokenHash(rotated); return nil }); err != nil {
		t.Fatal(err)
	}
	request("POST", "/api/events", body, machine, 401)
	request("POST", "/api/events", body, rotated, 201)
	if err = httpapi.UpdatePolicyFile(f.Ctx, policyPath, func(p *httpapi.AuthFile) error { p.Credentials[0].Revoked = true; return nil }); err != nil {
		t.Fatal(err)
	}
	request("POST", "/api/events", body, rotated, 401)
	counts(1, 1, 0)
	foreign := request("GET", "/api/events?tenant_id="+f.Tenant, "", "synthetic-interaction-foreign", 200)
	if strings.Contains(foreign.Body.String(), event.ID) {
		t.Fatal("foreign reviewer read tenant history")
	}
	request("GET", "/api/export", "", rotated, 401)

	ringBytes, err := truststate.EncodeKeyring(f.Policy.Keyring)
	if err != nil {
		t.Fatal(err)
	}
	ringPath, keyPath := filepath.Join(f.Root, "pinned-public-keyring.json"), filepath.Join(f.Root, "synthetic-private.key")
	if err = os.WriteFile(ringPath, ringBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(keyPath, []byte(base64.RawURLEncoding.EncodeToString(f.Private)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	policySHA := integrationSHA(ringBytes)
	sign := func(previous string) signer.Result {
		t.Helper()
		issued := proof.NormalizeTimestampUTC(time.Now()).Format(time.RFC3339Nano)
		args := []string{"sign", "--tenant", f.Tenant, "--keyring", ringPath, "--policy-sha", policySHA, "--private-key", keyPath, "--state-dir", f.Source.Dir, "--expected-state-sha", previous, "--issued-at", issued, "--max-age", "1h"}
		run := func() []byte {
			cmd := exec.CommandContext(f.Ctx, signerBinary, args...)
			cmd.Env = []string{"AUDITPROOF_SIGNER_DATABASE_URL=" + f.ReaderURL}
			out, err := cmd.Output()
			if err != nil {
				t.Fatal("actual signer executable failed (child diagnostics withheld to protect credentials)")
			}
			return out
		}
		var output struct {
			Status   string         `json:"status"`
			Live     bool           `json:"live"`
			StateSHA string         `json:"state_sha256"`
			Result   *signer.Result `json:"result"`
		}
		if json.Unmarshal(run(), &output) != nil || output.Result == nil || output.Status != "locally_signed_pending_custody" || !output.Live {
			t.Fatal("actual signer output missing pending/live frozen result")
		}
		result := *output.Result
		frozen, err := signer.EncodeResult(result)
		if err != nil {
			t.Fatal(err)
		}
		if output.StateSHA != integrationStateSHA(t, result.State) {
			t.Fatal("signer state digest disagrees")
		}
		var replay struct {
			Result *signer.Result `json:"result"`
		}
		if json.Unmarshal(run(), &replay) != nil || replay.Result == nil {
			t.Fatal("actual signer retry failed")
		}
		again, err := signer.EncodeResult(*replay.Result)
		saved, readErr := f.Source.Result(previous, policySHA)
		savedBytes, encodeErr := signer.EncodeResult(saved)
		if err != nil || readErr != nil || encodeErr != nil || !bytes.Equal(frozen, again) || !bytes.Equal(frozen, savedBytes) {
			t.Fatal("signer retry/public result changed frozen bytes")
		}
		return result
	}
	expectedMinimumCycle := int64(2) // Independently expected genesis cycle + one accepted event.
	result := sign(f.GenesisStateSHA)
	if len(result.Receipts) != 1 || result.Receipts[0].Payload.EventID != event.ID || result.State.Checkpoint.HeadHash != event.HashChain || result.State.Checkpoint.RecordCount != 1 {
		t.Fatal("actual signer did not commit exact accepted history")
	}
	worker := f.Worker(strings.Repeat("c", 64))
	beforeObjects := f.Custody.Writes()
	f.Custody.SetUnavailable(true)
	if _, err = worker.RunOnce(f.Ctx); err == nil {
		t.Fatal("custody outage falsely completed publication")
	}
	counts(1, 1, 0)
	current, err := f.Journal.Current(f.Ctx, f.Tenant)
	if err != nil || integrationStateSHA(t, current.State) != f.GenesisStateSHA || f.Custody.Writes() != beforeObjects {
		t.Fatal("outage advanced accepted journal or custody objects")
	}
	f.Custody.SetUnavailable(false)
	accepted, err := worker.RunOnce(f.Ctx)
	if err != nil {
		t.Fatal("publication recovery failed", err)
	}
	counts(1, 0, 1)
	status(1, 0)
	frozen, _ := signer.EncodeResult(result)
	acceptedResult, err := signer.EncodeResult(*accepted.Result)
	if err != nil || !bytes.Equal(frozen, acceptedResult) || integrationStateSHA(t, accepted.State) != integrationStateSHA(t, result.State) {
		t.Fatal("publisher did not consume exact frozen signer result")
	}
	checkRefs := func(a publication.Accepted) {
		t.Helper()
		stateBytes, _ := truststate.Encode(a.State)
		receiptBytes, _ := receipts.Encode(a.Receipt)
		resultBytes, _ := signer.EncodeResult(*a.Result)
		expected := map[string][]byte{"keyring": ringBytes, "state": stateBytes, "receipt": receiptBytes, "result": resultBytes}
		if len(a.References) != len(expected) {
			t.Fatal("missing retained references")
		}
		for _, ref := range a.References {
			want, ok := expected[ref.Kind]
			if !ok {
				t.Fatal("duplicate/unexpected retained kind")
			}
			delete(expected, ref.Kind)
			actual, e := f.Custody.Verify(f.Ctx, ref.Reference, ref.SHA256, f.Until)
			if e != nil || ref.SHA256 != integrationSHA(want) || !bytes.Equal(actual, want) {
				t.Fatal("custody reference does not name exact signer artifact")
			}
		}
	}
	checkRefs(accepted)
	if f.Custody.Writes() != beforeObjects+3 {
		t.Fatal("event publication duplicated unchanged keyring or omitted new artifacts")
	}
	objects := f.Custody.Writes()
	acceptedBytes, _ := publication.EncodeAccepted(accepted)
	if _, err = worker.RunOnce(f.Ctx); err == nil {
		t.Fatal("worker invented unsigned idle completion")
	}
	counts(1, 0, 1)
	current, err = f.Journal.Current(f.Ctx, f.Tenant)
	currentBytes, _ := publication.EncodeAccepted(current)
	if err != nil || !bytes.Equal(acceptedBytes, currentBytes) || f.Custody.Writes() != objects {
		t.Fatal("worker retry changed accepted bytes/refs/objects")
	}

	export := request("GET", "/api/export", "", reviewer, 200)
	var bundle publication.Bundle
	if json.Unmarshal(export.Body.Bytes(), &bundle) != nil || !reflect.DeepEqual(bundle.Events, events) {
		t.Fatal("reviewer export disagrees with restricted PostgreSQL snapshot")
	}
	exportedAccepted, _ := publication.EncodeAccepted(bundle.Accepted)
	if !bytes.Equal(exportedAccepted, acceptedBytes) {
		t.Fatal("reviewer export changed accepted result or references")
	}
	bundlePath := filepath.Join(f.Root, "retained-export.json")
	if err = os.WriteFile(bundlePath, export.Body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	verify := func(path string, floor int64, want bool) {
		t.Helper()
		cmd := exec.CommandContext(f.Ctx, verifierBinary, "verify-retained", "--bundle", path, "--tenant", f.Tenant, "--keyring", ringPath, "--policy-sha", policySHA, "--min-sequence", strconv.FormatInt(floor, 10))
		cmd.Env = []string{}
		out, e := cmd.Output()
		if (e == nil) != want {
			t.Fatalf("actual offline verifier acceptance=%v want=%v", e == nil, want)
		}
		if want && !strings.Contains(string(out), "Verified 1 historical retained events.") {
			t.Fatal("offline verifier count mismatch")
		}
	}
	verify(bundlePath, expectedMinimumCycle, true)
	verify(bundlePath, expectedMinimumCycle+1, false)
	bundle.Events[0].Actor = "tampered-actor"
	tampered, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	tamperPath := filepath.Join(f.Root, "tampered-export.json")
	if err = os.WriteFile(tamperPath, tampered, 0600); err != nil {
		t.Fatal(err)
	}
	verify(tamperPath, expectedMinimumCycle, false)

	idle := sign(integrationStateSHA(t, accepted.State))
	if len(idle.Receipts) != 0 || idle.State.Receipt != accepted.State.Receipt || idle.State.Checkpoint.RecordCount != 1 || idle.State.Checkpoint.HeadHash != event.HashChain || idle.State.Checkpoint.Sequence != accepted.State.Checkpoint.Sequence+1 {
		t.Fatal("idle signer renewal invented receipt/history or failed to advance cycle")
	}
	renewed, err := worker.RunOnce(f.Ctx)
	if err != nil {
		t.Fatal("idle publication failed", err)
	}
	counts(1, 0, 2)
	status(1, 0)
	checkRefs(renewed)
	afterIdle, snapshotErr := f.Reader.ReaderSnapshot(f.Ctx, f.Tenant, 10000, 16<<20)
	if snapshotErr != nil || !reflect.DeepEqual(afterIdle, events) || renewed.Receipt != accepted.Receipt {
		t.Fatal("idle renewal changed event prefix or retained receipt")
	}
	if f.Custody.Writes() != objects+2 {
		t.Fatal("idle renewal duplicated receipt/keyring or omitted state/result")
	}
	// The independent expected floor advances from genesis through one event
	// publication and one idle renewal; it is never inferred from an export.
	expectedRenewedMinimumCycle := int64(3)
	renewedExport := request("GET", "/api/export", "", reviewer, 200)
	var renewedBundle publication.Bundle
	if json.Unmarshal(renewedExport.Body.Bytes(), &renewedBundle) != nil || !reflect.DeepEqual(renewedBundle.Events, events) || renewedBundle.Accepted.Receipt != accepted.Receipt {
		t.Fatal("post-idle reviewer export changed event prefix or retained receipt")
	}
	renewedBytes, encodeErr := publication.EncodeAccepted(renewed)
	exportedRenewedBytes, exportEncodeErr := publication.EncodeAccepted(renewedBundle.Accepted)
	if encodeErr != nil || exportEncodeErr != nil || !bytes.Equal(renewedBytes, exportedRenewedBytes) {
		t.Fatal("post-idle reviewer export disagrees with renewed accepted state/result/references")
	}
	renewedPath := filepath.Join(f.Root, "renewed-retained-export.json")
	if err = os.WriteFile(renewedPath, renewedExport.Body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	verify(renewedPath, expectedRenewedMinimumCycle, true)
	verify(bundlePath, expectedRenewedMinimumCycle, false)
	t.Log(fmt.Sprintf("MX1/MX2: named FilePolicy → HTTP exact JSON/retry → restricted PostgreSQL → actual signer → worker/test-only durable custody → reviewer export → actual offline verifier; 1 event, 2 completions, %d immutable test objects", f.Custody.Writes()))
}
