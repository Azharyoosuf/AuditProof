package integration_test

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

type fin45Process struct {
	cmd    *exec.Cmd
	lines  <-chan string
	output string
}

func fin45Start(t *testing.T, f *fin45Fixture, principal, path string, body any, boundary, gate, label string) *fin45Process {
	t.Helper()
	raw, e := json.Marshal(body)
	if e != nil {
		t.Fatal(e)
	}
	c := fin45ChildConfig{AppURL: f.F.AppURL, Root: f.F.Root, Tenant: f.F.Tenant, GenesisStateSHA: f.F.GenesisStateSHA, PolicyPath: f.PolicyPath, Principal: principal, Path: path, Body: raw, Boundary: boundary, Gate: gate, Output: filepath.Join(f.F.Root, "financial-child-"+label+".json"), Keyring: f.F.Policy.Keyring, CustodyConfig: f.F.Custody.Config, Until: f.F.Until}
	cfg, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	config := filepath.Join(f.F.Root, "financial-child-"+label+"-config.json")
	if e = os.WriteFile(config, cfg, 0600); e != nil {
		t.Fatal(e)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(exe, "-test.run=^TestFinancialCommandChild$", "-test.timeout=45s")
	cmd.Env = []string{"AUDITPROOF_FIN45_CHILD_CONFIG=" + config, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir()}
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	cmd.Stderr = io.Discard
	if e = cmd.Start(); e != nil {
		t.Fatal("start financial child")
	}
	lines := make(chan string, 32)
	go func() {
		defer close(lines)
		s := bufio.NewScanner(pipe)
		for s.Scan() {
			lines <- s.Text()
		}
	}()
	p := &fin45Process{cmd, lines, c.Output}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return p
}
func fin45Wait(t *testing.T, p *fin45Process, want string) {
	t.Helper()
	timer := time.NewTimer(25 * time.Second)
	defer timer.Stop()
	for {
		select {
		case line, ok := <-p.lines:
			if !ok {
				t.Fatal("financial child ended before bounded handshake")
			}
			if line == want {
				return
			}
		case <-timer.C:
			t.Fatal("financial child handshake timeout")
		}
	}
}
func fin45Kill(t *testing.T, p *fin45Process) {
	t.Helper()
	if e := p.cmd.Process.Kill(); e != nil {
		t.Fatal("kill owned financial child")
	}
	_ = p.cmd.Wait()
	status, ok := p.cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Fatal("financial child was not SIGKILLed")
	}
}
func fin45Result(t *testing.T, p *fin45Process) (int, fin45Response) {
	t.Helper()
	fin45Wait(t, p, "FIN45-DONE")
	if e := p.cmd.Wait(); e != nil {
		t.Fatal("fresh financial child failed")
	}
	raw, e := os.ReadFile(p.output)
	if e != nil {
		t.Fatal(e)
	}
	var disk struct {
		Code int
		Body []byte
	}
	var out fin45Response
	if json.Unmarshal(raw, &disk) != nil || json.Unmarshal(disk.Body, &out) != nil || out.ID == "" || out.Status != "committed" {
		t.Fatal("public child response malformed")
	}
	return disk.Code, out
}

