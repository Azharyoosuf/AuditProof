package integration_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

type report62Command struct {
	Kind, Path string
	Body       any
	Delta      int
}
type report62ChildConfig struct {
	fin45ChildConfig
	Delta int
}
type report62Disk struct {
	Code int
	Body []byte
}
type report62Process struct {
	cmd    *exec.Cmd
	lines  <-chan string
	output string
}
type report62CrashStore struct {
	*ledger.Store
	boundary, output       string
	delta, checks, initial int
}

func (s *report62CrashStore) check(next func([]ledger.Event) error) func([]ledger.Event) error {
	return func(events []ledger.Event) error {
		if err := next(events); err != nil {
			return err
		}
		s.checks++
		if s.checks == 1 {
			s.initial = len(events)
		}
		if s.checks == 2 && s.boundary == "precommit" {
			if len(events) != s.initial+s.delta {
				return fmt.Errorf("report tentative event delta mismatch")
			}
			fmt.Println("REPORT62-READY")
			select {}
		}
		return nil
	}
}
func (s *report62CrashStore) committed(out any, err error) {
	if err == nil && s.boundary == "postcommit" {
		b, e := json.Marshal(out)
		if e != nil || os.WriteFile(s.output+".commit", b, 0600) != nil {
			panic("cannot save public committed report result")
		}
		fmt.Println("REPORT62-READY")
		select {}
	}
}
func (s *report62CrashStore) CreateReportScheduleChecked(c context.Context, t, p string, in ledger.ScheduleCommand, next func([]ledger.Event) error) (ledger.ScheduleResult, error) {
	out, e := s.Store.CreateReportScheduleChecked(c, t, p, in, s.check(next))
	s.committed(out, e)
	return out, e
}
func (s *report62CrashStore) CaptureReportPeriodsChecked(c context.Context, t, p, id string, n int, next func([]ledger.Event) error) ([]ledger.ReportCapture, error) {
	out, e := s.Store.CaptureReportPeriodsChecked(c, t, p, id, n, s.check(next))
	s.committed(out, e)
	return out, e
}
func (s *report62CrashStore) CreateReportChecked(c context.Context, t, p string, in ledger.ReportCommand, next func([]ledger.Event) error) (ledger.ReportResult, error) {
	out, e := s.Store.CreateReportChecked(c, t, p, in, s.check(next))
	s.committed(out, e)
	return out, e
}
func (s *report62CrashStore) IssueDueReportsChecked(c context.Context, t, p string, n int, next func([]ledger.Event) error) ([]ledger.ReportResult, error) {
	out, e := s.Store.IssueDueReportsChecked(c, t, p, n, s.check(next))
	s.committed(out, e)
	return out, e
}

