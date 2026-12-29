package integration_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/evidence"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/jackc/pgx/v5"
)

// Opt-in, isolated PostgreSQL acceptance. This exercises reference-mode legacy
// checkpoint trust, not hardened retained/cloud custody. The checkpoint signer
// stays in the test process; the source-built API receives only the public key.
func TestDeploymentInFlightShutdownPostgres(t *testing.T) {
	deploymentShutdownAcceptance(t, false)
}

func TestDeploymentShutdownDeadlinePostgres(t *testing.T) {
	deploymentShutdownAcceptance(t, true)
}

func deploymentShutdownAcceptance(t *testing.T, exhaustDeadline bool) {
	t.Helper()
	f := newRecoveryFixture(t)
	if err := os.Chmod(f.Root, 0700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(f.Root, "shutdown-config")
	if err := os.Mkdir(config, 0700); err != nil {
		t.Fatal(err)
	}
	const token = "shutdown-synthetic-writer"
	if err := httpapi.UpdatePolicyFile(f.Ctx, filepath.Join(config, "auth.json"), func(p *httpapi.AuthFile) error {
		p.Credentials = []httpapi.Credential{{TenantID: f.Tenant, Role: "writer", TokenHash: httpapi.TokenHash(token)}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	write := func(path string, b []byte) {
		t.Helper()
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(config, "public.key"), []byte(base64.RawURLEncoding.EncodeToString(f.Private.Public().(ed25519.PublicKey))))
	anchors := evidence.Directory{Path: filepath.Join(f.Root, "shutdown-checkpoints")}
	if _, err := anchors.Seal(f.Tenant, nil, f.Private.Public().(ed25519.PublicKey), f.Private, time.Now()); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(f.AppURL)
	if err != nil {
		t.Fatal("parse private fixture DSN")
	}
	q := u.Query()
	q.Set("application_name", "auditproof-shutdown-acceptance")
	u.RawQuery = q.Encode()
	dsn := filepath.Join(f.Root, "shutdown-dsn")
	write(dsn, []byte(u.String()))
	binary := os.Getenv("AUDITPROOF_TEST_CLI_BINARY")
	if binary == "" {
		binary = filepath.Join(f.Root, "auditproof-shutdown")
		build := exec.CommandContext(f.Ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-p", "1", "-trimpath", "-o", binary, "./cmd/auditproof")
		build.Dir = "../.."
		build.Env = append(os.Environ(), "GOMAXPROCS=1")
		if output, err := build.CombinedOutput(); err != nil {
			t.Fatalf("source build: %v %s", err, output)
		}
	} else {
		binary, err = filepath.Abs(binary)
		if err != nil {
			t.Fatal("resolve explicitly supplied API executable", err)
		}
		t.Log("Using operator-supplied executable or execution launcher; SHA256 below binds the selected child, API binary provenance is runner-owned")
	}
	builtBytes, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal("read source-built executable identity", err)
	}
	t.Logf("selected child executable sha256=%x test-runtime=%s target=%s/%s", sha256.Sum256(builtBytes), runtime.Version(), runtime.GOOS, runtime.GOARCH)
	client := &http.Client{Timeout: 20 * time.Second}
	defer client.CloseIdleConnections()
	type child struct {
		cmd     *exec.Cmd
		done    chan error
		stopped bool
		logs    bytes.Buffer
	}
	start := func() (*child, string) {
		t.Helper()
		var readyFile string
		if os.Getenv("AUDITPROOF_TEST_SHUTDOWN_LAUNCHER_READY") == "1" {
			readyFile = filepath.Join(t.TempDir(), "launcher-ready")
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := listener.Addr().String()
		if err = listener.Close(); err != nil {
			t.Fatal(err)
		}
		origin := "http://" + addr
		c := &child{done: make(chan error, 1)}
		c.cmd = exec.CommandContext(f.Ctx, binary, "serve", "--deployment-mode", "reference", "--addr", addr, "--origin", origin, "--config", config, "--checkpoints", anchors.Path, "--database-url-file", dsn)
		c.cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir(), "GOMAXPROCS=1"}
		if readyFile != "" {
			c.cmd.Env = append(c.cmd.Env, "AUDITPROOF_TEST_SHUTDOWN_READY_FILE="+readyFile)
		}
		c.cmd.Stdout = &c.logs
		c.cmd.Stderr = &c.logs
		if err = c.cmd.Start(); err != nil {
			t.Fatal("start owned process", err)
		}
		go func() { c.done <- c.cmd.Wait() }()
		t.Cleanup(func() {
			if !c.stopped {
				_ = c.cmd.Process.Signal(syscall.SIGTERM)
				select {
				case <-c.done:
				case <-time.After(12 * time.Second):
					_ = c.cmd.Process.Kill()
					<-c.done
					t.Error("owned process required kill")
				}
				c.stopped = true
			}
			for _, secret := range []string{f.AppURL, u.String(), token} {
				if strings.Contains(c.logs.String(), secret) {
					t.Error("child logs exposed fixture credentials")
				}
			}
		})
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case <-c.done:
				c.stopped = true
				t.Fatal("process exited before health")
			default:
			}
			ready, err := shutdownLauncherReady(readyFile)
			if err != nil {
				t.Fatal("shutdown launcher readiness", err)
			}
			if !ready {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			resp, e := client.Get(origin + "/healthz")
			if e == nil {
				resp.Body.Close()
				if resp.StatusCode == 200 {
					return c, origin
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("process health timeout")
		return nil, ""
	}
	c, origin := start()
	// Hold the same transaction lock used by AppendStreamChecked, on a separate
	// administrator connection; no production hooks or history mutations.
	gate, err := f.Admin.Begin(f.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback(context.Background())
	var gatePID int
	if err = gate.QueryRow(f.Ctx, `SELECT pg_backend_pid()`).Scan(&gatePID); err != nil {
		t.Fatal(err)
	}
	if _, err = gate.Exec(f.Ctx, `SELECT pg_advisory_xact_lock($1)`, proof.AdvisoryLockKey("auditproof.events", f.Tenant)); err != nil {
		t.Fatal(err)
	}
	const payload = `{"id":"shutdown-in-flight","actor":"synthetic-actor","action":"append","resource":"synthetic-resource","data":{"shutdown":true}}`
	type result struct {
		status int
		body   []byte
		err    error
	}
	request := func(base, method, path, body string) result {
		req, e := http.NewRequestWithContext(f.Ctx, method, base+path, strings.NewReader(body))
		if e != nil {
			return result{err: e}
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, e := client.Do(req)
		if e != nil {
			return result{err: e}
		}
		defer resp.Body.Close()
		raw, e := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return result{resp.StatusCode, raw, e}
	}
	response := make(chan result, 1)
	go func() { response <- request(origin, "POST", "/api/events", payload) }()
	// Query through a separate connection: a pgx connection cannot run concurrent
	// commands while the gate transaction is open on it.
	watch, err := pgx.Connect(f.Ctx, f.AdminURL)
	if err != nil {
		t.Fatal("connect isolated lock observer")
	}
	defer watch.Close(context.Background())
	deadline := time.Now().Add(5 * time.Second)
	for {
		var blocked bool
		err = watch.QueryRow(f.Ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity a WHERE a.datname=current_database() AND a.application_name='auditproof-shutdown-acceptance' AND a.state='active' AND a.wait_event_type='Lock' AND $1=ANY(pg_blocking_pids(a.pid)) AND a.query LIKE '%pg_advisory_xact_lock%')`, gatePID).Scan(&blocked)
		if err != nil {
			t.Fatal("observe real database lock", err)
		}
		if blocked {
			break
		}
		select {
		case r := <-response:
			t.Fatalf("append completed before gate: status=%d error=%v", r.status, r.err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("append never entered database lock wait")
		}
		time.Sleep(10 * time.Millisecond)
	}
	drainStarted := time.Now()
	if err = c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	// Closed listener proves SIGTERM reached Shutdown; merely sending the signal
	// and sleeping would allow the lock to be released before shutdown started.
	deadline = time.Now().Add(3 * time.Second)
	for {
		conn, e := net.DialTimeout("tcp", strings.TrimPrefix(origin, "http://"), 100*time.Millisecond)
		if e != nil {
			break
		}
		conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("SIGTERM did not close listener")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-c.done:
		c.stopped = true
		t.Fatal("process exited with gated append active")
	default:
	}
	select {
	case <-response:
		t.Fatal("gated request ended during drain")
	default:
	}
	if exhaustDeadline {
		// Keep the lock until the actual child outcome: releasing at ten seconds
		// could let an overlong shutdown succeed and hide pool-close blocking.
		select {
		case err = <-c.done:
			c.stopped = true
		case <-time.After(24 * time.Second):
			_ = c.cmd.Process.Kill()
			<-c.done
			c.stopped = true
			t.Fatalf("shutdown did not finish within bounded observation: elapsed=%s", time.Since(drainStarted))
		}
		elapsed := time.Since(drainStarted)
		t.Logf("deadline-exhausted shutdown elapsed=%s (configured grace=10s; shared cleanup budget=3s)", elapsed)
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			t.Fatalf("deadline exhaustion must produce application-owned exit 1, not success or forced termination: %v", err)
		}
		if elapsed < 9*time.Second {
			t.Fatal("process exited before shutdown grace elapsed")
		}
		if elapsed >= 14*time.Second {
			t.Fatal("process exceeded 10s drain plus 3s shared cleanup and 1s scheduling margin")
		}
		r := <-response
		if r.status >= 200 && r.status < 300 {
			t.Fatal("blocked write was falsely acknowledged")
		}
		var timeout net.Error
		if errors.As(r.err, &timeout) && timeout.Timeout() {
			t.Fatal("HTTP client timeout ended request before child outcome; cannot attribute shutdown completion to server")
		}
		if f.Ctx.Err() != nil {
			t.Fatal("fixture cancellation masked shutdown outcome")
		}
		if err = gate.Commit(f.Ctx); err != nil {
			t.Fatal("release deadline gate", err)
		}
		events, e := f.App.List(f.Ctx, f.Tenant, 0, 100)
		if e != nil || len(events) != 0 {
			t.Fatal("deadline-exhausted gated write persisted history")
		}
		return
	}
	if err = gate.Commit(f.Ctx); err != nil {
		t.Fatal("release append gate", err)
	}
	r := <-response
	if r.err != nil || r.status != 201 {
		t.Fatalf("drained append: status=%d error=%v", r.status, r.err)
	}
	var ack ledger.Event
	if err = json.Unmarshal(r.body, &ack); err != nil {
		t.Fatal(err)
	}
	if ack.ID != "shutdown-in-flight" || ack.Sequence != 1 || ack.TenantID != f.Tenant || ack.HashChain == "" {
		t.Fatal("invalid append acknowledgement")
	}
	select {
	case err = <-c.done:
		c.stopped = true
		if err != nil {
			t.Fatal("graceful process exit", err)
		}
	case <-time.After(12 * time.Second):
		t.Fatal("drained process failed to exit")
	}
	assertStored := func() {
		t.Helper()
		events, e := f.App.List(f.Ctx, f.Tenant, 0, 100)
		if e != nil || len(events) != 1 || !reflect.DeepEqual(events[0], ack) {
			t.Fatal("persisted history differs from exact acknowledgement or is duplicated")
		}
	}
	assertStored()
	_, restarted := start()
	listed := request(restarted, "GET", "/api/events", "")
	var history struct {
		Events []ledger.Event `json:"events"`
	}
	if listed.err != nil || listed.status != 200 || json.Unmarshal(listed.body, &history) != nil || len(history.Events) != 1 || !reflect.DeepEqual(history.Events[0], ack) {
		t.Fatal("restarted process did not serve acknowledged history")
	}
	retry := request(restarted, "POST", "/api/events", payload)
	var replay ledger.Event
	if retry.err != nil || retry.status != 201 || json.Unmarshal(retry.body, &replay) != nil || !reflect.DeepEqual(replay, ack) {
		t.Fatal("restart retry did not return exact idempotent acknowledgement")
	}
	assertStored()
	t.Log("Source-built reference-mode SIGTERM drains database-proven in-flight append; exact acknowledgement survives process restart and retry once. Retained/cloud custody and drain deadline exhaustion are outside this check.")
}

func shutdownLauncherReady(path string) (bool, error) {
	if path == "" {
		return true, nil
	}
	marker, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if string(marker) != "isolation-verified\n" {
		return false, errors.New("invalid shutdown launcher readiness marker")
	}
	return true, nil
}

func TestShutdownLauncherReady(t *testing.T) {
	root := t.TempDir()
	valid := filepath.Join(root, "valid")
	invalid := filepath.Join(root, "invalid")
	if err := os.WriteFile(valid, []byte("isolation-verified\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(invalid, []byte("isolation-verified"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name    string
		path    string
		ready   bool
		wantErr bool
	}{
		{name: "disabled", ready: true},
		{name: "missing", path: filepath.Join(root, "missing")},
		{name: "valid", path: valid, ready: true},
		{name: "invalid", path: invalid, wantErr: true},
		{name: "read error", path: root, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ready, err := shutdownLauncherReady(tt.path)
			if ready != tt.ready || (err != nil) != tt.wantErr {
				t.Fatalf("readiness=(%t, %v), want ready=%t error=%t", ready, err, tt.ready, tt.wantErr)
			}
		})
	}
}