// Exact row snapshots include request registries, projection bytes, drafts and
// publication accounting, not only the number of accepted event rows.
func fin45Snapshot(t *testing.T, f *fin45Fixture) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range []string{"events", "finance_workspaces", "finance_sources", "finance_source_rows", "finance_runs", "finance_results", "finance_reviews", "finance_approvals", "finance_commands", "finance_approval_commands", "import_stages", "publication_tasks", "publication_work", "publication_completions"} {
		var rows string
		q := `SELECT coalesce(jsonb_agg(v ORDER BY v::text COLLATE "C"),'[]'::jsonb)::text FROM (SELECT to_jsonb(x) v FROM auditproof.` + table + ` x WHERE tenant_id=$1) rows`
		if e := f.F.Admin.QueryRow(f.F.Ctx, q, f.F.Tenant).Scan(&rows); e != nil {
			t.Fatal("snapshot financial table "+table, e)
		}
		out[table] = rows
	}
	var accounting string
	if e := f.F.Admin.QueryRow(f.F.Ctx, `SELECT row_to_json(x)::text FROM auditproof.publication_admission x WHERE id=1`).Scan(&accounting); e != nil {
		t.Fatal(e)
	}
	out["publication_admission"] = accounting
	return out
}
func fin45WaitRollback(t *testing.T, f *fin45Fixture, want map[string]string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if reflect.DeepEqual(fin45Snapshot(t, f), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("killed financial transaction did not restore exact durable snapshot")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type fin45Command struct {
	principal, path string
	body            any
	stageID         string
	kind            string
}

func fin45Prepare(t *testing.T, f *fin45Fixture, kind string) fin45Command {
	t.Helper()
	if kind == "finalize" {
		st := f.Stage(t, "invoice", "crash-stage")
		return fin45Command{"maker", "/api/finance/imports/" + st.ID + "/finalize", map[string]string{"request_id": "crash-finalize", "expected_manifest_sha256": st.ManifestSHA256}, st.ID, "source"}
	}
	invoice := f.Finalize(t, f.Stage(t, "invoice", "invoice-stage"), "invoice-finalize")
	payment := f.Finalize(t, f.Stage(t, "payment", "payment-stage"), "payment-finalize")
	body := map[string]string{"request_id": "crash-run", "invoice_source_id": invoice.ID, "payment_source_id": payment.ID, "invoice_from": "2026-01-01", "invoice_to": "2026-02-01", "payments_before": "2026-02-01"}
	if kind == "run" {
		return fin45Command{"maker", "/api/finance/runs", body, "", "run"}
	}
	run := f.JSON(t, "maker", "/api/finance/runs", body, 201)
	path := "/api/finance/runs/" + run.ID
	if kind == "review" {
		return fin45Command{"maker", path + "/reviews", fin45ReviewBody("crash-proposal", "", "proposal", "", "", "Payment pending"), "", "review"}
	}
	proposal := f.JSON(t, "maker", path+"/reviews", fin45ReviewBody("maker-proposal", "", "proposal", "", "", "Payment pending"), 201)
	state := f.State(t, run.ID)
	f.JSON(t, "checker", path+"/reviews", fin45ReviewBody("checker-disposition", state.ReviewHeadSHA256, "disposition", proposal.ID, "needs_information", "Open difference reviewed"), 201)
	state = f.State(t, run.ID)
	return fin45Command{"checker", path + "/approvals", map[string]string{"request_id": "crash-approval", "expected_review_sha256": state.ReviewHeadSHA256, "reason": "Reviewed with unresolved difference"}, "", "approval"}
}
func fin45AssertIncrement(t *testing.T, f *fin45Fixture, before map[string]string, command fin45Command) {
	t.Helper()
	beforeEvents := []json.RawMessage{}
	if json.Unmarshal([]byte(before["events"]), &beforeEvents) != nil {
		t.Fatal("event oracle")
	}
	events, pending, completed := f.F.Counts(t)
	if events != int64(len(beforeEvents)+1) || pending != events || completed != 0 {
		t.Fatal("financial commit did not add one event/task/admission")
	}
	var tasks, work int64
	for table, dst := range map[string]*int64{"publication_tasks": &tasks, "publication_work": &work} {
		if e := f.F.Admin.QueryRow(f.F.Ctx, `SELECT count(*) FROM auditproof.`+table+` WHERE tenant_id=$1`, f.F.Tenant).Scan(dst); e != nil {
			t.Fatal(e)
		}
	}
	if tasks != events || work != events {
		t.Fatal("financial work not atomic")
	}
	table := map[string]string{"source": "finance_sources", "run": "finance_runs", "review": "finance_reviews", "approval": "finance_approvals"}[command.kind]
	var old []json.RawMessage
	_ = json.Unmarshal([]byte(before[table]), &old)
	var n int64
	if e := f.F.Admin.QueryRow(f.F.Ctx, `SELECT count(*) FROM auditproof.`+table+` WHERE tenant_id=$1`, f.F.Tenant).Scan(&n); e != nil || n != int64(len(old)+1) {
		t.Fatal("financial parent count mismatch", e)
	}
	registry := "finance_commands"
	if command.kind == "approval" {
		registry = "finance_approval_commands"
	}
	var oldRegistry []json.RawMessage
	if json.Unmarshal([]byte(before[registry]), &oldRegistry) != nil {
		t.Fatal("registry oracle")
	}
	if e := f.F.Admin.QueryRow(f.F.Ctx, `SELECT count(*) FROM auditproof.`+registry+` WHERE tenant_id=$1`, f.F.Tenant).Scan(&n); e != nil || n != int64(len(oldRegistry)+1) {
		t.Fatal("accepted request binding missing or duplicated", e)
	}
	if command.stageID != "" {
		var originalNull bool
		var accepted string
		if e := f.F.Admin.QueryRow(f.F.Ctx, `SELECT original IS NULL,finalized_source_id::text FROM auditproof.import_stages WHERE tenant_id=$1 AND id::text=$2`, f.F.Tenant, command.stageID).Scan(&originalNull, &accepted); e != nil || !originalNull || accepted == "" {
			t.Fatal("finalized draft binding/original stripping", e)
		}
	}
}

func fin45CommittedBinding(t *testing.T, f *fin45Fixture, kind string, result ledger.FinanceResult) {
	t.Helper()
	events, e := f.F.Reader.ReaderSnapshot(f.F.Ctx, f.F.Tenant, 10000, 16<<20)
	if e != nil || len(events) == 0 || !reflect.DeepEqual(events[len(events)-1], result.Event) || result.Event.Resource != result.ID {
		t.Fatal("committed event does not match child result", e)
	}
	table := map[string]string{"source": "finance_sources", "run": "finance_runs", "review": "finance_reviews", "approval": "finance_approvals"}[kind]
	var raw []byte
	var sequence int64
	if e := f.F.Admin.QueryRow(f.F.Ctx, `SELECT manifest,event_sequence FROM auditproof.`+table+` WHERE tenant_id=$1 AND id::text=$2`, f.F.Tenant, result.ID).Scan(&raw, &sequence); e != nil {
		t.Fatal("committed canonical payload missing", e)
	}
	var summary struct {
		ID  string `json:"id"`
		SHA string `json:"manifest_sha256"`
	}
	if json.Unmarshal(result.Event.Data, &summary) != nil || summary.ID != result.ID || summary.SHA != integrationSHA(raw) || sequence != result.Event.Sequence {
		t.Fatal("committed payload/event binding mismatch")
	}
	var tasks int
	if e := f.F.Admin.QueryRow(f.F.Ctx, `SELECT count(*) FROM auditproof.publication_tasks WHERE tenant_id=$1 AND event_sequence=$2 AND event_hash=$3`, f.F.Tenant, result.Event.Sequence, result.Event.HashChain).Scan(&tasks); e != nil || tasks != 1 {
		t.Fatal("committed publication task is not bound to exact event", e)
	}
}

func TestFinancialCommandProcessRecovery(t *testing.T) {
	for _, kind := range []string{"finalize", "run", "review", "approval"} {
		for _, boundary := range []string{"precommit", "postcommit"} {
			t.Run(kind+"/"+boundary, func(t *testing.T) {
				f := fin45NewFixture(t)
				command := fin45Prepare(t, f, kind)
				before := fin45Snapshot(t, f)
				p := fin45Start(t, f, command.principal, command.path, command.body, boundary, "", "killed")
				fin45Wait(t, p, "FIN45-READY")
				var committed ledger.FinanceResult
				var beforeKill map[string]string
				if boundary == "postcommit" {
					fin45AssertIncrement(t, f, before, command)
					raw, e := os.ReadFile(p.output + ".commit")
					if e != nil || json.Unmarshal(raw, &committed) != nil || committed.ID == "" {
						t.Fatal("committed result marker missing", e)
					}
					fin45CommittedBinding(t, f, command.kind, committed)
					beforeKill = fin45Snapshot(t, f)
				}
				fin45Kill(t, p)
				if boundary == "precommit" {
					fin45WaitRollback(t, f, before)
				} else if !reflect.DeepEqual(fin45Snapshot(t, f), beforeKill) {
					t.Fatal("SIGKILL aftercommit changed exact durable state")
				}

				afterKill := fin45Snapshot(t, f)
				retry := fin45Start(t, f, command.principal, command.path, command.body, "", "", "retry")
				code, out := fin45Result(t, retry)
				if boundary == "precommit" {
					if code != 201 || out.Replay {
						t.Fatal("rolled back command was not newly accepted")
					}
					fin45AssertIncrement(t, f, before, command)
				} else {
					if code != 200 || !out.Replay || out.ID != committed.ID || !reflect.DeepEqual(out.Event, committed.Event) || !reflect.DeepEqual(fin45Snapshot(t, f), afterKill) {
						t.Fatal("ambiguous committed retry changed identity/event/durable state")
					}
				}
				again := fin45Start(t, f, command.principal, command.path, command.body, "", "", "again")
				code, second := fin45Result(t, again)
				if code != 200 || !second.Replay || second.ID != out.ID || !reflect.DeepEqual(second.Event, out.Event) {
					t.Fatal("fresh-process replay changed accepted result")
				}
				t.Log("actual SIGKILL at " + boundary + " financial " + kind + " boundary; fresh HTTP app retry and exact durable snapshot verified")
			})
		}
	}
}
func TestFinancialCommandCrossProcessRetry(t *testing.T) {
	for _, kind := range []string{"finalize", "run"} {
		t.Run(kind, func(t *testing.T) {
			f := fin45NewFixture(t)
			command := fin45Prepare(t, f, kind)
			before := fin45Snapshot(t, f)
			gate := filepath.Join(f.F.Root, "financial-race-go")
			a := fin45Start(t, f, command.principal, command.path, command.body, "", gate, "race-a")
			b := fin45Start(t, f, command.principal, command.path, command.body, "", gate, "race-b")
			fin45Wait(t, a, "FIN45-WAITING")
			fin45Wait(t, b, "FIN45-WAITING")
			if e := os.WriteFile(gate, []byte("go"), 0600); e != nil {
				t.Fatal(e)
			}
			ca, ra := fin45Result(t, a)
			cb, rb := fin45Result(t, b)
			if !((ca == 201 && cb == 200) || (ca == 200 && cb == 201)) || ra.Replay == rb.Replay || ra.ID != rb.ID || !reflect.DeepEqual(ra.Event, rb.Event) {
				t.Fatal("concurrent processes did not resolve one accepted command")
			}
			fin45AssertIncrement(t, f, before, command)
			durable := fin45Snapshot(t, f)
			changed := map[string]string{}
			for key, value := range command.body.(map[string]string) {
				changed[key] = value
			}
			if kind == "run" {
				changed["payments_before"] = "2026-02-02"
			} else {
				changed["expected_manifest_sha256"] = strings.Repeat("0", 64)
			}
			conflict := fin45Start(t, f, command.principal, command.path, changed, "", "", "conflict")
			fin45Wait(t, conflict, "FIN45-DONE")
			if e := conflict.cmd.Wait(); e != nil {
				t.Fatal("conflicting child failed unexpectedly")
			}
			raw, e := os.ReadFile(conflict.output)
			if e != nil {
				t.Fatal(e)
			}
			var denied struct {
				Code int
				Body []byte
			}
			if json.Unmarshal(raw, &denied) != nil || denied.Code != 409 || !reflect.DeepEqual(fin45Snapshot(t, f), durable) {
				t.Fatal("conflicting reused request mutated durable state")
			}
			var problem map[string]any
			if json.Unmarshal(denied.Body, &problem) != nil || problem["title"] == nil {
				t.Fatal("conflict response lacks safe problem shape")
			}
			events, e := f.F.Reader.ReaderSnapshot(f.F.Ctx, f.F.Tenant, 10000, 16<<20)
			if e != nil || ledger.VerifyEvents(f.F.Tenant, events) != nil || !strings.HasPrefix(events[len(events)-1].ID, "finance:"+command.kind+":") {
				t.Fatal("concurrent acceptance damaged contiguous verified history", e)
			}
		})
	}
}