func TestReport62CommandChild(t *testing.T) {
	path := os.Getenv("AUDITPROOF_REPORT62_CHILD_CONFIG")
	if path == "" {
		t.Skip("parent-controlled restricted report command helper")
	}
	info, e := os.Stat(path)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private report child config required")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal("read report child config")
	}
	var c report62ChildConfig
	if json.Unmarshal(b, &c) != nil {
		t.Fatal("decode report child config")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	store, e := ledger.New(ctx, c.AppURL)
	if e != nil {
		t.Fatal("open restricted report child store")
	}
	defer store.Close()
	custody := &recoveryCustody{Config: c.CustodyConfig, Dir: filepath.Join(c.Root, "custody")}
	provider := &publication.Provider{Journal: publication.LocalJournal{Dir: filepath.Join(c.Root, "accepted"), TenantID: c.Tenant, GenesisStateSHA256: c.GenesisStateSHA}, Custody: custody, Keyring: c.Keyring, MinimumRetention: c.Until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	api, e := httpapi.New(httpapi.Config{Store: &report62CrashStore{Store: store, boundary: c.Boundary, output: c.Output, delta: c.Delta}, PolicySource: httpapi.FilePolicy{Path: c.PolicyPath}, Retained: publication.Providers{c.Tenant: provider}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if e != nil {
		t.Fatal("create authenticated report child API")
	}
	if c.Gate != "" {
		fmt.Println("REPORT62-WAITING")
		deadline := time.Now().Add(15 * time.Second)
		for {
			if _, e = os.Stat(c.Gate); e == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("report child gate timeout")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	r := httptest.NewRequest("POST", "http://localhost"+c.Path, bytes.NewReader(c.Body)).WithContext(ctx)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer fin45-"+c.Principal)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	if w.Code != 200 && w.Code != 201 && w.Code != 409 {
		t.Fatalf("report child HTTP status %d", w.Code)
	}
	raw, e := json.Marshal(report62Disk{w.Code, w.Body.Bytes()})
	if e != nil || os.WriteFile(c.Output, raw, 0600) != nil {
		t.Fatal("write public report child result")
	}
	fmt.Println("REPORT62-DONE")
}

func report62Start(t *testing.T, f *fin45Fixture, c report62Command, boundary, gate, label string) *report62Process {
	t.Helper()
	raw, e := json.Marshal(c.Body)
	if e != nil {
		t.Fatal(e)
	}
	config := report62ChildConfig{fin45ChildConfig: fin45ChildConfig{AppURL: f.F.AppURL, Root: f.F.Root, Tenant: f.F.Tenant, GenesisStateSHA: f.F.GenesisStateSHA, PolicyPath: f.PolicyPath, Principal: "checker", Path: c.Path, Body: raw, Boundary: boundary, Gate: gate, Output: filepath.Join(f.F.Root, "report-child-"+label+".json"), Keyring: f.F.Policy.Keyring, CustodyConfig: f.F.Custody.Config, Until: f.F.Until}, Delta: c.Delta}
	b, e := json.Marshal(config)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(f.F.Root, "report-child-"+label+"-config.json")
	if e = os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(exe, "-test.run=^TestReport62CommandChild$", "-test.timeout=50s")
	cmd.Env = []string{"AUDITPROOF_REPORT62_CHILD_CONFIG=" + path, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir()}
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	cmd.Stderr = io.Discard
	if e = cmd.Start(); e != nil {
		t.Fatal("start restricted report child")
	}
	lines := make(chan string, 32)
	go func() {
		defer close(lines)
		s := bufio.NewScanner(pipe)
		for s.Scan() {
			lines <- s.Text()
		}
	}()
	p := &report62Process{cmd, lines, config.Output}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return p
}
func report62Wait(t *testing.T, p *report62Process, want string) {
	t.Helper()
	timer := time.NewTimer(25 * time.Second)
	defer timer.Stop()
	for {
		select {
		case line, ok := <-p.lines:
			if !ok {
				t.Fatal("report child ended before handshake")
			}
			if line == want {
				return
			}
		case <-timer.C:
			t.Fatal("report child handshake timeout")
		}
	}
}
func report62Result(t *testing.T, p *report62Process) report62Disk {
	t.Helper()
	report62Wait(t, p, "REPORT62-DONE")
	if e := p.cmd.Wait(); e != nil {
		t.Fatal("report child exit")
	}
	b, e := os.ReadFile(p.output)
	if e != nil {
		t.Fatal(e)
	}
	var d report62Disk
	if json.Unmarshal(b, &d) != nil {
		t.Fatal("report child response shape")
	}
	return d
}
func report62Request(t *testing.T, f *fin45Fixture, c report62Command) report62Disk {
	t.Helper()
	b, e := json.Marshal(c.Body)
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "http://localhost"+c.Path, bytes.NewReader(b))
	r.Header.Set("Authorization", "Bearer fin45-checker")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.Server(t).ServeHTTP(w, r)
	return report62Disk{w.Code, w.Body.Bytes()}
}
func report62Prepare(t *testing.T, f *fin45Fixture, kind string) report62Command {
	t.Helper()
	if kind == "schedule" {
		return report62Command{kind, "/api/finance/schedules", map[string]string{"request_id": "report62-schedule", "kind": "year", "timezone": "UTC", "anchor": "", "first_from": "9998-01-01"}, 1}
	}
	id := seedReportSchedule(t, f.F)
	fin55Publish(t, f.F)
	if kind == "capture" {
		return report62Command{kind, "/api/finance/schedules/" + id + "/capture", map[string]int{"limit": 2}, 2}
	}
	capCommand := report62Command{"capture", "/api/finance/schedules/" + id + "/capture", map[string]int{"limit": 2}, 2}
	d := report62Request(t, f, capCommand)
	var captures []ledger.ReportCapture
	if d.Code != 200 || json.Unmarshal(d.Body, &captures) != nil || len(captures) != 2 {
		t.Fatal("prepare report captures")
	}
	fin55Publish(t, f.F)
	if kind == "issue-due" {
		return report62Command{kind, "/api/finance/reports/issue-due", map[string]int{"limit": 2}, 2}
	}
	c := report62Command{kind, "/api/finance/reports", map[string]string{"request_id": "report62-initial", "capture_id": captures[0].ID, "expected_previous_sha256": "", "reason": ""}, 1}
	if kind == "amend" {
		d := report62Request(t, f, c)
		var first ledger.ReportResult
		if d.Code != 201 || json.Unmarshal(d.Body, &first) != nil {
			t.Fatal("prepare first report")
		}
		fin55Publish(t, f.F)
		c.Body = map[string]string{"request_id": "report62-amend", "capture_id": captures[0].ID, "expected_previous_sha256": first.ManifestSHA256, "reason": "Explicit correction review"}
	}
	return c
}
