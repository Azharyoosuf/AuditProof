package integration_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
)

func report62Rows(t *testing.T, snapshot map[string]string, table string) []json.RawMessage {
	t.Helper()
	var out []json.RawMessage
	if json.Unmarshal([]byte(snapshot[table]), &out) != nil {
		t.Fatal("invalid report table snapshot", table)
	}
	return out
}
func report62AssertIncrement(t *testing.T, f *fin45Fixture, before map[string]string, c report62Command) {
	t.Helper()
	after := systemRecoverySnapshot(t, f.F)
	expected := map[string]int{"events": c.Delta, "publication_tasks": c.Delta, "publication_work": c.Delta}
	switch c.Kind {
	case "schedule":
		expected["report_schedules"] = 1
	case "capture":
		expected["report_captures"] = c.Delta
	default:
		expected["report_snapshots"] = c.Delta
		expected["report_commands"] = c.Delta
	}
	mutable := map[string]bool{"publication_admission": true}
	for table, old := range before {
		n := expected[table]
		if mutable[table] {
			continue
		}
		if n == 0 {
			if after[table] != old {
				t.Fatal("unexpected mutation in report command", table)
			}
			continue
		}
		a, b := report62Rows(t, before, table), report62Rows(t, after, table)
		if len(b) != len(a)+n {
			t.Fatalf("report %s %s row delta%d want%d", c.Kind, table, len(b)-len(a), n)
		}
		for _, row := range a {
			found := false
			for _, candidate := range b {
				if string(row) == string(candidate) {
					found = true
					break
				}
			}
			if !found {
				t.Fatal("existing row changed", table)
			}
		}
	}
	events, e := f.F.Reader.ReaderSnapshot(f.F.Ctx, f.F.Tenant, 10000, 16<<20)
	if e != nil {
		t.Fatal("read report history")
	}
	prior := proof.GenesisHash
	for i, event := range events {
		if event.Sequence != int64(i+1) || event.TenantID != f.F.Tenant || event.HashChain != proof.ComputeHashV2(ledger.Domain(f.F.Tenant), prior, event.Record().Fields...) {
			t.Fatal("report history sequence or chain fork")
		}
		prior = event.HashChain
	}
	var pending int64
	if e = f.F.Admin.QueryRow(f.F.Ctx, `SELECT pending_count FROM auditproof.publication_admission WHERE id=1`).Scan(&pending); e != nil {
		t.Fatal("read publication admission", e)
	}
	var work int64
	if e = f.F.Admin.QueryRow(f.F.Ctx, `SELECT count(*) FROM auditproof.publication_work WHERE state<>'completed'`).Scan(&work); e != nil {
		t.Fatal("read pending work")
	}
	if pending != work {
		t.Fatal("publication admission/work mismatch")
	}
}
func report62WaitRollback(t *testing.T, f *fin45Fixture, want map[string]string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if reflect.DeepEqual(systemRecoverySnapshot(t, f.F), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("report kill did not roll back exact all-table state")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func report62Kill(t *testing.T, p *report62Process) {
	t.Helper()
	if e := p.cmd.Process.Kill(); e != nil {
		t.Fatal("kill owned report child")
	}
	_ = p.cmd.Wait()
	status, ok := p.cmd.ProcessState.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		t.Fatal("report child was not SIGKILLed")
	}
}
func report62Identity(t *testing.T, kind string, b []byte) string {
	t.Helper()
	switch kind {
	case "schedule":
		var r ledger.ScheduleResult
		if json.Unmarshal(b, &r) != nil || r.Schedule.ID == "" {
			t.Fatal("schedule identity")
		}
		return r.Schedule.ID
	default:
		var r ledger.ReportResult
		if json.Unmarshal(b, &r) != nil || r.Report.ID == "" {
			t.Fatal("report identity")
		}
		return r.Report.ID + ":" + r.ManifestSHA256
	}
}
func report62ReplayEqual(t *testing.T, c report62Command, committed, replayed []byte) {
	t.Helper()
	if report62Identity(t, c.Kind, committed) != report62Identity(t, c.Kind, replayed) {
		t.Fatal("report command replay changed original identity")
	}
	if c.Kind == "schedule" {
		var a, b ledger.ScheduleResult
		_ = json.Unmarshal(committed, &a)
		_ = json.Unmarshal(replayed, &b)
		b.Replay = a.Replay
		if !reflect.DeepEqual(a, b) {
			t.Fatal("schedule replay changed original result")
		}
	} else {
		var a, b ledger.ReportResult
		_ = json.Unmarshal(committed, &a)
		_ = json.Unmarshal(replayed, &b)
		b.Replay = a.Replay
		if !reflect.DeepEqual(a, b) {
			t.Fatal("report replay changed original result")
		}
	}
}

func TestReportCommandProcessRecovery(t *testing.T) {
	for _, kind := range []string{"schedule", "capture", "initial", "amend", "issue-due"} {
		for _, boundary := range []string{"precommit", "postcommit"} {
			t.Run(kind+"/"+boundary, func(t *testing.T) {
				f := fin45NewFixture(t)
				c := report62Prepare(t, f, kind)
				before := systemRecoverySnapshot(t, f.F)
				p := report62Start(t, f, c, boundary, "", "crash")
				report62Wait(t, p, "REPORT62-READY")
				var durable map[string]string
				var committed []byte
				if boundary == "postcommit" {
					report62AssertIncrement(t, f, before, c)
					durable = systemRecoverySnapshot(t, f.F)
					var e error
					committed, e = os.ReadFile(p.output + ".commit")
					if e != nil {
						t.Fatal("missing committed public result")
					}
				}
				report62Kill(t, p)
				if boundary == "precommit" {
					report62WaitRollback(t, f, before)
				} else if !reflect.DeepEqual(systemRecoverySnapshot(t, f.F), durable) {
					t.Fatal("report SIGKILL after commit changed durable state")
				}
				retry := report62Result(t, report62Start(t, f, c, "", "", "retry"))
				if kind == "capture" {
					if retry.Code != 200 {
						t.Fatal("capture retry status")
					}
					var got []ledger.ReportCapture
					if json.Unmarshal(retry.Body, &got) != nil || len(got) != 2 {
						t.Fatal("capture retry batch")
					}
					if boundary == "postcommit" {
						var old []ledger.ReportCapture
						if json.Unmarshal(committed, &old) != nil || len(old) != 2 || old[1].To != got[0].From || old[0].ID == got[0].ID {
							t.Fatal("capture tick duplicated or skipped committed period")
						}
						report62AssertIncrement(t, f, durable, c)
					} else {
						report62AssertIncrement(t, f, before, c)
					}
				} else if kind == "issue-due" {
					if retry.Code != 200 {
						t.Fatal("issue-due retry status")
					}
					var got []json.RawMessage
					if json.Unmarshal(retry.Body, &got) != nil {
						t.Fatal("issue-due response")
					}
					if boundary == "postcommit" {
						if len(got) != 0 || !reflect.DeepEqual(systemRecoverySnapshot(t, f.F), durable) {
							t.Fatal("issue-due tick duplicated completed reports")
						}
					} else {
						if len(got) != 2 {
							t.Fatal("issue-due retry missing reports")
						}
						report62AssertIncrement(t, f, before, c)
					}
				} else if boundary == "postcommit" {
					if retry.Code != 200 {
						t.Fatal("accepted command did not replay")
					}
					report62ReplayEqual(t, c, committed, retry.Body)
					if !reflect.DeepEqual(systemRecoverySnapshot(t, f.F), durable) {
						t.Fatal("idempotent report retry mutated all-table snapshot")
					}
				} else {
					if retry.Code != 201 {
						t.Fatal("rolled-back command not accepted freshly")
					}
					report62AssertIncrement(t, f, before, c)
				}
				t.Log("actual restricted API subprocess SIGKILL " + kind + " " + boundary + "; all-table rollback/commit and fresh-child retry checked")
			})
		}
	}
}

func report62Race(t *testing.T, f *fin45Fixture, a, b report62Command) (report62Disk, report62Disk) {
	t.Helper()
	gate := filepath.Join(f.F.Root, "report62-gate")
	pa := report62Start(t, f, a, "", gate, "race-a")
	pb := report62Start(t, f, b, "", gate, "race-b")
	report62Wait(t, pa, "REPORT62-WAITING")
	report62Wait(t, pb, "REPORT62-WAITING")
	if e := os.WriteFile(gate, []byte("go"), 0600); e != nil {
		t.Fatal(e)
	}
	return report62Result(t, pa), report62Result(t, pb)
}
func TestReportCommandCrossProcessConcurrency(t *testing.T) {
	t.Run("initial-replay-conflict", func(t *testing.T) {
		f := fin45NewFixture(t)
		c := report62Prepare(t, f, "initial")
		before := systemRecoverySnapshot(t, f.F)
		a, b := report62Race(t, f, c, c)
		if !((a.Code == 201 && b.Code == 200) || (a.Code == 200 && b.Code == 201)) {
			t.Fatal("initial crossprocess statuses")
		}
		report62ReplayEqual(t, c, a.Body, b.Body)
		report62AssertIncrement(t, f, before, c)
		stable := systemRecoverySnapshot(t, f.F)
		changed := map[string]string{}
		for k, v := range c.Body.(map[string]string) {
			changed[k] = v
		}
		var other string
		if e := f.F.Admin.QueryRow(f.F.Ctx, `SELECT id::text FROM auditproof.report_captures WHERE tenant_id=$1 AND id::text<>$2 LIMIT 1`, f.F.Tenant, changed["capture_id"]).Scan(&other); e != nil {
			t.Fatal("find alternate capture", e)
		}
		changed["capture_id"] = other
		c.Body = changed
		r := report62Result(t, report62Start(t, f, c, "", "", "conflict"))
		if r.Code != 409 || !reflect.DeepEqual(systemRecoverySnapshot(t, f.F), stable) {
			t.Fatal("conflicting report request mutated history")
		}
	})
	t.Run("amend-predecessor-CAS", func(t *testing.T) {
		f := fin45NewFixture(t)
		a := report62Prepare(t, f, "amend")
		before := systemRecoverySnapshot(t, f.F)
		b := a
		body := map[string]string{}
		for k, v := range a.Body.(map[string]string) {
			body[k] = v
		}
		body["request_id"] = "report62-competing-amend"
		body["reason"] = "Another explicit correction"
		b.Body = body
		ra, rb := report62Race(t, f, a, b)
		if !((ra.Code == 201 && rb.Code == 409) || (ra.Code == 409 && rb.Code == 201)) {
			t.Fatal("competing amendments did not choose one CAS winner")
		}
		report62AssertIncrement(t, f, before, a)
	})
	t.Run("capture-ticks", func(t *testing.T) {
		f := fin45NewFixture(t)
		c := report62Prepare(t, f, "capture")
		before := systemRecoverySnapshot(t, f.F)
		a, b := report62Race(t, f, c, c)
		var ca, cb []ledger.ReportCapture
		if a.Code != 200 || b.Code != 200 || json.Unmarshal(a.Body, &ca) != nil || json.Unmarshal(b.Body, &cb) != nil || len(ca) != 2 || len(cb) != 2 {
			t.Fatal("concurrent capture responses")
		}
		if cb[0].From < ca[0].From {
			ca, cb = cb, ca
		}
		if ca[1].To != cb[0].From {
			t.Fatal("concurrent capture ticks skipped/duplicated period")
		}
		ids := map[string]bool{}
		for _, c := range append(ca, cb...) {
			if ids[c.ID] {
				t.Fatal("duplicate concurrent capture")
			}
			ids[c.ID] = true
		}
		c.Delta = 4
		report62AssertIncrement(t, f, before, c)
	})
	t.Run("issue-due-ticks", func(t *testing.T) {
		f := fin45NewFixture(t)
		c := report62Prepare(t, f, "issue-due")
		before := systemRecoverySnapshot(t, f.F)
		a, b := report62Race(t, f, c, c)
		var ra, rb []struct {
			ID string `json:"id"`
		}
		if a.Code != 200 || b.Code != 200 || json.Unmarshal(a.Body, &ra) != nil || json.Unmarshal(b.Body, &rb) != nil || len(ra)+len(rb) != 2 {
			t.Fatal("concurrent issue-due rows")
		}
		seen := map[string]bool{}
		for _, v := range append(ra, rb...) {
			if v.ID == "" || seen[v.ID] {
				t.Fatal("duplicate concurrent issued report")
			}
			seen[v.ID] = true
		}
		report62AssertIncrement(t, f, before, c)
	})
}
