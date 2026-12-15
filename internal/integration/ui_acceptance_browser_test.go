package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/web"
)

// The browser may inspect/download only: accepted financial history must remain
// exactly the independently calculated nonempty fixture. Saved files must equal
// retained API bytes and pass a source-built verifier with independently pinned trust.
func TestUIAcceptanceBrowser(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_UI_ACCEPTANCE_BROWSER_DIR")
	if dir == "" {
		t.Skip("requires approved coordinated real PostgreSQL/Chrome acceptance fixture")
	}
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil || canonical != filepath.Clean(dir) {
		t.Fatal("canonical owned marker directory required", err)
	}
	f := newRecoveryFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
	defer cancel()
	f.Ctx = ctx
	seeded := fin55SeedNonempty(t, f)
	h := seeded.HTTP
	server := httptest.NewUnstartedServer(nil)
	config := httpapiConfigForFin45(h)
	config.Origin = "http://" + server.Listener.Addr().String()
	config.Static = web.Handler()
	api, err := httpapi.New(config)
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = api
	server.Start()
	defer server.Close()
	ready, err := json.Marshal(map[string]string{"url": server.URL, "run": seeded.RunID, "report": seeded.ReportID, "capture": seeded.CaptureID})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "ready.json"), ready, 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(300 * time.Second)
	for {
		if _, err = os.Stat(filepath.Join(dir, "done")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("UI acceptance coordinator timeout")
		}
		time.Sleep(25 * time.Millisecond)
	}
	done, err := os.ReadFile(filepath.Join(dir, "done"))
	if err != nil || string(done) != "PASS\n" {
		t.Fatal("actual browser acceptance failed; see coordinator evidence", err)
	}
	var downloads []struct {
		GUID   string `json:"guid"`
		Kind   string `json:"kind"`
		Format string `json:"format"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "downloads.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &downloads); err != nil {
		t.Fatal(err)
	}
	if len(downloads) != 4 {
		t.Fatalf("download manager completed %d files, want 4", len(downloads))
	}
	files := map[string]string{}
	for _, d := range downloads {
		if filepath.Base(d.GUID) != d.GUID || d.GUID == "." || (d.Kind != "run" && d.Kind != "report") || (d.Format != "json" && d.Format != "csv") {
			t.Fatal("invalid download manifest")
		}
		id, base := seeded.RunID, "/api/finance/runs/"
		if d.Kind == "report" {
			id, base = seeded.ReportID, "/api/finance/reports/"
		}
		response := h.request("GET", base+id+"/export?format="+d.Format, "auditor", "", nil)
		h.expect(response, 200)
		file := filepath.Join(dir, "downloads", d.GUID)
		saved, e := os.ReadFile(file)
		if e != nil || !bytes.Equal(saved, response.Body.Bytes()) {
			t.Fatalf("saved %s %s differs from retained bytes: %v", d.Kind, d.Format, e)
		}
		files[d.Kind+"."+d.Format] = file
	}
	binary := filepath.Join(f.Root, "ui-acceptance-verifier")
	build := exec.CommandContext(f.Ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", binary, "./cmd/auditproof")
	build.Dir = "../.."
	build.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if output, e := build.CombinedOutput(); e != nil {
		t.Fatalf("build verifier: %v %s", e, output)
	}
	ring, err := json.Marshal(f.Policy.Keyring)
	if err != nil {
		t.Fatal(err)
	}
	ringFile := filepath.Join(f.Root, "ui-pinned-public-keyring.json")
	if err = os.WriteFile(ringFile, ring, 0600); err != nil {
		t.Fatal(err)
	}
	view, err := f.Provider.Load(f.Ctx, f.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"run", "report"} {
		verb, flag, id := "verify-financial", "--run", seeded.RunID
		if kind == "report" {
			verb, flag, id = "verify-report", "--report", seeded.ReportID
		}
		cmd := exec.CommandContext(f.Ctx, binary, verb, "--bundle", files[kind+".json"], "--tenant", f.Tenant, flag, id, "--keyring", ringFile, "--policy-sha", integrationSHA(ring), "--min-cycle", strconv.FormatInt(view.Accepted.State.Checkpoint.Sequence, 10))
		output, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("saved %s offline CLI: %v %s", kind, e, output)
		}
		if err = os.WriteFile(filepath.Join(dir, kind+"-offline-verifier.txt"), output, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err = f.Admin.QueryRow(f.Ctx, "SELECT count(*) FROM auditproof.report_snapshots WHERE tenant_id=$1", f.Tenant).Scan(&count); err != nil || count != 1 {
		t.Fatalf("browser mutated reports: %d %v", count, err)
	}
	t.Log("Actual Chrome native keyboard/AX/reflow/download-manager acceptance; four retained raw files and source-built pinned-trust offline verifiers; no native OS save dialog or human screen-reader claim")
}
