package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/financeevidence"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/signer"
)

type fin45RestartStore struct {
	*ledger.Store
	ready   chan struct{}
	release chan struct{}
}

func (s *fin45RestartStore) CreateRunChecked(ctx context.Context, tenant, principal string, in ledger.RunCommand, check func([]ledger.Event) error) (ledger.FinanceResult, error) {
	calls := 0
	firstCount := 0
	return s.Store.CreateRunChecked(ctx, tenant, principal, in, func(events []ledger.Event) error {
		if e := check(events); e != nil {
			return e
		}
		calls++
		if calls == 1 {
			firstCount = len(events)
		}
		if calls == 2 {
			if len(events) != firstCount+1 {
				return ledger.ErrIntegrity
			}
			close(s.ready)
			select {
			case <-s.release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
}

// Only the external approved-fixture coordinator operates Docker. This test
// declares exact handshakes and asserts durable financial state, not power loss.
func TestFinancialDatabaseRestart(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_FIN45_RESTART_DIR")
	if dir == "" {
		t.Skip("requires separately coordinated approved financial PostgreSQL crash/restart")
	}
	f := fin45NewFixture(t)
	rf := f.F
	for _, setting := range []string{"fsync", "synchronous_commit", "full_page_writes"} {
		var value string
		if e := rf.Admin.QueryRow(rf.Ctx, "SHOW "+setting).Scan(&value); e != nil || value != "on" {
			t.Fatalf("durability setting %s noton", setting)
		}
	}
	anchor := func() {
		t.Helper()
		rf.Sign(t, true)
		if _, e := rf.Worker(strings.Repeat("e", 64)).RunOnce(rf.Ctx); e != nil {
			t.Fatal("financial restart fixture publication", e)
		}
	}
	commands := []fin45Command{}
	invStage := f.Stage(t, "invoice", "restart-invoice-stage")
	invBody := map[string]string{"request_id": "restart-invoice-finalize", "expected_manifest_sha256": invStage.ManifestSHA256}
	invoice := f.JSON(t, "maker", "/api/finance/imports/"+invStage.ID+"/finalize", invBody, 201)
	commands = append(commands, fin45Command{"maker", "/api/finance/imports/" + invStage.ID + "/finalize", invBody, invStage.ID, "source"})
	anchor()
	payStage := f.Stage(t, "payment", "restart-payment-stage")
	payBody := map[string]string{"request_id": "restart-payment-finalize", "expected_manifest_sha256": payStage.ManifestSHA256}
	payment := f.JSON(t, "maker", "/api/finance/imports/"+payStage.ID+"/finalize", payBody, 201)
	commands = append(commands, fin45Command{"maker", "/api/finance/imports/" + payStage.ID + "/finalize", payBody, payStage.ID, "source"})
	anchor()
	runBody := map[string]string{"request_id": "restart-run", "invoice_source_id": invoice.ID, "payment_source_id": payment.ID, "invoice_from": "2026-01-01", "invoice_to": "2026-02-01", "payments_before": "2026-02-01"}
	run := f.JSON(t, "maker", "/api/finance/runs", runBody, 201)
	commands = append(commands, fin45Command{"maker", "/api/finance/runs", runBody, "", "run"})
	anchor()
	path := "/api/finance/runs/" + run.ID
	proposalBody := fin45ReviewBody("restart-proposal", "", "proposal", "", "", "Pending bill difference")
	proposal := f.JSON(t, "maker", path+"/reviews", proposalBody, 201)
	commands = append(commands, fin45Command{"maker", path + "/reviews", proposalBody, "", "review"})
	anchor()
	dispositionBody := fin45ReviewBody("restart-disposition", f.State(t, run.ID).ReviewHeadSHA256, "disposition", proposal.ID, "needs_information", "Unresolved after review")
	disposition := f.JSON(t, "checker", path+"/reviews", dispositionBody, 201)
	commands = append(commands, fin45Command{"checker", path + "/reviews", dispositionBody, "", "review"})
	anchor()
	approvalBody := map[string]string{"request_id": "restart-approval", "expected_review_sha256": f.State(t, run.ID).ReviewHeadSHA256, "reason": "Reviewed with unresolved difference"}
	approval := f.JSON(t, "checker", path+"/approvals", approvalBody, 201)
	commands = append(commands, fin45Command{"checker", path + "/approvals", approvalBody, "", "approval"})
	abandoned := f.Stage(t, "invoice", "restart-abandoned-draft")
	frozen := rf.Sign(t, true)
	frozenBytes, e := signer.EncodeResult(frozen)
	if e != nil {
		t.Fatal(e)
	}
	pointerBefore, e := publication.EncodeAccepted(faultCurrent(t, rf))
	if e != nil {
		t.Fatal(e)
	}
	before := fin45Snapshot(t, f)
	faultCounts(t, rf, 6, 1, 5)
	expected := []fin45Response{invoice, payment, run, proposal, disposition, approval}
	var releaseOnce sync.Once
	blocker := &fin45RestartStore{Store: rf.App, ready: make(chan struct{}), release: make(chan struct{})}
	t.Cleanup(func() { releaseOnce.Do(func() { close(blocker.release) }) })
	api, e := httpapi.New(httpapi.Config{Store: blocker, PolicySource: httpapi.FilePolicy{Path: f.PolicyPath}, Retained: publication.Providers{rf.Tenant: rf.Provider}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}
	pendingBody := map[string]string{"request_id": "restart-uncommitted-run", "invoice_source_id": invoice.ID, "payment_source_id": payment.ID, "invoice_from": "2026-01-01", "invoice_to": "2026-02-01", "payments_before": "2026-02-01"}
	pendingJSON, _ := json.Marshal(pendingBody)
	response := make(chan int, 1)
	go func() {
		r := httptest.NewRequest("POST", "http://localhost/api/finance/runs", bytes.NewReader(pendingJSON))
		r.Header.Set("Authorization", "Bearer fin45-maker")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		response <- w.Code
	}()
	select {
	case <-blocker.ready:
	case <-time.After(10 * time.Second):
		t.Fatal("financial uncommitted postcheck boundary missing")
	}
	mark := func(name string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(dir, name), []byte("ready\n"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	wait := func(name string) {
		t.Helper()
		deadline := time.Now().Add(50 * time.Second)
		for {
			if _, e := os.Stat(filepath.Join(dir, name)); e == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("financial restart coordinator timeout: %s", name)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	mark("ready")
	wait("down")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	downReq := httptest.NewRequest("GET", "http://localhost"+path, nil).WithContext(ctx)
	downReq.Header.Set("Authorization", "Bearer fin45-auditor")
	down := httptest.NewRecorder()
	f.Server(t).ServeHTTP(down, downReq)
	cancel()
	if down.Code != 503 || bytes.Contains(down.Body.Bytes(), []byte("10000")) {
		t.Fatal("financial DBoutage did not failclosed")
	}
	mark("down-checked")
	wait("restarted")
	releaseOnce.Do(func() { close(blocker.release) })
	select {
	case code := <-response:
		if code != 503 {
			t.Fatalf("uncommitted financial request status%d after databasekill", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("financial command didnot observe aborted database transaction")
	}
	var endpoint struct {
		Port string `json:"port"`
	}
	marker, e := os.ReadFile(filepath.Join(dir, "restarted.json"))
	if e != nil || json.Unmarshal(marker, &endpoint) != nil || endpoint.Port == "" {
		t.Fatal("missing approved restart endpoint")
	}
	portNumber, parseErr := strconv.Atoi(endpoint.Port)
	if parseErr != nil || portNumber < 1 || portNumber > 65535 {
		t.Fatal("invalid approved restart port")
	}
	for _, target := range []*string{&rf.AdminURL, &rf.AppURL, &rf.ReaderURL, &rf.PublisherURL} {
		u, e := url.Parse(*target)
		if e != nil {
			t.Fatal("invalid private fixture URL")
		}
		u.Host = net.JoinHostPort("127.0.0.1", endpoint.Port)
		*target = u.String()
	}
	rf.Reconnect(t)
	if after := fin45Snapshot(t, f); !reflect.DeepEqual(before, after) {
		t.Fatal("financial originals/records/events/staging/work/accounting changed acrossDBrestart")
	}
	pointerAfter, e := publication.EncodeAccepted(faultCurrent(t, rf))
	if e != nil || !bytes.Equal(pointerBefore, pointerAfter) {
		t.Fatal("DBrestart changed protected trust pointer", e)
	}
	for n, c := range commands {
		retried := f.JSON(t, c.principal, c.path, c.body, 200)
		if !retried.Replay {
			t.Fatal("retry notmarked replay")
		}
		if retried.ID != expected[n].ID || !reflect.DeepEqual(retried.Event, expected[n].Event) {
			t.Fatal("acknowledged financial event changed on replay")
		}
		if n == 5 && (retried.ID != approval.ID || !reflect.DeepEqual(retried.Event, approval.Event)) {
			t.Fatal("approval replay changed")
		}
	}
	if !reflect.DeepEqual(before, fin45Snapshot(t, f)) {
		t.Fatal("committed financial retries changed durable state")
	}
	draft, e := rf.App.ImportStageChecked(rf.Ctx, rf.Tenant, "maker", abandoned.ID, func([]ledger.Event) error { return nil })
	if e != nil || draft.Finalized != nil || draft.OriginalSHA256 != abandoned.OriginalSHA256 {
		t.Fatal("unfinalized draft lost acrossrestart", e)
	}
	if st := f.State(t, run.ID); !st.Approved || st.Summary.VariancePaise != "6000" || st.UnresolvedCount != 1 {
		t.Fatal("financial result/approval changed afterrestart")
	}
	accepted, e := rf.Worker(strings.Repeat("e", 64)).RunOnce(rf.Ctx)
	if e != nil || accepted.Result == nil {
		t.Fatal("recover pending financial approvalpublication", e)
	}
	published, e := signer.EncodeResult(*accepted.Result)
	if e != nil || !bytes.Equal(published, frozenBytes) {
		t.Fatal("restart regenerated frozen financial evidence", e)
	}
	faultCounts(t, rf, 6, 0, 6)
	exported := httptest.NewRecorder()
	get := httptest.NewRequest("GET", "http://localhost"+path+"/export", nil)
	get.Header.Set("Authorization", "Bearer fin45-auditor")
	f.Server(t).ServeHTTP(exported, get)
	bundle, e := financeevidence.Decode(exported.Body.Bytes())
	if exported.Code != 200 || e != nil {
		t.Fatal("postrestart financial evidenceexport", e)
	}
	verified, e := financeevidence.Verify(rf.Ctx, bundle, rf.Tenant, run.ID, rf.Policy.Keyring, 7)
	if e != nil || !verified.Approved || verified.Summary.VariancePaise != "6000" {
		t.Fatal("postrestart financial evidence invalid", e)
	}
	rolledBackRetry := f.JSON(t, "maker", "/api/finance/runs", pendingBody, 201)
	if rolledBackRetry.ID == run.ID {
		t.Fatal("rolledback distinctcommand aliased priorrun")
	}
	anchor()
	faultCounts(t, rf, 7, 0, 7)
	t.Log("F45-D1: isolatedPG SIGKILL/samevolume restart preserved exactfinancialstate/draft/frozenapproval; uncommittedrun rolledback/outage503; newAPI retries no duplicate; frozenpublication+offlinefinancialverification recovered; rolledbackrun retryacceptedonce")
}
